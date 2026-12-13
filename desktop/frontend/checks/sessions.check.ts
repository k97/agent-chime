// Run: node checks/sessions.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
import assert from "node:assert/strict";
import {registerHooks} from "node:module";

// sessions.ts runs here with a fake App: the generated bindings and sounds.ts need the web view.
const data = (js: string) => ({url: `data:text/javascript,${encodeURIComponent(js)}`, shortCircuit: true});
registerHooks({
    resolve(specifier, context, next) {
        if (specifier.endsWith("/agent-notifications/desktop")) return data("export const App = globalThis.fakeApp;");
        if (specifier === "./sounds") return data("export const box = html => `<p class=\"notice\">${html}</p>`;");
        return next(specifier.startsWith(".") && !specifier.endsWith(".ts") ? `${specifier}.ts` : specifier, context);
    },
});
const {ago, title, rowHTML} = await import("../src/sessionrows.ts");

assert.equal(ago(0, 59_000), "now");
assert.equal(ago(0, 60_000), "1 min ago");
assert.equal(ago(0, 12 * 60_000), "12 min ago");
assert.equal(ago(0, 3_600_000), "1 h ago");
assert.equal(ago(0, 24 * 3_600_000), "1 d ago");
assert.equal(ago(0, 3 * 86_400_000 + 1), "3 d ago");
assert.equal(ago(5_000, 0), "now"); // a clock that moved back

const row = {key: "abcdef0123", agent: "Claude", name: "<img src=x onerror=1>", branch: "", level: "quiet", lastSeen: 0};
assert.ok(!rowHTML(row, 0).includes("<img"));
assert.match(rowHTML(row, 0), /value="quiet"[^>]*checked/);
assert.equal(rowHTML(row, 0).match(/checked/g)!.length, 1);
assert.equal(title({...row, name: ""}), "Session abcdef");
assert.equal(title({...row, name: "api-server", branch: "main"}), "api-server · main");
assert.equal(title({...row, name: "api-server"}), "api-server");
const hostile = rowHTML({key: `"><b k`, agent: "<b a", name: "n", branch: `"><b br`, level: "quiet", lastSeen: 0}, 0);
assert.ok(!hostile.includes("<b") && !hostile.includes(`""`) && hostile.includes(`data-key="&quot;&gt;&lt;b k"`), hostile);
const named = rowHTML({...row, name: "web", branch: "fix/login"}, 12 * 60_000);
assert.ok(named.includes('<fieldset class="seg"><legend>Level for web · fix/login</legend>'));
assert.equal(named.match(/name="level-abcdef0123"/g)!.length, 4);
for (const text of ["Claude", "12 min ago", "Notify", "Sound off", "Quiet", "Mute all"]) assert.ok(named.includes(text), text);

// The page, over a fake App that keeps levels as the store would.
let stored = {default: "notify", sessions: [{...row, name: "web", level: "notify", lastSeen: Date.now()}]};
let refuse = "", broken = "", reads = 0;
const answer = () => structuredClone(stored);
Object.assign(globalThis, {
    document: {querySelectorAll: () => []},
    fakeApp: {
        async Sessions() { reads++; if (broken) throw new Error(broken); return answer(); },
        async SetSessionLevel(key: string, level: string) {
            if (refuse) throw new Error(refuse);
            stored.sessions.find(s => s.key === key)!.level = level;
            return answer();
        },
        async SetDefaultLevel(level: string) {
            if (refuse) throw new Error(refuse);
            stored.default = level;
            return answer();
        },
    },
});
const page = await import("../src/sessions.ts");
let html = "", draws = 0, explode = false;
const ctx = {render() {
    draws++;
    if (explode) { explode = false; throw new Error("draw failed"); }
    html = page.render(ctx);
}} as any;
const settle = () => new Promise(done => setTimeout(done, 10));
const radio = (value: string) => ({name: "level-abcdef0123", value, dataset: {}, closest: () => ({dataset: {key: "abcdef0123"}})}) as any;
const select = (value: string) => ({value, dataset: {act: "default-level"}, closest: () => null}) as any;
const checked = (value: string) => new RegExp(`value="${value}" checked`).test(html);

ctx.render();
assert.match(html, /Loading sessions…/);
page.refresh(ctx);
await settle();
assert.ok(checked("notify") && html.includes("web"));
assert.ok(html.includes("<h1>Sessions</h1>") && html.includes("New sessions start as"));
assert.match(html, /<select data-act="default-level">/);
assert.ok(html.includes("Quiet stops “done” and “review” alerts. Questions, permission requests and errors still arrive."));

// Unchanged data is not drawn again, so focus and an open select survive.
let before = draws;
page.refresh(ctx);
await settle();
assert.equal(draws, before);
stored.sessions[0].level = "quiet"; // set from chat
page.refresh(ctx);
await settle();
assert.equal(draws, before + 1);
assert.ok(checked("quiet"));

// A refused save shows the error and redraws the true value, although the data did not change.
refuse = "<disk> full";
before = reads;
html = ""; // the radio on screen now shows a choice that was never saved
page.change(ctx, radio("mute_all"), "change");
await settle();
assert.ok(checked("quiet") && !checked("mute_all"), html);
assert.ok(html.includes("Could not confirm") && reads > before, html);
assert.ok(!html.includes("disk") && !html.includes("full"), "raw store text shown: " + html);
page.refresh(ctx); // the error outlives the next poll
await settle();
assert.ok(page.render(ctx).includes("Could not confirm"));
html = "";
page.change(ctx, select("mute_all"), "change");
await settle();
assert.match(html, /<option value="notify" selected>/);
assert.ok(html.includes("Could not confirm"));

