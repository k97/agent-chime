# OpenCode session quiet spike

Static reading only: nothing was built or run. OC1 = https://github.com/anomalyco/opencode/blob/v1.18.33 , OC2 = https://github.com/anomalyco/opencode/blob/v2.0.21 (that tag is commit `8a8bd622a3d7dc29ccf30ec17f84e363ed95ed72`, the one `opencode-plugin/native-v2.mjs:10` already cites).

Verdict: PASS (static)

1. A chat request can invoke something Agent Chime installs: **yes**. Agent Chime already installs one plugin exporting both loaders (`opencode-plugin/plugin.mjs:255`).
   - V1: OC1/packages/plugin/src/index.ts#L226-L228 `tool?: { [key: string]: ToolDefinition }` in `Hooks`; OC1/packages/opencode/src/tool/registry.ts#L199-L204 loads `p.tool` from each plugin through `fromPlugin`. Non-Zod `args` take `legacyJsonSchema` (same file, L131-L137 and L363-L372), so the bundle needs no new import.
   - V2: OC2/packages/plugin/src/promise/index.ts#L50 `readonly tool: ToolDomain` on the setup context; OC2/packages/plugin/src/promise/tool.ts#L26-L32 and L66-L67 `transform` gives an editor with `add(tool)`.
2. That invocation carries the ID the delivery path gates on: **yes, for the root session**.
   - Delivery key: `internal/opencodeevent/privatecodec.go:148` `Session: out.Event.SessionID`.
   - V1 event ID is the native one: vendored tarball `package/v1.js:9-10` (`properties.sessionID`), emitted at `:143` as `sessionID`.
   - V2: `opencode-plugin/native-v2.mjs:33` takes the native `sessionID`; tarball `package/v2-reducer.js:253` and `:115` pass it on unchanged.
   - V1 tool context: OC1/packages/plugin/src/tool.ts#L3-L4 `ToolContext = { sessionID: string`; OC1/packages/opencode/src/session/tools.ts#L60 `sessionID: input.session.id`; `registry.ts#L148-L153` spreads it into the plugin context.
   - V2 tool context: OC2/packages/schema/src/tool.ts#L14-L15 `interface Context { readonly sessionID: Session.ID`; OC2/packages/core/src/tool.ts#L265 `sessionID: input.sessionID`.
3. No change to the host's own approval or security settings: **yes**.
   - V1 `fromPlugin` (`registry.ts#L125-L170`) only exposes `ask`; it never calls it.
   - V2 hides a tool only when a rule wholly denies it (OC2/packages/core/src/tool.ts#L231 and L292-L295); no ask was seen on the execute path in that file.
   - The plugin file Agent Chime already owns is the only thing that changes. A user's own deny rules still apply.

Follow-up task (PASS):
- `opencode-plugin/plugin.mjs`: V1 add `tool.set_session_quiet` to the hooks `server` returns (:109); V2 `context.tool.transform` in `setup` with `options: { codemode: false }`.
- Execute: `(input, context) -> context.sessionID`; reject a child session (`session.get` result has `parentID`).
- `process-registry.mjs`: new closed kind `quiet` (today profile, clock, event only, :159).
- `protocol.mjs`: new `quietReceipt(output)`; do not widen `validateFrame` (four event kinds plus clock provenance).
- New `cmd/claude-notifications/opencode_quiet.go`: `opencode-quiet --protocol 1`, stdin `{"protocol":1,"origin","sessionID","level"}`, same origin and live-image checks as `opencode_event.go`.
- Write: `sessionquiet.New(controlRoot).SetLevel("opencode", sessionID, level)`; register in `main.go`.
- Rebuild `internal/opencodeplugin/dist/agent-notifications.js` in the same commit (`ci-ubuntu.yml:1733` diffs it; `build.mjs` bans non-`node:` imports).
- Tests: `opencode-plugin/quiet.test.mjs`, `cmd/claude-notifications/opencode_quiet_test.go`; `plugin.test.mjs:10` export keys stay unchanged.

Left for the owner to confirm in a real run:
- The installed V1 and V2 hosts list the tool and the model calls it; the next done alert of that session is suppressed.
- A call from a `task` subagent is refused: its `sessionID` is the child's, and only root sessions alert (`protocol.mjs:102`, `admission.go:169`).
- Whether the user's permission rules prompt or hide the tool, and that V2 accepts it as a direct tool.
- An unqualified host registers no tool (the plugin returns early), so chat quiet is absent there.
