package calendar_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// client connects the SDK's client to /mcp, as a client sending auth does.
func (f *fixture) client(t *testing.T, auth string) *mcp.ClientSession {
	t.Helper()

	srv := httptest.NewServer(f.h)
	t.Cleanup(srv.Close)

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer(auth)}, MaxRetries: -1,
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })

	return cs
}

// bearer sends every request with itself as its Authorization header.
type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", string(b))

	return http.DefaultTransport.RoundTrip(r)
}

// use calls the tool through cs, which must answer, and decodes its answer.
func use(t *testing.T, cs *mcp.ClientSession, tool string, args object) object {
	t.Helper()

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	require.NoError(t, err)
	require.False(t, res.IsError, res.Content)

	b, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)

	var got object
	require.NoError(t, json.Unmarshal(b, &got))

	return got
}

// fails calls the tool through cs, which must answer an error result of one
// line, and gives the line.
func fails(t *testing.T, cs *mcp.ClientSession, tool string, args object) string {
	t.Helper()

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	require.NoError(t, err)
	require.True(t, res.IsError, res.StructuredContent)
	require.Len(t, res.Content, 1)

	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok, "%T", res.Content[0])
	assert.NotEmpty(t, text.Text)
	assert.NotContains(t, text.Text, "\n")

	return text.Text
}

// today is the fixture's today in its zone, while it is still the day before in UTC.
const today = "2026-11-24"

// kept are the keys of what an event keeps, as an event in full gives them.
var kept = []string{
	"title", "area", "where", "description", "all_day", "starts", "starts_day", "ends", "ends_day", "occurrence", "repeats", "until", "times",
	"series_starts", "series_ends", "next", "last",
}

func pick(o object, keys ...string) object {
	out := object{}
	for _, k := range keys {
		out[k] = o[k]
	}

	return out
}

// titles are the title of each of the objects v holds.
func titles(v any) []any {
	return values(objects(v), "title")
}

func TestTheToolsOfTheCalendarAreThereWhileItIsOn(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	names := func() []string {
		res, err := f.client(t, f.phone).ListTools(t.Context(), nil)
		require.NoError(t, err)

		out := []string{}
		for _, tl := range res.Tools {
			out = append(out, tl.Name)
		}

		return out
	}
	others := []string{"list_areas", "search", "update_area", "create_note", "list_notes", "get_note", "update_note", "archive_note", "unarchive_note", "trash_note"}

	assert.ElementsMatch(t, slices.Concat(others, []string{"list_events", "get_event", "create_event", "update_event"}), names())

	for _, table := range []object{{"enabled": false}, nil} {
		f.load(t, table)
		assert.ElementsMatch(t, others, names())
	}
}

