import { useSyncExternalStore } from 'react'

// A width check for layouts that change which controls are shown.
export function atMost(width: number) {
  const query = `(max-width: ${width}px)`
  function subscribe(onChange: () => void) {
    const mql = window.matchMedia(query)
    mql.addEventListener('change', onChange)
    return () => mql.removeEventListener('change', onChange)
  }
  return function useWidth() {
    return useSyncExternalStore(subscribe, () => window.matchMedia(query).matches)
  }
}

// True on a phone: the shell then has tabs at the bottom and no side bar.
export const useNarrow = atMost(720)
