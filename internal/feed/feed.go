// Package feed keeps each user's private stories: what a publication reported,
// its facts, and apart from them what it proposes for one of the user's
// projects or a new one, with an explicit predecessor for a substantial
// update. The owner's session and the one API token the configuration trusts
// as the writer publish a story, once per publication key and source address,
// and every token of the owner reads, lists and searches them. Beside the
// stories it keeps the owner's feedback on each, which For you ranks by, their
// preferences among publishers and their opt-in to discussions, and each
// story's discussion, where the owner's session speaks as the owner and the
// writer alone replies. A new owner turn that awaits a reply is queued, with
// the turn, for each route the writer bound, and posted signed to the
// configured Portal. It owns the tables stories, story_sources, story_tags,
// story_feedback, feed_preferences, feed_settings, feed_rankings,
// story_comments, story_answers, stories_fts, feed_event_routes, feed_events,
// feed_deliveries and feed_handoffs.
package feed

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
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
// comment and an answer, across stories, and answers each owner turn once; a
// route goes with its token and its user, and a delivery with its route. A
// day is text, YYYY-MM-DD; a moment is Unix milliseconds. The search index
// keeps no copy of the text, which a hit reads from the story, and a story
// leaves it as it goes with its user. An event keeps whether Portal accepted
// it, since its deliveries go with their route. Triggers record each pending
// delivery that settles or goes, in the transaction that does it, as a
// handoff to tell; feed_handoffs names no row by a foreign key, so it never
// holds a deletion back, and one whose event is gone is dropped untold.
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
`}, {Version: 2, SQL: `
CREATE INDEX stories_latest ON stories (user_id, published DESC, id DESC);

CREATE INDEX stories_url ON stories (user_id, url);

CREATE VIRTUAL TABLE stories_fts USING fts5 (headline, summary, publisher, tags, feature, rationale, experiment,
	tokenize = 'trigram', content = '', contentless_delete = 1);

INSERT INTO stories_fts (rowid, headline, summary, publisher, tags, feature, rationale, experiment)
	SELECT id, headline, summary, publisher, coalesce((SELECT group_concat(tag, ' ') FROM story_tags WHERE story_id = s.id), ''),
		feature, rationale, experiment FROM stories s;

CREATE TRIGGER stories_fts_delete AFTER DELETE ON stories BEGIN
	DELETE FROM stories_fts WHERE rowid = old.id;
END;
`}, {Version: 3, SQL: `
CREATE TABLE feed_settings (
	user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
	discussion INTEGER NOT NULL CHECK (discussion IN (0, 1))
);

CREATE INDEX story_feedback_saved ON story_feedback (user_id, bookmarked_at, story_id) WHERE bookmarked_at IS NOT NULL;

CREATE TABLE feed_rankings (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	tastes  TEXT NOT NULL
);

CREATE INDEX feed_rankings_user ON feed_rankings (user_id, id);
`}, {Version: 4, SQL: `
CREATE TABLE story_answers (
	user_id  INTEGER NOT NULL,
	story_id INTEGER NOT NULL,
	turn     INTEGER NOT NULL,
	reply    INTEGER NOT NULL,
	PRIMARY KEY (story_id, turn),
	FOREIGN KEY (user_id, story_id) REFERENCES stories (user_id, id) ON DELETE CASCADE,
	FOREIGN KEY (story_id, turn) REFERENCES story_comments (story_id, id),
	FOREIGN KEY (story_id, reply) REFERENCES story_comments (story_id, id)
) WITHOUT ROWID;

INSERT INTO story_answers (user_id, story_id, turn, reply) SELECT user_id, story_id, answers, id FROM story_comments WHERE answers IS NOT NULL;

UPDATE story_comments SET label = iif(author_kind = 'owner', 'Owner', 'Assistant');
`}, {Version: 5, SQL: `
CREATE TABLE feed_event_routes (
	route      TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	token_id   INTEGER NOT NULL REFERENCES api_tokens (id) ON DELETE CASCADE,
	key_sum    BLOB NOT NULL UNIQUE,
	secret     BLOB NOT NULL,
	expires_at INTEGER NOT NULL,
	UNIQUE (user_id, route)
) WITHOUT ROWID;

CREATE INDEX feed_event_routes_token ON feed_event_routes (token_id);

