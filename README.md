# Recall Synapsis

Recall Synapsis is a self-hosted place for one owner to keep what they know, by
area: a personal area and one per project. A person reaches it through a web app
on desktop and phone, and AI clients reach it over MCP, directly or through an
MCP gateway such as Portal. It is one Go binary with the web app embedded.

![Project Decisions in Copper Dark with a decision selected beside its rationale, source and connections.](docs/screenshot.png)

In Settings, choose Copper (shown above), Catppuccin, Stratus, Ex Libris or
Relay, and separately Light, Dark or System. Recall starts in Ex Libris and
follows the system appearance. The browser remembers both choices.
See the [palette guide](docs/appearance.md) for the shared colors and storage keys.

Each area has a brief: Markdown of up to 4,000 characters that says what the
area is, why it exists, what it should do and what shapes it. Every wording of
it is kept, any can be read and restored through the API, and a change made
from a wording that has since been replaced is refused. Activity shows the
brief folded to its first paragraph. Project brief opens it from Decisions.
History lets the owner read any earlier wording and restore it unless the
project is archived. Edit changes the brief. A signed-in session changes a brief,
and so does an AI client through the MCP tool `update_area`, which Claude Code,
connected directly, asks the owner about before every call; only a signed-in
session renames a project or archives one.

- The owner signs in with a name and a password. AI clients and scripts use API
  tokens made in Settings, each with read or write access.
- What it keeps comes from feature modules, each switched on in the
  configuration. This build has six. Notes keeps notes and ideas in the areas,
  with their tags, links, attached files and history, an inbox of captures that
  wait to be filed, an archive and a trash. In the web app, Capture saves a
  thought and the Inbox files it, archives it or trashes it. Notes lists
  filed notes and ideas. Search their text, filter by area, kind or tag,
  or switch to Focus on desktop to read or edit without the list. Each
  note can be moved to another area or kind, tagged, linked, given files,
  restored to an earlier revision, archived or trashed. The idea
  bank lists every filed idea by area; an area's page shows its notes and
  ideas; the Archive lists the notes and ideas that need no more attention,
  which no other list or count holds but search and links still find, marked
  archived, and restores each to the Inbox, Notes or the idea bank it left;
  and Trash lists what was trashed, restores it, and deletes it for good, one
  note or all at once. An AI client saves, lists, reads, changes, archives,
  restores from the archive and trashes notes through the MCP tools
  `create_note`, `list_notes`, `get_note`, `update_note`, `archive_note`,
  `unarchive_note` and `trash_note`, and what it saves without naming an area
  or calling it an idea waits in the inbox.
- Tasks keeps tasks in the areas, each with its notes, a planned period of days
  with an optional time on its first, a deadline, the list Soon or Someday, when
  it was done, its links and a log of its changes; and a trash. Its REST API, at
  `/api/tasks`, makes several at once, all or none, lists them by area, list,
  state and a span of dates, tells which day it is in the configured time zone,
  trashes and restores them, and deletes those in the trash for good, one or all
  at once. An AI client makes, lists, reads, changes and trashes tasks through
  the MCP tools `create_tasks`, `list_tasks`, `get_task`, `update_task` and
  `trash_task`, and a call that sets a date names the day the client takes for
  today, and is refused with the right one when it is wrong. In the web app
  Tasks is the landing page, its entry first in the navigation with the count of
  what waits to be sorted. Tasks opens on Agenda, where each open task appears
  once. The schedule groups tasks by plan or deadline alongside the next
  seven days of events when Calendar is on. Earlier holds past plans and
  deadlines, Unscheduled holds tasks without a date, and Other tasks opens
  both on a phone. Today holds what waits to be sorted, unfinished work,
  what is overdue and what today holds. Week shows the rest of the week and
  what lies beyond it. Soon and Someday show their lists. Finished tasks
  appear in Done, newest first, grouped by the day they were done. Each
  nonempty view but Done shows its count for the selected area. Views that do
  not fit beside the current view are under More. Capture also makes a task from
  its first line as the title and the rest as notes, in the area chosen, planned
  by a shortcut or left to be sorted. Make a task, on a note's or an idea's
  page, makes one with the fields of a task's form and a link back to the note,
  which stays and lists it; in the Inbox it makes one to sort at once, of the
  capture's text, in the area chosen and with what the owner said, and then
  moves the capture to the trash. A task is added where one stands, and opens
  beside the list, or as a page on a phone, where it is read first and edited in
  one form that saves nothing before Save: its title, notes, plan, with
  shortcuts for today, tomorrow, the weekend and next week, deadline, list and
  area. Its ring, on its row or its page, marks it done at once, its Trash moves
  it to the trash at once, a link is added or removed at once on its page, which
  shows what it links to and what links to it, and its log tells each change,
  with what the owner said. Trashed, at the head of Tasks, lists the trash, the
  most recently trashed first, where a task is read only, restored, and deleted
  for good, one or all at once. An area's page shows its open tasks first,
  grouped by date and list, under a line that adds one to it unless it is
  archived, beside its notes and ideas, and leads to what was done in it. Search
  lists the tasks' hits before the notes', and a task found there or linked from
  a note shows its ring and leads to its page.
