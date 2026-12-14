import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useGet } from '../../api/client.ts'
import type { Area, Linked } from '../../api/types.ts'
import { MONTHS, at } from '../../components/dates.ts'
import Count from '../../components/Count.tsx'
import Dialog from '../../components/Dialog.tsx'
import { angle as chevron, dateBook } from '../../components/glyphs.tsx'
import { AddIcon, EditIcon, HistoryIcon, Icon, LinkIcon, SearchIcon } from '../../components/icons.tsx'
import { Markdown, MarkdownInline } from '../../components/Markdown.tsx'
import { plain, web } from '../../components/markdown.ts'
import { back } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { fieldsOf, pathOf, useDecision, useDecisions, type Full, type Wording } from './api.ts'
import DecisionForm from './Form.tsx'
import { History, Reading, Source } from './Decision.tsx'
import EditDialog from '../../components/EditDialog.tsx'
import { useItem } from '../../session.ts'
import './Decisions.css'

// The number of the project's decisions that stand.
export function Standing({ area }: { area: Area }) {
  const { got } = useDecisions(area.slug)
  return <Count>{got?.decisions.filter((d) => d.state === 'stands').length ?? 0}</Count>
}

const open = (
  <Icon>
    <path d="M6 3H3v10h10v-3M9 2.5h4.5V7M7 9l6.5-6.5" />
  </Icon>
)
const note = (
  <Icon>
    <path d="M3 1.5h7l3 3v10H3ZM9 2v4h4M6 9h4M6 11.5h3" />
  </Icon>
)
const gem = (
  <Icon>
    <path d="M8 1.4 14.6 8 8 14.6 1.4 8ZM6 8l2-2 2 2-2 2Z" />
  </Icon>
)
const task = (
  <Icon>
    <circle r="6.4" cx="8" cy="8" />
    <path d="m5.25 8 2 2 3.5-4" />
  </Icon>
)
const code = (id: number) => 'D-' + String(id).padStart(2, '0')
const date = (s: string) => {
  const d = at(s)
  return d.getUTCDate() + ' ' + MONTHS[d.getUTCMonth()] + ' ' + d.getUTCFullYear()
}
export function AddDecision({ area }: { area: Area }) {
  return (
    !area.archived && (
      <Link className="btn primary kadd" to={'/decisions/new?' + new URLSearchParams({ area: area.slug })} state={back}>
        <AddIcon /> Add a decision
      </Link>
    )
  )
}

