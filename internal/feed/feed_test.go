package feed

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/mhersson/recallsynapsis/internal/auth"
	"github.com/mhersson/recallsynapsis/internal/backup"
	"github.com/mhersson/recallsynapsis/internal/config"
	"github.com/mhersson/recallsynapsis/internal/core"
	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// start is the fixture's clock as it begins.
var start = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// writer is the id the fixture's configuration gives as writer_token.
const writer = 7

// fixture is a database whose user ada has a personal area, the project
// Garden and the archived project Attic, and whose user grace has a personal
// area and the project Shed, with the feed as the binary builds it.
type fixture struct {
	dir     string
	st      *store.Store
	core    *core.Service
	feed    feed
	now     time.Time
	users   map[string]int64
	mu      sync.Mutex
	changes []module.Change // what the feed told the open pages, in order
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	fx := openFixture(t, t.TempDir())
	fx.load(t, true)
	fx.people(t)

	return fx
}

// people gives the database its users and their areas.
func (fx *fixture) people(t *testing.T) {
	t.Helper()

	for _, name := range []string{"ada", "grace"} {
		var id int64
		require.NoError(t, fx.st.QueryRowContext(t.Context(), `INSERT INTO users (name, created_at) VALUES (?, 0) RETURNING id`, name).Scan(&id))
		require.NoError(t, fx.core.EnsurePersonal(t.Context(), id))

		fx.users[name] = id
	}

	for user, project := range map[string]string{"ada": "Garden", "grace": "Shed"} {
		_, err := fx.core.CreateProject(t.Context(), module.Caller{UserID: fx.users[user]}, project, "")
		require.NoError(t, err)
	}

	attic, err := fx.core.CreateProject(t.Context(), module.Caller{UserID: fx.users["ada"]}, "Attic", "")
	require.NoError(t, err)

	archived := true
	_, err = fx.core.ChangeArea(t.Context(), module.Caller{UserID: fx.users["ada"], Source: "web"}, attic.ID, core.Change{Archived: &archived})
	require.NoError(t, err)
}

// openFixture opens the database of the data directory dir with auth's and core's migrations.
func openFixture(t *testing.T, dir string) *fixture {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(dir, "recallsynapsis.db"), slices.Concat(auth.Migrations, core.Migrations))
	require.NoError(t, err)

	t.Cleanup(func() { _ = st.Close() })

	return &fixture{dir: dir, st: st, core: core.New(st), now: start, users: map[string]int64{}}
}

// load builds the feed as the binary does, switched on or off, with writer as
// its writer, and gives the modules.
func (fx *fixture) load(t *testing.T, on bool) *core.Modules {
	t.Helper()

	build := func(d module.Deps) module.Module {
		fx.feed = feed{Deps: d, settings: &settings{}}

		return fx.feed.build()
	}

	cfg := &config.Config{Modules: map[string]map[string]any{name: {"enabled": on, "writer_token": int64(writer)}}}

	ms, err := fx.core.LoadModules(t.Context(), []func(module.Deps) module.Module{build}, cfg, module.Deps{
		Now: func() time.Time { return fx.now },
		Changed: func(_ context.Context, c module.Change) {
			fx.mu.Lock()
			defer fx.mu.Unlock()

			fx.changes = append(fx.changes, c)
		},
	})
	require.NoError(t, err)

	return ms
}

// as is a context of the user's request through source: "web" is the session
// cookie, "claude" the writer's token, and any other another token.
func (fx *fixture) as(user, source string) context.Context {
	c := module.Caller{UserID: fx.users[user], Source: source, Write: true}

	switch source {
	case "web":
	case "claude":
		c.TokenID = writer
	default:
		c.TokenID = writer + 1
	}

	return module.WithCaller(context.Background(), c)
}

// news is a story to make with every field a story needs, for no project.
func news(key string) draft {
	return draft{
		Key: key, Headline: "SQLite ships a faster WAL", Summary: "A **new** journal mode.\n\nIt writes less.", Publisher: "SQLite",
		URL: "https://sqlite.org/news/" + key, Published: "2026-12-14",
		Proposal: proposal{Feature: "Try the new journal", Rationale: "Writes wait under load.", Experiment: "Time a week of writes."},
	}
}

// make publishes d as a new story of the user's, as the writer claude.
func (fx *fixture) make(t *testing.T, user string, d draft) story {
	t.Helper()

	p, err := fx.feed.create(fx.as(user, "claude"), d)
	require.NoError(t, err)
	require.True(t, p.Created, "a new story")

	return p.story
}

// say adds p to the discussion of ada's story with the id through source, as
// as takes it, a minute after the fixture's clock, which must make the
// comment, and gives it.
func (fx *fixture) say(t *testing.T, source string, id int64, p post) comment {
	t.Helper()

	fx.now = fx.now.Add(time.Minute)

	got, err := fx.feed.comment(fx.as("ada", source), id, p)
	require.NoError(t, err)
	require.Equal(t, "created", got.Status)

	return got.Comment
}

// prefer sets the user's preference of the publisher, as their session does.
func (fx *fixture) prefer(t *testing.T, user, publisher, pref string) {
	t.Helper()

	_, err := fx.feed.setControls(fx.as(user, "web"), adjust{Sources: []pick{{publisher, pref}}})
	require.NoError(t, err)
}

// told gives what the feed told the open pages of changes of the kind, in order.
func (fx *fixture) told(kind string) []module.Change {
	fx.mu.Lock()
	defer fx.mu.Unlock()

	var out []module.Change

	for _, c := range fx.changes {
		if c.Kind == kind {
			out = append(out, c)
		}
	}

	return out
}

func (fx *fixture) count(t *testing.T, table string) int {
	t.Helper()

	var n int
	require.NoError(t, fx.st.QueryRowContext(t.Context(), `SELECT count(*) FROM `+table).Scan(&n))

	return n
}

func TestAStoryKeepsItsFactsApartFromItsProposal(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)

	d := news("wal")
	d.Sources = []source{{" LWN ", " https://lwn.net/Articles/1/?utm_source=rss "}, {"Hacker News", "https://news.ycombinator.com/item?id=1"}}
	d.Tags = []string{"#SQLite", "databases", "sqlite"}
	d.Media = &media{"image", " /api/notes/1/files/2 ", " A chart of the writes "}
	d.Proposal.Area = "GARDEN"

	s := fx.make(t, "ada", d)

	garden, err := fx.core.Find(t.Context(), fx.users["ada"], "garden")
	require.NoError(t, err)

	assert.Equal(t, story{
		ID: s.ID, StoryID: strconv.FormatInt(s.ID, 10), Ref: module.NewRef("feed", s.ID),
		Key: "wal", Headline: "SQLite ships a faster WAL", Summary: "A **new** journal mode.\n\nIt writes less.", Publisher: "SQLite",
		URL: "https://sqlite.org/news/wal", Published: "2026-12-14",
		Sources:   []source{{"LWN", "https://lwn.net/Articles/1/"}, {"Hacker News", "https://news.ycombinator.com/item?id=1"}},
		Tags:      []string{"databases", "sqlite"},
		Media:     &shown{media{"image", "/api/notes/1/files/2", "A chart of the writes"}, false},
		Proposal:  proposal{Area: "garden", Feature: "Try the new journal", Rationale: "Writes wait under load.", Experiment: "Time a week of writes."},
		CreatedBy: "claude", IngestedAt: start, AreaID: garden.ID,
	}, s, "trimmed, the tracking argument dropped, the tags cleaned once each, the area by its slug, attributed to the writer and ingested now")

	got, err := fx.feed.get(fx.as("ada", "web"), s.ID)
	require.NoError(t, err)
	assert.Equal(t, s, got)

	personal, err := fx.core.Find(t.Context(), fx.users["ada"], "personal")
	require.NoError(t, err)

	bare := news("bare")
	bare.Proposal.Experiment = ""
	bare.Media = &media{"link", "https://youtu.be/dQw4w9WgXcQ?si=share&t=42", "The talk"}
	b := fx.make(t, "ada", bare)
	assert.Empty(t, b.Proposal.Area, "a proposal of a new project names no area")
	assert.Equal(t, personal.ID, b.AreaID, "and is placed in the personal area")
	assert.Equal(t, []source{}, b.Sources)
	assert.Equal(t, []string{}, b.Tags)
	assert.Empty(t, b.Proposal.Experiment)
	assert.Equal(t, &shown{media{"link", "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=42", "The talk"}, true}, b.Media,
		"a video is a link to its watch page, which a click opens")

	assert.Nil(t, fx.make(t, "ada", news("plain")).Media)
}

