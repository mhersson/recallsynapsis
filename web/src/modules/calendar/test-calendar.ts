import type { Area, Session } from '../../api/types.ts'
import { NOW, answerTasks, listEvents, type Series, type task } from '../../dev/fixtures.ts'
import { fakeServer, json } from '../../test-server.ts'
import type { Now } from './api.ts'

const areas: Area[] = [
  { id: 1, kind: 'personal', name: 'Personal', slug: 'personal', brief: '', brief_revision: 0, brief_changed_at: null, brief_changed_by: '', archived: false },
  { id: 2, kind: 'project', name: 'garden', slug: 'garden', brief: '', brief_revision: 0, brief_changed_at: null, brief_changed_by: '', archived: false },
]

// The server's today: Wednesday 2 December 2026, in week 49.
export const wednesday: Now = { date: '2026-12-02', weekday: 'Wednesday', time: '10:00', timezone: 'UTC', week: 49 }

// An event of the personal area unless more names another.
export const ev = (id: number, title: string, starts: string, ends: string, more: Partial<Series> = {}): Series => ({ id, title, area: 'personal', starts, ends, ...more })

// A server with the modules on, tasks and the calendar unless told, that answers the list of events and the tasks routes
// from what it is given, as the server does, on the day now gives.
export function calendarServer(events: Series[], tasks: ReturnType<typeof task>[] = [], { now = wednesday, modules = ['tasks', 'calendar'] } = {}) {
  const session: Session = { user: { name: 'ada' }, modules, version: '1.2.3', timezone: 'UTC', last_backup: null }
  return fakeServer((c) => {
    const url = new URL(c.path, 'http://here')
    if (c.path === '/api/session') return json(session)
    if (c.path.startsWith('/api/areas')) return json({ areas })
    if (url.pathname === '/api/calendar') return json(listEvents(events, url.searchParams, now))
    if (!c.path.startsWith('/api/tasks')) return
    const [status, body] = answerTasks(tasks, c.method, url, (c.body ?? {}) as Record<string, unknown>, { ...NOW, date: now.date, weekday: now.weekday }, () => {})
    return json(body, status)
  })
}
