# AGENTS.md

## The bar

The owner's words, which bind every change:

- "I demand super tight, simple and efficient code. We do not do
  over-engineering, we do not write tons of code to remedy far fetched edge
  cases that will never happen under normal usage, however we do not take
  lightly on security. The goal is always the best product possible.""

## Conventions

- Conventional commits with a scope: `type(scope): summary`, with bullet lists
  in bodies.
- No attribution lines, and no session links, task or milestone numbers, or plan
  references in commits, branch names, code comments or documentation.
- No em-dashes anywhere.
- Tests exercise behaviour and never assert on prose.
- One branch per pull request, one commit per logical change. The
  orchestrating session may push feature branches and open pull requests.
  Never push to `main`, and never merge without the owner's word.

## Documentation

- Documentation must always be true: every statement matches the code at HEAD,
  and a change that makes a doc line false updates it in the same commit.
- Document the current state - what exists now and why, not how it got here.
- Comments explain only non-obvious decisions, constraints, safety invariants,
  or workarounds. Do not narrate what code does or record change history; git
  holds history. Keep comments to one or two tight lines unless a longer
  explanation is genuinely necessary. Rewrite or delete if you find comments
  that don't follow this rule.

## Commands

- `make check` runs build-go, fmt-check, vet, lint, test-race, tidy-check, scan
  and size. Run it before a commit. It needs Go, a C compiler for the race
  detector, and golangci-lint, and no Node.
- `make build` builds the web app, then `bin/recallsynapsis` with it embedded;
  `make build-go` builds `bin/recallsynapsis` alone, with the app as built
  last, or the placeholder page when none is; `make install` builds the web
  app, then installs `recallsynapsis` into `GOBIN`, else
  `$(go env GOPATH)/bin`. `VERSION=x.y.z` on any of them stamps the version
  `recallsynapsis version` prints; without it a build prints the commit.
- `make web-install` installs the web app's npm packages once (`npm ci` in
  `web/`, with the Node of `.nvmrc`); `make web-build` builds the app into
  `web/dist/app`; `make web-check` lints, tests and builds it. Run
  `make web-check` when `web/` changes.
- `make test`, `make test-race`: the tests, the second with the race detector,
  at `GOMAXPROCS=4` unless `GOMAXPROCS` is given on the command line or in the
  environment, since every sign-in in a test is a memory-hard argon2 verify
  and Go otherwise runs as many packages, and tests in each, at once as there
  are cores. A bare `go test ./...` is not capped, and on a machine with many
  cores it can exhaust the memory.
- `make vet`, `make lint`, `make fmt`, `make fmt-check`, `make tidy-check`: the
  static checks and the formatter (`golangci-lint fmt`: gofumpt and goimports).
- `make scan`: fail on an em-dash in any tracked or untracked, unignored text
  file. `make scan-commits`: in the commits from `SCAN_BASE` to `SCAN_HEAD`, by
  default `origin/main` and `HEAD`, fail on task, step or milestone numbers in
  messages, added comments and added Markdown lines, on session links in
  messages and added lines, on attribution lines in messages, on em-dashes in
  messages and added lines, and on blobs over 500 KB.
- `make size`: count the non-test Go lines. `make help` lists the targets.
- CI (`.github/workflows/ci.yaml`) runs the gates of `make check`,
  `govulncheck`, `make web-check` and `npm audit`, and on a pull request
  `make scan-commits` against its base. On a push to `main` or a manual run,
  once those pass, it builds the image on the self-hosted runner labelled
  `recallsynapsis-image` and pushes it to the registry the `REGISTRY`
  variable names, tagged with the short commit and `latest`, or for a manual
  run with its branch and the short commit. A self-hosted runner is safe on
  this public repository only while a pull request from anyone outside it
  waits for approval before its workflows run, so the Actions setting that
  requires approval for all external contributors must stay, and no
  `pull_request_target` workflow, which that setting never holds back, may
  run on it. Dependabot bumps the Go modules, the web app's npm packages,
  the pinned actions and the image's base images every week.

## Looking at the web app

After a change to `web/`, look at the screen before you finish.

- Run `make web-install` once, then start Vite in `web/` on a loopback port in
  the background and record its pid:
  `./node_modules/.bin/vite --host 127.0.0.1 --port 5197 --strictPort > /tmp/vite.log 2>&1 & echo $!`.
  Started through `npx`, the pid would be npm's, and stopping it would leave
  Vite running.
- Take the shot from `web/` with headless Firefox, which opens no window:
  `node shoot.mjs 1280 900 "http://127.0.0.1:5197/harness.html?palette=copper&theme=dark" /tmp/shot.png`.
  Use `390 844` for a phone.
- `web/harness.html` shows the app on the fixed data of
  `web/src/dev/fixtures.ts`, whose tasks are on a fixed day, Monday 23
  November 2026, and whose areas each have a brief, `recallsynapsis` one of
  four paragraphs at its third revision. Beside them it holds two stories of
  the feed, one that proposes an experiment for `recallsynapsis`, saved and
  voted up, with a discussion of the owner's question, the assistant's reply
  and the owner's follow-up, which Portal took and which waits, and one a new
  project, whose one question the assistant answered, and the owner's
  preferences, opted in and preferring LWN. Its `palette` is `copper`, `catppuccin`,
  `stratus`, `exlibris` or `relay`, its `theme` is `dark` or `light`, and its `path` picks the
  route, for example `path=/settings`. `click=TEXT` clicks the first button,
  link, summary or label whose text, or label, starts with TEXT, in the
  dialog open last when one is, `type=TEXT` types TEXT into the field that
  has the focus, `pick=LABEL:OPTION` picks the first option whose text
  starts with OPTION in the select of the first label whose text starts with
  LABEL, there too, and `choose=N` chooses an image of N bytes in the file
  picker of the note being read; given more than once, they run in the order
  given, and `end=1` then scrolls the page, what is open beside a list and
  the calendar's hours to their end, and `top=1` the calendar's hours to
  00:00.
  `login=wrong` refuses a sign-in and `login=wait` makes it wait; `lapsed=1`
  ends the access to the page; `offline=1` takes the network away a moment
  after the page loads, so the stream drops and every later request fails as
  fetch fails offline; `empty=1` starts with the personal area
  alone, no token, no note, no task, no event and no story; `brief=none` starts every
  area with no brief; `many=1` adds older notes and done tasks, so a list
  holds more than it shows; `today=none` leaves out the tasks Today would show;
  `save=moved` refuses the first save of each note's text, of each brief
  and of each decision, as if a client had saved it meanwhile;
  `upload=wait` holds every upload, so it stays under way;
  `modules=tasks,notes` switches the named modules on, so Tasks and Search
  find the fixed tasks, and the Inbox, Notes and Search the fixed notes;
  with `knowledge` among them, `recallsynapsis` has eleven fixed decisions,
  nine that stand, one of them mended in the web app since and at its
  second revision, and two replaced, which Search finds and a note and a
  done task link to, and no other area has any, and a decision's texts are
  refused as the server refuses them; with `calendar` among them, Calendar
  shows fixed events around that day, listed as the server lists them, by
  span and by area, and with no span, found by Search, and each read in
  full, or one day of a series, as the server reads them, each last changed
  on Sunday 22 November at 20:40 in Oslo: two that overlap on Tuesday 24
  November; an all-day one in `hytta` from Friday 4 to Monday 7 December,
  across a week's end, with a description, which a note and a done task
  link to; one every Thursday at 18:00, with where it is, whose 26 November
  is moved to the Wednesday before and whose 10 December is cancelled; one
  all day every 12 December; one from 19:00 on 31 December to 01:00 on 1
  January; seven on 1 December, more than Month fits, one of them with where
  it is and one changed via `portal`; and one in `hytta` every Saturday from
  10:00 to 14:00 until 27 March 2027, with where it is; and an event is
  made, changed, cancelled on one day and deleted as the server does it,
  which refuses an end before its start, an end at the start of an event
  with a time and a text over its cap with its line; with `tasks` on too,
  the tasks' plans and deadlines are beside them, among them one done on its
  planned day; `backup=old` makes the last backup three days old and
  `backup=none` leaves none; with `push` among `modules=`, `push=off`, `on`,
  `failed`, `home`, `refused` or `none` makes this browser one whose
  notifications are off, on, or on with the last one failed, an iPhone's
  Safari tab, one that refuses notifications, or one with no Web Push, with
  two other browsers on but for `off`; with `tasks` or `calendar` and `push`
  among `modules=`, Settings shows that module's kinds of notification at
  their first values, and `notify=refused` refuses every change of them;
  with `feed` among `modules=`, the harness answers the feed's routes from
  its stories at `path=/feed`. It shows Latest, Saved, For you in Latest's order without a muted publisher's
  stories, a story in full, the feedback, the preferences and a
  discussion, where a turn the owner adds waits with its handoff pending;
  `feed=wait` holds every request of the feed and `feed=failed` refuses
  each as a failing server does, and `handoff=pending` or `failed` makes
  that the handoff of the follow-up on `recallsynapsis`'s story.
  `capture=STORY`, or `STORY:COMMENT`, with `notes` among `modules=`, opens
  the shell's Capture from that story, or that reply of its discussion, as
  Feed does, in its dialog over the page `path` names on desktop, and
  as its page on a phone. What the page changes holds until it reloads, and a
  change of an area, a note, a task, a decision, an event, a browser, a kind
  of notification, a story's feedback or discussion or the feed's
  preferences reaches the event stream, as the server's does.
