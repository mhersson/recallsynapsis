import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { nameOf, useAreas } from '../../api/areas.ts'
import { RestoreIcon } from '../../components/icons.tsx'
import ListEnd from '../../components/ListEnd.tsx'
import PageHead from '../../components/PageHead.tsx'
import { useClose } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { listedIn, useList, useRead, type Note, type Row } from './api.ts'
import NoteView from './NoteView.tsx'
import { Rows } from './Rows.tsx'
import './Notes.css'

type Filter = { area: string; kind: string; tag: string }

// The Notes list, the idea bank or the archive, with the note open beside it on desktop and as a page of its own on a
// phone. The dropdowns' choice and the note open live in the address, so a reload keeps them.
export default function Notes({ bank = false, archive = false }: { bank?: boolean; archive?: boolean }) {
  const narrow = useNarrow()
  const navigate = useNavigate()
  const id = Number(useParams().id) || undefined
  const [params, setParams] = useSearchParams()
  const filter: Filter = { area: params.get('area') ?? '', kind: bank ? '' : (params.get('kind') ?? ''), tag: params.get('tag') ?? '' }
  const search = params.toString() ? `?${params}` : ''
  const base = archive ? '/archive' : bank ? '/ideas' : '/notes'
  const close = useClose(base + search)
  const areas = useAreas(true)
  // A note open as a page of its own needs no list.
  const alone = narrow && !!id
  const where = archive ? { archived: 'true' } : { inbox: 'false' }
  const asked = new URLSearchParams(Object.entries({ ...where, area: filter.area, kind: bank ? 'idea' : filter.kind, tag: filter.tag }).filter(([, v]) => v)).toString()
  const { list, failed, more, reread } = useList(alone ? '' : asked)
  const tags = useRead<{ tags: { tag: string }[] }>(alone ? '' : `/notes/tags${archive ? '?archived=true' : ''}`).got?.tags ?? []
  const title = archive ? 'Archive' : bank ? 'Idea bank' : 'Notes'
  // The note last restored from the archive here; after it, none opens unasked.
  const [restored, setRestored] = useState<Note>()
  // Notes and the archive on desktop open the newest by naming it in the address, so it stays open whatever the list does
  // meanwhile. The note that left the list here is passed over, as the list may still hold it until it is read again.
  const [gone, setGone] = useState<number>()
  const newest = list?.notes.find((r) => r.id !== gone)?.id
  useEffect(() => {
    if (!narrow && !bank && !restored && !id && newest) void navigate(`${base}/${newest}${search}`, { replace: true })
  }, [narrow, bank, restored, id, newest, base, search, navigate])

  const set = (f: Partial<Filter>) => setParams(Object.entries({ ...filter, ...f }).filter(([, v]) => v), { replace: true })
  const select = (label: string, key: keyof Filter, all: string, options: string[][]) => (
    <select aria-label={label} value={filter[key]} onChange={(e) => set({ [key]: e.target.value })}>
      <option value="">{all}</option>
      {options.map(([v, text]) => (
        <option key={v} value={v}>
          {text}
        </option>
      ))}
    </select>
  )
  const rows = (notes: Row[]) => <Rows notes={notes} areas={areas} to={(r) => `${base}/${r.id}${search}`} open={id} />
  const filtered = !!(filter.area || filter.kind || filter.tag)
  const clear = (
    <button className="btn link" onClick={() => setParams({}, { replace: true })}>
      Clear the filters
    </button>
  )

  let listed
  if (failed)
    listed = (
      <div className="empty" role="alert">
        <b>{failed}</b>
        {filtered && clear}
      </div>
    )
  else if (!list) listed = null
  else if (list.notes.length === 0)
    listed = archive ? (
      <div className="empty">
        <b>{filtered ? 'No archived note or idea matches these filters.' : 'Nothing is archived.'}</b>
        {filtered ? clear : 'Archive a note or an idea that needs no more attention. It waits here, and search still finds it, until you restore it.'}
      </div>
    ) : bank ? (
      <div className="empty">
        <b>{filtered ? 'No idea matches these filters.' : 'No ideas yet.'}</b>
        {filtered ? clear : 'Capture one and choose Idea, or ask an AI client to put a thought in the idea bank.'}
      </div>
    ) : (
      <div className="empty">
        <b>{filtered ? 'No note or idea matches these filters.' : 'Nothing is filed yet.'}</b>
        {filtered ? clear : 'A capture shows here once it is filed from the Inbox.'}
      </div>
    )
  else if (bank)
    listed = [...new Set(list.notes.map((r) => r.area))].map((a) => (
      <section key={a}>
        <h2 className="ghd">{nameOf(areas, a)}</h2>
        {rows(list.notes.filter((r) => r.area === a))}
      </section>
    ))
  else listed = rows(list.notes)

  // A restore on desktop leaves the list as filtered, with none open under its notice: going back could open the note
  // that was open before a row was picked.
  const leave = (n?: Note) => {
    setGone(id)
    setRestored(n)
    if (n && !narrow) void navigate(base + search, { replace: true })
    else close()
  }
  const [to, place] = restored ? listedIn(restored) : []
  const sub = archive ? 'The most recently archived first. Search finds them too.' : bank ? 'Every idea, across the personal area and the projects.' : 'The most recently changed first.'
  // The note keeps its place in the page on a phone and on desktop, so turning a phone never ends an edit.
  return (
    <div className={alone ? 'page narrow' : 'page notes'}>
      {alone ? (
        <div className="crumb">
          <Link to={base + search}>{title}</Link> /
        </div>
      ) : (
        <>
          {narrow && (bank || archive) && (
            <div className="crumb">
              <Link to="/more">More</Link> /
            </div>
          )}
          <PageHead title={title} label="Library" />
          <p className="sub">{sub}</p>
          {restored && (
            <div className="notice">
              <div className="nt">
                <RestoreIcon />
                {restored.title || restored.excerpt} is back in {place}.
              </div>
              <p className="nd">
                It is as it was, with its links, its history and its attachments. <Link to={to!}>Open it</Link>
              </p>
            </div>
          )}
        </>
      )}
      <div className={narrow ? undefined : 'panes'}>
        {!alone && (
          <div>
            <div className="filters">
              {select(
                'Area',
                'area',
                'All areas',
                areas.filter((a) => !a.archived || a.slug === filter.area).map((a) => [a.slug, a.name]),
              )}
              {!bank &&
                select('Kind', 'kind', 'All kinds', [
                  ['note', 'Notes'],
                  ['idea', 'Ideas'],
                ])}
              {select(
                'Tag',
                'tag',
                'Any tag',
                tags.map((t) => [t.tag, `#${t.tag}`]),
              )}
            </div>
            {listed}
            {list && !failed && <ListEnd shown={list.notes.length} total={list.total} what={archive ? 'archived' : 'changed'} more={more} />}
          </div>
        )}
        {id ? (
          <div className={narrow ? undefined : 'box'}>
            <NoteView key={id} id={id} areas={areas} onGone={() => leave()} onRestored={archive ? leave : undefined} onChanged={reread} />
          </div>
        ) : (
          (bank || archive) && !narrow && !!list?.notes.length && <div className="empty">Pick {bank ? 'an idea' : 'one'} to read it here.</div>
        )}
      </div>
    </div>
  )
}
