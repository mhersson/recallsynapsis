// Package notes keeps each user's notes and ideas: each in one of the user's
// areas, with its tags, its links to the items of any module, the inbox flag
// of a capture that waits to be filed, its attached files, and its history: a
// revision written by every change, any of which can be restored. It searches
// them through an index of their title, body and tags. An archived note is in
// no list but the archive's, and still found by search and links. A note in
// the trash is found by no search and no link, and kept unchanged until it is
// restored or deleted for good. It owns the tables notes, note_tags,
// note_revisions, note_links, notes_fts and note_files, and keeps the contents
// of the files under files/ in the data directory, once each, by their SHA-256.
package notes

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// migrations make the module's schema. A note's id is AUTOINCREMENT, so a
// note deleted for good never gives its id to another, and a link to it never
// leads to another note. The index keeps no copy of the text, which a hit
// reads from the note, and its trigrams let a word find part of a compound. An
// attachment's id is AUTOINCREMENT too: the browser keeps a file by its
// address for good, so an id never comes to name another file.
var migrations = []store.Migration{{Version: 1, SQL: `
CREATE TABLE notes (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	area_id    INTEGER NOT NULL REFERENCES areas (id) ON DELETE CASCADE,
	kind       TEXT NOT NULL CHECK (kind IN ('note', 'idea')),
	title      TEXT NOT NULL,
	body       TEXT NOT NULL,
	inbox      INTEGER NOT NULL,
	revision   INTEGER NOT NULL,
	source     TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	changed_at INTEGER NOT NULL,
	trashed_at INTEGER
);

CREATE INDEX notes_changed ON notes (user_id, changed_at);

CREATE TABLE note_tags (
	note_id INTEGER NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
	tag     TEXT NOT NULL,
	PRIMARY KEY (note_id, tag)
) WITHOUT ROWID;

CREATE TABLE note_revisions (
	note_id       INTEGER NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
	revision      INTEGER NOT NULL,
	at            INTEGER NOT NULL,
	source        TEXT NOT NULL,
	said          TEXT NOT NULL DEFAULT '',
	restored_from INTEGER,
	title         TEXT NOT NULL,
	body          TEXT NOT NULL,
	kind          TEXT NOT NULL,
	area_id       INTEGER NOT NULL,
	inbox         INTEGER NOT NULL,
	tags          TEXT NOT NULL,
	links         TEXT NOT NULL DEFAULT '[]',
	PRIMARY KEY (note_id, revision)
);
`}, {Version: 2, SQL: `
CREATE VIRTUAL TABLE notes_fts USING fts5 (title, body, tags, tokenize = 'trigram', content = '', contentless_delete = 1);

INSERT INTO notes_fts (rowid, title, body, tags)
	SELECT id, title, body, coalesce((SELECT group_concat(tag, ' ') FROM note_tags WHERE note_id = notes.id), '') FROM notes;

CREATE TRIGGER notes_fts_delete AFTER DELETE ON notes BEGIN
	DELETE FROM notes_fts WHERE rowid = old.id;
END;

CREATE TABLE note_links (
	note_id INTEGER NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
	ref     TEXT NOT NULL,
	PRIMARY KEY (note_id, ref)
);

CREATE INDEX note_links_ref ON note_links (ref);
`}, {Version: 3, SQL: `
CREATE TABLE note_files (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	note_id INTEGER NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
	name    TEXT NOT NULL,
	type    TEXT NOT NULL,
	size    INTEGER NOT NULL,
	sha256  TEXT NOT NULL
);

CREATE INDEX note_files_note ON note_files (note_id);

CREATE INDEX note_files_sha256 ON note_files (sha256);
`}, {Version: 4, SQL: `
ALTER TABLE notes ADD COLUMN archived_at INTEGER;
`}}

const (
	name = "notes"

	maxTitle     = 200
	maxTag       = 40
	defaultLimit = 50
	maxLimit     = 500
)

var (
	kinds    = []string{"note", "idea"}
	errKind  = fmt.Errorf(`a kind is "note" or "idea": %w`, store.ErrInvalid)
	errLimit = fmt.Errorf("limit is 1 to %d: %w", maxLimit, store.ErrInvalid)

	errTrashed = fmt.Errorf("the note is in the trash, and is restored before it is changed: %w", store.ErrConflict)
)

// settings are the module's keys of [modules.notes] beside enabled.
type settings struct {
	CaptureMaxChars int   `toml:"capture_max_chars"`
	FileMaxMiB      int64 `toml:"file_max_mib"`
}

// Check refuses a cap on a tool's text under 1 character, and one on a file under 1 MiB.
func (s *settings) Check() error {
	switch {
	case s.CaptureMaxChars < 1:
		return fmt.Errorf("capture_max_chars: %d is not at least 1", s.CaptureMaxChars)
	case s.FileMaxMiB < 1:
		return fmt.Errorf("file_max_mib: %d is not at least 1", s.FileMaxMiB)
	}

	return nil
}

type notes struct {
	module.Deps
	settings *settings
	// files is held from putting an upload's contents in files/ to the commit
	// that names them, and from removing attachments to removing the contents
	// they leave unnamed.
	files *sync.Mutex
}