- Read the PNG and say what you see. Fix what looks wrong and shoot again.
- The README shows Feed in Ex Libris at 1280 by 900. When that view
  changes, capture both `docs/screenshot.png` (dark) and
  `docs/screenshot-light.png` (light) from the harness with
  `palette=exlibris&modules=tasks,calendar,feed,notes,knowledge` and the
  corresponding `theme`. In Settings, Feed, save Scout with the robot
  avatar, then open Feed and select the SQLite story without reloading.
  The sample discussion takes place on 22 November 2026 at 21:40 to
  21:45 in Oslo. Set the browser clock to 21:46 that day for the capture.
- Stop Vite by the pid you recorded, never by port or name.

## Layout

Every package states its one responsibility in its package comment, and
`go doc` on its directory, such as `go doc ./internal/store`, prints it.

- `cmd/recallsynapsis`: the binary. `main.go` holds the verb registry and
  `run(args, stdin, stdout, stderr)`, which the tests call in process; each
  verb registers itself from an `init` in its own file. `datadir.go` holds
  `modules`, the list of the binary's feature modules, which is notes, tasks,
  calendar, knowledge, push and feed, with the fake after it in the tests, and
  every verb that opens the database builds them all, so every module's
  migrations run whether it is on or not, and a module switched off ends
  what it ends as it starts, and gives them the configuration's
  `public_url`.
  `serve` gives the modules the hub of the event streams, whose streams end
  as a signal begins the shutdown, runs the jobs of the modules switched on,
  each on its tick and as its wake is sent on, and the nightly backup, and
  stops them before the store closes.
- `internal/api`: the REST API under `/api/`, served from one route table,
  with the routes of the modules switched on beside the core's. Every refusal
  of a route and every path no route matches is answered as
  `{"error": "one line"}`, save what `http.ServeContent` refuses itself as it
  serves a note's file, such as a range it cannot serve; a path with `.`, `..`
  or `//` is first redirected to its clean form. A JSON body is decoded
  strictly. Each route declares its access, `open`, `read`, `write` or
  `owner`, and one check admits a bearer token, else the session cookie,
  refuses a cookie request that changes something without the
  `X-Recallsynapsis-CSRF` header, and puts the `module.Caller` in the
  request's context. A change of an area and the restore of its brief ask for
  the session cookie alone, so no token renames, archives or changes the
  brief of one over REST; a `write` token makes a project. At
  `GET /api/events` one hub, which the area routes, `update_area` and the
  modules' `Deps.Changed` tell, streams each change to the open streams of the
  user whose change it is, and keeps none. A stream ends when it falls
  behind, rather than hold up a writer, when the server stops, and after an
  hour, so its access is checked again when it is opened again. At `/mcp` it
  serves MCP over streamable HTTP, stateless, with JSON responses,
  instructions of one line, the same with any module on or off, that tell a
  client to read what is kept of a project when a discussion of it begins,
  with `get_knowledge`, or with `list_areas` when `get_knowledge` is not
  listed, and tools only: the core's `list_areas`, which lists the areas that
  are not archived, each with the text of its brief before the first blank
  line, or gives one area it is given, by its slug or its name, with its
  brief whole, its revision and its change; `search`, which calls what its
  REST route calls;
  `update_area`, which calls what `PATCH /api/areas/{id}` calls to replace
  the brief of an area it is given, keeps the owner's words a call gives, at
  most 4,000 characters, on the revision it writes, and is marked with
  `module.Tool.Asked`; and the tools of the modules switched on; two tools of
  one name stop the start. The SDK's bearer check admits an API token alone,
  so a session cookie is no authority there, and one guard refuses a call the
  token's access does not cover before the tool runs, puts the token's
  `module.Caller` in the tool's context, and gives an error as the line REST
  would answer.
- `internal/auth`: signs a user in with a name and an argon2id password,
  slows wrong ones by the name's digest and the address, and keeps the
  sessions and API tokens, both stored only as hashes. It owns the tables
  `users`, `sessions` and `api_tokens`.
- `internal/backup`: backs up the data directory into a private directory,
  once or every night at `backup.at`: a snapshot of the database by
  `VACUUM INTO`, named by its day, the files under `files/` that the backup
  lacks, and no more snapshots than it keeps. Of what it finds there it
  removes only regular files with exactly a snapshot's name. It tells when
  the newest snapshot was made, and owns no table.
