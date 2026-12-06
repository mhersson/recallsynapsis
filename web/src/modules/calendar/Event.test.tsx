import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { note, refs, task } from '../../dev/fixtures.ts'
import { from } from '../../components/history.ts'
import { open } from '../../test-app.tsx'
import { narrow, type Call } from '../../test-server.ts'
import { calendarServer, ev, wednesday } from './test-calendar.ts'

afterEach(() => vi.unstubAllGlobals())

const page = () => screen.getByRole('main')
const dialog = () => screen.queryByRole('dialog')
// The reads of one event, and the reads of the calendar's spans.
const reads = (calls: Call[]) => calls.filter((c) => /^\/api\/calendar\/\d/.test(c.path)).map((c) => c.path)
const spans = (calls: Call[]) => calls.filter((c) => c.path.startsWith('/api/calendar?from='))
const title = () => (dialog() ?? page()).querySelector('h1, h2')!.textContent
const lines = (cls: string) => [...document.querySelectorAll(`.ev-lines .${cls}`)].map((l) => l.textContent)

// Thursday 3 December holds a dentist at 17:30, the day a weekly training from 5 November is on, and on Wednesday 9
// December, the day before its own, the training is moved an hour earlier.
const events = () => [
  ev(1, 'dentist', '2026-12-03T17:30', '2026-12-03T20:00', { area: 'garden', description: 'Bring the **card**.' }),
  ev(2, 'training', '2026-11-05T18:00', '2026-11-05T19:00', { repeats: 'weekly', own: { '2026-12-10': { starts: '2026-12-09T17:00', ends: '2026-12-09T18:00' } }, changed_by: 'portal' }),
]

test.each([
  ['Month', '/calendar?day=2026-12-03', '.cal-item'],
  ['Week', '/calendar?view=week&day=2026-12-03', '.cal-block'],
  ['Day', '/calendar?view=day&day=2026-12-03', '.cal-block'],
])('on desktop an event opens from %s in a dialog over the calendar, which Close leads back to as it was', async (_, at, look) => {
  narrow(false)
  const calls = calendarServer(events())
  const { where } = await open(at)
  const shown = (t: string) => [...page().querySelectorAll<HTMLAnchorElement>(look)].find((e) => e.querySelector('.cal-t')!.textContent === t)
  await waitFor(() => expect(shown('dentist')).toBeDefined())
  const asked = spans(calls).length
  // A day of a series names its day, and an event that does not repeat none.
  expect(shown('training')).toHaveAttribute('href', `${at.replace('/calendar?', '/calendar/2?')}&occurrence=2026-12-03`)
  await userEvent.click(shown('dentist')!)
  await waitFor(() => expect(where()).toBe(at.replace('/calendar?', '/calendar/1?')))
  await waitFor(() => expect(dialog()).not.toBeNull())
  expect(reads(calls)).toEqual(['/api/calendar/1'])
  await waitFor(() => expect(title()).toBe('dentist'))
  // The calendar stays behind it as it was, and is not asked again.
  expect(shown('dentist')).toBeDefined()
  expect(spans(calls)).toHaveLength(asked)

  await userEvent.click(within(dialog()!).getAllByRole('button').at(-1)!)
  await waitFor(() => expect(where()).toBe(at))
  expect(dialog()).toBeNull()
  expect(spans(calls)).toHaveLength(asked)
})

test.each([
  ['Month', '/calendar?day=2026-12-03'],
  ['Week', '/calendar?view=week&day=2026-12-03'],
])('on a phone an event opens from %s as a page, whose way back leads to the calendar as it was', async (_, at) => {
  narrow(true)
  const calls = calendarServer(events())
  const { where } = await open(at)
  const row = () => within(page()).getAllByRole('link').find((a) => a.querySelector('.t1')?.textContent === 'dentist')
  await waitFor(() => expect(row()).toBeDefined())
  await userEvent.click(row()!)
  await waitFor(() => expect(where()).toBe(at.replace('/calendar?', '/calendar/1?')))
  await waitFor(() => expect(page().querySelector('h1')).toHaveTextContent('dentist'))
  expect(dialog()).toBeNull()
  expect(page().querySelector('.cal-tools')).toBeNull()
  expect(reads(calls)).toEqual(['/api/calendar/1'])
  const crumb = page().querySelector<HTMLAnchorElement>('.crumb a')!
  expect(crumb).toHaveAttribute('href', at)
  await userEvent.click(crumb)
  await waitFor(() => expect(where()).toBe(at))
  await waitFor(() => expect(row()).toBeDefined())
})

