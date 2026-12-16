import { useState } from 'react'
import { message } from '../../api/client.ts'
import { setPreferences } from '../../api/feed.ts'
import type { Assistant, FeedPreferencesChange } from '../../api/types.ts'
import Switch from '../../components/Switch.tsx'
import Choice from '../../pages/Settings/Choice.tsx'
import { usePreferences } from './assistant.ts'
import Avatar from './Avatar.tsx'

const avatars: [Assistant['avatar'], string][] = [['', 'Orbit'], ['initial', 'Initial'], ['robot', 'Robot'], ['spark', 'Spark'], ['cat', 'Cat']]
const original: Assistant = { name: '', avatar: '' }

export default function Preferences() {
  const { prefs, show, failed, fail } = usePreferences()
  const [busy, send] = useState(false)
  const [draft, edit] = useState<Assistant>()
  const saved = prefs?.assistant ?? original
  const { name, avatar } = draft ?? saved
  const dirty = name.trim() !== saved.name || avatar !== saved.avatar

  async function change(update: FeedPreferencesChange) {
    if (busy) return
    send(true)
    fail('')
    try {
      show(await setPreferences(update))
      if (update.assistant) edit(undefined)
    } catch (e) {
      fail(message(e))
    } finally {
      send(false)
    }
  }
  return (
    <>
      <form className="feed-profile" onSubmit={(e) => {
        e.preventDefault()
        if (dirty) void change({ assistant: { name: name.trim(), avatar } })
      }}>
        <fieldset disabled={!prefs || busy}>
          <div className="frow">
            <label htmlFor="assistant-name">Display name</label>
            <input id="assistant-name" className="in" value={name} maxLength={64} placeholder="Use token name"
              onChange={(e) => edit({ avatar, name: e.target.value })} />
          </div>
          <Choice label="Avatar" value={avatar} onChange={(avatar) => edit({ name, avatar })}
            options={avatars.map(([value, label]) => [value,
              <span role="img" aria-label={label} title={label}><Avatar avatar={value} name={name.trim()} /></span>,
            ])}
            note="Shown on all assistant stories and replies, including past ones. Leave the name blank to use the original token name." />
          {dirty && <div className="acts">
            <button type="button" className="btn" onClick={() => edit(undefined)}>Cancel</button>
            <button className="btn primary">Save</button>
          </div>}
        </fieldset>
      </form>
      <div className="feed-choice">
        <span>Discuss stories with my assistant</span>
        <Switch aria-label="Discuss stories with my assistant" on={!!prefs?.discussion} disabled={!prefs || busy} onChange={(discussion) => void change({ discussion })} />
      </div>
      <p className="note">When connected through Portal, your assistant can read the story and respond to new comments. Replies may take a moment.</p>
      {failed && <p role="alert" className="err">{failed}</p>}
    </>
  )
}
