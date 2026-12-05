import { useEffect, useRef, useState } from 'react'
import { api, message } from '../../api/client.ts'
import { useStream } from '../../api/stream.ts'
import type { Dated, Module } from '../registry.ts'

// The server's today in its time zone, with its ISO week.
export type Now = { date: string; weekday: string; time: string; timezone: string; week: number }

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

// What a list gives: the occurrences of its span, none when it asks for no span, and whether there is any event at all.
export type Page = { occurrences?: Occurrence[]; now: Now; has_events: boolean }

// What the page shows of a span: its occurrences, the items of the other modules asked, and the server's today.
export type Span = { occurrences: Occurrence[]; items: Dated[]; now: Now }

// The occurrences of the span from from to to, of the area when one is named, and the dated items of others, read when
// from is given, and again on every change of an event, an area or an item of others. An answer to a span asked since is
// dropped.
export function useSpan(from: string | undefined, to: string, area: string, others: Module[]) {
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
        setGot({ occurrences: page.occurrences ?? [], items: items.flat().filter((i) => !area || i.area === area), now: page.now })
        setFailed('')
      },
      (e: unknown) => !c.signal.aborted && setFailed(message(e)),
    )
    return () => c.abort()
  }, [from, to, area, key, tick])
  return { got, failed }
}
