# AGENTS.md

Operating manual for Sysdeck, a web app to see and run the containers NixOS declares (`virtualisation.oci-containers`), through the systemd services it makes for them. One Go binary with the front end inside.

## Commands

| Task | Command |
|---|---|
| Install the front end's packages | `just install` |
| Dev: Go server (127.0.0.1:9898; `-demo` away from Linux; sign-in as `.env` says: `SYSDECK_DEV_PASSWORD`, `none` there for none, `proxy` for a proxy's sign-in (Vite sends the user), or empty to choose the password in the browser) and Vite (localhost:5173, passes `/api` to it) | `just dev` |
| One side only | `just dev-api` / `just dev-web` |
| Build the binary (`bin/sysdeck`, front end included) | `just build` |
| Tests | `just test` |
| Browser tests: the binary built, with the demo, on their own server (127.0.0.1:9897; arguments go to Playwright; `SYSDECK_TEST_E2E_WORKERS` in `.env` at once, no limit by default) | `just test-e2e [args]` |
| The built app on the browser tests' data (127.0.0.1:9897, made first if missing) | `just dev-test` |
| Install the browsers the browser tests drive (once per Playwright upgrade) | `cd web && pnpm exec playwright install chromium webkit` |
| NixOS VM tests, on Linux with Nix (here, or on an SSH host: argument or `SYSDECK_TEST_VM_HOST` in `.env`; `SYSDECK_TEST_VM_JOBS` at once, 2 by default) | `just test-vm [host]` |
| After `go.mod` changes: write the Go modules' hash (`vendorHash`) in `nix/package.nix`, as Nix finds it (same host as the VM tests) | `just vendor-hash [host]` |
| Format, vet, lint, type checks | `just check` |
| Format everything | `just fmt` |

Go (version in `go.mod`), Node 24+, pnpm, `just`, `golangci-lint`. Run `just check` and `just test` before every commit, and `just vendor-hash` when `go.mod` changed: without it the package does not build. Oxlint and Oxfmt are pinned exact while pre-1.0: upgrade deliberately and review the reformat diff. Playwright is pinned exact too, as its browsers go with its version: upgrade it deliberately, then install them.

## Layout

- `cmd/sysdeck/`: the binary's entry point (flags, start, shutdown).
- `internal/server/`: HTTP: the API under `/api/`, the front end everywhere else. Unless sign-in is off, everything under `/api/` but `health`, `session`, `login`, `logout` and `setup` answers 401 until signed in: with the password, or by the proxy in front (`-auth proxy`: the user in its header, believed only from a trusted proxy's own connection). The page itself (`index.html`) carries, once signed in, the session and the first of `/api/system` and `/api/events`, so the first view needs no request.
  - **System and containers**: `/api/system` says what the machine is, `/api/units` lists the containers' services, `POST /api/units/{name}/{start|stop|restart}` acts on one (or on a group's target, for the groups the app manages: their containers).
  - **Event stream** (`/api/events`, Server-Sent Events): `snapshot`, `unit`, `history` with the last hour once (or only after `?after=`), then `stats` at each reading; `updates` (the images' updates) and `muted` (the containers whose alerts are off), each at once and on each change; `signIn` when another browser signs in.
  - **Logs**: `/api/units/{name}/logs` streams a container's log (a group's target: its containers' together, each line with its unit, `u`) as Server-Sent Events: `past`, the latest lines since `?since=`, then `lines` as they come. `/api/units/{name}/logs/older?cursor=` gives the page before a line.
  - **Files**: `/api/files` names each container's file in the folder. `/api/folder` says where the folder is and lists its files, what each declares (a container alone, a group, or why the app may not change its state) and its state (Autostart, Manual or Disabled, from the folder's `sysdeck.json`; a file that sets `autoStart` itself decides it, and may only be Disabled). `/api/folder/{file}` reads one.
  - **Editing**: `POST /api/check` says what is wrong in a file's text (Nix's parser, `nix-instantiate --parse`; it does not evaluate). `POST /api/convert` turns a Docker Compose file's text, or `docker run` commands, into a Nix file (its relative paths from the module's `dataDir`).
  - **Rebuild**: `POST /api/rebuild` writes the files' texts and states it is given, and creates and deletes the files it names (a new one known to git), all or none (refused when one would break the rebuild), then starts a rebuild. `GET /api/rebuild` streams the last one (Server-Sent Events: `run`, its state; `past` and `lines`, its output; `run` again when it ends, and the stream with it).
  - **Images**: `POST /api/updates/check` starts a check for updates, `/api/updates/schedule` says or sets when the images update by themselves (`updates.json` in the state folder), `POST /api/units/{name}/update` takes a container's. `/api/images/prunable` lists the images no container needs and `POST /api/images/prune` removes those of them it is given.
  - **Alerts**: `/api/alerts` lists the channels (the module's and the app's, never a secret), what alerts and the services a channel can be. `POST /api/alerts/channels` adds one, `PUT`/`DELETE /api/alerts/channels/{id}` change or remove one of the app's. `POST /api/alerts/test` sends a test (to a channel, or to a form's fields before they are kept). `PUT /api/alerts/events` chooses what alerts, `PUT /api/alerts/muted` sets the containers whose alerts are off (all on by default).
  - **Sign-in**: `/api/sessions` lists the signed-in browsers, `DELETE /api/sessions/{id}` signs one out, `/api/sessions/timeout` says or sets how long one lasts unused. `/api/setup` chooses the first password and `/api/password` changes one chosen in the browser.