- Calendar keeps events in the areas, each with its title, a description,
  where, and a start and an end: the days of an event that lasts all day, or
  times of day in the configured time zone, kept as written, for an event that
  may run past midnight. An event repeats every day, week, month or year,
  without end, until a date or a number of times, at the same time of day
  whatever the clocks do, and one day of it is changed or cancelled on its own,
  while a change of the whole reaches every day. Its REST API, at
  `/api/calendar`, lists the events of a span of up to 366 days, in every area
  or one, the soonest first, each with the timed events of any area it
  overlaps, with which day it is and its week, reads one or one day of one, and
  makes, changes and deletes one for good, or changes or cancels one day of it,
  which only a signed-in session does. An AI client reads the calendar
  through the MCP tools `list_events`, which lists the events of a span whose
  end is at most 92 days after its start, each day of one that repeats on its
  own, with what each overlaps, so the client tells when the owner is free,
  and `get_event`, which reads one in full or one day of one. When the owner
  asks, it makes an event through `create_event` and changes one, or one day
  of one, through `update_event`, both of which Claude Code, connected
  directly, asks the owner about before every call; no tool deletes an event
  or cancels a day of one. Search finds an event by a word of its title, its
  description or where, and the web app lists the events' hits after the
  tasks', each leading to its event, as a link to one does. A note or a task
  links to an event, which shows its title, and an event read whole lists
  what links to it. In the web app Calendar, after Tasks in the navigation
  and the first row of More on a phone, shows a month, a week or a day of the
  events, in every area or one, by the server's today, with the tasks' plans
  and deadlines beside them, open and done, which a switch hides for the
  browser. On desktop Month makes each week a row, Monday first, with its ISO
  number: an event of whole days is a bar across them, one with a time a line
  on the day it starts, and a day that holds more than fits says how many
  more and opens in Day. Week on desktop, and Day, lay out the hours of each
  day, with what has no time above them: an event with a time is a block of
  its length, side by side with what it overlaps and cut at midnight when it
  runs past it, a task with a time a line at its time, and the server's now a
  line across today. On a phone Month is a small grid that marks each day
  that holds something, and lists the day tapped, or today as it opens, and
  Week lists each day of the week that holds something. A task leads to its
  page in Tasks, and an event opens, read, over the calendar on desktop and
  as a page on a phone: when it is, where, how it repeats, how a day changed
  on its own differs from the others, what it overlaps, its description and
  what links to it. New event makes one, from the next whole hour of today,
  and the event read changes or deletes it, or, of an event that repeats, the
  day it was read on alone or every day of it; there is no trash for events.
  An area's page shows its events of today and the 13 days after it, after
  its tasks, each leading to the event, and leads to the calendar on the
  area.
