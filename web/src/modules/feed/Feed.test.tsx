import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AREAS, FEED_PREFERENCES, NOW, SESSION, STORIES, THREADS, answerFeed } from '../../dev/fixtures.ts'
import { open } from '../../test-app.tsx'
import { FakeEventSource, fakeServer, json, narrow, type Call } from '../../test-server.ts'

afterEach(() => vi.unstubAllGlobals())

function server(modules = ['feed', 'tasks', 'notes', 'calendar'], first?: (c: Call) => Response | undefined) {
  const stories = structuredClone(STORIES)
  const threads = structuredClone(THREADS)
  const prefs = structuredClone(FEED_PREFERENCES)
  const calls = fakeServer((c) => {
    const answer = first?.(c)
    if (answer) return answer
    if (c.path === '/api/session') return json({ ...SESSION, modules })
    if (c.path.startsWith('/api/areas')) return json({ areas: AREAS })
    if (c.path.startsWith('/api/notes')) return json({ notes: [], total: 5 })
    if (c.path.startsWith('/api/tasks')) return json({ tasks: [], total: 0, now: NOW })
    if (c.path.startsWith('/api/feed')) {
      const [status, body] = answerFeed(stories, threads, prefs, c.method, new URL(c.path, 'http://here'), (c.body ?? {}) as Record<string, unknown>, () => {})
      return json(body, status)
    }
  })
  return { calls, stories, threads }
}

const nav = () => within(screen.getByRole('navigation', { name: '' })).getAllByRole('link').map((a) => a.getAttribute('href'))
const card = (i: number) => within(screen.getByRole('article', { name: STORIES[i].headline }))
const draft = () => screen.getByRole('textbox', { name: 'Add a comment' })

test('Feed follows Inbox and votes switch or clear independently of a bookmark', async () => {
  const { calls } = server()
  await open('/feed')
  expect(nav().slice(0, 5)).toEqual(['/tasks', '/calendar', '/inbox', '/feed', '/notes'])
  const up = card(0).getByRole('button', { name: 'Show more like this' })
  const down = card(0).getByRole('button', { name: 'Show less like this' })
  await userEvent.click(up)
  expect(up).toHaveAttribute('aria-pressed', 'true')
  await userEvent.click(down)
  expect(up).toHaveAttribute('aria-pressed', 'false')
  expect(down).toHaveAttribute('aria-pressed', 'true')
  await userEvent.click(down)
  expect(down).toHaveAttribute('aria-pressed', 'false')
  await userEvent.click(card(0).getByRole('button', { name: 'Save story' }))
  expect(calls.filter((c) => c.method === 'PATCH').map((c) => c.body)).toEqual([{ vote: 1 }, { vote: -1 }, { vote: 0 }, { bookmarked: true }])
  await userEvent.click(screen.getByRole('link', { name: 'Saved' }))
  await userEvent.click(card(0).getByRole('button', { name: 'Save story' }))
  expect(screen.getAllByRole('article')).toHaveLength(1)
})

test('a phone keeps Feed current through a discussion and returns from Capture with the comment intact', async () => {
  narrow(true)
  server()
  const app = await open('/feed')
  expect(nav()).toEqual(['/feed', '/tasks', '/capture', '/notes', '/more'])
  await userEvent.click(card(1).getByRole('link', { name: /Comments/ }))
  expect(app.where()).toBe('/feed/1')
  expect(within(screen.getByRole('navigation')).getByRole('link', { current: 'page' })).toHaveAttribute('href', '/feed')
  fireEvent.change(draft(), { target: { value: 'draft' } })
  await userEvent.click(screen.getByRole('button', { name: 'Capture reply' }))
  expect(app.where()).toBe('/capture')
  const text = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Text' }).value
  expect(text).toContain(THREADS['1'].thread[1].text)
  expect(text).toContain('/feed/1?comment=2')
  await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(draft()).toHaveValue('draft')
  await app.back()
  expect(app.where()).toBe('/feed')
  await userEvent.click(screen.getByRole('link', { name: 'More' }))
  expect(screen.getByRole('link', { name: /Inbox/ })).toHaveTextContent('5')
})

