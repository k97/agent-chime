# Agent Chime More Agents Implementation Plan

> For agentic workers: execute task by task with `superpowers:subagent-driven-development`. Steps use checkboxes. Baseline: branch `agent-chime/m1` at `18a9e060`; create `agent-chime/agents` from it.

**Goal:** A user can see and control OpenCode and Cursor CLI notifications in the app, knows what Ollama can and cannot do, and the owner has everything needed to decide in one sitting whether Grok Build and Antigravity adapters get built.

**Architecture:** OpenCode and Cursor already deliver through narrow "observer" consumers, so the app lists them as a separate `Observer` type read from the install ledger (never as an `engine.Install`) and gives them a switches-only screen. Cursor settings are written to the file recorded at setup through `config.ApplyEdits`; OpenCode's managed file is written only by its installed engine binary. New adapters (Grok Build, Antigravity) are each gated by an owner-run, time-boxed spike and, if they pass, are built on the shared hook handler so they get per-event sounds.

**Tech Stack:** Go (root module, `go.mod` unchanged), Wails v3.1.0 with vanilla TypeScript in `desktop/`, POSIX `sh` for spike capture.

**Spec:** `docs/plans/agent-chime-plan-2026-12-03.md` (sections 1, 2, 3, 4 "TODO later", 5, 6), `docs/plans/agent-chime-decisions-2026-12-03.md`, `.design/agent-chime/INFORMATION_ARCHITECTURE.md`, `.design/agent-chime/DESIGN.md`, `docs/AGENT_SUPPORT_MATRIX.md`, `docs/opencode-notifications.md`, `docs/cursor-notifications.md`.

## What "support" means per agent

| Asked for | Engine today | This plan | Per-event custom sound | What the UI shows |
|---|---|---|---|---|
| OpenCode (V1) and OpenCode 2 | Done; one plugin, consumer and settings file for both | One "OpenCode" tab | **No.** OS default cue only, fixed title | Notifications, System sound, four event switches |
| Cursor (now reportedly Grok Build) | Cursor CLI `stop` event only | One "Cursor CLI" tab | **No.** OS default cue only | Notifications, System sound, one event switch |
| "Grok Code": the `grok` terminal agent | Nothing | Spike S1, then follow-on F1 | Possible if built on the shared handler | Nothing until an adapter exists |
| Google Antigravity | Nothing | Spike S2, then follow-on F2 | Possible; only "done" and "error" are known to be reachable | Nothing until an adapter exists |
| Ollama | Nothing; it runs models and no hook was found | A doc and one note in Preferences | Not applicable | No tab, no controls |

The "no" for OpenCode and Cursor comes from the observer design (`notification.InformationalDesktopRequest`), not from the agents. A control an agent ignores is not shown: no sound menu, volume, title, Play or Send test on these tabs.

Order, by value over risk: screens for engines that already work (Tasks 1 to 6), Ollama text (Task 7), spike kits (Task 8), then owner work (Tasks 9 to 11) and follow-ons.

## Global Constraints

Copied verbatim from section 5 of the existing plan.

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

**One stated exception to "all settings writes go through `config.ApplyEdits`".** OpenCode's own settings file is a managed policy file. The app writes it only by running the installed engine's `config edit --target opencode --expect-revision`, which applies `config.ApplyManagedOpenCodeEdits`. Calling that function inside the app would fail for a plugin installed by any other release, because it re-renders the caller's embedded plugin and requires the same hash as the installed one. The app still never writes the file itself.

## Review Focus

| # | Failure the user would feel | Pinned by |
|---|---|---|
| 1 | A Cursor switch edits the shared file while the Cursor engine reads another one, so nothing changes, or other agents change | Task 4, `TestCursorEditsTheRecordedFileOnly` |
| 2 | OpenCode or Cursor leaks into "All" (Play, Send test, root choice), or the user believes "All" changes reach OpenCode | Task 6, `TestObserverNeverBecomesAnInstall`; Task 5, `allNotes` assertions |
| 3 | Switches that do nothing: desktop consent was off at setup, or sound controls the agent ignores are shown | Task 5, `no-consent renders no input` assertions |
| 4 | A save overwrites newer settings, or claims failure after the engine already wrote | Task 3, `TestOpenCodeStaleRevisionNeverRunsEdit`, `TestOpenCodeEditErrors` (its "timeout" and "canceled" rows), `TestOpenCodeKilledEditIsUncertain`, `TestOpenCodeReloadFailureAfterEditIsUncertain` |
| 5 | An older or damaged OpenCode engine shows editable switches that fail on every save | Task 3, `TestOpenCodeOldEngineIsReadOnly` |

Not testable tonight, and probably the largest user-visible risk: `grok` reads Claude Code's and Cursor's hook files, so a user may already get extra or wrongly labelled alerts from Agent Chime inside Grok. Spike S1 line P2 answers it.

---

## Task 1: Engine prerequisites for the screens

**Files**
- Modify: `internal/copilotvscodeinstall/policy.go`
- Create: `internal/copilotvscodeinstall/consent_channels_test.go`, `internal/config/observer_leaves_test.go`

**Interfaces**
- Consumes: `ReadCursorConsent(s installruntime.PolicySnapshot, b portable.Binding) (Consent, error)`, `config.ApplyRawEdits`.
- Produces: `func (c Consent) Channels() (desktop, webhook bool)`. As built, the app reads consent through `internal/observerpolicy` instead, so the final fix wave removed `Channels` and its test: nothing outside the test called it.

**Steps**
- [ ] Failing test, plus a check of an assumption Tasks 3 and 4 rest on:

