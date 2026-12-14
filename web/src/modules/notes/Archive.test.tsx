import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { full, note, refs, searchNotes } from '../../dev/fixtures.ts'
import { open } from '../../test-app.tsx'
import { json, narrow, type Call } from '../../test-server.ts'
import type { Note } from './api.ts'
import { capture, notesServer } from './test-notes.ts'

afterEach(() => vi.unstubAllGlobals())

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()
// A filed note of the personal area, changed an hour before minutes ago, and one archived minutes ago.
const filed = (id: number, minutes: number, n: Partial<Note> = {}) => note(id, minutes + 60, { title: `note ${id}`, body: `body ${id}`, ...n })
const archived = (id: number, minutes: number, n: Partial<Note> = {}) => filed(id, minutes, { archived_at: ago(minutes), ...n })

// A server that keeps the notes, puts them in and out of the archive and the trash, and searches them, as the server does.
function server(notes: Note[]) {
  return notesServer(notes, (c) => {
    if (c.path.startsWith('/api/search?')) return json({ groups: [{ module: 'notes', hits: searchNotes(notes, new URLSearchParams(c.path.split('?')[1]).get('q')!, null) }] })
    if (c.method !== 'POST') return
    const [, id, to] = /^\/api\/notes\/(\d+)\/(\w+)$/.exec(c.path)!
    const n = notes.find((x) => x.id === Number(id))!
    const now = new Date().toISOString()
    const put: Record<string, Partial<Note>> = { archive: { archived_at: now }, unarchive: { archived_at: null }, trash: { trashed_at: now }, restore: { trashed_at: null } }
    return json(full(notes, Object.assign(n, put[to])))
  })
}

const main = () => screen.getByRole('main')
const rows = () => [...main().querySelectorAll<HTMLAnchorElement>('a.row')]
const hrefs = () => rows().map((r) => r.getAttribute('href'))
// Edit, Archive or Restore, and Trash, in the head of a note on desktop and at its foot on a phone.
const tools = () => [...main().querySelectorAll<HTMLElement>('.note-read > .page-head .btn, .note-foot .btn')]
const archive = () => tools().at(-2)!
const writes = (calls: Call[]) => calls.filter((c) => c.method !== 'GET').map((c) => [c.method, c.path])
// The page's own notice, of a note restored from the archive.
const restored = () => main().querySelector<HTMLElement>('.notebooks > .notice')
const linkRows = () => [...main().querySelectorAll<HTMLElement>('.lrow')]

test.each([
  [false, 'note', '/notes', '/notes/1'],
  [true, 'idea', '/ideas', '/ideas'],
] as const)('Archive on the page of a note or an idea (phone: %s, %s) puts it away, and it leaves its list', async (phone, kind, base, after) => {
  narrow(phone)
  const calls = server([filed(1, 30, { kind }), filed(2, 5, { kind })])
  const { where } = await open(`${base}/2`)
  await waitFor(() => expect(tools()).toHaveLength(3))
  await userEvent.click(archive())
  expect(writes(calls)).toEqual([['POST', '/api/notes/2/archive']])
  await waitFor(() => expect(where()).toBe(after))
  await waitFor(() => expect(hrefs()).toEqual([`${base}/1`]))
})

test('the archive lists the archived alone, the most recently archived first, and on desktop opens the newest beside it, marked archived', async () => {
  narrow(false)
  const calls = server([archived(1, 30), archived(2, 5, { kind: 'idea' }), filed(3, 1), archived(4, 1, { trashed_at: ago(0) })])
  const { where } = await open('/archive')
  expect(calls.filter((c) => c.path.startsWith('/api/notes?archived')).map((c) => c.path)).toEqual(['/api/notes?archived=true'])
  expect(hrefs()).toEqual(['/archive/2', '/archive/1'])
  await waitFor(() => expect(where()).toBe('/archive/2'))
  const read = main().querySelector<HTMLElement>('.note-read')!
  expect(await within(read).findByRole('heading', { level: 1 })).toHaveTextContent('note 2')
  expect(read.querySelector('.notice')).not.toBeNull()
  // An archived note is changed as any other, so Edit stays beside Restore and Trash.
  expect(tools()).toHaveLength(3)
  expect(writes(calls)).toEqual([])
})

test('the archive’s dropdowns ask for what they choose among the archived, with the tags of the archive alone', async () => {
  narrow(false)
  const calls = server([archived(1, 30, { kind: 'idea', tags: ['old'] }), archived(2, 5), filed(3, 1, { tags: ['new'] })])
  const { where } = await open('/archive')
  const selects = () => [...main().querySelectorAll('select')]
  await waitFor(() => expect([...selects()[2].options].map((o) => o.value)).toEqual(['', 'old']))
  await userEvent.selectOptions(selects()[1], 'idea')
  await waitFor(() => expect(hrefs()).toEqual(['/archive/1?kind=idea']))
  expect(calls.map((c) => c.path)).toContain('/api/notes?archived=true&kind=idea')
  expect(where()).toBe('/archive/2?kind=idea')
})

