package calendar

import (
	"context"
	"fmt"
	"time"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

const maxHits = 50

const (
	// hitColumns are a hit's, in the order search reads them.
	hitColumns = `events.id, area_id, events.title, events.description, events.location, changed_at`
	// within keeps a search to the user ?1's events, in the area ?2 unless it is 0.
	within = `user_id = ?1 AND ?2 IN (0, area_id)`
)

// search gives the caller's events, within q's area unless it is 0, that
// hold every word of q's text in their title, description or where, in any
// case: the best ranked first, and at most maxHits. A word too short for the
// index is looked for in the events the other words found, or in every
// event, the most recently changed first, when no word is long enough.
func (cal calendar) search(ctx context.Context, q module.Query) ([]module.Hit, error) {
	c, _ := module.CallerFrom(ctx)

	words := store.SearchWords(q.Text)
	if words.None() {
		return nil, nil
	}

	// No LIMIT: a short word is looked for here, so the events are read in
	// their order until maxHits of them pass.
	query, args := `SELECT `+hitColumns+` FROM events WHERE `+within+` ORDER BY changed_at DESC, id DESC`, []any{c.UserID, q.AreaID}

	if words.Match != "" {
		// CROSS JOIN keeps the index the outer loop, which sorts what it finds by rank itself.
		query = `SELECT ` + hitColumns + ` FROM events_fts CROSS JOIN events ON events.id = events_fts.rowid
			WHERE events_fts MATCH ?3 AND ` + within + ` ORDER BY rank`

		args = append(args, words.Match)
	}

	rows, err := cal.Store.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("calendar: search: %w", err)
	}
	defer rows.Close()

	var hits []module.Hit

	for len(hits) < maxHits && rows.Next() {
		var (
			h                         module.Hit
			id, changed               int64
			title, description, where string
		)

		if err := rows.Scan(&id, &h.AreaID, &title, &description, &where, &changed); err != nil {
			return nil, fmt.Errorf("calendar: search: %w", err)
		}

		if !words.Holds(title, description, where) {
			continue
		}

		h.Ref, h.Kind, h.Title, h.Snippet = module.NewRef(name, id), "event", title, words.Snippet(description)
		h.ChangedAt = time.UnixMilli(changed).UTC()
		hits = append(hits, h)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("calendar: search: %w", err)
	}

	return hits, nil
}
