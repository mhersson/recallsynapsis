// Package feed keeps each user's private stories: what a publication reported,
// its facts, and apart from them what it proposes for one of the user's
// projects or a new one, with an explicit predecessor for a substantial
// update. Beside the stories it keeps the owner's feedback on each, their
// preferences among publishers, and each story's discussion between the
// owner and an agent. It owns the tables stories, story_sources, story_tags,
// story_feedback, feed_preferences and story_comments.
package feed

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// migrations make the module's schema. Ids are AUTOINCREMENT, so one is never
// given again, and a comment's id orders it after its parent. Every row that
// names another of the owner's carries the owner's id in a composite foreign
// key, so the database itself refuses a reference across owners or, for a
// comment, across stories. A day is text, YYYY-MM-DD; a moment is Unix
// milliseconds.
var migrations = []store.Migration{{Version: 1, SQL: `
CREATE TABLE stories (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id         INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	publication_key TEXT NOT NULL,
	created_by      TEXT NOT NULL,
	headline        TEXT NOT NULL,
	summary         TEXT NOT NULL,
	publisher       TEXT NOT NULL,
	url             TEXT NOT NULL,
	published       TEXT NOT NULL,
	ingested_at     INTEGER NOT NULL,
	media_kind      TEXT NOT NULL CHECK (media_kind IN ('', 'link', 'image')),
	media_url       TEXT NOT NULL,
	media_alt       TEXT NOT NULL,
	area_id         INTEGER REFERENCES areas (id) ON DELETE CASCADE,
	feature         TEXT NOT NULL,
	rationale       TEXT NOT NULL,
	experiment      TEXT NOT NULL,
	predecessor     INTEGER UNIQUE,
	UNIQUE (user_id, publication_key),
	UNIQUE (user_id, id),
	FOREIGN KEY (user_id, predecessor) REFERENCES stories (user_id, id),
	CHECK ((media_kind = '') = (media_url = '') AND (media_kind = '') = (media_alt = ''))
);

CREATE INDEX stories_area ON stories (user_id, area_id);

CREATE TABLE story_sources (
	story_id  INTEGER NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
	position  INTEGER NOT NULL,
	publisher TEXT NOT NULL,
	url       TEXT NOT NULL,
	PRIMARY KEY (story_id, position),
	UNIQUE (story_id, url)
) WITHOUT ROWID;

CREATE TABLE story_tags (
	story_id INTEGER NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
	tag      TEXT NOT NULL,
	PRIMARY KEY (story_id, tag)
) WITHOUT ROWID;

CREATE TABLE story_feedback (
	user_id       INTEGER NOT NULL,
	story_id      INTEGER NOT NULL,
	bookmarked_at INTEGER,
	vote          INTEGER NOT NULL CHECK (vote IN (-1, 0, 1)),
	voted_at      INTEGER,
	closed_at     INTEGER,
	PRIMARY KEY (user_id, story_id),
	FOREIGN KEY (user_id, story_id) REFERENCES stories (user_id, id) ON DELETE CASCADE,
	CHECK ((vote = 0) = (voted_at IS NULL))
) WITHOUT ROWID;

CREATE TABLE feed_preferences (
	user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	publisher  TEXT NOT NULL COLLATE NOCASE,
	preference TEXT NOT NULL CHECK (preference IN ('prefer', 'mute')),
	changed_at INTEGER NOT NULL,
	PRIMARY KEY (user_id, publisher)
) WITHOUT ROWID;

CREATE TABLE story_comments (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id     INTEGER NOT NULL,
	story_id    INTEGER NOT NULL,
	author_kind TEXT NOT NULL CHECK (author_kind IN ('owner', 'agent')),
	author      TEXT NOT NULL,
	label       TEXT NOT NULL,
	body        TEXT NOT NULL,
	parent_id   INTEGER,
	answers     INTEGER UNIQUE,
	request_key TEXT NOT NULL,
	created_at  INTEGER NOT NULL,
	UNIQUE (user_id, request_key),
	UNIQUE (story_id, id),
	FOREIGN KEY (user_id, story_id) REFERENCES stories (user_id, id) ON DELETE CASCADE,
	FOREIGN KEY (story_id, parent_id) REFERENCES story_comments (story_id, id),
	FOREIGN KEY (story_id, answers) REFERENCES story_comments (story_id, id),
	CHECK ((author_kind = 'agent') = (answers IS NOT NULL))
);

CREATE INDEX story_comments_thread ON story_comments (story_id, parent_id);
`}}

