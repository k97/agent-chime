<div align="center">

# Agent Chime

**Notification settings for coding agents, without editing a config file.**

Your coding agent finishes a task, asks a question or hits a limit while you are
looking somewhere else. Agent Chime is a desktop app for macOS and Windows where
you pick which of those events notify you, what they sound like and how loud
they are.

*Early alpha: [download the latest release for macOS](https://github.com/k97/agent-chime/releases/latest).
On macOS it sets up notifications for Codex, OpenCode, Gemini CLI and Claude Code.*

<img src="docs/assets/agent-chime-sounds.png" width="800" alt="Agent Chime's Sounds screen: switches for notifications and sound, a volume slider, and a list of events such as task complete, question and permission request, each with a sound menu, a play button and an on switch.">

</div>

---

## Table of Contents

- [Features](#features)
- [Download](#download)
- [Requirements](#requirements)
- [Quick Start](#quick-start)
- [How It Works](#how-it-works)
- [Project Structure](#project-structure)
- [Testing](#testing)
- [Status and Roadmap](#status-and-roadmap)
- [Credits and License](#credits-and-license)

---

## Features

It has screens for Claude Code and Codex, and for OpenCode, Gemini CLI, Cursor
CLI, Pi and Qoder setups.

### Set up

- **On first launch,** tick the agents you use and press Set up. On macOS the app
  sets up Codex, OpenCode, Gemini CLI and Claude Code from the engine inside it.
- **Claude Code** is set up as a Claude Code plugin from Agent Chime's
  marketplace, so it needs the network and Claude Code's `claude` command.
- **Already using agent-notifications?** The app leaves that setup as it is and
  does not set up or remove any agent.

### Sounds

- **Per-event control.** Turn each event on or off, choose its sound and edit its
  title. Events include task complete, question, permission request, session
  limit and API errors. Claude Code also has review ready and plan ready.
- **Per-agent overrides.** Change settings for all agents, or override them for
  Claude Code or Codex and return to the default later. An agent gets its own tab
  once its engine is installed.
- **Master controls.** Switch notifications or sound off, or set the volume.
  These switches do not affect webhooks.
- **Sound picker.** Choose from the listed sounds or your own audio file, and
  preview it.
- **Send test.** Send a test notification for a single event.

### Sessions

- Set how loud each session is and the default level, and see the MCP server's
  connection details and tools.

### Delivery

- Choose when and where notifications are sent, including webhooks.

### Preferences

- Choose which agents are set up, set them up again, or remove them.
- Open the system notification settings.
- Copy diagnostics, report a bug or request a feature.

## Download

Get the `.dmg` for macOS (Apple silicon and Intel; macOS 12 is the declared
minimum) from the [latest release](https://github.com/k97/agent-chime/releases/latest),
open it and drag **Agent Chime** to Applications. There is no Windows download
yet.

The app contains the notification engine and the macOS notifier helper, so it
needs no other install. Open it and choose your agents.

> [!WARNING]
> The app works on the real settings of your user account. Set up changes your
> agents' configuration, opening the app creates the shared settings file if it
> is missing, and saving changes how your agents notify you.

## Requirements

- macOS or Windows.
- To build from source: Go 1.26.0 or later.
- Node.js `^20.19.0` or `>=22.12.0`, with npm.
- Wails CLI 3.1.0.
- To play sounds and send tests, Claude Code or Codex set up. Without one you
  can still edit settings.
- Set up is macOS only for now.

## Quick Start

> [!WARNING]
> The app edits the notification settings of the engine installed for your user
> account. A development build changes your real settings, plays real sounds and
> sends real notifications. To try it against an empty profile instead, see the
> [throwaway profile](desktop/README.md#throwaway-profile)
> instructions (macOS and Linux shells; not tried on Windows).

Install the Wails CLI:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
export PATH="$PATH:$(go env GOPATH)/bin"
```

Then clone, build and open the app:

```bash
git clone https://github.com/k97/agent-chime.git
cd agent-chime/desktop
wails3 task common:build:frontend   # npm install, bindings, frontend/dist
wails3 build                        # writes bin/agent-chime (.exe on Windows)
./bin/agent-chime
```

## How It Works

The app is a settings screen. The notification engine does the notifying.

```mermaid
flowchart LR
    App["Agent Chime"] -->|reads and saves| Settings["Shared settings file"]
    App -->|sets up| Agents
    App -->|plays sounds, sends tests| Engine["Notification engine"]
    Agents["Claude Code / Codex"] -->|events| Engine
    Settings --> Engine
```

- The app looks for an installed engine for each agent.
- Settings are saved to the file the engine reads. If that file changes outside
  the app, a conflicting save is not applied: the app reloads the file and tells
  you.
- The window is built with [Wails](https://wails.io): Go behind a TypeScript
  frontend.

## Project Structure

| Path | Contents |
| --- | --- |
| `desktop/` | The desktop app |
| `desktop/engine/` | Finds and runs the installed engines |
| `desktop/setup/` | Sets up and removes agents |
| `desktop/settings/` | Reads and saves notification settings |
| `desktop/frontend/` | The user interface |
| `cmd/`, `internal/` | The notification engine |
| `sounds/` | Bundled sounds |
| `docs/` | Engine documentation |

The engine documentation also covers agents that have no app screens yet. Version
numbers in its [platform release channels](docs/PLATFORM_RELEASE_CHANNELS.md)
are not Agent Chime releases.

## Testing

Build the frontend first, because the Go build embeds it. Then run
`go test ./...` in `desktop/` under a throwaway home folder, as described in the
[app README](desktop/README.md#build-and-test).

CI builds and tests the desktop app on macOS and Windows.

## Status and Roadmap

Agent Chime is in alpha. The app has not been tested on a physical Windows
machine, in-app updating has not been tried end to end, and quieting a session
from chat has not been tried with real agents.

Not released yet:

- Set up on Windows, and a Windows download

## Credits and License

Agent Chime is by Karthik Rajendran, Happy Machines Company.

It is licensed under GPL-3.0-or-later (see [LICENSE](LICENSE)) and built on
https://github.com/777genius/agent-notifications by 777genius.

Third-party credits:
[icons and logos](desktop/THIRD_PARTY_NOTICES.md)
and [sounds](sounds/packs/CREDITS.md).
