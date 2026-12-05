package calendar

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// kinds are the notifications a user gets of their events, each switched on
// or off: a reminder some minutes before an event with a time starts, and the
// day's events at an hour, HH:MM.
type kinds struct {
	Before        bool   `json:"before"`
	BeforeMinutes int    `json:"before_minutes"`
	Morning       bool   `json:"morning"`
	MorningAt     string `json:"morning_at"`
}

// fresh are the kinds of a user who has changed none.
var fresh = kinds{Before: true, BeforeMinutes: 15, Morning: true, MorningAt: "07:00"}

// waits are the minutes a reminder may come before its event starts.
var waits = []int{0, 5, 10, 15, 30, 60}

// kindColumns are event_notify's columns of the kinds, in the order dest gives them.
const kindColumns = `before, before_minutes, morning, morning_at`

// clockLayout is the form of an hour, HH:MM.
const clockLayout = "15:04"

func (k *kinds) dest() []any {
	return []any{&k.Before, &k.BeforeMinutes, &k.Morning, &k.MorningAt}
}

// readKinds gives the caller's kinds.
func (cal calendar) readKinds(ctx context.Context) (kinds, error) {
	c, _ := module.CallerFrom(ctx)
	k := fresh

	err := cal.Store.QueryRowContext(ctx, `SELECT `+kindColumns+` FROM event_notify WHERE user_id = ?`, c.UserID).Scan(k.dest()...)
	if errors.Is(err, sql.ErrNoRows) {
		return fresh, nil
	}

	if err != nil {
		return kinds{}, fmt.Errorf("calendar: read the notifications: %w", err)
	}

	return k, nil
}

// keepKinds keeps k as the caller's kinds, and refuses a wait that is none of
// waits and an hour that is not HH:MM.
func (cal calendar) keepKinds(ctx context.Context, k kinds) error {
	c, _ := module.CallerFrom(ctx)

	if !slices.Contains(waits, k.BeforeMinutes) {
		return fmt.Errorf("before_minutes %d is 0, 5, 10, 15, 30 or 60: %w", k.BeforeMinutes, store.ErrInvalid)
	}

	if at, err := time.Parse(clockLayout, k.MorningAt); err != nil || at.Format(clockLayout) != k.MorningAt {
		return fmt.Errorf("morning_at %q is not a time of day, HH:MM: %w", k.MorningAt, store.ErrInvalid)
	}

	if _, err := cal.Store.ExecContext(ctx, `REPLACE INTO event_notify (user_id, `+kindColumns+`) VALUES (?, ?, ?, ?, ?)`,
		c.UserID, k.Before, k.BeforeMinutes, k.Morning, k.MorningAt); err != nil {
		return fmt.Errorf("calendar: keep the notifications: %w", err)
	}

	cal.Changed(ctx, module.Change{Module: name, Kind: "notify"})

	return nil
}

// coming is an occurrence a notification may name, with its project's name,
// or "" in the personal area.
type coming struct {
	row
	project string
}

// notify hands Notify, for each user, what came due after the moment kept and
// not after now, and then keeps now. It runs whether a module that delivers is
// on or not, so switching one on sends nothing that came due before. The very
// first run sends nothing.
func (cal calendar) notify(ctx context.Context) error {
	now := cal.Now()

	var kept int64

	err := cal.Store.QueryRowContext(ctx, `SELECT at FROM event_notified`).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return cal.notified(ctx, now)
	}

	if err != nil {
		return fmt.Errorf("calendar: notify: %w", err)
	}

	since := time.UnixMilli(kept)
	today := now.In(cal.Zone).Format(time.DateOnly)

	chosen, err := cal.everyKinds(ctx)
	if err != nil {
		return err
	}

	// A reminder comes after the moment kept and at most the longest wait
	// before its start, so its event starts on a day of this span.
	latest := now.Add(time.Duration(slices.Max(waits)) * time.Minute)

	byUser, err := cal.readComing(ctx, min(since.In(cal.Zone).Format(time.DateOnly), today), latest.In(cal.Zone).Format(time.DateOnly))
	if err != nil {
		return err
	}

	for user, cs := range byUser {
		k, ok := chosen[user]
		if !ok {
			k = fresh
		}

		for _, msg := range cal.messages(k, cs, since, now, today) {
			cal.Notify(ctx, user, msg)
		}
	}

	// The stop cuts Notify short, so the next start sends this span again, and
	// the tag makes a notification sent twice replace the first.
	if err := ctx.Err(); err != nil {
		return err
	}

	return cal.notified(ctx, now)
}

// notified keeps at as the moment notified up to.
func (cal calendar) notified(ctx context.Context, at time.Time) error {
	if _, err := cal.Store.ExecContext(ctx, `REPLACE INTO event_notified (id, at) VALUES (1, ?)`, at.UnixMilli()); err != nil {
		return fmt.Errorf("calendar: keep the moment notified: %w", err)
	}

	return nil
}

// everyKinds gives the kinds of each user who has changed one.
func (cal calendar) everyKinds(ctx context.Context) (map[int64]kinds, error) {
	rows, err := cal.Store.QueryContext(ctx, `SELECT user_id, `+kindColumns+` FROM event_notify`)
	if err != nil {
		return nil, fmt.Errorf("calendar: read the notifications: %w", err)
	}
	defer rows.Close()

	out := map[int64]kinds{}

	for rows.Next() {
		var (
			user int64
			k    kinds
		)

		if err := rows.Scan(append([]any{&user}, k.dest()...)...); err != nil {
			return nil, fmt.Errorf("calendar: read the notifications: %w", err)
		}

		out[user] = k
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("calendar: read the notifications: %w", err)
	}

	return out, nil
}

