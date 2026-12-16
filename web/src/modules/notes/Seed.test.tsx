import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { seedOf } from '../../api/feed.ts'
import type { Area } from '../../api/types.ts'
import { STORIES, THREADS, note, task, taskRow } from '../../dev/fixtures.ts'
import { useAction } from '../../session.ts'
import { open } from '../../test-app.tsx'
import { fakeServer, json, narrow, type Call } from '../../test-server.ts'
import { modules, type Module, type Seed } from '../registry.ts'

afterEach(() => vi.unstubAllGlobals())

// The story about wal2, for the project garden.
const story = { ...STORIES[1], proposal: { ...STORIES[1].proposal, area: 'garden' } }
const reply = THREADS['1'].thread[1]

// A stand-in for a Feed screen: its page opens the shell's action with the seed of the test.
let seed: Seed
function Opener() {
  const action = useAction()
  return <button onClick={() => action?.open(undefined, seed)}>Open</button>
}
const opener: Module = { name: 'opener', nav: [], tabs: [], more: [], routes: [{ path: '/opener', element: <Opener /> }] }
beforeAll(() => void modules.push(opener))
afterAll(() => void modules.splice(modules.indexOf(opener), 1))

const areas: Area[] = [
  { id: 1, kind: 'personal', name: 'Personal', slug: 'personal', brief: '', brief_revision: 0, brief_changed_at: null, brief_changed_by: '', archived: false },
  { id: 2, kind: 'project', name: 'garden', slug: 'garden', brief: '', brief_revision: 0, brief_changed_at: null, brief_changed_by: '', archived: false },
]

// A server with notes and tasks on, which makes the note or the task a capture sends; answer, when given, answers first.
function server(answer: (c: Call) => Response | Promise<Response> | undefined = () => undefined) {
  const now = { date: '2026-11-23', weekday: 'Monday', time: '10:00', timezone: 'UTC', week_start: 'monday' }
  return fakeServer((c) => {
    const a = answer(c)
    if (a) return a
    if (c.path === '/api/session') return json({ user: { name: 'ada' }, modules: ['notes', 'tasks', 'opener'], version: '1', timezone: 'UTC', last_backup: null })
    if (c.path.startsWith('/api/areas')) return json({ areas })
    const b = (c.body ?? {}) as { body: string; kind: 'note' | 'idea'; area?: string; tasks: { title: string; area: string }[] }
    if (c.method === 'POST' && c.path === '/api/notes') return json(note(1, 0, { body: b.body, kind: b.kind, area: b.area ?? 'personal' }), 201)
    if (c.method === 'POST' && c.path === '/api/tasks') return json({ tasks: [taskRow(task(7, 0, b.tasks[0]))] }, 201)
    if (c.path.startsWith('/api/tasks')) return json({ tasks: [], total: 0, now })
    if (c.path.startsWith('/api/notes')) return json({ notes: [], total: 0 })
  })
}

const dialog = () => within(screen.getByRole('dialog'))
const text = () => screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Text' })
const kinds = () => screen.getAllByRole('radio')
const saves = (calls: Call[]) => calls.filter((c) => c.method !== 'GET').map((c) => [c.path, c.body])

async function opened(s: Seed) {
  seed = s
  const app = await open('/opener')
  await userEvent.click(screen.getByRole('button', { name: 'Open' }))
  await waitFor(() => expect(screen.getByRole('combobox')).toHaveValue('garden'))
  return app
}

test("opened from a story, Capture starts with the story's note and project, and a kind chosen starts with its own text until the text is edited", async () => {
  narrow(false)
  server()
  const s = seedOf(story)
  await opened(s)
  expect(text()).toHaveValue(s.text.note)
  expect(dialog().getByRole('combobox')).toHaveValue('garden')

  await userEvent.click(kinds()[1])
  expect(text()).toHaveValue(s.text.idea)
  await userEvent.click(kinds()[2])
  expect(text()).toHaveValue(s.text.task)
  await waitFor(() => expect(document.querySelectorAll('.when .sc').length).toBeGreaterThan(0))
  expect(document.querySelector('.when .sc[aria-current="true"]')).toBeNull()

  await userEvent.type(text(), ' Soon.')
  await userEvent.click(kinds()[0])
  expect(text()).toHaveValue(`${s.text.task} Soon.`)
  expect(dialog().getByRole('combobox')).toHaveValue('garden')
})

test('saved as a task, it sends the experiment as the title with no date, and links to the task in place of closing', async () => {
  narrow(false)
  const calls = server()
  const app = await opened(seedOf(story, 'task'))
  expect(kinds()[2]).toBeChecked()

  await userEvent.click(dialog().getByRole('button', { name: 'Capture' }))
  const [title, ...notes] = seedOf(story, 'task').text.task.split('\n')
  expect(saves(calls)).toEqual([['/api/tasks', { tasks: [{ title, notes: notes.join('\n').trim(), area: 'garden' }] }]])

  await userEvent.click(dialog().getByRole('link'))
  expect(screen.queryByRole('dialog')).toBeNull()
  await waitFor(() => expect(app.where()).toBe('/tasks/7'))
})