CREATE TABLE feed_events (
	id         TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL,
	story_id   INTEGER NOT NULL,
	comment_id INTEGER NOT NULL UNIQUE,
	body       BLOB NOT NULL,
	UNIQUE (user_id, id),
	FOREIGN KEY (user_id, story_id) REFERENCES stories (user_id, id) ON DELETE CASCADE,
	FOREIGN KEY (story_id, comment_id) REFERENCES story_comments (story_id, id) ON DELETE CASCADE
) WITHOUT ROWID;

CREATE TABLE feed_deliveries (
	user_id  INTEGER NOT NULL,
	route    TEXT NOT NULL,
	event    TEXT NOT NULL,
	state    TEXT NOT NULL CHECK (state IN ('pending', 'delivered', 'cancelled', 'failed')),
	attempts INTEGER NOT NULL,
	next_at  INTEGER NOT NULL,
	error    TEXT NOT NULL,
	PRIMARY KEY (user_id, route, event),
	FOREIGN KEY (user_id, route) REFERENCES feed_event_routes (user_id, route) ON DELETE CASCADE,
	FOREIGN KEY (user_id, event) REFERENCES feed_events (user_id, id) ON DELETE CASCADE
) WITHOUT ROWID;

CREATE INDEX feed_deliveries_event ON feed_deliveries (user_id, event);

CREATE INDEX feed_deliveries_due ON feed_deliveries (next_at) WHERE state = 'pending';
`}, {Version: 6, SQL: `
ALTER TABLE feed_events ADD COLUMN accepted INTEGER NOT NULL DEFAULT 0;

UPDATE feed_events SET accepted = 1
	WHERE EXISTS (SELECT 1 FROM feed_deliveries WHERE user_id = feed_events.user_id AND event = feed_events.id AND state = 'delivered');

CREATE TABLE feed_handoffs (
	user_id INTEGER NOT NULL,
	event   TEXT NOT NULL,
	PRIMARY KEY (user_id, event)
) WITHOUT ROWID;

CREATE TRIGGER feed_deliveries_settled AFTER UPDATE OF state ON feed_deliveries
	WHEN old.state = 'pending' AND new.state IN ('delivered', 'failed') BEGIN
	UPDATE feed_events SET accepted = 1 WHERE new.state = 'delivered' AND user_id = new.user_id AND id = new.event;
	INSERT OR IGNORE INTO feed_handoffs (user_id, event) VALUES (new.user_id, new.event);
END;

CREATE TRIGGER feed_deliveries_ended AFTER DELETE ON feed_deliveries WHEN old.state = 'pending' BEGIN
	INSERT OR IGNORE INTO feed_handoffs (user_id, event) VALUES (old.user_id, old.event);
