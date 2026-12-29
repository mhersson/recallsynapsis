import { add, at } from '../../components/dates.ts'
import type { Now } from './api.ts'

const NAMES = ['sunday', 'monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday']

// The first and the last day of the week today is in.
export function week(now: Now): [string, string] {
  const start = add(now.date, -((at(now.date).getUTCDay() - NAMES.indexOf(now.week_start) + 7) % 7))
  return [start, add(start, 6)]
}

export function threeMonthsFrom(date: string) {
  const d = at(date)
  const day = d.getUTCDate()
  d.setUTCMonth(d.getUTCMonth() + 3)
  // Clamp to the last day when the target month is shorter.
  if (d.getUTCDate() !== day) d.setUTCDate(0)
  return d.toISOString().slice(0, 10)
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
