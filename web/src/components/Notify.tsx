import { useEffect, useId, useRef, useState } from 'react'
import { api, message } from '../api/client.ts'
import { useStream } from '../api/stream.ts'
import Switch from './Switch.tsx'
import { useNarrow } from './useNarrow.ts'
import './Notify.css'

// A kind of notification: the field of its switch; the field of its value, if it has one, chosen from choices, each a
// number and its words, or else an hour, HH:MM; its words and its quiet line.
export type Kind = { on: string; value?: string; choices?: [number, string][]; words: string; note: string }

type Held = Record<string, boolean | string | number>

// The kinds of notification of one module, at /api/MODULE/notify, which hold for every browser of the caller. A switch
// is sent as it is flipped and then shows what the server answers; a value waits for Save, and stays as entered while
// the rest follows the server. onEntered tells whether a value waits for Save.
export default function Notify({ module, kinds, onEntered }: { module: string; kinds: Kind[]; onEntered: (entered: boolean) => void }) {
  const narrow = useNarrow()
  const id = useId()
  const [held, setHeld] = useState<Held>()
  // Only the values that differ from what the server held as they were entered.
  const [typed, setTyped] = useState<Held>({})
  const [refused, setRefused] = useState('')
  const [saving, setSaving] = useState(false)
  const asked = useRef(0)

  useStream((changes) => {
    if (changes && !changes.some((c) => c.module === module && c.kind === 'notify')) return
    const n = ++asked.current
    api<Held>('GET', `/${module}/notify`).then(
      (k) => {
        if (n !== asked.current) return
        setHeld(k)
        setRefused('')
      },
      (e: unknown) => n === asked.current && setRefused(message(e)),
    )
  })

  const differ = held ? Object.keys(typed).filter((f) => typed[f] !== held[f]) : []
  const entered = differ.length > 0
  useEffect(() => onEntered(entered), [entered, onEntered])

  // A read asked before a change is answered is dropped, so it never shows the server as it was before.
  async function change(f: Held) {
    setRefused('')
    try {
      const k = await api<Held>('PATCH', `/${module}/notify`, f)
      asked.current++
      setHeld(k)
      return true
    } catch (e) {
      setRefused(message(e))
      return false
    }
  }
  async function save() {
    setSaving(true)
    if (await change(Object.fromEntries(differ.map((f) => [f, typed[f]])))) setTyped({})
    setSaving(false)
  }

  const alert = refused && (
    <p role="alert" className="err">
      {refused}
    </p>
  )
  if (!held) return alert
  const enter = (f: string, v: string | number) => {
    const { [f]: _, ...rest } = typed
    setTyped(v === held[f] ? rest : { ...rest, [f]: v })
  }
  const saveButton = (
    // A time field gives no value while it is empty or half typed.
    <button className="btn primary" disabled={saving || differ.some((f) => typed[f] === '')} onClick={() => void save()}>
      Save
    </button>
  )
  return (
    <div className="notify">
      {kinds.map(({ on, value, choices, words, note }) => {
        const shown = value && (typed[value] ?? held[value])
        const dim = held[on] ? undefined : 'off'
        return (
          <div key={on} className="notify-kind">
            <Switch id={id + on} aria-labelledby={id + on + 'w'} on={!!held[on]} onChange={(v) => void change({ [on]: v })} />
            <div>
              <div className="notify-line">
                {/* The words name the switch, and lead to the value where there is one. */}
                <label id={id + on + 'w'} htmlFor={id + (value ?? on)}>
                  {words}
                </label>
                {value &&
                  (choices ? (
                    <select id={id + value} className={dim} value={String(shown)} onChange={(e) => enter(value, Number(e.target.value))}>
                      {choices.map(([n, w]) => (
                        <option key={n} value={n}>
                          {w}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <input id={id + value} type="time" className={dim} value={String(shown)} onChange={(e) => enter(value, e.target.value)} />
                  ))}
              </div>
              <p className="note">{note}</p>
            </div>
          </div>
        )
      })}
      {alert}
      {entered && (
        // Save is last on desktop and first on a phone in the DOM too, so the focus moves in the order shown.
        <div className={narrow ? 'acts stack' : 'acts end'}>
          {narrow && saveButton}
          <button className="btn" onClick={() => setTyped({})}>
            Cancel
          </button>
          {!narrow && saveButton}
        </div>
      )}
    </div>
  )
}
