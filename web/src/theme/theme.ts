import { useSyncExternalStore } from 'react'
import { store, stored } from '../components/stored.ts'

export const palettes = [
  ['copper', 'Copper'],
  ['catppuccin', 'Catppuccin'],
  ['stratus', 'Stratus'],
  ['exlibris', 'Ex Libris'],
  ['relay', 'Relay'],
] as const

export type Look = { theme: 'system' | 'dark' | 'light'; palette: (typeof palettes)[number][0] }

const dark = window.matchMedia('(prefers-color-scheme: dark)')
const listeners = new Set<() => void>()

export function paletteOf(value: string | null) {
  return palettes.find(([id]) => id === value)?.[0] ?? 'exlibris'
}

function load(): Look {
  const theme = stored('theme')
  return {
    theme: theme === 'dark' || theme === 'light' ? theme : 'system',
    palette: paletteOf(stored('palette')),
  }
}

let look = load()

function apply() {
  const root = document.documentElement
  root.dataset.theme = look.theme === 'system' ? (dark.matches ? 'dark' : 'light') : look.theme
  root.dataset.palette = look.palette
}

function setLook(next: Look) {
  look = { ...next }
  store('theme', look.theme === 'system' ? null : look.theme)
  store('palette', look.palette)
  apply()
  listeners.forEach((l) => l())
}

function subscribe(l: () => void) {
  listeners.add(l)
  return () => {
    listeners.delete(l)
  }
}

apply()
dark.addEventListener('change', apply)

export function useLook(): [Look, (l: Look) => void] {
  return [useSyncExternalStore(subscribe, () => look), setLook]
}
