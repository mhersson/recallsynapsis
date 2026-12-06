import { add, at, day, MONTHS as SHORT, period } from '../../components/dates.ts'
import type { Dated } from '../registry.ts'
import type { Occurrence } from './api.ts'
import { oneDay } from './words.ts'

export const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
export const WEEKDAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']

// Whether s is a date, YYYY-MM-DD, that exists.
export const isDate = (s: string) => !isNaN(at(s).getTime()) && add(s, 0) === s

// The first day of the month months after the one date is in, or before it when months is negative.
export function month(date: string, months = 0) {
  const d = at(date)
  return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + months, 1)).toISOString().slice(0, 10)
}

// The Monday on or before date.
export const monday = (date: string) => add(date, -((at(date).getUTCDay() + 6) % 7))

// The seven dates of the week date is in, from Monday.
export const week = (date: string) => Array.from({ length: 7 }, (_, i) => add(monday(date), i))

// The weeks of the month date is in: from the week of the month's first day to the week of its last.
export function weeks(date: string): string[][] {
  const last = add(month(date, 1), -1)
  const out = []
  for (let m = monday(month(date)); m <= last; m = add(m, 7)) out.push(week(m))
  return out
}

// The title of the days from from to to: 7-13 Dec 2026, 30 Nov-6 Dec 2026, and 28 Dec-3 Jan 2027 across a year's end.
export function range(from: string, to: string) {
  const [a, b] = [at(from), at(to)]
  return `${a.getUTCDate()}${a.getUTCMonth() === b.getUTCMonth() ? '' : ' ' + SHORT[a.getUTCMonth()]}-${b.getUTCDate()} ${SHORT[b.getUTCMonth()]} ${b.getUTCFullYear()}`
}

// The ISO week of date: the week of its week's Thursday in that Thursday's year.
export function isoWeek(date: string) {
  const thursday = at(add(monday(date), 3))
  return Math.floor((thursday.getTime() - Date.UTC(thursday.getUTCFullYear(), 0, 1)) / 864e5 / 7) + 1
}

// What the calendar shows: an event's occurrence, or another module's dated item.
export type Entry = Dated & { event?: Occurrence }

// An occurrence as an entry that leads to to. One with a time is on the day it starts alone, though it runs past midnight.
export const entry = (o: Occurrence, to: string): Entry => ({
  title: o.title,
  to,
  mark: 'm-event',
  first: o.starts.slice(0, 10),
  last: o.all_day ? o.ends : o.starts.slice(0, 10),
  time: o.all_day ? '' : o.starts.slice(11),
  deadline: false,
  done: false,
  area: o.area,
  event: o,
})

// Whether an entry covers whole days, drawn as a bar across them: an event that lasts all day, or an item of several days.
export const isBar = (e: Entry) => !!e.event?.all_day || e.last > e.first

const rank = (e: Entry) => (isBar(e) ? 0 : e.deadline ? 3 : e.time ? 1 : 2)

// The order of a day: what covers whole days, the earlier and the longer first, then what has a time, by time, then the
// items with none, then the deadlines; an event before an item that ties.
export const order = (a: Entry, b: Entry) =>
  rank(a) - rank(b) || a.first.localeCompare(b.first) || b.last.localeCompare(a.last) || a.time.localeCompare(b.time) || Number(!a.event) - Number(!b.event)

// The entries of a day, in its order.
export const on = (all: Entry[], date: string) => all.filter((e) => e.first <= date && e.last >= date).sort(order)

// An entry placed in a week: from its column col, over span days, in its lane.
export type Placed = { entry: Entry; col: number; span: number; lane: number }

// Lays out the entries of a row of days in lanes, fit of them a day: in a day's order, a bar in the first lane free across
// its days, and the rest of a day under what it holds. A day that needs more lanes than fit shows all but the last, where
// more counts what it does not show, and a bar is cut where it is not shown.
export function lay(week: string[], all: Entry[], fit: number): { shown: Placed[]; more: number[] } {
  const end = week.length - 1
  const used = week.map(() => [] as boolean[])
  const placed: Placed[] = []
  for (const e of all.filter((x) => x.first <= week[end] && x.last >= week[0]).sort(order)) {
    const col = Math.max(0, week.indexOf(e.first))
    const span = (e.last > week[end] ? end : week.indexOf(e.last)) - col + 1
    const cols = used.slice(col, col + span)
    let lane = isBar(e) ? 0 : used[col].length
    while (cols.some((u) => u[lane])) lane++
    for (const u of cols) u[lane] = true
    placed.push({ entry: e, col, span, lane })
  }
  const full = used.map((u) => u.length > fit)
  const shown: Placed[] = []
  for (const p of placed)
    for (let c = p.col; c < p.col + p.span; c++) {
      if (p.lane >= fit - Number(full[c])) continue
      const run = shown.at(-1)
      if (run?.entry === p.entry && run.col + run.span === c) run.span++
      else shown.push({ ...p, col: c, span: 1 })
    }
  return { shown, more: used.map((u, c) => (full[c] ? u.slice(fit - 1).filter(Boolean).length : 0)) }
}

// When an entry is, as a row of a day's list says it.
export function when(e: Entry): string {
  const o = e.event
  if (o && !o.all_day) {
    const [sd, st] = o.starts.split('T')
    const [ed, et] = o.ends.split('T')
    return oneDay(o.starts, o.ends) ? `${st}-${et}` : `${day(sd)} ${st} to ${day(ed)} ${et}`
  }
  if (e.deadline) return 'due'
  if (e.last > e.first) return period(e.first, e.last) + (e.time && ' ' + e.time)
  return o ? 'all day' : e.time
}
