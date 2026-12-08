# Agent Chime follow-ups after 0.1.0-alpha.5 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Uninstall stops stranding hooks and processes it does not own, Remove shows what it left behind, and the Antigravity installer loses two dead fields.

**Architecture:** Three independent tasks. Task 1 changes only `desktop/build/darwin/uninstall.sh`, its test script and the Uninstall docs. Task 2 changes how the desktop reads the engine's `remove` output. Task 3 deletes unused request fields in `internal/antigravityinstall`. No engine command, flag or output format changes.

**Tech Stack:** Bash (uninstall script and its test harness), Go 1.25+ (desktop and engine), Wails 3.

**Spec:** the owner's decision of 2026-12-08 (Plannotator): "A, B, C, D in one plan; E as a GitHub issue". E is k97/agent-chime#4 and is out of scope. The items:
- A. Uninstall leaves Codex hooks when the installed engine is older than the agents. Observed on the owner's Mac: an alpha.3 app plus the alpha.5 script left four Codex hooks, printed a false "Antigravity hooks: failed" line, then trashed the control root, after which no engine could remove the Codex hooks ("native directory inode changed").
- B. `pids()` in `uninstall.sh` ignores `APP_OK`, so a foreign bundle whose executable is named `agent-chime` is stopped.
- C. The app drops the notice that `setup-antigravity remove` (and `setup-gemini remove`) prints when it leaves a changed hook entry in place.
- D. `antigravityinstall.Request.ChannelPreimage` and `.Fault` are never set by any caller.

Rulings and owner answers:
- Owner (2026-12-08, after the plan gate): for A, **keep the `/hooks` instruction and drop "keep the folder"**. Uninstall still trashes the control root. It stops printing the false Antigravity line, and it moves `~/.codex/claude-notifications-go` to the Trash when that folder's `.claude-plugin/plugin.json` names Agent Chime (this is what cleaned the owner's Mac by hand). Rejected earlier: picking "the newest engine" (every engine reports `claude-notifications v2.0.0`).
- Ruling: an `unknown command: setup-<agent>` result is reported only when the ledger has a consumer for that agent (`Consumers.antigravity-notifications`, `Consumers.gemini-notifications`, `Consumers.opencode-notifications`); otherwise it is silent, because nothing of that agent was set up. Cost if wrong: one missing SKIPPED line.
- Ruling: "the ledger has a consumer" means `plutil -extract Consumers.<id> raw` exits 0 (a missing key exits 1). Cost if wrong: an agent reported or hidden wrongly.
- Ruling: the Codex copy is trashed even when `setup-codex --remove` fails for another reason, as the owner's wording is unconditional. Codex's hooks then point at a missing folder, so that "Codex: failed" line also gets the `/hooks` instruction. An old engine with an Antigravity consumer gets the reported line only, with no removal instruction. Cost if wrong: Codex logs hook errors until the user opens `/hooks`.

## Global Constraints

- Run every `go test` inside the isolation wrapper: `source /Users/karthik/Work/Labs/agent-notifications/.superpowers/sdd/agent-chime-plan-2026-12-03/isolated.sh; unset CHIME_ISO AGENT_CHIME_CLAUDE_ROOT AGENT_CHIME_NATIVE_LAUNCH_TESTS; isolated go test …`. Never `go test ./...` at the repo root. Never set `AGENT_CHIME_NATIVE_LAUNCH_TESTS=1`.
- `uninstall_test.sh` sets every seam variable in every case (`AGENT_CHIME_HOME`, `_APP`, `_TRASH`, `_LSREGISTER`); use `new_case` and `run`.
- Never `rm -rf` user files; the uninstaller moves to the Trash. Never touch the original's own entries.
- Workers never run the app, agent CLIs, setup commands or lsregister, never touch the real `~/.claude`, `~/.codex`, `~/.gemini`, and never use `git stash`.
- Desktop verification (from `desktop/`): `wails3 task common:build:frontend`, isolated `go test ./...`, the frontend checks, `npx tsc --noEmit`, `bash build/darwin/uninstall_test.sh`.
- Commits end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. No push.
- `desktop/CHANGELOG.md` entries go under `## [Unreleased]`, in the file's existing voice.