- `internal/systemd/`: the containers' services, behind the `Manager` interface: `Bus` reads and runs the real ones over D-Bus, only those named by `-containers`, each with the services it needs from `-needs` (`dependsOn`, so the front end can say what an action also reaches), and acts on the groups' targets named by `-groups` (all set by the module), `Demo` makes up a set that changes only when acted on (`sysdeck -demo`, for a machine without systemd).
- `internal/metrics/`: what the machine is and how busy, whole and per container, behind the `Source` interface. `Linux` reads `/proc`, `/sys` and the services' cgroups from an `fs.FS` (a fake tree in the tests); `Demo` makes numbers up. `Recorder` reads a `Source` every 5 seconds and keeps the last hour for the charts, the machine's totals, each container's part and the state of those not running. A number that cannot be read is unknown (nil, or named in `unknown`), never 0, and the log says when reading it starts and stops failing.
- `internal/journal/`: the containers' logs, behind the `Reader` interface: `Journalctl` reads the system journal through `journalctl`, by the service's unit (so a container's earlier runs and systemd's lines about it are there too), `Demo` makes lines up. How serious a line is comes from its text, read in the front end: the stream it came on does not say (many apps write everything to stderr).
- `internal/compose/`: a Docker Compose file (or `docker run` commands, read as the shell would without running anything, each a service of one) turned into a Nix file of oci-containers, read by Compose's own library (`compose-go`) without the files it names (an `env_file` is read when the container starts): one container alone, or a group under one target, each relative path from `<dataDir>/<project>`; a field with no Nix counterpart (`build`) is refused by name, never dropped. `testdata/stack.nix`, a conversion kept by a test, is what the VM test runs.
- `internal/nixos/`: the containers' Nix files in the folder the module names, and the rebuild, behind the `Files` and `Rebuilder` interfaces: `Dir` reads and writes the files the module lists (a container is editable when declared alone in one file of the folder) and the states in `sysdeck.json`, with what the module found in each file, `Parser` checks a file's text with Nix's parser, `Rebuild` starts the module's `sysdeck-rebuild.service` and reads its output from the journal, `Demo` makes both up.
- `internal/containers/`: which container is whose service, its health check's state (with the last line of a failing check), the ports it publishes, its networks and when it started, asked to the engines' sockets (Docker API, which Podman serves too); each reading carries the running ones' health, ports, networks and start. A container's own cgroup is not its service's: without an engine that knows it, its service gets no numbers rather than its client's.
- `internal/images/`: the containers' images, behind the `Images` interface of the server: `Manager` checks every 6 hours, and on demand, whether a container's registry has a newer image for its tag, and its version when the image says one (`Distribution`, the registries' common API, signed in with the module's logins; the images it could not ask about are said, with why), takes an update (pull, restart if running, the replaced image removed once free) and lists and prunes the images no container needs (a declared container's stays, stopped or not: its container is gone until it starts); `Demo` makes them up. An image Nix builds is kept but not checked. `Auto` runs either by itself, each at its own time of day: a check and every update found, and a prune of all the images no container needs; whether an update removes the image it replaced is chosen too. A prune waits for the updates running, and an update for a prune, so neither removes an image the other just pulled.
- `internal/alerts/`: the alerts, sent through Shoutrrr (`github.com/nicholas-fedor/shoutrrr`, the maintained fork): the channels, each a service's form (`Services`) whose fields make a Shoutrrr URL that Shoutrrr itself checks, kept with what alerts in `alerts.json` in the state folder (its secrets too, so 0600), and those the module declares, read only; `Watch` turns the readings, the images' updates and the sign-ins into alerts (none of a container whose alerts are off, kept in `alerts.json` too), on what changes after it starts, each at most once in 10 minutes, and its end when its start alerted. A send's error hides what of the URL may be a secret. `Demo` only logs what it would send, and on its first start keeps a few channels to see.
- `internal/ui/`: the built front end, embedded (`dist/` is written by the web build, only its `.gitkeep` is tracked).
- `internal/auth/`: the password (an argon2id hash, which `sysdeck hash-password` prints), declared by the configuration or chosen in the browser with a one-time code from the log (then kept in `password` in the state folder), and the sessions: one per signed-in browser, with the address it was last used from (`X-Forwarded-For` believed only from `-trusted-proxies`), kept in `sessions.json` in the state folder with only the hash of the cookie's token. A session ends when its browser signs out, is signed out from another, goes unused for the chosen timeout (a page left open keeps it in use) or the password changes. Each sign-in with the password is handed to the event stream and the alerts (`WatchSignIns`).
- `internal/meta/`: facts about the app itself; the name is written once, in `meta.Name`.
- `internal/watch/`: hands values to whoever watches them: `Latest`, the latest of one at once and then each new one; `Feed`, only what comes while watching.
- `flake.nix` and `nix/`: the package, the NixOS module (`nix/module.nix`: it names the containers' services to the app and to the polkit rule, the only ones it may start, stop and restart, names each container's image and the registries' logins (`login`, whose password reaches the app as a systemd credential), gives it the `systemd-journal` group, and the `docker` and `podman` groups when those engines are on, by default counts a container killed to stop as stopped, not failed, and signs in with `passwordHash` or `passwordHashFile`, which reaches the app as a systemd credential, with a password chosen in the browser when neither is set, through the proxy in front, `auth = "proxy"` (`proxyHeader`, `proxyUsers`, `proxyLogoutUrl`), or with none, `auth = "none"`; `trustedProxies` names the proxies in front, the only ones whose headers it believes; `openFirewall` opens the port of `listen`; `alertChannels` names channels by a file with their Shoutrrr URL, which reaches the app as a systemd credential; `dataDir` is where a Compose file converted in the app puts its data; with `user`, `flake` and a folder of the flake imported through `sysdeck.lib.stacks ./folder` (`nix/stacks.nix`: every `.nix` there, but those its `sysdeck.json` disables, and the Manual ones off at boot) the app runs as the folder's owner, edits the files there and may start `sysdeck-rebuild.service`, which runs `nixos-rebuild switch` as root; the module names the folder and files from where the flake's copy starts, which the app finds on disk from the top of the flake's git repository), the dev shell and the VM tests (`nix/tests/`).
- `web/`: the front end, SvelteKit with `adapter-static` and an `index.html` fallback, drawn in the browser only (`ssr = false`). Its browser tests are in `web/e2e/`.

## The law: fixes live in the component

A recipe (markup shape, style block, behavioral fix, Go helper) needed in more than one place lives in one shared home and every site calls it. Extract at the second occurrence. Variations are named semantic knobs, never local overrides at the call site. A fix discovered in one context lands inside the shared home, so every consumer gets it.

## Code rules

### Go

- **Standard library first.** A dependency comes in only for what the standard library does not do (D-Bus, the journal, the container engines, Compose files).
- **What touches the system sits behind an interface** (systemd, containers, files, git, rebuild), so the logic is tested with a fake and the real one only in the system tests.
- **The API answers JSON**, through `writeJSON`; an unknown `/api/` path is a JSON 404, never the front end.
- **Never root.** Actions go through systemd and polkit; nothing in the app asks for more rights than the action needs.

### Front end

- **SvelteKit 3.** Configuration lives in the `sveltekit({...})` plugin in `web/vite.config.ts`. Library code is imported through `#lib/*`.
- **Svelte 5 runes only** (forced in `vite.config.ts`).
- **Colocate by default, hoist on second use.** A view's components live in its route folder; `src/lib/components/` holds only what is shared across routes.
- **Native first, plain CSS.** No Tailwind, no UI framework. Color tokens live on `:root` in `src/app.css` as `light-dark()` pairs, every color in `oklch()`.
- **Lengths come from the tokens** on `:root` in `src/app.css`: `--space-*` for space and small sizes, `--width-*` for a box of text, `--text-*` always with its `--leading-*` (or `line-height: 1` for a line trimmed to its letters), `--control-height` and `--control-height-sm` for a field or a button, `--switch-height` for a switch, `--field-inset` where a field's text starts, `--mark-*` for what follows a name (dot, icon, count; a title card sets them larger), `--radius-*`, `--tracking-tight`. A hover is `--color-hover` (`--color-hover-framed` on a framed button), what is off is `--opacity-dim`, and the keyboard's focus ring is drawn once, in `app.css`. A width set by what a component holds is a custom property named for it, at the top of its rule. Stylelint (`web/stylelint.config.js`, its own rules in `web/stylelint/`) refuses a `px` or `rem` written by hand and a text size without its line height; a size that is not a space (a view's height) says why in a `stylelint-disable-next-line` comment.
- **The space between blocks belongs to what holds them**: a `gap` or a padding, never a margin. Stylelint allows a margin only at 0, auto or negative (pulled past a padding); the gap from a popover to what opens it and a separator's room say why in a disable comment. A `Card` lays out what it holds with its padding and gap (`padding`, `sections`), a `.form` its fields (`.field` each), a `Dialog` its title, fields and buttons, a `Table` its cells (`sortable`, `actions` cells; `--cell-*` and `--row-height` its knobs), a `SettingList` settings on rows as tall as a field (`--setting-columns` its knob), `.dropdown` a list's items, `.cards` (and `.page`) cards one under another. `.description`, `.error-text` (`-xs` under a row's name), `.empty-state`, `.card-title`, `.wordmark` and `.pill` are the shared text styles in `app.css`; `.form-column` and `.form-submit` a form's width and its button's row; a `Table`'s `.name` and `.action-icon` a row's name and an icon in place of its button.
- **A box is as tall as what it shows.** What fits it to what shows lives only in a shared component (`src/lib/components`) or `app.css`, never at a call site: text trimmed to its letters (`TrimmedText`, a card's title, a log's last line in `LogLines`), a row's room kept short of the list's edges (`SettingList`), a margin pulled past a padding. Stylelint refuses either elsewhere, and a test refuses a `trim-text` in a view.
- **A page composes and styles nothing**: no `<style>` in a `+page.svelte` (Stylelint refuses it). What it would style is a component in its folder, or a shared class.
- **A card's edge is `--card-padding`** (on `:root` in `src/app.css`): the space between a card and what it holds, never written as a number.
- **Imports carry their extension** (`./thing.ts`).
- **Names in a message go between backticks** (a container, a file, a Nix function): `CodeText` shows them as code, and so do tooltips and a title card's notice. A message that asks the user to fix something says how, briefly.
- **A toast (`toasts` in `src/lib/toasts.svelte.ts`) says only** what the user asked for and was refused at once (an action's error, until closed), a problem in the background that shows nowhere else and blocks something (while it lasts, back when it fails again), or what the user must see at once for the app's safety (another browser's sign-in, until closed). A toast may end with a link to the page about it. Never one for what fails later: the state's dot says it, and the logs why. A button's or an icon's tooltip names it, never holds an error.
- **Buttons**: one with a label is always framed (filled when it is the main action); an icon alone is bare in the nav or a row, and bordered beside a field. A button's or a menu's icon is 16px, the nav's 20px.
- **Icons come from `src/lib/icons.ts`**, named by role, never from `~icons/*` at the call site.
- **`browsers` in `vite.config.ts`** (the build's `cssTarget` and Lightning CSS's targets) are the first versions with all the app uses (now anchor positioning): raise them with what needs newer. They keep `light-dark()` native too: Vite rewriting it would break the theme picked in the header. Lightning CSS runs in development too, so the dev server adds the build's prefixes: never write a prefix it adds.
- **The app's name comes from Go** (`internal/meta`), read by `vite.config.ts` at build time.

## Tests

- `just test`: Go unit tests, next to the code as `*_test.go`, and the front end's Vitest tests (`*.test.ts`). HTTP through `httptest`, files in `t.TempDir()`, the system through fakes. They pass on a fresh checkout with nothing built or running.
- `just test-vm`: NixOS VM tests (`runNixOSTest`), for what only a real system shows (D-Bus, polkit, rebuild). They run on a Linux machine with Nix and never touch it: through SSH the working tree is copied to a temporary folder there and removed after. A local flake sees only files git knows: `git add` new ones first.
- `just test-e2e`: the app in Chromium, WebKit and a phone's WebKit (Playwright), in `web/e2e/`, on `sysdeck -demo` with the data `e2e/data.ts` makes. Run at the end of a piece of work or after a large change, asked first. Every page a test opens fails it on an error in the console. The projects run at once against one server: each acts on and edits only its own containers (`owned()` in `fixtures.ts`), and what changes the whole server (the first password, a rebuild) runs on a server of the test's own (`server.ts`).

When a change needs a test, and which:

- A rule in Go or in `$lib` (parsing, shaping, formatting): a unit test beside the module.
- A new page, tab, editor or dialog: open it in `e2e/pages.spec.ts`.
- A layout change: a measured check in `e2e/layout.spec.ts` (sizes, positions, overflow), never a screenshot comparison. Every page there is held to the scale: cards' padding, measured to what shows (a frame, an icon, letters from their capitals to their baseline), controls' heights, text sizes with their line heights, no margin above or below.
- What only a finger does: `e2e/touch.spec.ts`, on the phone.
- A bug fixed: a test that fails without the fix, in whichever suite reaches it.
- When unsure whether a change needs one, say so and propose it.

**`web/e2e/data/` is the agent's sandbox**, for trying a change in the app (`just dev-test`): made-up data, never a copy of a real machine's, signed in with the password `e2e/data.ts` prints. A real machine is only ever read.

## Working rules

- **After a change, run the checks** and mention them only if one was skipped or fails in a way you can't fix.
- **Comment only when the why isn't obvious.** Brief, English, no session stories, no comparisons with other apps. If a comment doesn't change what the next reader does, cut it.
- **Conventional Commits.** Subject at most 72 chars, imperative, says what; the why goes in the body only when it isn't recorded elsewhere.
- **No em-dash, anywhere we write**: comments, docs, commit messages and UI.
- **When a new constraint or convention emerges, record it here**, and keep this file lean.

## Agent tooling

Canonical home `.agents/` (`skills/<name>/SKILL.md`, `agents/<name>.md`); `.claude/skills` and `.claude/agents` are symlinks to it. Third-party skills are tracked in `skills-lock.json`: run `pnpm dlx skills update` every so often. MCP servers are in `.mcp.json`. Reload the client after editing any of these.
