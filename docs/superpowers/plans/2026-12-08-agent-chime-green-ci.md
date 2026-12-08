# Green CI on main Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ubuntu and macOS CI on main pass again: fix the three failures our rename caused, and stop the original's kernel-dependent Cursor job from failing the run.

**Architecture:** Four small tasks, each in the file that fails. No product behaviour changes: Task 3 is a test fix. The Cursor job keeps running and its result stays visible; it leaves the evidence contract and the jobs that required it.

**Tech Stack:** Go 1.25 and 1.26, golangci-lint (errcheck), GitHub Actions YAML.

**Spec:** the owner's decisions of 2026-12-08 (Plannotator): "Fix them in a separate plan", and for the Cursor physical qualification job, "Fix ours, mark the gate job as not required". The inventory behind it, from the failed job logs of runs 47904720076 (Ubuntu) and 47904720244 (macOS) on 582cd9f9, compared with 47802810560/47802810535 on e24a9207:

| # | Failure | Cause | Deterministic? |
|---|---|---|---|
| 1 | `TestWizardInstallOrUpdateCLIWithoutPackageFetchesRelease` (`cmd/claude-notifications/setup_wizard_install_or_update_test.go:288`, `package_acquisition_failed`) | b1d5764b set `portableasset.DefaultReleaseDownloadRoot` to `https://github.com/k97/agent-chime/releases/download`; the test's fake transport (~line 256) serves only `/777genius/agent-notifications/releases/download/v<ver>/` | Yes, Ubuntu and macOS, Go 1.25 and 1.26 |
| 2 | Lint errcheck ×4: `cmd/claude-notifications/setup_codex.go:160,161,163,166` (unchecked `fmt.Fprintln`/`Fprintf`) | lines added in a25d94bf (`setup-codex --remove`) | Yes |
| 3 | `TestMaterializerSelectedCursorPublicProjectionAndAcknowledgement` (`internal/agentnotify/portablesetup/uap_test.go:2199`): projected `mcp.json` has key `agent-notifications`, test reads `mcpServers[portableServerName]` = `agent-chime` (rename 1cd6aa99) | rename gap; the assertion only runs on an accepted runner kernel (it failed on 7.0.0-1020-azure, skipped as `NOT_RUN positive` on 7.0.0-1018-aws) | Runner-dependent |
| 4 | `cursor-physical` job in `.github/workflows/ci-ubuntu.yml` (~line 1904): step fails on `grep -F 'NOT_RUN positive'` (~1954) whenever the runner kernel is not on the original's accepted list | runner luck | Runner-dependent |

Not in scope: `TestRuntimeDarwinSameImageExecRevokesEpoch` (failed once on e24a9207, macOS 1.26, passed since); Windows CI (green).

## Global Constraints

- Run every `go test` inside the isolation wrapper: `source /Users/karthik/Work/Labs/agent-notifications/.superpowers/sdd/agent-chime-plan-2026-12-03/isolated.sh; unset CHIME_ISO AGENT_CHIME_CLAUDE_ROOT AGENT_CHIME_NATIVE_LAUNCH_TESTS; isolated go test …`. Never `go test ./...` at the repo root. Never set `AGENT_CHIME_NATIVE_LAUNCH_TESTS=1`.
- Do not change the original's tests' intent: a test that checked the release URL still checks it, against the current default.
- Keep `DefaultReleaseDownloadRoot`, the plugin ID `claude-notifications-go` and the module path unchanged. No change to the root `go.mod`.
- Workers never run setup commands, the app or agent CLIs, never touch the real agent folders, and never use `git stash`.
- Commits end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. No push.

## Review Focus

1. The wizard test's fake transport still rejects any URL outside the expected release root (a wrong-repo URL must still fail the test).
2. `setup-codex --remove` keeps its exit code and its printed lines byte-for-byte; a failed print never turns a successful removal into a failure.
3. The legacy server key `agent-notifications` keeps projecting under its own name (`uap_test.go:3139` stays green).
4. The Cursor job still runs on every full CI run and its own result still shows red when it fails.
5. `native-evidence` still succeeds and verifies every other Ubuntu job when the Cursor job fails.

---

### Task 1: The wizard test serves the current release root

**Files:**
- Modify: `cmd/claude-notifications/setup_wizard_install_or_update_test.go` (~line 256)

- [ ] **Step 1: Run it; it fails**

Run: isolated `go test ./cmd/claude-notifications -run TestWizardInstallOrUpdateCLIWithoutPackageFetchesRelease -count=1`
Expected: FAIL with `package_acquisition_failed`.

- [ ] **Step 2: Derive the fake root from the product's default**

Build `root` from `portableasset.DefaultReleaseDownloadRoot` (parse it with `net/url`, take its path) plus `"/v" + config.ConsumerVersion + "/"`, and keep the host check (`github.com`, `https`). Nothing else in the test changes.

- [ ] **Step 3: Run it; it passes**

Same command. Expected: `ok`.

- [ ] **Step 4: Commit**

```bash
git add cmd/claude-notifications/setup_wizard_install_or_update_test.go
git commit -m "test(engine): wizard release test follows the default release root"
```

### Task 2: `setup-codex --remove` satisfies errcheck

**Files:**
- Modify: `cmd/claude-notifications/setup_codex.go:160,161,163,166`

`removeSetupCodex` returns an error only when hooks were left in place; `desktop/build/darwin/uninstall.sh` (remove_codex) relies on that. A failed print after a successful removal must not turn into a failed remove. So discard the print results explicitly, as line 114 of the same file already does.

- [ ] **Step 1: Prefix the four calls with `_, _ =`**

