import { useEffect, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { useAreas } from '../../api/areas.ts'
import { useGet } from '../../api/client.ts'
import { add, day } from '../../components/dates.ts'
import { AddIcon } from '../../components/icons.tsx'
import PageHead from '../../components/PageHead.tsx'
import { store, stored } from '../../components/stored.ts'
import Switch from '../../components/Switch.tsx'
import { back } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { useModules } from '../../session.ts'
import { address, useSpan, type Page } from './api.ts'
import Event from './Event.tsx'
import Editor from './Form.tsx'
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

// The calendar, and over it on desktop the event its address names, or the form of a new event or of the event when
// editing, each a page of its own on a phone. Every route of the calendar is this one page, so the calendar stays as it
// was behind what is over it, and a write of the page's own reads it again at once.
export default function Calendar({ editing = false }: { editing?: boolean }) {
  const narrow = useNarrow()
  const param = useParams().id
  const id = Number(param) || undefined
  const [again, setAgain] = useState(0)
  const changed = () => setAgain((n) => n + 1)
  const over = param === 'new' || (editing && id) ? <Editor key={param} id={id} onChanged={changed} /> : id && <Event key={id} id={id} onChanged={changed} />
  // What is over the calendar keeps its place in the tree on a phone, where it stands alone, so crossing the breakpoint
  // keeps what is entered in it.
  return (
    <>
      {!(narrow && over) && <Shown again={again} />}
      {over}
    </>
  )
}

// A month, a week or a day of the events, with the other modules' dated items beside them unless this browser hides
// them. The view, the day shown and the area chosen live in the address, so a reload keeps them; with no day it shows the
// server's today, which it asks for first and again each minute. An event leads to its own address, with the day it has in
// its series when it repeats, and the calendar's query, so the calendar stays as it was behind it, and so does New event.
// again reads the span again.
function Shown({ again }: { again: number }) {
  const narrow = useNarrow()
  const [params, setParams] = useSearchParams()
  const areas = useAreas()
  const others = useModules().filter((m) => m.dated)
  const [hidden, setHidden] = useState(() => stored(HIDDEN) !== null)
  // The server's today, asked again once a minute while the page is open, so its line of now moves and, past midnight,
  // the day shown with no ?day= is the new one.
  const [minute, setMinute] = useState(0)
  useEffect(() => {
    const tick = setInterval(() => setMinute((n) => n + 1), 60_000)
    return () => clearInterval(tick)
  }, [])
  const clock = useGet<Page>('/calendar', minute)
  const view = (['week', 'day'] as const).find((v) => v === params.get('view')) ?? 'month'
  const asked = params.get('day') ?? ''
  const area = params.get('area') ?? ''
  const now = clock.got?.now
  const shown = (isDate(asked) && asked) || now?.date
  const grid = !shown ? [] : view === 'month' ? weeks(shown) : [view === 'week' ? week(shown) : [shown]]
  const span = useSpan(now && grid[0][0], grid.at(-1)?.at(-1) ?? '', area, hidden ? [] : others, again)
  // A read of the clock that fails is told only while there is no answer, as the last one stays and is right.
  const failed = span.failed || (!now && clock.failed)
  const alert = failed && (
    <p role="alert" className="err">
      {failed}
    </p>
  )
  if (!now || !shown) return alert && <div className="page">{alert}</div>

  const query = (next: Record<string, string>) => Object.entries({ view: view === 'month' ? '' : view, day: asked, area, ...next }).filter(([, v]) => v)
  const go = (next: Record<string, string>) => setParams(query(next), { replace: true })
  const to = (next: Record<string, string>, path = '/calendar') => address(path, new URLSearchParams(query(next)))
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
        <Link className="btn sm cal-new" to={to({}, '/calendar/new')} state={back}>
          <AddIcon />
          New event
        </Link>
      </PageHead>
      <p className="sub">
        Today is {day(now.date)}, week {now.week}.
        {!(span.got ?? clock.got)?.has_events && <span className="cal-none"> Nothing is in the calendar yet: New event makes the first.</span>}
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
