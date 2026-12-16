import type { Assistant } from '../../api/types.ts'
import { Icon } from '../../components/icons.tsx'
import { spark } from './glyphs.tsx'

const robot = <Icon><rect x="2" y="4.5" width="12" height="9" rx="3" /><path d="M8 2v2.5M5.5 8v1.5M10.5 8v1.5" /></Icon>
const cat = <Icon><path d="M2 7V2l4 2.5q2-.5 4 0L14 2v5a6.15 5 0 1 1-12 0ZM5 8v1m6-1v1m-3 1v.5" /></Icon>

export default function Avatar({ avatar, name }: Assistant) {
  if (!avatar) return <span className="feed-dot" aria-hidden="true" />
  return (
    <span className="feed-avatar" data-avatar={avatar} aria-hidden="true">
      {avatar === 'initial' ? Array.from(name)[0]?.toUpperCase() || 'A' : { robot, spark, cat }[avatar]}
    </span>
  )
}
