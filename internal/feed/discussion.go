package feed

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// react is a change of the owner's feedback on a story; a nil field stays as it is.
type react struct {
	Bookmarked *bool `json:"bookmarked"`
	Vote       *int  `json:"vote"`
	Closed     *bool `json:"closed"` // whether the story's discussion is closed
}

// react applies r to the caller's feedback on their story with the id, and
// gives the feedback. Bookmark, vote and discussion change apart, and each
// keeps the moment it was set while it is set again.
func (f feed) react(ctx context.Context, id int64, r react) (feedback, error) {
	c, _ := module.CallerFrom(ctx)

	switch {
	case r == react{}:
		return feedback{}, fmt.Errorf("feedback changes bookmarked, vote or closed: %w", store.ErrInvalid)
	case r.Vote != nil && (*r.Vote < -1 || *r.Vote > 1):
		return feedback{}, fmt.Errorf("a vote is 1, 0 or -1: %w", store.ErrInvalid)
	}

	var (
		out                       feedback
		bookmarked, voted, closed sql.NullInt64
	)

	// A nil pointer binds as NULL, and in the update a bare column is the row as it was.
	err := f.Store.QueryRowContext(ctx, `INSERT INTO story_feedback (user_id, story_id, bookmarked_at, vote, voted_at, closed_at)
		SELECT user_id, id, iif(?3, ?6, NULL), coalesce(?4, 0), iif(coalesce(?4, 0) <> 0, ?6, NULL), iif(?5, ?6, NULL)
		FROM stories WHERE user_id = ?1 AND id = ?2
		ON CONFLICT DO UPDATE SET
			bookmarked_at = CASE WHEN ?3 IS NULL THEN bookmarked_at WHEN ?3 THEN coalesce(bookmarked_at, ?6) END,
			vote = coalesce(?4, vote),
			voted_at = CASE WHEN ?4 IS NULL OR ?4 = vote THEN voted_at WHEN ?4 <> 0 THEN ?6 END,
			closed_at = CASE WHEN ?5 IS NULL THEN closed_at WHEN ?5 THEN coalesce(closed_at, ?6) END
		RETURNING bookmarked_at, vote, voted_at, closed_at`,
		c.UserID, id, r.Bookmarked, r.Vote, r.Closed, f.Now().UnixMilli()).Scan(&bookmarked, &out.Vote, &voted, &closed)
	if errors.Is(err, sql.ErrNoRows) {
		return feedback{}, fmt.Errorf("story %s: %w", module.NewRef(name, id), store.ErrNotFound)
	}

	if err != nil {
		return feedback{}, fmt.Errorf("feed: feedback: %w", err)
	}

	out.BookmarkedAt, out.VotedAt, out.ClosedAt = moment(bookmarked), moment(voted), moment(closed)

	return out, nil
}

// preference is the owner's of one publisher's stories.
type preference struct {
	Publisher  string    `json:"publisher"`
	Preference string    `json:"preference"` // "prefer" or "mute"
	ChangedAt  time.Time `json:"changed_at"`
}

// prefer sets the caller's preference of the publisher, named in any case:
// "prefer", "mute", or "" for none. Setting the one it has changes nothing.
func (f feed) prefer(ctx context.Context, publisher, pref string) error {
	c, _ := module.CallerFrom(ctx)

	if err := clean("publisher", &publisher, 1, maxLine, false); err != nil {
		return err
	}

	var err error

	switch pref {
	case "":
		_, err = f.Store.ExecContext(ctx, `DELETE FROM feed_preferences WHERE user_id = ? AND publisher = ?`, c.UserID, publisher)
	case "prefer", "mute":
		_, err = f.Store.ExecContext(ctx, `INSERT INTO feed_preferences (user_id, publisher, preference, changed_at) VALUES (?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET preference = excluded.preference, changed_at = excluded.changed_at
			WHERE preference <> excluded.preference`, c.UserID, publisher, pref, f.Now().UnixMilli())
	default:
		return fmt.Errorf("a preference is prefer, mute or none: %w", store.ErrInvalid)
	}

	if err != nil {
		return fmt.Errorf("feed: prefer: %w", err)
	}

	return nil
}