func TestAnAddressIsKeptAsOneHoweverItWasShared(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ given, want string }{
		{"https://Example.ORG/a?utm_source=x&id=7&FBCLID=y&page=2#part", "https://example.org/a?id=7&page=2#part"},
		{"http://example.org/a?UTM_Campaign=spring&gclid=1&msclkid=2&mc_eid=3", "http://example.org/a"},
		{"https://example.org/search?q=a+b&ref=feed&sort=new", "https://example.org/search?q=a+b&ref=feed&sort=new"},
		{"https://example.org/a?v=1&v=2&utm_medium=mail", "https://example.org/a?v=1&v=2"},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=PL1&utm_source=x", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"},
		{"https://m.youtube.com/watch?feature=share&v=dQw4w9WgXcQ&t=1m5s", "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=1m5s"},
		{"https://youtu.be/dQw4w9WgXcQ?si=abc", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"},
		{"https://youtube.com/shorts/dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"},
		{"https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"},
		{"https://www.youtube.com/watch?v=short&utm_source=x", "https://www.youtube.com/watch?v=short"},
		{"https://www.youtube.com/@sqlite/videos", "https://www.youtube.com/@sqlite/videos"},
	} {
		got := tt.given
		require.NoError(t, cleanURL("url", &got), tt.given)
		assert.Equal(t, tt.want, got, tt.given)
	}
}

func TestAStoryThatBreaksARuleIsRefusedAndSavesNothing(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	theirs := fx.make(t, "grace", news("theirs"))

	tests := []struct {
		name   string
		change func(*draft)
		err    error
	}{
		{"no key", func(d *draft) { d.Key = " " }, store.ErrInvalid},
		{"a key over its cap", func(d *draft) { d.Key = strings.Repeat("k", maxLine+1) }, store.ErrInvalid},
		{"a headline of two lines", func(d *draft) { d.Headline = "One\ntwo" }, store.ErrInvalid},
		{"a headline over its cap", func(d *draft) { d.Headline = strings.Repeat("é", maxLine+1) }, store.ErrInvalid},
		{"a summary over its cap", func(d *draft) { d.Summary = strings.Repeat("é", maxText+1) }, store.ErrInvalid},
		{"no publisher", func(d *draft) { d.Publisher = "" }, store.ErrInvalid},
		{"no rationale", func(d *draft) { d.Proposal.Rationale = "" }, store.ErrInvalid},
		{"an experiment over its cap", func(d *draft) { d.Proposal.Experiment = strings.Repeat("é", maxText+1) }, store.ErrInvalid},
		{"no source", func(d *draft) { d.URL = "" }, store.ErrInvalid},
		{"a script for a source", func(d *draft) { d.URL = "javascript:alert(1)" }, store.ErrInvalid},
		{"data for a source", func(d *draft) { d.URL = "data:text/html,<script>alert(1)</script>" }, store.ErrInvalid},
		{"a file for a source", func(d *draft) { d.URL = "file:///etc/passwd" }, store.ErrInvalid},
		{"a source of another scheme", func(d *draft) { d.URL = "ftp://sqlite.org/news" }, store.ErrInvalid},
		{"a source with no scheme", func(d *draft) { d.URL = "//sqlite.org/news" }, store.ErrInvalid},
		{"an address with a user", func(d *draft) { d.URL = "https://ada:secret@sqlite.org/" }, store.ErrInvalid},
		{"an address with no host", func(d *draft) { d.URL = "https:///news" }, store.ErrInvalid},
		{"an address with a space", func(d *draft) { d.URL = "https://sqlite.org/a b" }, store.ErrInvalid},
		{"an address over its cap", func(d *draft) { d.URL = "https://sqlite.org/" + strings.Repeat("a", maxURL) }, store.ErrInvalid},
		{"a day that is none", func(d *draft) { d.Published = "2026-02-30" }, store.ErrInvalid},
		{"no day", func(d *draft) { d.Published = "" }, store.ErrInvalid},
		{"the canonical source again", func(d *draft) { d.Sources = []source{{"SQLite", d.URL}} }, store.ErrInvalid},
		{"the canonical source again, shared", func(d *draft) { d.Sources = []source{{"SQLite", d.URL + "?utm_source=rss"}} }, store.ErrInvalid},
		{"a source with no publisher", func(d *draft) { d.Sources = []source{{"", "https://lwn.net/"}} }, store.ErrInvalid},
		{"a broken source", func(d *draft) { d.Sources = []source{{"LWN", "https://lwn.net/"}, {"Evil", "javascript:alert(1)"}} }, store.ErrInvalid},
		{"too many sources", func(d *draft) { d.Sources = make([]source, maxSources+1) }, store.ErrInvalid},
		{"too many tags", func(d *draft) { d.Tags = make([]string, maxTags+1) }, store.ErrInvalid},
		{"a tag with a space", func(d *draft) { d.Tags = []string{"two words"} }, store.ErrInvalid},
		{"an image with no alt text", func(d *draft) { d.Media = &media{"image", "/api/notes/1/files/2", ""} }, store.ErrInvalid},
		{"an image of another origin", func(d *draft) { d.Media = &media{"image", "https://sqlite.org/wal.png", "A chart"} }, store.ErrInvalid},
		{"an image of no origin", func(d *draft) { d.Media = &media{"image", "//sqlite.org/api/wal.png", "A chart"} }, store.ErrInvalid},
		{"an image outside the API", func(d *draft) { d.Media = &media{"image", "/assets/wal.png", "A chart"} }, store.ErrInvalid},
		{"an image that climbs out of the API", func(d *draft) { d.Media = &media{"image", "/api/%2e%2e/assets/wal.png", "A chart"} }, store.ErrInvalid},
		{"a link to a script", func(d *draft) { d.Media = &media{"link", "javascript:alert(1)", "A film"} }, store.ErrInvalid},
		{"media of another kind", func(d *draft) { d.Media = &media{"video", "https://sqlite.org/wal.mp4", "A film"} }, store.ErrInvalid},
		{"the personal area", func(d *draft) { d.Proposal.Area = "personal" }, store.ErrInvalid},
		{"an archived project", func(d *draft) { d.Proposal.Area = "attic" }, store.ErrInvalid},
		{"another user's project", func(d *draft) { d.Proposal.Area = "shed" }, store.ErrNotFound},
		{"a predecessor's ref", func(d *draft) { d.Predecessor = string(theirs.Ref) }, store.ErrInvalid},
		{"a predecessor with a sign", func(d *draft) { d.Predecessor = "+" + theirs.StoryID }, store.ErrInvalid},
		{"a predecessor of none", func(d *draft) { d.Predecessor = "0" }, store.ErrInvalid},
		{"another user's story as predecessor", func(d *draft) { d.Predecessor = theirs.StoryID }, store.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := news("refused")
			tt.change(&d)

			_, err := fx.feed.create(fx.as("ada", "claude"), d)
			require.ErrorIs(t, err, tt.err)
		})
	}

	assert.Equal(t, 1, fx.count(t, "stories"), "grace's story alone")
	assert.Equal(t, 0, fx.count(t, "story_sources")+fx.count(t, "story_tags"))
	assert.Len(t, fx.changes, 1, "nothing refused was told")
}

func TestATokenButTheWriterPublishesNothing(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)

	_, err := fx.feed.create(fx.as("ada", "laptop"), news("wal"))
	refusal, ok := errors.AsType[*module.Refusal](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, 403, refusal.Status)
	assert.Equal(t, 0, fx.count(t, "stories"), "another token publishes nothing")

	assert.Equal(t, "claude", fx.make(t, "ada", news("wal")).CreatedBy, "the writer publishes under its own name")

	p, err := fx.feed.create(fx.as("ada", "web"), news("mine"))
	require.NoError(t, err)
	assert.Equal(t, "web", p.CreatedBy, "the owner's session publishes as the web app")

	fx.feed.settings.WriterToken = 0
	_, err = fx.feed.create(fx.as("ada", "claude"), news("none"))
	require.ErrorAs(t, err, &refusal, "with no writer no token publishes")
}

