import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { useAreas } from '../../api/areas.ts'
import { useGet } from '../../api/client.ts'
import { add, day } from '../../components/dates.ts'
import PageHead from '../../components/PageHead.tsx'
import { store, stored } from '../../components/stored.ts'
import Switch from '../../components/Switch.tsx'
import { useNarrow } from '../../components/useNarrow.ts'
import { useModules } from '../../session.ts'
import { useSpan, type Page } from './api.ts'
import Event from './Event.tsx'
import { MONTHS, entry, isDate, isoWeek, month, range, week, weeks } from './grid.ts'
import Hours from './Hours.tsx'
import { BackIcon, ForwardIcon } from './icons.tsx'
import Month from './Month.tsx'
import Phone, { PhoneWeek } from './Phone.tsx'
import './Calendar.css'

// Kept while this browser hides the other modules' dated items.
const HIDDEN = 'calendar_hide_dated'

// The views, by their name in the address, where Month has none.
const VIEWS = { month: 'Month', week: 'Week', day: 'Day' }

// The calendar, and over it on desktop the event its address names, which is a page of its own on a phone.
export default function Calendar() {
  const narrow = useNarrow()
  const id = Number(useParams().id) || undefined
  const event = id && <Event key={id} id={id} />
  return narrow && event ? (
    event
  ) : (
    <>
      <Shown />
      {event}
    </>
  )
}

// A month, a week or a day of the events, with the other modules' dated items beside them unless this browser hides
// them. The view, the day shown and the area chosen live in the address, so a reload keeps them; with no day it shows the
// server's today, which it asks for first. An event leads to its own address, with the day it has in its series when it
// repeats, and the calendar's query, so the calendar stays as it was behind it.
function Shown() {
  const narrow = useNarrow()
  const [params, setParams] = useSearchParams()
  const areas = useAreas()
  const others = useModules().filter((m) => m.dated && m.name !== 'calendar')
  const [hidden, setHidden] = useState(() => stored(HIDDEN) !== null)
  const first = useGet<Page>('/calendar')
  const view = (['week', 'day'] as const).find((v) => v === params.get('view')) ?? 'month'
  const asked = params.get('day') ?? ''
  const area = params.get('area') ?? ''
  const shown = (isDate(asked) && asked) || first.got?.now.date
  const grid = !shown ? [] : view === 'month' ? weeks(shown) : [view === 'week' ? week(shown) : [shown]]
  const span = useSpan(first.got && grid[0][0], grid.at(-1)?.at(-1) ?? '', area, hidden ? [] : others)
  const now = span.got?.now ?? first.got?.now
  const failed = span.failed || first.failed
  const alert = failed && (
    <p role="alert" className="err">
      {failed}
    </p>
  )
  if (!now || !shown) return alert && <div className="page">{alert}</div>

  const query = (next: Record<string, string>) => Object.entries({ view: view === 'month' ? '' : view, day: asked, area, ...next }).filter(([, v]) => v)
  const go = (next: Record<string, string>) => setParams(query(next), { replace: true })
  const to = (next: Record<string, string>, path = '/calendar') => `${path}?${new URLSearchParams(query(next))}`
  const step = (n: number) => go({ day: view === 'month' ? month(shown, n) : add(shown, view === 'week' ? 7 * n : n) })
  const all = span.got ? [...span.got.occurrences.map((o) => entry(o, to({ occurrence: o.repeats && o.occurrence }, `/calendar/${o.id}`))), ...span.got.items] : []
  const lists = { today: now.date, all, areas, area }
  const hours = view === 'day' || (view === 'week' && !narrow)

  return (
    <div className={'page cal' + (hours ? ' fill' : '')}>
      {narrow && (
        <div className="crumb">
          <Link to="/more">More</Link> /
        </div>
      )}
      <PageHead title="Calendar">
        <select className="cal-area" aria-label="Area" value={area} onChange={(e) => go({ area: e.target.value })}>
          <option value="">All areas</option>
          {areas.map((a) => (
            <option key={a.id} value={a.slug}>
              {a.name}
            </option>
          ))}
        </select>
      </PageHead>
      <p className="sub">
        Today is {day(now.date)}, week {now.week}.
      </p>
      <div className="cal-tools">
        <nav className="ptabs cal-views" aria-label="Views">
          {Object.entries(VIEWS).map(([v, label]) => (
            <Link key={v} to={to({ view: v === 'month' ? '' : v })} aria-current={v === view ? 'page' : undefined}>
              {label}
            </Link>
          ))}
        </nav>
        <div className="cal-nav">
          <button type="button" className="btn sm" aria-label="Back" title="Back" onClick={() => step(-1)}>
            <BackIcon />
          </button>
          <button type="button" className="btn sm" aria-label="Forward" title="Forward" onClick={() => step(1)}>
            <ForwardIcon />
          </button>
          <button type="button" className="btn sm" onClick={() => go({ day: '' })}>
            Today
          </button>
        </div>
        <h2 className="cal-title">
          {view === 'month' ? `${MONTHS[Number(shown.slice(5, 7)) - 1]} ${shown.slice(0, 4)}` : view === 'week' ? range(grid[0][0], grid[0][6]) : `${day(shown)} ${shown.slice(0, 4)}`}
          {view !== 'month' && <span className="cal-of">week {isoWeek(shown)}</span>}
        </h2>
        {others.length > 0 && (
          <label className="cal-switch">
            Tasks
            <Switch
              on={!hidden}
              onChange={(on) => {
                setHidden(!on)
                store(HIDDEN, on ? null : '1')
              }}
            />
          </label>
        )}
      </div>
      {alert}
      {hours ? (
        <Hours days={grid[0]} now={now} all={all} />
      ) : view === 'week' ? (
        <PhoneWeek days={grid[0]} {...lists} />
      ) : narrow ? (
        <Phone weeks={grid} picked={shown} onPick={(d) => go({ day: d })} {...lists} />
      ) : (
        <Month weeks={grid} shown={shown} today={now.date} all={all} toDay={(d) => to({ view: 'day', day: d })} />
      )}
    </div>
  )
}
