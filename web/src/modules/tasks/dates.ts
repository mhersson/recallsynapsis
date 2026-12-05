import { add, at, day } from '../../components/dates.ts'
import type { Now } from './api.ts'

const NAMES = ['sunday', 'monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday']

// The first and the last day of the week today is in.
export function week(now: Now): [string, string] {
  const start = add(now.date, -((at(now.date).getUTCDay() - NAMES.indexOf(now.week_start) + 7) % 7))
  return [start, add(start, 6)]
}

// The shortcuts for when, each with the first and the last day it plans. Weekend is the Saturday and the Sunday next to
// come, today among them, so on a Sunday it is that day alone; Next week the seven days from the next first day of a week.
export function shortcuts(now: Now): [string, string, string][] {
  const today = now.date
  const weekday = at(today).getUTCDay()
  const saturday = add(today, 6 - weekday)
  const next = add(week(now)[0], 7)
  return [
    ['Today', today, today],
    ['Tomorrow', add(today, 1), add(today, 1)],
    ['Weekend', weekday === 0 ? today : saturday, weekday === 0 ? today : add(saturday, 1)],
    ['Next week', next, add(next, 6)],
  ]
}

// An instant on the server's clock, as its date and its time.
export function clock(iso: string, now: Now): [string, string] {
  const parts = new Intl.DateTimeFormat('en-CA', { timeZone: now.timezone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(new Date(iso))
  const p = Object.fromEntries(parts.map((x) => [x.type, x.value]))
  return [`${p.year}-${p.month}-${p.day}`, `${p.hour}:${p.minute}`]
}

// An instant on the server's clock: today and the time, or the day and the time.
export function stamp(iso: string, now: Now) {
  const [date, time] = clock(iso, now)
  return `${date === now.date ? 'today' : day(date)} ${time}`
}
