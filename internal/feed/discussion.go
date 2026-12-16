package feed

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// labels are the authors a comment shows, by its kind, so no request names one.
var labels = map[string]string{"owner": "Owner", "agent": "Assistant"}

// post is a comment to add to a story's discussion.
type post struct {
	Under int64  // the comment of the story it is under, or 0; a reply's is the last owner turn it answers
	Text  string // Markdown
	Key   string // the client's retry key, unique among the owner's comments
}

// comment is one turn of a story's discussion. Each id in it is a positive
// decimal, or "" for none.
type comment struct {
	ID        int64     `json:"-"`
	CommentID string    `json:"comment_id"`
	StoryID   string    `json:"story_id"`
	Kind      string    `json:"kind"`   // "owner" for the session cookie, "agent" for the writer's token
	Author    string    `json:"author"` // "web" or the writer token's name
	Label     string    `json:"label"`  // as labels gives it
	Text      string    `json:"text"`
	Parent    string    `json:"parent"`  // the comment it is under
	Answers   string    `json:"answers"` // a reply's: the last owner turn it answers
	Key       string    `json:"retry_key"`
	At        time.Time `json:"at"`
}

// talk is the state of a story's discussion, as a page picks it up again.
type talk struct {
	Comments   int      `json:"comments"`
	Unanswered []string `json:"unanswered"` // the owner's turns no reply answers, by comment_id, oldest first
	Closed     bool     `json:"closed"`
	// Waiting is whether a reply is awaited: the feed has a writer and the
	// handoff of the newest turn unanswered is pending or accepted.
	Waiting bool `json:"waiting"`
	// Handoff is how the newest turn unanswered was handed to Portal while the
	// owner opts in and the discussion is open: "" when it was not, as for a
	// turn made with no route bound, "accepted" once Portal took it, "pending"
	// while a delivery of it waits, and else "failed".
	Handoff string `json:"handoff"`
}

// said is what adding a comment gives.
type said struct {
	// Status is created; replayed when its retry key made the comment
	// already; or covered when a reply's turn was answered already.
	Status     string  `json:"status"`
	Comment    comment `json:"comment"` // the comment made, the one the key made, or the reply that answered the turn
	Discussion talk    `json:"discussion"`
}

// turns is a page of a discussion, in the order its comments were made.
type turns struct {
	Comments   []comment `json:"comments"`
	Next       string    `json:"next"` // the comment_id to give as after to read on; "" at the last
	Discussion talk      `json:"discussion"`
}

// decimal is id as a comment gives it: "" for none.
func decimal(id int64) string {
	if id == 0 {
		return ""
	}

	return strconv.FormatInt(id, 10)
}

// commentColumns are a comment's, in the order scanComment reads them.
const commentColumns = `id, story_id, author_kind, author, label, body, coalesce(parent_id, 0), coalesce(answers, 0), request_key, created_at`

// scanComment reads a comment of commentColumns.
func scanComment(sc interface{ Scan(dest ...any) error }) (comment, error) {
	var (
		c                          comment
		story, parent, answers, at int64
	)

	if err := sc.Scan(&c.ID, &story, &c.Kind, &c.Author, &c.Label, &c.Text, &parent, &answers, &c.Key, &at); err != nil {
		return comment{}, err
	}

	c.CommentID, c.StoryID, c.Parent, c.Answers = decimal(c.ID), decimal(story), decimal(parent), decimal(answers)
	c.At = time.UnixMilli(at).UTC()

	return c, nil
}

