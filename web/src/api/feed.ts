import type { Seed } from '../modules/registry.ts'
import { api } from './client.ts'
import type {
  Change,
  CommentPage,
  CommentPost,
  Discussion,
  FeedOrder,
  FeedPage,
  FeedPreferences,
  FeedPreferencesChange,
  FullStory,
  Reacted,
  Said,
  Story,
  StoryComment,
} from './types.ts'

// The feed's routes, as the Feed screens call them; each throws a refusal as api does. A list is of one order, of one
// project, or of those for a new project with the personal area's slug, published from and to a day, both counted, and
// holding the words of q, after the story before names.
export type Listing = { order?: FeedOrder; area?: string; from?: string; to?: string; q?: string; before?: string; limit?: number }

export function listStories(l: Listing = {}, signal?: AbortSignal) {
  const q = new URLSearchParams(Object.entries(l).flatMap(([k, v]) => (v === undefined || v === '' ? [] : [[k, String(v)]])))
  return api<FeedPage>('GET', q.size ? `/feed?${q}` : '/feed', undefined, signal)
}

export const readStory = (id: string, signal?: AbortSignal) => api<FullStory>('GET', `/feed/${id}`, undefined, signal)

// Sets the bookmark, the vote or both to the values given, so a change sent again changes nothing; the session's alone.
export const react = (id: string, change: { bookmarked?: boolean; vote?: -1 | 0 | 1 }) => api<Reacted>('PATCH', `/feed/${id}/feedback`, change)

export const readPreferences = () => api<FeedPreferences>('GET', '/feed/preferences')

export const setPreferences = (change: FeedPreferencesChange) => api<FeedPreferences>('PATCH', '/feed/preferences', change)

// Adds the owner's turn; sent again with its retry_key, it gives the turn it made, as replayed.
export const say = (id: string, post: CommentPost) => api<Said>('POST', `/feed/${id}/comments`, post)

// A turn's retry key, made once per turn the owner sends, and kept with it while it is sent again.
export const retryKey = () => `web-${crypto.randomUUID()}`

// The comments of a story made after the comment after names, the oldest first, so a page whose stream opened again reads
// on from the last comment it holds.
export const readComments = (id: string, after = '', signal?: AbortSignal) =>
  api<CommentPage>('GET', after ? `/feed/${id}/comments?after=${after}` : `/feed/${id}/comments`, undefined, signal)

// Whether a burst of changes, or null for everything after the stream opened again, asks a page of the feed, or of the
// story with the id, to read again: a change of the story, or of the preferences, whose opt-in decides whether a reply
// is awaited. A change holds ids alone, so what it changed is read from the server.
export const touches = (changes: Change[] | null, story?: string) =>
  !changes || changes.some((c) => c.module === 'feed' && (!story || c.story_id === story || c.kind === 'preferences'))

// What a discussion shows: none while it holds nothing; closed; answered while no turn of the owner's waits; failed once
// the handoff of the newest turn unanswered to Portal failed; unanswered while a turn waits and no reply is awaited, as
// when it was handed to no Portal or the owner does not opt in; accepted once Portal took it; and else waiting, while
// its handoff is under way.
export type Talk = 'none' | 'closed' | 'answered' | 'unanswered' | 'failed' | 'accepted' | 'waiting'

export function talkOf(d: Discussion): Talk {
  if (d.closed) return 'closed'
  if (!d.comments) return 'none'
  if (!d.unanswered.length) return 'answered'
  if (d.handoff === 'failed') return 'failed'
  if (!d.waiting) return 'unanswered'
  return d.handoff === 'accepted' ? 'accepted' : 'waiting'
}

// What Capture starts with from a story, or from one reply of its discussion, with kind chosen first: a task starts with
// the experiment, or the feature when there is none, and no date; an idea with the feature and its rationale; a note with
// the story's facts. A reply follows, said by its author's label. Each ends with where it came from: the headline, the
// publisher, the day and the canonical address, the other sources, and the story's address in this app, with ?comment=
// naming the reply. The project is the one the story proposes for.
export function seedOf(story: Story, kind = 'note', reply?: StoryComment, origin = window.location.origin): Seed {
  const { feature, rationale, experiment, area } = story.proposal
  const from = [
    `From “${story.headline}”, ${story.publisher}, ${story.published}: ${story.url}`,
    ...story.sources.map((s) => `Also: ${s.publisher}, ${s.url}`),
    `In the feed: ${origin}/feed/${story.story_id}${reply ? `?comment=${reply.comment_id}` : ''}`,
  ].join('\n')
  const text = (...parts: string[]) => [...parts, ...(reply ? [`${reply.label} said:\n${reply.text}`] : []), from].filter(Boolean).join('\n\n')
  return {
    kind,
    area,
    text: { task: text(experiment || feature), idea: text(feature, rationale), note: text(story.headline, story.summary) },
  }
}
