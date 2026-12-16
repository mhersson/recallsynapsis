package feed

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// For you's bounds and weights. A weight is in days of recency: it moves a story up, or down when negative.
const (
	maxRanked    = 500 // the newest stories For you ranks
	maxTastes    = 20  // the topics, and the sources only voted on, For you weighs: the strongest
	keptRankings = 10  // the newest rankings of an owner's whose tastes are kept for their next pages
	fullVotes    = 4   // the net votes on a topic or a source that give it its full weight
	tasteDays    = 1.0 // a topic's or a source's full weight
	preferDays   = 2.0 // a source the owner prefers
	projectDays  = 1.0 // a story for one of the owner's projects
	varietyDays  = 0.5 // for each story of its source ranked above it, at most maxRepeats
	maxRepeats   = 3
	freshEvery   = 5 // every fifth place goes to a story whose topics and source carry no weight
)

// taste is a topic's or a source's weight in For you.
type taste struct {
	Name       string  `json:"name"`                 // a tag, or a publisher as its stories or its preference write it
	Votes      int     `json:"votes"`                // the net of the owner's votes on its stories
	Preference string  `json:"preference,omitempty"` // a source's: prefer or mute
	Weight     float64 `json:"weight"`               // in days of recency; a muted source's stories are left out
}

// tastes are what For you weighs: the topics and the sources the owner voted
// on most, the strongest first, at most maxTastes of each, beside every source
// the owner prefers or mutes.
type tastes struct {
	Topics  []taste `json:"topics"`
	Sources []taste `json:"sources"`
}

// weight is the weight of net votes: a quarter of tasteDays a vote, at most
// tasteDays either way, so one vote nudges and no vote excludes.
func weight(net int) float64 {
	return float64(min(max(net, -fullVotes), fullVotes)) * tasteDays / fullVotes
}

// tastesOf gives the caller's tastes as they are now. A bookmark is no vote.
func (f feed) tastesOf(ctx context.Context) (tastes, error) {
	c, _ := module.CallerFrom(ctx)

	out := tastes{Topics: []taste{}, Sources: []taste{}}

	rs, err := f.Store.QueryContext(ctx, `SELECT t.tag, sum(f.vote) AS net FROM story_feedback f JOIN story_tags t ON t.story_id = f.story_id
		WHERE f.user_id = ? AND f.vote <> 0 GROUP BY t.tag HAVING net <> 0 ORDER BY abs(net) DESC, t.tag LIMIT ?`, c.UserID, maxTastes)
	if err != nil {
		return tastes{}, fmt.Errorf("feed: tastes: %w", err)
	}
	defer rs.Close()

	for rs.Next() {
		var t taste
		if err := rs.Scan(&t.Name, &t.Votes); err != nil {
			return tastes{}, fmt.Errorf("feed: tastes: %w", err)
		}

		t.Weight = weight(t.Votes)
		out.Topics = append(out.Topics, t)
	}

	if err := rs.Err(); err != nil {
		return tastes{}, fmt.Errorf("feed: tastes: %w", err)
	}

	// A publisher is one in any case of its ASCII letters, which lower folds alone, as a preference's NOCASE does.
	rs, err = f.Store.QueryContext(ctx, `SELECT max(name), sum(vote) AS net, max(preference) AS pref FROM (
			SELECT lower(s.publisher) AS publisher, s.publisher AS name, f.vote, '' AS preference FROM story_feedback f
				JOIN stories s ON s.id = f.story_id WHERE f.user_id = ?1 AND f.vote <> 0
			UNION ALL
			SELECT lower(publisher), publisher, 0, preference FROM feed_preferences WHERE user_id = ?1)
		GROUP BY publisher HAVING net <> 0 OR pref <> '' ORDER BY pref <> '' DESC, abs(net) DESC, publisher`, c.UserID)
	if err != nil {
		return tastes{}, fmt.Errorf("feed: tastes: %w", err)
	}
	defer rs.Close()

	voted := 0

	for rs.Next() {
		var t taste
		if err := rs.Scan(&t.Name, &t.Votes, &t.Preference); err != nil {
			return tastes{}, fmt.Errorf("feed: tastes: %w", err)
		}

		switch t.Preference {
		case "prefer":
			t.Weight = preferDays
		case "mute":
		default:
			if voted++; voted > maxTastes {
				continue
			}

			t.Weight = weight(t.Votes)
		}

		out.Sources = append(out.Sources, t)
	}

	if err := rs.Err(); err != nil {
		return tastes{}, fmt.Errorf("feed: tastes: %w", err)
	}

	return out, nil
}