// New builds the notes module.
func New(d module.Deps) module.Module {
	n := notes{Deps: d, settings: &settings{CaptureMaxChars: 4000, FileMaxMiB: 15}, files: new(sync.Mutex)}

	return module.Module{
		Name:       name,
		Settings:   n.settings,
		Migrations: migrations,
		Search:     n.search,
		Resolve:    n.resolve,
		LinksTo:    n.linksTo,
		Tools:      n.tools(),
		Routes: []module.Route{
			{Pattern: "GET /api/notes", Access: module.Read, Serve: n.serveList},
			{Pattern: "POST /api/notes", Access: module.Write, Serve: n.serveCreate},
			{Pattern: "GET /api/notes/tags", Access: module.Read, Serve: n.serveTags},
			{Pattern: "GET /api/notes/limits", Access: module.Read, Serve: n.serveLimits},
			{Pattern: "GET /api/notes/{id}", Access: module.Read, Serve: n.serveGet},
			{Pattern: "PATCH /api/notes/{id}", Access: module.Write, Serve: n.serveChange},
			{Pattern: "POST /api/notes/{id}/trash", Access: module.Write, Serve: n.servePut(n.trash, true)},
			{Pattern: "POST /api/notes/{id}/restore", Access: module.Write, Serve: n.servePut(n.trash, false)},
			{Pattern: "POST /api/notes/{id}/archive", Access: module.Write, Serve: n.servePut(n.archive, true)},
			{Pattern: "POST /api/notes/{id}/unarchive", Access: module.Write, Serve: n.servePut(n.archive, false)},
			{Pattern: "DELETE /api/notes/{id}", Access: module.Owner, Serve: n.serveDelete},
			{Pattern: "DELETE /api/notes/trash", Access: module.Owner, Serve: n.serveEmpty},
			{Pattern: "GET /api/notes/{id}/revisions", Access: module.Read, Serve: n.serveHistory},
			{Pattern: "GET /api/notes/{id}/revisions/{revision}", Access: module.Read, Serve: n.serveRevision},
			{Pattern: "POST /api/notes/{id}/revisions/{revision}/restore", Access: module.Write, Serve: n.serveRestoreRevision},
			{Pattern: "POST /api/notes/{id}/files", Access: module.Owner, Serve: n.serveAttach},
			{Pattern: "GET /api/notes/{id}/files/{file}", Access: module.Owner, Serve: n.serveFile},
			{Pattern: "DELETE /api/notes/{id}/files/{file}", Access: module.Owner, Serve: n.serveDetach},
		},
	}
}

// row is a note as a list gives it.
type row struct {
	ID         int64      `json:"id"`
	Ref        module.Ref `json:"ref"`
	Area       string     `json:"area"` // its slug
	Kind       string     `json:"kind"`
	Title      string     `json:"title"`
	Excerpt    string     `json:"excerpt"` // the first 200 characters of the body
	Inbox      bool       `json:"inbox"`
	Tags       []string   `json:"tags"`
	FileCount  int        `json:"file_count"`
	Revision   int64      `json:"revision"`
	Source     string     `json:"source"` // that of the last change
	CreatedAt  time.Time  `json:"created_at"`
	ChangedAt  time.Time  `json:"changed_at"`
	TrashedAt  *time.Time `json:"trashed_at"`  // null unless the note is in the trash
	ArchivedAt *time.Time `json:"archived_at"` // null unless the note is archived
}

// note is a note in full, with its links, the items that link to it and its files.
type note struct {
	row
	Body       string        `json:"body"`
	Said       string        `json:"said"` // what its first revision carries
	Links      []module.Item `json:"links"`
	LinkedFrom []module.Item `json:"linked_from"`
	Files      []file        `json:"files"` // in the order they were attached
}

// entry is a revision as the history lists it.
type entry struct {
	Revision     int64     `json:"revision"`
	At           time.Time `json:"at"`
	Source       string    `json:"source"`
	Said         string    `json:"said"`
	RestoredFrom *int64    `json:"restored_from"` // the revision a restore brought back, else null
}

// version is a revision in full: the note as that change left it.
type version struct {
	entry
	Title string       `json:"title"`
	Body  string       `json:"body"`
	Kind  string       `json:"kind"`
	Area  string       `json:"area"` // its slug
	Inbox bool         `json:"inbox"`
	Tags  []string     `json:"tags"`
	Links []module.Ref `json:"links"`
}

// draft is a new note: of kind note unless it says, in the personal area
// unless it names another, as a slug or a name. Said comes through a tool
// alone, so REST refuses it.
type draft struct {
	Title string   `json:"title"`
	Body  string   `json:"body"`
	Kind  string   `json:"kind"`
	Area  string   `json:"area"`
	Tags  []string `json:"tags"`
	Inbox bool     `json:"inbox"`
	Said  string   `json:"-"` // the owner's own words, kept on the first revision
}

