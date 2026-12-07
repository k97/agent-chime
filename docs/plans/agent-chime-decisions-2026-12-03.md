# Agent Chime: v1 decisions (2026-12-03)

Agent Chime is the working name for a public fork of Agent Notifications that adds a
desktop settings app for macOS and Windows. This records the scoping interview. The
implementation plan comes after the codebase analysis.

## Decisions

| # | Topic | Decision |
| --- | --- | --- |
| 1 | Configuration model | Settings per event, with optional per-agent overrides |
| 2 | OS integration | System sounds, button to open OS notification settings, follow Focus / Do Not Disturb |
| 3 | App location and stack | New folder in the fork, built with Wails (Go backend, web UI) |
| 4 | Audience | Public downloads in v1 |
| 5 | Engine | Our forked engine, released by us |
| 6 | Agents | All seven: Claude Code, Codex, OpenCode, Gemini CLI, Cursor CLI, Qoder, Pi |
| 7 | v1 extras | Setup and updates, sound library and import, noise controls, webhooks, per-session quiet over MCP |
| 8 | Quiet levels | Sound off; quiet (done and review alerts stop, questions, permissions and errors still alert); mute all |
| 9 | New sessions | Default level is chosen in the app; "notify" out of the box |
| 10 | App shell | Normal window with a Sessions page; no menu bar or tray icon |
| 11 | Bundled sounds | CC0 and CC-BY only, with credits screen and a license record per file |
| 12 | Identity | Own name and download channel; same plugin IDs and settings file, so it replaces the original |
| 13 | Signing | Apple Developer membership available; no Windows signing yet |
| 14 | Windows testing | CI only |
| 15 | Order | M1 settings, sounds, preview. M2 per-session quiet and Sessions page. M3 sound library, noise, webhooks, setup. M4 engine releases, signing, Windows Do Not Disturb, public download |
| 16 | Name | Agent Chime (working name; no trademark or domain check done) |
| 17 | Quiet by chat | All seven agents |

## Consequences

- Windows ships unsigned and not verified on a real machine, so it should be labelled beta.
- macOS Focus already applies to native notifications, custom sounds included
  ([Do Not Disturb](../DO_NOT_DISTURB.md)). New Do Not Disturb work is Windows only.
- `config edit` rejects `/agents/...`, so per-agent overrides need a new write path.
- `config inspect` omits free-form sound paths, so the app reads settings through `internal/config`.
- OpenCode, Gemini CLI and Cursor CLI only play the OS default cue. Their sound pickers
  are limited to that unless we extend the engine.
- Per-session quiet for all seven is unproven. In the MCP server only Codex calls carry a
  session ID, and setup installs that server for Claude, Codex and Cursor only. Each agent
  needs a proof. One that is not feasible gets a TODO below and does not block the
  milestone; it keeps a Sessions page switch where its events carry a session ID.
- Our own releases mean our own installer URL, release channels and update path, since the
  same plugin IDs would otherwise keep pulling the original builds.
- GPL-3.0-or-later applies. Public binaries need published source.

## Assumptions to confirm in plan review

These were not asked directly.

- ~~We publish no Linux builds in v1.~~ Replaced at plan review: unsigned Linux builds ship.
- Webhooks follow the desktop under "quiet", and are silenced under "mute all".
- The app has no self-update in v1.

## Findings since the interview (from reading code, nothing compiled)

- "No Linux builds" does not work as assumed: the release channel file needs all five
  OS/arch rows.
- Wails needs a Go 1.26 toolchain.
- Per-session quiet looks feasible for Codex, Claude Code and Pi. OpenCode, Gemini CLI,
  Qoder and Cursor CLI each need a spike.
- Cursor's MCP server appears unable to start today.
- The public installer would reject an existing original Claude install as a custom
  marketplace.
- No license record was found for the five bundled MP3s.
- OpenCode keeps its own settings file; Pi and Cursor use a path recorded at setup.

## Plan review answers (2026-12-03)

The full list is in section 1 of [the plan](agent-chime-plan-2026-12-03.md). The ones
that change decisions above:

- Linux: we do publish unsigned Linux builds.
- Chat may set all four quiet levels, including mute all.
- Milestone 1 covers Claude Code and Codex; app screens for the other five are a TODO.

## Baseline (2026-12-03, Go 1.27.4, untouched code at c3fc2436, isolated environment)

`go test ./internal/config/... ./internal/sounds/... ./cmd/claude-notifications/...` passed.
No pre-existing failures. Other packages were not run.

## TODO later

- Quiet by chat for any agent whose proof fails.
- App screens for Pi, Qoder, OpenCode, Gemini CLI and Cursor CLI.

## Not in v1

Named profiles, per-folder defaults, custom on-screen popups, menu bar or tray icon,
Windows code signing, contributing changes back upstream.

## Prerequisites

- Go 1.25.8 and Wails are not installed on the development Mac.
- The clone's `origin` is the original repository. Creating the GitHub fork is a separate,
  confirmed step. Nothing is pushed to the original.
