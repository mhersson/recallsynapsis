import { useEffect, useRef, useState } from 'react'
import { ApiError, api, message } from '../../api/client.ts'
import { useStream } from '../../api/stream.ts'
import type { Linked } from '../../api/types.ts'
import type { Dated, Module } from '../registry.ts'

// The server's today in its time zone, with its ISO week.
export type Now = { date: string; weekday: string; time: string; timezone: string; week: number }

// The kinds of notification, as GET /api/calendar/notify gives them: a reminder before an event with a time starts, the
// minutes given before it, and the day's events at an hour, HH:MM. They hold for every browser of the user.
export type Kinds = { before: boolean; before_minutes: number; morning: boolean; morning_at: string }

// Another occurrence whose time meets an occurrence's own.
export type Overlap = { ref: string; occurrence: string; title: string; starts: string; ends: string }

// An occurrence as GET /api/calendar lists it: an event on one day of its series. starts and ends are dates, both counted,
// of an event that lasts all day, else YYYY-MM-DDTHH:MM; occurrence is the date it has in its series, which a day moved
// keeps, and area is the slug.
export type Occurrence = {
  id: number
  ref: string
  title: string
  area: string
  where: string
  all_day: boolean
  starts: string
  starts_day: string
  ends: string
  ends_day: string
  occurrence: string
  repeats: string
  differs: boolean
  overlaps: Overlap[]
}

// An event as GET /api/calendar/{id} gives it: one day of it, or its series from its first day. Of an event that repeats,
// series_starts and series_ends are the series' own times, next its first day not before today, or '' when none is left,
// and last its last day, or '' while it repeats without end; each is '' of an event that does not repeat. until is '' and
// times 0 unless its series ends so. changed_by is web or the name of a token.
export type Full = Occurrence & {
  description: string
  until: string
  times: number
  series_starts: string
  series_ends: string
  next: string
  last: string
  changed_by: string
  changed_at: string
  linked_from: Linked[]
  now: Now
}

// What an event's addresses keep beside them: whether a page of the app opened it, to go back to, and the answer of a save,
// which its read shows until it reads the event.
export type Kept = { back?: boolean; shown?: Full }

// A path with its query, if it has one.
export const address = (path: string, q: URLSearchParams) => path + (String(q) && `?${q}`)

// The API path of the event id, or of its day occurrence unless it is ''.
export const eventPath = (id: number, occurrence: string) => address(`/calendar/${id}`, new URLSearchParams(occurrence && { occurrence }))

// What a list gives: the occurrences of its span, none when it asks for no span, and whether there is any event at all.
export type Page = { occurrences?: Occurrence[]; now: Now; has_events: boolean }

// What the page shows of a span: its occurrences, the items of the other modules asked and whether there is any event at
// all.
export type Span = { occurrences: Occurrence[]; items: Dated[]; has_events: boolean }

// The occurrences of the span from from to to, of the area when one is named, and the dated items of others, read when
// from is given, and again on every change of an event, an area or an item of others, and of again, which the page's own
// write changes, so it shows the write before the stream tells of it. An answer to a span asked since is dropped.
export function useSpan(from: string | undefined, to: string, area: string, others: Module[], again = 0) {
  const [got, setGot] = useState<Span>()
  const [failed, setFailed] = useState('')
  const [tick, setTick] = useState(0)
  const asked = useRef(others)
  useEffect(() => {
    asked.current = others
  })
  const names = others.map((m) => m.name)
  useStream((changes) => {
    if (!changes || changes.some((c) => ['calendar', 'core', ...names].includes(c.module))) setTick((n) => n + 1)
  })
  const key = names.join()
  useEffect(() => {
    if (!from || !tick) return
    const c = new AbortController()
    const q = new URLSearchParams({ from, to, ...(area && { area }) })
    Promise.all([api<Page>('GET', `/calendar?${q}`, undefined, c.signal), ...asked.current.map((m) => m.dated!(from, to, c.signal))]).then(
      ([page, ...items]) => {
        if (c.signal.aborted) return
        setGot({ occurrences: page.occurrences ?? [], items: items.flat().filter((i) => !area || i.area === area), has_events: page.has_events })
        setFailed('')
      },
      (e: unknown) => !c.signal.aborted && setFailed(message(e)),
    )
    return () => c.abort()
  }, [from, to, area, key, tick, again])
  return { got, failed }
}

// The event id names in full: its day occurrence, or, when that is '', an event that repeats on the day its next names,
// or its last once none is left. It is read again on every change the stream tells of, since what links to it may be any
// module's item; one deleted meanwhile is undefined, with the server's line. shown, a save's answer, is shown until read.
export function useEvent(id: number, occurrence: string, shown?: Full) {
  const [event, setEvent] = useState(shown)
  const [failed, setFailed] = useState('')
  const [tick, setTick] = useState(0)
  useStream(() => setTick((n) => n + 1))
  useEffect(() => {
    if (!tick) return
    const c = new AbortController()
    const read = (day: string) => api<Full>('GET', eventPath(id, day), undefined, c.signal)
    read(occurrence)
      .then((e) => (!occurrence && e.repeats && (e.next || e.last) ? read(e.next || e.last) : e))
      .then(
        (e) => {
          if (c.signal.aborted) return
          setEvent(e)
          setFailed('')
        },
        (e: unknown) => {
          if (c.signal.aborted) return
          if (e instanceof ApiError && e.status === 404) setEvent(undefined)
          setFailed(message(e))
        },
      )
    return () => c.abort()
  }, [id, occurrence, tick])
  return { event, failed }
}