const (
	name = "feed"

	maxLine    = 200  // a key, a headline, a publisher, a feature, a label
	maxURL     = 500  // a URL and an alt text
	maxText    = 4000 // a summary, a rationale, an experiment, a comment
	maxSources = 20
	maxTags    = 20
	maxTag     = 40
	page       = 50 // the stories a list gives at most
)

type feed struct {
	module.Deps
}

// New builds the feed module: its schema alone, so neither a session with it
// on nor one with it off is offered a route, a tool or a job of it.
func New(module.Deps) module.Module {
	return module.Module{Name: name, Migrations: migrations}
}

// facts are what a publication reported.
type facts struct {
	Key       string   `json:"key"` // stable; unique among the owner's stories
	Headline  string   `json:"headline"`
	Summary   string   `json:"summary"` // Markdown
	Publisher string   `json:"publisher"`
	URL       string   `json:"url"`       // the canonical source
	Published string   `json:"published"` // YYYY-MM-DD
	Sources   []source `json:"sources"`   // the supplemental ones, in their order
	Tags      []string `json:"tags"`
	Media     *media   `json:"media"`
}

// source is a supplemental report of the same news.
type source struct {
	Publisher string `json:"publisher"`
	URL       string `json:"url"`
}

// media is a link or an image the story shows, with its alt text.
type media struct {
	Kind string `json:"kind"` // "link" or "image"
	URL  string `json:"url"`
	Alt  string `json:"alt"`
}

// proposal is what a story suggests for the owner's projects.
type proposal struct {
	Area       string `json:"area"` // a project's slug, or "" for a new project
	Feature    string `json:"feature"`
	Rationale  string `json:"rationale"`
	Experiment string `json:"experiment"`
}

// draft is a story to make. Its Area names a project by its slug or its name.
type draft struct {
	facts
	Proposal    proposal   `json:"proposal"`
	Predecessor module.Ref `json:"predecessor"` // the story this one substantially updates, or ""
}

// story is a story as it is read, with the owner's feedback on it.
type story struct {
	ID  int64      `json:"id"`
	Ref module.Ref `json:"ref"`
	facts
	Proposal    proposal  `json:"proposal"`
	Predecessor *line     `json:"predecessor"`
	Successor   *line     `json:"successor"`
	CreatedBy   string    `json:"created_by"` // "web" or a token's name
	IngestedAt  time.Time `json:"ingested_at"`
	Feedback    feedback  `json:"feedback"`
}

// line is a story as another names it.
type line struct {
	Ref      module.Ref `json:"ref"`
	Headline string     `json:"headline"`
}

// feedback is the owner's own on a story; each moment is null while it does not hold.
type feedback struct {
	BookmarkedAt *time.Time `json:"bookmarked_at"`
	Vote         int        `json:"vote"` // 1, 0 or -1
	VotedAt      *time.Time `json:"voted_at"`
	ClosedAt     *time.Time `json:"closed_at"` // when its discussion was closed
}

// clean trims *s and refuses it unless it is least to most characters with no
// control characters but, when multiline, newlines and tabs.
func clean(field string, s *string, least, most int, multiline bool) error {
	*s = strings.TrimSpace(*s)

	n := utf8.RuneCountInString(*s)
	if n >= least && n <= most && !strings.ContainsFunc(*s, func(r rune) bool {
		return unicode.IsControl(r) && (!multiline || r != '\n' && r != '\t')
	}) {
		return nil
	}

	if multiline {
		return fmt.Errorf("%s is %d to %d characters, with no control characters but newlines and tabs: %w", field, least, most, store.ErrInvalid)
	}

	return fmt.Errorf("%s is one line of %d to %d characters: %w", field, least, most, store.ErrInvalid)
}

