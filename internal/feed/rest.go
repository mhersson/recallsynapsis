package feed

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// serveList answers a page of Latest, of the stories ?area=, ?from=, ?to= and
// ?q= keep, after the story ?before= names, ?limit= at most.
func (f feed) serveList(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	in := filter{Area: q.Get("area"), From: q.Get("from"), To: q.Get("to"), Query: q.Get("q"), Before: q.Get("before")}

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