test('Cancel closes it with nothing written, and Close once it is saved writes nothing more', async () => {
  narrow(false)
  const calls = server()
  await opened(seedOf(story, 'idea'))
  await userEvent.click(dialog().getByRole('button', { name: 'Cancel' }))
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(saves(calls)).toEqual([])

  await userEvent.click(screen.getByRole('button', { name: 'Open' }))
  await userEvent.click(dialog().getByRole('button', { name: 'Capture' }))
  await userEvent.click(dialog().getByRole('button', { name: 'Close' }))
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(saves(calls)).toEqual([['/api/notes', { body: seedOf(story, 'idea').text.idea, kind: 'idea', area: 'garden' }]])
})

test('a refused save keeps the draft as it was edited, and a second press while one is under way sends nothing more', async () => {
  narrow(false)
  let refuse = true
  let answer: (r: Response) => void = () => {}
  const calls = server((c) => {
    if (c.method !== 'POST') return
    if (refuse) return json({ error: 'body is at most 4000 characters: invalid' }, 400)
    return new Promise<Response>((r) => (answer = r))
  })
  await opened(seedOf(story))
  await userEvent.type(text(), ' Mine.')
  await userEvent.click(dialog().getByRole('button', { name: 'Capture' }))
  expect(dialog().getByRole('alert')).toHaveTextContent('body is at most 4000 characters: invalid')
  expect(text()).toHaveValue(`${seedOf(story).text.note} Mine.`)
  expect(dialog().getByRole('button', { name: 'Capture' })).toBeEnabled()

  refuse = false
  const form = text().closest('form')!
  fireEvent.submit(form)
  fireEvent.submit(form)
  await act(async () => {})
  expect(saves(calls)).toHaveLength(2)

  await act(async () => answer(json(note(1, 0, { body: 'x', title: 'x', area: 'garden' }), 201)))
  expect(dialog().getByRole('link')).toBeInTheDocument()
  expect(saves(calls)).toHaveLength(2)
})

test("on a phone, Capture from a reply is a page with the reply's text, and once saved its way to the note replaces the page", async () => {
  narrow(true)
  const calls = server()
  const s = seedOf(story, 'note', reply)
  seed = s
  const app = await open('/opener')
  await userEvent.click(screen.getByRole('button', { name: 'Open' }))
  await waitFor(() => expect(app.where()).toBe('/capture'))
  expect(text()).toHaveValue(s.text.note)
  await waitFor(() => expect(screen.getByRole('combobox')).toHaveValue('garden'))

  await userEvent.click(screen.getByRole('button', { name: 'Capture' }))
  expect(saves(calls)).toEqual([['/api/notes', { body: s.text.note, kind: 'note', area: 'garden' }]])

  await userEvent.click(screen.getByRole('link', { name: /^Open the/ }))
  await waitFor(() => expect(app.where()).toBe('/notes/1'))
  await app.back()
  await waitFor(() => expect(app.where()).toBe('/opener'))
})

// A server that holds every read of the areas until release is called, as a slow one does.
function slowAreas() {
  const waiting: (() => void)[] = []
  const calls = server((c) => (c.path.startsWith('/api/areas') ? new Promise<Response>((r) => waiting.push(() => r(json({ areas })))) : undefined))
  const release = () => act(async () => waiting.splice(0).forEach((r) => r()))
  return { calls, release }
}

const capture = () => within(text().closest('form')!).getByRole('button', { name: 'Capture' })

test.each([false, true])(
  'with a phone %s, Capture from a story sends nothing while the areas load, and once they come files it in its project',
  async (phone) => {
    narrow(phone)
    const { calls, release } = slowAreas()
    seed = seedOf(story, 'idea')
    await open('/opener')
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await waitFor(() => expect(text()).toHaveValue(seed.text.idea))

    expect(capture()).toBeDisabled()
    fireEvent.submit(text().closest('form')!)
    await act(async () => {})
    expect(saves(calls)).toEqual([])

    await release()
    await waitFor(() => expect(screen.getByRole('combobox')).toHaveValue('garden'))
    await userEvent.click(capture())
    expect(saves(calls)).toEqual([['/api/notes', { body: seed.text.idea, kind: 'idea', area: 'garden' }]])
  },
)

test.each([false, true])('with a phone %s, a destination chosen while the areas load is the one sent', async (phone) => {
  narrow(phone)
  const { calls } = slowAreas()
  seed = seedOf(story)
  await open('/opener')
  await userEvent.click(screen.getByRole('button', { name: 'Open' }))
  await waitFor(() => expect(text()).toHaveValue(seed.text.note))

  await userEvent.selectOptions(screen.getByRole('combobox'), 'Inbox')
  await userEvent.click(capture())
  expect(saves(calls)).toEqual([['/api/notes', { body: seed.text.note, kind: 'note', inbox: true }]])
})

test('a seed whose project is not among the areas leaves the choice to the person, and files nothing in its place', async () => {
  narrow(false)
  const calls = server()
  seed = { ...seedOf(story, 'task'), area: 'retired' }
  await open('/opener')
  await userEvent.click(screen.getByRole('button', { name: 'Open' }))
  await waitFor(() => expect(screen.getAllByRole('option').map((o) => o.getAttribute('value'))).toEqual([' ', 'personal', 'garden']))

  expect(capture()).toBeDisabled()
  await userEvent.selectOptions(dialog().getByRole('combobox'), 'garden')
  await userEvent.click(capture())
  expect(saves(calls).map(([path, body]) => [path, (body as { tasks: { area: string }[] }).tasks[0].area])).toEqual([['/api/tasks', 'garden']])
})
