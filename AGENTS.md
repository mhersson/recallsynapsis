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
  four paragraphs at its third revision. Its `palette` is `copper` or
  `catppuccin`, its `theme` is `dark` or `light`, and its `path` picks the
  route, for example `path=/settings`. `click=TEXT` clicks the first button,
  link, summary or label whose text, or label, starts with TEXT, in the
  dialog open last when one is, `type=TEXT` types TEXT into the field that
  has the focus, `pick=LABEL:OPTION` picks the first option whose text
  starts with OPTION in the select of the first label whose text starts with
  LABEL, there too, and `choose=N` chooses an image of N bytes in the file
  picker of the note being read; given more than once, they run
  in the order given, and `end=1` then scrolls the page, what is open
  beside a list and the calendar's hours to their end, and `top=1` the
  calendar's hours to 00:00.
  `login=wrong` refuses a sign-in and `login=wait` makes it wait; `lapsed=1`
  ends the access to the page; `empty=1` starts with the personal area
  alone, no token, no note, no task and no event; `brief=none` starts every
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
  with a time and a text over its cap with its line; with `tasks` on
  too, the tasks' plans and deadlines are beside them, among them one done
  on its planned day; `backup=old` makes the last backup three days old and
  `backup=none` leaves none; with `push` among `modules=`, `push=off`, `on`,
  `failed`, `home`, `refused` or `none` makes this browser one whose
  notifications are off, on, or on with the last one failed, an iPhone's
  Safari tab, one that refuses notifications, or one with no Web Push, with
  two other browsers on but for `off`; with `tasks` or `calendar` and `push`
  among `modules=`, Settings shows that module's kinds of notification at
  their first values, and `notify=refused` refuses every change of them.
  What the page changes holds until it reloads, and a change of an area, a note, a task, a decision, an
  event, a browser or a kind of notification reaches the event stream, as the
  server's does.
- Read the PNG and say what you see. Fix what looks wrong and shoot again.
- The README's image, `docs/screenshot.png`, is the page of the project
  `recallsynapsis` on Decisions, in copper and dark at 1280 by 900. Take it
  again from `web/` whenever that page's look changes:
  `node shoot.mjs 1280 900 "http://127.0.0.1:5197/harness.html?palette=copper&theme=dark&modules=tasks,notes,knowledge&path=%2Fareas%2F2%3Ftab%3Ddecisions" ../docs/screenshot.png`.
- Stop Vite by the pid you recorded, never by port or name.

## Layout

Every package states its one responsibility in its package comment, and
`go doc` on its directory, such as `go doc ./internal/store`, prints it.