test('an event opened by its address alone opens over today’s month on desktop, which Close leaves it for, and as a page on a phone', async () => {
  narrow(false)
  let calls = calendarServer(events())
  const desktop = await open('/calendar/1')
  await waitFor(() => expect(title()).toBe('dentist'))
  await waitFor(() => expect(spans(calls).map((c) => c.path)).toEqual(['/api/calendar?from=2026-11-30&to=2027-01-03']))
  await userEvent.click(within(dialog()!).getAllByRole('button').at(-1)!)
  await waitFor(() => expect(desktop.where()).toBe('/calendar'))
  expect(dialog()).toBeNull()
  desktop.unmount()

  narrow(true)
  calls = calendarServer(events())
  await open('/calendar/1')
  await waitFor(() => expect(page().querySelector('h1')).toHaveTextContent('dentist'))
  expect(page().querySelector('.crumb a')).toHaveAttribute('href', '/calendar')
  expect(spans(calls)).toEqual([])
})

test('one day of a series is read with its occurrence, and a day changed on its own says how it differs', async () => {
  narrow(false)
  const calls = calendarServer(events())
  const view = await open('/calendar/2?occurrence=2026-12-03')
  await waitFor(() => expect(title()).toBe('training'))
  expect(lines('ev-rule')).toHaveLength(1)
  expect(lines('ev-differs')).toEqual([])
  view.unmount()

  await open('/calendar/2?occurrence=2026-12-10')
  await waitFor(() => expect(lines('ev-differs')).toHaveLength(1))
  // The series' own times, which the day no longer has.
  expect(lines('ev-differs')[0]).toContain('18:00')
  expect(lines('ev-differs')[0]).toContain('19:00')
  expect(document.querySelector('.ev-lines p')!.textContent).toContain('17:00')
  expect(reads(calls)).toEqual(['/api/calendar/2?occurrence=2026-12-03', '/api/calendar/2?occurrence=2026-12-10'])
})

test('an event that repeats, reached with no day, is read on the day next names, and on its last once none is left', async () => {
  narrow(false)
  let calls = calendarServer(events())
  let view = await open('/calendar/2')
  await waitFor(() => expect(reads(calls)).toEqual(['/api/calendar/2', '/api/calendar/2?occurrence=2026-12-03']))
  await waitFor(() => expect(title()).toBe('training'))
  view.unmount()

  calls = calendarServer([ev(2, 'course', '2026-10-01T18:00', '2026-10-01T19:00', { repeats: 'weekly', times: 4 })])
  view = await open('/calendar/2')
  await waitFor(() => expect(reads(calls)).toEqual(['/api/calendar/2', '/api/calendar/2?occurrence=2026-10-22']))
  await waitFor(() => expect(title()).toBe('course'))
  view.unmount()

  // An event that does not repeat is read once, with no day.
  calls = calendarServer(events())
  await open('/calendar/1')
  await waitFor(() => expect(title()).toBe('dentist'))
  expect(reads(calls)).toEqual(['/api/calendar/1'])
})

test('the quiet line names the project, the change on the server’s clock and a token as a task’s page names one', async () => {
  narrow(false)
  calendarServer(events(), [], { now: { ...wednesday, timezone: 'Europe/Oslo' } })
  const meta = () => [...document.querySelectorAll('.ev-meta > span')].map((s) => s.textContent)
  const view = await open('/calendar/2?occurrence=2026-12-03')
  await waitFor(() => expect(title()).toBe('training'))
  // Changed at 19:40 UTC, which is 20:40 in Oslo; a personal event names no project.
  expect(meta().some((s) => s!.endsWith('20:40'))).toBe(true)
  expect(meta().at(-1)).toBe(from('portal'))
  expect(meta()).not.toContain('garden')
  view.unmount()

  await open('/calendar/1')
  await waitFor(() => expect(title()).toBe('dentist'))
  expect(meta()).toContain('garden')
  expect(meta().at(-1)).toBe(from('web'))
  expect(document.querySelector('.ev-read .md strong')).toHaveTextContent('card')
})

