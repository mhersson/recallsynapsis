package feed

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// react is a change of the owner's feedback on a story to the values it gives; a nil field stays as it is.
type react struct {
	Bookmarked *bool `json:"bookmarked"`
	Vote       *int  `json:"vote"`
	Closed     *bool `json:"closed"` // whether the story's discussion is closed
}

// react sets the caller's feedback on their story with the id to what r
// gives, and gives the feedback. Bookmark, vote and discussion change apart,
// and each keeps the moment it was set while it is set again, so a request
// sent again changes nothing. A change is told to the caller's open pages.
func (f feed) react(ctx context.Context, id int64, r react) (feedback, error) {
	c, _ := module.CallerFrom(ctx)

	switch {
	case r == react{}:
		return feedback{}, fmt.Errorf("a change of feedback gives bookmarked or vote: %w", store.ErrInvalid)
	case r.Vote != nil && (*r.Vote < -1 || *r.Vote > 1):
		return feedback{}, fmt.Errorf("a vote is 1, 0 or -1: %w", store.ErrInvalid)
	}

	var (
		area     int64
		was, now [4]sql.NullInt64 // bookmarked_at, vote, voted_at, closed_at
	)

	err := f.Store.Tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT coalesce(s.area_id, 0), f.bookmarked_at, coalesce(f.vote, 0), f.voted_at, f.closed_at
			FROM stories s LEFT JOIN story_feedback f ON f.user_id = s.user_id AND f.story_id = s.id WHERE s.user_id = ? AND s.id = ?`,
			c.UserID, id).Scan(&area, &was[0], &was[1], &was[2], &was[3])
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("story %s: %w", module.NewRef(name, id), store.ErrNotFound)
		}

		if err != nil {
			return fmt.Errorf("feed: feedback: %w", err)
		}

		// A nil pointer binds as NULL, and in the update a bare column is the row as it was.
		err = tx.QueryRowContext(ctx, `INSERT INTO story_feedback (user_id, story_id, bookmarked_at, vote, voted_at, closed_at)
			VALUES (?1, ?2, iif(?3, ?6, NULL), coalesce(?4, 0), iif(coalesce(?4, 0) <> 0, ?6, NULL), iif(?5, ?6, NULL))
			ON CONFLICT DO UPDATE SET
				bookmarked_at = CASE WHEN ?3 IS NULL THEN bookmarked_at WHEN ?3 THEN coalesce(bookmarked_at, ?6) END,
				vote = coalesce(?4, vote),
				voted_at = CASE WHEN ?4 IS NULL OR ?4 = vote THEN voted_at WHEN ?4 <> 0 THEN ?6 END,
				closed_at = CASE WHEN ?5 IS NULL THEN closed_at WHEN ?5 THEN coalesce(closed_at, ?6) END
			RETURNING bookmarked_at, vote, voted_at, closed_at`,
			c.UserID, id, r.Bookmarked, r.Vote, r.Closed, f.Now().UnixMilli()).Scan(&now[0], &now[1], &now[2], &now[3])
		if err != nil {
			return fmt.Errorf("feed: feedback: %w", err)
		}

		return nil
	})
	if err != nil {
		return feedback{}, err
	}

	if now != was {
		f.Changed(ctx, module.Change{Module: name, Kind: "feedback", ID: id, Area: area, StoryID: strconv.FormatInt(id, 10)})
	}

	return feedback{BookmarkedAt: moment(now[0]), Vote: int(now[1].Int64), VotedAt: moment(now[2]), ClosedAt: moment(now[3])}, nil
}

// counts are how many of the owner's stories are saved, voted up and voted down.
type counts struct {
	Saved int `json:"saved"`
	Up    int `json:"up"`
	Down  int `json:"down"`
}

// count gives the caller's counts.
func (f feed) count(ctx context.Context) (counts, error) {
	c, _ := module.CallerFrom(ctx)

	var n counts
	if err := f.Store.QueryRowContext(ctx, `SELECT count(bookmarked_at), count(*) FILTER (WHERE vote = 1), count(*) FILTER (WHERE vote = -1)
		FROM story_feedback WHERE user_id = ?`, c.UserID).Scan(&n.Saved, &n.Up, &n.Down); err != nil {
		return counts{}, fmt.Errorf("feed: counts: %w", err)
	}

	return n, nil
}

// reaction is the owner's feedback on one story, with what For you weighs of the story.
type reaction struct {
	line
	Publisher string   `json:"publisher"`
	Tags      []string `json:"tags"`
	Area      string   `json:"area"` // the slug of the project it proposes for, or "" for a new project
	Feedback  feedback `json:"feedback"`
}

// review is the owner's feedback as an agent reads it.
type review struct {
	Recent      []reaction `json:"recent"`      // the stories most recently voted on or saved, the latest first
	Preferences tastes     `json:"preferences"` // what For you weighs now
	Counts      counts     `json:"counts"`
}

type reviewIn struct {
	Limit int `json:"limit,omitempty" jsonschema:"the most stories to give, at most 50; 20 when left out"`
}

// review gives the caller's stories they last voted on or saved, at most
// in's limit, with their tastes and their counts.
func (f feed) review(ctx context.Context, in reviewIn) (review, error) {
	c, _ := module.CallerFrom(ctx)

	if in.Limit < 0 || in.Limit > maxPage {
		return review{}, fmt.Errorf("limit is at most %d: %w", maxPage, store.ErrInvalid)
	}

	rs, err := f.Store.QueryContext(ctx, `SELECT `+columns+` FROM `+joined+` WHERE s.user_id = ? AND (f.vote <> 0 OR f.bookmarked_at IS NOT NULL)
		ORDER BY max(coalesce(f.voted_at, 0), coalesce(f.bookmarked_at, 0)) DESC, s.id DESC LIMIT ?`, c.UserID, cmp.Or(in.Limit, defaultPage))
	if err != nil {
		return review{}, fmt.Errorf("feed: review: %w", err)
	}
	defer rs.Close()

	out := review{Recent: []reaction{}}

	for rs.Next() {
		s, err := scan(rs)
		if err != nil {
			return review{}, fmt.Errorf("feed: review: %w", err)
		}

		out.Recent = append(out.Recent, reaction{line{s.StoryID, s.Headline}, s.Publisher, s.Tags, s.Proposal.Area, s.Feedback})
	}

	if err := rs.Err(); err != nil {
		return review{}, fmt.Errorf("feed: review: %w", err)
	}

	if out.Preferences, err = f.tastesOf(ctx); err != nil {
		return review{}, err
	}

	out.Counts, err = f.count(ctx)

	return out, err
}

// pick is the owner's preference of one publisher's stories: prefer, mute, or "" for none.
type pick struct {
	Publisher  string `json:"publisher"`
	Preference string `json:"preference"`
}

// preference is a pick the owner holds, with when it was set.
type preference struct {
	pick
	ChangedAt time.Time `json:"changed_at"`
}

// assistant changes the byline in the app. Stories and replies keep their original author.
type assistant struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

// controls are the owner's own settings of their feed.
type controls struct {
	Assistant  assistant    `json:"assistant,omitzero"`
	Discussion bool         `json:"discussion"` // whether the owner opts in to discussing their stories with an agent
	Sources    []preference `json:"sources"`    // by publisher
}

// adjust replaces only the settings and source preferences it names.
type adjust struct {
	Assistant  *assistant `json:"assistant"`
	Discussion *bool      `json:"discussion"`
	Sources    []pick     `json:"sources"`
}

// readControls gives the caller's controls: discussion off until they turn it on.
func (f feed) readControls(ctx context.Context) (controls, error) {
	c, _ := module.CallerFrom(ctx)

	out := controls{Sources: []preference{}}

	if err := f.Store.QueryRowContext(ctx, `SELECT discussion, assistant_name, assistant_avatar FROM feed_settings WHERE user_id = ?`, c.UserID).
		Scan(&out.Discussion, &out.Assistant.Name, &out.Assistant.Avatar); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return controls{}, fmt.Errorf("feed: preferences: %w", err)
	}

	rs, err := f.Store.QueryContext(ctx, `SELECT publisher, preference, changed_at FROM feed_preferences WHERE user_id = ? ORDER BY publisher`,
		c.UserID)
	if err != nil {
		return controls{}, fmt.Errorf("feed: preferences: %w", err)
	}
	defer rs.Close()

	for rs.Next() {
		var (
			p  preference
			at int64
		)

		if err := rs.Scan(&p.Publisher, &p.Preference, &at); err != nil {
			return controls{}, fmt.Errorf("feed: preferences: %w", err)
		}

		p.ChangedAt = time.UnixMilli(at).UTC()
		out.Sources = append(out.Sources, p)
	}

	if err := rs.Err(); err != nil {
		return controls{}, fmt.Errorf("feed: preferences: %w", err)
	}

	return out, nil
}

// setControls applies a to the caller's controls, all or none, and gives
// them. A publisher is named in any case of its ASCII letters, and a value
// set again changes nothing, so a request sent again tells no page.
func (f feed) setControls(ctx context.Context, a adjust) (controls, error) {
	c, _ := module.CallerFrom(ctx)

	switch {
	case a.Assistant == nil && a.Discussion == nil && len(a.Sources) == 0:
		return controls{}, fmt.Errorf("a change of preferences gives assistant, discussion or sources: %w", store.ErrInvalid)
	case len(a.Sources) > maxPicks:
		return controls{}, fmt.Errorf("a change picks for at most %d sources: %w", maxPicks, store.ErrInvalid)
	}

	if profile := a.Assistant; profile != nil {
		if err := clean("assistant name", &profile.Name, 0, 64, false); err != nil {
			return controls{}, err
		}

		switch profile.Avatar {
		case "", "initial", "robot", "spark", "cat":
		default:
			return controls{}, fmt.Errorf("unknown assistant avatar: %w", store.ErrInvalid)
		}
	}

	for i := range a.Sources {
		p := &a.Sources[i]
		if err := clean(fmt.Sprintf("source %d publisher", i+1), &p.Publisher, 1, maxLine, false); err != nil {
			return controls{}, err
		}

		if p.Preference != "" && p.Preference != "prefer" && p.Preference != "mute" {
			return controls{}, fmt.Errorf("source %d: a preference is prefer, mute or \"\" for none: %w", i+1, store.ErrInvalid)
		}
	}

	var changed int64

	err := f.Store.Tx(ctx, func(tx *sql.Tx) error {
		for _, p := range a.Sources {
			q, args := `DELETE FROM feed_preferences WHERE user_id = ? AND publisher = ?`, []any{c.UserID, p.Publisher}
			if p.Preference != "" {
				q, args = `INSERT INTO feed_preferences (user_id, publisher, preference, changed_at) VALUES (?, ?, ?, ?)
					ON CONFLICT DO UPDATE SET preference = excluded.preference, changed_at = excluded.changed_at
					WHERE preference <> excluded.preference`, append(args, p.Preference, f.Now().UnixMilli())
			}

			if err := exec(ctx, tx, &changed, q, args...); err != nil {
				return err
			}
		}

		if profile := a.Assistant; profile != nil {
			if err := exec(ctx, tx, &changed, `INSERT INTO feed_settings (user_id, discussion, assistant_name, assistant_avatar)
				SELECT ?1, 0, ?2, ?3 WHERE ?2 <> '' OR ?3 <> '' OR EXISTS (SELECT 1 FROM feed_settings WHERE user_id = ?1)
				ON CONFLICT DO UPDATE SET assistant_name = excluded.assistant_name, assistant_avatar = excluded.assistant_avatar
				WHERE assistant_name <> excluded.assistant_name OR assistant_avatar <> excluded.assistant_avatar`,
				c.UserID, profile.Name, profile.Avatar); err != nil {
				return err
			}
		}

		if a.Discussion == nil {
			return nil
		}

		// Opting out stops every route Portal bound, with what waits to be delivered.
		if !*a.Discussion {
			if _, err := tx.ExecContext(ctx, `DELETE FROM feed_event_routes WHERE user_id = ?`, c.UserID); err != nil {
				return fmt.Errorf("feed: preferences: %w", err)
			}
		}

		// Off is what no row says, so turning it off writes a row only to change one.
		return exec(ctx, tx, &changed, `INSERT INTO feed_settings (user_id, discussion)
			SELECT ?1, ?2 WHERE ?2 OR EXISTS (SELECT 1 FROM feed_settings WHERE user_id = ?1)
			ON CONFLICT DO UPDATE SET discussion = excluded.discussion WHERE discussion <> excluded.discussion`, c.UserID, *a.Discussion)
	})
	if err != nil {
		return controls{}, err
	}

	if changed > 0 {
		f.Changed(ctx, module.Change{Module: name, Kind: "preferences"})
	}

	return f.readControls(ctx)
}

// exec runs q in tx and adds the rows it changed to changed.
func exec(ctx context.Context, tx *sql.Tx, changed *int64, q string, args ...any) error {
	res, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("feed: preferences: %w", err)
	}

	n, err := res.RowsAffected()
	*changed += n

	if err != nil {
		return fmt.Errorf("feed: preferences: %w", err)
	}

	return nil
}
