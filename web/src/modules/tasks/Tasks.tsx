import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { api, message } from '../../api/client.ts'
import { nameOf, useAreas } from '../../api/areas.ts'
import Count from '../../components/Count.tsx'
import { add, at, clock, day, period } from '../../components/dates.ts'
import { angle, dateBook } from '../../components/glyphs.tsx'
import { AddIcon, TrashIcon } from '../../components/icons.tsx'
import ListEnd from '../../components/ListEnd.tsx'
import Masthead from '../../components/Masthead.tsx'
import { back, useClose } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { useModules } from '../../session.ts'
import AddLine from './AddLine.tsx'
import Agenda from './Agenda.tsx'
import { useMore, useOpen, useTask, type Fields, type Now, type Row, type Task } from './api.ts'
import { threeMonthsFrom, week } from './dates.ts'
import { line, project } from './line.tsx'
import TaskRow from './TaskRow.tsx'
import TaskView from './TaskView.tsx'
import TaskViews from './TaskViews.tsx'
import { groupNames, groupTasks, latest, order, views, type View } from './views.ts'
import './Tasks.css'

function about(view: View, now: Now) {
  if (view === 'week') {
    const end = week(now)[1]
    return end === now.date ? null : `Starts and deadlines · ${period(add(now.date, 1), end, now.date)}`
  }
  if (view === 'soon') return `From ${day(add(week(now)[1], 1), now.date)} through ${day(threeMonthsFrom(now.date), now.date)}`
  if (view === 'later') return `After ${day(threeMonthsFrom(now.date), now.date)} or without a date`
  if (view === 'done') return 'The most recently done first, by the day each was done.'
  return null
}

// The heading of a day in Done.
const dayName = (date: string, now: Now) => (date === now.date ? 'Today' : date === add(now.date, -1) ? 'Yesterday' : day(date))

