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
