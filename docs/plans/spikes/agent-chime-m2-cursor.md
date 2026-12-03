# Cursor CLI session quiet spike

Static reading only: nothing was built or run. Cursor documentation now redirects to Grok Build. Vendor pages read 2026-12-03, not version-tagged; `L` numbers are lines of the `.md` form. C = https://docs.grok.com/build/agents-window/customize-cursor , H = https://docs.grok.com/build/agents-window/hooks

Verdict: FAIL

1. A chat request can invoke something Agent Chime installs: **yes in principle, no today**.
   - C L41 and L49: "The editor and the legacy Cursor CLI (`cursor-agent`) read your own machine's home folder"; table row "`~/.cursor/mcp.json` | Yes | Yes".
   - Today the server would be rejected by three layers that allow only `codex` and `claude`: `cmd/claude-notifications/agent_notify.go:52` (`agentNotifyFlags`), `internal/agentnotify/mcp/run.go:56` (`mcp.Run`), `internal/agentnotify/sharedrpc/server.go:37` (`sharedrpc.Serve`). The binding's integration reaches them from `agent_notify_shared.go:41`, `:259` and `agent_notify_portable.go:92`.
2. That invocation carries the ID the delivery path gates on: **no, not shown for the CLI**.
   - Delivery ID is the stop hook's `conversation_id` (`internal/cursorsource/source.go:84`, `Facts.ConversationID`).
   - The MCP path reads no ID for a non-Codex adapter (`internal/agentnotify/mcp/run.go`, `requestOrigin`: `session_unavailable`), and no vendor page read says Cursor puts `conversation_id` in the MCP request.
   - H L888 "`conversation_id` | string | Stable ID of the conversation across many turns" is common to all hooks, and H L1172-L1194 `afterMCPExecution` gives `tool_name`, `tool_input`, `mcp_server_name`. But that page is titled "Agents Window hooks" (L3) and L742 scopes the agent hooks to "Agent Chat operations".
   - C L50 says `cursor-agent` reads `~/.cursor/hooks.json`; it does not say which events the CLI fires. No primary source found says it runs `afterMCPExecution`, `beforeMCPExecution` or `postToolUse` for MCP calls. A community forum thread (https://forum.cursor.com/t/cursor-cli-hooks/148511) holds only unverified user reports and is not counted.
3. No change to the host's own approval or security settings: **yes for the design**.
   - An `mcp.json` entry plus an after-execution hook decides no permission. https://docs.grok.com/build/agents-window/mcp L311 "Grok Build asks for approval before using MCP tools by default" (not confirmed for the CLI).
   - `beforeMCPExecution` is unsuitable: it must return `permission` (H L1103-L1136), so an `allow` there would take part in approval.

TODO text (FAIL): **Cursor CLI chat quiet.** Not built: no primary source shows that the legacy Cursor CLI (`cursor-agent`) hands a chat request the `conversation_id` its `stop` hook is gated on. It would take: accepting `cursor` in `agentNotifyFlags`, `mcp.Run` and `sharedrpc.Serve`; a `cursor` adapter whose `set_session_quiet` only answers `requested`; an owned `afterMCPExecution` hook beside `stop` in `internal/cursorinstall` (which today accepts only `stop`, `plan.go:79`) that writes `sessionquiet` level for `cursor` and the hook's `conversation_id`; and a real CLI run proving that hook fires with the same ID as `stop`. Cursor CLI is now the legacy CLI beside the unified Grok Build CLI, so confirm it is still worth targeting first. Sessions page switch works.

Left for the owner to confirm in a real run:
- With a logging-only `afterMCPExecution` hook beside the existing `stop` hook, one `cursor-agent` turn that calls any MCP tool (also log `postToolUse` with matcher `MCP:<tool>`, H L796): does either fire, and does its `conversation_id` match the one from `stop`? A yes reopens this spike.
- Whether `cursor-agent` starts a `~/.cursor/mcp.json` server and asks before the tool call.
- Whether the installed Cursor MCP server really fails to start today (read from code, not run).
