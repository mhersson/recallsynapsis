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

// exception is one day of a series cancelled or changed on its own: a field
// that is not valid has the series' value, and starts and ends are valid
// together.
type exception struct {
	cancelled                               bool
	title, description, where, starts, ends sql.NullString
}

// querier is the store or a transaction of it.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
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

		// k counts the steps, a date that does not exist among them, and n the days alone.
		n := k

		for ; ; k++ {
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

// from gives the first day of the series f not before the date lo that xs
// does not cancel, or "" when none is left.
func (f fields) from(lo string, xs map[string]exception) string {
	for d := range f.days(lo) {
		if !xs[d].cancelled {
			return d
		}
	}

	return ""
}

// named refuses date unless it names a day of the series f of the event id
// that xs does not cancel. Only an event that repeats has days to name.
func (f fields) named(id int64, date string, xs map[string]exception) error {
	switch {
	case f.repeats == "":
		return fmt.Errorf("event %s does not repeat, so no occurrence of it is named: %w", module.NewRef(name, id), store.ErrInvalid)
	case form(date) != time.DateOnly || f.from(date, xs) != date:
		return fmt.Errorf("event %s has no day %q: %w", module.NewRef(name, id), date, store.ErrNotFound)
	}

	return nil
}

// on gives the occurrence of the series f on its date date, as x changes it,
// as an event that does not repeat: the series' times of day on that date,
// and its length in days, so no change of the clocks moves it.
func (f fields) on(date string, x exception) fields {
	o := f
	o.repeats, o.until, o.times = "", "", 0
	o.starts, o.ends = date+f.starts[len(time.DateOnly):], plus(date, f.length())+f.ends[len(time.DateOnly):]

	own := func(field *string, v sql.NullString) {
		if v.Valid {
			*field = v.String
		}
	}

	own(&o.title, x.title)
	own(&o.description, x.description)
	own(&o.where, x.where)
	own(&o.starts, x.starts)
	own(&o.ends, x.ends)

	return o
}

// shown gives the occurrence of the series f, of the event id in the area
// whose slug is area, on its date date as x changes it, as a list and an
// event in full give it, with no overlaps yet.
func (f fields) shown(id int64, date string, x exception, area string) row {
	o := f.on(date, x)

	return row{
		ID: id, Ref: module.NewRef(name, id), Title: o.title, Area: area, Where: o.where, AllDay: len(o.starts) == len(time.DateOnly),
		Starts: o.starts, StartsDay: weekday(o.starts), Ends: o.ends, EndsDay: weekday(o.ends), Occurrence: date, Repeats: f.repeats,
		Differs: x != (exception{}), Overlaps: []overlap{}, area: f.area,
	}
}

// touches reports whether an event from starts to ends has time on a day
// from from to to: one that ends at 00:00 has none on the day it ends.
func touches(starts, ends, from, to string) bool {
	return starts <= to+"T23:59" && (ends == from || ends > from+"T00:00")
}

// overlaps gives the occurrences of pool, sorted by their start, whose time
// meets r's: both have a time, and each starts before the other ends.
func overlaps(r row, pool []row) []overlap {
	out := []overlap{}
	if r.AllDay {
		return out
	}

	for _, p := range pool {
		if p.Starts >= r.Ends {
			break
		}

		if p.AllDay || p.Ends <= r.Starts || p.ID == r.ID && p.Occurrence == r.Occurrence {
			continue
		}

		out = append(out, overlap{Ref: p.Ref, Occurrence: p.Occurrence, Title: p.Title, Starts: p.Starts, Ends: p.Ends})
	}

	return out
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
	// from's midnight. Every series is read, since a day of one may move to
	// any date, and touches tells which of its occurrences are in the span.
	rows, err := cal.Store.QueryContext(ctx, `SELECT id, `+fieldColumns+` FROM events WHERE user_id = ?1
		AND (repeats != '' OR starts <= ?3 || 'T23:59' AND (ends = ?2 OR ends > ?2 || 'T00:00'))`, userID, from, to)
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

	xs, err := exceptions(ctx, cal.Store, userID, 0)
	if err != nil {
		return nil, err
	}

	out := []row{}

	for _, s := range all {
		area, err := slug(slugs, s.id, s.area)
		if err != nil {
			return nil, err
		}

		out = append(out, s.within(s.id, xs[s.id], area, from, to)...)
	}

	slices.SortFunc(out, soonest)

	return out, nil
}

// within gives the occurrences of the series f of the event id, in the area
// whose slug is area, with time on a day from from to to, in no order; xs
// are its cancelled and changed days.
func (f fields) within(id int64, xs map[string]exception, area, from, to string) []row {
	var out []row

	keep := func(r row) {
		if touches(r.Starts, r.Ends, from, to) {
			out = append(out, r)
		}
	}

	for date := range f.days(plus(from, -f.length())) {
		if date > to {
			break
		}

		if _, ok := xs[date]; !ok {
			keep(f.shown(id, date, exception{}, area))
		}
	}

	for date, x := range xs {
		if !x.cancelled {
			keep(f.shown(id, date, x, area))
		}
	}

	return out
}

// soonest orders occurrences by their start, then their end. A date sorts
// before a time on it, so what lasts all day comes before what has a time.
func soonest(a, b row) int {
	return cmp.Or(strings.Compare(a.Starts, b.Starts), strings.Compare(a.Ends, b.Ends), cmp.Compare(a.ID, b.ID),
		strings.Compare(a.Occurrence, b.Occurrence))
}

// exceptions gives the cancelled and changed days of the user's events, or
// of their event id alone unless it is 0, by event and date.
func exceptions(ctx context.Context, q querier, userID, id int64) (map[int64]map[string]exception, error) {
	rows, err := q.QueryContext(ctx, `SELECT event_id, occurrence, cancelled, x.title, x.description, x.location, x.starts, x.ends
		FROM event_exceptions x JOIN events ON events.id = x.event_id WHERE user_id = ?1 AND ?2 IN (0, x.event_id)`, userID, id)
	if err != nil {
		return nil, fmt.Errorf("calendar: days: %w", err)
	}
	defer rows.Close()

	out := map[int64]map[string]exception{}

	for rows.Next() {
		var (
			id   int64
			date string
			x    exception
		)

		if err := rows.Scan(&id, &date, &x.cancelled, &x.title, &x.description, &x.where, &x.starts, &x.ends); err != nil {
			return nil, fmt.Errorf("calendar: days: %w", err)
		}

		if out[id] == nil {
			out[id] = map[string]exception{}
		}

		out[id][date] = x
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("calendar: days: %w", err)
	}

	return out, nil
}

// load reads the user's event with the id, and its cancelled and changed
// days by date.
func load(ctx context.Context, q querier, userID, id int64) (fields, map[string]exception, error) {
	var f fields

	err := q.QueryRowContext(ctx, `SELECT `+fieldColumns+` FROM events WHERE user_id = ? AND id = ?`, userID, id).Scan(f.targets()...)
	if errors.Is(err, sql.ErrNoRows) {
		return fields{}, nil, fmt.Errorf("event %s: %w", module.NewRef(name, id), store.ErrNotFound)
	}

	if err != nil {
		return fields{}, nil, fmt.Errorf("calendar: read: %w", err)
	}

	xs, err := exceptions(ctx, q, userID, id)
	if err != nil {
		return fields{}, nil, err
	}

	return f, xs[id], nil
}

// put keeps x as the day date of the event id, or drops the day's row when x
// leaves the day as its series has it.
func put(ctx context.Context, tx *sql.Tx, id int64, date string, x exception) error {
	query, args := `DELETE FROM event_exceptions WHERE event_id = ? AND occurrence = ?`, []any{id, date}

	if x != (exception{}) {
		query = `REPLACE INTO event_exceptions (event_id, occurrence, cancelled, title, description, location, starts, ends)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

		args = append(args, x.cancelled, x.title, x.description, x.where, x.starts, x.ends)
	}

	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("calendar: day: %w", err)
	}

	return nil
}

// reshape sets what ch gives on the series f of the event id, whose
// cancelled and changed days are xs, with area the id of the area ch names.
// A day changed on its own loses its own value of each field ch gives, and
// both its own times when ch gives either, and a day cancelled stays so; a
// date no longer of the series loses its day, and an event that repeats no
// more keeps none. It reports whether it changed anything.
func reshape(ctx context.Context, tx *sql.Tx, id int64, f *fields, xs map[string]exception, ch change, area int64, zone string) (bool, error) {
	was := *f
	f.apply(ch, area, zone)

	if err := f.check(); err != nil {
		return false, err
	}

	changed := *f != was

	for date, x := range xs {
		y := x

		if ch.Title != nil {
			y.title = sql.NullString{}
		}

		if ch.Description != nil {
			y.description = sql.NullString{}
		}

		if ch.Where != nil {
			y.where = sql.NullString{}
		}

		if ch.Starts != nil || ch.Ends != nil {
			y.starts, y.ends = sql.NullString{}, sql.NullString{}
		}

		if f.repeats == "" || f.from(date, nil) != date {
			y = exception{}
		}

		if y == x {
			continue
		}

		if err := put(ctx, tx, id, date, y); err != nil {
			return false, err
		}

		changed = true
	}

	return changed, nil
}

// alter sets what ch gives on the day date of the series f of the event id,
// whose cancelled and changed days are xs, keeping of the day only what
// differs from the series. It reports whether it changed the day.
func alter(ctx context.Context, tx *sql.Tx, id int64, f fields, xs map[string]exception, date string, ch change) (bool, error) {
	if err := f.named(id, date, xs); err != nil {
		return false, err
	}

	x, plain := xs[date], f.on(date, exception{})

	o := f.on(date, x)
	o.apply(ch, 0, "")

	if err := o.check(); err != nil {
		return false, err
	}

	own := func(v, series string) sql.NullString {
		if v == series {
			return sql.NullString{}
		}

		return sql.NullString{String: v, Valid: true}
	}

	y := exception{title: own(o.title, plain.title), description: own(o.description, plain.description), where: own(o.where, plain.where)}

	// The two times are one thing: a day with either of its own keeps both.
	if o.starts != plain.starts || o.ends != plain.ends {
		y.starts, y.ends = sql.NullString{String: o.starts, Valid: true}, sql.NullString{String: o.ends, Valid: true}
	}

	if y == x {
		return false, nil
	}

	return true, put(ctx, tx, id, date, y)
}
