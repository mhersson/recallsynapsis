import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { open } from '../../test-app.tsx'
import { narrow, type Call } from '../../test-server.ts'
import { calendarServer, ev, wednesday } from './test-calendar.ts'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const page = () => screen.getByRole('main')
const dialogs = () => screen.queryAllByRole('dialog')
const form = () => document.querySelector<HTMLFormElement>('form.evf-form')
const field = (name: string) => form()!.elements.namedItem(name) as HTMLInputElement | null
const set = (name: string, value: string) => fireEvent.change(field(name)!, { target: { value } })
// Save submits the form, and Cancel is a plain button beside it.
const save = () => within(form()!).getAllByRole('button').find((b) => b.getAttribute('type') !== 'button')!
const cancel = () => within(form()!).getAllByRole('button').find((b) => b.textContent && b.getAttribute('type') === 'button' && b.getAttribute('role') !== 'switch')!
const writes = (calls: Call[]) => calls.filter((c) => c.method !== 'GET').map((c) => [c.method, c.path, c.body])
const spans = (calls: Call[]) => calls.filter((c) => c.path.startsWith('/api/calendar?from='))
const titles = () => [...page().querySelectorAll('.cal-item .cal-t')].map((t) => t.textContent)
const edit = () => userEvent.click(document.querySelectorAll<HTMLButtonElement>('.ev-acts button')[0])

test('New event opens over the calendar, which stays as it was, on the server’s next whole hour in the personal area, whatever area is shown, and sends nothing before Save', async () => {
  narrow(false)
  const calls = calendarServer([ev(1, 'dentist', '2026-12-03T17:30', '2026-12-03T18:00', { area: 'garden' })], [], { now: { ...wednesday, time: '10:40' } })
  const { where } = await open('/calendar?area=garden')
  await waitFor(() => expect(titles()).toEqual(['dentist']))
  const asked = spans(calls).length
  await userEvent.click(page().querySelector<HTMLAnchorElement>('.cal-new')!)
  await waitFor(() => expect(where()).toBe('/calendar/new?area=garden'))
  await waitFor(() => expect(form()).not.toBeNull())
  expect(dialogs()).toHaveLength(1)
  expect(dialogs()[0]).toContainElement(form())
  expect(titles()).toEqual(['dentist'])
  expect(spans(calls)).toHaveLength(asked)
  expect(['title', 'start_date', 'start_time', 'end_date', 'end_time', 'repeats', 'area'].map((n) => field(n)!.value)).toEqual([
    '',
    '2026-12-02',
    '11:00',
    '2026-12-02',
    '12:00',
    '',
    'personal',
  ])
  // An event that does not repeat has no end of its series to give.
  expect(field('ending')).toBeNull()

  await userEvent.type(field('title')!, 'haircut')
  set('where', 'downtown')
  expect(writes(calls)).toEqual([])
  await userEvent.click(save())
  expect(writes(calls)).toEqual([['POST', '/api/calendar', { title: 'haircut', starts: '2026-12-02T11:00', ends: '2026-12-02T12:00', area: 'personal', where: 'downtown' }]])
})

test('once made, the event shows as the server answered it, read, and the calendar behind shows it before the stream tells of it; Close leads back to the calendar', async () => {
  narrow(false)
  const calls = calendarServer([])
  const { where } = await open('/calendar?day=2026-12-02')
  await waitFor(() => expect(page().querySelector('.cal-week')).not.toBeNull())
  await userEvent.click(page().querySelector<HTMLAnchorElement>('.cal-new')!)
  await waitFor(() => expect(form()).not.toBeNull())
  await userEvent.type(field('title')!, 'haircut')
  const asked = spans(calls).length
  await userEvent.click(save())
  await waitFor(() => expect(where()).toBe('/calendar/1?day=2026-12-02'))
  await waitFor(() => expect(dialogs()[0].querySelector('h2')).toHaveTextContent('haircut'))
  expect(form()).toBeNull()
  await waitFor(() => expect(titles()).toEqual(['haircut']))
  expect(spans(calls)).toHaveLength(asked + 1)
  expect(calls.indexOf(spans(calls).at(-1)!)).toBeGreaterThan(calls.findIndex((c) => c.method === 'POST'))

  await userEvent.click(within(dialogs()[0]).getAllByRole('button').at(-1)!)
  await waitFor(() => expect(where()).toBe('/calendar?day=2026-12-02'))
  expect(dialogs()).toHaveLength(0)
})

