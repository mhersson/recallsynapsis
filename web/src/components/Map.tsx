const traces = [
  ['M-22 124H70Q86 124 101 111L150 68Q168 52 192 52H236C290 52 305 87 366 87', 'blue'],
  ['M-15 129H50Q92 129 99 122L175 57Q184 49 212 49H248C293 49 312 81 366 81', 'blue'],
  ['M12 13H143Q158 13 174 24L250 80Q258 86 276 86H365', 'aqua'],
  ['M47 167H125Q140 167 154 154L185 125Q195 116 209 116H274L301 90H378', 'purple'],
  ['M86 183H150L195 138H229C267 138 298 109 329 95L367 87', 'green'],
  ['M117-20L172 35H263L303 75Q315 87 336 87H367', 'aqua'],
  ['M244-8L309 57H411L442 26H620L663 70H833', 'aqua'],
  ['M245 178L288 135H331Q354 135 367 119L389 87H412Q427 87 439 99L475 135Q484 144 499 144H765', 'blue'],
  ['M374 87C433 87 428 41 485 41H511L594 111H786', 'green'],
  ['M374 92C434 92 431 46 484 46H510L593 116H786', 'green'],
  ['M377 87H450Q461 87 478 98L524 127H607Q635 127 649 111L701 59H830', 'aqua'],
  ['M369 87C422 87 426 133 487 133H508Q539 133 554 116L587 86H635L733-12', 'purple'],
  ['M540 180L581 139H660L747 54H830', 'blue'],
  ['M295-17L328 18H401L431-12', 'blue'],
  ['M324 175L377 124H411L458 168H533L627 75H794', 'aqua'],
  ['M579-5L623 39H702Q730 39 746 23L775-3', 'green'],
]

