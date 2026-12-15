// One change on the event stream: which item of which module changed, and in which area. A change of a feed story, kind story,
// or of the owner's feedback on one, kind feedback, gives its id as story_id too, a decimal string, and the area 0 for a new
// project; a change of the feed's preferences is kind preferences, with id and area 0.
export type Change = { module: string; kind: string; id: number; area: number; story_id?: string }

// GET /api/session: who is signed in and what the server has switched on. last_backup is null until there is one.
export type Session = { user: { name: string }; modules: string[]; version: string; timezone: string; last_backup: string | null }

// An area as GET /api/areas lists it: the personal area or a project, with its brief. brief_revision is 0, brief_changed_at
// null and brief_changed_by '' while no brief was written.
export type Area = {
  id: number
  kind: 'personal' | 'project'
  name: string
  slug: string
  brief: string
  brief_revision: number
  brief_changed_at: string | null
  brief_changed_by: string
  archived: boolean
}

// A hit of GET /api/search: a module's item, the slug of the area it lives in, as the MCP tool search gives it to clients
// that know areas by slug, and its state, such as an unsorted capture's.
export type Hit = { ref: string; kind: string; title: string; snippet: string; area: string; state: string; changed_at: string }

// What a link names, as the core resolves it: an item of a module switched on, unavailable once it is gone.
export type Linked = { ref: string; kind: string; state: string; title: string; available: boolean }

// The hits of one module, ranked.
export type Group = { module: string; hits: Hit[] }

// An API token as GET /api/tokens lists it. last_used_at is null until it is used.
export type Token = { id: number; name: string; access: 'read' | 'write'; created_at: string; last_used_at: string | null }

// A story of the feed as GET /api/feed lists it: what a publication reported, and apart from it what it proposes for one of
// the owner's projects, or for a new one when proposal.area is left out. story_id is its id as a decimal string. A link's media
// says video when it is a YouTube video, which a page opens there and never plays; an image is a path of this server.
export type Story = {
  story_id: string
  ref: string
  key: string
  headline: string
  summary: string
  publisher: string
  url: string
  published: string
  sources: { publisher: string; url: string }[]
  tags: string[]
  media?: { kind: 'link' | 'image'; url: string; alt: string; video: boolean }
  proposal: { area?: string; feature: string; rationale: string; experiment?: string }
  predecessor: { story_id: string; headline: string } | null
  successor: { story_id: string; headline: string } | null
  created_by: string
  ingested_at: string
  feedback: Feedback
}

// The owner's feedback on a story: when it was saved, their vote, and when its discussion was closed, each moment null while
// it does not hold.
export type Feedback = { bookmarked_at: string | null; vote: -1 | 0 | 1; voted_at: string | null; closed_at: string | null }

// How many of the owner's stories are saved, voted up and voted down.
export type FeedCounts = { saved: number; up: number; down: number }

// GET /api/feed?order=: a page of For you, Latest, the default, or Saved, with next to give as before, with the same order, to
// read on, '' at the last. A page of for_you goes on in the ranking its first page made; a first page ranks again.
export type FeedOrder = 'for_you' | 'latest' | 'saved'
export type FeedPage = { stories: Story[]; next: string; counts: FeedCounts }

// PATCH /api/feed/{id}/feedback, with the session alone, sets bookmarked, vote or both to the values it gives, and answers this.
export type Reacted = { story_id: string; feedback: Feedback; counts: FeedCounts }

// GET /api/feed/preferences, with the session alone: whether the owner opts in to discussions with an agent, and their
// preference of each publisher. PATCH takes a change of discussion, sources or both, '' for no preference, and answers them.
export type FeedPreferences = {
  discussion: boolean
  sources: { publisher: string; preference: 'prefer' | 'mute'; changed_at: string }[]
}
export type FeedPreferencesChange = {
  discussion?: boolean
  sources?: { publisher: string; preference: 'prefer' | 'mute' | '' }[]
}

// One turn of a story's discussion: the owner's, or an agent's reply that answers one of the owner's. parent and answers are 0
// for none.
export type StoryComment = {
  id: number
  story_id: string
  kind: 'owner' | 'agent'
  author: string
  label: string
  body: string
  parent: number
  answers: number
  request_key: string
  at: string
}

// GET /api/feed/{id}: a story in full, with the project it proposes for, null for a new one, its discussion, each reply after
// the comment it is under, and what links to it.
export type FullStory = Story & {
  area: { slug: string; name: string; archived: boolean } | null
  thread: StoryComment[]
  linked_from: Linked[]
}
