import { useState } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router'
import { useAreas } from '../../api/areas.ts'
import { api, message } from '../../api/client.ts'
import { stamp } from '../../components/dates.ts'
import Dialog from '../../components/Dialog.tsx'
import { from } from '../../components/history.ts'
import { LinkRow } from '../../components/Links.tsx'
import { Markdown } from '../../components/Markdown.tsx'
import Section from '../../components/Section.tsx'
import { useClose } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { address, useEvent, type Full, type Kept } from './api.ts'
import { hours, lower, rule, when } from './words.ts'

// What the event says of itself under its title: its mark, its project and its last change; when it is, where, how it
// repeats, how a day changed differs and what it overlaps, the first line in the colour of the text and the rest quiet;
// its description, and what links to it.
function Read({ e }: { e: Full }) {
  const project = useAreas(true).find((a) => a.slug === e.area && a.kind === 'project')
  return (
    <div className="ev-read">
      <span className="t2 ev-meta">
        <i className="mk m-event" />
        <span>event</span>
        {project && <span>{project.name}</span>}
        <span>changed {stamp(e.changed_at, e.now)}</span>
        <span>{from(e.changed_by)}</span>
      </span>
      <div className="ev-lines">
        <p>{when(e)}</p>
        {e.where && <p>At {e.where}</p>}
        {e.repeats && <p className="ev-rule">{rule(e)}</p>}
        {e.differs && (
          <p className="ev-differs">
            This one differs from the others, which are {e.series_starts.includes('T') ? `${e.series_starts.slice(11)} to ${e.series_ends.slice(11)}` : 'all day'}.
          </p>
        )}
        {e.overlaps.map((o) => (
          <p key={`${o.ref} ${o.occurrence}`} className="ev-overlap">
            Overlaps {o.title}, {hours(o.starts, o.ends, e.starts.slice(0, 10))}
          </p>
        ))}
      </div>
      {e.description && <Markdown text={e.description} />}
      {e.linked_from.length > 0 && (
        <div className="sects">
          <Section title="Linked from" count={e.linked_from.length} open>
            {e.linked_from.map((l) => (
              <LinkRow key={l.ref} l={l} />
            ))}
          </Section>
        </div>
      )}
    </div>
  )
}

// The event id names, read: in the shell's dialog over the calendar on desktop, and as a page on a phone. ?occurrence=
// names one day of a series, and the rest of the address is the calendar's, which the way back opens as it was. Edit and
// Delete of an event that repeats ask first whether they are of the day it is read on alone, and a delete of one that
// does not asks first too; once the event or its day is deleted, it closes as Close does, and onChanged reads it again.
export default function Event({ id, onChanged }: { id: number; onChanged: () => void }) {
  const narrow = useNarrow()
  const navigate = useNavigate()
  const kept = useLocation().state as Kept | null
  const [params] = useSearchParams()
  const occurrence = params.get('occurrence') ?? ''
  const rest = new URLSearchParams(params)
  rest.delete('occurrence')
  const calendar = address('/calendar', rest)
  const close = useClose(calendar)
  const { event: e, failed } = useEvent(id, occurrence, kept?.shown)
  const [asking, setAsking] = useState<'edit' | 'delete'>()
  const [refused, setRefused] = useState('')
  const alert = (refused || failed) && (
    <p role="alert" className="err">
      {refused || failed}
    </p>
  )
  if (!e)
    return narrow ? (
      <div className="page narrow ev">
        <div className="crumb">
          <Link to={calendar}>Calendar</Link> /
        </div>
        {alert}
      </div>
    ) : (
      failed && (
        <Dialog title="Event" className="wide ev" onClose={close}>
          {alert}
          <div className="acts">
            <button className="btn" onClick={close}>
              Close
            </button>
          </div>
        </Dialog>
      )
    )

  // The form takes the read's place, and keeps its way back.
  const edit = (more: Record<string, string>) =>
    void navigate(address(`/calendar/${id}/edit`, new URLSearchParams([...rest, ...Object.entries(more)])), { replace: true, state: { back: kept?.back } })
  async function remove(day: string) {
    setAsking(undefined)
    setRefused('')
    try {
      await api('DELETE', address(`/calendar/${id}`, new URLSearchParams(day && { occurrence: day })))
      onChanged()
      close()
    } catch (err) {
      setRefused(message(err))
    }
  }

  const acts = (
    <>
      <button className="btn" onClick={() => (e.repeats ? setAsking('edit') : edit({}))}>
        Edit
      </button>
      <button className="btn danger" onClick={() => setAsking('delete')}>
        Delete
      </button>
    </>
  )
  // What keeps comes first, so it has the focus; Escape keeps too.
  const keep = () => setAsking(undefined)
  const deleting = asking === 'delete'
  const question =
    asking &&
    (e.repeats ? (
      <Dialog title={deleting ? 'Delete an event that repeats' : 'Edit an event that repeats'} onClose={keep}>
        <p className="note">
          “{e.title}” repeats {lower(rule(e))}. This one is {when(e)}.{deleting && ' What is deleted cannot be brought back.'}
        </p>
        <div className="acts">
          <button className="btn" onClick={keep}>
            {deleting ? 'Keep it' : 'Cancel'}
          </button>
          <button className={deleting ? 'btn danger' : 'btn'} onClick={() => (deleting ? void remove(e.occurrence) : edit({ occurrence: e.occurrence }))}>
            Only this one
          </button>
          <button className={deleting ? 'btn danger' : 'btn'} onClick={() => (deleting ? void remove('') : edit({ occurrence: e.occurrence, series: '1' }))}>
            All of them
          </button>
        </div>
      </Dialog>
    ) : (
      <Dialog title={`Delete “${e.title}” for good?`} onClose={keep}>
        <p className="note">It is {when(e)}. This cannot be undone.</p>
        <div className="acts">
          <button className="btn" onClick={keep}>
            Keep it
          </button>
          <button className="btn danger" onClick={() => void remove('')}>
            Delete for good
          </button>
        </div>
      </Dialog>
    ))
  if (narrow)
    return (
      <div className="page narrow ev">
        <div className="crumb">
          <Link to={calendar}>Calendar</Link> /
        </div>
        <div className="page-head">
          <h1>{e.title}</h1>
        </div>
        {alert}
        <Read e={e} />
        <div className="acts stack ev-acts ev-foot">{acts}</div>
        {question}
      </div>
    )
  return (
    <>
      <Dialog title={e.title} side={<div className="acts ev-acts">{acts}</div>} className="wide ev" onClose={close}>
        {alert}
        <Read e={e} />
        <div className="acts">
          <button className="btn" onClick={close}>
            Close
          </button>
        </div>
      </Dialog>
      {question}
    </>
  )
}
