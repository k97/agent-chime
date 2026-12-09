// Run: node checks/setup.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
import assert from "node:assert/strict";
import {registerHooks} from "node:module";

// setup.ts runs here with a fake App: the generated bindings, the runtime and sounds.ts need the web view.
const data = (js: string) => ({url: `data:text/javascript,${encodeURIComponent(js)}`, shortCircuit: true});
registerHooks({
    resolve(specifier, context, next) {
        if (specifier.endsWith("/agent-notifications/desktop")) return data("export const App = globalThis.fakeApp;");
        if (specifier.endsWith("/engine/models")) return data(`export const State = {Ready: "ready", NoHelper: "no-helper", Original: "original", NotDownloaded: "not-downloaded", Absent: "absent"};
            export const ObserverState = {ObserverManaged: "managed"};`);
        if (specifier === "@wailsio/runtime") return data("export const Browser = {}, Clipboard = {};");
        if (specifier === "./sounds") return data(`export const box = html => html; export {esc} from "${new URL("../src/esc.ts", import.meta.url)}";`);
        if (specifier.endsWith(".png")) return data("export default '';");
        if (specifier === "./about") return data("export const repo = '', version = '9.9.9-check';");
        return next(specifier.startsWith(".") && !specifier.endsWith(".ts") ? `${specifier}.ts` : specifier, context);
    },
});
(globalThis as any).fakeApp = {Actions: async () => ({SetUp: "setup", Remove: false, Reason: "", Folder: "", Notice: "", Found: true, Other: false})};
const {render, click, change} = await import("../src/setup.ts");
const {icon} = await import("../src/icons.ts");

// Preferences shows the picker's Agents group first, then the engines; the old Codex-only row is gone.
let rendered = 0;
const store = new Map<string, string>();
const ctx: any = {installs: [{Agent: "claude", State: "absent"}, {Agent: "codex", State: "absent"}], observers: [], checking: false, path: "", render: () => rendered++, check() {},
    remember: (k: string, v?: string) => (v !== undefined && store.set(k, v), store.get(k) ?? null)};
const page = render(ctx as any);
assert.equal(page.match(/<h2>Agents<\/h2>/g)!.length, 1, "one Agents heading; the engine rows have none");
assert.ok(page.includes('aria-label="Agents"') && !page.includes("Engines</h2>"));
assert.ok(!page.includes("Codex hooks") && !page.includes('data-act="setup"'));
// The section bar opens on Agents: engine status and the picker, no System group.
assert.match(page, /<fieldset class="pills"><legend>Section<\/legend>/);
assert.match(page, /name="prefs-section" value="agents" checked>/);
assert.ok(page.includes('id="engine-banner" tabindex="-1"') && !page.includes("<h2>System</h2>"));
// Choosing General draws it, with the System group and no picker.
change(ctx as any, {name: "prefs-section", value: "general", dataset: {}} as any, "change");
assert.equal(rendered, 1, "a section switch draws again");
const general = render(ctx as any);
assert.match(general, /name="prefs-section" value="general" checked>/);
assert.ok(general.includes("<h2>System</h2>") && !general.includes('aria-label="Agents"') && !general.includes("engine-banner"));
// The settings file path is the row's subtitle now, not in the banner.
assert.match(render({...ctx, path: "/c/agent-notifications.json"} as any), /Settings file<\/span><span class="small subtle">[^<]*<br><span class="path" translate="no">\/c\/agent-notifications\.json<\/span><\/span>/);
// The settings file row sits under System and opens the file through the app, sending nothing.
assert.match(general, /Settings file<\/span><span class="small subtle">Templates, webhook headers, terminal and other settings without a control here\.<\/span>(?:(?!<\/div>).)*<button class="btn" data-act="file" >/s);
assert.ok(general.includes(`data-act="file" >${icon("square-top-down-linear")}Open</button>`), "the settings icon, not the plan icon");
assert.ok(!general.includes(icon("document-text-linear")));
let opened = 0;
(globalThis as any).fakeApp.OpenSettingsFile = async (...a: unknown[]) => { assert.deepEqual(a, []); opened++; };
click(ctx as any, {dataset: {act: "file"}} as any);
await new Promise(r => setTimeout(r));
assert.equal(opened, 1);
// Scan agents is off while the picker sets agents up: a reload mid-run would redraw the queued rows.
let release!: () => void;
const gate = new Promise<void>(r => { release = r; });
(globalThis as any).fakeApp.SetUp = async () => { await gate; return {Message: "", NextStep: "", Warnings: null}; };
const picker = await import("../src/picker.ts");
await picker.load(ctx as any);
assert.match(render(ctx as any), /data-act="check" >/);
// On Agents the picker's bar shows while Apply has something to do, below the Ollama note.
const section = (value: string) => change(ctx as any, {name: "prefs-section", value, dataset: {}} as any, "change");
const tick = (agent: string, checked: boolean) => change(ctx as any, {dataset: {act: "pk-tick", agent}, checked} as any, "change");
section("agents");
assert.ok(render(ctx as any).includes("Set up Codex, OpenCode, Gemini CLI, Antigravity, Claude Code"), "every agent found and not set up is pending");
for (const agent of ["codex", "opencode", "gemini", "antigravity", "claude"]) tick(agent, false);
assert.ok(!render(ctx as any).includes("pkbar"), "nothing ticked: no bar");
tick("codex", true);
const ticked = render(ctx as any);
assert.ok(/<p class="small subtle footnote">[\s\S]*<\/p><div class="pkbar">[\s\S]*Set up Codex[\s\S]*>Apply<\/button><\/span><\/div>$/.test(ticked), "the note above the bar, the bar last");
section("general");
click(ctx as any, {dataset: {act: "pk-set"}} as any);
assert.match(render(ctx as any), /data-act="check" disabled>/);
change(ctx as any, {name: "prefs-section", value: "help", dataset: {}} as any, "change");
assert.match(render(ctx as any), /value="general" checked>/, "a switch during a setup run is ignored");
release();
for (let i = 0; i < 5; i++) await new Promise(r => setTimeout(r));
assert.match(render(ctx as any), /data-act="check" >/);
// The button scans the agents; while it runs it says so.
assert.match(render(ctx as any), /data-act="check" >[^]*?Scan agents<\/button>/);
assert.match(render({...ctx, checking: true} as any), /data-act="check" disabled>[^]*?Scanning…<\/button>/);
// The engine banner closes until the next update, keeping its id and focus target; focus goes to the section bar.
section("agents");
assert.match(render(ctx as any), /<div class="banner warn" id="engine-banner" tabindex="-1"><strong class="status">[^]*?<\/strong><button class="iconbtn close" data-act="close-note" data-note="engine-banner-closed" aria-label="Close engine status" title="Close">/);
rendered = 0;
click(ctx as any, {dataset: {act: "close-note", note: "engine-banner-closed"}} as any);
assert.equal(store.get("engine-banner-closed"), "9.9.9-check", "closing stores the app version");
assert.equal(ctx.focus, 'input[name="prefs-section"]:checked');
assert.equal(rendered, 1);
assert.ok(!render(ctx as any).includes("engine-banner"), "closed");
ctx.installs = [{Agent: "claude", State: "ready"}, {Agent: "codex", State: "no-helper"}];
assert.ok(!render(ctx as any).includes("engine-banner"), "a different engine warning stays closed until the next update");
store.set("engine-banner-closed", "0.0.0-older");
assert.ok(render(ctx as any).includes("engine-banner"), "another version shows it again");
console.log("setup ok");
