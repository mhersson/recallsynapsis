// Package calendar keeps each user's events: each in one of the user's
// areas, with its title, description and where, and a start and an end that
// are dates, of an event that lasts all day, or wall-clock times read in the
// configured time zone. An event may repeat every day, week, month or year,
// and one day of it may be cancelled or changed on its own. It lists the
// occurrences that fall on a span of days, each with the timed occurrences it
// overlaps, and tells which day it is. An event keeps no history: the last
// change wins. A note or a task may link to an event, which lists what links
// to it and keeps no links of its own. It searches the events through an
// index of their title, description and where. It notifies each user, as they
// chose, before an event with a time starts and in the morning of the day's
// events. It owns the tables events, event_exceptions, events_fts,
// event_notify and event_notified.
package calendar

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// migrations make the module's schema. An event's id is AUTOINCREMENT, so one
// that is deleted never gives its id to another, and a link to it never leads
// to another event. Its start and end are text, both dates or both times, so
// they compare as text. Its zone and uid are kept for an exchange with other
// calendars. The index keeps no copy of the text, which a hit reads from the
// event. A day of a series cancelled or changed on its own is a row of
// event_exceptions, by the date it has in its series, whose NULL fields have
// the series' values. A user has a row of event_notify once they change a
// kind of notification, and event_notified is one row: the moment notified
// up to.
var migrations = []store.Migration{{Version: 1, SQL: `
CREATE TABLE events (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	area_id     INTEGER NOT NULL REFERENCES areas (id) ON DELETE CASCADE,
	uid         TEXT NOT NULL UNIQUE,
	title       TEXT NOT NULL,
	description TEXT NOT NULL,
	location    TEXT NOT NULL,
	starts      TEXT NOT NULL,
	ends        TEXT NOT NULL,
	zone        TEXT NOT NULL,
	created_at  INTEGER NOT NULL,
	changed_at  INTEGER NOT NULL,
	changed_by  TEXT NOT NULL
);

CREATE INDEX events_starts ON events (user_id, starts);
`}, {Version: 2, SQL: `
CREATE VIRTUAL TABLE events_fts USING fts5 (title, description, location, tokenize = 'trigram', content = '', contentless_delete = 1);

INSERT INTO events_fts (rowid, title, description, location) SELECT id, title, description, location FROM events;

CREATE TRIGGER events_fts_delete AFTER DELETE ON events BEGIN
	DELETE FROM events_fts WHERE rowid = old.id;
END;
`}, {Version: 3, SQL: `
ALTER TABLE events ADD COLUMN repeats TEXT NOT NULL DEFAULT '';
ALTER TABLE events ADD COLUMN until TEXT NOT NULL DEFAULT '';
ALTER TABLE events ADD COLUMN times INTEGER NOT NULL DEFAULT 0;
`}, {Version: 4, SQL: `
CREATE TABLE event_exceptions (
	event_id    INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
	occurrence  TEXT NOT NULL,
	cancelled   INTEGER NOT NULL,
	title       TEXT,
	description TEXT,
	location    TEXT,
	starts      TEXT,
	ends        TEXT,
	PRIMARY KEY (event_id, occurrence)
) WITHOUT ROWID;
`}, {Version: 5, SQL: `
CREATE TABLE event_notify (
	user_id        INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
	before         INTEGER NOT NULL,
	before_minutes INTEGER NOT NULL,
	morning        INTEGER NOT NULL,
	morning_at     TEXT NOT NULL
);

CREATE TABLE event_notified (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	at INTEGER NOT NULL
);
`}}

const (
	name = "calendar"

	maxTitle       = 200
	maxDescription = 4000
	maxWhere       = 500
	maxSpan        = 366 // days, both ends counted, so a list spans a leap year

	minute = "2006-01-02T15:04" // the form of an event with a time
)

type calendar struct {
	module.Deps
}

