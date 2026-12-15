package feed

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// tale is a story of the publisher, published on the day with the tags, for
// the project area or, when area is "", a new one.
func tale(key, publisher, day, area string, tags ...string) draft {
	d := news(key)
	d.Publisher, d.Published, d.Proposal.Area, d.Tags = publisher, day, area, tags

	return d
}

// ids gives the ids of the stories of p, in order.
func ids(p page) []int64 {
	out := []int64{}

	for _, s := range p.Stories {
		out = append(out, s.ID)
	}

	return out
}

func TestAFeedbackChangeIsToldOnceAndNoneIsAComment(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	s, other := fx.make(t, "ada", experiment()), fx.make(t, "ada", news("other"))
	ada := fx.as("ada", "web")

	for i, step := range []struct {
		react react
		told  int
	}{
		{react{Vote: new(1)}, 1},
		{react{Vote: new(1)}, 1},
		{react{Bookmarked: new(true)}, 2},
		{react{Bookmarked: new(true), Vote: new(1)}, 2},
		{react{Vote: new(-1)}, 3},
		{react{Vote: new(0)}, 4},
		{react{Vote: new(0)}, 4},
		{react{Bookmarked: new(false)}, 5},
		{react{Bookmarked: new(false)}, 5},
	} {
		fx.now = start.Add(time.Duration(i) * time.Minute)

		_, err := fx.feed.react(ada, s.ID, step.react)
		require.NoError(t, err)
		assert.Len(t, fx.told("feedback"), step.told, "step %d", i+1)
	}

	_, err := fx.feed.react(ada, other.ID, react{Vote: new(0), Bookmarked: new(false)})
	require.NoError(t, err)

	area, err := fx.core.Find(t.Context(), fx.users["ada"], "garden")
	require.NoError(t, err)
	assert.Equal(t, module.Change{Module: name, Kind: "feedback", ID: s.ID, Area: area.ID, StoryID: s.StoryID}, fx.told("feedback")[0])
	assert.Len(t, fx.told("feedback"), 5, "clearing what was never set changes nothing")
	assert.Empty(t, fx.told("comment"), "a vote and a bookmark are no comment")

	n, err := fx.feed.count(ada)
	require.NoError(t, err)
	assert.Equal(t, counts{}, n)
}

