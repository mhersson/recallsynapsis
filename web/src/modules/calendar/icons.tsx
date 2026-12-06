import { Icon } from '../../components/icons.tsx'

export const CalendarIcon = () => (
  <Icon>
    <rect x="2.5" y="3.5" width="11" height="10" rx="1.5" />
    <path d="M2.5 6.5h11M5.5 2v2.5M10.5 2v2.5" />
  </Icon>
)

export const BackIcon = () => (
  <Icon>
    <path d="m9.5 4-4 4 4 4" />
  </Icon>
)

export const ForwardIcon = () => (
  <Icon>
    <path d="m6.5 4 4 4-4 4" />
  </Icon>
)