func TestAPublicationIsKeptOnceByItsKeyAndItsAddress(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "claude")
	wal := fx.make(t, "ada", news("wal"))

	again := news("wal")
	again.Headline, again.URL, again.Proposal.Area = "Another headline", "https://sqlite.org/news/other", "garden"

	p, err := fx.feed.create(ada, again)
	require.NoError(t, err)
	assert.Equal(t, posted{wal, false}, p, "a key had already gives its story as it was")

	shared := news("shared")
	shared.URL = "https://SQLITE.org/news/wal?utm_source=mastodon&fbclid=1"

	p, err = fx.feed.create(ada, shared)
	require.NoError(t, err)
	assert.Equal(t, posted{wal, false}, p, "so does another key of the same address")

	shared.URL = "https://sqlite.org/news/wal?page=2"
	p, err = fx.feed.create(ada, shared)
	require.NoError(t, err)
	assert.True(t, p.Created, "a meaningful argument is another address")

	theirs, err := fx.feed.create(fx.as("grace", "claude"), news("wal"))
	require.NoError(t, err)
	assert.True(t, theirs.Created, "a key and an address are the owner's alone")

	assert.Equal(t, 3, fx.count(t, "stories"))
	assert.Equal(t, []module.Change{
		{Module: "feed", Kind: "story", ID: wal.ID, StoryID: wal.StoryID},
		{Module: "feed", Kind: "story", ID: p.ID, StoryID: p.StoryID},
		{Module: "feed", Kind: "story", ID: theirs.ID, StoryID: theirs.StoryID},
	}, fx.changes, "only a story made is told, with its story_id")
}

func TestARetrySentAtOnceGivesTheOneStory(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)

	var (
		wg   sync.WaitGroup
		got  [8]posted
		errs [8]error
	)

	for i := range got {
		wg.Go(func() { got[i], errs[i] = fx.feed.create(fx.as("ada", "claude"), news("wal")) })
	}

	wg.Wait()

	made := 0

	for i, p := range got {
		require.NoError(t, errs[i])
		assert.Equal(t, got[0].StoryID, p.StoryID)

		if p.Created {
			made++
		}
	}

	assert.Equal(t, 1, made, "one call made it, and every other found it")
	assert.Equal(t, 1, fx.count(t, "stories"))
	assert.Len(t, fx.changes, 1)
}

func TestASubstantialUpdateNamesItsPredecessor(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	first := fx.make(t, "ada", news("first"))

	d := news("second")
	d.URL, d.Headline, d.Predecessor = first.URL, "SQLite ships a faster WAL, and fixes it", first.StoryID
	second := fx.make(t, "ada", d)

	assert.Equal(t, &line{first.StoryID, first.Headline}, second.Predecessor)
	assert.Nil(t, second.Successor)
	assert.Equal(t, first.URL, second.URL, "an update may report at the address of what it updates")

	got, err := fx.feed.get(fx.as("ada", "web"), first.ID)
	require.NoError(t, err)
	assert.Equal(t, &line{second.StoryID, second.Headline}, got.Successor)

	got.Successor = nil
	assert.Equal(t, first, got, "the original is kept as it was")

	d = news("fork")
	d.Predecessor = first.StoryID
	_, err = fx.feed.create(fx.as("ada", "claude"), d)
	require.ErrorIs(t, err, store.ErrConflict, "a story is updated by one at most")

	d.Predecessor = second.StoryID
	third := fx.make(t, "ada", d)
	assert.Equal(t, second.StoryID, third.Predecessor.StoryID, "an update of the update goes on the chain")

	p, err := fx.feed.create(fx.as("ada", "claude"), d)
	require.NoError(t, err)
	assert.Equal(t, posted{third, false}, p, "and is sent again as any other")
}

// experiment and idea are the synthetic stories of the tests: one that
// proposes an experiment for the project Garden, and one that proposes a new
// project.
func experiment() draft {
	return draft{
		Key: "lwn-sqlite-wal2", Headline: "SQLite adds a second write-ahead log", Publisher: "LWN",
		Summary: "The **wal2** mode switches between two logs, so a checkpoint never waits for a reader.",
		URL:     "https://lwn.net/Articles/990001/?utm_source=rss", Published: "2026-12-10",
		Sources: []source{{"SQLite Forum", "https://sqlite.org/forum/forumpost/1"}}, Tags: []string{"sqlite", "databases"},
		Media: &media{"link", "https://youtu.be/dQw4w9WgXcQ", "The talk that announced it"},
		Proposal: proposal{
			Area: "garden", Feature: "Try wal2 for the watering log", Rationale: "Checkpoints stall the watering log at dawn.",
			Experiment: "Switch one sensor's log to wal2 for a week and count the stalls.",
		},
	}
}

func idea() draft {
	return draft{
		Key: "hn-soil-sensors", Headline: "Cheap soil sensors go open hardware", Publisher: "Hacker News",
		Summary: "A maker publishes the boards and the firmware of a soil sensor that costs under 5 EUR.",
		URL:     "https://news.ycombinator.com/item?id=4242", Published: "2026-12-14", Tags: []string{"hardware"},
		Proposal: proposal{Feature: "A sensor network for the allotment", Rationale: "Open boards make ten sensors cheap enough to try."},
	}
}

func TestAStoryIsItsOwnersAlone(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ms := fx.load(t, true)
	s := fx.make(t, "ada", experiment())
	grace := fx.as("grace", "web")

	_, err := fx.feed.get(grace, s.ID)
	require.ErrorIs(t, err, store.ErrNotFound)

	_, err = fx.feed.read(grace, s.ID)
	require.ErrorIs(t, err, store.ErrNotFound)

	list, err := fx.feed.list(grace, filter{})
	require.NoError(t, err)
	assert.Equal(t, page{Stories: []story{}}, list)

	_, err = fx.feed.list(grace, filter{Area: "garden"})
	require.ErrorIs(t, err, store.ErrNotFound, "ada's project is no area of grace's")

	_, err = fx.feed.list(grace, filter{Before: s.StoryID})
	require.ErrorIs(t, err, store.ErrNotFound, "nor is her story a place in grace's list")

	groups, err := ms.Search(grace, module.Query{Text: "wal2"})
	require.NoError(t, err)
	assert.Empty(t, groups)

	item, err := ms.Resolve(grace, s.Ref)
	require.NoError(t, err)
	assert.False(t, item.Available, "a link of grace's to ada's story leads nowhere")

	_, err = fx.feed.react(grace, s.ID, react{Bookmarked: new(true)})
	require.ErrorIs(t, err, store.ErrNotFound)

	_, err = fx.feed.comment(grace, s.ID, post{Text: "Mine?", Key: "k"})
	require.ErrorIs(t, err, store.ErrNotFound)

	_, err = fx.feed.thread(grace, s.ID)
	require.ErrorIs(t, err, store.ErrNotFound)

	_, err = fx.feed.comments(grace, s.ID, 0, 0)
	require.ErrorIs(t, err, store.ErrNotFound)

	fx.prefer(t, "ada", "SQLite", "mute")

	mine, err := fx.feed.readControls(grace)
	require.NoError(t, err)
	assert.Equal(t, controls{Sources: []preference{}}, mine)

	_, err = fx.feed.review(grace, reviewIn{})
	require.NoError(t, err)

	assert.Equal(t, 0, fx.count(t, "story_feedback")+fx.count(t, "story_comments"), "grace wrote nothing")
}