test('each overlap is a line of its own, with the title of what it overlaps', async () => {
  narrow(false)
  calendarServer([
    ev(1, 'meeting', '2026-12-03T09:00', '2026-12-03T11:00'),
    ev(2, 'call', '2026-12-03T09:30', '2026-12-03T10:00'),
    ev(3, 'review', '2026-12-03T10:30', '2026-12-03T12:00'),
    ev(4, 'lunch', '2026-12-03T12:00', '2026-12-03T13:00'),
  ])
  const view = await open('/calendar/1')
  await waitFor(() => expect(lines('ev-overlap')).toHaveLength(2))
  expect(lines('ev-overlap')[0]).toContain('call')
  expect(lines('ev-overlap')[1]).toContain('review')
  view.unmount()

  await open('/calendar/4')
  await waitFor(() => expect(title()).toBe('lunch'))
  expect(lines('ev-overlap')).toEqual([])
})

test('Linked from lists each note and task that links to the event, with its mark, and is absent when none does', async () => {
  narrow(false)
  const notes = [note(3, 5, { title: 'packing list', links: refs('calendar:1') })]
  const tasks = [task(5, 5, { title: 'book the ferry', done_at: '2026-11-30T10:00:00Z', links: refs('calendar:1') })]
  calendarServer(events(), tasks, { modules: ['tasks', 'calendar', 'notes'], notes })
  const rows = () => [...document.querySelectorAll('.ev-read .sect .lrow')]
  const view = await open('/calendar/1')
  await waitFor(() => expect(rows()).toHaveLength(2))
  expect(rows().map((r) => [r.querySelector('a')!.getAttribute('href'), r.querySelector('.mk')!.className, r.textContent])).toEqual([
    ['/notes/3', 'mk m-note', 'packing list'],
    ['/tasks/5', 'mk m-task t-done', 'book the ferry'],
  ])
  view.unmount()

  await open('/calendar/2?occurrence=2026-12-03')
  await waitFor(() => expect(title()).toBe('training'))
  expect(document.querySelector('.ev-read .sect')).toBeNull()
})

test('a hit leads to the event with its mark, among the hits after the tasks’, and Close goes back to the search', async () => {
  narrow(false)
  const notes = [note(3, 5, { title: 'dentist bills' })]
  calendarServer(events(), [task(5, 5, { title: 'call the dentist' })], { modules: ['tasks', 'calendar', 'notes'], notes })
  const { where } = await open('/search?q=dentist')
  await waitFor(() => expect([...page().querySelectorAll('.hits-head')].map((h) => h.textContent)).toEqual(['tasks', 'calendar', 'notes']))
  const hit = page().querySelector<HTMLAnchorElement>('section:nth-of-type(2) a.row')!
  expect(hit).toHaveAttribute('href', '/calendar/1')
  expect(hit.querySelector('.mk')).toHaveClass('m-event')
  expect(hit.querySelector('.t3')).toHaveTextContent('Bring the **card**.')
  expect([...hit.querySelectorAll('.t2 > span')].map((s) => s.textContent).slice(0, 2)).toEqual(['garden', 'event'])
  await userEvent.click(hit)
  await waitFor(() => expect(where()).toBe('/calendar/1'))
  await waitFor(() => expect(title()).toBe('dentist'))
  await userEvent.click(within(dialog()!).getAllByRole('button').at(-1)!)
  await waitFor(() => expect(where()).toBe('/search?q=dentist'))
})