test('All day takes the times away, with the line of the time zone, and sends the dates alone', async () => {
  narrow(false)
  const calls = calendarServer([])
  await open('/calendar/new')
  await waitFor(() => expect(form()).not.toBeNull())
  expect(form()!.querySelector('.evf-note')).not.toBeNull()
  await userEvent.type(field('title')!, 'holiday')
  await userEvent.click(form()!.querySelector<HTMLButtonElement>('[role="switch"]')!)
  expect(field('start_time')).toBeNull()
  expect(field('end_time')).toBeNull()
  expect(form()!.querySelector('.evf-note')).toBeNull()
  set('end_date', '2026-12-04')
  await userEvent.click(save())
  expect(writes(calls)).toEqual([['POST', '/api/calendar', { title: 'holiday', starts: '2026-12-02', ends: '2026-12-04', area: 'personal' }]])
})

test.each([
  ['until', '2027-06-30', { until: '2027-06-30' }],
  ['times', '10', { times: 10 }],
])('a series is made with an end on a date or after a number of times: %s', async (ending, value, sent) => {
  narrow(false)
  const calls = calendarServer([])
  await open('/calendar/new')
  await waitFor(() => expect(form()).not.toBeNull())
  await userEvent.type(field('title')!, 'training')
  await userEvent.selectOptions(field('repeats')!, 'weekly')
  expect(field('ending')).toHaveValue('')
  await userEvent.selectOptions(field('ending')!, ending)
  expect(field(ending)).toHaveFocus()
  set(ending, value)
  await userEvent.click(save())
  expect(writes(calls)).toEqual([['POST', '/api/calendar', { title: 'training', starts: '2026-12-02T11:00', ends: '2026-12-02T12:00', repeats: 'weekly', area: 'personal', ...sent }]])
})

test('Edit sends only the fields that differ from the event as the editing began, and Save with none sends nothing; moving the start moves the end with it', async () => {
  narrow(false)
  const calls = calendarServer([ev(1, 'dentist', '2026-12-03T17:30', '2026-12-03T20:00', { area: 'garden', where: 'clinic', description: 'Bring the card.' })])
  const { where } = await open('/calendar/1?day=2026-12-03')
  await waitFor(() => expect(titles()).toEqual(['dentist']))
  const asked = spans(calls).length
  await edit()
  await waitFor(() => expect(where()).toBe('/calendar/1/edit?day=2026-12-03'))
  await waitFor(() => expect(form()).not.toBeNull())
  // The form takes the read's place over the calendar, which stays as it was.
  expect(spans(calls)).toHaveLength(asked)
  expect(dialogs()).toHaveLength(1)
  expect(['title', 'start_date', 'start_time', 'end_date', 'end_time', 'area', 'where', 'description'].map((n) => field(n)!.value)).toEqual([
    'dentist',
    '2026-12-03',
    '17:30',
    '2026-12-03',
    '20:00',
    'garden',
    'clinic',
    'Bring the card.',
  ])
  await userEvent.click(save())
  await waitFor(() => expect(where()).toBe('/calendar/1?day=2026-12-03'))
  expect(writes(calls)).toEqual([])

  await waitFor(() => expect(document.querySelector('.ev-acts')).not.toBeNull())
  await edit()
  await waitFor(() => expect(form()).not.toBeNull())
  set('where', '  the new clinic ')
  set('start_time', '18:00')
  expect(field('end_time')).toHaveValue('20:30')
  await userEvent.click(save())
  await waitFor(() => expect(where()).toBe('/calendar/1?day=2026-12-03'))
  expect(writes(calls)).toEqual([['PATCH', '/api/calendar/1', { where: 'the new clinic', starts: '2026-12-03T18:00', ends: '2026-12-03T20:30' }]])
  await waitFor(() => expect(document.querySelector('.ev-lines')).toHaveTextContent('the new clinic'))
})

