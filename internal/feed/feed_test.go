package feed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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

// fixture is a database whose user ada has a personal area, the project
// Garden and the archived project Attic, and whose user grace has a personal
// area and the project Shed, with the feed as the binary builds it.
type fixture struct {
	dir   string
	st    *store.Store
	core  *core.Service
	feed  feed
	now   time.Time
	users map[string]int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	fx := openFixture(t, t.TempDir())
	fx.load(t, true)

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

	return fx
}

// openFixture opens the database of the data directory dir with auth's and core's migrations.
func openFixture(t *testing.T, dir string) *fixture {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(dir, "recallsynapsis.db"), slices.Concat(auth.Migrations, core.Migrations))
	require.NoError(t, err)

	t.Cleanup(func() { _ = st.Close() })

	return &fixture{dir: dir, st: st, core: core.New(st), now: start, users: map[string]int64{}}
}

// load builds the feed as the binary does, switched on or off, and gives the
// modules switched on.
func (fx *fixture) load(t *testing.T, on bool) []module.Module {
	t.Helper()

	build := func(d module.Deps) module.Module {
		fx.feed = feed{d}

		return New(d)
	}

	cfg := &config.Config{Modules: map[string]map[string]any{name: {"enabled": on}}}

	ms, err := fx.core.LoadModules(t.Context(), []func(module.Deps) module.Module{build}, cfg, module.Deps{Now: func() time.Time { return fx.now }})
	require.NoError(t, err)

	return ms.On()
}

// as is a context of the user's request through source, "web" for the session cookie.
func (fx *fixture) as(user, source string) context.Context {
	return module.WithCaller(context.Background(), module.Caller{UserID: fx.users[user], Source: source, Write: true})
}

// news is a story to make with every field a story needs, for no project.
func news(key string) draft {
	return draft{
		Key: key, Headline: "SQLite ships a faster WAL", Summary: "A **new** journal mode.\n\nIt writes less.", Publisher: "SQLite",
		URL: "https://sqlite.org/news/" + key, Published: "2026-12-14",
		Proposal: proposal{Feature: "Try the new journal", Rationale: "Writes wait under load.", Experiment: "Time a week of writes."},
	}
}