// New builds the calendar module.
func New(d module.Deps) module.Module {
	cal := calendar{d}

	return module.Module{
		Name:       name,
		Migrations: migrations,
		Search:     cal.search,
		Resolve:    cal.resolve,
		Tools:      cal.tools(),
		Routes: []module.Route{
			{Pattern: "GET /api/calendar", Access: module.Read, Serve: cal.serveList},
			{Pattern: "POST /api/calendar", Access: module.Owner, Serve: cal.serveCreate},
			{Pattern: "GET /api/calendar/{id}", Access: module.Read, Serve: cal.serveGet},
			{Pattern: "PATCH /api/calendar/{id}", Access: module.Owner, Serve: cal.serveChange},
			{Pattern: "DELETE /api/calendar/{id}", Access: module.Owner, Serve: cal.serveDelete},
			{Pattern: "GET /api/calendar/notify", Access: module.Owner, Serve: cal.serveKinds},
			{Pattern: "PATCH /api/calendar/notify", Access: module.Owner, Serve: cal.serveChangeKinds},
		},
		Jobs: []module.Job{{Name: "notify", Every: 30 * time.Second, Run: cal.notify}},
	}
}

// clock is which day it is, and the time, in the configured zone.
type clock struct {
	Date     string `json:"date"`
	Weekday  string `json:"weekday"`
	Time     string `json:"time"`
	Timezone string `json:"timezone"`
	Week     int    `json:"week"` // the ISO week of the date, which starts on Monday
}

// row is what an occurrence of a list and an event in full both give: an
// event on one date of its series. starts and ends are dates, YYYY-MM-DD, of
// an event that lasts all day, both counted, else wall-clock times,
// YYYY-MM-DDTHH:MM; each day is the English name of the weekday of the date
// beside it.
type row struct {
	ID         int64      `json:"id"`
	Ref        module.Ref `json:"ref"`
	Title      string     `json:"title"`
	Area       string     `json:"area"` // its slug
	Where      string     `json:"where"`
	AllDay     bool       `json:"all_day"`
	Starts     string     `json:"starts"`
	StartsDay  string     `json:"starts_day"`
	Ends       string     `json:"ends"`
	EndsDay    string     `json:"ends_day"`
	Occurrence string     `json:"occurrence"` // the date it has in its series, which a day moved keeps
	Repeats    string     `json:"repeats"`    // how its event repeats, "" when it does not
	Differs    bool       `json:"differs"`    // whether this day was changed on its own
	Overlaps   []overlap  `json:"overlaps"`

	area int64
}

// overlap is another occurrence whose time meets an occurrence's own.
type overlap struct {
	Ref        module.Ref `json:"ref"`
	Occurrence string     `json:"occurrence"`
	Title      string     `json:"title"`
	Starts     string     `json:"starts"`
	Ends       string     `json:"ends"`
}

// event is an event in full, one day of it or its series read whole, from
// its first day, with its rule, the items that link to it, and which day it
// is. It has one shape whatever was asked.
type event struct {
	row
	Description  string        `json:"description"`
	Until        string        `json:"until"`         // the last date a series may fall on, or ""
	Times        int           `json:"times"`         // how many days a series falls on, the cancelled counted, or 0
	SeriesStarts string        `json:"series_starts"` // of an event that repeats, the series' own, else ""
	SeriesEnds   string        `json:"series_ends"`   // likewise
	Next         string        `json:"next"`          // of an event that repeats, its first day not before today, else ""
	Last         string        `json:"last"`          // of a series that ends, its last day, else ""
	UID          string        `json:"uid"`           // made with the event and never changed
	ChangedBy    string        `json:"changed_by"`
	CreatedAt    time.Time     `json:"created_at"`
	ChangedAt    time.Time     `json:"changed_at"`
	LinkedFrom   []module.Item `json:"linked_from"`
	Now          clock         `json:"now"`
}

// page is what a list gives: the occurrences of its span, none when it asks
// for no span, which day it is, and whether the caller has any event at all.
type page struct {
	Occurrences []row `json:"occurrences,omitzero"`
	Now         clock `json:"now"`
	HasEvents   bool  `json:"has_events"`
}

