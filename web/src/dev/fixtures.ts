import type { Area, Change, Discussion, FeedCounts, FeedPreferences, Hit, Linked, Session, Story, StoryComment, Token } from '../api/types.ts'
import type { Wording } from '../pages/Projects/Brief.tsx'
import type { Now as CalendarNow, Full as CalendarEvent, Kinds as CalendarKinds, Occurrence, Page as CalendarPage } from '../modules/calendar/api.ts'
import { fieldsOf, type Decision, type Full, type Wording as Worded } from '../modules/knowledge/api.ts'
import { stateOf, type Kind, type List, type Note, type Row, type Version } from '../modules/notes/api.ts'
import type { Entry, Kinds, Now, List as TaskList, Row as TaskRow, Task } from '../modules/tasks/api.ts'
import { add, at } from '../components/dates.ts'
import { groupTasks } from '../modules/tasks/views.ts'

// What the API serves, in its shapes; the harness answers from it. Times are counted back from when the page loads.
const before = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()

export const HEALTH = { status: 'ok', version: '0.1.0' }

export const SESSION: Session = { user: { name: 'ada' }, modules: [], version: '0.1.0', timezone: 'Europe/Oslo', last_backup: before(6 * 60) }

// The brief of each fixed area but recallsynapsis is its first wording, written three days before.
const briefed = { brief_revision: 1, brief_changed_at: before(3 * 24 * 60), brief_changed_by: 'web' }
const BRIEF = [
  "Recall Synapsis is a self-hosted place for the owner's notes, ideas, tasks and project knowledge. It is reached from a web app, on desktop and phone, and from AI clients over MCP: Portal relays chat and voice clients to it, and coding sessions in AIM reach it directly on the home network.",
  'It exists so that what the owner means to do, and what was decided and why, is kept in one place that every client can read, and is not spread over conversations that end.',
  "It is one Go binary with the web app embedded, on SQLite. Every feature is a module, built on its own and switched on in the configuration. Notes, tasks and push are built and run in the owner's cluster. Knowledge is next. It has one user.",
  "What shapes it: the code stays tight and simple, and security is not taken lightly. Whether an AI's change needs a person's yes is the client's to ask, not Recall's. The look is CAVU's.",
]

// GET /api/areas?archived=true: the personal area first, then the projects by name.
export const AREAS: Area[] = [
  { id: 1, kind: 'personal', name: 'Personal', slug: 'personal', brief: 'Everything that belongs to no project.', ...briefed, archived: false },
  { id: 5, kind: 'project', name: 'aim', slug: 'aim', brief: 'The terminal multiplexer the coding agents work in.', ...briefed, archived: false },
  { id: 3, kind: 'project', name: 'cavu', slug: 'cavu', brief: 'Runs coding tasks in containers and asks when it needs me.', ...briefed, archived: false },
  { id: 6, kind: 'project', name: 'homelander', slug: 'homelander', brief: 'The first home cluster, retired in October.', ...briefed, archived: true },
  { id: 7, kind: 'project', name: 'Hytta', slug: 'hytta', brief: 'Hytta i Valdres: vedlikehold, annekset og veden.', ...briefed, archived: false },
  { id: 4, kind: 'project', name: 'portal', slug: 'portal', brief: 'Relays AI clients to the services at home.', ...briefed, archived: false },
  {
    id: 2,
    kind: 'project',
    name: 'recallsynapsis',
    slug: 'recallsynapsis',
    brief: BRIEF.join('\n\n'),
    brief_revision: 3,
    brief_changed_at: before(3 * 60),
    brief_changed_by: 'web',
    archived: false,
  },
]

// What an area's earlier wordings held where it was not what the area holds now, oldest first: recallsynapsis had one line,
// then a client drafted its brief, whose third paragraph the owner mended.
const EARLIER_BRIEFS: Record<number, Partial<Wording>[]> = {
  2: [
    { at: before(5 * 24 * 60), brief: 'Notes, ideas, tasks and project knowledge, reachable from a web app and from AI clients.' },
    {
      at: before(15 * 60),
      by: 'aim',
      said: 'Draft a brief for Recall Synapsis from the spec and the hand-off note, for me to approve.',
      brief: BRIEF.map((p) => p.replace(" and run in the owner's cluster. Knowledge is next.", '.')).join('\n\n'),
    },
  ],
}

// The wordings an area's brief has, oldest first: each holds the brief now, but where EARLIER_BRIEFS says otherwise.
export const wordings = (a: Area): Wording[] =>
  Array.from({ length: a.brief_revision }, (_, i) => ({
    revision: i + 1,
    at: a.brief_changed_at!,
    by: a.brief_changed_by,
    said: '',
    restored_from: null,
    brief: a.brief,
    ...EARLIER_BRIEFS[a.id]?.[i],
  }))

// GET /api/tokens, oldest first.
export const TOKENS: Token[] = [
  { id: 4, name: 'old-shortcut', access: 'read', created_at: '2026-10-12T18:00:00Z', last_used_at: null },
  { id: 1, name: 'portal', access: 'write', created_at: '2026-11-02T10:00:00Z', last_used_at: before(4) },
  { id: 2, name: 'aim', access: 'write', created_at: '2026-11-05T12:00:00Z', last_used_at: before(2 * 60) },
  { id: 3, name: 'home-assistant', access: 'read', created_at: '2026-11-09T09:00:00Z', last_used_at: before(20 * 60) },
]

// What POST /api/tokens answers the one time it shows a token.
export const SECRET = 'recall_tV3n9QkZp2Lw8xRb5HcM1yJf7sGd4aEu6oNqX0iTzKe'

// A note of the personal area, changed minutes ago at its first revision, unless n says otherwise.
export const note = (id: number, minutes: number, n: Partial<Note>): Note => ({
  excerpt: (n.body ?? '').slice(0, 200),
  id,
  ref: `notes:${id}`,
  area: 'personal',
  kind: 'note',
  title: '',
  inbox: false,
  tags: [],
  file_count: n.files?.length ?? 0,
  revision: 1,
  source: 'web',
  created_at: before(minutes),
  changed_at: before(minutes),
  trashed_at: null,
  archived_at: null,
  body: '',
  said: '',
  links: [],
  linked_from: [],
  files: [],
  ...n,
})

// A note as a list gives it.
export const row = ({ body: _, said: __, links: ___, linked_from: ____, files: _____, ...r }: Note): Row => r

// Links as a note keeps them, by reference alone; full resolves them.
export const refs = (...to: string[]): Linked[] => to.map((ref) => ({ ref, kind: '', state: '', title: '', available: false }))

// What a note goes by in a hit and in a link: its title, or the first line of its body.
const label = (n: Note) => n.title || n.body.split('\n')[0].slice(0, 80)

// A reference as the core resolves it among notes, tasks, decisions and events: unavailable once its item is in the trash
// or gone.
function linked(ref: string, notes: Note[], tasks: Task[], decisions: Decision[] = [], events: Series[] = []): Linked {
  const n = notes.find((x) => x.ref === ref && !x.trashed_at)
  if (n) return { ref, kind: n.kind, state: stateOf(n), title: label(n), available: true }
  const t = tasks.find((x) => x.ref === ref && !x.trashed_at)
  if (t) return { ref, kind: 'task', state: t.state, title: t.title, available: true }
  const d = decisions.find((x) => x.ref === ref)
  if (d) return { ref, kind: 'decision', state: d.state, title: d.decision, available: true }
  const e = events.find((x) => `calendar:${x.id}` === ref)
  return e ? { ref, kind: 'event', state: '', title: e.title, available: true } : refs(ref)[0]
}

// The notes and tasks outside the trash that link to ref, the notes first, as the core resolves them.
const linking = (ref: string, notes: Note[], tasks: Task[]) =>
  [...notes, ...tasks].filter((x) => !x.trashed_at && x.links.some((l) => l.ref === ref)).map((x) => linked(x.ref, notes, tasks))

// What an item links to as the core resolves it, among the decisions and the events too when given, and what links to it.
export function resolved<T extends Note | Task>(item: T, notes: Note[], tasks: Task[], decisions: Decision[] = [], events: Series[] = []): T {
  return { ...item, links: item.links.map((l) => linked(l.ref, notes, tasks, decisions, events)), linked_from: linking(item.ref, notes, tasks) }
}

// GET /api/notes/{id} from notes, and from tasks, decisions and events when given: n with its links and what links to it,
// resolved.
export const full = (notes: Note[], n: Note, tasks: Task[] = [], decisions: Decision[] = [], events: Series[] = []): Note => resolved(n, notes, tasks, decisions, events)

// A note trashed hours ago, changed ten hours before that.
const trashed = (id: number, hours: number, n: Partial<Note>) => note(id, (hours + 10) * 60, { ...n, trashed_at: before(hours * 60) })

// A note archived hours ago, changed a day before that.
const archived = (id: number, hours: number, n: Partial<Note>) => note(id, (hours + 24) * 60, { ...n, archived_at: before(hours * 60) })

