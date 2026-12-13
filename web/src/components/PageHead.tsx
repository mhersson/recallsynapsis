import type { ReactNode } from 'react'
import Masthead from './Masthead.tsx'

export default function PageHead({ title, label, children }: { title: string; label?: string; children?: ReactNode }) {
  if (label) return <Masthead title={title} label={label}>{children}</Masthead>
  return (
    <div className="page-head">
      <h1>{title}</h1>
      {children && (
        <>
          <span className="spacer" />
          {children}
        </>
      )}
    </div>
  )
}
