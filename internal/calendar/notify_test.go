package calendar_test

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mhersson/recallsynapsis/internal/module"
)

// rang is a message bell was asked to deliver, and the user it was for.
type rang struct {
	user int64
	module.Message
}

// at runs the job of notifications at when, "YYYY-MM-DD HH:MM" with or
// without ":SS", in the fixture's zone, as run does.
func (f *fixture) at(t *testing.T, when string) []rang {
	t.Helper()

	at, err := time.ParseInLocation(time.DateTime[:len(when)], when, f.zone)
	require.NoError(t, err)

	return f.run(t, at)
}

// run sets the clock to when, runs the job of notifications once, and gives
// what it handed bell: each user's in the order handed, ada's first.
func (f *fixture) run(t *testing.T, when time.Time) []rang {
	t.Helper()

	f.clock.Store(when.UnixMilli())
	f.rang = nil
	require.NoError(t, f.notify(t.Context()))

	got := f.rang
	slices.SortStableFunc(got, func(a, b rang) int { return cmp.Compare(a.user, b.user) })

	return got
}

// numbers are the whole numbers s holds, in order.
func numbers(s string) []int {
	out := []int{}

	for _, n := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsDigit(r) }) {
		v, err := strconv.Atoi(n)
		if err == nil {
			out = append(out, v)
		}
	}

	return out
}

// reminds checks m reminds user of event, on its day occurrence when that is
// not "", with the numbers of its times first in its text, then where and
// its project, each unless it is "".
func reminds(t *testing.T, m rang, user int64, event object, occurrence string, times []int, where, project string) {
	t.Helper()

	id := fmt.Sprint(event["id"])
	path := "/calendar/" + id

	if occurrence != "" {
		path += "?occurrence=" + occurrence
	}

	assert.Equal(t, user, m.user)
	assert.Equal(t, event["title"], m.Title)
	assert.Equal(t, path, m.URL)
	assert.Regexp(t, `^calendar-`+id+`-[\w-]+$`, m.Tag)
	assert.Regexp(t, `^[\w-]{1,32}$`, m.Tag, "a topic a push service takes")

	pattern := `^(.+?)`

	for _, part := range []string{where, project} {
		if part != "" {
			pattern += `\W+` + regexp.QuoteMeta(part)
		}
	}

	got := regexp.MustCompile(pattern + `$`).FindStringSubmatch(m.Body)
	require.NotNil(t, got, m.Body)
	assert.Equal(t, times, numbers(got[1]), m.Body)

	if project == "" {
		assert.NotContains(t, m.Body, "Personal", "no project in the personal area")
	}
}

// tells checks m is the morning's message for user of the day date, with the
// count in its title and the lines in its text.
func tells(t *testing.T, m rang, user int64, date string, count int, lines ...string) {
	t.Helper()

	assert.Equal(t, user, m.user)
	assert.Equal(t, "calendar-morning", m.Tag)
	assert.Equal(t, "/calendar?view=day&day="+date, m.URL)
	assert.Equal(t, []int{count}, numbers(m.Title), m.Title)
	assert.Equal(t, lines, strings.Split(m.Body, "\n"))
}

