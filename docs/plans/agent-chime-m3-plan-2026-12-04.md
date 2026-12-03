# Agent Chime M3 Implementation Plan

**Goal:** Add sound screens for Pi and Qoder and an on/off screen for Gemini CLI. Make Gemini and Qoder quiet-from-chat opt-in at setup. Under Sound off, silence the terminal bell on Linux and Windows. Settle whether OpenCode quiet-from-chat can ask the user before it applies. Add a Windows note and the MCP-tab line. Fix the three engine CI failures that are ours.

**Architecture:**
- Pi, Qoder and Gemini join the app's existing `Observer` discovery (`desktop/engine/observer.go:50-97`). Each is found only from the install ledger, never from an agent's home folder.
- Pi and Qoder reuse the full sound screen (`sounds.ts`) through the existing `App.Load`, `Save`, `SoundList` and `Play` bindings.
- Gemini reuses the switch screen (`cues.ts`) through `App.LoadCues` and `SaveCues`.
- No new Wails binding and no new `Observer` field, so the generated bindings do not change shape.
- Consent is read through the leaf package `internal/observerpolicy`, so the app still never links `internal/notifier` or `internal/audio` (`.github/workflows/desktop.yml:53-58`).
- Opt-in is one setup flag, `--chat-quiet`. A fresh install without it gets no quiet pieces. What an existing install gets on update depends on owner Decisions 1 and 5; unanswered, it keeps what it has.
- The bell fix is one send option, honoured where the bell rings (`internal/notifier/notifier.go:93`).

**Tech Stack:** Go 1.25/1.26 (engine and the `desktop/` module), Wails v3, vanilla TypeScript, Node checks (`desktop/frontend/checks/*.check.ts`), the OpenCode plugin in `opencode-plugin/` (ESM).

**Spec:** the owner's decisions of 2026-12-04 (`docs/reviews/2026-12-04-decisions-agent-chime.md`, summarised in `docs/reviews/2026-12-04-build-report-agent-chime-m2.md:31-44`) and the M3 request (scope items 1-7 below). Plan review: `docs/reviews/2026-12-04-plan-agent-chime-m3-plan-2026-12-04.md`. CI failures: `docs/reviews/2026-12-04-engine-ci-triage.md`. Research: `docs/reviews/2026-12-04-windows-update-codex-claude.md`, `docs/reviews/2026-12-04-gemini-antigravity-research.md`, `docs/plans/spikes/agent-chime-m2-opencode.md`.