// span is what a list asks for: the dates from and to, or neither, and an
// area by its slug or its name, or "" for every area.
type span struct {
	from, to, area string
}

// draft is a new event, in the personal area unless it names another, as a
// slug or a name. A field a tool may leave out is omitempty, which its schema
// reads as optional.
type draft struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Where       string `json:"where,omitempty"`
	Area        string `json:"area,omitempty"`
	Starts      string `json:"starts"`
	Ends        string `json:"ends,omitempty"`    // left out, an hour after a time or the day of a date
	Repeats     string `json:"repeats,omitempty"` // daily, weekly, monthly or yearly; left out, it does not repeat
	Until       string `json:"until,omitempty"`   // the last date it may fall on
	Times       int    `json:"times,omitempty"`   // how many days it falls on
}

// change is what a change sets; a nil field stays as it is. A change of one
// day of a series gives no area and no rule.
type change struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Where       *string `json:"where,omitempty"`
	Area        *string `json:"area,omitempty"`
	Starts      *string `json:"starts,omitempty"`
	Ends        *string `json:"ends,omitempty"`
	Repeats     *string `json:"repeats,omitempty"` // "" repeats no more, and ends with it
	Until       *string `json:"until,omitempty"`   // "" repeats without end; either end given clears the other
	Times       *int    `json:"times,omitempty"`   // 0 repeats without end
}

// fields are what an event holds but its identity.
type fields struct {
	title, description, where string
	area                      int64
	starts, ends              string
	zone                      string // the one its times were written in
	repeats, until            string
	times                     int
}

// fieldColumns are an event's fields, in the order targets gives them.
const fieldColumns = `title, description, location, area_id, starts, ends, zone, repeats, until, times`

func (f *fields) targets() []any {
	return []any{&f.title, &f.description, &f.where, &f.area, &f.starts, &f.ends, &f.zone, &f.repeats, &f.until, &f.times}
}

// apply sets on f what ch gives, with area the id of the area it names, and
// zone as the one the times are written in when it gives one.
func (f *fields) apply(ch change, area int64, zone string) {
	set := func(field, to *string) {
		if to != nil {
			*field = strings.TrimSpace(*to)
		}
	}

	set(&f.title, ch.Title)
	set(&f.description, ch.Description)
	set(&f.where, ch.Where)

	if ch.Area != nil {
		f.area = area
	}

	if ch.Starts != nil {
		f.starts = *ch.Starts
	}

	if ch.Ends != nil {
		f.ends = *ch.Ends
	}

	if ch.Starts != nil || ch.Ends != nil {
		f.zone = zone
	}

	if ch.Repeats != nil {
		f.repeats = *ch.Repeats
		if f.repeats == "" {
			f.until, f.times = "", 0
		}
	}

	if ch.Until != nil || ch.Times != nil {
		f.until, f.times = "", 0

		if ch.Until != nil {
			f.until = *ch.Until
		}

		if ch.Times != nil {
			f.times = *ch.Times
		}
	}
}