func TestListEventsGivesWhatRESTGives(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","ends":"2026-11-25T19:30","repeats":"weekly"}`, web)
	f.changeDay(t, choir, "2026-12-02", `{"title":"Concert","starts":"2026-12-03T18:00","ends":"2026-12-03T19:30"}`, web)
	f.cancel(t, choir, "2026-12-09", web)
	f.add(t, `{"title":"Lunch","starts":"2026-11-26T12:00"}`, web)
	f.add(t, `{"title":"Harvest","area":"orchard","starts":"2026-12-01"}`, web)
	f.add(t, `{"title":"Dentist","area":"garden","starts":"2026-12-03T18:30","ends":"2026-12-03T19:00"}`, web)

	cs := f.client(t, f.phone)

	for _, tt := range []struct {
		args  object
		query string
		want  []string
	}{
		{
			object{"from": "2026-11-24", "to": "2026-12-16"},
			"from=2026-11-24&to=2026-12-16",
			[]string{"Choir 2026-11-25", "Lunch 2026-11-26", "Harvest 2026-12-01", "Concert 2026-12-02", "Dentist 2026-12-03", "Choir 2026-12-16"},
		},
		{object{"from": "2026-12-02", "to": "2026-12-02"}, "from=2026-12-02&to=2026-12-02", []string{}},
		{object{"from": "2026-12-03", "to": "2026-12-03"}, "from=2026-12-03&to=2026-12-03", []string{"Concert 2026-12-02", "Dentist 2026-12-03"}},
		{object{"from": "2026-11-24", "to": "2026-12-16", "area": "Garden"}, "from=2026-11-24&to=2026-12-16&area=Garden", []string{"Dentist 2026-12-03"}},
	} {
		got := use(t, cs, "list_events", tt.args)

		code, want := f.do(t, http.MethodGet, "/api/calendar?"+tt.query, "", f.phone)
		require.Equal(t, http.StatusOK, code, want)
		assert.Equal(t, want, got, tt.args)

		listed := []string{}
		for _, o := range objects(got["occurrences"]) {
			listed = append(listed, fmt.Sprint(o["title"], " ", o["occurrence"]))
		}

		assert.Equal(t, tt.want, listed, "each day of a series, a changed day where it now is, and no cancelled day: %v", tt.args)
	}

	overlaps := func(args object) map[string]any {
		out := map[string]any{}
		for _, o := range objects(use(t, cs, "list_events", args)["occurrences"]) {
			out[o["title"].(string)] = titles(o["overlaps"])
		}

		return out
	}

	assert.Equal(t, map[string]any{"Concert": []any{"Dentist"}, "Dentist": []any{"Concert"}},
		overlaps(object{"from": "2026-12-03", "to": "2026-12-03"}), "two that share time name each other")
	assert.Equal(t, map[string]any{"Dentist": []any{"Concert"}},
		overlaps(object{"from": "2026-12-03", "to": "2026-12-03", "area": "garden"}), "an event of another area is named whatever area is asked")
	assert.Equal(t, map[string]any{"Lunch": []any{}}, overlaps(object{"from": "2026-11-26", "to": "2026-11-26"}), "one alone names none")
}

func TestListEventsTakesASpanOfAtMost92Days(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.add(t, `{"title":"Ski trip","starts":"2027-02-24"}`, f.signIn(t, "ada"))

	cs := f.client(t, f.phone)

	got := use(t, cs, "list_events", object{"from": "2026-11-24", "to": "2027-02-24"})
	code, want := f.do(t, http.MethodGet, "/api/calendar?from=2026-11-24&to=2027-02-24", "", f.phone)
	require.Equal(t, http.StatusOK, code, want)
	assert.Equal(t, want, got)
	assert.Equal(t, []any{"Ski trip"}, titles(got["occurrences"]), "to 92 days after from is served, and counted")

	code, want = f.do(t, http.MethodGet, "/api/calendar?from=2026-11-24&to=2027-02-25", "", f.phone)
	require.Equal(t, http.StatusOK, code, "REST takes 93 days: %v", want)
	fails(t, cs, "list_events", object{"from": "2026-11-24", "to": "2027-02-25"})

	code, route := f.do(t, http.MethodGet, "/api/calendar?from=2026-01-01&to=2027-06-01", "", f.phone)
	require.Equal(t, http.StatusBadRequest, code, route)

	line := fails(t, cs, "list_events", object{"from": "2026-01-01", "to": "2027-06-01"})
	assert.NotEqual(t, route["error"], line, "a span over the route's cap is told of the tool's")
	assert.Contains(t, numbers(line), 92)

	for _, args := range []object{nil, {}, {"from": "2026-11-24"}, {"to": "2027-02-24"}, {"from": "", "to": ""}, {"from": "2026-11-24", "to": ""}} {
		fails(t, cs, "list_events", args)
	}

	for _, tt := range []struct {
		args   object
		query  string
		status int
	}{
		{object{"from": "2026-11-24", "to": "2026-11-23"}, "from=2026-11-24&to=2026-11-23", http.StatusBadRequest},
		{object{"from": "2026-11-31", "to": "2026-12-01"}, "from=2026-11-31&to=2026-12-01", http.StatusBadRequest},
		{object{"from": "2026-11-24", "to": "2026-11-30", "area": "nowhere"}, "from=2026-11-24&to=2026-11-30&area=nowhere", http.StatusNotFound},
	} {
		code, want := f.do(t, http.MethodGet, "/api/calendar?"+tt.query, "", f.phone)
		require.Equal(t, tt.status, code, want)
		assert.Equal(t, want["error"], fails(t, cs, "list_events", tt.args), "the line REST answers")
	}
}

