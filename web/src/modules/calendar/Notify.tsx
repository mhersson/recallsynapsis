import Kinds, { type Kind } from '../../components/Notify.tsx'
import type { Kinds as Held } from './api.ts'

// Each kind, with how long before or its hour, its words and its quiet line.
const kinds: (Kind & { on: keyof Held; value: keyof Held })[] = [
  {
    on: 'before',
    value: 'before_minutes',
    choices: [
      [0, 'At the start'],
      [5, '5 minutes'],
      [10, '10 minutes'],
      [15, '15 minutes'],
      [30, '30 minutes'],
      [60, '1 hour'],
    ],
    words: 'Before an event starts',
    note: 'An event with a time reminds that long before it starts.',
  },
  { on: 'morning', value: 'morning_at', words: 'In the morning, at', note: "The day's events, those that last all day first. Not sent on a day with nothing." },
]

// The kinds of notification of the calendar.
export default function Notify({ onEntered }: { onEntered: (entered: boolean) => void }) {
  return <Kinds module="calendar" kinds={kinds} onEntered={onEntered} />
}