// make makes a story of the user's from d, as the agent claude.
func (fx *fixture) make(t *testing.T, user string, d draft) story {
	t.Helper()

	s, err := fx.feed.create(fx.as(user, "claude"), d)
	require.NoError(t, err)

	return s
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
	d.Sources = []source{{" LWN ", " https://lwn.net/Articles/1/ "}, {"Hacker News", "https://news.ycombinator.com/item?id=1"}}
	d.Tags = []string{"#SQLite", "databases", "sqlite"}
	d.Media = &media{"image", "https://sqlite.org/wal.png", " A chart of the writes "}
	d.Proposal.Area = "GARDEN"

	s := fx.make(t, "ada", d)

	assert.Equal(t, story{
		ID: s.ID, Ref: module.NewRef("feed", s.ID),
		Key: "wal", Headline: "SQLite ships a faster WAL", Summary: "A **new** journal mode.\n\nIt writes less.", Publisher: "SQLite",
		URL: "https://sqlite.org/news/wal", Published: "2026-12-14",
		Sources:   []source{{"LWN", "https://lwn.net/Articles/1/"}, {"Hacker News", "https://news.ycombinator.com/item?id=1"}},
		Tags:      []string{"databases", "sqlite"},
		Media:     &media{"image", "https://sqlite.org/wal.png", "A chart of the writes"},
		Proposal:  proposal{Area: "garden", Feature: "Try the new journal", Rationale: "Writes wait under load.", Experiment: "Time a week of writes."},
		CreatedBy: "claude", IngestedAt: start,
	}, s, "trimmed, the tags cleaned once each, the area by its slug, attributed to the token and ingested now")

	got, err := fx.feed.get(fx.as("ada", "web"), s.ID)
	require.NoError(t, err)
	assert.Equal(t, s, got)

	bare := fx.make(t, "ada", news("bare"))
	assert.Empty(t, bare.Proposal.Area, "a proposal of a new project names no area")
	assert.Equal(t, []source{}, bare.Sources)
	assert.Equal(t, []string{}, bare.Tags)
	assert.Nil(t, bare.Media)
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
		{"a headline of two lines", func(d *draft) { d.Headline = "One\ntwo" }, store.ErrInvalid},
		{"a headline over its cap", func(d *draft) { d.Headline = strings.Repeat("é", maxLine+1) }, store.ErrInvalid},
		{"a summary over its cap", func(d *draft) { d.Summary = strings.Repeat("é", maxText+1) }, store.ErrInvalid},
		{"no publisher", func(d *draft) { d.Publisher = "" }, store.ErrInvalid},
		{"no rationale", func(d *draft) { d.Proposal.Rationale = "" }, store.ErrInvalid},
		{"a script for a source", func(d *draft) { d.URL = "javascript:alert(1)" }, store.ErrInvalid},
		{"an address with a user", func(d *draft) { d.URL = "https://ada:secret@sqlite.org/" }, store.ErrInvalid},
		{"an address with no host", func(d *draft) { d.URL = "https:///news" }, store.ErrInvalid},
		{"a day that is none", func(d *draft) { d.Published = "2026-02-30" }, store.ErrInvalid},
		{"the canonical source again", func(d *draft) { d.Sources = []source{{"SQLite", d.URL}} }, store.ErrInvalid},
		{"a source with no publisher", func(d *draft) { d.Sources = []source{{"", "https://lwn.net/"}} }, store.ErrInvalid},
		{"too many sources", func(d *draft) { d.Sources = make([]source, maxSources+1) }, store.ErrInvalid},
		{"too many tags", func(d *draft) { d.Tags = make([]string, maxTags+1) }, store.ErrInvalid},
		{"a tag with a space", func(d *draft) { d.Tags = []string{"two words"} }, store.ErrInvalid},
		{"an image with no alt text", func(d *draft) { d.Media = &media{"image", "https://sqlite.org/wal.png", ""} }, store.ErrInvalid},
		{"media of another kind", func(d *draft) { d.Media = &media{"video", "https://sqlite.org/wal.mp4", "A film"} }, store.ErrInvalid},
		{"the personal area", func(d *draft) { d.Proposal.Area = "personal" }, store.ErrInvalid},
		{"an archived project", func(d *draft) { d.Proposal.Area = "attic" }, store.ErrInvalid},
		{"another user's project", func(d *draft) { d.Proposal.Area = "shed" }, store.ErrNotFound},
		{"a predecessor of another module", func(d *draft) { d.Predecessor = "notes:1" }, store.ErrInvalid},
		{"another user's story as predecessor", func(d *draft) { d.Predecessor = theirs.Ref }, store.ErrNotFound},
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
}

func TestAPublicationKeyIsUniqueAmongTheOwnersStoriesAlone(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	fx.make(t, "ada", news("wal"))

	d := news("wal")
	d.URL = "https://sqlite.org/news/other"

	_, err := fx.feed.create(fx.as("ada", "claude"), d)
	require.ErrorIs(t, err, store.ErrConflict)

	fx.make(t, "grace", news("wal"))
}

func TestASubstantialUpdateNamesItsPredecessor(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	first := fx.make(t, "ada", news("first"))

	d := news("second")
	d.Predecessor = first.Ref
	second := fx.make(t, "ada", d)

	assert.Equal(t, &line{first.Ref, first.Headline}, second.Predecessor)
	assert.Nil(t, second.Successor)

	got, err := fx.feed.get(fx.as("ada", "web"), first.ID)
	require.NoError(t, err)
	assert.Equal(t, &line{second.Ref, second.Headline}, got.Successor)

	d = news("fork")
	d.Predecessor = first.Ref
	_, err = fx.feed.create(fx.as("ada", "claude"), d)
	require.ErrorIs(t, err, store.ErrConflict, "a story is updated by one at most")

	d.Predecessor = second.Ref
	third := fx.make(t, "ada", d)
	assert.Equal(t, second.Ref, third.Predecessor.Ref, "an update of the update goes on the chain")
}

func TestAStoryIsItsOwnersAlone(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s := fx.make(t, "ada", news("wal"))
	grace := fx.as("grace", "web")

	_, err := fx.feed.get(grace, s.ID)
	require.ErrorIs(t, err, store.ErrNotFound)

	list, err := fx.feed.list(grace, "", 0)
	require.NoError(t, err)
	assert.Empty(t, list)

	_, err = fx.feed.list(grace, "garden", 0)
	require.ErrorIs(t, err, store.ErrNotFound, "ada's project is no area of grace's")

	_, err = fx.feed.react(grace, s.ID, react{Bookmarked: new(true)})
	require.ErrorIs(t, err, store.ErrNotFound)

	_, err = fx.feed.comment(grace, s.ID, say{Body: "Mine?", Key: "k"})
	require.ErrorIs(t, err, store.ErrNotFound)

	_, err = fx.feed.thread(grace, s.ID)
	require.ErrorIs(t, err, store.ErrNotFound)

	require.NoError(t, fx.feed.prefer(fx.as("ada", "web"), "SQLite", "mute"))

	prefs, err := fx.feed.preferences(grace)
	require.NoError(t, err)
	assert.Empty(t, prefs)

	assert.Equal(t, 0, fx.count(t, "story_feedback")+fx.count(t, "story_comments"), "grace wrote nothing")
}

