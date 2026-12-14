import { useState, type ReactNode } from 'react'
import Dialog from './Dialog.tsx'

export default function EditDialog({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const [changed, setChanged] = useState(false)
  const [ask, setAsk] = useState(false)
  return (
    <>
      <Dialog title={title} className="wide" onClose={() => (changed ? setAsk(true) : onClose())}>
        <div onChangeCapture={() => setChanged(true)}>{children}</div>
      </Dialog>
      {ask && (
        <Dialog title="Discard unsaved changes?" onClose={() => setAsk(false)}>
          <div className="acts">
            <button className="btn" onClick={() => setAsk(false)}>
              Keep editing
            </button>
            <button className="btn danger" onClick={onClose}>
              Discard changes
            </button>
          </div>
        </Dialog>
      )}
    </>
  )
}