END;
`}, {Version: 7, SQL: `
ALTER TABLE feed_settings ADD COLUMN assistant_name TEXT NOT NULL DEFAULT '';
ALTER TABLE feed_settings ADD COLUMN assistant_avatar TEXT NOT NULL DEFAULT '';
`}, {Version: 8, SQL: `
CREATE INDEX stories_added ON stories (user_id, ingested_at DESC, id DESC);
`}}

const (
	name = "feed"

	maxLine     = 200  // a key, a headline, a publisher, a feature, a retry key
	maxURL      = 500  // a URL and an alt text
	maxText     = 4000 // a summary, a rationale, an experiment, a comment's text
	maxSources  = 20
	maxTags     = 20
	maxTag      = 40
	maxPage     = 50 // the stories a list, or the feedback a review, gives at most
	defaultPage = 20 // the stories a list gives unless asked for another number
	maxHits     = 50
	maxPicks    = 50 // the sources one change of preferences picks for

	// watch begins the address of a YouTube video, as canonical writes it.
	watch = "https://www.youtube.com/watch?v="
	// areaOf is a story's project, or for a new project its owner's personal
	// area, where a search, a list and a hit place it.
	areaOf = `coalesce(s.area_id, (SELECT id FROM areas WHERE user_id = s.user_id AND kind = 'personal'))`
)

// settings are the module's keys of [modules.feed] beside enabled.
type settings struct {
	// WriterToken is the id of the one API token that publishes, as the
	// token's owner, or 0 for none. No id is given twice, so a token made
	// later under the same name is not the writer.
	WriterToken int64 `toml:"writer_token"`
	// PortalURL is the private origin of the Portal the feed delivers its
	// events to, or "" for none.
	PortalURL string `toml:"portal_url"`
	// AllowClusterHTTP permits cleartext delivery to a Kubernetes Service.
	AllowClusterHTTP bool `toml:"allow_cluster_http"`
}

// Check refuses an id no token has and a Portal checkPortal refuses.
func (s *settings) Check() error {
	if s.WriterToken < 0 {
		return fmt.Errorf("writer_token: %d is no token's id; 0 names none", s.WriterToken)
	}

	if s.PortalURL != "" {
		return checkPortal(s.PortalURL, s.AllowClusterHTTP)
	}

	return nil
}

type feed struct {
	module.Deps
	settings *settings
	events   *courier
}

// New builds the feed module.
func New(d module.Deps) module.Module {
	return newFeed(d).build()
}

func newFeed(d module.Deps) feed {
	return feed{Deps: d, settings: &settings{}, events: newCourier()}
}

// writer reports whether c is the API token writer_token names, the one the
// feed trusts to publish and to reply as the owner's assistant.
func (f feed) writer(c module.Caller) bool {
	return c.TokenID != 0 && c.TokenID == f.settings.WriterToken
}

// build gives the module of f, whose settings its table is decoded into.
func (f feed) build() module.Module {
	return module.Module{
		Name:       name,
		Settings:   f.settings,
		Migrations: migrations,
		Search:     f.search,
		Resolve:    f.resolve,
		Tools:      f.tools(),
		Routes: []module.Route{
			{Pattern: "GET /api/feed", Access: module.Read, Serve: f.serveList},
			{Pattern: "POST /api/feed", Access: module.Write, Serve: f.servePost},
			{Pattern: "GET /api/feed/{id}", Access: module.Read, Serve: f.serveGet},
			{Pattern: "GET /api/feed/feedback", Access: module.Read, Serve: f.serveReview},
			{Pattern: "PATCH /api/feed/{id}/feedback", Access: module.Owner, Serve: f.serveReact},
			{Pattern: "GET /api/feed/preferences", Access: module.Owner, Serve: f.serveControls},
			{Pattern: "PATCH /api/feed/preferences", Access: module.Owner, Serve: f.serveSetControls},
			{Pattern: "POST /api/feed/{id}/comments", Access: module.Owner, Serve: f.serveComment},
			{Pattern: "GET /api/feed/{id}/comments", Access: module.Read, Serve: f.serveComments},
			// The writer's token alone binds, so the session cookie and every other token are refused.
			{Pattern: "GET /api/feed/event-routes", Access: module.Write, Serve: f.serveCatalog},
			{Pattern: "PUT /api/feed/event-routes/{route}", Access: module.Write, Serve: f.serveBind},
			{Pattern: "DELETE /api/feed/event-routes/{route}", Access: module.Write, Serve: f.serveUnbind},
		},
		Jobs: []module.Job{{Name: "events", Every: firstRetry, Wake: f.events.wake, Run: f.deliver}},
		Off:  f.retire,
	}
}

// facts are what a publication reported.
type facts struct {
	Key       string   `json:"key" jsonschema:"the publication's stable key, unique among the owner's stories"`
	Headline  string   `json:"headline"`
	Summary   string   `json:"summary" jsonschema:"what was reported, in Markdown"`
	Publisher string   `json:"publisher"`
	URL       string   `json:"url" jsonschema:"the canonical source, an http or https address"`
	Published string   `json:"published" jsonschema:"the day it was published, YYYY-MM-DD"`
	Sources   []source `json:"sources,omitzero" jsonschema:"other reports of the same news, in their order"`
	Tags      []string `json:"tags,omitzero"`
	Media     *media   `json:"media,omitzero"`
}

// source is a supplemental report of the same news.
type source struct {
	Publisher string `json:"publisher"`
	URL       string `json:"url"`
}

// media is a link or an image the story shows, with its alt text.
type media struct {
	Kind string `json:"kind" jsonschema:"link, an http or https address a click opens, or image, a path of this server under /api/"`
	URL  string `json:"url"`
	Alt  string `json:"alt" jsonschema:"what it shows, in words"`
}

// shown is media as a story is read with it. A page opens a video at YouTube
// and never plays it, so a link says when it is one.
type shown struct {
	media
	Video bool `json:"video"`
}

// proposal is what a story suggests for the owner's projects.
type proposal struct {
	Area       string `json:"area,omitempty" jsonschema:"the slug or the name of the project it is for; left out, it proposes a new project"`
	Feature    string `json:"feature" jsonschema:"what to build or try, one line"`
	Rationale  string `json:"rationale" jsonschema:"why, in Markdown"`
	Experiment string `json:"experiment,omitempty" jsonschema:"a small experiment that would tell, in Markdown"`
}

// draft is a story to publish.
type draft struct {
	facts
	Proposal    proposal `json:"proposal"`
	Predecessor string   `json:"predecessor,omitempty" jsonschema:"the story_id of the owner's story this one substantially updates"`
}

// story is a story as it is read, with the owner's feedback on it.
type story struct {
	ID      int64      `json:"-"`
	StoryID string     `json:"story_id"` // ID in decimal
	Ref     module.Ref `json:"ref"`
	facts
	Media       *shown    `json:"media,omitzero"` // in place of the facts' own
	Proposal    proposal  `json:"proposal"`
	Predecessor *line     `json:"predecessor"`
	Successor   *line     `json:"successor"`
	CreatedBy   string    `json:"created_by"` // "web" or the writer token's name
	IngestedAt  time.Time `json:"ingested_at"`
	Feedback    feedback  `json:"feedback"`
	Comments    int       `json:"comments"`
	AreaID      int64     `json:"-"` // as areaOf gives it
}

// line is a story as another names it.
type line struct {
	StoryID  string `json:"story_id"`
	Headline string `json:"headline"`
}

// feedback is the owner's own on a story; each moment is null while it does not hold.
type feedback struct {
	BookmarkedAt *time.Time `json:"bookmarked_at"`
	Vote         int        `json:"vote"` // 1, 0 or -1
	VotedAt      *time.Time `json:"voted_at"`
	ClosedAt     *time.Time `json:"closed_at"` // when its discussion was closed
}

// posted is the story a publication gives.
type posted struct {
	story
	Created bool `json:"created"` // false when the story was had already
}

// detail is a story read in full.
type detail struct {
	story
	Area       *area         `json:"area"`   // the project it proposes for, or null for a new project
	Thread     []comment     `json:"thread"` // its discussion, as thread gives it
	Discussion talk          `json:"discussion"`
	LinkedFrom []module.Item `json:"linked_from"`
}

// area is a project as a story read in full names it.
type area struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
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

// cleanURL refuses *s unless it is an http or https address with a host and
// no user, so no link it makes runs a script or carries a password, and
// writes it as canonical does.
func cleanURL(field string, s *string) error {
	*s = strings.TrimSpace(*s)

	u, err := url.Parse(*s)
	if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && !strings.ContainsFunc(*s, unicode.IsSpace) {
		if *s = canonical(u); utf8.RuneCountInString(*s) <= maxURL {
			return nil
		}
	}

	return fmt.Errorf("%s is an http or https address of at most %d characters, with no user: %w", field, maxURL, store.ErrInvalid)
}

// cleanImage refuses *s unless it is a clean path of this server under /api/,
// so a page shows the image from its own origin, behind the owner's access.
func cleanImage(s *string) error {
	*s = strings.TrimSpace(*s)

	u, err := url.Parse(*s)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(*s, "/api/") || path.Clean(u.Path) != u.Path ||
		utf8.RuneCountInString(*s) > maxURL || strings.ContainsFunc(*s, unicode.IsSpace) {
		return fmt.Errorf("an image's url is a path of this server under /api/ of at most %d characters, such as /api/notes/1/files/2: %w",
			maxURL, store.ErrInvalid)
	}

	return nil
}

// tracking are the query arguments that tell only where a reader came from,
// beside each that begins with utm_.
var tracking = []string{"fbclid", "gclid", "dclid", "gbraid", "wbraid", "msclkid", "yclid", "twclid", "igshid", "mc_cid", "mc_eid", "mkt_tok", "_hsenc", "_hsmi"}

// videoID is the form of a YouTube video's id.
var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// canonical writes u as one address however it was shared: its host in lower
// case, a YouTube video as its watch page with its start time alone, and any
// other address with its query arguments in their order but the tracking ones.
func canonical(u *url.URL) string {
	u.Host = strings.ToLower(u.Host)

	if id := video(u); id != "" {
		if t := u.Query().Get("t"); t != "" {
			return watch + id + "&t=" + url.QueryEscape(t)
		}

		return watch + id
	}

	var kept []string

	for part := range strings.SplitSeq(u.RawQuery, "&") {
		key, _, _ := strings.Cut(part, "=")
		key, _ = url.QueryUnescape(key)

		if key = strings.ToLower(key); part != "" && !strings.HasPrefix(key, "utm_") && !slices.Contains(tracking, key) {
			kept = append(kept, part)
		}
	}

	u.RawQuery = strings.Join(kept, "&")

	return u.String()
}

// video gives the id of the YouTube video u is an address of, or "".
func video(u *url.URL) string {
	var id string

	switch strings.TrimPrefix(u.Host, "www.") {
	case "youtu.be":
		id = strings.TrimPrefix(u.Path, "/")
	case "youtube.com", "m.youtube.com", "youtube-nocookie.com":
		switch kind, rest, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/"); kind {
		case "watch":
			id = u.Query().Get("v")
		case "shorts", "embed", "live", "v":
			id = rest
		}
	}

	if !videoID.MatchString(id) {
		return ""
	}

	return id
}

// isDay reports whether s is a date, YYYY-MM-DD.
func isDay(s string) bool {
	d, err := time.Parse(time.DateOnly, s)

	return err == nil && d.Format(time.DateOnly) == s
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

	if !isDay(d.Published) {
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
		var err error

		switch m.Kind {
		case "link":
			err = cleanURL("media url", &m.URL)
		case "image":
			err = cleanImage(&m.URL)
		default:
			err = fmt.Errorf("media kind %q is neither link nor image: %w", m.Kind, store.ErrInvalid)
		}

		if err != nil {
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
		p.id, p.headline, n.id, n.headline, f.bookmarked_at, coalesce(f.vote, 0), f.voted_at, f.closed_at, ` + areaOf + `,
		(SELECT json_group_array(json_object('publisher', publisher, 'url', url) ORDER BY position) FROM story_sources WHERE story_id = s.id),
		(SELECT json_group_array(tag ORDER BY tag) FROM story_tags WHERE story_id = s.id),
		(SELECT count(*) FROM story_comments WHERE story_id = s.id)`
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
		&prev, &prevLine, &next, &nextLine, &bookmarked, &s.Feedback.Vote, &voted, &closed, &s.AreaID, &sources, &tags, &s.Comments)
	if err != nil {
		return story{}, err
	}

	if err := json.Unmarshal([]byte(sources), &s.Sources); err != nil {
		return story{}, err
	}

	if err := json.Unmarshal([]byte(tags), &s.Tags); err != nil {
		return story{}, err
	}

	s.StoryID, s.Ref, s.IngestedAt = strconv.FormatInt(s.ID, 10), module.NewRef(name, s.ID), time.UnixMilli(ingested).UTC()
	s.Feedback.BookmarkedAt, s.Feedback.VotedAt, s.Feedback.ClosedAt = moment(bookmarked), moment(voted), moment(closed)

	if kind != "" {
		s.Media = &shown{media{kind, mediaURL, alt}, strings.HasPrefix(mediaURL, watch)}
	}

	if prev.Valid {
		s.Predecessor = &line{strconv.FormatInt(prev.Int64, 10), prevLine.String}
	}

	if next.Valid {
		s.Successor = &line{strconv.FormatInt(next.Int64, 10), nextLine.String}
	}

	return s, nil
}

