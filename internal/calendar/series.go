package calendar

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// steps are how far each rule steps from one day of a series to the next, in
// years, months and days.
var steps = map[string][3]int{"daily": {0, 0, 1}, "weekly": {0, 0, 7}, "monthly": {0, 1, 0}, "yearly": {1, 0, 0}}

// querier is the store or a transaction of it.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// dateOf is the date a date or a time begins with.
func dateOf(s string) string {
	return s[:len(time.DateOnly)]
}

// midnight is the date s begins with at midnight in UTC, where every day has
// 24 hours.
func midnight(s string) time.Time {
	d, _ := time.Parse(time.DateOnly, dateOf(s))

	return d
}

// plus is the date n days after the date s begins with.
func plus(s string, n int) string {
	return midnight(s).AddDate(0, 0, n).Format(time.DateOnly)
}

// between is how many days the date b begins with is after that of a,
// counted in seconds, since a time.Duration spans no more than 292 years.
func between(a, b string) int {
	return int((midnight(b).Unix() - midnight(a).Unix()) / (24 * 60 * 60))
}

// length is how many days after its start f ends.
func (f fields) length() int {
	return between(f.starts, f.ends)
}

// checkRule refuses a rule no series may have: one that is none of the four,
// an end on an event that does not repeat, an until before the first day,
// which a series always holds, and an end both on a date and after a number
// of times.
func (f fields) checkRule() error {
	_, repeats := steps[f.repeats]

	switch {
	case !repeats && f.repeats != "":
		return fmt.Errorf("repeats %q is daily, weekly, monthly or yearly, or \"\" for an event that does not repeat: %w", f.repeats,
			store.ErrInvalid)
	case !repeats && (f.until != "" || f.times != 0):
		return fmt.Errorf("until and times end an event that repeats, and this one does not: %w", store.ErrInvalid)
	case f.until != "" && form(f.until) != time.DateOnly:
		return fmt.Errorf("until %q is not a date, YYYY-MM-DD: %w", f.until, store.ErrInvalid)
	case f.until != "" && f.until < dateOf(f.starts):
		return fmt.Errorf("until %s is before the first day, %s, which a series always holds: %w", f.until, dateOf(f.starts), store.ErrInvalid)
	case f.times < 0:
		return fmt.Errorf("times is at least 1, or 0 for a series without end: %w", store.ErrInvalid)
	case f.until != "" && f.times != 0:
		return fmt.Errorf("a series ends on a date, until, or after a number of times, never both: %w", store.ErrInvalid)
	}

	return nil
}

// days yields the dates of the series f in order, from the date lo on; an
// event that does not repeat has its first day alone. Each is the first day
// stepped by the calendar, so a date that does not exist, such as 31 April or
// 29 February of a common year, is left out and not counted, as iCalendar has
// it, while a day cancelled is yielded and counted. No day is after 9999.
func (f fields) days(lo string) iter.Seq[string] {
	return func(yield func(string) bool) {
		first := dateOf(f.starts)

		step, ok := steps[f.repeats]
		if !ok {
			if first >= lo {
				yield(first)
			}

			return
		}

		y, m, d := midnight(first).Date()
		k := 0

		// A step of days always lands on a date, so the k steps before lo are k days.
		if step[2] != 0 && lo > first {
			k = between(first, lo) / step[2]
		}

		for n := k; ; k++ {
			at := time.Date(y+k*step[0], m+time.Month(k*step[1]), d+k*step[2], 0, 0, 0, 0, time.UTC)
			if at.Year() > 9999 {
				return
			}

			if step[2] == 0 && at.Day() != d {
				continue
			}

			n++

			date := at.Format(time.DateOnly)
			if f.times > 0 && n > f.times || f.until != "" && date > f.until {
				return
			}

			if date >= lo && !yield(date) {
				return
			}
		}
	}
}

