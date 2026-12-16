import { useRef, useState, type FormEvent } from 'react'
import { api, message } from '../../api/client.ts'
import { useAreas } from '../../api/areas.ts'
import Seg from '../../components/Seg.tsx'
import { useModules } from '../../session.ts'
import type { Named, Seed } from '../registry.ts'
import { kinds, stateOf, type Note } from './api.ts'
import MadeNotice from './MadeNotice.tsx'
import './Capture.css'

type Props = { area?: number; seed?: Seed; dialog?: boolean; onClose: () => void }

// The value of Goes to while where a capture goes is not known; no slug is empty or holds a space.
const unknown = ' '

// A note made, as a link names it: by its title, or the first line of its text when it has none, as a capture has.
const named = (n: Note): Named => ({ ref: n.ref, kind: n.kind, state: stateOf(n), title: n.title || n.excerpt.split('\n', 1)[0] })

// Saves a thought to the inbox, or files it in the area chosen. Opened from a project's page, that project is chosen. A
// kind another module adds goes to an area, the personal area unless another is chosen, and shows what it asks for more.
// Opened with a seed, it starts with the seed's kind and area, and with the text of the kind chosen until the text is
// edited; once saved, it shows what it made and the way to it in place of closing.
export default function Capture({ area, seed, dialog, onClose }: Props) {
  const areas = useAreas()
  const added = useModules().flatMap((m) => m.capture ?? [])
  const [kind, setKind] = useState(() => (seed && [...kinds.map(([k]) => k), ...added.map((k) => k.name)].includes(seed.kind) ? seed.kind : 'note'))
  // What was typed; undefined while the text is the seed's.
  const [typed, setTyped] = useState<string>()
  const body = typed ?? (seed ? (seed.text[kind] ?? seed.text.note ?? '') : '')
  const other = added.find((k) => k.name === kind)
  const [more, setMore] = useState<Record<string, string>>({})
  // The slug of the area chosen, '' for the inbox. Until a choice is made, it is the area the seed or the page asks for,
  // the page's project or the inbox, and null while that is not known: as the areas load, or when the seed's project is
  // not among them, which leaves the choice to the person. Nothing is sent while it is null, so nothing is filed where
  // it was not asked to go.
  const [chosen, setChosen] = useState<string>()
  const wanted = seed?.area
    ? (areas.find((a) => a.slug === seed.area)?.slug ?? null)
    : area && !areas.length
      ? null
      : (areas.find((a) => a.id === area && a.kind === 'project')?.slug ?? '')
  const picked = chosen ?? wanted
  const to = picked === null ? null : other && !picked ? (areas.find((a) => a.kind === 'personal')?.slug ?? '') : picked
  const [sending, setSending] = useState(false)
  const [refused, setRefused] = useState('')
  const [made, setMade] = useState<Named>()
  // Set from the first press until the answer, so a second press, before the button is disabled, sends nothing.
  const busy = useRef(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (busy.current || to === null) return
    busy.current = true
    setRefused('')
    setSending(true)
    const text = body.trim()
    try {
      const saved = other
        ? await other.save(text, to, more)
        : await api<Note>('POST', '/notes', to ? { body: text, kind, area: to } : { body: text, kind, inbox: true }).then(named)
      if (seed) setMade(saved)
      else onClose()
    } catch (err) {
      setRefused(message(err))
      setSending(false)
      busy.current = false
    }
  }

  if (made)
    return (
      <div className="capture">
        <MadeNotice made={made} replace={!dialog} onOpen={dialog ? onClose : undefined}>
          It keeps where it came from.
        </MadeNotice>
        <div className="acts">
          <span className="spacer" />
          <button type="button" className="btn" autoFocus onClick={onClose}>
            Close
          </button>
        </div>
      </div>
    )

  const goes = (
    <select aria-label="Goes to" value={to ?? unknown} onChange={(e) => setChosen(e.target.value)}>
      {to === null && (
        <option value={unknown} disabled>
          Choose where it goes
        </option>
      )}
      {!other && <option value="">Inbox</option>}
      {areas.map((a) => (
        <option key={a.id} value={a.slug}>
          {a.name}
        </option>
      ))}
    </select>
  )
  const pick = <Seg label="Kind" options={[...kinds, ...added.map((k): [string, string] => [k.name, k.label])]} value={kind} onChange={setKind} />
  const asked = other && <other.more value={more} onChange={setMore} />
  const save = (
    <button className="btn primary" disabled={sending || !body.trim() || to === null}>
      Capture
    </button>
  )
  return (
    <form className="capture" onSubmit={(e) => void submit(e)}>
      <textarea aria-label="Text" placeholder="Capture a thought" autoFocus value={body} onChange={(e) => setTyped(e.target.value)} />
      {refused && (
        <p role="alert" className="err">
          {refused}
        </p>
      )}
      {dialog ? (
        <>
          {asked}
          <div className="acts">
            {goes}
            {pick}
            <span className="spacer" />
            <button type="button" className="btn" onClick={onClose}>
              Cancel
            </button>
            {save}
          </div>
        </>
      ) : (
        <>
          <div className="field">
            <span className="label">Goes to</span>
            {goes}
          </div>
          <div className="field">
            <span className="label">Kind</span>
            {pick}
          </div>
          {asked}
          <div className="acts stack">
            {seed && <button type="button" className="btn" onClick={onClose}>Cancel</button>}
            {save}
          </div>
        </>
      )}
    </form>
  )
}