export default function Decisions({ area }: { area: Area }) {
  const narrow = useNarrow()
  const [params, setParams] = useSearchParams()
  const [editing, setEditing] = useState<Full>()
  const [query, setQuery] = useState('')
  const filter = params.get('state')
  const state = filter === 'replaced' || filter === 'all' ? filter : 'stands'
  const list = useRef<HTMLDivElement>(null)
  const restoreRow = useRef<number | undefined>(undefined)
  const { got, failed } = useDecisions(area.slug)
  const all = got?.decisions ?? []
  const standing = all.filter((d) => d.state === 'stands').length
  const q = query.trim().toLowerCase()
  const shown = all.filter((d) => (state === 'all' || d.state === state) && [code(d.id), d.decision, d.source, d.why].join(' ').toLowerCase().includes(q))
  const selected = shown.find((d) => d.id === Number(params.get('selected')))
  const active = selected ?? (narrow ? undefined : shown[0])
  const inspecting = !!active && narrow
  function select(id?: number, filter: string = state) {
    const next = new URLSearchParams(params)
    if (filter === 'stands') next.delete('state')
    else next.set('state', filter)
    if (id) next.set('selected', String(id))
    else next.delete('selected')
    setParams(next, { replace: !narrow || !!selected })
  }
  function inspect(ref: string) {
    const d = all.find((r) => r.ref === ref)
    if (!d) return
    setQuery('')
    select(d.id, d.state)
  }
  useEffect(() => {
    if (!narrow && active) list.current?.querySelector('[aria-current="true"]')?.scrollIntoView?.({ block: 'nearest' })
    if (narrow && !active && restoreRow.current) {
      list.current?.querySelector<HTMLButtonElement>('[data-row="' + restoreRow.current + '"]')?.focus()
      restoreRow.current = undefined
    }
  }, [active, narrow])
  const backToList = () => {
    restoreRow.current = active?.id
    select()
  }
  return (
    <>
      {failed && (
        <p className="err" role="alert">
          {failed}
        </p>
      )}
      <div className={'signal-desk decisions' + (inspecting ? ' reading' : '')}>
        <div className="decision-log">
          <div className="log-tools">
            <label>
              <SearchIcon />
              <input type="search" aria-label="Find a decision" placeholder="Find a decision" value={query} onChange={(e) => setQuery(e.target.value)} />
            </label>
            <select aria-label="Filter decisions" value={state} onChange={(e) => select(undefined, e.target.value)}>
              <option value="stands">Standing ({standing})</option>
              <option value="replaced">Replaced ({all.length - standing})</option>
              <option value="all">All ({all.length})</option>
            </select>
          </div>
          <div className="log-rows" ref={list} role="group" aria-label="Decisions">
            {shown.map((d, i) => (
              <button
                type="button"
                className={'log-row ' + d.state}
                data-row={d.id}
                key={d.ref}
                onClick={() => select(d.id)}
                aria-current={d === active || undefined}
                onKeyDown={(e) => {
                  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) return
                  e.preventDefault()
                  const index = e.key === 'Home' ? 0 : e.key === 'End' ? shown.length - 1 : i + (e.key === 'ArrowDown' ? 1 : -1)
                  if (!shown[index]) return
                  list.current?.querySelectorAll('button')[index].focus()
                  if (!narrow) select(shown[index].id)
                }}
              >
                <span className="log-id">
                  {gem} {code(d.id)} <time dateTime={d.decided}>{date(d.decided)}</time>
                </span>
                <span className="log-title">{plain(d.decision)}</span>
                {chevron}
              </button>
            ))}
            {!shown.length && got && (
              <div className="log-empty empty">
                {all.length ? 'No matching decisions' : 'No decisions yet.'}
                {!!all.length && (
                  <button
                    className="btn"
                    onClick={() => {
                      setQuery('')
                      select(undefined, 'all')
                    }}
                  >
                    Clear filters
                  </button>
                )}
              </div>
            )}
          </div>
        </div>
        {active ? (
          <Inspector
            key={active.id}
            id={active.id}
            edit={(d) => {
              select(d.id)
              setEditing(d)
            }}
            inspect={inspect}
            onBack={backToList}
          />
        ) : (
          !narrow &&
          got && (
            <div className="log-empty">
              {gem}
              {all.length ? 'No decision selected' : 'Decisions for this project will appear here.'}
            </div>
          )
        )}
      </div>
      {editing && (
        <EditDialog title="Edit decision" onClose={() => setEditing(undefined)}>
          <DecisionForm
            area={editing.area}
            of={editing}
            start={fieldsOf(editing)}
            decisions={all}
            onCancel={() => setEditing(undefined)}
            onSaved={() => setEditing(undefined)}
          />
        </EditDialog>
      )}
    </>
  )
}