// change is what a change sets; a nil field stays as it is. Revision is the
// one the change was made from, which one that only appends need not name.
// It is only decoded: omitempty makes each field optional in update_note's schema.
type change struct {
	Revision *int64        `json:"revision,omitempty"`
	Title    *string       `json:"title,omitempty"`
	Body     *string       `json:"body,omitempty"`
	Append   *string       `json:"append,omitempty"` // added to the end of the body, as a paragraph of its own
	Kind     *string       `json:"kind,omitempty"`
	Area     *string       `json:"area,omitempty"`
	Tags     *[]string     `json:"tags,omitempty"`
	Links    *[]module.Ref `json:"links,omitempty"`
	Inbox    *bool         `json:"inbox,omitempty"`
}

// filter is what a list asks for; a zero field asks for nothing.
type filter struct {
	area     string // a slug or a name
	kind     string
	inbox    *bool
	tag      string
	trashed  bool // the trash alone, else none of it
	archived bool // the archive outside the trash alone, else none of it
	limit    int  // defaultLimit when 0
}

// page is what a list gives: its notes, and how many it was asked for in all.
type page struct {
	Notes []row `json:"notes"`
	Total int   `json:"total"`
}

type tagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// fields are what a person or a client sets of a note.
type fields struct {
	title, body, kind string
	area              int64
	inbox             bool
}

// check refuses fields no note may hold.
func (f fields) check() error {
	switch {
	case utf8.RuneCountInString(f.title) > maxTitle || strings.ContainsFunc(f.title, unicode.IsControl):
		return fmt.Errorf("a title is at most %d characters, with no control characters: %w", maxTitle, store.ErrInvalid)
	case !slices.Contains(kinds, f.kind):
		return errKind
	case f.title == "" && strings.TrimSpace(f.body) == "":
		return fmt.Errorf("a note has a title or a body: %w", store.ErrInvalid)
	}

	return nil
}

// columns are a row's, in the order scanRow reads them.
const columns = `id, area_id, kind, title, substr(body, 1, 200), inbox, revision, source, created_at, changed_at, trashed_at, archived_at,
	coalesce((SELECT group_concat(tag, ' ' ORDER BY tag) FROM note_tags WHERE note_id = notes.id), ''),
	(SELECT count(*) FROM note_files WHERE note_id = notes.id)`

// snapshot writes the revision of the note ?1 as it now stands, restored from
// the revision ?2 or from none when it is null, with ?3 as its said.
const snapshot = `INSERT INTO note_revisions (note_id, revision, at, source, said, restored_from, title, body, kind, area_id, inbox, tags, links)
	SELECT id, revision, changed_at, source, ?3, ?2, title, body, kind, area_id, inbox,
		(SELECT json_group_array(tag ORDER BY tag) FROM note_tags WHERE note_id = ?1), ` + linkList + `
	FROM notes WHERE id = ?1`

// linkList is the JSON list of a note's links in the order given: a change
// that gives them writes them all anew, each with a rowid above the rest.
const linkList = `(SELECT json_group_array(ref ORDER BY note_links.rowid) FROM note_links WHERE note_id = notes.id)`

const (
	// index writes the note ?1 into the search index as it now stands.
	index = `REPLACE INTO notes_fts (rowid, title, body, tags)
		SELECT id, title, body, coalesce((SELECT group_concat(tag, ' ') FROM note_tags WHERE note_id = ?1), '') FROM notes WHERE id = ?1`
	// purge rewrites the search index whole. A delete only marks a note's
	// rows in it, whose text a backup would copy until a merge drops them.
	purge = `INSERT INTO notes_fts (notes_fts) VALUES ('optimize')`
)

const (
	// entryColumns are an entry's, in the order scanEntry reads them.
	entryColumns = `r.revision, r.at, r.source, r.said, r.restored_from`
	// revisions is the FROM and WHERE of one note's revisions, binding the
	// user's id and then the note's; a query may add to the WHERE.
	revisions = `note_revisions r JOIN notes ON notes.id = r.note_id WHERE notes.user_id = ? AND r.note_id = ?`
)

// scanRow reads a row of columns, and extra after it, naming its area by
// its slug in slugs.
func scanRow(sc interface{ Scan(dest ...any) error }, slugs map[int64]string, extra ...any) (row, error) {
	var (
		r                      row
		area, created, changed int64
		trashed, archived      sql.NullInt64
		tags                   string
	)

	err := sc.Scan(append([]any{
		&r.ID, &area, &r.Kind, &r.Title, &r.Excerpt, &r.Inbox, &r.Revision, &r.Source,
		&created, &changed, &trashed, &archived, &tags, &r.FileCount,
	}, extra...)...)
	if err != nil {
		return row{}, err
	}

	// Each note is in an area of its user, so a note outside them is another user's.
	slug, ok := slugs[area]
	if !ok {
		return row{}, fmt.Errorf("note %d is in no area of the caller", r.ID)
	}

	// A tag has no spaces, so the space that joins them parts them again.
	r.Ref, r.Area, r.Tags = module.NewRef(name, r.ID), slug, strings.Fields(tags)
	r.CreatedAt, r.ChangedAt = time.UnixMilli(created).UTC(), time.UnixMilli(changed).UTC()

	if trashed.Valid {
		r.TrashedAt = new(time.UnixMilli(trashed.Int64).UTC())
	}

	if archived.Valid {
		r.ArchivedAt = new(time.UnixMilli(archived.Int64).UTC())
	}

	return r, nil
}

