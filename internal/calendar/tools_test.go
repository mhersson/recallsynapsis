package calendar_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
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

	assert.ElementsMatch(t, slices.Concat(others, []string{"list_events", "get_event"}), names())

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

	whole := use(t, cs, "get_event", object{"ref": standup["ref"]})
	assert.Equal(t, f.read(t, standup, f.phone), whole)
	assert.Equal(t, []any{"2026-11-23", "daily", float64(10), "2026-11-24", "2026-12-02", []any{}},
		[]any{whole["occurrence"], whole["repeats"], whole["times"], whole["next"], whole["last"], whole["overlaps"]},
		"a series from its first day, with its rule, next and last, and no overlaps")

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

func TestAToolCrossesNoUser(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ada, grace := f.signIn(t, "ada"), f.signIn(t, "grace")

	choir := f.add(t, `{"title":"Choir","area":"orchard","starts":"2026-11-25T18:00","repeats":"weekly"}`, ada)
	meeting := f.add(t, `{"title":"Meeting","area":"garden","starts":"2026-11-25T18:00"}`, grace)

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
	} {
		fails(t, theirs, call.tool, call.args)
	}

	mine := f.client(t, f.phone)
	assert.Equal(t, []any{"Choir"}, titles(use(t, mine, "list_events", span)["occurrences"]))
	fails(t, mine, "get_event", object{"ref": meeting["ref"]})
}
