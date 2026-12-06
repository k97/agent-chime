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
        if (specifier === "./about") return data("export const repo = '', version = '';");
        return next(specifier.startsWith(".") && !specifier.endsWith(".ts") ? `${specifier}.ts` : specifier, context);
    },
});
const folder = "/Users/me/.codex";
const plugin = "A Codex plugin named claude-notifications-go is enabled. Disable it in Codex first, or you may get every notification twice.";
const noBundle = "This copy of Agent Chime has no engine inside. Download it again.";
const registered ="Set up. Codex runs these hooks only after you trust them in /hooks.";
const notice = "Another notification helper is active on this Mac. Set up replaces it with Agent Chime's for every agent set up there.";
(globalThis as any).fakeApp = {Actions: async (agent: string) => (assert.equal(agent, "codex"), {SetUp: "setup", Remove: false, Reason: "", Folder: folder, Notice: notice})};
const {setupRow, refresh, render, click} = await import("../src/setup.ts");
const {icon} = await import("../src/icons.ts");
const buttons = (html: string) => [...html.matchAll(/data-act="(\w+)"[^>]*>([^<]*)</g)].map(m => `${m[1]}:${m[2]}`);

// One case per row of the Actions table, as Go returns it.
for (const [name, a, want, texts] of [
    ["no hooks, plugin off", {SetUp: "setup", Remove: false, Reason: ""}, ["setup:Set up"], []],
    ["hooks, same version", {SetUp: "repair", Remove: true, Reason: ""}, ["setup:Repair", "remove:Remove"], [registered]],
    ["hooks, installed older", {SetUp: "update", Remove: true, Reason: ""}, ["setup:Update", "remove:Remove"], [registered]],
    ["hooks, installed newer", {SetUp: "", Remove: true, Reason: "A newer engine is installed."}, ["remove:Remove"], [registered, "A newer engine is installed."]],
    ["hooks, engine or helper missing", {SetUp: "repair", Remove: true, Reason: ""}, ["setup:Repair", "remove:Remove"], [registered]],
    ["no hooks, installed newer", {SetUp: "", Remove: false, Reason: "A newer engine is installed."}, [], ["A newer engine is installed."]],
    ["no hooks, bundle unreadable", {SetUp: "", Remove: false, Reason: noBundle}, [], [noBundle]],
    ["hooks, bundle unreadable", {SetUp: "", Remove: true, Reason: noBundle}, ["remove:Remove"], [registered, noBundle]],
    ["plugin enabled, no hooks",{SetUp: "", Remove: false, Reason: plugin}, [], [plugin]],
    ["plugin enabled and our hooks", {SetUp: "", Remove: true, Reason: plugin}, ["remove:Remove"], [registered, plugin]],
] as const) {
    const html = setupRow({...a, Folder: folder, Notice: ""}, "");
    assert.deepEqual(buttons(html), want, name);
    for (const text of texts) assert.ok(html.includes(text), `${name}: ${text}`);
    if (!a.Remove) assert.ok(!html.includes(registered), name);
    assert.ok(html.includes(`Folder: <span translate="no">${folder}</span>`), name);
}

// The helper notice shows beside the button, before Set up runs; without a button it says nothing.
assert.ok(setupRow({SetUp: "setup", Remove: false, Reason: "", Folder: folder, Notice: notice}, "").includes(notice));
assert.ok(!setupRow({SetUp: "", Remove: false, Reason: plugin, Folder: folder, Notice: notice}, "").includes(notice));
// While it works, both buttons stay focusable but off.
assert.equal(setupRow({SetUp: "update", Remove: true, Reason: "", Folder: folder, Notice: ""}, "setup").match(/aria-disabled="true"/g)!.length, 2);
assert.ok(!setupRow({SetUp: "", Remove: false, Reason: "<b>", Folder: "<i>", Notice: ""}, "").match(/<[bi]>/));

// Preferences reads the actions with every check and shows them under the Codex engine row only.
let rendered = 0;
const ctx = {installs: [{Agent: "claude", State: "absent"}, {Agent: "codex", State: "absent"}], observers: [], observersError: "", checking: false, path: "", render: () => rendered++, check() {}, remember: () => null};
refresh(ctx as any);
await new Promise(r => setTimeout(r));
assert.equal(rendered, 1);
const page = render(ctx as any);
assert.equal(buttons(page).filter(b => b.startsWith("setup:")).length, 1);
assert.ok(page.indexOf("Codex</strong>") < page.indexOf('data-act="setup"') && page.includes(notice));
// The settings file row sits under System and opens the file through the app, sending nothing.
assert.match(page, /Settings file<\/span><span class="small subtle">Templates, webhook headers, terminal and other settings without a control here\.<\/span>(?:(?!<\/div>).)*<button class="btn" data-act="file" >/s);
assert.ok(page.includes(`data-act="file" >${icon("square-top-down-linear")}Open</button>`), "the settings icon, not the plan icon");
assert.ok(!page.includes(icon("document-text-linear")));
let opened = 0;
(globalThis as any).fakeApp.OpenSettingsFile = async (...a: unknown[]) => { assert.deepEqual(a, []); opened++; };
click(ctx as any, {dataset: {act: "file"}} as any);
await new Promise(r => setTimeout(r));
assert.equal(opened, 1);
console.log("setup ok");