// A save that works clears the error; "input" events from the same controls save nothing.
refuse = "";
page.change(ctx, select("sound_off"), "input");
await settle();
assert.equal(stored.default, "notify");
page.change(ctx, select("sound_off"), "change");
await settle();
assert.match(html, /<option value="sound_off" selected>/);
page.change(ctx, radio("mute_all"), "change");
await settle();
assert.ok(checked("mute_all") && !html.includes("Could not confirm"));

// A save whose redraw throws does not stop the saves queued after it.
explode = true;
page.change(ctx, radio("quiet"), "change");
page.change(ctx, radio("mute_all"), "change");
await settle();
assert.ok(checked("mute_all") && stored.sessions[0].level === "mute_all", html);

// A poll started before a save must not draw over it afterwards, even if its reply is slow.
const real = (globalThis as any).fakeApp.Sessions;
let release: any;
(globalThis as any).fakeApp.Sessions = async () => { const old = answer(); await new Promise(r => release = r); return old; };
page.refresh(ctx);
page.change(ctx, radio("notify"), "change");
await settle();
(globalThis as any).fakeApp.Sessions = real;
release();
await settle();
assert.ok(checked("notify"));

// A failed read shows no levels as if they were current, and offers a retry.
broken = "no access";
page.refresh(ctx);
await settle();
assert.ok(html.includes("no access") && html.includes('data-act="reload"') && !html.includes('name="level-'));
broken = "";
page.click(ctx, {dataset: {act: "reload"}} as any);
await settle();
assert.ok(html.includes('name="level-') && !html.includes("no access"));

stored = {default: "notify", sessions: []};
page.refresh(ctx);
await settle();
assert.ok(html.includes("No sessions yet. A session appears here after its first alert, or after you set its level from chat."));

// The MCP server tab: chosen by radio, kept across polls, and shown even when sessions cannot be read.
assert.match(html, /name="sessions-tab" value="active" checked/);
page.change(ctx, {name: "sessions-tab", value: "mcp", dataset: {}, closest: () => null} as any, "change");
assert.match(html, /name="sessions-tab" value="mcp" checked/);
assert.ok(html.includes("<legend>Sessions view</legend>"));
assert.equal(html.match(/name="sessions-tab"[^>]*><svg /g)!.length, 2); // each tab has its icon; tsc checks the keys
for (const text of ["<h2>Tools</h2>", "<h2>Quiet levels</h2>", ">set_session_quiet<", ">notify<", ">notification_status<", "Sound and volume aren’t set from chat. Use the Sounds page.", "needs the default control directory", "only answers “requested”", "Agent Chime: this session is now Quiet.", ">--chat-quiet<"]) assert.ok(html.includes(text), text);
assert.ok(!html.includes("Gemini setup adds the server"));
for (const text of ["<h2>Connection</h2>", "Local stdio, started by the agent. No URL or port.", "Agent Chime doesn’t install it or detect it.", ">&lt;engine&gt; mcp-server --integration &lt;agent&gt;<", ">agent-chime<", ">agent-notifications<", ">agent-notify<", ">agent_notifications<"]) assert.ok(html.includes(text), text);
assert.ok(!/<(engine|agent|file|folder)>/.test(html) && !/https?:|localhost|127\.0\.0\.1/.test(html.replace(/<svg[^]*?<\/svg>/g, "")));
const agentRow = (agent: string) => html.match(new RegExp(`<dt>${agent}</dt><dd>([^]*?)</dd>`))![1];
for (const [agent, ...texts] of [
    ["Claude Code", ">.mcp.json<", ">portable-launch --locator &lt;file&gt;<", ">~/.claude.json<", ">mcpServers<"],
    ["Codex", ">.mcp.json<", ">portable-launch --data-root &lt;folder&gt; --locator &lt;file&gt;<", ">[mcp_servers.agent-chime]<", ">config.toml<"],
    ["Gemini CLI", ">settings.json<", ">mcpServers<", "running the command above", "only with <code translate=\"no\">--chat-quiet</code>"],
    ["Qoder", ">.mcp.json<", ">mcpServers<", ">agent-notifications-qoder<", "not on Windows", "only with <code translate=\"no\">--chat-quiet</code>"],
]) for (const text of texts) assert.ok(agentRow(agent).includes(text), `${agent}: ${text}`);
for (const agent of ["Pi", "OpenCode", "Cursor CLI"]) assert.ok(!/mcpServers|mcp_servers|mcp-server/.test(agentRow(agent)), agent);
assert.match(html, /<dt>OpenCode<\/dt><dd>Not this server:[^]*1\.18\.33 only[^]*asks you first\. An auto mode that answers prompts itself changes the level without you, and nothing says so\.<\/dd>/);
assert.ok(html.includes("<dt>Cursor CLI</dt><dd>No quieting from chat.</dd>"));
assert.ok(!/not yet (been )?(tried|run)/.test(html));
for (const [value, text] of [["sound_off", "notify alerts keep their sound"], ["mute_all", "not even permission requests"]]) assert.ok(html.includes(text), value);
for (const label of ["Notify", "Sound off", "Quiet", "Mute all"]) assert.match(html, new RegExp(`<dt>${label}</dt><dd>[A-Z]`));
assert.ok(!html.includes('data-act="default-level"') && !html.includes("No sessions yet"));
before = draws;
broken = "no access";
page.refresh(ctx);
await settle();
assert.equal(draws, before);
ctx.render();
assert.ok(html.includes("<h2>Tools</h2>") && !html.includes("no access"));
page.change(ctx, {name: "sessions-tab", value: "active", dataset: {}, closest: () => null} as any, "change");
assert.ok(html.includes("no access") && html.includes('name="sessions-tab" value="mcp"'));
