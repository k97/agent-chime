---
name: adding-an-agent-to-agent-chime
description: Use when adding a coding agent to Agent Chime's picker, Set up, Remove, Uninstall or sound tabs, when planning or reviewing such a change, or when a new agent ID behaves like OpenCode or is never removed.
---

# Adding an agent to Agent Chime

## Overview

The desktop code keys everything on agent ID strings (`"codex"`, `"opencode"`, `"gemini"`, `"claude"`). Logic switches **fall through to a default** and tables **skip a missing ID**, so a half-added agent compiles, passes its own tests and quietly does the wrong thing. Grep every switch and table for an existing agent's ID (`gemini` is the closest model) and decide each one.

Two rules that are easy to lose:
- **Claude Code is always removed last** (Remove and Uninstall): the others may run from its engine. Put the new ID before `"claude"` in `uninstallRemoveOrder`.
- **Hooks inherit the agent's environment, including `CLAUDE_*`.** Nothing may choose the agent, root or binding from an environment variable.

## Switches that default silently (decide each)

| Place | Default for an unknown ID |
|---|---|
| `engineSetup` (`app.go`) | OpenCode's Set up and Remove |
| `LoadCues` / `SaveCues` (`observer.go`) | OpenCode's settings |
| `engine.AgentDir` | `~/.<agent>`, and `Found` (which makes the picker row tickable) is `isDir` of it. Use a folder a fresh install of the agent is verified to create. |
| `originalInstalled` (`bundle.go`) | skips the consumer; with only the new consumer, Agent Chime's own install reads as **the original's** |
| `setup.ClaudeEngineRefusal` | ignores the new consumer's engine inside Claude Code's cache |

## Tables that skip a missing ID

- Go: `setupAgents`, `consumerIDs` (`app.go`); `uninstallRemoveOrder` (`uninstall.go`: missing means Uninstall never removes it); `sessionAgents`; `agentNames` (diagnostics); `forgettable` (`settings/forget.go`: Remove would keep its sound choices); `cueEvents` (`settings/cue.go`); `everyAgent`/`notPi` in `settings/delivery.go` (only if the agent gets a Delivery tab; observed agents such as Gemini CLI do not); a per-agent block in `engine.Observers` for an observed agent.
- Script: `build/darwin/uninstall.sh`, both the removal step and the `LEFT` line used when the original is here.
- Frontend: `supported` (`picker.ts`), `agents`, `agentIcons` and `observed` (`sounds.ts`), `names` (`setup.ts`), `cuerows.ts` (with a doc link), `deliveryrows.ts` copy, `mcpinfo.ts`, `icons.ts` (official mark only).
- A `settings/<agent>.go` for its switches when `LoadCues` gets a case.
- Tests with hard-coded agent loops (`app_test.go`, `checks/picker.check.ts`).

## Engine side (the original's code; keep Gemini's behaviour unchanged)

- **The hook command prints `{}` and exits 0 even when the binary is gone**: wrap the quoted argv as Gemini's observer hooks are. A failed Remove or an Uninstall leaves the hook while the binary goes to the Trash.
- Quote each argument: the control root is under `Application Support` (a space).
- Create the agent's cache and spool folders at install, or every alert is dropped.
- A `setup-<agent>` command (`install`, `remove`) in `cmd/claude-notifications`, called from new `setup.<Agent>`/`Remove<Agent>` in `desktop/setup/engine.go`. It must parse every flag `install()` passes (`--binary`, `--desktop`, `--native-app`, `--control-root`, `--home`, first-time `--runtime-root`) plus any `folder(...)` flag you add, such as Gemini's `--gemini-home`. An unknown flag exits 2 only when that variable is set, so the desktop test passes while real setup fails.
- A consumer ID and desktop identity in `internal/desktopinstall` (`identity.go`, `identity_native.go`), used by `consumerIDs` and the consumer lists in `bundle.go` (`originalInstalled`, `newerRecorded`).
- A `docs/<agent>-notifications.md` page, which `cuerows.ts` links to.
- Another tool's key in the same config file stays byte for byte; compare digests canonically.

## Before calling it done

- A test per silent default above, asserting the new ID does **not** reach OpenCode's path.
- Uninstall order test includes the new ID.
- A real capture of the agent's hook payload in a separate macOS user or throwaway profile, with the agent's config backed up and restored.
- README agent list and `desktop/CHANGELOG.md` `[Unreleased]`; nothing documented as shipped before it is.