// preferences gives the caller's preferences by publisher.
func (f feed) preferences(ctx context.Context) ([]preference, error) {
	c, _ := module.CallerFrom(ctx)

	rs, err := f.Store.QueryContext(ctx, `SELECT publisher, preference, changed_at FROM feed_preferences WHERE user_id = ? ORDER BY publisher`,
		c.UserID)
	if err != nil {
		return nil, fmt.Errorf("feed: preferences: %w", err)
	}
	defer rs.Close()

	out := []preference{}

	for rs.Next() {
		var (
			p  preference
			at int64
		)

		if err := rs.Scan(&p.Publisher, &p.Preference, &at); err != nil {
			return nil, fmt.Errorf("feed: preferences: %w", err)
		}

		p.ChangedAt = time.UnixMilli(at).UTC()
		out = append(out, p)
	}

	if err := rs.Err(); err != nil {
		return nil, fmt.Errorf("feed: preferences: %w", err)
	}

	return out, nil
}

// say is a comment to add to a story's discussion.
type say struct {
	Parent  int64  `json:"parent"`      // a comment of the same story it replies under, or 0
	Answers int64  `json:"answers"`     // an agent's reply: the owner's comment it answers
	Label   string `json:"label"`       // the author as shown; its source when left out
	Body    string `json:"body"`        // Markdown
	Key     string `json:"request_key"` // the client's, unique among the owner's comments
}

// comment is one turn of a story's discussion.
type comment struct {
	ID      int64     `json:"id"`
	StoryID string    `json:"story_id"`
	Kind    string    `json:"kind"`   // "owner" for the session cookie, else "agent"
	Author  string    `json:"author"` // "web" or a token's name
	Label   string    `json:"label"`
	Body    string    `json:"body"`
	Parent  int64     `json:"parent"`  // 0 for none
	Answers int64     `json:"answers"` // 0 for none
	Key     string    `json:"request_key"`
	At      time.Time `json:"at"`
}

// commentColumns are a comment's, in the order scanComment reads them.
const commentColumns = `id, story_id, author_kind, author, label, body, coalesce(parent_id, 0), coalesce(answers, 0), request_key, created_at`

// scanComment reads a comment of commentColumns.
func scanComment(sc interface{ Scan(dest ...any) error }) (comment, error) {
	var (
		c         comment
		story, at int64
	)

	if err := sc.Scan(&c.ID, &story, &c.Kind, &c.Author, &c.Label, &c.Body, &c.Parent, &c.Answers, &c.Key, &at); err != nil {
		return comment{}, err
	}

	c.StoryID, c.At = strconv.FormatInt(story, 10), time.UnixMilli(at).UTC()

	return c, nil
}

// comment adds s to the discussion of the caller's story with the id, and
// gives it. The session cookie speaks as the owner, a token as an agent, and
// an agent's comment is a reply that answers one of the owner's, each answered
// once. A request key the owner has used gives the comment it made when s asks
// for that again, and is a conflict otherwise.
func (f feed) comment(ctx context.Context, id int64, s say) (comment, error) {
	c, _ := module.CallerFrom(ctx)

	// No token is named "web", so the source tells the cookie.
	kind := "agent"
	if c.Source == "web" {
		kind = "owner"
	}

	s.Label = cmp.Or(strings.TrimSpace(s.Label), c.Source)

	for _, e := range []error{
		clean("label", &s.Label, 1, maxLine, false),
		clean("body", &s.Body, 1, maxText, true),
		clean("request key", &s.Key, 1, maxLine, false),
	} {
		if e != nil {
			return comment{}, e
		}
	}

	switch {
	case kind == "owner" && s.Answers != 0:
		return comment{}, fmt.Errorf("the owner's comment answers none: %w", store.ErrInvalid)
	case kind == "agent" && s.Answers == 0:
		return comment{}, fmt.Errorf("an agent's comment is a reply, and names the owner's comment it answers: %w", store.ErrInvalid)
	}

	ref := module.NewRef(name, id)
	want := comment{StoryID: strconv.FormatInt(id, 10), Kind: kind, Author: c.Source, Label: s.Label, Body: s.Body, Parent: s.Parent, Answers: s.Answers, Key: s.Key}

	var out comment

	err := f.Store.Tx(ctx, func(tx *sql.Tx) error {
		var err error

		out, err = scanComment(tx.QueryRowContext(ctx, `SELECT `+commentColumns+` FROM story_comments WHERE user_id = ? AND request_key = ?`,
			c.UserID, s.Key))
		if err == nil {
			was := out
			was.ID, was.At = 0, time.Time{}

			if was != want {
				return fmt.Errorf("the request key %q made comment %d, which asked for another: %w", s.Key, out.ID, store.ErrConflict)
			}

			return nil
		}

		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("feed: comment: %w", err)
		}

		var closed bool

		err = tx.QueryRowContext(ctx, `SELECT f.closed_at IS NOT NULL FROM stories s
			LEFT JOIN story_feedback f ON f.user_id = s.user_id AND f.story_id = s.id WHERE s.user_id = ? AND s.id = ?`, c.UserID, id).Scan(&closed)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("story %s: %w", ref, store.ErrNotFound)
		case err != nil:
			return fmt.Errorf("feed: comment: %w", err)
		case closed:
			return fmt.Errorf("the discussion of %s is closed: %w", ref, store.ErrConflict)
		}

		if err := checkComment(ctx, tx, id, s.Parent, "parent", ""); err != nil {
			return err
		}

		if err := checkComment(ctx, tx, id, s.Answers, "answers", "owner"); err != nil {
			return err
		}

		out, err = scanComment(tx.QueryRowContext(ctx, `INSERT INTO story_comments (user_id, story_id, author_kind, author, label, body,
			parent_id, answers, request_key, created_at) VALUES (?, ?, ?, ?, ?, ?, nullif(?, 0), nullif(?, 0), ?, ?) RETURNING `+commentColumns,
			c.UserID, id, kind, c.Source, s.Label, s.Body, s.Parent, s.Answers, s.Key, f.Now().UnixMilli()))

		// The request key is free, so only what it answers can be taken.
		if store.IsUniqueViolation(err) {
			return fmt.Errorf("comment %d is answered already: %w", s.Answers, store.ErrConflict)
		}

		if err != nil {
			return fmt.Errorf("feed: comment: %w", err)
		}

		return nil
	})
	if err != nil {
		return comment{}, err
	}

	return out, nil
}