// check refuses fields no event may hold.
func (f fields) check() error {
	switch {
	case f.title == "" || utf8.RuneCountInString(f.title) > maxTitle || strings.ContainsFunc(f.title, unicode.IsControl):
		return fmt.Errorf("a title is one line of 1 to %d characters: %w", maxTitle, store.ErrInvalid)
	case utf8.RuneCountInString(f.description) > maxDescription || strings.ContainsFunc(f.description, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\t'
	}):
		return fmt.Errorf("a description is at most %d characters, with no control characters but newlines and tabs: %w", maxDescription,
			store.ErrInvalid)
	case utf8.RuneCountInString(f.where) > maxWhere || strings.ContainsFunc(f.where, unicode.IsControl):
		return fmt.Errorf("where is one line of at most %d characters: %w", maxWhere, store.ErrInvalid)
	}

	starts, ends := form(f.starts), form(f.ends)

	switch {
	case starts == "":
		return fmt.Errorf("starts %q is neither a date, YYYY-MM-DD, nor a time, YYYY-MM-DDTHH:MM: %w", f.starts, store.ErrInvalid)
	case ends == "":
		return fmt.Errorf("ends %q is neither a date, YYYY-MM-DD, nor a time, YYYY-MM-DDTHH:MM: %w", f.ends, store.ErrInvalid)
	case starts != ends:
		return fmt.Errorf("starts %s and ends %s are both dates, of an event that lasts all day, or both times: %w", f.starts, f.ends,
			store.ErrInvalid)
	case f.ends < f.starts:
		return fmt.Errorf("ends %s is before starts %s: %w", f.ends, f.starts, store.ErrInvalid)
	case starts == minute && f.ends == f.starts:
		return fmt.Errorf("an event with a time ends after it starts, and ends %s is when it starts: %w", f.ends, store.ErrInvalid)
	}

	return f.checkRule()
}

// form is the layout s is written in, time.DateOnly or minute, written as
// that layout writes it, or "" when it is neither, so 30 February and a time
// of 9:30 are refused.
func form(s string) string {
	for _, layout := range []string{time.DateOnly, minute} {
		if v, err := time.Parse(layout, s); err == nil && v.Format(layout) == s {
			return layout
		}
	}

	return ""
}

// weekday is the English name of the weekday of the date s starts with.
func weekday(s string) string {
	return midnight(s).Weekday().String()
}

// today is which day it is in the configured zone.
func (cal calendar) today() clock {
	at := cal.Now().In(cal.Zone)
	_, week := at.ISOWeek()

	return clock{
		Date: at.Format(time.DateOnly), Weekday: at.Weekday().String(), Time: at.Format("15:04"), Timezone: cal.Zone.String(), Week: week,
	}
}

const (
	// index writes the event ?1 into the search index as it now stands.
	index = `REPLACE INTO events_fts (rowid, title, description, location) SELECT id, title, description, location FROM events WHERE id = ?1`
	// purge rewrites the search index whole. A delete only marks an event's
	// rows in it, whose text a backup would copy until a merge drops them.
	purge = `INSERT INTO events_fts (events_fts) VALUES ('optimize')`
)

// places gives the slug of each area of the user by its id, and the id of
// their personal area.
func (cal calendar) places(ctx context.Context, userID int64) (map[int64]string, int64, error) {
	areas, err := cal.Areas(ctx, userID)
	if err != nil {
		return nil, 0, err
	}

	var (
		slugs    = make(map[int64]string, len(areas))
		personal int64
	)

	for _, a := range areas {
		slugs[a.ID] = a.Slug
		if a.Kind == "personal" {
			personal = a.ID
		}
	}

	return slugs, personal, nil
}

// slug is the slug of the area of the event id in slugs, the user's areas.
// Each event is in an area of its user, so one outside them is another user's.
func slug(slugs map[int64]string, id, area int64) (string, error) {
	s, ok := slugs[area]
	if !ok {
		return "", fmt.Errorf("calendar: event %d is in no area of the caller", id)
	}

	return s, nil
}

// check refuses a span that is not two dates, to not before from and at most
// maxSpan days in all; neither date is no span.
func (s span) check() error {
	if s.from == "" && s.to == "" {
		return nil
	}

	for _, v := range []struct{ key, value string }{{"from", s.from}, {"to", s.to}} {
		if form(v.value) != time.DateOnly {
			return fmt.Errorf("%s %q is not a date, YYYY-MM-DD, and a span gives from and to or neither: %w", v.key, v.value, store.ErrInvalid)
		}
	}

	switch {
	case s.to < s.from:
		return fmt.Errorf("to %s is before from %s: %w", s.to, s.from, store.ErrInvalid)
	case s.to > plus(s.from, maxSpan-1):
		return fmt.Errorf("a span is at most %d days, both ends counted: %w", maxSpan, store.ErrInvalid)
	}

	return nil
}

