import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { CALENDAR_KINDS, KINDS } from '../../dev/fixtures.ts'
import { open } from '../../test-app.tsx'
import { fakePush, fakeServer, json, narrow, type Call } from '../../test-server.ts'

afterEach(() => vi.unstubAllGlobals())

beforeEach(() => {
  narrow(false)
  fakePush()
})

// A server with the modules given switched on, tasks, the calendar and push unless told, that keeps each module's kinds,
// or refuses every change of them.
function server({ modules = ['tasks', 'calendar', 'push'], refuse = false } = {}) {
  const kinds: Record<string, object> = { tasks: { ...KINDS }, calendar: { ...CALENDAR_KINDS } }
  return fakeServer((c) => {
    if (c.path === '/api/session') return json({ user: { name: 'ada' }, modules, version: '1.2.3', timezone: 'UTC', last_backup: null })
    if (c.path.startsWith('/api/areas')) return json({ areas: [] })
    if (c.path === '/api/tokens') return json({ tokens: [] })
    if (c.path.startsWith('/api/push')) return json({ key: '-_8', on: 0, browser: null })
    const module = /^\/api\/(tasks|calendar)\/notify$/.exec(c.path)?.[1]
    if (!module) return
    if (c.method === 'PATCH') {
      if (refuse) return json({ error: 'internal error' }, 500)
      Object.assign(kinds[module], c.body)
    }
    return json(kinds[module])
  })
}

// Each module's kinds, in the order shown; the calendar's are the last.
const blocks = () => [...document.querySelectorAll<HTMLElement>('.notify')]
const calendar = () => blocks().at(-1)!
const switches = () => within(calendar()).getAllByRole('switch')
const on = () => switches().map((s) => s.getAttribute('aria-checked') === 'true')
const wait = () => calendar().querySelector('select')!
const hour = () => calendar().querySelector<HTMLInputElement>('input[type=time]')!
const choose = (minutes: number) => fireEvent.change(wait(), { target: { value: String(minutes) } })
const type = (input: HTMLInputElement, value: string) => fireEvent.change(input, { target: { value } })
const sent = (calls: Call[]) => calls.filter((c) => c.method === 'PATCH').map((c) => [c.path, c.body])
const acts = (block: HTMLElement) => block.querySelector<HTMLElement>(':scope > .acts')
// Cancel and Save of a module's kinds, in the order shown; Save is the primary one.
function form(block: HTMLElement) {
  const buttons = within(acts(block)!).getAllByRole('button')
  return { order: buttons.map((b) => (b.classList.contains('primary') ? 'save' : 'cancel')), save: buttons.find((b) => b.classList.contains('primary'))! }
}

test("the calendar's kinds come after the tasks', each named, and a switch flipped sends its one field at once", async () => {
  const calls = server()
  await open('/settings')
  await waitFor(() => expect(blocks()).toHaveLength(2))
  expect(on()).toEqual([true, true])
  expect(switches().every((s) => s.getAttribute('aria-labelledby'))).toBe(true)
  expect([...wait().options].map((o) => Number(o.value))).toEqual([0, 5, 10, 15, 30, 60])
  expect(wait()).toHaveValue('15')
  expect(hour()).toHaveValue('07:00')
  expect([wait(), hour()].every((c) => c.labels?.length === 1)).toBe(true)
  expect([wait(), hour()].some((c) => c.classList.contains('off'))).toBe(false)

  await userEvent.click(switches()[0])
  await waitFor(() => expect(on()).toEqual([false, true]))
  expect(sent(calls)).toEqual([['/api/calendar/notify', { before: false }]])
  expect(wait()).toHaveClass('off')

  await userEvent.click(switches()[1])
  await waitFor(() => expect(on()).toEqual([false, false]))
  expect(sent(calls)).toEqual([
    ['/api/calendar/notify', { before: false }],
    ['/api/calendar/notify', { morning: false }],
  ])
  expect(hour()).toHaveClass('off')
  expect(acts(calendar())).toBeNull()
})

