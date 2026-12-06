package calendar

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// maxApart is how many days after from list_events lists at most, where REST
// takes a year, so no answer floods a client's context.
const maxApart = 92

// tools are the module's MCP tools. Their descriptions carry all the guidance
// a client gets, since a gateway such as Portal relays neither annotations
// nor instructions.
func (cal calendar) tools() []module.Tool {
	return []module.Tool{
		module.NewTool("list_events", "List what is in the owner's calendar in a span of days. "+
			"from and to are dates, YYYY-MM-DD, both counted and at most 92 days apart. "+
			"An event that repeats is given once for each day it falls on. "+
			"area keeps the list to the project or area the owner named, by its slug or name as list_areas gives them. "+
			"Times are in the server's time zone, which now names. overlaps names the events an event shares time with. "+
			"To see whether the owner is free, list with no area: a time with no event is free. "+
			"What the owner plans to do, or must have done by a day, is a task and not here: "+
			"list_tasks gives those in the same span, where it is listed.",
			module.Read, cal.listEvents),
		module.NewTool("get_event", "Read one event in full, by its ref (calendar:ID) as list_events and search give it: "+
			"its description, where it is, how it repeats and what links to it. "+
			"For an event that repeats, occurrence is the date of one day of it, as list_events gives it: "+
			"it gives that day as it was changed, if it was, and what that day overlaps. "+
			"Without it an event that repeats is given from its first day, with next, the date of its next day, and no overlaps.",
			module.Read, cal.getEvent),
		module.NewTool("create_event", "Put an event in the owner's calendar when they ask you to: "+
			"an appointment or a commitment at a time, not something to do, which is a task. title is one line. "+
			"starts and ends are YYYY-MM-DD for an event that lasts all day, both days counted, "+
			"or YYYY-MM-DDTHH:MM for one with a time, in the server's time zone; "+
			"with ends left out, an event with a time is an hour long and one without is that one day. "+
			"Turn what the owner said into dates counted from today, and keep what they gave: "+
			"invent no day or time, and ask when it is unclear. "+
			"today is the date you counted from: if the call is refused because it is another day, "+
			"the line gives the right one, so count again from it and call again. "+
			"repeats is daily, weekly, monthly or yearly, and until, a date, or times, a number, ends it. "+
			"area is the project or area the owner named, by its slug or name as list_areas gives them; when they named none, leave it out. "+
			"Read the times back to the owner with the weekdays the answer gives beside them.",
			module.Write, cal.createEvent).Asked(),
		module.NewTool("update_event", "Change an event in the owner's calendar, by its ref (calendar:ID), when the owner asks you to. "+
			"Give only what changes: what is left out stays as it is, the end too, so to move an event give both starts and ends. "+
			"For an event that repeats, occurrence, the date of one day of it as list_events gives it, changes that day alone. "+
			"Without it every day of it changes, and starts and ends are then those of its first day, as get_event gives them: "+
			"ask the owner which they mean, and never move the first day to change a later one. "+
			`repeats "" makes it repeat no more, and until "" or times 0 lets it repeat without end. `+
			"Dates and times are written as in create_event, and today is given whenever one is set. "+
			"No tool deletes an event or cancels a day of one: the owner does that in the web app.",
			module.Write, cal.updateEvent).Asked(),
	}
}

// listIn is what list_events takes.
type listIn struct {
	From string `json:"from"`
	To   string `json:"to"`
	Area string `json:"area,omitempty"`
}

// eventIn is what get_event takes.
type eventIn struct {
	Ref        module.Ref `json:"ref"`
	Occurrence string     `json:"occurrence,omitempty"`
}

// createIn is what create_event takes: the event, and the date the client
// takes for today.
type createIn struct {
	draft
	Today string `json:"today,omitempty"`
}

// updateIn is what update_event takes: the event, the one day of it to change
// alone, the date the client takes for today, and the change. occurrence is a
// pointer, so one given empty is refused, as the route refuses it.
type updateIn struct {
	Ref        module.Ref `json:"ref"`
	Occurrence *string    `json:"occurrence,omitempty"`
	Today      string     `json:"today,omitempty"`
	change
}

// listEvents lists as GET /api/calendar does, but always a span, of at most
// maxApart days after its from.
func (cal calendar) listEvents(ctx context.Context, in listIn) (page, error) {
	s := span{from: in.From, to: in.To, area: in.Area}

	// Its own cap first, so a span over the route's is told the one that holds
	// here; plus reads a date alone.
	if form(s.from) == time.DateOnly && form(s.to) == time.DateOnly && s.to > plus(s.from, maxApart) {
		return page{}, fmt.Errorf("to %s is more than %d days after from %s: list a longer time in parts: %w", s.to, maxApart, s.from,
			store.ErrInvalid)
	}

	switch err := s.check(); {
	case err != nil:
		return page{}, err
	case s.from == "":
		return page{}, fmt.Errorf("from and to are dates, YYYY-MM-DD, at most %d days apart: %w", maxApart, store.ErrInvalid)
	}

	return cal.list(ctx, s)
}

func (cal calendar) getEvent(ctx context.Context, in eventIn) (event, error) {
	id, err := open(in.Ref)
	if err != nil {
		return event{}, err
	}

	return cal.get(ctx, id, in.Occurrence)
}

// createEvent makes the event as POST /api/calendar does.
func (cal calendar) createEvent(ctx context.Context, in createIn) (event, error) {
	if err := cal.dated(in.Today, &in.Starts, &in.Ends, &in.Until); err != nil {
		return event{}, err
	}

	return cal.create(ctx, in.draft)
}

// updateEvent changes the event, or its one day, as PATCH /api/calendar/{id} does.
func (cal calendar) updateEvent(ctx context.Context, in updateIn) (event, error) {
	if err := cal.dated(in.Today, in.Starts, in.Ends, in.Until); err != nil {
		return event{}, err
	}

	id, err := open(in.Ref)
	if err != nil {
		return event{}, err
	}

	var date string

	if in.Occurrence != nil {
		if date = *in.Occurrence; date == "" {
			return event{}, noDay(id)
		}
	}

	return cal.change(ctx, id, date, in.change)
}

// open gives the id of the event ref names, refusing a ref of another module.
func open(ref module.Ref) (int64, error) {
	mod, id, ok := ref.Split()
	if !ok || mod != name {
		return 0, fmt.Errorf("the ref %q is not an event's, which is calendar:ID: %w", ref, store.ErrInvalid)
	}

	return id, nil
}

// dated refuses a call that sets one of dates unless today is the server's
// today, so nothing a client counted from a wrong today is saved.
func (cal calendar) dated(today string, dates ...*string) error {
	if !slices.ContainsFunc(dates, func(d *string) bool { return d != nil && *d != "" }) {
		return nil
	}

	now := cal.today()
	if today == now.Date {
		return nil
	}

	return fmt.Errorf("today is %s, a %s, in the time zone %s, in ISO week %d: give it as today, and count the dates from it: %w",
		now.Date, now.Weekday, now.Timezone, now.Week, store.ErrInvalid)
}
