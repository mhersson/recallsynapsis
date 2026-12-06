import type { Entry, Module } from '../registry.ts'
import AreaEvents from './AreaEvents.tsx'
import Calendar from './Calendar.tsx'
import { CalendarIcon } from './icons.tsx'
import Notify from './Notify.tsx'

const entry: Entry = { to: '/calendar', label: 'Calendar', icon: <CalendarIcon /> }

export const calendar: Module = {
  name: 'calendar',
  nav: [entry],
  tabs: [],
  // Its line names the tasks only while the tasks module is on, as only then are they beside the events.
  more: [{ ...entry, note: (on) => (on.some((m) => m.name === 'tasks') ? "Your events, with the tasks' plans and deadlines" : 'Your events') }],
  // A new event's form is /calendar/new.
  routes: [
    { path: '/calendar/:id?', element: <Calendar /> },
    { path: '/calendar/:id/edit', element: <Calendar editing /> },
  ],
  section: AreaEvents,
  // A reference is calendar:ID, which names no day; an event has no state to tell and no tag.
  item: (ref) => ({ to: `/calendar/${ref.slice('calendar:'.length)}`, mark: 'm-event' }),
  notify: { label: 'Calendar', body: Notify },
}