- Knowledge keeps the decisions that shape each project: what was decided, in
  one line, why, its source, the day it was decided and the decision it
  replaces, with every wording of it. A decision stands until another
  replaces it, and replaces one at most and is replaced by one at most. Its
  REST API, at `/api/knowledge`, lists a project's decisions, the newest day
  first, reads one with its revisions, and saves a change as one package of
  decisions added and mended, all or none, which only a signed-in session
  sends; a mend made from an earlier wording is refused.
  Only a signed-in session deletes a decision, with its wordings: the one it
  replaced then stands again. A note or a task links to a decision, which
  shows its line and whether it stands, and a decision read whole lists what
  links to it. In the web app, Activity gathers each module's work on a
  project. Decisions lists its decisions newest first, with filters for
  standing, replaced or all. Search within the project and select a row to
  read its rationale, inspect the original source, follow replacements or
  read earlier revisions. On a phone, the reader opens over the list.
  Add a decision opens a form dated today unless the project is archived.
  Full decision, or a link from a note or task, opens its own page where
  Edit mends it in place, Replace opens the form of a new decision that
  replaces it, Delete deletes it for good after a question, and History shows
  each earlier wording. Search finds a decision, standing or replaced, by a
  word of its line, its why or its source, and lists the decisions' hits after
  the notes', each leading to its decision's page. An AI client reads a
  project's brief and the lines of its decisions through the MCP tool
  `get_knowledge`, and a decision's why when it needs it, and records
  decisions, on the owner's word, in one package through `update_knowledge`,
  which Claude Code, connected directly, asks the owner about before every
  call.
- Push sends a module's notifications as Web Push to every browser of the
  owner's in which they are turned on, encrypted for each browser, and a
  browser is turned on or off in Settings, under Notifications, with the
  session cookie alone. Tasks sends four kinds, of the open tasks: a reminder
  at a task's start time, and what the day holds at a morning hour, both on at
  first; and, once switched on, the tasks due tomorrow and those planned for
  today with no start time today, each at its own hour. Calendar sends two,
  both on at first: a reminder before an event with a time starts, 15 minutes
  before unless set to another wait of up to an hour, and the day's events at
  a morning hour. Each kind is switched, and its hour or wait set, in Settings
  under Notifications too, with the session cookie alone: a switch applies the
  moment it is flipped, and an hour or a wait waits for Save.
- Feed keeps the owner's private stories: what a publication reported, with
  its sources, tags and a link or an image, and apart from those facts what it
  proposes for one of their projects or a new one, an update naming the story
  it updates; the owner's bookmark and vote on each and whether its discussion
  is closed; their preferences among publishers and their opt-in to
  discussions; and each story's discussion between the owner and their
  assistant. The owner's session and the one API token the configuration
  names as the feed's writer publish a story, at `POST /api/feed` or with the
  MCP tool `create_feed_post`, once per publication key and address: sent
  again, it gives the story it made. Every
  token of the owner reads the feed at `GET /api/feed` and with
  `list_feed_posts`, in Latest, the newest published first, in Saved, the
  latest saved first, or in For you, and one story in full, with its
  discussion, at `GET /api/feed/{id}` and with `get_feed_post`. Only the
  owner's session saves a story and votes it up or down, each set to the
  value it sends, and sets their preferences; an agent reads the feedback
  and what For you weighs with `list_feed_feedback`. Only the owner's
  session comments on a story, at `POST /api/feed/{id}/comments`, and only
  the writer replies, with `reply_feed_comment`, naming the last of the
  owner's turns it answers, which answers each earlier turn still
  unanswered too; a turn is answered once, and a retry gives what it made.
  The discussion is read in pages at `GET /api/feed/{id}/comments`, with
  the turns still unanswered. With `portal_url` set, while the owner opts in
  to discussions, it tells a Portal gateway of each new turn of the owner's,
  over the routes the writer's token binds at `/api/feed/event-routes`,
  signed as Standard Webhooks sign and tried again until Portal takes it,
  and the discussion tells whether that handoff is pending, accepted or
  failed, which the owner's open pages hear of as it changes: at once after
  an attempt, and within 15 seconds when a route ends otherwise. A reply
  shows as awaited only while the handoff is pending or accepted. Started
  switched off, the feed ends Portal's routes, and sends nothing bound
  before once it is on again.
  The Feed page shows the stories beside the selected proposal and
  discussion on desktop, and opens the discussion separately on a phone.
  Its thumbs set or clear a vote. With Notes on, Capture starts from a
  story or a reply, with its sources and a link to the discussion.
  Settings, Feed controls whether new comments request replies.
  For you scores a story minus its age in days, plus a day when it is for
  one of the owner's projects, plus the mean weight of its tags and the
  weight of its publisher: the owner's net votes on the stories of each, a
  quarter of a day a vote and at most a day either way, or two days for a
  publisher they prefer. A bookmark is no vote, and a muted publisher's
  stories are left out of For you alone. Each story of a publisher loses half
  a day for each of that publisher's ranked above it, at most three, and
  every fifth place goes to the best story of tags and a publisher the owner
  has not voted on. Its pages go on in the ranking its first page made, and
  reading it again ranks anew.
