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

// Agenda has a column for the plan or, without one, the deadline. A second date stays under the title.
export function line(t: Row, g: Group, now: Now, areas: Area[], oneArea: boolean): ReactNode[] {
  return [
    !oneArea && project(t, areas),
    g === 'sort' && from(t.source),
    g === 'sort' && ago(t.created_at),
    g !== 'scheduled' && t.planned_from && (g === 'today' && t.planned_to === t.planned_from ? t.planned_time : `${period(t.planned_from, t.planned_to)}${t.planned_time && ' ' + t.planned_time}`),
    (g !== 'scheduled' || t.planned_from) && t.deadline && <span className={t.deadline < now.date ? 'late' : undefined}>due {day(t.deadline)}</span>,
    t.list && t.list !== g && t.list,
  ].filter(Boolean)
}