// GET /api/notes/{id} for each note: the captures that wait in the inbox, then filed notes and ideas, then the archived,
// then those in the trash. A list gives the first 200 characters of the body as the excerpt.
export const NOTES: Note[] = [
  note(118, 12, {
    inbox: true,
    tags: ['homelab', 'backup'],
    source: 'portal',
    body: 'Check whether Longhorn can back up to the NAS over NFS.',
    said: 'Remind me to check if Longhorn can back up to the NAS.',
  }),
  note(117, 60, {
    inbox: true,
    source: 'portal',
    body: 'Husk å bestille time til EU-kontroll for bilen før desember.',
    said: 'Legg inn at jeg må bestille EU-kontroll før desember.',
  }),
  note(116, 3 * 60, { inbox: true, body: 'Let the idea bank bring up ideas nobody has touched for 90 days.' }),
  note(40, 13 * 60, {
    inbox: true,
    source: 'aim',
    title: 'Sjekk backupjobben på NAS-en i helgen',
    body: 'Den feilet to netter på rad forrige uke.',
    links: refs('notes:12'),
  }),
  note(115, 26 * 60, { inbox: true, source: 'aim', body: 'The capture cap should count characters after trimming.' }),
  note(12, 2 * 60, {
    area: 'recallsynapsis',
    tags: ['approval', 'portal'],
    revision: 3,
    title: 'Approval belongs to the client',
    said: 'Note that approving what an AI writes is the client’s job, not ours.',
    // notes:37 was deleted for good, so its link leads nowhere.
    links: refs('notes:18', 'notes:44', 'notes:37'),
    files: [
      { id: 1, name: 'allow-card.png', type: 'image/png', size: 186_000 },
      { id: 2, name: 'whiteboard.jpg', type: 'image/jpeg', size: 2_516_582 },
      { id: 3, name: 'portal-marks.pdf', type: 'application/pdf', size: 86_016 },
    ],
    body: `Portal marks each tool as free or as needing a tap. Recall Synapsis only has to split its tools by risk.

## What follows

- capture, list and read tools can be free
- knowledge changes always meet the Allow card
- one call carries the whole change, all or nothing

> "Always allow" removes the tap. Accepted.

\`update_knowledge\` is never listed under \`free\`.`,
  }),
  note(31, 5 * 60, {
    area: 'recallsynapsis',
    kind: 'idea',
    tags: ['search'],
    title: 'Trigram search for Norwegian compound words',
    body: 'So a search for port finds garasjeport too.',
  }),
  note(22, 26 * 60, {
    tags: ['garage'],
    title: 'Garage shelving layout',
    body: `Left wall 240 cm, right wall 185 cm up to the window.

| Shelf | Wall | From the floor | Depth | Width | Holds |
| :---: | --- | ---: | ---: | ---: | --- |
| 1 | Left | 30 cm | 40 cm | 240 cm | **Tyres** under it, paint on it |
| 2 | Left | 75 cm | 40 cm | 240 cm | Tools, \`M8\` and \`M10\` bolts |
| 3 | Right | 75 cm | 30 cm | 185 cm | Camping gear \\| ski wax |
## Still to buy
Brackets for the right wall, see https://example.test/brackets.`,
    links: refs('tasks:106'),
  }),
  note(25, 27 * 60, {
    area: 'aim',
    kind: 'idea',
    tags: ['agents'],
    title: 'A context pack when an agent session starts',
    body: 'What the project is, what was done last, and what waits.',
    links: refs('notes:12'),
  }),
  note(18, 2 * 24 * 60, { area: 'recallsynapsis', tags: ['push'], title: 'Push is switched per module', body: 'Each module says whether it may push, and the owner switches it.' }),
  note(19, 3 * 24 * 60, {
    area: 'recallsynapsis',
    tags: ['web'],
    title: 'Save and Cancel on item pages',
    body: "Changes on an item's page go through Save and Cancel. Only a one-tap toggle saves at once, and the rows of a list carry no quick buttons.\n\nA form's buttons sit at its right, Cancel then Save, so Save is furthest right.",
    links: refs('knowledge:10', 'knowledge:6'),
  }),
  note(27, 3 * 24 * 60, { area: 'cavu', kind: 'idea', title: 'A read-only status page for the kitchen tablet', body: 'What runs, what waits, and nothing to press.' }),
  note(21, 4 * 24 * 60, { tags: ['hytte'], title: 'Pakkeliste til hytteturen', body: 'Sovepose, hodelykt, ved og fyrstikker.', links: refs('calendar:3') }),
  note(9, 2 * 24 * 60 + 30, {
    tags: ['homelab'],
    title: 'Backup directory on the NAS',
    body: 'The nightly snapshot goes to a share on the NAS, never to the data volume itself.',
  }),
  note(7, 5 * 24 * 60, { area: 'cavu', title: 'The backup job retries once', body: 'A failed backup is logged and the next night runs as usual.' }),
  note(44, 7 * 24 * 60, {
    area: 'recallsynapsis',
    kind: 'idea',
    tags: ['backup'],
    title: 'Restore drill: prove a backup restores every month',
    body: 'Start a server on last night’s backup and open the inbox.',
  }),
  note(15, 8 * 24 * 60, { area: 'portal', tags: ['approval'], title: 'Marks are set per tool, never by the service', body: 'The service cannot vouch for itself.' }),
  archived(60, 20, {
    area: 'recallsynapsis',
    tags: ['push'],
    title: 'Push to the newest browser alone',
    body: 'Settled the other way: a message goes to every browser that has notifications on.',
    links: refs('notes:18'),
  }),
  archived(61, 3 * 24, { area: 'cavu', kind: 'idea', title: 'Run each task in a microVM', body: 'Firecracker in place of containers, for a stronger wall around each task.' }),
  archived(62, 5 * 24, { inbox: true, source: 'portal', body: 'Ask the tyre hotel what the winter season costs.' }),
  archived(63, 9 * 24, { tags: ['hytte'], title: 'Vedleveranse 2025', body: 'Tre favner bjørk, levert i september.' }),
  trashed(50, 2, {
    tags: ['garage'],
    revision: 3,
    title: 'Old shelf measurements',
    body: 'Left wall 240 cm, right wall 185 cm up to the window.\n\nFive shelves, 40 cm deep, the lowest 30 cm off the floor so the tyres fit under it.',
    files: [{ id: 4, name: 'shelf.jpg', type: 'image/jpeg', size: 1_258_291 }],
  }),
  trashed(51, 26, { inbox: true, source: 'portal', body: 'Ring the garage door company about the spring.' }),
  trashed(52, 50, { area: 'recallsynapsis', kind: 'idea', title: 'A weekly digest of new captures by mail', body: 'Sent on Sunday evening.' }),
  trashed(53, 74, { area: 'cavu', title: 'Meeting moved to Thursday, bring the drawings', body: 'At ten, in the small room.' }),
  trashed(54, 5 * 24, { area: 'recallsynapsis', title: 'Token names, first draft', body: 'portal, aim, home-assistant' }),
  trashed(55, 7 * 24, { kind: 'idea', title: 'Capture by voice from the watch', body: 'A shortcut that sends what was said.' }),
  trashed(56, 10 * 24, { body: 'test' }),
]

// Revision n of note as it is now, as GET /api/notes/{id}/revisions/{n} gives it; the first carries what was said.
export const version = (n: Note, revision: number): Version => ({
  revision,
  at: revision === n.revision ? n.changed_at : n.created_at,
  source: n.source,
  said: revision === 1 ? n.said : '',
  restored_from: null,
  title: n.title,
  body: n.body,
  kind: n.kind,
  area: n.area,
  inbox: n.inbox,
  tags: n.tags,
  links: n.links.map((l) => l.ref),
})

// What a note's earlier revisions held where it was not what the note holds now, oldest first.
const EARLIER: Record<number, Partial<Version>[]> = {
  12: [
    { at: before(3 * 24 * 60 + 200), source: 'portal', body: 'Portal marks each tool as free or as needing a tap.', tags: ['approval'], links: [] },
    {
      at: before(2 * 24 * 60 + 300),
      source: 'aim',
      body: 'Portal marks each tool as free or as needing a tap. Recall Synapsis only has to split its tools by risk.\n\n- capture, list and read tools can be free\n- knowledge changes always meet the Allow card',
      tags: ['approval'],
      links: ['notes:18'],
    },
  ],
}

// The revisions a note has, oldest first: each holds what the note holds now, but where EARLIER says otherwise.
export const history = (n: Note): Version[] => Array.from({ length: n.revision }, (_, i) => ({ ...version(n, i + 1), ...EARLIER[n.id]?.[i] }))

// GET /api/notes/{id}/revisions from a note's revisions, oldest first: each as the history lists it, the newest first.
export const listed = (versions: Version[]) => ({
  revisions: versions.map(({ revision, at, source, said, restored_from }) => ({ revision, at, source, said, restored_from })).reverse(),
})

