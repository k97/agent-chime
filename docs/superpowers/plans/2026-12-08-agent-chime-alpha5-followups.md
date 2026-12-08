# Agent Chime follow-ups after 0.1.0-alpha.5 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Uninstall stops stranding hooks and processes it does not own, Remove shows what it left behind, and the Antigravity installer loses two dead fields.

**Architecture:** Three independent tasks. Task 1 changes only `desktop/build/darwin/uninstall.sh` and its test script. Task 2 changes how the desktop reads the engine's `remove` output. Task 3 deletes unused request fields in `internal/antigravityinstall`. No engine command, flag or output format changes.

**Tech Stack:** Bash (uninstall script and its test harness), Go 1.25+ (desktop and engine), Wails 3.

**Spec:** the owner's decision of 2026-12-08 (Plannotator): "A, B, C, D in one plan; E as a GitHub issue". E is k97/agent-chime#4 and is out of scope. The items:
- A. Uninstall leaves Codex hooks when the installed engine is older than the agents. Observed on the owner's Mac: an alpha.3 app plus the alpha.5 script left four Codex hooks, printed a false "Antigravity hooks: failed" line, then trashed the control root, after which no engine could remove the Codex hooks ("native directory inode changed").
- B. `pids()` in `uninstall.sh` ignores `APP_OK`, so a foreign bundle whose executable is named `agent-chime` is stopped.
- C. The app drops the notice that `setup-antigravity remove` (and `setup-gemini remove`) prints when it leaves a changed hook entry in place.
- D. `antigravityinstall.Request.ChannelPreimage` and `.Fault` are never set by any caller.

Rulings made while planning (owner reviews this plan):
- A is fixed by **keeping the control root** when Codex removal is skipped for an old engine, so a newer Agent Chime can still remove the hooks, and by **not reporting** an agent the engine has no command for. Rejected: picking "the newest engine" (every engine reports `claude-notifications v2.0.0`, so versions cannot be compared). Cost if wrong: the owner sees one folder left behind with a line saying why.

## Global Constraints

- Run every `go test` inside the isolation wrapper: `source /Users/karthik/Work/Labs/agent-notifications/.superpowers/sdd/agent-chime-plan-2026-12-03/isolated.sh; unset CHIME_ISO AGENT_CHIME_CLAUDE_ROOT AGENT_CHIME_NATIVE_LAUNCH_TESTS; isolated go test …`. Never `go test ./...` at the repo root. Never set `AGENT_CHIME_NATIVE_LAUNCH_TESTS=1`.
- `uninstall_test.sh` sets every seam variable in every case (`AGENT_CHIME_HOME`, `_APP`, `_TRASH`, `_LSREGISTER`); use `new_case` and `run`.
- Never `rm -rf` user files; the uninstaller moves to the Trash. Never touch the original's own entries.
- Workers never run the app, agent CLIs, setup commands or lsregister, never touch the real `~/.claude`, `~/.codex`, `~/.gemini`, and never use `git stash`.
- Desktop verification (from `desktop/`): `wails3 task common:build:frontend`, isolated `go test ./...`, the frontend checks, `npx tsc --noEmit`, `bash build/darwin/uninstall_test.sh`.
- Commits end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. No push.
- `desktop/CHANGELOG.md` entries go under `## [Unreleased]`, in the file's existing voice.

## Review Focus

1. An old engine that lacks `setup-codex --remove` **and** the original installation is present: the control root is already kept for the original; there must be one LEFT line, not two.
2. A run where Codex was never set up but the engine is old: `setup-codex --remove` with nothing to remove still reports "unknown option" on alpha.3, so the root is kept. Accepted (Task 1 test pins the copy that explains it).
3. A remove that fails (non-zero exit) after printing a `setup-antigravity:` line: the error wins and no warnings are returned (Task 2 test).
4. A foreign bundle at the default path with a running `agent-chime` executable: not stopped, not trashed, not unregistered (Task 1 test).
5. Helper processes under `$ROOT/native/` are still stopped when `APP_OK=0` and the original is absent (Task 1 test keeps this).

---

### Task 1: Uninstall keeps what an old engine could not remove, and stops only its own app

**Files:**
- Modify: `desktop/build/darwin/uninstall.sh` (`pids()` ~line 75, `remove_simple()` ~209, `remove_codex()` ~215, `trash_paths()` ~300, `recheck_and_report()` ~312)
- Test: `desktop/build/darwin/uninstall_test.sh`
- Docs: `desktop/CHANGELOG.md` (`[Unreleased]`, and the link references at the bottom: add `[0.1.0-alpha.5]` and point `[Unreleased]` at `chime-v0.1.0-alpha.5...HEAD`), `desktop/README.md` Uninstall section if it lists what is left behind.

