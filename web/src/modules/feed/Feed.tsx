import { useContext, useEffect, useRef, useState } from 'react'
import { Link, Navigate, useNavigate, useParams, useSearchParams } from 'react-router'
import { nameOf, useAreas } from '../../api/areas.ts'
import { message } from '../../api/client.ts'
import { listStories, retryKey, say, touches } from '../../api/feed.ts'
import { useStream } from '../../api/stream.ts'
import type { FeedOrder, FeedPage, Reacted } from '../../api/types.ts'
import { clockFace } from '../../components/glyphs.tsx'
import { SearchIcon, SettingsIcon } from '../../components/icons.tsx'
import Masthead from '../../components/Masthead.tsx'
import { useClose } from '../../components/useClose.ts'
import { atMost } from '../../components/useNarrow.ts'
import { useSession } from '../../session.ts'
import Discussion, { type Draft } from './Discussion.tsx'
import { AssistantContext, usePreferences } from './assistant.ts'
import { Card } from './Story.tsx'
import { bookmark, spark } from './glyphs.tsx'
import './Feed.css'

const useCompact = atMost(960)
const orders = [['added', 'Latest', clockFace], ['for_you', 'For you', spark], ['saved', 'Saved', bookmark]] as const

function address(order: FeedOrder, area: string, q: string, id?: string) {
  const params = new URLSearchParams()
  if (order !== 'added') params.set('order', order)
  if (area) params.set('area', area)
  if (q) params.set('q', q)
  return '/feed' + (id ? '/' + id : '') + (params.size ? '?' + params : '')
}

// Re-read the loaded pages on reconnect. Keep the ranked view steady when votes change.
function useStories(order: FeedOrder, area: string, q: string) {
  const [page, show] = useState<FeedPage>()
  const [failed, fail] = useState('')
  const [busy, wait] = useState(false)
  const pages = useRef(1)
  const request = useRef<AbortController | null>(null)
  async function load(before?: string) {
    request.current?.abort()
    const controller = new AbortController()
    request.current = controller
    wait(true)
    try {
      const read = (before?: string) => listStories({ order, area, q, before }, controller.signal)
      const result = await read(before)
      if (!before) {
        for (let i = 1; i < pages.current && result.next; i++) {
          const next = await read(result.next)
          result.stories.push(...next.stories)
          result.next = next.next
        }
      }
      if (controller.signal.aborted) return
      if (before) pages.current++
      show((old) => {
        if (!old || (!before && (order === 'added' || order === 'latest'))) return result
        const fresh = new Map(result.stories.map((s) => [s.story_id, s]))
        const kept = old.stories.flatMap((s) => {
          const found = fresh.get(s.story_id)
          fresh.delete(s.story_id)
          return found ?? (before ? [s] : [])
        })
        const added = [...fresh.values()]
        return { ...result, stories: before ? [...kept, ...added] : [...added, ...kept] }
      })
      fail('')
    } catch (e) {
      if (!controller.signal.aborted) fail(message(e))
    } finally {
      if (!controller.signal.aborted) wait(false)
    }
  }

  useStream((changes) => {
    if (touches(changes) && !changes?.every((c) => c.kind === 'handoff')) void load()
  })
  useEffect(() => () => request.current?.abort(), [])

  function patch(id: string, changes: Partial<FeedPage['stories'][number]>) {
    show((p) => p && ({
      ...p,
      stories: p.stories.map((s) => s.story_id === id ? { ...s, ...changes } : s)
        .filter((s) => order !== 'saved' || s.feedback.bookmarked_at),
    }))
  }
  return { page, failed, busy, load, patch }
}

type Filter = { order: FeedOrder; area: string; q: string }

export default function Feed() {
  const { prefs } = usePreferences()
  const { id } = useParams()
  const [params] = useSearchParams()
  const choice = params.get('order')
  const order = choice === 'latest' || choice === 'saved' || choice === 'for_you' ? choice : 'added'
  const area = params.get('area') ?? ''
  const q = params.get('q') ?? ''
  const [drafts, setDrafts] = useState<Record<string, Draft>>({})
  const edit = (id: string, draft: Draft) => setDrafts((all) => ({ ...all, [id]: draft }))
  const [tools, toggle] = useState<'search' | 'area' | ''>(q ? 'search' : area ? 'area' : '')

  if (id && !/^[1-9]\d*$/.test(id)) return <Navigate to="/feed" replace />
  return (
    <AssistantContext value={prefs?.assistant}>
      <Browser key={address(order, area, q)} order={order} area={area} q={q} drafts={drafts} edit={edit} tools={tools} toggle={toggle} />
    </AssistantContext>
  )
}

type Props = Filter & {
  drafts: Record<string, Draft>
  edit: (id: string, draft: Draft) => void
  tools: string
  toggle: (name: 'search' | 'area' | '') => void
}