func TestAReminderComesOnceBeforeAnEventStarts(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web, hers := f.signIn(t, "ada"), f.signIn(t, "grace")
	ada, grace := f.users["ada"], f.users["grace"]

	dentist := f.add(t, `{"title":"Dentist","area":"garden","where":"Main street 4","starts":"2026-11-24T14:00","ends":"2026-11-24T15:30"}`, web)
	call := f.add(t, `{"title":"Call mum","starts":"2026-11-24T14:00"}`, web)
	f.add(t, `{"title":"Market","starts":"2026-11-24"}`, web)
	choir := f.add(t, `{"title":"Choir","area":"orchard","starts":"2026-11-17T14:00","repeats":"weekly"}`, web)
	f.cancel(t, choir, "2026-11-24", web)
	yoga := f.add(t, `{"title":"Yoga","area":"orchard","starts":"2026-11-23T09:00","repeats":"daily"}`, web)
	f.changeDay(t, yoga, "2026-11-24", `{"starts":"2026-11-24T14:00","ends":"2026-11-24T15:00"}`, web)
	swim := f.add(t, `{"title":"Swim","starts":"2026-11-17T10:00","repeats":"weekly"}`, web)
	f.changeDay(t, swim, "2026-11-24", `{"starts":"2026-11-25T11:00","ends":"2026-11-25T12:00"}`, web)
	vet := f.add(t, `{"title":"Vet","starts":"2026-11-24T14:00"}`, hers)

	f.at(t, "2026-11-24 08:00")
	assert.Empty(t, f.at(t, "2026-11-24 08:45"), "a day changed on its own is not reminded at its series' time")
	assert.Empty(t, f.at(t, "2026-11-24 09:45"), "nor on the date a day moved from")
	assert.Empty(t, f.at(t, "2026-11-24 13:44:30"))

	got := f.at(t, "2026-11-24 13:45")
	require.Len(t, got, 4, "none for an event that lasts all day, nor for a day cancelled")
	reminds(t, got[0], ada, call, "", []int{14, 0, 15, 0}, "", "")
	reminds(t, got[1], ada, yoga, "2026-11-24", []int{14, 0, 15, 0}, "", "Orchard")
	reminds(t, got[2], ada, dentist, "", []int{14, 0, 15, 30}, "Main street 4", "Garden")
	reminds(t, got[3], grace, vet, "", []int{14, 0, 15, 0}, "", "")

	assert.Empty(t, f.at(t, "2026-11-24 13:45:30"), "once")

	f.at(t, "2026-11-25 07:00")

	next := f.at(t, "2026-11-25 08:45")
	require.Len(t, next, 1, "the series at its own time the next day")
	reminds(t, next[0], ada, yoga, "2026-11-25", []int{9, 0, 10, 0}, "", "Orchard")
	assert.NotEqual(t, got[1].Tag, next[0].Tag, "each day has a tag of its own")

	moved := f.at(t, "2026-11-25 10:45")
	require.Len(t, moved, 1, "a day moved is reminded where it now is")
	reminds(t, moved[0], ada, swim, "2026-11-24", []int{11, 0, 12, 0}, "", "")
}

func TestEachWaitRemindsThatLongBefore(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	for i, wait := range []int{0, 5, 10, 15, 30, 60} {
		code, got := f.do(t, http.MethodPatch, "/api/calendar/notify", fmt.Sprintf(`{"before_minutes":%d}`, wait), web)
		require.Equal(t, http.StatusOK, code, got)

		starts := time.Date(2026, 11, 25+i, 12, 0, 0, 0, f.zone)
		event := f.add(t, fmt.Sprintf(`{"title":"Wait %d","starts":"%s"}`, wait, starts.Format("2006-01-02T15:04")), web)
		due := starts.Add(-time.Duration(wait) * time.Minute)

		f.run(t, due.Add(-time.Minute))
		assert.Empty(t, f.run(t, due.Add(-time.Second)), wait)

		ran := f.run(t, due)
		require.Len(t, ran, 1, wait)
		reminds(t, ran[0], f.users["ada"], event, "", []int{12, 0, 13, 0}, "", "")
	}

	for _, body := range []string{
		`{"before_minutes":45}`, `{"before_minutes":1}`, `{"before_minutes":-15}`, `{"before_minutes":120}`, `{"before_minutes":"15"}`,
		`{"before_minutes":15.5}`,
	} {
		code, got := f.do(t, http.MethodPatch, "/api/calendar/notify", body, web)
		refused(t, http.StatusBadRequest, code, got)
	}
}

func TestAnEventAfterMidnightIsRemindedTheEveningBefore(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	ada := f.users["ada"]

	train := f.add(t, `{"title":"Night train","where":"Platform 2","starts":"2026-11-25T00:05","ends":"2026-11-25T06:30"}`, web)
	show := f.add(t, `{"title":"Late show","starts":"2026-11-24T23:00","ends":"2026-11-25T00:00"}`, web)
	party := f.add(t, `{"title":"New Year","area":"garden","starts":"2026-12-31T19:00","ends":"2027-01-01T01:00"}`, web)

	f.at(t, "2026-11-24 22:00")

	got := f.at(t, "2026-11-24 22:45")
	require.Len(t, got, 1)
	reminds(t, got[0], ada, show, "", []int{23, 0, 0, 0}, "", "")

	assert.Empty(t, f.at(t, "2026-11-24 23:49:30"))

	got = f.at(t, "2026-11-24 23:50")
	require.Len(t, got, 1, "the evening before")
	reminds(t, got[0], ada, train, "", []int{0, 5, 6, 30}, "Platform 2", "")

	f.at(t, "2026-12-31 18:00")

	got = f.at(t, "2026-12-31 18:45")
	require.Len(t, got, 1)
	reminds(t, got[0], ada, party, "", []int{31, 19, 0, 1, 1, 0}, "", "Garden")
}