test('a task’s link to an event leads to it, and Add a link finds events through search', async () => {
  narrow(false)
  const calls = calendarServer(events(), [task(5, 5, { title: 'book a time', links: refs('calendar:2') })])
  const { where } = await open('/tasks/5')
  const links = () => page().querySelector<HTMLElement>('.sect')!
  await waitFor(() => expect(links().querySelector('.lrow a')).toHaveAttribute('href', '/calendar/2'))
  expect(links().querySelector('.lrow .mk')).toHaveClass('m-event')

  await userEvent.click(links().querySelector<HTMLElement>('.sect-head .btn')!)
  await userEvent.type(within(links()).getByRole('searchbox'), 'dentist')
  const found = () => [...links().querySelectorAll<HTMLButtonElement>('.fhit')]
  await waitFor(() => expect(found().map((b) => b.querySelector('.t1')!.textContent)).toEqual(['dentist']))
  expect(found()[0].querySelector('.mk')).toHaveClass('m-event')
  await userEvent.click(found()[0])
  await waitFor(() => expect(calls.filter((c) => c.method === 'PATCH').map((c) => c.body)).toEqual([{ links: ['calendar:2', 'calendar:1'] }]))

  await userEvent.click(await waitFor(() => links().querySelector<HTMLAnchorElement>('.lrow a[href="/calendar/2"]')!))
  await waitFor(() => expect(where()).toBe('/calendar/2'))
  await waitFor(() => expect(title()).toBe('training'))
})

const writes = (calls: Call[]) => calls.filter((c) => c.method !== 'GET').map((c) => [c.method, c.path, c.body])
const acts = () => [...document.querySelectorAll<HTMLButtonElement>('.ev-acts button')]
// The question asked is the dialog opened last: its buttons in order, and one of them by its name.
const answers = () => within(screen.getAllByRole('dialog').at(-1)!).getAllByRole('button')
const answer = (name: string) => within(screen.getAllByRole('dialog').at(-1)!).getByRole('button', { name })
const form = () => document.querySelector<HTMLFormElement>('form.evf-form')
const field = (name: string) => form()!.elements.namedItem(name) as HTMLInputElement | null
const save = () => within(form()!).getAllByRole('button').find((b) => b.getAttribute('type') !== 'button')!
const onDay = (date: string) => [...page().querySelectorAll(`.cal-item[data-day="${date}"] .cal-t`)].map((t) => t.textContent)
const item = (date: string, t: string) => [...page().querySelectorAll<HTMLAnchorElement>(`.cal-item[data-day="${date}"]`)].find((e) => e.querySelector('.cal-t')!.textContent === t)!

