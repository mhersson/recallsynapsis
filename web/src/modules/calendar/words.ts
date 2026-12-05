import { add, at, day, period } from '../../components/dates.ts'
import type { Full } from './api.ts'

// A date in words, as en-GB writes it with the parts asked for: Tuesday, 9 December or 30 June 2027.
const words = (date: string, parts: Intl.DateTimeFormatOptions) => at(date).toLocaleDateString('en-GB', { ...parts, timeZone: 'UTC' })

const ordinal = (n: number) => n + (n > 3 && n < 21 ? 'th' : ({ 1: 'st', 2: 'nd', 3: 'rd' }[n % 10] ?? 'th'))

// The times of what has a time, with the day of its start unless it is the day on: 17:00 to 18:00, or 19:00 to Fri 1 Jan,
// 01:00 past midnight. One that ends at 00:00 ends on the day it starts.
export function hours(starts: string, ends: string, on: string) {
  const [[sd, st], [ed, et]] = [starts.split('T'), ends.split('T')]
  return `${sd === on ? '' : `${day(sd)}, `}${st} to ${ed === sd || ends === `${add(sd, 1)}T00:00` ? et : `${day(ed)}, ${et}`}`
}

// When the event is: Thu 3 Dec, 17:30 to 20:00, or Fri-Sun 4-6 Dec, all day.
export const when = (e: Full) => (e.all_day ? `${period(e.starts, e.ends)}, all day` : `${day(e.starts.slice(0, 10))}, ${hours(e.starts, e.ends, e.starts.slice(0, 10))}`)

// A sentence's words, to go on from another's: every week on Tuesday.
export const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1)

// How its series repeats, from the day it has in its series, which a day moved keeps: Every week on Tuesday, 10 times.
export function rule(e: Full) {
  const every = {
    daily: 'Every day',
    weekly: `Every week on ${words(e.occurrence, { weekday: 'long' })}`,
    monthly: `Every month on the ${ordinal(at(e.occurrence).getUTCDate())}`,
    yearly: `Every year on ${words(e.occurrence, { day: 'numeric', month: 'long' })}`,
  }[e.repeats]
  return every + (e.until ? `, until ${words(e.until, { day: 'numeric', month: 'long', year: 'numeric' })}` : e.times ? `, ${e.times} ${e.times === 1 ? 'time' : 'times'}` : '')
}