// holds reports whether s holds each word of words that is too short for the index.
func (s story) holds(words store.Words) bool {
	return words.Holds(s.Headline, s.Summary, s.Publisher, strings.Join(s.Tags, " "), s.Proposal.Feature, s.Proposal.Rationale, s.Proposal.Experiment)
}

// state is "updated" once another story updates s, else "".
func (s story) state() string {
	if s.Successor != nil {
		return "updated"
	}

	return ""
}

// moment is the time of Unix milliseconds ms in UTC, or nil for none.
func moment(ms sql.NullInt64) *time.Time {
	if !ms.Valid {
		return nil
	}

	t := time.UnixMilli(ms.Int64).UTC()

	return &t
}

// parseID gives the id a story_id or a comment_id names: a positive decimal, written as it is read.
func parseID(field, s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id < 1 || strconv.FormatInt(id, 10) != s {
		return 0, fmt.Errorf("%s %q is not an id, a positive decimal such as \"42\": %w", field, s, store.ErrInvalid)
	}

	return id, nil
}

// create publishes d as a story of the caller, ingested now, unless the caller
// has one of its key, or, when it updates none, of its canonical address: then
// it gives that story as it is, with created false. Only the session cookie and
// the writer's token publish, so the creator is "web" or the writer's name and
// never a name another token was given. A proposal names a project of the
// caller's that is not archived, or none for a new project, and a predecessor
// a story of the caller's that no other story updates yet.
func (f feed) create(ctx context.Context, d draft) (posted, error) {
	c, _ := module.CallerFrom(ctx)

	if c.TokenID != 0 && !f.writer(c) {
		return posted{}, &module.Refusal{Status: http.StatusForbidden, Text: "only the web app and the API token writer_token names publish a story"}
	}

	if err := d.check(); err != nil {
		return posted{}, err
	}

	var (
		a           module.Area
		predecessor int64
	)

	if d.Proposal.Area != "" {
		var err error
		if a, err = f.FindArea(ctx, c.UserID, d.Proposal.Area); err != nil {
			return posted{}, err
		}
	}

	if d.Predecessor != "" {
		var err error
		if predecessor, err = parseID("predecessor", d.Predecessor); err != nil {
			return posted{}, err
		}
	}

	var (
		id      int64
		created bool
		m       media
	)

	if d.Media != nil {
		m = *d.Media
	}

	// The write lock is taken as the transaction begins, so a retry sent at the
	// same time waits for this one and then finds its story.
	err := f.Store.Tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT id FROM stories WHERE user_id = ?1 AND (publication_key = ?2 OR (?3 = 0 AND url = ?4))
			ORDER BY publication_key = ?2 DESC LIMIT 1`, c.UserID, d.Key, predecessor, d.URL).Scan(&id)

		switch {
		case err == nil:
			return nil
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("feed: create: %w", err)
		}

		// After the replay, which gives its story whatever became of its project since.
		switch {
		case a.ID != 0 && a.Kind != "project":
			return fmt.Errorf("a proposal names a project, or none for a new project: %w", store.ErrInvalid)
		case a.Archived:
			return fmt.Errorf("the project %s is archived and takes no proposal: %w", a.Slug, store.ErrInvalid)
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
				return fmt.Errorf("story %s is updated already, by %d: %w", d.Predecessor, next.Int64, store.ErrConflict)
			}
		}

		err = tx.QueryRowContext(ctx, `INSERT INTO stories (user_id, publication_key, created_by, headline, summary, publisher, url, published,
			ingested_at, media_kind, media_url, media_alt, area_id, feature, rationale, experiment, predecessor)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, nullif(?, 0), ?, ?, ?, nullif(?, 0)) RETURNING id`,
			c.UserID, d.Key, c.Source, d.Headline, d.Summary, d.Publisher, d.URL, d.Published, f.Now().UnixMilli(), m.Kind, m.URL, m.Alt,
			a.ID, d.Proposal.Feature, d.Proposal.Rationale, d.Proposal.Experiment, predecessor).Scan(&id)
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

		if _, err := tx.ExecContext(ctx, `INSERT INTO stories_fts (rowid, headline, summary, publisher, tags, feature, rationale, experiment)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, d.Headline, d.Summary, d.Publisher, strings.Join(d.Tags, " "), d.Proposal.Feature,
			d.Proposal.Rationale, d.Proposal.Experiment); err != nil {
			return fmt.Errorf("feed: create: %w", err)
		}

		created = true

		return nil
	})
	if err != nil {
		return posted{}, err
	}

	if created {
		f.Changed(ctx, module.Change{Module: name, Kind: "story", ID: id, Area: a.ID, StoryID: strconv.FormatInt(id, 10)})
	}

	s, err := f.get(ctx, id)

	return posted{s, created}, err
}

