import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { open } from '../../test-app.tsx'
import { FakeEventSource, fakeServer, json, narrow, type Call } from '../../test-server.ts'
import type { Full } from './api.ts'
import { areas, decision, replace, row, session } from './test-knowledge.ts'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

// A server with the modules given on that keeps the decisions given, as the knowledge routes answer them.
function server(decisions: Full[], modules?: string[]) {
  return fakeServer((c) => {
    if (c.path === '/api/session') return json(session(modules))
    if (c.path.startsWith('/api/areas')) return json({ areas })
    const area = /^\/api\/knowledge\?area=(.+)$/.exec(c.path)?.[1]
    if (area) return json({ decisions: decisions.filter((d) => d.area === area).map(row), today: '2026-11-27' })
    const d = decisions.find((x) => c.path === `/api/knowledge/${x.id}`)
    if (d) return json(d)
    if (c.path.startsWith('/api/notes')) return json({ notes: [], total: 0 })
    if (c.path.startsWith('/api/tasks'))
      return json({ tasks: [], total: 0, now: { date: '2026-11-23', weekday: 'Monday', time: '10:00', timezone: 'UTC', week_start: 'monday' } })
  })
}

// Two that stand in the garden, the newer replacing a third, newest first as the server lists them.
function garden(): Full[] {
  const [older, newer, other] = [decision(5, '2026-11-20'), decision(7, '2026-11-26', { source: 'https://example.test/pull/41' }), decision(6, '2026-11-22')]
  replace(newer, older)
  return [newer, other, older]
}

const main = () => screen.getByRole('main')
const tabs = () => within(main()).queryByRole('navigation')
const knowledge = (calls: Call[]) => calls.filter((c) => c.path.startsWith('/api/knowledge'))
const rows = () => [...main().querySelectorAll<HTMLButtonElement>('.log-row')]
const ids = () => rows().map((r) => Number(r.dataset.row))
const inspector = () => main().querySelector('.inspect')
const status = () => within(main()).getByRole('combobox')

test('with knowledge on a project shows Activity, holding the page as it was, and Decisions; the personal area shows none, and with knowledge off no page shows them and none is read', async () => {
  narrow(false)
  const on = server(garden())
  const project = await open('/areas/2')
  expect(
    within(tabs()!)
      .getAllByRole('link')
      .map((a) => a.getAttribute('href')),
  ).toEqual(['/areas/2', '/areas/2?tab=decisions'])
  expect(main().querySelector('.area-parts')).not.toBeNull()
  project.unmount()

  on.length = 0
  const personal = await open('/areas/1')
  expect(tabs()).toBeNull()
  expect(knowledge(on)).toEqual([])
  personal.unmount()

  const off = server(garden(), ['notes', 'tasks'])
  await open('/areas/2?tab=decisions')
  expect(tabs()).toBeNull()
  expect(main().querySelector('.area-parts')).not.toBeNull()
  expect(knowledge(off)).toEqual([])
})

test('Decisions carries the number of those that stand, and none when none does', async () => {
  narrow(false)
  const calls = server(garden())
  const counted = await open('/areas/2')
  await waitFor(() => expect(tabs()!.querySelector('.count')).toHaveTextContent('2'))
  counted.unmount()

  await open('/areas/3')
  await waitFor(() => expect(knowledge(calls).map((c) => c.path)).toContain('/api/knowledge?area=shed'))
  await act(async () => {})
  expect(tabs()).not.toHaveTextContent(/\d/)
})

test('the project lists standing decisions newest first and filters by state and source', async () => {
  narrow(false)
  server(garden())
  await open('/areas/2?tab=decisions')
  await waitFor(() => expect(ids()).toEqual([7, 6]))
  expect(rows()[0]).toHaveAttribute('aria-current', 'true')
  await userEvent.selectOptions(status(), 'replaced')
  expect(ids()).toEqual([5])
  await userEvent.selectOptions(status(), 'all')
  expect(ids()).toEqual([7, 6, 5])
  await userEvent.type(within(main()).getByRole('searchbox'), 'pull/41')
  expect(ids()).toEqual([7])
})

