import { useState } from 'react'
import { message } from '../../api/client.ts'
import { readPreferences, setPreferences } from '../../api/feed.ts'
import { useStream } from '../../api/stream.ts'
import type { FeedPreferences } from '../../api/types.ts'
import Switch from '../../components/Switch.tsx'

export default function Preferences() {
  const [prefs, show] = useState<FeedPreferences>()
  const [failed, fail] = useState('')
  const [busy, send] = useState(false)
  useStream((changes) => {
    if (!changes || changes.some((c) => c.module === 'feed' && c.kind === 'preferences'))
      readPreferences().then(show, (e) => fail(message(e)))
  })

  async function change(discussion: boolean) {
    send(true)
    fail('')
    try {
      show(await setPreferences({ discussion }))
    } catch (e) {
      fail(message(e))
    } finally {
      send(false)
    }
  }
  return (
    <>
      <div className="feed-choice">
        <span>Discuss stories with my assistant</span>
        <Switch aria-label="Discuss stories with my assistant" on={!!prefs?.discussion} disabled={!prefs || busy} onChange={change} />
      </div>
      <p className="note">When connected through Portal, your assistant can read the story and respond to new comments. Replies may take a moment.</p>
      {failed && <p role="alert" className="err">{failed}</p>}
    </>
  )
}
