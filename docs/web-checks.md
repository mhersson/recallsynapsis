# Check the web app visually

After [web setup](../AGENTS.md#build-and-check), run the commands below
in one shell from `web/`. Put Firefox on `PATH` for [shoot.mjs](../web/shoot.mjs).

## Inspect a changed screen

Start Vite directly on loopback and record its PID. Using `npx` would give
you npm's PID and leave Vite running.

```sh
./node_modules/.bin/vite --host 127.0.0.1 --port 5197 --strictPort > /tmp/vite.log 2>&1 &
vite_pid=$!
echo "$vite_pid"
```

Open the [harness](../web/harness.html) on [fixed data](../web/src/dev/fixtures.ts).
Set `modules` and `path` for the screen you changed. Capture desktop or phone
with headless Firefox.

```sh
url='http://127.0.0.1:5197/harness.html?palette=copper&theme=dark&modules=tasks,notes&path=/inbox'
node shoot.mjs 1280 900 "$url" /tmp/desktop.png
node shoot.mjs 390 844 "$url" /tmp/phone.png
```

- See [harness controls](../web/src/dev/harness.tsx) for ordered actions
  (`click`, `type`, `pick`, `choose`) and states such as `save=moved` for
  revision conflicts and `offline=1` for a dropped connection.
- Open the PNG and report what you see. Fix visual problems and capture again.

## Refresh the README Feed view

- Use a 1280 by 900 viewport. Set the browser clock to 22 November 2026
  at 21:46 in Europe/Oslo, one minute after the last SQLite comment.
  Use a browser with clock control here because `shoot.mjs` uses real time.
- Start each capture at `http://127.0.0.1:5197/harness.html?palette=exlibris&modules=tasks,calendar,feed,notes,knowledge&path=/settings&theme=dark`.
  Use `theme=light` for the light version.
- In Settings, under Feed, save **Scout** with the **Robot** avatar. Open
  Feed and select the SQLite story without reloading. Reloading resets the
  profile to the fixture.
- Save the dark view to [docs/screenshot.png](screenshot.png) and the
  light view to [docs/screenshot-light.png](screenshot-light.png).

## Stop Vite

Run `kill "$vite_pid"` in the same shell after the last capture. Never stop
Vite by port or name.
