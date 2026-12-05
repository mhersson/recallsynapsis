import { Fragment } from 'react'
import { Link } from 'react-router'
import type { Area } from '../../api/types.ts'
import { day } from '../../components/dates.ts'
import { back } from '../../components/useClose.ts'
import { WEEKDAYS, isoWeek, on, when, type Entry } from './grid.ts'

type Lists = { today: string; all: Entry[]; areas: Area[]; area: string }

// A row of a day's list: its mark, its title, and a quiet line of its project, unless it is personal or the one chosen,
// and when it is. An item leads to where it is changed.
function Row({ e, areas, area }: { e: Entry; areas: Area[]; area: string }) {
  const bits = [!area && areas.find((a) => a.slug === e.area && a.kind === 'project')?.name, when(e)].filter(Boolean)
  const text = (
    <>
      <span className="t1">{e.title}</span>
      {bits.length > 0 && (
        <span className="t2">
          {bits.map((b, i) => (
            <span key={i}>{b}</span>
          ))}
        </span>
      )}
    </>
  )
  return (
    <div className={'row cal-row' + (e.done ? ' done' : '')}>
      <i className={`mk ${e.mark}`} />
      {e.event ? (
        <span className="cal-what">{text}</span>
      ) : (
        <Link to={e.to} state={back}>
          {text}
        </Link>
      )}
    </div>
  )
}

// A day's list under its heading, or that it holds nothing.
function Listed({ date, today, all, areas, area }: Lists & { date: string }) {
  const list = on(all, date)
  return (
    <>
      <h2 className="ghd" data-day={date}>
        {date === today ? `Today, ${day(date)}` : day(date)}
      </h2>
      {list.length ? (
        <div className="list cal-list">
          {list.map((e, i) => (
            <Row key={i} e={e} areas={areas} area={area} />
          ))}
        </div>
      ) : (
        <div className="empty">Nothing on this day.</div>
      )}
    </>
  )
}

// Month on a phone: a small grid with a quiet dot under each day that holds something, and the list of the day picked.
export default function Phone({ weeks, picked, onPick, ...lists }: Lists & { weeks: string[][]; picked: string; onPick: (date: string) => void }) {
  const { today, all } = lists
  return (
    <>
      <div className="cal-mini">
        <span />
        {WEEKDAYS.map((d) => (
          <span key={d} className="cal-name">
            {d}
          </span>
        ))}
        {weeks.map((week) => (
          <Fragment key={week[0]}>
            <span className="cal-wk">{isoWeek(week[0])}</span>
            {week.map((d) => (
              <button
                key={d}
                type="button"
                className={(d === today ? 'today' : '') + (d.slice(0, 7) === picked.slice(0, 7) ? '' : ' out')}
                aria-label={day(d)}
                aria-pressed={d === picked}
                data-day={d}
                onClick={() => onPick(d)}
              >
                {Number(d.slice(8))}
                {all.some((e) => e.first <= d && e.last >= d) && <i className="cal-dot" />}
              </button>
            ))}
          </Fragment>
        ))}
      </div>
      <Listed date={picked} {...lists} />
    </>
  )
}

// Week on a phone: each day that holds something under its heading, or that the week holds nothing.
export function PhoneWeek({ days, ...lists }: Lists & { days: string[] }) {
  const held = days.filter((d) => on(lists.all, d).length)
  return held.length ? held.map((d) => <Listed key={d} date={d} {...lists} />) : <div className="empty">Nothing this week.</div>
}
