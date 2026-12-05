import { Link, useSearchParams } from 'react-router'
import { useAreas } from '../../api/areas.ts'
import { stamp } from '../../components/dates.ts'
import Dialog from '../../components/Dialog.tsx'
import { from } from '../../components/history.ts'
import { LinkRow } from '../../components/Links.tsx'
import { Markdown } from '../../components/Markdown.tsx'
import Section from '../../components/Section.tsx'
import { useClose } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { useEvent, type Full } from './api.ts'
import { hours, rule, when } from './words.ts'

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
// names one day of a series, and the rest of the address is the calendar's, which the way back opens as it was.
export default function Event({ id }: { id: number }) {
  const narrow = useNarrow()
  const [params] = useSearchParams()
  const occurrence = params.get('occurrence') ?? ''
  const rest = new URLSearchParams(params)
  rest.delete('occurrence')
  const calendar = `/calendar${String(rest) && `?${rest}`}`
  const close = useClose(calendar)
  const { event: e, failed } = useEvent(id, occurrence)
  const alert = failed && (
    <p role="alert" className="err">
      {failed}
    </p>
  )
  if (narrow)
    return (
      <div className="page narrow ev">
        <div className="crumb">
          <Link to={calendar}>Calendar</Link> /
        </div>
        {e && (
          <div className="page-head">
            <h1>{e.title}</h1>
          </div>
        )}
        {alert}
        {e && <Read e={e} />}
      </div>
    )
  return (
    (e || failed) && (
      <Dialog title={e?.title ?? 'Event'} className="wide ev" onClose={close}>
        {alert}
        {e && <Read e={e} />}
        <div className="acts">
          <button className="btn" onClick={close}>
            Close
          </button>
        </div>
      </Dialog>
    )
  )
}
