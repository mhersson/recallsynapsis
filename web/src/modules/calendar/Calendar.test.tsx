import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { task } from '../../dev/fixtures.ts'
import { open } from '../../test-app.tsx'
import { FakeEventSource, json, narrow, type Call } from '../../test-server.ts'
import { calendarServer, ev, wednesday } from './test-calendar.ts'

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
const [monthly, weekly, daily] = [0, 1, 2].map((i) => () => page().querySelectorAll<HTMLAnchorElement>('.cal-views a')[i])
// The blocks of the hours, each its title, its day, its column and the columns its day is shared in.
const blocks = () => [...page().querySelectorAll<HTMLElement>('.cal-block')].map((b) => [b.querySelector('.cal-t')!.textContent, b.dataset.day, Number(b.dataset.col), Number(b.dataset.cols)])
const parts = (title: string) => [...page().querySelectorAll<HTMLElement>('.cal-block')].filter((b) => b.querySelector('.cal-t')!.textContent === title)
// Where an entry of the row over the hours is placed: the day it is placed from and the days it spans.
const tops = (title: string) => [...page().querySelectorAll<HTMLElement>('.cal-top .cal-item')].filter((e) => e.querySelector('.cal-t')!.textContent === title).map((e) => [e.dataset.day, Number(e.dataset.days)])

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
  calendarServer([ev(1, 'training', '2026-11-05T18:00', '2026-11-05T19:00', { repeats: 'weekly', own: { '2026-12-10': { starts: '2026-12-09T18:00', ends: '2026-12-09T19:00' } }, cancelled: ['2026-12-17'] })])
  await open('/calendar')
  await waitFor(() => expect(placed('training').map(([d]) => d)).toEqual(['2026-12-03', '2026-12-09', '2026-12-24', '2026-12-31']))
})

