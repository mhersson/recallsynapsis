import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { back } from '../../components/useClose.ts'
import { useItem } from '../../session.ts'
import type { Named } from '../registry.ts'

type Props = { made: Named; children: ReactNode; replace?: boolean; onOpen?: () => void }

// Tells of an item made from a note or by Capture, with its mark and the way to it, after what became of its source. The
// way replaces the page it is on when replace is set, and onOpen runs as it is taken.
export default function MadeNotice({ made, children, replace, onOpen }: Props) {
  const it = useItem()(made.ref, made.kind, made.state)
  return (
    <div className="notice made">
      <div className="nt">
        <i className={it ? `mk ${it.mark}` : 'mk'} />
        Made the {made.kind} “{made.title}”
      </div>
      <p className="nd">
        {children}{' '}
        {it && (
          <Link to={it.to} state={back} replace={replace} onClick={onOpen}>
            Open the {made.kind}
          </Link>
        )}
      </p>
    </div>
  )
}