// get gives the caller's story with the id.
func (f feed) get(ctx context.Context, id int64) (story, error) {
	c, _ := module.CallerFrom(ctx)

	s, err := scan(f.Store.QueryRowContext(ctx, `SELECT `+columns+` FROM `+joined+` WHERE s.user_id = ? AND s.id = ?`, c.UserID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return story{}, fmt.Errorf("story %d: %w", id, store.ErrNotFound)
	}

	if err != nil {
		return story{}, fmt.Errorf("feed: read: %w", err)
	}

	return s, nil
}

// read gives the caller's story with the id in full: with the project it
// proposes for, its discussion and its state, and the items that link to it.
func (f feed) read(ctx context.Context, id int64) (detail, error) {
	s, err := f.get(ctx, id)
	if err != nil {
		return detail{}, err
	}

	out := detail{story: s}

	if s.Proposal.Area != "" {
		c, _ := module.CallerFrom(ctx)

		a, err := f.FindArea(ctx, c.UserID, s.Proposal.Area)
		if err != nil {
			return detail{}, err
		}

		out.Area = &area{a.Slug, a.Name, a.Archived}
	}

	if out.Thread, err = f.thread(ctx, id); err != nil {
		return detail{}, err
	}

	if out.Discussion, err = f.talk(ctx, f.Store, id); err != nil {
		return detail{}, err
	}

	refs, err := f.LinksTo(ctx, s.Ref)
	if err != nil {
		return detail{}, err
	}

	out.LinkedFrom, err = f.Items(ctx, refs)

	return out, err
}

// The orders of a list.
const (
	latest = "latest"
	added  = "added"
	forYou = "for_you"
	saved  = "saved"
)

// filter is what a list asks for; each field may be left out.
type filter struct {
	Order  string `json:"order,omitempty" jsonschema:"latest, the newest published first; added, the newest added first; for_you, ranked for the owner; or saved, the most recently saved first; latest when left out"`
	Area   string `json:"area,omitempty" jsonschema:"the slug or the name of a project, or personal for the stories that propose a new project"`
	From   string `json:"from,omitempty" jsonschema:"the first day published, YYYY-MM-DD"`
	To     string `json:"to,omitempty" jsonschema:"the last day published, YYYY-MM-DD"`
	Query  string `json:"query,omitempty" jsonschema:"words each story holds in its facts, tags or proposal; part of a word is enough"`
	Before string `json:"before,omitempty" jsonschema:"next, as the page before of the same order gives it, to read on"`
	Limit  int    `json:"limit,omitempty" jsonschema:"the most stories to give, at most 50; 20 when left out"`
}

// page is one page of a list.
type page struct {
	Stories []story `json:"stories"`
	Next    string  `json:"next"` // what to give as before for the next page; "" at the last
	Counts  counts  `json:"counts"`
}

// list gives a page of the caller's stories in the order in asks for, of those
// in keeps: within its area and its days, holding its words, and after where
// its before says the page before ended. Latest gives the newest published
// first, and of one day the newest made first, and its next is the last
// story's story_id; a story was published on its day once and for all, so a
// page read later goes on from where the one before ended. Added uses the
// time the story entered the feed and the same kind of cursor. Saved gives the
// stories bookmarked, the most recently first, and its next holds the last
// one's bookmark, so a story saved or unsaved since moves no page. For you
// gives the ranking of rank, and its next holds the moment of its first page
// and names the tastes it ranked by, so a page goes on in that ranking
// whatever changed since.
func (f feed) list(ctx context.Context, in filter) (page, error) {
	c, _ := module.CallerFrom(ctx)

	switch {
	case !slices.Contains([]string{"", latest, added, forYou, saved}, in.Order):
		return page{}, fmt.Errorf("order %q is latest, added, for_you or saved: %w", in.Order, store.ErrInvalid)
	case in.Limit < 0 || in.Limit > maxPage:
		return page{}, fmt.Errorf("limit is at most %d: %w", maxPage, store.ErrInvalid)
	case in.From != "" && !isDay(in.From) || in.To != "" && !isDay(in.To):
		return page{}, fmt.Errorf("from and to are dates, YYYY-MM-DD: %w", store.ErrInvalid)
	case in.To != "" && in.To < in.From:
		return page{}, fmt.Errorf("to %s is before from %s: %w", in.To, in.From, store.ErrInvalid)
	}

	var area int64

	if in.Area != "" {
		a, err := f.FindArea(ctx, c.UserID, in.Area)
		if err != nil {
			return page{}, err
		}

		area = a.ID
	}

	// ?5 and ?6 are the order's: where the page before ended, or For you's muted sources and moment.
	var (
		where, order string
		after, mark  any = 0, 0
		ranked       cursor
		err          error
	)

	switch in.Order {
	case forYou:
		where, order = ` AND lower(s.publisher) NOT IN (SELECT value FROM json_each(?5)) AND s.ingested_at <= ?6`,
			` ORDER BY s.published DESC, s.id DESC LIMIT `+strconv.Itoa(maxRanked)

		if ranked, err = f.ranking(ctx, in.Before); err == nil {
			after, mark = ranked.Tastes.muted(), ranked.At
		}
	case saved:
		where, order = ` AND f.bookmarked_at IS NOT NULL AND (?5 = 0 OR (f.bookmarked_at, s.id) < (?6, ?5))`, ` ORDER BY f.bookmarked_at DESC, s.id DESC`

		if in.Before != "" {
			var at cursor
			if at, err = parseCursor(in.Before, false); err == nil {
				after, mark = at.After, at.At
			}
		}
	default:
		column := "published"
		if in.Order == added {
			column = "ingested_at"
		}

		where = ` AND (?5 = 0 OR (s.` + column + `, s.id) < (?6, ?5))`
		order = ` ORDER BY s.` + column + ` DESC, s.id DESC`
		after, mark, err = f.storyAfter(ctx, in.Before, column)
	}

	if err != nil {
		return page{}, err
	}

	words := store.SearchWords(in.Query)
	query := `SELECT ` + columns + ` FROM ` + joined + ` WHERE s.user_id = ?1 AND ?2 IN (0, ` + areaOf + `)
		AND s.published >= ?3 AND (?4 = '' OR s.published <= ?4)` + where
	args := []any{c.UserID, area, in.From, in.To, after, mark}

	if words.Match != "" {
		query += ` AND s.id IN (SELECT rowid FROM stories_fts WHERE stories_fts MATCH ?7)`

		args = append(args, words.Match)
	}

	// Only For you is limited, to the stories it ranks: a word too short for
	// the index is looked for here, so the others read their stories in order
	// until one more than a page passes.
	rs, err := f.Store.QueryContext(ctx, query+order, args...)
	if err != nil {
		return page{}, fmt.Errorf("feed: list: %w", err)
	}
	defer rs.Close()

	var (
		found []story
		limit = cmp.Or(in.Limit, defaultPage)
	)

	for (in.Order == forYou || len(found) <= limit) && rs.Next() {
		s, err := scan(rs)
		if err != nil {
			return page{}, fmt.Errorf("feed: list: %w", err)
		}

		if s.holds(words) {
			found = append(found, s)
		}
	}

	if err := rs.Err(); err != nil {
		return page{}, fmt.Errorf("feed: list: %w", err)
	}

	if in.Order == forYou {
		if found, err = rank(found, ranked, cmp.Or(f.Zone, time.UTC)); err != nil {
			return page{}, err
		}
	}

	out := page{Stories: append([]story{}, found[:min(limit, len(found))]...)}

	if len(found) > limit {
		last := out.Stories[limit-1]

		switch in.Order {
		case forYou:
			ranked.After = last.ID
			out.Next = ranked.String()
		case saved:
			out.Next = cursor{After: last.ID, At: last.Feedback.BookmarkedAt.UnixMilli()}.String()
		default:
			out.Next = last.StoryID
		}
	}

	out.Counts, err = f.count(ctx)

	return out, err
}

// storyAfter resolves the last story's sort value from this caller's feed.
func (f feed) storyAfter(ctx context.Context, before, column string) (int64, any, error) {
	if before == "" {
		return 0, "", nil
	}

	c, _ := module.CallerFrom(ctx)

	id, err := parseID("before", before)
	if err != nil {
		return 0, "", err
	}

	var mark any

	err = f.Store.QueryRowContext(ctx, `SELECT `+column+` FROM stories WHERE user_id = ? AND id = ?`, c.UserID, id).Scan(&mark)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", fmt.Errorf("story %d: %w", id, store.ErrNotFound)
	}

	if err != nil {
		return 0, "", fmt.Errorf("feed: list: %w", err)
	}

	return id, mark, nil
}
