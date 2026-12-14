import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { nameOf, useAreas } from '../../api/areas.ts'
import { useSearch } from '../../api/useSearch.ts'
import { angle, focusMark, listMark } from '../../components/glyphs.tsx'
import { IdeasIcon, NotesIcon } from './nav.tsx'
import { RestoreIcon, SearchIcon } from '../../components/icons.tsx'
import ListEnd from '../../components/ListEnd.tsx'
import Masthead from '../../components/Masthead.tsx'
import { useClose } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { count, listedIn, useList, useRead, type Note } from './api.ts'
import NoteView from './NoteView.tsx'
import { Rows, type NoteRow } from './Rows.tsx'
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
  const [focused, setFocused] = useState(false)
  const [q, setQ] = useState(params.get('q') ?? '')
  const query = q.trim()
  const base = archive ? '/archive' : bank ? '/ideas' : '/notes'
  const close = useClose(base + search)
  const areas = useAreas(true)
  // A note open as a page of its own needs no list.
  const alone = narrow && !!id
  const where = archive ? { archived: 'true' } : { inbox: 'false' }
  const asked = new URLSearchParams(
    Object.entries({ ...where, area: filter.area, kind: bank ? 'idea' : filter.kind, tag: filter.tag }).filter(([, v]) => v),
  ).toString()
  const { list, failed, more, reread } = useList(alone ? '' : asked)
  const tags = useRead<{ tags: { tag: string }[] }>(alone ? '' : `/notes/tags${archive ? '?archived=true' : ''}`).got?.tags ?? []
  const { result, failed: searchFailed } = useSearch(alone ? '' : query, filter.area)
  const waiting = query && (result?.q !== query || result.area !== filter.area)
  // Search spans the archive, including notes beyond the current page. A hit carries no tags.
  const hits = result?.groups.find((g) => g.module === 'notes')?.hits ?? []
  const kind = bank ? 'idea' : filter.kind
  const visible: NoteRow[] = !query
    ? (list?.notes ?? [])
    : waiting
      ? []
      : hits.flatMap<NoteRow>((h) => {
          if (h.state !== (archive ? 'archived' : 'filed') || (kind && h.kind !== kind)) return []
          const row = list?.notes.find((r) => r.ref === h.ref)
          if (row) return [row]
          if (filter.tag) return []
          return [
            {
              id: Number(h.ref.split(':')[1]),
              kind: h.kind === 'idea' ? 'idea' : 'note',
              title: h.title,
              excerpt: h.snippet,
              area: h.area,
              changed_at: h.changed_at,
              inbox: false,
              tags: [],
              archived_at: null,
              trashed_at: null,
            },
          ]
        })
  const title = archive ? 'Archive' : bank ? 'Idea bank' : 'Notes'
  // The note last restored from the archive here; after it, none opens unasked.
  const [restored, setRestored] = useState<Note>()
  // Notes and the archive on desktop open the newest by naming it in the address, so it stays open whatever the list does
  // meanwhile. The note that left the list here is passed over, as the list may still hold it until it is read again.
  const [gone, setGone] = useState<number>()
  const newest = visible.find((r) => r.id !== gone)?.id
  useEffect(() => {
    if (!narrow && !bank && !restored && !id && newest) void navigate(`${base}/${newest}${search}`, { replace: true })
  }, [narrow, bank, restored, id, newest, base, search, navigate])

  const set = (f: Partial<Filter> & { q?: string }) =>
    setParams(
      Object.entries({ ...filter, q, ...f }).filter(([, v]) => v),
      { replace: true },
    )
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
  const rows = (notes: NoteRow[]) => <Rows catalog notes={notes} areas={areas} to={(r) => `${base}/${r.id}${search}`} open={id} />
  const filtered = !!(query || filter.area || filter.kind || filter.tag)
  const clear = (
    <button
      className="btn link"
      onClick={() => {
        setQ('')
        setParams({}, { replace: true })
      }}
    >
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
  else if (query && searchFailed)
    listed = (
      <p className="err" role="alert">
        {searchFailed}
      </p>
    )
  else if (waiting)
    listed = (
      <p className="empty" role="status">
        Searching…
      </p>
    )
  else if (query && !visible.length)
    listed = (
      <div className="empty" role="status">
        <b>No matches in this list.</b>
        {clear}
      </div>
    )
  else if (bank)
    listed = [...new Set(visible.map((r) => r.area))].map((a) => (
      <section key={a}>
        <h2 className="ghd">{nameOf(areas, a)}</h2>
        {rows(visible.filter((r) => r.area === a))}
      </section>
    ))
  else listed = rows(visible)

  // A restore on desktop leaves the list as filtered, with none open under its notice: going back could open the note
  // that was open before a row was picked.
  const leave = (n?: Note) => {
    setGone(id)
    setRestored(n)
    if (n && !narrow) void navigate(base + search, { replace: true })
    else close()
  }
  const [to, place] = restored ? listedIn(restored) : []
  const scope = query
    ? filter.tag && list && list.notes.length < list.total
      ? 'Matches in loaded results'
      : 'Matches'
    : archive
      ? 'Recently archived'
      : bank
        ? 'By area'
        : 'Recently changed'
  // The note keeps its place in the page on a phone and on desktop, so turning a phone never ends an edit.
  return (
    <div className={'daily notebooks' + (alone ? ' single' : '') + (focused && id && !narrow ? ' focused' : '')}>
      {alone ? (
        <Link className="daily-back" to={base + search}>
          {angle} {title}
        </Link>
      ) : (
        <>
          <Masthead
            title={title}
            label={
              narrow && (bank || archive) ? (
                <Link to="/more">More {angle}</Link>
              ) : (
                <>
                  <NotesIcon /> Library
                </>
              )
            }
            deck={
              <>
                {!bank && (
                  <span>
                    <NotesIcon />
                    {count(visible.filter((r) => r.kind === 'note').length, 'note')}
                  </span>
                )}
                <span>
                  <IdeasIcon />
                  {count(visible.filter((r) => r.kind === 'idea').length, 'idea')}
                </span>
              </>
            }
          />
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
      <div className="daily-columns">
        {!alone && (
          <div className="note-catalog">
            <div className="filters">
              <label className="daily-search">
                <SearchIcon />
                <input
                  type="search"
                  aria-label="Search this list"
                  placeholder={bank ? 'Search ideas' : archive ? 'Search archive' : 'Search notes and ideas'}
                  value={q}
                  onChange={(e) => {
                    setQ(e.target.value)
                    set({ q: e.target.value })
                  }}
                />
              </label>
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
            <div className="catalog-count">
              <span>{scope}</span>
              <span>{query ? visible.length : list?.total}</span>
            </div>
            <div className="catalog-rows">
              {listed}
              {list && !failed && (!query || filter.tag) && (
                <ListEnd shown={list.notes.length} total={list.total} what={archive ? 'archived' : 'changed'} more={more} />
              )}
            </div>
          </div>
        )}
        {id ? (
          <div className="daily-reader" key={id}>
            {!narrow && (
              <button className="read-focus" aria-pressed={focused} onClick={() => setFocused(!focused)}>
                {focused ? listMark : focusMark}
                {focused ? 'Show list' : 'Focus'}
              </button>
            )}
            <NoteView key={id} id={id} areas={areas} onGone={() => leave()} onRestored={archive ? leave : undefined} onChanged={reread} />
          </div>
        ) : (
          (bank || archive) && !narrow && !!list?.notes.length && <div className="empty">Pick {bank ? 'an idea' : 'one'} to read it here.</div>
        )}
      </div>
    </div>
  )
}
