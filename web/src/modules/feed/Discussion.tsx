import { useEffect, useRef, useState } from 'react'
import { Link, useLocation, useSearchParams } from 'react-router'
import { message } from '../../api/client.ts'
import { readStory, seedOf, talkOf, touches, type Talk } from '../../api/feed.ts'
import { useStream } from '../../api/stream.ts'
import type { FullStory, Reacted, StoryComment } from '../../api/types.ts'
import { angle } from '../../components/glyphs.tsx'
import { AddIcon, Icon } from '../../components/icons.tsx'
import { LinkRow } from '../../components/Links.tsx'
import { Markdown } from '../../components/Markdown.tsx'
import { useAction, useModules } from '../../session.ts'
import { Author, Project, Reactions } from './Story.tsx'
import { bulb, external } from './glyphs.tsx'

const status: Partial<Record<Talk, string>> = {
  closed: 'This discussion is closed.',
  waiting: 'Sending to Portal…',
  accepted: 'Waiting for a reply…',
  failed: 'Your comment was saved. Delivery to Portal failed.',
  unanswered: 'No reply requested. Check the Feed setting and Portal connection.',
}

export type Draft = { text: string; key?: string; busy?: boolean; error?: string }

type Props = {
  id: string
  compact: boolean
  standalone: boolean
  close: () => void
  draft?: Draft
  edit: (text: string) => void
  send: () => void
  changed: (answer: Reacted) => void
  revision: number
}

export default function Discussion({ id, compact, standalone, close, draft, edit, send, changed, revision }: Props) {
  const [params] = useSearchParams()
  const comment = params.get('comment')
  const capture = useAction()
  const task = useModules().some((m) => m.capture?.some((k) => k.name === 'task'))
  const [story, show] = useState<FullStory>()
  const [failed, fail] = useState('')
  const [again, refresh] = useState(0)
  const reRead = () => refresh((n) => n + 1)
  useStream((changes) => {
    if (touches(changes, id)) reRead()
  })
  useEffect(() => {
    if (!again) return
    const controller = new AbortController()
    readStory(id, controller.signal).then((s) => {
      if (!controller.signal.aborted) {
        show(s)
        fail('')
      }
    }, (e) => {
      if (!controller.signal.aborted) fail(message(e))
    })
    return () => controller.abort()
  }, [again, id, revision])

  const location = useLocation()
  const composer = useRef<HTMLTextAreaElement>(null)
  const marked = useRef<HTMLDivElement>(null)
  const end = useRef<HTMLDivElement>(null)
  const ready = !!story
  useEffect(() => {
    if (ready && comment) marked.current?.scrollIntoView?.({ block: 'center' })
    else if (ready && !compact && location.state?.compose) composer.current?.focus()
  }, [comment, ready, compact, location])
  const count = story?.thread.length
  const following = useRef(false)
  useEffect(() => {
    if (following.current) end.current?.scrollIntoView?.({ block: 'nearest' })
  }, [count])

  function start(kind: string, reply?: StoryComment) {
    if (!story) return
    const seed = seedOf(story, kind, reply)
    capture?.open(undefined, { ...seed, area: seed.area ?? 'personal' })
  }

  const text = draft?.text ?? ''
  const state = story && talkOf(story.discussion)
  const canSend = !!text.trim() && !draft?.busy
  return (
    <aside className="feed-thread" aria-label="Discussion">
      {compact && <div className="feed-back">
        <button onClick={close}>{angle} Feed</button>
        <strong>Discussion</strong>
        {story && <Reactions story={story} changed={changed} />}
      </div>}
      <div className="feed-scroll" onScroll={({ currentTarget: el }) => { following.current = el.scrollHeight - el.clientHeight - el.scrollTop < 48 }}>
        {failed && <p role="alert" className="err">{failed} <button className="btn" onClick={reRead}>Retry</button></p>}
        {!story && !failed && <p role="status">Loading discussion…</p>}
        {story && <>
          {(compact || standalone) && <>
            <div className="feed-line">
              <Author name={story.created_by} time={story.ingested_at} owner={story.created_by === 'web'} />
              <Project name={story.area?.name ?? 'New project'} />
            </div>
            <h2><a href={story.url} target="_blank" rel="noreferrer">{story.headline} {external}</a></h2>
            {standalone && <Markdown text={story.summary} />}
          </>}
          <section className="feed-idea">
            <div className="feed-label">{bulb}Project idea</div>
            <h2>{story.proposal.feature}</h2>
            {!compact && <Project name={story.area?.name ?? 'New project'} />}
            {compact ?
              <details><summary>Why this fits</summary><Markdown text={story.proposal.rationale} /></details> :
              <Markdown text={story.proposal.rationale} />}
            {capture && <div className="feed-make">
              <button className="btn primary" onClick={() => start('idea')}><AddIcon />Save idea</button>
              {task && <button className="btn" onClick={() => start('task')}><Icon><circle cx="8" cy="8" r="6" /><path d="m5.5 8 2 2 3-4" /></Icon>Task</button>}
              <button className="btn" onClick={() => start('note')}><Icon><path d="M4 2h5l3 3v9H4zM6.5 8h3m-3 3h3" /></Icon>Note</button>
            </div>}
          </section>
          {story.linked_from.map((l) => <LinkRow key={l.ref} l={l} />)}
          <h3>{compact ? 'Comments' : 'Discussion'} <span>{story.discussion.comments}</span></h3>
          <div aria-live="polite">
            {story.thread.map((c) => (
              <div key={c.comment_id} className="feed-turn" ref={c.comment_id === comment ? marked : null} data-marked={c.comment_id === comment}>
                <div className="feed-line">
                  <Author name={c.author} time={c.at} owner={c.kind === 'owner'} />
                  {capture && c.kind === 'agent' && (
                    <button title="Capture reply" aria-label="Capture reply" onClick={() => start('note', c)}><AddIcon /></button>
                  )}
                </div>
                <Markdown text={c.text} />
              </div>
            ))}
          </div>
          {state && status[state] && <p role="status" className="note">{status[state]} {state === 'unanswered' && <Link to="/settings">Settings</Link>}</p>}
          <div ref={end} />
        </>}
      </div>
      {story && !story.discussion.closed && <form className="feed-compose" onSubmit={(e) => {
        e.preventDefault()
        if (canSend) {
          following.current = true
          send()
        }
      }}>
        {draft?.error && <p role="alert" className="err">{draft.error}</p>}
        <div>
          <textarea ref={composer} aria-label="Add a comment" placeholder="Add a comment" rows={Math.min(4, text.split('\n').length)}
            value={text} readOnly={draft?.busy} onChange={(e) => edit(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing && !compact) {
                e.preventDefault()
                e.currentTarget.form?.requestSubmit()
              }
            }} />
          <button type="submit" disabled={!canSend} aria-label="Send comment"><Icon><path d="m2 2 12 6-12 6 2-6zM4 8h10" /></Icon></button>
        </div>
      </form>}
    </aside>
  )
}