// cleanURL trims *s and refuses it unless it is an http or https address with
// a host and no user, so no link it makes runs a script or carries a password.
func cleanURL(field string, s *string) error {
	*s = strings.TrimSpace(*s)

	u, err := url.Parse(*s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		utf8.RuneCountInString(*s) > maxURL || strings.ContainsFunc(*s, unicode.IsSpace) {
		return fmt.Errorf("%s is an http or https address of at most %d characters, with no user: %w", field, maxURL, store.ErrInvalid)
	}

	return nil
}

// check cleans d and refuses what no story may hold.
func (d *draft) check() error {
	for _, f := range []struct {
		field       string
		s           *string
		least, most int
		multiline   bool
	}{
		{"key", &d.Key, 1, maxLine, false},
		{"headline", &d.Headline, 1, maxLine, false},
		{"summary", &d.Summary, 1, maxText, true},
		{"publisher", &d.Publisher, 1, maxLine, false},
		{"proposal feature", &d.Proposal.Feature, 1, maxLine, false},
		{"proposal rationale", &d.Proposal.Rationale, 1, maxText, true},
		{"proposal experiment", &d.Proposal.Experiment, 0, maxText, true},
	} {
		if err := clean(f.field, f.s, f.least, f.most, f.multiline); err != nil {
			return err
		}
	}

	if err := cleanURL("url", &d.URL); err != nil {
		return err
	}

	if p, err := time.Parse(time.DateOnly, d.Published); err != nil || p.Format(time.DateOnly) != d.Published {
		return fmt.Errorf("published %q is not a date, YYYY-MM-DD: %w", d.Published, store.ErrInvalid)
	}

	if len(d.Sources) > maxSources || len(d.Tags) > maxTags {
		return fmt.Errorf("a story has at most %d sources and %d tags: %w", maxSources, maxTags, store.ErrInvalid)
	}

	seen := map[string]bool{d.URL: true}

	for i := range d.Sources {
		s, field := &d.Sources[i], fmt.Sprintf("source %d", i+1)
		if err := clean(field+" publisher", &s.Publisher, 1, maxLine, false); err != nil {
			return err
		}

		if err := cleanURL(field+" url", &s.URL); err != nil {
			return err
		}

		if seen[s.URL] {
			return fmt.Errorf("%s: %s is given already; a story names each source once: %w", field, s.URL, store.ErrInvalid)
		}

		seen[s.URL] = true
	}

	for i, t := range d.Tags {
		d.Tags[i] = strings.ToLower(strings.TrimLeft(t, "#"))
		if d.Tags[i] == "" || utf8.RuneCountInString(d.Tags[i]) > maxTag || strings.ContainsFunc(d.Tags[i], func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r)
		}) {
			return fmt.Errorf("the tag %q is not 1 to %d characters with no spaces: %w", t, maxTag, store.ErrInvalid)
		}
	}

	slices.Sort(d.Tags)
	d.Tags = slices.Compact(d.Tags)

	if m := d.Media; m != nil {
		if m.Kind != "link" && m.Kind != "image" {
			return fmt.Errorf("media kind %q is neither link nor image: %w", m.Kind, store.ErrInvalid)
		}

		if err := cleanURL("media url", &m.URL); err != nil {
			return err
		}

		return clean("media alt", &m.Alt, 1, maxURL, false)
	}

	return nil
}

// columns are a story's, of the story s, its project a, its predecessor p, its
// successor n and the owner's feedback f, in the order scan reads them, from joined.
const (
	columns = `s.id, s.publication_key, s.headline, s.summary, s.publisher, s.url, s.published, s.ingested_at, s.created_by,
		s.media_kind, s.media_url, s.media_alt, coalesce(a.slug, ''), s.feature, s.rationale, s.experiment,
		p.id, p.headline, n.id, n.headline, f.bookmarked_at, coalesce(f.vote, 0), f.voted_at, f.closed_at,
		(SELECT json_group_array(json_object('publisher', publisher, 'url', url) ORDER BY position) FROM story_sources WHERE story_id = s.id),
		(SELECT json_group_array(tag ORDER BY tag) FROM story_tags WHERE story_id = s.id)`
	joined = `stories s LEFT JOIN areas a ON a.id = s.area_id LEFT JOIN stories p ON p.id = s.predecessor
		LEFT JOIN stories n ON n.predecessor = s.id LEFT JOIN story_feedback f ON f.user_id = s.user_id AND f.story_id = s.id`
)

