package notes_test

import (
	"maps"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tagsOf is what GET /api/notes/tags answers to query, as tag counts.
func (f *fixture) tagsOf(t *testing.T, query string) map[string]float64 {
	t.Helper()

	code, got := f.do(t, http.MethodGet, "/api/notes/tags"+query, "", f.phone)
	require.Equal(t, http.StatusOK, code, got)

	out := map[string]float64{}
	for _, tag := range got["tags"].([]any) {
		out[tag.(object)["tag"].(string)] = tag.(object)["count"].(float64)
	}

	return out
}

func TestArchivingPutsANoteAndAnIdeaAwayAndRestoringBringsThemBack(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	session := f.signIn(t, "ada")

	seeds := f.create(t, `{"title":"Seeds","area":"garden","tags":["spring"]}`, f.laptop)
	beds := f.create(t, `{"title":"Beds","body":"Raised beds of larch","area":"garden","tags":["spring","høst"]}`, f.laptop)
	plums := f.create(t, `{"title":"Plums","body":"A plum tree by the fence","area":"garden","kind":"idea","tags":["frukt"]}`, f.laptop)
	plumber := f.create(t, `{"title":"Plumber","inbox":true}`, f.laptop)

	f.attach(t, beds, "beds.txt", "text/plain", []byte("Two by four"), session)
	seeds = f.change(t, seeds, links(1, beds["ref"], plums["ref"]), f.laptop)
	beds = f.change(t, f.read(t, beds, f.phone), links(1, seeds["ref"]), f.laptop)
	plums, plumber = f.read(t, plums, f.phone), f.read(t, plumber, f.phone)

	assert.Nil(t, beds["archived_at"], "null unless the note is archived")

	archived := map[string]object{}

	for _, n := range []object{beds, plums, plumber} {
		got := f.trash(t, n, "/archive", f.laptop)
		require.NotNil(t, got["archived_at"])

		want := maps.Clone(n)
		want["archived_at"] = got["archived_at"]
		assert.Equal(t, want, got, "archiving changes nothing else: no revision, source, time of change, links or files")
		assert.Equal(t, got, f.trash(t, n, "/archive", f.desk), "archiving an archived note changes nothing")

		archived[n["title"].(string)] = got
	}

	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"", []string{"Seeds"}},
		{"?inbox=true", []string{}},
		{"?inbox=false&area=garden&kind=note", []string{"Seeds"}},
		{"?inbox=false&kind=idea", []string{}},
		{"?tag=spring", []string{"Seeds"}},
		{"?archived=false", []string{"Seeds"}},
		{"?archived=true", []string{"Plumber", "Plums", "Beds"}},
		{"?archived=true&kind=idea", []string{"Plums"}},
		{"?archived=true&inbox=true", []string{"Plumber"}},
		{"?archived=true&area=garden&tag=spring", []string{"Beds"}},
		{"?trashed=true", []string{}},
	} {
		listed, total := f.titles(t, tt.query, f.phone)
		assert.Equal(t, tt.want, listed, tt.query)
		assert.Equal(t, len(tt.want), total, tt.query)
	}

	assert.Equal(t, map[string]float64{"spring": 1}, f.tagsOf(t, ""), "an archived note's tags are counted in the archive alone")
	assert.Equal(t, map[string]float64{"spring": 1, "høst": 1, "frukt": 1}, f.tagsOf(t, "?archived=true"))

	for text, want := range map[string]object{"larch": archived["Beds"], "høst": archived["Beds"], "plum tree": archived["Plums"], "frukt": archived["Plums"]} {
		hits := f.hits(t, text, "", f.phone)
		require.Len(t, hits, 1, text)
		assert.Equal(t, object{"ref": want["ref"], "state": "archived"}, pick(hits[0], "ref", "state"), "found by its text and its tags: %s", text)
	}

	assert.Equal(t, []any{linkTo(beds, "note", "archived", "Beds"), linkTo(plums, "idea", "archived", "Plums")}, f.read(t, seeds, f.phone)["links"],
		"a link to an archived note leads there, and says so")
	assert.Equal(t, []any{linkTo(beds, "note", "archived", "Beds")}, f.read(t, seeds, f.phone)["linked_from"])

	kept := f.read(t, beds, f.phone)
	assert.Equal(t, []any{linkTo(seeds, "note", "filed", "Seeds")}, kept["links"], "an archived note keeps its links")
	assert.Equal(t, []any{linkTo(seeds, "note", "filed", "Seeds")}, kept["linked_from"])
	assert.Len(t, kept["files"], 1, "and its files")
	assert.Equal(t, []string{"2 laptop <nil>", "1 laptop <nil>"}, f.history(t, beds, f.phone), "and its history, with no revision of its own")

	mended := f.change(t, kept, `{"append":"Larch lasts"}`, f.laptop)
	assert.Equal(t, kept["archived_at"], mended["archived_at"], "an archived note is changed and stays archived")

	for _, n := range []object{beds, plums, plumber} {
		restored := f.trash(t, n, "/unarchive", f.laptop)
		assert.Nil(t, restored["archived_at"])
		assert.Equal(t, restored, f.trash(t, n, "/unarchive", f.desk), "restoring a note outside the archive changes nothing")
	}

	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"?inbox=true", []string{"Plumber"}},
		{"?inbox=false&area=garden&kind=note", []string{"Beds", "Seeds"}},
		{"?inbox=false&kind=idea", []string{"Plums"}},
		{"?archived=true", []string{}},
	} {
		listed, total := f.titles(t, tt.query, f.phone)
		assert.Equal(t, tt.want, listed, "each is back in its list: %s", tt.query)
		assert.Equal(t, len(tt.want), total, tt.query)
	}

	assert.Equal(t, map[string]float64{"spring": 2, "høst": 1, "frukt": 1}, f.tagsOf(t, ""))
	assert.Equal(t, object{"ref": plums["ref"], "state": "filed"}, pick(f.hits(t, "frukt", "", f.phone)[0], "ref", "state"))
	assert.Equal(t, []any{linkTo(beds, "note", "filed", "Beds"), linkTo(plums, "idea", "filed", "Plums")}, f.read(t, seeds, f.phone)["links"])

	for _, to := range []string{"/archive", "/unarchive"} {
		code, got := f.do(t, http.MethodPost, path(seeds)+to, "", f.phone)
		refused(t, http.StatusForbidden, code, got)

		code, got = f.do(t, http.MethodPost, path(seeds)+to, "", f.grace)
		refused(t, http.StatusNotFound, code, got)

		code, got = f.do(t, http.MethodPost, "/api/notes/9999"+to, "", f.laptop)
		refused(t, http.StatusNotFound, code, got)
	}

	assert.Nil(t, f.read(t, seeds, f.phone)["archived_at"], "the refused tries changed nothing")
}

