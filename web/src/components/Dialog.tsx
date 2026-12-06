import { useId, useLayoutEffect, useRef, type ReactNode } from 'react'
import './Dialog.css'

type Props = { title: ReactNode; side?: ReactNode; onClose: () => void; className?: string; children: ReactNode }

// Whether target has a popup of its own open, such as the picker of a date field; a browser that knows no :open throws.
function popupOpen(target: EventTarget) {
  try {
    return target instanceof Element && target.matches(':open')
  } catch {
    return false
  }
}

// The browser's modal dialog: the page behind it is inert, and closing it returns the focus to what opened it. Escape
// and the browser's cancel only ask the owner to close it, so it stays open as long as the owner shows it. A browser may
// close it whatever its cancel is told, as Firefox does on an Escape that follows no act of the user's, so Escape is kept
// from the browser, but for one that closes a field's own picker, and one the browser closes unasked opens again. A
// request to close an inner dialog never reaches an outer one. The focus starts on its first control, as an autoFocus
// inside it does nothing. A click on the backdrop does nothing: a stray one must not lose what was typed. side sits
// beside the title, at the right.
export default function Dialog({ title, side, onClose, className, children }: Props) {
  const titleId = useId()
  const ref = useRef<HTMLDialogElement>(null)
  // Closed in a layout effect, which runs before it leaves the page: one removed while open returns no focus.
  useLayoutEffect(() => {
    const dialog = ref.current!
    const reopen = () => !dialog.open && dialog.showModal()
    dialog.addEventListener('close', reopen)
    dialog.showModal()
    return () => {
      dialog.removeEventListener('close', reopen)
      dialog.close()
    }
  }, [])
  const head = <h2 id={titleId}>{title}</h2>
  return (
    <dialog
      ref={ref}
      className={className ? `dialog ${className}` : 'dialog'}
      aria-labelledby={titleId}
      onKeyDown={(e) => {
        if (e.key !== 'Escape' || e.defaultPrevented || popupOpen(e.target)) return
        e.preventDefault()
        e.stopPropagation()
        onClose()
      }}
      onCancel={(e) => {
        e.preventDefault()
        if (e.target === e.currentTarget) onClose()
      }}
    >
      {side ? (
        <div className="dialog-head">
          {head}
          {side}
        </div>
      ) : (
        head
      )}
      {children}
    </dialog>
  )
}