test('a phone without Feed keeps Inbox in its place', async () => {
  narrow(true)
  server(['tasks', 'notes'])
  const app = await open('/feed')
  await waitFor(() => expect(app.where()).toBe('/tasks'))
  expect(nav()).toEqual(['/tasks', '/inbox', '/capture', '/notes', '/more'])
})

test('a failed comment keeps its draft and retry key while another discussion is open', async () => {
  let refuse = true
  const { calls, threads } = server(['feed'], (c) => c.method === 'POST' && refuse ? json({ error: 'offline' }, 503) : undefined)
  await open('/feed')
  expect(screen.queryByRole('button', { name: 'Capture reply' })).toBeNull()
  fireEvent.change(draft(), { target: { value: 'question' } })
  const send = () => userEvent.click(screen.getByRole('button', { name: 'Send comment' }))
  await send()
  expect(screen.getByRole('alert')).toBeInTheDocument()
  await userEvent.click(card(1).getByRole('link', { name: STORIES[1].headline }))
  expect(draft()).toHaveValue('')
  await userEvent.click(card(0).getByRole('link', { name: STORIES[0].headline }))
  expect(draft()).toHaveValue('question')
  refuse = false
  await send()
  const posts = calls.filter((c) => c.method === 'POST')
  expect(posts).toHaveLength(2)
  expect(posts[0].body).toEqual(posts[1].body)
  expect(draft()).toHaveValue('')
  expect(threads['2'].thread).toHaveLength(3)
  const source = FakeEventSource.all.at(-1)!
  threads['2'].thread.push({ ...THREADS['2'].thread[1], text: 'answer', comment_id: '7' })
  await act(async () => { source.open(); source.fail(); source.open() })
  expect(screen.getByText('answer')).toBeInTheDocument()
})

test('the search and project are both used and the proposal seeds the selected task', async () => {
  server()
  await open('/feed')
  await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Filter by area' }), 'recallsynapsis')
  expect(screen.getAllByRole('article')).toHaveLength(1)
  await userEvent.click(await screen.findByRole('button', { name: 'Task' }))
  const dialog = within(screen.getByRole('dialog'))
  expect(dialog.getByRole<HTMLTextAreaElement>('textbox', { name: 'Text' }).value).toContain(STORIES[1].proposal.experiment)
  await userEvent.click(dialog.getByRole('button', { name: 'Cancel' }))
  await userEvent.type(screen.getByRole('searchbox'), 'soil{Enter}')
  expect(screen.queryByRole('article')).toBeNull()
})

test('a phone opens in Latest by date added and can switch to publication date', async () => {
  narrow(true)
  const { stories } = server()
  stories[1].ingested_at = '2026-11-23T12:00:00Z'
  await open('/')
  const ids = () => screen.getAllByRole('article').map((a) => a.getAttribute('aria-label'))
  expect(screen.getByRole('link', { name: 'Latest' })).toHaveAttribute('aria-current', 'page')
  expect(screen.getByRole('combobox', { name: 'Sort Latest by' })).toHaveValue('added')
  expect(ids()).toEqual([STORIES[1].headline, STORIES[0].headline])
  await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Sort Latest by' }), 'latest')
  expect(screen.getByRole('link', { name: 'Latest' })).toHaveAttribute('aria-current', 'page')
  expect(ids()).toEqual([STORIES[0].headline, STORIES[1].headline])
  await userEvent.click(screen.getByRole('link', { name: 'For you' }))
  expect(screen.queryByRole('combobox', { name: 'Sort Latest by' })).toBeNull()
})

test.each([
  ['', ['Another story', STORIES[0].headline, STORIES[1].headline]],
  ['?order=latest', [STORIES[0].headline, STORIES[1].headline, 'Another story']],
] as const)('refresh at /feed%s keeps the selected story and draft while ordering new stories', async (query, names) => {
  const { stories } = server()
  const app = await open('/feed' + query)
  expect(app.where()).toBe('/feed/2' + query)
  fireEvent.change(draft(), { target: { value: 'waiting' } })
  stories.unshift({ ...STORIES[0], story_id: '4', ref: 'feed:4', headline: 'Another story',
    published: '2026-11-19', ingested_at: '2026-11-23T12:00:00Z' })
  const source = FakeEventSource.all.at(-1)!
  await act(async () => { source.open(); source.fail(); source.open() })
  expect(screen.getAllByRole('article').map((a) => a.getAttribute('aria-label'))).toEqual(names)
  expect(app.where()).toBe('/feed/2' + query)
  expect(draft()).toHaveValue('waiting')
})