func TestTheArchiveAndTheTrashAreApart(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	beds := f.create(t, `{"title":"Beds"}`, f.laptop)
	seeds := f.create(t, `{"title":"Seeds"}`, f.laptop)

	archived := f.trash(t, beds, "/archive", f.laptop)
	trashed := f.trash(t, beds, "/trash", f.laptop)
	assert.Equal(t, archived["archived_at"], trashed["archived_at"], "an archived note goes to the trash as it is")

	f.trash(t, seeds, "/trash", f.laptop)

	listed, _ := f.titles(t, "?trashed=true", f.phone)
	assert.Equal(t, []string{"Seeds", "Beds"}, listed, "the trash holds archived notes and the rest alike")

	listed, _ = f.titles(t, "?archived=true", f.phone)
	assert.Equal(t, []string{}, listed, "and the archive none of the trash")

	for _, n := range []object{beds, seeds} {
		for _, to := range []string{"/archive", "/unarchive"} {
			code, got := f.do(t, http.MethodPost, path(n)+to, "", f.laptop)
			refused(t, http.StatusConflict, code, got)
		}
	}

	f.trash(t, beds, "/restore", f.laptop)
	f.trash(t, seeds, "/restore", f.laptop)

	listed, _ = f.titles(t, "?archived=true", f.phone)
	assert.Equal(t, []string{"Beds"}, listed, "restored from the trash, an archived note is back in the archive")

	listed, _ = f.titles(t, "", f.phone)
	assert.Equal(t, []string{"Seeds"}, listed)

	for _, target := range []string{"/api/notes?archived=yes", "/api/notes?archived=true&trashed=true", "/api/notes/tags?archived=yes"} {
		code, got := f.do(t, http.MethodGet, target, "", f.phone)
		refused(t, http.StatusBadRequest, code, got)
	}
}

func TestTheToolsArchiveANoteAndBringItBack(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	cs := f.client(t, f.laptop)
	plan := use(t, cs, "create_note", object{"text": "Gammel plan", "kind": "idea", "area": "garden"})
	capture := use(t, cs, "create_note", object{"text": "Ring rørleggeren"})

	archived := use(t, cs, "archive_note", object{"ref": plan["ref"]})
	require.NotNil(t, archived["archived_at"])
	assert.Equal(t, listed(f.read(t, plan, f.phone)), archived, "it gives the note as a list gives it")

	use(t, cs, "archive_note", object{"ref": capture["ref"]})

	assert.Equal(t, object{"notes": []any{}, "total": float64(0)}, use(t, cs, "list_notes", nil))

	got := use(t, cs, "list_notes", object{"archived": true, "kind": "idea"})
	assert.Equal(t, object{"notes": []any{archived}, "total": float64(1)}, got)

	assert.Equal(t, archived["archived_at"], use(t, cs, "get_note", object{"ref": plan["ref"]})["archived_at"], "get_note still reads it")

	back := use(t, cs, "unarchive_note", object{"ref": capture["ref"]})
	assert.Nil(t, back["archived_at"])
	assert.Equal(t, true, back["inbox"])
	assert.Equal(t, object{"notes": []any{back}, "total": float64(1)}, use(t, cs, "list_notes", object{"inbox": true}),
		"a capture comes back to the inbox")

	f.trash(t, plan, "/trash", f.laptop)

	code, got := f.do(t, http.MethodGet, path(plan), "", f.grace)
	require.Equal(t, http.StatusNotFound, code, got)

	for _, tool := range []string{"archive_note", "unarchive_note"} {
		assert.Equal(t, got["error"], fails(t, cs, tool, object{"ref": plan["ref"]}), "no tool finds a note in the trash: %s", tool)
	}
}
