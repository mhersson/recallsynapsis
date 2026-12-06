package calendar_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mhersson/recallsynapsis/internal/api"
	"github.com/mhersson/recallsynapsis/internal/auth"
	"github.com/mhersson/recallsynapsis/internal/calendar"
	"github.com/mhersson/recallsynapsis/internal/config"
	"github.com/mhersson/recallsynapsis/internal/core"
	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/notes"
	"github.com/mhersson/recallsynapsis/internal/store"
)

type object = map[string]any

const password = "correct horse battery"

// passwordHash is password's hash, made once since each costs an argon2 run.
var passwordHash = sync.OnceValue(func() string {
	h, err := auth.HashPassword(password)
	if err != nil {
		panic(err)
	}

	return h
})

// start is the fixture's clock: late on Monday 23 November 2026 in UTC, when
// Tuesday has begun in the fixture's zone.
var start = time.Date(2026, 11, 23, 22, 30, 0, 0, time.UTC)

// now is which day it is at start in the fixture's zone.
var now = object{"date": "2026-11-24", "weekday": "Tuesday", "time": "00:30", "timezone": "Europe/Helsinki", "week": float64(48)}

// fixture serves a database whose user ada has her personal area and the
// projects Garden and Orchard, and whose user grace has her personal area and
// a project Garden of her own, with notes switched on beside the calendar,
// and bell, a module that keeps what it is asked to deliver.
// Over REST only a session changes an event, and each sign-in spends an
// argon2 run, so a test signs in once.
type fixture struct {
	h      http.Handler
	store  *store.Store
	auth   *auth.Service
	core   *core.Service
	hub    *api.Hub
	clock  atomic.Int64 // the Unix milliseconds of the last reading of the clock
	zone   *time.Location
	notify func(context.Context) error // the job of the calendar, nil while it is off
	rang   []rang                      // what bell was asked to deliver
	cut    context.CancelFunc          // when set, bell calls it as it delivers
	users  map[string]int64
	laptop string // ada's write token
	phone  string // ada's read token
	grace  string // grace's write token
	areas  map[string]int64
	dir    string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	f := newDatabase(t)
	f.load(t, object{"enabled": true})

	return f
}

// newDatabase is the fixture before it serves, with no migration of the calendar applied.
func newDatabase(t *testing.T) *fixture {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "recallsynapsis.db"), slices.Concat(auth.Migrations, core.Migrations))
	require.NoError(t, err)

	t.Cleanup(func() { _ = st.Close() })

	zone, err := time.LoadLocation("Europe/Helsinki")
	require.NoError(t, err)

	f := &fixture{
		store: st, core: core.New(st), hub: api.NewHub(t.Context().Done()), zone: zone, users: map[string]int64{},
		areas: map[string]int64{}, dir: t.TempDir(),
	}
	f.auth = auth.New(st, time.Now)
	f.clock.Store(start.UnixMilli())

	for _, name := range []string{"ada", "grace"} {
		var id int64
		require.NoError(t, st.QueryRowContext(t.Context(), `INSERT INTO users (name, created_at) VALUES (?, 0) RETURNING id`, name).Scan(&id))
		require.NoError(t, f.core.EnsurePersonal(t.Context(), id))
		require.NoError(t, f.auth.SetPasswordHash(t.Context(), id, passwordHash()))

		f.users[name] = id
	}

	token := func(user, name, access string) string {
		_, text, err := f.auth.CreateToken(t.Context(), f.users[user], name, access)
		require.NoError(t, err)

		return "Bearer " + text
	}

	f.laptop, f.phone, f.grace = token("ada", "laptop", "write"), token("ada", "phone", "read"), token("grace", "tablet", "write")

	project := func(user, name string) module.Area {
		a, err := f.core.CreateProject(t.Context(), module.Caller{UserID: f.users[user]}, name, "")
		require.NoError(t, err)

		return a
	}

	f.areas["garden"], f.areas["orchard"] = project("ada", "Garden").ID, project("ada", "Orchard").ID
	project("grace", "Garden")

	personal, err := f.core.Find(t.Context(), f.users["ada"], "personal")
	require.NoError(t, err)

	f.areas["personal"] = personal.ID

	return f
}

// load serves the database again, with table as [modules.calendar], or none when nil.
func (f *fixture) load(t *testing.T, table object) {
	t.Helper()

	tables := map[string]map[string]any{"notes": {"enabled": true}, "bell": {"enabled": true}}
	if table != nil {
		tables["calendar"] = table
	}

	// Each reading of the clock is a millisecond on from the last, so no two writes share a time.
	now := func() time.Time { return time.UnixMilli(f.clock.Add(1)) }

	bell := func(module.Deps) module.Module {
		return module.Module{Name: "bell", Deliver: func(_ context.Context, userID int64, m module.Message) {
			f.rang = append(f.rang, rang{userID, m})

			if f.cut != nil {
				f.cut()
			}
		}}
	}

	ms, err := f.core.LoadModules(t.Context(), []func(module.Deps) module.Module{notes.New, calendar.New, bell}, &config.Config{Modules: tables},
		module.Deps{Now: now, Zone: f.zone, Dir: f.dir, Changed: f.hub.Changed})
	require.NoError(t, err)

	f.h = api.New(api.Deps{Auth: f.auth, Core: f.core, Modules: ms, PublicURL: "https://recall.example.org", Hub: f.hub})
	f.notify = nil

	for _, m := range ms.On() {
		if m.Name == "calendar" {
			f.notify = m.Jobs[0].Run
		}
	}
}