// What many=1 adds: older notes, two days apart from ten days back, so a list holds more than it shows.
const PAST: [Kind, string, string, string[]][] = [
  ['note', 'Longhorn snapshots before every upgrade', 'personal', ['homelab']],
  ['idea', 'Suggest tags from earlier notes', 'recallsynapsis', ['tags']],
  ['note', 'Cloudflare Access covers the whole hostname', 'portal', ['access']],
  ['note', 'Vinterdekk på før første snøfall', 'personal', ['bil']],
  ['idea', 'Show what an agent did overnight', 'cavu', ['agents']],
  ['note', 'The data directory is made with mode 700', 'recallsynapsis', ['security']],
  ['note', 'Pane titles follow the working directory', 'aim', ['tmux']],
  ['idea', 'A dry run for every migration', 'recallsynapsis', ['migrations']],
  ['note', 'Nye pakninger til kjøkkenkrana', 'personal', ['hus']],
  ['note', 'Retry once, then wait for the next night', 'recallsynapsis', ['backup']],
]
export const OLDER: Note[] = Array.from({ length: 60 }, (_, i) => {
  const [kind, title, area, tags] = PAST[i % PAST.length]
  return note(300 + i, (10 + 2 * i) * 24 * 60, { kind, title, area, tags, body: title })
})

// GET /api/notes from notes, as the server answers it: those the query asks for, outside the trash and the archive, or
// with trashed=true in the trash or with archived=true in the archive outside it, the most recently changed, trashed or
// archived first, as many as its limit, and how many it asked for in all.
export function listNotes(notes: Note[], q: URLSearchParams): List {
  const asks = (key: string, value: string) => !q.has(key) || q.get(key) === value
  const trash = q.get('trashed') === 'true'
  const archive = q.get('archived') === 'true'
  const when = (n: Note) => n.trashed_at ?? n.archived_at ?? n.changed_at
  const found = notes
    .filter(
      (n) =>
        !!n.trashed_at === trash &&
        (trash || !!n.archived_at === archive) &&
        asks('inbox', String(n.inbox)) &&
        asks('area', n.area) &&
        asks('kind', n.kind) &&
        (!q.has('tag') || n.tags.includes(q.get('tag')!)),
    )
    .sort((a, b) => when(b).localeCompare(when(a)))
  return { notes: found.slice(0, Number(q.get('limit')) || 50).map(row), total: found.length }
}

// GET /api/notes/tags from notes: each tag of a note outside the trash, of the archive when archived and else outside it,
// by tag, with how many notes have it.
export function tagsOf(notes: Note[], archived = false) {
  const count = new Map<string, number>()
  for (const t of notes.filter((n) => !n.trashed_at && !!n.archived_at === archived).flatMap((n) => n.tags)) count.set(t, (count.get(t) ?? 0) + 1)
  return { tags: [...count].sort(([a], [b]) => a.localeCompare(b)).map(([tag, count]) => ({ tag, count })) }
}

// GET /api/search from notes, as the notes module answers it: every note outside the trash, archived or not, whose
// title, body or tags hold q, in any case, and in the area asked for, if one is.
export function searchNotes(notes: Note[], q: string, area: string | null): Hit[] {
  const has = (n: Note) => [n.title, n.body, ...n.tags].join('\n').toLowerCase().includes(q.toLowerCase())
  return notes
    .filter((n) => !n.trashed_at && has(n) && (!area || n.area === area))
    .map((n) => ({
      ref: n.ref,
      kind: n.kind,
      title: label(n),
      snippet: n.body,
      area: n.area,
      state: stateOf(n),
      changed_at: n.changed_at,
    }))
}

// The day GET /api/tasks gives the harness: Monday 23 November 2026 in Oslo, with weeks that begin on a Monday.
export const NOW: Now = { date: '2026-11-23', weekday: 'Monday', time: '10:00', timezone: 'Europe/Oslo', week_start: 'monday' }

// GET /api/tasks/notify for a user who has changed none of the kinds.
export const KINDS: Kinds = { start: true, morning: true, morning_at: '07:00', deadline: false, deadline_at: '18:00', untimed: false, untimed_at: '09:00' }

const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const weekday = (date: string) => (date ? WEEKDAYS[new Date(date + 'T00:00:00Z').getUTCDay()] : '')

// The fields of a task its log tells of, as the wire names them; done is told of apart.
const FIELDS = ['title', 'area', 'planned_from', 'planned_to', 'planned_time', 'deadline', 'list', 'notes'] as const

// A task with what follows from what it holds: the weekday of each date, its state and whether it has notes.
const settled = (t: Task): Task => ({
  ...t,
  planned_from_day: weekday(t.planned_from),
  planned_to_day: weekday(t.planned_to),
  deadline_day: weekday(t.deadline),
  has_notes: t.notes !== '',
  state: t.done_at ? 'done' : t.planned_from || t.deadline || t.list ? 'open' : 'unsorted',
})

// A task of the personal area made minutes ago, a from alone planning that one day; its log is its making, and its marking
// done once it is, unless t gives one.
export function task(id: number, minutes: number, t: Partial<Task>): Task {
  const made: Task = {
    id,
    ref: `tasks:${id}`,
    area: 'personal',
    title: '',
    planned_from: '',
    planned_from_day: '',
    planned_to: '',
    planned_to_day: '',
    planned_time: '',
    deadline: '',
    deadline_day: '',
    list: '',
    state: 'open',
    done_at: null,
    has_notes: false,
    source: 'web',
    created_at: before(minutes),
    changed_at: before(minutes),
    trashed_at: null,
    notes: '',
    said: '',
    links: [],
    linked_from: [],
    log: [],
    now: NOW,
    ...t,
  }
  made.planned_to ||= made.planned_from
  const making: Entry = {
    at: made.created_at,
    source: made.source,
    said: made.said,
    changes: FIELDS.filter((f) => made[f]).map((f) => (f === 'notes' ? { field: f } : { field: f, from: '', to: made[f] })),
  }
  const marked: Entry[] = made.done_at ? [{ at: made.done_at, source: made.source, said: '', changes: [{ field: 'done', from: 'false', to: 'true' }] }] : []
  return settled({ ...made, log: t.log ?? [...marked, making] })
}

// A task as a list gives it.
export const taskRow = ({ notes: _, said: __, links: ___, linked_from: ____, log: _____, now: ______, ...r }: Task): TaskRow => r

const taskKey = (t: Task) => `${t.planned_from || t.deadline || '~'} ${t.planned_time || '~'}`
const order = (a: Task, b: Task) => (taskKey(a) < taskKey(b) ? -1 : taskKey(a) > taskKey(b) ? 1 : a.id - b.id)

// GET /api/tasks from tasks, as the server answers it: the open tasks outside the trash, or the done with done=true, or
// with trashed=true the whole trash, done and open alike, of the area and the list asked, or those to sort, of the span
// asked, whose plan overlaps it or whose deadline lies in it, a side left out being open, in the server's order, as many
// as its limit, how many it asked for in all, and now.
export function listTasks(tasks: Task[], q: URLSearchParams, now: Now): TaskList {
  const done = q.get('done') === 'true'
  const trash = q.get('trashed') === 'true'
  const list = q.get('list') === 'none' ? '' : q.get('list')
  const from = q.get('from') ?? ''
  const to = q.get('to') || '9999-12-31'
  const found = tasks
    .filter(
      (t) =>
        !!t.trashed_at === trash &&
        ((trash && !done) || !!t.done_at === done) &&
        (!q.has('area') || t.area === q.get('area')) &&
        (list === null || t.list === list) &&
        (q.get('unsorted') !== 'true' || t.state === 'unsorted') &&
        ((!from && !q.get('to')) || (t.planned_from && t.planned_from <= to && t.planned_to >= from) || (t.deadline && t.deadline <= to && t.deadline >= from)),
    )
    .sort(trash ? (a, b) => b.trashed_at!.localeCompare(a.trashed_at!) : done ? (a, b) => b.done_at!.localeCompare(a.done_at!) : order)
  const offset = Number(q.get('offset'))
  return { tasks: found.slice(offset, offset + (Number(q.get('limit')) || 50)).map(taskRow), total: found.length, now }
}

// POST /api/tasks for one task, as the server makes it, or its refusal.
export function makeTask(id: number, body: Record<string, unknown>, said: string): Task | [number, string] {
  const title = String(body.title ?? '').trim()
  if (!title || [...title].length > 200) return [400, 'title: give 1 to 200 characters']
  const { links, ...rest } = body
  const given = Object.fromEntries(Object.entries(rest).map(([k, v]) => [k, String(v)]))
  return task(id, 0, { ...given, title, said, list: (given.list ?? '') as Task['list'], links: refs(...((links as string[]) ?? [])) })
}

