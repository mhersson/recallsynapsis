// Dates are the wire's YYYY-MM-DD and are worked on at midnight UTC, where no time zone moves one onto the day before.
export const at = (date: string) => new Date(date + 'T00:00:00Z')

const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
export const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

const year = (date: string, today?: string) => today && date.slice(0, 4) !== today.slice(0, 4) ? ' ' + date.slice(0, 4) : ''

export function day(date: string, today?: string) {
  const d = at(date)
  return `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}${year(date, today)}`
}

// The date days after date, or before it when days is negative.
export function add(date: string, days: number) {
  const d = at(date)
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}

// A period: Sat 28 Nov for one day, Sat-Sun 28-29 Nov within a month and Mon-Sun 30 Nov-6 Dec across two.
export function period(from: string, to: string, today?: string) {
  if (!to || to === from) return day(from, today)
  const a = at(from)
  const b = at(to)
  if (today && a.getUTCFullYear() !== b.getUTCFullYear()) return `${day(from, today)} to ${day(to, today)}`
  const days = `${DAYS[a.getUTCDay()]}-${DAYS[b.getUTCDay()]}`
  if (a.getUTCMonth() === b.getUTCMonth() && a.getUTCFullYear() === b.getUTCFullYear()) return `${days} ${a.getUTCDate()}-${b.getUTCDate()} ${MONTHS[a.getUTCMonth()]}${year(to, today)}`
  return `${days} ${a.getUTCDate()} ${MONTHS[a.getUTCMonth()]}-${b.getUTCDate()} ${MONTHS[b.getUTCMonth()]}${year(to, today)}`
}

// The server's today and its time zone, as an answer gives them.
type Today = { date: string; timezone: string }

// An instant on the server's clock, as its date and its time.
export function clock(iso: string, now: Today): [string, string] {
  const parts = new Intl.DateTimeFormat('en-CA', { timeZone: now.timezone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(new Date(iso))
  const p = Object.fromEntries(parts.map((x) => [x.type, x.value]))
  return [`${p.year}-${p.month}-${p.day}`, `${p.hour}:${p.minute}`]
}

// An instant on the server's clock: today and the time, or the day and the time.
export function stamp(iso: string, now: Today) {
  const [date, time] = clock(iso, now)
  return `${date === now.date ? 'today' : day(date)} ${time}`
}