// signIn gives the session of the user named name, as do takes it.
func (f *fixture) signIn(t *testing.T, name string) string {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"name":"`+name+`","password":"`+password+`"}`))
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)

	return "Cookie " + cookies[0].Name + "=" + cookies[0].Value
}

// do serves one request with auth, the Authorization header of a token or a
// session as signIn gives it, and decodes its answer, nil for a 204.
func (f *fixture) do(t *testing.T, method, target, body, auth string) (int, object) {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	if cookie, ok := strings.CutPrefix(auth, "Cookie "); ok {
		req.Header.Set("Cookie", cookie)
		req.Header.Set("X-Recallsynapsis-CSRF", "1")
	} else {
		req.Header.Set("Authorization", auth)
	}

	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)

	if rec.Code == http.StatusNoContent {
		assert.Empty(t, rec.Body.String())

		return rec.Code, nil
	}

	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var got object
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got), rec.Body.String())

	return rec.Code, got
}

// add makes the event of the JSON object body with auth and returns it.
func (f *fixture) add(t *testing.T, body, auth string) object {
	t.Helper()

	code, got := f.do(t, http.MethodPost, "/api/calendar", body, auth)
	require.Equal(t, http.StatusCreated, code, got)

	return got
}

// change changes event with the fields of the JSON object body with auth and returns it.
func (f *fixture) change(t *testing.T, event object, body, auth string) object {
	t.Helper()

	code, got := f.do(t, http.MethodPatch, path(event), body, auth)
	require.Equal(t, http.StatusOK, code, got)

	return got
}

// read gives event in full as it now reads with auth.
func (f *fixture) read(t *testing.T, event object, auth string) object {
	t.Helper()

	code, got := f.do(t, http.MethodGet, path(event), "", auth)
	require.Equal(t, http.StatusOK, code, got)

	return got
}

// occurrences are those of the list that query asks for with auth.
func (f *fixture) occurrences(t *testing.T, query, auth string) []object {
	t.Helper()

	code, got := f.do(t, http.MethodGet, "/api/calendar?"+query, "", auth)
	require.Equal(t, http.StatusOK, code, got)

	return objects(got["occurrences"])
}

// listed are the titles of the occurrences of ada's list that query asks for, in their order.
func (f *fixture) listed(t *testing.T, query string) []string {
	t.Helper()

	out := []string{}
	for _, o := range f.occurrences(t, query, f.phone) {
		out = append(out, o["title"].(string))
	}

	return out
}

func objects(v any) []object {
	out := []object{}
	for _, o := range v.([]any) {
		out = append(out, o.(object))
	}

	return out
}

func path(event object) string {
	return fmt.Sprintf("/api/calendar/%v", event["id"])
}

// refused wants a refusal with status, in the one error shape, and gives its line.
func refused(t *testing.T, status, code int, got object) string {
	t.Helper()

	assert.Equal(t, status, code, got)
	assert.Len(t, got, 1)

	line, _ := got["error"].(string)
	assert.NotEmpty(t, line)
	assert.NotContains(t, line, "\n")

	return line
}

func (f *fixture) count(t *testing.T, table string) int {
	t.Helper()

	var n int
	require.NoError(t, f.store.QueryRowContext(t.Context(), `SELECT count(*) FROM `+table).Scan(&n))

	return n
}

// note makes a note of the body JSON with ada's laptop, links it to refs, and returns it.
func (f *fixture) note(t *testing.T, body string, refs ...any) object {
	t.Helper()

	code, made := f.do(t, http.MethodPost, "/api/notes", body, f.laptop)
	require.Equal(t, http.StatusCreated, code, made)

	links, err := json.Marshal(object{"revision": 1, "links": refs})
	require.NoError(t, err)

	code, got := f.do(t, http.MethodPatch, fmt.Sprintf("/api/notes/%v", made["id"]), string(links), f.laptop)
	require.Equal(t, http.StatusOK, code, got)

	return got
}

// links gives the links of note as it now reads with ada's phone.
func (f *fixture) links(t *testing.T, note object) any {
	t.Helper()

	code, got := f.do(t, http.MethodGet, fmt.Sprintf("/api/notes/%v", note["id"]), "", f.phone)
	require.Equal(t, http.StatusOK, code, got)

	return got["links"]
}

// linkTo is a link to event as it reads while the event is there.
func linkTo(event object) object {
	return object{"ref": event["ref"], "kind": "event", "state": "", "title": event["title"], "available": true}
}

// unavailable is a link to ref that leads nowhere.
func unavailable(ref any) object {
	return object{"ref": ref, "kind": "", "state": "", "title": "", "available": false}
}

func TestAnEventIsMadeReadChangedAndDeleted(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	dentist := f.add(t, `{"title":" Dentist ","description":"Bring the card.\n\nAsk about the crown.","where":"Storgata 1","area":"Garden",
		"starts":"2026-11-26T09:30"}`, web)
	assert.Equal(t, object{
		"id": dentist["id"], "ref": fmt.Sprintf("calendar:%v", dentist["id"]), "title": "Dentist", "area": "garden", "where": "Storgata 1",
		"all_day": false, "starts": "2026-11-26T09:30", "starts_day": "Thursday", "ends": "2026-11-26T10:30", "ends_day": "Thursday",
		"description": "Bring the card.\n\nAsk about the crown.", "uid": dentist["uid"], "changed_by": "web",
		"created_at": dentist["created_at"], "changed_at": dentist["created_at"], "linked_from": []any{}, "now": now,
		"occurrence": "2026-11-26", "repeats": "", "differs": false, "overlaps": []any{}, "until": "", "times": float64(0),
		"series_starts": "", "series_ends": "", "next": "", "last": "",
	}, dentist, "an event with a time and no end is an hour long")
	assert.NotEmpty(t, dentist["uid"])

	at, err := time.Parse(time.RFC3339, dentist["created_at"].(string))
	require.NoError(t, err)
	assert.Equal(t, time.UTC, at.Location())

	harvest := f.add(t, `{"title":"Harvest","starts":"2026-11-28"}`, web)
	assert.Equal(t, object{
		"id": harvest["id"], "ref": harvest["ref"], "title": "Harvest", "area": "personal", "where": "", "all_day": true,
		"starts": "2026-11-28", "starts_day": "Saturday", "ends": "2026-11-28", "ends_day": "Saturday", "description": "",
		"uid": harvest["uid"], "changed_by": "web", "created_at": harvest["created_at"], "changed_at": harvest["created_at"],
		"linked_from": []any{}, "now": now, "occurrence": "2026-11-28", "repeats": "", "differs": false, "overlaps": []any{}, "until": "",
		"times": float64(0), "series_starts": "", "series_ends": "", "next": "", "last": "",
	}, harvest, "an event that names no area is in the personal area, and one that lasts all day with no end lasts that one day")
	assert.NotEqual(t, dentist["uid"], harvest["uid"], "each event has its own identifier")
	assert.Equal(t, dentist, f.read(t, dentist, f.phone))

	renamed := f.change(t, dentist, `{"title":"Dentist, the crown"}`, web)
	assert.Equal(t, "Dentist, the crown", renamed["title"])
	assert.NotEqual(t, dentist["changed_at"], renamed["changed_at"])

	for key, kept := range dentist {
		if !slices.Contains([]string{"title", "changed_at"}, key) {
			assert.Equal(t, kept, renamed[key], "a change changes only the fields it gives, %s", key)
		}
	}

	later := f.change(t, renamed, `{"starts":"2026-11-26T10:00"}`, web)
	assert.Equal(t, []any{"2026-11-26T10:00", "2026-11-26T10:30"}, []any{later["starts"], later["ends"]},
		"a change of the start alone keeps the end")

	weekend := f.change(t, harvest, `{"ends":"2026-11-29","area":"orchard","where":"The old orchard"}`, web)
	assert.Equal(t, []any{"2026-11-28", "2026-11-29", "Sunday", "orchard", "The old orchard"},
		[]any{weekend["starts"], weekend["ends"], weekend["ends_day"], weekend["area"], weekend["where"]})

	timed := f.change(t, weekend, `{"starts":"2026-11-28T08:00","ends":"2026-11-29T16:00"}`, web)
	assert.Equal(t, false, timed["all_day"], "the form of the start and the end says which the event is")

	for _, e := range []object{later, timed} {
		assert.Equal(t, f.read(t, e, f.phone)["uid"], e["uid"])
	}

	assert.Equal(t, []any{dentist["uid"], dentist["created_at"], harvest["uid"], harvest["created_at"]},
		[]any{later["uid"], later["created_at"], timed["uid"], timed["created_at"]}, "no change moves the identifier")

	code, got := f.do(t, http.MethodDelete, path(later), "", web)
	require.Equal(t, http.StatusNoContent, code, got)

	code, got = f.do(t, http.MethodGet, path(later), "", f.phone)
	refused(t, http.StatusNotFound, code, got)

	for _, target := range []string{path(later), "/api/calendar/x"} {
		code, got = f.do(t, http.MethodDelete, target, "", web)
		refused(t, http.StatusNotFound, code, got)
	}

	assert.Equal(t, timed, f.read(t, timed, f.phone), "and the other is as it was")

	last := f.add(t, `{"title":"Market","starts":"2026-11-30"}`, web)
	code, got = f.do(t, http.MethodDelete, path(last), "", web)
	require.Equal(t, http.StatusNoContent, code, got)
	assert.NotEqual(t, last["id"], f.add(t, `{"title":"Market","starts":"2026-11-30"}`, web)["id"],
		"the newest event's id, deleted, is never given again")
}

func TestWhatNoEventMayHoldIsRefused(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	for _, body := range []string{
		`{"title":"` + strings.Repeat("å", 201) + `","starts":"2026-11-26"}`,
		`{"title":"","starts":"2026-11-26"}`,
		`{"title":"  ","starts":"2026-11-26"}`,
		`{"starts":"2026-11-26"}`,
		`{"title":"Dentist\nand the crown","starts":"2026-11-26"}`,
		`{"title":"Dentist","description":"` + strings.Repeat("å", 4001) + `","starts":"2026-11-26"}`,
		`{"title":"Dentist","description":"Bring\u0000the card","starts":"2026-11-26"}`,
		`{"title":"Dentist","description":"Bring\rthe card","starts":"2026-11-26"}`,
		`{"title":"Dentist","where":"` + strings.Repeat("å", 501) + `","starts":"2026-11-26"}`,
		`{"title":"Dentist","where":"Storgata 1,\nOslo","starts":"2026-11-26"}`,
		`{"title":"Dentist"}`,
		`{"title":"Dentist","starts":""}`,
		`{"title":"Dentist","starts":"2026-11-26","ends":"2026-11-25"}`,
		`{"title":"Dentist","starts":"2026-11-26T10:00","ends":"2026-11-26T09:59"}`,
		`{"title":"Dentist","starts":"2026-11-26T10:00","ends":"2026-11-26T10:00"}`,
		`{"title":"Dentist","starts":"2026-11-26","ends":"2026-11-26T10:00"}`,
		`{"title":"Dentist","starts":"2026-11-26T10:00","ends":"2026-11-27"}`,
		`{"title":"Dentist","starts":"2026-02-30"}`,
		`{"title":"Dentist","starts":"2026-11-26","ends":"2026-11-31"}`,
		`{"title":"Dentist","starts":"2026-11-26T24:00"}`,
		`{"title":"Dentist","starts":"2026-11-26T9:30"}`,
		`{"title":"Dentist","starts":"2026-11-26 09:30"}`,
		`{"title":"Dentist","starts":"2026-11-26T09:30:00"}`,
		`{"title":"Dentist","starts":"2026-11-26T09:30Z"}`,
		`{"title":"Dentist","starts":"26 November"}`,
		`{"title":"Dentist","starts":"2026-11-26","colour":"red"}`,
		`{"title":"Dentist","starts":"2026-11-26","uid":"mine"}`,
		`{"title":"Dentist","starts":"2026-11-26","said":"keep it"}`,
		`{"title":"Dentist","starts":"2026-11-26"} {}`,
	} {
		code, got := f.do(t, http.MethodPost, "/api/calendar", body, web)
		refused(t, http.StatusBadRequest, code, got)
	}

	code, got := f.do(t, http.MethodPost, "/api/calendar", `{"title":"Dentist","starts":"2026-11-26","area":"nowhere"}`, web)
	refused(t, http.StatusNotFound, code, got)
	assert.Zero(t, f.count(t, "events"), "nothing is saved")

	full := f.add(t, fmt.Sprintf(`{"title":"%s","description":"%s","where":"%s","starts":"2026-11-26"}`,
		strings.Repeat("å", 200), strings.Repeat("å", 3996)+`\n\t\nå`, strings.Repeat("å", 500)), web)
	assert.Equal(t, []any{strings.Repeat("å", 200), strings.Repeat("å", 3996) + "\n\t\nå", strings.Repeat("å", 500)},
		[]any{full["title"], full["description"], full["where"]}, "each text at its cap is kept")

	dentist := f.add(t, `{"title":"Dentist","starts":"2026-11-26T09:30"}`, web)

	for _, body := range []string{
		`{}`,
		`{"title":""}`,
		`{"title":"` + strings.Repeat("å", 201) + `"}`,
		`{"description":"` + strings.Repeat("å", 4001) + `"}`,
		`{"where":"Storgata\t1"}`,
		`{"starts":"2026-11-26T10:30"}`,
		`{"starts":"2026-11-26T11:00"}`,
		`{"ends":"2026-11-26T09:30"}`,
		`{"ends":"2026-11-26T09:00"}`,
		`{"ends":""}`,
		`{"starts":"2026-11-26"}`,
		`{"starts":"2026-11-26","ends":"2026-11-26T10:30"}`,
		`{"ends":"2026-02-30T10:00"}`,
		`{"colour":"red"}`,
		`{"uid":"mine"}`,
	} {
		code, got := f.do(t, http.MethodPatch, path(dentist), body, web)
		refused(t, http.StatusBadRequest, code, got)
	}

	for _, r := range []struct{ target, body string }{
		{path(dentist), `{"area":"nowhere"}`},
		{"/api/calendar/9999", `{"title":"Dentist"}`},
		{"/api/calendar/x", `{"title":"Dentist"}`},
	} {
		code, got := f.do(t, http.MethodPatch, r.target, r.body, web)
		refused(t, http.StatusNotFound, code, got)
	}

	assert.Equal(t, dentist, f.read(t, dentist, f.phone), "nothing is saved")
}

func TestAnEventIsKeptAsItsTimesAreWritten(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	party := f.add(t, `{"title":"New Year","starts":"2026-12-31T22:00","ends":"2027-01-01T02:00"}`, web)
	assert.Equal(t, []any{"2026-12-31T22:00", "Thursday", "2027-01-01T02:00", "Friday", false},
		[]any{party["starts"], party["starts_day"], party["ends"], party["ends_day"], party["all_day"]}, "an event with a time ends after midnight")

	train := f.add(t, `{"title":"Night train","starts":"2026-12-31T23:30"}`, web)
	assert.Equal(t, "2027-01-01T00:30", train["ends"], "and its hour runs into the next day")

	// In Helsinki the clocks go from 03:00 to 04:00 that night, so the time is no instant there.
	spring := f.add(t, `{"title":"Spring","starts":"2027-03-28T03:30"}`, web)
	assert.Equal(t, []any{"2027-03-28T03:30", "2027-03-28T04:30"}, []any{spring["starts"], spring["ends"]}, "no zone shifts a time")

	for _, day := range []string{"2026-12-31", "2027-01-01"} {
		occurrences := f.occurrences(t, "from="+day+"&to="+day, f.phone)
		require.Len(t, occurrences, 2, day)

		for i, e := range []object{party, train} {
			assert.Equal(t, []any{e["title"], e["starts"], e["ends"], "2026-12-31"},
				[]any{occurrences[i]["title"], occurrences[i]["starts"], occurrences[i]["ends"], occurrences[i]["occurrence"]},
				"an occurrence is the event as written on each day it falls on, and dated by the day it starts")
		}
	}

	f.load(t, object{"enabled": true})
	assert.Equal(t, party["starts"], f.read(t, party, f.phone)["starts"])
}

func TestAListGivesTheEventsWithADayInItsSpan(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	for _, body := range []string{
		`{"title":"Harvest week","area":"garden","starts":"2026-11-20","ends":"2026-11-25"}`,
		`{"title":"Before","starts":"2026-11-22"}`,
		`{"title":"Night shift","starts":"2026-11-22T22:00","ends":"2026-11-23T00:00"}`,
		`{"title":"Early","starts":"2026-11-23T00:00"}`,
		`{"title":"Late film","starts":"2026-11-30T23:00","ends":"2026-12-01T00:00"}`,
		`{"title":"Market","area":"orchard","starts":"2026-11-30"}`,
		`{"title":"After","starts":"2026-12-01T00:00"}`,
	} {
		f.add(t, body, web)
	}

	dentist := f.add(t, `{"title":"Dentist","description":"Bring the card.","where":"Storgata 1","area":"garden","starts":"2026-11-26T09:30"}`, web)

	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"from=2026-11-23&to=2026-11-30", []string{"Harvest week", "Early", "Dentist", "Market", "Late film"}},
		{"from=2026-11-22&to=2026-11-22", []string{"Harvest week", "Before", "Night shift"}},
		{"from=2026-11-23&to=2026-11-23", []string{"Harvest week", "Early"}},
		{"from=2026-11-25&to=2026-11-25", []string{"Harvest week"}},
		{"from=2026-12-01&to=2026-12-31", []string{"After"}},
		{"from=2026-11-01&to=2026-11-19", []string{}},
		{"from=2026-11-23&to=2026-11-30&area=garden", []string{"Harvest week", "Dentist"}},
		{"from=2026-11-23&to=2026-11-30&area=Orchard", []string{"Market"}},
		{"from=2026-11-23&to=2026-11-30&area=personal", []string{"Early", "Late film"}},
	} {
		assert.Equal(t, tt.want, f.listed(t, tt.query), tt.query)
	}

	occurrences := f.occurrences(t, "from=2026-11-25&to=2026-11-26&area=garden", f.phone)
	require.Len(t, occurrences, 2)
	assert.Equal(t, object{
		"id": dentist["id"], "ref": dentist["ref"], "title": "Dentist", "area": "garden", "where": "Storgata 1", "all_day": false,
		"occurrence": "2026-11-26", "starts": "2026-11-26T09:30", "starts_day": "Thursday", "ends": "2026-11-26T10:30", "ends_day": "Thursday",
		"repeats": "", "differs": false, "overlaps": []any{},
	}, occurrences[1], "an occurrence gives no description")
	assert.Equal(t, []any{"2026-11-20", true, "Friday", "Wednesday"},
		[]any{occurrences[0]["occurrence"], occurrences[0]["all_day"], occurrences[0]["starts_day"], occurrences[0]["ends_day"]},
		"an event that began before the span is dated by the day it starts")

	for _, query := range []string{
		"from=2026-11-23", "to=2026-11-30", "from=2026-11-23&to=", "from=2026-11-30&to=2026-11-23", "from=2026-01-01&to=2027-01-02",
		"from=2026-02-30&to=2026-03-01", "from=2026-11-23T00:00&to=2026-11-30", "from=23.11.2026&to=30.11.2026",
	} {
		code, got := f.do(t, http.MethodGet, "/api/calendar?"+query, "", f.phone)
		refused(t, http.StatusBadRequest, code, got)
	}

	for _, query := range []string{"from=2026-11-23&to=2026-11-30&area=nowhere", "area=nowhere"} {
		code, got := f.do(t, http.MethodGet, "/api/calendar?"+query, "", f.phone)
		refused(t, http.StatusNotFound, code, got)
	}

	assert.Equal(t, []string{"Harvest week", "Before", "Night shift", "Early", "Dentist", "Market", "Late film", "After"},
		f.listed(t, "from=2026-01-01&to=2027-01-01"), "a span of 366 days, both ends counted")
	assert.Equal(t, []string{}, f.listed(t, "from=2028-01-01&to=2028-12-31"), "a whole leap year")
}

func TestAListWithNoSpanTellsTheDayAndWhetherThereAreEvents(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	code, got := f.do(t, http.MethodGet, "/api/calendar", "", f.phone)
	require.Equal(t, http.StatusOK, code, got)
	assert.Equal(t, object{"now": now, "has_events": false}, got, "Tuesday in Helsinki while it is still Monday in UTC")

	code, got = f.do(t, http.MethodGet, "/api/calendar?from=2026-11-23&to=2026-11-29", "", f.phone)
	require.Equal(t, http.StatusOK, code, got)
	assert.Equal(t, object{"occurrences": []any{}, "now": now, "has_events": false}, got)

	web := f.signIn(t, "ada")
	f.add(t, `{"title":"Harvest","area":"orchard","starts":"2031-09-01"}`, web)

	for _, query := range []string{"", "?area=garden", "?from=2026-11-23&to=2026-11-29&area=garden"} {
		code, got := f.do(t, http.MethodGet, "/api/calendar"+query, "", f.phone)
		require.Equal(t, http.StatusOK, code, got)
		assert.Equal(t, true, got["has_events"], "an event in any area and on any day: %s", query)

		delete(got, "occurrences")
		assert.Equal(t, object{"now": now, "has_events": true}, got)
	}

	f.clock.Store(time.Date(2026, 12, 31, 22, 30, 0, 0, time.UTC).UnixMilli())

	code, got = f.do(t, http.MethodGet, "/api/calendar?from=2027-01-01&to=2027-01-07", "", f.phone)
	require.Equal(t, http.StatusOK, code, got)
	assert.Equal(t, object{"date": "2027-01-01", "weekday": "Friday", "time": "00:30", "timezone": "Europe/Helsinki", "week": float64(53)},
		got["now"], "the first day of 2027 is in the 53rd ISO week, of 2026")
}

func TestATokenReadsEventsAndChangesNoneOverREST(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	dentist := f.add(t, `{"title":"Dentist","starts":"2026-11-26T09:30"}`, web)
	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","repeats":"weekly"}`, web)

	for _, token := range []string{f.laptop, f.phone} {
		for _, r := range []struct{ method, target, body string }{
			{http.MethodPost, "/api/calendar", `{"title":"Market","starts":"2026-11-30"}`},
			{http.MethodPatch, path(dentist), `{"title":"Dentist, the crown"}`},
			{http.MethodDelete, path(dentist), ""},
			{http.MethodPatch, day(choir, "2026-12-02"), `{"title":"Concert"}`},
			{http.MethodDelete, day(choir, "2026-12-02"), ""},
		} {
			code, got := f.do(t, r.method, r.target, r.body, token)
			refused(t, http.StatusForbidden, code, got)
		}
	}

	assert.Equal(t, 2, f.count(t, "events"))
	assert.Zero(t, f.count(t, "event_exceptions"))
	assert.Equal(t, dentist, f.read(t, dentist, f.laptop))
	assert.Equal(t, choir, f.read(t, choir, f.laptop))
	assert.Equal(t, []string{"Dentist"}, f.listed(t, "from=2026-11-26&to=2026-11-26"))
}

