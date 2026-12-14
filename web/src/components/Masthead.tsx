import type { ReactNode } from 'react'
import SignalMap from './Map.tsx'
import './Masthead.css'

type Props = { title: string; label: ReactNode; deck?: ReactNode; children?: ReactNode }

export default function Masthead({ title, label, deck, children }: Props) {
  return (
    <header className="masthead">
      <div className="signal-cover">
        <SignalMap />
        <div className="signal-name">
          <div className="daily-kicker">{label}</div>
          <h1>{title}</h1>
          {deck && <div className="daily-deck">{deck}</div>}
        </div>
      </div>
      {children && <div className="page-head">{children}</div>}
    </header>
  )
}