func TestAListGivesTheNewestFirstByProjectAPageAtATime(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")

	var made []story

	for i := range page + 1 {
		d := news("n" + strings.Repeat("x", i))
		if i%2 == 0 {
			d.Proposal.Area = "garden"
		}

		made = append(made, fx.make(t, "ada", d))
	}

	fx.make(t, "grace", news("theirs"))

	first, err := fx.feed.list(ada, "", 0)
	require.NoError(t, err)
	require.Len(t, first, page)
	assert.Equal(t, made[page].ID, first[0].ID, "the newest first")
	assert.Equal(t, made[1].ID, first[page-1].ID)

	rest, err := fx.feed.list(ada, "", first[page-1].ID)
	require.NoError(t, err)
	assert.Equal(t, []story{made[0]}, rest)

	garden, err := fx.feed.list(ada, "Garden", 0)
	require.NoError(t, err)
	require.Len(t, garden, page/2+1)

	for _, s := range garden {
		assert.Equal(t, "garden", s.Proposal.Area)
	}
}

func TestAnArchivedProjectKeepsItsStoriesAndTakesNoNewProposal(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")

	d := news("wal")
	d.Proposal.Area = "garden"
	s := fx.make(t, "ada", d)

	a, err := fx.core.Find(t.Context(), fx.users["ada"], "garden")
	require.NoError(t, err)

	archived := true
	_, err = fx.core.ChangeArea(t.Context(), module.Caller{UserID: fx.users["ada"], Source: "web"}, a.ID, core.Change{Archived: &archived})
	require.NoError(t, err)

	list, err := fx.feed.list(ada, "garden", 0)
	require.NoError(t, err)
	assert.Equal(t, []story{s}, list)

	d.Key = "later"
	_, err = fx.feed.create(fx.as("ada", "claude"), d)
	require.ErrorIs(t, err, store.ErrInvalid)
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

func TestAPreferenceIsOfAPublisherInAnyCase(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")

	require.NoError(t, fx.feed.prefer(ada, " SQLite ", "prefer"))
	require.NoError(t, fx.feed.prefer(ada, "LWN", "mute"))

	fx.now = start.Add(time.Hour)
	require.NoError(t, fx.feed.prefer(ada, "sqlite", "prefer"))

	got, err := fx.feed.preferences(ada)
	require.NoError(t, err)
	assert.Equal(t, []preference{{"LWN", "mute", start}, {"SQLite", "prefer", start}}, got, "setting the one it has changes nothing")

	require.NoError(t, fx.feed.prefer(ada, "SQLITE", "mute"))
	require.NoError(t, fx.feed.prefer(ada, "lwn", ""))

	got, err = fx.feed.preferences(ada)
	require.NoError(t, err)
	assert.Equal(t, []preference{{"SQLite", "mute", start.Add(time.Hour)}}, got)

	require.ErrorIs(t, fx.feed.prefer(ada, "LWN", "love"), store.ErrInvalid)
	require.ErrorIs(t, fx.feed.prefer(ada, " ", "mute"), store.ErrInvalid)
}

func TestADiscussionIsThreadedAndEachOwnerTurnIsAnsweredOnce(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s := fx.make(t, "ada", news("wal"))
	owner, agent := fx.as("ada", "web"), fx.as("ada", "claude")

	post := func(ctx context.Context, in say) comment {
		t.Helper()

		fx.now = fx.now.Add(time.Minute)

		c, err := fx.feed.comment(ctx, s.ID, in)
		require.NoError(t, err)

		return c
	}

	o1 := post(owner, say{Label: "Ada", Body: "Is it worth it?", Key: "o1"})
	a1 := post(agent, say{Parent: o1.ID, Answers: o1.ID, Label: "Claude", Body: "For **writes**, yes.", Key: "a1"})
	o2 := post(owner, say{Label: "Ada", Body: "Another thought.", Key: "o2"})
	o3 := post(owner, say{Parent: a1.ID, Label: "Ada", Body: "Why writes?", Key: "o3"})
	a2 := post(agent, say{Parent: o2.ID, Answers: o2.ID, Body: "Noted.", Key: "a2"})
	a3 := post(agent, say{Parent: o3.ID, Answers: o3.ID, Label: "Claude", Body: "They wait.", Key: "a3"})

	assert.Equal(t, comment{
		ID: a1.ID, Story: s.Ref, Kind: "agent", Author: "claude", Label: "Claude", Body: "For **writes**, yes.", Parent: o1.ID, Answers: o1.ID,
		Key: "a1", At: start.Add(2 * time.Minute),
	}, a1)
	assert.Equal(t, comment{ID: o1.ID, Story: s.Ref, Kind: "owner", Author: "web", Label: "Ada", Body: "Is it worth it?", Key: "o1", At: start.Add(time.Minute)}, o1)
	assert.Equal(t, "claude", a2.Label, "an author left out is its source")

	thread, err := fx.feed.thread(owner, s.ID)
	require.NoError(t, err)
	assert.Equal(t, []comment{o1, a1, o3, a3, o2, a2}, thread, "each reply after the comment it is under")

	again := post(agent, say{Parent: o2.ID, Answers: o2.ID, Body: "Noted.", Key: "a2"})
	assert.Equal(t, a2, again, "a request sent again gives the comment it made")

	tests := []struct {
		name   string
		source string
		say    say
		err    error
	}{
		{"a request key used for another comment", "claude", say{Parent: o2.ID, Answers: o2.ID, Body: "Changed.", Key: "a2"}, store.ErrConflict},
		{"a turn answered already", "claude", say{Answers: o1.ID, Body: "Again.", Key: "a4"}, store.ErrConflict},
		{"an agent's comment that answers none", "claude", say{Body: "Unasked.", Key: "a5"}, store.ErrInvalid},
		{"an agent's answer to an agent", "claude", say{Answers: a1.ID, Body: "Self.", Key: "a6"}, store.ErrInvalid},
		{"the owner's comment that answers one", "web", say{Answers: o2.ID, Body: "Me.", Key: "o4"}, store.ErrInvalid},
		{"no body", "web", say{Body: " ", Key: "o5"}, store.ErrInvalid},
		{"no request key", "web", say{Body: "Hm."}, store.ErrInvalid},
		{"a body over its cap", "web", say{Body: strings.Repeat("é", maxText+1), Key: "o6"}, store.ErrInvalid},
	}
	for _, tt := range tests {
		_, err := fx.feed.comment(fx.as("ada", tt.source), s.ID, tt.say)
		require.ErrorIs(t, err, tt.err, tt.name)
	}

	theirs := fx.make(t, "grace", news("theirs"))

	_, err = fx.feed.comment(fx.as("grace", "web"), theirs.ID, say{Body: "Mine.", Key: "o1"})
	require.NoError(t, err, "a request key is unique among the owner's comments alone")

	_, err = fx.feed.react(owner, s.ID, react{Closed: new(true)})
	require.NoError(t, err)

	_, err = fx.feed.comment(owner, s.ID, say{Body: "Closed?", Key: "o7"})
	require.ErrorIs(t, err, store.ErrConflict, "a closed discussion takes no comment")

	thread, err = fx.feed.thread(owner, s.ID)
	require.NoError(t, err)
	assert.Len(t, thread, 6, "nothing refused was written")
}

func TestAParentIsACommentOfTheSameStory(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	owner := fx.as("ada", "web")
	s, other := fx.make(t, "ada", news("wal")), fx.make(t, "ada", news("other"))
	theirs := fx.make(t, "grace", news("theirs"))

	elsewhere, err := fx.feed.comment(owner, other.ID, say{Body: "Elsewhere.", Key: "e"})
	require.NoError(t, err)

	graces, err := fx.feed.comment(fx.as("grace", "web"), theirs.ID, say{Body: "Grace's.", Key: "g"})
	require.NoError(t, err)

	for _, tt := range []struct {
		name   string
		source string
		say    say
	}{
		{"a parent of another story", "web", say{Parent: elsewhere.ID, Body: "Here.", Key: "1"}},
		{"a parent of another user's story", "web", say{Parent: graces.ID, Body: "Here.", Key: "2"}},
		{"a parent that is none", "web", say{Parent: graces.ID + 100, Body: "Here.", Key: "3"}},
		{"an answer to another story", "claude", say{Answers: elsewhere.ID, Body: "Here.", Key: "4"}},
	} {
		_, err := fx.feed.comment(fx.as("ada", tt.source), s.ID, tt.say)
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

	turn, err := fx.feed.comment(fx.as("ada", "web"), mine.ID, say{Body: "Why?", Key: "turn"})
	require.NoError(t, err)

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
		{"an answer on another story", commentRow(ada, other.ID, "agent", `NULL, `+n(turn.ID)+`, 'answer'`), sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY},
		{"an agent's comment that answers none", commentRow(ada, mine.ID, "agent", `NULL, NULL, 'unasked'`), sqlite3.SQLITE_CONSTRAINT_CHECK},
		{"the owner's comment that answers one", commentRow(ada, mine.ID, "owner", `NULL, `+n(turn.ID)+`, 'self'`), sqlite3.SQLITE_CONSTRAINT_CHECK},
		{"a request key the owner has", commentRow(ada, mine.ID, "owner", `NULL, NULL, 'turn'`), sqlite3.SQLITE_CONSTRAINT_UNIQUE},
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
	_, err = fx.st.ExecContext(ctx, `UPDATE stories SET predecessor = ? WHERE id = ?`, mine.ID, other.ID)
	require.NoError(t, err)
	_, err = fx.feed.react(fx.as("ada", "web"), mine.ID, react{Vote: new(1)})
	require.NoError(t, err)
	require.NoError(t, fx.feed.prefer(fx.as("ada", "web"), "p", "mute"))
	require.NoError(t, fx.feed.prefer(fx.as("grace", "web"), "p", "prefer"))

	_, err = fx.st.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, ada)
	require.NoError(t, err)

	for table, want := range map[string]int{"stories": 2, "story_comments": 1, "feed_preferences": 1, "story_feedback": 0} {
		assert.Equal(t, want, fx.count(t, table), "grace's alone in %s", table)
	}
}

func TestAFeedSwitchedOffKeepsWhatItHoldsAndOffersNothing(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s, c := seed(t, fx)

	assert.Empty(t, fx.load(t, false), "a session names no module that is off")

	for _, table := range []string{"stories", "story_sources", "story_tags", "story_feedback", "feed_preferences", "story_comments"} {
		assert.Positive(t, fx.count(t, table), table)
	}

	on := fx.load(t, true)
	require.Len(t, on, 1)
	assert.Equal(t, "feed", on[0].Name)
	assert.Empty(t, on[0].Routes, "nothing at run time yet")
	assert.Empty(t, on[0].Tools)
	assert.Empty(t, on[0].Jobs)
	assert.Nil(t, on[0].Search)
	assert.Nil(t, on[0].Resolve)

	got, err := fx.feed.get(fx.as("ada", "web"), s.ID)
	require.NoError(t, err)
	assert.Equal(t, s, got)

	thread, err := fx.feed.thread(fx.as("ada", "web"), s.ID)
	require.NoError(t, err)
	assert.Equal(t, c, thread)
}

func TestARestoredBackupHoldsTheFeed(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s, c := seed(t, fx)

	prefs, err := fx.feed.preferences(fx.as("ada", "web"))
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
	restored.load(t, true)
	ada := restored.as("ada", "web")

	got, err := restored.feed.get(ada, s.ID)
	require.NoError(t, err)
	assert.Equal(t, s, got)

	thread, err := restored.feed.thread(ada, s.ID)
	require.NoError(t, err)
	assert.Equal(t, c, thread)

	gotPrefs, err := restored.feed.preferences(ada)
	require.NoError(t, err)
	assert.Equal(t, prefs, gotPrefs)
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
	require.NoError(t, fx.feed.prefer(owner, "LWN", "prefer"))

	turn, err := fx.feed.comment(owner, s.ID, say{Body: "Worth it?", Key: "turn"})
	require.NoError(t, err)

	_, err = fx.feed.comment(fx.as("ada", "claude"), s.ID, say{Parent: turn.ID, Answers: turn.ID, Body: "Yes.", Key: "reply"})
	require.NoError(t, err)

	s, err = fx.feed.get(owner, s.ID)
	require.NoError(t, err)

	thread, err := fx.feed.thread(owner, s.ID)
	require.NoError(t, err)
	require.Len(t, thread, 2)

	return s, thread
}