// list gives each occurrence of the caller's events with a day in s's span,
// the soonest first, each with the caller's occurrences in any area that it
// overlaps, which day it is and whether the caller has any event at all.
func (cal calendar) list(ctx context.Context, s span) (page, error) {
	c, _ := module.CallerFrom(ctx)

	if err := s.check(); err != nil {
		return page{}, err
	}

	var area int64

	if s.area != "" {
		a, err := cal.FindArea(ctx, c.UserID, s.area)
		if err != nil {
			return page{}, err
		}

		area = a.ID
	}

	out := page{Now: cal.today()}

	if err := cal.Store.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE user_id = ?)`, c.UserID).Scan(&out.HasEvents); err != nil {
		return page{}, fmt.Errorf("calendar: list: %w", err)
	}

	if s.from == "" {
		return out, nil
	}

	slugs, _, err := cal.places(ctx, c.UserID)
	if err != nil {
		return page{}, err
	}

	all, err := cal.spread(ctx, slugs, c.UserID, s.from, s.to)
	if err != nil {
		return page{}, err
	}

	// An occurrence that runs past the span may overlap one outside it.
	lo, hi := s.from, s.to
	out.Occurrences = []row{}

	for _, r := range all {
		if area != 0 && r.area != area {
			continue
		}

		out.Occurrences = append(out.Occurrences, r)

		if !r.AllDay {
			lo, hi = min(lo, dateOf(r.Starts)), max(hi, dateOf(r.Ends))
		}
	}

	pool := all

	if lo < s.from || hi > s.to {
		if pool, err = cal.spread(ctx, slugs, c.UserID, lo, hi); err != nil {
			return page{}, err
		}
	}

	for i := range out.Occurrences {
		out.Occurrences[i].Overlaps = overlaps(out.Occurrences[i], pool)
	}

	return out, nil
}

// get gives the caller's event with the id in full: its day date, or its
// series read whole when date is "".
func (cal calendar) get(ctx context.Context, id int64, date string) (event, error) {
	c, _ := module.CallerFrom(ctx)

	slugs, _, err := cal.places(ctx, c.UserID)
	if err != nil {
		return event{}, err
	}

	return cal.read(ctx, slugs, c.UserID, id, date)
}

// read gives the user's event with the id in full: its day date, or, when
// date is "", the event as its series has it, from its first day, with no
// overlaps for a series, since an overlap is of one day. The items that link
// to it are each as the core resolves them for the caller.
func (cal calendar) read(ctx context.Context, slugs map[int64]string, userID, id int64, date string) (event, error) {
	f, xs, err := load(ctx, cal.Store, userID, id)
	if err != nil {
		return event{}, err
	}

	area, err := slug(slugs, id, f.area)
	if err != nil {
		return event{}, err
	}

	var x exception

	whole := date == ""
	if whole {
		date = dateOf(f.starts)
	} else {
		if err := f.named(id, date, xs); err != nil {
			return event{}, err
		}

		x = xs[date]
	}

	out := event{row: f.shown(id, date, x, area), Description: f.on(date, x).description, Until: f.until, Times: f.times, Now: cal.today()}

	if f.repeats != "" {
		out.SeriesStarts, out.SeriesEnds, out.Next = f.starts, f.ends, f.from(out.Now.Date, xs)

		if f.until != "" || f.times != 0 {
			for d := range f.days(out.Next) {
				if !xs[d].cancelled {
					out.Last = d
				}
			}
		}
	}

	if !out.AllDay && (!whole || f.repeats == "") {
		pool, err := cal.spread(ctx, slugs, userID, dateOf(out.Starts), dateOf(out.Ends))
		if err != nil {
			return event{}, err
		}

		out.Overlaps = overlaps(out.row, pool)
	}

	var created, changed int64

	err = cal.Store.QueryRowContext(ctx, `SELECT uid, changed_by, created_at, changed_at FROM events WHERE id = ?`, id).
		Scan(&out.UID, &out.ChangedBy, &created, &changed)
	if errors.Is(err, sql.ErrNoRows) {
		return event{}, fmt.Errorf("event %s: %w", module.NewRef(name, id), store.ErrNotFound)
	}

	if err != nil {
		return event{}, fmt.Errorf("calendar: read: %w", err)
	}

	from, err := cal.LinksTo(ctx, out.Ref)
	if err != nil {
		return event{}, err
	}

	if out.LinkedFrom, err = cal.Items(ctx, from); err != nil {
		return event{}, err
	}

	out.CreatedAt, out.ChangedAt = time.UnixMilli(created).UTC(), time.UnixMilli(changed).UTC()

	return out, nil
}

// resolve gives the caller's event with the id as a link shows it: its title
// and the kind event.
func (cal calendar) resolve(ctx context.Context, id int64) (module.Item, error) {
	c, _ := module.CallerFrom(ctx)

	it := module.Item{Kind: "event"}

	err := cal.Store.QueryRowContext(ctx, `SELECT title FROM events WHERE user_id = ? AND id = ?`, c.UserID, id).Scan(&it.Title)
	if errors.Is(err, sql.ErrNoRows) {
		return module.Item{}, fmt.Errorf("event %s: %w", module.NewRef(name, id), store.ErrNotFound)
	}

	if err != nil {
		return module.Item{}, fmt.Errorf("calendar: resolve: %w", err)
	}

	return it, nil
}

// create makes d an event of the caller's and gives it in full. Every event
// is made here, so an event with a time and no end is an hour long, ending
// on the next day when it starts in the last hour of one, and one that lasts
// all day with no end lasts that one day.
func (cal calendar) create(ctx context.Context, d draft) (event, error) {
	c, _ := module.CallerFrom(ctx)

	slugs, personal, err := cal.places(ctx, c.UserID)
	if err != nil {
		return event{}, err
	}

	f := fields{area: personal}

	if d.Area != "" {
		a, err := cal.FindArea(ctx, c.UserID, d.Area)
		if err != nil {
			return event{}, err
		}

		f.area = a.ID
	}

	f.apply(change{
		Title: &d.Title, Description: &d.Description, Where: &d.Where, Starts: &d.Starts, Ends: &d.Ends, Repeats: &d.Repeats, Until: &d.Until,
		Times: &d.Times,
	}, 0, cal.Zone.String())

	if f.ends == "" {
		f.ends = f.starts

		// A start that is no time is a date, or is refused by check.
		if at, err := time.Parse(minute, f.starts); err == nil {
			f.ends = at.Add(time.Hour).Format(minute)
		}
	}

	if err := f.check(); err != nil {
		return event{}, err
	}

	var id int64

	err = cal.Store.Tx(ctx, func(tx *sql.Tx) error {
		now := cal.Now().UnixMilli()

		err := tx.QueryRowContext(ctx, `INSERT INTO events (user_id, area_id, uid, title, description, location, starts, ends, zone, repeats,
			until, times, created_at, changed_at, changed_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			c.UserID, f.area, rand.Text(), f.title, f.description, f.where, f.starts, f.ends, f.zone, f.repeats, f.until, f.times, now, now,
			c.Source).Scan(&id)
		if err != nil {
			return fmt.Errorf("calendar: create: %w", err)
		}

		if _, err := tx.ExecContext(ctx, index, id); err != nil {
			return fmt.Errorf("calendar: index: %w", err)
		}

		return nil
	})
	if err != nil {
		return event{}, err
	}

	cal.Changed(ctx, module.Change{Module: name, Kind: "event", ID: id, Area: f.area})

	return cal.read(ctx, slugs, c.UserID, id, "")
}

