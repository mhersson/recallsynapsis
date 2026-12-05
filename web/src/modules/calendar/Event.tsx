import { Link, useSearchParams } from 'react-router'
import { useAreas } from '../../api/areas.ts'
import { add, at, day, period, stamp } from '../../components/dates.ts'
import Dialog from '../../components/Dialog.tsx'
import { from } from '../../components/history.ts'
import { LinkRow } from '../../components/Links.tsx'
import { Markdown } from '../../components/Markdown.tsx'
import Section from '../../components/Section.tsx'
import { useClose } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { useEvent, type Full } from './api.ts'

// A date in words, as en-GB writes it with the parts asked for: Tuesday, 9 December or 30 June 2027.
const words = (date: string, parts: Intl.DateTimeFormatOptions) => at(date).toLocaleDateString('en-GB', { ...parts, timeZone: 'UTC' })

const ordinal = (n: number) => n + (n > 3 && n < 21 ? 'th' : ({ 1: 'st', 2: 'nd', 3: 'rd' }[n % 10] ?? 'th'))

// The times of what has a time, with the day of its start unless it is the day on: 17:00 to 18:00, or 19:00 to Fri 1 Jan,
// 01:00 past midnight. One that ends at 00:00 ends on the day it starts.
function hours(starts: string, ends: string, on: string) {
  const [[sd, st], [ed, et]] = [starts.split('T'), ends.split('T')]
  return `${sd === on ? '' : `${day(sd)}, `}${st} to ${ed === sd || ends === `${add(sd, 1)}T00:00` ? et : `${day(ed)}, ${et}`}`
}

// When the event is: Thu 3 Dec, 17:30 to 20:00, or Fri-Sun 4-6 Dec, all day.
const when = (e: Full) => (e.all_day ? `${period(e.starts, e.ends)}, all day` : `${day(e.starts.slice(0, 10))}, ${hours(e.starts, e.ends, e.starts.slice(0, 10))}`)

// How its series repeats, from the day it has in its series, which a day moved keeps: Every week on Tuesday, 10 times.
function rule(e: Full) {
  const every = {
    daily: 'Every day',
    weekly: `Every week on ${words(e.occurrence, { weekday: 'long' })}`,
    monthly: `Every month on the ${ordinal(at(e.occurrence).getUTCDate())}`,
    yearly: `Every year on ${words(e.occurrence, { day: 'numeric', month: 'long' })}`,
  }[e.repeats]
  return every + (e.until ? `, until ${words(e.until, { day: 'numeric', month: 'long', year: 'numeric' })}` : e.times ? `, ${e.times} ${e.times === 1 ? 'time' : 'times'}` : '')
}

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