```go
func TestCursorConsentChannels(t *testing.T) {
	f := newCursorFixture(t)
	s, err := installruntime.ReadPolicySnapshot(cursorContext(t), f.b.ControlRoot)
	if err != nil { t.Fatal(err) }
	c, err := ReadCursorConsent(s, f.b)
	if err != nil { t.Fatal(err) }
	if d, w := c.Channels(); d || w { t.Fatal("fresh binding must be off") }
	if d, w := (Consent{desktop: true}).Channels(); !d || w { t.Fatal("channels not reported separately") }
}

func TestObserverCueLeavesAreEditable(t *testing.T) { // package config
	d, err := ParseDocument([]byte(`{"schemaVersion":1,"notifications":{"desktop":{"enabled":true,"sound":false}}}`), "/x/agent-notifications.json", true)
	// err == nil
	next, err := ApplyRawEdits(d, Edits{Set: map[string]json.RawMessage{
		"/statuses/opencode_error/enabled":   json.RawMessage("false"),
		"/notifications/desktop/sound":       json.RawMessage("true"),
		"/notifications/desktop/systemSound": json.RawMessage("true"),
	}}, ValidationAssets(""))
	// err == nil
	assets := ValidationAssets("")
	assets.Agent = AgentOpenCode
	cfg, err := next.Effective(assets)
	// err == nil; cfg.IsSystemSoundEnabled(); !cfg.IsStatusEnabled("opencode_error"); cfg.IsStatusEnabled("question")
}
```

- [ ] `isolated go test ./internal/copilotvscodeinstall/ -run '^TestCursorConsentChannels$'`; expect build failure `Channels undefined`.
- [ ] `isolated go test ./internal/config/ -run '^TestObserverCueLeavesAreEditable$'`; expect pass already (no `opencode_error` default exists, so this is the check). If it fails, stop the wave and report: fixing it is a config change this plan did not size.
- [ ] Add the accessor. It returns the two recorded fields; the zero value is off.
- [ ] Both commands pass. Run `/simplify`, commit `feat(cursor): expose recorded consent channels`.

## Task 2: Discover observer agents

**Files**
- Create: `desktop/engine/observer.go`, `desktop/engine/runio.go`, `desktop/engine/observer_test.go`, `desktop/internal/observertest/observertest.go`
- Modify: `desktop/go.mod`, `desktop/go.sum` only if the new imports require it

**Interfaces**
- Consumes: `installruntime.CheckPrivateControlRoot`, `ReadPolicySnapshot`, `OwnedFile`, `Fingerprint`; `opencodeinstall.RegisteredFromSnapshot`, `ChannelsFromSnapshot`; `portable.Binding`; `copilotvscodeinstall.ReadCursorConsent` and Task 1's `Channels`.
- Produces:

```go
type ObserverState string
const (
	ObserverManaged   ObserverState = "managed"    // registered and desktop allowed
	ObserverNoConsent ObserverState = "no-consent" // registered, desktop not allowed at setup
	ObserverDamaged   ObserverState = "damaged"    // registered, installation does not check out
)
type Observer struct {
	Agent       string        // "opencode" | "cursor"
	State       ObserverState
	Reason      string        // plain words; "" when managed
	ControlRoot, RuntimeRoot, Config, Binary string // Binary only for a verified OpenCode engine
	SharedFile  bool          // set by the app: Config is the shared settings file
}
// Observers lists registered observer agents; an unregistered agent is not listed.
// A missing control root is an empty list; one that is not private is an error.
func Observers(ctx context.Context, goos, goarch, controlRoot string) ([]Observer, error)

type RunnerIO func(ctx context.Context, bin string, stdin []byte, args ...string) (stdout, stderr string, err error)
func ExecRunnerIO(ctx context.Context, bin string, stdin []byte, args ...string) (string, string, error)
// Run refuses unless o.Binary is set. Limit: 10 s, but 20 s for `config edit`.
func (o Observer) Run(ctx context.Context, run RunnerIO, stdin []byte, args ...string) (string, string, error)

// package observertest (temp dirs only; skips on Windows)
func OpenCode(t testing.TB, desktop bool) (controlRoot string)
func Cursor(t testing.TB, desktop bool) (controlRoot, config string)
```

`engine.Runner`, `ExecRunner`, `Install` and `Discover` do not change.

**Pinned rules**
- Call `CheckPrivateControlRoot` before trusting anything under the control root. The ledger names a binary the app will run, so this is a trust boundary.
- OpenCode is listed when the ledger has consumer `opencode-notifications`. `Binary` is `Commands[0]` only if all hold: absolute; a regular file by `Lstat`; equal to `<RuntimeRoot>/claude-notifications-<goos>-<goarch>[.exe]` (`RegisteredFromSnapshot`); its SHA-256 equals the ledger's owned identity; the plugin identity matches `OpenCode.BundleSHA256`. Otherwise damaged with `Binary` empty. Desktop consent comes from `ChannelsFromSnapshot`. `Config` is `<controlRoot>/agent-notifications.json`.
- Cursor: ledger consumers `portable:*` whose `Registration` decodes to a `portable.Binding` with integration `cursor`. `ReadCursorConsent` must succeed, `ControlRoot` must match and `GlobalConfig` must be an existing regular file, else damaged. Several Cursor bindings collapse to one entry only if their file and consent agree; otherwise damaged.
- Reason strings. no-consent: `Desktop notifications weren't allowed when <name> was set up. Run its setup again with desktop allowed.` damaged: `<name> is registered but its installation doesn't check out. Run its setup again.` conflicting profiles: `More than one Cursor profile is set up with different settings. Change them through Cursor setup.`
- `ExecRunnerIO` keeps `ExecRunner`'s `hideConsole(cmd)` and one-second `WaitDelay`, so Windows shows no console window.
- The edit limit stays above the engine's own 5 s `config.MutationTimeout`, so the app does not kill a commit that is still within its budget.
- Only the default control root is searched. A setup with a custom `--control-root` is not shown (documented limit).

**Steps**
- [ ] `observertest.OpenCode` follows `internal/opencodeinstall/setup_test.go`: `opencodeinstall.Apply` with `GOOS: "linux", GOARCH: "amd64"` (so no macOS native step), a fake ELF carrying both writer-protocol markers, and a local `BundleRenderer` that marshals its arguments; `desktop=false` installs webhook only. `observertest.Cursor` follows `newCursorFixture`: a sibling commit that owns `primary`, then the binding's registration with `CursorPolicyPatch`; `GlobalConfig` is a temp schema 2 file.
- [ ] Failing tests:

