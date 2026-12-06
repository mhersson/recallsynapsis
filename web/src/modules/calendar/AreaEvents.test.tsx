import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { open } from '../../test-app.tsx'
import { narrow, type Call } from '../../test-server.ts'
import { calendarServer, ev } from './test-calendar.ts'

afterEach(() => vi.unstubAllGlobals())

const page = () => screen.getByRole('main')
const section = () => page().querySelector<HTMLElement>('.area-events')
const asked = (calls: Call[]) => calls.filter((c) => c.path.startsWith('/api/calendar')).map((c) => c.path)
const rows = () => [...section()!.querySelectorAll('.row')]

// Today is Wednesday 2 December, so the section spans to Tuesday 15 December.
const events = () => [
  ev(1, 'visit', '2026-11-28T10:00', '2026-11-28T14:00', { area: 'garden', repeats: 'weekly' }),
  ev(2, 'long weekend', '2026-12-04', '2026-12-06', { area: 'garden' }),
  ev(3, 'mine', '2026-12-03T09:00', '2026-12-03T10:00'),
  ev(4, 'later', '2026-12-16', '2026-12-16', { area: 'garden' }),
]

test('an area’s events of today and the 13 days after it are a section after Tasks, the soonest first, each leading to its event', async () => {
  narrow(false)
  const calls = calendarServer(events())
  const { where } = await open('/areas/2')
  await waitFor(() => expect(rows()).toHaveLength(3))
  expect(asked(calls)).toEqual(['/api/calendar', '/api/calendar?from=2026-12-02&to=2026-12-15&area=garden'])
  expect([...page().querySelectorAll('.area-parts > section')].map((s) => s.className)).toEqual(['area-tasks', 'area-events'])
  expect(section()!.querySelector('.count')).toHaveTextContent('3')
  expect(rows().map((r) => [r.querySelector('.mk')!.className, r.querySelector('.t1')!.textContent, r.querySelector('a')!.getAttribute('href')])).toEqual([
    ['mk m-event', 'long weekend', '/calendar/2'],
    ['mk m-event', 'visit', '/calendar/1?occurrence=2026-12-05'],
    ['mk m-event', 'visit', '/calendar/1?occurrence=2026-12-12'],
  ])
  const [, times] = rows()[1].querySelectorAll('.t2 > span')
  expect(times.textContent).toContain('10:00')
  expect(times.textContent).toContain('14:00')

  await userEvent.click(rows()[0].querySelector('a')!)
  await waitFor(() => expect(where()).toBe('/calendar/2'))
  await waitFor(() => expect(screen.getByRole('dialog')).toBeInTheDocument())
  await userEvent.click(within(screen.getByRole('dialog')).getAllByRole('button').at(-1)!)
  await waitFor(() => expect(where()).toBe('/areas/2'))

  const calendar = await waitFor(() => section()!.querySelector<HTMLAnchorElement>('.afoot a')!)
  expect(calendar).toHaveAttribute('href', '/calendar?area=garden')
  await userEvent.click(calendar)
  await waitFor(() => expect(where()).toBe('/calendar?area=garden'))
})

test('on a phone the section folds, open when it comes first', async () => {
  narrow(true)
  calendarServer(events(), [], { modules: ['calendar'] })
  const view = await open('/areas/2')
  await waitFor(() => expect(rows()).toHaveLength(3))
  expect(section()!.tagName).toBe('DETAILS')
  expect(section()).toHaveAttribute('open')
  view.unmount()

  calendarServer(events())
  await open('/areas/2')
  await waitFor(() => expect(rows()).toHaveLength(3))
  expect(section()).not.toHaveAttribute('open')
})

test('an area’s page has no events while the calendar is off, and asks for none', async () => {
  narrow(false)
  const calls = calendarServer(events(), [], { modules: ['tasks'] })
  await open('/areas/2')
  await waitFor(() => expect(page().querySelector('.area-tasks')).not.toBeNull())
  expect(section()).toBeNull()
  expect(asked(calls)).toEqual([])
})