- `internal/calendar`: the calendar module. It keeps each user's events, each
  in one of the user's areas, named by the area's slug, in the personal area
  when it names none: a title, one line of at most 200 characters; a
  description, Markdown of at most 4,000, or none; where, one line of at most
  500, or none; a start and an end, `starts` and `ends`; how it repeats; the
  name of the configured `timezone` its times were written in, which no
  caller sets and no answer gives; and an identifier, random and unique among
  the user's events, made with the event and changed by nothing after. The
  caps are fixed, are no keys and hold for every writer. The start and the
  end of an event that lasts all day are dates, `YYYY-MM-DD`, both counted,
  and those of one with a time are wall-clock times, `YYYY-MM-DDTHH:MM`,
  read in the configured `timezone`; both have one form, which says which the
  event is, and are kept as text, so no zone ever shifts them. Made with no
  end, an event with a time is an hour long and one that lasts all day is
  that one day. An end before its start is refused, and so is an end at the
  start of an event with a time, which may end on a later day. An event
  repeats not at all, or, as `repeats`, `daily`, `weekly` on its start's
  weekday, `monthly` on its start's day of the month, or `yearly` on its
  start's day and month: without end, until a date, `until`, which is counted
  and is never before the first day, or a number of times, `times`, at least
  1, never both. A date that does not exist, such as the 31st of a month of
  30 days or 29 February of a common year, is left out and not counted, as
  iCalendar has it. Each occurrence has the series' wall-clock times and its
  length in days on its own date, stepped by the calendar, so it keeps its
  time across a change of the clocks. A change gives only its fields, keeps
  the end when it gives none, and the last one wins: an event keeps no
  history. A change that leaves the event, or the day, as it is writes
  nothing and tells no stream. In a change `repeats` as `""` repeats no more
  and takes the end with it, `until` as `""` or `times` as 0 repeats without
  end, and either end given clears the other, so only two values given
  together are refused. `?occurrence=`, the date a day has in its series,
  names one day of an event that repeats on `GET`, `PATCH` and
  `DELETE /api/calendar/{id}`, which read that day, change it alone, or
  cancel it; an `occurrence` given empty, a date that is no day of the series
  and a cancelled day are not found, and any other `occurrence` on an event
  that does not repeat is refused. One day changes its title, its times,
  which may move it to another date, where, and its description, and no area
  and no rule; it keeps only what differs from its series, both times or
  neither, and has the series' value of the rest. Changing one day, or
  cancelling it, which drops its change, sets when the event changed and what
  changed it. A change of the series reaches every day: a day changed on its
  own loses its own value of each field the change gives, and both its own
  times when it gives either, and keeps the rest; a cancelled day stays
  cancelled and counts among the times; and a day whose date is no longer of
  the series goes with the change, so an event that repeats no more keeps
  none. A list gives each occurrence with a day in a span of at most 366
  days, both ends counted, the soonest first: the date it has in its series,
  its `starts` and `ends`, where a changed day now is, with the weekday of
  each, how its event repeats, whether the day differs from its series, what
  it overlaps, and no description. An occurrence that began before the span
  and still lasts is in it, a cancelled day is not, and one that ends at
  00:00 is not on the day it ends. Beside them a list gives `now`, the date,
  its weekday, the time, the time zone and the ISO week, since a week starts
  on Monday, and `has_events`, whether the user has any event at all; with no
  span it gives those alone. Two occurrences overlap when both have a time
  and each starts before the other ends, by their wall-clock times, so one
  that ends as the next starts does not and one that lasts all day overlaps
  none; an occurrence of a list and an event in full give the user's other
  occurrences they overlap, in any area, whatever area the list asks for,
  each with its ref, its `occurrence`, its title and its `starts` and `ends`.
  An event in full has one shape, whatever is asked: one day of it, or, with
  no `occurrence`, the event as its series has it from its first day, which
  overlaps nothing when it repeats; its rule; for an event that repeats, the
  series' own `starts` and `ends`, `next`, its first day not before today,
  and `last`, its last day, `""` while it repeats without end, a cancelled
  day being no day of it; its identifier, as `uid`; the items that link to
  it, each as the core resolves it; and `now`. Over REST only the session
  cookie makes, changes or deletes an event, or changes or cancels one day of
  it, an event is deleted for good with its days, and every route that reads
  an event asks for `read`. An event keeps no links of its own: a link to one
  shows its title and the kind `event`, with no state, and a link to a
  deleted one leads nowhere. It searches the events for every word of a
  query, in the title, the description and where of the series, not of a day
  changed on its own, and in any case, as notes does, through an FTS5 index
  with the trigram tokenizer, which every write keeps level, which keeps no
  copy of the text, and which deleting an event rewrites; a hit's title is the
  event's and its snippet is from its description. Its MCP tools,
  `list_events`, `get_event`, `create_event` and `update_event`, each call
  what a REST route calls. `list_events` and `get_event` ask for `read` and
  change nothing. `list_events` takes `from` and `to`, both required, with
  `to` at most 92 days after `from`, where REST takes a span of 366 days, and
  `area`, which may be left out. `get_event` takes an event's ref, refusing
  one of another module, and `occurrence`, which may be left out.
  `create_event` and `update_event` ask for `write`, are each marked with
  `module.Tool.Asked`, and are the one way a token makes or changes an event.
  Each takes the fields its route takes, `update_event` with the event's ref,
  as `get_event` takes it, and an `occurrence` that names one day and is
  refused when given empty. A call of either that sets `starts`, `ends` or
  `until` is refused, and saves nothing, unless its `today` is the date in the
  configured `timezone`, with a line that gives that date, its weekday, the
  time zone and the ISO week; REST takes no `today`. No tool deletes an event
  or cancels a day of one. Its job, every 30 seconds, keeps the moment it has
  notified up to and hands `Deps.Notify`, for the user each event is of, what
  came due after that moment and not after now: of each occurrence with a
  time, a cancelled day left out and a changed day at its changed times, a
  reminder at its start, an instant in the configured `timezone`, less the
  user's minutes, unless it has ended by now, with its title over its times,
  where it is and its area's name, but the personal area's, opening the
  event, on that day when it repeats; and at the morning hour on today's date
  in the configured `timezone`, how many events today holds and their titles,
  those that last all day first, then those with a time that start today, by
  time, each after its start time, opening that day in Day, and nothing on a
  day with nothing. So a reminder does not keep to today's date: an event at
  00:05 is reminded before midnight. A run after the server was down sends a
  reminder late while its event lasts, and no morning of a day before, the
  very first sends nothing, and one the stop cuts short keeps no moment. A
  user's two kinds, `before`, on, with `before_minutes` at 15, one of 0, 5,
  10, 15, 30 and 60, and `morning`, on, with `morning_at` at 07:00, until the
  user changes one, are read and changed at `/api/calendar/notify` with the
  session cookie alone, each change told to the user's open streams. It owns
  the tables `events`, `event_exceptions`, `events_fts`, `event_notify` and
  `event_notified`.
- `internal/config`: reads the configuration file strictly: an unknown key, a
  wrong type or an unusable value is refused with the key named. It keeps
  each `[modules.NAME]` table as read, and decodes one as strictly for its
  module: `enabled`, and the rest into the module's own settings. A module
  with no table is off.
- `internal/core`: keeps the areas: each user's one personal area, which keeps
  its name and is never archived, and their projects, each with a name unique
  in any case and a slug made from it. Each area has a brief, Markdown of at
  most 4,000 characters, kept in the column `description`, so an image rolled
  back still reads the areas, and every wording of it is kept as a revision.
  A change of the brief names the revision it was made from and is refused
  once the brief has moved on, and it writes the next revision with what
  changed it and the owner's words a tool gave, unless it leaves the brief as
  it is; a change of the name or the archived mark writes none. Any revision
  can be read, and restoring one writes a new one that names it, unless the
  brief already has that wording. It finds one of a user's areas by its id,
  its slug or its name. It builds the feature modules the binary lists: it
  decodes each one's table and checks its settings, on or off, refuses a table
  no module has, a module route that is open and a module tool that asks for
  neither read nor write, applies every module's migrations, on or off,
  after auth's and its own, and then runs what each module switched off ends
  as it starts.
  Over the modules switched on it searches, grouping the hits by module,
  giving each its area's slug and failing on a hit outside the caller's
  areas, resolves a reference, unavailable rather than an error when no
  module switched on has the item, finds what links to one, and hands a
  message for a user to each module that delivers. It owns the tables `areas`
  and `area_revisions`.
