// The "MCP server" tab of the Sessions page. No bindings, so node can run checks/sessions.check.ts.
// Static text about internal/agentnotify (mcp, registration, clientsetup, portableasset, portablesetup), internal/sessionquiet,
// internal/geminisource, internal/geminiinstall, internal/qoderpackage and each agent's setup: change it with them.
import {levels} from "./sessionrows";

const code = (s: string) => `<code translate="no">${s}</code>`;
const cmd = (s: string) => `<code class="cmd" translate="no">${s}</code>`; // long enough to wrap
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
    <h2>Connection</h2>
    ${defs([
        ["Transport", "Local stdio. The agent starts the server as a program on your computer and talks to it over standard input and output. There is no URL or port to enter."],
        ["Command", `${cmd("&lt;engine&gt; mcp-server --integration &lt;agent&gt;")}<br>${code("&lt;engine&gt;")} is the path to the installed engine. ${code("&lt;agent&gt;")} is ${code("claude")}, ${code("codex")}, ${code("gemini")} or ${code("qoder")}. The installer’s Claude Code and Codex plugin starts it another way, shown under By agent.`],
        ["Server name", `${code("agent-chime")} for setups made by Agent Chime builds. Other installs may use ${code("agent-notifications")}, ${code("agent_notifications")} or ${code("agent-notify")}, so check the agent’s MCP config.`],
    ])}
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
        ["Claude Code", "All three tools. The engine’s installer adds the server if the release supports it; installing only the plugin inside Claude does not." +
            `<br>Installer setup: listed at the top level of the ${code(".mcp.json")} in the ${code("agent-notify")} plugin it adds, started through a launcher with ${cmd("portable-launch --locator &lt;file&gt;")}.<br>Manual ${code("setup-notifications configure")}: under ${code("mcpServers")} in ${code("~/.claude.json")} (or ${code(".claude.json")} in a custom Claude config folder), with the command above.`],
        ["Codex", `All three tools. Added by the engine’s installer (if the release supports it) or by ${code("setup-codex")}, unless you pass ${code("--skip-agent-notify")}.<br>Installer setup: under ${code("mcpServers")} in the ${code(".mcp.json")} of the ${code("agent-notify")} plugin it adds, started with ${cmd("portable-launch --data-root &lt;folder&gt; --locator &lt;file&gt;")}.<br>${code("setup-codex")}: under ${cmd("[mcp_servers.agent-chime]")} in ${code("config.toml")} in your Codex home (${code("~/.codex")} by default), with the command above.`],
        ["Gemini CLI", `Only ${code("set_session_quiet")}, and only if your Gemini setup has chat quiet: set up with ${code("--chat-quiet")}, or kept from an earlier install. Setup with ${code("--chat-quiet")} adds the server and a hook to your user ${code("settings.json")} (in ${code("~/.gemini")} by default). The server is under ${code("mcpServers")} and runs the command above.`],
        ["Qoder", `Only ${code("set_session_quiet")}, and only if your Qoder setup has chat quiet: set up with ${code("--chat-quiet")}, or kept from an earlier install. macOS or Linux only, not Windows. The server is under ${code("mcpServers")} in the ${code(".mcp.json")} of the ${code("agent-notifications-qoder")} plugin and runs the plugin’s own copy of the engine with the command above.`],
        ["Pi", `Not this server: the Agent Chime extension for Pi has its own ${code("set_session_quiet")} tool.`],
        ["OpenCode", `Not this server: on OpenCode 1.18.33 only, the Agent Chime plugin has its own ${code("set_session_quiet")} tool, and OpenCode asks you before the level changes. If you chose an OpenCode auto mode that answers permission prompts by itself, the prompt is answered without you, and the plugin cannot tell. This tool has not yet been run against OpenCode.`],
        ["Cursor CLI", "No quieting from chat."],
    ])}
    <p class="small subtle">After setup, restart the agent and start a new chat. In Claude Code, Gemini CLI and Qoder the quiet tool only answers “requested”, and a hook applies the level. Count it as changed only once the agent reports the hook’s note, such as “Agent Chime: this session is now Quiet.” Quieting from chat works only with the default control directory, not a custom one. Quieting from chat has not yet been tried with real agents.</p>
</div>`;