test.each([false, true])('the wait and the hour wait for Save, which sends what differs to the calendar alone, on a phone %s', async (phone) => {
  narrow(phone)
  const calls = server()
  await open('/settings')
  await waitFor(() => expect(blocks()).toHaveLength(2))
  choose(30)
  choose(15)
  expect(acts(calendar())).toBeNull()

  choose(0)
  expect(wait()).toHaveValue('0')
  type(hour(), '06:30')
  expect(acts(blocks()[0])).toBeNull()
  expect(form(calendar()).order).toEqual(phone ? ['save', 'cancel'] : ['cancel', 'save'])
  expect(sent(calls)).toEqual([])

  await userEvent.click(form(calendar()).save)
  await waitFor(() => expect(acts(calendar())).toBeNull())
  expect(sent(calls)).toEqual([['/api/calendar/notify', { before_minutes: 0, morning_at: '06:30' }]])
  expect(wait()).toHaveValue('0')
  expect(hour()).toHaveValue('06:30')
})

test('a refused change shows its line, and a refused Save keeps what was entered', async () => {
  const calls = server({ refuse: true })
  await open('/settings')
  await waitFor(() => expect(blocks()).toHaveLength(2))
  await userEvent.click(switches()[0])
  expect(await within(calendar()).findByRole('alert')).toBeInTheDocument()
  expect(on()).toEqual([true, true])

  choose(5)
  await userEvent.click(form(calendar()).save)
  await waitFor(() => expect(sent(calls)).toHaveLength(2))
  expect(within(calendar()).getByRole('alert')).toBeInTheDocument()
  expect(wait()).toHaveValue('5')
  expect(form(calendar()).save).toBeEnabled()
})

test.each([
  ['tasks', [0]],
  ['calendar', [1]],
  ['both', [0, 1]],
])("leaving with a value changed in the %s kinds asks once", async (_, changed) => {
  server()
  const view = await open('/settings')
  await waitFor(() => expect(blocks()).toHaveLength(2))
  for (const i of changed) type(blocks()[i].querySelector('input[type=time]')!, '06:30')
  const tasks = document.querySelector<HTMLElement>('a[href="/tasks"]')!

  await userEvent.click(tasks)
  expect(screen.getAllByRole('dialog')).toHaveLength(1)
  await userEvent.click(within(screen.getByRole('dialog')).getAllByRole('button')[0])
  expect(view.where()).toBe('/settings')
  expect(screen.queryByRole('dialog')).toBeNull()

  await userEvent.click(tasks)
  await userEvent.click(within(screen.getByRole('dialog')).getAllByRole('button')[1])
  await waitFor(() => expect(view.where()).toBe('/tasks'))
})

test("each module's kinds stand under a heading while both give kinds, and under none while one does", async () => {
  for (const [modules, shown] of [
    [['tasks', 'calendar', 'push'], ['note', 'tgrp', 'notify', 'tgrp', 'notify']],
    [['calendar', 'push'], ['note', 'notify']],
    [['tasks', 'push'], ['note', 'notify']],
  ]) {
    server({ modules })
    const view = await open('/settings')
    await waitFor(() => expect(blocks()).toHaveLength(modules.length - 1))
    expect([...document.querySelector('.push-kinds')!.children].map((e) => e.className)).toEqual(shown)
    expect(screen.queryAllByRole('heading', { level: 3 })).toHaveLength(shown.filter((c) => c === 'tgrp').length)
    view.unmount()
  }
})

test("with push off, or the calendar off, the calendar's kinds are not shown and not asked for", async () => {
  for (const modules of [['calendar'], ['tasks', 'push']]) {
    const calls = server({ modules })
    const view = await open('/settings')
    await waitFor(() => expect(document.getElementById('session')).not.toBeNull())
    expect(document.querySelector('.notify select')).toBeNull()
    expect(calls.some((c) => c.path === '/api/calendar/notify')).toBe(false)
    view.unmount()
  }
})
