import { useEffect, useState } from 'react'
import { api, message } from './client.ts'
import { useStream } from './stream.ts'
import type { Group } from './types.ts'

type Result = { q: string; area: string; groups: Group[] }

// Keep the last answer paired with the question it answered until typing pauses.
export function useSearch(query: string, area: string) {
  const [result, setResult] = useState<Result | null>(null)
  const [failed, setFailed] = useState('')
  const [asked, setAsked] = useState(0)
  useStream((changes) => {
    if (!changes || changes.some((c) => c.module !== 'core')) setAsked((n) => n + 1)
  })
  useEffect(() => {
    if (!query) return
    let stale = false
    // Typing asks once it pauses.
    const timer = setTimeout(() => {
      api<{ groups: Group[] }>('GET', '/search?' + new URLSearchParams(area ? { q: query, area } : { q: query })).then(
        (r) => {
          if (stale) return
          setResult({ q: query, area, groups: r.groups })
          setFailed('')
        },
        (e: unknown) => !stale && setFailed(message(e)),
      )
    }, 250)
    return () => {
      stale = true
      clearTimeout(timer)
    }
  }, [query, area, asked])

  return { result, failed }
}