- Its search, in the web app, at `GET /api/search` and as the MCP tool
  `search`, asks every module switched on. Notes finds the notes, archived or
  not, that hold every word given, in their title, body or tags, Tasks the
  tasks, done or open, that hold them in their title or notes, Calendar the
  events that hold them in their title, description or where, Knowledge the
  decisions, standing or replaced, that hold them in their line, why or
  source, and Feed the stories that hold them in their facts, tags or
  proposal; part of a word is enough. The MCP tool `list_areas` lists the
  areas, each with the first paragraph of its brief, and gives one area it is
  given, an archived project too, with its brief whole, and `update_area`
  replaces an area's brief. As a client connects, the server tells it to read
  what is kept of a project when a discussion of the project begins.
- It backs itself up every night, into a directory you name.

## What it needs

- Go, in the version `go.mod` names, and Node, in the version `.nvmrc` names,
  to build it; or Docker, to build the image.
- An https address in front of it, which passes requests on. Recall Synapsis
  serves plain HTTP and does no TLS.

## From a clone to a sign-in

1. Build and install ([Building](docs/running.md#building)):

   ```sh
   make web-install
   make install
   ```

   `make install` puts `recallsynapsis` in `GOBIN`, else in the `bin` directory
   of `go env GOPATH`. Put that directory on your `PATH`.

2. Make the data directory, `~/.local/share/recallsynapsis` unless
   `RECALLSYNAPSIS_DATA_DIR` or `XDG_DATA_HOME` is set
   ([The data directory](docs/configuration.md#the-data-directory)), and write
   `recallsynapsis.toml` in it, with `public_url` set to the https address in
   front and `owner` to the name you sign in with
   ([recallsynapsis.toml](docs/configuration.md#recallsynapsistoml)):

   ```sh
   mkdir -p -m 700 ~/.local/share/recallsynapsis
   cat > ~/.local/share/recallsynapsis/recallsynapsis.toml <<'EOF'
   public_url = "https://recall.example.org"
   owner      = "ada"
   EOF
   ```

3. Set the password, at least 12 characters
   ([The password](docs/running.md#the-password)): type it, press Enter, then
   Ctrl-D.

   ```sh
   sh -c 'umask 077 && cat > password.txt'
   recallsynapsis password < password.txt
   rm password.txt
   ```

4. Start it. It listens on `127.0.0.1:7119`:

   ```sh
   recallsynapsis serve
   ```

5. Put it behind the proxy that gives it its https address
   ([What stands in front](docs/running.md#what-stands-in-front)), and sign in
   there.
6. Make a token in Settings for each client
   ([API tokens](docs/running.md#api-tokens)).
7. Set `backup.dir` for the nightly backups and start `serve` again
   ([Backups](docs/running.md#backups)).

To run it from the image instead, see
[From the image](docs/running.md#from-the-image).

## Documents

- [docs/configuration.md](docs/configuration.md): the data directory and every
  key of `recallsynapsis.toml`.
- [docs/running.md](docs/running.md): building, the verbs, the password, the
  API tokens, the image, what stands in front, notifications, setting up the
  feed and its events to Portal, backups and restoring, and upgrading.

## Contributing

`make check` runs the Go gates and `make web-check` those of the web app;
`make help` lists the targets. Read [AGENTS.md](AGENTS.md) first.

## Licence

MIT, in [LICENSE](LICENSE).