## Review Focus

1. A Codex install copy at `~/.codex/claude-notifications-go` whose `plugin.json` is the original's (author 777genius, no Agent Chime name): it must be left, with the existing LEFT line (Task 1 test).
2. The original installation present (`ORIGINAL=1`): the Codex install copy is left even when it names Agent Chime, because the original may share it (Task 1 test).
3. A remove that fails (non-zero exit) after printing a `setup-antigravity:` line: the error wins and no warnings are returned (Task 2 test).
4. A foreign bundle at the default path with a running `agent-chime` executable: not stopped, not trashed (Task 1 test).
5. Helper processes under `$ROOT/native/` are still stopped when the bundle at `$APP` is foreign and the original is absent (Task 1 test).

---

### Task 1: Uninstall stops only its own app, reports only agents it set up, and trashes its Codex copy

**Files:**
- Modify: `desktop/build/darwin/uninstall.sh` (`pids()` ~line 75, `remove_agents` and its three agent calls (new `remove_agent()` beside `remove_simple()` ~209; `remove_simple` itself and the Claude runtime call at ~234 unchanged), `remove_codex()` ~215 (failure line), `trash_paths()` ~300, `recheck_and_report()` ~312, where the `$CODEX_DIR/claude-notifications-go` LEFT line is)
- Test: `desktop/build/darwin/uninstall_test.sh`
- Docs: `desktop/CHANGELOG.md` (`[Unreleased]`; at the bottom add `[0.1.0-alpha.5]: …/compare/chime-v0.1.0-alpha.4...chime-v0.1.0-alpha.5` and point `[Unreleased]` at `chime-v0.1.0-alpha.5...HEAD`), `desktop/README.md` Uninstall section (lines ~140-147).

**Interfaces:**
- Produces: `remove_agent <consumer> <label> <engine args…>` in `uninstall.sh`: calls `engine <engine args…>` itself (not `remove_simple`, which records SKIPPED on failure). On success it appends `<label>` to `REMOVED`. On failure, when the output contains `unknown command: setup-` and the ledger has no `<consumer>`, it records nothing and returns 0; otherwise it appends the same SKIPPED line `remove_simple` writes and returns 1.
- Produces: `codex_copy_ours()` in `uninstall.sh`: succeeds when `$CODEX_DIR/claude-notifications-go/.claude-plugin/plugin.json` contains `"homepage": "https://github.com/k97/agent-chime"`.

- [ ] **Step 1: Extend the stub engine and write the cases**

In `new_case`'s engine stub add: `*setup-antigravity*) [ -n "${ENGINE_OLD:-}" ] && { echo "Error: unknown command: setup-antigravity"; exit 1; } ;;` (the alpha.3 engine's exact text). Extend the `*setup-codex*)` stub line with `[ -z "${ENGINE_FAIL_CODEX:-}" ] || { echo "boom"; exit 1; }` and add `ENGINE_FAIL_CODEX` to `new_case`'s `unset` line. Each case starts `new_case; plant_app; plant_home` unless stated.

Must fail before Step 3:
```bash
ENGINE_OLD=1 run --yes
check "old engine, no Antigravity consumer: no Antigravity line" lacks <(echo "$OUT") "Antigravity hooks"
```
```bash
mkdir -p "$H/.codex/claude-notifications-go/.claude-plugin"
printf '{"name":"claude-notifications-go","displayName":"Agent Chime","homepage": "https://github.com/k97/agent-chime"}\n' >"$H/.codex/claude-notifications-go/.claude-plugin/plugin.json"
run --yes
check "our Codex copy: trashed" trashed "$H/.codex/claude-notifications-go"
check "our Codex copy: no LEFT line" lacks <(echo "$OUT") "Codex's install copy"
```
```bash
ENGINE_FAIL_CODEX=1 run --yes
check "codex remove failed: says /hooks" has <(echo "$OUT") "open /hooks in Codex"
```
Foreign bundle (B): `mkplist "$APP" com.example.other`, start a stray exactly as the existing "stray process" case does (`$APP/Contents/MacOS/agent-chime` linked to `sleep`), run `--yes`, then `check "foreign bundle: its process is not stopped" kill -0 "$STRAY"`, then `kill "$STRAY" 2>/dev/null`.

