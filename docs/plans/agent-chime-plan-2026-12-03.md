# Agent Chime Implementation Plan (roadmap and milestone 1)

> **For agentic workers:** REQUIRED SUB-SKILLS: superpowers:dispatching-parallel-agents for the waves in section 8, with the per-task review of superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A macOS and Windows desktop app that sets notification sounds per event and per agent, on our fork of Agent Notifications.

**Architecture:** A nested Go module in `desktop/` (Wails) reads and writes settings through the engine's `internal/config`, and runs the installed engine binary for playback and test notifications, so the app needs no audio code of its own. The engine gains two small additions in M1: an opt-in per-agent write path and a `test-notification` command.

**Tech Stack:** Go 1.26 toolchain (root module stays `go 1.25.8`), Wails v3.1.0 (see D5), TypeScript without a UI framework.

**Spec:** `docs/plans/agent-chime-decisions-2026-12-03.md`; screens in `.design/agent-chime/INFORMATION_ARCHITECTURE.md`; visual design in `.design/agent-chime/DESIGN.md` with `mockups/index.html`.

---

## 1. Decisions (answered in plan review, 2026-12-03)

| ID | Decision |
| --- | --- |
| D1 | Publish unsigned Linux builds from the existing CI; Linux code stays untouched |
| D2 | New macOS bundle ID in our own namespace (`io.github.<GitHub login>.agent-chime` unless another is given before M4). Plugin IDs stay |
| D3 | Chat may set all four levels, including Mute all. Accepted risk: text an agent reads could ask it to mute a session and so hide its permission prompts |
| D4 | Replace the five bundled MP3s before the public release |
| D5 | Wails v3.1.0, proven by Task 3, falling back to v2.17.1 |
| D6 | M1 covers Claude Code and Codex. The other five agents' screens move to the TODO list |
| D7 | M1 ends by running our build with the real Claude and Codex |
| D8 | Create the public fork `agent-chime`; install Go 1.26 and Wails |
| D9 | Webhooks follow desktop under Quiet and stop under Mute all; "Sound off" leaves them on. No app self-update in v1 |
| D10 | Leave CC BY-SA sound themes out |
| D11 | Volume 0% turns Sound off and keeps the stored volume |
| D12 | M1 loads our engine into Claude with `claude --plugin-dir`, no install |
| D13 | No engine MCP server in Codex during M1 |
| D14 | Copy chosen files from the three starter sound sources, with a license record each |
| D15 | Stage-gate does not commit its review files |
| Screens | Wireframes in section 3 approved |
| D16 | Visual design follows the Dropbox Interface Guidelines, with Solar icons; no Dropbox typeface, logo or artwork |
| D17 | Native controls wherever the web view and Wails offer them (`DESIGN.md`) |
| Execution | Parallel waves (section 8), a fresh agent per task, with a review before each merge |
| Approval | Design (`mockups/index.html`), the meaning of native controls, deferring only the other five agents' screens, and the start of development: approved in plan review |

## 2. What each agent supports

This drives the screens: a control an agent ignores is not shown.

| Agent | Custom sound and title | Events | Settings file | Quiet by chat | Screens |
| --- | --- | --- | --- | --- | --- |
| Claude Code | Yes | task_complete, review_complete, question, plan_ready, session_limit_reached, api_error, api_error_overloaded, permission_request | Shared | Feasible | M1 |
| Codex CLI | Yes | task_complete, question, permission_request, session_limit_reached, api_error, api_error_overloaded | Shared | Feasible | M1 |
| Pi | Yes | task_complete, api_error, question | Path recorded at setup | Feasible (native tool) | TODO |
| Qoder | Yes | confirm when added | Shared | Needs a spike | TODO |
| OpenCode | OS cue only, fixed title | task_complete, question, permission_request, opencode_error | Own file, stays schema 1 | Needs a spike | Switches only ([agents plan](agent-chime-agents-plan-2026-12-03.md)) |
| Gemini CLI | OS cue only, fixed title | task_complete, permission_request | Shared | Needs a spike | TODO |
| Cursor CLI | OS cue only, fixed title | agent_stopping | Path recorded at setup | Needs a spike; its MCP server appears unable to start today | Switches only ([agents plan](agent-chime-agents-plan-2026-12-03.md)) |

These come from reading code and docs. Nothing has been compiled or captured live.

## 3. Screens

### Sounds (M1)