// PATCH /api/tasks/{id}, as the server applies it: a from sets the plan, one day unless a to comes with it, and a from of
// "" clears the plan whole; a to of "" makes the plan one day; then the time. A change of what the task holds writes an
// entry of its log.
export function changeTask(t: Task, body: Record<string, unknown>): Task | [number, string] {
  if (Object.keys(body).length === 0) return [400, 'nothing to change']
  const next: Task = { ...t }
  for (const k of ['title', 'notes', 'area', 'deadline', 'list'] as const) if (k in body) Object.assign(next, { [k]: String(body[k]) })
  next.title = next.title.trim()
  if ('planned_from' in body) Object.assign(next, { planned_from: String(body.planned_from), planned_to: String(body.planned_to ?? '') }, !body.planned_from && { planned_time: '' })
  else if ('planned_to' in body) next.planned_to = String(body.planned_to)
  next.planned_to ||= next.planned_from
  if ('planned_time' in body) next.planned_time = String(body.planned_time)
  if ('done' in body) next.done_at = body.done ? (t.done_at ?? new Date().toISOString()) : null
  if (Array.isArray(body.links)) next.links = refs(...(body.links as string[]))
  if (!next.title || [...next.title].length > 200) return [400, 'title: give 1 to 200 characters']
  if (!next.planned_from && next.planned_to) return [400, 'planned_to: give planned_from too']
  if (!next.planned_from && next.planned_time) return [400, 'planned_time: give planned_from too']
  if (next.planned_to < next.planned_from) return [400, `planned_to: ${next.planned_to} is before planned_from ${next.planned_from}`]
  // In the server's order: the fields as the wire lists them, then done, then the notes and the links.
  const changes: Entry['changes'] = FIELDS.filter((f) => f !== 'notes' && next[f] !== t[f]).map((f) => ({ field: f, from: t[f], to: next[f] }))
  if (!!next.done_at !== !!t.done_at) changes.push({ field: 'done', from: String(!!t.done_at), to: String(!!next.done_at) })
  if (next.notes !== t.notes) changes.push({ field: 'notes' })
  if (next.links.map((l) => l.ref).join() !== t.links.map((l) => l.ref).join()) changes.push({ field: 'links' })
  if (changes.length === 0) return t
  const at = new Date().toISOString()
  return settled({ ...next, source: 'web', changed_at: at, log: [{ at, source: 'web', said: '', changes }, ...t.log] })
}

// The open tasks of the harness, as the tasks screens are drawn: dates from the Monday of NOW, made in the order listed.
export const TASKS: Task[] = (
  [
    [{ title: 'Fikse lyset i garasjen', source: 'portal', said: 'Lyset i garasjen blinker igjen. Legg inn at det må fikses.', links: refs('tasks:9') }, 12],
    [{ title: 'Skifte til vinterdekk', planned_from: '2026-11-21' }],
    [{ title: 'Stenge vannet på hytta', area: 'hytta', planned_from: '2026-11-21', planned_to: '2026-11-22' }],
    [{ title: 'Betale fakturaen fra elektrikeren', deadline: '2026-11-20' }],
    [{ title: 'Ringe rørleggeren', planned_from: '2026-11-23', planned_time: '14:00' }],
    [{ title: 'Hente pakke på posten', planned_from: '2026-11-23' }],
    [{ title: 'Ringe snekkeren om annekset', area: 'hytta', planned_from: '2026-11-23' }],
    [{ title: 'Søke om byggetillatelse for annekset', area: 'hytta', deadline: '2026-11-27' }],
    [
      {
        title: 'Rydde garasjen',
        changed_at: before(2 * 60),
        links: refs('notes:22'),
        planned_from: '2026-11-28',
        planned_to: '2026-11-29',
        notes: '- kaste gammel maling\n- sortere skruene\n- få plass til bilen før snøen',
        log: [
          { at: before(2 * 60), source: 'web', said: '', changes: [{ field: 'notes' }] },
          {
            at: before(14 * 60),
            source: 'web',
            said: '',
            changes: [
              { field: 'planned_from', from: '2026-11-21', to: '2026-11-28' },
              { field: 'planned_to', from: '2026-11-21', to: '2026-11-29' },
            ],
          },
          {
            at: before(4 * 24 * 60),
            source: 'portal',
            said: 'Legg inn at jeg må rydde garasjen på lørdag.',
            changes: [
              { field: 'title', from: '', to: 'Rydde garasjen' },
              { field: 'area', from: '', to: 'personal' },
              { field: 'planned_from', from: '', to: '2026-11-21' },
              { field: 'planned_to', from: '', to: '2026-11-21' },
            ],
          },
        ],
      },
    ],
    [{ title: 'Vaske bilen', planned_from: '2026-11-28', planned_to: '2026-11-29' }],
    [{ title: 'Handle materialer', area: 'hytta', planned_from: '2026-11-28', planned_to: '2026-11-29', list: 'soon' }],
    [{ title: 'Kjøre ved til hytta', area: 'hytta', planned_from: '2026-12-05', planned_to: '2026-12-06' }],
    [{ title: 'Bytte olje på bilen', planned_from: '2026-12-09', planned_time: '08:30' }],
    [{ title: 'Bestille EU-kontroll', deadline: '2026-12-14', list: 'soon' }],
    [{ title: 'Måle opp kjøkkenet på hytta', area: 'hytta', list: 'soon' }],
    [{ title: 'Bytte pakning i kjøkkenkrana', list: 'soon' }],
    [{ title: 'Bygge vedskjul', area: 'hytta', list: 'someday' }],
    [{ title: 'Male gjerdet', list: 'someday' }],
    [{ title: 'Legge inn fiber på hytta', area: 'hytta', list: 'someday', notes: 'Spør kommunen om graving langs veien.' }],
    [{ title: 'Bestille årlig service', area: 'hytta', planned_from: '2027-10-12' }],
    [{ title: 'Fornye forsikringen', area: 'hytta', deadline: '2027-11-01' }],
  ] as [Partial<Task>, number?][]
).map(([t, minutes], i) => task(i + 1, minutes ?? (40 - i) * 24 * 60, t))

// GET /api/search from tasks, as the tasks module answers it: every task outside the trash, done or open, whose title or
// notes hold q, in any case, and in the area asked for, if one is.
export function searchTasks(tasks: Task[], q: string, area: string | null): Hit[] {
  const has = (t: Task) => (t.title + '\n' + t.notes).toLowerCase().includes(q.toLowerCase())
  return tasks
    .filter((t) => !t.trashed_at && has(t) && (!area || t.area === area))
    .map((t) => ({ ref: t.ref, kind: 'task', title: t.title, snippet: t.notes, area: t.area, state: t.state, changed_at: t.changed_at }))
}

// The done tasks of the harness, the most recently done first, each done at the time of Oslo given on a day of the week
// of NOW: Done lists them by day.
const oslo = (date: string, time: string) => new Date(`${date}T${time}:00+01:00`).toISOString()
export const DONE: Task[] = (
  [
    [{ title: 'Kjøpe frostvæske', list: 'soon', notes: 'Den blå, til minus 25.' }, '2026-11-23', '09:10'],
    [{ title: 'Bestille brøyting til hytta', area: 'hytta', links: refs('calendar:3') }, '2026-11-22', '19:30'],
    [{ title: 'Rense sluket på badet' }, '2026-11-22', '11:05'],
    [{ title: 'Skifte lyspærer i gangen', planned_from: '2026-11-21' }, '2026-11-21', '15:40'],
    [{ title: 'Bære inn utemøblene' }, '2026-11-21', '12:20'],
    [{ title: 'Kjøpe hyllekonsoller', list: 'soon' }, '2026-11-20', '17:05'],
    [{ title: 'Smøre garasjeporten' }, '2026-11-19', '18:40'],
    [{ title: 'Hente vinterhjulene på dekkhotellet' }, '2026-11-19', '10:15'],
    [{ title: 'Kappe ved til peisen', area: 'hytta' }, '2026-11-18', '20:05'],
    [{ title: "Put a task's dates, its list and its area behind Save", area: 'recallsynapsis', links: refs('knowledge:10') }, '2026-11-18', '16:30'],
  ] as [Partial<Task>, string, string][]
).map(([t, date, time], i) => task(101 + i, (12 + i) * 24 * 60, { ...t, done_at: oslo(date, time), changed_at: oslo(date, time) }))

// What many=1 adds to the done: sixty more, two a day from the Tuesday before NOW back, so Done holds more than it shows.
const CHORES = ['Spyle terrassen', 'Bytte lås på boden', 'Sjekke oljen på bilen', 'Rydde kjøleskapet', 'Kjøpe ny dørmatte', 'Skifte batteri i dørklokka']
export const OLDER_DONE: Task[] = Array.from({ length: 60 }, (_, i) => {
  const at = oslo(add('2026-11-17', -Math.floor(i / 2)), i % 2 ? '10:15' : '18:40')
  return task(201 + i, (20 + i) * 24 * 60, { title: CHORES[i % CHORES.length], area: i % 3 ? 'personal' : 'hytta', done_at: at, changed_at: at })
})

// The trashed tasks of the harness, the most recently trashed first.
export const TRASHED: Task[] = (
  [
    [{ title: 'Ringe banken om lånet', planned_from: '2026-11-24', notes: 'Spør om fastrente på resten av lånet.' }, 2 * 60],
    [{ title: 'Kjøpe ny snøfreser', list: 'someday' }, 26 * 60],
    [{ title: 'Rydde i bilen', area: 'hytta' }, 5 * 24 * 60],
  ] as [Partial<Task>, number][]
).map(([t, minutes], i) => task(301 + i, minutes + 3 * 24 * 60, { ...t, trashed_at: before(minutes) }))

// What Today would show of tasks, which today=none leaves out.
export function onToday(tasks: Task[], now: Now) {
  const { left, late, today } = groupTasks(tasks, now)
  return [...left, ...late, ...today].map((t) => t.id)
}

