package feed

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// serveList answers a page of the order ?order= names, Latest unless it names
// another, of the stories ?area=, ?from=, ?to= and ?q= keep, after where
// ?before= says the page before ended, ?limit= at most.
func (f feed) serveList(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	in := filter{Order: q.Get("order"), Area: q.Get("area"), From: q.Get("from"), To: q.Get("to"), Query: q.Get("q"), Before: q.Get("before")}

	if l := q.Get("limit"); l != "" {
		var err error
		if in.Limit, err = strconv.Atoi(l); err != nil {
			return fmt.Errorf("limit %q is not a number: %w", l, store.ErrInvalid)
		}
	}

	out, err := f.list(r.Context(), in)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

// servePost publishes the story the body holds, answering 201 with it, or 200
// with the story the caller had of its key or its address.
func (f feed) servePost(w http.ResponseWriter, r *http.Request) error {
	var d draft
	if err := module.Decode(w, r, &d); err != nil {
		return err
	}

	out, err := f.create(r.Context(), d)
	if err != nil {
		return err
	}

	status := http.StatusOK
	if out.Created {
		status = http.StatusCreated
	}

	module.Reply(w, status, out)

	return nil
}

func (f feed) serveGet(w http.ResponseWriter, r *http.Request) error {
	id, err := parseID("story_id", r.PathValue("id"))
	if err != nil {
		return fmt.Errorf("story %q: %w", r.PathValue("id"), store.ErrNotFound)
	}

	out, err := f.read(r.Context(), id)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

// serveReact sets the owner's bookmark and vote on the story to what the
// body gives, and answers the story's feedback and the counts.
func (f feed) serveReact(w http.ResponseWriter, r *http.Request) error {
	id, err := parseID("story_id", r.PathValue("id"))
	if err != nil {
		return fmt.Errorf("story %q: %w", r.PathValue("id"), store.ErrNotFound)
	}

	var in struct {
		Bookmarked *bool `json:"bookmarked"`
		Vote       *int  `json:"vote"`
	}

	if err := module.Decode(w, r, &in); err != nil {
		return err
	}

	fb, err := f.react(r.Context(), id, react{Bookmarked: in.Bookmarked, Vote: in.Vote})
	if err != nil {
		return err
	}

	n, err := f.count(r.Context())
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, struct {
		StoryID  string   `json:"story_id"`
		Feedback feedback `json:"feedback"`
		Counts   counts   `json:"counts"`
	}{strconv.FormatInt(id, 10), fb, n})

	return nil
}

// serveReview answers the owner's feedback as list_feed_feedback gives it, ?limit= stories at most.
func (f feed) serveReview(w http.ResponseWriter, r *http.Request) error {
	var in reviewIn

	if l := r.URL.Query().Get("limit"); l != "" {
		var err error
		if in.Limit, err = strconv.Atoi(l); err != nil {
			return fmt.Errorf("limit %q is not a number: %w", l, store.ErrInvalid)
		}
	}

	out, err := f.review(r.Context(), in)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

func (f feed) serveControls(w http.ResponseWriter, r *http.Request) error {
	out, err := f.readControls(r.Context())
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

// serveSetControls applies the change the body gives to the owner's controls, and answers them.
func (f feed) serveSetControls(w http.ResponseWriter, r *http.Request) error {
	var in adjust
	if err := module.Decode(w, r, &in); err != nil {
		return err
	}

	out, err := f.setControls(r.Context(), in)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

// serveComment adds the owner's turn the body gives to the story's discussion,
// answering 201 with it, or 200 with the turn its retry_key made.
func (f feed) serveComment(w http.ResponseWriter, r *http.Request) error {
	id, err := parseID("story_id", r.PathValue("id"))
	if err != nil {
		return fmt.Errorf("story %q: %w", r.PathValue("id"), store.ErrNotFound)
	}

	var in struct {
		Text     string `json:"text"`
		Parent   string `json:"parent"`
		RetryKey string `json:"retry_key"`
	}

	if err := module.Decode(w, r, &in); err != nil {
		return err
	}

	var parent int64
	if in.Parent != "" {
		if parent, err = parseID("parent", in.Parent); err != nil {
			return err
		}
	}

	out, err := f.comment(r.Context(), id, post{Under: parent, Text: in.Text, Key: in.RetryKey})
	if err != nil {
		return err
	}

	status := http.StatusOK
	if out.Status == "created" {
		status = http.StatusCreated
	}

	module.Reply(w, status, out)

	return nil
}

// serveComments answers the comments of the story's discussion made after the
// comment ?after= names, ?limit= at most, with the discussion's state.
func (f feed) serveComments(w http.ResponseWriter, r *http.Request) error {
	id, err := parseID("story_id", r.PathValue("id"))
	if err != nil {
		return fmt.Errorf("story %q: %w", r.PathValue("id"), store.ErrNotFound)
	}

	var (
		q     = r.URL.Query()
		after int64
		limit int
	)

	if a := q.Get("after"); a != "" {
		if after, err = parseID("after", a); err != nil {
			return err
		}
	}

	if l := q.Get("limit"); l != "" {
		if limit, err = strconv.Atoi(l); err != nil {
			return fmt.Errorf("limit %q is not a number: %w", l, store.ErrInvalid)
		}
	}

	out, err := f.comments(r.Context(), id, after, limit)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

// serveCatalog answers the events Portal may bind, as catalog gives them.
func (f feed) serveCatalog(w http.ResponseWriter, r *http.Request) error {
	out, err := f.catalog(r.Context())
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

// serveBind binds or refreshes the route the path names with the body, answering 204.
func (f feed) serveBind(w http.ResponseWriter, r *http.Request) error {
	var in binding
	if err := module.Decode(w, r, &in); err != nil {
		return err
	}

	if err := f.bind(r.Context(), r.PathValue("route"), in); err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}

// serveUnbind stops the route the path names, answering 204 whether it was bound or not.
func (f feed) serveUnbind(w http.ResponseWriter, r *http.Request) error {
	if err := f.unbind(r.Context(), r.PathValue("route")); err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}
