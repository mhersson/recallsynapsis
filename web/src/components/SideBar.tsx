import { Link, NavLink, useLocation } from 'react-router'
import { useAreas } from '../api/areas.ts'
import type { Action, Module } from '../modules/registry.ts'
import { AddIcon, ProjectsIcon, SearchIcon, SettingsIcon } from './icons.tsx'
import { back } from './useClose.ts'
import './SideBar.css'

// area is one the page shown belongs to though its address names none, which is marked as current too.
type Props = { modules: Module[]; action?: Action; onAction: () => void; live: boolean; area?: number }

const item = ({ isActive }: { isActive: boolean }) => 'side-item' + (isActive ? ' on' : '')

export default function SideBar({ modules, action, onAction, live, area }: Props) {
  // The dialog that makes a project opens over the Projects list, which stays current.
  const { pathname } = useLocation()
  const projects = pathname === '/projects' || pathname === '/areas/new'
  const areas = useAreas()

  return (
    <nav className="side">
      <span className="brand">
        <svg viewBox="0 0 32 32" aria-hidden="true">
          <circle cx="16" cy="16" r="15" fill="currentColor" />
          <path d="M1 21 12 10l5 5 4-4 10 10M3 26l9-9 5 5 4-4 8 8" fill="none" stroke="var(--bg0)" strokeWidth="2.5" />
        </svg>
        Recall Synapsis
      </span>
      {action && (
        <button className="btn primary side-act" onClick={onAction}>
          {action.icon}
          {action.label}
        </button>
      )}
      <span className="side-label">Workspace</span>
      {modules.flatMap((m) => m.nav).map((e) => (
        <NavLink key={e.to} to={e.to} className={item}>
          {e.icon}
          {e.label}
          {e.count && (
            <span className="cnt">
              <e.count />
            </span>
          )}
        </NavLink>
      ))}
      <NavLink to="/search" className={item}>
        <SearchIcon />
        Search
      </NavLink>
      <div className="side-head side-label">
        <Link to="/projects" className={projects ? 'on' : undefined} aria-current={projects ? 'page' : undefined}>
          Areas
        </Link>
        <Link to="/areas/new" state={back} className="side-add" aria-label="New project" title="New project">
          <AddIcon />
        </Link>
      </div>
      {areas.map((a) => (
        <NavLink key={a.id} to={`/areas/${a.id}`} className={({ isActive }) => item({ isActive: isActive || a.id === area })}>
          <ProjectsIcon />
          <span className={a.kind === 'project' ? 'mono' : undefined}>{a.name}</span>
        </NavLink>
      ))}
      <div className="side-foot">
        <NavLink to="/settings" className={item}>
          <SettingsIcon />
          Settings
        </NavLink>
        <span className="live" role="status" data-live={live}>
          {live ? 'live' : 'offline'}
        </span>
      </div>
    </nav>
  )
}
