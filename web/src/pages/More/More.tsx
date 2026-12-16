import { Link } from 'react-router'
import PageHead from '../../components/PageHead.tsx'
import { ProjectsIcon, SearchIcon, SettingsIcon } from '../../components/icons.tsx'
import { navigation, useModules, useSession } from '../../session.ts'
import './More.css'

// The phone's list of what has no tab: the modules' rows first, as their entries come first in the side bar, then
// Projects when the tabs have no room for it.
export default function More() {
  const modules = useModules()
  const none = useSession().modules.length === 0
  const { more, tabbed } = navigation(modules)
  const rows: typeof more = [
    ...more,
    ...(tabbed ? [] : [{ to: '/projects', label: 'Projects', icon: <ProjectsIcon />, note: 'Your areas, and what each one holds' }]),
    { to: '/search', label: 'Search', icon: <SearchIcon />, note: none ? 'Every area' : 'Every area, every module' },
    { to: '/settings', label: 'Settings', icon: <SettingsIcon />, note: 'Tokens, backups, the look and signing out' },
  ]
  return (
    <div className="page">
      <PageHead title="More" label="Workspace" />
      <div className="list more">
        {rows.map((r) => (
          <Link key={r.to} className="mrow" to={r.to}>
            {r.icon}
            <span>
              <span className="t1">{r.label} {r.count && <span className="cnt"><r.count /></span>}</span>
              <span className="mrow-note">{typeof r.note === 'string' ? r.note : r.note(modules)}</span>
            </span>
          </Link>
        ))}
      </div>
    </div>
  )
}