// readComing gives each user's occurrences with time on a day from from to to,
// the soonest first. It joins the core's areas and the days changed on their
// own, rather than ask for each user, so a run costs one query however many
// users.
func (cal calendar) readComing(ctx context.Context, from, to string) (map[int64][]coming, error) {
	type series struct {
		fields
		id, user int64
		project  string
		xs       map[string]exception
	}

	// As spread reads them, every series and what else has time on the span.
	rows, err := cal.Store.QueryContext(ctx, `SELECT events.id, events.user_id, iif(areas.kind = 'personal', '', areas.name),
		events.title, events.location, events.starts, events.ends, repeats, until, times,
		x.occurrence, x.cancelled, x.title, x.location, x.starts, x.ends
		FROM events JOIN areas ON areas.id = events.area_id LEFT JOIN event_exceptions x ON x.event_id = events.id
		WHERE repeats != '' OR events.starts <= ?2 || 'T23:59' AND (events.ends = ?1 OR events.ends > ?1 || 'T00:00')
		ORDER BY events.id`, from, to)
	if err != nil {
		return nil, fmt.Errorf("calendar: notify: %w", err)
	}
	defer rows.Close()

	var all []*series

	for rows.Next() {
		var (
			s         series
			date      sql.NullString
			cancelled sql.NullBool
			x         exception
		)

		if err := rows.Scan(&s.id, &s.user, &s.project, &s.title, &s.where, &s.starts, &s.ends, &s.repeats, &s.until, &s.times,
			&date, &cancelled, &x.title, &x.where, &x.starts, &x.ends); err != nil {
			return nil, fmt.Errorf("calendar: notify: %w", err)
		}

		if len(all) == 0 || all[len(all)-1].id != s.id {
			s.xs = map[string]exception{}
			all = append(all, &s)
		}

		if date.Valid {
			x.cancelled = cancelled.Bool
			all[len(all)-1].xs[date.String] = x
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("calendar: notify: %w", err)
	}

	out := map[int64][]coming{}

	for _, s := range all {
		for _, r := range s.within(s.id, s.xs, "", from, to) {
			out[s.user] = append(out[s.user], coming{r, s.project})
		}
	}

	for _, cs := range out {
		slices.SortFunc(cs, func(a, b coming) int { return soonest(a.row, b.row) })
	}

	return out, nil
}

// messages are what the kinds k send of a user's occurrences cs, the soonest
// first, that came due after since and not after now, on today's date in the
// zone. A wall-clock time is read in the zone as time.Date reads it, so a time
// the clock skips or repeats is one instant.
func (cal calendar) messages(k kinds, cs []coming, since, now time.Time, today string) []module.Message {
	instant := func(s string) time.Time {
		at, _ := time.ParseInLocation(minute, s, cal.Zone)

		return at
	}
	due := func(at time.Time) bool { return at.After(since) && !at.After(now) }

	var out []module.Message

	if k.Before {
		wait := time.Duration(k.BeforeMinutes) * time.Minute

		for _, c := range cs {
			if !c.AllDay && due(instant(c.Starts).Add(-wait)) && instant(c.Ends).After(now) {
				out = append(out, reminder(c))
			}
		}
	}

	if k.Morning && due(instant(today+"T"+k.MorningAt)) {
		out = append(out, morning(cs, today)...)
	}

	return out
}

// reminder is the message before c starts: its title over its times, where it
// is and its project. A tap opens the event, on that day when it repeats.
func reminder(c coming) module.Message {
	text := strings.Join(slices.DeleteFunc([]string{hours(c.Starts, c.Ends), c.Where, c.project}, func(s string) bool { return s == "" }), " · ")
	id := strconv.FormatInt(c.ID, 10)

	path := "/calendar/" + id
	if c.Repeats != "" {
		path += "?occurrence=" + c.Occurrence
	}

	return module.Message{Title: c.Title, Body: text, URL: path, Tag: "calendar-" + id + "-" + strings.ReplaceAll(c.Occurrence, "-", "")}
}

// hours words the times of an occurrence as the web app does: 17:30 to 20:00
// on one day, which one that ends at 00:00 of the next ends on, else with both
// days, as Thu 31 Dec, 19:00 to Fri 1 Jan, 01:00.
func hours(starts, ends string) string {
	s, _ := time.Parse(minute, starts)
	e, _ := time.Parse(minute, ends)

	layout := "Mon 2 Jan, 15:04"
	if dateOf(starts) == dateOf(ends) || ends == plus(starts, 1)+"T00:00" {
		layout = "15:04"
	}

	return s.Format(layout) + " to " + e.Format(layout)
}

// morning is the message of today's events, or none on a day with nothing:
// those that last all day with today among their days, then those with a time
// that start today, by time, which the order of cs, the soonest first, gives.
func morning(cs []coming, today string) []module.Message {
	var lines []string

	for _, c := range cs {
		switch {
		case c.AllDay && c.Starts <= today && today <= c.Ends:
			lines = append(lines, c.Title)
		case !c.AllDay && dateOf(c.Starts) == today:
			lines = append(lines, c.Starts[len(time.DateOnly)+1:]+" "+c.Title)
		}
	}

	if len(lines) == 0 {
		return nil
	}

	title := "1 event today"
	if len(lines) > 1 {
		title = fmt.Sprintf("%d events today", len(lines))
	}

	return []module.Message{{Title: title, Body: strings.Join(lines, "\n"), URL: "/calendar?view=day&day=" + today, Tag: "calendar-morning"}}
}