// scanEntry reads an entry of entryColumns, and extra after it.
func scanEntry(sc interface{ Scan(dest ...any) error }, extra ...any) (entry, error) {
	var (
		e  entry
		at int64
	)

	if err := sc.Scan(append([]any{&e.Revision, &at, &e.Source, &e.Said, &e.RestoredFrom}, extra...)...); err != nil {
		return entry{}, err
	}

	e.At = time.UnixMilli(at).UTC()

	return e, nil
}

// places gives the slug of each area of the user by its id, and the id of
// their personal area.
func (n notes) places(ctx context.Context, userID int64) (map[int64]string, int64, error) {
	areas, err := n.Areas(ctx, userID)
	if err != nil {
		return nil, 0, err
	}

	var (
		slugs    = make(map[int64]string, len(areas))
		personal int64
	)

	for _, a := range areas {
		slugs[a.ID] = a.Slug
		if a.Kind == "personal" {
			personal = a.ID
		}
	}

	return slugs, personal, nil
}

// get gives the caller's note with the id.
func (n notes) get(ctx context.Context, id int64) (note, error) {
	c, _ := module.CallerFrom(ctx)

	slugs, _, err := n.places(ctx, c.UserID)
	if err != nil {
		return note{}, err
	}

	return n.read(ctx, slugs, c.UserID, id)
}

// read gives the user's note with the id in full, its links and the items
// that link to it each as the core resolves it for the caller.
func (n notes) read(ctx context.Context, slugs map[int64]string, userID, id int64) (note, error) {
	var (
		out          note
		links, files string
		err          error
	)

	out.row, err = scanRow(n.Store.QueryRowContext(ctx, `SELECT `+columns+`, body,
		(SELECT said FROM note_revisions WHERE note_id = notes.id AND revision = 1), `+linkList+`, `+fileList+`
		FROM notes WHERE user_id = ? AND id = ?`, userID, id), slugs, &out.Body, &out.Said, &links, &files)
	if errors.Is(err, sql.ErrNoRows) {
		return note{}, fmt.Errorf("note %d: %w", id, store.ErrNotFound)
	}

	if err != nil {
		return note{}, fmt.Errorf("notes: read: %w", err)
	}

	var refs []module.Ref
	if err := json.Unmarshal([]byte(links), &refs); err != nil {
		return note{}, fmt.Errorf("notes: read: %w", err)
	}

	if err := json.Unmarshal([]byte(files), &out.Files); err != nil {
		return note{}, fmt.Errorf("notes: read: %w", err)
	}

	from, err := n.LinksTo(ctx, out.Ref)
	if err != nil {
		return note{}, err
	}

	if out.Links, err = n.Items(ctx, refs); err != nil {
		return note{}, err
	}

	if out.LinkedFrom, err = n.Items(ctx, from); err != nil {
		return note{}, err
	}

	return out, nil
}

// resolve gives the caller's note with the id as a link shows it. A note in
// the trash is ErrNotFound, as an absent one and another user's are.
func (n notes) resolve(ctx context.Context, id int64) (module.Item, error) {
	c, _ := module.CallerFrom(ctx)

	var (
		it              module.Item
		title, body     string
		inbox, archived bool
	)

	err := n.Store.QueryRowContext(ctx, `SELECT kind, title, body, inbox, archived_at IS NOT NULL FROM notes
		WHERE user_id = ? AND id = ? AND trashed_at IS NULL`, c.UserID, id).Scan(&it.Kind, &title, &body, &inbox, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		return module.Item{}, fmt.Errorf("note %d: %w", id, store.ErrNotFound)
	}

	if err != nil {
		return module.Item{}, fmt.Errorf("notes: resolve: %w", err)
	}

	it.Title, it.State = label(title, body), state(inbox, archived)

	return it, nil
}

// linksTo gives the caller's notes outside the trash that link to ref, the
// most recently changed first.
func (n notes) linksTo(ctx context.Context, ref module.Ref) ([]module.Ref, error) {
	c, _ := module.CallerFrom(ctx)

	// CROSS JOIN keeps note_links_ref the outer loop: the planner would rather
	// walk every note of the user than sort the few that link.
	rows, err := n.Store.QueryContext(ctx, `SELECT id FROM note_links CROSS JOIN notes ON notes.id = note_id
		WHERE ref = ? AND user_id = ? AND trashed_at IS NULL ORDER BY changed_at DESC, id DESC`, ref, c.UserID)
	if err != nil {
		return nil, fmt.Errorf("notes: links to %s: %w", ref, err)
	}
	defer rows.Close()

	var out []module.Ref

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("notes: links to %s: %w", ref, err)
		}

		out = append(out, module.NewRef(name, id))
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notes: links to %s: %w", ref, err)
	}

	return out, nil
}

