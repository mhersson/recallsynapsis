import { Link } from 'react-router'
import { MONTHS } from '../../components/dates.ts'
import { back } from '../../components/useClose.ts'
import { WEEKDAYS, isBar, isoWeek, lay, type Entry, type Placed } from './grid.ts'

type Props = { weeks: string[][]; shown: string; today: string; all: Entry[]; toDay: (date: string) => string }

// An entry placed in a row of days: an event's line or bar, or an item, which leads to where it is changed. A bar is flat
// where the row's end or a full day cuts it.
export function Item({ p, week }: { p: Placed; week: string[] }) {
  const e = p.entry
  const starts = e.first === week[p.col]
  const cut = (!starts ? ' cut-l' : '') + (e.last !== week[p.col + p.span - 1] ? ' cut-r' : '')
  const look = e.event ? (isBar(e) ? 'cal-bar' : 'cal-ev') : isBar(e) ? 'cal-plan' : 'cal-task'
  const attrs = {
    className: `cal-item ${look}${cut}${e.done ? ' done' : ''}`,
    style: { gridColumn: `${p.col + 2} / span ${p.span}`, gridRow: p.lane + 2 },
    title: e.title,
    'data-day': week[p.col],
    'data-days': p.span,
  }
  const inner = (
    <>
      {!e.event && <i className={`mk ${e.mark}`} />}
      {e.time && starts && <span className="cal-time">{e.time}</span>}
      {e.deadline && <span className="cal-time">due</span>}
      <span className="cal-t">{e.title}</span>
    </>
  )
  return e.event ? (
    <div {...attrs}>{inner}</div>
  ) : (
    <Link {...attrs} to={e.to} state={back}>
      {inner}
    </Link>
  )
}

// Month on desktop: a row a week, Monday first, under the days' names, with the ISO week's number at the left of each. A
// month of six weeks has a lane fewer a day than one of five, so it stands about as high.
export default function Month({ weeks, shown, today, all, toDay }: Props) {
  const fit = weeks.length > 5 ? 4 : 5
  return (
    <div className={'cal-month' + (weeks.length > 5 ? ' six' : '')}>
      <div className="cal-names">
        <span />
        {WEEKDAYS.map((d) => (
          <span key={d}>{d}</span>
        ))}
      </div>
      {weeks.map((week) => {
        const { shown: placed, more } = lay(week, all, fit)
        return (
          <div key={week[0]} className="cal-week" data-week={isoWeek(week[0])}>
            <span className="cal-wk">{isoWeek(week[0])}</span>
            {week.map((d, i) => (
              <div key={d} className={'cal-day' + (d === today ? ' today' : '') + (d.slice(0, 7) === shown.slice(0, 7) ? '' : ' out')} style={{ gridColumn: i + 2 }} data-day={d}>
                <span className="cal-num">
                  {Number(d.slice(8))}
                  {(d.endsWith('-01') || d === weeks[0][0]) && ` ${MONTHS[Number(d.slice(5, 7)) - 1]}`}
                </span>
              </div>
            ))}
            {placed.map((p, i) => (
              <Item key={i} p={p} week={week} />
            ))}
            {more.map(
              (n, i) =>
                n > 0 && (
                  <Link key={week[i]} className="cal-more" style={{ gridColumn: i + 2, gridRow: fit + 1 }} data-day={week[i]} to={toDay(week[i])}>
                    {n} more
                  </Link>
                ),
            )}
          </div>
        )
      })}
    </div>
  )
}