// comment adds p to the discussion of the caller's story with the id. The
// session cookie adds the owner's turn, and the writer's token alone a reply,
// which answers the owner's turn it is under and each earlier one of the
// story still unanswered, so a later turn stays unanswered. A retry key the
// owner has gives the comment it made when p asks for that again, and is a
// conflict otherwise. A new owner turn is queued for Portal in its own
// transaction while the owner opts in and the feed has a writer, which wakes
// the delivery once committed, and a new comment is told to the owner's pages
// once stored.
func (f feed) comment(ctx context.Context, id int64, p post) (said, error) {
	c, _ := module.CallerFrom(ctx)

	want := comment{StoryID: decimal(id), Kind: "owner", Author: c.Source, Parent: decimal(p.Under)}

	if c.TokenID != 0 {
		if !f.writer(c) {
			return said{}, &module.Refusal{Status: http.StatusForbidden, Text: "only the API token writer_token names replies in a discussion"}
		}

		if p.Under == 0 {
			return said{}, fmt.Errorf("a reply names the owner's turn it answers: %w", store.ErrInvalid)
		}

		want.Kind, want.Answers = "agent", want.Parent
	}

	for _, e := range []error{clean("text", &p.Text, 1, maxText, true), clean("retry key", &p.Key, 1, maxLine, false)} {
		if e != nil {
			return said{}, e
		}
	}

	want.Label, want.Text, want.Key = labels[want.Kind], p.Text, p.Key

	var (
		out    said
		area   int64
		queued bool
	)

	err := f.Store.Tx(ctx, func(tx *sql.Tx) error {
		was, err := scanComment(tx.QueryRowContext(ctx, `SELECT `+commentColumns+` FROM story_comments WHERE user_id = ? AND request_key = ?`,
			c.UserID, p.Key))

		switch {
		case err == nil:
			out = said{Status: "replayed", Comment: was}
			was.ID, was.CommentID, was.At = 0, "", time.Time{}

			if was != want {
				return fmt.Errorf("the retry key %q made comment %s, which asked for another: %w", p.Key, out.Comment.CommentID, store.ErrConflict)
			}
		case errors.Is(err, sql.ErrNoRows):
			if out, area, err = f.add(ctx, tx, id, p.Under, want); err != nil {
				return err
			}
		default:
			return fmt.Errorf("feed: comment: %w", err)
		}

		// A new turn is handed off while the owner opts in and the feed has a writer, as add refuses a closed discussion.
		if out.Status == "created" && want.Kind == "owner" && f.settings.WriterToken != 0 {
			var on bool
			if on, err = optedIn(ctx, tx, c.UserID); err == nil && on {
				queued, err = f.queue(ctx, tx, id, out.Comment)
			}

			if err != nil {
				return err
			}
		}

		out.Discussion, err = f.talk(ctx, tx, id)

		return err
	})
	if err != nil {
		return said{}, err
	}

	if queued {
		f.events.poke()
	}

	if out.Status == "created" {
		kind := "comment"
		if want.Kind == "agent" {
			kind = "reply"
		}

		f.Changed(ctx, module.Change{Module: name, Kind: kind, ID: id, Area: area, StoryID: want.StoryID, CommentID: out.Comment.CommentID})
	}

	return out, nil
}

