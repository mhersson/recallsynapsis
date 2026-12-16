import { Icon } from '../../components/icons.tsx'
import type { Module } from '../registry.ts'
import Feed from './Feed.tsx'
import Preferences from './Preferences.tsx'

const entry = {
  to: '/feed',
  label: 'Feed',
  icon: <Icon><circle cx="3.2" cy="12.8" r="1" /><path d="M2.5 7a6.5 6.5 0 0 1 6.5 6.5M2.5 2.5a11 11 0 0 1 11 11" /></Icon>,
}

export const feed: Module = {
  name: 'feed',
  nav: [entry],
  tabs: [entry],
  more: [],
  routes: [{ path: '/feed/:id?', element: <Feed /> }],
  item: (ref) => ({ to: '/feed/' + ref.slice(5), mark: 'story' }),
  settings: { id: 'feed', title: 'Feed', body: <Preferences /> },
}
