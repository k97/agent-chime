// The "MCP server" tab of the Sessions page. No bindings, so node can run checks/sessions.check.ts.
// Static text about internal/agentnotify/mcp, internal/sessionquiet and each agent's setup: change it with them.
import {levels} from "./sessionrows";

const code = (s: string) => `<code translate="no">${s}</code>`;
const defs = (rows: [term: string, text: string][]) =>
    `<dl class="group defs">${rows.map(([term, text]) => `<div><dt>${term}</dt><dd>${text}</dd></div>`).join("")}</dl>`;

const lets: Record<string, string> = {
    notify: "Alerts arrive as you have set them up.",
    sound_off: "Alerts arrive without sound. In Claude Code, alerts sent with notify keep their sound.",
    quiet: "Stops “done”, “review” and “agent stopping” alerts and the chat’s info and progress alerts. Questions, permission requests, errors and the rest still arrive.",
    mute_all: "Nothing alerts, not even permission requests.",
};

export const mcpHTML = () => `<div class="mcp">
    <p>The notification engine includes an MCP (Model Context Protocol) server: a small program your coding agent runs to give its chats notification tools. This app does not install it and cannot tell whether an agent has it.</p>
    <h2>Tools</h2>
    ${defs([
        [code("set_session_quiet"), "Sets how loud alerts are for one chat. The agent is told to use it only when you ask there."],
        [code("notify"), "Sends you an alert from the chat, for example when you ask for one or the agent needs help."],
        [code("notification_status"), "Reads the setup, including whether a clicked alert may return you to the chat. Sends and changes nothing."],
    ])}
    <p class="small subtle">No chat tool changes which sound plays or the volume. Change those on the Sounds page.</p>
    <h2>Quiet levels</h2>
    ${defs(levels.map(([value, label]) => [label, lets[value]]))}
    <h2>Say it in chat</h2>
    <ul class="group rows say"><li>“Keep quiet for this session.”</li><li>“Mute all alerts in this chat.”</li><li>“Send me a notification if you get stuck and need my help.” (Claude Code and Codex)</li></ul>
    <h2>By agent</h2>
    ${defs([
        ["Claude Code", "All three tools. The engine’s installer adds the server if the release supports it; installing only the plugin inside Claude does not."],
        ["Codex", `All three tools. Added by the engine’s installer (if the release supports it) or by ${code("setup-codex")}, unless you pass ${code("--skip-agent-notify")}.`],
        ["Gemini CLI", `Only ${code("set_session_quiet")}, and only if your Gemini setup has chat quiet: set up with ${code("--chat-quiet")}, or kept from an earlier install. Setup with ${code("--chat-quiet")} adds the server and a hook to your user ${code("settings.json")}.`],
        ["Qoder", `Only ${code("set_session_quiet")}, and only if your Qoder setup has chat quiet: set up with ${code("--chat-quiet")}, or kept from an earlier install. macOS or Linux only, not Windows.`],
        ["Pi", `Not this server: the Agent Chime extension for Pi has its own ${code("set_session_quiet")} tool.`],
        ["OpenCode", `Not this server: on OpenCode 1.18.33 only, the Agent Chime plugin has its own ${code("set_session_quiet")} tool, and OpenCode asks you before the level changes. If you chose an OpenCode auto mode that answers permission prompts by itself, the prompt is answered without you, and the plugin cannot tell. This tool has not yet been run against OpenCode.`],
        ["Cursor CLI", "No quieting from chat."],
    ])}
    <p class="small subtle">After setup, restart the agent and start a new chat. In Claude Code, Gemini CLI and Qoder the quiet tool only answers “requested”, and a hook applies the level. Count it as changed only once the agent reports the hook’s note, such as “Agent Chime: this session is now Quiet.” Quieting from chat works only with the default control directory, not a custom one. Quieting from chat has not yet been tried with real agents.</p>
</div>`;
