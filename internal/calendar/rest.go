package calendar

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// serveList answers the occurrences of the span ?from= to ?to=, of the area
// ?area= names when it names one, and which day it is.
func (cal calendar) serveList(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()

	out, err := cal.list(r.Context(), span{from: q.Get("from"), to: q.Get("to"), area: q.Get("area")})
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

func (cal calendar) serveCreate(w http.ResponseWriter, r *http.Request) error {
	var d draft
	if err := module.Decode(w, r, &d); err != nil {
		return err
	}

	out, err := cal.create(r.Context(), d)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusCreated, out)

	return nil
}

func (cal calendar) serveGet(w http.ResponseWriter, r *http.Request) error {
	id, err := eventID(r)
	if err != nil {
		return err
	}

	out, err := cal.get(r.Context(), id)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

func (cal calendar) serveChange(w http.ResponseWriter, r *http.Request) error {
	id, err := eventID(r)
	if err != nil {
		return err
	}

	var ch change
	if err := module.Decode(w, r, &ch); err != nil {
		return err
	}

	out, err := cal.change(r.Context(), id, ch)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

func (cal calendar) serveDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := eventID(r)
	if err != nil {
		return err
	}

	if err := cal.remove(r.Context(), id); err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}

// eventID reads the id in the path; one that is not a number names no event.
func eventID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("event %q: %w", r.PathValue("id"), store.ErrNotFound)
	}

	return id, nil
}