func TestGetEventGivesWhatRESTGives(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	dentist := f.add(t, `{"title":"Dentist","area":"garden","description":"Bring the **card**","where":"Main street 1",
		"starts":"2026-11-26T09:30","ends":"2026-11-26T10:30"}`, web)
	f.add(t, `{"title":"Call","starts":"2026-11-26T10:00","ends":"2026-11-26T11:00"}`, web)
	standup := f.add(t, `{"title":"Standup","area":"orchard","starts":"2026-11-23T09:45","ends":"2026-11-23T10:00","repeats":"daily","times":10}`, web)
	crown := f.note(t, `{"title":"The crown","area":"garden"}`, dentist["ref"])

	cs := f.client(t, f.phone)

	got := use(t, cs, "get_event", object{"ref": dentist["ref"]})
	assert.Equal(t, f.read(t, dentist, f.phone), got, "it gives what the route gives")
	assert.Equal(t, []any{"Bring the **card**", "Main street 1", "", []any{crown["ref"]}, []any{"Standup", "Call"}},
		[]any{got["description"], got["where"], got["repeats"], values(objects(got["linked_from"]), "ref"), titles(got["overlaps"])})

	f.add(t, `{"title":"Coffee","starts":"2026-11-23T09:50","ends":"2026-11-23T10:10"}`, web)
	require.Len(t, use(t, cs, "get_event", object{"ref": standup["ref"], "occurrence": "2026-11-23"})["overlaps"], 1, "coffee meets its first day")

	whole := use(t, cs, "get_event", object{"ref": standup["ref"]})
	assert.Equal(t, f.read(t, standup, f.phone), whole)
	assert.Equal(t, []any{"2026-11-23", "daily", float64(10), "2026-11-24", "2026-12-02", []any{}},
		[]any{whole["occurrence"], whole["repeats"], whole["times"], whole["next"], whole["last"], whole["overlaps"]},
		"a series from its first day, with its rule, next and last, and no overlaps, though coffee meets that day")

	f.changeDay(t, standup, "2026-11-26", `{"title":"Retro","starts":"2026-11-26T10:30","ends":"2026-11-26T11:30"}`, web)
	f.cancel(t, standup, "2026-11-27", web)

	moved := use(t, cs, "get_event", object{"ref": standup["ref"], "occurrence": "2026-11-26"})
	assert.Equal(t, f.readDay(t, standup, "2026-11-26"), moved)
	assert.Equal(t, []any{"Retro", "2026-11-26T10:30", true, []any{"Call"}},
		[]any{moved["title"], moved["starts"], moved["differs"], titles(moved["overlaps"])}, "the day as it was changed, with what it overlaps there")

	for _, date := range []string{"2026-11-27", "2026-11-22", "2026-12-03", "2026-11-31"} {
		code, want := f.do(t, http.MethodGet, day(standup, date), "", f.phone)
		require.Equal(t, http.StatusNotFound, code, want)
		assert.Equal(t, want["error"], fails(t, cs, "get_event", object{"ref": standup["ref"], "occurrence": date}), date)
	}

	code, want := f.do(t, http.MethodGet, day(dentist, "2026-11-26"), "", f.phone)
	require.Equal(t, http.StatusBadRequest, code, want)
	assert.Equal(t, want["error"], fails(t, cs, "get_event", object{"ref": dentist["ref"], "occurrence": "2026-11-26"}))

	course := f.add(t, `{"title":"Course","starts":"2026-11-02T17:00","repeats":"weekly","times":3}`, web)
	ended := use(t, cs, "get_event", object{"ref": course["ref"]})
	assert.Equal(t, f.read(t, course, f.phone), ended)
	assert.Equal(t, []any{"", "2026-11-16"}, []any{ended["next"], ended["last"]}, "no next once the series has ended")

	code, want = f.do(t, http.MethodGet, "/api/calendar/9999", "", f.phone)
	require.Equal(t, http.StatusNotFound, code, want)
	assert.Equal(t, want["error"], fails(t, cs, "get_event", object{"ref": "calendar:9999"}))

	for _, ref := range []any{crown["ref"], "tasks:1", "calendar:x", "calendar:", "1", "", nil} {
		args := object{"ref": ref}
		if ref == nil {
			args = nil
		}

		fails(t, cs, "get_event", args)
	}
}