// change sets what ch gives on the caller's event with the id, or on its day
// date alone unless it is "", and gives in full what it changed. A change
// that leaves it as it is writes nothing and tells no page.
func (cal calendar) change(ctx context.Context, id int64, date string, ch change) (event, error) {
	c, _ := module.CallerFrom(ctx)

	switch {
	case ch == (change{}):
		return event{}, fmt.Errorf("a change gives at least one field to change: %w", store.ErrInvalid)
	case date != "" && (ch.Area != nil || ch.Repeats != nil || ch.Until != nil || ch.Times != nil):
		return event{}, fmt.Errorf("one day has its series' area and rule, so its change gives no area, repeats, until or times: %w",
			store.ErrInvalid)
	}

	slugs, _, err := cal.places(ctx, c.UserID)
	if err != nil {
		return event{}, err
	}

	var area int64

	if ch.Area != nil {
		a, err := cal.FindArea(ctx, c.UserID, *ch.Area)
		if err != nil {
			return event{}, err
		}

		area = a.ID
	}

	var (
		f       fields
		changed bool
	)

	err = cal.Store.Tx(ctx, func(tx *sql.Tx) error {
		var (
			xs  map[string]exception
			err error
		)

		if f, xs, err = load(ctx, tx, c.UserID, id); err != nil {
			return err
		}

		if date == "" {
			changed, err = reshape(ctx, tx, id, &f, xs, ch, area, cal.Zone.String())
		} else {
			changed, err = alter(ctx, tx, id, f, xs, date, ch)
		}

		if err != nil || !changed {
			return err
		}

		_, err = tx.ExecContext(ctx, `UPDATE events SET title = ?, description = ?, location = ?, area_id = ?, starts = ?, ends = ?, zone = ?,
			repeats = ?, until = ?, times = ?, changed_at = ?, changed_by = ? WHERE id = ?`,
			f.title, f.description, f.where, f.area, f.starts, f.ends, f.zone, f.repeats, f.until, f.times, cal.Now().UnixMilli(), c.Source, id)
		if err != nil {
			return fmt.Errorf("calendar: change: %w", err)
		}

		if _, err := tx.ExecContext(ctx, index, id); err != nil {
			return fmt.Errorf("calendar: index: %w", err)
		}

		return nil
	})
	if err != nil {
		return event{}, err
	}

	if changed {
		cal.Changed(ctx, module.Change{Module: name, Kind: "event", ID: id, Area: f.area})
	}

	return cal.read(ctx, slugs, c.UserID, id, date)
}

