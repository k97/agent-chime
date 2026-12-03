# Qoder CLI session quiet spike

Static reading only: nothing was built or run. Vendor pages read 2026-12-03; they are not version-tagged, and `L` numbers are lines of the `.md` form of each page. H = https://docs.qoder.com/cli/hooks , P = https://docs.qoder.com/cli/plugins-reference , M = https://docs.qoder.com/cli/mcp-servers

Verdict: PASS (static)

1. A chat request can invoke something Agent Chime installs: **yes**, an MCP server shipped in the plugin Agent Chime already installs.
   - P L49 "`mcpServers` | MCP server configuration (relative path to a JSON file or inline configuration)."; L54 and L71 list `.mcp.json` as an auto-discovered plugin file.
   - Agent Chime builds that plugin: `internal/qoderpackage/build.go` (managed build from `internal/qoderinstall/setup.go:252`). It ships no MCP server today (`docs/QODER.md`: "No MCP observer is installed").
2. That invocation carries the ID the delivery path gates on: **yes, through a PostToolUse hook**.
   - Delivery ID is hook `session_id`: `internal/qodersource/qodersource.go:47` (Stop), `internal/hooks/qoder_source.go` (`SessionID: wire.SessionID`, other events), passed to `sendNotifications` at `internal/hooks/hooks.go:491`.
   - H L272-L276 "All events include the following common fields" ... "`session_id` | Current session ID".
   - H L244-L251 matchers apply to tool names (`"mcp__.*"` matches all MCP tools); L479 PostToolUse is "Triggered after a tool executes successfully."; L494 "MCP tools also receive `mcp_context` / `original_request_name`."
   - The pages read show no session ID in the MCP call itself, so the hook applies the level, as for Claude.
3. No change to the host's own approval or security settings: **yes**.
   - M L83 "MCP tools still pass through Qoder CLI permissions. In the default mode, calling an MCP tool usually asks for confirmation." The follow-up adds no `permissions` rule.
   - PostToolUse has no `permissionDecision`; its output used here is `additionalContext` (H L496-L502).

Follow-up task (PASS):
- `internal/qoderpackage/build.go`: add `.mcp.json` (server `agent-notify`, managed executable, `mcp-server --integration qoder`) and a `PostToolUse` group, matcher for that server's `set_session_quiet`, command `qoder-quiet-hook --control-root --binding`.
- Managed packages only; update `build_test.go`, the README text in `build.go` and `docs/QODER.md`.
- `cmd/claude-notifications/agent_notify.go` (:52) and `internal/agentnotify/mcp/run.go`: `qoder` adapter registers only `set_session_quiet`, answers `requested`, never writes.
- New `cmd/claude-notifications/qoder_quiet_hook.go`: same receipt and lease checks as `runManagedQoderHook`; on our `mcp_context` only, `sessionquiet.New(control).SetLevel("qoder", session_id, level)`.
- Reply `{"hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":…}}` (H L318: `hookEventName` is required).
- Do not add `PostToolUse` to `hooks.QoderHookEvents`; keep the alert handler unchanged.
- Check UAP packaging and `internal/qoderinstall` verification accept a plugin with MCP.
- Tests: `qoder_quiet_hook_test.go`, package inventory, install and remove round trip.

Left for the owner to confirm in a real run:
- The installed Qoder CLI loads the plugin's MCP server (not under `--strict-mcp-config`) and its real tool name, which a plugin may namespace; fix the matcher to it.
- `PostToolUse.session_id` equals that session's `Stop.session_id`, including from a subagent (`agent_id` present).
- The confirmation prompt still appears; a refused call changes nothing.
- Qoder IDE/Desktop: only CLI documentation was read.
