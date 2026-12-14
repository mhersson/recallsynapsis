import { Fragment, useEffect, useId, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router'
import { useAreas } from '../../api/areas.ts'
import { api, message, useGet } from '../../api/client.ts'
import { day } from '../../components/dates.ts'
import Dialog from '../../components/Dialog.tsx'
import Field from '../../components/Field.tsx'
import PageHead from '../../components/PageHead.tsx'
import Switch from '../../components/Switch.tsx'
import { useClose } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { useUnsaved } from '../../components/useUnsaved.tsx'
import { address, eventPath, type Full, type Kept, type Now, type Page } from './api.ts'
import { lower, rule } from './words.ts'

// What the form holds: the start and the end as a date and a time each, the times kept while All day hides them, and how
// a series ends, on a date or after a number of times, or never as ''.
type Fields = {
  title: string
  all_day: boolean
  start_date: string
  start_time: string
  end_date: string
  end_time: string
  repeats: string
  ending: string
  until: string
  times: string
  area: string
  where: string
  description: string
}

// The instant of a date and a time, worked on as UTC so no zone moves it, or NaN while the date is empty or half typed.
const instant = (date: string, time: string) => Date.parse(`${date}T${time || '00:00'}Z`)

// The date and the time ms after date and time, or none while the date is empty or half typed.
function shifted(date: string, time: string, ms: number) {
  const at = instant(date, time) + ms
  return Number.isFinite(at) ? new Date(at).toISOString().slice(0, 16).split('T') : undefined
}

// A new event: on the server's today at the next whole hour, but its last hour late in the day, an hour long, in the
// personal area, whose slug its fixed name makes.
function fresh(now: Now): Fields {
  const start_date = now.date
  const start_time = `${String(Math.min(Number(now.time.slice(0, 2)) + 1, 23)).padStart(2, '0')}:00`
  const [end_date, end_time] = shifted(start_date, start_time, 36e5)!
  return { title: '', all_day: false, start_date, start_time, end_date, end_time, repeats: '', ending: '', until: '', times: '', area: 'personal', where: '', description: '' }
}

// The event e as the form holds it; one that lasts all day has a new event's times, for when All day is switched off.
function fieldsOf(e: Full): Fields {
  const f = fresh(e.now)
  const [start_date, start_time = f.start_time] = e.starts.split('T')
  const [end_date, end_time = f.end_time] = e.ends.split('T')
  const { title, all_day, repeats, until, area, where, description } = e
  return { title, all_day, start_date, start_time, end_date, end_time, repeats, ending: until ? 'until' : e.times ? 'times' : '', until, times: e.times ? String(e.times) : '', area, where, description }
}

// What the server keeps of f: a text without the space around it, times only while it has them, and the end of a series
// only while it repeats.
function wire(f: Fields) {
  const at = (date: string, time: string) => (f.all_day ? date : `${date}T${time}`)
  return {
    title: f.title.trim(),
    starts: at(f.start_date, f.start_time),
    ends: at(f.end_date, f.end_time),
    repeats: f.repeats,
    until: f.repeats && f.ending === 'until' ? f.until : '',
    times: f.repeats && f.ending === 'times' ? Number(f.times) : 0,
    area: f.area,
    where: f.where.trim(),
    description: f.description.trim(),
  }
}

// The fields of f that differ from start, as the server keeps them.
function differ(f: Fields, start: Fields) {
  const was: Record<string, unknown> = wire(start)
  return Object.fromEntries(Object.entries(wire(f)).filter(([k, v]) => v !== was[k]))
}

const RULES = [
  ['', 'Does not repeat'],
  ['daily', 'Every day'],
  ['weekly', 'Every week'],
  ['monthly', 'Every month'],
  ['yearly', 'Every year'],
]

// What is entered, f, what the editing began from, start, and the instant of the last start that parsed, from.
type Entry = { start: Fields; f: Fields; from: number }

const entryOf = (given: Fields): Entry => ({ start: given, f: given, from: instant(given.start_date, given.start_time) })

type FormProps = { initial: Fields; frame: (form: ReactNode) => ReactNode; zone: string; of: string; one?: Full; onSaved: (e: Full) => void; onCancel: () => void }

// Makes an event, or changes the one at the path of, sending only what differs from where the editing began. one is the
// day of a series the form changes alone, which keeps its series' project and rule. What is entered is its owner's.
function EventForm({ initial, frame, zone, of, one, onSaved, onCancel }: FormProps) {
  // Keep the draft, pending save and navigation guard above the dialog/page that changes at the breakpoint.
  const [entry, setEntry] = useState(() => entryOf(initial))
  const narrow = useNarrow()
  const ids = { start: useId(), end: useId(), ending: useId() }
  const { start, f } = entry
  const [refused, setRefused] = useState('')
  const [sending, setSending] = useState(false)
  // An archived project is offered only to the event that is in it.
  const areas = useAreas(true).filter((a) => !a.archived || a.slug === start.area)
  const change = differ(f, start)
  // The way out of a Cancel or a save, taken once the question before leaving is disarmed, so neither asks it.
  const [out, setOut] = useState<{ go: () => void }>()
  const leaving = useUnsaved(!out && Object.keys(change).length > 0, 'the event')
  useEffect(() => {
    out?.go()
  }, [out])

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (of && Object.keys(change).length === 0) return onCancel()
    setRefused('')
    setSending(true)
    // A new event sends what it holds; the server takes an empty text and no end of a series as none.
    const body = of ? change : Object.fromEntries(Object.entries(wire(f)).filter(([, v]) => v !== '' && v !== 0))
    try {
      const saved = await api<Full>(of ? 'PATCH' : 'POST', of || '/calendar', body)
      return setOut({ go: () => onSaved(saved) })
    } catch (err) {
      setRefused(message(err))
    }
    setSending(false)
  }

  const set = (p: Partial<Fields>) => setEntry({ ...entry, f: { ...f, ...p } })
  // Moving the start moves the end with it, so the event keeps its length, as far as the last start that parsed: a date
  // field gives '' on the way to the next date.
  function move(p: Partial<Fields>) {
    const next = { ...f, ...p }
    const from = instant(next.start_date, next.start_time)
    if (!Number.isFinite(from)) return setEntry({ ...entry, f: next })
    const ends = shifted(f.end_date, f.end_time, from - entry.from)
    if (ends) [next.end_date, next.end_time] = ends
    setEntry({ start, f: next, from })
  }
  const when = (k: 'start' | 'end', label: string, to: (p: Partial<Fields>) => void) => (
    <div className="field">
      <label id={ids[k] + 'l'} htmlFor={ids[k]}>
        {label}
      </label>
      <div className="evf-at">
        <input id={ids[k]} name={`${k}_date`} type="date" required value={f[`${k}_date`]} onChange={(e) => to({ [`${k}_date`]: e.target.value })} />
        {!f.all_day && <input name={`${k}_time`} type="time" aria-labelledby={ids[k] + 'l'} required value={f[`${k}_time`]} onChange={(e) => to({ [`${k}_time`]: e.target.value })} />}
      </div>
    </div>
  )
  const save = (
    <button className="btn primary" disabled={sending}>
      Save
    </button>
  )
  const form = (
    <form className="evf-form" onSubmit={(e) => void submit(e)}>
      <Field label="Title">
        <input name="title" autoFocus autoComplete="off" placeholder="What it is" value={f.title} onChange={(e) => set({ title: e.target.value })} />
      </Field>
      <label className="evf-switch">
        All day
        <Switch name="all_day" on={f.all_day} onChange={(all_day) => set({ all_day })} />
      </label>
      <div className="evf-two">
        {when('start', 'Starts', move)}
        {when('end', 'Ends', set)}
      </div>
      {!f.all_day && <p className="note evf-note">Times are in {zone}, the server's time zone.</p>}
      {one ? (
        <p className="note evf-note evf-one">
          Repeats {lower(rule(one))}. What is saved here changes {day(one.starts.slice(0, 10))} alone.
        </p>
      ) : (
        <>
          <div className="evf-two">
            <Field label="Repeats">
              <select name="repeats" value={f.repeats} onChange={(e) => set({ repeats: e.target.value })}>
                {RULES.map(([v, label]) => (
                  <option key={v} value={v}>
                    {label}
                  </option>
                ))}
              </select>
            </Field>
            {f.repeats && (
              <div className="field">
                <label id={ids.ending + 'l'} htmlFor={ids.ending}>
                  Repeating ends
                </label>
                <div className="evf-at">
                  <select id={ids.ending} name="ending" value={f.ending} onChange={(e) => set({ ending: e.target.value })}>
                    <option value="">Never</option>
                    <option value="until">On a date</option>
                    <option value="times">After a number of times</option>
                  </select>
                  {/* Each takes the focus as it comes, as it is what is filled in next. */}
                  {f.ending === 'until' && <input name="until" type="date" aria-labelledby={ids.ending + 'l'} autoFocus required value={f.until} onChange={(e) => set({ until: e.target.value })} />}
                  {f.ending === 'times' && (
                    <>
                      <input name="times" type="number" className="evf-times" aria-labelledby={ids.ending + 'l'} autoFocus required min={1} value={f.times} onChange={(e) => set({ times: e.target.value })} />
                      <span>times</span>
                    </>
                  )}
                </div>
              </div>
            )}
          </div>
          <Field label="Project">
            <select name="area" value={f.area} onChange={(e) => set({ area: e.target.value })}>
              {areas.map((a) => (
                <option key={a.slug} value={a.slug}>
                  {a.name}
                </option>
              ))}
            </select>
          </Field>
        </>
      )}
      <Field label="Where">
        <input name="where" autoComplete="off" placeholder="A place, if it has one" value={f.where} onChange={(e) => set({ where: e.target.value })} />
      </Field>
      <Field label="Description" hint="Markdown">
        <textarea name="description" className="ta" value={f.description} onChange={(e) => set({ description: e.target.value })} />
      </Field>
      {refused && (
        <p role="alert" className="err">
          {refused}
        </p>
      )}
      {/* Save is last on desktop and first on a phone in the DOM too, so the focus moves in the order shown. */}
      <div className={narrow ? 'acts stack' : 'acts end'}>
        {narrow && save}
        <button type="button" className="btn" onClick={() => setOut({ go: onCancel })}>
          Cancel
        </button>
        {!narrow && save}
      </div>
    </form>
  )
  // Reopen a pending question after the new frame, so it keeps focus above the desktop dialog.
  return (
    <Fragment key={narrow ? 'page' : 'dialog'}>
      {frame(form)}
      {leaving}
    </Fragment>
  )
}

// The form at an address of its own: /calendar/new makes an event, and /calendar/ID/edit changes the event ID whole, or
// its day ?occurrence= alone unless ?series= asks for its series. The rest of the address is the calendar's. On desktop it
// is in the shell's dialog over the calendar, and on a phone a page. It takes the read's place and leaves its own for it:
// Cancel for the event as it was read, or the calendar, and Save for the event as the server answered it.
export default function Editor({ id, onChanged }: { id?: number; onChanged: () => void }) {
  const narrow = useNarrow()
  const navigate = useNavigate()
  const kept = { back: (useLocation().state as Kept | null)?.back }
  const [params] = useSearchParams()
  const occurrence = params.get('occurrence') ?? ''
  const one = params.has('series') ? '' : occurrence
  const rest = new URLSearchParams(params)
  rest.delete('occurrence')
  rest.delete('series')
  const at = (path: string, day: string) => address(path, new URLSearchParams([...rest, ...(day ? [['occurrence', day]] : [])]))
  const calendar = at('/calendar', '')
  const close = useClose(calendar)
  const of = id ? eventPath(id, one) : ''
  const event = useGet<Full>(of)
  const list = useGet<Page>(id ? '' : '/calendar')
  const now = id ? event.got?.now : list.got?.now
  const failed = event.failed || list.failed
  const cancel = id ? () => void navigate(at(`/calendar/${id}`, occurrence), { replace: true, state: kept }) : close
  // A series, read with no day, opens on the day its next names, so only the answer of one day or of an event that does
  // not repeat is what its read shows.
  const saved = (e: Full) => {
    onChanged()
    const shown: Kept = { ...kept, shown: one || !e.repeats ? e : undefined }
    void navigate(at(`/calendar/${e.id}`, one), { replace: true, state: shown })
  }
  const alert = failed && (
    <p role="alert" className="err">
      {failed}
    </p>
  )
  // Escape leaves through the unsaved question, while an explicit Cancel disarms it.
  const frame = (form: ReactNode) => narrow ? (
    <div className="page narrow">
      <div className="crumb">
        <Link to={calendar}>Calendar</Link> /
      </div>
      {!id && <PageHead title="New event" />}
      {alert}
      {form}
    </div>
  ) : (
    <Dialog title={id ? 'Edit the event' : 'New event'} className="evf" onClose={cancel}>
      {alert}
      {form || (
        <div className="acts">
          <button className="btn" onClick={cancel}>
            Cancel
          </button>
        </div>
      )}
    </Dialog>
  )
  if (!now) return failed || narrow ? frame(null) : null
  return (
    <EventForm
      initial={event.got ? fieldsOf(event.got) : fresh(now)}
      frame={frame}
      zone={now.timezone}
      of={of}
      one={one ? event.got : undefined}
      onSaved={saved}
      onCancel={cancel}
    />
  )
}