func TestLatestGivesEachStoryOnceAPageAtATime(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")

	var made []story

	for i, day := range []string{"2026-12-13", "2026-12-14", "2026-12-14", "2026-12-12", "2026-12-14", "2026-12-13", "2026-12-14"} {
		d := news("n" + strconv.Itoa(i))
		d.Published = day
		made = append(made, fx.make(t, "ada", d))
	}

	fx.make(t, "grace", news("theirs"))

	// The newest published first, and of one day the newest made first.
	want := slices.Clone(made)
	slices.SortFunc(want, func(a, b story) int {
		return cmp.Or(strings.Compare(b.Published, a.Published), cmp.Compare(b.ID, a.ID))
	})

	var (
		got    []story
		before string
	)

	for {
		p, err := fx.feed.list(ada, filter{Limit: 3, Before: before})
		require.NoError(t, err)
		require.NotEmpty(t, p.Stories)
		require.LessOrEqual(t, len(p.Stories), 3)

		got = append(got, p.Stories...)
		if p.Next == "" {
			break
		}

		assert.Equal(t, p.Stories[len(p.Stories)-1].StoryID, p.Next)
		before = p.Next

		if len(got) == 3 {
			d := news("meanwhile")
			d.Published = "2026-12-14"
			fx.make(t, "ada", d)
		}
	}

	assert.Equal(t, want, got, "each story once, in Latest, though one was published on a day of the first page as it was read")

	all, err := fx.feed.list(ada, filter{})
	require.NoError(t, err)
	assert.Len(t, all.Stories, len(made)+1, "20 a page unless asked")
	assert.Empty(t, all.Next)

	tie, err := fx.feed.list(ada, filter{Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, []string{"meanwhile", "n6"}, []string{tie.Stories[0].Key, tie.Stories[1].Key})

	for _, f := range []filter{
		{Limit: maxPage + 1},
		{Limit: -1},
		{Before: "feed:1"},
		{Before: "0"},
		{From: "2026-13-01"},
		{To: "14.12.2026"},
		{From: "2026-12-14", To: "2026-12-13"},
	} {
		_, err := fx.feed.list(ada, f)
		require.ErrorIs(t, err, store.ErrInvalid, "%+v", f)
	}

	for _, f := range []filter{{Before: "999"}, {Area: "orchard"}} {
		_, err := fx.feed.list(ada, f)
		require.ErrorIs(t, err, store.ErrNotFound, "%+v", f)
	}
}

func TestAListKeepsToAProjectDaysAndWords(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "phone")
	fx.make(t, "ada", experiment())
	fx.make(t, "ada", idea())

	theirs := idea()
	theirs.Headline = "Cheap soil sensors for a shed"
	fx.make(t, "grace", theirs)

	keys := func(f filter) []string {
		t.Helper()

		p, err := fx.feed.list(ada, f)
		require.NoError(t, err)

		out := []string{}
		for _, s := range p.Stories {
			out = append(out, s.Key)
		}

		return out
	}

	both := []string{"hn-soil-sensors", "lwn-sqlite-wal2"}
	assert.Equal(t, both, keys(filter{}), "read with a token that may only read")
	assert.Equal(t, both[1:], keys(filter{Area: "Garden"}))
	assert.Equal(t, both[:1], keys(filter{Area: "personal"}), "the personal area holds what proposes a new project")
	assert.Equal(t, both[1:], keys(filter{To: "2026-12-13"}))
	assert.Equal(t, both[:1], keys(filter{From: "2026-12-14", To: "2026-12-14"}))
	assert.Equal(t, both, keys(filter{From: "2026-12-10"}))
	assert.Equal(t, both[1:], keys(filter{Query: "WAL2 reader"}), "words of the facts")
	assert.Equal(t, both[:1], keys(filter{Query: "allotment"}), "words of the proposal")
	assert.Equal(t, both[:1], keys(filter{Query: "hardware"}), "a tag")
	assert.Equal(t, both[:1], keys(filter{Query: "5 EUR"}), "a word too short for the index")
	assert.Equal(t, both[1:], keys(filter{Query: "sensor's", Area: "garden"}))
	assert.Empty(t, keys(filter{Query: "shed"}), "grace's story is hers")
}

func TestSearchFindsTheOwnersStoriesInTheirAreas(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ms := fx.load(t, true)
	ada := fx.as("ada", "phone")
	exp, first := fx.make(t, "ada", experiment()), fx.make(t, "ada", idea())

	update := idea()
	update.Key, update.Headline, update.Predecessor = "hn-soil-sensors-2", "Cheap soil sensors ship", first.StoryID
	second := fx.make(t, "ada", update)

	hits := func(q module.Query) []module.Hit {
		t.Helper()

		groups, err := ms.Search(ada, q)
		require.NoError(t, err)

		if len(groups) == 0 {
			return nil
		}

		require.Len(t, groups, 1)
		assert.Equal(t, "feed", groups[0].Module)

		return groups[0].Hits
	}

	got := hits(module.Query{Text: "soil sensor"})
	require.Len(t, got, 2)

	for _, h := range got {
		assert.Equal(t, "story", h.Kind)
		assert.Equal(t, "personal", h.Area, "a new project's story is in the personal area")
		assert.Equal(t, start, h.ChangedAt)
	}

	byRef := map[module.Ref]module.Hit{got[0].Ref: got[0], got[1].Ref: got[1]}
	assert.Equal(t, "updated", byRef[first.Ref].State, "a story an update follows")
	assert.Empty(t, byRef[second.Ref].State)
	assert.Equal(t, "Cheap soil sensors ship", byRef[second.Ref].Title)
	assert.Contains(t, byRef[second.Ref].Snippet, "soil sensor")

	garden := hits(module.Query{Text: "watering", AreaID: exp.AreaID})
	require.Len(t, garden, 1)
	assert.Equal(t, module.Hit{
		Ref: exp.Ref, Kind: "story", Title: exp.Headline, Snippet: exp.Summary, AreaID: exp.AreaID, Area: "garden", ChangedAt: start,
	}, garden[0])

	assert.Empty(t, hits(module.Query{Text: "soil", AreaID: exp.AreaID}))
	assert.Len(t, hits(module.Query{Text: "5"}), 2, "a short word alone")

	item, err := ms.Resolve(ada, first.Ref)
	require.NoError(t, err)
	assert.Equal(t, module.Item{Ref: first.Ref, Kind: "story", State: "updated", Title: first.Headline, Available: true}, item)

	item, err = ms.Resolve(ada, module.NewRef(name, second.ID+1))
	require.NoError(t, err)
	assert.False(t, item.Available)
}

func TestAStoryReadInFullGivesItsProjectAndItsThread(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	owner := fx.as("ada", "web")
	exp := fx.make(t, "ada", experiment())

	o1 := fx.say(t, "web", exp.ID, post{Text: "Worth a week?", Key: "o1"})
	a1 := fx.say(t, "claude", exp.ID, post{Under: o1.ID, Text: "Yes.", Key: "a1"})
	o2 := fx.say(t, "web", exp.ID, post{Under: a1.ID, Text: "And a month?", Key: "o2"})

	_, err := fx.feed.react(owner, exp.ID, react{Closed: new(true)})
	require.NoError(t, err)

	exp, err = fx.feed.get(owner, exp.ID)
	require.NoError(t, err)

	got, err := fx.feed.read(fx.as("ada", "phone"), exp.ID)
	require.NoError(t, err)
	assert.Equal(t, detail{
		story: exp, Area: &area{"garden", "Garden", false}, Thread: []comment{o1, a1, o2},
		Discussion: talk{Comments: 3, Unanswered: []string{o2.CommentID}, Closed: true}, LinkedFrom: []module.Item{},
	}, got, "read whole, with its discussion closed and the turn left unanswered")

	newer := fx.make(t, "ada", idea())

	got, err = fx.feed.read(owner, newer.ID)
	require.NoError(t, err)
	assert.Nil(t, got.Area, "a new project's story names no project")
	assert.Equal(t, []comment{}, got.Thread)
	assert.Equal(t, talk{Unanswered: []string{}}, got.Discussion)
}

func TestAnArchivedProjectKeepsItsStoriesAndTakesNoNewProposal(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")
	s := fx.make(t, "ada", experiment())

	a, err := fx.core.Find(t.Context(), fx.users["ada"], "garden")
	require.NoError(t, err)

	archived := true
	_, err = fx.core.ChangeArea(t.Context(), module.Caller{UserID: fx.users["ada"], Source: "web"}, a.ID, core.Change{Archived: &archived})
	require.NoError(t, err)

	list, err := fx.feed.list(ada, filter{Area: "garden"})
	require.NoError(t, err)
	assert.Equal(t, page{Stories: []story{s}}, list)

	got, err := fx.feed.read(ada, s.ID)
	require.NoError(t, err)
	assert.Equal(t, &area{"garden", "Garden", true}, got.Area)

	d := experiment()
	d.Key, d.URL = "later", "https://lwn.net/Articles/990002/"
	_, err = fx.feed.create(fx.as("ada", "claude"), d)
	require.ErrorIs(t, err, store.ErrInvalid)

	p, err := fx.feed.create(fx.as("ada", "claude"), experiment())
	require.NoError(t, err)
	assert.Equal(t, posted{s, false}, p, "an archived project's story is given again")
}

