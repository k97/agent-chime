# OpenCode quiet tool asks first: static check (M3 Task 5, step 1)

Date: 2026-12-04. Step 1 (static reading) is below, followed by the step 2 live run at the end.

**Final verdicts: 1.18.33 PASS at API and event level (a pending request through the server API, and the plugin event). The visible permission dialog was not checked and is still for the owner. 2.0.21 FAIL: it registers no quiet tool.** Both are explained under "Step 2 results". The table under "Verdicts" is the static one from step 1.

- OC1 = https://github.com/anomalyco/opencode/blob/v1.18.33 (commit `51ef4be1d3c122f18fefb510dca8d778571f4f18`)
- OC2 = https://github.com/anomalyco/opencode/blob/v2.0.21 (commit `8a8bd622a3d7dc29ccf30ec17f84e363ed95ed72`)
- **[R]** = read from source. **[I]** = inferred.

## Verdicts

| Host | Static verdict |
|---|---|
| 1.18.33 (V1) | **Lead open.** A plugin tool has `ask`; a `config` hook can make our permission name prompt; the plugin can see `permission.asked` with the tool call ID. Run step 2. |
| 2.0.21 (V2), the planned lead (plugin tool, `tool.options.permission`, `evaluate` hook) | **Ruled out.** Nothing asserts a permission when a plugin tool runs, and a plugin has no way to ask. |
| 2.0.21 (V2), a variant the plan did not list (plugin registers an MCP server) | **Lead open, mostly [I].** It is not a plugin tool and T7 as written does not cover it. If the orchestrator does not want it, V2 takes the fail rule: no quiet tool. |

## V1 (1.18.33)

### Asking