Must pass before and after:
- Antigravity consumer: write the ledger with `Consumers.antigravity-notifications` = `{"Registration":"x"}` (non-empty) and keep `Native.Path` at `$ROOT/native/A.app` (else `detect_original` treats the run as the original's); `ENGINE_OLD=1 run --yes` → `check "old engine, Antigravity consumer: reported" has <(echo "$OUT") "Antigravity hooks: failed, left in place (Error: unknown command: setup-antigravity)"`.
- Claude runtime call unchanged: in an existing case that removes agents, `check "claude runtime removed" has "$LOG" "engine internal-install-runtime --remove --consumer claude-hooks"`.
- Original's Codex copy: same folder with `{"name":"claude-notifications-go","author":{"name":"777genius"}}` → not trashed, and `$OUT` has `Codex's install copy`.
- Original present: run the existing `--original` case with our plugin.json planted → the folder is not trashed.
- Helper under a foreign app: `mkplist "$APP" com.example.other`; start a stray at `$ROOT/native/A.app/Contents/MacOS/x` (link to `sleep`, wait for it as the stray case does); run `--yes` → `check "native helper stopped with a foreign app" bash -c '! kill -0 "$1"' _ "$STRAY"`.
- The existing "stray process is stopped before trash" and "old engine: codex skipped with steps" cases, unchanged.

- [ ] **Step 2: Run the script tests**

Run: `bash desktop/build/darwin/uninstall_test.sh`
Expected: exactly the five "must fail" checks print `FAIL`; every other line is `ok`.

- [ ] **Step 3: Implement**

- `pids()`: run the app `pgrep` only when `APP_OK=1`; the helper `pgrep` line is unchanged.
- `remove_agent()`: as in Interfaces. `remove_agents` calls it for OpenCode, Gemini and Antigravity with `opencode-notifications`, `gemini-notifications`, `antigravity-notifications`. `remove_simple()` and its Claude runtime caller do not change.
- `remove_codex()`: when `setup-codex --remove` fails for a reason other than the old-engine case, the recorded line also says `open /hooks in Codex and remove the Agent Chime entries` (same wording as the existing SKIPPED line).
- `trash_paths()`: add `$CODEX_DIR/claude-notifications-go` when `ORIGINAL=0` and `codex_copy_ours`.
- `recheck_and_report()`: the existing Codex-copy LEFT line stays for a copy that is still there (not ours, or the original present).

- [ ] **Step 4: Run the script tests; all pass**

Run: `bash desktop/build/darwin/uninstall_test.sh`
Expected: `… passed, 0 failed`.

- [ ] **Step 5: Changelog and README, then commit**

`[Unreleased]` → `### Fixed`: Uninstall no longer stops another app that uses the `agent-chime` name, no longer reports an agent the installed app never set up, and moves Agent Chime's Codex install copy to the Trash. README: add the Codex install copy to what Uninstall removes, and keep the `/hooks` sentence. Fix the link references as listed under Files.

```bash
git add desktop/build/darwin/uninstall.sh desktop/build/darwin/uninstall_test.sh desktop/CHANGELOG.md desktop/README.md
git commit -m "fix(desktop): uninstall stops only its own app and trashes its Codex copy"
```

### Task 2: Remove shows the engine's notices

**Files:**
- Modify: `desktop/setup/engine.go` (`remove()`, `install()`'s warning loop, `RemoveOpenCode`, `RemoveGemini`, `RemoveAntigravity`)
- Modify: `desktop/app.go` (`engineSetup` return type ~line 224, `App.Remove` ~489)
- Test: `desktop/setup/engine_test.go` (or the file that already tests `install`'s warnings), `desktop/app_test.go` (`engineSetup` table ~1132, `TestRemoveAntigravity` ~1157)

**Interfaces:**
- Produces: `func notes(out, command string) []string` in `desktop/setup/engine.go`: every trimmed line of `out` that starts with `command + ": "`, with that prefix cut. `install()` uses it in place of its inline loop.
- Produces: `RemoveOpenCode`, `RemoveGemini`, `RemoveAntigravity` become `func(ctx context.Context, run engine.Runner, e Env) ([]string, error)`; on error they return `nil, err`.
- Produces: `engineSetup`'s second result becomes `func(context.Context, engine.Runner, setup.Env) ([]string, error)`.

- [ ] **Step 1: Write the failing tests**

In `desktop/setup`: a fake runner whose output for `setup-antigravity remove` is
`setup-antigravity: /Users/someone/.gemini/config/hooks.json has an "agent-chime" entry that was changed after Agent Chime wrote it; it was left in place. Remove it yourself if you no longer want it.\nAntigravity notifications remove complete\n`
→ `RemoveAntigravity` returns exactly that one sentence (without the `setup-antigravity: ` prefix) and nil. Same output with a non-zero exit → returns nil warnings and a non-nil error.

In `desktop/app_test.go`: a new `TestRemoveAntigravityShowsNotice`. Set up the record with Antigravity exactly as `TestRemoveAntigravity` does (`observertest.Antigravity`). Wrap `engineRuns`: for a `setup-antigravity` call return the line above **with a nil error**; pass every other call (`--version`, the `originalHere` probe at `bundle.go:131`) to `engineRuns` unchanged. Then `App.Remove("antigravity")` returns a `SetupResult` whose `Warnings` has one entry containing `left in place` and `~/.gemini/config/hooks.json` (through `plainWarnings`), and `Message` is unchanged: `Agent Chime's setup is removed from Antigravity.`

- [ ] **Step 2: Run; they fail to compile or fail**

Run (from `desktop/`): isolated `go test ./setup/ ./ -run 'Remove|EngineSetup|Notes'`
Expected: FAIL.

- [ ] **Step 3: Implement** the Interfaces above, and update the existing callers in `desktop/setup/engine_test.go` (lines ~132, 141, 154, 174; the `errors.Join(RemoveOpenCode(…), RemoveGemini(…))` at ~141 must take the error results only). In `App.Remove`'s `default:` branch keep the returned warnings and set `Warnings: plainWarnings(warnings)` on the success result. Codex and Claude branches are unchanged.

- [ ] **Step 4: Run the desktop Go tests**

Run (from `desktop/`): isolated `go test ./...`
Expected: all `ok`.

- [ ] **Step 5: Changelog, commit**

`[Unreleased]` → `### Fixed`: Remove for Gemini CLI and Antigravity now shows when it left an entry you had changed.

```bash
git add desktop/setup desktop/app.go desktop/app_test.go desktop/CHANGELOG.md
git commit -m "fix(desktop): Remove shows what the engine left in place"
```

### Task 3: Drop the unused Antigravity request fields

**Files:**
- Modify: `internal/antigravityinstall/setup.go` (`Request` ~lines 39-43, the `if r.ChannelPreimage != ""` block ~174-186, `Fault: r.Fault` ~260, `setChannels` ~363 and its two callers ~115 and ~296)

**Interfaces:**
- Produces: `func setChannels(ctx context.Context, root, runtimeRoot string, desktop, webhook bool) error` (the `expected` parameter is gone).

- [ ] **Step 1: Confirm nothing sets them**

Run: `grep -rn 'ChannelPreimage\|Fault' internal/antigravityinstall cmd/claude-notifications/antigravity_*.go desktop`
Expected: only the definitions and uses inside `internal/antigravityinstall/setup.go`.

- [ ] **Step 2: Delete**

Remove both fields; delete the `if r.ChannelPreimage != "" { … }` block (keep the `readChannels` result and `policyBefore` as they are without it); delete `Fault: r.Fault`; drop `expected` from `setChannels` and its `CheckObserverChannelPreimage` call (that function returns nil for `""`, so behaviour is unchanged).

- [ ] **Step 3: Run the package and command tests**

Run (repo root): isolated `go test ./internal/antigravityinstall/... ./internal/antigravitysource/... ./internal/geminievent/...` and isolated `go test ./cmd/claude-notifications -run Antigravity`
Expected: all `ok`.

- [ ] **Step 4: Commit**

```bash
git add internal/antigravityinstall/setup.go
git commit -m "refactor(engine): drop unused Antigravity request fields"
```