func TestFeedbackKeepsBookmarkVoteAndDiscussionApart(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s := fx.make(t, "ada", news("wal"))
	ada := fx.as("ada", "web")

	at := func(minutes int) *time.Time {
		t := start.Add(time.Duration(minutes) * time.Minute)

		return &t
	}

	steps := []struct {
		react react
		want  feedback
	}{
		{react{Bookmarked: new(true)}, feedback{BookmarkedAt: at(0)}},
		{react{Vote: new(1)}, feedback{BookmarkedAt: at(0), Vote: 1, VotedAt: at(1)}},
		{react{Bookmarked: new(true), Vote: new(1)}, feedback{BookmarkedAt: at(0), Vote: 1, VotedAt: at(1)}},
		{react{Vote: new(-1)}, feedback{BookmarkedAt: at(0), Vote: -1, VotedAt: at(3)}},
		{react{Bookmarked: new(false)}, feedback{Vote: -1, VotedAt: at(3)}},
		{react{Closed: new(true)}, feedback{Vote: -1, VotedAt: at(3), ClosedAt: at(5)}},
		{react{Vote: new(0), Closed: new(true)}, feedback{ClosedAt: at(5)}},
		{react{Closed: new(false), Bookmarked: new(true)}, feedback{BookmarkedAt: at(7)}},
	}
	for i, step := range steps {
		fx.now = *at(i)

		got, err := fx.feed.react(ada, s.ID, step.react)
		require.NoError(t, err)
		assert.Equal(t, step.want, got, "step %d", i+1)
	}

	got, err := fx.feed.get(ada, s.ID)
	require.NoError(t, err)
	assert.Equal(t, steps[len(steps)-1].want, got.Feedback)

	_, err = fx.feed.react(ada, s.ID, react{})
	require.ErrorIs(t, err, store.ErrInvalid)

	_, err = fx.feed.react(ada, s.ID, react{Vote: new(2)})
	require.ErrorIs(t, err, store.ErrInvalid)

	_, err = fx.feed.react(ada, s.ID+1, react{Vote: new(1)})
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestPreferencesAndTheDiscussionOptInChangeAllOrNoneAndOnceEach(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")
	set := func(a adjust) (controls, error) { return fx.feed.setControls(ada, a) }

	got, err := fx.feed.readControls(ada)
	require.NoError(t, err)
	assert.Equal(t, controls{Sources: []preference{}}, got, "no preference, and discussion off until the owner turns it on")

	_, err = set(adjust{Sources: []pick{{" SQLite ", "prefer"}, {"LWN", "mute"}}})
	require.NoError(t, err)

	fx.now = start.Add(time.Hour)
	got, err = set(adjust{Discussion: new(false), Sources: []pick{{"sqlite", "prefer"}}})
	require.NoError(t, err)
	assert.Equal(t, controls{Sources: []preference{{pick{"LWN", "mute"}, start}, {pick{"SQLite", "prefer"}, start}}}, got,
		"a publisher in any case, and setting what it has changes nothing")
	assert.Len(t, fx.told("preferences"), 1, "told once, of the change alone")

	got, err = set(adjust{Discussion: new(true), Sources: []pick{{"SQLITE", "mute"}, {"lwn", ""}}})
	require.NoError(t, err)
	assert.Equal(t, controls{Discussion: true, Sources: []preference{{pick{"SQLite", "mute"}, start.Add(time.Hour)}}}, got)

	for _, a := range []adjust{
		{},
		{Sources: []pick{{"Ars", "prefer"}, {"LWN", "love"}}},
		{Discussion: new(false), Sources: []pick{{" ", "mute"}}},
		{Sources: slices.Repeat([]pick{{"LWN", "mute"}}, maxPicks+1)},
	} {
		_, err := set(a)
		require.ErrorIs(t, err, store.ErrInvalid, "%+v", a)
	}

	again, err := fx.feed.readControls(ada)
	require.NoError(t, err)
	assert.Equal(t, got, again, "a refused change saves nothing of itself")
	assert.Len(t, fx.told("preferences"), 2)
	assert.Empty(t, fx.told("comment"), "a setting is no comment")
}

func TestADiscussionIsThreadedAndEachOwnerTurnIsAnsweredOnce(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s := fx.make(t, "ada", news("wal"))
	owner, agent := fx.as("ada", "web"), fx.as("ada", "claude")

	o1 := fx.say(t, "web", s.ID, post{Text: "Is it worth it?", Key: "o1"})
	a1 := fx.say(t, "claude", s.ID, post{Under: o1.ID, Text: "For **writes**, yes.", Key: "a1"})
	o2 := fx.say(t, "web", s.ID, post{Text: "Another thought.", Key: "o2"})
	o3 := fx.say(t, "web", s.ID, post{Under: a1.ID, Text: "Why writes?", Key: "o3"})
	a2 := fx.say(t, "claude", s.ID, post{Under: o2.ID, Text: "Noted.", Key: "a2"})
	a3 := fx.say(t, "claude", s.ID, post{Under: o3.ID, Text: "They wait.", Key: "a3"})

	assert.Equal(t, comment{
		ID: o1.ID, CommentID: strconv.FormatInt(o1.ID, 10), StoryID: s.StoryID, Kind: "owner", Author: "web", Label: "Owner",
		Text: "Is it worth it?", Key: "o1", At: start.Add(time.Minute),
	}, o1)
	assert.Equal(t, comment{
		ID: a1.ID, CommentID: strconv.FormatInt(a1.ID, 10), StoryID: s.StoryID, Kind: "agent", Author: "claude", Label: "Assistant",
		Text: "For **writes**, yes.", Parent: o1.CommentID, Answers: o1.CommentID, Key: "a1", At: start.Add(2 * time.Minute),
	}, a1, "a reply is under the turn it answers, by the writer under its token's name")

	thread, err := fx.feed.thread(owner, s.ID)
	require.NoError(t, err)
	assert.Equal(t, []comment{o1, a1, o3, a3, o2, a2}, thread, "each reply after the comment it is under")

	again, err := fx.feed.comment(agent, s.ID, post{Under: o2.ID, Text: "Noted.", Key: "a2"})
	require.NoError(t, err)
	assert.Equal(t, said{Status: "replayed", Comment: a2, Discussion: talk{Comments: 6, Unanswered: []string{}}}, again,
		"a retry gives the comment it made")

	covered, err := fx.feed.comment(agent, s.ID, post{Under: o1.ID, Text: "Yes, again.", Key: "a4"})
	require.NoError(t, err)
	assert.Equal(t, said{Status: "covered", Comment: a1, Discussion: again.Discussion}, covered, "a turn answered already gives its answer")

	for _, tt := range []struct {
		name   string
		source string
		post   post
		err    error
	}{
		{"a retry key used for another comment", "claude", post{Under: o2.ID, Text: "Changed.", Key: "a2"}, store.ErrConflict},
		{"the owner's retry key", "claude", post{Under: o2.ID, Text: "Another thought.", Key: "o2"}, store.ErrConflict},
		{"a reply that answers none", "claude", post{Text: "Unasked.", Key: "a5"}, store.ErrInvalid},
		{"a reply to a reply", "claude", post{Under: a1.ID, Text: "Self.", Key: "a6"}, store.ErrInvalid},
		{"no text", "web", post{Text: " ", Key: "o5"}, store.ErrInvalid},
		{"no retry key", "web", post{Text: "Hm."}, store.ErrInvalid},
		{"a text over its cap", "web", post{Text: strings.Repeat("é", maxText+1), Key: "o6"}, store.ErrInvalid},
	} {
		_, err := fx.feed.comment(fx.as("ada", tt.source), s.ID, tt.post)
		require.ErrorIs(t, err, tt.err, tt.name)
	}

	_, err = fx.feed.comment(fx.as("ada", "laptop"), s.ID, post{Under: o1.ID, Text: "Me too.", Key: "l1"})
	refusal, ok := errors.AsType[*module.Refusal](err)
	require.True(t, ok, "another token of the owner's replies nothing: %v", err)
	assert.Equal(t, 403, refusal.Status)

	theirs := fx.make(t, "grace", news("theirs"))

	_, err = fx.feed.comment(fx.as("grace", "web"), theirs.ID, post{Text: "Mine.", Key: "o1"})
	require.NoError(t, err, "a retry key is unique among the owner's comments alone")

	o4 := fx.say(t, "web", s.ID, post{Text: "Last one.", Key: "o4"})

	_, err = fx.feed.react(owner, s.ID, react{Closed: new(true)})
	require.NoError(t, err)

	_, err = fx.feed.comment(owner, s.ID, post{Text: "Closed?", Key: "o7"})
	require.ErrorIs(t, err, store.ErrConflict, "a closed discussion takes no comment")

	_, err = fx.feed.comment(agent, s.ID, post{Under: o4.ID, Text: "Late.", Key: "a7"})
	require.ErrorIs(t, err, store.ErrConflict, "nor a reply")

	thread, err = fx.feed.thread(owner, s.ID)
	require.NoError(t, err)
	assert.Len(t, thread, 7, "nothing refused was written")
	assert.Len(t, fx.told("comment"), 5, "each new turn told once")
	assert.Len(t, fx.told("reply"), 3, "and each new reply")
}

func TestAReplyAnswersTheTurnsUpToItsOwnAndALaterOneWaits(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s, other := fx.make(t, "ada", news("wal")), fx.make(t, "ada", news("other"))
	agent := fx.as("ada", "claude")

	// Two comments sent fast, and a reply written to the first alone.
	o1 := fx.say(t, "web", s.ID, post{Text: "Does wal2 need a rebuild?", Key: "o1"})
	o2 := fx.say(t, "web", s.ID, post{Text: "And does it work over NFS?", Key: "o2"})

	r1, err := fx.feed.comment(agent, s.ID, post{Under: o1.ID, Text: "No rebuild.", Key: "r1"})
	require.NoError(t, err)
	assert.Equal(t, said{Status: "created", Comment: r1.Comment, Discussion: talk{Comments: 3, Unanswered: []string{o2.CommentID}}}, r1,
		"the later question waits")

	late, err := fx.feed.comment(agent, s.ID, post{Under: o1.ID, Text: "No rebuild, I think.", Key: "late"})
	require.NoError(t, err)
	assert.Equal(t, said{Status: "covered", Comment: r1.Comment, Discussion: r1.Discussion}, late, "a delayed reply writes nothing")

	// A follow-up under the reply waits with the second, and one reply to it answers both.
	o3 := fx.say(t, "web", s.ID, post{Under: r1.Comment.ID, Text: "Why not?", Key: "o3"})

	r2, err := fx.feed.comment(agent, s.ID, post{Under: o3.ID, Text: "The format stays. NFS locks badly.", Key: "r2"})
	require.NoError(t, err)
	assert.Equal(t, talk{Comments: 5, Unanswered: []string{}}, r2.Discussion)

	thread, err := fx.feed.thread(agent, s.ID)
	require.NoError(t, err)
	assert.Equal(t, []comment{o1, r1.Comment, o3, r2.Comment, o2}, thread, "the follow-up and its answer in the context they follow")

	// Another story's discussion is its own.
	e1 := fx.say(t, "web", other.ID, post{Text: "Elsewhere?", Key: "e1"})

	_, err = fx.feed.comment(agent, s.ID, post{Under: e1.ID, Text: "Here.", Key: "x1"})
	require.ErrorIs(t, err, store.ErrInvalid, "a turn of another story")

	_, err = fx.feed.comment(agent, other.ID, post{Under: o2.ID, Text: "There.", Key: "x2"})
	require.ErrorIs(t, err, store.ErrInvalid)

	elsewhere, err := fx.feed.talk(agent, fx.st, other.ID)
	require.NoError(t, err)
	assert.Equal(t, talk{Comments: 1, Unanswered: []string{e1.CommentID}}, elsewhere)
}

func TestRepliesSentAtOnceAnswerATurnOnce(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s := fx.make(t, "ada", news("wal"))
	turn := fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"})
	agent := fx.as("ada", "claude")

	// Half retry one reply and half are replies of their own, all to the one turn.
	got := make([]said, 16)

	var wg sync.WaitGroup

	for i := range got {
		wg.Go(func() {
			key := "retry"
			if i%2 == 1 {
				key = "own-" + strconv.Itoa(i)
			}

			var err error

			got[i], err = fx.feed.comment(agent, s.ID, post{Under: turn.ID, Text: "Yes.", Key: key})
			assert.NoError(t, err)
		})
	}

	wg.Wait()

	created := 0

	for _, g := range got {
		if g.Status == "created" {
			created++
		} else {
			assert.Contains(t, []string{"replayed", "covered"}, g.Status)
		}

		assert.Equal(t, got[0].Comment, g.Comment, "every call gives the one reply")
	}

	assert.Equal(t, 1, created)
	assert.Equal(t, 2, fx.count(t, "story_comments"))
	assert.Equal(t, 1, fx.count(t, "story_answers"))
	assert.Len(t, fx.told("reply"), 1)
}

func TestOnlyANewOwnerTurnAwaitingAReplyIsQueuedAndWithIt(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s := fx.make(t, "ada", news("wal"))
	owner, agent := fx.as("ada", "web"), fx.as("ada", "claude")

	var queued []string

	fx.feed.enqueue = func(ctx context.Context, tx *sql.Tx, c comment) error {
		var n int
		require.NoError(t, tx.QueryRowContext(ctx, `SELECT count(*) FROM story_comments WHERE id = ?`, c.ID).Scan(&n))
		assert.Equal(t, 1, n, "queued in the turn's own transaction")

		queued = append(queued, c.CommentID)

		return nil
	}

	// Another connection reads only what is committed, so it reads each comment told.
	told := fx.feed.Changed
	fx.feed.Changed = func(ctx context.Context, c module.Change) {
		var n int
		require.NoError(t, fx.st.QueryRowContext(t.Context(), `SELECT count(*) FROM story_comments WHERE id = ?`, c.CommentID).Scan(&n))
		assert.Equal(t, c.CommentID != "", n == 1, "told once committed: %+v", c)

		told(ctx, c)
	}

	quiet, err := fx.feed.comment(owner, s.ID, post{Text: "Noted for later.", Key: "quiet"})
	require.NoError(t, err)
	assert.False(t, quiet.Discussion.Waiting, "no reply is awaited while the owner has not opted in")

	_, err = fx.feed.comment(agent, s.ID, post{Under: quiet.Comment.ID, Text: "Answered by hand.", Key: "by-hand"})
	require.NoError(t, err, "a reply by hand needs no delivery")
	assert.Empty(t, queued)

	_, err = fx.feed.setControls(owner, adjust{Discussion: new(true)})
	require.NoError(t, err)

	turn, err := fx.feed.comment(owner, s.ID, post{Text: "Worth it?", Key: "turn"})
	require.NoError(t, err)
	assert.True(t, turn.Discussion.Waiting)
	assert.Equal(t, []string{turn.Comment.CommentID}, queued)

	again, err := fx.feed.comment(owner, s.ID, post{Text: "Worth it?", Key: "turn"})
	require.NoError(t, err)
	assert.Equal(t, "replayed", again.Status)

	reply, err := fx.feed.comment(agent, s.ID, post{Under: turn.Comment.ID, Text: "Yes.", Key: "yes"})
	require.NoError(t, err)
	assert.False(t, reply.Discussion.Waiting)
	assert.Equal(t, []string{turn.Comment.CommentID}, queued, "neither a retry nor a reply is queued, so no reply calls for another")

	fx.feed.enqueue = func(context.Context, *sql.Tx, comment) error { return errors.New("the queue is full") }

	_, err = fx.feed.comment(owner, s.ID, post{Text: "Lost?", Key: "lost"})
	require.Error(t, err)

	thread, err := fx.feed.thread(owner, s.ID)
	require.NoError(t, err)
	assert.Len(t, thread, 4, "what fails to queue takes its turn with it")
	assert.Len(t, fx.told("comment"), 2, "and tells nothing")
	assert.Len(t, fx.told("reply"), 2)

	fx.feed.settings = &settings{}

	alone, err := fx.feed.comment(owner, s.ID, post{Text: "Anyone?", Key: "alone"})
	require.NoError(t, err)
	assert.False(t, alone.Discussion.Waiting, "a feed with no writer awaits no reply, and queues nothing")
}

func TestAParentIsACommentOfTheSameStory(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	owner := fx.as("ada", "web")
	s, other := fx.make(t, "ada", news("wal")), fx.make(t, "ada", news("other"))
	theirs := fx.make(t, "grace", news("theirs"))
	elsewhere := fx.say(t, "web", other.ID, post{Text: "Elsewhere.", Key: "e"})

	graces, err := fx.feed.comment(fx.as("grace", "web"), theirs.ID, post{Text: "Grace's.", Key: "g"})
	require.NoError(t, err)

	for _, tt := range []struct {
		name   string
		source string
		post   post
	}{
		{"a parent of another story", "web", post{Under: elsewhere.ID, Text: "Here.", Key: "1"}},
		{"a parent of another user's story", "web", post{Under: graces.Comment.ID, Text: "Here.", Key: "2"}},
		{"a parent that is none", "web", post{Under: graces.Comment.ID + 100, Text: "Here.", Key: "3"}},
		{"an answer to another story's turn", "claude", post{Under: elsewhere.ID, Text: "Here.", Key: "4"}},
		{"an answer to another user's turn", "claude", post{Under: graces.Comment.ID, Text: "Here.", Key: "5"}},
	} {
		_, err := fx.feed.comment(fx.as("ada", tt.source), s.ID, tt.post)
		require.ErrorIs(t, err, store.ErrInvalid, tt.name)
	}

	thread, err := fx.feed.thread(owner, s.ID)
	require.NoError(t, err)
	assert.Empty(t, thread)
}

func TestTheDatabaseKeepsEachReferenceWithinItsOwnerAndStory(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ctx := t.Context()
	ada, grace := fx.users["ada"], fx.users["grace"]
	mine, other, theirs := fx.make(t, "ada", news("wal")), fx.make(t, "ada", news("other")), fx.make(t, "grace", news("theirs"))

	turn := fx.say(t, "web", mine.ID, post{Text: "Why?", Key: "turn"})
	reply := fx.say(t, "claude", mine.ID, post{Under: turn.ID, Text: "Because.", Key: "reply"})
	open := fx.say(t, "web", mine.ID, post{Text: "And then?", Key: "open"})

	n := func(id int64) string { return strconv.FormatInt(id, 10) }
	storyRow := func(user int64, key, rest string) string {
		return `INSERT INTO stories (user_id, publication_key, created_by, headline, summary, publisher, url, published, ingested_at,
			media_kind, media_url, media_alt, feature, rationale, experiment, predecessor)
			VALUES (` + n(user) + `, '` + key + `', 'claude', 'h', 's', 'p', 'https://p.org/', '2026-12-14', 0, ` + rest + `)`
	}
	commentRow := func(user, story int64, kind, rest string) string {
		return `INSERT INTO story_comments (user_id, story_id, author_kind, author, label, body, parent_id, answers, request_key, created_at)
			VALUES (` + n(user) + `, ` + n(story) + `, '` + kind + `', 'web', 'l', 'b', ` + rest + `, 0)`
	}
	answerRow := func(user, story, turn, reply int64) string {
		return `INSERT INTO story_answers (user_id, story_id, turn, reply) VALUES (` + n(user) + `, ` + n(story) + `, ` + n(turn) + `, ` + n(reply) + `)`
	}

	for _, tt := range []struct {
		name, sql string
		code      int
	}{
		{"a publication key the owner has", storyRow(ada, "wal", `'', '', '', 'f', 'r', '', NULL`), sqlite3.SQLITE_CONSTRAINT_UNIQUE},
		{"media with no kind", storyRow(ada, "media", `'', 'https://p.org/i.png', '', 'f', 'r', '', NULL`), sqlite3.SQLITE_CONSTRAINT_CHECK},
		{"media of another kind", storyRow(ada, "kind", `'video', 'https://p.org/v', 'v', 'f', 'r', '', NULL`), sqlite3.SQLITE_CONSTRAINT_CHECK},
		{"another owner's predecessor", storyRow(ada, "cross", `'', '', '', 'f', 'r', '', `+n(theirs.ID)), sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY},
		{"another owner's predecessor set", `UPDATE stories SET predecessor = ` + n(mine.ID) + ` WHERE id = ` + n(theirs.ID), sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY},
		{"feedback on another owner's story", `INSERT INTO story_feedback (user_id, story_id, vote) VALUES (` + n(grace) + `, ` + n(mine.ID) + `, 0)`, sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY},
		{"a fourth vote", `INSERT INTO story_feedback (user_id, story_id, vote, voted_at) VALUES (` + n(ada) + `, ` + n(mine.ID) + `, 2, 1)`, sqlite3.SQLITE_CONSTRAINT_CHECK},
		{"a vote with no moment", `INSERT INTO story_feedback (user_id, story_id, vote) VALUES (` + n(ada) + `, ` + n(mine.ID) + `, 1)`, sqlite3.SQLITE_CONSTRAINT_CHECK},
		{"a preference that is none", `INSERT INTO feed_preferences (user_id, publisher, preference, changed_at) VALUES (` + n(ada) + `, 'p', 'love', 0)`, sqlite3.SQLITE_CONSTRAINT_CHECK},
		{"a comment on another owner's story", commentRow(grace, mine.ID, "owner", `NULL, NULL, 'g'`), sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY},
		{"a parent of another story", commentRow(ada, other.ID, "owner", n(turn.ID)+`, NULL, 'parent'`), sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY},
		{"an answer on another story", commentRow(ada, other.ID, "agent", `NULL, `+n(open.ID)+`, 'answer'`), sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY},
		{"an agent's comment that answers none", commentRow(ada, mine.ID, "agent", `NULL, NULL, 'unasked'`), sqlite3.SQLITE_CONSTRAINT_CHECK},
		{"the owner's comment that answers one", commentRow(ada, mine.ID, "owner", `NULL, `+n(turn.ID)+`, 'self'`), sqlite3.SQLITE_CONSTRAINT_CHECK},
		{"a request key the owner has", commentRow(ada, mine.ID, "owner", `NULL, NULL, 'turn'`), sqlite3.SQLITE_CONSTRAINT_UNIQUE},
		{"an answer on another owner's story", answerRow(grace, mine.ID, open.ID, reply.ID), sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY},
		{"an answer of another story's turn", answerRow(ada, other.ID, open.ID, reply.ID), sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY},
		{"a turn answered twice", answerRow(ada, mine.ID, turn.ID, turn.ID), sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY},
	} {
		_, err := fx.st.ExecContext(ctx, tt.sql)

		se, ok := errors.AsType[*sqlite.Error](err)
		require.True(t, ok, "%s: %v", tt.name, err)
		assert.Equal(t, tt.code, se.Code(), tt.name)
	}

	for _, q := range []string{
		storyRow(grace, "wal", `'', '', '', 'f', 'r', '', NULL`),
		commentRow(grace, theirs.ID, "owner", `NULL, NULL, 'turn'`),
	} {
		_, err := fx.st.ExecContext(ctx, q)
		require.NoError(t, err, "a key is unique among one owner's alone")
	}

	// Each row goes with what it names, so a user leaves nothing behind.
	_, err := fx.st.ExecContext(ctx, `UPDATE stories SET predecessor = ? WHERE id = ?`, mine.ID, other.ID)
	require.NoError(t, err)
	_, err = fx.feed.react(fx.as("ada", "web"), mine.ID, react{Vote: new(1)})
	require.NoError(t, err)
	fx.prefer(t, "ada", "p", "mute")
	fx.prefer(t, "grace", "p", "prefer")

	_, err = fx.st.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, ada)
	require.NoError(t, err)

	for table, want := range map[string]int{"stories": 2, "story_comments": 1, "feed_preferences": 1, "story_feedback": 0, "story_answers": 0} {
		assert.Equal(t, want, fx.count(t, table), "grace's alone in %s", table)
	}
}