func TestAnEventOfOneUserIsFoundByNoRouteOfAnother(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ada, grace := f.signIn(t, "ada"), f.signIn(t, "grace")

	dentist := f.add(t, `{"title":"Dentist","area":"garden","starts":"2026-11-26T09:30"}`, ada)
	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","repeats":"weekly"}`, ada)

	code, got := f.do(t, http.MethodGet, "/api/calendar?from=2026-11-26&to=2026-11-26", "", f.grace)
	require.Equal(t, http.StatusOK, code, got)
	assert.Equal(t, []any{}, got["occurrences"])
	assert.Equal(t, false, got["has_events"], "grace has no event")
	assert.Empty(t, f.occurrences(t, "from=2026-11-26&to=2026-11-26&area=garden", f.grace), "and her own Garden holds none of ada's")

	for _, target := range []string{path(dentist), "/api/calendar?area=orchard"} {
		code, got := f.do(t, http.MethodGet, target, "", f.grace)
		refused(t, http.StatusNotFound, code, got)
	}

	code, got = f.do(t, http.MethodPatch, path(dentist), `{"title":"Mine now"}`, grace)
	refused(t, http.StatusNotFound, code, got)

	code, got = f.do(t, http.MethodDelete, path(dentist), "", grace)
	refused(t, http.StatusNotFound, code, got)

	f.readDay(t, choir, "2026-12-02")
	f.gone(t, choir, "2026-12-02", grace)

	code, got = f.do(t, http.MethodGet, day(choir, "2026-12-02"), "", f.grace)
	refused(t, http.StatusNotFound, code, got)

	for _, text := range []string{"dentist", "de"} {
		assert.NotContains(t, f.hits(t, text, "", f.grace), "calendar", "nor found by another user's search: %s", text)
	}

	code, note := f.do(t, http.MethodPost, "/api/notes", `{"title":"Teeth"}`, grace)
	require.Equal(t, http.StatusCreated, code, note)
	code, note = f.do(t, http.MethodPatch, fmt.Sprintf("/api/notes/%v", note["id"]), fmt.Sprintf(`{"revision":1,"links":[%q]}`, dentist["ref"]), grace)
	require.Equal(t, http.StatusOK, code, note)
	assert.Equal(t, []any{unavailable(dentist["ref"])}, note["links"], "another user's event is never resolved")

	assert.Equal(t, 2, f.count(t, "events"))
	assert.Zero(t, f.count(t, "event_exceptions"))
	assert.Equal(t, dentist, f.read(t, dentist, f.phone), "nor lists another user's note")
	assert.Equal(t, choir, f.read(t, choir, f.phone))
}