```go
// TestObserversListOnlyWhatIsRegistered
got, err := Observers(ctx, "linux", "amd64", filepath.Join(t.TempDir(), "none")) // nil error, len 0
root := observertest.OpenCode(t, true)
got, _ = Observers(ctx, "linux", "amd64", root) // len 1; Agent "opencode"; State managed
// Binary ends "claude-notifications-linux-amd64"; Config == filepath.Join(root, "agent-notifications.json")
// TestOpenCodeWithoutDesktopConsent: State no-consent
// TestOpenCodeBinaryRefusals, each on a fresh fixture: append a byte to the binary; replace it
// with a symlink to a copy; delete it. Each: State damaged, Binary "", Run errors and the fake runner has 0 calls.
// chmod 0777 on the control root: error, len 0.
// TestCursorObserver: Cursor(t,true) managed and Config == the fixture file; Cursor(t,false) no-consent;
// remove the file: damaged.
// TestRunIOKeepsStreamsApart (skip on Windows): ExecRunnerIO(ctx, "/bin/sh", []byte("in"), "-c", "cat; echo err >&2; exit 3")
// stdout "in", stderr "err\n", ExitCode 3
```

- [ ] From `desktop/`: `isolated go test ./engine/`; expect `undefined: Observers`.
- [ ] Implement.
- [ ] `isolated go test ./engine/` and `isolated env GOOS=windows go vet ./engine/ ./internal/...`; expect pass. Run `/simplify`, commit `feat(desktop): discover OpenCode and Cursor observers`.

## Task 3: OpenCode settings through the installed engine

**Files**
- Create: `desktop/settings/cue.go`, `desktop/settings/opencode.go`, `desktop/settings/opencode_test.go`

**Interfaces**
- Consumes: `config.Inspection` (JSON of `config inspect`), `config.ParseDocument`, `Document.Effective`; the package's `desktopOn`.
- Produces:

```go
type Cue struct{ Status string; Enabled, Overridden bool }
type CueView struct {
	Agent, Path, Revision string
	DesktopEnabled, SystemSound bool // SystemSound is cfg.IsSystemSoundEnabled()
	DesktopOverridden, SoundOverridden bool
	ReadOnly string // why saving is unavailable; "" means editable
	Events []Cue
}
type CueChange struct {
	Status string // "" for the two master switches
	Field  string // "enabled" | "sound"
	On, Inherit bool
}
func CueEvents(agent string) []string // opencode: task_complete, question, permission_request, opencode_error; cursor: agent_stopping
// Engine runs the verified OpenCode binary.
type Engine func(ctx context.Context, stdin []byte, args ...string) (stdout, stderr string, err error)
type OpenCodeSource struct{ ControlRoot, Config, RuntimeRoot string }
func LoadOpenCode(ctx context.Context, src OpenCodeSource, run Engine) (CueView, error)
func SaveOpenCode(ctx context.Context, src OpenCodeSource, run Engine, revision string, changes []CueChange) (CueView, error)
```

