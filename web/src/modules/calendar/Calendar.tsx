import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useAreas } from '../../api/areas.ts'
import { useGet } from '../../api/client.ts'
import { day } from '../../components/dates.ts'
import PageHead from '../../components/PageHead.tsx'
import { store, stored } from '../../components/stored.ts'
import Switch from '../../components/Switch.tsx'
import { useNarrow } from '../../components/useNarrow.ts'
import { useModules } from '../../session.ts'
import { useSpan, type Page } from './api.ts'
import { BackIcon, ForwardIcon } from './icons.tsx'
import Month from './Month.tsx'
import { MONTHS, entry, isDate, month, weeks } from './grid.ts'
import Phone from './Phone.tsx'
import './Calendar.css'

// Kept while this browser hides the other modules' dated items.
const HIDDEN = 'calendar_hide_dated'

// The calendar: a month of the events, with the other modules' dated items beside them unless this browser hides them.
// The day shown and the area chosen live in the address, so a reload keeps them; with no day it shows the server's today,
// which it asks for first.
export default function Calendar() {
  const narrow = useNarrow()
  const [params, setParams] = useSearchParams()
  const areas = useAreas()
  const others = useModules().filter((m) => m.dated && m.name !== 'calendar')
  const [hidden, setHidden] = useState(() => stored(HIDDEN) !== null)
  const first = useGet<Page>('/calendar')
  const asked = params.get('day') ?? ''
  const area = params.get('area') ?? ''
  const shown = (isDate(asked) && asked) || first.got?.now.date
  const grid = shown ? weeks(shown) : []
  const span = useSpan(first.got && grid[0][0], grid.at(-1)?.[6] ?? '', area, hidden ? [] : others)
  const now = span.got?.now ?? first.got?.now
  const failed = span.failed || first.failed
  const alert = failed && (
    <p role="alert" className="err">
      {failed}
    </p>
  )
  if (!now || !shown) return alert && <div className="page">{alert}</div>

  const go = (next: { day?: string; area?: string }) => setParams(Object.entries({ day: asked, area, ...next }).filter(([, v]) => v), { replace: true })
  const all = span.got ? [...span.got.occurrences.map(entry), ...span.got.items] : []

  return (
    <div className="page cal">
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
        <div className="cal-nav">
          <button type="button" className="btn sm" aria-label="Back" title="Back" onClick={() => go({ day: month(shown, -1) })}>
            <BackIcon />
          </button>
          <button type="button" className="btn sm" aria-label="Forward" title="Forward" onClick={() => go({ day: month(shown, 1) })}>
            <ForwardIcon />
          </button>
          <button type="button" className="btn sm" onClick={() => go({ day: '' })}>
            Today
          </button>
        </div>
        <h2 className="cal-title">
          {MONTHS[Number(shown.slice(5, 7)) - 1]} {shown.slice(0, 4)}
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
      {narrow ? <Phone weeks={grid} picked={shown} today={now.date} all={all} areas={areas} area={area} onPick={(d) => go({ day: d })} /> : <Month weeks={grid} shown={shown} today={now.date} all={all} />}
    </div>
  )
}