func TestAFeedSwitchedOffKeepsWhatItHoldsAndOffersNothing(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s, c := seed(t, fx)
	ada := fx.as("ada", "web")

	off := fx.load(t, false)
	assert.Empty(t, off.On(), "a session names no module that is off, and serves no route or tool of it")

	groups, err := off.Search(ada, module.Query{Text: "journal"})
	require.NoError(t, err)
	assert.Empty(t, groups)

	item, err := off.Resolve(ada, s.Ref)
	require.NoError(t, err)
	assert.False(t, item.Available, "a link to a story leads nowhere")

	for _, table := range []string{
		"stories", "story_sources", "story_tags", "story_feedback", "feed_preferences", "feed_settings", "story_comments", "story_answers",
	} {
		assert.Positive(t, fx.count(t, table), table)
	}

	on := fx.load(t, true)
	require.Len(t, on.On(), 1)

	m := on.On()[0]
	tools := []string{}

	for _, tl := range m.Tools {
		tools = append(tools, tl.Name)
	}

	assert.Equal(t, []string{"create_feed_post", "list_feed_posts", "get_feed_post", "reply_feed_comment", "list_feed_feedback"}, tools)
	assert.Len(t, m.Routes, 9)
	assert.Empty(t, m.Jobs)

	got, err := fx.feed.get(ada, s.ID)
	require.NoError(t, err)
	assert.Equal(t, s, got)

	thread, err := fx.feed.thread(ada, s.ID)
	require.NoError(t, err)
	assert.Equal(t, c, thread)

	groups, err = on.Search(ada, module.Query{Text: "journal"})
	require.NoError(t, err)
	require.Len(t, groups, 1)
	assert.Equal(t, s.Ref, groups[0].Hits[0].Ref, "switched on again, it finds what it kept")
}