- `internal/feed`: the feed module. It keeps each user's private stories. A
  story keeps its facts: a publication key, stable and unique among the
  owner's stories; what published it, `web` or the writer's name; a headline
  and a publisher; a summary, Markdown; the canonical source, an http or https
  address with no user; the day it was published, `YYYY-MM-DD`; when it was
  ingested; up to 20 supplemental sources, each a publisher and an address, in
  their order, no address given twice; up to 20 tags, lower-cased without any
  `#` they start with, each of at most 40 characters with no space; and a link
  or an image, with its address and its alt text, or neither. Each address is
  kept canonical: its host in lower case, without the query arguments that
  only tell where a reader came from, each that begins with `utm_` and a fixed
  list such as `fbclid` and `gclid`, the others in their order, and a YouTube
  video as `https://www.youtube.com/watch?v=ID` with its start time alone. A
  link is an http or https address, read with `video` true when it is a
  YouTube video, which a page opens at YouTube and never plays; an image is a
  clean path of this server under `/api/`, so a page shows it from its own
  origin behind the owner's access. Nothing of the feed fetches an address. A
  key, a headline, a publisher, a feature and a retry key are each one line
  of at most 200 characters, a summary, a rationale, an experiment and a
  comment's text at most 4,000, and an address and an alt text at most 500.
  Apart from the facts it keeps the proposal: a feature, a rationale and an
  experiment, which may be empty, for a project of the owner's that is not
  archived, named by its slug or its name, or for a new project when it names
  none; an
  archived project keeps the stories that name it. A story may name its
  predecessor by its `story_id`, a story of the owner's that it substantially
  updates and that no other story updates. A story is made and never changed:
  publishing a key the owner has, or, with no predecessor, an address the
  owner has, gives that story as it is, with `created` false, even once its
  project is archived, and a write takes the write lock as it begins, so
  retries sent at once give the one story. Only the session cookie and the one
  API token `writer_token` names publish, the token as its owner: an id is
  never given again, so a token made later under a revoked one's name is no
  writer, and no input names a creator. A story is read with `story_id`, its
  id as a positive decimal string, beside its ref `feed:ID`, and in full with
  the project it proposes for, its slug, its name and whether it is archived,
  or null, its discussion as a thread gives it and its state, and the items
  that link to it, each as the core resolves it. Latest gives the owner's
  stories the newest published first, and of one day the newest made first,
  20 a page unless asked for at most 50, after the story `before` names, with
  `next` the `story_id` to read on from, so a story published since moves no
  page; of one project, or with the personal area of those that propose a new
  project; published from and to a day, both counted; and holding the words
  of a query. It searches its stories for every word of a query, in the
  headline, the summary, the publisher, the tags and the proposal, in any
  case, as notes does, through an FTS5 index with the trigram tokenizer, which
  every write keeps level and which keeps no copy of the text; a hit's title
  is the headline, its snippet is from the summary, its area is the project
  or the personal area, and its state, as a link shows it, is `updated` once
  a story updates it. A story made is told to the owner's open streams once
  it is stored, with `story_id` beside `id` and the area 0 for a new project.
  Its routes are `GET` and `POST /api/feed`, `GET /api/feed/{id}`,
  `GET /api/feed/feedback`, `PATCH /api/feed/{id}/feedback`, `GET` and
  `PATCH /api/feed/preferences`, `GET` and `POST /api/feed/{id}/comments` and
  the event routes below, and its MCP tools `create_feed_post` and
  `reply_feed_comment`, which ask for `write`, `list_feed_posts`,
  `get_feed_post` and `list_feed_feedback`, each calling what a route calls
  but `reply_feed_comment`, which no route offers; every route and tool that
  reads asks for `read`, but the preferences' `GET` and the event routes',
  which ask for `write`. The owner's feedback on a story is kept apart from
  it: a bookmark, a vote of 1, 0 or -1, and whether its discussion is closed, each
  changed alone, each with the moment it was set, null while it is not, and
  kept while it is set again.
  Only the session cookie sets the bookmark and the vote, at
  `PATCH /api/feed/{id}/feedback`, each to the value it gives, so a request
  sent again changes nothing and a vote switched or cleared leaves the
  bookmark's moment; it answers the feedback and the counts of the stories
  saved, voted up and voted down, which every page of a list gives too. Only
  the session cookie reads and changes `/api/feed/preferences`: whether the
  owner opts in to discussing their stories with an agent, off until they
  turn it on, and their preference of each publisher, `prefer`, `mute` or
  none, named in any case of its ASCII letters. A change can also replace
  `assistant`, the display name (up to 64 characters) and avatar (empty,
  `initial`, `robot`, `spark` or `cat`) the app shows on assistant stories
  and replies. An empty name uses the original author. Any combination
  of the profile, opt-in and up to 50 source choices is saved atomically. Each
  change of the feedback or the preferences, and none that changes nothing,
  is told to the owner's open streams, as `feedback` with the story's
  `story_id` and its area, or as `preferences`, and never as a comment. No
  tool changes either. `list_feed_feedback` gives the stories the owner last
  voted on or saved, the latest first, 20 unless asked for at most 50, each
  with its publisher, tags, project and feedback, the tastes For you weighs
  now and the counts. A list is in one of three orders, Latest unless it asks
  for `for_you` or `saved`, each kept to the same project, days and words,
  with `next` to give as `before` to read on. Saved gives the bookmarked
  stories, the latest bookmark first and of one moment the newest made
  first, and its `next` holds the last one's bookmark, so a story saved or
  unsaved since moves no page. For you ranks the 500 newest published of the
  stories made by its first page, leaving out a muted publisher's. A story scores minus its age in
  days, from the day it was published to the ranking's day in the configured
  `timezone`, plus a day when it proposes for one of the owner's projects,
  the mean weight of its tags and its publisher's weight. A tag's or a
  publisher's weight is the net of the owner's votes on its stories, a
  quarter of a day a vote and at most a day either way, so one vote nudges
  and none excludes, and a bookmark is no vote; a preferred publisher weighs
  two days. It weighs the 20 strongest tags and the 20 strongest publishers
  only voted on, beside every publisher the owner prefers or mutes. Each
  story of a publisher then loses half a day for each of that publisher's
  ranked above it, at most three, ties go to the newest published, then the
  newest made, and every fifth place goes to the best story none of whose
  tags and publisher carries a weight, while one is left. A first page keeps
  the tastes it ranked by in a row of its own, or in the owner's newest when
  that holds the same, and an owner keeps their 10 newest; its `next` holds
  the ranking's moment and names that row, so it stays a few dozen bytes
  however many publishers the owner prefers or mutes, a later page goes on
  in that ranking whatever changed since, one whose row is gone is refused,
  and a first page ranks again. A muted publisher's stories stay in Latest,
  Saved and search. A comment is of one story: its author's kind, `owner`
  for the owner's session and `agent` for the writer's token, and no other
  token comments; its author, `web` or the writer's name, taken from the
  token and never from a body; its label, `Owner` or `Assistant` by its kind
  alone; a text, Markdown; the comment of the same story it is under, or
  none; and the client's retry key, unique among the owner's comments, so a
  request sent again gives the comment it made, as `replayed`, and another
  with that key is a conflict. Only the session posts the owner's turn, at
  `POST /api/feed/{id}/comments` with the CSRF header, under any comment of
  the story or none. Only the writer replies, with `reply_feed_comment`,
  naming by its `comment_id` the last owner turn of the story it answers: the
  reply is under that turn and answers it and each earlier turn of the story
  still unanswered, so a later turn stays unanswered, and the database
  answers each turn once, so a reply to a turn answered already, sent at once
  or late, writes nothing and gives the reply that answered it, as
  `covered`. A closed discussion takes no comment. A thread gives each
  comment after the one it is under, and those under one in the order they
  were made. `GET /api/feed/{id}/comments` gives the comments made after the
  one `after` names, the oldest first, 20 a page unless asked for at most 50,
  with `next` the `comment_id` to read on from, so a page that opens its
  stream again reads from the last comment it holds. A comment's answer, a
  page and a story in full give the discussion's state: how many comments it
  holds, the owner's turns unanswered, the oldest first, whether it is
  closed, and, while the owner opts in to discussions and the discussion is
  open, `handoff`, how the newest turn unanswered was handed to Portal:
  `accepted` once Portal took its event, which the event keeps as its route
  goes, `pending` while a delivery of it waits, `failed` once none waits, and
  `""` when it has no event, as for a turn made with no route bound, which a
  route bound later never replays; `waiting` is true only while the feed has
  a writer and that handoff is pending or accepted, so a failed one shows
  apart from it. With
  `portal_url` (HTTPS, loopback HTTP, or HTTP to a Kubernetes Service with
  `allow_cluster_http`), a new
  owner turn, while the owner opts in and the feed has a writer, is queued in its own transaction, so
  it commits with the turn or not at all: its event, `evt_` and a random id,
  with the body every attempt sends, its `story_id`, its `comment_id` and the
  moment the turn was made, and a pending delivery to each of the owner's
  routes that is live; no reply, retry or other change queues one, so no
  reply calls for another. Portal binds a route with the writer's token
  alone, by its id, at `GET /api/feed/event-routes`, which gives the one
  event, `feed.comment.created`, with its schemas while the owner opts in to
  discussions and none else, and at `PUT` and
  `DELETE /api/feed/event-routes/{route}`, each answering 204: a route of 32
  lowercase hexadecimal digits, bound to a key of 32 bytes given as `whsec_`
  and padded base64 until an expiry in UTC, is refreshed with its key, its
  expiry only moving later, and another key on it or its key on another route
  is a conflict. A body is decoded strictly, so it names no destination, and
  no refusal or answer quotes a key. A key is kept sealed with AES-256-GCM
  under the data directory's `feed-events.key`, mode 0600 and in no backup,
  beside its SHA-256. A route goes with its deliveries at its expiry, as the
  owner opts out, as its token is revoked or is no longer the writer, as
  `portal_url` is removed, as Portal answers 410, and as the feed starts
  switched off, which keeps the stories, their discussions and the feedback
  but sends nothing bound before once it is switched on again, so Portal binds
  again, while a start with the feed on keeps what waits. The module's job runs as
  a queued turn commits, as the server starts and every 15 seconds, and
  checks each delivery as it claims it: one whose route ended goes with it,
  one whose turn was answered or whose discussion closed is cancelled, and
  any other is held for a minute and posted to `portal_url` at
  `/internal/events/v1/{route}`, signed as Standard Webhooks sign, through no
  proxy, following no redirect and waiting at most 10 seconds. A 204 delivers
  it, a failure to reach Portal, 408, 429 and 5xx try it again with the same
  bytes after a backoff from 15 seconds doubling to an hour less a random
  part of up to half, and any other answer fails it; an attempt a stop cuts
  short keeps nothing, so it is tried again once its hold ends. A delivery is
  no answer. A new comment is
  told to the owner's open streams once it is stored, as `comment` for the
  owner's turn and `reply` for the writer's, with the story's `story_id` and
  the comment's `comment_id`, and so is each pending delivery that is
  delivered, fails or goes with its route, however the route ends, as
  `handoff` with the turn's `comment_id`: triggers record it in the
  transaction that makes it, and the job tells it after it retires routes and
  after each delivery it claims, so at once for an attempt and a route Portal
  stops, which wakes it, and at its next run for any other end, as a revoked
  writer's; a change holds ids alone. A discussion's texts are data: the feed keeps
  and gives them, trimmed, and runs or sends none of them. Every row that names
  another of the owner's carries the owner's id in a composite foreign key,
  so the database refuses a predecessor, feedback, a comment, an answer, an
  event or a delivery across owners and a parent or an answer across stories,
  a route goes with its token, and each row goes with its user, but for a
  handoff to tell, which names its event by no foreign key, so it never holds
  a deletion back, and is dropped untold once its event is gone. It owns the
  tables `stories`, `story_sources`, `story_tags`, `story_feedback`,
  `feed_preferences`, `feed_settings`, `feed_rankings`, `story_comments`,
  `story_answers`, `stories_fts`, `feed_event_routes`, `feed_events`,
  `feed_deliveries` and `feed_handoffs`.
