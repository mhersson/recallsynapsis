import type { Area, Session } from '../../api/types.ts'
import { NOW, answerEvents, answerTasks, eventOf, listEvents, searchEvents, searchNotes, searchTasks, type Series, type task } from '../../dev/fixtures.ts'
import type { Note } from '../notes/api.ts'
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

// A server with the modules on, tasks and the calendar unless told, that answers the list of events, an event in full,
// with what links to it among the notes and the tasks, the making, changing, cancelling and deleting of events in events, the tasks routes, with their links resolved, and a search of the
// notes, the events and the tasks, in that order, from what it is given, as the server does, on the day now gives.
export function calendarServer(events: Series[], tasks: ReturnType<typeof task>[] = [], { now = wednesday, modules = ['tasks', 'calendar'], notes = [] as Note[] } = {}) {
  const session: Session = { user: { name: 'ada' }, modules, version: '1.2.3', timezone: 'UTC', last_backup: null }
  return fakeServer((c) => {
    const url = new URL(c.path, 'http://here')
    if (c.path === '/api/session') return json(session)
    if (c.path.startsWith('/api/areas')) return json({ areas })
    if (url.pathname === '/api/calendar' && c.method === 'GET') return json(listEvents(events, url.searchParams, now))
    if (url.pathname.startsWith('/api/calendar')) {
      const [status, body] =
        c.method === 'GET'
          ? eventOf(events, Number(url.pathname.slice('/api/calendar/'.length)), url.searchParams.get('occurrence') ?? '', now, notes, tasks)
          : answerEvents(events, c.method, url, (c.body ?? {}) as Record<string, unknown>, now, () => {}, notes, tasks)
      return status === 204 ? new Response(null, { status }) : json(body, status)
    }
    if (url.pathname === '/api/search') {
      const [q, area] = [url.searchParams.get('q')!, url.searchParams.get('area')]
      const groups = [
        { module: 'notes', hits: searchNotes(notes, q, area) },
        { module: 'calendar', hits: searchEvents(events, q, area) },
        { module: 'tasks', hits: searchTasks(tasks, q, area) },
      ]
      return json({ groups: groups.filter((g) => g.hits.length) })
    }
    if (!c.path.startsWith('/api/tasks')) return
    const [status, body] = answerTasks(tasks, c.method, url, (c.body ?? {}) as Record<string, unknown>, { ...NOW, date: now.date, weekday: now.weekday }, () => {}, notes, [], events)
    return json(body, status)
  })
}
