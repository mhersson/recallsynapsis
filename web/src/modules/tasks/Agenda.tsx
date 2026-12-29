import type { ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { nameOf } from '../../api/areas.ts'
import type { Area } from '../../api/types.ts'
import { add, at, day, period } from '../../components/dates.ts'
import { angle, clockFace, dateBook, listMark } from '../../components/glyphs.tsx'
import { back } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { eventPath, useSpan, type Occurrence } from '../calendar/api.ts'
import type { Now, Row } from './api.ts'
import Check from './Check.tsx'
import TaskRow from './TaskRow.tsx'
import { listNames } from './views.ts'

type Props = {
  calendar: boolean
  area: string
  areas: Area[]
  now: Now
  open: Row[]
  selected?: number
  search: string
  addLine: ReactNode
  toggle: (t: Row) => void
  added?: number
  alert: ReactNode
}
type Slot = { date: string; time: string } & ({ task: Row } | { event: Occurrence })

export default function Agenda({ calendar, area, areas, now, open, selected, search, addLine, toggle, added, alert }: Props) {
  const narrow = useNarrow()
  const today = now.date
  const end = add(today, 6)
  const { got, failed } = useSpan(calendar ? today : undefined, end, area, [])
  const [params, setParams] = useSearchParams()
  const setQueue = (other: boolean) => {
    const next = new URLSearchParams(params)
    if (other) next.set('show', 'other')
    else next.set('show', 'schedule')
    setParams(next, { replace: true })
  }
  const earlier: Row[] = [],
    unscheduled: Row[] = [],
    slots: Slot[] = []
  for (const task of open) {
    const scheduled = task.planned_from || task.deadline
    if (!scheduled) unscheduled.push(task)
    else if ((task.planned_to || scheduled) < today) earlier.push(task)
    else slots.push({ date: scheduled < today ? today : scheduled, time: task.planned_time, task })
  }
  for (const event of got?.occurrences ?? []) {
    if (area && event.area !== area) continue
    const from = event.starts.slice(0, 10)
    slots.push({ date: from < today ? today : from, time: event.all_day ? '' : event.starts.slice(11), event })
  }
  const queue = params.get('show') === 'other' || (!params.has('show') && !calendar && slots.length === 0 && open.length > 0)
  const days = new Map<string, Slot[]>([[today, []]])
  for (const slot of slots.sort((a, b) => a.date.localeCompare(b.date) || (a.time || '99').localeCompare(b.time || '99'))) {
    if (!days.has(slot.date)) days.set(slot.date, [])
    days.get(slot.date)!.push(slot)
  }
  const group = (label: string, rows: Row[]) => (
    <section className="pending" data-group={label.toLowerCase()}>
      <h2>
        {label === 'Earlier' ? clockFace : listMark}
        {label}
        <span>{rows.length}</span>
      </h2>
      <div className="list">
        {rows.map((t) => (
          <TaskRow
            key={t.id}
            t={t}
            to={'/tasks/' + t.id + search}
            on={selected === t.id}
            added={added === t.id}
            onRing={() => toggle(t)}
            bits={[
              t.state === 'unsorted' && <span className="sort-badge">To sort</span>,
              !area && nameOf(areas, t.area),
              !t.planned_from && !t.deadline && t.list && listNames[t.list],
              t.planned_from && period(t.planned_from, t.planned_to, today) + (t.planned_time ? ' ' + t.planned_time : ''),
              t.deadline && (
                <span className={t.deadline < today ? 'late' : ''}>
                  {t.deadline < today ? 'Overdue' : 'Due'} · <time dateTime={t.deadline}>{day(t.deadline, today)}</time>
                </span>
              ),
            ].filter(Boolean)}
          />
        ))}
      </div>
      {!rows.length && <p className="sub">No tasks here.</p>}
    </section>
  )
  const planned = (t: Row) => (
    <div className={'unit task-unit' + (selected === t.id ? ' current' : '')} key={t.ref}>
      <Check sort={t.state === 'unsorted'} done={false} onClick={() => toggle(t)} />
      <Link to={'/tasks/' + t.id + search} state={back} aria-current={selected === t.id || undefined}>
        <span className="unit-title">
          <span className="task-title">{t.title}</span>
          {t.planned_from && t.planned_from !== t.planned_to && (
            <small>
              <time dateTime={t.planned_from}>{day(t.planned_from, today)}</time> to <time dateTime={t.planned_to}>{day(t.planned_to, today)}</time>
            </small>
          )}
          {t.planned_from && t.deadline && (
            <small className={t.deadline < today ? 'late' : undefined}>
              {t.deadline < today ? 'Overdue' : 'Due'} <time dateTime={t.deadline}>{day(t.deadline, today)}</time>
            </small>
          )}
        </span>
        {!area && <span className="unit-place">{nameOf(areas, t.area)}</span>}
        <span className={'unit-time' + (!t.planned_from ? ' due' : '')}>
          {t.planned_time ? <time dateTime={t.planned_from + 'T' + t.planned_time}>{t.planned_time}</time> : !t.planned_from ? 'Due' : 'Any time'}
        </span>
        {angle}
      </Link>
    </div>
  )
  const meeting = (e: Occurrence) => (
    <div key={e.ref + e.occurrence} className="unit meeting">
      {dateBook}
      <Link to={eventPath(e.id, e.repeats ? e.occurrence : '')} state={back}>
        <span className="unit-title">
          {e.title}
          {e.where && <small>{e.where}</small>}
          {!!e.overlaps.length && <span className="clash">Overlap</span>}
          {e.starts.slice(0, 10) !== e.ends.slice(0, 10) && <small>{period(e.starts.slice(0, 10), e.ends.slice(0, 10))}</small>}
        </span>
        {!area && <span className="unit-place">{nameOf(areas, e.area)}</span>}
        <span className="unit-time">{e.all_day ? 'All day' : e.starts.slice(11) + '–' + e.ends.slice(11)}</span>
        {angle}
      </Link>
    </div>
  )
  return (
    <div className={'agenda-grid' + (selected ? ' inspecting' : '')}>
      {narrow && (
        <div className="agenda-switch">
          <button aria-pressed={!queue} onClick={() => setQueue(false)}>
            Schedule
          </button>
          <button aria-pressed={queue} onClick={() => setQueue(true)}>
            Other tasks · {earlier.length + unscheduled.length}
          </button>
          {calendar && (
            <Link to="/calendar" state={back} aria-label="Calendar">
              {dateBook}
            </Link>
          )}
        </div>
      )}
      {narrow && addLine}
      {narrow && alert}
      {(!queue || !narrow) && (
        <div className="calendar-run" data-group="scheduled">
          <div className="run-head">
            <h2>Schedule</h2>
            {calendar && (
              <Link to="/calendar" state={back}>
                {dateBook} Calendar · next 7 days {angle}
              </Link>
            )}
          </div>
          {failed && (
            <p role="alert" className="err">
              {failed}
            </p>
          )}
          {Array.from(days).map(([date, items]) => (
            <section key={date} className={'run-day' + (date === today ? ' current' : '')} data-date={date}>
              <div className="stamp" aria-hidden="true">
                <span>{day(date).slice(0, 3)}</span>
                {at(date).getUTCDate()}
              </div>
              <div className="run-items">
                <h3>
                  {date === today ? 'Today' : date === add(today, 1) ? 'Tomorrow' : at(date).toLocaleString('en-GB', { weekday: 'long', timeZone: 'UTC' })}
                  <time dateTime={date}>{at(date).toLocaleString('en-GB', { day: 'numeric', month: 'long', year: date.slice(0, 4) === today.slice(0, 4) ? undefined : 'numeric', timeZone: 'UTC' })}</time>
                </h3>
                {items.map((slot) => ('task' in slot ? planned(slot.task) : meeting(slot.event)))}
                {!items.length && <p className="empty">Nothing scheduled today.</p>}
              </div>
            </section>
          ))}
          {calendar && (
            <Link className="next-calendar" state={back} to={'/calendar?view=week&day=' + add(end, 1)}>
              Events shown through {day(end)} · Open Calendar {angle}
            </Link>
          )}
        </div>
      )}
      {(queue || !narrow) && (
        <div className="agenda-rail">
          {!narrow && addLine}
          {!narrow && alert}
          {group('Earlier', earlier)}
          {group('Unscheduled', unscheduled)}
        </div>
      )}
    </div>
  )
}
