import type { ReactNode } from 'react'
import { nameOf } from '../../api/areas.ts'
import type { Area } from '../../api/types.ts'
import { day, period } from '../../components/dates.ts'
import { from } from '../../components/history.ts'
import { ago } from '../../components/time.ts'
import type { Now, Row } from './api.ts'
import type { Group } from './views.ts'

// The name of a task's project, or nothing for a task of the personal area.
export const project = (t: Row, areas: Area[]) => areas.find((a) => a.slug === t.area)?.kind === 'project' && nameOf(areas, t.area)

export function line(t: Row, g: Group, now: Now, areas: Area[], oneArea: boolean): ReactNode[] {
  return [
    !oneArea && project(t, areas),
    t.state === 'unsorted' && <span className="sort-badge">To sort</span>,
    t.state === 'unsorted' && from(t.source),
    t.state === 'unsorted' && ago(t.created_at),
    t.planned_from && (g === 'today' && t.planned_to === t.planned_from ? t.planned_time : `${period(t.planned_from, t.planned_to, now.date)}${t.planned_time && ' ' + t.planned_time}`),
    t.deadline && <span className={t.deadline < now.date ? 'late' : undefined}>due {day(t.deadline, now.date)}</span>,
  ].filter(Boolean)
}