// remove deletes the caller's event with the id for good, with its days and
// its text in the search index, or cancels its day date alone unless it is
// "", dropping any change of that day.
func (cal calendar) remove(ctx context.Context, id int64, date string) error {
	c, _ := module.CallerFrom(ctx)

	var area int64

	err := cal.Store.Tx(ctx, func(tx *sql.Tx) error {
		if date != "" {
			f, xs, err := load(ctx, tx, c.UserID, id)
			if err != nil {
				return err
			}

			if err := f.named(id, date, xs); err != nil {
				return err
			}

			if err := put(ctx, tx, id, date, exception{cancelled: true}); err != nil {
				return err
			}

			area = f.area

			if _, err := tx.ExecContext(ctx, `UPDATE events SET changed_at = ?, changed_by = ? WHERE id = ?`, cal.Now().UnixMilli(), c.Source,
				id); err != nil {
				return fmt.Errorf("calendar: cancel: %w", err)
			}

			return nil
		}

		err := tx.QueryRowContext(ctx, `DELETE FROM events WHERE user_id = ? AND id = ? RETURNING area_id`, c.UserID, id).Scan(&area)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("event %s: %w", module.NewRef(name, id), store.ErrNotFound)
		}

		if err != nil {
			return fmt.Errorf("calendar: delete: %w", err)
		}

		if _, err := tx.ExecContext(ctx, purge); err != nil {
			return fmt.Errorf("calendar: delete: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	cal.Changed(ctx, module.Change{Module: name, Kind: "event", ID: id, Area: area})

	return nil
}