**Reading of the request.** "Why haven't we built the support for coding agents" could mean the Pi, Qoder and Gemini screens or the Grok and Antigravity adapters; the owner then ticked which agents to build (screens for Gemini CLI, Pi and Qoder; Grok only after the owner's test), so those ticks define the scope.

Baseline: branch `agent-chime/m1` at `dda9ad9a`. All `file:line` citations below are to that tree. Files that are still uncommitted are cited at their working-copy lines.

---

## Precondition (Wave 0, lead only, before any worktree)

The main clone holds uncommitted work this plan builds on:
- the two Sessions tabs, with `desktop/frontend/src/mcpinfo.ts`;
- agent logos in `icons.ts`: `pi-logo`, `qoder-logo`, `gemini-cli-logo`;
- the Ollama warning.

`git status` at planning time lists these files:
- `desktop/THIRD_PARTY_NOTICES.md`;
- `sessions.check.ts`;
- `about.ts`;
- `icons.ts`;
- `main.ts`;
- `sessions.ts`;
- `sounds.ts`;
- `style.css`;
- `docs/ollama.md`;
- `mcpinfo.ts`, untracked;
- `docs/reviews/`, untracked.

- [ ] Commit that work and this plan file on `agent-chime/m1`, then create `agent-chime/m3` from it. `docs/reviews/` is committed only if the owner says so: the repo is public and several reports contain local file paths. If they stay uncommitted, workers read them from the main clone by absolute path.
- [ ] The orchestrator puts this plan and its "Decisions for the owner" into Plannotator; the owner's answers there are recorded before Wave 1 starts.
- [ ] Every worktree is `../agent-notifications-wt/<task>`, branched from `agent-chime/m3`. Run `npm ci` in `desktop/frontend` in each new worktree before any frontend step.

Every task below assumes this commit. Then Task 0 (the CI fixes) runs and merges into `agent-chime/m3` before any Wave 1 worktree is branched.

## Global Constraints

From `agent-chime-m2-quiet-plan-2026-12-03.md:17-43`, verbatim:

- License GPL-3.0-or-later. Bundled sounds: CC0 or CC BY only.
- Plugin ID `claude-notifications-go`, settings file and Go module path stay unchanged.
- Never push to `777genius/agent-notifications`.
- No change to the root `go.mod`.
- The engine's existing `config edit` command keeps rejecting `/agents/...`.
- All settings writes go through `config.ApplyEdits` with the revision that was read. The app never writes the file itself.
- Values are stored raw: never write an expanded `${...}` path back.
- Run engine binaries with an argument list, never through a shell.
- `wails3` lives in `$(go env GOPATH)/bin`; add that to `PATH` before any `wails3` command.
- Use the `principal-engineering` skill before any step that changes the real `~/.claude`, `~/.codex` or settings file.
- **Test safety on a Mac (binding).** `isolated` does not contain macOS app registration. At the root, never run `go test ./...`, and never run `./cmd/...`, `./internal/hooks/`, `./internal/installruntime/`, `./internal/codexsetup/` or `./internal/notifier/` without a `-run` filter naming new tests. Compile-check them with `isolated go vet`. Never set `AGENT_CHIME_NATIVE_LAUNCH_TESTS=1`. A step marked "CI" is proven only by the root CI workflows.
- **Every `go test` and every manual launch against fake installs runs inside this wrapper**, never against the real profile:

```bash
isolated() {
  local T; T=${CHIME_ISO:-$(mktemp -d)}; mkdir -p "$T/tmp"
  local gmc gc; gmc=$(go env GOMODCACHE); gc=$(go env GOCACHE)
  env -u AGENT_NOTIFICATIONS_CONFIG HOME="$T" USERPROFILE="$T" APPDATA="$T/appdata" LOCALAPPDATA="$T/local" \
    XDG_CONFIG_HOME="$T/xc" XDG_CACHE_HOME="$T/xa" XDG_DATA_HOME="$T/xd" XDG_STATE_HOME="$T/xs" XDG_RUNTIME_DIR="$T/xr" \
    CODEX_HOME="$T/codex" CLAUDE_CONFIG_DIR="$T/claude" CLAUDE_HOME="$T/claude" TMPDIR="$T/tmp" \
    GOMODCACHE="$gmc" GOCACHE="$gc" "$@"
}
# example: isolated go test ./internal/config/
# to prepare fake installs first: export CHIME_ISO=$(mktemp -d), fill $CHIME_ISO/claude and $CHIME_ISO/codex, then call isolated
```

Session files are session state, not the settings file; they are written only through `internal/sessionquiet` (owner decision 1).

From `agent-chime-agents-plan-2026-12-03.md:56`, verbatim:

**One stated exception to "all settings writes go through `config.ApplyEdits`".** OpenCode's own settings file is a managed policy file. The app writes it only by running the installed engine's `config edit --target opencode --expect-revision`, which applies `config.ApplyManagedOpenCodeEdits`. Calling that function inside the app would fail for a plugin installed by any other release, because it re-renders the caller's embedded plugin and requires the same hash as the installed one. The app still never writes the file itself.

From `agent-chime-agents-plan-2026-12-03.md:486`, the sentence that still binds, verbatim:

The `desktop/` module tests are allowed: by search, none calls `lsregister` (one writes a placeholder `ClaudeNotifier.app` folder under a temp root with a fake runner).

Added for M3:
- A control an agent ignores is not shown (the agents plan's rule).
- The Wails bindings are untracked and are regenerated as a merge step (`agents-plan:507`). This plan adds no binding.
- `~/.gemini` alone never counts as Gemini being set up. Only the ledger consumer `gemini-notifications` counts (`internal/desktopinstall/identity.go:20`).
- No Windows code change. Qoder quiet-from-chat stays off on Windows (`internal/qoderpackage/build.go:142`).
- **Dependency guard check**, run after any change under `desktop/`. It is the CI step `desktop.yml:53-58`, copied:

  ```bash
  cd desktop
  deps=$(GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go list -e -deps . ./engine ./settings)
  test -n "$deps" || exit 1
  if grep -E 'internal/(audio|notifier)$|gen2brain/malgo' <<<"$deps"; then exit 1; fi
  ```

## Review Focus (the 5 most likely failures)

1. **An update changes an existing install's quiet-from-chat against the owner's answer.**
   - What goes wrong: an update without `--chat-quiet` strips quiet from a current Gemini or Qoder install when Decision 1 is unanswered or "keep", or leaves it behind when the answer is "remove".
   - Why it is likely: the shape that was installed must be read back (Gemini receipt `Server`, Qoder package `.mcp.json`), and `bin/bootstrap.sh:2705,2783` never passes the flag.
   - Pinned to: `TestUpdateWithoutFlagKeepsQuiet` and `TestQoderUpdateWithoutFlagKeepsQuiet` (default); `TestUpdateWithoutQuietRemovesServerAndHook` and `TestQoderQuietInstallUpdatesWithoutQuiet` (only if Decision 1 is "remove") (Task 3).
2. **A user-edited Gemini entry is overwritten or removed, or a removal breaks for one shape.**
   - Pinned to: `TestEditedEntryIsNeverTouched` (every branch), `TestRemoveNoQuietInstall` and the existing `TestLegacyReceiptInspectAndRemove` (`quiet_server_test.go:185`) (Task 3).
3. **The bell is silenced in the wrong place.**
   - What goes wrong: under Sound off the bell still rings, or under Do Not Disturb it stops ringing. DND behaviour must not change.
   - Pinned to:
     - `TestSoundOffRequestsNoBell` and `TestDNDSilentKeepsBell` (hooks);
     - `TestWithoutSoundOrBell` and `TestSoundOffSkipsTerminalBell` (notifier; the last one runs only in Linux CI through the pull request, and Windows is owner run item 4) (Task 4).
4. **The Pi tab writes the wrong file or misreports a valid install.**
   - What goes wrong: it writes the shared file instead of Pi's recorded file, creates a missing file, follows a symlink Pi refuses (`internal/agentnotify/piauthority/authority.go:141-145`), or shows a missing file, which Pi reads as `{}` (`authority.go:150-151`), as damaged.
   - Pinned to: `TestPiLoadReadsRecordedFile`, `TestPiMissingFileExplainsAndCreatesNothing` and `TestPiSymlinkedConfigIsDamaged` (Task 1).
5. **The session-store lock makes an alert wait, or does not hold across processes.**
   - What goes wrong: a hook blocks on the lock past its bound, a held lock makes a reader return anything but Notify, a read on an absent root creates files, or an in-process mutex stands in for a cross-process lock.
   - Pinned to: `TestHeldLockBoundsReadersAndWriters` (a second process holds the lock), the existing `TestStoreIsPrivate` (absent root stays absent) and the existing `TestConcurrentWriters` (`store_test.go:275`) run with `-count`; Windows proof is the CI-only pull request (Decision 8) (Task 0).

The dependency guard (Global Constraints, CI `desktop.yml:53-58`) runs in Tasks 1, 2 and 8.

---

## Scope to task map

| Scope item | Task |
|---|---|
| 1. Pi and Qoder sound screens | 1 (Go), 2 (frontend) |
| 2. Gemini CLI on/off screen, self-contained | 8 (last wave, owner go-ahead) |
| 3. Gemini and Qoder quiet-from-chat opt-in | 3 |
| 4. OpenCode quiet-from-chat that asks first | 5 (spike), 7 (build, only on spike PASS) |
| 5. Bell under Sound off | 4 |
| 6. Windows note and run list | 6 (note), owner run list (below) |
| 7. MCP-tab line | 6 |
| CI failures that are ours (triage #1-#3) | 0 |

## Waves and file ownership

No file appears in two tasks of the same wave.

| Wave | Task | Owns (and only these) |
|---|---|---|
| 0 | Precondition | commit only |
| 0b | T0 CI fixes (merged before Wave 1 branches) | **New:** `internal/sessionquiet/store_lock_test.go`, `internal/installruntime/lock_shared_test.go`. **Edited:** `internal/sessionquiet/store.go`, `internal/sessionquiet/io_windows.go`; `internal/installruntime/lock.go` (one exported wrapper); `internal/config/store_prune_test.go`; `internal/geminiinstall/setup.go` (line 400 only) |
| 1 | T1 Pi and Qoder screens, Go | **New:** `internal/observerpolicy/pi.go`, `route.go`, `pi_test.go`, `route_test.go`; `internal/agentnotify/piauthority/channels_leaf_test.go`; `internal/qoderinstall/channels_leaf_test.go`; `desktop/settings/agentfile_test.go`. **Edited:** `internal/agentnotify/piauthority/channels.go`; `internal/qoderinstall/inspect.go`; `desktop/engine/observer.go`; `desktop/engine/observer_test.go`; `desktop/settings/settings.go`; `desktop/app.go`; `desktop/app_test.go` |
| 1 | T2 Pi and Qoder screens, frontend | `desktop/frontend/src/sounds.ts`, `desktop/frontend/src/cuerows.ts`, `desktop/frontend/src/setup.ts`, `desktop/frontend/checks/cuetabs.check.ts` |
| 1 | T3 Opt-in quiet (its update branches follow the owner's answers to Decisions 1 and 5) | **New:** `internal/geminiinstall/optin_test.go`, `internal/qoderinstall/optin_test.go`. **Edited:** `internal/geminiinstall/setup.go`; `internal/geminiinstall/quiet_server_test.go`; `cmd/claude-notifications/gemini_setup.go`; `cmd/claude-notifications/setup_qoder.go`; `internal/qoderinstall/setup.go`; `internal/qoderinstall/quiet_package_test.go`; `internal/qoderpackage/build.go`; `internal/qoderpackage/build_test.go`; `tests/integration/gemini_notifications_e2e.py` |
| 1 | T4 Bell | **New:** `internal/notifier/bell_option_test.go`. **Edited:** `internal/notifier/options.go`, `notifier.go`, `send_context.go`; `internal/hooks/delivery.go`, `hooks_test.go`, `session_quiet_test.go`, `dnd_notify_test.go`; `docs/pi-notifications.md` |
| 1 | T5 OpenCode ask spike | `docs/plans/spikes/agent-chime-m3-opencode-ask.md` (new) |
| 2 | T6 Docs and MCP tab (after T3 merges) | `README.md`, `docs/INSTALLATION.md`, `docs/gemini-notifications.md`, `docs/QODER.md`, `desktop/frontend/src/mcpinfo.ts`, `desktop/frontend/checks/sessions.check.ts` |
| 3 | T7 OpenCode ask build (only if T5 passes) | the M2 spike's list (`docs/plans/spikes/agent-chime-m2-opencode.md:21-30`) plus `docs/opencode-notifications.md` and the OpenCode row of `mcpinfo.ts` |
| 3 | T8 Gemini CLI screen (only after the owner's go-ahead) | **New:** `internal/observerpolicy/gemini.go`, `internal/observerpolicy/gemini_test.go`, `desktop/settings/gemini_test.go`. **Edited:** `internal/geminiinstall/setup.go`; `desktop/engine/observer.go`; `desktop/engine/observer_test.go`; `desktop/observer.go`; `desktop/settings/cue.go`; `desktop/settings/cursor.go`; `desktop/frontend/src/sounds.ts`; `desktop/frontend/src/cuerows.ts`; `desktop/frontend/src/setup.ts`; `desktop/frontend/checks/cuetabs.check.ts` |

- T7 and T8 share no file. Nothing depends on T8, so dropping it drops nothing.
- The merge order inside a wave is free, with one exception: T1 and T2 merge together, and the checks run once both are in. A tree with only T1 draws OpenCode switches on the Pi and Qoder tabs (`desktop/observer.go:72-75`).
- After each merge:
  1. regenerate the Wails bindings (`agents-plan:507`);
  2. run `cd desktop && isolated go test ./...`;
  3. run `npm run build` in `desktop/frontend`.

---

## Task 0: Engine CI fixes (Wave 0b, before Wave 1)

From `docs/reviews/2026-12-04-engine-ci-triage.md`, items 1-3. All three are ours. Item 4 (the Cursor kernel allowlist on the hosted Ubuntu runner) is environmental and stays as it is.

**Files:** as in the wave table. `internal/geminiinstall/setup.go` is touched here at line 400 only, and T0 merges before T3 branches, so the two never overlap.

**Why the session store has no lock today.**
- The M2 plan made each file single-writer: "Two writers never share a file" (`agent-chime-m2-quiet-plan-2026-12-03.md:142`).
- Every write is a temp file plus rename (`:146`).
- So the plan saw no need for a lock. The code records the gap as a shortcut: "no cache lock … take a lock if real contention ever outlasts it" (`internal/sessionquiet/io_windows.go:18-20`).
- Windows CI shows the gap. A file cannot be replaced while it is read, nor read while it is replaced. `retryCollision` gives up after `collisionBudget = 500ms` (`io_windows.go:14,21-31`). `TestConcurrentWriters` (`store_test.go:275`) starved past that and got `Access is denied.`
- Real contention comes from separate processes, such as hooks and the app. So an in-process `sync.Mutex` would pass the test and fix nothing.
- **Readers block writers too, so readers need the lock as well.**
  - Windows reads open the leaf with `FILE_SHARE_READ` only (`internal/installruntime/path_handle_windows.go:42-48`, used by `Read` through `windowsRegularAt`).
  - So while any reader holds a file, a writer's replacing rename fails. With 8 tight-loop readers, readers alone can starve a writer past 500ms.
  - The write helper also says: "The caller must retain its permanent cache lock through this operation" (`internal/installruntime/private_cache_windows.go:129`). The store never did.

**Interfaces.**

- *Consumes:*
  - `installruntime.Lock(ctx, path) (func(), error)` (`internal/installruntime/lock.go:25`). It is a cross-process kernel lock (`LockFileEx` / `flock`). It refuses to run without a deadline, and it never unlinks its file.
  - `lockMode(ctx, path, create, shared)` (`lock.go:40`), whose shared mode is used today only inside the package (`snapshot.go:244`).
  - `Store.load` and `save` (`store.go:143-168`).
- *Produces:*

```go
// internal/sessionquiet/store.go
// internal/installruntime/lock.go — the one new export:
func LockSharedExisting(ctx context.Context, path string) (func(), error) // = lockMode(ctx, path, false, true); creates nothing

// internal/sessionquiet/store.go
const lockWait, readWait = time.Second, 150 * time.Millisecond // bounded: a hook must never hang
// withLock runs one read-modify-write under an exclusive lock on sessions/.lock. It first calls the same
// two EnsurePrivateDirectory calls as save (store.go:162-166), so Lock's own ensureDir never creates
// sessions/ without the private setup. The lock file does not match filePattern, so scan never lists or prunes it.
func (s *Store) withLock(fn func() error) error
// readLocked runs one read under LockSharedExisting(sessions/.lock) with readWait. An absent lock file
// means no locked write has happened yet, so it reads unlocked (an absent root still creates nothing).
// A timeout or any other lock error is treated as the read failing, so orNotify gives Notify.
func (s *Store) readLocked(fn func() error) error
// read is load inside readLocked. effective (:187-197), DefaultLevel (:200-207) and session
// (:294-312) use it instead of load, so a writer's rename never meets an open reader.
func (s *Store) read(name string, doc document) error
// load (:143) and save (:157) take no lock. Seen (:221-240), setLevel (:285-290) and
// SetDefaultLevel (:210-218) run inside withLock. Inside withLock, call load and save only, never read
// or DefaultLevel: a second lock on the same file from the same process waits on the first, so Seen
// reads default.json with load.
// scan's prune (:341-344) runs inside withLock. There it re-reads the session with load and removes the
// files only if they are still expired, so session takes its loader (read or load) from the caller.
// If the lock times out, the prune is skipped and the list is still returned.
// retryCollision stays for outside holders such as antivirus software.
```

- *Why on every system, not only Windows:* the failure was seen only on Windows. But `Seen` reads and then writes one file from separate hook processes everywhere, one code path is smaller than a Windows-only variant, and the new test can then be seen to fail and pass on this Mac.

- On a lock timeout:
  - a writer returns an error. `Seen` is only logged (`internal/hooks/delivery.go:84`), and `SetLevel` reports "quiet failed" to the user, who can retry.
  - A reader gives up after `readWait` and reads as Notify, so an alert waits at most `readWait` per read, plus `lockWait` for `Seen`.
- Update the shortcut comment at `io_windows.go:18-20`: readers and writers are now ordered by the lock, and the 500ms retry is left for outside holders such as antivirus software.

**Steps.**

- [ ] **1. Write the failing tests.**
  - `internal/sessionquiet/store_lock_test.go`: `TestHeldLockBoundsReadersAndWriters`.
    - A helper process holds `sessions/.lock` through `installruntime.Lock` for 3s. Re-exec it as `os.Args[0] -test.run=^TestStoreLockHelper$`, the pattern of `internal/config/store_process_test.go:177`.
    - While it holds the lock:
      - `SetLevel` fails within `lockWait` plus 500ms;
      - `Level` returns `Notify` (not the stored `Quiet`) within `readWait` plus 200ms.
    - After the helper exits, `SetLevel` succeeds.
  - `internal/installruntime/lock_shared_test.go`: `TestLockSharedExistingCreatesNothing`. On an absent path it returns an error and creates neither the file nor its folder.
  - `internal/config/store_prune_test.go:151`: the existing `TestPruneFailureKeepsSaveAndIsLogged` is the test. It fails on Windows only.
- [ ] **2. Run them and see them fail.** Run `isolated go test -race -run 'TestHeldLockBoundsReadersAndWriters|TestConcurrentWriters' ./internal/sessionquiet/`. Expected: the new test fails, because `SetLevel` succeeds and `Level` returns `Quiet` while the lock is held.
- [ ] **3. Implement.**
  - Add `LockSharedExisting`, `withLock`, `readLocked` and `read` as above.
  - In `store_prune_test.go`:
    - add `t.Cleanup(func() { _ = logging.Close() })` right after `logging.InitLogger(logDir)`, as `desktop/app_test.go:28` does;
    - delete the stale comment "left behind: the logger keeps it open";
    - use `t.TempDir()` for `logDir`.
  - In `internal/geminiinstall/setup.go:400`, change the error string to `"gemini settings are never removed"` (staticcheck ST1005). No test asserts on that string.
- [ ] **4. Run them and see them pass.**
  - `isolated go test -race -count=20 ./internal/sessionquiet/`
  - `isolated go test -run TestPruneFailureKeepsSaveAndIsLogged ./internal/config/`
  - `isolated go test -run 'TestLockSharedExistingCreatesNothing' ./internal/installruntime/` (the new test only, as the Mac rules require)
  - `GOOS=windows isolated go vet ./internal/sessionquiet/ ./internal/config/ ./internal/geminiinstall/ ./internal/installruntime/`
  - `golangci-lint run ./internal/geminiinstall/`, if v2.12.2 is installed. Otherwise the CI Lint job proves it.
  - Windows proof:
    - `go test -run TestConcurrentWriters -count=50 ./internal/sessionquiet` on Go 1.25 and 1.26;
    - the prune test on both versions.

    Both need the CI-only pull request (Decision 8).
  - If `TestConcurrentWriters` still fails on Windows, report it. The lock gives writers no priority (`lock.go:52-93`), so readers may starve them on the lock itself. Do not just raise the time limits; that needs its own design.
- [ ] **5. Commit.** Make two commits:
  - `fix(quiet): order session-store readers and writers with a cross-process lock`;
  - `test(config): close the logger before TempDir cleanup; lint: lower-case Gemini error`.

## Task 1: Pi and Qoder screens, Go side

**What the engine honours, verified from code. This decides the controls.**

| Agent | Settings file | Events | Desktop on/off | Sound and volume | Title |
|---|---|---|---|---|---|
| Pi | the binding's `GlobalConfig`, symlink refused (`piauthority/authority.go:141-167`); profile `/agents/pi` (`internal/config/edits.go:48`) | `task_complete`, `api_error`, `question` (`internal/pievent/consumer.go:66-77`) | `IsStatusDesktopEnabled` (`pievent/consumer.go:167`) | yes: `cmd/claude-notifications/pi_composition.go:31-35` → `notifier.SendDesktopContext`; sound at `send_context.go:106-123` and `send_context_darwin.go:43` | from the status config (`presentation.go:48-49`) |
| Qoder | the shared file: `NewHandlerWithSource` → `config.LoadForAgentQuiet(pluginRoot, agent)` (`internal/hooks/hooks.go:120`); root from `QODER_PLUGIN_ROOT` (`cmd/claude-notifications/command_hooks.go:212-224`) | `task_complete`, `question`, `permission_request`, `plan_ready`, `agent_error`, `api_error_overloaded` (`internal/hooks/qoder_policy.go`, `classification.go:42-71`) | the same hook handler as Claude | yes: the same handler, `delivery.go:258` | yes: the same handler |

- **Qoder sound files.** The Qoder package ships only five cues, with no packs (`internal/qoderpackage/build.go:166-172`):
  - `task-complete.mp3`
  - `review-complete.mp3`
  - `question.mp3`
  - `plan-ready.mp3`
  - `error.mp3`
- So on the Qoder tab, a bundled sound outside those five shows as missing, and packs are not offered.
- **Pi sound files.** Pi resolves sounds against `RuntimeRoot` (`authority.go:158`), so the Pi tab lists `engine.Sounds(o.RuntimeRoot)`.
- **Play on the Pi and Qoder tabs: two stated limits.**
  - Play runs another engine with `AGENT_NOTIFICATIONS_ROOT=<that engine's folder>` (`desktop/engine/engine.go:182`). So a sound under the `${AGENT_NOTIFICATIONS_ROOT}` placeholder previews the same-named file from the Claude or Codex engine's folder, not from Pi's `RuntimeRoot` or Qoder's package. The five built-in cues are the same files.
  - A machine with Pi or Qoder but no Claude Code or Codex engine has nothing to play with. Play stays disabled, with the existing text "Play and Send test need the Claude Code or Codex engine…" (`sounds.ts:243`). Settings can still be changed.

**Files:** as in the wave table.

**Interfaces.**

- *Consumes:*
  - `installruntime.ReadPolicySnapshot` and `ReadOwnership`;
  - `portable.Binding` (`internal/agentnotify/portable/locator.go:31-36,91`);
  - `qoderinstall.ConsumerID` (`internal/qoderinstall/native.go:14`), read as a string constant. The `desktop` module must not import `qoderinstall`, because `inspect.go:11` imports notifier.
  - `settings.read`, `apply`, `cursorEnv`-style OverrideEnv (`desktop/settings/cursor.go:47-53`).
- *Produces:*

```go
// internal/observerpolicy/pi.go — moved verbatim from piauthority.channelChoices (channels.go:19-42).
func PiChannels(route json.RawMessage) (desktop, webhook, exists bool, err error) // err is ErrDenied
// A separate Pi check; Recorded (cursor.go:22-30) is NOT widened, because copilotvscodeinstall's
// recorded() wrapper reaches local_proof.go:178 and gate.go:82, which rely on it to refuse other integrations.
func PiRecorded(s installruntime.PolicySnapshot, b portable.Binding) bool
// = b.Integration == portable.Pi && !s.Installation.Recovery && s.Installation.Ledger.PendingMutation == nil &&
//   portable.ExactCommittedBinding(s.Installation.Ledger, b)   // the check piauthority itself uses (refresh.go:62)
// internal/observerpolicy/route.go — the Qoder parser moved from qoderinstall/inspect.go:63-79.
func RouteChannels(route json.RawMessage, key string) (desktop, webhook bool, err error)
// desktop/settings/settings.go
func LoadIn(file, root, agent string) (View, error)                                  // read only; never initialises or creates file
func SaveIn(file, root, agent, revision string, changes []Change) (View, error)
// agentEvents gains:
//   "pi":    {"task_complete", "question", "api_error"}
//   "qoder": {"task_complete", "question", "permission_request", "plan_ready", "agent_error", "api_error_overloaded"}
// desktop/engine/observer.go: Observer.Agent may now be "pi" or "qoder"; same states and reasons (observer.go:29-33).
```

**Behaviour.**

- **Pi discovery.**
  - The app scans `portable:*` bindings whose `Integration == portable.Pi`, the same loop as Cursor (`observer.go:86-95`).
  - Consent is `observerpolicy.PiRecorded(s,b)` plus `PiChannels(s.Fields["route"]).desktop`. `piauthority.channelChoices` becomes a one-line wrapper that maps `observerpolicy.ErrDenied` to its own `ErrDenied`.
  - `Config` is `b.GlobalConfig` and `RuntimeRoot` is `b.RuntimeRoot`.
  - The observer is `damaged` when the snapshot fails, the file is a symlink or another non-regular file (`Lstat`), or two Pi bindings name different files.
  - A **missing** file is not damage: Pi then runs on `{}` (`piauthority/authority.go:150-151`). The observer stays managed. `Load("pi")` returns this plain-words error, which the tab's existing load-error box shows (`sounds.ts:272`): "Pi has no settings file yet, so it uses the defaults. This app only changes an existing file: <path>."
    - The app cannot create the file. `config.ApplyEdits` refuses an absent file (`internal/config/store.go:384-385`), and the app never writes the file itself.
- **Qoder discovery.**
  - The ledger must have consumer `"qoder-notifications"`. Consent is `RouteChannels(s.Fields["route"], "qoderNotifications")`.
  - The observer is `damaged` when the snapshot fails, `Installation.Recovery` is set, the ledger owner is not `"existing-installer"`, or the consumer does not have exactly two commands (`qoderinstall/inspect.go:108-117`). The engine's receipt, file and UAP checks (`:118-123`) are not repeated, so the tab can show as managed an install that Qoder itself refuses.
  - `Config` is left empty, because Qoder's `Load` and `Save` read the shared file through the normal snapshot env. `RuntimeRoot` is the consumer's.
- **App** (`desktop/app.go:63-115`):
  - For `"pi"`:
    - `Load` → `settings.LoadIn(o.Config, o.RuntimeRoot, "pi")`;
    - `Save` → `SaveIn(...)`;
    - `SoundList` → `engine.Sounds(o.RuntimeRoot)`.
  - For `"qoder"`:
    - `Load` and `Save` → the existing `settings.Load` and `Save` with the root of the first engine found (`a.root("")`);
    - `SoundList` → the same list with the `${AGENT_NOTIFICATIONS_ROOT}/sounds/packs/` entries removed.
  - For both, `o` comes from `a.observer(agent)` (`desktop/observer.go:49-64`), so an unmanaged agent returns its plain-words reason. `Play` uses the first engine that is not absent, by finding agent `""`.
- **Settings.**
  - `LoadIn` and `SaveIn` use `env.Vars[config.OverrideEnv] = file` and call `read` directly. They never call `EnsureInitialized` (`settings.go:72`).
  - In `read`, for agent `"qoder"`, a sound under the bundled placeholder whose base name is not one of the five cues gets `SoundMissing = true`.
  - Keep the five names in one slice, with a comment citing `build.go:166-172`. Do not import `qoderpackage`.

**Steps.**

- [ ] **1. Write the failing tests.**
  - `internal/observerpolicy`:
    - `TestPiChannelsMatchesPiAuthority`: table of valid input, missing key, extra key, null, a non-boolean value, and invalid JSON.
    - `TestRouteChannels`.
    - `TestPiRecordedRejectsOtherIntegrations`: Cursor and Copilot bindings give false, and `Recorded` still refuses a Pi binding.
  - Parity, in the owners' packages:
    - `piauthority/channels_leaf_test.go`: `TestChannelChoicesUsesLeaf`.
    - `qoderinstall/channels_leaf_test.go`: `TestQoderChannelsUsesLeaf`.
  - `desktop/engine/observer_test.go`, with the ledger written by the existing fixture helpers in that file:
    - `TestObserversListsPiFromBinding`;
    - `TestObserversListsQoderFromConsumer`;
    - `TestPiSymlinkedConfigIsDamaged`;
    - `TestPiMissingFileKeepsObserverManaged`;
    - `TestNoPiOrQoderWithoutLedger`, which creates a fake `~/.pi` and `~/.qoder` and no consumers, and expects no observer.
  - `desktop/settings/agentfile_test.go`:
    - `TestPiLoadReadsRecordedFile`: the shared file and the Pi file differ, and only the Pi file's values show.
    - `TestPiMissingFileExplainsAndCreatesNothing`: `LoadIn` returns the error above, and no file appears.
    - `TestPiSaveWritesAgentsPi`: the edit lands at `/agents/pi/...` in the Pi file, and the shared file is unchanged.
    - `TestQoderPackSoundIsMissing`.
  - `desktop/app_test.go`:
    - `TestSoundListQoderHasNoPacks`;
    - `TestLoadUnmanagedPiReturnsReason`.
- [ ] **2. Run them and see them fail.**

  ```bash
  isolated go test ./internal/observerpolicy/ ./internal/agentnotify/piauthority/ ./internal/qoderinstall/
  cd desktop && isolated go test ./engine/ ./settings/ .
  ```

  Expected: compile errors for `PiChannels`, `RouteChannels`, `LoadIn` and `SaveIn`, and missing observers.
- [ ] **3. Implement.**
  - Write the signatures above.
  - Update `agentEvents` and its comment (`settings.go:44-50`).
  - Leave `Recorded` unchanged.
- [ ] **4. Run them and see them pass.** Run the same commands, and also:
  - the dependency guard check;
  - `isolated go vet ./cmd/...`.
- [ ] **5. Commit.** `feat(desktop): Pi and Qoder sound screens read their own settings`.

## Task 2: Pi and Qoder screens, frontend

**Files:**
- `desktop/frontend/src/sounds.ts`
- `desktop/frontend/src/cuerows.ts`
- `desktop/frontend/src/setup.ts`
- `desktop/frontend/checks/cuetabs.check.ts`

**Interfaces.**

- *Consumes:*
  - the T1 behaviour of `App.Load`, `Save`, `SoundList` and `Play` for `"pi"` and `"qoder"`;
  - `ctx.observers` entries with `Agent` `"pi"` or `"qoder"`.
- *Produces* no new exports.

**Behaviour** (`sounds.ts` line numbers at the precondition commit):
- **Lists at 14-25:**
  - `events` gains `["agent_error", "Agent error", "danger-triangle-linear"]`. That icon exists (`icons.ts:18`).
  - `agents` gains `pi: "Pi"` and `qoder: "Qoder"`.
  - `agentIcons` gains `pi: "pi-logo"` and `qoder: "qoder-logo"`.
- **`observer(ctx)` (112)** returns only cue agents: `observed(agent) ? find(...) : undefined`. So Pi and Qoder are not drawn by `cues.ts`.
- **An unmanaged tab.** When the selected tab is `pi` or `qoder` and its observer is not `ObserverManaged`, `render` shows the head plus `box(o.Reason)` and nothing else.
- **`scoped(ctx)` (188)** returns every install on a `pi` or `qoder` tab, so Play works through any engine.
  - On those tabs `canTest` is false, the row's Send test button is not rendered, and the row button's label and title read "Title for X" instead of "Title and test for X" (`sounds.ts:233`).
  - The title field stays.
- **`limitText`** gets no new text.
- **`allNotes`** (`cuerows.ts:50-57`) gains these Pi lines:
  - when `SharedFile`: "Pi follows these settings unless its own tab overrides them.";
  - otherwise: "Pi uses another settings file, so changes here don't reach it."
  - Qoder follows the shared file like Claude, but plays only its five built-in cues. So it gets this line: "Qoder plays only the five built-in sounds, so a sound pack chosen here stays silent in Qoder."
- **`setup.ts`** (Preferences):
  - `names` (`setup.ts:9`) gains `pi: "Pi"` and `qoder: "Qoder"`.
  - The managed observer row (`setup.ts:47`) says "Plays only your system's default sound." That stays true for OpenCode and Cursor CLI. For `pi` and `qoder` it says "Uses the sounds, volume and titles on its Sounds tab." instead.

**Steps.**

- [ ] **1. Write the failing checks** in `cuetabs.check.ts`, against the fake `App`:
  - `pi tab loads with Load("pi")`;
  - `qoder tab shows agent_error row`;
  - `pi tab has no Send test`;
  - `unmanaged qoder shows only its reason`;
  - `All tab notes Pi's other file`;
  - `All tab notes Qoder plays no packs`;
  - `Preferences names Pi and Qoder and does not say "default sound" for them`.
- [ ] **2. Run** `cd desktop/frontend && node checks/cuetabs.check.ts`. Expected: assertion failures.
- [ ] **3. Implement** the behaviour above.
- [ ] **4. Run** `node checks/cuetabs.check.ts && node checks/cues.check.ts && npm run build`. Expected: all pass, and `tsc` is clean.
- [ ] **5. Commit.** `feat(app): Pi and Qoder tabs on the Sounds page`.

## Task 3: Gemini and Qoder quiet-from-chat opt-in

**Decided now:** a fresh install gets the quiet pieces only with `--chat-quiet`.
- This covers `setup-gemini install|update` and `setup-qoder install|update` with no previous receipt.
- `bin/bootstrap.sh:2705,2783` pass no flag, so the public installer's fresh installs get no quiet pieces.

**Waiting on the owner:** what an *existing* install gets on update.
- That is Decision 1 (existing installs) and Decision 5 (a user-edited Gemini entry).
- The owner answers both when approving this plan.
- **If either answer is missing, T3 builds the non-destructive behaviour:**
  - existing installs keep quiet-from-chat;
  - an edited entry is never overwritten or removed.
- The implementer builds only the branch the answers select, and writes only that branch's tests.

`keep` is whether the existing install has quiet today:
- Gemini: its receipt has `Server != nil`.
- Qoder: its package has `.mcp.json`, read from `receipt.PackageRoot` the way `installedQuietShape` does (`quiet_package_test.go:48`).

The effective setting is `quiet := r.Quiet || (keep && Decision1 != "remove")`.

| Install today | Update without `--chat-quiet`: Decision 1 unanswered or "keep" (default) | Update without `--chat-quiet`: Decision 1 "remove" | Update with `--chat-quiet` |
|---|---|---|---|
| Gemini, 3-spec receipt with our server entry | Unchanged: 3 specs and our entry. | The `AfterTool` hook and our entry are removed. The receipt goes back to 2 specs with `Server == nil`, the legacy shape `validReceipt` accepts (`receipt.go:124-134`). The kit drops the third group (plugin-kit `geminihooks/reconcile.go:99-105`, per the plan review). | Unchanged (`TestRefreshWithNewBinaryMovesQuietServer`). |
| Gemini, our entry edited by the user | Unchanged path: the existing error "restore or remove it" (`setup.go:349-350`). The entry is untouched. | Decision 5. Default (unanswered or "refuse"): the same existing error, and the entry is untouched. "Leave": the entry stays, our ownership is dropped (`Server == nil`, so later setup and remove no longer track it), and `Notice` says so. This is **not** what removal does: removal keeps the server receipt for a changed entry (`setup.go:345`), and that is possible there only because removal discards the whole receipt. | The existing error. |
| Gemini, 2-spec legacy receipt | Stays legacy. Nothing is added. | Stays legacy. | Migrates to 3 specs (today's `TestLegacyReceiptMigratesOnSetup`). |
| Qoder on macOS or Linux, package with the quiet hook and `.mcp.json` | Unchanged. | A package without them, through the normal UAP update. | Unchanged. |
| Qoder, `.mcp.json` edited by the user | Refused until the entry is restored. This is existing behaviour, M2 ruling 22. | The same. | The same. |
| Gemini or Qoder, `recover` | No change to the shape. Gemini recover only runs `installruntime.Recover` (`internal/geminiinstall/setup.go:73-74`). Qoder's `recoverInstallation` (`internal/qoderinstall/uap.go:274`) builds no package. | The same. | The flag is not read. |
| Qoder on Windows | No change, because there was never a quiet piece. | The same. | Refused: "chat quiet is not available for Qoder on Windows". |

- Under "keep", if the user deleted our Gemini entry but the receipt still has `Server`, an update without the flag adds it back. That is what an update does today (`setup.go:351-354`).
- For Qoder, any error other than "not found" when reading `.mcp.json` means keep. A `Pending` previous receipt is read the same way, with no special case.
- Nothing runs these setups automatically. The only callers are the two CLI commands and `bootstrap.sh` (plan review, "two Not verified items now settled").
- Under the default, the only way to turn chat quiet off for an existing install is to remove it and set it up again. That is stated in T6's docs.
- Session levels already stored stay in `internal/sessionquiet` and still apply. Removal keeps working for both shapes:
  - Gemini: `remove` already handles both (`setup.go:504+`, `TestLegacyReceiptInspectAndRemove`).
  - Qoder: proven by `TestQoderRemoveNoQuietInstall`.

**Files:** as in the wave table.

**Interfaces.**

- *Consumes:*
  - `hookSpecs` (`receipt.go:40-50`);
  - `planSettings` (`setup.go:322-376`);
  - `qoderpackage.BuildRequest` (`build.go:20-28`).
- *Produces:*

```go
// internal/geminiinstall/setup.go
type Request struct { /* existing fields */ Quiet bool } // setup.go:33-44
// Apply: quiet := r.Quiet || (previous != nil && previous.Server != nil && !removeOnUpdate)
// Specs = hookSpecs(...)[:2] when !quiet (setup.go:200); planSettings gains `quiet bool`.
// On every branch: when !quiet and there is no server receipt (fresh or legacy install), add nothing.
// Only if Decision 1 is "remove": when !quiet && op != Remove, present&&exact → ActionRemove;
// present&&!exact → existing "restore or remove it" error, or (Decision 5 "leave") keep the entry,
// return nil server and Notice; absent → return nil server.
// removeOnUpdate is a const set from the owner's answer; it is false by default.
// internal/qoderpackage/build.go
type BuildRequest struct { /* existing fields */ Quiet bool } // quiet pieces at :142 also require req.Quiet
// internal/qoderinstall/setup.go
type Request struct { /* existing fields */ Quiet bool } // GOOS=="windows" && Quiet → error
// buildPackage at :255 gets Quiet: r.Quiet || (previous has <PackageRoot>/.mcp.json && !removeOnUpdate)
// cmd: f.BoolVar(&r.Quiet, "chat-quiet", false, "add the quiet-from-chat server and hook") in gemini_setup.go:22-33 and setup_qoder.go:23-35
```

**Steps.**

- [ ] **1. Write the failing tests.**
  - `internal/geminiinstall/optin_test.go`:
    - always:
      - `TestInstallWithoutQuietAddsNoServer`;
      - `TestEditedEntryIsNeverTouched`: every built branch leaves an edited entry byte for byte;
      - `TestRemoveNoQuietInstall`.
    - default (Decision 1 unanswered or "keep"):
      - `TestUpdateWithoutFlagKeepsQuiet`;
      - `TestLegacyReceiptStaysWithoutQuiet`.
    - only if Decision 1 is "remove":
      - `TestUpdateWithoutQuietRemovesServerAndHook`: install with `Quiet: true`, update with `false`. Expect two hooks, no entry, and `Server == nil`.
      - Decision 5 "refuse" or unanswered: `TestUpdateWithoutQuietRefusesEditedEntry`.
      - Decision 5 "leave": `TestUpdateWithoutQuietLeavesEditedEntry`, in which the entry stays, a `Notice` is sent, and `Server == nil`.
  - In `quiet_server_test.go`, set `Quiet: true` wherever these tests build their `Request`:
    - `TestInstallAddsQuietServerAndHook`:71;
    - `TestInstallRefusesForeignQuietServer`:123;
    - `TestLegacyReceiptMigratesOnSetup`:201;
    - `TestLegacyMigrationRefusesForeignQuietServer`:217;
    - `TestPowerShellPlanInstallRefreshRemove`:239;
    - `TestRefreshWithNewBinaryMovesQuietServer`:295;
    - `TestRemoveAfterUserRemovedQuietServer`:319;
    - `TestRefreshAfterUserRemovedQuietServer`:330;
    - `TestUserEditedQuietServerIsLeftAlone`:343.

    Leave `TestLegacyReceiptInspectAndRemove`:185 unchanged.
  - `internal/qoderinstall/optin_test.go`, using `fixture`, `mustApply` and `installedQuietShape` from `quiet_package_test.go`:
    - always:
      - `TestQoderFreshInstallWithoutQuietHasNoServer`;
      - `TestQoderRemoveNoQuietInstall`;
      - `TestQoderChatQuietRefusedOnWindows`.
    - default: `TestQoderUpdateWithoutFlagKeepsQuiet`.
    - only if Decision 1 is "remove": `TestQoderQuietInstallUpdatesWithoutQuiet`. Install with `Quiet: true`, update with `false`, and assert `installedQuietShape == (nil, false)`.
  - In `quiet_package_test.go`, `TestQoderOldInstallMovesToQuietPackage`:67 sets `Quiet: true`.
  - `internal/qoderpackage/build_test.go`:
    - add `TestBuildWithoutQuietHasNoServer`;
    - `TestManagedHooksUseExactOwnedRuntimeEntrypoint`:197 sets `Quiet: true`.
- [ ] **2. Run them and see them fail.** `isolated go test ./internal/geminiinstall/ ./internal/qoderinstall/ ./internal/qoderpackage/`. Expected: compile errors on `Quiet`, then the new tests fail.
- [ ] **3. Implement** the signatures above. In the e2e `setup()` helper (`tests/integration/gemini_notifications_e2e.py:592-601`), add `--chat-quiet` inside the existing `if action in ("install", "update")` branch, so its quiet assertions (`:30`, `:350`) keep their meaning. Its help check (`:928-930`) tests flags with `in`, so a new flag does not break it. `bin/bootstrap_product_test.sh:682` expects the installer argv without the flag, which is unchanged.
- [ ] **4. Run them and see them pass.**
  - Run the same command.
  - Run `isolated go vet ./cmd/...`.
  - The e2e script is CI: `gemini-native-e2e.yml` and `gemini-desktop-linux.yml`.
- [ ] **5. Commit.** `feat(setup): quiet-from-chat for Gemini and Qoder is opt-in for new installs (--chat-quiet)`.

## Task 4: Terminal bell under Sound off

**Facts:**
- The terminal bell rings in one place only: `SendDesktop`, `internal/notifier/notifier.go:93`, gated by `!platform.IsMacOS() && n.cfg.IsTerminalBellEnabled()`.
- `muteSound` does not reach it.
- The Gemini, Cursor, OpenCode and MCP-runtime paths never call `SendDesktop`. Their Sound off already sends `Silent` (`geminievent/consumer.go:157`, `cursorevent/consumer.go:133`, `opencodeevent/composedconsumer.go:113`, `agentnotify/runtime/runtime.go:210`), so they ring no bell.
- Only the hook path (Claude, Codex, Qoder) and the Pi path are affected.

**Files:** as in the wave table.

**Interfaces.**

- *Consumes:*
  - `sendOptions` (`internal/notifier/options.go:13-22`);
  - the Sound off branch in `internal/hooks/delivery.go:234-237`;
  - `send_context.go:63-75`.
- *Produces:*

```go
// internal/notifier/options.go
func WithoutSoundOrBell() SendOption // sets muteSound and the new field noBell
// notifier.go:93 becomes: if !sendOpts.noBell && !platform.IsMacOS() && n.cfg.IsTerminalBellEnabled() {
// notifier.go: the two bell calls move behind  var ringTerminalBell = func(ctx context.Context) {...}  (test seam)
// hooks/delivery.go:235-237: gate.Silent appends WithoutSoundOrBell(); the DND (:244) and display-sleep (:255) appends stay WithoutSound().
// send_context.go:63-75: gate.Silent → WithoutSoundOrBell(); DND or display sleep alone → WithoutSound().
```

- One option rather than two keeps `optionCount == 1`, which `session_quiet_test.go:65` and `dnd_notify_test.go:113` assert.

**Steps.**

- [ ] **1. Write the failing tests.**
  - `internal/notifier/bell_option_test.go`:
    - `TestWithoutSoundOrBell`: `resolveSendOptions` gives both flags set.
    - `TestSoundOffSkipsTerminalBell`: `t.Skip` on darwin; mark it CI. Stub `ringTerminalBell` with a counter, enable the bell in config, call `SendDesktopContext` with a `sessionquiet.SoundOff` gate built like `session_gate_test.go:25`, and expect 0 rings. Positive control in the same test: under a `Notify` gate, expect 1 ring. Without the control, a return before `SendDesktop` would pass the test with no fix. To show no real banner:
      - set `Desktop.ClickToFocus = false`, so the Linux verified-terminal path (`notifier.go:~124-128`) is skipped;
      - give no `WithInstalledRuntime`, so native delivery stops before any effect, the premise `session_gate_test.go:30-31` states for macOS, which on Linux is unverified;
      - stub `beeepNotify` (`notifier.go:30`) with a no-op;
      - ignore the returned error and assert only the ring count.
  - `internal/hooks/hooks_test.go:527-545`: the mock also records `opts`.
  - `session_quiet_test.go`: `TestSoundOffRequestsNoBell`. The single option has the same `reflect.ValueOf(...).Pointer()` as `notifier.WithoutSoundOrBell()`. For that to hold, the constructor returns one package-level function value; a fresh closure per call may not compare equal.
  - `dnd_notify_test.go`: `TestDNDSilentKeepsBell`. Under DND the option is `WithoutSound()`.
- [ ] **2. Run them and see them fail.**

  ```bash
  isolated go test -run 'TestWithoutSoundOrBell|TestSoundOffSkipsTerminalBell' ./internal/notifier/
  isolated go test -run 'TestSoundOffRequestsNoBell|TestDNDSilentKeepsBell' ./internal/hooks/
  ```

- [ ] **3. Implement** the changes above.
  - Fix `docs/pi-notifications.md:83-84`: `sound_off` silences the desktop sound and, on Linux and Windows, the terminal bell. Under Do Not Disturb the bell behaves as before.
  - Leave `docs/DO_NOT_DISTURB.md:51-54` and `troubleshooting.md:358-360` unchanged.
- [ ] **4. Run them and see them pass.**
  - Run the same `-run` commands.
  - Run `isolated go vet ./internal/notifier/ ./internal/hooks/ ./cmd/...`.
  - `TestSoundOffSkipsTerminalBell` is proven only by Linux CI through the pull request (decision 3). The root module has never run on Windows (build report :23), so Windows is owner run item 4.
- [ ] **5. Commit.** `fix(notifier): Sound off also silences the terminal bell`.

## Task 5: OpenCode "ask first" spike (time box: 2 hours)

**What the sources show.** Read via fetch at OC1 = `anomalyco/opencode@v1.18.33` and OC2 = `@v2.0.21`. Line numbers are approximate.

- **V1 has a way to ask.**
  - The plugin `ToolContext` has `ask(input: AskInput): Promise<void>`, with `AskInput = {permission, patterns, always, metadata}` (OC1 `packages/plugin/src/tool.ts:20,23-28`).
  - `fromPlugin` bridges it to the host's `toolCtx.ask` (OC1 `packages/opencode/src/tool/registry.ts`, `ask: (req) => bridge.promise(toolCtx.ask(req))`).
  - The host calls `permission.ask({...req, sessionID, ruleset: merge(agent.permission, session.permission)})` (OC1 `packages/opencode/src/session/tools.ts:~81-89`).
  - `Permission.ask` waits on a deferred until the user replies. A rejection fails it with `RejectedError`. A rule matching nothing evaluates to `ask` (OC1 `packages/opencode/src/permission/index.ts`).
- **V1 probably does not prompt by default.**
  - Agent defaults begin with `"*": "allow"` (OC1 `packages/opencode/src/agent/agent.ts:~121`).
  - `evaluate` takes the last rule that matches, with `Wildcard.match(permission, rule.permission)`.
  - So a custom permission name such as `agent_chime_quiet` most likely resolves to `allow` with no prompt. The wildcard semantics are inferred, not read.
- **V2 shows no way for a plugin tool to ask.**
  - The plugin `ToolContext` has no `ask` (OC2 `packages/plugin/src/promise/tool.ts:11-14`).
  - The plugin permission API is `list`, `get` and `reply`, plus an `evaluate` hook (OC2 `packages/plugin/src/promise/permission.ts:7-23`).
  - Built-in tools assert inside their own execute (OC2 `packages/core/src/session/model-request.ts`, comment near the `tools.execute` call).
  - `tool.options.permission` is read only to hide a wholly denied tool (OC2 `packages/core/src/tool.ts:231`).

So asking first cannot be shown from sources for either version. This spike decides it. No build that applies without asking is planned. Whatever else passes, lead (b) is **required**: nothing is applied unless a permission prompt for that call was observed.

**Files:** `docs/plans/spikes/agent-chime-m3-opencode-ask.md` only. Scratch code stays outside the repo.

**Pass rule, judged per host version:**
1. With a default OpenCode config, plus only what the Agent Chime plugin itself sets in memory, calling the tool shows a permission prompt before the level changes, **and** the plugin can observe that prompt for this call (lead (b)).
2. Reject: the level is unchanged in the session store, and the tool call ends in an error.
3. Approve: the level is applied.
4. A second call prompts again. The plugin passes `always: []`.
5. The user's `opencode.json` is not written.

**Fail rule:** that host version registers no quiet tool. This matches today's "unqualified host registers no tool" (`agent-chime-m2-opencode.md:35`).

**Leads to try, in order:**
- **V1, lead (a): the plugin's `config` hook.**
  - The hook is called with `cfg` at OC1 `packages/opencode/src/plugin/index.ts:247`.
  - It adds `permission.agent_chime_quiet = "ask"` only when the user has not set that key.
  - Check whether agents built afterwards see it. It is not known whether `cfg` is the live object.
- **V1, lead (b), required: require evidence of a prompt.**
  - Refuse to apply unless a `permission.asked` event for this `callID` was seen before `ask` resolved. The plugin already listens to these events in its V2 reducer (`opencode-plugin/native-v2.mjs:96-102`).
  - The V1 event name and its `callID` field are unverified; step 1 settles them. If V1 emits no such event that the plugin can see, V1 fails.
  - When a user's own allow rule answers without a prompt, the call applies nothing, unless the owner answers Decision 7 the other way.
- **V2 lead:** `tool.options.permission` together with the `permission` `evaluate` hook. This works only if something asserts the permission on each call; find what does.

**Steps.**

- [ ] **1. Static check, 30 minutes.**
  - Read OC1 `util/wildcard.ts` and the `Config` service.
  - Read OC2 `packages/core/src/tool.ts` `execute` and `packages/schema/src/tool.ts`.
  - Find the V1 event a plugin receives when `Permission.ask` publishes `Event.Asked`, and whether it carries the tool `callID`.
  - Record a verdict with links.
- [ ] **2. Live check, 90 minutes, only if step 1 leaves a lead open.**
  - **Who runs it:** never a worker, because workers do not install or run agents. The orchestrator runs it, only after a yes to Decision 6. Without that yes it is the owner's (owner run list, item 6). The T5 worker stops after step 1.
  - **Downloads:** npm packages `opencode-darwin-arm64@1.18.33` (about 145 MB unpacked), `@opencode/cli-darwin-arm64@2.0.21` (about 180 MB unpacked, URL pinned in `scripts/opencode-native-pins.json`) and `@opencode-ai/plugin@1.18.33` with its dependencies (about 50 MB unpacked), each into a new `mktemp -d` prefix.
  - **Model:** `llama3.2` or `qwen3`, both already on this Mac. No model download.
  - **Isolation:** run each downloaded binary by absolute path under `isolated`, with every `OPENCODE_*` variable unset and auto-update and sharing off in the throwaway config. Never run the installed `~/.opencode/bin/opencode`, and never read or write the real OpenCode config.
  - **Test safety:** on macOS, set up the Agent Chime OpenCode integration without `--native-app` and without `--desktop`. Otherwise `cmd/claude-notifications/install_runtime.go:25,458` reaches `ReconcileNativeRegistration` and `lsregister`, which `isolated` does not contain.
- [ ] **3. Write the spike file:**
  - the verdict per version (PASS or FAIL);
  - evidence;
  - the exact `ask` call;
  - the config-hook code, if lead (a) passes;
  - the lead (b) event name and the field matched to `callID`.
- [ ] **4.** There is no code to test. The spike file is the result.
- [ ] **5. Commit.** `docs(spike): OpenCode quiet tool asks first — <verdict>`.

## Task 6: Docs, Windows note and MCP tab (Wave 2, after T3)

**Files:** as in the wave table.

**Interfaces.** *Consumes* the T3 flag name `--chat-quiet`. *Produces* none.

The shared sentence, new and used verbatim in both `README.md` and `mcpinfo.ts`: **"Quieting from chat has not yet been tried with real agents."** It is not in the docs today. It agrees with these existing lines, which stay as they are:
- `docs/gemini-notifications.md:44`: "Nothing has been run against a real Gemini CLI yet";
- `docs/pi-notifications.md:89-90`: "has not been run in a real Pi".

**Steps.**

- [ ] **1. Write the failing check.** In `sessions.check.ts`:
  - assert the MCP tab contains the shared sentence and `--chat-quiet`;
  - assert it no longer says "Gemini setup adds the server".
- [ ] **2. Run** `cd desktop/frontend && node checks/sessions.check.ts`. Expected: it fails.
- [ ] **3. Write the changes.**
  - `mcpinfo.ts:33`, the Gemini row: "Only `set_session_quiet`, and only if you ran Gemini setup with `--chat-quiet`, which adds the server and a hook to your user `settings.json`."
  - `mcpinfo.ts:34`, the Qoder row: "Only `set_session_quiet`, and only if you ran Qoder setup with `--chat-quiet` on macOS or Linux. Not on Windows."
  - `mcpinfo.ts:38`: append the shared sentence.
  - `README.md:20-26`: add the shared sentence, and say that Gemini and Qoder quiet-from-chat needs `--chat-quiet`.
  - `docs/gemini-notifications.md:31-45` and `docs/QODER.md:12-14,38-39,136-165`:
    - the quiet sections become opt-in;
    - add the update table from Task 3, in plain words, for the branch the owner chose. The default says: existing installs keep chat quiet, and to turn it off you remove and set up again;
    - say that the installer does not pass the flag.
  - `docs/INSTALLATION.md`, after the Windows note at :83, add one line: "On Windows, close Codex and Claude Code before you run setup, update or remove. A running agent can hold files the installer must replace."
- [ ] **4. Run** `node checks/sessions.check.ts && npm run build`. Expected: both pass.
- [ ] **5. Commit.** `docs: opt-in chat quiet, Windows close-first note, MCP tab status line`.

## Task 7: OpenCode quiet-from-chat that asks (Wave 3, only for host versions T5 passed)

**Files:**
- the M2 spike's follow-up list (`docs/plans/spikes/agent-chime-m2-opencode.md:21-30`):
  - `opencode-plugin/plugin.mjs`;
  - `process-registry.mjs`;
  - `protocol.mjs`;
  - new `cmd/claude-notifications/opencode_quiet.go`, registered in `main.go`;
  - a rebuilt `internal/opencodeplugin/dist/agent-notifications.js`, built in the same commit (`ci-ubuntu.yml:1733`);
  - `opencode-plugin/quiet.test.mjs`;
  - `cmd/claude-notifications/opencode_quiet_test.go`;
- plus `docs/opencode-notifications.md` and the OpenCode row of `mcpinfo.ts:36`.

**Interfaces.**

- *Consumes:*
  - T5's exact `ask` call;
  - its config-hook code, if any;
  - `sessionquiet.New(controlRoot).SetLevel("opencode", sessionID, level)`.
- *Produces:*
  - `opencode-quiet --protocol 1`, which reads stdin `{"protocol":1,"origin","sessionID","level"}`;
  - V1 `tool.set_session_quiet`, whose execute first `await`s `context.ask({permission:"agent_chime_quiet", patterns:[level], always:[], metadata:{level}})`. It then runs `opencode-quiet` **only if** a permission prompt for this `callID` was observed (lead (b)). Otherwise it applies nothing and returns: "OpenCode did not ask you, so nothing changed."
  - The tool is not registered for a host version that T5 failed.

**Steps.**

- [ ] **1. Write the failing tests.**
  - `quiet.test.mjs`:
    - `ask rejected → engine not run`;
    - `ask resolved, prompt observed for this callID → engine run once`;
    - `ask resolved, no permission.asked for this callID → engine not run` (a user allow rule, or a host that skipped the prompt);
    - `prompt observed for another callID → engine not run`;
    - `child session refused`;
    - `failed host version registers no tool`.
  - `opencode_quiet_test.go`:
    - `TestOpenCodeQuietSetsLevel`;
    - `TestOpenCodeQuietRejectsBadOrigin`.
- [ ] **2. Run them and see them fail.**

  ```bash
  node --test opencode-plugin/quiet.test.mjs
  isolated go test -run 'TestOpenCodeQuiet' ./cmd/claude-notifications/
  ```

- [ ] **3. Implement** per the M2 spike's list and the T5 verdict.
- [ ] **4. Run them and see them pass.** Also run `node --test opencode-plugin/plugin.test.mjs`, and rebuild the bundle with `build.mjs`.
- [ ] **5. Commit.** `feat(opencode): set_session_quiet asks before it applies`.

## Task 8: Gemini CLI on/off screen (Wave 3, self-contained, owner go-ahead first)

The owner confirms first, because Antigravity replaced Gemini CLI for consumer accounts. Label it "Gemini CLI" only (`docs/reviews/2026-12-04-gemini-antigravity-research.md`).

**What the engine honours:**
- Gemini reports `task_complete` and `permission_request` (`internal/geminievent/consumer.go:63-76`).
- It honours desktop on/off (`:148`) and system sound on/off (`:157`).
- The title is fixed ("Gemini CLI").
- It reads the shared file with profile `/agents/gemini` (`cmd/claude-notifications/gemini_event.go:139`, `edits.go:48`).
- So it gets switches only, the `cues.ts` screen.

**Files:** as in the wave table.

**Interfaces.**

- *Consumes:*
  - `desktopinstall.GeminiConsumerID` (`identity.go:20`);
  - the cue internals in `desktop/settings/cursor.go`.
- *Produces:*

```go
// internal/observerpolicy/gemini.go: func GeminiChannels(route json.RawMessage) (desktop, webhook bool, err error)
//   The tagged-struct decode of geminiinstall/setup.go:451-467, moved unchanged. It differs from RouteChannels:
//   keys match ignoring case and a null leaf is not an error. An empty route gives false, false, nil.
// internal/geminiinstall/setup.go:451-467 channels(data) → unmarshal data.route, then observerpolicy.GeminiChannels(route)
// desktop/settings/cursor.go: cursor-only bodies take an agent ("cursor" | "gemini"); new wrappers
func LoadGemini(src CursorSource) (CueView, error)
func SaveGemini(src CursorSource, revision string, changes []CueChange) (CueView, error)
// desktop/settings/cue.go:31-34 cueEvents["gemini"] = {"task_complete", "permission_request"}
// desktop/observer.go:67-89 LoadCues/SaveCues dispatch "gemini"; Observers() fills Config with the shared path
```

**Frontend:**
- `observed` (`sounds.ts:27`) includes `gemini`.
- `agents` and `agentIcons` gain `gemini: "Gemini CLI"` and `"gemini-cli-logo"`.
- `setup.ts` `names` (`:9`) gains `gemini: "Gemini CLI"`. Its managed row keeps "Plays only your system's default sound.", which is true for Gemini (`consumer.go:157`).
- `allNotes` gains this line when `SharedFile`: "Gemini CLI follows these switches unless its own tab overrides them. It ignores sound files, volume and titles."

**Steps.**

- [ ] **1. Write the failing tests.**
  - `internal/observerpolicy/gemini_test.go`: `TestGeminiChannelsKeepsParserBehaviour`: a table from `geminiinstall`'s cases, plus an empty route, a `null` leaf and a differently cased key.
  - `desktop/engine/observer_test.go`:
    - `TestGeminiNotDetectedFromHomeDir`: a fake `$HOME/.gemini/settings.json` exists, the ledger has no consumer, and no observer is listed.
    - `TestObserversListsGeminiFromConsumer`.
  - `desktop/settings/gemini_test.go`: `TestGeminiCuesWriteAgentsGemini`.
  - `cuetabs.check.ts`: `gemini tab uses LoadCues("gemini")`.
- [ ] **2. Run them and see them fail.**

  ```bash
  isolated go test ./internal/observerpolicy/ ./internal/geminiinstall/
  cd desktop && isolated go test ./...
  node frontend/checks/cuetabs.check.ts
  ```

- [ ] **3. Implement** the changes above.
- [ ] **4. Run them and see them pass.** Run the same commands, plus the dependency guard check and `npm run build`.
- [ ] **5. Commit.** `feat(app): Gemini CLI switches screen`.

---

## Owner run list (real agents and real Windows)

1. **Windows: updating or removing while the client is open.** Copied from `docs/reviews/2026-12-04-windows-update-codex-claude.md:98-117`. Use a throwaway Windows user profile so that the real `%USERPROFILE%\.claude` and `.codex` are never touched. Install Process Explorer or Sysinternals `handle.exe`.
   1. Install Agent Notify for Codex and for Claude through the normal setup, from release N.
   2. Open each client and start a chat so the MCP server spawns. Then record:
      - the image path, cwd and parent of each `claude-notifications.exe` and `agentplugins.exe`, using `handle.exe -p <pid>` or Process Explorer;
      - whether each one is under the UAP `ActivePath`;
      - whether `portable-shared-daemon` is running, and from which directory.
   3. With the chat still open, run setup with release N+1 so that the package digest changes. Record:
      - the exact error text;
      - whether `ActivePath`, the backup, the quarantine and the open journal under `OperationsDir` exist afterwards;
      - which files remain in the quarantine.
   4. Close the client and confirm the processes have exited. Run setup again and record whether it succeeds.
      - If it fails with "directory changed or replaced", that is case B. Delete the named quarantine, run setup again, and record the result.
   5. Repeat steps 2-4 with remove instead of update.
   6. Repeat everything twice:
      - once with the shared daemon killed first, to rule it out as a holder;
      - once on Codex with a version that ignores `cwd`, if one exists.
   7. Attach the logs under `docs/evidence/` and update the investigation file's verdict to: A only, B reachable, or works.
2. **Gemini CLI opt-in, with a real install from the current build:**
   - update without `--chat-quiet`: under the default, the hook and the server entry stay. If Decision 1 is "remove", they are gone and alerts still work.
   - a fresh install with the flag: the tool appears and the confirmation prompt shows.
3. **Qoder, macOS or Linux:** the same pair. `.mcp.json` keeps (default) or loses (Decision 1 "remove") our entry.
4. **Linux and Windows:** set a session to Sound off. Its next alert rings no terminal bell, and a DND-muted alert in another session still rings.
5. **App:**
   - view the Pi, Qoder and, after T8, Gemini CLI tabs against real installs;
   - Pi: a change shows up in the next Pi alert;
   - Qoder: a pack sound shows as missing.
6. **OpenCode:** T5 step 2, if Decision 6 is not a yes. Then the M2 items still open (`agent-chime-m2-opencode.md:32-35`).
7. **Windows CI-only pull request** (Decision 8): read the Windows results of T0's two tests on Go 1.25 and 1.26, then close it.
8. **Still open from M2:** `docs/reviews/2026-12-04-build-report-agent-chime-m2.md:46-55`.

## Not in scope

- Per-session sound or volume. Answered 2026-12-04: the four session levels are enough.
- Any chat tool that edits global settings.
- Grok and Antigravity adapters. The owner runs the Grok test first.
- Qoder on Windows, including Qoder quiet-from-chat there.
- Logo and Ollama work, which is done and arrives in the precondition commit.
- Send test on the Pi and Qoder tabs (Decision 3).
- Any Windows code change, such as a Restart Manager pre-flight (fix option 2 in the Windows investigation).

## Needs the owner

- **The installer still points at the original project.** The install path in `bin/bootstrap.sh` and the Claude `/init` step still download from it (`docs/reviews/2026-12-04-build-report-agent-chime-m2.md:60`).
- **There is no release yet.** Everything here reaches users only through a build from source until:
  - the signing key and the Apple notary secrets are set;
  - `chime-v0.1.0` is tagged.
- **The Gemini go-ahead** for T8.
- **Answers to Decisions 1 and 5 before Wave 1.** Without them, T3 builds the non-destructive default.
- **The engine CI on Ubuntu runs only on a push or a pull request** (decision 3: a pull request inside `k97/agent-chime` against a temporary base). T3's e2e and T4's Linux bell test need it.

## Decisions for the owner

The orchestrator posts these to Plannotator (Wave 0). Decisions 1 and 5 are needed before Wave 1. Any decision left unanswered gets the default stated.

**Answered 2026-12-04 in Plannotator.** These settle the list below:

| Decision | Answer | Effect |
|---|---|---|
| 1 | Keep | T3 builds the default branch only. `removeOnUpdate` stays false and no removal code or removal tests are written. |
| 2 | Skip | T8 is not built. |
| 3 | Not now | No Send test on the Pi and Qoder tabs. |
| 4 | Ship on the version that passes | T7 covers each version that passes T5. |
| 5 | Moot, because Decision 1 is keep | The existing "restore or remove it" path is unchanged. |
| 6 | The orchestrator runs T5 step 2, with the named downloads | Never a worker. |
| 7 | No | An allow rule without a prompt applies nothing. |
| 8 | Yes | The second CI-only pull request is opened after T0 merges, never merged, and closed once read. |

Also answered: commit and push `agent-chime/m1`, and push `agent-chime/m3` as work merges; review reports stay uncommitted. The four session levels are enough, so no per-session sound or volume is planned.

1. **What an update without `--chat-quiet` does to an existing Gemini or Qoder install that has chat quiet.** This includes the public installer.
   - *Default if unanswered:* keep. The install keeps chat quiet until it is removed.
   - *Alternative:* remove it on that update. That is what "opt-in until tried" means strictly, and the public installer's next run would do it for every current user.
   - *Recommendation:* keep. Nothing is taken from current users without a choice. The cost is that turning chat quiet off needs a remove and a fresh setup.
2. **Gemini CLI screen.**
   - *Recommendation:* build T8 only if you still use Gemini CLI with an API key or Workspace account. It is last and stands alone.
   - *Default if unanswered:* T8 is not built, even though Gemini CLI screens were ticked on 2026-12-04, before the Antigravity finding.
3. **Send test on the Pi and Qoder tabs.**
   - *Recommendation:* not now. It needs:
     - a root CLI change (`command_sample.go:40-43` accepts only claude and codex);
     - an env change in the app's fixed `invoke` (`desktop/engine/engine.go:182`);
     - a new binding.
   - Play and every setting work without it.
   - *Default if unanswered:* not added.
4. **OpenCode if the spike passes on one version only.** A version passes only if the plugin can see the permission prompt for that call. A prompt that appears on screen but that the plugin cannot see is a fail.
   - *Recommendation:* ship it on that version. The other version registers no tool, as unqualified hosts do today.
   - *Default if unanswered:* ship it on the version that passed.
5. **A user-edited Gemini server entry, on an update without the flag.** This matters only if Decision 1 is "remove".
   - *Default if unanswered:* refuse the update with the existing "restore or remove it" error. The entry is untouched, and that user's installer updates stop until they act. Skipping this question therefore does not give you the recommendation below.
   - *Alternative:* leave the entry, drop our ownership and say so. Updates continue, but setup and remove then no longer track that entry. Removal behaves differently: it keeps tracking a changed entry (`setup.go:345`).
   - *Recommendation:* leave and say so. Neither option overwrites or deletes the entry.
6. **Who runs the OpenCode live check (T5 step 2).**
   - *Recommendation:* the orchestrator runs it on this Mac. It downloads OpenCode 1.18.33 and 2.0.21 (about 145 MB and 180 MB unpacked) and `@opencode-ai/plugin` 1.18.33 with its dependencies (about 50 MB) from npm into temporary folders, uses `llama3.2` or `qwen3` already installed here, runs inside the `isolated` wrapper without the native app, and never touches your real OpenCode config.
   - *Default if unanswered:* nothing is downloaded or run, and the step is yours.
7. **Does your own OpenCode allow rule count as "asking first"?**
   - *Recommendation:* no. The tool applies a level only when it saw a prompt for that call. With an allow rule in place it changes nothing and says so.
   - *Alternative:* yes. Then an allow rule you wrote counts as consent, and lead (b) is relaxed for that case only.
   - *Default if unanswered:* no.
8. **A second temporary CI-only pull request, to verify the Windows fixes.**
   - It works like pull request #1: base at the merge-base with `main`, never merged, closed afterwards.
   - It is the only way to run T0's two Windows tests, because the root suites do not run on a branch push.
   - *Recommendation:* yes, opened after T0 merges, and closed once read.
   - *Default if unanswered:* nothing is pushed for it and no pull request is opened.

## Not verified

- **OpenCode.**
  - Every OC1 and OC2 line number above was read through a web fetch and is approximate.
  - That `Wildcard.match("agent_chime_quiet", "*")` is true is inferred.
  - Whether the V1 `config` hook's `cfg` is the live config is unknown.
  - Whether anything asserts a plugin tool's permission on each call in V2 is unknown.
- **Pi.**
  - Whether `RuntimeRoot` contains `sounds/` was not checked. If it does not, the Pi tab lists system sounds only.
  - Whether Pi setup always creates `GlobalConfig` was not checked. A missing file is handled: Pi uses defaults, and the tab explains it.
  - That a missing file gives `Identity{}` with no error was read for Unix (`internal/installruntime/path_unix.go:104-108,69-71`). The Windows `safeFingerprint` (`path_windows.go:118`) was not read. If it errors there, Pi refuses a missing file on Windows, and the Pi tab should say so instead.
- **The kit, on the opt-in paths.** Both items matter only if Decision 1 is "remove".
  - That the kit's UAP projection removes Qoder's `.mcp.json` entry when the new package lacks it is proven only by `TestQoderQuietInstallUpdatesWithoutQuiet`.
  - `geminihooks.Plan` dropping a missing group was read by the plan review (`reconcile.go:99-105`), not by me.
- **Test fixtures.** Where each Gemini test builds its `Request` was not checked, nor whether one shared helper sets the flag for all of them.
- **The Linux bell test.** That Linux delivery without an installed runtime stops before any effect was not traced. The test asserts only the bell count.
- **The session-store lock.** `installruntime.Lock`'s inode checks (`lock.go:69-81`) compare the open file with its path and do not depend on the folder. `validateLockFile` was not read on either system; the new test settles it. A fresh control root still accepts `sessions/` with a lock file in it, because `policy_config_only.go:98` checks only that the folder is private. Nor did I trace which Win32 call returns `ACCESS_DENIED` (triage "Not checked").
- **Qoder's previous shape.** That `receipt.PackageRoot/.mcp.json` reflects the installed package in production, and not only in tests, is unverified.
- **The review's citations.** `local_proof.go:178`, `gate.go:82` and `revoke.go:34` were confirmed by grep. `reconcile.go:99-105` was not.
- **Uncommitted files.** `sounds.ts` line numbers are from the uncommitted working copy and may shift by the precondition commit.
- **The V1 OpenCode event.** The V1 event name that carries `callID` for lead (b) is unknown until T5 step 1.
- **Commands.** No `go test`, build or app launch was run for this plan.

## Self-review

- **Spec coverage:**
  - items 1 → T1/T2, 2 → T8, 3 → T3, 4 → T5/T7, 5 → T4, 6 → T6 plus run list 1, 7 → T6; CI triage #1-#3 → T0;
  - plan review F1-F11 addressed as ruled: F1 (T3 branches and defaults), F2 (Wave 0 Plannotator), F3 (`PiRecorded`), F4 (lead (b) and Decision 7), F5 (`setup.ts`), F6 (missing Pi file), F7 (Play limits), F8 (CI guard copied), F9 (T5 safety), F10 (reading stated), F11 (`-run`, path, sentence, Qoder pack note);
  - Not in scope lists the five required exclusions;
  - Needs the owner names the installer origin and the missing release.
- **Constraints:** copied from both plans, including the `isolated` wrapper and the Mac test-safety rules. Every root package in the restricted list is run only with `-run` or compile-checked with `vet`.
- **File ownership:** no file is in two tasks of one wave. T0 is alone in Wave 0b, so its one line in `geminiinstall/setup.go` cannot collide with T3. Wave 3's T7 and T8 are disjoint. `qoderinstall/inspect.go` (T1) and `setup.go` (T3) are separate files. `geminiinstall/setup.go` is touched by T3 in wave 1 and by T8 in wave 3.
- **Placeholders:** none. Each test is named, each changed signature is given, and each command is exact. T7's plugin code depends on the T5 verdict by design.
- **Type consistency:**
  - `Quiet bool` is the same in `geminiinstall.Request`, `qoderinstall.Request` and `qoderpackage.BuildRequest`.
  - The `--chat-quiet` flag name is the same in T3 and T6.
  - `GeminiChannels(route)` exists only in T8; `RouteChannels(route, key)` only in T1.
  - Agent strings `"pi"`, `"qoder"` and `"gemini"` match `config` agent IDs (`edits.go:48`).
- **Smallest design:**
  - no new binding, no new `Observer` field and no receipt field. The previous quiet shape is read from what is installed.
  - one send option, two settings functions, and two store wrappers over `installruntime`'s existing lock, with one new export.
  - The non-destructive default needs no removal code at all.