function Browser({ order, area, q, drafts, edit, tools, toggle }: Props) {
  const compact = useCompact()
  const navigate = useNavigate()
  const { id } = useParams()
  const close = useClose(address(order, area, q))
  const alone = compact && !!id
  const areas = useAreas(true)
  const { page, failed, busy, load, patch } = useStories(order, area, q)
  const stories = page?.stories ?? []
  const first = stories[0]?.story_id
  // Pin the desktop selection so an incoming story cannot redirect a comment being typed.
  useEffect(() => {
    if (!compact && !id && first) void navigate(address(order, area, q, first), { replace: true })
  }, [compact, id, first, navigate, order, area, q])
  const active = id || ''
  const selected = stories.find((s) => s.story_id === active)
  const [revision, update] = useState(0)
  const timezone = useSession().timezone
  const date = new Date().toLocaleDateString('en-GB', { timeZone: timezone, weekday: 'long', day: 'numeric', month: 'long' })
  const assistant = useContext(AssistantContext)
  const authors = new Set(stories.map((s) => s.created_by))
  const curator = stories.length && !authors.has('web') && (assistant?.name || authors.size === 1)
    ? 'Curated by ' + (assistant?.name || stories[0].created_by) : 'Stories for you'
  const [term, type] = useState(q)

  const search = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const found = !!selected
  useEffect(() => {
    if (!id || !found || compact || !list.current) return
    const item = list.current.querySelector('[data-selected=true]')
    const row = item?.getBoundingClientRect()
    const view = list.current.getBoundingClientRect()
    if (row && (row.bottom <= view.top || row.top >= view.bottom)) item?.scrollIntoView?.({ block: 'nearest' })
  }, [id, found, compact])

  // On mobile the keyboard can shrink just the visual viewport, leaving the composer below it.
  useEffect(() => {
    const viewport = window.visualViewport
    if (!alone || !viewport) return
    const root = document.getElementById('root')!
    const resize = () => {
      if (viewport.scale === 1) root.style.height = viewport.height + 'px'
    }
    resize()
    viewport.addEventListener('resize', resize)
    return () => {
      viewport.removeEventListener('resize', resize)
      root.style.removeProperty('height')
    }
  }, [alone])

  function changed({ story_id, feedback }: Reacted) {
    patch(story_id, { feedback })
    if (active === story_id) update((n) => n + 1)
    if (order === 'saved' && !feedback.bookmarked_at && id === story_id)
      void navigate(address(order, area, q), { replace: true })
  }

  async function send() {
    const draft = drafts[active]
    if (!draft?.text.trim() || draft.busy) return
    const key = draft.key ?? retryKey()
    edit(active, { text: draft.text, key, busy: true })
    try {
      const { discussion } = await say(active, { text: draft.text, retry_key: key })
      edit(active, { text: '' })
      patch(active, { comments: discussion.comments })
      update((n) => n + 1)
    } catch (e) {
      edit(active, { text: draft.text, key, error: message(e) })
    }
  }

  return (
    <div className="daily feed" data-alone={alone}>
      <Masthead title="Feed" label={date} deck={<>
        <span>{spark}{curator}</span>
        {page && <span>{stories.length}{page.next && '+'} {stories.length === 1 ? 'story' : 'stories'}</span>}
      </>} />
      <div className="feed-bar">
        {orders.map(([o, label, icon]) => {
          const current = o === order || (o === 'added' && order === 'latest')
          return <Link key={o} to={address(current ? order : o, area, q)} aria-current={current ? 'page' : undefined}>{icon}{label}</Link>
        })}
        <button aria-label="Search stories" aria-expanded={tools === 'search'} data-active={!!q} onClick={() => {
          toggle(tools === 'search' ? '' : 'search')
          requestAnimationFrame(() => search.current?.focus())
        }}><SearchIcon /></button>
        <button aria-label="Filter areas" aria-expanded={tools === 'area'} data-active={!!area} onClick={() => toggle(tools === 'area' ? '' : 'area')}><SettingsIcon /></button>
        {(order === 'added' || order === 'latest') && <select className="feed-sort" aria-label="Sort Latest by"
          value={order} onChange={(e) => void navigate(address(e.target.value === 'latest' ? 'latest' : 'added', area, q, id))}>
          <option value="added">Date added</option>
          <option value="latest">Date published</option>
        </select>}
        <form role="search" data-open={tools === 'search'} className="daily-search" onSubmit={(e) => {
          e.preventDefault()
          void navigate(address(order, area, term.trim()))
        }}>
          <SearchIcon />
          <input ref={search} type="search" value={term} placeholder="Search feed" aria-label="Search feed" onChange={(e) => {
            type(e.target.value)
            if (!e.target.value && q) void navigate(address(order, area, ''))
          }} />
        </form>
        <select data-open={tools === 'area'} aria-label="Filter by area" value={area} onChange={(e) => void navigate(address(order, e.target.value, q))}>
          <option value="">All areas</option>
          {areas.map((a) => <option key={a.id} value={a.slug}>{a.kind === 'personal' ? 'New projects' : a.name}</option>)}
        </select>
      </div>
      <div className="feed-columns">
        <div className="feed-list" ref={list}>
          {failed && <p role="alert" className="err">{failed} <button className="btn" onClick={() => void load()}>Retry</button></p>}
          {!page && !failed && <p role="status">Loading stories…</p>}
          {page && !stories.length && <div className="empty">
            {area || q ? <>No matching stories. <Link to={address(order, '', '')}>Clear filters</Link></> :
              order === 'saved' ? 'Bookmark a story to find it here.' : 'No stories yet.'}
          </div>}
          {stories.map((s) => <Card key={s.story_id} story={s} changed={changed}
            name={s.proposal.area ? nameOf(areas, s.proposal.area) : 'New project'}
            to={address(order, area, q, s.story_id)} selected={s.story_id === active} />)}
          {page?.next && <button className="btn" disabled={busy} onClick={() => void load(page.next)}>More stories</button>}
        </div>
        {active && <Discussion key={active} id={active} close={close} compact={compact} standalone={!selected && !!page}
          draft={drafts[active]} edit={(text) => edit(active, { text })} send={send} changed={changed} revision={revision} />}
      </div>
    </div>
  )
}
