import { Link } from 'react-router'
import { useGet } from '../../api/client.ts'
import type { Area } from '../../api/types.ts'
import Count from '../../components/Count.tsx'
import { add, day, period } from '../../components/dates.ts'
import { back } from '../../components/useClose.ts'
import { useNarrow } from '../../components/useNarrow.ts'
import { useSpan, type Occurrence, type Page } from './api.ts'
import { oneDay } from './words.ts'
import './Calendar.css'

// The day of an occurrence and its times: Sat 5 Dec and 10:00-14:00, Fri-Sun 4-6 Dec and all day, or past midnight Thu
// 31 Dec and 19:00 to Fri 1 Jan 01:00.
function when(o: Occurrence) {
  const [[sd, st], [ed, et]] = [o.starts.split('T'), o.ends.split('T')]
  if (o.all_day) return [period(sd, ed), 'all day']
  return [day(sd), oneDay(o.starts, o.ends) ? `${st}-${et}` : `${st} to ${day(ed)} ${et}`]
}

// An area's events from the server's today through the 13 days after it, as the calendar shows them, the soonest first,
// each leading to the event, with a link to the calendar on the area. On a phone it folds, open when it comes first.
export default function AreaEvents({ area, first }: { area: Area; first: boolean }) {
  const narrow = useNarrow()
  const today = useGet<Page>('/calendar')
  const from = today.got?.now.date
  const { got, failed } = useSpan(from, from ? add(from, 13) : '', area.slug, [])
  const head = (
    <>
      Events <Count>{got?.occurrences.length ?? 0}</Count>
    </>
  )
  const body = (
    <>
      {(failed || today.failed) && (
        <p role="alert" className="err">
          {failed || today.failed}
        </p>
      )}
      {!!got?.occurrences.length && (
        <div className="list">
          {got.occurrences.map((o) => (
            <div key={`${o.id} ${o.occurrence}`} className="row">
              <i className="mk m-event" />
              <Link to={`/calendar/${o.id}${o.repeats ? `?occurrence=${o.occurrence}` : ''}`} state={back}>
                <span className="t1">{o.title}</span>
                <span className="t2">
                  {when(o).map((w) => (
                    <span key={w}>{w}</span>
                  ))}
                </span>
              </Link>
            </div>
          ))}
        </div>
      )}
      <p className="afoot">
        <Link to={`/calendar?area=${area.slug}`}>{area.name} in the calendar</Link>
      </p>
    </>
  )
  return narrow ? (
    <details className="area-events" open={first}>
      <summary>{head}</summary>
      {body}
    </details>
  ) : (
    <section className="area-events">
      <h2 className="part">{head}</h2>
      {body}
    </section>
  )
}