test('Edit and Delete sit at the head of the dialog on desktop, and stacked at the foot of the page on a phone, Delete in the danger look', async () => {
  narrow(false)
  calendarServer(events())
  const view = await open('/calendar/1')
  await waitFor(() => expect(acts()).toHaveLength(2))
  expect(dialog()!.querySelector('.dialog-head')).toContainElement(acts()[0])
  expect(acts()[1]).toHaveClass('danger')
  view.unmount()

  narrow(true)
  calendarServer(events())
  await open('/calendar/1')
  await waitFor(() => expect(acts()).toHaveLength(2))
  const foot = page().querySelector('.ev-foot')!
  expect(foot).toHaveClass('stack')
  expect(page().querySelector('.ev-read')!.compareDocumentPosition(foot) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(acts()[1]).toHaveClass('danger')
})

test('Edit of an event that repeats asks first, Cancel first; Only this one changes the day it was read on alone, with no project and no rule, and All of them the series from its first day', async () => {
  narrow(false)
  const calls = calendarServer(events())
  const { where } = await open('/calendar/2?occurrence=2026-12-03')
  await waitFor(() => expect(title()).toBe('training'))
  await userEvent.click(acts()[0])
  expect(screen.getAllByRole('dialog')).toHaveLength(2)
  expect(answers()).toHaveLength(3)
  expect(answers()[0]).toBe(answer('Cancel'))
  await userEvent.click(answer('Cancel'))
  expect(screen.getAllByRole('dialog')).toHaveLength(1)
  expect(where()).toBe('/calendar/2?occurrence=2026-12-03')

  await userEvent.click(acts()[0])
  await userEvent.click(answer('Only this one'))
  await waitFor(() => expect(where()).toBe('/calendar/2/edit?occurrence=2026-12-03'))
  await waitFor(() => expect(form()).not.toBeNull())
  expect(['repeats', 'ending', 'area'].map(field)).toEqual([null, null, null])
  expect(form()!.querySelector('.evf-one')).not.toBeNull()
  expect(field('start_date')).toHaveValue('2026-12-03')
  fireEvent.change(field('title')!, { target: { value: 'training, outdoors' } })
  await userEvent.click(save())
  await waitFor(() => expect(where()).toBe('/calendar/2?occurrence=2026-12-03'))
  await waitFor(() => expect(title()).toBe('training, outdoors'))
  // The month behind shows the change at once, on that day alone.
  await waitFor(() => expect(onDay('2026-12-03')).toEqual(['dentist', 'training, outdoors']))
  expect(onDay('2026-12-17')).toEqual(['training'])

  await userEvent.click(acts()[0])
  await userEvent.click(answer('All of them'))
  await waitFor(() => expect(where()).toBe('/calendar/2/edit?occurrence=2026-12-03&series=1'))
  await waitFor(() => expect(form()).not.toBeNull())
  expect(['title', 'start_date', 'repeats', 'area'].map((n) => field(n)!.value)).toEqual(['training', '2026-11-05', 'weekly', 'personal'])
  fireEvent.change(field('where')!, { target: { value: 'the gym' } })
  await userEvent.click(save())
  await waitFor(() => expect(where()).toBe('/calendar/2'))
  expect(writes(calls)).toEqual([
    ['PATCH', '/api/calendar/2?occurrence=2026-12-03', { title: 'training, outdoors' }],
    ['PATCH', '/api/calendar/2', { where: 'the gym' }],
  ])
  await waitFor(() => expect(document.querySelector('.ev-lines')).toHaveTextContent('the gym'))
})

test('Delete of an event that repeats asks first, Keep it first; Only this one cancels the day it was read on, All of them deletes the event, and the calendar shows each at once', async () => {
  narrow(false)
  const calls = calendarServer(events())
  const { where } = await open('/calendar?day=2026-12-03')
  await waitFor(() => expect(onDay('2026-12-03')).toEqual(['dentist', 'training']))
  await userEvent.click(item('2026-12-03', 'training'))
  await waitFor(() => expect(title()).toBe('training'))
  await userEvent.click(acts()[1])
  expect(answers()).toHaveLength(3)
  expect(answers()[0]).toBe(answer('Keep it'))
  expect(answer('Only this one')).toHaveClass('danger')
  expect(answer('All of them')).toHaveClass('danger')
  await userEvent.click(answer('Keep it'))
  expect(writes(calls)).toEqual([])

  await userEvent.click(acts()[1])
  await userEvent.click(answer('Only this one'))
  await waitFor(() => expect(where()).toBe('/calendar?day=2026-12-03'))
  await waitFor(() => expect(onDay('2026-12-03')).toEqual(['dentist']))
  expect(dialog()).toBeNull()

  // The day of 10 December, moved to the Wednesday before, keeps the date it has in its series.
  expect(onDay('2026-12-09')).toEqual(['training'])
  expect(item('2026-12-09', 'training')).toHaveAttribute('href', '/calendar/2?day=2026-12-03&occurrence=2026-12-10')
  await userEvent.click(item('2026-12-09', 'training'))
  await waitFor(() => expect(title()).toBe('training'))
  await userEvent.click(acts()[1])
  await userEvent.click(answer('Only this one'))
  await waitFor(() => expect(onDay('2026-12-09')).toEqual([]))
  expect(onDay('2026-12-17')).toEqual(['training'])

  await userEvent.click(item('2026-12-17', 'training'))
  await waitFor(() => expect(title()).toBe('training'))
  await userEvent.click(acts()[1])
  await userEvent.click(answer('All of them'))
  await waitFor(() => expect(where()).toBe('/calendar?day=2026-12-03'))
  await waitFor(() => expect(onDay('2026-12-17')).toEqual([]))
  expect(writes(calls)).toEqual([
    ['DELETE', '/api/calendar/2?occurrence=2026-12-03', undefined],
    ['DELETE', '/api/calendar/2?occurrence=2026-12-10', undefined],
    ['DELETE', '/api/calendar/2', undefined],
  ])
})

test('an event that repeats, reached with no day, edits and cancels the day next named as Only this one', async () => {
  narrow(false)
  const calls = calendarServer(events())
  const { where } = await open('/calendar/2')
  await waitFor(() => expect(title()).toBe('training'))
  await userEvent.click(acts()[0])
  await userEvent.click(answer('Only this one'))
  await waitFor(() => expect(where()).toBe('/calendar/2/edit?occurrence=2026-12-03'))
  await waitFor(() => expect(form()).not.toBeNull())
  await userEvent.click(within(form()!).getAllByRole('button').find((b) => b.textContent && b.getAttribute('type') === 'button' && b.getAttribute('role') !== 'switch')!)
  await waitFor(() => expect(where()).toBe('/calendar/2?occurrence=2026-12-03'))
  await waitFor(() => expect(acts()).toHaveLength(2))

  await userEvent.click(acts()[1])
  await userEvent.click(answer('Only this one'))
  await waitFor(() => expect(where()).toBe('/calendar'))
  expect(writes(calls)).toEqual([['DELETE', '/api/calendar/2?occurrence=2026-12-03', undefined]])
})

test('Edit of an event that does not repeat opens its form at once, and its Delete asks first, Keep it first, Escape keeping it too, and deletes on the second press', async () => {
  narrow(false)
  const calls = calendarServer(events())
  const { where } = await open('/calendar?day=2026-12-03')
  await waitFor(() => expect(onDay('2026-12-03')).toEqual(['dentist', 'training']))
  await userEvent.click(item('2026-12-03', 'dentist'))
  await waitFor(() => expect(title()).toBe('dentist'))
  await userEvent.click(acts()[0])
  await waitFor(() => expect(where()).toBe('/calendar/1/edit?day=2026-12-03'))
  await waitFor(() => expect(form()).not.toBeNull())
  expect(field('repeats')).toHaveValue('')
  await userEvent.click(within(form()!).getAllByRole('button').find((b) => b.textContent && b.getAttribute('type') === 'button' && b.getAttribute('role') !== 'switch')!)
  await waitFor(() => expect(acts()).toHaveLength(2))

  await userEvent.click(acts()[1])
  expect(answers()).toHaveLength(2)
  expect(answers()[0]).toBe(answer('Keep it'))
  expect(answer('Delete for good')).toHaveClass('danger')
  await userEvent.click(answer('Keep it'))
  await userEvent.click(acts()[1])
  fireEvent(screen.getAllByRole('dialog').at(-1)!, new Event('cancel', { cancelable: true }))
  expect(screen.getAllByRole('dialog')).toHaveLength(1)
  expect(writes(calls)).toEqual([])

  await userEvent.click(acts()[1])
  await userEvent.click(answer('Delete for good'))
  await waitFor(() => expect(where()).toBe('/calendar?day=2026-12-03'))
  await waitFor(() => expect(onDay('2026-12-03')).toEqual(['training']))
  expect(writes(calls)).toEqual([['DELETE', '/api/calendar/1', undefined]])
})

test.each([
  ['/calendar/9', '/calendar'],
  ['/calendar/9/edit', '/calendar/9'],
  ['/calendar/2?occurrence=2026-12-04', '/calendar'],
])('on desktop the dialog of %s, which is no event, has a button that leaves as Escape does', async (at, to) => {
  narrow(false)
  calendarServer(events())
  for (const by of ['button', 'Escape']) {
    const view = await open(at)
    await waitFor(() => expect(within(dialog()!).queryByRole('alert')).not.toBeNull())
    const button = within(dialog()!).getByRole('button')
    if (by === 'button') await userEvent.click(button)
    else fireEvent.keyDown(button, { key: 'Escape' })
    await waitFor(() => expect(view.where()).toBe(to))
    view.unmount()
  }
})

test('a series whose first day was moved is read with no day named', async () => {
  narrow(false)
  const own = { '2026-11-05': { starts: '2026-11-04T17:00', ends: '2026-11-04T18:00' } }
  calendarServer([ev(3, 'swim', '2026-11-05T18:00', '2026-11-05T19:00', { repeats: 'weekly', own })])
  await open('/calendar/3')
  await waitFor(() => expect(title()).toBe('swim'))
  expect(screen.queryByRole('alert')).toBeNull()
})
