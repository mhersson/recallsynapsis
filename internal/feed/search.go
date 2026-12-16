package feed

import (
	"context"
	"fmt"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// search gives the caller's stories within q's area unless it is 0, a new
// project's within the personal area, that hold every word of q's text in
// their facts, tags or proposal, in any case: the best ranked first, and at
// most maxHits. A word too short for the index is looked for in the stories
// the other words found, or in every story, the most recently ingested first,
// when no word is long enough.
func (f feed) search(ctx context.Context, q module.Query) ([]module.Hit, error) {
	c, _ := module.CallerFrom(ctx)

	words := store.SearchWords(q.Text)
	if words.None() {
		return nil, nil
	}

	within := `s.user_id = ?1 AND ?2 IN (0, ` + areaOf + `)`
	query, args := `SELECT `+columns+` FROM `+joined+` WHERE `+within+` ORDER BY s.ingested_at DESC, s.id DESC`, []any{c.UserID, q.AreaID}

	if words.Match != "" {
		// CROSS JOIN keeps the index the outer loop, which sorts what it finds by rank itself.
		query = `SELECT ` + columns + ` FROM stories_fts CROSS JOIN ` + joined + `
			WHERE s.id = stories_fts.rowid AND stories_fts MATCH ?3 AND ` + within + ` ORDER BY rank`

		args = append(args, words.Match)
	}

	rs, err := f.Store.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("feed: search: %w", err)
	}
	defer rs.Close()

	var hits []module.Hit

	for len(hits) < maxHits && rs.Next() {
		s, err := scan(rs)
		if err != nil {
			return nil, fmt.Errorf("feed: search: %w", err)
		}

		if s.holds(words) {
			hits = append(hits, module.Hit{
				Ref: s.Ref, Kind: "story", Title: s.Headline, Snippet: words.Snippet(s.Summary), AreaID: s.AreaID, State: s.state(), ChangedAt: s.IngestedAt,
			})
		}
	}

	if err := rs.Err(); err != nil {
		return nil, fmt.Errorf("feed: search: %w", err)
	}

	return hits, nil
}

// resolve gives the caller's story with the id as a link shows it.
func (f feed) resolve(ctx context.Context, id int64) (module.Item, error) {
	s, err := f.get(ctx, id)

	return module.Item{Kind: "story", State: s.state(), Title: s.Headline}, err
}
