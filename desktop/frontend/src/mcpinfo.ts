// The "MCP server" tab of the Sessions page. No bindings, so node can run checks/sessions.check.ts.
// Static text about internal/agentnotify (mcp, registration, clientsetup, portableasset, portablesetup), internal/sessionquiet,
// internal/geminisource, internal/geminiinstall, internal/qoderpackage and each agent's setup: change it with them.
import {levels} from "./sessionrows";

const code = (s: string) => `<code translate="no">${s}</code>`;
const cmd = (s: string) => `<code class="cmd" translate="no">${s}</code>`; // long enough to wrap
const defs = (rows: [term: string, text: string][]) =>
    `<dl class="group defs">${rows.map(([term, text]) => `<div><dt>${term}</dt><dd>${text}</dd></div>`).join("")}</dl>`;

const lets: Record<string, string> = {
    notify: "Alerts as you set them up.",
    sound_off: "Alerts without sound. In Claude Code, notify alerts keep their sound.",
    quiet: "Stops “done”, “review”, “agent stopping” and the chat’s info and progress alerts. Questions, permission requests, errors and the rest still arrive.",
    mute_all: "Nothing alerts, not even permission requests.",
};
const more = (s: string) => `<br><span class="small subtle">${s}</span>`; // install-path detail, secondary to the main line

export const mcpHTML = () => `<div class="mcp">
    <p>The engine’s MCP server gives your agent’s chats notification tools. Agent Chime doesn’t install it or detect it.</p>
    <h2>Connection</h2>
    ${defs([
        ["Transport", "Local stdio, started by the agent. No URL or port."],
        ["Command", `${cmd("&lt;engine&gt; mcp-server --integration &lt;agent&gt;")}${more(`${code("&lt;engine&gt;")} is the engine’s path. ${code("&lt;agent&gt;")} is ${code("claude")}, ${code("codex")}, ${code("gemini")} or ${code("qoder")}. The installer plugins for Claude Code and Codex launch it differently (see By agent).`)}`],
        ["Server name", `${code("agent-chime")}. Other installs may use ${code("agent-notifications")}, ${code("agent_notifications")} or ${code("agent-notify")}.`],
    ])}
    <h2>Tools</h2>
    ${defs([
        [code("set_session_quiet"), "Sets this chat’s alert level. The agent is told to use it only when you ask."],
        [code("notify"), "Sends you an alert, for example when the agent needs help."],
        [code("notification_status"), "Read-only: shows the setup, including whether clicking an alert returns you to the chat."],
    ])}
    <p class="small subtle">Sound and volume aren’t set from chat. Use the Sounds page.</p>
    <h2>Quiet levels</h2>
    ${defs(levels.map(([value, label]) => [label, lets[value]]))}
    <h2>Say it in chat</h2>
    <ul class="group rows say"><li>“Keep quiet for this session.”</li><li>“Mute all alerts in this chat.”</li><li>“Notify me if you get stuck.” (Claude Code and Codex)</li></ul>
    <h2>By agent</h2>
    ${defs([
        ["Claude Code", `All three tools. Top level of the ${code("agent-notify")} plugin’s ${code(".mcp.json")} (installer), or ${code("mcpServers")} in ${code("~/.claude.json")} (${code("setup-notifications configure")}), running the command above.` +
            more(`The installer adds it only if the release supports it, launched with ${cmd("portable-launch --locator &lt;file&gt;")}. Installing just the plugin inside Claude doesn’t add it. A custom Claude config folder uses its own ${code(".claude.json")}.`)],
        ["Codex", `All three tools. ${code("mcpServers")} in the ${code("agent-notify")} plugin’s ${code(".mcp.json")} (installer), or ${cmd("[mcp_servers.agent-chime]")} in ${code("config.toml")} in your Codex home (${code("setup-codex")}), running the command above.` +
            more(`The installer adds it only if the release supports it, launched with ${cmd("portable-launch --data-root &lt;folder&gt; --locator &lt;file&gt;")}. Codex home is ${code("~/.codex")} by default. ${code("--skip-agent-notify")} skips it.`)],
        ["Gemini CLI", `Only ${code("set_session_quiet")}, only with ${code("--chat-quiet")}. ${code("mcpServers")} in your user ${code("settings.json")} (${code("~/.gemini")} by default), running the command above.` +
            more("That setup also adds a hook. A chat-quiet setup from an earlier install is kept.")],
        ["Qoder", `Only ${code("set_session_quiet")}, only with ${code("--chat-quiet")}, and not on Windows. ${code("mcpServers")} in the ${code("agent-notifications-qoder")} plugin’s ${code(".mcp.json")}.` +
            more("Runs the plugin’s own engine copy with the command above. A chat-quiet setup from an earlier install is kept.")],
        ["Pi", `Not this server: the Agent Chime extension has its own ${code("set_session_quiet")}.`],
        ["OpenCode", `Not this server: the Agent Chime plugin has its own ${code("set_session_quiet")} (OpenCode 1.18.33 only). OpenCode asks you first. An auto mode that answers prompts itself changes the level without you, and nothing says so.`],
        ["Cursor CLI", "No quieting from chat."],
    ])}
    <p class="small subtle">After setup, restart the agent and start a new chat. Quieting from chat needs the default control directory. In Claude Code, Gemini CLI and Qoder, ${code("set_session_quiet")} only answers “requested”, and a hook applies the level. The level has changed only once the agent shows the hook’s note, such as “Agent Chime: this session is now Quiet.”</p>
</div>`;