- `internal/knowledge`: the knowledge module. It keeps the decisions that
  shape each user's projects, each in one project, named by the area's slug:
  what was decided, one line of at most 200 characters; why, at most 2,000;
  its source, one line of at most 500, or none; the day it was decided,
  `YYYY-MM-DD`, today in the configured `timezone` unless given; and the
  decision it replaces. The caps are fixed, are no keys and hold for every
  writer. A decision is `replaced` while another names it in `replaces` and
  else `stands`, so no state is kept. It replaces one decision of its own
  project at most, one that stands, never itself and never through a circle,
  and is replaced by one at most. A change is one package of one project
  that adds and mends 1 to 20 decisions, the mends first, saved all or none,
  and a refusal names the entry. A mend names the revision it was made from
  and is refused once the decision has moved on, gives only the fields it
  changes, may change what the decision replaces and clears it with `""`,
  and writes the next revision with what changed it, unless it leaves the
  decision as it is; one package mends a decision once. Any revision can be
  read, and none restored. The personal area has no decisions, and an
  archived project keeps them and takes more. A list gives every decision of
  a project, the newest day first, and today's date. Deleting a decision
  takes its revisions with it: the one it replaced then stands, and the one
  that replaced it replaces nothing, with no revision written for that. Over
  REST only the session cookie sends a package or deletes a decision, and
  every route that reads asks for `read`. A decision keeps no links of its
  own: a link to one shows its line, the kind `decision` and its state, a
  link to a deleted one leads nowhere, and a decision in full gives the
  items that link to it, each as the core resolves it. It searches the
  decisions, standing and replaced, for every word of a query, in the line,
  the why and the source and in any case, as notes does, through an FTS5
  index with the trigram tokenizer, which every write keeps level, which
  keeps no copy of the text, and which deleting a decision rewrites; a hit's
  title is its line and its snippet is from its why, and an area's brief
  gives no hit. Its MCP tools, `get_knowledge` and `update_knowledge`, each
  call what a REST route calls. `get_knowledge` takes an area by its slug or
  its name, or a decision's ref, and refuses both and neither: of an area it
  gives the brief, with its revision and its change as `list_areas` gives an
  area it is given, each decision that stands as a line, its ref, its line
  and its day, the newest first, and how many are replaced; `full` gives each
  as a list gives it, and `replaced` lists the replaced too. Of a ref it
  gives the decision in full. Its answers differ in shape, so it has no
  output schema. `update_knowledge` takes the package `POST /api/knowledge`
  takes and the owner's words, at most 4,000 characters, kept on every
  revision the call writes, and is marked with `module.Tool.Asked`. It owns
  the tables `decisions`, `decision_revisions` and `decisions_fts`.
