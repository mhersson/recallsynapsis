import type { Entry, Module } from '../registry.ts'
import Calendar from './Calendar.tsx'
import { CalendarIcon } from './icons.tsx'

const entry: Entry = { to: '/calendar', label: 'Calendar', icon: <CalendarIcon /> }

export const calendar: Module = {
  name: 'calendar',
  nav: [entry],
  tabs: [],
  // Its line names the tasks only while the tasks module is on, as only then are they beside the events.
  more: [{ ...entry, note: (on) => (on.some((m) => m.name === 'tasks') ? "Your events, with the tasks' plans and deadlines" : 'Your events') }],
  routes: [{ path: '/calendar/:id?', element: <Calendar /> }],
}
