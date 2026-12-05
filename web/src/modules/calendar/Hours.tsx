import { useLayoutEffect, useRef } from 'react'
import { Link } from 'react-router'
import { add, day } from '../../components/dates.ts'
import { back } from '../../components/useClose.ts'
import type { Now } from './api.ts'
import { WEEKDAYS, isBar, lay, type Entry } from './grid.ts'
import { Item } from './Month.tsx'

const HOUR = 40
// The least a part stands, in minutes: room for a line, so none is drawn over the next.
const LEAST = 30
const minutes = (time: string) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3))
const px = (m: number) => (m * HOUR) / 60

// Whether an entry has its place in the hours: an event with a time, or an item of one day with a time.
const timed = (e: Entry) => (e.event ? !e.event.all_day : !!e.time && !isBar(e))

// What has a time on a day: from top to end in minutes from midnight, in column col of the cols it shares the day's width
// with, and whether midnight cuts it before or after.
type Part = { e: Entry; top: number; end: number; col: number; cols: number; before: boolean; after: boolean }

// The parts of a day: an event's on every day it touches, cut at midnight, and an item at its time. What overlaps, and
// what overlaps that, shares the day's width side by side, each in the first column free.
function parts(all: Entry[], date: string): Part[] {
  const [from, to] = [date + 'T00:00', add(date, 1) + 'T00:00']
  const out: Part[] = []
  for (const e of all.filter(timed)) {
    const o = e.event
    if (!o) {
      if (e.first === date) out.push({ e, top: minutes(e.time), end: minutes(e.time) + LEAST, col: 0, cols: 1, before: false, after: false })
      continue
    }
    if (o.starts >= to || o.ends <= from) continue
    const top = o.starts > from ? minutes(o.starts.slice(11)) : 0
    const end = o.ends < to ? minutes(o.ends.slice(11)) : 24 * 60
    out.push({ e, top, end: Math.max(end, top + LEAST), col: 0, cols: 1, before: o.starts < from, after: o.ends > to })
  }
  out.sort((a, b) => a.top - b.top || b.end - a.end)
  let group: Part[] = []
  for (const p of out) {
    if (group.every((q) => q.end <= p.top)) group = []
    const busy = group.filter((q) => q.end > p.top).map((q) => q.col)
    while (busy.includes(p.col)) p.col++
    group.push(p)
    const cols = Math.max(...group.map((q) => q.col)) + 1
    for (const q of group) q.cols = cols
  }
  return out
}

// An event's block, flat where midnight cuts it, with its title and its times: under the title when it stands two lines,
// its start alone when it is too short for two or shares the day, and in Day, wide, its times and where on one line. An
// item is a line at its time, with its mark, its time and its title under it, and leads to where it is changed.
function Block({ p, date, wide }: { p: Part; date: string; wide: boolean }) {
  const style = { top: px(p.top), left: `calc(${(p.col * 100) / p.cols}% + 2px)`, width: `calc(${100 / p.cols}% - 4px)` }
  const attrs = { title: p.e.title, 'data-day': date, 'data-col': p.col, 'data-cols': p.cols }
  const o = p.e.event
  if (!o)
    return (
      <Link className={'cal-at' + (p.e.done ? ' done' : '')} style={style} {...attrs} to={p.e.to} state={back}>
        <i className={`mk ${p.e.mark}`} />
        <span className="cal-time">{p.e.time}</span>
        <span className="cal-t">{p.e.title}</span>
      </Link>
    )
  const [ed, et] = o.ends.split('T')
  const two = !wide && p.end - p.top >= 45
  const times = p.before ? `continues to ${ed === date ? et : `${day(ed)} ${et}`}` : wide || (two && p.cols === 1) ? `${o.starts.slice(11)}-${et}` : o.starts.slice(11)
  return (
    <Link className={'cal-block' + (two ? ' two' : '') + (p.before ? ' cut-t' : '') + (p.after ? ' cut-b' : '')} style={{ ...style, height: px(p.end - p.top) }} {...attrs} to={p.e.to} state={back}>
      <span className="cal-t">{o.title}</span>
      <span className="cal-time">{times}</span>
      {wide && o.where && <span className="cal-where">{o.where}</span>}
    </Link>
  )
}

// Week on desktop, and Day: under the days' heads, which Day has not, a row of what has no time, laid out as a week of
// the month, and the hours, which scroll and open at 07:00, a column a day of what has a time, with the server's now
// across today.
export default function Hours({ days, now, all }: { days: string[]; now: Now; all: Entry[] }) {
  const hours = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    hours.current!.scrollTop = px(7 * 60)
  }, [])
  const one = days.length === 1
  const { shown } = lay(days, all.filter((e) => !timed(e)), Infinity)
  const lanes = Math.max(1, ...shown.map((p) => p.lane + 1))
  return (
    <div className={'cal-hgrid' + (one ? ' one' : '')}>
      <div className="cal-top" style={{ gridTemplateRows: `${one ? 4 : 26}px repeat(${lanes}, 21px) 4px` }}>
        {days.map((d, i) => (
          <div key={d} className={'cal-day' + (d === now.date ? ' today' : '')} style={{ gridColumn: i + 2 }} data-day={d}>
            {!one && (
              <span className="cal-num">
                {WEEKDAYS[i]} {Number(d.slice(8))}
              </span>
            )}
          </div>
        ))}
        {shown.map((p, i) => (
          <Item key={i} p={p} week={days} />
        ))}
      </div>
      <div className="cal-hours" ref={hours}>
        <div className="cal-body">
          <div className="cal-hrs">
            {Array.from({ length: 24 }, (_, h) => (
              <span key={h} style={{ top: px(h * 60) }}>
                {String(h).padStart(2, '0')}:00
              </span>
            ))}
          </div>
          {days.map((d) => (
            <div key={d} className={'cal-col' + (d === now.date ? ' today' : '')} data-day={d}>
              {parts(all, d).map((p, i) => (
                <Block key={i} p={p} date={d} wide={one} />
              ))}
              {d === now.date && <div className="cal-now" style={{ top: px(minutes(now.time)) }} />}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