// The tasks routes from tasks, as the server answers them, as a status and a body, none with 204, a task in full with its
// links resolved among notes and tasks, and the decisions and events when given; tell hears of each task made, changed or deleted,
// and of none when the trash is emptied.
export function answerTasks(
  tasks: Task[],
  method: string,
  url: URL,
  body: Record<string, unknown>,
  now: Now,
  tell: (t?: Task) => void,
  notes: Note[] = [],
  decisions: Decision[] = [],
  events: Series[] = [],
): [number, unknown] {
  const whole = (x: Task) => ({ ...resolved(x, notes, tasks, decisions, events), now })
  if (url.pathname === '/api/tasks' && method === 'GET') return [200, listTasks(tasks, url.searchParams, now)]
  if (url.pathname === '/api/tasks' && method === 'POST') {
    const made: Task[] = []
    for (const b of body.tasks as Record<string, unknown>[]) {
      const t = makeTask(Math.max(0, ...tasks.map((x) => x.id), ...made.map((x) => x.id)) + 1, b, String(body.said ?? ''))
      if (Array.isArray(t)) return [t[0], { error: t[1] }]
      made.push(t)
    }
    tasks.push(...made)
    made.forEach((t) => tell(t))
    return [201, { tasks: made.map(taskRow), now }]
  }
  if (url.pathname === '/api/tasks/trash' && method === 'DELETE') {
    for (const t of tasks.filter((x) => x.trashed_at)) tasks.splice(tasks.indexOf(t), 1)
    tell()
    return [204, undefined]
  }
  const [, id, part] = /^\/api\/tasks\/(\d+)(?:\/(trash|restore))?$/.exec(url.pathname) ?? []
  const t = tasks.find((x) => x.id === Number(id))
  if (!t) return [404, { error: 'not found' }]
  const told = (x: Task): [number, unknown] => {
    tell(x)
    return [200, whole(x)]
  }
  // Trashing a task in the trash, or restoring one outside it, changes nothing and tells nothing.
  if (part && method === 'POST') return !!t.trashed_at === (part === 'trash') ? [200, whole(t)] : told(Object.assign(t, { trashed_at: part === 'trash' ? new Date().toISOString() : null }))
  if (method === 'GET' && !part) return [200, whole(t)]
  if (method === 'DELETE' && !part) {
    if (!t.trashed_at) return [409, { error: `task ${t.id} is not in the trash, and only a task in the trash is deleted: conflict` }]
    tasks.splice(tasks.indexOf(t), 1)
    tell(t)
    return [204, undefined]
  }
  if (method !== 'PATCH' || part) return [404, { error: 'not found' }]
  if (t.trashed_at) return [409, { error: 'the task is in the trash, and is restored before it is changed: conflict' }]
  const changed = changeTask(t, body)
  if (Array.isArray(changed)) return [changed[0], { error: changed[1] }]
  if (changed === t) return [200, whole(t)]
  return told(Object.assign(t, changed))
}

// The decisions of recallsynapsis, as the knowledge screens are drawn, the newest day first and, within a day, the most
// recently made first, as GET /api/knowledge lists them. Most were recorded in one retrospective; one was mended in the
// web app since. None of another area has any.
const recorded = { created_at: oslo('2026-11-23', '21:40'), changed_at: oslo('2026-11-23', '21:40'), changed_by: 'aim', revision: 1 }
type Drawn = Pick<Decision, 'id' | 'decision' | 'why' | 'source' | 'decided'> & Partial<Decision> & { replacing?: number }
const DRAWN: Drawn[] = [
  {
    id: 11,
    decision: 'Tasks opens on Agenda, where each open task is once, under Scheduled or Unscheduled',
    why: 'Not recorded: the owner built it directly.',
    source: 'https://github.com/mhersson/recallsynapsis/pull/41',
    decided: '2026-11-26',
    replacing: 7,
    created_at: oslo('2026-11-26', '22:14'),
    changed_at: oslo('2026-11-26', '22:14'),
  },
  {
    id: 10,
    decision: 'A switch saves the moment it is flipped, and a field waits for an explicit Save',
    why: 'A date or a time has in-between values while it is typed or stepped through, and none of those should be saved. A switch has none.',
    source: "The owner's words on the built task page; the push playground's verdict",
    decided: '2026-11-23',
    replacing: 6,
    revision: 2,
    changed_at: oslo('2026-11-24', '09:12'),
    changed_by: 'web',
  },
  {
    id: 9,
    decision: "What a person chooses about behaviour is set in the web app's Settings, not in the configuration file",
    why: '“The most user friendly”. The file is for whoever runs the server.',
    source: "Push's design pass",
    decided: '2026-11-23',
  },
  { id: 8, decision: 'The list is Soon, not Next', why: 'Next read as next week, beside the shortcut of that name.', source: 'The spec, section 7', decided: '2026-11-23' },
  {
    id: 7,
    decision: 'With tasks on, a person lands on Today',
    why: 'Chosen in the tasks playground, where Today was the first of the views and held what waits to be sorted, what is left from earlier, what is overdue and what the day holds.',
    source: "The tasks playground's verdict",
    decided: '2026-11-23',
  },
  {
    id: 6,
    decision: "On a task's page the title and the notes are behind Save, and the other controls save as they change",
    why: "The owner's first choice in the tasks playground. Left the same day, once the owner saw it built.",
    source: "The tasks playground's verdict",
    decided: '2026-11-23',
    created_at: oslo('2026-11-23', '11:32'),
    changed_at: oslo('2026-11-23', '11:32'),
  },
  {
    id: 5,
    decision: "A tool is named verb and the module's noun: `create_note`, not `capture`",
    why: 'So one sees which module a tool belongs to, and `capture` could as well have meant `update_note`.',
    source: 'Review of the notes plan',
    decided: '2026-11-22',
  },
  {
    id: 4,
    decision: 'SQLite, not PostgreSQL',
    why: "No PostgreSQL runs in the cluster, and Portal, CAVU and ContextMatrix all use pure Go SQLite. Turned down: the requirements note's PostgreSQL.",
    source: 'The spec, section 2',
    decided: '2026-11-22',
  },
  {
    id: 3,
    decision: 'Recall has no approval mechanism. Approval belongs to the client, and only a change to curated knowledge must meet its card',
    why: "The spec gives the limit the owner accepted, that this guards against an overeager agent and not a hostile client, and no reason beyond it. Turned down: the requirements note's change sets.",
    source: 'The spec, section 2',
    decided: '2026-11-22',
  },
  {
    id: 2,
    decision: 'An idea is a kind of note, and a project is an area',
    why: "Not recorded. Turned down: the requirements note's Idea and Workspace as things of their own.",
    source: 'The spec, section 2',
    decided: '2026-11-22',
  },
  { id: 1, decision: 'Tasks are lean: no recurrence, no priority, no subtasks', why: 'Not recorded.', source: 'The spec, section 2', decided: '2026-11-22' },
]
export const DECISIONS: Decision[] = DRAWN.map(({ replacing: _, ...d }) => ({
  ref: `knowledge:${d.id}`,
  area: 'recallsynapsis',
  state: DRAWN.some((x) => x.replacing === d.id) ? 'replaced' : 'stands',
  replaces: null,
  replaced_by: null,
  ...recorded,
  ...d,
}))
for (const d of DRAWN.filter((x) => x.replacing)) {
  const [newer, older] = [DECISIONS.find((x) => x.id === d.id)!, DECISIONS.find((x) => x.id === d.replacing)!]
  newer.replaces = { ref: older.ref, decision: older.decision, decided: older.decided }
  older.replaced_by = { ref: newer.ref, decision: newer.decision, decided: newer.decided }
}

// What the owner said as a client recorded a decision, and the line of the one mended since as it was recorded.
const SAID: Record<number, string> = {
  11: 'Tasks opens on Agenda now. Record it, and that it replaces landing on Today.',
  10: 'Record that a switch saves at once and a field waits for Save, and that it replaces what I chose first.',
  6: "Record how a task's page saves, as I chose it in the playground.",
}
const RECORDED_AS: Record<number, string> = { 10: 'A switch saves the moment it is flipped, and a field waits for Save' }

// The wording of d as it now reads, as its revision in full gives it.
export const decisionWording = (d: Decision, said = ''): Worded => ({ revision: d.revision, at: d.changed_at, by: d.changed_by, said, ...fieldsOf(d) })

// The wordings of a fixed decision, oldest first: the one a client recorded and, for the one mended since, the one it has
// now.
export function decisionWordings(d: Decision): Worded[] {
  const first = { ...decisionWording(d, SAID[d.id]), revision: 1, at: d.created_at, by: 'aim', decision: RECORDED_AS[d.id] ?? d.decision }
  return d.revision === 1 ? [first] : [first, decisionWording(d)]
}

// The day GET /api/knowledge gives the harness: the decisions are of the days before it.
export const DECIDED_TODAY = '2026-11-27'

// GET /api/knowledge/{id} from decisions: d with the notes and tasks outside the trash that link to it.
export const decisionOf = (d: Decision, notes: Note[], tasks: Task[]): Full => ({ ...d, linked_from: linking(d.ref, notes, tasks) })

// GET /api/search from decisions, as the knowledge module answers it: every decision, standing or replaced, whose line,
// why or source holds q, in any case, and in the area asked for, if one is.
export function searchDecisions(decisions: Decision[], q: string, area: string | null): Hit[] {
  const has = (d: Decision) => [d.decision, d.why, d.source].join('\n').toLowerCase().includes(q.toLowerCase())
  return decisions
    .filter((d) => has(d) && (!area || d.area === area))
    .map((d) => ({ ref: d.ref, kind: 'decision', title: d.decision, snippet: d.why, area: d.area, state: d.state, changed_at: d.changed_at }))
}