func TestAReviewGivesRecentFeedbackAndWhatForYouWeighs(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")
	wal, rust, wal2 := fx.make(t, "ada", tale("wal", "LWN", "2026-12-10", "garden", "sqlite")),
		fx.make(t, "ada", tale("rust", "Ars", "2026-12-11", "", "rust")), fx.make(t, "ada", tale("wal2", "lwn", "2026-12-12", "", "sqlite"))

	for i, r := range []struct {
		id    int64
		react react
	}{{wal.ID, react{Vote: new(1)}}, {rust.ID, react{Bookmarked: new(true)}}, {wal2.ID, react{Vote: new(1)}}} {
		fx.now = start.Add(time.Duration(i+1) * time.Minute)

		_, err := fx.feed.react(ada, r.id, r.react)
		require.NoError(t, err)
	}

	_, err := fx.feed.setControls(ada, adjust{Sources: []pick{{"Hacker News", "prefer"}, {"ars", "mute"}}})
	require.NoError(t, err)

	got, err := fx.feed.review(ada, reviewIn{Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, []reaction{
		{line{wal2.StoryID, wal2.Headline}, "lwn", []string{"sqlite"}, "", feedback{Vote: 1, VotedAt: new(start.Add(3 * time.Minute))}},
		{line{rust.StoryID, rust.Headline}, "Ars", []string{"rust"}, "", feedback{BookmarkedAt: new(start.Add(2 * time.Minute))}},
	}, got.Recent, "the latest first, at most the limit")
	assert.Equal(t, tastes{
		Topics: []taste{{"sqlite", 2, "", 0.5}},
		Sources: []taste{
			{"ars", 0, "mute", 0}, {"Hacker News", 0, "prefer", preferDays}, {"lwn", 2, "", 0.5},
		},
	}, got.Preferences, "a publisher in any case, the owner's own preferences first, and a bookmark is no vote")
	assert.Equal(t, counts{Saved: 1, Up: 2}, got.Counts)

	got, err = fx.feed.review(ada, reviewIn{})
	require.NoError(t, err)
	require.Len(t, got.Recent, 3)
	assert.Equal(t, "garden", got.Recent[2].Area)

	_, err = fx.feed.review(ada, reviewIn{Limit: maxPage + 1})
	require.ErrorIs(t, err, store.ErrInvalid)

	// A vote on stories of many topics weighs the strongest alone.
	many := func(key string, from int) draft {
		d := tale(key, "Many", "2026-12-01", "")
		for i := range maxTags {
			d.Tags = append(d.Tags, "t"+strconv.Itoa(from+i))
		}

		return d
	}

	for _, d := range []draft{many("m1", 0), many("m2", 10)} {
		_, err := fx.feed.react(ada, fx.make(t, "ada", d).ID, react{Vote: new(-1)})
		require.NoError(t, err)
	}

	got, err = fx.feed.review(ada, reviewIn{})
	require.NoError(t, err)
	require.Len(t, got.Preferences.Topics, maxTastes)
	assert.Equal(t, []taste{{"sqlite", 2, "", 0.5}, {"t10", -2, "", -0.5}}, got.Preferences.Topics[:2], "voted twice, they weigh most")
}

func TestAWeightGrowsWithRepeatedVotesAndStaysBounded(t *testing.T) {
	t.Parallel()

	for net, want := range map[int]float64{0: 0, 1: 0.25, -1: -0.25, 2: 0.5, 4: 1, 9: 1, -9: -1} {
		assert.InDelta(t, want, weight(net), 0, "%d votes", net)
	}
}

func TestForYouRanksByRecencyProjectsAndBoundedTastes(t *testing.T) {
	t.Parallel()

	// tale is a story of the publisher, published on the day with the tags, for a project when area is "garden".
	tale := func(id int64, publisher, day, area string, tags ...string) story {
		return story{ID: id, Publisher: publisher, Published: day, Tags: tags, Proposal: proposal{Area: area}}
	}
	ranked := func(t *testing.T, tt tastes, stories ...story) []int64 {
		t.Helper()

		got, err := rank(stories, cursor{At: start.UnixMilli(), Tastes: &tt}, time.UTC)
		require.NoError(t, err)

		return ids(page{Stories: got})
	}

	for _, tt := range []struct {
		name    string
		tastes  tastes
		stories []story
		want    []int64
	}{
		{
			"the newest first, a project's a day ahead, a tie to the newest published",
			tastes{},
			[]story{
				tale(1, "P1", "2026-12-15", ""), tale(2, "P2", "2026-12-14", "garden"), tale(3, "P3", "2026-12-13", "garden"),
				tale(4, "P4", "2026-12-14", ""),
			},
			[]int64{1, 2, 4, 3},
		},
		{
			"a vote down of a topic and a source nudges a story and excludes none",
			tastes{Topics: []taste{{"rust", -1, "", weight(-1)}}, Sources: []taste{{"Rust Blog", -1, "", weight(-1)}}},
			[]story{tale(1, "Rust Blog", "2026-12-15", "", "rust"), tale(2, "Go Blog", "2026-12-14", "", "go")},
			[]int64{1, 2},
		},
		{
			"repeated votes down move it two days at most",
			tastes{Topics: []taste{{"rust", -9, "", weight(-9)}}, Sources: []taste{{"rust blog", -9, "", weight(-9)}}},
			[]story{tale(1, "Rust Blog", "2026-12-15", "", "rust"), tale(2, "Go Blog", "2026-12-14", "", "go"), tale(3, "Go Blog", "2026-12-12", "")},
			[]int64{2, 1, 3},
		},
		{
			"a topic weighs as the mean of the story's, and votes up lift it two days at most",
			tastes{Topics: []taste{{"rust", 9, "", weight(9)}}, Sources: []taste{{"Rust Blog", 9, "", weight(9)}}},
			[]story{
				tale(1, "Rust Blog", "2026-12-13", "", "rust"), tale(2, "Rust Blog", "2026-12-12", "", "rust", "go"),
				tale(3, "Go Blog", "2026-12-15", ""), tale(4, "Go Blog", "2026-12-14", ""),
			},
			[]int64{3, 1, 4, 2},
		},
		{
			"a source the owner prefers is two days ahead",
			tastes{Sources: []taste{{"LWN", 0, "prefer", preferDays}}},
			[]story{tale(1, "Ars", "2026-12-15", ""), tale(2, "lwn", "2026-12-13", ""), tale(3, "Wired", "2026-12-14", "")},
			[]int64{1, 2, 3},
		},
		{
			"each story of a source ranked above it holds it back, so no source runs on",
			tastes{},
			[]story{
				tale(1, "LWN", "2026-12-15", ""), tale(2, "LWN", "2026-12-15", ""), tale(3, "LWN", "2026-12-15", ""),
				tale(4, "LWN", "2026-12-15", ""), tale(5, "Ars", "2026-12-14", "garden"),
			},
			[]int64{4, 5, 3, 2, 1},
		},
		{
			"every fifth place is the best story of something new",
			tastes{Topics: []taste{{"go", 4, "", weight(4)}}},
			[]story{
				tale(1, "A", "2026-12-15", "", "go"), tale(2, "B", "2026-12-15", "", "go"), tale(3, "C", "2026-12-15", "", "go"),
				tale(4, "D", "2026-12-15", "", "go"), tale(5, "E", "2026-12-15", "", "go"), tale(6, "F", "2026-12-15", "", "go"),
				tale(7, "New", "2026-12-10", "", "zig"), tale(8, "Newer", "2026-12-09", ""),
			},
			[]int64{6, 5, 4, 3, 7, 2, 1, 8},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, ranked(t, tt.tastes, tt.stories...))
			assert.Equal(t, tt.want, ranked(t, tt.tastes, tt.stories...), "and again alike")
		})
	}

	_, err := rank([]story{tale(1, "P", "2026-12-15", "")}, cursor{After: 2, At: start.UnixMilli(), Tastes: &tastes{}}, time.UTC)
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestForYouKeepsItsRankingThroughItsPagesUntilReadAgain(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")
	a, b := fx.make(t, "ada", tale("a", "LWN", "2026-12-15", "", "sqlite")), fx.make(t, "ada", tale("b", "LWN", "2026-12-14", "", "sqlite"))
	c, d := fx.make(t, "ada", tale("c", "Ars", "2026-12-14", "garden", "rust")), fx.make(t, "ada", tale("d", "Ars", "2026-12-13", "", "rust"))
	e := fx.make(t, "ada", tale("e", "Hacker News", "2026-12-12", "", "hardware"))

	all, err := fx.feed.list(ada, filter{Order: forYou})
	require.NoError(t, err)
	assert.Equal(t, []int64{a.ID, c.ID, b.ID, d.ID, e.ID}, ids(all))

	for _, id := range []int64{a.ID, b.ID} {
		_, err := fx.feed.react(ada, id, react{Bookmarked: new(true)})
		require.NoError(t, err)
	}

	again, err := fx.feed.list(ada, filter{Order: forYou})
	require.NoError(t, err)
	assert.Equal(t, ids(all), ids(again), "a bookmark is no vote")

	first, err := fx.feed.list(ada, filter{Order: forYou, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, []int64{a.ID, c.ID}, ids(first))
	require.NotEmpty(t, first.Next)

	// Votes, preferences and a new story since the first page move no later page.
	for _, id := range []int64{a.ID, b.ID} {
		_, err := fx.feed.react(ada, id, react{Vote: new(-1)})
		require.NoError(t, err)
	}

	_, err = fx.feed.react(ada, e.ID, react{Vote: new(1)})
	require.NoError(t, err)

	_, err = fx.feed.setControls(ada, adjust{Sources: []pick{{"Ars", "mute"}, {"Hacker News", "prefer"}}})
	require.NoError(t, err)

	fx.now = start.Add(time.Hour)
	f := fx.make(t, "ada", tale("f", "Wired", "2026-12-15", ""))

	second, err := fx.feed.list(ada, filter{Order: forYou, Limit: 2, Before: first.Next})
	require.NoError(t, err)
	assert.Equal(t, []int64{b.ID, d.ID}, ids(second))

	last, err := fx.feed.list(ada, filter{Order: forYou, Limit: 2, Before: second.Next})
	require.NoError(t, err)
	assert.Equal(t, []int64{e.ID}, ids(last))
	assert.Empty(t, last.Next)

	fresh, err := fx.feed.list(ada, filter{Order: forYou})
	require.NoError(t, err)
	assert.Equal(t, []int64{f.ID, e.ID, a.ID, b.ID}, ids(fresh), "read again, it ranks by what holds now, and a muted source is left out")
	assert.Equal(t, counts{Saved: 2, Up: 1, Down: 2}, fresh.Counts)

	latest, err := fx.feed.list(ada, filter{})
	require.NoError(t, err)
	assert.Len(t, latest.Stories, 6, "Latest keeps every story")

	for _, before := range []string{a.StoryID, cursor{After: a.ID, At: 1}.String(), "!"} {
		_, err := fx.feed.list(ada, filter{Order: forYou, Before: before})
		require.ErrorIs(t, err, store.ErrInvalid, before)
	}

	_, err = fx.feed.list(fx.as("grace", "web"), filter{Order: forYou, Before: first.Next})
	require.ErrorIs(t, err, store.ErrNotFound, "ada's story is no place in grace's ranking")
}

func TestSavedGivesTheBookmarksTheLatestFirstThroughItsPages(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")
	a, b, c := fx.make(t, "ada", news("a")), fx.make(t, "ada", news("b")), fx.make(t, "ada", news("c"))
	fx.make(t, "ada", news("unsaved"))

	save := func(at time.Duration, id int64, r react) {
		t.Helper()

		fx.now = start.Add(at)

		_, err := fx.feed.react(ada, id, r)
		require.NoError(t, err)
	}

	save(time.Minute, a.ID, react{Bookmarked: new(true)})
	save(2*time.Minute, b.ID, react{Bookmarked: new(true)})
	save(2*time.Minute, c.ID, react{Bookmarked: new(true)})

	first, err := fx.feed.list(ada, filter{Order: saved, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, []int64{c.ID}, ids(first), "of one moment the newest made first")

	// Unsaving the last one given, saving one again and voting move no page.
	save(3*time.Minute, c.ID, react{Bookmarked: new(false)})
	save(4*time.Minute, a.ID, react{Bookmarked: new(true), Vote: new(1)})
	save(5*time.Minute, b.ID, react{Vote: new(-1)})

	second, err := fx.feed.list(ada, filter{Order: saved, Limit: 1, Before: first.Next})
	require.NoError(t, err)
	assert.Equal(t, []int64{b.ID}, ids(second))

	last, err := fx.feed.list(ada, filter{Order: saved, Limit: 1, Before: second.Next})
	require.NoError(t, err)
	assert.Equal(t, []int64{a.ID}, ids(last))
	assert.Empty(t, last.Next)
	assert.Equal(t, counts{Saved: 2, Up: 1, Down: 1}, last.Counts)

	save(6*time.Minute, c.ID, react{Bookmarked: new(true)})

	all, err := fx.feed.list(ada, filter{Order: saved})
	require.NoError(t, err)
	assert.Equal(t, []int64{c.ID, b.ID, a.ID}, ids(all), "saved again, it is saved now")

	for _, before := range []string{a.StoryID, cursor{After: a.ID, At: 1, Ranking: 1}.String()} {
		_, err := fx.feed.list(ada, filter{Order: saved, Before: before})
		require.ErrorIs(t, err, store.ErrInvalid, before)
	}

	_, err = fx.feed.list(ada, filter{Order: "best"})
	require.ErrorIs(t, err, store.ErrInvalid)

	theirs, err := fx.feed.list(fx.as("grace", "web"), filter{Order: saved})
	require.NoError(t, err)
	assert.Empty(t, theirs.Stories)
}

func TestForYouNamesItsTastesSoItsNextStaysShort(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	ada := fx.as("ada", "web")

	for i := range 2 * maxTags {
		s := fx.make(t, "ada", tale("k"+strconv.Itoa(i), strings.Repeat("p", maxLine-3)+strconv.Itoa(i), "2026-12-14", "", "t"+strconv.Itoa(i)))

		_, err := fx.feed.react(ada, s.ID, react{Vote: new(1)})
		require.NoError(t, err)
	}

	for n := range 3 {
		var picks []pick
		for i := range maxPicks {
			picks = append(picks, pick{strings.Repeat("m", maxLine-4) + strconv.Itoa(n*maxPicks+i), "mute"})
		}

		_, err := fx.feed.setControls(ada, adjust{Sources: picks})
		require.NoError(t, err)
	}

	first, err := fx.feed.list(ada, filter{Order: forYou, Limit: 1})
	require.NoError(t, err)
	assert.Less(t, len(first.Next), 100, "150 muted sources and the strongest tastes, named in a few bytes")

	again, err := fx.feed.list(ada, filter{Order: forYou, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, first.Next, again.Next, "the same tastes at the same moment are the same ranking")
	assert.Equal(t, 1, fx.count(t, "feed_rankings"), "kept once")

	second, err := fx.feed.list(ada, filter{Order: forYou, Limit: 1, Before: first.Next})
	require.NoError(t, err)
	assert.NotEqual(t, ids(first), ids(second))

	// Each change of the tastes read since makes a ranking, and the owner keeps the newest alone.
	for i := range keptRankings {
		fx.prefer(t, "ada", "Wired"+strconv.Itoa(i), "prefer")

		_, err := fx.feed.list(ada, filter{Order: forYou})
		require.NoError(t, err)
	}

	assert.Equal(t, keptRankings, fx.count(t, "feed_rankings"))

	_, err = fx.feed.list(ada, filter{Order: forYou, Before: first.Next})
	require.ErrorIs(t, err, store.ErrNotFound, "a ranking no longer kept is read again from its first page")

	_, err = fx.feed.list(fx.as("grace", "web"), filter{Order: forYou})
	require.NoError(t, err)
	assert.Equal(t, keptRankings+1, fx.count(t, "feed_rankings"), "grace keeps her own")
}