- `internal/module`: what the core and its feature modules share. The
  contract: the `Module` a feature module's constructor returns, with its
  settings and their check, migrations, routes, MCP tools, jobs, each run on
  its tick and at once as its optional wake is sent on, what it ends as it
  starts switched off, once the migrations are applied, and optionally its
  search, an item as a link shows it, what links to a
  reference, and the delivery of a message to a user; the `Deps` it is built
  with, among them `Notify`, which sends a message to a user through the
  modules switched on that deliver and returns nothing, and `PublicURL`; and
  the shapes they exchange, among them the `Area`, with its brief, the brief's
  revision, when it changed and what changed it, the `Change` an open page
  hears of, with a feed story's `story_id` and a feed comment's `comment_id`,
  and the `Message`: a title, a text, the path a tap opens and a tag, by
  which a newer message replaces an older one.
  `NewTool` makes a tool from a typed function, so no module touches the MCP
  SDK, and `Asked` marks one with `_meta`
  `"anthropic/requiresUserInteraction": true` in `tools/list`, so Claude Code
  asks its user before every call of it. Beside them: `Capped`, which refuses
  a text a tool is given over a module's cap, counted in characters; the
  `Caller` an authorised request carries in its context, with the user, the
  source of the request, the id of its API token, 0 for the session cookie,
  and whether it may write; the access levels a route or a tool declares; the
  links an item keeps, at most 100 references, each well formed and kept once,
  which `Deps.Items` reads as the core resolves them; and the refusal, the JSON
  reply and the strict decoding of a JSON body that every route taking one
  uses, with the 1 MiB cap on a body that `/mcp` keeps too.
  Depguard rules in `.golangci.yaml` let a module package's code import
  `module` and `store` and no other package of this binary, let nothing but
  `api` and `cmd` import a module, and let only tests import the fake; tests
  are otherwise exempt.
- `internal/notes`: the notes module. It keeps each user's notes and ideas, each
  in one of the user's areas, named by the area's slug, with its tags,
  lower-cased without any `#` they start with, its links, at most 100, each a
  reference to an item of any module, and the inbox flag of a capture that waits
  to be filed. A change of area, kind or tags files a note unless the same
  change puts it in the inbox, and a note in the inbox is in the personal area.
  A change names the revision it was made from and is refused once the note has
  moved on, unless it only appends, and every change writes a revision with its
  source. Any revision can be read, and restoring one writes a new one with its
  title, body, tags and links, leaving the area, the kind and the inbox flag as
  they are. A note read in full gives its links and the items that link to it,
  each as the core resolves it, and the `said` of its first revision. A link to
  a note in the trash or deleted for good leads nowhere. It searches its notes
  for every word of a query, in title, body and tags and in any case, through an
  FTS5 index with the trigram tokenizer, and looks for a word under three
  characters, which the index cannot find, in the text of the notes themselves.
  Every write keeps the index level, it keeps no copy of the text, and deleting
  a note for good rewrites it, so nothing of the note is left there. A note in
  the trash is in no list but the trash's, is found by no search, counts for no
  tag and cannot be changed. Trashing and restoring it write no revision, and
  only the session cookie deletes it for good, alone or by emptying the trash. A
  note archived, a note or an idea, filed or in the inbox, is in no list but the
  archive's, which gives the most recently archived first, and its tags count
  in the archive's tags alone; it is found by search and links, each giving its
  state as `archived`, keeps its links, files and revisions, and is changed as
  any other. Archiving and taking it out write no revision, and leave its inbox
  flag, so it goes back to the list it left. A note in the trash is neither
  archived nor taken out, and an archived one goes to the trash and comes back
  archived, so the trash holds both. Every note starts outside the archive. A
  note's files, at most `file_max_mib` each, are attached, read and removed with
  the session cookie alone, and attaching and removing one write no revision. An
  upload is written under `tmp/`, hashed as it arrives, and renamed into
  `files/` under its SHA-256, so `files/` holds only whole contents, each once,
  shared by every user; the contents go once the last attachment that names them
  is removed or deleted with its note for good. A file keeps the type it was
  declared as, and is served with `nosniff`, a `sandbox` content policy and to
  its own origin alone: inline as its type only when it is a PNG, JPEG, GIF or
  WebP image, else as a download of `application/octet-stream`, so no page loads
  one as a script or a style. Its MCP tools, `create_note`, `list_notes`,
  `get_note`, `update_note`, `archive_note`, `unarchive_note` and `trash_note`,
  each call what a REST route calls,
  find no note in the trash, and refuse a text over `capture_max_chars`
  characters, which REST does not cap. `create_note` files a capture in the area
  it names, an idea that names none in the personal area and any other in the
  inbox, and keeps its `said` on the first revision. It owns the tables `notes`,
  `note_tags`, `note_revisions`, `note_links`, `notes_fts` and `note_files`.
- `internal/push`: the push module. It delivers a message to every browser of
  its user, one after the other, as Web Push with no push library: encrypted
  for the browser's keys (RFC 8291), its JSON at most 2048 bytes, its text cut
  at a character boundary to fit, and posted with a token signed with the
  server's key (RFC 8292) that names `public_url` as the contact, at high
  urgency, to wait until the day ends in the configured `timezone`, with its
  tag as the topic. The client waits at most 30 seconds and follows no redirect.
  A push service answering 404 or 410 means the browser is gone, and it is
  forgotten; any other failure is logged and kept on the browser's row as one
  line that names the push service's host and never the address, which is a
  capability, until a message goes through. The key is one P-256 key, made the
  first time it is needed and kept in the database. Its routes, all for the
  session cookie alone, give the public key, the count of the caller's browsers
  and one of them by its id, register a browser by its address, unique, which
  makes it the caller's, and turn one or all of the caller's off, each change
  told to the caller's open streams. It owns the tables `push_subscriptions` and
  `push_key`.
- `internal/store`: opens the SQLite database, applies the migrations each
  package that owns tables brings, keyed by that owner and a version, and
  hands every package the one handle. Beside it is what the modules' searches
  share: a search's text parted into its words, each of three characters or
  more quoted as a phrase for an FTS5 index with the trigram tokenizer and
  each shorter one looked for in the text read back, in any case, and a hit's
  snippet, placed by those words. It owns no table but the migration ledger.