// The calendar's today in the harness, as GET /api/calendar gives it: the day of NOW, in its ISO week.
export const CALENDAR_NOW: CalendarNow = { date: '2026-11-23', weekday: 'Monday', time: '10:00', timezone: 'Europe/Oslo', week: 48 }

// GET /api/calendar/notify for a user who has changed none of the kinds.
export const CALENDAR_KINDS: CalendarKinds = { before: true, before_minutes: 15, morning: true, morning_at: '07:00' }

// What a day changed on its own has of its own: its texts, and both its times or neither.
type Own = Partial<Record<'title' | 'where' | 'description' | 'starts' | 'ends', string>>

// An event as the server keeps it: where it is and its description, if any, its series and how it ends, the days changed
// on their own, by the date each has in it, with what each has of its own, the days cancelled, and when and by what it last
// changed, a token's name or web, by default on CHANGED by web.
export type Series = {
  id: number
  title: string
  area: string
  starts: string
  ends: string
  repeats?: 'daily' | 'weekly' | 'monthly' | 'yearly'
  until?: string
  times?: number
  own?: Record<string, Own>
  cancelled?: string[]
  where?: string
  description?: string
  changed_by?: string
  changed_at?: string
}

// How each rule steps from one day of a series to the next, in months and days.
const STEPS = { daily: [0, 1], weekly: [0, 7], monthly: [1, 0], yearly: [12, 0] }

// The dates of the series e up to to and to its end, leaving out a date that does not exist, as the server does.
function seriesDays(e: Series, to: string): string[] {
  const first = e.starts.slice(0, 10)
  if (!e.repeats) return [first]
  const [months, days] = STEPS[e.repeats]
  const d = at(first)
  const out = []
  for (let k = 0; ; k++) {
    const x = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + k * months, d.getUTCDate() + k * days))
    const date = x.toISOString().slice(0, 10)
    if (date > to || (e.until && date > e.until) || (e.times && out.length === e.times)) return out
    if (days || x.getUTCDate() === d.getUTCDate()) out.push(date)
  }
}

// The day date of the series e as the series has it: its texts, and its times of day on that date, with its length in days.
function plain(e: Series, date: string) {
  const length = (at(e.ends.slice(0, 10)).getTime() - at(e.starts.slice(0, 10)).getTime()) / 864e5
  return { title: e.title, where: e.where ?? '', description: e.description ?? '', starts: date + e.starts.slice(10), ends: add(date, length) + e.ends.slice(10) }
}

// The occurrences of events with time on a day from from to to, as the server lists them, with no overlaps yet: one that
// ends at 00:00 has none on the day it ends.
function spread(events: Series[], from: string, to: string): Occurrence[] {
  const out: Occurrence[] = []
  for (const e of events) {
    // Each day of the series up to to, and each day changed on its own, wherever it now is, but those cancelled.
    for (const date of new Set([...seriesDays(e, to), ...Object.keys(e.own ?? {})])) {
      if (e.cancelled?.includes(date)) continue
      const day = { ...plain(e, date), ...e.own?.[date] }
      out.push({
        id: e.id,
        ref: `calendar:${e.id}`,
        title: day.title,
        area: e.area,
        where: day.where,
        all_day: day.starts.length === 10,
        starts: day.starts,
        starts_day: weekday(day.starts.slice(0, 10)),
        ends: day.ends,
        ends_day: weekday(day.ends.slice(0, 10)),
        occurrence: date,
        repeats: e.repeats ?? '',
        differs: !!e.own?.[date],
        overlaps: [],
      })
    }
  }
  return out
    .filter((o) => o.starts <= to + 'T23:59' && (o.ends === from || o.ends > from + 'T00:00'))
    .sort((a, b) => a.starts.localeCompare(b.starts) || a.ends.localeCompare(b.ends) || a.id - b.id || a.occurrence.localeCompare(b.occurrence))
}

// GET /api/calendar from events, as the server answers it: with a span, each occurrence with time on a day of it, of the
// area asked, the soonest first, each with the timed occurrences of any area it overlaps; with no span none; and now and
// whether there is any event.
export function listEvents(events: Series[], q: URLSearchParams, now: CalendarNow): CalendarPage {
  const [from, to] = [q.get('from'), q.get('to')]
  const page = { now, has_events: events.length > 0 }
  if (!from || !to) return page
  const pool = spread(events, add(from, -1), add(to, 1))
  const overlaps = (o: Occurrence) =>
    o.all_day ? [] : pool.filter((p) => !p.all_day && p.starts < o.ends && p.ends > o.starts && (p.id !== o.id || p.occurrence !== o.occurrence)).map(({ ref, occurrence, title, starts, ends }) => ({ ref, occurrence, title, starts, ends }))
  return { ...page, occurrences: spread(events, from, to).filter((o) => !q.get('area') || o.area === q.get('area')).map((o) => ({ ...o, overlaps: overlaps(o) })) }
}

// When every event last changed: Sunday 22 November at 20:40 in Oslo.
const CHANGED = '2026-11-22T19:40:00Z'

// GET /api/search from events, as the calendar module answers it: every event whose title, description or where holds q,
// in any case, and in the area asked for, if one is.
export function searchEvents(events: Series[], q: string, area: string | null): Hit[] {
  const has = (e: Series) => [e.title, e.description, e.where].join('\n').toLowerCase().includes(q.toLowerCase())
  return events
    .filter((e) => has(e) && (!area || e.area === area))
    .map((e) => ({ ref: `calendar:${e.id}`, kind: 'event', title: e.title, snippet: e.description ?? '', area: e.area, state: '', changed_at: CHANGED }))
}

// GET /api/calendar/{id} from events, as the server answers it, as a status and a body: the event in full, with what links
// to it among notes and tasks, on its day occurrence, or, when that is '', as its series has it on its first day, with no
// overlaps of a series.
export function eventOf(events: Series[], id: number, occurrence: string, now: CalendarNow, notes: Note[] = [], tasks: Task[] = []): [number, unknown] {
  const e = events.find((x) => x.id === id)
  if (!e) return [404, { error: `event calendar:${id}: not found` }]
  if (occurrence && !e.repeats) return [400, { error: `event calendar:${id} does not repeat, so no occurrence of it is named: invalid` }]
  const days = seriesDays(e, e.until || e.times ? '9999-12-31' : add(now.date, 400)).filter((d) => !e.cancelled?.includes(d))
  if (occurrence && !days.includes(occurrence)) return [404, { error: `event calendar:${id} has no day "${occurrence}": not found` }]
  const date = occurrence || e.starts.slice(0, 10)
  const from = ((occurrence && e.own?.[date]?.starts) || date).slice(0, 10)
  const pool = occurrence || !e.repeats ? events : [{ ...e, own: undefined, cancelled: undefined }]
  const row = listEvents(pool, new URLSearchParams({ from, to: from }), now).occurrences!.find((o) => o.id === id && o.occurrence === date)!
  const full: CalendarEvent = {
    ...row,
    description: (occurrence ? e.own?.[occurrence]?.description : undefined) ?? e.description ?? '',
    until: e.until ?? '',
    times: e.times ?? 0,
    series_starts: e.repeats ? e.starts : '',
    series_ends: e.repeats ? e.ends : '',
    next: (e.repeats && days.find((d) => d >= now.date)) || '',
    last: (e.until || e.times ? days.at(-1) : '') ?? '',
    changed_by: e.changed_by ?? 'web',
    changed_at: e.changed_at ?? CHANGED,
    linked_from: linking(row.ref, notes, tasks),
    now,
  }
  return [200, full]
}

// What the server refuses of an event, as its line says it, or ''.
function refusal(e: Series): string {
  const n = (s = '') => [...s].length
  const form = (s: string) => (/^\d{4}-\d{2}-\d{2}$/.test(s) ? 'date' : /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(s) ? 'time' : '')
  const wrong = (['starts', 'ends'] as const).find((k) => !form(e[k]))
  if (!e.title || n(e.title) > 200 || /\p{Cc}/u.test(e.title)) return 'a title is one line of 1 to 200 characters'
  if (n(e.description) > 4000 || /[^\P{Cc}\n\t]/u.test(e.description ?? '')) return 'a description is at most 4000 characters, with no control characters but newlines and tabs'
  if (n(e.where) > 500 || /\p{Cc}/u.test(e.where ?? '')) return 'where is one line of at most 500 characters'
  if (wrong) return `${wrong} "${e[wrong]}" is neither a date, YYYY-MM-DD, nor a time, YYYY-MM-DDTHH:MM`
  if (form(e.starts) !== form(e.ends)) return `starts ${e.starts} and ends ${e.ends} are both dates, of an event that lasts all day, or both times`
  if (e.ends < e.starts) return `ends ${e.ends} is before starts ${e.starts}`
  if (e.ends === e.starts && form(e.starts) === 'time') return `an event with a time ends after it starts, and ends ${e.ends} is when it starts`
  if (!e.repeats && (e.until || e.times)) return 'until and times end an event that repeats, and this one does not'
  if (e.until && e.until < e.starts.slice(0, 10)) return `until ${e.until} is before the first day, ${e.starts.slice(0, 10)}, which a series always holds`
  if (e.until && e.times) return 'a series ends on a date, until, or after a number of times, never both'
  return ''
}