func TestCreateEventMakesWhatPOSTMakes(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	cs := f.client(t, f.laptop)

	dentist := use(t, cs, "create_event", object{"title": "Dentist", "starts": "2026-11-26T09:30", "today": today})
	assert.Equal(t, f.read(t, dentist, f.phone), dentist, "it gives the event in full")
	assert.Equal(t, dentist, use(t, f.client(t, f.phone), "get_event", object{"ref": dentist["ref"]}), "get_event reads it back")
	assert.Equal(t, object{"area": "personal", "ends": "2026-11-26T10:30", "changed_by": "laptop"}, pick(dentist, "area", "ends", "changed_by"),
		"in the personal area, an hour long, made by the token")

	for _, tt := range []struct {
		args       object
		ends, last string
	}{
		{object{"title": "Late call", "starts": "2026-11-26T23:30"}, "2026-11-27T00:30", ""},
		{object{"title": "Market", "starts": "2026-11-28"}, "2026-11-28", ""},
		{
			object{"title": "Ski trip", "area": "Garden", "where": "Hemsedal", "description": "Bring the **skis**", "starts": "2027-02-20", "ends": "2027-02-27"},
			"2027-02-27", "",
		},
		{
			object{"title": "Choir", "area": "orchard", "starts": "2026-11-25T18:00", "ends": "2026-11-25T19:30", "repeats": "weekly", "until": "2026-12-16"},
			"2026-11-25T19:30", "2026-12-16",
		},
		{object{"title": "Course", "starts": "2026-11-30T17:00", "repeats": "weekly", "times": 3}, "2026-11-30T18:00", "2026-12-14"},
	} {
		body, err := json.Marshal(tt.args)
		require.NoError(t, err)

		args := maps.Clone(tt.args)
		args["today"] = today

		made, want := use(t, cs, "create_event", args), f.add(t, string(body), web)
		assert.Equal(t, pick(want, kept...), pick(made, kept...), "as POST makes it: %v", tt.args["title"])
		assert.Equal(t, []any{tt.ends, tt.last, "laptop"}, []any{made["ends"], made["last"], made["changed_by"]}, tt.args["title"])
	}
}