func TestARestoredBackupHoldsTheFeed(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s, c := seed(t, fx)

	prefs, err := fx.feed.readControls(fx.as("ada", "web"))
	require.NoError(t, err)

	b, err := backup.New(fx.st.DB, fx.dir, &config.Config{Timezone: "UTC", Backup: config.Backup{At: "03:00", Keep: 1}})
	require.NoError(t, err)

	path, err := b.Run(t.Context(), filepath.Join(t.TempDir(), "backup"))
	require.NoError(t, err)

	snapshot, err := os.ReadFile(path)
	require.NoError(t, err)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "recallsynapsis.db"), snapshot, 0o600)) //nolint:gosec // a file in the test's own temporary directory

	restored := openFixture(t, dir)
	restored.users = fx.users
	ms := restored.load(t, true)
	ada := restored.as("ada", "web")

	groups, err := ms.Search(ada, module.Query{Text: "journal"})
	require.NoError(t, err)
	require.Len(t, groups, 1, "the search index is in the backup")
	assert.Equal(t, s.Ref, groups[0].Hits[0].Ref)

	got, err := restored.feed.get(ada, s.ID)
	require.NoError(t, err)
	assert.Equal(t, s, got)

	thread, err := restored.feed.thread(ada, s.ID)
	require.NoError(t, err)
	assert.Equal(t, c, thread)

	gotPrefs, err := restored.feed.readControls(ada)
	require.NoError(t, err)
	assert.Equal(t, prefs, gotPrefs)
}

