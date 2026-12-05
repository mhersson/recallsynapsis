package calendar_test

import (
	"bytes"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mhersson/recallsynapsis/internal/calendar"
	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// hits are the hits of GET /api/search for text, within area unless it is
// empty, by the module whose group they are in.
func (f *fixture) hits(t *testing.T, text, area, auth string) map[string][]object {
	t.Helper()

	q := url.Values{"q": {text}}
	if area != "" {
		q.Set("area", area)
	}

	code, got := f.do(t, http.MethodGet, "/api/search?"+q.Encode(), "", auth)
	require.Equal(t, http.StatusOK, code, got)

	out := map[string][]object{}
	for _, g := range objects(got["groups"]) {
		out[g["module"].(string)] = objects(g["hits"])
	}

	return out
}

// found are the titles of ada's events that text finds within area, or in
// every area when it is empty, in their order.
func (f *fixture) found(t *testing.T, text, area string) []string {
	t.Helper()

	out := []string{}
	for _, h := range f.hits(t, text, area, f.phone)["calendar"] {
		out = append(out, h["title"].(string))
	}

	return out
}

// indexes reports whether a block of the search index holds the bytes of text.
func (f *fixture) indexes(t *testing.T, text string) bool {
	t.Helper()

	rows, err := f.store.QueryContext(t.Context(), `SELECT block FROM events_fts_data`)
	require.NoError(t, err)

	defer rows.Close()

	found := false

	for rows.Next() {
		var block []byte
		require.NoError(t, rows.Scan(&block))

		found = found || bytes.Contains(block, []byte(text))
	}

	require.NoError(t, rows.Err())

	return found
}

func TestSearchFindsEveryWordOfATitleADescriptionOrWhere(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	f.add(t, `{"title":"Tannlegetime","description":"Ta med kortet.","where":"Storgata 1","starts":"2026-11-26T09:30"}`, web)
	f.add(t, `{"title":"Hagemøtet","description":"Om frukttrærne.","where":"Kolonihagen","area":"garden","starts":"2026-11-28"}`, web)
	f.add(t, `{"title":"Beskjæring","description":"Before the sap rises.","area":"orchard","starts":"2027-02-20"}`, web)

	for _, tt := range []struct {
		text, area string
		want       []string
	}{
		{"tannlege", "", []string{"Tannlegetime"}},
		{"TANNLEGE", "", []string{"Tannlegetime"}},
		{"kortet", "", []string{"Tannlegetime"}},
		{"storgata", "", []string{"Tannlegetime"}},
		{"KOLONIHAGEN", "", []string{"Hagemøtet"}},
		{"frukt hage", "", []string{"Hagemøtet"}},
		{"ta", "", []string{"Tannlegetime"}},
		{"sap ri", "", []string{"Beskjæring"}},
		{"tannlege hagemøtet", "", []string{}},
		{"  ", "", []string{}},
		{"hagemøtet", "garden", []string{"Hagemøtet"}},
		{"hagemøtet", "Orchard", []string{}},
		{"sap", "orchard", []string{"Beskjæring"}},
		{"ta", "personal", []string{"Tannlegetime"}},
		{"ta", "garden", []string{}},
	} {
		assert.Equal(t, tt.want, f.found(t, tt.text, tt.area), "%q in %q", tt.text, tt.area)
	}
}

func TestAHitShowsItsEvent(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	dentist := f.add(t, `{"title":"Dentist","description":"Ask about the crown.","where":"Storgata 1","area":"garden","starts":"2026-11-26T09:30"}`,
		web)
	market := f.add(t, `{"title":"Market","where":"Storgata 1","starts":"2026-11-30"}`, web)

	code, got := f.do(t, http.MethodPost, "/api/notes", `{"title":"Storgata","area":"garden"}`, f.laptop)
	require.Equal(t, http.StatusCreated, code, got)

	groups := f.hits(t, "storgata", "", f.phone)
	assert.Len(t, groups["notes"], 1, "beside the notes' hits")

	hit := func(e object, snippet string) object {
		return object{
			"ref": e["ref"], "kind": "event", "state": "", "title": e["title"], "snippet": snippet, "area": e["area"],
			"changed_at": e["changed_at"],
		}
	}

	assert.ElementsMatch(t, []object{hit(dentist, "Ask about the crown."), hit(market, "")}, groups["calendar"],
		"each with its title, and its description as the snippet")
}

func TestSearchFollowsEveryWrite(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	dentist := f.add(t, `{"title":"Dentist","description":"Ask about the crown.","where":"Storgata 1","starts":"2026-11-26T09:30"}`, web)

	f.change(t, dentist, `{"title":"Optician","description":"New glasses.","where":"Kirkegata 2"}`, web)

	for _, tt := range []struct {
		text string
		want []string
	}{
		{"dentist", []string{}},
		{"crown", []string{}},
		{"storgata", []string{}},
		{"optician", []string{"Optician"}},
		{"glasses", []string{"Optician"}},
		{"kirkegata", []string{"Optician"}},
	} {
		assert.Equal(t, tt.want, f.found(t, tt.text, ""), "a changed event is found by its new words alone: %q", tt.text)
	}

	// Each trigram looked for starts with a letter no other term of the index
	// does, so FTS5's prefix compression leaves it whole in a block.
	secret := f.add(t, `{"title":"Kode qxjqxj","description":"zvkzvk","where":"ymfymf","starts":"2026-11-27"}`, web)
	indexed := f.count(t, "events_fts")

	for _, text := range []string{"qxj", "zvk", "ymf"} {
		require.True(t, f.indexes(t, text), "the index holds the text of an event: %s", text)
	}

	code, got := f.do(t, http.MethodDelete, path(secret), "", web)
	require.Equal(t, http.StatusNoContent, code, got)
	assert.Equal(t, indexed-1, f.count(t, "events_fts"), "a deleted event leaves the index")

	for _, text := range []string{"qxj", "zvk", "ymf"} {
		assert.False(t, f.indexes(t, text), "with nothing of its text left in it: %s", text)
	}

	assert.Equal(t, []string{}, f.found(t, "qxjqxj", ""))
	assert.Equal(t, []string{}, f.found(t, "qx", ""), "nor by a word too short for the index")
	assert.Equal(t, []string{"Optician"}, f.found(t, "optician", ""))
}

func TestEventsMadeBeforeTheIndexAreFound(t *testing.T) {
	t.Parallel()

	f := newDatabase(t)
	first := calendar.New(module.Deps{}).Migrations[0]
	first.Owner = "calendar"
	require.NoError(t, f.store.Migrate(t.Context(), []store.Migration{first}))

	_, err := f.store.ExecContext(t.Context(), `INSERT INTO events (id, user_id, area_id, uid, title, description, location, starts, ends,
		zone, created_at, changed_at, changed_by) VALUES
		(1, ?1, ?2, 'a', 'Dentist', 'Ask about the crown.', 'Storgata 1', '2026-11-26T09:30', '2026-11-26T10:30', 'Europe/Helsinki', 1, 1, 'web'),
		(2, ?1, ?2, 'b', 'Market', '', '', '2026-11-30', '2026-11-30', 'Europe/Helsinki', 2, 2, 'web')`, f.users["ada"], f.areas["garden"])
	require.NoError(t, err)

	f.load(t, object{"enabled": true})

	for _, tt := range []struct {
		text string
		want []string
	}{
		{"dentist", []string{"Dentist"}},
		{"crown", []string{"Dentist"}},
		{"storgata", []string{"Dentist"}},
		{"market", []string{"Market"}},
		{"ma", []string{"Market"}},
	} {
		assert.Equal(t, tt.want, f.found(t, tt.text, ""), "%q", tt.text)
	}

	f.change(t, object{"id": 1}, `{"description":"Ask about the bridge."}`, f.signIn(t, "ada"))
	assert.Equal(t, []string{}, f.found(t, "crown", ""), "its row in the index is replaced, not doubled")
	assert.Equal(t, []string{"Dentist"}, f.found(t, "bridge", ""))
	assert.Equal(t, 2, f.count(t, "events_fts"))
}