func TestAToolRefusesWhatItsRouteRefuses(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	cs := f.client(t, f.laptop)
	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","repeats":"weekly"}`, web)
	want := f.read(t, choir, f.phone)

	for _, tt := range []struct {
		body   object
		status int
	}{
		{object{"title": strings.Repeat("ø", 201), "starts": "2026-11-26"}, http.StatusBadRequest},
		{object{"title": "Dentist", "description": strings.Repeat("ø", 4001), "starts": "2026-11-26"}, http.StatusBadRequest},
		{object{"title": "Dentist", "where": strings.Repeat("ø", 501), "starts": "2026-11-26"}, http.StatusBadRequest},
		{object{"title": "", "starts": "2026-11-26"}, http.StatusBadRequest},
		{object{"title": "Dentist", "starts": "2026-11-26T9:30"}, http.StatusBadRequest},
		{object{"title": "Dentist", "starts": "2026-11-26T09:30", "ends": "2026-11-26T09:00"}, http.StatusBadRequest},
		{object{"title": "Choir", "starts": "2026-11-25T18:00", "repeats": "hourly"}, http.StatusBadRequest},
		{object{"title": "Choir", "starts": "2026-11-25T18:00", "repeats": "weekly", "until": "2026-12-16", "times": 3}, http.StatusBadRequest},
		{object{"title": "Dentist", "starts": "2026-11-26", "area": "nowhere"}, http.StatusNotFound},
	} {
		body, err := json.Marshal(tt.body)
		require.NoError(t, err)

		code, got := f.do(t, http.MethodPost, "/api/calendar", string(body), web)
		line := refused(t, tt.status, code, got)

		args := maps.Clone(tt.body)
		args["today"] = today
		assert.Equal(t, line, fails(t, cs, "create_event", args), "the line POST answers")
	}

	for _, tt := range []struct {
		body   object
		status int
	}{
		{object{"title": strings.Repeat("ø", 201)}, http.StatusBadRequest},
		{object{"description": strings.Repeat("ø", 4001)}, http.StatusBadRequest},
		{object{"where": strings.Repeat("ø", 501)}, http.StatusBadRequest},
		{object{"starts": "2026-11-25T20:00"}, http.StatusBadRequest},
		{object{"repeats": "hourly"}, http.StatusBadRequest},
		{object{"until": "2026-12-16", "times": 3}, http.StatusBadRequest},
		{object{"until": "2026-11-18"}, http.StatusBadRequest},
		{object{"area": "nowhere"}, http.StatusNotFound},
		{object{}, http.StatusBadRequest},
	} {
		body, err := json.Marshal(tt.body)
		require.NoError(t, err)

		code, got := f.do(t, http.MethodPatch, path(choir), string(body), web)
		line := refused(t, tt.status, code, got)

		args := maps.Clone(tt.body)
		args["ref"], args["today"] = choir["ref"], today
		assert.Equal(t, line, fails(t, cs, "update_event", args), "the line PATCH answers: %s", body)
	}

	code, got := f.do(t, http.MethodPatch, "/api/calendar/9999", `{"title":"Lost"}`, web)
	line := refused(t, http.StatusNotFound, code, got)
	assert.Equal(t, line, fails(t, cs, "update_event", object{"ref": "calendar:9999", "title": "Lost"}))

	for _, ref := range []any{"notes:1", "calendar:x", "calendar:", "1", "", nil} {
		args := object{"ref": ref, "title": "Lost"}
		if ref == nil {
			delete(args, "ref")
		}

		fails(t, cs, "update_event", args)
	}

	assert.Equal(t, 1, f.count(t, "events"), "nothing is saved")
	assert.Equal(t, want, f.read(t, choir, f.phone), "nothing changes")

	made := use(t, cs, "create_event", object{
		"title": strings.Repeat("ø", 200), "description": strings.Repeat("ø", 4000), "where": strings.Repeat("ø", 500), "starts": "2026-11-26",
		"today": today,
	})
	assert.Equal(t, f.read(t, made, f.phone), made, "texts of exactly their caps, with no cap of a tool's own")
}

func TestACallThatSetsADateGivesToday(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	cs := f.client(t, f.laptop)
	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","ends":"2026-11-25T19:30","repeats":"weekly"}`, web)
	before := f.read(t, choir, f.phone)

	for _, day := range []any{nil, "", "2026-11-23", "2026-11-25", "24.11.2026"} {
		for _, call := range []struct {
			tool string
			args object
		}{
			{"create_event", object{"title": "Dentist", "starts": "2026-11-26T09:30"}},
			{"create_event", object{"title": "Market", "starts": "2026-11-28", "ends": "2026-11-29"}},
			{"update_event", object{"ref": choir["ref"], "starts": "2026-11-25T18:30"}},
			{"update_event", object{"ref": choir["ref"], "ends": "2026-11-25T20:00", "title": "Choir practice"}},
			{"update_event", object{"ref": choir["ref"], "until": "2026-12-30"}},
			{"update_event", object{"ref": choir["ref"], "occurrence": "2026-12-02", "starts": "2026-12-03T18:00", "ends": "2026-12-03T19:30"}},
		} {
			args := maps.Clone(call.args)
			if day != nil {
				args["today"] = day
			}

			line := fails(t, cs, call.tool, args)
			for _, want := range []string{today, "Tuesday", "Europe/Helsinki", "48"} {
				assert.Contains(t, line, want, "%s with today %v", call.tool, day)
			}
		}
	}

	assert.Equal(t, 1, f.count(t, "events"), "nothing is saved")
	assert.Zero(t, f.count(t, "event_exceptions"))
	assert.Equal(t, before, f.read(t, choir, f.phone), "nothing changes")

	assert.Equal(t, "Choir practice", use(t, cs, "update_event", object{"ref": choir["ref"], "title": "Choir practice"})["title"],
		"a change that sets no date needs no today")
	assert.Equal(t, "Concert", use(t, cs, "update_event", object{"ref": choir["ref"], "occurrence": "2026-12-02", "title": "Concert"})["title"],
		"nor does naming a day")
	assert.Equal(t, "2026-12-30", use(t, cs, "update_event", object{"ref": choir["ref"], "today": today, "until": "2026-12-30"})["last"])
	assert.Empty(t, use(t, cs, "update_event", object{"ref": choir["ref"], "until": ""})["last"], "nor does clearing until")
}

