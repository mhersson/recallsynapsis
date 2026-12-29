# Running Recall Synapsis

This document covers building Recall Synapsis, the verbs, the password, the API
tokens, running it from the image, what stands in front of it, notifications,
the feed and its events to Portal, backups and upgrading. The data directory
and every key of `recallsynapsis.toml` are in [configuration.md](configuration.md).

## Building

Building needs the Go version in `go.mod` and the Node version in `.nvmrc`:

```sh
make web-install      # once: the web app's npm packages
make build            # writes bin/recallsynapsis with the web app embedded
make install          # installs recallsynapsis into GOBIN, else the GOPATH bin directory
bin/recallsynapsis version
```

`VERSION=1.2.3 make build` stamps the version `recallsynapsis version` prints
and Settings shows; without it the version is the commit the binary was built
from. `make build-go` builds the binary without Node, with the web app as it was
last built, or with a page saying it was built without one. `make help` lists
the other targets.

## The verbs

| Verb | What it does |
| --- | --- |
| `serve` | serves the web app, the API and `/mcp` on `listen` until it is stopped |
| `password` | sets the owner's password from standard input, or prints its hash with `--hash` |
| `backup` | makes one backup now |
| `version` | prints the version |

`serve`, `password` and `backup` take `--data-dir DIR` and `--config FILE`
([configuration.md](configuration.md#the-data-directory)).

`serve` stops on SIGINT or SIGTERM, and on SIGHUP unless `nohup` started it,
and gives requests that are still open five seconds. It logs to standard error:
`listening` once, with the address, `public_url`, the data directory and the
version, then one `request` line per request with its method, path, status and
how long it took. The log holds no query, body or header. It also logs each
nightly backup, as `backed up` or `the backup failed`, and says as it starts
when the owner has no password, when there is no `backup.dir`, and when every
backup into it will fail.

## The password

The owner signs in with the `owner` name and a password of at least 12
characters. There is no default: until a password is set nobody can sign in,
and `serve` says so in its log as it starts. Set it with:

```sh
sh -c 'umask 077 && cat > password.txt'
recallsynapsis password < password.txt
rm password.txt
```

Type the password, press Enter, then Ctrl-D. The `umask 077` makes the file
readable by you alone.

`recallsynapsis password` reads the password from standard input only. It
refuses an argument and a terminal, because an argument shows in the process
list and the shell's history. One line ending at the end is dropped. It works in
the data directory, as `serve` does, and also while `serve` runs. Setting a
password ends every session, so the web app asks you to sign in again.

`recallsynapsis password --hash` prints the password's argon2id hash and touches
no data directory:

```sh
recallsynapsis password --hash < password.txt
```

Put that hash in the environment variable `RECALLSYNAPSIS_PASSWORD_HASH` of the
process that runs `recallsynapsis serve`. Each start with the variable set makes
its hash the password: the hash already stored changes nothing, and a new one is
stored and ends every session. A value that is not a hash `--hash` makes stops
the start, and the message names the variable, never its value. The hash is a
secret: give it from a file only you can read, such as Docker's `--env-file`,
not on a command line. This is how a container receives the password.

## API tokens

An AI client or a script reaches Recall Synapsis with an API token. Make one in
the web app, signed in: Settings, Tokens, New token. Give it a name no other
token has and one of two accesses:

| Access | What the token may do |
| --- | --- |
| `read` | search and read; every route and tool that changes something refuses it |
| `write` | also change things |

The token starts with `recall_` and is shown once, as it is made: only its hash
is kept. A client sends it as `Authorization: Bearer TOKEN`, to `/mcp` or to
`/api/`. Settings lists each token with its access, when it was made and when it
was last used. Revoking one refuses it from its next request. No token can list,
make or revoke tokens, change an area's brief over REST, restore one, rename or
archive a project, make or change an event over REST, delete one or cancel a
day of one, add or mend a decision over REST, delete one, delete a note or a
task for good, attach, read or remove a note's file, save or vote on a story
of the feed, comment on one as its owner, or read or change the feed's
preferences: only a signed-in session can. A `write` token can make a
project, replace a brief through the MCP tool `update_area` alone, make an
event through `create_event` alone and change one, or one day of one, through
`update_event` alone, and add and mend decisions through `update_knowledge`
alone.

A story of the feed is published by the signed-in session and by one token
alone, the feed's writer, whose id `writer_token` gives
([configuration.md](configuration.md#recallsynapsistoml)). `GET /api/tokens`,
opened in a browser signed in to the web app, gives each token's id. The
writer publishes as its owner and under its own name, and any other token,
`write` or not, is refused. An id is never given again, so a token revoked and
made again under the same name is no writer until `writer_token` names it.
The writer is also the one token that replies in a story's discussion, with
`reply_feed_comment`, as the owner's assistant under its own name; the owner's
turns come from the signed-in session alone, at `POST /api/feed/{id}/comments`.
With `portal_url` set, the writer is also the one token that binds the routes
over which the feed tells Portal of a turn that awaits a reply
([Events to Portal](#events-to-portal)), and revoking it stops them.

### The MCP tools

At `/mcp` a client with a token calls the core's three tools and those of each
module switched on. These are the core's, the tools of notes, those of tasks,
those of the calendar, those of knowledge and those of the feed, with the mark
suggested for each in an MCP gateway such as Portal, which keeps the marks in
its own configuration: a free tool runs at once, and one that needs a tap waits
for the owner to allow it.

| Tool | Access | What it does | Mark |
| --- | --- | --- | --- |
| `list_areas` | `read` | lists the areas that are not archived, each with the first paragraph of its brief, or gives one area, an archived project too, with its brief whole, its revision and when and by what it changed | free |
| `search` | `read` | searches every area or one, the hits grouped by module | free |
| `update_area` | `write` | replaces an area's brief whole, from the revision it names, with the owner's words kept on the revision | needs a tap |
| `create_note` | `write` | saves a note or an idea: in the area it names, an idea that names none in the personal area, and any other in the inbox | free |
| `list_notes` | `read` | lists notes and ideas by area, kind, inbox flag and tag, the most recently changed first, leaving out the archived; or with `archived` the archive alone, the most recently archived first | free |
| `get_note` | `read` | reads one note in full, archived or not, with its links, what links to it, and the id, name, type and size of each file | free |
| `update_note` | `write` | changes a note's title, body, kind, area, tags, links or inbox flag, or adds text to its body | free |
| `archive_note` | `write` | archives a note or an idea, which leaves every list but the archive's and keeps its text, tags, links, files and history | free |
| `unarchive_note` | `write` | takes a note or an idea out of the archive, back to the inbox when it waited there and else to its area's notes or ideas | free |
| `trash_note` | `write` | moves a note to the trash | needs a tap |
| `create_tasks` | `write` | saves 1 to 50 tasks, all or none, each in the area it names or else the personal area, with the owner's words kept on each | free |
| `list_tasks` | `read` | lists open or done tasks by area, [manual marker](configuration.md#recallsynapsistoml), date range or unsorted status, and gives today's date | free |
| `get_task` | `read` | reads one task in full, with its notes, links, what links to it, and its log | free |
| `update_task` | `write` | changes a task's title, notes, area, plan, deadline, marker or links, or marks it done or opens it again | free |
| `trash_task` | `write` | moves a task to the trash | needs a tap |
| `list_events` | `read` | lists the events of a span of days, `to` at most 92 days after `from`, in every area or one, an event that repeats once for each day it falls on, each with the events of any area it overlaps, and tells which day it is | free |
| `get_event` | `read` | reads one event in full, with its description, where, how it repeats, what links to it and what it overlaps, or one day of one that repeats as that day was changed; a series read whole overlaps nothing | free |
| `create_event` | `write` | makes an event, in the area it names or else the personal area, an hour long with a time and that one day without one unless it gives its end, and repeating as it says | needs a tap |
| `update_event` | `write` | changes only what it gives of an event, every day of one that repeats, or with `occurrence` that one day alone | needs a tap |
| `get_knowledge` | `read` | gives a project's brief whole, with its revision, and each decision that stands as its line, its day and its ref, and how many are replaced, with `full` each in full and with `replaced` the replaced too; or one decision in full, with what it replaced or what replaced it and what links to it | free |
| `update_knowledge` | `write` | adds and mends 1 to 20 decisions of one project in one package, all or none, with the owner's words kept on every revision it writes | needs a tap |
| `create_feed_post` | `write` | publishes a story to the feed, for the feed's writer alone: its facts, and apart from them what it proposes for a project or a new one; a key or, with no predecessor, an address the feed has gives that story again, with `created` false | free |
| `list_feed_posts` | `read` | lists the feed 20 a page unless `limit` says up to 50, by project, days published and words, with `next` to read on from and the counts of stories saved, voted up and voted down: by publication date (the default), by date added (`order=added`), in Saved, the latest saved first, or in For you, ranked by the owner's votes and preferences, each page in the ranking its first page made | free |
| `get_feed_post` | `read` | reads one story in full by its `story_id`, with its sources, the project it proposes for, what links to it and its discussion in order, with the `comment_id` of each owner turn still unanswered | free |
| `reply_feed_comment` | `write` | replies in a story's discussion, for the feed's writer alone, under the owner's turn `comment_id` names, answering it and each earlier turn still unanswered; a `retry_key` sent again gives the reply it made, and a turn answered already writes nothing and gives the reply that answered it | free |
| `list_feed_feedback` | `read` | reads the stories the owner last voted on or saved, 20 unless `limit` says up to 50, each with its publisher, tags, project and feedback, what For you weighs by tag and by publisher, and the counts; it changes nothing | free |

`tools/list` gives each input a single type so that clients which cannot read
a list of types can load all the tools. Omit optional arguments when you
have no value to give. For example, omitting `inbox` from `list_notes`
includes both filed notes and inbox captures, while `false` selects filed
notes. On `update_note`, leaving out `tags` or `links` keeps them and `[]`
clears them. The server still accepts `null` where it meant omission, but a
client checking the advertised schema can reject it before sending the call.

`update_area`, `create_event`, `update_event` and `update_knowledge` carry
Claude Code's marker: `"_meta": {"anthropic/requiresUserInteraction": true}` on
their entries in `tools/list`. Claude Code then asks its user before every call
of any of them, in auto mode and under `bypassPermissions` too, with no "don't
ask again", and a run with nobody to answer is refused the call. Its prompt
shows the call's arguments whole, so a person judges the words on the prompt
itself. A gateway such as Portal does not pass the marker on, so through one
the mark set there for the tool is what holds.
`update_area` and `update_knowledge` each refuse a `said` of more than 4,000
characters, and a brief of more than 4,000, or a decision or an event over one
of its caps ([configuration.md](configuration.md#recallsynapsistoml)), is
refused wherever it comes from. A package `update_knowledge` sends is saved
whole or not at all: a refused one leaves every decision as it was, and its
line names the entry that was refused, or the field when the call does not fit
the tool's schema.

No tool finds a note or a task in the trash, restores one or deletes one for
good, no tool deletes a decision or an event or cancels a day of one, and no
tool reads, attaches or removes a note's file. A text through `create_note`,
`update_note`, `create_tasks` or `update_task` longer than its module's
`capture_max_chars` ([configuration.md](configuration.md#recallsynapsistoml))
is refused, and nothing is saved. A call of `create_tasks` or `update_task`
that sets a date gives `today`, the date the client takes for today; unless it
is the date in the configured `timezone`, the call is refused with that date,
its weekday, the time zone and the first day of the week, and nothing is saved.
A call of `create_event` or `update_event` that sets `starts`, `ends` or
`until` gives `today` too, and unless it is that date the call is refused with
the date, its weekday, the time zone and the ISO week, and nothing is saved. A
write through a tool records the token's name as what made the change: as the
`source` of a note's or a task's change, as `by` on the revision of a brief or
a decision, as what changed an event last, and as what published a story.

As a client connects, the server's instructions tell it in one line, the same
with any module on or off, to read what is kept of a project first when a
discussion of the project begins, with `get_knowledge` and the project's slug or
name, or with `list_areas` when `get_knowledge` is not listed, as with knowledge
off; Claude Code reads them as a session starts. Portal relays neither
annotations nor instructions to the client, so each tool's description tells a
client what it does and when to use it, that of `get_knowledge` says too to read
a project as a discussion of it begins, and that of `list_areas` says to read it
there when `get_knowledge` is not listed.

A repository's `AGENTS.md` may name the area that keeps its project's
knowledge, with this line, the area's slug in place of `SLUG`:

> Recall Synapsis keeps this project's knowledge in the area `SLUG`: its
> brief, and the decisions that shape it. When a discussion of the project
> begins, read it with `get_knowledge`. Record a decision only on the
> owner's word, with `update_knowledge`.

## From the image

```sh
docker build --build-arg VERSION=1.2.3 -t recallsynapsis .
docker run --rm recallsynapsis version
```

The image holds one binary, `recallsynapsis`, which is its entrypoint, and runs
as user and group 65532. The verb and its flags follow the image's name. Without
`--build-arg VERSION` the version is `dev`.

What the container needs from whatever runs it:

- **The listen address.** The default `listen`, `127.0.0.1:7119`, cannot be
  reached from outside the container. Set `listen = "0.0.0.0:7119"` and publish
  the port only where what stands in front and the MCP clients reach it.
- **Two volumes, each with a directory the server makes.** The data directory
  and `backup.dir` are refused when the group or others have any permission on
  them, and a volume's root often has group permissions. So name a directory
  beneath each volume's root, which the server makes with mode 700, such as
  `/var/lib/recallsynapsis/data` for the data and `/mnt/backup/recallsynapsis`
  for the backups. User 65532 must be able to make it: the root is owned by user
  65532, or by group 65532 with group write. A new Docker volume's root belongs
  to root, so give it to 65532 once, as below. In Kubernetes, `fsGroup: 65532`
  gives the root of a volume that supports it the group, and
  `fsGroupChangePolicy: OnRootMismatch` is needed with it: without it every
  start gives the group permissions on every directory in the volume, and the
  server refuses its data directory.
- **Nothing else writable.** The server writes only to the data directory and
  `backup.dir`, so the root filesystem can be read-only, with no other writable
  mount.
- **The settings.** `--config FILE`, with FILE mounted read-only. User 65532
  must be able to read FILE and enter its directory.
- **The password hash.** `RECALLSYNAPSIS_PASSWORD_HASH` comes from the
  container's environment. Make the hash with the image itself; standard input
  must not be a terminal, so use `-i` and a redirected file:

  ```sh
  docker run --rm -i recallsynapsis password --hash < password.txt
  ```

- **A probe.** `GET /api/health` answers 200 without a sign-in.

A whole run with Docker, from a directory that holds `password.txt`:

```sh
docker volume create recallsynapsis-data
docker volume create recallsynapsis-backup
docker run --rm -v recallsynapsis-data:/data -v recallsynapsis-backup:/backup \
  busybox chown 65532:65532 /data /backup

mkdir etc
cat > etc/recallsynapsis.toml <<'EOF'
listen     = "0.0.0.0:7119"
public_url = "https://recall.example.org"
owner      = "ada"

[backup]
dir = "/mnt/backup/recallsynapsis"
EOF

sh -c 'umask 077 && printf "RECALLSYNAPSIS_PASSWORD_HASH=%s\n" \
  "$(docker run --rm -i recallsynapsis password --hash < password.txt)" > recallsynapsis.env'
rm password.txt

docker run -d --name recallsynapsis --restart unless-stopped --read-only \
  -p 127.0.0.1:7119:7119 \
  -v recallsynapsis-data:/var/lib/recallsynapsis \
  -v recallsynapsis-backup:/mnt/backup \
  -v "$PWD/etc:/etc/recallsynapsis:ro" \
  -e RECALLSYNAPSIS_DATA_DIR=/var/lib/recallsynapsis/data \
  --env-file recallsynapsis.env \
  recallsynapsis serve --config /etc/recallsynapsis/recallsynapsis.toml
```

It publishes the port on the host's loopback address, for a proxy on the same
host. A container keeps the environment it was made with, so a new hash takes
effect in a container made with the new value.

## What stands in front

Recall Synapsis serves plain HTTP on its one `listen` address and does no TLS.
TLS and the public name belong to a proxy or tunnel in front, which passes the
requests to `listen`. Set `public_url` to that https address: the session cookie
is marked `Secure` only when `public_url` is `https`.

| Path | Who it is for |
| --- | --- |
| `/api/` | the web app, with its session cookie, and clients with an API token |
| `/mcp` | MCP clients with an API token; the session cookie is no authority there |
| every other path | the web app, for a person in a browser |

`/mcp` is meant for an MCP gateway such as Portal and for agents on the home
network, which reach the port directly, so the public name does not need to
pass it.

Only what stands in front and those clients should reach the port: whatever else
reaches it has only the password and the tokens between it and the data.

### The event stream

Each open tab of the web app keeps one request open: `GET /api/events`, a
server-sent event stream of what changes, so the page shows a change without a
reload. It is long-lived by design. It sends a comment line every 15 seconds and
ends by itself after an hour. A proxy in front must pass each event on as it is
written: the stream sends `X-Accel-Buffering: no`, which turns nginx's buffering
off, and a proxy that buffers it holds the changes back from the open pages. A
request timeout shorter than an hour, or an idle timeout shorter than 15
seconds, ends the stream early. The page then opens it again and reads afresh
what it shows, so an early end costs a reload of that, not data.

### Uploads

A file is attached as the whole body of one request, of up to `file_max_mib`.
A proxy in front must pass a body that large: nginx's `client_max_body_size` is
1 MiB unless set, and nginx answers a larger file with its own 413 before it
reaches the server. The server sets no timeout on reading a body, so a slow
upload from a phone is not cut, but a proxy in front may set one.

### The sign-in limiter

Wrong sign-ins are counted by the name and the connection's address; no
forwarded header is read. From the third wrong password in a row for a name from
an address, sign-ins with that name from that address are refused, with 429 and
`Retry-After`, for one second, and twice as long after each further one, up to
five minutes; until then a right password is refused too. A right password after
the wait clears the count, and so does a restart: it is kept in memory. Behind a
proxy every connection has the proxy's address, so whoever reaches the sign-in
can make the owner wait by trying the owner's name. That is why the web app
belongs behind an access layer, such as Cloudflare Access over the whole
hostname.

## Notifications

With `[modules.push]` on ([configuration.md](configuration.md#recallsynapsistoml)),
the server sends notifications to the owner's browsers as Web Push, with
`public_url`, which must be `https`, as its contact. They are turned on in each
browser, for that browser, in Settings under Notifications, with the session
cookie alone: no API token turns a browser on or off. On an iPhone or iPad only
the app added to the Home Screen can turn them on, since a Safari tab there has
no Web Push. A message goes to every browser that has them on.

Tasks sends four kinds of notification, each to the user whose open tasks,
outside the trash, it names:

- at a task's start time, on the first day of its plan, its title over its
  time and its area, but the personal one;
- at a morning hour, what the day holds: how many tasks are today's, left
  from earlier and overdue, and their titles;
- at a deadline hour, the tasks due tomorrow;
- at a planned-today hour, the tasks planned for today with no start time
  today.

A kind with no task to name sends nothing. Its hour is read in `timezone`. At
first the start time and the morning, at 07:00, are on, and the deadline, at
18:00, and the planned today, at 09:00, are off. Each kind is switched on or
off, and its hour set, in Settings under Notifications, for every browser of
the user at once, with the session cookie alone: `GET /api/tasks/notify` reads
the four and their hours, and `PATCH /api/tasks/notify` changes those it is
given.

The calendar sends two kinds of notification, each to the user whose events
it names:

- before an event with a time starts, its title over its times, where it is
  and its area, but the personal one, read in `timezone`; an event that lasts
  all day and a cancelled day of one that repeats send none, and a day of it
  changed on its own is reminded at its own time;
- at a morning hour, the day's events: how many, and their titles, those
  that last all day first, then those with a time that start today, by time.

At first both are on, the reminder 15 minutes before an event starts and the
morning at 07:00. The wait is 0, 5, 10, 15, 30 or 60 minutes. Each kind is
switched on or off, and its wait or its hour set, in Settings under
Notifications, with the session cookie alone: `GET /api/calendar/notify`
reads the two, and `PATCH /api/calendar/notify` changes those it is given.

The server looks every 30 seconds and keeps the moment it has notified up to,
so each notification is sent once. One whose time passed while the server was
down is sent late as it starts again: the reminder of an event while the
event lasts, and any other if it is still the same day in `timezone`; else
never. One whose time passed while push was off is not sent when push is
switched on. A server stopped while it sends may send that notification
again as it starts, and the second replaces the first.

The server must be able to reach, on port 443, the push service of each
browser in use, which the browser names as it turns notifications on:
`web.push.apple.com` for Safari, `updates.push.services.mozilla.com` for
Firefox, and `fcm.googleapis.com` for Chrome, Brave and Android, as their
makers run them today.

A message is encrypted for the browser alone. Its push service sees when it is
sent, its size, the server's address and `public_url`, and its tag, which
names what it is about so that a newer one replaces it; never its words. It
waits there until the day ends in `timezone`, so the reminder of an event
just after midnight, sent before it, waits only until midnight.

A browser whose push service says it no longer knows it is forgotten. Any
other failure is logged and kept on the browser, with the push service's host
and when, until a message to it goes through; a failed message is not sent
again.

The server makes its signing key the first time push needs it and keeps it in
the database, so a snapshot holds it, and a restore keeps every browser that
had notifications on when the snapshot was taken.

## The feed

The feed is off until `[modules.feed]` switches it on
([configuration.md](configuration.md#recallsynapsistoml)). Open Feed in the sidebar or the first tab
on a phone. With Feed enabled, opening the app at `/` on a phone starts on
Feed. Links still open the page they name and Tasks opens Agenda. With Feed and Notes on a phone,
Inbox and its count move to More.

Feed opens in Latest, sorted by Date added. Choose Date published in Latest
to sort by source date instead. For you ranks stories when you open it, and
Saved sorts by bookmark date. Enter words in Search feed and press
Enter, or pick an area. A thumb asks for more or less like that story.
Press it again to clear the vote. The bookmark is independent.

Open a headline, Project idea or the comment count to read the discussion.
With Notes on, Save idea, Note and the plus on a reply open Capture.
With Tasks on too, Task starts with the experiment. Change the text,
kind or area before saving. A story for a new project suggests Personal.
The story and reply links in the text open the original discussion.

In Settings, open Feed to choose your assistant's display name and avatar.
Save applies both to past and future stories and replies on all your devices.
Clear the name to show the original token name again. Orbit restores the
default avatar. Your own byline and the stored authors stay the same.

### Setting it up

1. Signed in to the web app, make one token for the agent that writes the
   feed, with `write` access, in Settings, Tokens, New token. Its name is the
   default byline on its stories and replies. Give it to that agent alone.
2. Open `/api/tokens` in the same browser and note that token's `id`.
3. Name it in `recallsynapsis.toml`, with Portal's private origin when the feed
   is to tell Portal of the owner's turns ([Events to Portal](#events-to-portal)):

   ```toml
   [modules.feed]
   enabled      = true
   writer_token = 12
   portal_url   = "https://portal.home.arpa"
   ```

4. Restart the server. The writer then publishes with `create_feed_post`, and
   every token of the owner's reads with `list_feed_posts` and `get_feed_post`.
5. In Settings, open Feed and turn on **Discuss stories with my assistant**
   to request replies to new comments. Comments stay in the story even
   when automatic replies are off. Connecting the assistant also requires
   an active subscription. An accepted handoff means Portal took the
   event. It gives no guarantee of when a reply will arrive.
6. With `portal_url` set, give Portal the writer's token, with which it binds
   its routes and calls the feed's tools.

### Least privilege

- The writer is the one token that publishes, replies and binds Portal's
  routes, and it acts as its owner, so keep it for the one agent that writes
  the feed and give every other client a token of its own, `read` when it only
  reads. A `write` token that is not the writer publishes, replies and binds
  nothing.
- What the owner does with a story, saving it, voting on it, their
  preferences and their turns in its discussion, takes the session cookie, so
  no token speaks as the owner.
- By default `portal_url` requires HTTPS beyond loopback. On a trusted
  Kubernetes network, set `allow_cluster_http = true` in `[modules.feed]`
  to use an origin such as `http://portal.portal.svc.cluster.local:7120`.
  Limit access to the private listener. HTTP leaves signed data readable.
  An event goes there alone and holds a story's and a turn's ids and nothing
  of their text, which Portal reads with the writer's token.
- Revoking the writer in Settings refuses it from its next request and ends its
  routes at once: nothing that waited on them is sent, and a turn that waited
  shows its handoff failed, which open pages hear of within 15 seconds. Make a
  new token and name its id in
  `writer_token` to go on.

### Switching it off and going back

With `enabled = false` the feed serves no route or tool and sends nothing to
Portal, and as the server starts it ends every route Portal bound, with what
waited on them, which is never sent. It keeps its stories, their discussions,
the feedback and the preferences, and serves them again once switched on, when
a turn the owner adds is handed off only after Portal binds a route again; a
turn made before then is never sent. A restart with the feed on ends no route,
so what waited is sent as it starts.

A version without the feed refuses a configuration that has a
`[modules.feed]` table, so take the table out before going back to one. The
feed's tables stay in the database, unread, and are used again after the next
upgrade. To have the database as it was before an upgrade, restore the
snapshot taken before it ([Upgrading](#upgrading)).

## Events to Portal

With the feed on and `portal_url` set
([configuration.md](configuration.md#recallsynapsistoml)), the feed tells a
Portal gateway of each new turn the owner adds to a story's open discussion
while they opt in to discussions and the feed has a writer, over the routes
bound when the turn is made. A reply, a turn sent again with its retry key,
feedback and preferences tell nothing, and a route bound later sends no turn
made before it.

Portal binds its routes over this server's own address with the writer's
token alone, the one `writer_token` names. The session cookie, any other
token and another user's are refused, no MCP tool binds one, and with no
`portal_url` the catalog and a binding answer 404.

- `GET /api/feed/event-routes` gives `{"events": [...]}`: the one event,
  `feed.comment.created`, with its description, `delivery` `["webhook"]`, an
  `inputSchema` of no arguments and a closed `payloadSchema` of `story_id` and
  `comment_id`, each a positive decimal as a string; or no event while the
  owner has not opted in to discussions.
- `PUT /api/feed/event-routes/{route}`, with
  `{"name": "feed.comment.created", "arguments": {}, "expires_at": "2026-10-01T01:00:00Z", "secret": "whsec_..."}`,
  binds the route, 32 lowercase hexadecimal digits, to the key, `whsec_` and
  the padded standard base64 of 32 random bytes, until `expires_at`, a moment
  to come in UTC, and answers 204. Sent again with its key, it refreshes the
  route, whose expiry only moves later. Another key on a bound route, or a key
  another route has, is refused with 409, so a key is rotated by binding a new
  route and stopping the old one. A body that names a destination, or anything
  else the route does not take, is refused.
- `DELETE /api/feed/event-routes/{route}` stops the route with what waits to
  be delivered on it, and answers 204 whether it was bound or not.

A route also ends at its expiry, as the owner opts out of discussions, as the
writer's token is revoked, as `writer_token` names another token, as
`portal_url` is removed, as Portal answers 410 and as the server starts with
the feed switched off, and what waited on it goes with it.

The turn, its event and one pending delivery for each route that is live are
saved in one transaction, and the save waits on nothing of Portal's. Then the
server posts the event to `portal_url` followed by `/internal/events/v1/` and
the route: one JSON object,
`{"eventId": "evt_...", "name": "feed.comment.created", "timestamp": "...", "data": {"story_id": "17", "comment_id": "42"}, "cursor": null}`,
whose `timestamp` is when the turn was made, with the Standard Webhooks
headers `webhook-id`, the event's id, `webhook-timestamp`, the Unix second it
is sent, and `webhook-signature`, `v1,` and the padded base64 of HMAC-SHA256
under the route's key of the id, the timestamp and the body joined by dots,
beside `X-MCP-Subscription-Id`, the route. The event holds those two ids and
nothing of the story or the turn, and goes to `portal_url` alone: the server
follows no redirect, goes through no proxy and waits at most 10 seconds.
Before each attempt it checks the route, its expiry, the opt-in and the
writer's token again, and a turn answered, or a discussion closed, since the
turn was saved is not sent.

Portal's 204 delivers an event. A failure to reach Portal, 408, 429 or a 5xx
is tried again, with the same id and the same bytes, 15 seconds later, a wait
that doubles with each attempt up to an hour, less a random part of up to
half; any other answer fails the event, and it is not sent again. Each failure
is logged with the event's id. A delivery is no answer: the turn stays
unanswered until the writer replies.

The server sends as soon as a turn is saved, as it starts, and every 15
seconds what is due. An attempt a stop cuts short is tried again a minute after
it began. Portal keeps each event once by its route and its id, so an event
sent again is taken as the one it kept.

Portal checks the signature with the key it bound, reads the story with
`get_feed_post` and answers with `reply_feed_comment`, naming the event's
`comment_id` and a `retry_key` of its own. A reply sent again with that key
gives the reply it made, and one to a turn answered already writes nothing and
gives the reply that answered it, so a reply Portal is not sure went through
is sent again.

While the owner opts in and the discussion is open, the discussion's state,
which a story read in full, a page of its discussion and the answer to a new
turn give, tells as `handoff` how the newest turn still unanswered was handed
to Portal: `accepted` once Portal took it, which stays so when its route ends
later, `pending` while a delivery of it waits, `failed` once none waits, as
after a refusal, a route that ended or the writer revoked, and `""` when none
was queued, as with no route bound when the turn was made. Its `waiting`, a
reply awaited, is true only while the feed has a writer and that handoff is
`pending` or `accepted`: a turn handed to no Portal is not awaited, and a
failed one shows as failed. An accepted turn still awaits its answer.

Each change of a handoff is told to the owner's open event streams, once it is
stored, as a change of kind `handoff` that holds the story's and the turn's ids
alone, and a page reads the discussion again to learn what changed: a delivery
accepted or refused, and every delivery that waited on a route that ends,
whether it expired, Portal stopped it or answered 410, the owner opted out,
the writer was revoked or replaced, or `portal_url` was removed. The database
records each in the transaction that makes it, and the server tells it at
once after an attempt and after Portal stops a route, and within 15 seconds
for any other end of a route.

Each route's key is kept in the database sealed with AES-256-GCM under the key
in the data directory's `feed-events.key`, which the server makes with mode
600 when it first needs it, and no answer and no log holds a route's key. No
backup copies that file, so a snapshot holds no route's key. A restore onto a
data directory without it makes a new one: until Portal next refreshes a
route with its key, the route's deliveries wait and are tried again, and the
log says the key does not open.

## Backups

### Switching them on

Backups are on when `backup.dir` is set in the configuration:

```toml
[backup]
dir  = "/mnt/backup/recallsynapsis"       # no dir, no backups
at   = "03:00"                            # the default
keep = 14                                 # the default, at least 1
```

The server then backs up every day at `at`, in the configured `timezone`. With
no `backup.dir` there are no nightly backups, and the server says so as it
starts.

Put the backup directory on a volume other than the data's own, such as a
share on a NAS. On the same volume a backup guards against a mistake, not
against losing the disk. In the image, that is the second volume, with
`backup.dir` a directory beneath its root ([From the image](#from-the-image)).

The backup directory is made with mode 0700 when it is absent, and a backup
into one the group or others have any permission on is refused, as the data
directory is: a snapshot holds the password hash, the token hashes and push's
signing key, and whoever could write there could plant a snapshot to restore.
A share whose mount sets the modes, as SMB's does, is mounted with
`dir_mode=0700,file_mode=0600` and the server's user as its owner.

The web app asks for its session as it loads and each time its event stream
opens or drops, and the answer reads the backup directory to tell when the last
backup was made. A share that hangs holds the web app's load until the share
answers.

### What a backup holds

- `recallsynapsis-YYYYMMDD.db`: a snapshot of the whole database, push's
  signing key with it, taken while the server serves, named by its day in
  `timezone`. A second backup the same day replaces that day's snapshot. The
  newest `keep` snapshots are kept. No copy of `feed-events.key` is in it, so
  it holds no key Portal bound a route of the feed with
  ([Events to Portal](#events-to-portal)). It holds no copy of `feed-events.key`, so
  no key Portal bound a route of the feed with ([Events to Portal](#events-to-portal)).
- `files/`: the contents of the attached files that the data directory's
  `files/` holds. A backup copies only those the backup lacks, and never
  removes one, so this one `files/` serves every snapshot, and the contents
  of an attachment removed since stay here. An upload under `tmp/` is never
  copied.

A snapshot appears only once it and the files are written in whole. A backup
that fails before then is logged and changes no snapshot, and the next night's
runs as usual. Settings in the web app shows when the newest snapshot was made,
and marks it late once it is older than a day and a half.

Of what a backup finds in the directory, it removes only the snapshots beyond
`keep`: regular files named exactly as a snapshot. A file ending in `.tmp` is
one a backup was writing when its process was killed; it is never taken for a
backup, and can be removed when no backup is running.

### Making one now

```sh
recallsynapsis backup [--to DIR] [--data-dir DIR] [--config FILE]
```

It makes one backup into `backup.dir`, or into the directory `--to` names,
which it keeps to `keep` snapshots in the same way, and prints the snapshot's
path. It may run while the server serves the same data directory. It refuses a
data directory that holds no database. Run it as the user the server runs as,
so the backup stays the server's own. In the image, run it in the server's
container, which runs it as that user:

```sh
docker exec recallsynapsis recallsynapsis backup --config /etc/recallsynapsis/recallsynapsis.toml
```

### Restoring

Carry the steps out as the user the server runs as, so that what is restored
is its own.

1. Stop the server.
2. In the data directory, move the database out of the way, with its `-wal`
   and `-shm` files when they are there. SQLite would replay a `-wal` left
   there onto the restored database, and break it.

   ```sh
   cd DATA_DIR
   mkdir replaced
   mv recallsynapsis.db* replaced/
   ```

3. Copy the snapshot in as the database.

   ```sh
   cp BACKUP_DIR/recallsynapsis-YYYYMMDD.db recallsynapsis.db
   ```

4. When the backup has `files/`, move the data directory's own out of the way
   and copy the backup's in. It holds the contents of attachments removed
   since the snapshot too, which nothing removes again; they take room and
   nothing else.

   ```sh
   [ -d files ] && mv files replaced/
   cp -R BACKUP_DIR/files files
   ```

5. Start the server. Once it serves as it should, remove `replaced/`.

The image has no shell. Stop the server's container, then move the database
aside and copy the snapshot and the files in, as above, from a shell in another
image, run as user 65532 with the volumes mounted where the server's container
mounts them. There `DATA_DIR` is
`/var/lib/recallsynapsis/data` and `BACKUP_DIR` is `/mnt/backup/recallsynapsis`:

```sh
docker stop recallsynapsis
docker run --rm -it -u 65532:65532 \
  -v recallsynapsis-data:/var/lib/recallsynapsis \
  -v recallsynapsis-backup:/mnt/backup \
  busybox sh
docker start recallsynapsis
```

A restore brings back the password, the tokens, push's signing key and the
browsers with notifications on that the snapshot holds: revoke again in
Settings any token revoked since it was taken, set the password again if it
was changed since, turn notifications on again in a browser that turned them
on since, and off again in one that turned them off since.

It also brings back the feed's routes and the deliveries that waited when the
snapshot was taken. One delivered since is sent again, which Portal takes as
the event it kept, and a route Portal stopped since ends at its expiry or as
Portal answers 410. The steps above leave `feed-events.key` in the data
directory; restored into a new one, the routes resume as Portal next refreshes
them ([Events to Portal](#events-to-portal)).

## Upgrading

Every verb that opens the data directory, `serve`, `password` and `backup`,
first applies the database migrations the new version brings. A migration that
fails is rolled back and stops the verb. Nothing migrates a database back.

So take the backup before an upgrade with the version that runs now, in the
image with `docker exec` into the running container. The new version's `backup`
would migrate the database before it took the snapshot, which would then hold
no copy of the database as the running version left it.

Then build the new version, or pull the image CI built, and restart the server
on it; with Docker, remove the container and run the new image with the same
command. To go back, restore that snapshot and start the version before.