// checkComment refuses the comment named field unless it is 0 or a comment of the
// story, and one of the author kind when kind is not "".
func checkComment(ctx context.Context, tx *sql.Tx, story, id int64, field, kind string) error {
	if id == 0 {
		return nil
	}

	var got string

	err := tx.QueryRowContext(ctx, `SELECT author_kind FROM story_comments WHERE story_id = ? AND id = ?`, story, id).Scan(&got)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("%s %d is no comment of %s: %w", field, id, module.NewRef(name, story), store.ErrInvalid)
	case err != nil:
		return fmt.Errorf("feed: comment: %w", err)
	case kind != "" && got != kind:
		return fmt.Errorf("%s %d is no comment of the %s: %w", field, id, kind, store.ErrInvalid)
	}

	return nil
}

// thread gives the discussion of the caller's story with the id: each comment
// after the one it replies under, and the replies under one in the order
// they were made.
func (f feed) thread(ctx context.Context, id int64) ([]comment, error) {
	c, _ := module.CallerFrom(ctx)

	var mine bool
	if err := f.Store.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM stories WHERE user_id = ? AND id = ?)`, c.UserID, id).Scan(&mine); err != nil {
		return nil, fmt.Errorf("feed: thread: %w", err)
	}

	if !mine {
		return nil, fmt.Errorf("story %s: %w", module.NewRef(name, id), store.ErrNotFound)
	}

	// A path is the ids from the top, each of one width, so a comment sorts
	// right after its parent's path and before the parent's later siblings.
	rs, err := f.Store.QueryContext(ctx, `WITH RECURSIVE thread (id, path) AS (
			SELECT id, printf('%020d', id) FROM story_comments WHERE story_id = ?1 AND parent_id IS NULL
			UNION ALL
			SELECT c.id, t.path || printf('%020d', c.id) FROM story_comments c JOIN thread t ON c.story_id = ?1 AND c.parent_id = t.id)
		SELECT `+commentColumns+` FROM thread JOIN story_comments USING (id) ORDER BY thread.path`, id)
	if err != nil {
		return nil, fmt.Errorf("feed: thread: %w", err)
	}
	defer rs.Close()

	out := []comment{}

	for rs.Next() {
		cm, err := scanComment(rs)
		if err != nil {
			return nil, fmt.Errorf("feed: thread: %w", err)
		}

		out = append(out, cm)
	}

	if err := rs.Err(); err != nil {
		return nil, fmt.Errorf("feed: thread: %w", err)
	}

	return out, nil
}