func TestAModuleSwitchedOffKeepsItsEvents(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	dentist := f.add(t, `{"title":"Dentist","area":"garden","starts":"2026-11-26T09:30"}`, web)
	crown := f.note(t, `{"title":"The crown","area":"garden"}`, dentist["ref"])
	want := f.read(t, dentist, f.phone)

	for _, table := range []object{{"enabled": false}, nil} {
		f.load(t, table)

		assert.Equal(t, []any{unavailable(dentist["ref"])}, f.links(t, crown), "a link to an event leads nowhere")
		assert.NotContains(t, f.hits(t, "dentist", "", f.phone), "calendar", "and search finds none")

		for _, r := range []struct{ method, target, body string }{
			{http.MethodGet, "/api/calendar", ""},
			{http.MethodGet, "/api/calendar?from=2026-11-26&to=2026-11-26", ""},
			{http.MethodPost, "/api/calendar", `{"title":"Market","starts":"2026-11-30"}`},
			{http.MethodGet, path(dentist), ""},
			{http.MethodPatch, path(dentist), `{"title":"Lost"}`},
			{http.MethodDelete, path(dentist), ""},
		} {
			code, got := f.do(t, r.method, r.target, r.body, web)
			refused(t, http.StatusNotFound, code, got)
		}

		assert.Equal(t, 1, f.count(t, "events"))
	}

	f.load(t, object{"enabled": true})
	assert.Equal(t, want, f.read(t, dentist, f.phone), "switched on again, the event reads as before")
	assert.Len(t, want["linked_from"], 1)
	assert.Equal(t, []string{"Dentist"}, f.listed(t, "from=2026-11-26&to=2026-11-26"))
	assert.Equal(t, []string{"Dentist"}, f.found(t, "dentist", ""))
	assert.Equal(t, []any{linkTo(dentist)}, f.links(t, crown))
}