func TestUpdateEventChangesAsPATCHDoes(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	cs := f.client(t, f.laptop)

	body := `{"title":"Dentist","area":"garden","where":"Main street 1","description":"Bring the card",
		"starts":"2026-11-26T09:30","ends":"2026-11-26T10:30"}`
	mine, twin := f.add(t, body, web), f.add(t, body, web)

	for _, tt := range []struct {
		args, want object
	}{
		{
			object{"title": "Dentist, the crown"},
			object{
				"title": "Dentist, the crown", "area": "garden", "where": "Main street 1", "description": "Bring the card",
				"starts": "2026-11-26T09:30", "ends": "2026-11-26T10:30", "repeats": "",
			},
		},
		{object{"starts": "2026-11-26T08:00"}, object{"starts": "2026-11-26T08:00", "ends": "2026-11-26T10:30"}},
		{
			object{"starts": "2026-11-27T09:30", "ends": "2026-11-27T10:30", "where": "", "area": "Orchard"},
			object{"title": "Dentist, the crown", "area": "orchard", "where": "", "starts": "2026-11-27T09:30", "ends": "2026-11-27T10:30"},
		},
		{object{"repeats": "weekly", "times": 3}, object{"repeats": "weekly", "until": "", "times": float64(3), "last": "2026-12-11"}},
		{object{"until": "2026-12-25"}, object{"until": "2026-12-25", "times": float64(0), "last": "2026-12-25"}},
		{object{"until": "", "times": 4}, object{"until": "", "times": float64(4), "last": "2026-12-18"}},
		{object{"until": ""}, object{"until": "", "times": float64(0), "last": ""}},
		{object{"times": 2}, object{"until": "", "times": float64(2), "last": "2026-12-04"}},
		{object{"times": 0}, object{"until": "", "times": float64(0), "last": ""}},
		{object{"until": "2026-12-11"}, object{"until": "2026-12-11", "times": float64(0), "last": "2026-12-11"}},
		{object{"repeats": ""}, object{"repeats": "", "until": "", "times": float64(0), "next": "", "last": "", "starts": "2026-11-27T09:30"}},
	} {
		body, err := json.Marshal(tt.args)
		require.NoError(t, err)

		args := maps.Clone(tt.args)
		args["ref"], args["today"] = mine["ref"], today

		// Read before the twin changes, since the two overlap.
		got := use(t, cs, "update_event", args)
		assert.Equal(t, f.read(t, mine, f.phone), got, "it gives the event in full: %s", body)
		assert.Equal(t, "laptop", got["changed_by"])

		want := f.change(t, twin, string(body), web)
		assert.Equal(t, pick(want, kept...), pick(got, kept...), "as PATCH changes it: %s", body)
		assert.Equal(t, tt.want, pick(got, slices.Collect(maps.Keys(tt.want))...), "%s", body)
	}
}

