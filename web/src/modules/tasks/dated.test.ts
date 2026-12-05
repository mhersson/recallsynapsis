import { task } from '../../dev/fixtures.ts'
import { dated } from './api.ts'
import { tasksServer } from './test-tasks.ts'

afterEach(() => vi.unstubAllGlobals())

const item = { time: '', deadline: false, done: false, area: 'personal', mark: 'm-task' }

test('the plans and the deadlines of a span are items, the open and the done, each leading to its task', async () => {
  const calls = tasksServer([
    task(1, 5, { title: 'weekend', planned_from: '2026-11-28', planned_to: '2026-11-29', planned_time: '09:00', area: 'garden' }),
    task(2, 5, { title: 'planned and due later', planned_from: '2026-11-30', deadline: '2026-12-09' }),
    task(3, 5, { title: 'due', deadline: '2026-12-06' }),
    task(4, 5, { title: 'done', planned_from: '2026-12-01', done_at: '2026-12-01T10:00:00Z' }),
    task(5, 5, { title: 'later', deadline: '2026-12-07' }),
    task(6, 5, { title: 'soon', list: 'soon' }),
  ])
  const items = await dated('2026-11-29', '2026-12-06')
  expect(calls.map((c) => c.path)).toEqual(['/api/tasks?from=2026-11-29&to=2026-12-06&limit=500', '/api/tasks?from=2026-11-29&to=2026-12-06&done=true&limit=500'])
  expect(items).toEqual([
    { ...item, title: 'weekend', to: '/tasks/1', first: '2026-11-28', last: '2026-11-29', time: '09:00', area: 'garden' },
    { ...item, title: 'planned and due later', to: '/tasks/2', first: '2026-11-30', last: '2026-11-30' },
    { ...item, title: 'due', to: '/tasks/3', first: '2026-12-06', last: '2026-12-06', deadline: true },
    { ...item, title: 'done', to: '/tasks/4', first: '2026-12-01', last: '2026-12-01', done: true, mark: 'm-task t-done' },
  ])
})

test('a span with more than 500 tasks is read on from where each answer ends', async () => {
  const calls = tasksServer(Array.from({ length: 501 }, (_, i) => task(i + 1, 5, { title: `t${i}`, planned_from: '2026-12-01' })))
  expect(await dated('2026-12-01', '2026-12-01')).toHaveLength(501)
  expect(calls.map((c) => c.path).filter((p) => !p.includes('done=true'))).toEqual(['/api/tasks?from=2026-12-01&to=2026-12-01&limit=500', '/api/tasks?from=2026-12-01&to=2026-12-01&limit=500&offset=500'])
})