// muted gives the sources t mutes, folded, as a JSON array.
func (t *tastes) muted() string {
	out := []string{}

	for _, s := range t.Sources {
		if s.Preference == "mute" {
			out = append(out, fold(s.Name))
		}
	}

	b, _ := json.Marshal(out)

	return string(b)
}

// fold lower-cases the ASCII letters of s alone, as SQLite's lower and NOCASE do.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}

		return r
	}, s)
}

// cursor is where a page of Saved or For you ended, as its next gives it.
type cursor struct {
	After   int64   `json:"after"`             // the last story given
	At      int64   `json:"at"`                // Saved: its bookmark's moment; For you: the ranking's; in Unix milliseconds
	Ranking int64   `json:"ranking,omitempty"` // For you: the feed_rankings row that keeps what it ranked by
	Tastes  *tastes `json:"-"`                 // For you: what that row keeps
}

// String gives c as next does: its JSON in base64url.
func (c cursor) String() string {
	b, _ := json.Marshal(c)

	return base64.RawURLEncoding.EncodeToString(b)
}

// parseCursor reads the cursor s, one of For you when ranked and else of Saved.
func parseCursor(s string, ranked bool) (cursor, error) {
	var c cursor

	b, err := base64.RawURLEncoding.DecodeString(s)
	if err == nil {
		err = json.Unmarshal(b, &c)
	}

	if err != nil || c.After < 1 || c.At < 1 || (c.Ranking > 0) != ranked || c.Ranking < 0 {
		return cursor{}, fmt.Errorf("before is not a next a page of this order gave: %w", store.ErrInvalid)
	}

	return c, nil
}

