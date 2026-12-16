import { useContext, useState } from 'react'
import { Link } from 'react-router'
import { message } from '../../api/client.ts'
import { react } from '../../api/feed.ts'
import type { Reacted, Story } from '../../api/types.ts'
import { angle } from '../../components/glyphs.tsx'
import { Icon, ProjectsIcon } from '../../components/icons.tsx'
import { Markdown } from '../../components/Markdown.tsx'
import { ago, when } from '../../components/time.ts'
import { back } from '../../components/useClose.ts'
import { AssistantContext } from './assistant.ts'
import Avatar from './Avatar.tsx'
import { bookmark, bulb, external } from './glyphs.tsx'

const bubble = <Icon><path d="M2 3h12v8H7l-3.5 2.5V11H2z" /></Icon>
const thumb = <Icon><path d="M5 6.5 7 4l1-2.8c2.3 0 2.6 1.5 2 4.3h3a1.5 1.5 0 0 1 1.4 1.9L13 13a1.5 1.5 0 0 1-1.5 1H7l-2-1zM5 6.5H1.7V13H5" /></Icon>

export function Author({ name, time, owner = false }: { name: string; time: string; owner?: boolean }) {
  const assistant = useContext(AssistantContext)
  const byline = assistant?.name || name
  return (
    <div className="feed-author">
      {owner ? <span className="feed-me"><Icon><circle cx="8" cy="5" r="2.5" /><path d="M3.5 14a4.5 4 0 0 1 9 0" /></Icon></span> : <Avatar avatar={assistant?.avatar ?? ''} name={byline} />}
      <strong>{owner ? 'You' : byline}</strong>
      <time dateTime={time} title={when(time)}>{ago(time)}</time>
    </div>
  )
}

export function Project({ name }: { name: string }) {
  return <span className="feed-project"><ProjectsIcon />{name}</span>
}

type FeedbackProps = { story: Story; changed: (answer: Reacted) => void }

export function Reactions({ story, changed, to }: FeedbackProps & { to?: string }) {
  const [busy, send] = useState(false)
  const [failed, fail] = useState('')
  const { vote, bookmarked_at } = story.feedback
  async function set(value: Parameters<typeof react>[1]) {
    send(true)
    fail('')
    try {
      changed(await react(story.story_id, value))
    } catch (e) {
      fail(message(e))
    } finally {
      send(false)
    }
  }
  const button = (label: string, selected: boolean, value: Parameters<typeof react>[1], icon = thumb) => (
    <button type="button" title={label} aria-label={label} aria-pressed={selected} disabled={busy} onClick={() => void set(value)}>{icon}</button>
  )
  return (
    <>
      <div className="feed-actions">
        {to && <>
          {button('Show more like this', vote === 1, { vote: vote === 1 ? 0 : 1 })}
          {button('Show less like this', vote === -1, { vote: vote === -1 ? 0 : -1 })}
          <Link to={to} state={{ ...back, compose: true }} aria-label={'Comments (' + story.comments + ')'}>{bubble}{story.comments}</Link>
        </>}
        {button('Save story', !!bookmarked_at, { bookmarked: !bookmarked_at }, bookmark)}
        {to && <Link className="feed-open" to={to} state={back}>{bulb}Project idea{angle}</Link>}
      </div>
      {failed && <span role="alert" className="err">{failed}</span>}
    </>
  )
}

function Media({ media }: { media: NonNullable<Story['media']> }) {
  const [broken, setBroken] = useState(false)
  if (media.kind === 'image')
    return !broken && media.url.startsWith('/api/') ?
      <img loading="lazy" className="feed-image" src={media.url} alt={media.alt} onError={() => setBroken(true)} /> :
      <p className="note">{media.alt}</p>
  return (
    <a className={media.video ? 'feed-video' : 'feed-extra'} href={media.url} target="_blank" rel="noreferrer" title={media.alt} aria-label={media.alt || undefined}>
      {media.video && <Icon><path d="M5 3v10l8-5z" /></Icon>}
      {media.video ? 'YouTube' : media.alt || 'Open link'}{external}
    </a>
  )
}

export function Card({ story, name, to, selected, changed }: FeedbackProps & { name: string; to: string; selected: boolean }) {
  const { headline, published, media } = story
  return (
    <article className="feed-card" data-selected={selected} aria-label={headline}>
      <div className="feed-line">
        <Author name={story.created_by} time={story.ingested_at} owner={story.created_by === 'web'} />
        <Project name={name} />
      </div>
      <h2><Link to={to} state={back} aria-current={selected ? 'page' : undefined}>{headline}</Link></h2>
      <div className="feed-facts">
        {media?.video && <Media media={media} />}
        <Markdown text={story.summary} />
        {media && !media.video && <Media media={media} />}
        <div className="feed-sources">
          <a href={story.url} target="_blank" rel="noreferrer">{story.publisher} {external}</a>
          <time dateTime={published} title={published}>{new Date(published).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' })}</time>
          {story.sources.map((s) => <a key={s.url} href={s.url} target="_blank" rel="noreferrer">{s.publisher} {external}</a>)}
        </div>
      </div>
      <Reactions story={story} changed={changed} to={to} />
    </article>
  )
}