// scan reads a story of columns.
func scan(sc interface{ Scan(dest ...any) error }) (story, error) {
	var (
		s                         story
		kind, mediaURL, alt       string
		ingested                  int64
		prev, next                sql.NullInt64
		prevLine, nextLine        sql.NullString
		bookmarked, voted, closed sql.NullInt64
		sources, tags             string
	)

	err := sc.Scan(&s.ID, &s.Key, &s.Headline, &s.Summary, &s.Publisher, &s.URL, &s.Published, &ingested, &s.CreatedBy,
		&kind, &mediaURL, &alt, &s.Proposal.Area, &s.Proposal.Feature, &s.Proposal.Rationale, &s.Proposal.Experiment,
		&prev, &prevLine, &next, &nextLine, &bookmarked, &s.Feedback.Vote, &voted, &closed, &sources, &tags)
	if err != nil {
		return story{}, err
	}

	if err := json.Unmarshal([]byte(sources), &s.Sources); err != nil {
		return story{}, err
	}

	if err := json.Unmarshal([]byte(tags), &s.Tags); err != nil {
		return story{}, err
	}

	s.Ref, s.IngestedAt = module.NewRef(name, s.ID), time.UnixMilli(ingested).UTC()
	s.Feedback.BookmarkedAt, s.Feedback.VotedAt, s.Feedback.ClosedAt = moment(bookmarked), moment(voted), moment(closed)

	if kind != "" {
		s.Media = &media{kind, mediaURL, alt}
	}

	if prev.Valid {
		s.Predecessor = &line{module.NewRef(name, prev.Int64), prevLine.String}
	}

	if next.Valid {
		s.Successor = &line{module.NewRef(name, next.Int64), nextLine.String}
	}

	return s, nil
}

// moment is the time of Unix milliseconds ms in UTC, or nil for none.
func moment(ms sql.NullInt64) *time.Time {
	if !ms.Valid {
		return nil
	}

	t := time.UnixMilli(ms.Int64).UTC()

	return &t
}