// from gives the first day of the series f not before the date lo, or ""
// when none is left.
func (f fields) from(lo string) string {
	for d := range f.days(lo) {
		return d
	}

	return ""
}

// on gives the occurrence of the series f on its date date, as an event that
// does not repeat: the series' times of day on that date, and its length in
// days, so no change of the clocks moves it.
func (f fields) on(date string) fields {
	o := f
	o.repeats, o.until, o.times = "", "", 0
	o.starts, o.ends = date+f.starts[len(time.DateOnly):], plus(date, f.length())+f.ends[len(time.DateOnly):]

	return o
}

// shown gives the occurrence of the series f, of the event id in the area
// whose slug is area, on its date date, as a list and an event in full give
// it.
func (f fields) shown(id int64, date, area string) row {
	o := f.on(date)

	return row{
		ID: id, Ref: module.NewRef(name, id), Title: o.title, Area: area, Where: o.where, AllDay: len(o.starts) == len(time.DateOnly),
		Starts: o.starts, StartsDay: weekday(o.starts), Ends: o.ends, EndsDay: weekday(o.ends), Occurrence: date, Repeats: f.repeats,
		area: f.area,
	}
}

// touches reports whether an event from starts to ends has time on a day
// from from to to: one that ends at 00:00 has none on the day it ends.
func touches(starts, ends, from, to string) bool {
	return starts <= to+"T23:59" && (ends == from || ends > from+"T00:00")
}

// spread gives each occurrence of the user's events, in every area, with
// time on a day from from to to, the soonest first, one that began before
// from and still lasts among them.
func (cal calendar) spread(ctx context.Context, slugs map[int64]string, userID int64, from, to string) ([]row, error) {
	type series struct {
		id int64
		fields
	}

	// Every start on to or before it is at most to||'T23:59'. An end that is a
	// date is on its own day, and one that is a time is on from only after
	// from's midnight. A series is read whole, and touches tells which of its
	// occurrences are in the span.
	rows, err := cal.Store.QueryContext(ctx, `SELECT id, `+fieldColumns+` FROM events WHERE user_id = ?1 AND starts <= ?3 || 'T23:59'
		AND (repeats != '' OR ends = ?2 OR ends > ?2 || 'T00:00')`, userID, from, to)
	if err != nil {
		return nil, fmt.Errorf("calendar: list: %w", err)
	}
	defer rows.Close()

	var all []series

	for rows.Next() {
		var s series
		if err := rows.Scan(append([]any{&s.id}, s.targets()...)...); err != nil {
			return nil, fmt.Errorf("calendar: list: %w", err)
		}

		all = append(all, s)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("calendar: list: %w", err)
	}

	out := []row{}

	for _, s := range all {
		area, err := slug(slugs, s.id, s.area)
		if err != nil {
			return nil, err
		}

		for date := range s.days(plus(from, -s.length())) {
			if date > to {
				break
			}

			if r := s.shown(s.id, date, area); touches(r.Starts, r.Ends, from, to) {
				out = append(out, r)
			}
		}
	}

	slices.SortFunc(out, func(a, b row) int {
		return cmp.Or(strings.Compare(a.Starts, b.Starts), strings.Compare(a.Ends, b.Ends), cmp.Compare(a.ID, b.ID),
			strings.Compare(a.Occurrence, b.Occurrence))
	})

	return out, nil
}

// load reads the user's event with the id.
func load(ctx context.Context, q querier, userID, id int64) (fields, error) {
	var f fields

	err := q.QueryRowContext(ctx, `SELECT `+fieldColumns+` FROM events WHERE user_id = ? AND id = ?`, userID, id).Scan(f.targets()...)
	if errors.Is(err, sql.ErrNoRows) {
		return fields{}, fmt.Errorf("event %s: %w", module.NewRef(name, id), store.ErrNotFound)
	}

	if err != nil {
		return fields{}, fmt.Errorf("calendar: read: %w", err)
	}

	return f, nil
}
