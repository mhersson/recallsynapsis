package calendar

import (
	"context"
	"fmt"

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

// listEvents lists as GET /api/calendar does, but always a span, of at most
// maxApart days after its from.
func (cal calendar) listEvents(ctx context.Context, in listIn) (page, error) {
	s := span{from: in.From, to: in.To, area: in.Area}

	switch err := s.check(); {
	case err != nil:
		return page{}, err
	case s.from == "":
		return page{}, fmt.Errorf("from and to are dates, YYYY-MM-DD, at most %d days apart: %w", maxApart, store.ErrInvalid)
	case s.to > plus(s.from, maxApart):
		return page{}, fmt.Errorf("to %s is more than %d days after from %s: list a longer time in parts: %w", s.to, maxApart, s.from,
			store.ErrInvalid)
	}

	return cal.list(ctx, s)
}

func (cal calendar) getEvent(ctx context.Context, in eventIn) (event, error) {
	mod, id, ok := in.Ref.Split()
	if !ok || mod != name {
		return event{}, fmt.Errorf("the ref %q is not an event's, which is calendar:ID: %w", in.Ref, store.ErrInvalid)
	}

	return cal.get(ctx, id, in.Occurrence)
}