func TestUpdateEventChangesOneDayOrEveryDay(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	cs := f.client(t, f.laptop)

	standup := f.add(t, `{"title":"Standup","area":"orchard","starts":"2026-11-23T09:45","ends":"2026-11-23T10:00","repeats":"daily","times":10}`, web)
	f.changeDay(t, standup, "2026-11-26", `{"title":"Retro","where":"Room 2"}`, web)
	f.cancel(t, standup, "2026-11-27", web)

	span := "from=2026-11-23&to=2026-12-02"

	planning := use(t, cs, "update_event", object{
		"ref": standup["ref"], "occurrence": "2026-11-25", "today": today, "title": "Planning", "starts": "2026-11-25T13:00",
		"ends": "2026-11-25T14:00",
	})
	assert.Equal(t, f.readDay(t, standup, "2026-11-25"), planning, "it gives the day in full")
	assert.Equal(t, object{"title": "Planning", "starts": "2026-11-25T13:00", "ends": "2026-11-25T14:00", "differs": true},
		pick(planning, "title", "starts", "ends", "differs"))
	assert.Equal(t, []string{"Standup", "Standup", "Planning", "Retro", "Standup", "Standup", "Standup", "Standup", "Standup"},
		f.listed(t, span), "that day alone")
	assert.Equal(t, "laptop", f.read(t, standup, f.phone)["changed_by"], "a change of one day is recorded as the token's")

	for _, tt := range []struct {
		args   object
		target string
		status int
	}{
		{object{"area": "garden"}, day(standup, "2026-11-28"), http.StatusBadRequest},
		{object{"repeats": "weekly"}, day(standup, "2026-11-28"), http.StatusBadRequest},
		{object{"until": "2026-12-30"}, day(standup, "2026-11-28"), http.StatusBadRequest},
		{object{"times": 3}, day(standup, "2026-11-28"), http.StatusBadRequest},
		{object{"title": "Lost"}, day(standup, "2026-11-27"), http.StatusNotFound},
		{object{"title": "Lost"}, day(standup, "2026-12-03"), http.StatusNotFound},
		{object{"title": "Lost"}, day(standup, ""), http.StatusNotFound},
	} {
		body, err := json.Marshal(tt.args)
		require.NoError(t, err)

		code, got := f.do(t, http.MethodPatch, tt.target, string(body), web)
		line := refused(t, tt.status, code, got)

		_, date, _ := strings.Cut(tt.target, "occurrence=")
		args := maps.Clone(tt.args)
		args["ref"], args["occurrence"], args["today"] = standup["ref"], date, today
		assert.Equal(t, line, fails(t, cs, "update_event", args), "the line PATCH answers: %s %s", tt.target, body)
	}

	assert.Equal(t, []string{"Standup", "Standup", "Planning", "Retro", "Standup", "Standup", "Standup", "Standup", "Standup"},
		f.listed(t, span), "nothing changes")

	every := use(t, cs, "update_event", object{"ref": standup["ref"], "title": "Daily", "where": "Room 1"})
	assert.Equal(t, f.read(t, standup, f.phone), every, "it gives the series in full")
	assert.Equal(t, slices.Repeat([]string{"Daily"}, 9), f.listed(t, span), "every day, those changed on their own too, and none cancelled comes back")
	assert.Equal(t, object{"title": "Daily", "where": "Room 1", "starts": "2026-11-25T13:00", "differs": true},
		pick(f.readDay(t, standup, "2026-11-25"), "title", "where", "starts", "differs"), "a day keeps its own value of what the change does not give")
	assert.Equal(t, object{"title": "Daily", "where": "Room 1", "differs": false},
		pick(f.readDay(t, standup, "2026-11-26"), "title", "where", "differs"), "and loses its own value of what it gives")

	moved := use(t, cs, "update_event", object{"ref": standup["ref"], "today": today, "starts": "2026-11-30T09:45", "ends": "2026-11-30T10:00"})
	assert.Equal(t, []any{"2026-11-30", "2026-12-09"}, []any{moved["occurrence"], moved["last"]}, "the series starts on the day given")
	assert.Equal(t, slices.Repeat([]string{"Daily"}, 3), f.listed(t, span), "and the days before it are gone, with their own changes")
	assert.Zero(t, f.count(t, "event_exceptions"))
}