// schema is every table, index and trigger of the database with its SQL.
func schema(t *testing.T, st *store.Store) []string {
	t.Helper()

	rs, err := st.QueryContext(t.Context(), `SELECT type || ' ' || name || ' ' || coalesce(sql, '') FROM sqlite_schema ORDER BY 1`)
	require.NoError(t, err)

	defer rs.Close()

	var out []string

	for rs.Next() {
		var s string
		require.NoError(t, rs.Scan(&s))

		out = append(out, s)
	}

	require.NoError(t, rs.Err())

	return out
}

func TestADatabaseOfTheFirstSchemaGainsTheCleanOneAndKeepsWhatItHeld(t *testing.T) {
	t.Parallel()

	fx := openFixture(t, t.TempDir())
	first := slices.Clone(migrations[:1])
	first[0].Owner = name
	require.NoError(t, fx.st.Migrate(t.Context(), first))
	fx.people(t)

	// A story and its discussion as the first schema keeps them.
	for _, q := range []string{
		`INSERT INTO stories (id, user_id, publication_key, created_by, headline, summary, publisher, url, published, ingested_at,
			media_kind, media_url, media_alt, feature, rationale, experiment)
			VALUES (1, ` + strconv.FormatInt(fx.users["ada"], 10) + `, 'old', 'claude', 'Rust 2027 is planned', 'The edition is set.', 'Rust Blog',
			'https://blog.rust-lang.org/2027', '2026-12-01', 0, '', '', '', 'Plan the move', 'Editions break little.', '')`,
		`INSERT INTO story_tags (story_id, tag) VALUES (1, 'rust')`,
		`INSERT INTO story_comments (id, user_id, story_id, author_kind, author, label, body, parent_id, answers, request_key, created_at)
			VALUES (1, ` + strconv.FormatInt(fx.users["ada"], 10) + `, 1, 'owner', 'web', 'Ada', 'When?', NULL, NULL, 'o1', 0),
			(2, ` + strconv.FormatInt(fx.users["ada"], 10) + `, 1, 'agent', 'claude', 'Ada too', 'In the spring.', 1, 1, 'a1', 0),
			(3, ` + strconv.FormatInt(fx.users["ada"], 10) + `, 1, 'owner', 'web', 'Ada', 'Which spring?', 2, NULL, 'o2', 0)`,
	} {
		_, err := fx.st.ExecContext(t.Context(), q)
		require.NoError(t, err, q)
	}

	ms := fx.load(t, true)
	assert.Equal(t, schema(t, newFixture(t).st), schema(t, fx.st), "the indexes and the search index a clean database has")

	ada := fx.as("ada", "web")

	for _, text := range []string{"edition", "rust", "move"} {
		groups, err := ms.Search(ada, module.Query{Text: text})
		require.NoError(t, err)
		require.Len(t, groups, 1, text)
		assert.Equal(t, module.Ref("feed:1"), groups[0].Hits[0].Ref, text)
	}

	list, err := fx.feed.list(ada, filter{Query: "planned"})
	require.NoError(t, err)
	require.Len(t, list.Stories, 1)
	assert.Equal(t, "1", list.Stories[0].StoryID)

	assert.Equal(t, "2", fx.make(t, "ada", news("new")).StoryID, "and takes new ones")

	full, err := fx.feed.read(ada, 1)
	require.NoError(t, err)
	assert.Equal(t, talk{Comments: 3, Unanswered: []string{"3"}}, full.Discussion, "a turn answered before stays answered")

	for _, c := range full.Thread {
		assert.Equal(t, map[string]string{"owner": "Owner", "agent": "Assistant"}[c.Kind], c.Label, "a label of its author's kind alone")
	}
}

// seed gives ada a story in Garden with every field, feedback, a preference
// and a discussion of two turns, and gives the story and its thread.
func seed(t *testing.T, fx *fixture) (story, []comment) {
	t.Helper()

	d := news("wal")
	d.Sources, d.Tags = []source{{"LWN", "https://lwn.net/Articles/1/"}}, []string{"sqlite"}
	d.Media, d.Proposal.Area = &media{"link", "https://sqlite.org/wal.html", "The WAL page"}, "garden"
	s := fx.make(t, "ada", d)
	owner := fx.as("ada", "web")

	_, err := fx.feed.react(owner, s.ID, react{Bookmarked: new(true), Vote: new(1)})
	require.NoError(t, err)
	_, err = fx.feed.setControls(owner, adjust{Discussion: new(true), Sources: []pick{{"LWN", "prefer"}}})
	require.NoError(t, err)

	turn := fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"})
	fx.say(t, "claude", s.ID, post{Under: turn.ID, Text: "Yes.", Key: "reply"})

	s, err = fx.feed.get(owner, s.ID)
	require.NoError(t, err)

	thread, err := fx.feed.thread(owner, s.ID)
	require.NoError(t, err)
	require.Len(t, thread, 2)

	return s, thread
}