export default function Tasks() {
  const narrow = useNarrow()
  const navigate = useNavigate()
  const id = Number(useParams().id) || undefined
  const [params, setParams] = useSearchParams()
  const requested = params.get('view')
  const [view, label, keys] = views.find(([v]) => v === (requested === 'someday' ? 'later' : requested)) ?? views[0]
  const daybook = view === 'agenda'
  const calendar = useModules().some((m) => m.name === 'calendar')
  const area = params.get('area') ?? ''
  const search = params.toString() ? `?${params}` : ''
  const close = useClose('/tasks' + search)
  const areas = useAreas(true)
  // A task open as a page of its own on a phone shows no list, and gives the server's today itself.
  const alone = narrow && !!id
  const { list, failed, took } = useOpen(!alone)
  const opened = useTask(id)
  const [refused, setRefused] = useState('')
  const [added, setAdded] = useState<number>()
  const here = (t: Row) => !area || t.area === area
  const open = list?.tasks.filter(here).sort(order) ?? []
  const done = useMore(view === 'done' && !alone ? new URLSearchParams({ done: 'true', ...(area && { area }) }).toString() : '')
  const groups = list && groupTasks(open, list.now)
  const shown = view === 'done' ? (done.list?.tasks ?? []).toSorted(latest) : daybook || !groups ? open : keys.flatMap((g) => groups[g])
  // Agenda opens on the schedule. Other desktop views name their first task in the address.
  const first = shown[0]?.id
  useEffect(() => {
    if (!daybook && !narrow && !id && first) void navigate(`/tasks/${first}${search}`, { replace: true })
  }, [daybook, narrow, id, first, search, navigate])

  const to = (v: View, taskID?: number) => {
    const q = new URLSearchParams(Object.entries({ view: v === 'agenda' ? '' : v, area }).filter(([, x]) => x))
    return '/tasks' + (taskID ? `/${taskID}` : '') + (q.size ? `?${q}` : '')
  }

  // Until the list is read the task open gives the day, so a phone turned keeps the task in place.
  const now = (!alone && list?.now) || opened.task?.now
  if (!now) {
    const why = alone ? opened.failed : failed
    return (
      why && (
        <div className="page">
          <p role="alert" className="err">
            {why}
          </p>
        </div>
      )
    )
  }

  async function change(t: Row, fields: Fields): Promise<string> {
    try {
      const answer = await api<Task>('PATCH', `/tasks/${t.id}`, fields)
      took(answer)
      done.again()
      opened.show(answer)
      return ''
    } catch (e) {
      return message(e)
    }
  }
  // Return to where the task opened on a phone, or to the current view on desktop.
  async function trash(t: Task): Promise<string> {
    try {
      const answer = await api<Task>('POST', `/tasks/${t.id}/trash`)
      took(answer)
      done.again()
      if (narrow) close()
      else void navigate('/tasks' + search, { replace: true })
      return ''
    } catch (e) {
      return message(e)
    }
  }
  // A task trashed elsewhere while it is open here is restored here, back where it was.
  const restore = (t: Task) =>
    api<Task>('POST', `/tasks/${t.id}/restore`).then((answer) => {
      took(answer)
      done.again()
      opened.show(answer)
      return ''
    }, message)
  const tap = async (t: Row, fields: Fields) => {
    setRefused('')
    setRefused(await change(t, fields))
  }
  const row = (t: Row, bits: ReturnType<typeof line>) => (
    <TaskRow
      key={t.id}
      t={t}
      to={`/tasks/${t.id}${search}`}
      bits={bits}
      on={t.id === id}
      done={t.state === 'done'}
      added={t.id === added}
      onRing={() => void tap(t, { done: t.state !== 'done' })}
    />
  )

  const emptyRange = (view === 'week' || view === 'soon') && !first
  let listed
  if (view === 'done') {
    // The days the tasks shown were done, the newest first, as the order of the done has them.
    const days: [string, Row[]][] = []
    for (const t of shown) {
      const date = clock(t.done_at!, now)[0]
      if (days.at(-1)?.[0] === date) days.at(-1)![1].push(t)
      else days.push([date, [t]])
    }
    listed = !done.list ? null : shown.length === 0 ? (
      <div className="empty">
        <b>Nothing done yet.</b>A task marked done shows here, by the day it was done.
      </div>
    ) : (
      <>
        {days.map(([date, ts]) => (
          <section key={date} data-day={date}>
            <h2 className="tgrp">{dayName(date, now)}</h2>
            <div className="list">{ts.map((t) => row(t, [!area && project(t, areas), `done ${clock(t.done_at!, now)[1]}`].filter(Boolean)))}</div>
          </section>
        ))}
        <ListEnd shown={done.list.tasks.length} total={done.list.total} what="done" more={done.more} />
      </>
    )
  } else if (!groups) listed = null
  else if (emptyRange)
    listed = (
      <div className="empty">
        <b>{view === 'week' ? 'Nothing else planned this week.' : 'Nothing planned for this period.'}</b>
        <Link to={to('agenda')}>View Agenda</Link>
      </div>
    )
  else if (!first && view === 'later')
    listed = (
      <div className="empty">
        <b>Nothing saved for later.</b>
      </div>
    )
  else
    listed = keys.map((g) =>
      groups[g].length > 0 ? (
        <section key={g} data-group={g}>
          <h2 className="tgrp">
            {groupNames[g]} <Count>{groups[g].length}</Count>
          </h2>
          <div className="list">{groups[g].map((t) => row(t, line(t, g, now, areas, !!area)))}</div>
        </section>
      ) : (
        g === 'today' && (
          <section key={g} data-group={g}>
            <h2 className="tgrp">{groupNames[g]}</h2>
            <div className="empty">
              <b>Nothing planned for today.</b>
              <Link to={to('later')}>Pick one from Later</Link>
            </div>
          </section>
        )
      ),
    )

  const hint = about(view, now)
  const select = (
    <select
      className="task-area"
      aria-label="Area"
      value={area}
      onChange={(e) =>
        setParams(
          Object.entries({ view: daybook ? '' : view, area: e.target.value }).filter(([, x]) => x),
          { replace: true },
        )
      }
    >
      <option value="">All areas</option>
      {areas
        .filter((a) => !a.archived || a.slug === area)
        .map((a) => (
          <option key={a.slug} value={a.slug}>
            {a.name}
          </option>
        ))}
    </select>
  )

  const isDone = opened.task?.state === 'done'
  const wrongState = isDone !== (view === 'done')
  const filtered = !narrow && list && !daybook && view !== 'done'
  const outside = !opened.task?.trashed_at && (wrongState || filtered) && !shown.some((t) => t.id === id)
  const matchView = (changed: boolean) => {
    if (!changed && wrongState) void navigate(to(isDone ? 'done' : 'agenda', id), { replace: true })
    else if (!narrow) void navigate(to(view, first), { replace: true })
  }
  const task = opened.task ? (
    <TaskView
      key={opened.task.id}
      task={opened.task}
      now={now}
      areas={areas}
      onChange={(f) => change(opened.task!, f)}
      onOutsideView={outside ? matchView : undefined}
      onTrash={() => trash(opened.task!)}
      onRestore={() => restore(opened.task!)}
    />
  ) : (
    opened.failed && (
      <p role="alert" className="err">
        {opened.failed}
      </p>
    )
  )
  const addLine = (daybook || view === 'today' || view === 'later') && (
    <AddLine
      key={view}
      placeholder={`Add a task${daybook ? '' : view === 'today' ? ' for today' : ` to ${label}`}${area && `, in ${nameOf(areas, area)}`}`}
      fields={{ ...(view === 'today' && { planned_from: now.date }), ...(view === 'later' && { list: 'someday' }), ...(area && { area }) }}
      onAdded={(t) => {
        took(t)
        setAdded(t.id)
        // On desktop the task added opens beside the list; the line keeps the focus for the next.
        if (!narrow) void navigate(`/tasks/${t.id}${search}`, { state: back })
      }}
    />
  )
  const notice = (refused || done.failed || failed) && (
    <p role="alert" className="err">
      {refused || done.failed || failed}
    </p>
  )
  const dateLabel = at(now.date).toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' })
  // The task keeps its place in the page on a phone and on desktop, so turning a phone never ends an edit.
  return (
    <div className={'daily tasks' + (daybook ? ' daybook' : '') + (alone ? ' single' : '')}>
      {alone ? (
        <div className="crumb">
          <Link className="daily-back" to={'/tasks' + search}>
            {angle} {daybook ? 'Agenda' : 'Tasks'}
          </Link>
        </div>
      ) : (
        <>
          <Masthead
            title={daybook ? 'Agenda' : 'Tasks'}
            label={
              <>
                {dateBook}
                {dateLabel}
              </>
            }
            deck={
              daybook ? (
                <>
                  {calendar && (
                    <Link state={back} to={'/calendar/new?day=' + now.date + (area ? '&area=' + encodeURIComponent(area) : '')}>
                      <AddIcon /> New event
                    </Link>
                  )}
                  <Link to={to('today')}>Today’s tasks {angle}</Link>
                </>
              ) : (
                <>
                  <span>{open.length} open</span>
                  <span>{open.filter((t) => t.state === 'unsorted').length} to sort</span>
                  <span>{open.filter((t) => t.deadline && t.deadline < now.date).length} overdue</span>
                </>
              )
            }
          />
          <div className="task-bar">
            <TaskViews
              current={view}
              items={views.map(([v, label, keys]) => ({
                view: v, label, to: to(v),
                count: v === 'agenda' ? open.length : keys.reduce((sum, g) => sum + (groups?.[g].length ?? 0), 0),
              }))}
            />
            <div className="page-head">
              {select}
              <Link className="btn sm" to="/tasks/trashed" state={back} aria-label="Trashed" title="Trashed">
                <TrashIcon />
                {!narrow && 'Trashed'}
              </Link>
            </div>
          </div>
        </>
      )}
      <div className={'daily-columns' + (daybook && id ? ' picked' : '')}>
        {!alone &&
          (daybook ? (
            <Agenda
              {...{ calendar, area, areas, now, open, search, addLine, added }}
              alert={notice}
              selected={id}
              toggle={(t) => void tap(t, { done: true })}
            />
          ) : (
            <div className="todo-rack">
              {hint && <p className="sub">{hint}</p>}
              {addLine}
              {notice}
              {listed}
            </div>
          ))}
        {id && (
          <div className="daily-reader" key={id}>
            {daybook && !narrow && (
              <Link className="return-agenda" to={'/tasks' + search} replace>
                {angle} Back to Agenda
              </Link>
            )}
            {task}
          </div>
        )}
      </div>
    </div>
  )
}
