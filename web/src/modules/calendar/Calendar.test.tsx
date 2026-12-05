import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { task } from '../../dev/fixtures.ts'
import { open } from '../../test-app.tsx'
import { FakeEventSource, narrow, type Call } from '../../test-server.ts'
import { calendarServer, ev } from './test-calendar.ts'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

const page = () => screen.getByRole('main')
const asked = (calls: Call[]) => calls.filter((c) => c.path.startsWith('/api/calendar')).map((c) => c.path)
const spans = (calls: Call[]) => calls.filter((c) => c.path.startsWith('/api/tasks?from='))
const weeks = () => [...page().querySelectorAll<HTMLElement>('.cal-week')]
const items = (title: string) => [...page().querySelectorAll<HTMLElement>('.cal-item')].filter((e) => e.querySelector('.cal-t')!.textContent === title)
// Where an entry of the month is placed, in each week it is in: the day it is placed from and the days it spans.
const placed = (title: string) => items(title).map((e) => [e.dataset.day, Number(e.dataset.days)])
const onDay = (date: string) => [...page().querySelectorAll(`.cal-item[data-day="${date}"] .cal-t`)].map((t) => t.textContent)
const more = (date: string) => page().querySelector(`.cal-more[data-day="${date}"]`)?.textContent?.match(/\d+/)?.[0]
const [back, forward, today] = [0, 1, 2].map((i) => () => page().querySelectorAll<HTMLButtonElement>('.cal-nav button')[i])

test('the page asks for today with no span, then for the weeks of today’s month, by the server’s clock and never the browser’s', async () => {
  // The browser's clock says June; the server says Wednesday 2 December.
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-06-15T12:00:00Z') })
  narrow(false)
  const calls = calendarServer([ev(1, 'party', '2026-12-31T19:00', '2027-01-01T01:00')])
  const { where } = await open('/calendar')
  await waitFor(() => expect(asked(calls)).toEqual(['/api/calendar', '/api/calendar?from=2026-11-30&to=2027-01-03']))
  expect(where()).toBe('/calendar')
  // Monday first, a row a week with its ISO week, the last of 2026 being its 53rd.
  expect(weeks().map((w) => w.dataset.week)).toEqual(['49', '50', '51', '52', '53'])
  expect(weeks()[0].querySelector('.cal-day')).toHaveAttribute('data-day', '2026-11-30')
  expect(page().querySelector('.cal-day.today')).toHaveAttribute('data-day', '2026-12-02')
  // An event past midnight is on the day it starts alone.
  await waitFor(() => expect(placed('party')).toEqual([['2026-12-31', 1]]))
})

test('Back and Forward move a month and Today comes back, each kept in the address', async () => {
  narrow(false)
  const calls = calendarServer([])
  const { where } = await open('/calendar')
  await waitFor(() => expect(weeks()).toHaveLength(5))
  await userEvent.click(forward())
  await waitFor(() => expect(where()).toBe('/calendar?day=2027-01-01'))
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-12-28&to=2027-01-31'))
  expect(weeks().map((w) => w.dataset.week)).toEqual(['53', '1', '2', '3', '4'])
  await userEvent.click(back())
  await userEvent.click(back())
  await waitFor(() => expect(where()).toBe('/calendar?day=2026-11-01'))
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-10-26&to=2026-12-06'))
  expect(weeks()).toHaveLength(6)
  await userEvent.click(today())
  await waitFor(() => expect(where()).toBe('/calendar'))
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-11-30&to=2027-01-03'))
  expect(asked(calls).filter((p) => p === '/api/calendar')).toHaveLength(1)
})

