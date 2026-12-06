package calendar_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// day is the path of the day of event that has date in its series.
func day(event object, date string) string {
	return path(event) + "?occurrence=" + date
}

// of are the occurrences of event in ada's list that query asks for, in their order.
func (f *fixture) of(t *testing.T, event object, query string) []object {
	t.Helper()

	out := []object{}

	for _, o := range f.occurrences(t, query, f.phone) {
		if o["ref"] == event["ref"] {
			out = append(out, o)
		}
	}

	return out
}

// values are the value of key in each of os.
func values(os []object, key string) []any {
	out := []any{}
	for _, o := range os {
		out = append(out, o[key])
	}

	return out
}

// readDay gives the day date of event in full as it reads with ada's phone.
func (f *fixture) readDay(t *testing.T, event object, date string) object {
	t.Helper()

	code, got := f.do(t, http.MethodGet, day(event, date), "", f.phone)
	require.Equal(t, http.StatusOK, code, got)

	return got
}

// changeDay changes the day date of event with the fields of the JSON object body with auth and returns it.
func (f *fixture) changeDay(t *testing.T, event object, date, body, auth string) object {
	t.Helper()

	code, got := f.do(t, http.MethodPatch, day(event, date), body, auth)
	require.Equal(t, http.StatusOK, code, got)

	return got
}

// cancel cancels the day date of event with auth.
func (f *fixture) cancel(t *testing.T, event object, date, auth string) {
	t.Helper()

	code, got := f.do(t, http.MethodDelete, day(event, date), "", auth)
	require.Equal(t, http.StatusNoContent, code, got)
}

// gone wants the day date of event not found by any route that names a day.
func (f *fixture) gone(t *testing.T, event object, date, auth string) {
	t.Helper()

	for _, r := range []struct{ method, body string }{
		{http.MethodGet, ""}, {http.MethodPatch, `{"title":"Found"}`}, {http.MethodDelete, ""},
	} {
		code, got := f.do(t, r.method, day(event, date), r.body, auth)
		refused(t, http.StatusNotFound, code, got)
	}
}

func TestEachRuleFallsOnItsDays(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	walk := f.add(t, `{"title":"Walk","starts":"2026-11-27T07:00","ends":"2026-11-27T07:30","repeats":"daily"}`, web)
	walks := f.of(t, walk, "from=2026-11-20&to=2026-12-01")
	assert.Equal(t, []any{"2026-11-27", "2026-11-28", "2026-11-29", "2026-11-30", "2026-12-01"}, values(walks, "occurrence"))
	assert.Equal(t, []any{"2026-11-27T07:00", "2026-11-28T07:00", "2026-11-29T07:00", "2026-11-30T07:00", "2026-12-01T07:00"},
		values(walks, "starts"))
	assert.Equal(t, []any{"daily", "daily", "daily", "daily", "daily"}, values(walks, "repeats"))
	assert.Equal(t, []any{false, false, false, false, false}, values(walks, "differs"))

	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","ends":"2026-11-25T20:00","repeats":"weekly"}`, web)
	choirs := f.of(t, choir, "from=2026-11-01&to=2026-12-31")
	assert.Equal(t, []any{"2026-11-25", "2026-12-02", "2026-12-09", "2026-12-16", "2026-12-23", "2026-12-30"}, values(choirs, "occurrence"))
	assert.Equal(t, slices.Repeat([]any{"Wednesday"}, 6), values(choirs, "starts_day"), "on the weekday it starts")
	assert.Equal(t, "2026-12-30T20:00", choirs[5]["ends"])

	rent := f.add(t, `{"title":"Rent","starts":"2026-01-15","repeats":"monthly"}`, web)

	var months []any
	for m := range 12 {
		months = append(months, fmt.Sprintf("2026-%02d-15", m+1))
	}

	assert.Equal(t, months, values(f.of(t, rent, "from=2026-01-01&to=2026-12-31"), "occurrence"), "on the day of the month it starts")
	assert.Equal(t, []any{"2026-01-15"}, values(f.of(t, rent, "from=2025-12-01&to=2026-01-31"), "occurrence"), "and none before it")

	birthday := f.add(t, `{"title":"Birthday","starts":"2020-06-02","repeats":"yearly"}`, web)
	assert.Equal(t, []any{"2026-06-02"}, values(f.of(t, birthday, "from=2026-01-01&to=2026-12-31"), "occurrence"),
		"on the day and month it starts")
}