**Interfaces:**
- Produces: a new script variable `CODEX_OLD=0|1`, set to 1 only in `remove_codex()`'s "unknown option: --remove" branch.

- [ ] **Step 1: Extend the stub engine and write the failing cases**

In `new_case`'s engine stub, add: `*setup-antigravity*) [ -n "${ENGINE_OLD:-}" ] && { echo "Error: unknown command: setup-antigravity"; exit 1; } ;;` (exact text the alpha.3 engine printed). Cases, each starting `new_case; plant_app; plant_home`:

```bash
ENGINE_OLD=1 run --yes
check "old engine: control root kept for a newer app" test -d "$ROOT"
check "old engine: says why the root is kept" has <(echo "$OUT") "$ROOT (kept so a newer Agent Chime can remove its Codex hooks: install the latest Agent Chime, choose Remove for Codex, then Uninstall again)"
check "old engine: no false Antigravity line" lacks <(echo "$OUT") "Antigravity hooks: failed"
check "old engine: app still trashed" trashed "$APP"
```

```bash
run --yes
check "current engine: control root trashed" trashed "$ROOT"
```

Foreign bundle (B): plant a bundle at `$APP` whose plist ID is not `io.github.k97.agent-chime` (use `mkplist "$APP" com.example.other`), start the stray exactly as the existing "stray process" case does, run `--yes`, then:

```bash
check "foreign bundle: its process is not stopped" kill -0 "$STRAY"
check "foreign bundle: not trashed" test -d "$APP"
```
(then `kill "$STRAY"`). Also re-run the existing "stray process is stopped before trash" case unchanged: it must still pass.

Old engine with the original present: reuse the harness's existing original-present setup (the case that asserts `kept`), add `ENGINE_OLD=1`, and check that `$OUT` has exactly one line containing `$ROOT`.

- [ ] **Step 2: Run the script tests; the new cases fail**

Run: `bash desktop/build/darwin/uninstall_test.sh`
Expected: the new cases print `FAIL`; all earlier cases still `ok`.

- [ ] **Step 3: Implement**

- `pids()`: run the app `pgrep` only when `APP_OK=1`; the helper `pgrep` line is unchanged.
- `remove_simple()`: when the output contains `unknown command: setup-`, record nothing (the engine predates that agent, so the app never set it up) and return 0.
- `remove_codex()`: in the "unknown option: --remove" branch also set `CODEX_OLD=1`.
- `trash_paths()`: add `$ROOT` only when `ORIGINAL=0` and `CODEX_OLD=0`.
- `recheck_and_report()`: when `ORIGINAL=0` and `CODEX_OLD=1`, add the LEFT line with the exact text from Step 1.

- [ ] **Step 4: Run the script tests; all pass**

Run: `bash desktop/build/darwin/uninstall_test.sh`
Expected: `… passed, 0 failed`.

- [ ] **Step 5: Changelog and README, then commit**

`[Unreleased]` → `### Fixed`: Uninstall keeps its control folder when an older app could not remove the Codex hooks, and says how to finish; it no longer reports agents the app predates; it no longer stops another app that happens to use the `agent-chime` name. Fix the link references as listed under Files.

```bash
git add desktop/build/darwin/uninstall.sh desktop/build/darwin/uninstall_test.sh desktop/CHANGELOG.md desktop/README.md
git commit -m "fix(desktop): uninstall keeps what an old engine could not remove"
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
`setup-antigravity: /h/.gemini/config/hooks.json has an "agent-chime" entry that was changed after Agent Chime wrote it; it was left in place. Remove it yourself if you no longer want it.\nAntigravity notifications remove complete\n`
→ `RemoveAntigravity` returns exactly that one sentence (without the `setup-antigravity: ` prefix) and nil. Same output with a non-zero exit → returns nil warnings and a non-nil error.

In `desktop/app_test.go`: in a `TestRemoveAntigravity`-style test whose fake engine prints the line above, `App.Remove("antigravity")` returns a `SetupResult` whose `Warnings` has one entry containing `left in place` and starting the path with `~` (through `plainWarnings`), and `Message` is unchanged: `Agent Chime's setup is removed from Antigravity.`

- [ ] **Step 2: Run; they fail to compile or fail**

Run (from `desktop/`): isolated `go test ./setup/ ./ -run 'Remove|engineSetup|Notes'`
Expected: FAIL.

- [ ] **Step 3: Implement** the Interfaces above. In `App.Remove`'s `default:` branch keep the returned warnings and set `Warnings: plainWarnings(warnings)` on the success result. Codex and Claude branches are unchanged.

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