// e with what a draft or a change b sets, as the server sets it: a text without the space around it, repeats "" taking
// its end with it, and either end clearing the other.
function applied(e: Series, b: Record<string, unknown>): Series {
  const x = { ...e }
  for (const k of ['title', 'where', 'description'] as const) if (typeof b[k] === 'string') x[k] = b[k].trim()
  for (const k of ['starts', 'ends', 'area'] as const) if (typeof b[k] === 'string') x[k] = b[k]
  if ('repeats' in b) Object.assign(x, b.repeats ? { repeats: b.repeats } : { repeats: undefined, until: undefined, times: undefined })
  if ('until' in b || 'times' in b) Object.assign(x, { until: (b.until as string) || undefined, times: (b.times as number) || undefined })
  return x
}

// POST, PATCH and DELETE /api/calendar from events, as the server answers them, as a status and a body, telling of each
// event made, changed, cancelled on one day or deleted: ?occurrence= names the day a change or a delete is of alone.
export function answerEvents(events: Series[], method: string, url: URL, b: Record<string, unknown>, now: CalendarNow, told: (e: Series) => void, notes: Note[] = [], tasks: Task[] = []): [number, unknown] {
  const invalid = (line: string): [number, unknown] => [400, { error: `${line}: invalid` }]
  const stamp = (e: Series) => told(Object.assign(e, { changed_at: new Date().toISOString(), changed_by: 'web' }))
  if (method === 'POST') {
    const e = applied({ id: Math.max(0, ...events.map((x) => x.id)) + 1, title: '', area: 'personal', starts: '', ends: '' }, b)
    // Made with no end, an event with a time is an hour long and one that lasts all day is that one day.
    e.ends ||= e.starts.length === 16 ? new Date(Date.parse(e.starts + 'Z') + 36e5).toISOString().slice(0, 16) : e.starts
    if (refusal(e)) return invalid(refusal(e))
    events.push(e)
    stamp(e)
    return [201, eventOf(events, e.id, '', now, notes, tasks)[1]]
  }
  const id = Number(/^\/api\/calendar\/(\d+)$/.exec(url.pathname)?.[1])
  const day = url.searchParams.get('occurrence') ?? ''
  const read = eventOf(events, id, day, now, notes, tasks)
  const e = events.find((x) => x.id === id)
  if (read[0] !== 200 || !e) return read
  if (method === 'DELETE') {
    if (!day) {
      events.splice(events.indexOf(e), 1)
      told(e)
    } else stamp(Object.assign(e, { cancelled: [...(e.cancelled ?? []), day], own: Object.fromEntries(Object.entries(e.own ?? {}).filter(([d]) => d !== day)) }))
    return [204, null]
  }
  if (day) {
    if (['area', 'repeats', 'until', 'times'].some((k) => k in b)) return invalid("one day has its series' area and rule, so its change gives no area, repeats, until or times")
    const series = plain(e, day)
    const o = applied({ ...e, ...series, ...e.own?.[day], repeats: undefined, until: undefined, times: undefined }, b)
    if (refusal(o)) return invalid(refusal(o))
    // A day keeps only what differs from its series, and both its times or neither.
    const own: Own = Object.fromEntries((['title', 'where', 'description'] as const).filter((k) => o[k] !== series[k]).map((k) => [k, o[k]]))
    if (o.starts !== series.starts || o.ends !== series.ends) Object.assign(own, { starts: o.starts, ends: o.ends })
    e.own = { ...e.own, [day]: own }
    if (!Object.keys(own).length) delete e.own[day]
    stamp(e)
    return eventOf(events, id, day, now, notes, tasks)
  }
  const x = applied(e, b)
  if (refusal(x)) return invalid(refusal(x))
  // A day changed on its own loses its own value of what the change gives, and a day no longer of the series goes.
  const ofSeries = (d: string) => !!x.repeats && seriesDays(x, d).includes(d)
  const given = (k: string) => k in b || (['starts', 'ends'].includes(k) && ('starts' in b || 'ends' in b))
  x.own = Object.fromEntries(
    Object.entries(x.own ?? {})
      .filter(([d]) => ofSeries(d))
      .map(([d, o]) => [d, Object.fromEntries(Object.entries(o).filter(([k]) => !given(k)))])
      .filter(([, o]) => Object.keys(o).length),
  )
  x.cancelled = x.cancelled?.filter(ofSeries)
  stamp(Object.assign(e, x))
  return eventOf(events, id, '', now, notes, tasks)
}

// The events of the harness around NOW, as the calendar screens are drawn: two that overlap; a long weekend in hytta,
// across the end of a week, that a note and a done task link to; a weekly session with one day moved and one cancelled; a
// birthday every year; a party past midnight; a day fuller than Month shows, with a lunch whose place Day shows and a
// change via portal; and a visit to hytta every Saturday until March.
export const EVENTS: Series[] = (
  [
    { title: 'Tannlege', starts: '2026-11-24T14:30', ends: '2026-11-24T15:15' },
    { title: 'Møte i banken', starts: '2026-11-24T15:00', ends: '2026-11-24T16:00' },
    {
      title: 'Langhelg på hytta',
      area: 'hytta',
      starts: '2026-12-04',
      ends: '2026-12-07',
      description: 'Fyr i ovnen **fredag kveld**, så er hytta varm til lørdag.\n\n- Ved fra boden\n- Vann fra brønnen',
    },
    {
      title: 'Trening',
      where: 'Bislett',
      starts: '2026-09-03T18:00',
      ends: '2026-09-03T19:30',
      repeats: 'weekly',
      own: { '2026-11-26': { starts: '2026-11-25T18:00', ends: '2026-11-25T19:30' } },
      cancelled: ['2026-12-10'],
    },
    { title: 'Mammas bursdag', starts: '2020-12-12', ends: '2020-12-12', repeats: 'yearly' },
    { title: 'Nyttårsaften hos Ola', starts: '2026-12-31T19:00', ends: '2027-01-01T01:00' },
    { title: 'Standup', area: 'cavu', starts: '2026-12-01T08:30', ends: '2026-12-01T08:45' },
    { title: 'Review the calendar', area: 'recallsynapsis', starts: '2026-12-01T09:30', ends: '2026-12-01T10:30' },
    { title: 'Rotate the portal keys', area: 'portal', starts: '2026-12-01T11:00', ends: '2026-12-01T11:30', changed_by: 'portal' },
    { title: 'Lunsj med Kari', where: 'Kaffebrenneriet, Grünerløkka', starts: '2026-12-01T12:00', ends: '2026-12-01T13:00' },
    { title: 'Pair on aim', area: 'aim', starts: '2026-12-01T13:30', ends: '2026-12-01T14:30' },
    { title: 'Demo for Ola', area: 'recallsynapsis', starts: '2026-12-01T15:00', ends: '2026-12-01T15:30' },
    { title: 'Elektrikeren kommer', starts: '2026-12-01T16:00', ends: '2026-12-01T17:00' },
    { title: 'Tilsyn på hytta', area: 'hytta', where: 'Sjusjøen', starts: '2026-11-28T10:00', ends: '2026-11-28T14:00', repeats: 'weekly', until: '2027-03-27' },
  ] as (Omit<Series, 'id' | 'area'> & { area?: string })[]
).map((e, i) => ({ id: i + 1, area: 'personal', ...e }))

// The feed as GET /api/feed lists it, newest published first: a story that proposes a new project, and one that proposes an
// experiment for recallsynapsis, with a video to open at YouTube, which the owner saved and voted up. The writer published both
// the evening before the fixed day.
export const STORIES: Story[] = [
  {
    story_id: '2',
    ref: 'feed:2',
    comments: 2,
    key: 'hn-soil-sensors',
    headline: 'Cheap soil sensors go open hardware',
    summary: 'A maker publishes the boards and the firmware of a soil sensor that costs under 5 EUR, with a radio that lasts a winter.',
    publisher: 'Hacker News',
    url: 'https://news.ycombinator.com/item?id=4242',
    published: '2026-11-22',
    sources: [],
    tags: ['hardware', 'sensors'],
    proposal: { feature: 'A sensor network for the cabin', rationale: 'Open boards make ten sensors cheap enough to try, and the cabin stands empty all week.' },
    predecessor: null,
    successor: null,
    created_by: 'claude',
    ingested_at: oslo('2026-11-22', '21:05'),
    feedback: { bookmarked_at: null, vote: 0, voted_at: null, closed_at: null },
  },
  {
    story_id: '1',
    ref: 'feed:1',
    comments: 3,
    key: 'lwn-sqlite-wal2',
    headline: 'SQLite adds a second write-ahead log',
    summary: 'The **wal2** mode switches between two logs, so a checkpoint never waits for a reader to finish.',
    publisher: 'LWN',
    url: 'https://lwn.net/Articles/990001/',
    published: '2026-11-20',
    sources: [{ publisher: 'SQLite Forum', url: 'https://sqlite.org/forum/forumpost/1' }],
    tags: ['databases', 'sqlite'],
    media: { kind: 'link', url: 'https://www.youtube.com/watch?v=dQw4w9WgXcQ', alt: 'The talk that announced it', video: true },
    proposal: {
      area: 'recallsynapsis',
      feature: 'Try wal2 for the event stream’s writes',
      rationale: 'A checkpoint holds the writers back while a long search reads.',
      experiment: 'Run a copy of the database on wal2 for a week and compare the slowest writes.',
    },
    predecessor: null,
    successor: null,
    created_by: 'claude',
    ingested_at: oslo('2026-11-22', '21:00'),
    feedback: { bookmarked_at: oslo('2026-11-22', '21:30'), vote: 1, voted_at: oslo('2026-11-22', '21:31'), closed_at: null },
  },
]