// ranking gives what a page of For you ranks by: the tastes before's ranking
// kept, or for its first page the caller's tastes as they are now, at this
// moment. A first page keeps its tastes in a row of their own, or in the
// caller's newest when that holds the same, and the caller keeps their
// keptRankings newest, so a next stays short whatever the owner prefers or
// mutes, and one whose row is gone is refused.
func (f feed) ranking(ctx context.Context, before string) (cursor, error) {
	c, _ := module.CallerFrom(ctx)

	if before != "" {
		at, err := parseCursor(before, true)
		if err != nil {
			return cursor{}, err
		}

		var kept string

		err = f.Store.QueryRowContext(ctx, `SELECT tastes FROM feed_rankings WHERE user_id = ? AND id = ?`, c.UserID, at.Ranking).Scan(&kept)
		if errors.Is(err, sql.ErrNoRows) {
			return cursor{}, fmt.Errorf("the ranking before names is gone; read For you from its first page: %w", store.ErrNotFound)
		}

		if err == nil {
			at.Tastes = &tastes{}
			err = json.Unmarshal([]byte(kept), at.Tastes)
		}

		if err != nil {
			return cursor{}, fmt.Errorf("feed: ranking: %w", err)
		}

		return at, nil
	}

	t, err := f.tastesOf(ctx)
	if err != nil {
		return cursor{}, err
	}

	b, _ := json.Marshal(t)
	out := cursor{At: f.Now().UnixMilli(), Tastes: &t}

	err = f.Store.Tx(ctx, func(tx *sql.Tx) error {
		var newest string

		err := tx.QueryRowContext(ctx, `SELECT id, tastes FROM feed_rankings WHERE user_id = ? ORDER BY id DESC LIMIT 1`, c.UserID).
			Scan(&out.Ranking, &newest)

		switch {
		case err == nil && newest == string(b):
			return nil
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("feed: ranking: %w", err)
		}

		if err := tx.QueryRowContext(ctx, `INSERT INTO feed_rankings (user_id, tastes) VALUES (?, ?) RETURNING id`, c.UserID, string(b)).
			Scan(&out.Ranking); err != nil {
			return fmt.Errorf("feed: ranking: %w", err)
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM feed_rankings WHERE user_id = ?1
			AND id NOT IN (SELECT id FROM feed_rankings WHERE user_id = ?1 ORDER BY id DESC LIMIT ?2)`, c.UserID, keptRankings); err != nil {
			return fmt.Errorf("feed: ranking: %w", err)
		}

		return nil
	})

	return out, err
}

// rank orders the stories For you ranks at c's moment, as c's tastes weigh
// them, and gives those after c's story. A story scores minus its age in days,
// as of that moment's day in zone, plus projectDays when it proposes for one
// of the owner's projects, the mean weight of its topics, and its source's
// weight; each story of a source then loses varietyDays for each of that
// source's ranked above it, at most maxRepeats. Ties go to the newest
// published, then the newest made. Every freshEvery-th place goes to the best
// story none of whose topics and source carries a weight, while one is left.
func rank(stories []story, c cursor, zone *time.Location) ([]story, error) {
	topics, sources := map[string]float64{}, map[string]float64{}

	for _, t := range c.Tastes.Topics {
		topics[t.Name] = t.Weight
	}

	for _, t := range c.Tastes.Sources {
		sources[fold(t.Name)] = t.Weight
	}

	y, m, d := time.UnixMilli(c.At).In(zone).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	score, fresh := map[int64]float64{}, map[int64]bool{}

	for _, s := range stories {
		day, _ := time.Parse(time.DateOnly, s.Published)
		v := -max(0, today.Sub(day).Hours()/24)

		if s.Proposal.Area != "" {
			v += projectDays
		}

		source, known := sources[fold(s.Publisher)]
		v += source

		for _, tag := range s.Tags {
			topic, ok := topics[tag]
			v, known = v+topic/float64(len(s.Tags)), known || ok
		}

		score[s.ID], fresh[s.ID] = v, !known
	}

	order := func(a, b story) int {
		return cmp.Or(cmp.Compare(score[b.ID], score[a.ID]), strings.Compare(b.Published, a.Published), cmp.Compare(b.ID, a.ID))
	}

	slices.SortFunc(stories, order)

	repeats := map[string]int{}

	for _, s := range stories {
		k := fold(s.Publisher)
		score[s.ID] -= varietyDays * float64(min(repeats[k], maxRepeats))
		repeats[k]++
	}

	slices.SortFunc(stories, order)

	// Two queues in the order: a place takes the better of their heads, or the fresh one's at every freshEvery-th.
	var known, novel, out []story

	for _, s := range stories {
		if fresh[s.ID] {
			novel = append(novel, s)
		} else {
			known = append(known, s)
		}
	}

	for len(known)+len(novel) > 0 {
		if len(novel) > 0 && (len(known) == 0 || (len(out)+1)%freshEvery == 0 || order(novel[0], known[0]) < 0) {
			out, novel = append(out, novel[0]), novel[1:]
		} else {
			out, known = append(out, known[0]), known[1:]
		}
	}

	if c.After == 0 {
		return out, nil
	}

	i := slices.IndexFunc(out, func(s story) bool { return s.ID == c.After })
	if i < 0 {
		return nil, fmt.Errorf("story %d is no place in this ranking; read For you from its first page: %w", c.After, store.ErrNotFound)
	}

	return out[i+1:], nil
}
