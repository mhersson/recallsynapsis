# Recall Synapsis

Recall Synapsis is a self-hosted workspace for your projects. Keep notes,
tasks, events, and decisions together so you can pick up where you left off.
Connect an AI assistant to bring relevant news into your private feed and
discuss how it fits your work.

[Quick start](#quick-start) · [Docker](docs/running.md#from-the-image) · [Configuration](docs/configuration.md) · [Connect an assistant](#connect-an-assistant)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshot.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshot-light.png">
  <img src="docs/screenshot.png" alt="Recall Synapsis Feed in Ex Libris. A sample SQLite story sits beside a proposed experiment and a discussion with the assistant.">
</picture>

## From a story to a task

In this Ex Libris demo, Scout suggests testing a SQLite change. Could it
keep a long search from slowing down writes? Ask in the discussion, check
the sources, then choose **Task** to schedule the experiment. The task links
back to the conversation.

**Feed** opens first on your phone when enabled. Give stories a thumbs up or
down to shape **For you**. Bookmark a story for later, or save it as an idea.

## Organize your projects

Each project has a brief with revision history. Search across all projects
or open one to see its work and decisions together.

- **Notes** collects quick captures in your inbox. File them as notes or ideas,
  attach files, and link related work.
- **Tasks and Calendar** show plans, deadlines, and events together. Turn on
  **Push** for reminders on the devices you choose.
- **Knowledge** records decisions, their sources, and the reasons behind them.
  Follow the history to see when a decision changed and what replaced it.

## Quick start

One Go binary serves the web app, REST API, and MCP endpoint for a single
owner. It stores your data in SQLite and keeps attachments on disk.

### 1. Build from a clone

Use the Go and Node.js versions in [go.mod](go.mod) and [.nvmrc](.nvmrc).
Run the following commands in Bash from the repository root.

```sh
make web-install
make build
```

### 2. Choose your modules

Modules are off by default. This example creates a local demo with Notes,
Tasks, Calendar, and Knowledge. Use the same shell for the remaining steps.

```sh
export RECALLSYNAPSIS_DATA_DIR="$HOME/recallsynapsis-demo"
mkdir -m 700 "$RECALLSYNAPSIS_DATA_DIR" &&
cat > "$RECALLSYNAPSIS_DATA_DIR/recallsynapsis.toml" <<'EOF'
public_url = "http://127.0.0.1:7119"
owner = "ada"

modules.notes.enabled = true
modules.tasks.enabled = true
modules.calendar.enabled = true
modules.knowledge.enabled = true
EOF
```

### 3. Set a password and sign in

Choose at least 12 characters. Bash hides your input and passes it to the
password command through standard input.

```bash
(
  IFS= read -rs -p 'Password: ' password &&
  printf '%s\n' "$password" | bin/recallsynapsis password
) && bin/recallsynapsis serve
```

Open [127.0.0.1:7119](http://127.0.0.1:7119) and sign in as `ada`.
For remote access, [set up HTTPS](docs/running.md#what-stands-in-front)
and update `public_url`. [Configure nightly backups](docs/running.md#backups)
before storing important work.

## Connect an assistant

Create a separate [API token](docs/running.md#api-tokens) for each client in
**Settings → Tokens**. Start with read access. Connect your client to `/mcp`
directly or through a gateway such as Portal. Try asking which decisions
still stand on a project and what led to them.

For a private news feed, [set up Feed with its own write token](docs/running.md#the-feed).
Ask your assistant to publish sourced stories and suggest experiments for your projects.

For automatic replies, [connect Portal](docs/running.md#events-to-portal),
turn on **Discuss stories with my assistant** in **Settings → Feed**, and
ask your assistant to subscribe to new comments.

## Further reading

- [Running Recall Synapsis](docs/running.md) covers installation, notifications, restores, and upgrades.
- [Configuration](docs/configuration.md) lists every setting and its default.
- [Appearance](docs/appearance.md) covers Ex Libris and the other four palettes.
- [Contributing](AGENTS.md) explains the codebase and checks. Run `make check` and `make web-check` before submitting changes.

[MIT licence](LICENSE)