// create makes d a story of the caller, ingested now, and gives it as read.
// Its proposal names a project of the caller's that is not archived, or none
// for a new project, and its predecessor a story of the caller's that no
// other story updates yet.
func (f feed) create(ctx context.Context, d draft) (story, error) {
	c, _ := module.CallerFrom(ctx)

	if err := d.check(); err != nil {
		return story{}, err
	}

	var area, predecessor int64

	if d.Proposal.Area != "" {
		a, err := f.FindArea(ctx, c.UserID, d.Proposal.Area)

		switch {
		case err != nil:
			return story{}, err
		case a.Kind != "project":
			return story{}, fmt.Errorf("a proposal names a project, or none for a new project: %w", store.ErrInvalid)
		case a.Archived:
			return story{}, fmt.Errorf("the project %s is archived and takes no proposal: %w", a.Slug, store.ErrInvalid)
		}

		area = a.ID
	}

	if d.Predecessor != "" {
		var err error
		if predecessor, err = open(d.Predecessor); err != nil {
			return story{}, err
		}
	}

	var (
		id int64
		m  media
	)

	if d.Media != nil {
		m = *d.Media
	}

	err := f.Store.Tx(ctx, func(tx *sql.Tx) error {
		var other int64

		err := tx.QueryRowContext(ctx, `SELECT id FROM stories WHERE user_id = ? AND publication_key = ?`, c.UserID, d.Key).Scan(&other)

		switch {
		case err == nil:
			return fmt.Errorf("the key %q is %s's already: %w", d.Key, module.NewRef(name, other), store.ErrConflict)
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("feed: create: %w", err)
		}

		if predecessor != 0 {
			var next sql.NullInt64

			err := tx.QueryRowContext(ctx, `SELECT (SELECT id FROM stories WHERE predecessor = s.id) FROM stories s WHERE user_id = ? AND id = ?`,
				c.UserID, predecessor).Scan(&next)

			switch {
			case errors.Is(err, sql.ErrNoRows):
				return fmt.Errorf("story %s: %w", d.Predecessor, store.ErrNotFound)
			case err != nil:
				return fmt.Errorf("feed: create: %w", err)
			case next.Valid:
				return fmt.Errorf("story %s is updated already, by %s: %w", d.Predecessor, module.NewRef(name, next.Int64), store.ErrConflict)
			}
		}

		err = tx.QueryRowContext(ctx, `INSERT INTO stories (user_id, publication_key, created_by, headline, summary, publisher, url, published,
			ingested_at, media_kind, media_url, media_alt, area_id, feature, rationale, experiment, predecessor)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, nullif(?, 0), ?, ?, ?, nullif(?, 0)) RETURNING id`,
			c.UserID, d.Key, c.Source, d.Headline, d.Summary, d.Publisher, d.URL, d.Published, f.Now().UnixMilli(), m.Kind, m.URL, m.Alt,
			area, d.Proposal.Feature, d.Proposal.Rationale, d.Proposal.Experiment, predecessor).Scan(&id)
		if err != nil {
			return fmt.Errorf("feed: create: %w", err)
		}

		for i, s := range d.Sources {
			if _, err := tx.ExecContext(ctx, `INSERT INTO story_sources (story_id, position, publisher, url) VALUES (?, ?, ?, ?)`,
				id, i, s.Publisher, s.URL); err != nil {
				return fmt.Errorf("feed: create: %w", err)
			}
		}

		for _, t := range d.Tags {
			if _, err := tx.ExecContext(ctx, `INSERT INTO story_tags (story_id, tag) VALUES (?, ?)`, id, t); err != nil {
				return fmt.Errorf("feed: create: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return story{}, err
	}

	return f.get(ctx, id)
}

// get gives the caller's story with the id.
func (f feed) get(ctx context.Context, id int64) (story, error) {
	c, _ := module.CallerFrom(ctx)

	s, err := scan(f.Store.QueryRowContext(ctx, `SELECT `+columns+` FROM `+joined+` WHERE s.user_id = ? AND s.id = ?`, c.UserID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return story{}, fmt.Errorf("story %s: %w", module.NewRef(name, id), store.ErrNotFound)
	}

	if err != nil {
		return story{}, fmt.Errorf("feed: read: %w", err)
	}

	return s, nil
}

// list gives the caller's stories, of the project area names when it names
// one, the newest ingested first: at most a page of them, older than the
// story before when it is not 0.
func (f feed) list(ctx context.Context, area string, before int64) ([]story, error) {
	c, _ := module.CallerFrom(ctx)

	var areaID int64

	if area != "" {
		a, err := f.FindArea(ctx, c.UserID, area)
		if err != nil {
			return nil, err
		}

		areaID = a.ID
	}

	rs, err := f.Store.QueryContext(ctx, `SELECT `+columns+` FROM `+joined+` WHERE s.user_id = ?1 AND (?2 = 0 OR s.area_id = ?2)
		AND (?3 = 0 OR s.id < ?3) ORDER BY s.id DESC LIMIT ?4`, c.UserID, areaID, before, page)
	if err != nil {
		return nil, fmt.Errorf("feed: list: %w", err)
	}
	defer rs.Close()

	out := []story{}

	for rs.Next() {
		s, err := scan(rs)
		if err != nil {
			return nil, fmt.Errorf("feed: list: %w", err)
		}

		out = append(out, s)
	}

	if err := rs.Err(); err != nil {
		return nil, fmt.Errorf("feed: list: %w", err)
	}

	return out, nil
}

// open gives the id of the story ref names.
func open(ref module.Ref) (int64, error) {
	mod, id, ok := ref.Split()
	if !ok || mod != name || id < 1 {
		return 0, fmt.Errorf("the ref %q is not a story's, which is feed:ID: %w", ref, store.ErrInvalid)
	}

	return id, nil
}
