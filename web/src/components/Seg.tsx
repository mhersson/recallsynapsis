import type { ReactNode } from 'react'

// One tab stop for a radio group, with wraparound on the arrow keys.
export default function Seg<T extends string>({ label, options, value, onChange }: { label: string; options: [T, ReactNode][]; value: T; onChange: (v: T) => void }) {
  const selected = Math.max(0, options.findIndex(([v]) => v === value))
  return (
    <div className="seg" role="radiogroup" aria-label={label}>
      {options.map(([v, text], i) => (
        <button
          key={v}
          type="button"
          role="radio"
          aria-checked={v === value}
          className={v === value ? 'on' : undefined}
          tabIndex={selected === i ? 0 : -1}
          onClick={() => onChange(v)}
          onKeyDown={(e) => {
            const step = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0
            if (!step) return
            e.preventDefault()
            const next = (i + step + options.length) % options.length
            const button = e.currentTarget.parentElement!.querySelectorAll('button')[next]
            button.focus()
            onChange(options[next][0])
          }}
        >
          {text}
        </button>
      ))}
    </div>
  )
}
