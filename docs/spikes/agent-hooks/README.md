# Agent hook spikes: Grok (S1) and Antigravity (S2)

Capture kit for plan Tasks 10 and 11 in `docs/plans/agent-chime-agents-plan-2026-12-03.md`. The owner runs it by hand; nothing here installs itself.

| File | What it is |
|---|---|
| `capture.sh <outdir> <label> [reply]` | Saves a hook's stdin to `<outdir>/<label>.<pid>.<epoch>.json` (mode 600) and the names, not values, of `GROK_*`, `CLAUDE_*` and `GEMINI_*` variables to the matching `.env-names` file. Prints `reply` if given. Always exits 0. |
| `capture_test.sh` | Self-check; writes only to a temp folder. |
| `grok.hooks.json` | `Stop`, `StopFailure`, `StopCancelled`, `Notification`. |
| `antigravity.hooks.json` | `Stop` only. The A5 probe is a separate block below. |

Hook formats follow the vendor docs as read on 3 Dec 2026 ([Grok](https://github.com/xai-org/grok-build/blob/main/crates/codegen/xai-grok-pager/docs/user-guide/10-hooks.md), [Antigravity](https://antigravity.google/docs/hooks/)). None has been run against a real agent; that is what the spikes do.

## Before either spike

- Payloads hold message text. Keep them outside every git repository, copy only redacted fixtures into the repo (no message text, user names, email addresses, paths or IDs), then delete the folder.
- These steps change real agent settings. Load the `principal-engineering` skill and back up each file before you touch it.
- `capture.sh` saves nothing if the folder is missing or inside a git work tree. It says why on stderr, which an agent may not show, so run the smoke test.

From the repository root, in one terminal (bash or zsh):

```sh
KIT=$(pwd -P)/docs/spikes/agent-hooks   # the hooks point here: keep this checkout until cleanup
sh "$KIT/capture_test.sh"               # expect PASS
OUT=$(mktemp -d); echo "$OUT"
printf '{}' | sh "$KIT/capture.sh" "$OUT" smoke; ls "$OUT"   # expect smoke.*.json and smoke.*.env-names
# fill <file>: print a hook file with the real paths in place of the placeholders
fill() { sed -e "s|/ABSOLUTE/PATH/TO/capture.sh|$KIT/capture.sh|g" -e "s|/ABSOLUTE/PATH/TO/captures|$OUT|g" "$1"; }
```

The paths must not contain `'`, `"`, `|`, `&`, `\` or `$`.

## S1: Grok (owner, time box 2 hours)

| # | Question | Pass |
|---|---|---|
| P1 | The target is ruled (agents plan, decision 2): the unified `grok` 2.x terminal CLI with its own `~/.grok/hooks/*.json`. The Cursor `stop` hook stays for legacy users; the desktop Agents Window is deferred. Is the installed `grok` that CLI? | `grok --version` shows 2.x, recorded |
| P2 | With nothing new installed but the Claude plugin and Cursor stop hook, what alerts does one turn in the unified `grok` CLI raise? | Count, titles and which route recorded. Any alert here is a bug to schedule |
| P3 | Does a global `~/.grok/hooks/agent-chime.json` load with no trust prompt? | Yes |
| P4 | `Stop` capture: exactly one per finished turn, with `sessionId` and an event name; a hook that exits 0 with no output neither blocks nor changes the turn | All true |
| P5 | `Notification` `permission_prompt` fires for a real permission request | True |
| P6 | `StopFailure` and `StopCancelled` payloads captured | At least recorded; absence is not a fail |
| P7 | Do compatibility-loaded Claude and Cursor hooks see `GROK_HOOK_EVENT`? Does `GROK_HOME` move the hooks folder? | Answered |

**PASS:** P1, P3, P4, P5. **Partial:** P5 fails, ship done and error only. **FAIL:** P3 or P4 fails; write down why, keep only the fix for P2.

### Steps

1. **P1.** Run `grok --version` and record the output. Anything but 2.x is not the ruled target: stop and note it. The 2.x hook format is not confirmed; if P3 shows that `grok.hooks.json` does not load, capture through the Cursor entry in step 6 instead.
2. **P2, before installing anything.** Run one turn in `grok`. Count the alerts, note each title and which route (Claude plugin or Cursor hook) raised it.
3. **Install (P3).** This refuses to overwrite an existing file, and leaves a marker in `$OUT` only when it created the file, so cleanup never removes one of yours. Start `grok`, note any trust prompt, and open `/hooks` to see what loaded.

   ```sh
   mkdir -p ~/.grok/hooks
   (set -o noclobber; fill "$KIT/grok.hooks.json" > ~/.grok/hooks/agent-chime.json) && touch "$OUT/created-grok-hook"
   ```

4. **P4, P5.** Finish one plain turn: `ls "$OUT"/grok-stop.*.json` should show exactly one new file, and the turn should end normally. Read it for `sessionId` and an event name. Then ask for something that needs permission and look for `permission_prompt` in a `grok-notification.*.json`.
5. **P6.** Cancel a turn part way. Provoke a failure, for example by dropping the network mid-turn. Look for `grok-stop-cancelled.*` and `grok-stop-failure.*`.
6. **P7, compatibility hooks.** Back up `~/.claude/settings.json` and `~/.cursor/hooks.json`. Add one entry to each, next to what is there; do not replace anything. Print the two command strings with:

   ```sh
   for l in claude-compat cursor-compat; do echo "sh '$KIT/capture.sh' '$OUT' $l"; done
   ```

   In `~/.claude/settings.json`, append to `hooks.Stop`:

   ```json
   { "hooks": [ { "type": "command", "command": "<claude-compat command>", "timeout": 10 } ] }
   ```

   In `~/.cursor/hooks.json` (`"version": 1`), append to `hooks.stop`:

   ```json
   { "command": "<cursor-compat command>", "timeout": 10 }
   ```

   Run one `grok` turn and look for `GROK_HOOK_EVENT` in `claude-compat.*.env-names` and `cursor-compat.*.env-names`. Claude Code and Cursor run these entries too, so keep their other sessions idle. Restore both backups as soon as you are done.
7. **P7, `GROK_HOME`.** Files labelled `grokhome-*` mean the moved folder loads; new `grok-*` files mean `~/.grok/hooks` still loads. A fresh `GROK_HOME` may ask you to sign in again.

   ```sh
   GH=$(mktemp -d); mkdir "$GH/hooks"
   fill "$KIT/grok.hooks.json" | sed 's/ grok-/ grokhome-/' > "$GH/hooks/agent-chime.json"
   GROK_HOME="$GH" grok
   ```

8. **Cleanup.** Confirm both backups are restored. Copy redacted fixtures (no message text, user names, email addresses, paths or IDs), then remove the hook file only if step 3 created it:

   ```sh
   if [ -f "$OUT/created-grok-hook" ]; then rm ~/.grok/hooks/agent-chime.json && rm "$OUT/created-grok-hook"; fi
   rm -rf "$OUT" "$GH"
   ```

   Keep `$OUT` if you go straight on to S2.

### S1 results

| # | Result | Evidence (version, file label, count, titles) |
|---|---|---|
| P1 | | |
| P2 | | |
| P3 | | |
| P4 | | |
| P5 | | |
| P6 | | |
| P7 | | |

Verdict (PASS, Partial or FAIL):

## S2: Antigravity (owner, time box 90 minutes)

| # | Question | Pass |
|---|---|---|
| A1 | Which surfaces does the owner use (CLI, app, IDE), and does `Stop` in `~/.gemini/config/hooks.json` fire in each? | Fires in the ones used |
| A2 | Which top-level key shape is accepted (a named hook such as `agent-chime`, as the docs show), does an existing foreign entry keep working, and does Gemini CLI, which shares `~/.gemini`, still start cleanly? | Shape confirmed, nothing else breaks |
| A3 | A hook that prints `{}` and exits 0 lets the agent stop | True |
| A4 | One alert-worthy `Stop` per task, with `conversationId`; `terminationReason` and `fullyIdle` recorded for success, error and cancel | Success and error distinguishable |
| A5 | Optional: does a `PreToolUse` probe on `ask_question` that returns nothing, then `{}`, leave approval behaviour identical to no hook? The docs mark `decision` required | Identical, or questions are not supported |

**PASS:** A1 to A4. A5 decides only whether question alerts exist. **FAIL:** A2 or A3.

### Steps

Run the setup block above first if this is a new terminal.

1. **Install.** If `~/.gemini/config/hooks.json` does not exist:

   ```sh
   mkdir -p ~/.gemini/config
   (set -o noclobber; fill "$KIT/antigravity.hooks.json" > ~/.gemini/config/hooks.json)
   ```

   If it exists, the command above refuses. Back the file up, run `fill "$KIT/antigravity.hooks.json"`, and add the printed `agent-chime` key beside the existing top-level keys by hand.
2. **A2.** Confirm an existing foreign entry still runs. If there is none, add a second copy of the block under the key `foreign-test` with the label `antigravity-foreign`. Start Gemini CLI once and note any warning.
3. **A1, A3.** In each surface you use, run one task. Look for a new `antigravity-stop.*.json`, and check that the agent stopped and did not loop.
4. **A4.** Run one task each that succeeds, fails and is cancelled. Per task, count the files and record `conversationId`, `terminationReason` and `fullyIdle`.
5. **A5, optional.** First run a task that makes the agent ask you a question with no probe, and note the behaviour. Then add the block below and repeat twice.

> **MANUAL AND OPTIONAL: A5 probe. Not part of `antigravity.hooks.json`.**
> This is a `PreToolUse` hook, so it can change what the agent is allowed to do. Add it by hand as one more top-level key, and remove it as soon as A5 is answered.

```json
"agent-chime-probe": {
  "PreToolUse": [
    {
      "matcher": "ask_question",
      "hooks": [
        {
          "type": "command",
          "command": "sh '/ABSOLUTE/PATH/TO/capture.sh' '/ABSOLUTE/PATH/TO/captures' antigravity-ask",
          "timeout": 10
        }
      ]
    }
  ]
}
```

   Run 1 uses the block as written (returns nothing). For run 2, add ` '{}'` after `antigravity-ask`. Replace both placeholders with the values of `$KIT/capture.sh` and `$OUT`.

6. **Cleanup.** Restore the backup, or `rm ~/.gemini/config/hooks.json` if step 1 created it. Copy redacted fixtures (no message text, user names, email addresses, paths or IDs), then `rm -rf "$OUT"`.

### S2 results

| # | Result | Evidence (surface, version, file label, count) |
|---|---|---|
| A1 | | |
| A2 | | |
| A3 | | |
| A4 | | |
| A5 | | |

Verdict (PASS or FAIL):
