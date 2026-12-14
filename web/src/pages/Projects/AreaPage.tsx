import { useState } from 'react'
import { Link, Navigate, useParams, useSearchParams } from 'react-router'
import { areaOf } from '../../api/areas.ts'
import { api, message } from '../../api/client.ts'
import { touchesAreas, useStream } from '../../api/stream.ts'
import type { Area } from '../../api/types.ts'
import { AddIcon, Icon, ProjectsIcon } from '../../components/icons.tsx'
import EditDialog from '../../components/EditDialog.tsx'
import Dialog from '../../components/Dialog.tsx'
import { angle } from '../../components/glyphs.tsx'
import Masthead from '../../components/Masthead.tsx'
import { useNarrow } from '../../components/useNarrow.ts'
import { useAction, useModules, useSession } from '../../session.ts'
import AreaForm from './AreaForm.tsx'
import Brief from './Brief.tsx'
import './Projects.css'

// Keyed by the id, so going to another area ends an edit.
export default function AreaPage() {
  const { id } = useParams()
  return <View key={id} id={Number(id)} />
}

function View({ id }: { id: number }) {
  const narrow = useNarrow()
  const { modules: names } = useSession()
  const modules = useModules()
  const action = useAction()
  const [params] = useSearchParams()
  // undefined until read, null when there is no such area.
  const [area, setArea] = useState<Area | null>()
  const [brief, setBrief] = useState(false)
  const [editing, setEditing] = useState(false)
  const [refused, setRefused] = useState('')

  useStream((changes) => {
    if (!touchesAreas(changes)) return
    areaOf(id).then(
      (a) => setArea(a ?? null),
      () => {},
    )
  })

  if (area === undefined) return null
  if (area === null) return <Navigate to="/projects" replace />

  async function archive(archived: boolean) {
    setRefused('')
    try {
      setArea(await api<Area>('PATCH', `/areas/${id}`, { archived }))
    } catch (e) {
      setRefused(message(e))
    }
  }

  // Only a project is chosen in advance: what is captured without an area waits in the inbox.
  const here = action && area.kind === 'project' && !area.archived && (
    <button className="btn" onClick={() => action.open(area.id)}>
      <AddIcon /> {action.label} here
    </button>
  )
  const buttons = area.archived ? (
    <button className="btn" onClick={() => void archive(false)}>
      Restore
    </button>
  ) : (
    <>
      <button className="btn" onClick={() => setEditing(true)}>
        Edit
      </button>
      {area.kind === 'project' && (
        <button className="btn" onClick={() => void archive(true)}>
          Archive
        </button>
      )}
    </>
  )
  const parts = modules.filter((m) => m.section)
  // A project shows the tabs of the modules switched on that give one, after Activity, which holds the modules' sections.
  const tabs = area.kind === 'project' ? modules.flatMap((m) => (m.tab ? [m.tab] : [])) : []
  const tab = tabs.find((t) => t.name === params.get('tab'))
  const holds =
    names.length === 0 ? (
      <div className="empty">No module is switched on, so {area.kind === 'personal' ? 'the personal area' : 'this project'} holds nothing yet.</div>
    ) : (
      <div className="area-parts">{parts.map((m, i) => m.section && <m.section key={m.name} area={area} first={i === 0} />)}</div>
    )

  const navigation = (
    <nav className={tab ? undefined : 'ptabs'} aria-label="The parts of the project">
      <Link to={`/areas/${id}`} aria-current={tab ? undefined : 'page'}>
        <Icon>
          <path d="M1 8h3l2-5 4 10 2-5h3" />
        </Icon>{' '}
        Activity
      </Link>
      {tabs.map((t) => (
        <Link key={t.name} to={`/areas/${id}?tab=${t.name}`} aria-current={t === tab ? 'page' : undefined}>
          <Icon>
            <path d="m8 1 7 7-7 7-7-7zM5.5 8l1.6 1.6 3.4-3.4" />
          </Icon>
          {t.label}
          {t.count && <t.count area={area} />}
        </Link>
      ))}
    </nav>
  )
  const form = (
    <AreaForm
      area={area}
      dialog={!!tab}
      onSaved={(a) => {
        setArea(a)
        setEditing(false)
      }}
      onCancel={() => setEditing(false)}
    />
  )
  const info = (
    <>
      <Brief area={area} onRestored={setArea} />
      {refused && (
        <p role="alert" className="err">
          {refused}
        </p>
      )}
      {area.archived && (
        <p className="banner">
          This project is archived. It is left out of the side bar and of the areas AI clients are offered, and everything it holds is kept.
        </p>
      )}
    </>
  )
  if (tab)
    return (
      <div className="signal">
        <Masthead
          title={area.name}
          label={
            <Link to="/projects">
              <ProjectsIcon /> Projects {angle}
            </Link>
          }
          deck={
            <>
              <button className="btn" onClick={() => setBrief(true)}>
                <ProjectsIcon /> {area.archived ? 'Archived project' : 'Project brief'}
              </button>
              {here}
            </>
          }
        />
        <div className="signal-tools">
          {navigation}
          {tab.action && <tab.action area={area} />}
        </div>
        <tab.body area={area} />
        {editing ? (
          <EditDialog title="Edit project" onClose={() => setEditing(false)}>
            {form}
          </EditDialog>
        ) : (
          brief && (
            <Dialog title="Project brief" className="wide" onClose={() => setBrief(false)}>
              {info}
              <div className="acts">
                {buttons}
                <button className="btn primary" onClick={() => setBrief(false)}>
                  Close
                </button>
              </div>
            </Dialog>
          )
        )}
      </div>
    )

  // The sections of more than one module, and the tabs, take the page's whole width.
  return (
    <div className={parts.length > 1 || tabs.length > 0 ? 'page' : 'page narrow'}>
      {narrow && (
        <div className="crumb">
          <Link to="/projects">Projects</Link> /
        </div>
      )}
      <div className="overview">
        <Masthead title={area.name} label={area.archived ? 'Archived project' : area.kind === 'project' ? 'Project' : 'Personal area'} />
        {!editing && (
          <div className="page-head area-actions">
            <strong>
              <ProjectsIcon /> Brief
            </strong>
            {!narrow && (
              <>
                {here}
                {buttons}
              </>
            )}
          </div>
        )}
        {editing ? form : info}
      </div>
      {!(narrow && editing) &&
        (tabs.length ? (
          <div className="project-body">
            {navigation}
            {holds}
          </div>
        ) : (
          holds
        ))}
      {narrow && !editing && (
        <div className="acts stack area-foot">
          {here}
          {buttons}
        </div>
      )}
    </div>
  )
}