- `internal/tasks`: the tasks module. It keeps each user's tasks, each in one of
  the user's areas, named by the area's slug, with its notes, a planned period,
  a deadline, a list, `soon` or `someday`, when it was done, and its links, at
  most 100, each a reference to an item of any module, which a change gives
  whole. A date is text, `YYYY-MM-DD` or `""` for none, so dates compare as
  text, and an answer gives each date's weekday beside it. A from alone plans
  one day, a to before its from and a time without a plan are refused, and a
  from cleared clears the plan whole. A task is `done`, `unsorted` when it is
  open with no list, no plan and no deadline, or `open`. A list gives the open
  tasks unless asked for the done, by area, by list, by a span of dates, which a
  plan overlaps or a deadline lies in, or the unsorted alone, and gives `now`:
  the date, its weekday and the time in the configured `timezone`, and
  `week_start`. A call makes 1 to 50 tasks, all or none, with one `said` kept on
  the making of each. A change gives only its fields and the last one wins. Each
  change writes one entry of the task's log, with its source and what each field
  was and became, and of the notes and the links only that they changed; a
  change that changes nothing writes none. A task in full, wherever one is
  answered, gives its links and the items that link to it, each as the core
  resolves it, and `now`, and a link to a task in the trash or deleted for good
  leads nowhere. It searches its tasks, done and open, for every word of a
  query, in title and notes and in any case, as notes does, through an FTS5
  index with the trigram tokenizer, which every write keeps level, which keeps
  no copy of the text, and which deleting a task for good rewrites. A task in
  the trash is in no list but the trash's, which gives the done and the open
  alike, the most recently trashed first, is found by no search and cannot be
  changed. Trashing and restoring write no entry of the log, and only the
  session cookie deletes a task for good, alone or by emptying the trash. Its
  MCP tools, `create_tasks`, `list_tasks`, `get_task`, `update_task` and
  `trash_task`, each call what a REST route calls, find no task in the trash,
  and refuse notes or a `said` over `capture_max_chars` characters, which REST
  does not cap. A call of `create_tasks` or `update_task` that sets a date is
  refused, and saves nothing, unless its `today` is the date in the configured
  `timezone`, with a line that gives that date, its weekday, the time zone and
  `week_start`; REST takes no `today`. Its job, every 30 seconds, keeps the
  moment it has notified up to and hands `Deps.Notify`, for the user each task
  is of, what came due after that moment and not after now on today's date in
  the configured `timezone`, of the open tasks outside the trash: at a task's
  start time on the first day of its plan, its title over its time and its
  area's name, but the personal area's; at the morning hour, as the Today page
  sorts them, how many are today's, left from earlier and overdue, and their
  titles, those that start at a time today first, by time; at the deadline hour,
  the tasks due tomorrow, and at the planned-today hour, those planned for today
  with no start time today, each kind as one message that opens the task when it
  names one alone. A run after the server was down sends what it missed of
  today, and nothing of a day before, the very first sends nothing, and one the
  stop cuts short keeps no moment. A user's four kinds, start time and morning
  on, at 07:00, and deadline and planned today off, at 18:00 and 09:00, until
  the user changes one, are read and changed at `/api/tasks/notify` with the
  session cookie alone, each change told to the user's open streams. It owns the
  tables `tasks`, `task_changes`, `task_links`, `tasks_fts`, `task_notify` and
  `task_notified`.
- `internal/testkit`: `fake`, a feature module as small as the tests of what
  serves modules need: a table, a route and a write tool that add to it and
  tell of what they add, a search of it, and a job that fails on every tick.
  Only tests register it.
