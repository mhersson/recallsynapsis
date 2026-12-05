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

func TestAnEventInFullHasOneShape(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	web := f.signIn(t, "ada")

	dentist := f.add(t, `{"title":"Dentist","starts":"2026-11-30T09:00"}`, web)
	standup := f.add(t, `{"title":"Standup","starts":"2026-11-23T09:00","ends":"2026-11-23T09:15","repeats":"weekly"}`, web)

	whole := f.read(t, standup, f.phone)
	assert.Equal(t, []any{"2026-11-23", "2026-11-23T09:00", "Monday", "2026-11-23T09:15", "Monday"},
		[]any{whole["occurrence"], whole["starts"], whole["starts_day"], whole["ends"], whole["ends_day"]},
		"a series read whole is as it has it, from its first day")
	assert.Equal(t, []any{"weekly", "2026-11-23T09:00", "2026-11-23T09:15", "2026-11-30", ""},
		[]any{whole["repeats"], whole["series_starts"], whole["series_ends"], whole["next"], whole["last"]})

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
	for _, o := range []object{f.read(t, dentist, f.phone), standup, whole, f.change(t, standup, `{"where":"Room 1"}`, web)} {
		assert.Equal(t, shape, keys(o))
	}

	assert.Contains(t, shape, "starts_day")
	assert.Contains(t, shape, "ends_day")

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