- `cmd/recallsynapsis`: the binary. `main.go` holds the verb registry and
  `run(args, stdin, stdout, stderr)`, which the tests call in process; each
  verb registers itself from an `init` in its own file. `datadir.go` holds
  `modules`, the list of the binary's feature modules, which is notes, tasks,
  calendar, knowledge and push, with the fake after it in the tests, and every
  verb that opens the database builds them all, so every module's migrations
  run whether it is on or not, and gives them the configuration's
  `public_url`.
  `serve` gives the modules the hub of the event streams, whose streams end
  as a signal begins the shutdown, runs the jobs of the modules switched on
  and the nightly backup, and stops them before the store closes.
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
  it, each as the core resolves it; and `now`. Over REST only the
  session cookie makes, changes or deletes an event, or changes or cancels one
  day of it, an event is deleted for good with its days, and every route that
  reads an event asks for `read`. An event keeps no links of its own: a link
  to one shows its title and the kind `event`, with no state, and a link to a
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
  neither read nor write, and applies every module's migrations, on or off,
  after auth's and its own.
  Over the modules switched on it searches, grouping the hits by module,
  giving each its area's slug and failing on a hit outside the caller's
  areas, resolves a reference, unavailable rather than an error when no
  module switched on has the item, finds what links to one, and hands a
  message for a user to each module that delivers. It owns the tables `areas`
  and `area_revisions`.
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
  settings and their check, migrations, routes, MCP tools, jobs, and
  optionally its search, an item as a link shows it, what links to a
  reference, and the delivery of a message to a user; the `Deps` it is built
  with, among them `Notify`, which sends a message to a user through the
  modules switched on that deliver and returns nothing, and `PublicURL`; and
  the shapes they exchange, among them the `Area`, with its brief, the brief's
  revision, when it changed and what changed it, and the `Message`: a title,
  a text, the path a tap opens and a tag, by which a newer message replaces
  an older one.
  `NewTool` makes a tool from a typed function, so no module touches the MCP
  SDK, and `Asked` marks one with `_meta`
  `"anthropic/requiresUserInteraction": true` in `tools/list`, so Claude Code
  asks its user before every call of it. Beside them: `Capped`, which refuses
  a text a tool is given over a module's cap, counted in characters; the
  `Caller` an authorised request carries in its context, with the user, the
  source of the request and whether it may write; the access levels a route or
  a tool declares; the links an item keeps, at most 100 references, each well
  formed and kept once, which `Deps.Items` reads as the core resolves them;
  and the refusal, the JSON reply and the strict decoding of a JSON body that
  every route taking one uses, with the 1 MiB cap on a body that `/mcp` keeps
  too.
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
  `web/dist/placeholder.html` in its place. An area's page is headed by its
  brief, as Markdown folded to its first paragraph, with its revision and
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
  out, which
  never keeps the session open, and `dated`, a function that reads its items
  with a day in a span of days, each with its title, where a click on it
  leads, the class of its mark, its first and last day, a time on its first
  day or none, whether it is a deadline, whether it is done, and its area's
  slug, which the calendar asks of every module switched on but itself. The
  second line of a row of More is fixed, or made of the modules switched on.
  The push module gives no page, only the part
  Notifications, and turns this browser's notifications off as a person
  signs out. The tasks module gives its four kinds of notification, each a
  switch applied as it is flipped, three with an hour that waits for Save,
  and as its dated items the plan and the deadline of each task of the span,
  open and done, each an item of its own that leads to the task.
  The calendar module gives Calendar, after Tasks in the side bar, with its
  own icon and no number, and the first row of More, which names the tasks'
  plans and deadlines only while the tasks module is on, its two kinds of
  notification, after the tasks' four: "Before an event starts", with the
  browser's own select of how long before, "At the start", 5, 10, 15 or 30
  minutes or "1 hour", and "In the morning, at", with the browser's own time
  field, each a switch applied as it is flipped, the select and the hour
  waiting for Save, and no tab. Its page,
  at `/calendar`, has the area select, with "All areas" first, and New event
  at its head, the server's today and its ISO week under it, going on, while
  the list's `has_events` says there is no event at all, that nothing is in
  the calendar yet, and a bar of the views Month,
  Week and Day, drawn as a project's tabs with the one shown marked, Back,
  Forward and Today, the title of what is shown and, at the right, the switch
  Tasks, which hides and shows the other modules' dated items, is kept for
  the browser with `web/src/components/stored.ts`, and is not there while no
  other module gives any. Back and Forward move by a month, a week or a day.
  A week's title is its days, as "30 Nov-6 Dec 2026" or "28 Dec-3 Jan 2027",
  and a day's its date, as "Wed 2 Dec 2026", each with a quiet "week 49"
  after it. On a phone "More /" leads back above the head, and the views and
  the switch are the bar's first row and the rest its second. The view, the
  day shown and the area live in the address as `?view=`, `week` or `day`
  and none for Month, `?day=` and `?area=`. As it opens, and again each
  minute while it is open, the page asks the list with no span for the
  server's today and its time, which a day not given shows, then for the
  span shown, with the area: the weeks of the month, from its
  first Monday to its last Sunday, the week from its Monday, or the day; and
  the dated items of that span, kept to the area too, and reads them again
  when the stream tells of a change of an event, an area or an item it shows
  of another module. A day lists what covers whole days first, the earlier
  and the longer first, then what has a time, by time, then the items with
  none, then the deadlines, an event before an item that ties.
  Month on desktop is a row a week, Monday first, with the ISO week's number
  at its left and five lanes a day, four in a month of six weeks, so it
  stands about as high; a day that needs more shows all but the last and
  counts the rest there, a link that opens that day in Day. Today is tinted,
  with its number in the accent. An event that lasts
  all day is a bar filled with `--bg-blue`, with a 3 px blue edge where it
  starts, across its days, flat where a week's end cuts it and going on in
  the next row; one with a time is a line with the blue edge, its start time
  and its title, on the day it starts alone. An item is its mark, its time,
  "due" for a deadline and its title, an outlined bar across a plan of
  several days, struck once done, and a link to where it is changed. An
  event leads to the event. Week on desktop is a time grid of seven days, each
  headed as "Mon 30", today's in the accent and its column tinted. Over the
  hours is a row of what has no time, events that last all day, items of one
  day with no time, plans of several days and deadlines, laid out as a week
  of Month; the hours under it, 40 px each and named at the left as "07:00",
  scroll, and open at 07:00. An event with a time is a block of its length,
  at least half an hour high, filled and edged as a bar, with its title and
  under it its times, "17:00-18:00", or its title and its start time on one
  line when it is too short for two. One that runs past midnight is a block
  on each day it touches, flat where midnight cuts it, the first with its
  times and the rest with "continues to" its end, and one that ends at 00:00
  is not on the day it ends. An item with a time has no length: a line at
  its time in the ring's orange, with its mark, its time and its title under
  it, half an hour high, and a link to where it is changed. What overlaps,
  with what overlaps that, shares the day's width side by side, each in the
  first column free, and an event there shows its start time alone. A line
  in the accent, with a dot at its left, marks the server's now across
  today, and never the browser's clock.
  Day is the same grid with one column and no heads, each block with its
  title, its times and where on one line, on a phone too. Month on a phone
  is a small grid with a quiet dot under each day that holds something,
  today's number in the accent and the day picked tinted, a tap picking a
  day, and under it the list of the day picked, today's as it opens, each
  row with its mark, its title, its project unless it is personal or the one
  chosen, and when it is; an event with a time is in the list of the day it
  starts alone. Week on a phone lists each of its days that holds something
  as a day picked is listed, under its heading, what covers several days
  under each of them, or says that the week holds nothing. The mark of an
  event, `m-event`, is a small page with a heavy top, drawn in `--blue`.
  A click on an event in any view opens it, read, at `/calendar/ID`, with
  the calendar's `?view=`, `?day=` and `?area=`, and `?occurrence=`, the
  date it has in its series, only when it repeats, since the server refuses
  a day of an event that does not: on desktop in the shell's dialog over
  the calendar, which stays as it was behind it, with Close at its end, and
  on a phone as a page, with "Calendar /" above its title. Close goes back
  to where it was opened from, so to the calendar as it was, and opens the
  calendar when it was opened by its address alone; the way back on a phone
  opens the calendar with the view, the day and the area the address keeps.
  An event that repeats, reached with no day, is read again on the day the
  server's `next` names, or `last` once none is left. Under its title is a
  quiet line of its mark, "event", its project unless it is personal, when
  it changed on the server's clock and what changed it, as a task's page
  says them; then when it is, with the weekday, as "Thu 3 Dec, 17:30 to
  20:00", "Fri-Sun 4-6 Dec, all day" or "Thu 31 Dec, 19:00 to Fri 1 Jan,
  01:00", in the colour of the text, and quiet under it "At" and where it
  is, its rule in words, as "Every week on Tuesday, until 30 June 2027" or
  "Every month on the 15th, 10 times", of a day changed on its own that it
  differs from the others, with the series' times, and a line for each
  occurrence it overlaps, with its title and its times, and no colour or
  mark; then its description as Markdown, and Linked from, as a decision's
  page has it, while anything links to it. It has no Links of its own and
  no history, and is read again on every change the stream tells of.
  Edit and Delete sit beside its title on desktop, and stacked at its foot
  on a phone, each as wide as the page, Delete in the danger look. Of an
  event that repeats, each first asks which in the shell's dialog, with its
  rule and when the day it is read on is, which for one reached with no day
  is the day `next` or `last` named: Cancel, or Keep it for Delete, which
  has the focus, then Only this one and All of them, in the danger look for
  Delete. Edit of an event that does not repeat opens its form at once, and
  its Delete asks first, with when it is: Keep it, which has the focus, as
  Escape does, and Delete for good in the danger look. Delete's Only this
  one cancels that day and All of them deletes the event, each for good,
  and the read then closes as Close does, with the calendar read again at
  once. New event, and Edit in the read's place, open the one form of an
  event, at `/calendar/new` or `/calendar/ID/edit` with the calendar's
  query, `?occurrence=`, the day it was read on, and `?series=1` for All of
  them: on desktop in the shell's dialog over the calendar, wider than the
  one an event is read in, under "New event" or "Edit the event", and on a
  phone a page under "Calendar /", headed "New event" when it makes one.
  It holds Title; the switch All day; Starts and Ends, each the browser's own
  date and time field, and the time zone `now` names in a quiet line, the
  times and the line gone while All day is on; Repeats, the browser's own
  select of Does not repeat and Every day, week, month or year, and, while it
  repeats, Repeating ends, Never, On a date with a date field, or After a
  number of times with a number field; Project, a select of the areas;
  Where; and Description, with the "Markdown" hint; then Cancel and Save at
  the right, Save above Cancel on a phone. Moving the start moves the end
  with it. A new event starts on the server's today, from the `now` of the
  list asked with no span, at the next whole hour, or at 23:00 late in the
  day, an hour long, in the personal area. The form of Only this one has no
  Repeats, Repeating ends or Project, and a quiet line of the rule and of the
  day it changes alone in their place, and that of All of them the series
  as it is from its first day. It sends nothing before Save, which makes the
  event, or sends one change of the fields that differ from the event as the
  editing began, with the `occurrence` of Only this one, and nothing when
  none does. It keeps what was entered when the server refuses it, with the
  server's line above Save, and asks before a change not saved is left.
  Cancel leads back to the read as it was, or from a new event to the
  calendar. Once saved, the read opens in the form's place, as the server
  answered, or, of a series, on the day `next` or `last` names, and the
  calendar is read again at once. Of a reference `calendar:ID`, which names
  no day, the module gives the event's address and the mark `m-event`, with
  no state and no tag, so an event found in Search, after the tasks' hits,
  and a link to one in a note's or a task's Links lead to it, and Add a
  link finds events through the same search.
  Its section of an area's page, Events, after Tasks and beside Notes and
  Ideas, with the quiet number of its rows, lists what the calendar shows
  of the area's events from the server's today, which it asks the list with
  no span for, through the 13 days after it, the soonest first, so an event
  every week is two rows: each its mark, its title and a quiet line of its
  day and its times, as "Sat 5 Dec" and "10:00-14:00" or "Fri-Sun 4-6 Dec"
  and "all day", leading to the event. Under them "Hytta in the calendar",
  of the project Hytta, opens the calendar on the area. On a phone it folds,
  open when it comes first, as the other sections do.
  The knowledge module gives no navigation. Its tab of a project's page,
  Decisions, carries the number of the decisions that stand and lists them,
  the newest first, as a table of When, The decision, Why, Source and
  Replaces, each why whole, and the replaced folded beneath it under their
  count, as a table of When, The decision and Replaced, or on a phone each
  as a block. A project with none says so. "Add a decision", at the head of
  the tab unless the project is archived, opens the form of a new one at
  `/decisions/new?area=SLUG`: Decision and Why, each with the "Markdown"
  hint, Source, Decided, the browser's own date field, on the day the
  server gives as today, and Replaces, the browser's own select of the
  decisions that stand, with Nothing first. It sends nothing before Save,
  keeps what was entered when the server refuses it, with the server's line
  above Save, asks before a change not saved is left, and once saved opens
  the decision in its place. A click on a decision anywhere
  but on a link in it opens its own page, read, at `/decisions/ID`: its line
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
  in front, notifications, backups and restoring, and upgrading.