test('the day and the area live in the address, the area goes with the request and narrows the tasks too', async () => {
  narrow(false)
  const calls = calendarServer(
    [ev(1, 'mine', '2026-11-16T09:00', '2026-11-16T10:00'), ev(2, 'in the garden', '2026-11-17', '2026-11-17', { area: 'garden' })],
    [task(1, 5, { title: 'garden task', planned_from: '2026-11-18', area: 'garden' }), task(2, 5, { title: 'my task', planned_from: '2026-11-18' })],
  )
  const view = await open('/calendar?day=2026-11-15&area=garden')
  await waitFor(() => expect(asked(calls)).toEqual(['/api/calendar', '/api/calendar?from=2026-10-26&to=2026-12-06&area=garden']))
  const area = within(page()).getByRole('combobox')
  expect(area).toHaveValue('garden')
  await waitFor(() => expect(placed('in the garden')).toEqual([['2026-11-17', 1]]))
  expect(placed('garden task')).toEqual([['2026-11-18', 1]])
  expect(placed('mine')).toEqual([])
  expect(placed('my task')).toEqual([])

  await userEvent.selectOptions(area, '')
  await waitFor(() => expect(view.where()).toBe('/calendar?day=2026-11-15'))
  await waitFor(() => expect(placed('my task')).toEqual([['2026-11-18', 1]]))
  expect(placed('mine')).toEqual([['2026-11-16', 1]])
  expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-10-26&to=2026-12-06')
})

test('the switch Tasks hides the tasks and shows them again, as this browser keeps it, and is not there with tasks off', async () => {
  narrow(false)
  const tasks = [task(1, 5, { title: 'planned', planned_from: '2026-12-03' })]
  let calls = calendarServer([], tasks)
  let view = await open('/calendar')
  await waitFor(() => expect(placed('planned')).toHaveLength(1))
  expect(spans(calls).map((c) => c.path)).toEqual(['/api/tasks?from=2026-11-30&to=2027-01-03&limit=500', '/api/tasks?from=2026-11-30&to=2027-01-03&done=true&limit=500'])
  await userEvent.click(within(page()).getByRole('switch'))
  await waitFor(() => expect(placed('planned')).toEqual([]))
  view.unmount()

  // Opened again, the tasks stay hidden and are not asked for until they are shown.
  calls = calendarServer([], tasks)
  view = await open('/calendar')
  await waitFor(() => expect(asked(calls)).toHaveLength(2))
  expect(within(page()).getByRole('switch')).toHaveAttribute('aria-checked', 'false')
  expect(spans(calls)).toEqual([])
  await userEvent.click(within(page()).getByRole('switch'))
  await waitFor(() => expect(placed('planned')).toHaveLength(1))
  view.unmount()

  calls = calendarServer([], tasks, { modules: ['calendar'] })
  await open('/calendar')
  await waitFor(() => expect(asked(calls)).toHaveLength(2))
  expect(within(page()).queryByRole('switch')).toBeNull()
  expect(calls.filter((c) => c.path.startsWith('/api/tasks'))).toEqual([])
})

test('a task is its ring, struck once done, and leads to Tasks, with no button to change it here', async () => {
  narrow(false)
  calendarServer(
    [],
    [
      task(1, 5, { title: 'done', planned_from: '2026-12-03', done_at: '2026-12-03T10:00:00Z' }),
      task(2, 5, { title: 'due', deadline: '2026-12-04' }),
      task(3, 5, { title: 'weekend', planned_from: '2026-12-05', planned_to: '2026-12-08' }),
    ],
  )
  const { where } = await open('/calendar')
  await waitFor(() => expect(items('done')).toHaveLength(1))
  const [done] = items('done')
  expect(done).toHaveClass('done')
  expect(done.querySelector('.mk')).toHaveClass('m-task', 't-done')
  expect(done).toHaveAttribute('href', '/tasks/1')
  expect(items('due')[0].querySelector('.mk')).toHaveClass('m-task')
  // A plan of several days is a bar across them, on into the next week.
  expect(placed('weekend')).toEqual([['2026-12-05', 2], ['2026-12-07', 2]])
  expect(page().querySelectorAll('.cal-month button')).toHaveLength(0)
  await userEvent.click(items('due')[0])
  await waitFor(() => expect(where()).toBe('/tasks/2'))
})