```
┌ Agent Chime ───────────────────────────────────────────────────────┐
│ Sounds     │  [ All agents ]  Claude Code   Codex                 │
│ Setup      │                                                      │
│            │  Notifications [on]   Sound [on]   Volume ───●── 80% │
│            │                                                      │
│            │  Event               Sound                      On   │
│            │  Task complete       [Glass ▾]      ▶  ⋯       [●]   │
│            │  Review ready        [Hero ▾]       ▶  ⋯       [●]   │
│            │  Question            [Ping ▾]       ▶  ⋯       [●]   │
│            │  Permission request  [Ping ▾]       ▶  ⋯       [●]   │
│            │  Plan ready          [plan-ready ▾] ▶  ⋯       [●]   │
│            │  Session limit       [error ▾]      ▶  ⋯       [●]   │
│            │  API error           [error ▾]      ▶  ⋯       [●]   │
│            │  API overloaded      [error ▾]      ▶  ⋯       [●]   │
│ ─────────  │                                                      │
│ Engine ok  │  Open system notification settings                   │
│ config.json│                                                      │
└────────────────────────────────────────────────────────────────────┘
Sound menu: Included │ System │ Choose file…
Row menu (⋯):  Title [✅ Completed]   Send test
```

### Sounds, one agent (M1)

```
  All agents   Claude Code   [ Codex ]
  Task complete   [Submarine ▾]  ▶ ⋯  [●]   Only Codex · Use default
  Question        [Ping ▾]       ▶ ⋯  [●]
```

### Setup (M1 status only, M3 install and update)

```
  Agent         Engine                      Settings
  Claude Code   Agent Chime build  ✓        ~/.claude/…/config.json
  Codex         Original release   !        same file
                Send test needs the Agent Chime build.
```

### Sessions (M2)

```
  New sessions start as  [ Notify ▾ ]
  Agent    Session                 Last seen   Level
  Claude   api-server · main       now         [Notify|Sound off|Quiet|Mute all]
  Codex    web · fix/login         12 m        [Notify|Sound off|Quiet|Mute all]
```

### Library, Noise, Webhooks (M3)

```
  Library   [Import…]        Noise  (agent tabs)            Webhooks  (agent tabs)
  ▸ Included (5)             Subagent alerts        [off]   Enabled [off]
  ▸ UI SFX · minimal   ▶     Only when unfocused    [off]   Service [Slack ▾]
  ▸ Kenney Interface   ▶     Delay                  [0 s]   URL     [••••••••]
  ▸ Your files         ▶     Repeat suppression     [12 s]  [Send test]
```

## 4. Roadmap

Each of M2 to M4 gets its own detailed plan before it starts, because spikes change their tasks.

