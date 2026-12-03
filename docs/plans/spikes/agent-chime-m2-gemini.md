# Gemini CLI session quiet spike

Static reading only: nothing was built or run. G = https://github.com/google-gemini/gemini-cli/blob/v0.62.0 (the version `docs/gemini-notifications.md` records as tested).

Verdict: PASS (static)

1. A chat request can invoke something Agent Chime installs: **yes**, through an MCP server entry. G/docs/tools/mcp-server.md#L133 "Add an `mcpServers` object to your `settings.json` file". The Gemini installer already writes owned entries into that user settings file (`internal/geminiinstall/setup.go:264-277`), today hooks only.
2. That invocation carries the ID the delivery path gates on: **yes, through a tool hook, not through the MCP call**.
   - Delivery ID: `internal/geminisource/decode.go:73` and `:86` copy the hook `SessionID` into `facts.SessionID`.
   - G/docs/hooks/reference.md#L81-L88: the `BeforeTool`/`AfterTool` `matcher` "is compared against the name of the tool being executed", and "Tools from MCP servers follow the naming pattern `mcp_<server_name>_<tool_name>`"; L52 (base input, all hooks) "`session_id`: string, // Unique ID for the current session"; L114-L124 `AfterTool` receives `tool_name`, `tool_input`, `tool_response`, `mcp_context`.
   - Same source for both IDs: G/packages/core/src/hooks/hookEventHandler.ts#L379 `session_id: this.context.config.getSessionId()`, used by `AfterTool` (L108), `Notification` (L144) and `AfterAgent` (L163).
   - G/packages/core/src/scheduler/tool-executor.ts#L114 runs tools through `executeToolWithHooks`, which fires `AfterTool` (`core/coreToolHookTriggers.ts#L182`).
   - No session ID was seen in the MCP request itself (`tools/mcp-client.ts#L1458` sends `_meta: { progressToken }`), so the server must not apply the level.
3. No change to the host's own approval or security settings: **yes**.
   - The server entry leaves `trust` unset: G/docs/tools/mcp-server.md#L173-L174 "When `true`, bypasses all tool call confirmations for this server (default: `false`)". The user keeps Gemini's normal confirmation.
   - `AfterTool` runs after the tool, so the hook decides nothing about approval. It returns only `hookSpecificOutput.additionalContext` (reference.md L131-L133).
   - The vendored `geminihooks` package states it "never changes hooksConfig or trust/security settings" (`types.go`, package comment) and accepts `AfterTool` with a `Matcher`.

Follow-up task (PASS):
- `internal/agentnotify/mcp/run.go`: `gemini` adapter answers `requested` like Claude and never writes; register only `set_session_quiet`.
- `cmd/claude-notifications/agent_notify.go` (`agentNotifyFlags`, :52): accept `--integration gemini`; follow it through `mcp.Run` and `sharedrpc.Serve`.
- `internal/geminiinstall/receipt.go`: third `HookSpec{Event: "AfterTool", Matcher: "^mcp_agent-notify_set_session_quiet$"}`, not `Observer` (the SDK allows that only for AfterAgent and Notification).
- `internal/geminiinstall`: new owned `mcpServers.agent-notify` entry, no `trust`; same lock, CAS, receipt and removal rules.
- `internal/geminisource`: `DecodeAfterTool(ctx, payload) (sessionID, level string, err error)`; check `mcp_context` names our server.
- New `cmd/claude-notifications/gemini_quiet.go`: `sessionquiet.New(controlRoot).SetLevel("gemini", sessionID, level)`, reply with `additionalContext`; write only on a successful `tool_response`.
- Tests: decoder, installer round trip, `gemini_quiet_test.go`; update `docs/gemini-notifications.md` ("not Gemini capabilities").

Left for the owner to confirm in a real run:
- `AfterTool` stdin for the installed Gemini version carries the same `session_id` as that session's `AfterAgent`, and the exact `tool_name` and `mcp_context` shape.
- Default confirmation prompt still appears; a refused call changes nothing.
- Subagent calls report the main session's ID (read as likely from the shared config, not proven).
- Folder trust or an `mcp` allow list does not hide the server; versions other than 0.62.0 behave the same.