test('an event of whole days is a bar across them, cut flat at the week’s end and going on in the next row', async () => {
  narrow(false)
  calendarServer([ev(1, 'long weekend', '2026-12-04', '2026-12-07', { area: 'garden' }), ev(2, 'birthday', '2026-12-12', '2026-12-12', { repeats: 'yearly' })])
  await open('/calendar')
  await waitFor(() => expect(placed('long weekend')).toHaveLength(2))
  expect(weeks().map((w) => [...w.querySelectorAll<HTMLElement>('.cal-bar')].map((b) => [b.dataset.day, Number(b.dataset.days)]))).toEqual([
    [['2026-12-04', 3]],
    [['2026-12-07', 1], ['2026-12-12', 1]],
    [],
    [],
    [],
  ])
  const [before, after] = items('long weekend')
  expect(before).toHaveClass('cut-r')
  expect(before).not.toHaveClass('cut-l')
  expect(after).toHaveClass('cut-l')
  expect(after).not.toHaveClass('cut-r')
})

test('a day changed on its own is where it now is, and a day cancelled is not there', async () => {
  narrow(false)
  calendarServer([ev(1, 'training', '2026-11-05T18:00', '2026-11-05T19:00', { repeats: 'weekly', moved: { '2026-12-10': ['2026-12-09T18:00', '2026-12-09T19:00'] }, cancelled: ['2026-12-17'] })])
  await open('/calendar')
  await waitFor(() => expect(placed('training').map(([d]) => d)).toEqual(['2026-12-03', '2026-12-09', '2026-12-24', '2026-12-31']))
})

test('a day with more than fits keeps all but the last and counts the rest, and a month of six weeks fits fewer', async () => {
  narrow(false)
  calendarServer([
    ev(9, 'all day', '2026-12-01', '2026-12-01'),
    ...Array.from({ length: 6 }, (_, i) => ev(i + 1, `meeting ${i}`, `2026-12-01T0${i + 1}:00`, `2026-12-01T0${i + 1}:30`)),
  ])
  await open('/calendar')
  await waitFor(() => expect(onDay('2026-12-01')).toEqual(['all day', 'meeting 0', 'meeting 1', 'meeting 2']))
  expect(more('2026-12-01')).toBe('3')
  expect(more('2026-12-02')).toBeUndefined()
  await userEvent.click(back())
  await waitFor(() => expect(onDay('2026-12-01')).toEqual(['all day', 'meeting 0', 'meeting 1']))
  expect(more('2026-12-01')).toBe('4')
})

test('on a phone a day picked lists what it holds, in its order, and a day with nothing says so', async () => {
  narrow(true)
  calendarServer(
    [
      ev(1, 'long weekend', '2026-12-04', '2026-12-06', { area: 'garden' }),
      ev(2, 'dentist', '2026-12-05T14:30', '2026-12-05T15:15'),
      ev(3, 'party', '2026-12-31T19:00', '2027-01-01T01:00'),
    ],
    [task(1, 5, { title: 'chores', planned_from: '2026-12-05', planned_time: '10:00' }), task(2, 5, { title: 'pay', deadline: '2026-12-05' })],
  )
  const { where } = await open('/calendar')
  const picked = () => page().querySelector('.cal-mini [aria-pressed="true"]')
  const pick = (date: string) => userEvent.click(page().querySelector(`.cal-mini [data-day="${date}"]`)!)
  const listed = () => [...page().querySelectorAll('.cal-list .row')].map((r) => [r.querySelector('.t1')!.textContent, [...r.querySelectorAll('.t2 > span')].map((s) => s.textContent)])
  await waitFor(() => expect(page().querySelectorAll('.cal-dot')).toHaveLength(4))
  expect(within(page()).getByRole('link', { name: 'More' })).toHaveAttribute('href', '/more')
  expect(picked()).toHaveAttribute('data-day', '2026-12-02')
  expect(picked()).toHaveClass('today')
  expect([...page().querySelectorAll('.cal-dot')].map((d) => d.parentElement!.dataset.day)).toEqual(['2026-12-04', '2026-12-05', '2026-12-06', '2026-12-31'])
  expect(page().querySelector('.cal-list')).toBeNull()
  expect(page().querySelector('.empty')).not.toBeNull()

  await pick('2026-12-05')
  await waitFor(() => expect(where()).toBe('/calendar?day=2026-12-05'))
  expect(picked()).toHaveAttribute('data-day', '2026-12-05')
  expect(listed().map(([title]) => title)).toEqual(['long weekend', 'chores', 'dentist', 'pay'])
  expect(listed().slice(0, 3).map(([, line]) => line)).toEqual([['garden', 'Fri-Sun 4-6 Dec'], ['10:00'], ['14:30-15:15']])
  expect(within(page().querySelector('.cal-list')!).getAllByRole('link').map((a) => a.getAttribute('href'))).toEqual(['/tasks/1', '/tasks/2'])
  expect(page().querySelectorAll('.cal-list button')).toHaveLength(0)

  await pick('2026-12-31')
  await waitFor(() => expect(listed().map(([title]) => title)).toEqual(['party']))
  expect(listed()[0][1][0]).toContain('Thu 31 Dec 19:00')
  expect(listed()[0][1][0]).toContain('Fri 1 Jan 01:00')
  await pick('2027-01-01')
  await waitFor(() => expect(where()).toBe('/calendar?day=2027-01-01'))
  await waitFor(() => expect(page().querySelector('.empty')).not.toBeNull())
})