// list gives the caller's notes that f asks for, the most recently changed
// first, the archive the most recently archived first or the trash the most
// recently trashed first, and how many there are in all.
func (n notes) list(ctx context.Context, f filter) (page, error) {
	c, _ := module.CallerFrom(ctx)

	if f.limit == 0 {
		f.limit = defaultLimit
	}

	switch {
	case f.limit < 0 || f.limit > maxLimit:
		return page{}, errLimit
	case f.trashed && f.archived:
		return page{}, fmt.Errorf("a list is of the trash or of the archive, not both: %w", store.ErrInvalid)
	}

	if f.kind != "" && !slices.Contains(kinds, f.kind) {
		return page{}, errKind
	}

	var area int64

	if f.area != "" {
		a, err := n.FindArea(ctx, c.UserID, f.area)
		if err != nil {
			return page{}, err
		}

		area = a.ID
	}

	if f.tag != "" {
		var err error
		if f.tag, err = cleanTag(f.tag); err != nil {
			return page{}, err
		}
	}

	slugs, _, err := n.places(ctx, c.UserID)
	if err != nil {
		return page{}, err
	}

	// The window counts every row the query matches, before the limit cuts
	// them. The trash holds the archived notes in it too. Outside the trash
	// trashed_at is null, and outside the archive archived_at, so each list
	// sorts by its own.
	rows, err := n.Store.QueryContext(ctx, `SELECT `+columns+`, count(*) OVER () FROM notes
		WHERE user_id = ?1 AND ?2 IN (0, area_id) AND ?3 IN ('', kind) AND (?4 IS NULL OR inbox = ?4)
			AND (?5 = '' OR EXISTS (SELECT 1 FROM note_tags WHERE note_id = notes.id AND tag = ?5))
			AND (trashed_at IS NOT NULL) = ?6 AND (?6 OR (archived_at IS NOT NULL) = ?8)
		ORDER BY coalesce(trashed_at, archived_at, changed_at) DESC, id DESC LIMIT ?7`,
		c.UserID, area, f.kind, f.inbox, f.tag, f.trashed, f.limit, f.archived)
	if err != nil {
		return page{}, fmt.Errorf("notes: list: %w", err)
	}
	defer rows.Close()

	out := page{Notes: []row{}}

	for rows.Next() {
		r, err := scanRow(rows, slugs, &out.Total)
		if err != nil {
			return page{}, fmt.Errorf("notes: list: %w", err)
		}

		out.Notes = append(out.Notes, r)
	}

	if err := rows.Err(); err != nil {
		return page{}, fmt.Errorf("notes: list: %w", err)
	}

	return out, nil
}

// tags gives each tag of the caller's notes outside the trash, those of the
// archive when archived is true and else the rest, by tag, with how many
// notes have it.
func (n notes) tags(ctx context.Context, archived bool) ([]tagCount, error) {
	c, _ := module.CallerFrom(ctx)

	rows, err := n.Store.QueryContext(ctx, `SELECT tag, count(*) FROM note_tags JOIN notes ON notes.id = note_id
		WHERE user_id = ? AND trashed_at IS NULL AND (archived_at IS NOT NULL) = ? GROUP BY tag ORDER BY tag`, c.UserID, archived)
	if err != nil {
		return nil, fmt.Errorf("notes: tags: %w", err)
	}
	defer rows.Close()

	out := []tagCount{}

	for rows.Next() {
		var t tagCount
		if err := rows.Scan(&t.Tag, &t.Count); err != nil {
			return nil, fmt.Errorf("notes: tags: %w", err)
		}

		out = append(out, t)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notes: tags: %w", err)
	}

	return out, nil
}

// create makes d a note of the caller, at revision 1. A note put in the
// inbox is in the personal area, whatever area d names.
func (n notes) create(ctx context.Context, d draft) (note, error) {
	c, _ := module.CallerFrom(ctx)

	slugs, personal, err := n.places(ctx, c.UserID)
	if err != nil {
		return note{}, err
	}

	f := fields{title: strings.TrimSpace(d.Title), body: d.Body, kind: cmp.Or(d.Kind, "note"), area: personal, inbox: d.Inbox}

	if d.Area != "" {
		a, err := n.FindArea(ctx, c.UserID, d.Area)
		if err != nil {
			return note{}, err
		}

		f.area = a.ID
	}

	if f.inbox {
		f.area = personal
	}

	tags, err := cleanTags(d.Tags)
	if err != nil {
		return note{}, err
	}

	if err := f.check(); err != nil {
		return note{}, err
	}

	var id int64

	err = n.Store.Tx(ctx, func(tx *sql.Tx) error {
		now := n.Now().UnixMilli()

		err := tx.QueryRowContext(ctx, `INSERT INTO notes (user_id, area_id, kind, title, body, inbox, revision, source, created_at, changed_at)
			VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, ?) RETURNING id`, c.UserID, f.area, f.kind, f.title, f.body, f.inbox, c.Source, now, now).Scan(&id)
		if err != nil {
			return fmt.Errorf("notes: create: %w", err)
		}

		return keep(ctx, tx, id, &tags, nil, nil, d.Said)
	})
	if err != nil {
		return note{}, err
	}

	n.Changed(ctx, module.Change{Module: name, Kind: "note", ID: id, Area: f.area})

	return n.read(ctx, slugs, c.UserID, id)
}