function Inspector({ id, edit, inspect, onBack }: { id: number; edit: (d: Full) => void; inspect: (ref: string) => void; onBack: () => void }) {
  const { decision: d, failed } = useDecision(id)
  const [revision, read] = useState<number>()
  const narrow = useNarrow()
  const region = useRef<HTMLElement>(null)
  useEffect(() => {
    if (narrow) region.current?.focus({ preventScroll: true })
  }, [narrow, d?.id])
  if (!d)
    return (
      <div className="log-empty" role="status">
        {failed || 'Loading decision…'}
        {narrow && (
          <button className="btn" onClick={onBack}>
            Decisions
          </button>
        )}
      </div>
    )
  const related = [...(d.replaced_by ? [{ line: d.replaced_by, label: 'Replaced by' }] : []), ...(d.replaces ? [{ line: d.replaces, label: 'Replaces' }] : [])]
  const standing = d.state === 'stands'
  return (
    <article className="inspect" ref={region} tabIndex={-1} aria-label={'Decision ' + id}>
      {narrow && (
        <button className="return-log" onClick={onBack}>
          {chevron} Decisions
        </button>
      )}
      <header className="reader-tools">
        <span className="reader-code">
          {gem} {code(id)}
        </span>
        <span className={'signal-status ' + d.state}>
          <i />
          {standing ? 'Standing' : 'Replaced'}
        </span>
        <div className="reader-acts">
          <button onClick={() => edit(d)}>
            <EditIcon /> Edit
          </button>
          <button title="Revision history" aria-label="Revision history" onClick={() => read(0)}>
            <HistoryIcon /> <span>History</span>
          </button>
          <Link to={pathOf(d.ref)} state={back} title="Open full decision" aria-label="Open full decision">
            {open}
          </Link>
        </div>
      </header>
      <h2>
        <MarkdownInline text={d.decision} />
      </h2>
      <div className="reader-data">
        <span>
          {dateBook}
          {date(d.decided)}
        </span>
        <button onClick={() => read(0)}>Revision {d.revision}</button>
        <span>via {d.changed_by}</span>
      </div>
      {failed && (
        <p className="err" role="alert">
          {failed}
        </p>
      )}
      <section className="reason">
        <h3>Why</h3>
        <Markdown text={d.why || 'No reason was recorded.'} />
      </section>
      <Origin decision={d} />
      {(!!related.length || !!d.linked_from.length) && (
        <section className="relations">
          <h3>
            Connections <span>{related.length + d.linked_from.length}</span>
          </h3>
          {related.map(({ line, label }) => (
            <button key={line.ref} className="relation prior" onClick={() => inspect(line.ref)}>
              <span className="relation-icon">{gem}</span>
              <span className="rel-label">{label}</span>
              <span className="relation-title">{plain(line.decision)}</span>
              {chevron}
            </button>
          ))}
          {d.linked_from.map((l) => (
            <Related key={l.ref} l={l} />
          ))}
        </section>
      )}
      <footer>
        {standing && (
          <Link to={'/decisions/new?' + new URLSearchParams({ area: d.area, replaces: String(d.id) })} state={back}>
            Replace decision
          </Link>
        )}
        <Link to={pathOf(d.ref)} state={back}>
          Full decision {open}
        </Link>
      </footer>
      {revision !== undefined && (
        <Dialog title="Revision history" className="project-dialog" onClose={() => read(undefined)}>
          {revision ? <Reading d={d} revision={revision} onBack={() => read(0)} /> : <History d={d} onRead={read} />}
          <div className="acts">
            <button className="btn" onClick={() => read(undefined)}>
              Close
            </button>
          </div>
        </Dialog>
      )}
    </article>
  )
}

function Origin({ decision: d }: { decision: Full }) {
  const [expanded, setExpanded] = useState(false)
  const { got, failed } = useGet<Wording>(expanded ? '/knowledge/' + d.id + '/revisions/1' : '')
  const link = !/\s/.test(d.source) && web(d.source)
  return (
    <section className="evidence">
      <details className="origin" onToggle={(e) => setExpanded(e.currentTarget.open)}>
        <summary>
          <span>{link ? <LinkIcon /> : note} Source</span>
          <b>
            {expanded ? 'Hide details' : 'Inspect'} {chevron}
          </b>
        </summary>
        <div className="provenance">
          {failed && (
            <p className="err" role="alert">
              {failed}
            </p>
          )}
          {got && (
            <>
              <div>
                First recorded via {got.by} ·{' '}
                {new Date(got.at).toLocaleString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })}
              </div>
              {got.said && <blockquote>“{got.said}”</blockquote>}
              {got.source !== d.source && (
                <p>
                  Original source <Source text={got.source || 'None'} />
                </p>
              )}
            </>
          )}
        </div>
      </details>
      <p>
        {d.source ? <Source text={d.source} /> : 'No source was recorded.'}
        {link && open}
      </p>
    </section>
  )
}

function Related({ l }: { l: Linked }) {
  const item = useItem()
  const it = l.available ? item(l.ref, l.kind, l.state) : undefined
  const content = (
    <>
      <span className="relation-icon">{l.kind === 'task' ? task : note}</span>
      <span className="rel-label">{l.kind}</span>
      <span className="relation-title">{l.available ? l.title : l.ref + ' (unavailable)'}</span>
    </>
  )
  return it ? (
    <Link className={'relation ' + l.kind} to={it.to} state={back}>
      {content}
      {chevron}
    </Link>
  ) : (
    <div className="relation">{content}</div>
  )
}