test('a save the server refuses keeps what was entered, with the server’s line above Save, and a second Save sends it again', async () => {
  const turn = narrow(false)
  const calls = calendarServer([ev(1, 'dentist', '2026-12-03T17:30', '2026-12-03T20:00')])
  const { where } = await open('/calendar/1/edit')
  await waitFor(() => expect(form()).not.toBeNull())
  set('end_date', '2026-12-01')
  set('title', 'dentist again')
  await userEvent.click(save())
  const alert = await within(form()!).findByRole('alert')
  expect(alert.compareDocumentPosition(save()) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  act(() => turn(true))
  expect(within(form()!).getByRole('alert')).toBeVisible()
  expect(field('title')).toHaveValue('dentist again')
  expect(field('end_date')).toHaveValue('2026-12-01')
  expect(where()).toBe('/calendar/1/edit')

  await userEvent.click(save())
  const sent = { title: 'dentist again', ends: '2026-12-01T20:00' }
  expect(writes(calls)).toEqual([
    ['PATCH', '/api/calendar/1', sent],
    ['PATCH', '/api/calendar/1', sent],
  ])
})

test('leaving the form with a change asks once, Escape too, and Cancel leaves for the event read, sending nothing and asking nothing', async () => {
  narrow(false)
  const calls = calendarServer([ev(1, 'dentist', '2026-12-03T17:30', '2026-12-03T20:00')])
  const { where } = await open('/calendar/1/edit')
  await waitFor(() => expect(form()).not.toBeNull())
  set('title', 'dentist again')
  const away = within(screen.getAllByRole('navigation')[0]).getAllByRole('link').find((a) => a.getAttribute('href') === '/search')!
  await userEvent.click(away)
  expect(dialogs()).toHaveLength(2)
  await userEvent.click(within(dialogs()[1]).getAllByRole('button')[0])
  expect(dialogs()).toHaveLength(1)
  expect(where()).toBe('/calendar/1/edit')

  fireEvent(dialogs()[0], new Event('cancel', { cancelable: true }))
  expect(dialogs()).toHaveLength(2)
  await userEvent.click(within(dialogs()[1]).getAllByRole('button')[0])
  expect(field('title')).toHaveValue('dentist again')

  await userEvent.click(cancel())
  await waitFor(() => expect(where()).toBe('/calendar/1'))
  await waitFor(() => expect(dialogs()[0]?.querySelector('h2')).toHaveTextContent('dentist'))
  expect(dialogs()).toHaveLength(1)
  expect(writes(calls)).toEqual([])
})

test('on a phone the form is a page, Save above Cancel, with the way back to the calendar, headed when it makes an event and with no heading when it changes one', async () => {
  narrow(true)
  let calls = calendarServer([])
  const made = await open('/calendar/new?day=2026-12-05')
  await waitFor(() => expect(form()).not.toBeNull())
  expect(dialogs()).toHaveLength(0)
  expect(page()).toContainElement(form())
  expect(page().querySelector('h1')).not.toBeNull()
  expect(page().querySelector('.crumb a')).toHaveAttribute('href', '/calendar?day=2026-12-05')
  expect(within(form()!).getAllByRole('button').filter((b) => b.getAttribute('role') !== 'switch')).toEqual([save(), cancel()])
  // Opened by its address, the form asks the list with no span for the server's today.
  expect(calls.filter((c) => c.path.startsWith('/api/calendar')).map((c) => c.path)).toEqual(['/api/calendar'])
  made.unmount()

  calls = calendarServer([ev(1, 'dentist', '2026-12-03T17:30', '2026-12-03T20:00')])
  const { where } = await open('/calendar/1')
  await waitFor(() => expect(document.querySelector('.ev-foot')).not.toBeNull())
  await edit()
  await waitFor(() => expect(where()).toBe('/calendar/1/edit'))
  await waitFor(() => expect(form()).not.toBeNull())
  expect(page().querySelector('h1')).toBeNull()
  expect(dialogs()).toHaveLength(0)
  await userEvent.click(cancel())
  await waitFor(() => expect(where()).toBe('/calendar/1'))
  await waitFor(() => expect(page().querySelector('h1')).toHaveTextContent('dentist'))
  expect(writes(calls)).toEqual([])
})

test('the quiet line says the calendar holds nothing while there is no event at all, and not for a month that is empty, and goes once the first is made', async () => {
  narrow(false)
  const none = () => page().querySelector('.sub .cal-none')
  calendarServer([ev(1, 'party', '2027-03-01T19:00', '2027-03-01T23:00')])
  const view = await open('/calendar')
  await waitFor(() => expect(page().querySelector('.cal-week')).not.toBeNull())
  expect(titles()).toEqual([])
  expect(none()).toBeNull()
  view.unmount()

  calendarServer([])
  await open('/calendar')
  await waitFor(() => expect(none()).not.toBeNull())
  await userEvent.click(page().querySelector<HTMLAnchorElement>('.cal-new')!)
  await waitFor(() => expect(form()).not.toBeNull())
  await userEvent.type(field('title')!, 'haircut')
  await userEvent.click(save())
  await waitFor(() => expect(titles()).toEqual(['haircut']))
  expect(none()).toBeNull()
})

test('a series changed from an end on a date to an end after a number of times sends both in one change', async () => {
  narrow(false)
  const calls = calendarServer([ev(2, 'course', '2026-11-05T18:00', '2026-11-05T19:00', { repeats: 'weekly', until: '2027-06-30' })])
  await open('/calendar/2/edit?occurrence=2026-12-03&series=1')
  await waitFor(() => expect(form()).not.toBeNull())
  expect(field('start_date')).toHaveValue('2026-11-05')
  expect(field('ending')).toHaveValue('until')
  expect(field('until')).toHaveValue('2027-06-30')
  await userEvent.selectOptions(field('ending')!, 'times')
  set('times', '30')
  await userEvent.click(save())
  expect(writes(calls)).toEqual([['PATCH', '/api/calendar/2', { until: '', times: 30 }]])
})

test.each([
  ['/calendar/new', ['POST', '/api/calendar', { title: 'haircut', starts: '2026-12-02T11:00', ends: '2026-12-02T12:00', area: 'personal', description: 'Short' }]],
  ['/calendar/1/edit', ['PATCH', '/api/calendar/1', { title: 'haircut', description: 'Short' }]],
])('turning a phone while %s is open keeps what was typed, and Save sends it once', async (path, sent) => {
  const turn = narrow(true)
  const calls = calendarServer([ev(1, 'dentist', '2026-12-03T17:30', '2026-12-03T20:00')])
  await open(path)
  await waitFor(() => expect(form()).not.toBeNull())
  set('title', 'haircut')
  set('description', 'Short')

  for (const phone of [false, true]) {
    act(() => turn(phone))
    await waitFor(() => expect(form()).not.toBeNull())
    expect(dialogs()).toHaveLength(phone ? 0 : 1)
    expect([field('title')!.value, field('description')!.value]).toEqual(['haircut', 'Short'])
  }

  await userEvent.click(save())
  await waitFor(() => expect(writes(calls)).toHaveLength(1))
  expect(writes(calls)).toEqual([sent])
})

test('the end follows the start, as far, when the start date was empty on the way to the next', async () => {
  narrow(false)
  calendarServer([])
  await open('/calendar/new')
  await waitFor(() => expect(form()).not.toBeNull())
  set('end_date', '2026-12-03')

  for (const [date, end] of [
    ['2026-11-28', '2026-11-29'],
    ['2026-12-05', '2026-12-06'],
  ]) {
    const was = field('end_date')!.value
    set('start_date', '')
    expect(field('end_date')).toHaveValue(was)
    set('start_date', date)
    expect([field('end_date')!.value, field('end_time')!.value]).toEqual([end, '12:00'])
  }
})

test('Escape on the question before leaving keeps editing, however many times, with the form, its entry and the address as they were', async () => {
  narrow(false)
  calendarServer([ev(1, 'dentist', '2026-12-03T17:30', '2026-12-03T20:00')])
  const { where } = await open('/calendar/1/edit')
  await waitFor(() => expect(form()).not.toBeNull())
  set('title', 'dentist again')

  for (const by of ['cancel', 'Escape', 'cancel', 'Escape']) {
    fireEvent(dialogs()[0], new Event('cancel', { cancelable: true }))
    expect(dialogs()).toHaveLength(2)
    if (by === 'cancel') fireEvent(dialogs()[1], new Event('cancel', { cancelable: true }))
    else fireEvent.keyDown(within(dialogs()[1]).getAllByRole('button')[0], { key: 'Escape' })
    expect(dialogs()).toHaveLength(1)
    expect(dialogs()[0]).toHaveAttribute('open')
    expect(dialogs()[0]).toContainElement(form())
    expect(field('title')).toHaveValue('dentist again')
    expect(where()).toBe('/calendar/1/edit')
  }
})

test('the question about an unsaved edit survives a switch to the phone layout and back', async () => {
  const turn = narrow(false)
  const calls = calendarServer([])
  const { where } = await open('/calendar/new')
  await waitFor(() => expect(form()).not.toBeNull())
  set('title', 'draft')
  fireEvent.keyDown(field('title')!, { key: 'Escape' })
  expect(dialogs()).toHaveLength(2)
  act(() => turn(true))
  expect(dialogs()).toHaveLength(1)
  const show = vi.spyOn(HTMLDialogElement.prototype, 'showModal')
  act(() => turn(false))
  expect(dialogs()).toHaveLength(2)
  expect(show.mock.contexts.at(-1)).toBe(dialogs()[1])
  await userEvent.click(within(dialogs()[1]).getAllByRole('button')[0])
  expect(dialogs()).toHaveLength(1)
  expect(field('title')).toHaveValue('draft')
  expect(where()).toBe('/calendar/new')
  expect(writes(calls)).toEqual([])
})

test('turning a phone during a save keeps Save disabled and opens the saved event when the answer arrives', async () => {
  const turn = narrow(true)
  const calls = calendarServer([ev(1, 'dentist', '2026-12-03T17:30', '2026-12-03T20:00')])
  const { where } = await open('/calendar/1/edit')
  await waitFor(() => expect(form()).not.toBeNull())
  set('where', 'new address')
  const answer = vi.mocked(fetch).getMockImplementation()!
  let release!: () => void
  vi.mocked(fetch).mockImplementationOnce((...args) => new Promise<Response>((resolve) => (release = () => resolve(answer(...args)))))

  await userEvent.click(save())
  expect(save()).toBeDisabled()
  act(() => turn(false))
  expect(save()).toBeDisabled()
  release()
  await waitFor(() => expect(where()).toBe('/calendar/1'))
  expect(writes(calls)).toEqual([['PATCH', '/api/calendar/1', { where: 'new address' }]])
})
