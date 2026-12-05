import Kinds, { type Kind } from '../../components/Notify.tsx'
import type { Hour, Kinds as Held } from './api.ts'

// Each kind, with its hour when it has one, its words and its quiet line.
const kinds: (Kind & { on: keyof Held; value?: Hour })[] = [
  { on: 'start', words: "At a task's start time", note: 'A task with a time reminds at that time.' },
  {
    on: 'morning',
    value: 'morning_at',
    words: 'In the morning, at',
    note: "What the day holds: today's tasks, what is left from earlier and what is overdue. Not sent on a day with nothing.",
  },
  { on: 'deadline', value: 'deadline_at', words: 'A deadline, the day before, at', note: 'The tasks due tomorrow.' },
  { on: 'untimed', value: 'untimed_at', words: 'Planned today with no time, at', note: 'The tasks planned for today with no start time today.' },
]

// The kinds of notification of the tasks.
export default function Notify({ onEntered }: { onEntered: (entered: boolean) => void }) {
  return <Kinds module="tasks" kinds={kinds} onEntered={onEntered} />
}