test('on a phone a selected decision opens alone and returning restores focus to its row', async () => {
  narrow(true)
  server(garden())
  await open('/areas/2?tab=decisions')
  await waitFor(() => expect(ids()).toEqual([7, 6]))
  expect(inspector()).toBeNull()
  await userEvent.click(rows()[1])
  await waitFor(() => expect(inspector()).toHaveFocus())
  await userEvent.click(main().querySelector('.return-log')!)
  expect(inspector()).toBeNull()
  expect(rows()[1]).toHaveFocus()
})

test('a project with no decision says so', async () => {
  narrow(false)
  server(garden())
  await open('/areas/3?tab=decisions')
  await waitFor(() => expect(main().querySelector('.empty')).not.toBeNull())
  expect(rows()).toHaveLength(0)
  expect(inspector()).toBeNull()
})

test('reading, copying the reason, following a source and selecting another row keep the list in place', async () => {
  narrow(false)
  server(garden())
  const { where } = await open('/areas/2?tab=decisions')
  await waitFor(() => expect(inspector()).toBeInTheDocument())
  const source = inspector()!.querySelector<HTMLAnchorElement>('a[target="_blank"]')!
  expect(source.href).toBe('https://example.test/pull/41')
  await userEvent.click(source)
  const reason = inspector()!.querySelector('.reason .md')!
  getSelection()!.selectAllChildren(reason)
  fireEvent.click(reason)
  getSelection()!.removeAllRanges()
  expect(where()).toBe('/areas/2?tab=decisions')
  rows()[0].focus()
  await userEvent.keyboard('{ArrowDown}')
  expect(rows()[1]).toHaveFocus()
  await waitFor(() => expect(inspector()!.querySelector('a[href="/decisions/6"]')).toBeInTheDocument())
  await userEvent.click(inspector()!.querySelector('a[href="/decisions/6"]')!)
  expect(where()).toBe('/decisions/6')
  await waitFor(() => expect(main().querySelector('.decision-meta')).toBeInTheDocument())
  await userEvent.click(main().querySelector('a[href="/areas/2?tab=decisions"]')!)
  await waitFor(() => expect(ids()).toEqual([7, 6]))
})

test('a decision added, mended or deleted elsewhere shows on the tab without a reload, with the number of those that stand', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  narrow(false)
  const decisions = garden()
  const [seven, six, five] = decisions
  server(decisions)
  await open('/areas/2?tab=decisions')
  const es = FakeEventSource.all[0]
  await act(async () => es.open())
  await waitFor(() => expect(ids()).toEqual([7, 6]))
  const told = async (id: number) => {
    act(() => es.send({ module: 'knowledge', kind: 'decision', id, area: 2 }))
    await act(() => vi.advanceTimersByTimeAsync(2000))
  }

  decisions.unshift(decision(8, '2026-11-27'))
  await told(8)
  await waitFor(() => expect(ids()).toEqual([8, 7, 6]))
  expect(tabs()!.querySelector('.count')).toHaveTextContent('3')

  six.decision = 'mended'
  await told(6)
  await waitFor(() => expect(main().querySelector('[data-row="6"]')).toHaveTextContent('mended'))

  // Deleting the decision that replaced another makes the other stand again, though the stream names only the one deleted.
  decisions.splice(decisions.indexOf(seven), 1)
  Object.assign(five, { state: 'stands', replaced_by: null })
  await told(7)
  await waitFor(() => expect(ids()).toEqual([8, 6, 5]))
  expect(main().querySelectorAll('.log-row.replaced')).toHaveLength(0)
})

test("on a phone a decision's page keeps More current in the tab bar", async () => {
  narrow(true)
  server(garden())
  await open('/decisions/7')
  const bar = screen.getAllByRole('navigation').at(-1)!
  expect(
    within(bar)
      .getAllByRole('link')
      .find((a) => a.getAttribute('aria-current')),
  ).toHaveAttribute('href', '/more')
})
