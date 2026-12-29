import type { Now, Row } from './api.ts'
import { threeMonthsFrom, week } from './dates.ts'

export type View = 'agenda' | 'today' | 'week' | 'soon' | 'later' | 'done'

export const groupNames = {
  left: 'Left from earlier',
  late: 'Overdue',
  today: 'Today',
  week: 'This week',
  soon: 'Soon',
  later: 'Beyond three months',
  markedSoon: 'Marked Soon',
  unscheduled: 'Unscheduled',
}
export type Group = keyof typeof groupNames

export const views: [View, string, Group[]][] = [
  ['agenda', 'Agenda', []],
  ['today', 'Today', ['left', 'late', 'today']],
  ['week', 'Week', ['week']],
  ['soon', 'Soon', ['soon']],
  ['later', 'Later', ['later', 'markedSoon', 'unscheduled']],
  ['done', 'Done', []],
]

// Keep the stored list names compatible with existing tasks and API clients.
export const markers: [Row['list'], string][] = [['', 'None'], ['soon', 'Soon'], ['someday', 'Later']]
export const listNames = Object.fromEntries(markers)

const firstDate = (t: Row) => (t.deadline && (!t.planned_from || t.deadline < t.planned_from) ? t.deadline : t.planned_from)

// A task with both dates belongs to the earliest one. A manual mark only groups undated tasks.
export function groupTasks(tasks: Row[], now: Now) {
  const end = week(now)[1]
  const through = threeMonthsFrom(now.date)
  const groups: Record<Group, Row[]> = { left: [], late: [], today: [], week: [], soon: [], later: [], markedSoon: [], unscheduled: [] }
  for (const t of tasks) {
    const date = firstDate(t)
    if (!date) groups[t.list === 'soon' ? 'markedSoon' : 'unscheduled'].push(t)
    else if (t.deadline && t.deadline < now.date) groups.late.push(t)
    else if (t.planned_to && t.planned_to < now.date) groups.left.push(t)
    else if (date <= now.date) groups.today.push(t)
    else if (date <= end) groups.week.push(t)
    else if (date <= through) groups.soon.push(t)
    else groups.later.push(t)
  }
  return groups
}

// Tasks created together share a timestamp, so the ID breaks ties.
const key = (t: Row) => `${firstDate(t) || '~'} ${t.planned_time || '~'}`
export const order = (a: Row, b: Row) => (key(a) < key(b) ? -1 : key(a) > key(b) ? 1 : a.id - b.id)

export const latest = (a: Row, b: Row) => Date.parse(b.done_at!) - Date.parse(a.done_at!)