func TestANoteThatLinksToAnEventShowsIt(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	dentist := f.add(t, `{"title":"Dentist","area":"garden","starts":"2026-11-26T09:30"}`, web)
	market := f.add(t, `{"title":"Market","starts":"2026-11-30"}`, web)
	crown := f.note(t, `{"title":"The crown","area":"garden"}`, dentist["ref"], market["ref"], "calendar:9999")

	assert.Equal(t, []any{linkTo(dentist), linkTo(market), unavailable("calendar:9999")}, crown["links"],
		"a link shows an event's title and the kind event, with no state")

	item := object{"ref": crown["ref"], "kind": "note", "state": "filed", "title": "The crown", "available": true}
	assert.Equal(t, []any{item}, f.read(t, dentist, f.phone)["linked_from"], "and the event in full lists the note")
	assert.Equal(t, []any{}, f.read(t, f.add(t, `{"title":"Harvest","starts":"2026-11-28"}`, web), f.phone)["linked_from"])

	renamed := f.change(t, market, `{"title":"Christmas market"}`, web)
	assert.Equal(t, []any{item}, renamed["linked_from"], "an event changed lists it too")
	assert.Equal(t, []any{linkTo(dentist), linkTo(renamed), unavailable("calendar:9999")}, f.links(t, crown))

	code, got := f.do(t, http.MethodDelete, path(dentist), "", web)
	require.Equal(t, http.StatusNoContent, code, got)
	assert.Equal(t, []any{unavailable(dentist["ref"]), linkTo(renamed), unavailable("calendar:9999")}, f.links(t, crown),
		"a link to a deleted event leads nowhere")
}