func TestAMonthlyFromThe31stAndAYearlyFrom29FebruaryFallOnlyOnTheirDate(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	accounts := f.add(t, `{"title":"Accounts","starts":"2026-01-31","repeats":"monthly"}`, web)
	assert.Equal(t, []any{"2026-01-31", "2026-03-31", "2026-05-31", "2026-07-31", "2026-08-31", "2026-10-31", "2026-12-31"},
		values(f.of(t, accounts, "from=2026-01-01&to=2026-12-31"), "occurrence"))

	leap := f.add(t, `{"title":"Leap day","starts":"2024-02-29","repeats":"yearly"}`, web)

	for _, year := range []string{"2025", "2026", "2027"} {
		assert.Empty(t, f.of(t, leap, "from="+year+"-01-01&to="+year+"-12-31"), year)
	}

	assert.Equal(t, []any{"2028-02-29"}, values(f.of(t, leap, "from=2028-01-01&to=2028-12-31"), "occurrence"))
	assert.Equal(t, "2028-02-29", f.read(t, leap, f.phone)["next"])
}

func TestASeriesEndsOnADateOrAfterANumberOfTimes(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	course := f.add(t, `{"title":"Course","starts":"2026-11-25T10:00","repeats":"daily","until":"2026-11-28"}`, web)
	assert.Equal(t, []any{"2026-11-25", "2026-11-26", "2026-11-27", "2026-11-28"},
		values(f.of(t, course, "from=2026-11-20&to=2026-12-31"), "occurrence"), "the date it ends on is counted")
	assert.Equal(t, []any{"2026-11-28", float64(0), "2026-11-28"}, []any{course["until"], course["times"], course["last"]})

	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","repeats":"weekly","until":"2026-12-15"}`, web)
	assert.Equal(t, []any{"2026-11-25", "2026-12-02", "2026-12-09"}, values(f.of(t, choir, "from=2026-11-20&to=2026-12-31"), "occurrence"))
	assert.Equal(t, "2026-12-09", choir["last"])

	accounts := f.add(t, `{"title":"Accounts","starts":"2026-01-31","repeats":"monthly","times":4}`, web)
	assert.Equal(t, []any{"2026-01-31", "2026-03-31", "2026-05-31", "2026-07-31"},
		values(f.of(t, accounts, "from=2026-01-01&to=2026-12-31"), "occurrence"), "a date that does not exist is not counted")
	assert.Equal(t, []any{"", float64(4), "2026-07-31", ""}, []any{accounts["until"], accounts["times"], accounts["last"], accounts["next"]})

	rent := f.add(t, `{"title":"Rent","starts":"2026-01-31","repeats":"monthly","times":2}`, web)
	assert.Equal(t, []any{"2026-01-31", "2026-03-31"}, values(f.of(t, rent, "from=2026-01-01&to=2026-12-31"), "occurrence"),
		"with no 31 February, 31 March is the second")
	assert.Equal(t, "2026-03-31", rent["last"])

	leap := f.add(t, `{"title":"Leap day","starts":"2024-02-29","repeats":"yearly","times":2}`, web)
	assert.Equal(t, []any{"2028-02-29", "2028-02-29"}, []any{leap["last"], leap["next"]}, "the second is in the next leap year")
	assert.Equal(t, []any{"2028-02-29"}, values(f.of(t, leap, "from=2028-01-01&to=2028-12-31"), "occurrence"))
	assert.Empty(t, f.of(t, leap, "from=2032-01-01&to=2032-12-31"), "and there is no third")

	drill := f.add(t, `{"title":"Drill","starts":"2026-11-04T09:00","repeats":"weekly","times":3}`, web)
	assert.Equal(t, []any{"2026-11-18"}, values(f.of(t, drill, "from=2026-11-12&to=2026-12-31"), "occurrence"),
		"a span after its first days counts them all the same")
	assert.Equal(t, "2026-11-18", drill["last"])

	for _, body := range []string{
		`{"title":"Once","starts":"2026-11-25","repeats":"daily","until":"2026-11-25"}`,
		`{"title":"Once","starts":"2026-11-25","repeats":"weekly","times":1}`,
	} {
		once := f.add(t, body, web)
		assert.Equal(t, []any{"2026-11-25"}, values(f.of(t, once, "from=2026-11-01&to=2026-12-31"), "occurrence"), "a series holds its first day")
	}

	before := f.count(t, "events")

	for _, body := range []string{
		`{"title":"Course","starts":"2026-11-25","repeats":"daily","until":"2026-12-01","times":3}`,
		`{"title":"Course","starts":"2026-11-25","repeats":"daily","until":"2026-11-24"}`,
		`{"title":"Course","starts":"2026-11-25T10:00","repeats":"daily","until":"2026-11-24"}`,
		`{"title":"Course","starts":"2026-11-25","repeats":"daily","times":-1}`,
		`{"title":"Course","starts":"2026-11-25","until":"2026-12-01"}`,
		`{"title":"Course","starts":"2026-11-25","times":3}`,
		`{"title":"Course","starts":"2026-11-25","repeats":"fortnightly"}`,
		`{"title":"Course","starts":"2026-11-25","repeats":"Weekly"}`,
		`{"title":"Course","starts":"2026-11-25","repeats":"daily","until":"2026-12-01T10:00"}`,
		`{"title":"Course","starts":"2026-11-25","repeats":"daily","until":"1 December"}`,
		`{"title":"Course","starts":"2026-11-25","repeats":"daily","times":"3"}`,
		`{"title":"Course","starts":"2026-11-25","repeats":"weekly","interval":2}`,
	} {
		code, got := f.do(t, http.MethodPost, "/api/calendar", body, web)
		refused(t, http.StatusBadRequest, code, got)
	}

	assert.Equal(t, before, f.count(t, "events"), "nothing is saved")
}