// Each story's discussion as GET /api/feed/{id} gives it. Of the story about wal2: the owner's question, the assistant's
// reply under it, and the owner's follow-up under the reply, which Portal took and which waits for an answer, since the
// owner opts in to discussions. Of the soil sensors: the owner's question, which the assistant answered.
export const THREADS: Record<string, { thread: StoryComment[]; discussion: Discussion }> = {
  '1': {
    thread: [
      turn('1', '1', 'owner', 'Would wal2 help the event stream, or only the searches?', '', '21:40'),
      turn('2', '1', 'agent', 'Both: a checkpoint no longer **waits for a reader**, so a long search stops holding back the stream’s writes.', '1', '21:42'),
      turn('3', '1', 'owner', 'Does it need a rebuild of the database?', '2', '21:45'),
    ],
    discussion: { comments: 3, unanswered: ['3'], closed: false, waiting: true, handoff: 'accepted' },
  },
  '2': {
    thread: [
      turn('4', '2', 'owner', 'Which radio do the boards use?', '', '21:50'),
      turn('5', '2', 'agent', 'LoRa at 868 MHz: one gateway at the cabin reaches every bed.', '4', '21:52'),
    ],
    discussion: { comments: 2, unanswered: [], closed: false, waiting: false, handoff: '' },
  },
}

// A turn of a discussion on the evening before the fixed day; a reply answers the turn it is under.
function turn(id: string, story: string, kind: 'owner' | 'agent', text: string, parent: string, time: string): StoryComment {
  const owner = kind === 'owner'
  const [label, author, key] = owner ? ['Owner', 'web', `web-${id}`] : ['Assistant', 'claude', `claude-${id}`]
  return { comment_id: id, story_id: story, kind, author, label, text, parent, answers: owner ? '' : parent, retry_key: key, at: oslo('2026-11-22', time) }
}

// The owner's preferences: they opt in to discussions and prefer LWN.
export const FEED_PREFERENCES: FeedPreferences = { discussion: true, sources: [{ publisher: 'LWN', preference: 'prefer', changed_at: oslo('2026-11-22', '21:20') }] }

// The feed's routes as the server answers them, from the stories, their discussions and the preferences given, which it
// changes: a page ordered by arrival, publication, bookmark, or by For you, which keeps Latest's order without a muted
// publisher's stories, with no next; a story in full; the feedback; the preferences; and a discussion, where the owner's
// new turn awaits a reply, pending its handoff, while they opt in. told hears each change, as the stream does.
export function answerFeed(
  stories: Story[],
  threads: Record<string, { thread: StoryComment[]; discussion: Discussion }>,
  prefs: FeedPreferences,
  method: string,
  url: URL,
  body: Record<string, unknown>,
  told: (c: Change) => void,
): [number, unknown] {
  const counts = (): FeedCounts => ({
    saved: stories.filter((s) => s.feedback.bookmarked_at).length,
    up: stories.filter((s) => s.feedback.vote === 1).length,
    down: stories.filter((s) => s.feedback.vote === -1).length,
  })
  const areaOf = (s: Story) => AREAS.find((a) => a.slug === s.proposal.area)
  const tell = (kind: string, s?: Story, comment_id?: string) =>
    told({ module: 'feed', kind, id: Number(s?.story_id ?? 0), area: (s && areaOf(s)?.id) ?? 0, ...(s && { story_id: s.story_id }), ...(comment_id && { comment_id }) })
  if (url.pathname === '/api/feed/preferences') {
    if (method === 'PATCH') {
      const picks = (body.sources ?? []) as { publisher: string; preference: '' | 'prefer' | 'mute' }[]
      const others = prefs.sources.filter((p) => !picks.some((x) => x.publisher.toLowerCase() === p.publisher.toLowerCase()))
      const at = new Date().toISOString()
      Object.assign(prefs, {
        assistant: body.assistant ?? prefs.assistant,
        discussion: typeof body.discussion === 'boolean' ? body.discussion : prefs.discussion,
        sources: [...others, ...picks.flatMap((p) => (p.preference ? [{ ...p, changed_at: at }] : []))],
      })
      tell('preferences')
    }
    return [200, prefs]
  }
  if (method === 'GET' && url.pathname === '/api/feed') {
    const order = url.searchParams.get('order')
    const muted = (s: Story) => prefs.sources.some((p) => p.preference === 'mute' && p.publisher.toLowerCase() === s.publisher.toLowerCase())
    const listed =
      order === 'saved'
        ? stories.filter((s) => s.feedback.bookmarked_at).sort((a, b) => b.feedback.bookmarked_at!.localeCompare(a.feedback.bookmarked_at!))
        : stories.filter((s) => order !== 'for_you' || !muted(s))
    if (order !== 'saved' && order !== 'for_you') {
      const value = order === 'added' ? 'ingested_at' : 'published'
      listed.sort((a, b) => (value === 'ingested_at' ? Date.parse(b[value]) - Date.parse(a[value]) : b[value].localeCompare(a[value]))
        || Number(b.story_id) - Number(a.story_id))
    }
    const area = url.searchParams.get('area')
    const words = (url.searchParams.get('q') ?? '').toLowerCase().split(/\s+/)
    const found = listed.filter((s) => {
      const text = [s.headline, s.publisher, s.summary, ...s.tags, s.proposal.feature, s.proposal.rationale, s.proposal.experiment].join(' ').toLowerCase()
      return (!area || (s.proposal.area ?? 'personal') === area) && words.every((w) => text.includes(w))
    })
    return [200, { stories: found, next: '', counts: counts() }]
  }
  const [, storyId, part] = /^\/api\/feed\/(\d+)(?:\/(feedback|comments))?$/.exec(url.pathname) ?? []
  const s = stories.find((x) => x.story_id === storyId)
  if (!s) return [404, { error: 'not found' }]
  const t = (threads[s.story_id] ??= { thread: [], discussion: { comments: 0, unanswered: [], closed: false, waiting: false, handoff: '' } })
  if (!part && method === 'GET') {
    const a = areaOf(s)
    return [200, { ...s, area: a ? { slug: a.slug, name: a.name, archived: a.archived } : null, ...t, linked_from: [] }]
  }
  if (part === 'feedback' && method === 'PATCH') {
    const was = JSON.stringify(s.feedback)
    const at = new Date().toISOString()
    if (typeof body.bookmarked === 'boolean') s.feedback = { ...s.feedback, bookmarked_at: body.bookmarked ? (s.feedback.bookmarked_at ?? at) : null }
    const vote = body.vote as -1 | 0 | 1 | undefined
    if (vote !== undefined && vote !== s.feedback.vote) s.feedback = { ...s.feedback, vote, voted_at: vote ? at : null }
    if (JSON.stringify(s.feedback) !== was) tell('feedback', s)
    return [200, { story_id: s.story_id, feedback: s.feedback, counts: counts() }]
  }
  const all = Object.values(threads).flatMap((x) => x.thread)
  if (part === 'comments' && method === 'GET') {
    const after = Number(url.searchParams.get('after') ?? 0)
    const comments = t.thread.filter((c) => Number(c.comment_id) > after).sort((a, b) => Number(a.comment_id) - Number(b.comment_id))
    return [200, { comments, next: '', discussion: t.discussion }]
  }
  if (part !== 'comments' || method !== 'POST') return [404, { error: 'not found' }]
  const was = all.find((c) => c.retry_key === body.retry_key)
  if (was) return [200, { status: 'replayed', comment: was, discussion: threads[was.story_id].discussion }]
  const text = String(body.text ?? '').trim()
  if (!text || [...text].length > 4000) return [400, { error: 'text is 1 to 4000 characters, with no control characters but newlines and tabs: invalid' }]
  const next = String(Math.max(0, ...all.map((c) => Number(c.comment_id))) + 1)
  const c: StoryComment = { comment_id: next, story_id: s.story_id, kind: 'owner', author: 'web', label: 'Owner', text, parent: String(body.parent ?? ''), answers: '', retry_key: String(body.retry_key), at: new Date().toISOString() }
  t.thread.push(c)
  s.comments++
  t.discussion = { ...t.discussion, comments: t.discussion.comments + 1, unanswered: [...t.discussion.unanswered, next], waiting: prefs.discussion, handoff: prefs.discussion ? 'pending' : '' }
  tell('comment', s, next)
  return [201, { status: 'created', comment: c, discussion: t.discussion }]
}