test('a day with more than fits keeps all but the last and counts the rest, a month of six weeks fits fewer, and the count opens that day in Day', async () => {
  narrow(false)
  const calls = calendarServer([
    ev(9, 'all day', '2026-12-01', '2026-12-01'),
    ...Array.from({ length: 6 }, (_, i) => ev(i + 1, `meeting ${i}`, `2026-12-01T0${i + 1}:00`, `2026-12-01T0${i + 1}:30`)),
  ])
  const { where } = await open('/calendar?area=personal')
  await waitFor(() => expect(onDay('2026-12-01')).toEqual(['all day', 'meeting 0', 'meeting 1', 'meeting 2']))
  expect(more('2026-12-01')).toBe('3')
  expect(more('2026-12-02')).toBeUndefined()
  await userEvent.click(back())
  await waitFor(() => expect(onDay('2026-12-01')).toEqual(['all day', 'meeting 0', 'meeting 1']))
  expect(more('2026-12-01')).toBe('4')

  await userEvent.click(page().querySelector('.cal-more[data-day="2026-12-01"]')!)
  await waitFor(() => expect(where()).toBe('/calendar?view=day&day=2026-12-01&area=personal'))
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-12-01&to=2026-12-01&area=personal'))
  await waitFor(() => expect(blocks().map(([title]) => title)).toEqual(Array.from({ length: 6 }, (_, i) => `meeting ${i}`)))
  expect(tops('all day')).toEqual([['2026-12-01', 1]])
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
  expect(within(page().querySelector('.cal-list')!).getAllByRole('link').map((a) => a.getAttribute('href'))).toEqual(['/calendar/1?day=2026-12-05', '/tasks/1', '/calendar/2?day=2026-12-05', '/tasks/2'])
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

test('each view asks for its own span, Back, Forward and Today move by a week or a day, and the view lives in the address', async () => {
  narrow(false)
  const calls = calendarServer([])
  const view = await open('/calendar')
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-11-30&to=2027-01-03'))
  expect(monthly()).toHaveAttribute('aria-current', 'page')

  await userEvent.click(weekly())
  await waitFor(() => expect(view.where()).toBe('/calendar?view=week'))
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-11-30&to=2026-12-06'))
  expect(weekly()).toHaveAttribute('aria-current', 'page')
  expect(monthly()).not.toHaveAttribute('aria-current')
  await userEvent.click(forward())
  await waitFor(() => expect(view.where()).toBe('/calendar?view=week&day=2026-12-09'))
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-12-07&to=2026-12-13'))
  await userEvent.click(back())
  await userEvent.click(back())
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-11-23&to=2026-11-29'))

  await userEvent.click(daily())
  await waitFor(() => expect(view.where()).toBe('/calendar?view=day&day=2026-11-25'))
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-11-25&to=2026-11-25'))
  await userEvent.click(forward())
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-11-26&to=2026-11-26'))
  await userEvent.click(back())
  await userEvent.click(back())
  await waitFor(() => expect(view.where()).toBe('/calendar?view=day&day=2026-11-24'))
  await userEvent.click(today())
  await waitFor(() => expect(view.where()).toBe('/calendar?view=day'))
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-12-02&to=2026-12-02'))
  expect(page().querySelectorAll('.cal-col')).toHaveLength(1)
  await userEvent.click(monthly())
  await waitFor(() => expect(view.where()).toBe('/calendar'))
  await waitFor(() => expect(asked(calls).at(-1)).toBe('/api/calendar?from=2026-11-30&to=2027-01-03'))
  view.unmount()

  // Opened again, the address keeps the view, and the views keep the day and the area. The week across the year's end
  // is the 53rd of 2026.
  const again = calendarServer([])
  await open('/calendar?view=week&day=2026-12-31&area=garden')
  await waitFor(() => expect(asked(again)).toEqual(['/api/calendar', '/api/calendar?from=2026-12-28&to=2027-01-03&area=garden']))
  expect([monthly(), weekly(), daily()].map((a) => a.getAttribute('href'))).toEqual([
    '/calendar?day=2026-12-31&area=garden',
    '/calendar?view=week&day=2026-12-31&area=garden',
    '/calendar?view=day&day=2026-12-31&area=garden',
  ])
  expect([...page().querySelectorAll<HTMLElement>('.cal-top .cal-day')].map((d) => d.dataset.day)).toEqual(['2026-12-28', '2026-12-29', '2026-12-30', '2026-12-31', '2027-01-01', '2027-01-02', '2027-01-03'])
  const title = page().querySelector('.cal-title')!
  expect(title.textContent).toContain('2027')
  expect(title.querySelector('.cal-of')!.textContent!.match(/\d+/)![0]).toBe('53')
})

test('events that overlap share their day side by side, two or three, with their start alone, and a short one keeps one line', async () => {
  narrow(false)
  calendarServer([
    ev(1, 'a', '2026-12-02T09:00', '2026-12-02T10:00'),
    ev(2, 'b', '2026-12-02T09:30', '2026-12-02T10:30'),
    ev(3, 'alone', '2026-12-02T17:00', '2026-12-02T18:00'),
    ev(4, 'short', '2026-12-02T12:00', '2026-12-02T12:15'),
    ev(5, 'c', '2026-12-03T13:00', '2026-12-03T16:00'),
    ev(6, 'd', '2026-12-03T13:30', '2026-12-03T14:30'),
    ev(7, 'e', '2026-12-03T14:00', '2026-12-03T15:00'),
  ])
  await open('/calendar?view=week')
  await waitFor(() => expect(blocks()).toHaveLength(7))
  expect(blocks()).toEqual([
    ['a', '2026-12-02', 0, 2],
    ['b', '2026-12-02', 1, 2],
    ['short', '2026-12-02', 0, 1],
    ['alone', '2026-12-02', 0, 1],
    ['c', '2026-12-03', 0, 3],
    ['d', '2026-12-03', 1, 3],
    ['e', '2026-12-03', 2, 3],
  ])
  const times = (title: string) => parts(title)[0].querySelector('.cal-time')!.textContent
  expect([times('a'), times('b'), times('alone'), times('short')]).toEqual(['09:00', '09:30', '17:00-18:00', '12:00'])
  expect(parts('alone')[0]).toHaveClass('two')
  expect(parts('short')[0]).not.toHaveClass('two')
  expect(parts('alone')[0]).toHaveStyle({ top: '680px', height: '40px' })
  expect(parts('a')[0]).toHaveAttribute('href', '/calendar/1?view=week')
})

test('an event with a time is on each day it touches, cut flat at midnight, and one that ends at 00:00 is not on that day', async () => {
  narrow(false)
  calendarServer([
    ev(1, 'party', '2026-12-03T19:00', '2026-12-04T01:00'),
    ev(2, 'late', '2026-12-05T22:00', '2026-12-06T00:00'),
    ev(3, 'trip', '2026-12-01T18:00', '2026-12-03T09:00'),
  ])
  await open('/calendar?view=week')
  await waitFor(() => expect(parts('party')).toHaveLength(2))
  const [evening, night] = parts('party')
  expect([evening.dataset.day, night.dataset.day]).toEqual(['2026-12-03', '2026-12-04'])
  expect(evening).toHaveClass('cut-b')
  expect(evening).not.toHaveClass('cut-t')
  expect(evening).toHaveStyle({ top: '760px', height: '200px' })
  expect(evening.querySelector('.cal-time')!.textContent).toBe('19:00-01:00')
  expect(night).toHaveClass('cut-t')
  expect(night).not.toHaveClass('cut-b')
  expect(night).toHaveStyle({ top: '0px', height: '40px' })
  expect(night.querySelector('.cal-time')!.textContent).toContain('01:00')
  expect(night.querySelector('.cal-time')!.textContent).not.toContain('19:00')

  expect(parts('late').map((p) => p.dataset.day)).toEqual(['2026-12-05'])
  expect(parts('late')[0]).not.toHaveClass('cut-b')
  expect(parts('trip').map((p) => p.dataset.day)).toEqual(['2026-12-01', '2026-12-02', '2026-12-03'])
  expect(parts('trip')[1]).toHaveClass('cut-t', 'cut-b')
  expect(parts('trip')[1]).toHaveStyle({ top: '0px', height: '960px' })
})

test('what has no time is in the row over the hours, a plan of several days across its days, and a task with a time is a line that leads to Tasks', async () => {
  narrow(false)
  calendarServer(
    [ev(1, 'holiday', '2026-12-01', '2026-12-02'), ev(2, 'meeting', '2026-12-02T10:00', '2026-12-02T11:00')],
    [
      task(1, 5, { title: 'plan', planned_from: '2026-12-02' }),
      task(2, 5, { title: 'weekend', planned_from: '2026-12-05', planned_to: '2026-12-08' }),
      task(3, 5, { title: 'call', planned_from: '2026-12-03', planned_time: '14:00' }),
      task(4, 5, { title: 'due', deadline: '2026-12-04' }),
      task(5, 5, { title: 'trip', planned_from: '2026-12-01', planned_to: '2026-12-02', planned_time: '08:00' }),
    ],
  )
  const { where } = await open('/calendar?view=week')
  await waitFor(() => expect(tops('weekend')).toHaveLength(1))
  expect(['holiday', 'trip', 'plan', 'due', 'weekend', 'meeting', 'call'].map(tops)).toEqual([
    [['2026-12-01', 2]],
    [['2026-12-01', 2]],
    [['2026-12-02', 1]],
    [['2026-12-04', 1]],
    [['2026-12-05', 2]],
    [],
    [],
  ])
  expect(page().querySelector('.cal-top .cal-item[data-day="2026-12-05"]')).toHaveClass('cut-r')
  expect(blocks()).toEqual([['meeting', '2026-12-02', 0, 1]])
  const [call] = page().querySelectorAll<HTMLAnchorElement>('.cal-hours .cal-at')
  expect(page().querySelectorAll('.cal-hours .cal-at')).toHaveLength(1)
  expect(call.querySelector('.cal-t')!.textContent).toBe('call')
  expect(call.dataset.day).toBe('2026-12-03')
  expect(call).toHaveStyle({ top: '560px' })
  expect(call.querySelector('.mk')).toHaveClass('m-task')
  expect(call).toHaveAttribute('href', '/tasks/3')
  await userEvent.click(call)
  await waitFor(() => expect(where()).toBe('/tasks/3'))
})

test('now is a line across today alone, at the server’s time, while the browser’s clock says another', async () => {
  // The browser's clock says Friday 4 December at 22:30; the server says Wednesday 2 December at 10:00.
  vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-12-04T22:30:00Z') })
  narrow(false)
  calendarServer([])
  await open('/calendar?view=week')
  await waitFor(() => expect(page().querySelectorAll('.cal-col')).toHaveLength(7))
  const lines = () => [...page().querySelectorAll<HTMLElement>('.cal-now')].map((l) => [l.closest<HTMLElement>('.cal-col')!.dataset.day, l.style.top])
  expect(lines()).toEqual([['2026-12-02', '400px']])
  expect([...page().querySelectorAll<HTMLElement>('.today')].map((d) => d.dataset.day)).toEqual(['2026-12-02', '2026-12-02'])
  await userEvent.click(forward())
  await waitFor(() => expect(page().querySelector('.cal-col')).toHaveAttribute('data-day', '2026-12-07'))
  expect(lines()).toEqual([])
  await userEvent.click(daily())
  await waitFor(() => expect(page().querySelector('.cal-col')).toHaveAttribute('data-day', '2026-12-09'))
  expect(lines()).toEqual([])
  await userEvent.click(today())
  await waitFor(() => expect(page().querySelector('.cal-col')).toHaveAttribute('data-day', '2026-12-02'))
  expect(lines()).toEqual([['2026-12-02', '400px']])
})

test('on a phone the week is a list under a heading for each day that holds something, and Day is the grid', async () => {
  narrow(true)
  calendarServer(
    [
      ev(1, 'long weekend', '2026-12-04', '2026-12-06', { area: 'garden' }),
      ev(2, 'dentist', '2026-12-05T14:30', '2026-12-05T15:15'),
      ev(3, 'party', '2026-12-06T19:00', '2026-12-07T01:00'),
    ],
    [task(1, 5, { title: 'chores', planned_from: '2026-12-02', planned_time: '10:00' })],
  )
  const { where } = await open('/calendar?view=week')
  const days = () => [...page().querySelectorAll<HTMLElement>('.ghd')].map((h) => h.dataset.day)
  const listed = (date: string) =>
    [...page().querySelectorAll(`.ghd[data-day="${date}"] + .cal-list .row`)].map((r) => [r.querySelector('.t1')!.textContent, [...r.querySelectorAll('.t2 > span')].map((s) => s.textContent)])
  await waitFor(() => expect(days()).toEqual(['2026-12-02', '2026-12-04', '2026-12-05', '2026-12-06']))
  expect(page().querySelector('.cal-hgrid')).toBeNull()
  expect(listed('2026-12-02')).toEqual([['chores', ['10:00']]])
  expect(listed('2026-12-05')).toEqual([
    ['long weekend', ['garden', 'Fri-Sun 4-6 Dec']],
    ['dentist', ['14:30-15:15']],
  ])
  expect(listed('2026-12-06').map(([title]) => title)).toEqual(['long weekend', 'party'])
  const [, [party]] = listed('2026-12-06')[1]
  expect(party).toContain('Sun 6 Dec 19:00')
  expect(party).toContain('Mon 7 Dec 01:00')

  // The next week holds the party's last hour alone, which is listed on the day it starts.
  await userEvent.click(forward())
  await waitFor(() => expect(where()).toBe('/calendar?view=week&day=2026-12-09'))
  await waitFor(() => expect(page().querySelector('.empty')).not.toBeNull())
  expect(days()).toEqual([])

  await userEvent.click(daily())
  await userEvent.click(back())
  await userEvent.click(back())
  await waitFor(() => expect(where()).toBe('/calendar?view=day&day=2026-12-07'))
  await waitFor(() => expect(blocks()).toEqual([['party', '2026-12-07', 0, 1]]))
  expect(page().querySelector('.cal-hgrid')).toHaveClass('one')
  expect(page().querySelector('.ghd')).toBeNull()
})

test('a page left open asks the server’s today again each minute, so its line of now moves with no change told', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  narrow(false)
  const now = { ...wednesday }
  calendarServer([], [], { now })
  await open('/calendar?view=day')
  const top = () => page().querySelector<HTMLElement>('.cal-now')?.style.top
  await waitFor(() => expect(top()).toBe('400px'))

  now.time = '10:30'
  await act(() => vi.advanceTimersByTimeAsync(60_000))
  await waitFor(() => expect(top()).toBe('420px'))
})

test('past midnight a page that names no day shows the new day, and marks it as today', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  narrow(false)
  const now = { ...wednesday, time: '23:59' }
  calendarServer([], [], { now })
  await open('/calendar?view=day')
  // The day shown, and the days marked as today.
  const marked = () => [page().querySelector<HTMLElement>('.cal-col')?.dataset.day, [...new Set([...page().querySelectorAll<HTMLElement>('.today')].map((d) => d.dataset.day))]]
  await waitFor(() => expect(marked()).toEqual(['2026-12-02', ['2026-12-02']]))

  Object.assign(now, { date: '2026-12-03', weekday: 'Thursday', time: '00:00' })
  await act(() => vi.advanceTimersByTimeAsync(60_000))
  await waitFor(() => expect(marked()).toEqual(['2026-12-03', ['2026-12-03']]))
})

test('a minute’s read of today that fails leaves the calendar as it was, with no alert', async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  narrow(false)
  calendarServer([])
  await open('/calendar?view=day')
  const top = () => page().querySelector<HTMLElement>('.cal-now')?.style.top
  await waitFor(() => expect(top()).toBe('400px'))

  const served = globalThis.fetch
  const refused: string[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn((path: string, init?: RequestInit) => {
      if (path !== '/api/calendar') return served(path, init)
      refused.push(path)
      return Promise.resolve(json({ error: 'the server is away' }, 503))
    }),
  )
  await act(() => vi.advanceTimersByTimeAsync(60_000))
  await waitFor(() => expect(refused).toHaveLength(1))
  await act(() => vi.advanceTimersByTimeAsync(100))
  expect(screen.queryByRole('alert')).toBeNull()
  expect(top()).toBe('400px')
  expect(page().querySelector('.cal-col')).toHaveAttribute('data-day', '2026-12-02')
})