**Pinned behaviour**
- Load order: first `config inspect --target opencode --control-root <root> --json` for the revision, then read `Config` (regular file, at most 64 KiB). In that order any change in between makes the next save conflict.
- Values come from `Effective` with agent `opencode` and plugin root `RuntimeRoot`.
- Inspect failing, invalid or without a revision: the view still shows the file's values, `Revision` is empty and `ReadOnly` is `The installed OpenCode engine can't open these settings for editing (<code>). Update it with setup-opencode.`
- Save: inspect again; a different revision returns `config.ConfigConflict` without running edit. Otherwise `config edit --target opencode --control-root <root> --stdin --expect-revision <r>` with stdin `{"set":{...}}`.
- Edit errors: a known code on stderr is returned as `*config.Error` with that code and `Path`. A timeout, a killed process or unreadable stderr is `config.ConfigCommitUncertain`. Both reach the frontend's existing reload branch. For `ConfigCommitUncertain` and `ConfigRecoveryRequired` the message starts `If OpenCode alerts stop, run setup-opencode recover.`
- Pointers: `/notifications/desktop/enabled`; System sound on sets whichever of `/notifications/desktop/sound` and `/notifications/desktop/systemSound` is not true; off sets `systemSound` false. Event on sets whichever of `/statuses/<s>/enabled` and `/statuses/<s>/desktop/enabled` is off; off sets `/statuses/<s>/enabled` false. `Inherit` is refused (no profile in this file). Only booleans are ever written.

**Steps**
- [ ] Failing tests with a recording fake `Engine` over a temp file:

```go
// TestOpenCodeSaveGoesThroughTheInstalledEngine
// file: {"schemaVersion":1,"notifications":{"desktop":{"enabled":true,"sound":false}}}
v, err := LoadOpenCode(ctx, src, run) // events == CueEvents("opencode"); !v.SystemSound; v.ReadOnly == ""; v.Revision == "rev-1"
_, err = SaveOpenCode(ctx, src, run, "rev-1", []CueChange{{Field: "sound", On: true}})
// edit args == ["config","edit","--target","opencode","--control-root",src.ControlRoot,"--stdin","--expect-revision","rev-1"]
// JSONEq(stdin, {"set":{"/notifications/desktop/sound":true,"/notifications/desktop/systemSound":true}})
// bytes of src.Config unchanged (the fake wrote nothing, so neither did the app)
// TestOpenCodeStaleRevisionNeverRunsEdit: Save(.., "old", ..) -> errors.As *config.Error, Code ConfigConflict; 0 edit calls
// TestOpenCodeEngineConflict: edit returns stderr "ConfigConflict\n" and exit 1 -> Code ConfigConflict
// TestOpenCodeEditErrors, row "timeout": edit returns context.DeadlineExceeded -> Code ConfigCommitUncertain,
//   and the message contains "setup-opencode recover" (built as a table; a killed engine and a
//   failed reload after a committed edit read the same: TestOpenCodeKilledEditIsUncertain,
//   TestOpenCodeReloadFailureAfterEditIsUncertain)
// TestOpenCodeOldEngineIsReadOnly: inspect returns ("", "ConfigInvalid\n", exit 1) -> v.ReadOnly != "", len(v.Events) == 4,
//   v.Revision == ""; Save errors; 0 edit calls
// TestOpenCodeRefusesForeignChanges: Field "volume" or "title", Status "api_error", Inherit true -> error; 0 edit calls
```

- [ ] From `desktop/`: `isolated go test ./settings/ -run OpenCode`; expect `undefined: LoadOpenCode`.
- [ ] Implement.
- [ ] `isolated go test ./settings/`; expect pass. Run `/simplify`, commit `feat(desktop): read and save OpenCode settings through its engine`.

## Task 4: Cursor settings in the recorded file

**Files**
- Create: `desktop/settings/cursor.go`, `desktop/settings/cursor_test.go`
- Modify: `desktop/settings/settings.go` (let the existing read, schema 2 upgrade, refusal and apply code take an `config.EnvSnapshot`; no behaviour change for current callers)

**Interfaces**
- Produces:

```go
type CursorSource struct{ Config, RuntimeRoot string }
func LoadCursor(src CursorSource) (CueView, error)
func SaveCursor(src CursorSource, revision string, changes []CueChange) (CueView, error)
```

**Pinned behaviour**
- The file is selected by setting `config.OverrideEnv` to `src.Config` in a fresh `config.SnapshotEnv()`. A missing file is an error; it is never created.
- Every write goes under `/agents/cursor/...` through `config.ApplyEdits` with `AllowAgents`, `ExpectRevision` and `KeepBackups: 10`, with the same schema 1 to 2 upgrade the other agent tabs use. So a Cursor switch never changes another agent.
- Switch rules are Task 3's, with the `/agents/cursor` prefix. `Inherit` removes the profile leaves (both sound leaves for Sound; both event leaves for an event).

**Steps**
- [ ] Failing tests (reuse `setup(t)`):

```go
// TestCursorEditsTheRecordedFileOnly
shared, _ := Load("", ""); before := bytesOf(shared.Path)
// recorded temp file: {"schemaVersion":2,"notifications":{"desktop":{"enabled":true,"sound":false}}}
v, err := LoadCursor(src) // v.Path == src.Config; events == ["agent_stopping"]; !v.SystemSound
v, err = SaveCursor(src, v.Revision, []CueChange{{Field: "sound", On: true}}) // v.SystemSound; v.SoundOverridden
// file: agents.cursor.notifications.desktop.sound and .systemSound true; top-level desktop.sound still false
// bytesOf(shared.Path) == before
// TestCursorSchemaUpgradeKeepsVolume: schema 1 file with desktop.volume 0 -> after one save schemaVersion 2, volume 1
// TestCursorStaleRevisionWritesNothing: edit the file outside; Save with old revision -> ConfigConflict; bytes equal the outside edit
// TestCursorMissingFileIsNotCreated: remove it; Load and Save error; os.Stat says not exist
// TestCursorInherit: after turning sound on, Inherit removes both leaves and v.SoundOverridden is false
```

- [ ] From `desktop/`: `isolated go test ./settings/ -run Cursor`; expect `undefined: LoadCursor`.
- [ ] Implement.
- [ ] `isolated go test ./settings/`, all existing tests unchanged and passing. Run `/simplify`, commit `feat(desktop): edit Cursor settings in its recorded file`.

## Task 5: Switches-only screen (pure rendering)

**Files**
- Create: `desktop/frontend/src/cuerows.ts`, `desktop/frontend/checks/cues.check.ts`

**Interfaces**

```ts
export type CueView = {Agent: string; Path: string; Revision: string; DesktopEnabled: boolean; SystemSound: boolean;
  DesktopOverridden: boolean; SoundOverridden: boolean; ReadOnly: string;
  Events: {Status: string; Enabled: boolean; Overridden: boolean}[]};
export type Seen = {Agent: string; State: string; Reason: string; SharedFile: boolean};
export function cueHTML(view: CueView | null, seen: Seen): string; // no imports, so node can run the check
export function allNotes(observers: Seen[]): string[];
```

**Pinned UI**
- Master switches `Notifications` and `System sound` (`data-act="cue-notify"`, `"cue-sound"`), then one switch per event (`data-act="cue-event"`, `data-key=<status>`). Native checkbox switch, as elsewhere.
- Labels: `Task complete`, `Question`, `Permission request`, `Error` (`opencode_error`), `Agent stopped` (`agent_stopping`).
- Line under the heading: `<name> plays only your system's default sound. Sound files, volume and titles can't be changed for it.`
- Cursor adds: `Checked with Cursor CLI before the Grok Build rename; newer releases are not yet verified.`
- State other than `managed`: show `Reason` and a mention of the agent's setup guide; no inputs.
- `ReadOnly` set: show it; every input is `disabled`.
- Overrides use the existing wording `Only Cursor CLI` / `Use default`.
- `allNotes`: OpenCode `OpenCode keeps its own settings file, so changes here don't reach it.`; Cursor with `SharedFile` `Cursor CLI follows these switches unless its own tab overrides them. It ignores sound files, volume and titles.`; Cursor without `Cursor CLI uses another settings file, so changes here don't reach it.`

**Steps**
- [ ] Failing check:

```ts
const view = {Agent: "opencode", Path: "/c/agent-notifications.json", Revision: "r", DesktopEnabled: true, SystemSound: false,
  DesktopOverridden: false, SoundOverridden: false, ReadOnly: "",
  Events: ["task_complete", "question", "permission_request", "opencode_error"].map(Status => ({Status, Enabled: true, Overridden: false}))};