export default function SignalMap() {
  return (
    <div className="signal-art" aria-hidden="true">
      <svg viewBox="0 0 784 174" fill="none" className="circuit" preserveAspectRatio="xMaxYMid slice">
        <defs>
          <pattern id="dots" width="13" height="13" patternUnits="userSpaceOnUse">
            <circle r=".86" cx="6" cy="6" fill="var(--blue)" opacity=".36" />
          </pattern>
          <pattern id="tiles" width="65" height="65" patternUnits="userSpaceOnUse">
            <path d="M0 0h65M0 0v65" stroke="var(--aqua)" opacity=".18" />
            <path d="M0 0h5M0 0v5M65 0h-5M0 65v-5" stroke="var(--aqua)" opacity=".58" />
          </pattern>
          <radialGradient id="pulse">
            <stop stopColor="var(--aqua)" stopOpacity=".56" />
            <stop offset="1" stopColor="var(--aqua)" stopOpacity="0" />
          </radialGradient>
          <filter id="beam" x="-100%" y="-300%" width="300%" height="700%">
            <feGaussianBlur stdDeviation="3.1" />
          </filter>
          <g id="relay">
            <circle r="13" opacity=".26" fill="currentColor" filter="url(#beam)" />
            <circle r="7" stroke="currentColor" opacity=".4" />
            <circle r="4.1" stroke="currentColor" fill="var(--sky)" strokeWidth="1.7" />
            <circle r="1.5" fill="var(--stars)" />
          </g>
        </defs>
        <path d="M0 0h784v174H0z" fill="url(#dots)" />
        <path d="M0 0h784v174H0z" fill="url(#tiles)" />
        <ellipse cx="374" cy="85" rx="175" ry="129" fill="url(#pulse)" />
        <g stroke="var(--aqua)" strokeWidth=".7">
          <circle cx="374" cy="87" r="117" opacity=".18" />
          <circle cx="374" cy="87" r="82" strokeDasharray="1 5" opacity=".77" />
          <circle cx="374" cy="87" r="68" opacity=".4" />
          <circle cx="374" cy="87" r="60" strokeDasharray="34 13 7 18 1 6" opacity=".62" />
        </g>
        {traces.map(([path, color], i) => {
          const bright = [0, 4, 8, 11].includes(i)
          return (
            <g key={path} stroke={'var(--' + color + ')'}>
              {bright && <path d={path} strokeWidth="4" filter="url(#beam)" opacity=".75" />}
              <path d={path} strokeWidth={bright ? '1.5' : '.95'} opacity={bright ? 1 : 0.55} strokeDasharray={i % 3 === 1 ? '3 4' : ''} />
            </g>
          )
        })}
        {[
          [101, 111, 'blue'],
          [163, 26, 'aqua'],
          [178, 155, 'green'],
          [276, 86, 'aqua'],
          [284, 54, 'blue'],
          [288, 135, 'blue'],
          [329, 18, 'aqua'],
          [410, 57, 'green'],
          [451, 51, 'green'],
          [475, 135, 'blue'],
          [539, 26, 'aqua'],
          [552, 116, 'purple'],
          [583, 101, 'green'],
          [732, 59, 'blue'],
          [751, 144, 'purple'],
        ].map(([x, y, c]) => (
          <use key={x} href="#relay" x={x} y={y} color={'var(--' + c + ')'} />
        ))}
        {['M319 53l-10 7-1 31m0 0 12 21M399 16l19 11 16 19M417 144l-17 11-14 1', 'M543 80h49m117 0h21M121 77h41m228 82v13M374 0v20'].map((path) => (
          <path key={path} d={path} stroke="var(--aqua)" opacity=".6" strokeDasharray="2 4" />
        ))}
        <g transform="translate(374 87)">
          <circle r="42" stroke="var(--aqua)" strokeDasharray=".7 3" strokeWidth="5" />
          <circle r="35" stroke="var(--aqua)" strokeWidth="1.4" fill="var(--sky)" fillOpacity=".74" />
          <rect x="-17" y="-17" width="34" height="34" rx="6" transform="rotate(45)" fill="var(--aqua)" filter="url(#beam)" />
          <rect x="-17" y="-17" width="34" height="34" rx="6" transform="rotate(45)" fill="var(--ridge)" stroke="var(--stars)" strokeWidth="1.7" />
          <path d="M0-13 13 0 0 13-13 0Z" fill="var(--aqua)" stroke="var(--stars)" strokeWidth="1.3" />
          <path d="M0-13 13 0 0 3-13 0Z" fill="var(--stars)" />
        </g>
        {[
          [210, 52, 'blue'],
          [508, 46, 'green'],
          [241, 138, 'aqua'],
          [498, 133, 'purple'],
        ].map(([x, y, c], i) => (
          <g key={x} transform={`translate(${x} ${y})`} color={`var(--${c})`}>
            <circle r="24" fill="currentColor" opacity=".23" filter="url(#beam)" />
            <rect x="-16" y="-16" width="32" height="32" rx="9" fill="var(--sky)" stroke="currentColor" strokeWidth="1.2" />
            <path
              d={
                [
                  'M-6-8h8l4 4V8H-6Zm7 0v5h5M-3 0h6m-6 4h4',
                  'M-2 4l-2 2a4 4 0 0 1-6-6l5-5a4 4 0 0 1 6 0M2-4l2-2a4 4 0 0 1 6 6L5 5a4 4 0 0 1-6 0M-4 3l8-6',
                  'M-7-7H7V7H-7Zm3 7 3 3L4-3',
                  'M-7 0l7-8 7 8-7 8Zm5 0 2 2 2-2-2-2Z',
                ][i]
              }
              stroke="currentColor"
              strokeWidth="1.65"
              strokeLinejoin="round"
              strokeLinecap="round"
            />
          </g>
        ))}
        <g transform="translate(677 152)" stroke="var(--aqua)">
          <ellipse rx="104" ry="16" opacity=".38" />
          <ellipse rx="87" ry="11" strokeWidth="2" opacity=".54" />
          <ellipse rx="122" ry="23" strokeDasharray="2 7" opacity=".6" />
        </g>
      </svg>
      <img src="/rover.svg" alt="" width="220" height="190" />
    </div>
  )
}
