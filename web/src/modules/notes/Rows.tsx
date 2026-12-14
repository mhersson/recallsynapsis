import { Link, useLocation } from 'react-router'
import { nameOf } from '../../api/areas.ts'
import type { Area } from '../../api/types.ts'
import { plain } from '../../components/markdown.ts'
import { ago } from '../../components/time.ts'
import { back } from '../../components/useClose.ts'
import { IdeasIcon, NotesIcon } from './nav.tsx'
import { mark, type Row } from './api.ts'

export type NoteRow = Pick<Row, 'id' | 'kind' | 'area' | 'title' | 'excerpt' | 'tags' | 'inbox' | 'changed_at' | 'archived_at' | 'trashed_at'>
type RowsProps = { notes: NoteRow[]; areas: Area[]; to: (r: NoteRow) => string; open?: number; trashed?: boolean; catalog?: boolean }

// Notes as a list gives them, each a link to its page; open is the one open beside the list. The trash's say when each
// was trashed in place of their tags and when they changed, and the archive's when each was archived.
export function Rows({ notes, areas, to, open, trashed, catalog }: RowsProps) {
  // A link to the page shown replaces it; the open row keeps the page's state, so closing the note goes where it would.
  const { state } = useLocation()
  return (
    <div className="list">
      {notes.map((r) => (
        <Link key={r.id} className="row" to={to(r)} state={r.id === open ? state : back} aria-current={r.id === open || undefined}>
          {catalog ? (
            <span className={'folio ' + r.kind}>{r.kind === 'idea' ? <IdeasIcon /> : <NotesIcon />}</span>
          ) : (
            <i className={`mk ${mark(r.kind, r.inbox)}`} />
          )}
          <span className="item">
            <span className="t1">{r.title || r.excerpt}</span>
            {r.title && r.excerpt && r.excerpt !== r.title && <span className="excerpt">{plain(r.excerpt.split('\n', 1)[0])}</span>}
            <span className="t2">
              <span>{nameOf(areas, r.area)}</span>
              {r.inbox && <span>in the inbox</span>}
              {trashed ? (
                <>
                  {r.archived_at && <span>archived</span>}
                  <span>trashed {ago(r.trashed_at!)}</span>
                </>
              ) : (
                <>
                  {r.tags.map((t) => (
                    <span className="hash" key={t}>
                      #{t}
                    </span>
                  ))}
                  <span>{r.archived_at ? `archived ${ago(r.archived_at)}` : ago(r.changed_at)}</span>
                </>
              )}
            </span>
          </span>
        </Link>
      ))}
    </div>
  )
}