func TestEachWriteReachesAnOpenStream(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	srv := httptest.NewServer(f.h)
	t.Cleanup(srv.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/events", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", f.phone)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Each line but blank and comment lines, until the stream ends.
	lines := make(chan string)

	go func() {
		defer close(lines)

		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if sc.Text() == "" || strings.HasPrefix(sc.Text(), ":") {
				continue
			}

			select {
			case lines <- sc.Text():
			case <-t.Context().Done():
				return
			}
		}
	}()

	next := func() string {
		t.Helper()

		select {
		case line, ok := <-lines:
			require.True(t, ok, "the stream ended")

			return line
		case <-time.After(10 * time.Second):
			require.FailNow(t, "the stream sent nothing")
		}

		return ""
	}

	require.Equal(t, "retry: 1000", next(), "the stream is open")

	expect := func(event object, area string) {
		t.Helper()
		assert.JSONEq(t, fmt.Sprintf(`{"module":"calendar","kind":"event","id":%v,"area":%d}`, event["id"], f.areas[area]),
			strings.TrimPrefix(next(), "data: "))
	}

	dentist := f.add(t, `{"title":"Dentist","area":"garden","starts":"2026-11-26T09:30"}`, web)
	expect(dentist, "garden")

	code, got := f.do(t, http.MethodPost, "/api/calendar", `{"title":"Lost","starts":"2026-11-26T09:30","ends":"2026-11-26T09:30"}`, web)
	refused(t, http.StatusBadRequest, code, got)

	f.change(t, dentist, `{"title":"Dentist","ends":"2026-11-26T10:30"}`, web)
	expect(f.change(t, dentist, `{"title":"Dentist, the crown"}`, web), "garden") // and not the refused one, nor the change of nothing
	expect(f.change(t, dentist, `{"area":"orchard"}`, web), "orchard")

	code, got = f.do(t, http.MethodDelete, path(dentist), "", web)
	require.Equal(t, http.StatusNoContent, code, got)
	expect(dentist, "orchard")

	code, got = f.do(t, http.MethodDelete, path(dentist), "", web)
	refused(t, http.StatusNotFound, code, got)
	expect(f.add(t, `{"title":"Market","starts":"2026-11-30"}`, web), "personal") // and not the delete of none

	choir := f.add(t, `{"title":"Choir","area":"garden","starts":"2026-11-25T18:00","repeats":"weekly"}`, web)
	expect(choir, "garden")

	f.changeDay(t, choir, "2026-12-02", `{"title":"Concert"}`, web)
	expect(choir, "garden")

	f.changeDay(t, choir, "2026-12-02", `{"title":"Concert"}`, web)
	f.cancel(t, choir, "2026-12-09", web)
	expect(choir, "garden") // and not the change of nothing

	code, got = f.do(t, http.MethodDelete, day(choir, "2026-12-09"), "", web)
	refused(t, http.StatusNotFound, code, got)
	expect(f.add(t, `{"title":"Fair","starts":"2026-12-01"}`, web), "personal") // and not the cancel of none

	laptop := f.client(t, f.laptop)
	expect(use(t, laptop, "create_event", object{"title": "Picking", "area": "orchard", "starts": "2026-12-05", "today": today}), "orchard")
	expect(use(t, laptop, "update_event", object{"ref": choir["ref"], "title": "Rehearsal"}), "garden")

	use(t, f.client(t, f.grace), "create_event", object{"title": "Hers", "starts": "2026-12-05", "today": today})
	use(t, laptop, "update_event", object{"ref": choir["ref"], "occurrence": "2026-12-16", "title": "Carols"})
	expect(choir, "garden") // and not grace's

	code, got = f.do(t, http.MethodPatch, "/api/calendar/notify", `{"before_minutes":45}`, web)
	refused(t, http.StatusBadRequest, code, got)

	code, got = f.do(t, http.MethodPatch, "/api/calendar/notify", `{"morning":false}`, web)
	require.Equal(t, http.StatusOK, code, got)
	assert.JSONEq(t, `{"module":"calendar","kind":"notify","id":0,"area":0}`, strings.TrimPrefix(next(), "data: "),
		"a change of the kinds, and not the refused one")
}
