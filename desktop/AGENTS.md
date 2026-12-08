# Agent Chime

Desktop app (Wails 3: Go plus TypeScript) on top of the notification engine at the
repository root. This folder and `.github/workflows/desktop-release.yml` are Agent
Chime's own; everything else is the original engine's, so change it only when a task
needs the engine. How to build and run it is in [README.md](README.md).

## Rules

- [Coding guardrails](.agents/rules/coding-guardrails.md): think first, simplest change, surgical diffs, verifiable goals
- [Testing](.agents/rules/testing.md): seams that hide the real path; tests that touch the real Mac
- [Destructive operations](.agents/rules/destructive-operations.md): Trash not rm, fail closed, other tools' files
- [Release workflow](.agents/rules/release-workflow.md): paths, ldflags, pre-release flags, zips
- [Agent hooks](.agents/rules/agent-hooks.md): hook commands and per-agent switches

Project skills: `releasing-agent-chime` and `adding-an-agent-to-agent-chime` in
`../.claude/skills/`.

## Gates

Run the `stage-gate` skill at each boundary, even when the work looks finished — dispatch a fresh reviewer, do not gate your own work: plan written → `--plan`, code written before push → `--dev`, merged → `--release`.

Gate commits: auto

## Verification

Run from `desktop/`. Define `throwaway` (README, "Throwaway profile") in the same
command: shell state does not carry over between agent commands.

- `wails3 task common:build:frontend` — frontend and bindings; `go test` needs `frontend/dist`
- `throwaway go test ./...` — Go tests on an empty profile
- `(cd frontend && for f in checks/*.check.ts; do node "$f" || exit 1; done)` — frontend checks (Node 23.6+)
- `(cd frontend && npx tsc --noEmit)` — type check (checks/ is outside tsconfig)
- `bash build/darwin/uninstall_test.sh` — uninstall script cases
- `wails3 build` — builds `bin/agent-chime`