func TestAnOccurrenceKeepsTheSeriesWallClockTimes(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	oslo, err := time.LoadLocation("Europe/Oslo")
	require.NoError(t, err)

	f.zone = oslo
	f.load(t, object{"enabled": true})

	web := f.signIn(t, "ada")

	// The clocks in Oslo go forward on Sunday 29 March 2026 and back on Sunday 25 October.
	choir := f.add(t, `{"title":"Choir","starts":"2026-03-16T17:00","ends":"2026-03-16T18:30","repeats":"weekly"}`, web)

	for _, query := range []string{"from=2026-03-23&to=2026-04-05", "from=2026-10-19&to=2026-11-01"} {
		choirs := f.of(t, choir, query)
		require.Len(t, choirs, 2, query)

		for _, o := range choirs {
			assert.Equal(t, []any{o["occurrence"].(string) + "T17:00", o["occurrence"].(string) + "T18:30"}, []any{o["starts"], o["ends"]},
				"at 17:00 on each side of a change of the clocks")
		}
	}

	night := f.add(t, `{"title":"Night shift","starts":"2026-03-27T22:00","ends":"2026-03-28T01:00","repeats":"daily"}`, web)

	for _, tt := range []struct {
		query string
		want  []any
	}{
		{"from=2026-03-28&to=2026-03-29", []any{"2026-03-27", "2026-03-28T01:00", "2026-03-28", "2026-03-29T01:00", "2026-03-29", "2026-03-30T01:00"}},
		{"from=2026-10-25&to=2026-10-25", []any{"2026-10-24", "2026-10-25T01:00", "2026-10-25", "2026-10-26T01:00"}},
	} {
		var got []any

		for _, o := range f.of(t, night, tt.query) {
			assert.Equal(t, o["occurrence"].(string)+"T22:00", o["starts"])
			got = append(got, o["occurrence"], o["ends"])
		}

		assert.Equal(t, tt.want, got, "each ends at 01:00 the next day: %s", tt.query)
	}
}

