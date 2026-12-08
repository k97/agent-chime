# Agent Chime

Agent Chime (a working name) is a desktop app for the notification engine in
this repository. On macOS it sets up Codex, OpenCode, Gemini CLI, Antigravity and
Claude Code from the engine inside the app: you choose them on first launch, and can
set them up again or remove them later under **Preferences > Agents**. Remove
takes Agent Chime's hooks out of that agent and forgets the agent's sound choices
and its session list; other agents keep theirs. Next to the original installation,
Claude Code's are kept, because the two share them. After Set up, Codex asks you to
trust the Agent Chime hooks: open `/hooks` in Codex. Setting up can make macOS ask
for Screen Recording for the notification helper; without it, notifications still
show. Claude
Code is set up the way the original installs it, through `claude plugin` and
Agent Chime's marketplace `agent-chime`, so it needs the network and Claude
Code's own `claude` command. When the original agent-notifications installation
is on the Mac, Agent Chime leaves its whole setup as it is and does not set up
or remove any agent; the one exception is that it can still remove its own
Claude Code plugin and marketplace. The app edits the
engine's notification settings (Sounds, and Routing for when and where they
are sent), previews sounds, sends a test notification and shows the state of
each engine install. OpenCode, Cursor CLI, Gemini CLI and Antigravity, when set up, get
their own tabs of switches; they play only the system sound. With only those
set up, the All tab still edits sounds, but Play and Send test need a Claude
Code or Codex engine.

Some settings have no control in the app and are changed in the settings file:
notification templates, the session label, the app icon, the terminal to focus,
Zellij focus, judge mode, webhook headers and payload fields, retries, the rate
limit and circuit breaker, per-agent webhooks, and `debug.benchmark`.
**Preferences > Settings file > Open** opens the file in a text editor (on
Linux, the default app for JSON files), and so does **Open settings file** on
Routing. Opening changes nothing and never creates the file: Sounds or
Routing creates it the first time it is opened, and until then there is none.

## Prerequisites