test.each([
  ['a note', {}, '/notes/1'],
  ['an idea', { kind: 'idea' }, '/ideas/1'],
  // A newer capture waits in the inbox too, which the Inbox would open in place of the one restored.
  ['a capture', { inbox: true }, '/notes/1'],
] as const)('Restore of %s picked from the archive on desktop leaves the archive as filtered with none open, and the notice opens that one', async (_, n, to) => {
  narrow(false)
  const calls = server([archived(1, 30, n), archived(2, 5), capture(3, 1)])
  const { where } = await open('/archive?area=personal')
  const heading = () => main().querySelector('.note-read h1')
  await waitFor(() => expect(heading()).toHaveTextContent('note 2'))
  await userEvent.click(rows()[1])
  await waitFor(() => expect(heading()).toHaveTextContent('note 1'))
  expect(where()).toBe('/archive/1?area=personal')
  await userEvent.click(archive())
  expect(writes(calls)).toEqual([['POST', '/api/notes/1/unarchive']])
  await waitFor(() => expect(where()).toBe('/archive?area=personal'))
  await waitFor(() => expect(hrefs()).toEqual(['/archive/2?area=personal']))
  expect(main().querySelector('.note-read')).toBeNull()

  await userEvent.click(within(restored()!).getByRole('link'))
  await waitFor(() => expect(where()).toBe(to))
  await waitFor(() => expect(heading()).toHaveTextContent('note 1'))
})

test('on a phone an archived note opens as a page with Restore at its foot, which goes back to the archive', async () => {
  narrow(true)
  const calls = server([archived(1, 30), archived(2, 5)])
  const { where } = await open('/archive')
  expect(main().querySelector('.masthead a')).toHaveAttribute('href', '/more')
  await userEvent.click(rows()[1])
  await waitFor(() => expect(where()).toBe('/archive/1'))
  expect(rows()).toEqual([])
  await waitFor(() => expect(main().querySelectorAll('.note-foot .btn')).toHaveLength(3))
  await userEvent.click(archive())
  expect(writes(calls)).toEqual([['POST', '/api/notes/1/unarchive']])
  await waitFor(() => expect(where()).toBe('/archive'))
  await waitFor(() => expect(hrefs()).toEqual(['/archive/2']))
  expect(within(restored()!).getByRole('link')).toHaveAttribute('href', '/notes/1')
})

test('a link to an archived note leads to it in the archive and is marked, and the archived note keeps its links both ways', async () => {
  narrow(false)
  const notes = [filed(1, 30, { links: refs('notes:2') }), archived(2, 5, { links: refs('notes:1') })]
  server(notes)
  const view = await open('/notes/1')
  await waitFor(() => expect(linkRows()).toHaveLength(2))
  for (const r of linkRows()) {
    expect(within(r).getByRole('link')).toHaveAttribute('href', '/archive/2')
    expect(r.querySelector('.tag')).not.toBeNull()
  }
  view.unmount()

  server(notes)
  await open('/archive/2')
  await waitFor(() => expect(linkRows()).toHaveLength(2))
  for (const r of linkRows()) {
    expect(within(r).getByRole('link')).toHaveAttribute('href', '/notes/1')
    expect(r.querySelector('.tag')).toBeNull()
  }
})

test('search finds an archived note by its text and by its tags, says it is archived, and leads to it in the archive', async () => {
  narrow(false)
  const notes = [filed(1, 30, { body: 'larch beds' }), archived(2, 5, { body: 'larch fence', tags: ['wood'] })]
  server(notes)
  const view = await open('/search?q=larch')
  await waitFor(() => expect(hrefs()).toEqual(['/notes/1', '/archive/2']))
  const details = rows().map((r) => r.querySelector('.t2')!.children.length)
  expect(details[1]).toBe(details[0] + 1)
  view.unmount()

  server(notes)
  await open('/search?q=wood')
  await waitFor(() => expect(hrefs()).toEqual(['/archive/2']))
})

test('a project’s notes and ideas, and their counts, leave the archived out', async () => {
  narrow(false)
  server([
    filed(1, 30, { area: 'garden' }),
    archived(2, 20, { area: 'garden' }),
    archived(3, 10, { area: 'garden', kind: 'idea' }),
    filed(4, 5, { area: 'garden', kind: 'idea' }),
    filed(5, 1, { area: 'garden' }),
  ])
  await open('/areas/2')
  await waitFor(() => expect(hrefs()).toEqual(['/notes/5?area=garden&kind=note', '/notes/1?area=garden&kind=note', '/ideas/4?area=garden']))
  expect([...main().querySelectorAll('.area-notes .count')].map((c) => c.textContent)).toEqual(['2', '1'])
})

test('an archived note restored from the trash is back in the archive, where the trash leads to it', async () => {
  narrow(false)
  const calls = server([archived(1, 30, { trashed_at: ago(5) })])
  const { where } = await open('/trash/1')
  await waitFor(() => expect(tools()).toHaveLength(2))
  await userEvent.click(tools()[0])
  expect(writes(calls)).toEqual([['POST', '/api/notes/1/restore']])
  await waitFor(() => expect(where()).toBe('/trash'))
  await userEvent.click(within(main().querySelector<HTMLElement>('.notice')!).getByRole('link'))
  await waitFor(() => expect(where()).toBe('/archive/1'))
  await waitFor(() => expect(hrefs()).toEqual(['/archive/1']))
})