func TestAnOccurrenceThatBeganBeforeTheSpanIsInIt(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	cabin := f.add(t, `{"title":"Cabin","starts":"2026-11-20T18:00","ends":"2026-11-22T18:00","repeats":"weekly"}`, web)
	weekend := f.of(t, cabin, "from=2026-11-28&to=2026-11-29")
	require.Len(t, weekend, 1)
	assert.Equal(t, []any{"2026-11-27", "2026-11-27T18:00", "Friday", "2026-11-29T18:00", "Sunday"},
		[]any{weekend[0]["occurrence"], weekend[0]["starts"], weekend[0]["starts_day"], weekend[0]["ends"], weekend[0]["ends_day"]})
	assert.Empty(t, f.of(t, cabin, "from=2026-11-30&to=2026-12-03"))
	assert.Equal(t, []any{"2026-12-04"}, values(f.of(t, cabin, "from=2026-11-30&to=2026-12-04"), "occurrence"))

	fair := f.add(t, `{"title":"Fair","starts":"2026-11-20","ends":"2026-11-21","repeats":"weekly"}`, web)
	assert.Equal(t, []any{"2026-11-27"}, values(f.of(t, fair, "from=2026-11-28&to=2026-11-28"), "occurrence"))

	vitamins := f.add(t, `{"title":"Vitamins","starts":"2019-01-01T08:00","ends":"2019-01-01T08:05","repeats":"daily"}`, web)
	assert.Equal(t, []any{"2026-11-23T08:00", "2026-11-24T08:00"}, values(f.of(t, vitamins, "from=2026-11-23&to=2026-11-24"), "starts"))

	counted := f.add(t, `{"title":"Counted","starts":"2019-01-01","repeats":"daily","times":2000}`, web)
	last := time.Date(2019, 1, 1+1999, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	assert.Equal(t, []any{last, ""}, []any{counted["last"], counted["next"]})
	assert.Equal(t, []any{last}, values(f.of(t, counted, "from="+last+"&to=2024-12-31"), "occurrence"))

	birthday := f.add(t, `{"title":"Birthday","starts":"1990-06-02","repeats":"yearly"}`, web)
	assert.Equal(t, []any{"2026-06-02"}, values(f.of(t, birthday, "from=2026-01-01&to=2026-12-31"), "occurrence"))
}

func TestOneDayIsCancelled(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","ends":"2026-11-25T20:00","repeats":"weekly"}`, web)
	f.cancel(t, choir, "2026-12-02", web)

	assert.Equal(t, []any{"2026-11-25", "2026-12-09", "2026-12-16"}, values(f.of(t, choir, "from=2026-11-25&to=2026-12-16"), "occurrence"))
	f.gone(t, choir, "2026-12-02", web)

	next := f.readDay(t, choir, "2026-12-09")
	assert.Equal(t, []any{"2026-12-09", "2026-12-09T18:00", "Choir", false},
		[]any{next["occurrence"], next["starts"], next["title"], next["differs"]}, "and the others are as they were")

	whole := f.read(t, choir, f.phone)
	assert.NotEqual(t, choir["changed_at"], whole["changed_at"])

	delete(whole, "changed_at")
	delete(choir, "changed_at")
	assert.Equal(t, choir, whole)
}

func TestOneDayIsChanged(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	choir := f.add(t, `{"title":"Choir","description":"Bring the scores.","where":"Hall","starts":"2026-11-25T18:00","ends":"2026-11-25T20:00",
		"repeats":"weekly"}`, web)

	concert := f.changeDay(t, choir, "2026-12-02", `{"title":"Choir, the concert","description":"Wear black."}`, web)
	assert.Equal(t, []any{"Choir, the concert", "2026-12-02", true, "2026-12-02T18:00", "2026-12-02T20:00", "Hall", "Wear black."},
		[]any{
			concert["title"], concert["occurrence"], concert["differs"], concert["starts"], concert["ends"], concert["where"],
			concert["description"],
		})
	assert.Equal(t, []any{"weekly", "2026-11-25T18:00", "2026-11-25T20:00"}, []any{concert["repeats"], concert["series_starts"], concert["series_ends"]})
	assert.Equal(t, concert, f.readDay(t, choir, "2026-12-02"))

	choirs := f.of(t, choir, "from=2026-11-25&to=2026-12-16")
	assert.Equal(t, []any{"Choir", "Choir, the concert", "Choir", "Choir"}, values(choirs, "title"))
	assert.Equal(t, []any{false, true, false, false}, values(choirs, "differs"), "only that day differs")

	moved := f.changeDay(t, choir, "2026-12-09", `{"starts":"2026-12-10T19:00","ends":"2026-12-10T21:00"}`, web)
	assert.Equal(t, []any{"2026-12-09", "2026-12-10T19:00", "Thursday", "2026-12-10T21:00", "Choir", true},
		[]any{moved["occurrence"], moved["starts"], moved["starts_day"], moved["ends"], moved["title"], moved["differs"]},
		"a day moved keeps the date it has in its series, and the series' title when it changed its times alone")
	assert.Equal(t, moved, f.readDay(t, choir, "2026-12-09"))
	assert.Empty(t, f.of(t, choir, "from=2026-12-09&to=2026-12-09"))
	assert.Equal(t, []any{"2026-12-09"}, values(f.of(t, choir, "from=2026-12-10&to=2026-12-10"), "occurrence"), "it is listed where it now is")

	f.change(t, choir, `{"where":"Church"}`, web)
	assert.Equal(t, []any{"Church", "Choir", "2026-12-10T19:00"},
		[]any{f.readDay(t, choir, "2026-12-09")["where"], f.readDay(t, choir, "2026-12-09")["title"], f.readDay(t, choir, "2026-12-09")["starts"]},
		"it has the series' value of what it left alone")

	back := f.changeDay(t, choir, "2026-12-02", `{"title":"Choir","description":"Bring the scores."}`, web)
	assert.Equal(t, false, back["differs"], "a day changed back to the series is as the series has it")
	assert.Equal(t, 1, f.count(t, "event_exceptions"))

	again := f.changeDay(t, choir, "2026-12-09", `{"starts":"2026-12-10T19:00"}`, web)
	assert.Equal(t, f.read(t, choir, f.phone)["changed_at"], again["changed_at"])
	assert.Equal(t, back["changed_at"], again["changed_at"], "a change that changes nothing writes nothing")
}

func TestAChangeOfTheSeriesReachesEveryDay(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	choir := f.add(t, `{"title":"Choir","where":"Hall","starts":"2026-11-25T18:00","ends":"2026-11-25T20:00","repeats":"weekly"}`, web)
	f.changeDay(t, choir, "2026-12-02", `{"title":"Concert","starts":"2026-12-02T19:00","ends":"2026-12-02T21:00"}`, web)
	f.changeDay(t, choir, "2026-12-09", `{"where":"Church","description":"Bring candles."}`, web)
	f.cancel(t, choir, "2026-12-16", web)

	f.change(t, choir, `{"title":"Singing"}`, web)

	concert := f.readDay(t, choir, "2026-12-02")
	assert.Equal(t, []any{"Singing", "2026-12-02T19:00", "2026-12-02T21:00", true},
		[]any{concert["title"], concert["starts"], concert["ends"], concert["differs"]}, "a day loses its own title and keeps its own times")
	church := f.readDay(t, choir, "2026-12-09")
	assert.Equal(t, []any{"Singing", "Church", "Bring candles."}, []any{church["title"], church["where"], church["description"]})
	f.gone(t, choir, "2026-12-16", web)
	assert.Equal(t, []any{"Singing", "Singing", "Singing", "Singing"}, values(f.of(t, choir, "from=2026-11-25&to=2026-12-23"), "title"))

	f.change(t, choir, `{"description":"Learn the carols."}`, web)

	church = f.readDay(t, choir, "2026-12-09")
	assert.Equal(t, []any{"Church", "Learn the carols."}, []any{church["where"], church["description"]},
		"a day loses its own description to the series' and keeps its own where")

	f.change(t, choir, `{"ends":"2026-11-25T20:30"}`, web)

	concert = f.readDay(t, choir, "2026-12-02")
	assert.Equal(t, []any{"2026-12-02T18:00", "2026-12-02T20:30", false}, []any{concert["starts"], concert["ends"], concert["differs"]},
		"a change of either time takes both of a day's own")

	church = f.readDay(t, choir, "2026-12-09")
	assert.Equal(t, []any{"Church", "2026-12-09T18:00", "2026-12-09T20:30", true},
		[]any{church["where"], church["starts"], church["ends"], church["differs"]})
	f.gone(t, choir, "2026-12-16", web)
	assert.Equal(t, 2, f.count(t, "event_exceptions"), "a day left with nothing of its own keeps no row")

	f.changeDay(t, choir, "2026-12-23", `{"starts":"2026-12-23T17:00"}`, web)
	before := f.read(t, choir, f.phone)
	f.change(t, choir, `{"starts":"2026-11-25T18:00","where":"Church"}`, web)

	for _, date := range []string{"2026-12-09", "2026-12-23"} {
		o := f.readDay(t, choir, date)
		assert.Equal(t, []any{date + "T18:00", "Church", false}, []any{o["starts"], o["where"], o["differs"]},
			"a field the change gives is taken from every day, whatever its value: %s", date)
	}

	assert.NotEqual(t, before["changed_at"], f.read(t, choir, f.phone)["changed_at"])
	f.gone(t, choir, "2026-12-16", web)
	assert.Equal(t, 1, f.count(t, "event_exceptions"))
}

func TestADayChangedOrCancelledMarksItsEventChanged(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")
	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","repeats":"weekly"}`, web)

	for _, write := range []func(){
		func() { f.changeDay(t, choir, "2026-12-02", `{"title":"Concert"}`, web) },
		func() { f.cancel(t, choir, "2026-12-09", web) },
	} {
		_, err := f.store.ExecContext(t.Context(), `UPDATE events SET changed_by = 'mcp'`)
		require.NoError(t, err)

		before := f.read(t, choir, f.phone)
		require.Equal(t, "mcp", before["changed_by"])

		write()

		after := f.read(t, choir, f.phone)
		assert.Equal(t, "web", after["changed_by"])
		assert.NotEqual(t, before["changed_at"], after["changed_at"])
	}
}

func TestAnEventInFullHasOneShape(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	dentist := f.add(t, `{"title":"Dentist","starts":"2026-11-30T09:00"}`, web)
	standup := f.add(t, `{"title":"Standup","starts":"2026-11-23T09:00","ends":"2026-11-23T09:15","repeats":"weekly"}`, web)
	call := f.add(t, `{"title":"Call","starts":"2026-11-23T09:05"}`, web)
	require.Equal(t, []any{call["ref"]}, values(objects(f.readDay(t, standup, "2026-11-23")["overlaps"]), "ref"), "the call meets its first day")

	whole := f.read(t, standup, f.phone)
	assert.Equal(t, []any{"2026-11-23", "2026-11-23T09:00", "Monday", "2026-11-23T09:15", "Monday", false},
		[]any{whole["occurrence"], whole["starts"], whole["starts_day"], whole["ends"], whole["ends_day"], whole["differs"]},
		"a series read whole is as it has it, from its first day")
	assert.Equal(t, []any{"weekly", "2026-11-23T09:00", "2026-11-23T09:15", "2026-11-30", "", []any{}},
		[]any{whole["repeats"], whole["series_starts"], whole["series_ends"], whole["next"], whole["last"], whole["overlaps"]},
		"with no overlaps, though the call meets its first day and the dentist its day of 30 November")

	keys := func(o object) []string {
		return slices.Sorted(func(yield func(string) bool) {
			for k := range o {
				if !yield(k) {
					return
				}
			}
		})
	}

	shape := keys(dentist)
	for _, o := range []object{
		f.read(t, dentist, f.phone), standup, whole, f.readDay(t, standup, "2026-11-30"),
		f.changeDay(t, standup, "2026-12-07", `{"title":"Retro"}`, web), f.change(t, standup, `{"where":"Room 1"}`, web),
	} {
		assert.Equal(t, shape, keys(o))
	}

	assert.Contains(t, shape, "starts_day")
	assert.Contains(t, shape, "ends_day")

	f.cancel(t, standup, "2026-11-30", web)
	assert.Equal(t, "2026-12-07", f.read(t, standup, f.phone)["next"], "a cancelled day is passed over")

	at := func(date string, hour int) {
		d, err := time.Parse(time.DateOnly, date)
		require.NoError(t, err)
		f.clock.Store(d.Add(time.Duration(hour) * time.Hour).UnixMilli())
	}

	at("2026-12-07", 20)
	assert.Equal(t, "2026-12-07", f.read(t, standup, f.phone)["next"], "today is not passed, though its time is")

	at("2026-12-08", 6)
	assert.Equal(t, "2026-12-14", f.read(t, standup, f.phone)["next"])

	ends := f.change(t, standup, `{"until":"2026-12-14"}`, web)
	assert.Equal(t, []any{"2026-12-14", "2026-12-14"}, []any{ends["next"], ends["last"]})

	at("2026-12-15", 6)

	ended := f.read(t, standup, f.phone)
	assert.Equal(t, []any{"", "2026-12-14"}, []any{ended["next"], ended["last"]}, "none is left")

	f.cancel(t, standup, "2026-12-14", web)
	assert.Equal(t, "2026-12-07", f.read(t, standup, f.phone)["last"])
}

func TestTheEndOfASeriesChanges(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	course := f.add(t, `{"title":"Course","starts":"2026-11-25T10:00","repeats":"daily","times":5}`, web)
	rule := func(e object) []any { return []any{e["repeats"], e["until"], e["times"], e["last"]} }

	for _, tt := range []struct {
		body string
		want []any
	}{
		{`{"until":"2026-12-31"}`, []any{"daily", "2026-12-31", float64(0), "2026-12-31"}},
		{`{"times":3}`, []any{"daily", "", float64(3), "2026-11-27"}},
		{`{"until":"2026-12-20","times":0}`, []any{"daily", "2026-12-20", float64(0), "2026-12-20"}},
		{`{"times":4,"until":""}`, []any{"daily", "", float64(4), "2026-11-28"}},
		{`{"until":""}`, []any{"daily", "", float64(0), ""}},
		{`{"times":2}`, []any{"daily", "", float64(2), "2026-11-26"}},
		{`{"times":0}`, []any{"daily", "", float64(0), ""}},
		{`{"until":"2026-12-20"}`, []any{"daily", "2026-12-20", float64(0), "2026-12-20"}},
		{`{"repeats":""}`, []any{"", "", float64(0), ""}},
		{`{"repeats":"weekly","times":3}`, []any{"weekly", "", float64(3), "2026-12-09"}},
	} {
		assert.Equal(t, tt.want, rule(f.change(t, course, tt.body, web)), tt.body)
	}

	want := f.read(t, course, f.phone)

	for _, body := range []string{
		`{"until":"2026-12-20","times":3}`,
		`{"repeats":"","until":"2026-12-20"}`,
		`{"repeats":"","times":2}`,
		`{"times":-1}`,
		`{"until":"2026-11-24"}`,
		`{"repeats":"hourly"}`,
		`{"until":"2026-12-01","starts":"2026-12-02T10:00","ends":"2026-12-02T11:00"}`,
	} {
		code, got := f.do(t, http.MethodPatch, path(course), body, web)
		refused(t, http.StatusBadRequest, code, got)
	}

	assert.Equal(t, want, f.read(t, course, f.phone), "nothing is saved")

	once := f.change(t, course, `{"repeats":""}`, web)
	for _, body := range []string{`{"until":"2026-12-20"}`, `{"times":3}`} {
		code, got := f.do(t, http.MethodPatch, path(once), body, web)
		refused(t, http.StatusBadRequest, code, got)
	}
}

func TestADayIsChangedAloneOrNotAtAll(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","ends":"2026-11-25T20:00","repeats":"weekly"}`, web)
	dentist := f.add(t, `{"title":"Dentist","starts":"2026-11-26T09:30"}`, web)

	for _, body := range []string{
		`{"area":"garden"}`,
		`{"title":"Concert","area":"garden"}`,
		`{"repeats":"daily"}`,
		`{"repeats":""}`,
		`{"until":"2026-12-31"}`,
		`{"until":""}`,
		`{"times":3}`,
		`{"times":0}`,
		`{}`,
		`{"title":""}`,
		`{"starts":"2026-12-02T21:00"}`,
		`{"starts":"2026-12-02"}`,
		`{"colour":"red"}`,
	} {
		code, got := f.do(t, http.MethodPatch, day(choir, "2026-12-02"), body, web)
		refused(t, http.StatusBadRequest, code, got)
	}

	for _, date := range []string{"", "2026-12-03", "2026-11-18", "2026-02-30", "x", "2026-12-02T18:00"} {
		f.gone(t, choir, date, web)
	}

	for _, r := range []struct{ method, body string }{
		{http.MethodGet, ""}, {http.MethodPatch, `{"title":"Found"}`}, {http.MethodDelete, ""},
	} {
		code, got := f.do(t, r.method, day(dentist, "2026-11-26"), r.body, web)
		refused(t, http.StatusBadRequest, code, got)
	}

	f.gone(t, dentist, "", web)

	assert.Zero(t, f.count(t, "event_exceptions"), "nothing is saved")
	assert.Equal(t, choir, f.read(t, choir, f.phone))
	assert.Equal(t, dentist, f.read(t, dentist, f.phone))
}

func TestAChangeOfTheSeriesDropsTheDaysThatLeaveIt(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	standup := f.add(t, `{"title":"Standup","starts":"2026-11-23T09:00","ends":"2026-11-23T09:15","repeats":"weekly"}`, web)
	f.cancel(t, standup, "2026-11-30", web)
	f.changeDay(t, standup, "2026-12-07", `{"title":"Retro"}`, web)

	f.change(t, standup, `{"repeats":"daily"}`, web)
	assert.Equal(t, 2, f.count(t, "event_exceptions"), "each date is still of the series")
	assert.Equal(t, []any{"2026-11-29", "2026-12-01"}, values(f.of(t, standup, "from=2026-11-29&to=2026-12-01"), "occurrence"))
	assert.Equal(t, "Retro", f.readDay(t, standup, "2026-12-07")["title"])

	code, got := f.do(t, http.MethodPatch, path(standup), `{"until":"2026-11-20"}`, web)
	refused(t, http.StatusBadRequest, code, got)
	assert.Equal(t, 2, f.count(t, "event_exceptions"), "a change refused leaves every day as it was")
	f.gone(t, standup, "2026-11-30", web)
	assert.Equal(t, "Retro", f.readDay(t, standup, "2026-12-07")["title"])

	f.change(t, standup, `{"until":"2026-12-01"}`, web)
	assert.Equal(t, 1, f.count(t, "event_exceptions"), "a date the series ends before goes")
	f.gone(t, standup, "2026-11-30", web)

	f.change(t, standup, `{"repeats":"weekly","until":""}`, web)
	f.gone(t, standup, "2026-11-30", web)

	retro := f.readDay(t, standup, "2026-12-07")
	assert.Equal(t, []any{"Standup", false}, []any{retro["title"], retro["differs"]}, "a day that went is back as the series has it")

	f.change(t, standup, `{"starts":"2026-11-24T09:00","ends":"2026-11-24T09:15"}`, web)
	assert.Zero(t, f.count(t, "event_exceptions"), "a day that falls on no Tuesday goes, cancelled or not")
	assert.Equal(t, []any{"2026-12-01"}, values(f.of(t, standup, "from=2026-11-30&to=2026-12-06"), "occurrence"))

	f.changeDay(t, standup, "2026-12-08", `{"title":"Retro"}`, web)
	f.cancel(t, standup, "2026-12-15", web)
	f.change(t, standup, `{"repeats":""}`, web)
	assert.Zero(t, f.count(t, "event_exceptions"), "an event that repeats no more keeps none")
}

func TestDeletingASeriesTakesItsDays(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	// Each trigram looked for starts with a letter no other term of the index
	// does, so FTS5's prefix compression leaves it whole in a block.
	choir := f.add(t, `{"title":"Choir qxjqxj","description":"Bring the scores.","starts":"2026-11-25T18:00","repeats":"weekly"}`, web)
	f.changeDay(t, choir, "2026-12-02", `{"title":"Concert zvkzvk","description":"ymfymf"}`, web)
	f.cancel(t, choir, "2026-12-09", web)

	for _, text := range []string{"zvkzvk", "ymfymf", "concert"} {
		assert.Equal(t, []string{}, f.found(t, text, ""), "what a day was changed to is not indexed: %s", text)
	}

	assert.False(t, f.indexes(t, "zvk"))
	assert.True(t, f.indexes(t, "qxj"))
	assert.Equal(t, []string{"Choir qxjqxj"}, f.found(t, "qxjqxj", ""), "the series is found by its own texts")

	code, got := f.do(t, http.MethodDelete, path(choir), "", web)
	require.Equal(t, http.StatusNoContent, code, got)

	assert.Zero(t, f.count(t, "event_exceptions"))
	assert.False(t, f.indexes(t, "qxj"))
	assert.Equal(t, []string{}, f.found(t, "qxjqxj", ""))
	f.gone(t, choir, "2026-11-25", web)
}

func TestOverlapsAreTheTimedOccurrencesThatShareTime(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ada, grace := f.signIn(t, "ada"), f.signIn(t, "grace")

	dentist := f.add(t, `{"title":"Dentist","area":"garden","starts":"2026-11-26T09:30","ends":"2026-11-26T10:30"}`, ada)
	standup := f.add(t, `{"title":"Standup","area":"orchard","starts":"2026-11-23T09:45","ends":"2026-11-23T10:00","repeats":"daily"}`, ada)
	call := f.add(t, `{"title":"Call","starts":"2026-11-26T10:00","ends":"2026-11-26T11:00"}`, ada)
	lunch := f.add(t, `{"title":"Lunch","area":"garden","starts":"2026-11-26T11:00","ends":"2026-11-26T12:00"}`, ada)
	harvest := f.add(t, `{"title":"Harvest","area":"garden","starts":"2026-11-26"}`, ada)
	f.add(t, `{"title":"Meeting","starts":"2026-11-26T09:00","ends":"2026-11-26T12:00"}`, grace)

	meets := func(e object, date string) object {
		return object{
			"ref": e["ref"], "occurrence": date, "title": e["title"], "starts": date + e["starts"].(string)[10:],
			"ends": date + e["ends"].(string)[10:],
		}
	}

	byTitle := func(query string) map[string]any {
		out := map[string]any{}
		for _, o := range f.occurrences(t, query, f.phone) {
			out[o["title"].(string)] = o["overlaps"]
		}

		return out
	}

	assert.Equal(t, map[string]any{
		"Harvest": []any{},
		"Dentist": []any{meets(standup, "2026-11-26"), meets(call, "2026-11-26")},
		"Standup": []any{meets(dentist, "2026-11-26")},
		"Call":    []any{meets(dentist, "2026-11-26")},
		"Lunch":   []any{},
	}, byTitle("from=2026-11-26&to=2026-11-26"), "one that ends as the next starts meets none, and one all day none")

	assert.Equal(t, map[string]any{
		"Harvest": []any{},
		"Dentist": []any{meets(standup, "2026-11-26"), meets(call, "2026-11-26")},
		"Lunch":   []any{},
	}, byTitle("from=2026-11-26&to=2026-11-26&area=garden"), "another area's occurrences are met too")

	assert.Equal(t, []any{meets(standup, "2026-11-26"), meets(call, "2026-11-26")}, f.read(t, dentist, f.phone)["overlaps"])
	assert.Equal(t, []any{meets(dentist, "2026-11-26")}, f.readDay(t, standup, "2026-11-26")["overlaps"])
	assert.Equal(t, []any{}, f.readDay(t, standup, "2026-11-25")["overlaps"])

	coffee := f.add(t, `{"title":"Coffee","starts":"2026-11-23T09:50","ends":"2026-11-23T10:10"}`, ada)
	require.Equal(t, []any{meets(coffee, "2026-11-23")}, f.readDay(t, standup, "2026-11-23")["overlaps"])
	assert.Equal(t, []any{}, f.read(t, standup, f.phone)["overlaps"], "an overlap is of one day, though coffee meets its first")
	assert.Equal(t, []any{}, f.read(t, harvest, f.phone)["overlaps"])
	assert.Equal(t, []any{}, f.read(t, lunch, f.phone)["overlaps"])

	moved := f.changeDay(t, standup, "2026-11-26", `{"starts":"2026-11-26T11:30","ends":"2026-11-26T11:45"}`, ada)
	assert.Equal(t, []any{meets(lunch, "2026-11-26")}, moved["overlaps"], "a day moved meets what is where it now is")
	assert.Equal(t, []any{meets(call, "2026-11-26")}, f.read(t, dentist, f.phone)["overlaps"])

	night := f.add(t, `{"title":"Night","starts":"2026-11-27T23:00","ends":"2026-11-28T01:00"}`, ada)
	late := f.add(t, `{"title":"Late","starts":"2026-11-27T22:00","ends":"2026-11-27T23:30"}`, ada)
	assert.Equal(t, []any{meets(late, "2026-11-27")}, f.of(t, night, "from=2026-11-28&to=2026-11-28")[0]["overlaps"],
		"what an occurrence meets before the span is met too")

	code, got := f.do(t, http.MethodGet, "/api/calendar?from=2026-11-26&to=2026-11-26", "", f.grace)
	require.Equal(t, http.StatusOK, code, got)
	require.Len(t, objects(got["occurrences"]), 1)
	assert.Equal(t, []any{}, objects(got["occurrences"])[0]["overlaps"], "another user's occurrences are never met")
}

func TestNoTokenChangesADayAndNoUserReachesAnothers(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ada, grace := f.signIn(t, "ada"), f.signIn(t, "grace")

	choir := f.add(t, `{"title":"Choir","starts":"2026-11-25T18:00","repeats":"weekly"}`, ada)

	for _, token := range []string{f.laptop, f.phone} {
		for _, r := range []struct{ method, body string }{{http.MethodPatch, `{"title":"Concert"}`}, {http.MethodDelete, ""}} {
			code, got := f.do(t, r.method, day(choir, "2026-12-02"), r.body, token)
			refused(t, http.StatusForbidden, code, got)
		}
	}

	f.readDay(t, choir, "2026-12-02")
	f.gone(t, choir, "2026-12-02", grace)

	code, got := f.do(t, http.MethodGet, day(choir, "2026-12-02"), "", f.grace)
	refused(t, http.StatusNotFound, code, got)

	assert.Zero(t, f.count(t, "event_exceptions"))
	assert.Equal(t, choir, f.read(t, choir, f.phone))
}