- `web`: the web app's npm package, with its sources in `web/src`, and the Go
  package that embeds its build from `web/dist/app` and serves it in front of
  the API. A binary built without the app serves the committed
  `web/dist/placeholder.html` in its place. An area's Activity shows its
  brief, also opened in Project brief on Decisions, as Markdown folded
  to its first paragraph, with its revision and
  its History, whose rows and the frame a revision is read in it shares with
  a note's page from `web/src/components/`. Its Edit opens the area's form,
  which sends the brief with the revision it was read at, keeps what was
  typed when that brief has moved on and saves it over the revision that
  came in, and asks before a change not saved is left. Each module of the
  web app is one folder under `web/src/modules/`, listed in
  `web/src/modules/registry.ts`, where a module may also give a tab of a
  project's page, after Activity, which holds the modules' sections: its
  label with a quiet number after it, its name in the address as `?tab=`,
  and the path of the module's own pages, which keep Projects current on a
  phone, or More when Projects has no tab. The personal area's page has no
  tabs, and a name the page does not know opens Activity. A module may also
  give the tag a Links row shows after one of its items, a part of
  Settings, shown after Backups, its kinds of notification, which the part
  Notifications shows under one line that says they hold for every browser,
  each module's under its label in the look of a project's groups of tasks
  while more than one module gives kinds, and which tell it whether a value
  waits for Save, so it holds the one question before a value not saved is
  left, as the router heeds one blocker alone; each module's kinds are drawn
  by `web/src/components/Notify.tsx`, with Cancel and Save of their own
  under them while a value of theirs differs from what the server holds, and
  a control dimmed while its kind is off; what it does before a person signs
  out, which never keeps the session open; and `dated`, a function that reads
  its items with a day in a span of days, each with its title, where a click
  on it leads, the class of its mark, its first and last day, a time on its
  first day or none, whether it is a deadline, whether it is done, and its
  area's slug, which the calendar asks of every module switched on but
  itself. The second line of a row of More is fixed, or made of the modules
  switched on. The shell's action, Capture while notes is on, opens with an
  optional seed, through `useAction`: the kind chosen first, the area chosen
  and the text each kind starts with, which follows the kind until it is
  edited, while the kind, the area and the text stay the person's to change.
  On a phone the seed travels in the page's state, never in its address.
  While the area the seed or the page asks for is not known, as the areas
  load or when the seed's project is not among them, Goes to asks where the
  capture goes and Capture sends nothing, so nothing lands in the Inbox or
  the personal area unasked, and a destination chosen meanwhile is the one
  sent. Seeded, Capture sends nothing before Capture is pressed and nothing on
  Cancel, keeps the draft when the server refuses it, sends once however
  often it is pressed, and once saved shows what it made with the way to it,
  which closes the dialog on desktop and replaces the page on a phone, where
  unseeded it closes. A kind a module adds to Capture gives what it made.
  Feed sits below Inbox on desktop. On a phone it opens at `/`, leads the tabs
  and moves Inbox to More with its count. The page at `/feed` holds the list
  while a discussion at `/feed/{story_id}` opens beside or over it. Each
  story carries its comment count. Drafts stay on the page by story
  while the owner moves between discussions or opens seeded Capture.
  `web/src/api/feed.ts` holds the feed's typed routes, a discussion's state, the
  check of a burst of changes that makes a page read a story again, and
  `seedOf`, which seeds Capture from a story, or from one reply of its
  discussion: a task with the experiment, or the feature when there is
  none, and no date, an idea with the feature and its rationale, a note with
  the story's headline and summary, the reply after them, and each with the
  headline, the publisher, the day, the canonical address, the other
  sources, and the story's address in the app, `/feed/{story_id}`, with
  `?comment={comment_id}` for a reply, and the project the story proposes
  for. The push module gives no page, only the part Notifications,
  and turns this browser's notifications off as a person signs out. The
  tasks module gives its four kinds of notification, each a switch applied
  as it is flipped, three with an hour that waits for Save, and as its dated
  items the plan and the deadline of each task of the span, open and done,
  each an item of its own that leads to the task.
  The calendar module gives Calendar, after Tasks in the side bar, with its
  own icon and no number; the first row of More, which names the tasks' plans
  and deadlines only while the tasks module is on; two kinds of notification,
  after the tasks' four, "Before an event starts", with a select of how long
  before, from "At the start" to "1 hour", and "In the morning, at", with an
  hour, each a switch applied as it is flipped, the select and the hour
  waiting for Save; and no tab. Its page, at `/calendar`, shows the server's
  today and its ISO week at its head. A bar holds Back and Forward, which
  move by a month, a week or a day, Today, the title of what is shown, with
  its ISO week in Week and Day, the views Month, Week and Day, the area
  select, New event and the switch Tasks. This switch is kept for the
  browser and hides the other modules' dated items. It is absent while no
  module gives any. While the list's `has_events` says there is no event at
  all, a line says the calendar is empty. On a phone "More /" leads back
  above the head. The view, day and area live in the address as `?view=`,
  `week` or `day` and none for Month, `?day=` and `?area=`. As it opens, and
  again each minute while it is open, the page asks the list with no span for
  the server's today and its time, which a day not given shows; then it reads
  the span shown, with the area, and the dated items of that span, kept to the
  area too, and reads them again when the stream tells of a change of an
  event, an area or an item it shows. A day lists what lasts whole days first,
  then what has a time, by time, then the items with none, then the deadlines.
  Month on desktop is a row a week, Monday first, with its ISO number and
  today tinted; a day that holds more than fits counts the rest, a link to
  that day in Day. An event that lasts all day is a filled bar across its
  days; one with a time is a line of its start time and its title on the day
  it starts. An item is its mark, its time, "due" for a deadline and its
  title, an outlined bar across a plan of several days, struck once done, and
  leads to where it is changed. Week on desktop is a time grid of seven days
  under a row of what has no time; its hours open at 07:00. An event with a
  time is a block of its length with its title and its times, and where it is
  too in Day, on each day it touches when it runs past midnight, the day after
  with "continues to" its end; an item with a time is a line at its time; what
  overlaps shares the day's width; and a line marks the server's now across
  today, never the browser's clock. Day is the same grid with one column, on a
  phone too. Month on a phone is a small grid with a dot under each day that
  holds something, and the list of the day tapped, today's as it opens, each
  row with its mark, its title, its project unless it is personal or the one
  chosen, and when it is; Week on a phone lists each of its days that holds
  something.
  A click on an event opens it, read, at `/calendar/ID` with the calendar's
  query, and `?occurrence=`, the date it has in its series, when it repeats:
  on desktop in the shell's dialog over the calendar, with Close, which goes
  back to where it was opened from, and on a phone as a page under "Calendar
  /". An event that repeats, reached with no day, is read on the day the
  server's `next` names, or `last` once none is left. Under its title is a
  quiet line of its mark, its project unless it is personal, and when and by
  what it changed; then when it is, as "Thu 31 Dec, 19:00 to Fri 1 Jan,
  01:00", where it is, its rule in words, how a day changed on its own
  differs, each occurrence it overlaps, its description as Markdown, and
  Linked from while anything links to it. It is read again on every change the
  stream tells of, and an event or a day that is not there shows the server's
  line, with Close on desktop. Edit and Delete sit beside its title on desktop
  and at its foot on a phone. Of an event that repeats each first asks which:
  Cancel, or Keep it for Delete, which has the focus, then Only this one and
  All of them; Delete of one that does not repeat asks Keep it, which has the
  focus, or Delete for good. A delete is for good and closes the read.
  New event and Edit open the one form of an event, at `/calendar/new` or
  `/calendar/ID/edit` with the calendar's query, `?occurrence=`, and
  `?series=1` for All of them, in the shell's dialog on desktop and as a page
  on a phone. It holds Title, All day, Starts and Ends, with the server's time
  zone in a quiet line, Repeats and Repeating ends, Project, Where and
  Description, then Cancel and Save; the form of Only this one has no Repeats,
  Repeating ends or Project, and that of All of them holds the series as it is
  from its first day. A new event starts at the server's next whole hour, or
  23:00 late in the day, an hour long, in the personal area, and moving the
  start moves the end with it. It sends nothing before Save, then the new
  event or one change of the fields that differ from where the editing began;
  it keeps what was entered when the server refuses it and as the window
  crosses the phone's breakpoint, and asks before a change not saved is left.
  Cancel leads back to the read, or to the calendar, and once saved the read
  opens in its place. Of a reference `calendar:ID` the module gives the
  event's address and the mark `m-event`, so an event found in Search, after
  the tasks' hits, and a link to one lead to it, and Add a link finds events.
  Its section of an area's page, Events, after Tasks, with the quiet number of
  its rows, lists the area's events from the server's today through the 13
  days after it, each with its mark, its title, its day and its times, leading
  to the event, and under them a link that opens the calendar on the area.
  The knowledge module gives no navigation. Its tab of a project's page,
  Decisions, counts standing decisions. Search and the state filter narrow
  the list. Selecting a decision shows its rationale, source, first wording's
  provenance on request, connected items and related decisions beside the
  list or on its own on a phone. The address keeps `state` and `selected`.
  History and Edit open in dialogs. "Add a decision", at the head of
  the tab unless the project is archived, opens the form of a new one at
  `/decisions/new?area=SLUG`: Decision and Why, each with the "Markdown"
  hint, Source, Decided, the browser's own date field, on the day the
  server gives as today, and Replaces, the browser's own select of the
  decisions that stand, with Nothing first. It sends nothing before Save,
  keeps what was entered when the server refuses it, with the server's line
  above Save, asks before a change not saved is left, and once saved opens
  the decision in its place. Full decision opens `/decisions/ID` with its line
  as the title, with code, bold and italic shown, its state, its day and its
  last change, its why as Markdown, its source, a link only when the whole
  of it is one http or https address, the decision it replaces or the one
  that replaced it, and what links to it. Its way back opens its project's
  page on Decisions, and the side bar marks that project as current. Edit,
  Replace, which a replaced decision lacks, and Delete sit at its head on
  desktop and at its foot on a phone. Edit opens the same form in place,
  with what the decision holds, and Save sends one mend of the fields that
  differ from the decision as the editing began, from its revision, or
  nothing when none does; when the decision has moved on, the form says
  which revision came in and saves what was entered over it at a second
  Save. Replace opens the form of a new decision with Replaces on it, at
  `&replaces=ID`. Delete asks first in the shell's dialog, with the
  decision's line and, for one that replaced another, that the other stands
  again, and once deleted opens the project's page on Decisions. Its
  History, folded, lists its revisions, the newest first, with when, by
  what and what the owner said, and Read shows an earlier wording in the
  frame a note's revision is read in, with the way back alone, since no
  revision of a decision is restored.
  The service worker, `web/public/sw.js`, shows each notification pushed to
  the browser, and a tap on one takes an open window to its path, or opens
  one there.
- `scripts/`: the scans and the line count that `make` runs.
- `Dockerfile`: Node builds the web app, Go builds the binary with it
  embedded, and a distroless static image runs it as user 65532. Every base
  image is pinned by digest. `--build-arg VERSION=x.y.z` stamps the version.
- `README.md` and `docs/`: the documents for whoever runs it.
  `configuration.md` holds the data directory and every key; `running.md`
  building, the verbs, the password, the API tokens, the image, what stands
  in front, notifications, events to Portal, backups and restoring, and
  upgrading.