// change sets what ch gives on the caller's note with the id, one revision
// on. A change of area, kind or tags takes the note out of the inbox unless
// the same change puts it there, and a note in the inbox is in the personal
// area. A change from another revision than the note's is ErrConflict, unless
// it only appends, and so is a change of a note in the trash.
func (n notes) change(ctx context.Context, id int64, ch change) (note, error) {
	c, _ := module.CallerFrom(ctx)
	appends := ch == change{Revision: ch.Revision, Append: ch.Append} && ch.Append != nil

	switch {
	case ch == change{Revision: ch.Revision}:
		return note{}, fmt.Errorf("a change gives at least one field to change: %w", store.ErrInvalid)
	case ch.Body != nil && ch.Append != nil:
		return note{}, fmt.Errorf("a change gives body or append, not both: %w", store.ErrInvalid)
	case ch.Append != nil && *ch.Append == "":
		return note{}, fmt.Errorf("append is the text to add: %w", store.ErrInvalid)
	case ch.Revision == nil && !appends:
		return note{}, fmt.Errorf("a change names the revision it was made from: %w", store.ErrInvalid)
	}

	slugs, personal, err := n.places(ctx, c.UserID)
	if err != nil {
		return note{}, err
	}

	var area int64

	if ch.Area != nil {
		a, err := n.FindArea(ctx, c.UserID, *ch.Area)
		if err != nil {
			return note{}, err
		}

		area = a.ID
	}

	if ch.Tags != nil {
		tags, err := cleanTags(*ch.Tags)
		if err != nil {
			return note{}, err
		}

		ch.Tags = &tags
	}

	if ch.Links != nil {
		links, err := module.CleanLinks(*ch.Links)
		if err != nil {
			return note{}, err
		}

		ch.Links = &links
	}

	var f fields

	err = n.Store.Tx(ctx, func(tx *sql.Tx) error {
		var (
			revision int64
			trashed  bool
		)

		err := tx.QueryRowContext(ctx, `SELECT title, body, kind, area_id, inbox, revision, trashed_at IS NOT NULL FROM notes
			WHERE user_id = ? AND id = ?`, c.UserID, id).Scan(&f.title, &f.body, &f.kind, &f.area, &f.inbox, &revision, &trashed)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("note %d: %w", id, store.ErrNotFound)
		}

		if err != nil {
			return fmt.Errorf("notes: change: %w", err)
		}

		if trashed {
			return errTrashed
		}

		if !appends && *ch.Revision != revision {
			return fmt.Errorf("note %d is at revision %d, and the change was made from %d: %w", id, revision, *ch.Revision, store.ErrConflict)
		}

		f.apply(ch, area, personal)

		if err := f.check(); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `UPDATE notes SET title = ?, body = ?, kind = ?, area_id = ?, inbox = ?,
			revision = revision + 1, source = ?, changed_at = ? WHERE user_id = ? AND id = ?`,
			f.title, f.body, f.kind, f.area, f.inbox, c.Source, n.Now().UnixMilli(), c.UserID, id)
		if err != nil {
			return fmt.Errorf("notes: change: %w", err)
		}

		return keep(ctx, tx, id, ch.Tags, ch.Links, nil, "")
	})
	if err != nil {
		return note{}, err
	}

	n.Changed(ctx, module.Change{Module: name, Kind: "note", ID: id, Area: f.area})

	return n.read(ctx, slugs, c.UserID, id)
}

// history gives the revisions of the caller's note with the id, the newest first.
func (n notes) history(ctx context.Context, id int64) ([]entry, error) {
	c, _ := module.CallerFrom(ctx)

	rows, err := n.Store.QueryContext(ctx, `SELECT `+entryColumns+` FROM `+revisions+` ORDER BY r.revision DESC`, c.UserID, id)
	if err != nil {
		return nil, fmt.Errorf("notes: history: %w", err)
	}
	defer rows.Close()

	out := []entry{}

	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("notes: history: %w", err)
		}

		out = append(out, e)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notes: history: %w", err)
	}

	// Every note has its first revision, so a history with none is of no note of the caller's.
	if len(out) == 0 {
		return nil, fmt.Errorf("note %d: %w", id, store.ErrNotFound)
	}

	return out, nil
}

// revision gives the revision rev of the caller's note with the id, in full.
func (n notes) revision(ctx context.Context, id, rev int64) (version, error) {
	c, _ := module.CallerFrom(ctx)

	slugs, _, err := n.places(ctx, c.UserID)
	if err != nil {
		return version{}, err
	}

	var (
		v           version
		area        int64
		tags, links string
	)

	v.entry, err = scanEntry(n.Store.QueryRowContext(ctx, `SELECT `+entryColumns+`, r.title, r.body, r.kind, r.area_id, r.inbox, r.tags, r.links
		FROM `+revisions+` AND r.revision = ?`, c.UserID, id, rev), &v.Title, &v.Body, &v.Kind, &area, &v.Inbox, &tags, &links)
	if errors.Is(err, sql.ErrNoRows) {
		return version{}, fmt.Errorf("revision %d of note %d: %w", rev, id, store.ErrNotFound)
	}

	if err != nil {
		return version{}, fmt.Errorf("notes: revision: %w", err)
	}

	slug, ok := slugs[area]
	if !ok {
		return version{}, fmt.Errorf("notes: revision %d of note %d is in no area of the caller", rev, id)
	}

	v.Area = slug

	if err := json.Unmarshal([]byte(tags), &v.Tags); err != nil {
		return version{}, fmt.Errorf("notes: revision: %w", err)
	}

	if err := json.Unmarshal([]byte(links), &v.Links); err != nil {
		return version{}, fmt.Errorf("notes: revision: %w", err)
	}

	return v, nil
}