test('only the requested reply is highlighted on a deep link', async () => {
  server()
  const { container } = await open('/feed/1?comment=2')
  const selected = container.querySelectorAll('[data-marked=true]')
  expect(selected).toHaveLength(1)
  expect(selected[0]).toHaveTextContent(THREADS['1'].thread[1].text.replaceAll('**', ''))
})

test('the owner can opt out of automatic replies and back in through Settings', async () => {
  const { calls } = server(['feed'], (c) => c.path === '/api/tokens' ? json({ tokens: [] }) : undefined)
  await open('/settings')
  const control = screen.getByRole('switch', { name: 'Discuss stories with my assistant' })
  await userEvent.click(control)
  expect(control).toHaveAttribute('aria-checked', 'false')
  await userEvent.click(control)
  expect(control).toHaveAttribute('aria-checked', 'true')
  expect(calls.filter((c) => c.method === 'PATCH').map((c) => c.body)).toEqual([{ discussion: false }, { discussion: true }])
})

test.each([
  { phone: true, enabled: true, path: '/', destination: '/feed' },
  { phone: false, enabled: true, path: '/', destination: '/tasks' },
  { phone: true, enabled: false, path: '/', destination: '/tasks' },
  { phone: true, enabled: true, path: '/tasks', destination: '/tasks' },
  { phone: true, enabled: true, path: '/feed/1?comment=2', destination: '/feed/1?comment=2' },
])('phone $phone with Feed $enabled opens $path at $destination', async ({ phone, enabled, path, destination }) => {
  narrow(phone)
  server(enabled ? ['tasks', 'feed'] : ['tasks'])
  const app = await open(path)
  expect(app.where()).toBe(destination)
})

test('a saved assistant profile covers earlier stories and replies, leaving owner bylines alone', async () => {
  const { calls, stories } = server(['feed'], (c) => c.path === '/api/tokens' ? json({ tokens: [] }) : undefined)
  stories[1].created_by = 'web'
  const { container } = await open('/settings')
  await userEvent.type(screen.getByRole('textbox', { name: 'Display name' }), ' Charlie ')
  await userEvent.click(screen.getByRole('radio', { name: 'Robot' }))
  await userEvent.click(screen.getByRole('button', { name: 'Save' }))
  expect(calls.filter((c) => c.method === 'PATCH').map((c) => c.body)).toEqual([{ assistant: { name: 'Charlie', avatar: 'robot' } }])
  await userEvent.click(within(screen.getByRole('navigation', { name: '' })).getByRole('link', { name: 'Feed' }))
  await waitFor(() => expect(screen.getAllByText('Charlie')).toHaveLength(2))
  expect(card(0).getByText('Charlie')).toBeInTheDocument()
  expect(container.querySelectorAll('.feed-author [data-avatar="robot"]')).toHaveLength(2)
  expect(container.querySelectorAll('.feed-me')).toHaveLength(2)
})

test('clearing the profile restores the original bylines in an open feed', async () => {
  let assistant = { name: 'Charlie', avatar: 'initial' }
  server(['feed'], (c) => c.path === '/api/feed/preferences' ? json({ ...FEED_PREFERENCES, assistant }) : undefined)
  await open('/feed/1')
  expect(card(1).getByText('Charlie')).toBeInTheDocument()
  assistant = { name: '', avatar: '' }
  const source = FakeEventSource.all.at(-1)!
  await act(async () => { source.open(); source.fail(); source.open() })
  expect(card(1).getByText(STORIES[1].created_by)).toBeInTheDocument()
  expect(screen.queryByText('Charlie')).toBeNull()
})