// add writes w in tx as a new comment of the caller's story with the id,
// under its comment under, and gives it with the story's area, or 0 for a
// new project. A reply records each turn it answers, or, when its turn was
// answered already, writes nothing and gives the reply that answered it.
func (f feed) add(ctx context.Context, tx *sql.Tx, id, under int64, w comment) (said, int64, error) {
	c, _ := module.CallerFrom(ctx)
	ref := module.NewRef(name, id)

	field, answers := "parent", int64(0)
	if w.Kind == "agent" {
		field, answers = "comment_id", under
	}

	var (
		area   int64
		closed bool
	)

	err := tx.QueryRowContext(ctx, `SELECT coalesce(s.area_id, 0), f.closed_at IS NOT NULL FROM stories s
		LEFT JOIN story_feedback f ON f.user_id = s.user_id AND f.story_id = s.id WHERE s.user_id = ? AND s.id = ?`, c.UserID, id).Scan(&area, &closed)
	if errors.Is(err, sql.ErrNoRows) {
		return said{}, 0, fmt.Errorf("story %s: %w", ref, store.ErrNotFound)
	}

	if err != nil {
		return said{}, 0, fmt.Errorf("feed: comment: %w", err)
	}

	if under != 0 {
		var kind string

		err := tx.QueryRowContext(ctx, `SELECT author_kind FROM story_comments WHERE story_id = ? AND id = ?`, id, under).Scan(&kind)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			return said{}, 0, fmt.Errorf("%s %d is no comment of %s: %w", field, under, ref, store.ErrInvalid)
		case err != nil:
			return said{}, 0, fmt.Errorf("feed: comment: %w", err)
		case answers != 0 && kind != "owner":
			return said{}, 0, fmt.Errorf("comment_id %d is no turn of the owner's: %w", under, store.ErrInvalid)
		}
	}

	if answers != 0 {
		by, err := scanComment(tx.QueryRowContext(ctx, `SELECT `+commentColumns+` FROM story_comments
			WHERE id = (SELECT reply FROM story_answers WHERE story_id = ? AND turn = ?)`, id, answers))

		switch {
		case err == nil:
			return said{Status: "covered", Comment: by}, area, nil
		case !errors.Is(err, sql.ErrNoRows):
			return said{}, 0, fmt.Errorf("feed: comment: %w", err)
		}
	}

	if closed {
		return said{}, 0, fmt.Errorf("the discussion of %s is closed: %w", ref, store.ErrConflict)
	}

	made, err := scanComment(tx.QueryRowContext(ctx, `INSERT INTO story_comments (user_id, story_id, author_kind, author, label, body,
		parent_id, answers, request_key, created_at) VALUES (?, ?, ?, ?, ?, ?, nullif(?, 0), nullif(?, 0), ?, ?) RETURNING `+commentColumns,
		c.UserID, id, w.Kind, w.Author, w.Label, w.Text, under, answers, w.Key, f.Now().UnixMilli()))
	if err != nil {
		return said{}, 0, fmt.Errorf("feed: comment: %w", err)
	}

	if answers != 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO story_answers (user_id, story_id, turn, reply)
			SELECT user_id, story_id, id, ?3 FROM story_comments c WHERE story_id = ?1 AND author_kind = 'owner' AND id <= ?2
				AND NOT EXISTS (SELECT 1 FROM story_answers WHERE story_id = c.story_id AND turn = c.id)`, id, answers, made.ID); err != nil {
			return said{}, 0, fmt.Errorf("feed: comment: %w", err)
		}
	}

	return said{Status: "created", Comment: made}, area, nil
}

// querier reads in a transaction or out of one.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// talk gives the state of the discussion of the caller's story with the id, read through q.
func (f feed) talk(ctx context.Context, q querier, id int64) (talk, error) {
	c, _ := module.CallerFrom(ctx)

	var (
		t          talk
		unanswered string
		opted      bool
	)

	// The handoff is that of the newest open turn's event, which keeps whether Portal accepted it.
	err := q.QueryRowContext(ctx, `WITH open (id) AS (SELECT id FROM story_comments c WHERE story_id = ?2 AND author_kind = 'owner'
			AND NOT EXISTS (SELECT 1 FROM story_answers WHERE story_id = c.story_id AND turn = c.id))
		SELECT (SELECT count(*) FROM story_comments WHERE story_id = s.id),
			(SELECT json_group_array(cast(id AS TEXT) ORDER BY id) FROM open),
			f.closed_at IS NOT NULL, coalesce((SELECT discussion FROM feed_settings WHERE user_id = s.user_id), 0),
			coalesce((SELECT iif(e.accepted, 'accepted', iif(EXISTS (SELECT 1 FROM feed_deliveries
					WHERE user_id = e.user_id AND event = e.id AND state = 'pending'), 'pending', 'failed'))
				FROM feed_events e WHERE e.comment_id = (SELECT max(id) FROM open)), '')
		FROM stories s LEFT JOIN story_feedback f ON f.user_id = s.user_id AND f.story_id = s.id WHERE s.user_id = ?1 AND s.id = ?2`,
		c.UserID, id).Scan(&t.Comments, &unanswered, &t.Closed, &opted, &t.Handoff)
	if errors.Is(err, sql.ErrNoRows) {
		return talk{}, fmt.Errorf("story %s: %w", module.NewRef(name, id), store.ErrNotFound)
	}

	if err == nil {
		err = json.Unmarshal([]byte(unanswered), &t.Unanswered)
	}

	if err != nil {
		return talk{}, fmt.Errorf("feed: discussion: %w", err)
	}

	if !opted || t.Closed {
		t.Handoff = ""
	}

	t.Waiting = f.settings.WriterToken != 0 && (t.Handoff == "pending" || t.Handoff == "accepted")

	return t, nil
}

// comments gives the comments of the discussion of the caller's story with
// the id made after the comment after, or from the first when it is 0, the
// oldest first and at most limit, 20 when it is 0, with the state of the discussion.
func (f feed) comments(ctx context.Context, id, after int64, limit int) (turns, error) {
	if limit < 0 || limit > maxPage {
		return turns{}, fmt.Errorf("limit is at most %d: %w", maxPage, store.ErrInvalid)
	}

	t, err := f.talk(ctx, f.Store, id)
	if err != nil {
		return turns{}, err
	}

	limit = cmp.Or(limit, defaultPage)

	rs, err := f.Store.QueryContext(ctx, `SELECT `+commentColumns+` FROM story_comments WHERE story_id = ? AND id > ? ORDER BY id LIMIT ?`,
		id, after, limit+1)
	if err != nil {
		return turns{}, fmt.Errorf("feed: discussion: %w", err)
	}
	defer rs.Close()

	out := turns{Comments: []comment{}, Discussion: t}

	for rs.Next() {
		cm, err := scanComment(rs)
		if err != nil {
			return turns{}, fmt.Errorf("feed: discussion: %w", err)
		}

		out.Comments = append(out.Comments, cm)
	}

	if err := rs.Err(); err != nil {
		return turns{}, fmt.Errorf("feed: discussion: %w", err)
	}

	if len(out.Comments) > limit {
		out.Comments = out.Comments[:limit]
		out.Next = out.Comments[limit-1].CommentID
	}

	return out, nil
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