// restoreRevision gives the caller's note with the id the title, the body,
// the tags and the links of its revision rev, one revision on, which names
// rev. The area, the kind and the inbox flag stay as they are. A note in the
// trash is ErrConflict.
func (n notes) restoreRevision(ctx context.Context, id, rev int64) (note, error) {
	c, _ := module.CallerFrom(ctx)

	slugs, _, err := n.places(ctx, c.UserID)
	if err != nil {
		return note{}, err
	}

	var area int64

	err = n.Store.Tx(ctx, func(tx *sql.Tx) error {
		var (
			trashed                  bool
			title, body, tags, links string
		)

		err := tx.QueryRowContext(ctx, `SELECT notes.area_id, notes.trashed_at IS NOT NULL, r.title, r.body, r.tags, r.links
			FROM `+revisions+` AND r.revision = ?`, c.UserID, id, rev).Scan(&area, &trashed, &title, &body, &tags, &links)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("revision %d of note %d: %w", rev, id, store.ErrNotFound)
		case err != nil:
			return fmt.Errorf("notes: restore: %w", err)
		case trashed:
			return errTrashed
		}

		var (
			restored []string
			linked   []module.Ref
		)

		if err := json.Unmarshal([]byte(tags), &restored); err != nil {
			return fmt.Errorf("notes: restore: %w", err)
		}

		if err := json.Unmarshal([]byte(links), &linked); err != nil {
			return fmt.Errorf("notes: restore: %w", err)
		}

		_, err = tx.ExecContext(ctx, `UPDATE notes SET title = ?, body = ?, revision = revision + 1, source = ?, changed_at = ?
			WHERE user_id = ? AND id = ?`, title, body, c.Source, n.Now().UnixMilli(), c.UserID, id)
		if err != nil {
			return fmt.Errorf("notes: restore: %w", err)
		}

		return keep(ctx, tx, id, &restored, &linked, &rev, "")
	})
	if err != nil {
		return note{}, err
	}

	n.Changed(ctx, module.Change{Module: name, Kind: "note", ID: id, Area: area})

	return n.read(ctx, slugs, c.UserID, id)
}

// trash puts the caller's note with the id in the trash, or takes it out
// when trashed is false. Neither writes a revision or moves the note in its
// list, and finding the note where it is asked to be changes nothing.
func (n notes) trash(ctx context.Context, id int64, trashed bool) (note, error) {
	c, _ := module.CallerFrom(ctx)

	slugs, _, err := n.places(ctx, c.UserID)
	if err != nil {
		return note{}, err
	}

	var (
		at   any // null takes the note out
		area int64
	)

	if trashed {
		at = n.Now().UnixMilli()
	}

	err = n.Store.QueryRowContext(ctx, `UPDATE notes SET trashed_at = ?1 WHERE user_id = ?2 AND id = ?3 AND (trashed_at IS NULL) = ?4
		RETURNING area_id`, at, c.UserID, id, trashed).Scan(&area)

	switch {
	case err == nil:
		n.Changed(ctx, module.Change{Module: name, Kind: "note", ID: id, Area: area})
	case !errors.Is(err, sql.ErrNoRows):
		return note{}, fmt.Errorf("notes: trash: %w", err)
	}

	return n.read(ctx, slugs, c.UserID, id)
}

// archive puts the caller's note with the id in the archive, or takes it out
// when archived is false, as trash does with the trash. A note in the trash
// is ErrConflict.
func (n notes) archive(ctx context.Context, id int64, archived bool) (note, error) {
	c, _ := module.CallerFrom(ctx)

	slugs, _, err := n.places(ctx, c.UserID)
	if err != nil {
		return note{}, err
	}

	var (
		at   any // null takes the note out
		area int64
	)

	if archived {
		at = n.Now().UnixMilli()
	}

	err = n.Store.QueryRowContext(ctx, `UPDATE notes SET archived_at = ?1
		WHERE user_id = ?2 AND id = ?3 AND trashed_at IS NULL AND (archived_at IS NULL) = ?4 RETURNING area_id`,
		at, c.UserID, id, archived).Scan(&area)

	switch {
	case err == nil:
		n.Changed(ctx, module.Change{Module: name, Kind: "note", ID: id, Area: area})
	case !errors.Is(err, sql.ErrNoRows):
		return note{}, fmt.Errorf("notes: archive: %w", err)
	default:
		// Nothing changed: the note is not the caller's, is in the trash, or is where it was asked to be.
		if _, err := changeable(ctx, n.Store, c.UserID, id); err != nil {
			return note{}, err
		}
	}

	return n.read(ctx, slugs, c.UserID, id)
}

