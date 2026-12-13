import type { ReactNode } from 'react'

export default function Masthead({ title, label, children }: { title: string; label: string; children?: ReactNode }) {
  return (
    <header className="masthead">
      <div>
        <p>{label}</p>
        <h1>{title}</h1>
      </div>
      {children ? <div className="page-head">{children}</div> : <Ridge />}
    </header>
  )
}

function Ridge() {
  return (
    <svg className="ridge" viewBox="0 0 540 100" preserveAspectRatio="xMaxYMax slice" aria-hidden="true" fill="currentColor">
      <circle cx="337" cy="50" r="34" />
      <g stroke="currentColor" fill="none" opacity=".45">
        <circle cx="337" cy="50" r="42" strokeDasharray="1 4" />
        <path d="M234 39h52m-34-6h20m108 15h70m-58-6h29M121 56h49m-15-6h29" />
      </g>
      <path fill="color-mix(in srgb, currentColor 22%, var(--bg-dim))" d="M0 99 94 66l32 7 71-28 26 5 33-15 61 25 30-7 34 8 56-32 57 33 46-12v50H0Z" />
      <path opacity=".5" d="m0 99 109-17 44-15 36 8 42-16 28 9 18-2 42 12 33-7 18 3 41-17 24 3 44-19 61 22v37H0Z" />
      <path fill="var(--bg-dim)" d="M0 100 119 83l46 4 61-12 32 5 42 9 48-6 44-6 35 4 64-17 49 7v29Z" />
      <path d="M0 100 119 83l46 4 61-12 32 5 42 9-129 1-48 10ZM348 90l44-13 35 4 64-17 49 7v29h-92l-32-9Z" />
      <path stroke="currentColor" fill="none" d="M133 93h134m-75 4h47m37-4h21m19 1h46m-36 4h88m-29-5h46" />
      <defs>
        <path id="fir" d="m0 0-4 12h2l-5 10h3l-6 12h9v5h2v-5h9L4 22h3L2 12h2Z" />
      </defs>
      <use href="#fir" x="464" y="48" />
      <use href="#fir" transform="translate(483 29) scale(1.3)" />
      <use href="#fir" transform="translate(503 43) scale(.9)" />
      <use href="#fir" transform="translate(134 65) scale(.6)" />
      <use href="#fir" transform="translate(145 57) scale(.8)" />
    </svg>
  )
}
