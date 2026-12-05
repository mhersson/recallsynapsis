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

// serveGet answers the event in full, or its day ?occurrence= when it names one.
func (cal calendar) serveGet(w http.ResponseWriter, r *http.Request) error {
	id, date, err := target(r)
	if err != nil {
		return err
	}

	out, err := cal.get(r.Context(), id, date)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

// serveChange changes the event, or its day ?occurrence= alone when it names one.
func (cal calendar) serveChange(w http.ResponseWriter, r *http.Request) error {
	id, date, err := target(r)
	if err != nil {
		return err
	}

	var ch change
	if err := module.Decode(w, r, &ch); err != nil {
		return err
	}

	out, err := cal.change(r.Context(), id, date, ch)
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, out)

	return nil
}

// serveDelete deletes the event, or cancels its day ?occurrence= alone when it
// names one.
func (cal calendar) serveDelete(w http.ResponseWriter, r *http.Request) error {
	id, date, err := target(r)
	if err != nil {
		return err
	}

	if err := cal.remove(r.Context(), id, date); err != nil {
		return err
	}

	w.WriteHeader(http.StatusNoContent)

	return nil
}

// serveKinds answers the caller's kinds of notification.
func (cal calendar) serveKinds(w http.ResponseWriter, r *http.Request) error {
	k, err := cal.readKinds(r.Context())
	if err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, k)

	return nil
}

// serveChangeKinds sets the kinds of notification the body gives, keeps the
// others, and answers them all.
func (cal calendar) serveChangeKinds(w http.ResponseWriter, r *http.Request) error {
	k, err := cal.readKinds(r.Context())
	if err != nil {
		return err
	}

	// Decoded over the kinds kept, a body changes only the fields it gives.
	if err := module.Decode(w, r, &k); err != nil {
		return err
	}

	if err := cal.keepKinds(r.Context(), k); err != nil {
		return err
	}

	module.Reply(w, http.StatusOK, k)

	return nil
}

// target reads the id in the path, and ?occurrence=, the date of the one day
// a route acts on, or "" for the whole event. An id that is not a number names
// no event, and an occurrence given empty names no day, so a request meant
// for one day never reaches every day.
func target(r *http.Request) (int64, string, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("event %q: %w", r.PathValue("id"), store.ErrNotFound)
	}

	q := r.URL.Query()
	if q.Has("occurrence") && q.Get("occurrence") == "" {
		return 0, "", noDay(id)
	}

	return id, q.Get("occurrence"), nil
}

// noDay refuses an occurrence of the event id given empty.
func noDay(id int64) error {
	return fmt.Errorf("event %s has no day \"\": %w", module.NewRef(name, id), store.ErrNotFound)
}