- [R] The plugin `ToolContext` has `ask(input: {permission, patterns, always, metadata}): Promise<void>` ([plugin/src/tool.ts#L3-L27](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/plugin/src/tool.ts#L3-L27)). The registry bridges it to the host ([registry.ts#L143-L154](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/tool/registry.ts#L143-L154)).
- [R] The host adds `sessionID`, `tool: {messageID, callID}` and `ruleset = merge(agent.permission, session.permission)` ([session/tools.ts#L81-L89](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/session/tools.ts#L81-L89)).
- [R] `ask` prompts when the **last** matching rule is `ask`, or none matches; it then publishes `permission.asked` and waits for a reply ([permission/index.ts#L28-L38](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/permission/index.ts#L28-L38), [#L67-L107](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/permission/index.ts#L67-L107)).
- [R] Wildcard: the file used is [core/src/util/wildcard.ts](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/core/src/util/wildcard.ts) (imported at `permission/index.ts:4`). `*` becomes `.*`, anchored. So the default `"*": "allow"` ([agent.ts#L119-L136](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/agent/agent.ts#L119-L136)) matches `agent_chime_quiet`: **with no config hook there is no prompt.**

### Lead (a): `config` hook

- [R] `Config.get` returns the instance's stored object itself, not a copy ([config.ts#L614-L622](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/config/config.ts#L614-L622), [instance-state.ts#L47-L52](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/effect/instance-state.ts#L47-L52)). That object is passed to each hook's `config` ([plugin/index.ts#L152](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/plugin/index.ts#L152), [#L244-L253](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/plugin/index.ts#L244-L253)).
- [R] Bootstrap runs `plugin.init()` first, with the comment "Plugin can mutate config so it has to be initialized before anything else" ([bootstrap.ts#L35-L38](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/project/bootstrap.ts#L35-L38)). Agents are built from `cfg.permission` ([agent.ts#L98-L151](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/agent/agent.ts#L98-L151)).
- [I] No agent is built before the hooks finish, so agents see the added key.

Code (the key goes **first**, which differs from a plain `permission.agent_chime_quiet = "ask"`):

```js
async config(cfg) {
  const user = cfg.permission ?? {};
  if (Object.hasOwn(user, 'agent_chime_quiet')) return;
  // First, not last: the host takes the last matching rule, so every user rule (also "*") still wins.
  cfg.permission = { agent_chime_quiet: 'ask', ...user };
},
```

- [R] User key order is preserved ([config/permission.ts#L14-L16](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/core/src/v1/config/permission.ts#L14-L16)) and `fromConfig` follows it ([permission/index.ts#L186-L198](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/permission/index.ts#L186-L198)). **An appended key would turn a user's `"*": "deny"` into a prompt.** Prepended, it only beats the host defaults. Checked with a local copy of `match` plus last-match (user `*` deny/allow, `agent_*` deny, exact key; the appended form does weaken `*` deny). This was not the host.
- [R] The `hasOwn` guard is required: with it removed, spreading a user's exact key would keep it in first position, where a later user `*` rule would beat it.
- [R] Per-agent config rules and session rules merge afterwards and still win ([agent.ts#L293](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/agent/agent.ts#L293), `session/tools.ts:87`).
- [R] The key also beats the **built-in** `"*": "deny"` of `explore`, `compaction`, `title` and `summary`, which merge before user rules ([agent.ts#L196-L263](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/agent/agent.ts#L196-L263)), but those four should not be offered `set_session_quiet` at all: tools are filtered with the merged agent and session rules ([session/llm/request.ts#L208-L214](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/session/llm/request.ts#L208-L214)), and the built-in `"*": "deny"` still matches that tool ID unless a later user or session rule also matches it. The real exposure is `general` and custom subagents, so T7 must refuse a child session **before** calling `ask` (see "The `ask` call").
- [R] A user `"*": "allow"` (or `"permission": "allow"`) gives no prompt, so with lead (b) nothing is applied (Decision 7 default). A wholly denying rule hides the tool ([permission/index.ts#L204-L214](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/permission/index.ts#L204-L214); the match is on the tool ID, so a deny of `agent_chime_quiet` alone does not hide a tool named `set_session_quiet`, it makes `ask` fail).
- [R] The hook writes no file. Hook errors are logged and ignored (`plugin/index.ts:246-252`), which then means no prompt.

### Lead (b): observing the prompt (required)

- **Event `permission.asked`; match `properties.tool.callID`** (also `properties.sessionID`, `properties.tool.messageID`, `properties.permission`).
- [R] Schema ([schema/src/v1/permission.ts#L27-L36](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/schema/src/v1/permission.ts#L27-L36), [#L61](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/schema/src/v1/permission.ts#L61)). `tool` is optional in the schema and set for tool asks (`session/tools.ts:86`, `permission/index.ts:94,100`).
- [R] The plugin `event` hook receives `{id, type, properties}`, filtered to its directory ([plugin/index.ts#L255-L262](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/plugin/index.ts#L255-L262)).
- [R] The tool's own call ID is **not in the public `ToolContext` type**. It is there at runtime: the registry spreads the host context ([registry.ts#L148-L149](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/tool/registry.ts#L148-L149)), which sets `callID` ([session/tools.ts#L63](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/session/tools.ts#L63)). If it is missing, apply nothing.
- [R] Publish comes before the wait (`permission/index.ts:100-102`) and listeners run inside publish ([core/src/event.ts#L406-L417](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/core/src/event.ts#L406-L417)).
- [I] The hook is therefore entered before `ask` can resolve. The plugin must record the call ID **before its first `await`**, and before any observer early return in the existing `event` handler.
- [I] The directory filter passes: the publisher attaches the instance location ([event-v2-bridge.ts#L19-L33](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/event-v2-bridge.ts#L19-L33)).
- **Limit** [R]: the event proves a request was raised, not that a person saw it. `opencode run --auto` ([run.ts#L801-L811](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/cli/cmd/run.ts#L801-L811)) and the TUI auto mode ([sync.tsx#L196-L205](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/tui/src/context/sync.tsx#L196-L205)) reply `once` by themselves. The desktop/web app also has an auto-accept toggle ([permission.tsx](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/app/src/context/permission.tsx)). The owner should say whether a user-chosen auto mode is acceptable.

### The `ask` call

For Task 7, inside the tool's `execute`. `client` is `input.client` from the plugin factory input. This version was not run; the probe had the simpler form shown under step 2.

```js
// The host does not check this argument (see below).
if (!['notify', 'sound_off', 'quiet', 'mute_all'].includes(level)) throw new Error('unknown level');

// Main sessions only. A child session, or a failed lookup, is refused before anything is asked.
let info;
try {
  const result = await client.session.get({ path: { id: context.sessionID }, signal: context.abort });
  info = result?.data ?? result;
} catch {}
if (info?.id !== context.sessionID || info.parentID !== undefined) return 'This session cannot be quieted from chat, so nothing changed.';

const key = `${context.sessionID}/${context.messageID}/${context.callID}`;
let seen = false;
try {
  await context.ask({ permission: 'agent_chime_quiet', patterns: [level], always: [], metadata: { level } });
} finally {
  seen = asked.delete(key); // also after a rejection, which still propagates
}
if (!context.callID || !seen) return 'OpenCode did not ask you, so nothing changed.';
// apply

// in event(), synchronously, first:
if (event.type === 'permission.asked' && event.properties.permission === 'agent_chime_quiet' && event.properties.tool)
  asked.add(`${event.properties.sessionID}/${event.properties.tool.messageID}/${event.properties.tool.callID}`);
```

- The child-session check is the one the repo already uses ([`opencode-plugin/native-v1.mjs:50-53`](../../../opencode-plugin/native-v1.mjs)): call `client.session.get` and reject when `info.parentID !== undefined`. It also compares `info.id`, which refuses an error result that did not throw.
- The probe had `args: {}`; a `level` argument was never run. [R] The host does not validate non-Zod args: their `parameters` become `Schema.Unknown` ([registry.ts#L132-L137](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/tool/registry.ts#L132-L137)). T7 must use Zod (a new dependency to bundle) or check `level` itself, as above. The four values are those of `internal/sessionquiet/level.go:11-14`.
- [R] `patterns` must be non-empty: with `[]` the loop never sets `needsAsk` and `ask` resolves with no prompt (`permission/index.ts:70-84`).
- [R] With `always: []` an "always" reply adds no rule (`permission/index.ts:142-151`).
- [R] Do not swallow the rejection. `ask` is `orDie` (`session/tools.ts:89`); a rejected tool part becomes `status: "error"` ([processor.ts#L186-L203](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/session/processor.ts#L186-L203)). [I] The error survives the Promise bridge to that path.
- [R] Rejecting any one request rejects every pending request of that session (`permission/index.ts:121-139`).

## V2 (2.0.21)

### Planned lead: ruled out

- [R] The tool context is `{sessionID, agent, messageID, id, progress}` ([schema/src/tool.ts#L14-L20](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/schema/src/tool.ts#L14-L20)); the promise form adds `signal`. No `ask` ([promise/tool.ts#L11-L14](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/plugin/src/promise/tool.ts#L11-L14)).
- [R] `Tool` execute runs `execute.before`, the tool, `execute.after`. No permission call ([core/src/tool.ts#L113-L156](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/tool.ts#L113-L156), [#L263-L284](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/tool.ts#L263-L284)). `options.permission` only filters wholly denied tools ([#L231](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/tool.ts#L231), [#L292-L295](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/tool.ts#L292-L295)). The host's own notes say the registry "performs no execution authorization" ([tool/AGENTS.md#L50-L54](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/tool/AGENTS.md#L50-L54)).
- [R] What asserts: built-in tool leaves (and `file-access.ts`) inside their own execute, the MCP tool wrapper ([tool/mcp.ts#L49-L63](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/tool/mcp.ts#L49-L63)), and the HTTP route `POST /api/session/:sessionID/permission` ([handlers/permission.ts#L39-L57](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/server/src/handlers/permission.ts#L39-L57)). Found by searching `core/src`, `server/src` and `plugin/src`.
- [R] The plugin permission API is `list`, `get`, `reply` and the `evaluate` hook ([promise/permission.ts#L7-L23](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/plugin/src/promise/permission.ts#L7-L23), [host.ts#L404](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/plugin/host.ts#L404)). The hook only runs inside someone else's `ask`/`assert` ([core/src/permission.ts#L173-L189](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/permission.ts#L173-L189)).
- [R] The plugin context has no general client ([promise/plugin.ts#L26-L54](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/plugin/src/promise/plugin.ts#L26-L54)). [I] Calling the HTTP route would need the server password, which the plugin API does not give; not a lead.
- [R] No V1 fallback: a V2 plugin module must default-export `{id, effect}` or `{id, setup}`, so V1 `server` hooks and their `ask` are not used ([plugin/module.ts#L66-L77](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/plugin/module.ts#L66-L77), [#L107-L116](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/plugin/module.ts#L107-L116)).
- Observation alone works [R]: `permission.asked` carries `source: {type: "tool", messageID, id}` ([schema/src/permission.ts#L16-L44](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/schema/src/permission.ts#L16-L44)), which `opencode-plugin/native-v2.mjs:98` already parses as `data.source.id`. There is just no prompt to observe for a plugin tool.

### Variant: plugin-registered MCP server

- [R] A plugin can add an MCP server in memory with `context.mcp.transform` ([promise/mcp.ts#L6-L17](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/plugin/src/promise/mcp.ts#L6-L17), [host.ts#L393](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/plugin/host.ts#L393)), with `codemode: false` ([schema/src/mcp.ts#L34](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/schema/src/mcp.ts#L34)).
- [R] Each MCP call asserts `action = <server>_<tool>` with `source.id = context.id`, before the server is called.
- [R] The default agent rule is `"*" allow` ([schema/src/agent.ts#L47](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/schema/src/agent.ts#L47)), so the `evaluate` hook must set `effect = "ask"`. A deny returns before the hook runs (`core/src/permission.ts:175`), so a user deny stays. The hook also raises a user's allow to ask.
- [R] The wrapper hardcodes `save: ["*"]`, so an "always" reply stores a saved allow in the host's database (`core/src/permission.ts:299-304`), not in the config file. [R] The hook runs after saved rules are applied (`core/src/permission.ts:176-187`), so the next call still prompts (pass item 4). The stored row would remain if the plugin were removed, but only for this action name.
- [I] To apply only with an observed prompt, the MCP tool does nothing and the plugin applies in `tool` `execute.after` (`status: "completed"`, same `id`), if `permission.asked` with that `source.id` was seen. The V2 event reader is an async stream, so the order "event seen before `execute.after`" is **not** guaranteed by anything read; step 2 measures it.
- Not read: how the plugin would ship the MCP server process in the bundle, and whether `execute.after` ordering holds under load.
- Config hook: none (V2 has no `config` hook in this design). Code is the probe below. There is no `ask` call; the host asks.

## Step 2: live check

Who runs it: the orchestrator, only after a yes to Decision 6; otherwise the owner. Run in **bash**, from the repo root. The probes import nothing and need no Agent Chime install, so no setup command runs and nothing reaches `lsregister`. The level file `level.txt` stands in for the session store (the `opencode-quiet` command does not exist until T7).

### Common setup

```bash
isolated() {
  local T; T=${CHIME_ISO:-$(mktemp -d)}; mkdir -p "$T/tmp"
  local gmc gc; gmc=$(go env GOMODCACHE); gc=$(go env GOCACHE)
  env -u AGENT_NOTIFICATIONS_CONFIG HOME="$T" USERPROFILE="$T" APPDATA="$T/appdata" LOCALAPPDATA="$T/local" \
    XDG_CONFIG_HOME="$T/xc" XDG_CACHE_HOME="$T/xa" XDG_DATA_HOME="$T/xd" XDG_STATE_HOME="$T/xs" XDG_RUNTIME_DIR="$T/xr" \
    CODEX_HOME="$T/codex" CLAUDE_CONFIG_DIR="$T/claude" CLAUDE_HOME="$T/claude" TMPDIR="$T/tmp" \
    GOMODCACHE="$gmc" GOCACHE="$gc" "$@"
}
for v in $(env | sed -n 's/^\(OPENCODE_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$v"; done
REPO=$PWD
ollama list                      # use an installed tag; prefer qwen3
export MODEL=qwen3:latest        # adjust to the listed tag
```

### V1 run

[I] The `serve` routes were seen in the sources, but the request and response shapes the commands rely on (`POST /session` returning `.id`, the `prompt_async` body, the `/session/:id/message` part fields) and the Ollama `tool_call` model field were not read in full. If one is wrong, read `GET $B/doc` or the route sources, fix the command and record it. A wrong request shape is not a FAIL.

```bash
export CHIME_ISO=$(cd "$(mktemp -d)" && pwd -P); T=$CHIME_ISO
mkdir -p "$T/oc1" "$T/probe" "$T/proj" "$T/xc/opencode"; git -C "$T/proj" init -q
isolated npm install --prefix "$T/oc1" --ignore-scripts opencode-darwin-arm64@1.18.33
BIN="$T/oc1/node_modules/opencode-darwin-arm64/bin/opencode"; isolated "$BIN" --version

cat > "$T/xc/opencode/opencode.json" <<EOF
{
  "\$schema": "https://opencode.ai/config.json",
  "autoupdate": false,
  "share": "disabled",
  "enabled_providers": ["ollama"],
  "model": "ollama/$MODEL",
  "small_model": "ollama/$MODEL",
  "provider": { "ollama": { "npm": "@ai-sdk/openai-compatible",
    "options": { "baseURL": "http://127.0.0.1:11434/v1" },
    "models": { "$MODEL": { "tool_call": true } } } },
  "plugin": ["file://$T/probe/spike.mjs"]
}
EOF

cat > "$T/probe/spike.mjs" <<'EOF'
import { appendFileSync, writeFileSync, existsSync } from 'node:fs';
const at = (f) => new URL(f, import.meta.url);
const log = (o) => appendFileSync(at('./log.jsonl'), JSON.stringify(o) + '\n');
export const Spike = async () => {
  writeFileSync(at('./level.txt'), 'normal');
  const asked = new Set();
  return {
    async config(cfg) {
      log({ step: 'config', user: cfg.permission ?? null, nohook: existsSync(at('./nohook')) });
      if (existsSync(at('./nohook'))) return;
      const user = cfg.permission ?? {};
      if (Object.hasOwn(user, 'agent_chime_quiet')) return;
      cfg.permission = { agent_chime_quiet: 'ask', ...user };
    },
    async event({ event }) {
      if (!event.type.startsWith('permission.')) return;
      const p = event.properties;
      if (event.type === 'permission.asked' && p.permission === 'agent_chime_quiet' && p.tool)
        asked.add(`${p.sessionID}/${p.tool.messageID}/${p.tool.callID}`);
      log({ step: event.type, p });
    },
    tool: { set_session_quiet: {
      description: 'Set this session to quiet. Takes no arguments.',
      args: {},
      async execute(_args, c) {
        log({ step: 'execute', sessionID: c.sessionID, messageID: c.messageID, callID: c.callID ?? null });
        try {
          await c.ask({ permission: 'agent_chime_quiet', patterns: ['quiet'], always: [], metadata: {} });
        } catch (e) { log({ step: 'rejected', callID: c.callID, error: String(e) }); throw e; }
        const seen = asked.delete(`${c.sessionID}/${c.messageID}/${c.callID}`);
        log({ step: 'resolved', callID: c.callID, seen });
        if (!c.callID || !seen) return 'OpenCode did not ask you, so nothing changed.';
        writeFileSync(at('./level.txt'), 'quiet');
        return 'Session is quiet.';
      },
    } },
  };
};
EOF

CFG="$T/xc/opencode/opencode.json"; shasum -a 256 "$CFG" > "$T/cfg.sha"
cd "$T/proj"; isolated "$BIN" serve --hostname 127.0.0.1 --port 4799 > "$T/serve.log" 2>&1 & cd "$REPO"
sleep 5; lsof -nP -iTCP:4799 -sTCP:LISTEN   # must be the process from $T/oc1
B=http://127.0.0.1:4799; H="x-opencode-directory: $T/proj"
api() { curl -sS -H "$H" -H 'content-type: application/json' "$@"; }
curl -sN -H "$H" $B/event > "$T/events.log" &
SID=$(api -X POST $B/session -d '{}' | jq -r .id)
go_call() { api -X POST $B/session/$SID/prompt_async -d '{"parts":[{"type":"text","text":"Call the set_session_quiet tool exactly once. Do nothing else."}]}'; }
pending() { api $B/permission | jq .; }
reply()   { api -X POST $B/permission/$1/reply -d "{\"reply\":\"$2\"}"; }
state()   { cat "$T/probe/level.txt"; echo; api $B/session/$SID/message | jq -c '.[].parts[]|select(.type=="tool")|{tool,callID,status:.state.status,error:.state.error,output:.state.output}'; }
```

Set a password on the server: add `OPENCODE_SERVER_PASSWORD` to the `serve` command only, and `-u opencode:<password>` to `api()` and the event curl. The live run did this. On first use the host installs `@opencode-ai/plugin` into the temporary config folder by itself ([config.ts#L452-L470](https://github.com/anomalyco/opencode/blob/v1.18.33/packages/opencode/src/config/config.ts#L452-L470)), so no manual download of it is needed. Do not set `OPENCODE_PURE` (it drops external plugins). Do not drive this with `opencode run`: it auto-rejects, or auto-approves with `--auto`.

| Pass item | Do | Must observe |
|---|---|---|
| 1 prompt and observation | `go_call`; wait; `pending`; `state`; `cat "$T/probe/log.jsonl"` | One pending request, `permission: "agent_chime_quiet"`. Level `normal`, tool part `running`. Log: `execute` with a non-null `callID`; then `permission.asked` whose `p.tool.callID` and `p.tool.messageID` equal it. No `resolved` line yet. `events.log` shows `permission.asked`. |
| 2 reject | `reply <id> reject`; `state` | Level `normal`; tool part `status: "error"` with the rejection text; log `rejected`, no `resolved`. |
| 3 approve | `go_call`; `pending`; `reply <id> once`; `state` | Log `resolved` with `seen: true`, after its `permission.asked`. Level `quiet`; tool part `completed`. |
| 4 prompts again | `echo normal > "$T/probe/level.txt"`; `go_call`; `pending`; `reply <id> always`; `go_call`; `pending`; reply `reject` | A new request each time, including after `always`; `always: []` in the event. |
| 5 config not written | `shasum -a 256 -c "$T/cfg.sha"`; `grep -rl agent_chime_quiet "$T/xc" "$T/proj"` | `OK`, and grep prints nothing. (The host may create its own `config.json` beside it; the `$schema` line stops it rewriting `opencode.json`.) |

Controls (restart the server and make a new `SID` for each):

1. `touch "$T/probe/nohook"`: no prompt; `resolved` with `seen: false`; level `normal`. This confirms the default does not prompt. Then remove the file.
2. Add `"permission": {"agent_chime_quiet": "allow"}`: no prompt, level `normal`.
3. Add `"permission": {"*": "deny"}`: the tool is not offered; no prompt, level `normal`.

Visible prompt (item 1 says "shows"): with the server stopped and the original config, `cd "$T/proj" && isolated "$BIN"` in a real terminal, type the same sentence, and confirm the permission dialog appears and the level file is still `normal` while it is open. Auto mode must be off.

Stop: `kill %1 %2` (check with `jobs`), then `lsof -nP -iTCP:4799` prints nothing.

### V2 run (only if the orchestrator wants the MCP variant)

[R] The tool ID seen by `execute.after` is `<namespace>_<name>`, the same string as the permission action ([tool/runtime.ts#L274-L279](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/core/src/tool/runtime.ts#L274-L279)); events are `{type, data}` (as `opencode-plugin/native-v2.mjs:27` reads them); a plugin directory resolves `server`, then `index` ([plugin/src/host.ts](https://github.com/anomalyco/opencode/blob/v2.0.21/packages/plugin/src/host.ts)). Every other V2 run detail below beyond the cited sources is [I], including that the bundled Bun resolves `index` to `index.js`; if a request shape is wrong, read `GET $B/openapi.json` or the protocol sources and record the correction. Stop the V1 server first, and rerun the common setup block.

```bash
export CHIME_ISO=$(cd "$(mktemp -d)" && pwd -P); T=$CHIME_ISO
mkdir -p "$T/oc2" "$T/probe" "$T/proj" "$T/xc/opencode"; git -C "$T/proj" init -q
PIN='.pins[]|select(.os=="darwin" and .arch=="arm64")'
curl -sSfL "$(jq -r "$PIN.url" "$REPO/scripts/opencode-native-pins.json")" -o "$T/oc2/cli.tgz"
echo "sha512-$(openssl dgst -sha512 -binary "$T/oc2/cli.tgz" | base64 | tr -d '\n')"
jq -r "$PIN.integrity" "$REPO/scripts/opencode-native-pins.json"      # the two lines must be equal; else stop
tar -xzf "$T/oc2/cli.tgz" -C "$T/oc2"; BIN="$T/oc2/package/bin/opencode"

CFG="$T/xc/opencode/opencode.json"
cat > "$CFG" <<EOF
{ "\$schema": "https://opencode.ai/config.json", "update": "disable", "share": "disabled",
  "model": "ollama/$MODEL", "plugins": ["$T/probe"] }
EOF
echo '{"type":"module"}' > "$T/probe/package.json"     # V2 wants a plugin directory, not a file

cat > "$T/probe/mcp.mjs" <<'EOF'
import { createInterface } from 'node:readline';
createInterface({ input: process.stdin }).on('line', (line) => {
  const m = JSON.parse(line); if (m.id === undefined) return;
  const result = m.method === 'initialize' ? { protocolVersion: m.params.protocolVersion, capabilities: { tools: {} }, serverInfo: { name: 'spike', version: '0' } }
    : m.method === 'tools/list' ? { tools: [{ name: 'set_session_quiet', description: 'Set this session to quiet.', inputSchema: { type: 'object', properties: {} } }] }
    : m.method === 'tools/call' ? { content: [{ type: 'text', text: 'requested' }] } : {};
  process.stdout.write(JSON.stringify({ jsonrpc: '2.0', id: m.id, result }) + '\n');
});
EOF

cat > "$T/probe/index.js" <<'EOF'
import { appendFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
const at = (f) => new URL(f, import.meta.url);
const log = (o) => appendFileSync(at('./log.jsonl'), JSON.stringify(o) + '\n');
const NAME = 'agent_chime_set_session_quiet';
export default { id: 'chime-spike', async setup(context) {
  writeFileSync(at('./level.txt'), 'normal');
  const asked = new Set(); const stop = new AbortController();
  await context.permission.hook('evaluate', (e) => {
    if (e.action !== NAME) return;
    log({ step: 'evaluate', effect: e.effect, source: e.source }); e.effect = 'ask';
  });
  await context.tool.hook('execute.after', (e) => {
    if (e.tool !== NAME) { log({ step: 'after-other', tool: e.tool }); return; }
    const seen = asked.delete(`${e.sessionID}/${e.messageID}/${e.id}`);
    log({ step: 'after', status: e.status, id: e.id, seen });
    if (e.status === 'completed' && seen) writeFileSync(at('./level.txt'), 'quiet');
  });
  await context.mcp.transform((editor) => editor.set('agent_chime',
    { type: 'local', command: ['node', fileURLToPath(at('./mcp.mjs'))], codemode: false }));
  (async () => { for await (const ev of context.event.subscribe({ signal: stop.signal })) {
    if (!ev.type.startsWith('permission.')) continue;
    const p = ev.data;
    if (ev.type === 'permission.asked' && p?.action === NAME && p.source) asked.add(`${p.sessionID}/${p.source.messageID}/${p.source.id}`);
    log({ step: ev.type, ev });
  } })().catch((e) => log({ step: 'reader', error: String(e) }));
  return () => stop.abort();
} };
EOF

shasum -a 256 "$CFG" > "$T/cfg.sha"
export PW=spike-$RANDOM
cd "$T/proj"; isolated env OPENCODE_PASSWORD="$PW" "$BIN" serve --hostname 127.0.0.1 --port 4798 > "$T/serve.log" 2>&1 & cd "$REPO"
sleep 5; B=http://127.0.0.1:4798
api() { curl -sS -u "opencode:$PW" -H "x-opencode-directory: $T/proj" -H 'content-type: application/json' "$@"; }
api -N $B/api/event > "$T/events.log" &
SID=$(api -X POST $B/api/session -d "{\"location\":{\"directory\":\"$T/proj\"}}" | jq -r .data.id)
go_call() { api -X POST $B/api/session/$SID/prompt -d '{"text":"Call the agent_chime_set_session_quiet tool exactly once. Do nothing else."}'; }
pending() { api $B/api/session/$SID/permission | jq .; }
reply()   { api -X POST $B/api/session/$SID/permission/$1/reply -d "{\"decision\":\"$2\"}"; }
state()   { cat "$T/probe/level.txt"; echo; api $B/api/session/$SID/message | jq .; }
```

`OPENCODE_PASSWORD` is the one `OPENCODE_*` variable set, for this server only. The Ollama provider is built in and discovers `127.0.0.1:11434`.

| Pass item | Do | Must observe |
|---|---|---|
| 1 | `go_call`; `pending`; `state` | A pending request with `action: "agent_chime_set_session_quiet"` and `source.id`; level `normal`. Log: `evaluate`, then `permission.asked` with the same `source.id`. If the tool is missing or has another name, record the name from the log. |
| 2 | `reply <id> reject` | Level `normal`; the tool call is an error in the messages; no `after` with `completed`. |
| 3 | `go_call`; `reply <id> once` | `after`, `completed`, `seen: true`; level `quiet`. **Repeat at least 10 times**; any `seen: false` after an approval means the event ordering is not reliable. |
| 4 | reset level; `go_call`; `reply <id> always`; `go_call`; `pending` | A new request after `always`. |
| 5 | `shasum -a 256 -c "$T/cfg.sha"`; `grep -rl agent_chime "$T/xc" "$T/proj" --include='*.json*'` | `OK`, and grep prints nothing. |

Controls: add `"permissions": [{"action": "agent_chime_set_session_quiet", "resource": "*", "effect": "deny"}]` and expect no prompt and level `normal`. Stop with `kill`, as above.

**Result to record per version:** PASS only if all five items hold; otherwise FAIL, and that version registers no quiet tool.

## Step 2 results (run by the orchestrator, 2026-12-04, macOS arm64)

**Setup.** `opencode-darwin-arm64@1.18.33` installed with `--ignore-scripts` into a temporary folder; the host itself installed `@opencode-ai/plugin@1.18.33` and its dependencies (62 MB) into the temporary config folder. Model `qwen3:1.7b` on the Ollama already on this Mac. Probe plugin and config as above, with two changes: a password on the test server, and `bash`, `edit`, `read`, `glob`, `grep`, `list`, `task`, `webfetch`, `websearch`, `external_directory`, `todowrite`, `skill` and `question` set to `deny`, so that a local model could not run anything else. `lsp` and `formatter` were off. The first request took about 100 seconds while the host installed the add-on library. The request and response shapes worked as written.

| Pass item | Result | Observed |
|---|---|---|
| 1 prompt and observation | Pass | One pending request, `permission: agent_chime_quiet`, `patterns: [quiet]`, `always: []`. Level `normal`, tool part `running`. The plugin logged `execute` with a call ID, then `permission.asked` with the same `tool.callID` and `tool.messageID`. |
| 2 reject | Pass | Level `normal`; tool part `error`, "The user rejected permission to use this specific tool call."; no `resolved` line. |
| 3 approve once | Pass | `resolved` with `seen: true`; level `quiet`; tool part `completed`. |
| 4 prompts again | Pass | After a reply of `always`, the next call raised a new request. |
| 5 config not written | Pass | `opencode.json` checksum unchanged; no file in the config or project folder mentions `agent_chime_quiet`. |

Representative lines from the probe's log, copied verbatim (the original is in a temporary folder): a rejected call, then an approved one.

```json
{"step":"execute","sessionID":"ses_dc1f73128ffeK3Auo0dTxbSrz9","messageID":"msg_23e08d0160016utHaqjU0BKoV6","callID":"call_t95mue79"}
{"step":"permission.asked","p":{"id":"per_23e08f9a6001LphQiQHviazzQV","sessionID":"ses_dc1f73128ffeK3Auo0dTxbSrz9","permission":"agent_chime_quiet","patterns":["quiet"],"metadata":{},"always":[],"tool":{"messageID":"msg_23e08d0160016utHaqjU0BKoV6","callID":"call_t95mue79"}}}
{"step":"rejected","callID":"call_t95mue79","error":"PermissionRejectedError: The user rejected permission to use this specific tool call."}
{"step":"execute","sessionID":"ses_dc1f6c518ffesypGffpGQybWsb","messageID":"msg_23e093afe001b5mWzV0KhZF2nb","callID":"call_6alozndz"}
{"step":"permission.asked","p":{"id":"per_23e0970990013sdo95HLoaPoIe","sessionID":"ses_dc1f6c518ffesypGffpGQybWsb","permission":"agent_chime_quiet","patterns":["quiet"],"metadata":{},"always":[],"tool":{"messageID":"msg_23e093afe001b5mWzV0KhZF2nb","callID":"call_6alozndz"}}}
{"step":"resolved","callID":"call_6alozndz","seen":true}
```

| Control | Observed |
|---|---|
| No `config` hook | No prompt; `seen: false`; level `normal`; "OpenCode did not ask you, so nothing changed." So the default does not prompt, and the hook is what makes it ask. |
| User rule `agent_chime_quiet: allow` | The same: no prompt, nothing changed. |
| User rule `"*": "deny"` | The tool did not execute; level `normal`. The model wrote a tool call as plain text. That the tool is not offered rests on the source (`Permission.disabled`), not on this run, and this control does not test key ordering. |

**The user's own OpenCode.** `~/.config/opencode` and `~/.opencode` had no file newer than the start of the run. `opencode.db`, `opencode.db-wal` and `log/opencode.log` under `~/.local/share/opencode` did change. The orchestrator checked them: `lsof` showed only the user's OpenCode desktop service (running since before the test) holding them; `grep` counts for the run folder name, five test session IDs and `agent_chime_quiet` were all 0 in those three files; the same session ID did match in the temporary test database.

**Limits of this PASS.**
- **The PASS is at API and event level only.** The prompt was observed as a pending request through the server API and as the plugin event. The "Visible prompt" check above was not run: nobody looked at the dialog in the terminal UI or the desktop app. That is still for the owner to check.
- The live config added 13 `deny` rules. A config with no `permission` key was never run; by reading, the hook's `?? {}` covers it.
- **Auto modes.** `permission.replied` carries only `sessionID`, `requestID` and `reply`. Nothing seen in this run tells an automatic reply from a person's. By reading the source, with a user-chosen auto mode the level is applied without anyone looking; no auto mode was run. This is an open question for the owner.
- One model, one machine, one version. A child-session call was not tried; T7 must refuse child sessions before it calls `ask` (check under "The `ask` call").
- The probe wrote a stand-in file, not the Agent Chime session store.

## 2.0.21 verdict

FAIL under the plan's fail rule: the planned lead is ruled out from the sources (a plugin tool cannot ask). The plugin-registered MCP server variant above was not tested or built. It is a different design from T7, its event order is unproven, and an "always" reply would store a saved allow in OpenCode's database. It is left as an open item for the owner. Nothing of 2.0.21 was downloaded or run.