const seen = {Agent: "opencode", State: "managed", Reason: "", SharedFile: false};
const html = cueHTML(view, seen);
for (const gone of ["<select", 'type="range"', 'type="text"', 'data-act="play"', 'data-act="test"']) assert.ok(!html.includes(gone));
assert.equal(html.match(/data-act="cue-event"/g)!.length, 4);
// no-consent renders no input
assert.ok(!cueHTML(view, {...seen, State: "no-consent", Reason: "off at setup"}).includes("<input"));
const ro = cueHTML({...view, ReadOnly: "old engine"}, seen);
assert.equal(ro.match(/<input/g)!.length, ro.match(/<input[^>]*disabled/g)!.length);
assert.ok(!cueHTML(view, {...seen, State: "damaged", Reason: "<img>"}).includes("<img>"));
assert.match(allNotes([seen])[0], /don't reach it/);
assert.match(allNotes([{...seen, Agent: "cursor", SharedFile: true}])[0], /ignores sound files/);
```

- [ ] From `desktop/frontend/`: `node checks/cues.check.ts` (Node 23.6+); expect module not found.
- [ ] Implement.
- [ ] Check passes and `npx tsc --noEmit` is clean. Run `/simplify`, commit `feat(desktop): render switches-only agent screens`.

## Task 6: Wire the tabs, Preferences, diagnostics and the Ollama note

The only task that touches existing app files. Run it after Tasks 2 to 5, and after the per-session quiet plan's Sessions page task if that has merged (see Overlap).

**Files**
- Create: `desktop/observer.go`, `desktop/observer_test.go`, `desktop/frontend/src/cues.ts` (load, save queue, click and change for a cue tab)
- Modify: `desktop/app.go` (field `controlRoot string`; "" means `installruntime.ControlRoot()`), `desktop/diagnostics.go`, `desktop/diagnostics_test.go`, `desktop/frontend/src/main.ts`, `sounds.ts`, `setup.ts`, `icons.ts`, `style.css`, `desktop/THIRD_PARTY_NOTICES.md`, `docs/plans/agent-chime-plan-2026-12-03.md` (section 2 and the "TODO later" screens line), `docs/AGENT_SUPPORT_MATRIX.md`

**Interfaces**

```go
func (a *App) Observers() ([]engine.Observer, error)           // sets SharedFile with os.SameFile
func (a *App) LoadCues(agent string) (settings.CueView, error) // rediscovers on every call, so verification is fresh
func (a *App) SaveCues(agent, revision string, changes []settings.CueChange) (settings.CueView, error) // managed only
```

`report` in `diagnostics.go` gains the observers and their error: per observer its name, state, settings path and reason, passed through `scrub` and `tidy`.

**Pinned UI**
- Tabs: `All`, installed engines, then registered observers (`OpenCode`, `Cursor CLI`). An unregistered observer gets no tab. A remembered tab that is gone falls back to `All`.
- `All` shows `allNotes` as info boxes.
- A conflict or uncertain save reloads and shows the existing messages; it is never retried.
- Preferences, Agents: one row per observer (`Ready` for managed, else `Limited` with the reason). A discovery error is one line there.
- Preferences, below the agent rows: `Ollama runs models and sends no notifications of its own. An agent started with ollama launch is that agent: set up notifications for it. This combination is not yet verified.`
- Logos for the two tabs from LobeHub (MIT), added to `icons.ts` and the notices. If an exact mark cannot be fetched unattended, use an existing neutral icon and say so in the report.

**Steps**
- [ ] Failing tests:

```go
// TestObserverNeverBecomesAnInstall: app := &App{controlRoot: observertest.OpenCode(t, true), installs: []engine.Install{}}
// app.Load("opencode"), app.SendTest("opencode","task_complete") and app.Play("opencode","x",1) all error
// TestSaveCuesRefusals: no-consent fixture -> SaveCues errors with the reason; agent "gemini" or "" errors
// TestDiagnosticsListsObservers: report(...) contains "OpenCode" and "no-consent"; contains no temp home path
```

- [ ] From `desktop/`: `isolated go test ./...` (needs a built `frontend/dist`); expect build failure.
- [ ] Implement.
- [ ] From `desktop/`: `PATH="$PATH:$(go env GOPATH)/bin" wails3 task common:build:frontend`, then `isolated go test ./...`, `(cd frontend && for f in checks/*.check.ts; do node "$f"; done && npm run check:dist)`; expect pass, and `git diff --exit-code ../go.mod`.
- [ ] Run `/simplify`, commit `feat(desktop): add OpenCode and Cursor CLI screens`.

## Task 7: Say what Ollama support is

**Files**
- Create: `docs/ollama.md`
- Modify: `docs/AGENT_SUPPORT_MATRIX.md` (one row), `docs/opencode-notifications.md` (OpenCode 2 status line)

**Content, pinned**
- Ollama is a model runtime; no notification hook was found in its integration docs. There is nothing for Agent Chime to attach to.
- `ollama launch` starts other agents (its docs index lists Claude Code, OpenCode and others; its blog also names Codex). Notifications come from that agent's setup. Link each Agent Chime guide.
- Not verified: whether `ollama launch` changes an agent's config directory or profile (which would bypass installed hooks), and whether alerts fire in such a session. Give the user a two-step check: run the agent through `ollama launch`, finish one turn, see whether the alert arrives.
- A plain `ollama run` chat never notifies.
- OpenCode 2 line: version 2.4.4 passed upstream's delivery run for webhook on five platforms (upstream project run 47083785328, 3 Dec 2026). That was upstream's build, a GitHub release asset rather than the npm package, and no desktop banner. It has not been repeated on this fork.

**Steps**
- [ ] Check: `grep -c "Not verified" docs/ollama.md` returns at least 1, and every relative link target exists.
- [ ] Commit `docs: describe Ollama and OpenCode 2 support`.

## Task 8: Spike capture kits

**Files**
- Create: `docs/spikes/agent-hooks/capture.sh`, `capture_test.sh`, `grok.hooks.json`, `antigravity.hooks.json`, `README.md` (the S1 and S2 run sheets below, with the result tables empty)

**Interfaces**
- `capture.sh <outdir> <label> [reply]`: `umask 077`; writes stdin verbatim to a new file `<outdir>/<label>.<pid>.<epoch>.json`; writes the names (not values) of `GROK_*`, `CLAUDE_*` and `GEMINI_*` variables beside it; prints `reply` if given; always exits 0. `outdir` inside a git work tree is refused (payloads hold message text), still exit 0.
- Hook files register only observation events and call `capture.sh` by absolute placeholder path. The Antigravity file registers `Stop` only; the `ask_question` `PreToolUse` probe is a separate, clearly marked block the owner adds by hand.

**Steps**
- [ ] Failing test (`capture_test.sh`): pipe `{"a":1}` in; assert one `.json` with identical bytes, mode 600, stdout equal to the given reply, exit 0; a second run adds a second file; an `outdir` inside the repo writes nothing.
- [ ] `sh docs/spikes/agent-hooks/capture_test.sh`; expect failure (no script). Implement; expect pass.
- [ ] Commit `chore(spikes): add hook capture kit for Grok and Antigravity`.

## Task 9: Owner real run of the new screens (needs the owner)

Load `principal-engineering`; back up real settings and host configs first.

- [ ] OpenCode V1 and OpenCode 2 (npm `@opencode/cli` 2.4.4), set up with desktop allowed: a **desktop banner** appears for completion, question, permission and error (not shown anywhere yet for 2.4.4); the System sound switch changes audibility; an event switched off in the app stays quiet; `config inspect --target opencode` agrees with the screen.
- [ ] Cursor: record the installed version and channel; the stop alert still arrives; the app's switches change it. If Cursor setup rejects the new release or no alert arrives, remove nothing, record it, and feed it to S1.
- [ ] App screens: light, dark, keyboard, VoiceOver.
- [ ] Windows hardware: both tabs, one save each.

## Task 10: Spike S1, Grok Build (owner, time box 2 hours)

Payloads go to a folder outside the repository and are deleted after redacted fixtures are copied.

| # | Question | Pass |
|---|---|---|
| P1 | The target is ruled (decision 2): the unified `grok` 2.x terminal CLI with its own `~/.grok/hooks/*.json`. Is the installed `grok` that CLI? | `grok --version` shows 2.x, recorded |
| P2 | With nothing new installed but the Claude plugin and Cursor stop hook, what alerts does one turn in the unified `grok` CLI raise? | Count, titles and which route recorded. Any alert here is a bug to schedule |
| P3 | Does a global `~/.grok/hooks/agent-chime.json` load with no trust prompt? | Yes |
| P4 | `Stop` capture: exactly one per finished turn, with `sessionId` and an event name; a hook that exits 0 with no output neither blocks nor changes the turn | All true |
| P5 | `Notification` `permission_prompt` fires for a real permission request | True |
| P6 | `StopFailure` and `StopCancelled` payloads captured | At least recorded; absence is not a fail |
| P7 | Do compatibility-loaded Claude and Cursor hooks see `GROK_HOOK_EVENT`? Does `GROK_HOME` move the hooks folder? | Answered |

**PASS:** P1, P3, P4, P5. **Partial:** P5 fails, ship done and error only. **FAIL:** P3 or P4 fails; write down why, keep only the fix for P2.

## Task 11: Spike S2, Antigravity (owner, time box 90 minutes)

| # | Question | Pass |
|---|---|---|
| A1 | Which surfaces does the owner use (CLI, app, IDE), and does `Stop` in `~/.gemini/config/hooks.json` fire in each? | Fires in the ones used |
| A2 | Which top-level key shape is accepted (a named hook such as `agent-chime`, as the docs show), does an existing foreign entry keep working, and does Gemini CLI, which shares `~/.gemini`, still start cleanly? | Shape confirmed, nothing else breaks |
| A3 | A hook that prints `{}` and exits 0 lets the agent stop | True |
| A4 | One alert-worthy `Stop` per task, with `conversationId`; `terminationReason` and `fullyIdle` recorded for success, error and cancel | Success and error distinguishable |
| A5 | Optional: does a `PreToolUse` probe on `ask_question` that returns nothing, then `{}`, leave approval behaviour identical to no hook? The docs mark `decision` required | Identical, or questions are not supported |

**PASS:** A1 to A4. A5 decides only whether question alerts exist. **FAIL:** A2 or A3.

## Follow-on tasks (sketch; write in full only after a PASS)

Shape for both, on the shared handler (Qoder is the template: `internal/qodersource`, `internal/hooks/qoder_source.go`, `qoder_policy.go`, `cmd/claude-notifications/qoder_hook.go`):

1. Config: add the agent ID in `internal/config/agents.go`, `effective.go`, `edits.go`.
2. Source and policy: new `hooks.Product`, an `EventSource` decoding the captured (redacted) payloads, and every product switch in `internal/hooks`. Tests are table tests over those fixtures.
3. Command: `grok-hook <event>` or `antigravity-hook stop`. It fails open: always exit 0, never a blocking reply (`{}` for Antigravity).
4. Setup: copy the engine to `<agent dir>/claude-notifications-go` (the Codex layout). Grok: create and remove one wholly owned `~/.grok/hooks/agent-chime.json`, refusing foreign content. Antigravity: merge and remove only our entry in `hooks.json`, preserving all other bytes' meaning, atomically, with a backup, in the shape A2 proved.
5. App and CLI: `engine.Discover`, `test-notification --agent`, `settings` `agentEvents`, Registration text, tab and logo. These get the full sounds screen.
6. Docs and support matrix.

| Agent | Mapping to existing statuses |
|---|---|
| Grok Build | `Stop` to `task_complete` (not when `stopHookActive`); `StopFailure` to `api_error`; `Notification` `permission_prompt` to `permission_request`; `idle_prompt` and `task_complete` notifications ignored (would double); `StopCancelled` silent; no question event |
| Antigravity | `Stop` with `ERROR` to `api_error`; `USER_CANCELED` silent; otherwise `task_complete`, subject to A4's reading of `fullyIdle`; no permission event; questions only if A5 passes |

Grok only: once the native adapter is registered, the Claude plugin and `cursor-event` routes must exit silently when they run inside Grok (decision 2). That needs P7 and its own failing test: with Grok's variables set and the adapter registered, those routes send nothing; without them, behaviour is unchanged.

Size is unknown until the spikes end. The support matrix puts a new managed adapter at 1,500 to 4,000 lines; the light setup above should be smaller, which is not yet shown. Plan at least a night per agent.

---

## Unattended build

| Task | Overnight | Why |
|---|---|---|
| 1 to 7 | Safe | Repo files and isolated, targeted tests; fixtures live in temp folders |
| 8 | Safe | Writes and tests a script in a temp folder; installs nothing |
| 9, 10, 11 | **Owner** | Real installs of OpenCode, Grok and Antigravity, real agent settings, accounts, macOS app registration and permissions, Windows hardware |
| Follow-ons | Not tonight | Blocked on 10 and 11 |

**Test safety on a Mac.** `isolated` moves the home folder; it does not contain macOS app registration (`internal/notifier/terminal_darwin.go` calls `lsregister`). Unattended agents must **not** run `go test ./...` at the root, or the root packages `./cmd/...`, `./internal/notifier/...`, `./internal/installruntime/...`, `./internal/codexsetup/...`, `./internal/hooks/...`. At the root, only the two `-run` filtered commands of Task 1. The `desktop/` module tests are allowed: by search, none calls `lsregister` (one writes a placeholder `ClaudeNotifier.app` folder under a temp root with a fake runner). Anything wider is left to CI (below).

Never overnight: any setup command, any project binary, `dev-bundle.sh` or an app launch, real agent settings, pushes anywhere but `origin`, k97/agent-chime (orchestrator only, as section 8 of the existing plan allows).

**What CI covers.** Pushing an `agent-chime/**` branch to `origin` runs `desktop.yml`: the desktop module's tests and a build on macOS and Windows (the observer discovery tests skip on Windows). The root suites (`ci-macos`, `ci-ubuntu`, `ci-windows`) do not run on a branch push; they need a pull request inside the fork or a manual dispatch. So Task 1's root change gets only its two targeted tests overnight. Whether those workflows can run on the fork's runners was not checked.

A fresh worktree needs `npm ci` in `desktop/frontend` before building (network or a warm npm cache).

**Waves** (worktrees `../agent-notifications-wt/<task>`, branches `agent-chime/agents-<task>`; agents commit, never push or merge; a separate reviewer per task; a task that fails review twice or needs a file outside its list stops its chain)

| Wave | Tasks | Files owned (no overlap inside a wave) |
|---|---|---|
| 1 | 1 | `internal/copilotvscodeinstall/policy.go`, its new test, `internal/config/observer_leaves_test.go` |
| 1 | 5 | `desktop/frontend/src/cuerows.ts`, `desktop/frontend/checks/cues.check.ts` |
| 1 | 7 | `docs/ollama.md`, `docs/AGENT_SUPPORT_MATRIX.md`, `docs/opencode-notifications.md` |
| 1 | 8 | `docs/spikes/agent-hooks/` |
| 2 | 2 | `desktop/engine/{observer.go,runio.go,observer_test.go}`, `desktop/internal/observertest/`, `desktop/go.mod`, `go.sum` |
| 3 | 3 | `desktop/settings/{cue.go,opencode.go,opencode_test.go}` |
| 4 | 4 | `desktop/settings/{cursor.go,cursor_test.go,settings.go}` |
| 5 | 6 | the Task 6 list (including `docs/AGENT_SUPPORT_MATRIX.md`, after Task 7) |

The orchestrator merges after each wave, regenerates the Wails bindings as a merge step (they are not tracked), and runs `isolated go test ./...` in `desktop/` only.

**As built, outside these lists.**
- Task 2 added the leaf package `internal/observerpolicy` (`cursor.go`, `opencode.go`, `opencode_test.go`) and moved the read-only Cursor and OpenCode registration checks into it from `internal/copilotvscodeinstall/policy.go`, `registration.go` and `internal/opencodeinstall/setup.go`. That keeps the engine's audio and notifier packages out of the desktop build, including on Windows; `desktop.yml` checks the Windows dependency list.
- Task 4 also changed `desktop/settings/cue.go` and `desktop/settings/opencode.go`.
- Task 6 also changed Task 5's `desktop/frontend/src/cuerows.ts` (the guide link) and `desktop/frontend/checks/cues.check.ts`, and a follow-up fix made the engine status line in `desktop/frontend/src/setup.ts` count observer agents.

**What one night can finish.** Tasks 1 to 8: both screens, the Ollama text and the spike kits, reviewed, with desktop tests green on this Mac and, after a push, in desktop CI on macOS and Windows. Root suites are not covered. It cannot show that any banner appears, that the installed OpenCode engine accepts the app's edit end to end (tests use a fake engine), that Cursor still works after the rename, or anything about Grok or Antigravity. No new adapter ships tonight.

## Decisions for the owner

**Answered 2026-12-03:** 1 as recommended; 3 and 4 not added. Decision 2 (which Grok or Cursor product): the owner asked for internet research and a pick of what is logical and most used; the ruling is added below when the research lands.

**Ruling on 2:** Target the unified `grok` 2.x terminal CLI with its own `~/.grok/hooks/*.json`; keep the Cursor `stop` hook for legacy users; defer the desktop Agents Window. Confidence: medium.

- Why: Cursor CLI users [switch to it](https://docs.grok.com/build/whats-new); [one binary](https://x.ai/cli/unified/install.sh) serves `grok` and `agent`. It has [`Stop`, `StopFailure`, `Notification`](https://docs.grok.com/build/features/hooks) (`permission_prompt`: [repo guide](https://github.com/xai-org/grok-build/blob/main/crates/codegen/xai-grok-pager/docs/user-guide/10-hooks.md)) and reads Claude and Cursor hook files.
- Agents Window: [`~/.cursor/hooks.json`](https://docs.grok.com/build/agents-window/hooks), `stop` with completed/aborted/error; no permission-request event; it [loads Claude `Stop`, not `Notification` or `PermissionRequest`](https://docs.grok.com/build/agents-window/reference/third-party-hooks).
- Usage: no valid comparison. [Homebrew, 3 Nov to 3 Dec, mostly pre-rename](https://formulae.brew.sh/api/analytics/cask-install/30d.json): `cursor-cli` 5,247, legacy `grok-build` 4,193. [npm, 3 Nov to 2 Dec](https://api.npmjs.org/downloads/point/last-month/@xai-official/grok): 425,249 downloads, 1.x only, includes CI. [GitHub](https://github.com/xai-org/grok-build), 3 Dec: 28.1k stars, no releases. Nothing for 2.x or desktop. [Unified feed](https://x.ai/cli/unified/latest), 3 Dec: 2.0.9 ([2.0.5 on 30 Nov](https://github.com/corveil/crow/issues/1571), secondary).
- Would change it: S1 finding no `permission_prompt` or global hooks in 2.x, or the owner mainly using the desktop app. S1 must also check whether the old Cursor hook fires inside 2.x.

The overnight build follows each recommendation.

1. **How new adapters are built.** (a) on the shared hook handler with their own hooks file and a light setup: per-event sounds, but no common installer or per-channel consent record; (b) as managed observers: consent ledger and common installer, OS cue only, more code. **Recommend (a)**; sounds are the point of the app.
2. **Grok scope.** Which product to target, and whether a native adapter silences the Claude and Cursor routes inside Grok. **Recommend** the `grok` terminal agent as the new adapter, keep Cursor CLI as is until Task 9 says otherwise, and silence the other routes only while the native adapter is registered.
3. **Custom sounds for OpenCode and Cursor.** They need an engine change to the observer delivery path and native helper, not sized here. **Recommend no for now**; record as a TODO.
4. **Screens for Gemini CLI, Pi and Qoder.** The old TODO list has them; they were not asked for here. **Recommend not now.** Task 2 to 5 types would carry Gemini; Pi and Qoder would use the full sounds screen.

## Overlap with the per-session quiet plan

That plan is `docs/plans/agent-chime-m2-quiet-plan-2026-12-03.md`.

Existing files this plan modifies:

- `desktop/app.go` (**shared**)
- `desktop/frontend/src/main.ts`, `sounds.ts`, `icons.ts`, `style.css` (**shared**)
- `desktop/go.mod`, `desktop/go.sum`, possibly (**shared**)
- `docs/plans/agent-chime-plan-2026-12-03.md` (**shared**)
- `desktop/frontend/src/setup.ts`, `desktop/diagnostics.go`, `desktop/diagnostics_test.go`, `desktop/settings/settings.go`, `desktop/THIRD_PARTY_NOTICES.md`
- `internal/copilotvscodeinstall/policy.go`
- `docs/AGENT_SUPPORT_MATRIX.md`, `docs/opencode-notifications.md`
- Generated Wails bindings (not tracked; regenerate after every merge)

Follow-ons will also touch `internal/config/{agents,effective,edits}.go`, `internal/hooks/*` (**shared**: `hooks.go`, `delivery.go`), `cmd/claude-notifications/main.go` (**shared**) and `command_sample.go`, and `desktop/engine/engine.go`.

Merge order: new files here can be built at any time. If both plans run the same night, merge that plan's Sessions page task before this plan's Task 6 and rebase Task 6 onto it; its Task 5 owns all of `desktop/` in its wave. A new agent added later gets quiet by adding its provider to `sessionquiet.Key` and its name in `desktop/sessions.go`.

Warning for whoever orchestrates both: that plan's wave step runs `isolated go test ./...` at the root, which this plan forbids unattended on a Mac for the reason above.

**Before the night starts:** the main checkout had uncommitted edits in `desktop/frontend/src/` (`about.ts`, `icons.ts`, `sounds.ts`, `style.css`) while this was being written, made by someone else. Worktrees will not contain them. Commit them to `agent-chime/m1` first and branch from that commit; otherwise Task 6, which touches three of those files, will conflict with them.

## Not verified

Nothing was compiled or run to write this plan.

- All new tests: signatures and fixtures were designed by reading code. In particular that `opencodeinstall.Apply` accepts a webhook-only fixture, and that the Cursor fixture can be rebuilt outside its package.
- That editing Cursor's recorded file never disturbs delivery. By reading `internal/copilotvscodeinstall` (`cursor_proof.go`, `gate.go`, `cursor_gate.go`, `desktop.go`), the file's identity is only compared between reads within one event, and nothing recorded at setup holds it; an edit that lands during an event can drop that one alert. Task 9 confirms it.
- Whether the ledger readers the app calls create lock files in the control root.
- Whether older engine releases lack `config edit --target opencode`; Task 3 treats any inspect failure as read-only.
- OpenCode 2.4.4 desktop delivery, and the npm package of it.
- The Cursor rename: the vendor changelog shows a "Cursor is now Grok Build" banner; the date (about 30 Nov 2026) and version come from secondary sources. Which hook format the 2.x CLI uses is not confirmed.
- That `grok` actually runs installed Claude plugin hooks: its docs say hooks are read from Claude and Cursor locations.
- Antigravity: behaviour on empty output or timeout, the hook working directory, Windows.
- `ollama launch` effect on agent profiles and hooks.

## Sources

- OpenCode 2: `https://registry.npmjs.org/@opencode/cli`; upstream CI run 47083785328 of `.github/workflows/opencode-range-e2e.yml`
- Grok Build terminal hooks: `https://github.com/xai-org/grok-build/blob/main/crates/codegen/xai-grok-pager/docs/user-guide/10-hooks.md`, `https://docs.grok.com/build/features/hooks`, `https://docs.grok.com/build/features/skills-plugins-marketplaces`
- Former Cursor: `https://cursor.com/changelog`, `https://docs.grok.com/build/agents-window/hooks`, `https://docs.grok.com/build/whats-new`
- Antigravity: `https://antigravity.google/docs/hooks/`
- Ollama: `https://docs.ollama.com/integrations/index.md`, `https://ollama.com/blog/launch`
