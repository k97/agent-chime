# Agent Chime: moving the engine out of Codex's install folder

Status: not built. Agent Chime 0.1.0-alpha.8 fixes new installs only. This note
records how a later version could move older installs.

## The problem

Every install has a record of what it set up: the ownership file in the shared
control folder. The record names one runtime root, the folder that Gemini CLI,
Antigravity and OpenCode run the engine from. The first setup that commits
names it, and it never changes after that (`internal/installruntime/transaction.go`, the
`next.RuntimeRoot == ""` check).

Agent Chime 0.1.0-alpha.3 through alpha.7 set Codex up first. Codex's commit
named its own install folder (`claude-notifications-go` inside the Codex home),
so the other three agents run the engine from there. If anything outside
Agent Chime deletes or replaces that folder, their hooks fail silently.

From alpha.8, setup names `runtime` inside the control folder before Codex's
first commit. Records written by older versions keep the Codex folder:

- Set up and Apply reuse the recorded root.
- The engine refuses a different `--runtime-root`, and it refuses to move a
  consumer to a new root.
- When the last agent is removed, the record keeps its root. The kernel clears
  the root only when it is a Claude plugin cache folder (`transaction.go`, the
  `versionedClaudeCacheRoot` reset).

## Detecting an affected install

Read the record without changing it. An install is affected when all of these
hold:

- The record is Agent Chime's, not the original's. Use the same check
  `originalInstalled` already makes: the helper's bundle identifier, else the
  engine probe.
- The record has a runtime root. That root is a Codex consumer's root, meaning
  the record has a `codex:` consumer whose `RuntimeRoot` equals it, or the
  root's folder name is `codexcommand.InstallDirName`.
- At least one of the OpenCode, Gemini CLI or Antigravity consumers has a first
  command inside that root.

A record with Codex alone is not at risk: Codex's hooks find the engine beside
themselves. It still benefits from moving before another agent is added.

## Update path (first choice)

This path needs a kernel change to `internal/` (about half a day):

- Widen the empty-record reset in `transaction.go` so that it also clears a
  root inside a Codex install folder, not only a Claude cache folder.
- Add a kernel test for the reset.

This diverges `internal/` from the original engine, which commit cd4be9ca had
put back to upstream.

Agent Chime has no "first launch after update" hook today. It needs one, for
example the last version that ran, kept in the app's own preferences.

On the first launch after an in-app update, when detection finds an affected
install:

1. Show what will happen and ask. Nothing moves without confirmation. Cancel
   means ask again on the next update, not on every launch.
2. Copy the settings file and the policy file aside, inside the control folder.
3. Remove OpenCode, Gemini CLI, Antigravity and then Codex. Use the setup
   package's removals directly, not `App.Remove`: `App.Remove` also clears each
   agent's own sound and routing choices.
4. The record is now empty, so the widened reset clears its root.
5. Set the same agents up again. The alpha.8 preparation step names the shared
   `runtime` folder first.
6. Compare the settings file with the copy. Restore it if anything differs.
7. If a step fails, stop. Name the agents that are not set up, and leave Set up
   in Preferences to finish the job.

Notifications from these agents stop for the few seconds this takes. Each
agent is set up again, so the next steps match a first setup: the other agents
need a restart, and Codex may ask to trust its hooks again.

## Reinstall path (works today, no code)

1. Uninstall Agent Chime in Preferences.
2. Install the new version.
3. Set the agents up again.

Uninstall moves the whole control folder to the Trash, so the new install starts
with an empty record. It does not help when the original claude-notifications is
installed: the uninstaller then keeps the control folder, and its record.

### What happens to the settings file

The settings file (`config.json`) and the record share one control folder.
These findings come from reading the code; nothing was run.

- **The engine's last-agent removal leaves `config.json` alone.** On the final
  removal the kernel deletes only the files the record owns, meaning the
  runtime copies. The control folder's own state is never on that list
  (`transaction.go`, the "Last-consumer cleanup" comment). It rewrites the
  policy file (`agent-notifications.json`) with notifications turned off.
- **Agent Chime's Remove edits `config.json`.** After the engine's removal,
  `App.Remove` deletes that agent's own profile from the file
  (`settings.Forget`). For OpenCode it clears the managed sound choices in the
  policy file instead. Shared settings stay. So "remove every agent in the app"
  keeps shared settings but loses each agent's own sound and routing choices.
- **Uninstall loses `config.json`.** Uninstall first runs Remove for each agent,
  as above. Then the uninstaller moves the whole control folder, settings file
  included, to the Trash (`desktop/build/darwin/uninstall.sh`, `trash_paths`).
  Copying `config.json` before Uninstall keeps every choice, including each
  agent's own, and it can be put back after setting up again. The
  0.1.0-alpha.8 changelog says this.

## Live move (not first choice)

Move each consumer to the new root while it stays registered, with no removal.
Estimate: 2 to 4 days, high risk. It needs:

- A guarded kernel mode that re-points the record's root while consumers are
  live. Today relocation is refused, except between Claude plugin cache
  versions.
- A move for each of OpenCode, Gemini CLI and Antigravity, each with its own
  registration and revocation rules.
- App orchestration that rolls back when one agent fails partway.

It avoids the short gap in notifications and the repeat trust prompt. It is
not the first choice: it is the largest divergence from upstream and the
hardest part to test. A failure there can leave the record in recovery rather
than just leaving an agent not set up.

## Trigger

Build the update path before the first release that has real users on installs
made by 0.1.0-alpha.3 through alpha.7.