func TestAReminderMissedWhileTheServerWasDownComesWhileTheEventLasts(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	ada := f.users["ada"]

	f.add(t, `{"title":"Open the shutters","starts":"2026-11-24T10:00","ends":"2026-11-24T12:00"}`, web)
	assert.Empty(t, f.at(t, "2026-11-24 10:30"), "the very first run sends nothing, though a reminder came due before it")

	lunch := f.add(t, `{"title":"Lunch","starts":"2026-11-24T12:00","ends":"2026-11-24T12:30"}`, web)
	f.add(t, `{"title":"Ring the carpenter","starts":"2026-11-24T14:00"}`, web)
	assert.Empty(t, f.at(t, "2026-11-24 11:40"))

	got := f.at(t, "2026-11-24 12:10")
	require.Len(t, got, 1, "late, while the event lasts")
	reminds(t, got[0], ada, lunch, "", []int{12, 0, 12, 30}, "", "")

	assert.Empty(t, f.at(t, "2026-11-24 13:30"))
	assert.Empty(t, f.at(t, "2026-11-24 15:10"), "never once the event has ended")

	water := f.add(t, `{"title":"Water the beds","starts":"2026-11-24T16:00"}`, web)

	ctx, cancel := context.WithCancel(t.Context())
	f.cut, f.rang = cancel, nil
	f.clock.Store(time.Date(2026, 11, 24, 15, 45, 0, 0, f.zone).UnixMilli())
	require.ErrorIs(t, f.notify(ctx), context.Canceled)
	require.Len(t, f.rang, 1)
	f.cut = nil

	got = f.at(t, "2026-11-24 15:45:30")
	require.Len(t, got, 1, "a run the stop cut short keeps no moment, so the next sends its span again")
	reminds(t, got[0], ada, water, "", []int{16, 0, 17, 0}, "", "")
}

func TestTheMorningTellsTheDaysEvents(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web, hers := f.signIn(t, "ada"), f.signIn(t, "grace")
	ada := f.users["ada"]

	f.add(t, `{"title":"Dentist","area":"garden","starts":"2026-11-24T14:00"}`, web)
	f.add(t, `{"title":"Hike","area":"garden","starts":"2026-11-23","ends":"2026-11-25"}`, web)
	f.add(t, `{"title":"Breakfast","starts":"2026-11-24T08:30"}`, web)
	f.add(t, `{"title":"Fair","starts":"2026-11-24"}`, web)
	f.add(t, `{"title":"Late","starts":"2026-11-23T22:00","ends":"2026-11-24T02:00"}`, web)
	f.add(t, `{"title":"Tomorrow","starts":"2026-11-25T09:00"}`, web)
	f.add(t, `{"title":"Last week","starts":"2026-11-20"}`, web)
	choir := f.add(t, `{"title":"Choir","starts":"2026-11-17T18:00","repeats":"weekly"}`, web)
	f.cancel(t, choir, "2026-11-24", web)
	yoga := f.add(t, `{"title":"Yoga","starts":"2026-11-23T07:30","repeats":"daily"}`, web)
	f.changeDay(t, yoga, "2026-11-24", `{"starts":"2026-11-24T12:00","ends":"2026-11-24T13:00"}`, web)
	f.add(t, `{"title":"Vet","starts":"2026-11-25T10:00"}`, hers)

	f.at(t, "2026-11-24 06:00")
	assert.Empty(t, f.at(t, "2026-11-24 06:59"))

	got := f.at(t, "2026-11-24 07:00")
	require.Len(t, got, 1, "none for grace, whose day holds nothing")
	tells(t, got[0], ada, "2026-11-24", 5, "Hike", "Fair", "08:30 Breakfast", "12:00 Yoga", "14:00 Dentist")

	assert.Empty(t, f.at(t, "2026-11-24 07:00:30"), "once")

	f.at(t, "2026-11-24 23:00")
	assert.Empty(t, f.at(t, "2026-11-26 06:00"), "nothing of a morning of a day before")

	got = f.at(t, "2026-11-26 07:00")
	require.Len(t, got, 1)
	tells(t, got[0], ada, "2026-11-26", 1, "07:30 Yoga")
}