test('a change told by the stream is read again', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  narrow(false)
  const events = [ev(1, 'first', '2026-12-03T09:00', '2026-12-03T10:00')]
  const tasks = [task(1, 5, { title: 'a task', planned_from: '2026-12-03' })]
  const calls = calendarServer(events, tasks)
  await open('/calendar')
  await waitFor(() => expect(placed('first')).toHaveLength(1))
  const es = FakeEventSource.all[0]
  await act(async () => es.open())
  events.push(ev(2, 'made by a client', '2026-12-04T09:00', '2026-12-04T10:00'))
  act(() => es.send({ module: 'calendar', kind: 'event', id: 2, area: 1 }))
  await act(() => vi.advanceTimersByTimeAsync(2000))
  await waitFor(() => expect(placed('made by a client')).toEqual([['2026-12-04', 1]]))
  tasks[0].planned_from = tasks[0].planned_to = '2026-12-05'
  act(() => es.send({ module: 'tasks', kind: 'task', id: 1, area: 1 }))
  await act(() => vi.advanceTimersByTimeAsync(2000))
  await waitFor(() => expect(placed('a task')).toEqual([['2026-12-05', 1]]))
  expect(asked(calls).filter((p) => p.includes('from='))).toHaveLength(3)
})

test('Calendar follows Tasks in the side bar with no number, is the first row of More and no tab, and names the tasks only while they are on', async () => {
  const nav = () => within(screen.getByRole('navigation', { name: '' })).getAllByRole('link')
  narrow(false)
  calendarServer([], [], { modules: ['tasks', 'calendar', 'notes'] })
  const desktop = await open('/calendar')
  expect(nav().map((a) => a.getAttribute('href')).slice(0, 3)).toEqual(['/tasks', '/calendar', '/inbox'])
  expect(nav()[1]).toHaveAttribute('aria-current', 'page')
  expect(nav()[1].querySelector('.cnt')).toBeNull()
  desktop.unmount()

  narrow(true)
  const note = async (modules: string[]) => {
    calendarServer([], [], { modules })
    const phone = await open('/more')
    const [row] = within(page()).getAllByRole('link')
    expect(row).toHaveAttribute('href', '/calendar')
    expect(nav().map((a) => a.getAttribute('href'))).not.toContain('/calendar')
    const text = row.querySelector('.mrow-note')!.textContent
    await userEvent.click(row)
    await waitFor(() => expect(phone.where()).toBe('/calendar'))
    expect(nav().find((a) => a.getAttribute('href') === '/more')).toHaveAttribute('aria-current', 'page')
    phone.unmount()
    return text
  }
  const withTasks = await note(['tasks', 'calendar', 'notes'])
  expect(await note(['calendar', 'notes'])).not.toBe(withTasks)
})
