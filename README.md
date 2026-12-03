# Agent Chime

Agent Chime is a desktop settings app for coding-agent notifications on macOS
and Windows. Pick which events notify you, what they sound like and how loud
they are, without editing a config file.

**Status: in development.** There is no release or installer yet. The app lives
on the [`agent-chime/m1`](https://github.com/k97/agent-chime/tree/agent-chime/m1)
branch, in the `desktop/` folder.

## What the app does so far

- Settings per notification event, with separate overrides for Claude Code and
  Codex
- Turn notifications and sounds on or off, set the volume, edit titles
- Choose a sound for each event and preview it
- Send a test notification (on macOS this needs the notifier helper installed)
- Show the state of each engine install

The notification engine in this repository also supports other agents.
OpenCode and Cursor CLI get their own tabs of switches when set up. A Sessions
page and, for some agents, a chat tool set how loud a single session is. For
Gemini CLI and Qoder, quieting from chat needs setup run with `--chat-quiet`; an
existing install that already has it keeps it. Quiet, from chat and from the
app's Sessions page, is supported only with the default control root. Quieting
from chat has not yet been tried with real agents.

macOS builds and Windows builds are checked in CI. The app has not yet been
tested on a physical Windows machine.

## Build from source

You need Go 1.26.0 or later, Node.js `^20.19.0` or `>=22.12.0` with npm, and the
Wails 3.1.0 CLI:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
export PATH="$PATH:$(go env GOPATH)/bin"
```

Then:

```bash
git clone --branch agent-chime/m1 https://github.com/k97/agent-chime.git
cd agent-chime/desktop
wails3 task common:build:frontend   # npm install, bindings, frontend/dist
wails3 build                        # writes bin/agent-chime (.exe on Windows)
./bin/agent-chime
```

> **Warning:** the app edits the notification settings of the engine installed
> for your user account. A development build changes your real settings, plays
> real sounds and sends real notifications.

To run the tests, build first (the Go build embeds the frontend), then run
`go test ./...` in `desktop/` under a throwaway home folder.

## Credits and license

Agent Chime is built on
[agent-notifications](https://github.com/777genius/agent-notifications) by
777genius, which provides the notification engine. Engine documentation is in
[`docs/`](docs/), including the inherited
[platform release channels](docs/PLATFORM_RELEASE_CHANNELS.md).

GPL-3.0-or-later. See [LICENSE](LICENSE) and
[third-party notices](internal/thirdpartynotices/THIRD_PARTY_NOTICES.txt).

Icons: [Solar](https://icon-sets.iconify.design/solar/) by 480 Design,
CC BY 4.0.

Extra sound packs and their licences are listed in
[sounds/packs/CREDITS.md](sounds/packs/CREDITS.md).
