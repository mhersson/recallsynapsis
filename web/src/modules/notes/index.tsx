import { AddIcon, TrashIcon } from '../../components/icons.tsx'
import type { Entry, Module } from '../registry.ts'
import { mark } from './api.ts'
import AreaNotes from './AreaNotes.tsx'
import Capture from './Capture.tsx'
import Inbox from './Inbox.tsx'
import { ArchiveIcon, IdeasIcon, InboxIcon, NotesIcon, Waiting } from './nav.tsx'
import Notes from './Notes.tsx'
import Trash from './Trash.tsx'

const inbox: Entry = { to: '/inbox', label: 'Inbox', icon: <InboxIcon />, count: Waiting }
const notesEntry: Entry = { to: '/notes', label: 'Notes', icon: <NotesIcon /> }
const ideas: Entry = { to: '/ideas', label: 'Ideas', icon: <IdeasIcon /> }
const archive: Entry = { to: '/archive', label: 'Archive', icon: <ArchiveIcon /> }
const trash: Entry = { to: '/trash', label: 'Trash', icon: <TrashIcon /> }

export const notes: Module = {
  name: 'notes',
  home: '/inbox',
  action: { to: '/capture', label: 'Capture', icon: <AddIcon />, form: Capture },
  nav: [inbox, notesEntry, ideas, archive, trash],
  tabs: [inbox, notesEntry],
  more: [
    { ...ideas, label: 'Idea bank', note: 'Every idea, across the areas' },
    { ...archive, note: 'Notes and ideas put away, until they are restored' },
    { ...trash, note: 'Trashed notes, until the trash is emptied' },
  ],
  routes: [
    { path: '/inbox', element: <Inbox /> },
    // Keyed, so going between them starts the page afresh rather than showing one list under another's head.
    { path: '/notes/:id?', element: <Notes key="notes" /> },
    { path: '/ideas/:id?', element: <Notes key="ideas" bank /> },
    { path: '/archive/:id?', element: <Notes key="archive" archive /> },
    { path: '/trash/:id?', element: <Trash /> },
  ],
  section: AreaNotes,
  // A reference is notes:ID; a capture not yet filed is in the state inbox, and an archived note opens in the archive.
  item: (ref, kind, state) => ({
    to: `/${state === 'archived' ? 'archive' : 'notes'}/${ref.slice('notes:'.length)}`,
    mark: mark(kind, state === 'inbox'),
    state: state === 'inbox' ? 'in the inbox' : state === 'archived' ? 'archived' : undefined,
    tag: state === 'archived' ? 'archived' : undefined,
  }),
}