`_, _ = fmt.Fprintln(out, …)` and `_, _ = fmt.Fprintf(out, …)`. The printed text and the return values do not change.

- [ ] **Step 2: Check**

Run: `grep -nE '^\s*fmt\.Fprint' cmd/claude-notifications/setup_codex.go` → no output. Then isolated `go test ./cmd/claude-notifications -run 'SetupCodex' -count=1` → `ok`.
golangci-lint is not installed locally; CI's Lint job (`golangci/golangci-lint-action@v9`) is the proof (Task 5).

- [ ] **Step 3: Commit**

```bash
git add cmd/claude-notifications/setup_codex.go
git commit -m "fix(engine): setup-codex --remove output passes errcheck"
```

### Task 3: The Cursor projection test reads the declared server name

**Files:**
- Modify: `internal/agentnotify/portablesetup/uap_test.go:2198`

The product is right and the test is wrong. `writePackage` (`uap_test.go:123`) declares only `agent-notifications`; `declaredServerName` (`materializer_package.go:34-52`) keeps a package's legacy key, so the projected `mcp.json` says `agent-notifications`. Changing the fixture would break 27 callers and `uap_codex_activation_test.go:137`. A legacy-key test already exists (`uap_test.go:3139`).

- [ ] **Step 1: Change the lookup**

Replace `mcp.Servers[portableServerName]` with `mcp.Servers[declaredServerName(req.PackageRoot)]` (use the package root variable the test already has in scope at that line). Nothing else changes.

- [ ] **Step 2: Run the package tests**

Run: isolated `go test ./internal/agentnotify/portablesetup/... -count=1`
Expected: `ok`. On macOS this test returns early (`uap_test.go:2064`), so it compiles here but asserts only on an accepted Ubuntu kernel. The proof is CI (Task 5).

- [ ] **Step 3: Commit**

```bash
git add internal/agentnotify/portablesetup/uap_test.go
git commit -m "test(engine): Cursor projection test reads the declared server name"
```

### Task 4: The Cursor physical job no longer fails the run

Owner decision (2026-12-08): "Fix ours, mark the gate job as not required". Owner answers (2026-12-08, Plannotator): job-level `continue-on-error`, and remove the Cursor job from the evidence contract.

**Files:**
- Modify: `.github/workflows/ci-ubuntu.yml` (`cursor-physical` ~1904, `test` ~1992-2017, `native-evidence` ~2044-2059)
- Modify: `tools/ci_native_evidence.py:25-30` (`CONTRACTS['ci-ubuntu.yml']`)
- Modify: `tools/ci_ubuntu_shards_test.py:113-118`

- [ ] **Step 1: Update the contract tests first**

In `tools/ci_ubuntu_shards_test.py`, change the asserted needs to `needs: [scope, go-tests, installer-native, btrfs-setup]` and drop `CURSOR_PHYSICAL_RESULT` from `env`. Add one assertion that the `cursor-physical` job block contains `continue-on-error: true`.

- [ ] **Step 2: Run them; they fail**

Run: `python3 -B tools/ci_ubuntu_shards_test.py`
Expected: FAIL on the needs line and the new assertion.

- [ ] **Step 3: Change the workflow and the evidence contract**

- `cursor-physical`: add job-level `continue-on-error: true` and the comment `# Depends on the runner kernel; shown but not required (owner, 2026-12-08).`
- `test`: remove `cursor-physical` from `needs`, the `CURSOR_PHYSICAL_RESULT` env line and its `test … = success` line.
- `native-evidence`: remove `cursor-physical` from `needs` and from `--jobs`.
- `tools/ci_native_evidence.py`: remove `'cursor-physical'` from `CONTRACTS['ci-ubuntu.yml'][0]` and `'Cursor physical Ubuntu qualification (1.26)'` from `[2]`.

- [ ] **Step 4: Run the contract tests and parse the YAML**

Run: `python3 -B tools/ci_ubuntu_shards_test.py && python3 -B tools/ci_native_evidence_test.py && python3 -c "import yaml; yaml.safe_load(open('.github/workflows/ci-ubuntu.yml'))"`
Expected: all pass, no output from the YAML parse.

- [ ] **Step 5: Commit**

```bash
git add .github/workflows/ci-ubuntu.yml tools/ci_native_evidence.py tools/ci_ubuntu_shards_test.py
git commit -m "ci(ubuntu): Cursor physical qualification no longer required"
```

### Task 5: Prove it on a branch, then on main

- [ ] **Step 1:** The orchestrator pushes the branch to origin as `develop` (CI runs on push to main and develop; owner's choice, 2026-12-08). List the runs: `gh api 'repos/k97/agent-chime/actions/runs?head_sha=<sha>' --jq '.workflow_runs[]|"\(.name) \(.status) \(.conclusion)"'`.
Expected: Ubuntu CI and macOS CI `success`. If `cursor-physical` failed, it shows red on its own and the run is still `success`. Any other failure: list failed jobs and steps with `gh api repos/k97/agent-chime/actions/runs/<id>/jobs` and compare with the table above.
- [ ] **Step 2:** Merge to main and push. Repeat Step 1 for the merge commit. Delete the `develop` branch on origin.

## Known limits

- No branch protection or rulesets exist on k97/agent-chime (API 404). "Not required" therefore means the in-repo aggregators (`test`, `native-evidence`), not a GitHub setting.
- `scripts/basic-release-checks.py` blocks a release on any check run that is not success, skipped or neutral (lines 17, 492). Under job-level `continue-on-error`, a failed Cursor check run still blocks release admission on that commit. Re-run the job or release from a commit where it passed.