func TestAReadTokenChangesNothingThroughATool(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","repeats":"weekly"}`, f.signIn(t, "ada"))
	want := f.read(t, choir, f.phone)
	cs := f.client(t, f.phone)

	for _, call := range []struct {
		tool string
		args object
	}{
		{"create_event", object{"title": "Lost", "starts": "2026-11-26", "today": today}},
		{"update_event", object{"ref": choir["ref"], "title": "Lost"}},
		{"update_event", object{"ref": choir["ref"], "occurrence": "2026-12-02", "title": "Lost"}},
	} {
		fails(t, cs, call.tool, call.args)
	}

	assert.Equal(t, 1, f.count(t, "events"))
	assert.Zero(t, f.count(t, "event_exceptions"))
	assert.Equal(t, want, f.read(t, choir, f.phone), "nothing changes")
	assert.Equal(t, want, use(t, cs, "get_event", object{"ref": choir["ref"]}), "it may still read")
}

func TestAToolCrossesNoUser(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ada, grace := f.signIn(t, "ada"), f.signIn(t, "grace")

	choir := f.add(t, `{"title":"Choir","area":"orchard","starts":"2026-11-25T18:00","repeats":"weekly"}`, ada)
	meeting := f.add(t, `{"title":"Meeting","area":"garden","starts":"2026-11-25T18:00"}`, grace)
	want, theirMeeting := f.read(t, choir, f.phone), f.read(t, meeting, grace)

	theirs := f.client(t, f.grace)
	span := object{"from": "2026-11-25", "to": "2026-11-25"}

	got := objects(use(t, theirs, "list_events", span)["occurrences"])
	require.Len(t, got, 1)
	assert.Equal(t, []any{"Meeting", []any{}}, []any{got[0]["title"], got[0]["overlaps"]}, "her list holds her own, which meets none of ada's")

	for _, call := range []struct {
		tool string
		args object
	}{
		{"get_event", object{"ref": choir["ref"]}},
		{"get_event", object{"ref": choir["ref"], "occurrence": "2026-12-02"}},
		{"list_events", object{"from": "2026-11-25", "to": "2026-11-25", "area": "orchard"}},
		{"update_event", object{"ref": choir["ref"], "occurrence": "2026-12-02", "title": "Mine now"}},
		{"create_event", object{"title": "Picking", "area": "orchard", "starts": "2026-11-26", "today": today}},
	} {
		fails(t, theirs, call.tool, call.args)
	}

	code, answer := f.do(t, http.MethodPatch, path(choir), `{"title":"Mine now"}`, grace)
	assert.Equal(t, refused(t, http.StatusNotFound, code, answer), fails(t, theirs, "update_event", object{"ref": choir["ref"], "title": "Mine now"}),
		"the line of an event that is not there")

	picking := use(t, theirs, "create_event", object{"title": "Picking", "area": "garden", "starts": "2026-11-26", "today": today})
	assert.Equal(t, []any{"Picking"}, values(f.occurrences(t, "from=2026-11-26&to=2026-11-26", grace), "title"), "in her own Garden")
	assert.Empty(t, f.occurrences(t, "from=2026-11-26&to=2026-11-26", f.phone), "and not in ada's")

	mine := f.client(t, f.phone)
	assert.Equal(t, []any{"Choir"}, titles(use(t, mine, "list_events", span)["occurrences"]))
	fails(t, mine, "get_event", object{"ref": meeting["ref"]})

	for _, ref := range []any{meeting["ref"], picking["ref"]} {
		fails(t, f.client(t, f.laptop), "update_event", object{"ref": ref, "title": "Mine now"})
	}

	assert.Equal(t, want, f.read(t, choir, f.phone), "nothing of ada's changes")
	assert.Equal(t, theirMeeting, f.read(t, meeting, grace), "nor of grace's")
	assert.Zero(t, f.count(t, "event_exceptions"))
}
