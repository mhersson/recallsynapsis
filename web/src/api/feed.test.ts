import { FEED_PREFERENCES, STORIES, THREADS, answerFeed } from '../dev/fixtures.ts'
import { fakeServer, json } from '../test-server.ts'
import { listStories, react, readComments, readStory, retryKey, say, seedOf, setPreferences, talkOf, touches } from './feed.ts'
import type { Change, Discussion } from './types.ts'

afterEach(() => vi.unstubAllGlobals())

// A server that answers the feed's routes from fresh copies of the fixtures, and keeps what it tells the stream.
function server() {
  const told: Change[] = []
  const stories = structuredClone(STORIES)
  const threads = structuredClone(THREADS)
  const prefs = structuredClone(FEED_PREFERENCES)
  const calls = fakeServer((c) => {
    const [status, body] = answerFeed(stories, threads, prefs, c.method, new URL(c.path, 'http://here'), (c.body ?? {}) as Record<string, unknown>, (x) => told.push(x))
    return json(body, status)
  })
  return { calls, told }
}

const ids = (p: { stories: { story_id: string }[] }) => p.stories.map((s) => s.story_id)

test('the fixtures hold a saved and voted story whose follow-up Portal took, and one whose discussion is answered', async () => {
  server()
  const latest = await listStories()
  expect(ids(latest)).toEqual(['2', '1'])
  expect(latest.counts).toEqual({ saved: 1, up: 1, down: 0 })
  expect(ids(await listStories({ order: 'saved' }))).toEqual(['1'])

  const wal = await readStory('1')
  expect(wal.feedback.bookmarked_at).not.toBeNull()
  expect(wal.feedback.vote).toBe(1)
  expect(wal.area).toEqual({ slug: 'recallsynapsis', name: 'recallsynapsis', archived: false })
  expect(talkOf(wal.discussion)).toBe('accepted')

  const soil = await readStory('2')
  expect([soil.feedback.bookmarked_at, soil.feedback.vote, soil.area]).toEqual([null, 0, null])
  expect(talkOf(soil.discussion)).toBe('answered')
})

test('a list asks for what is given alone, and a muted publisher leaves For you alone', async () => {
  const { calls, told } = server()
  await listStories({ order: 'saved', area: 'recallsynapsis', q: '', before: '' })
  expect(calls.at(-1)!.path).toBe('/api/feed?order=saved&area=recallsynapsis')

  await setPreferences({ sources: [{ publisher: 'hacker news', preference: 'mute' }] })
  expect(told.map((c) => c.kind)).toEqual(['preferences'])
  expect(ids(await listStories({ order: 'for_you' }))).toEqual(['1'])
  expect(ids(await listStories())).toEqual(['2', '1'])
})

test('feedback is set to what is sent, so sending it again changes and tells nothing', async () => {
  const { told } = server()
  const r = await react('2', { bookmarked: true, vote: -1 })
  expect(r.counts).toEqual({ saved: 2, up: 1, down: 1 })
  expect(r.feedback.bookmarked_at).not.toBeNull()
  expect(await react('2', { bookmarked: true, vote: -1 })).toEqual(r)
  expect(told).toEqual([{ module: 'feed', kind: 'feedback', id: 2, area: 0, story_id: '2' }])
})

test("the owner's turn waits for its handoff, is the turn it made when sent again, and is read on from the last comment held", async () => {
  const { told } = server()
  const key = retryKey()
  expect(key).not.toBe(retryKey())

  const made = await say('2', { text: ' Does the radio reach the shed? ', retry_key: key, parent: '5' })
  expect(made.status).toBe('created')
  expect(made.comment).toMatchObject({ story_id: '2', kind: 'owner', label: 'Owner', text: 'Does the radio reach the shed?', parent: '5' })
  expect(made.discussion).toEqual({ comments: 3, unanswered: [made.comment.comment_id], closed: false, waiting: true, handoff: 'pending' })
  expect(talkOf(made.discussion)).toBe('waiting')

  const again = await say('2', { text: 'Does the radio reach the shed?', retry_key: key, parent: '5' })
  expect([again.status, again.comment]).toEqual(['replayed', made.comment])
  expect(told).toEqual([{ module: 'feed', kind: 'comment', id: 2, area: 0, story_id: '2', comment_id: made.comment.comment_id }])

  const page = await readComments('2', '5')
  expect(page.comments).toEqual([made.comment])
  expect(page.discussion).toEqual(made.discussion)

  await expect(say('2', { text: ' ', retry_key: retryKey() })).rejects.toMatchObject({ status: 400 })
  await expect(readStory('9')).rejects.toMatchObject({ status: 404 })
})

test('a change of a story or of the preferences, and the stream opened again, ask its page to read again', () => {
  const comment: Change = { module: 'feed', kind: 'handoff', id: 1, area: 2, story_id: '1', comment_id: '3' }
  expect(touches(null, '1')).toBe(true)
  expect(touches([comment], '1')).toBe(true)
  expect(touches([comment], '2')).toBe(false)
  expect(touches([comment])).toBe(true)
  expect(touches([{ module: 'feed', kind: 'preferences', id: 0, area: 0 }], '2')).toBe(true)
  expect(touches([{ module: 'notes', kind: 'note', id: 1, area: 1 }])).toBe(false)
})

const talk = (d: Partial<Discussion>): Discussion => ({ comments: 2, unanswered: ['2'], closed: false, waiting: true, handoff: '', ...d })

test.each([
  [talk({ comments: 0, unanswered: [], waiting: false }), 'none'],
  [talk({ closed: true, waiting: false }), 'closed'],
  [talk({ unanswered: [], waiting: false }), 'answered'],
  [talk({ waiting: false }), 'unanswered'],
  [talk({ handoff: '' }), 'waiting'],
  [talk({ handoff: 'pending' }), 'waiting'],
  [talk({ handoff: 'accepted' }), 'accepted'],
  [talk({ handoff: 'failed' }), 'failed'],
])('the discussion %j shows as %s', (d, shown) => expect(talkOf(d)).toBe(shown))

test('a seed starts a task with the experiment, an idea with the feature and a note with the facts, each with where it came from', () => {
  const [, wal] = STORIES
  const seed = seedOf(wal, 'task', undefined, 'https://recall.example.org')
  expect([seed.kind, seed.area]).toEqual(['task', 'recallsynapsis'])

  const first = (text: string) => text.split('\n')[0]
  expect(first(seed.text.task)).toBe(wal.proposal.experiment)
  expect(first(seed.text.idea)).toBe(wal.proposal.feature)
  expect(seed.text.idea).toContain(wal.proposal.rationale)
  expect(first(seed.text.note)).toBe(wal.headline)
  expect(seed.text.note).toContain(wal.summary)

  for (const text of Object.values(seed.text)) {
    for (const kept of [wal.publisher, wal.url, wal.sources[0].url, 'https://recall.example.org/feed/1\n']) expect(text + '\n').toContain(kept)
  }

  const reply = THREADS['1'].thread[1]
  const replied = seedOf(wal, 'note', reply, 'https://recall.example.org')
  for (const text of Object.values(replied.text)) {
    expect(text).toContain(reply.text)
    expect(text.endsWith('https://recall.example.org/feed/1?comment=2')).toBe(true)
  }

  const [soil] = STORIES
  expect(first(seedOf(soil, 'task').text.task)).toBe(soil.proposal.feature)
  expect(seedOf(soil).area).toBeUndefined()
})
