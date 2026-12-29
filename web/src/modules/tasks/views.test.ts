import { task } from '../../dev/fixtures.ts'
import type { Now, Row } from './api.ts'
import { groupTasks, order } from './views.ts'

const on = (date: string, week_start = 'monday'): Now => ({ date, weekday: '', time: '10:00', timezone: 'UTC', week_start })
const ids = (rows: Row[]) => rows.map((t) => t.id)

test('each open task has one group, with the earlier of plan and deadline taking priority over a marker', () => {
  const tasks = [
    task(1, 9, {}),
    task(2, 8, { planned_from: '2026-11-21', planned_to: '2026-11-22', deadline: '2026-11-29' }),
    task(3, 7, { deadline: '2026-11-20', planned_from: '2027-11-23' }),
    task(4, 6, { planned_from: '2026-11-21', planned_to: '2026-11-27' }),
    task(5, 5, { deadline: '2026-11-23' }),
    task(6, 4, { planned_from: '2026-11-28', planned_to: '2026-11-30', list: 'soon' }),
    task(7, 3, { planned_from: '2026-11-30', deadline: '2027-11-01', list: 'someday' }),
    task(8, 2, { planned_from: '2027-11-30', deadline: '2026-11-25' }),
    task(9, 1, { deadline: '2027-11-29', list: 'soon' }),
    task(10, 0, { list: 'soon' }),
    task(11, 0, { list: 'someday' }),
  ]
  const groups = groupTasks(tasks.sort(order), on('2026-11-23'))
  expect(Object.fromEntries(Object.entries(groups).map(([g, rows]) => [g, ids(rows)]))).toEqual({
    left: [2], late: [3], today: [4, 5], week: [8, 6], soon: [7], later: [9], markedSoon: [10], unscheduled: [1, 11],
  })
})

test('the configured week ends immediately before Soon, even on the last day of the week', () => {
  const tasks = [
    task(1, 0, { planned_from: '2026-11-28', planned_to: '2026-11-29' }),
    task(2, 0, { deadline: '2026-11-29' }),
    task(3, 0, { planned_from: '2026-11-30' }),
  ]
  const friday = groupTasks(tasks, on('2026-11-27', 'sunday'))
  expect(ids(friday.week)).toEqual([1])
  expect(ids(friday.soon)).toEqual([2, 3])
  const saturday = groupTasks(tasks, on('2026-11-28'))
  expect(ids(saturday.today)).toEqual([1])
  expect(ids(saturday.week)).toEqual([2])
  const sunday = groupTasks(tasks, on('2026-11-29'))
  expect(ids(sunday.today)).toEqual([1, 2])
  expect(sunday.week).toEqual([])
  expect(ids(sunday.soon)).toEqual([3])
  expect(ids(groupTasks(tasks, on('2026-11-29', 'sunday')).week)).toEqual([3])
})

test.each([
  ['2026-11-23', '2027-02-23', '2027-02-24'],
  ['2026-11-30', '2027-02-28', '2027-03-01'],
  ['2027-11-30', '2028-02-29', '2028-03-01'],
  ['2027-01-31', '2027-04-30', '2027-05-01'],
])('Soon includes three calendar months from %s, with Later starting the next day', (today, last, next) => {
  const groups = groupTasks([task(1, 0, { deadline: last }), task(2, 0, { planned_from: next })], on(today))
  expect(ids(groups.soon)).toEqual([1])
  expect(ids(groups.later)).toEqual([2])
})
