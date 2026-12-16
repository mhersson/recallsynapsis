import { createContext, useRef, useState } from 'react'
import { message } from '../../api/client.ts'
import { readPreferences } from '../../api/feed.ts'
import { useStream } from '../../api/stream.ts'
import type { Assistant, FeedPreferences } from '../../api/types.ts'

export const AssistantContext = createContext<Assistant | undefined>(undefined)

export function usePreferences() {
  const [prefs, set] = useState<FeedPreferences>()
  const [failed, fail] = useState('')
  const revision = useRef(0)
  function show(value: FeedPreferences) {
    revision.current++
    set(value)
    fail('')
  }
  useStream((changes) => {
    if (changes && !changes.some((c) => c.module === 'feed' && c.kind === 'preferences')) return
    const request = ++revision.current
    readPreferences().then(
      (value) => { if (request === revision.current) show(value) },
      (e) => { if (request === revision.current) fail(message(e)) },
    )
  })
  return { prefs, show, failed, fail }
}