| Milestone | Delivers | Main work |
| --- | --- | --- |
| M1 | Sounds screen working against your own Claude and Codex | Tasks below |
| Early spikes (during M1, time-boxed to a day each) | Answers that could change decision 12 or M4 | S1: install over an existing original Claude install (`bin/bootstrap.sh:431` rejects it today; can Claude re-point the source?). S2: do CI and signing gates pass on a plain fork? (needs D8) |
| M2 | Per-session quiet and Sessions page | One shared level helper wired at the four delivery paths (`internal/hooks/delivery.go`, the Gemini/Cursor/Pi composers, OpenCode's composed consumer, MCP `notify` in `internal/agentnotify/runtime/runtime.go`); a `PreToolUse` deny hook for Claude MCP `notify`; routine allowlist (task_complete, review_complete, agent_stopping, MCP info and progress) so unknown events still alert; Cursor checks native status so errors survive Quiet; Codex reads `_meta.sessionId` and returns `session_unavailable` without it; Claude `PostToolUse` hook; Pi native tool; spikes for OpenCode, Gemini, Qoder, Cursor, each failure becoming a TODO in the spec; two files per session under the control root `sessions/`, private ACLs on Windows, prune at 30 days |
| M3 | Library, Noise, Webhooks, Setup | Imports copied to `<user config dir>/agent-chime/sounds`, rejected if over 32 MiB, 30 s or longer, or a symlink; copy chosen files from UI SFX (`minimal`), Kenney Interface Sounds and akx/Notifications into `sounds/packs/<source>/` with a license record each (D14) |
| M4 | Public release | Our slugs, URLs, manifests and channels; version above 1.51.5; migration from the original; Team ID, bundle ID, certificate and owner gates; signing and notarization; full GPL text, modification notice, replaced CLA, rebrand, promo removed; replace MP3s; Windows Do Not Disturb (`internal/notifier/dnd_windows.go`, wired into both `IsDoNotDisturb` and `desktopDNDContext`, fail open); keep desktop sources out of the Claude plugin payload before our first release (`marketplace.json` uses `"source": "./"`), so they are never shipped and need no cleanup; Windows labelled beta |

### TODO later

- App screens for Pi, Qoder and Gemini CLI, using the per-agent settings sources in section 2.
- Quiet by chat for any agent whose M2 spike fails.
- **Cursor CLI chat quiet.** Not built: no primary source shows that the legacy Cursor CLI (`cursor-agent`) hands a chat request the `conversation_id` its `stop` hook is gated on. It would take: accepting `cursor` in `agentNotifyFlags`, `mcp.Run` and `sharedrpc.Serve`; a `cursor` adapter whose `set_session_quiet` only answers `requested`; an owned `afterMCPExecution` hook beside `stop` in `internal/cursorinstall` (which today accepts only `stop`, `plan.go:79`) that writes `sessionquiet` level for `cursor` and the hook's `conversation_id`; and a real CLI run proving that hook fires with the same ID as `stop`. Cursor CLI is now the legacy CLI beside the unified Grok Build CLI, so confirm it is still worth targeting first. Sessions page switch works.
- Before the public release (from the milestone 1 reviews): prune the per-save settings backups and debounce volume saves; run `ci-ubuntu`, `ci-macos` and `ci-windows` on the engine changes; use `CREATE_NO_WINDOW` and case-insensitive sound matching on Windows; stop losing queued or uncommitted edits (window close, load error, failed reload); wrap `render` in `try/finally`; show and clear overrides that hold only `desktop.*` keys; explain every refused schema upgrade; make Play's 10 s limit agree with M3's 30 s sounds; settle the minimum macOS version, app icons, bundle ID (D2 spelling), `desktop/README.md`, and the Wails asset task that restores MIT. The notifier build fix changes the `swift-notifier` tree pinned in `scripts/testdata/pi-native/macos-helper.json`: the Pi macOS workflows need a newly signed helper and pin.

## 5. Global Constraints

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

## 6. Review Focus

1. The settings file changes while the app is open (hand edit, `/settings` wizard): the save is refused, the view reloads, nothing is overwritten. Tests in Task 4.
2. The settings file is invalid or holds unknown fields: invalid shows the error and path without rewriting; unknown fields survive a save. Tests in Task 4.
3. First per-agent override on a schema 1 file with volume 0: the agent does not suddenly go silent or loud. Test in Task 4.
4. A chosen sound file is later moved or deleted: the row shows "File missing" instead of the name. Test in Task 4.
5. The installed engine is the original release or absent: editing works; with the original, Play works and Send test explains why it cannot; with none, both explain. No test reports success. Tests in Tasks 2 and 5.
6. On Windows the web view has no native switch: every on/off control must still read, focus and toggle correctly as a checkbox. Test in Task 6.

Known limit: an app opened from Finder or Explorer does not see shell variables such as
`AGENT_NOTIFICATIONS_CONFIG`. The app always shows which settings file it is editing.

---

## 7. Milestone 1 tasks

### Task 1: Prerequisites and baseline

Needs D8. Steps 1 and 2 were done on 2026-12-03: `k97/agent-chime` is `origin`, `upstream` has its push URL disabled (this also covers `main`, which tracks it), Go 1.27.4 is installed and Wails is at `~/go/bin/wails3`.

- [x] **Step 1:** Create the fork with `gh repo fork 777genius/agent-notifications --fork-name agent-chime --clone=false`, then in the clone rename `origin` to `upstream` and add the fork as `origin`. Verify: `git remote -v` shows both.
- [x] **Step 2:** Install Go 1.26 and the Wails v3.1.0 CLI following the install page at tag `v3.1.0`. Verify: `go version` prints 1.26 or later; `wails3 doctor` reports no missing requirement.
- [x] **Step 3:** Run the baseline on the untouched code: `isolated go test ./internal/config/... ./internal/sounds/... ./cmd/claude-notifications/...` (wrapper in section 5). Record any failure in the spec as pre-existing. Verify: result recorded.

### Task 2: Engine additions

**Files:**
- Modify: `internal/config/edits.go`, `cmd/claude-notifications/main.go` (dispatch and usage)
- Create: `cmd/claude-notifications/command_sample.go`
- Test: `internal/config/edits_agents_test.go`, `cmd/claude-notifications/command_sample_test.go`

**Interfaces:**
- Produces: `config.Edits{Set, Remove, AllowAgents bool}` with tag `json:"-"`.
- Produces: CLI `test-notification --probe` prints `agent-chime-engine 1`, exit 0. `test-notification --agent claude|codex --status <event>`: exit 0 sent, 1 failed, 2 usage (including an unknown agent or event), 3 skipped because desktop notifications are off.
- Produces: `func runSample(args []string, out, errOut io.Writer, send func(*config.Config, analyzer.Status) error) int`

- [ ] **Step 1: Write the failing config tests**

```go
// schema 1 input: {"notifications":{"desktop":{"volume":0.5}},"future":1}
// TestAllowAgentsUpgradesAndOverrides: set /schemaVersion=2 and
//   /agents/codex/notifications/desktop/volume=0.2 with AllowAgents
//   -> SchemaVersion()==2; codex volume 0.2; claude volume 0.5; "future" kept
// TestAgentsRejectedWithoutOptIn: same edits, AllowAgents false -> ConfigInvalid
// TestAllowAgentsRejects (table): /agents/opencode/..., /agents/nobody/...,
//   /agents/claude, /agents/claude/notificationz/x, value null,
//   /schemaVersion=1, remove /schemaVersion -> each ConfigInvalid
// TestRemoveOverrideRestoresDefault
```

- [ ] **Step 2:** `go test ./internal/config/ -run 'Agents|Override'` — Expected: FAIL (unknown field `AllowAgents`).
- [ ] **Step 3:** Extend `editParts(pointer string, allowAgents bool)`. With the flag, accept `/schemaVersion` (value `2`, set only) and `/agents/<claude|codex|qoder|pi|cursor|gemini>/<notifications|statuses|debug>/…leaf`, type-checking the tail against `Config`.
- [ ] **Step 4:** `go test ./internal/config/` — Expected: PASS, including the existing rejection test in `agents_test.go`.
- [ ] **Step 5: Write the failing command tests**

```go
// --probe -> exit 0, stdout "agent-chime-engine 1\n", send not called
// --agent nobody --status question -> 2
// --agent claude --status bogus -> 2, send not called
// desktop.enabled=false -> 3, send not called
// valid -> 0, send called once with "question"
// send returns error -> 1
// all under testenv.Set(t, t.TempDir())
```

- [ ] **Step 6:** `go test ./cmd/claude-notifications/ -run Sample` — Expected: FAIL (undefined `runSample`).
- [ ] **Step 7:** Implement. Load with `config.LoadForAgent(getPluginRoot(), agent)`, check `cfg.GetStatusInfo`, set `CLAUDE_PLUGIN_ROOT` if unset. The real sender calls `notifier.New(cfg).SendDesktop(status, "Test notification from Agent Chime", "agent-chime-test", cwd, notifier.WithoutFocus())` then `Close`.
- [ ] **Step 8:** Run both test commands — Expected: PASS. Run `/simplify`, then commit `feat(engine): per-agent edit path and test-notification command`.

### Task 3: Desktop module and Wails proof

**Files:**
- Create: everything the scaffold writes under `desktop/` (`go.mod`, `go.sum`, `main.go`, `Taskfile.yml`, `build/`, `frontend/`, and the rest), `desktop/config_import_test.go`, `.github/workflows/desktop.yml`
- Modify: `.gitignore`

**Interfaces:**
- Produces: module `github.com/777genius/agent-notifications/desktop`, `go 1.26.0`, with `replace github.com/777genius/agent-notifications => ../`.

- [ ] **Step 1:** Write `config_import_test.go`: `TestImportsEngineConfig` calls `config.Resolve(config.SnapshotEnv())` under `testenv.Set` and asserts a non-empty path.
- [ ] **Step 2:** Scaffold the vanilla TypeScript template per the v3.1.0 quick start into `desktop/`; set module path and `replace`. In `main.go` remove the template's hidden-inset title bar, translucent backdrop and fixed dark background, so the window has the system's own title bar and follows the system theme. Delete the template's bundled font and logo assets and every reference to them.
- [ ] **Step 3:** In `.gitignore` add negations so `desktop/build/` sources and frontend lockfiles are tracked, and make sure `desktop/bin/`, `desktop/frontend/dist/` and `node_modules/` are ignored, and add `bin/ClaudeNotifier.app.managed-runtime.json` beside the other ignored notifier files. Verify: `git status --ignored desktop` lists exactly output and dependencies as ignored.
- [ ] **Step 4:** Add one bound method `Ping() string` and show its result in the window. From a fresh clone of the branch: build the frontend first (the Go build embeds the ignored `dist/`), then `cd desktop && go test ./...` — Expected: PASS. `wails3 build` — Expected: an app whose window shows the `Ping` result. `git diff --exit-code go.mod` at the root.
- [ ] **Step 5:** Add the workflow: macOS and Windows runners; frontend build, then `go test ./...` and `wails3 build` in `desktop/`. Root `./...` skips nested modules. `desktop.yml` triggers on pushes to `agent-chime/**` and on pull requests. Before the first push, leave Actions off on the fork, then enable them and disable every inherited workflow except `ci-ubuntu`, `ci-macos` and `ci-windows` (`gh workflow disable <name> -R k97/agent-chime`); release, signing and review workflows stay disabled until M4. The workflow disabling and the push are done by the orchestrator after wave A merges (section 8), not by this task's agent. Verify then: the `desktop` run is green on both systems.
- [ ] **Step 6:** If v3 cannot build or bind on either OS, record why and switch to v2.17.1 before continuing. Commit `build(desktop): add Wails module`.

### Task 4: Settings service

**Files:** Create `desktop/settings/settings.go`; test `desktop/settings/settings_test.go`.

**Interfaces:**
- Consumes: `config.Edits.AllowAgents` (Task 2).
- Produces:

```go
type Event struct {
    Status, Title, Sound string
    Enabled, Overridden, SoundMissing bool
}
type View struct {
    Path, Source, Revision, Agent string // Agent "" means all agents
    DesktopEnabled, SoundEnabled bool
    Volume float64
    DesktopOverridden map[string]bool // keys "enabled", "sound", "volume"
    Events []Event
}
type Change struct {
    Status string // "" for desktop-wide fields
    Field  string // "sound" | "title" | "enabled" | "volume"
    Value  json.RawMessage
    Inherit bool  // remove the agent override
}
func Events(agent string) []string // section 2 lists, "" returns Claude's
func Load(root, agent string) (View, error)
func Save(root, agent, revision string, changes []Change) (View, error)
```

A change with `Status ""` maps `enabled`, `sound`, `volume` to `/notifications/desktop/<field>`; event fields map to `/statuses/<status>/<field>`; both are prefixed with `/agents/<agent>` when `agent` is set. A volume of 0 is written as `sound: false` with the stored volume unchanged (D11); a volume above 0 while sound is off writes both `sound: true` and the volume. The first per-agent override upgrades the shared file to schema 2; the pre-write backup is the way back for an older reader.

`root` is the bundle root of the selected agent; for all agents, Claude's, else Codex's, else empty. With an empty root, `SoundMissing` stays false for `${...}` paths.

- [ ] **Step 1: Write the failing tests**, each under `testenv.Set`:

```go
// TestLoadCreatesAndListsEvents: no file -> Load("") creates it; 8 events; Load("codex") 6
// TestSaveWritesOnlyThatLeaf: unknown field "future" survives; only the question sound differs
// TestSaveRawPath: "${AGENT_NOTIFICATIONS_ROOT}/sounds/error.mp3" stored and returned unexpanded
// TestAgentOverride: Save("codex") -> schema 2; codex Overridden; "" and "claude" unchanged
// TestInheritRemovesOverride
// TestUpgradeKeepsVolumeZeroMeaning: schema 1 volume 0 + first override -> global volume stored 1.0
// TestStaleRevision: file edited in between -> errors.As *config.Error ConfigConflict; bytes unchanged
// TestInvalidFile: Load errors with the path in the message; bytes unchanged
// TestSoundMissing: absolute path that does not exist -> SoundMissing true
// TestVolumeZeroTurnsSoundOff: schema 1, volume 0 saved -> sound false, stored volume unchanged
// TestVolumeAboveZeroTurnsSoundOn: sound false, volume 0.4 saved -> sound true, volume 0.4
// TestUnsetWebhookEnvStillLoadsAndSaves: enabled webhook url "${UNSET}" -> Load and Save succeed, url bytes unchanged
// TestUnimportedBundleSettingsRefused: customized <root>/config/config.json, no canonical file
//   -> Load errors with config.ConfigLegacyImportRequired; no file is created
// TestDesktopOverrideShownAndInherited: codex volume override -> DesktopOverridden["volume"];
//   Change{Status:"", Field:"volume", Inherit:true} removes it
// TestTemplatePathsUnchanged: "${CLAUDE_PLUGIN_ROOT}/sounds/question.mp3" returned byte for byte (runs on Windows CI too)
```

- [ ] **Step 2:** `cd desktop && go test ./settings/` — Expected: FAIL (undefined).
- [ ] **Step 3:** Implement with `config.ValidationAssets(root)` as the assets for load, init and edits (an app opened from Finder lacks shell variables), and `_, legacy := config.ConsumerContext(root)` passed as `Legacy` to both load and init, as `internal/codexsetup/config.go` does, so unimported bundle settings are refused and never shadowed. Use `ReadDocumentSelection` (`ReadSnapshot: config.ReadFileSnapshot`), `EnsureInitialized`, `ApplyEdits`. Booleans and volume come from the effective view. Sound and title strings come from `Document.Raw()` (agent override, then global); only a key absent from the file takes the default. Detect overrides from `Raw()["agents"]`. When upgrading, include `/schemaVersion` in the same batch.
- [ ] **Step 4:** Run — Expected: PASS. `/simplify`, commit `feat(desktop): settings service`.

### Task 5: Engine locator, sounds and actions

**Files:** Create `desktop/engine/engine.go`; test `desktop/engine/engine_test.go`.

**Interfaces:**
- Consumes: Task 2's CLI.
- Produces:

```go
type State string // "ready" | "original" | "absent"
type Install struct{ Agent, Root, Binary string; State State }
type Runner func(ctx context.Context, bin string, env []string, args ...string) (string, error)
func Discover(goos, home string, getenv func(string) string, run Runner) []Install // claude, codex
func (i Install) Play(ctx context.Context, run Runner, sound string, volume float64) error
func (i Install) SendTest(ctx context.Context, run Runner, status string) error
func Sounds(root string) []sounds.SoundInfo // built-in and system
```

`Install` may keep an unexported `goos` field for that rule. `Runner` returns the process error unchanged; read the exit code with `errors.As` against `interface{ ExitCode() int }`. The registry is `{"version":2,"plugins":{"claude-notifications-go@claude-notifications-go":[{"scope":"user","installPath":"/abs/path"}]}}`; take the first `user` entry, else the first. Claude root: `AGENT_CHIME_CLAUDE_ROOT` if set (for M1's `--plugin-dir` run), else `installPath` of `claude-notifications-go@claude-notifications-go` in `<CLAUDE_CONFIG_DIR or ~/.claude>/plugins/installed_plugins.json`. Codex root: `<CODEX_HOME or ~/.codex>/claude-notifications-go`. Binary: `bin/claude-notifications`, on Windows `bin/claude-notifications-windows-amd64.exe`. `Play` runs `play-sound <path> --volume <v>` after expanding both root placeholders; the original release has that command, so `Play` works for `ready` and `original`. `SendTest` needs `ready`, which on macOS also requires `bin/ClaudeNotifier.app`. Both calls set `CLAUDE_PLUGIN_ROOT` and `AGENT_NOTIFICATIONS_ROOT`. `Sounds` returns bundled sounds as `${AGENT_NOTIFICATIONS_ROOT}/sounds/<file>`, never as a versioned absolute path; system sounds stay absolute.

- [ ] **Step 1: Write the failing tests** with a fake home and fake `Runner`:

```go
// no registry, no codex dir -> both "absent"
// registry present, probe output "agent-chime-engine 1" -> "ready"
// probe returns error -> "original"
// Play expands "${CLAUDE_PLUGIN_ROOT}/sounds/x.mp3" and passes args ["play-sound", path, "--volume", "0.50"]
// SendTest exit 3 -> error "desktop notifications are off"
// Play on "original" -> runs; Play on "absent" -> error, run not called
// SendTest on "original" or "absent" -> error naming the state, run not called
// darwin, probe ok but no ClaudeNotifier.app -> SendTest error naming the notifier
// AGENT_CHIME_CLAUDE_ROOT set -> that root is used
// Sounds: a bundled file is returned in placeholder form
// malformed registry -> "absent", no panic
```

- [ ] **Step 2:** Run — Expected: FAIL. **Step 3:** Implement; give each run a 10 s timeout. **Step 4:** Run — Expected: PASS. Commit `feat(desktop): engine locator and actions`.

### Task 6: Sounds and Setup screens

Build to `.design/agent-chime/DESIGN.md` and `mockups/index.html`; they outrank any general style guidance. Run the `designer` skill's closing checklist on the finished screens.

**Files:**
- Create: `desktop/app.go`, `desktop/ossettings.go`, `desktop/ossettings_test.go`, `desktop/frontend/src/{sounds.ts,setup.ts,icons.ts}`, `desktop/THIRD_PARTY_NOTICES.md`, `.design/agent-chime/screens/*.png`
- Modify: `desktop/main.go` (register the bound service and give it `app`), `desktop/frontend/index.html`, `desktop/frontend/src/{main.ts,style.css}`, `desktop/frontend/public/`, generated `desktop/frontend/bindings/`

**Interfaces:**
- Consumes: `settings.*`, `engine.*`.
- Produces bound methods: `Installs()`, `Load(agent)`, `Save(agent, revision, changes)`, `SoundList(agent)`, `Play(agent, sound, volume)`, `SendTest(agent, status)`, `ChooseSoundFile()`, `OpenOSSettings()`.
- `ChooseSoundFile() (string, error)` uses `app.Dialog.OpenFile().AddFilter("Sounds", "*.mp3;*.wav;*.flac;*.ogg;*.aiff").PromptForSingleSelection()`; a cancelled dialog returns `("", nil)` and changes nothing. On Windows Wails reports cancel as an error whose message is `cancelled by user`; map that message to the same result and return every other error.
- `func osSettingsCommand(goos string) (string, []string)`: darwin `open x-apple.systempreferences:com.apple.Notifications-Settings.extension`; windows `rundll32 url.dll,FileProtocolHandler ms-settings:notifications`.

- [ ] **Step 1:** Write `TestOSSettingsCommand` for both values and an empty result for other systems. Run — FAIL. Implement. Run — PASS.
- [ ] **Step 2:** Copy the mockup's `:root` token values into `style.css`, but switch light and dark with `@media (prefers-color-scheme: dark)` rather than `light-dark()`, which older macOS web views lack; use the system font stack and load nothing from the network. Build each control as the native one in `DESIGN.md`, keeping the window's own title bar. Generate `icons.ts` from `mockups/solar-icons.json`, only the icons used, and put the line "Icons: Solar by 480 Design, CC BY 4.0" on Setup and in `desktop/THIRD_PARTY_NOTICES.md`, with the source and license links from `DESIGN.md`. Where `"switch" in HTMLInputElement.prototype` is false, add the `no-switch` class so checkboxes are sized correctly. Verify: with the class forced on and the `switch` attribute removed, every on/off control toggles by mouse and keyboard. This imitates Windows; the real Windows interface stays untested.
- [ ] **Step 2b:** Build only the Sounds and Setup views; the sidebar lists only those two, and the mockup's Sessions view, later items and state toggles are not built. Build the screens from section 3. A stored `${CLAUDE_PLUGIN_ROOT}/…` path and the `${AGENT_NOTIFICATIONS_ROOT}/…` form from `Sounds` are the same sound and must show as selected. Every control with an override on an agent tab, including volume and the master switches, shows "Only <agent>" and "Use default". Picking a sound plays it once and saves immediately; a conflict reloads and says so; the last view and agent tab are remembered; below 720 px the sidebar collapses. On `All agents`, Play uses the first install with an engine and Send test the first ready one. Do Not Disturb is not a control in M1: macOS shows "Focus settings apply automatically".
- [ ] **Step 3:** Build the engine so the fake installs have a binary: `go build -o bin/claude-notifications-$(go env GOOS)-$(go env GOARCH) ./cmd/claude-notifications`. Build the frontend first (a fresh worktree has no `dist/`), then `cd desktop && isolated go test ./... && wails3 build`. Prepare fake installs pointing at the clone in `$CHIME_ISO/claude` and `$CHIME_ISO/codex` (section 5), launch through `isolated` (it replaces `HOME` too), and check: change a sound, play it, add and remove a Codex override, edit the file externally and confirm the conflict notice. Save light, dark and narrow screenshots in `.design/agent-chime/screens/` and compare them with `mockups/shots/`.
- [ ] **Step 4:** Accessibility, inside the same isolated setup (`isolated wails3 dev` with the fake installs, never against the real profile): on/off state is not shown by color alone; change a sound, play it and toggle an event using only the keyboard; in the web inspector's accessibility tree every control has a name. Steps 3 and 4 need a person at the screen: the implementer reports which checks it could not run, and the orchestrator runs those with the user.
- [ ] **Step 5:** `/simplify`, commit `feat(desktop): sounds and setup screens`.

### Task 7: Use it for real

Needs D7, D12, D13. Apply `principal-engineering` first. As checked on 2026-12-03, neither Claude nor Codex on this Mac has the notification plugin installed; check again before starting.

- [ ] **Step 0:** Before anything real is touched, do Task 6's on-screen checks in the throwaway profile (`dev-build.sh`): change a sound and play it; add and remove a Codex override; edit the settings file from outside and see the conflict notice; change a sound, play it and toggle an event with the keyboard only. Verify: each one passes.
- [ ] **Step 1:** Find the settings file with `go run ./cmd/claude-notifications config path`. For each path below, record "exists" or "absent", and copy every one that exists into a dated backup folder outside the repo: the settings file, `~/.codex/hooks.json`, `~/.codex/config.toml`, `~/.codex/claude-notifications-go`, `~/.cache/claude-notifications-go` (the hook wrapper's stamp folder; on 2026-12-03 it existed with `verified-version` 1.40.1), `~/Library/Application Support/agent-notifications` (install ledger and notifier copy), `~/.claude/claude-notifications-go` (the Claude wrapper writes `plugin-root` there). Also list every `<settings file>.*` file beside it (each save keeps a `.backup-*` copy, and there is a `.lock`), and check the settings file for `statuses.*.desktop` keys: an event switched off that way still shows as on in the app and "Use default" cannot clear it. Verify: the record lists all seven and any such files and keys.
- [ ] **Step 2:** Build without touching the tracked symlink: `go build -o bin/claude-notifications-darwin-arm64 ./cmd/claude-notifications`. `make build-notifier` (ad-hoc signed), then copy `ClaudeNotifier.app` and `ClaudeNotifier.app.managed-runtime.json` from `swift-notifier/` into `bin/`. Verify: `bin/claude-notifications test-notification --probe` prints `agent-chime-engine 1`; `bin/claude-notifications version` shows the version in `.claude-plugin/plugin.json` (the hook wrapper force-installs the original release on a mismatch; a plain build matches because both come from `config.ConsumerVersion`); `git status --porcelain bin` is empty.
- [ ] **Step 3, Claude:** start a session with `claude --plugin-dir <clone>`. Verify: one real turn produces our notification, and the binary's version and probe are unchanged afterwards (the hook wrapper downloaded nothing).
- [ ] **Step 4, Codex:** `./bin/claude-notifications setup-codex --plugin-root . --skip-agent-notify --dry-run`, review the listed changes, then run it without `--dry-run` and trust the hooks in `/hooks`. Stop and record the output if either command exits non-zero.
- [ ] **Step 5:** Launch the app from a shell with `AGENT_CHIME_CLAUDE_ROOT=<clone>`. Start the app's binary directly from that shell with an absolute root (opening the app bundle drops the variable). Setup shows both engines as ready. Send a test for each agent and confirm you see and hear it. Finish one real turn in each.
- [ ] **Step 6:** Write the rollback in `docs/plans/` and test it for Codex. For each Step 1 path: if it existed, restore it from the backup; if it was absent, delete what was created. Never delete a path recorded as existing without restoring it. If the settings file was absent at Step 1, also delete every `<settings file>.*` file that was not there before: a leftover `.backup-*` without the main file makes the engine and the app fail with `ConfigRecoveryRequired`. For `hooks.json` and `config.toml`, diff against the backup first and keep changes other tools made since. Claude needs only a session without `--plugin-dir` plus these restores. Building the notifier and setting up Codex register `ClaudeNotifier.app` with macOS: unregister every copy this task created with `/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -u <path to the app>`. Verify: a real Codex turn after rollback produces no notification, and each path matches its Step 1 record.

---

## 8. How milestone 1 is built

Parallel agents where tasks share no files; everything else in order. Nothing starts before this plan is approved.

| Wave | Tasks | Runs | Starts when |
| --- | --- | --- | --- |
| 0 | On `agent-chime/planning`, commit `.design/agent-chime/` and `docs/plans/agent-chime-{decisions,plan,sound-sources}-2026-12-03.md` (not `docs/reviews/`, per D15); branch `agent-chime/m1` from it | Orchestrator | Approval |
| A | Task 2 (engine) and Task 3 (desktop module) | Two agents in parallel | Wave 0 |
| B | Task 4 (settings service) and Task 5 (engine locator) | Two agents in parallel | Wave A merged |
| C | Task 6 (screens) | One agent | Wave B merged and the `desktop` workflow green on the fork |
| D | Task 7 (real use) | Orchestrator with you; never in parallel | Wave C merged |

Rules for every wave:

- Each parallel agent works in its own git worktree under `../agent-notifications-wt/<task>` on a branch `agent-chime/m1-<task>`, and touches only the files its task lists.
- An agent commits on its own branch and never pushes or merges. It reports the commands it ran and their output.
- A separate reviewer checks each task against its text before the orchestrator merges it into `agent-chime/m1`. After each merge the orchestrator reruns that wave's tests on the merged branch; for wave B it also runs `go mod tidy` in `desktop/`.
- Only the orchestrator pushes, only to `origin` (the fork). Task 3's workflow check happens after wave A is merged and pushed: turn Actions off on the fork before the first push, push, turn Actions on, disable every inherited workflow except `ci-ubuntu`, `ci-macos` and `ci-windows`, then trigger `desktop`. If a step needs the GitHub web page, the orchestrator asks you.
- A task that fails review twice, or needs a file outside its list, stops the wave and comes back to you.
