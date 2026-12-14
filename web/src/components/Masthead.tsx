import type { ReactNode } from 'react'

export default function Masthead({ title, label, children }: { title: string; label: string; children?: ReactNode }) {
  return (
    <header className="masthead">
      <div className="cover">
        <Library />
        <div className="cover-title">
          <p>{label}</p>
          <h1>{title}</h1>
        </div>
      </div>
      {children && <div className="page-head">{children}</div>}
    </header>
  )
}

// The reading room above the fjord. The left edge fades into the title's sky.
function Library() {
  return (
    <svg className="landscape" viewBox="0 0 820 160" preserveAspectRatio="xMaxYMid slice" aria-hidden="true" fill="var(--pines)">
      <defs>
        <linearGradient id="dusk" x2="0" y2="1">
          <stop stopColor="var(--sky)" />
          <stop offset=".44" stopColor="var(--haze)" />
          <stop offset=".71" stopColor="var(--lake)" />
          <stop offset="1" stopColor="var(--sun)" />
        </linearGradient>
        <radialGradient id="glow">
          <stop stopColor="var(--snow)" />
          <stop offset=".4" stopColor="var(--sun)" />
          <stop offset="1" stopColor="var(--sun)" stopOpacity="0" />
        </radialGradient>
        <linearGradient id="water" x2="0" y2="1">
          <stop stopColor="var(--lake)" />
          <stop offset="1" stopColor="var(--ridge)" />
        </linearGradient>
        <linearGradient id="copper-roof">
          <stop stopColor="var(--snow)" />
          <stop offset=".15" stopColor="var(--sun)" />
          <stop offset=".42" stopColor="var(--ridge)" />
          <stop offset="1" stopColor="var(--pines)" />
        </linearGradient>
        <path id="fir" d="M0 0-3 12l2-1-5 11 3-1-5 11 4-2-6 12 9-2v6h2v-6l9 2-6-12 4 2-5-11 3 1-5-11 2 1Z" />
        <g id="grove">
          <use href="#fir" transform="translate(0 20) scale(.6)" />
          <use href="#fir" x="10" />
          <use href="#fir" transform="translate(21 11) scale(.8)" />
          <use href="#fir" transform="translate(30 22) scale(.52)" />
        </g>
        <path id="glint" d="M0-6 1-1 5 0 1 1 0 6-1 1-5 0-1-1Z" />
        <pattern id="sky-specks" width="180" height="77" patternUnits="userSpaceOnUse">
          <path stroke="var(--stars)" strokeLinecap="round" d="M4 8h.1M30 34h.1M86 13h.1M105 70h.1M154 38h.1M139 62h.1M24 48h.1M73 34h.1M117 32h.1M56 61h.1M137 5h.1M168 21h.1" />
          <path stroke="var(--stars)" strokeWidth="2" strokeLinecap="round" d="M86 45h.1M159 13h.1M8 60h.1" />
        </pattern>
        <path id="window" fill="var(--lit)" d="M0 0v-9a2 2 0 0 1 4 0v9z" />
        <g id="windows">
          <use href="#window" /><use href="#window" x="8" /><use href="#window" x="16" />
        </g>
      </defs>
      <path fill="url(#dusk)" d="M0 0h820v160H0z" />
      <ellipse cx="478" cy="101" rx="233" ry="101" fill="url(#glow)" />
      <path fill="url(#sky-specks)" opacity=".8" d="M0 0h820v88H0z" />
      <g fill="var(--stars)">
        <use href="#glint" x="387" y="29" /><use href="#glint" x="718" y="39" /><use href="#glint" x="559" y="18" />
        <use href="#glint" x="280" y="66" /><use href="#glint" x="772" y="12" />
        <path d="M246 56 382 0h6zM686 33 760 0h4zM280 53l47-19-46 21Z" opacity=".6" />
      </g>
      <g stroke="var(--snow)" strokeWidth=".85" fill="none">
        <circle cx="478" cy="79" r="51" opacity=".6" strokeDasharray="1 4" />
        <circle cx="478" cy="79" r="62" opacity=".4" />
        <ellipse cx="478" cy="79" rx="221" ry="43" transform="rotate(-13 478 79)" opacity=".45" />
        <circle cx="602" cy="16" r="3" fill="var(--sun)" />
      </g>
      <circle cx="478" cy="79" r="38" fill="var(--stars)" />
      <path fill="var(--snow)" opacity=".55" d="M334 65h104l-32-3-12-3-24 3zm159 5h130l-33-3-13-2-18 2h-34zm-41 12h82l-31-4-14 2zm-87-34h42l-20-2zm338 6h98l-48-5-19 3z" />
      <path fill="var(--haze)" d="M260 103 356 55l32 21 13-5 37 22 23-12 19 14 55-43 33 27 32-14 73 33 61-25 57-37 29 21v80H260Z" />
      <path fill="var(--snow)" d="m311 78 45-23 32 21-29-12 6 10-18-9zm184 5 40-31 33 27-28-17 4 10-13-9-9 13 2-10zm239-10 57-37-17 20 1-7z" />
      <path fill="var(--ridge)" d="M0 124 139 68l33 15 67-42 41 32 27 13 20-6 32 15 29-12 26 16 17-6 42 23 48-23 26-2 46-25 46 26 85-13 47-18 49-5v77H0Z" />
      <path fill="var(--lake)" d="m177 82 62-41-11 18-20 8-13 15 5-11zm62-41 41 32 27 13-30-8-18-16 2 10zm120 54 29-12-7 8-4-2zm162-2 26-2 46-25-34 28 3-7z" />
      <path fill="url(#water)" d="M0 118h820v42H0z" />
      <path fill="var(--snow)" opacity=".78" d="M394 119h144l-40 2-45-1zm52 5h65l-27 2zm17 4h37l-29 2zm-26 5h48l-18 2zm24 8h25l-21 2zm42-7h42l-24 1zm-97-6h28l-17 1zm46 22h22l-9 2z" />
      <path fill="var(--ridge)" d="m0 91 252-4 62 18 35-1 47 13 47 5-103 8H0zM820 86l-185-4-51 24-34 9-51 7 237 13z" />
      <g fill="var(--ridge)">
        <use href="#grove" transform="translate(296 75) scale(.72)" />
        <use href="#grove" transform="translate(340 86) scale(.5)" />
        <use href="#grove" transform="translate(362 99) scale(.35)" />
        <use href="#grove" transform="translate(552 95) scale(.45)" />
        <use href="#grove" transform="translate(725 39)" />
      </g>
      <path d="M602 98h160v47h-15v-23a15 15 0 0 0-30 0v23h-7v-23a15 15 0 0 0-30 0v23h-7v-23a15 15 0 0 0-30 0v23h-41z" />
      <path d="M590 95h159M590 91h159" stroke="var(--pines)" />
      <path d="M590 94h159" stroke="var(--pines)" strokeWidth="6" strokeDasharray="1 4" />
      <path d="M600 102V76l15-13 12 8V56h46v17l12-10 15 13v26z" />
      <path fill="url(#copper-roof)" d="M627 55a23 23 0 0 1 46 0zM644 33l6-20 6 20zM596 76l19-16 13 12v4zm76-4 13-12 19 16h-32z" />
      <path d="M622 55h56v4h-56zM624 72h52v3h-52zM647 32q-12 4-12 23h4q0-17 8-23" />
      <path stroke="var(--lit)" d="M630 59h39m-41 16h44m-71 2h24m49 0h23" />
      <g fill="var(--lit)">
        <use href="#glint" x="650" y="16" />
        <path d="M631 63h38v6h-38z" />
        <path d="M631 66h38" stroke="var(--pines)" strokeWidth="7" strokeDasharray="2 5" />
        <use href="#windows" x="605" y="94" /><use href="#windows" x="676" y="94" />
        <use href="#windows" transform="translate(632 96) scale(1.8 1.45)" />
        <circle cx="615" cy="70" r="2" /><circle cx="685" cy="70" r="2" />
      </g>
      <path d="M0 115l218-16 56 18 59 3 35 13 39 6-104-1 82 9 48 13H0zM820 97l-76 4-37 27-46 3-20-26-39-9-15 11-9 11-30 11 46 3-25 4 64 9-103 15h290z" />
      <path fill="var(--ridge)" d="m588 108 15-9 27 6-20-1-14 10 5-9-22 14zm-38 21 28-11 23 1-13 3-6 6 1-5zM632 130l-15-15 14 4-6-9 12 3 13 20z" />
      <use href="#grove" transform="translate(100 1) scale(3.1)" />
      <use href="#grove" transform="translate(203 25) scale(2.2)" />
      <use href="#grove" transform="translate(275 78) scale(1.2)" />
      <use href="#grove" transform="translate(321 103) scale(.7)" />
      <use href="#grove" transform="translate(716 60) scale(1.5)" />
      <use href="#grove" transform="translate(757 -14) scale(2.8)" />
      <use href="#grove" transform="translate(579 82) scale(.6)" />
      <path stroke="var(--lake)" strokeWidth="1.2" opacity=".7" d="M410 144h31m-26 6h32m46-2h44m-62 9h32m18-15h37m-33-12h20m-49 8h11" />
    </svg>
  )
}