// remove deletes the caller's note with the id for good, with its tags, its
// links, its revisions, its text in the search index and its files, and the
// contents no other attachment names. A note outside the trash is ErrConflict.
func (n notes) remove(ctx context.Context, id int64) error {
	c, _ := module.CallerFrom(ctx)

	var area int64

	err := n.drop(ctx, `SELECT json_group_array(DISTINCT sha256) FROM note_files WHERE note_id = ?`, []any{id}, func(tx *sql.Tx) error {
		var trashed bool

		err := tx.QueryRowContext(ctx, `SELECT area_id, trashed_at IS NOT NULL FROM notes WHERE user_id = ? AND id = ?`,
			c.UserID, id).Scan(&area, &trashed)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("note %d: %w", id, store.ErrNotFound)
		case err != nil:
			return fmt.Errorf("notes: delete: %w", err)
		case !trashed:
			return fmt.Errorf("note %d is not in the trash, and only a note in the trash is deleted: %w", id, store.ErrConflict)
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM notes WHERE user_id = ? AND id = ?`, c.UserID, id); err != nil {
			return fmt.Errorf("notes: delete: %w", err)
		}

		if _, err := tx.ExecContext(ctx, purge); err != nil {
			return fmt.Errorf("notes: delete: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	n.Changed(ctx, module.Change{Module: name, Kind: "note", ID: id, Area: area})

	return nil
}

// empty deletes every note in the caller's trash for good, as remove does.
func (n notes) empty(ctx context.Context) error {
	c, _ := module.CallerFrom(ctx)

	err := n.drop(ctx, `SELECT json_group_array(DISTINCT sha256) FROM note_files JOIN notes ON notes.id = note_id
		WHERE user_id = ? AND trashed_at IS NOT NULL`, []any{c.UserID}, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM notes WHERE user_id = ? AND trashed_at IS NOT NULL`, c.UserID); err != nil {
			return fmt.Errorf("notes: empty the trash: %w", err)
		}

		if _, err := tx.ExecContext(ctx, purge); err != nil {
			return fmt.Errorf("notes: empty the trash: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	// One change for them all, since a stream that falls behind is ended.
	n.Changed(ctx, module.Change{Module: name, Kind: "trash"})

	return nil
}

// apply sets on f what ch gives, with area the id of the area it names and
// personal that of the personal area.
func (f *fields) apply(ch change, area, personal int64) {
	if ch.Title != nil {
		f.title = strings.TrimSpace(*ch.Title)
	}

	if ch.Body != nil {
		f.body = *ch.Body
	}

	if ch.Append != nil {
		if f.body != "" {
			f.body += "\n\n"
		}

		f.body += *ch.Append
	}

	if ch.Kind != nil {
		f.kind = *ch.Kind
	}

	if ch.Area != nil {
		f.area = area
	}

	switch {
	case ch.Inbox != nil:
		f.inbox = *ch.Inbox
	case ch.Area != nil || ch.Kind != nil || ch.Tags != nil:
		f.inbox = false
	}

	if f.inbox {
		f.area = personal
	}
}

// keep replaces the note's tags with tags and its links with links, each
// unless it is nil, and writes the note into the search index and its
// revision as it now stands, restored from the revision from unless it is
// nil, with said as its said.
func keep(ctx context.Context, tx *sql.Tx, id int64, tags *[]string, links *[]module.Ref, from *int64, said string) error {
	if tags != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM note_tags WHERE note_id = ?`, id); err != nil {
			return fmt.Errorf("notes: tags: %w", err)
		}

		for _, t := range *tags {
			if _, err := tx.ExecContext(ctx, `INSERT INTO note_tags (note_id, tag) VALUES (?, ?)`, id, t); err != nil {
				return fmt.Errorf("notes: tags: %w", err)
			}
		}
	}

	if links != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM note_links WHERE note_id = ?`, id); err != nil {
			return fmt.Errorf("notes: links: %w", err)
		}

		for _, l := range *links {
			if _, err := tx.ExecContext(ctx, `INSERT INTO note_links (note_id, ref) VALUES (?, ?)`, id, l); err != nil {
				return fmt.Errorf("notes: links: %w", err)
			}
		}
	}

	if _, err := tx.ExecContext(ctx, index, id); err != nil {
		return fmt.Errorf("notes: index: %w", err)
	}

	if _, err := tx.ExecContext(ctx, snapshot, id, from, said); err != nil {
		return fmt.Errorf("notes: revision: %w", err)
	}

	return nil
}

// cleanTags gives each of tags as cleanTag does, each once and sorted.
func cleanTags(tags []string) ([]string, error) {
	out := make([]string, 0, len(tags))

	for _, t := range tags {
		t, err := cleanTag(t)
		if err != nil {
			return nil, err
		}

		out = append(out, t)
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// cleanTag gives t in lower case without its leading #s, and refuses a tag
// that is empty, has a space or is longer than maxTag. A stored tag then
// never starts with #, so a filter by it cleans to itself.
func cleanTag(t string) (string, error) {
	t = strings.ToLower(strings.TrimLeft(t, "#"))
	if t == "" || utf8.RuneCountInString(t) > maxTag || strings.ContainsFunc(t, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", fmt.Errorf("the tag %q is not 1 to %d characters with no spaces: %w", t, maxTag, store.ErrInvalid)
	}

	return t, nil
}