- Go 1.26.0 or later (see `go.mod` in this folder)
- Node.js `^20.19.0` or `>=22.12.0`, with npm (CI uses Node 24)
- Wails CLI 3.1.0:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
export PATH="$PATH:$(go env GOPATH)/bin"
```

## Throwaway profile

Never test or run a development build against your real profile. On macOS or
Linux, define this in a bash or zsh shell; it runs one command with a fresh,
empty home folder. It has not been tried on Windows.

```bash
throwaway() {
  local T="$(mktemp -d)"
  env -u AGENT_NOTIFICATIONS_CONFIG -u AGENT_CHIME_CLAUDE_ROOT \
    HOME="$T" USERPROFILE="$T" APPDATA="$T/appdata" LOCALAPPDATA="$T/local" \
    XDG_CONFIG_HOME="$T/config" XDG_CACHE_HOME="$T/cache" \
    XDG_DATA_HOME="$T/data" XDG_STATE_HOME="$T/state" \
    CLAUDE_CONFIG_DIR="$T/claude" CLAUDE_HOME="$T/claude" CODEX_HOME="$T/codex" \
    GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)" \
    "$@"
}
```

The empty profile has no engine installed. To give it a Claude Code engine, run
`throwaway env AGENT_CHIME_CLAUDE_ROOT=/path/to/test/engine ./bin/agent-chime`,
where that folder holds `bin/claude-notifications`
(`claude-notifications-windows-amd64.exe` on Windows). Never point it at your
real install.

The profile only redirects files. With an engine configured, playing a sound
and sending a test notification really happen on your machine, and the button
for system notification settings opens the real ones.

## Build and test

Run from this folder. Build the frontend first: the Go build embeds
`frontend/dist`, so `go test` fails without it.

```bash
wails3 task common:build:frontend   # npm install, bindings, frontend/dist
throwaway go test ./...
(cd frontend && for f in checks/*.check.ts; do node "$f" || exit 1; done)   # Node 23.6+
wails3 build                        # writes bin/agent-chime (.exe on Windows)
```

To open the app:

```bash
throwaway ./bin/agent-chime
```

## Antigravity

Agent Chime sets up Antigravity CLI (`agy`) under **Preferences > Agents**.

- It alerts only when a task finishes: nothing on cancel or failure.
- The hook lives in `~/.gemini/config/hooks.json`, beside other tools' entries.
  `agy` keeps its own state in `~/.gemini/antigravity-cli`, and the Antigravity
  desktop app in `~/.gemini/antigravity`; neither is touched.
- Remove takes out only Agent Chime's entry. It leaves `hooks.json.lock` and the
  folder in place.
- Antigravity plays only the system sound, so it has a tab of switches like
  Gemini CLI's.

## Remove Agent Chime from Claude Code by hand

**Preferences > Agents > Remove** does this for you. To do it from a terminal,
run these in order. `<version>` is the folder under
`~/.claude/plugins/cache/agent-chime/claude-notifications-go/` that holds
`bin/claude-notifications`. If there are two version folders, use the one with
the higher version number.

```bash
~/.claude/plugins/cache/agent-chime/claude-notifications-go/<version>/bin/claude-notifications \
  internal-install-runtime --remove --consumer claude-hooks \
  --target ~/.claude/plugins/cache/agent-chime/claude-notifications-go/<version>/bin
claude plugin uninstall claude-notifications-go@agent-chime
claude plugin marketplace remove agent-chime
```

The first command takes Claude Code out of the shared record of installed
engines, so the other agents keep working after Claude Code deletes the plugin
folder. The other two leave the original's plugin, if any, as it is. Your
notification settings are kept, including Claude Code's sound choices, which
Remove in the app forgets.

## Uninstall

**Preferences > Danger > Uninstall Agent Chime…** asks first, then removes Agent
Chime from every agent (Codex, OpenCode, Gemini CLI and Antigravity, then Claude Code),
forgets its settings and sessions, and moves the app and its folders to the
Trash. The app quits and `uninstall.sh`, which is inside the app at
`Contents/Resources`, finishes the job. Its output is in
`~/Library/Caches/agent-chime-uninstall.log`. The button is macOS only.

Each release also publishes the script as `agent-chime-uninstall.sh`, for when
the app is already gone or will not start. Run `bash agent-chime-uninstall.sh --help`
to see its options.

If the original installation is also here, Uninstall removes only Agent Chime's
own pieces: the app, its folders, and its Claude Code plugin and marketplace. It
leaves the shared folder, the notification helper and every other agent's hooks,
and says what it left.

Without the original, Uninstall also moves Agent Chime's Codex install copy
(`~/.codex/claude-notifications-go`) to the Trash. A copy that is the original's
stays, and Uninstall lists it as left, with a note to remove it yourself if it
is Agent Chime's.

With an older engine that cannot remove Codex's hooks, Uninstall skips Codex and
tells you to open `/hooks` in Codex and remove the Agent Chime entries.

## Privacy

Published releases count how many people use Agent Chime. Each time the app starts, it
sends one `app_launch` event to Google Analytics with the app version, the operating
system (macOS, Windows or Linux) and a random ID made by the app. It never sends file
paths, folder or project names, titles, agent output, usernames or e-mail addresses, and
it asks Google not to use the data for ads (`ad_user_data` and `ad_personalization`
denied). Google receives your IP address with the request, as with any web request;
Google says Analytics does not log or store IP addresses of EU, UK or Swiss users.

- Counting is on by default, from the first start.
- Turn it off any time in **Preferences > Privacy > Send usage counts**. Off stops sending
  and deletes the random ID. The choice and the ID are kept in `agent-chime/usage.json` in
  your user config folder (`~/Library/Application Support` on macOS, `%AppData%` on Windows).
- Development builds, test runs, CI and throwaway profiles send nothing: only a release
  build that has the analytics secret (`GA_API_SECRET`, see below) sends, and only when
  its home folder is not a temporary one and `CI` and `AGENT_CHIME_CLAUDE_ROOT` are unset.
  The code is in `usage.go`.

## License

GPL-3.0-or-later; see [`LICENSE`](../LICENSE).

Icons: Solar by 480 Design, CC BY 4.0. Details in
[`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).

## Releases and updates

Release builds update themselves with the Wails updater: **About > Check for updates**
reads `manifest.json` from the latest GitHub release and installs a file only if it is
signed with the key pinned in `update.go`. Development builds never update themselves.

Set up once:

1. Make a signing key outside the repository and back it up:
   `wails3 updater genkey -out ~/.agent-chime-release/updater.key`
2. Paste the contents of `updater.key.pub` into `updatePublicKey` in `update.go`.
3. Add these repository secrets: `UPDATER_PRIVATE_KEY` (the contents of `updater.key`),
   `MACOS_CERTIFICATE_P12` (base64), `MACOS_CERTIFICATE_PASSWORD`, `MACOS_SIGN_IDENTITY`
   (a Developer ID Application identity), `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD`.
   Optionally `GA_API_SECRET`: a Measurement Protocol API secret of the Google Analytics web
   stream for usage counts (see Privacy). Without it releases send nothing. It ends up in
   the shipped app, where anyone can read it; rotate it if the counts fill with junk.

Before shipping, push the commit to a `chime-dryrun/<name>` branch: the workflow builds,
signs and notarizes the same disk image as a workflow artifact and publishes nothing.

To ship: set the version in `version.go`, `build/config.yml`, `build/darwin/Info.plist`
and `frontend/src/about.ts` (a test keeps them equal), then push a `chime-v<version>`
tag. The workflow builds a draft release with a disk image to install from and the zip
and manifest the updater reads; publishing it ships the update. Do not mark it as a
pre-release: the updater only sees the latest full release.