func TestADayTheClockChangesRemindsEachOnce(t *testing.T) {
	t.Parallel()

	oslo, err := time.LoadLocation("Europe/Oslo")
	require.NoError(t, err)

	for _, day := range []string{"2026-03-29", "2026-10-25"} {
		f := newDatabase(t)
		f.zone = oslo
		f.load(t, object{"enabled": true})
		web := f.signIn(t, "ada")

		code, got := f.do(t, http.MethodPatch, "/api/calendar/notify", `{"morning":false}`, web)
		require.Equal(t, http.StatusOK, code, got)

		wall := func(when string) time.Time {
			at, err := time.ParseInLocation(time.DateTime[:len(when)], when, oslo)
			require.NoError(t, err)

			return at
		}

		d, err := time.Parse(time.DateOnly, day)
		require.NoError(t, err)

		before := d.AddDate(0, 0, -7).Format(time.DateOnly)
		dinner := f.add(t, `{"title":"Dinner","starts":"`+before+`T17:00","repeats":"weekly"}`, web)
		inside := f.add(t, `{"title":"Inside the hour","starts":"`+day+`T02:30","ends":"`+day+`T03:30"}`, web)

		f.run(t, wall(before+" 16:00"))

		// At 16:45 on the wall the Sunday before the change and the Sunday it changes.
		for _, date := range []string{before, day} {
			assert.Empty(t, f.run(t, wall(date+" 16:44:30")), date)

			ran := f.run(t, wall(date+" 16:45"))
			require.Len(t, ran, 1, date)
			assert.Equal(t, dinner["title"], ran[0].Title)

			if date == before {
				// Every ten minutes as time passes over the change, whatever the clock on the wall says.
				sent := map[string]int{}

				for when := wall(day).Add(-time.Hour); when.Before(wall(day).Add(6 * time.Hour)); when = when.Add(10 * time.Minute) {
					for _, m := range f.run(t, when) {
						sent[m.Title]++
					}
				}

				assert.Equal(t, map[string]int{inside["title"].(string): 1}, sent, day)
			}
		}
	}
}

func TestTheKindsAreEachUsersOwnAndTheSessionsAlone(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web, hers := f.signIn(t, "ada"), f.signIn(t, "grace")
	first := object{"before": true, "before_minutes": float64(15), "morning": true, "morning_at": "07:00"}

	code, got := f.do(t, http.MethodGet, "/api/calendar/notify", "", web)
	require.Equal(t, http.StatusOK, code, got)
	assert.Equal(t, first, got, "a user who changed none has the first kinds")

	want := maps.Clone(first)
	want["before_minutes"], want["morning"] = float64(30), false

	code, got = f.do(t, http.MethodPatch, "/api/calendar/notify", `{"before_minutes":30,"morning":false}`, web)
	require.Equal(t, http.StatusOK, code, got)
	assert.Equal(t, want, got, "a change sets only what it gives")

	for _, body := range []string{
		`{"morning_at":"7:00"}`, `{"morning_at":"24:00"}`, `{"morning_at":""}`, `{"morning":true,"morning_at":"07:00:00"}`,
		`{"before":"yes"}`, `{"evening":true}`, `{"before":false} {}`,
	} {
		code, got := f.do(t, http.MethodPatch, "/api/calendar/notify", body, web)
		refused(t, http.StatusBadRequest, code, got)
	}

	for _, auth := range []string{f.laptop, f.phone, f.grace} {
		for _, r := range []struct{ method, body string }{{http.MethodGet, ""}, {http.MethodPatch, `{"before":false}`}} {
			code, got := f.do(t, r.method, "/api/calendar/notify", r.body, auth)
			refused(t, http.StatusForbidden, code, got)
		}
	}

	_, got = f.do(t, http.MethodGet, "/api/calendar/notify", "", web)
	assert.Equal(t, want, got, "a refused change changes nothing")

	_, got = f.do(t, http.MethodGet, "/api/calendar/notify", "", hers)
	assert.Equal(t, first, got, "one user's kinds are not another's")

	dentist := f.add(t, `{"title":"Dentist","starts":"2026-11-24T12:00"}`, web)
	vet := f.add(t, `{"title":"Vet","starts":"2026-11-24T12:00"}`, hers)

	f.at(t, "2026-11-24 06:00")

	ran := f.at(t, "2026-11-24 07:00")
	require.Len(t, ran, 1, "her own morning, and not ada's, switched off")
	tells(t, ran[0], f.users["grace"], "2026-11-24", 1, "12:00 Vet")

	ran = f.at(t, "2026-11-24 11:30")
	require.Len(t, ran, 1, "ada's half an hour before")
	reminds(t, ran[0], f.users["ada"], dentist, "", []int{12, 0, 13, 0}, "", "")

	ran = f.at(t, "2026-11-24 11:45")
	require.Len(t, ran, 1, "grace's at her first wait")
	reminds(t, ran[0], f.users["grace"], vet, "", []int{12, 0, 13, 0}, "", "")

	code, got = f.do(t, http.MethodPatch, "/api/calendar/notify", `{"before":false}`, web)
	require.Equal(t, http.StatusOK, code, got)
	f.add(t, `{"title":"Lunch","starts":"2026-11-24T13:00"}`, web)
	assert.Empty(t, f.at(t, "2026-11-24 12:30"), "no reminder once switched off")
}
