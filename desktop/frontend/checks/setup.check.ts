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
        if (specifier.endsWith(".svg")) return data("export default '';");
        if (specifier === "./about") return data("export const repo = '', version = '';");
        return next(specifier.startsWith(".") && !specifier.endsWith(".ts") ? `${specifier}.ts` : specifier, context);
    },
});
(globalThis as any).fakeApp = {Actions: async () => ({SetUp: "setup", Remove: false, Reason: "", Folder: "", Notice: "", Found: true, Other: false})};
const {render, click} = await import("../src/setup.ts");
const {icon} = await import("../src/icons.ts");

// Preferences shows the picker's Agents group first, then the engines; the old Codex-only row is gone.
let rendered = 0;
const ctx = {installs: [{Agent: "claude", State: "absent"}, {Agent: "codex", State: "absent"}], observers: [], observersError: "", checking: false, path: "", render: () => rendered++, check() {}, remember: () => null};
const page = render(ctx as any);
assert.equal(page.match(/<h2>Agents<\/h2>/g)!.length, 1, "one Agents heading; the engine rows have none");
assert.ok(page.includes('aria-label="Agents"') && !page.includes("Engines</h2>"));
assert.ok(!page.includes("Codex hooks") && !page.includes('data-act="setup"'));
// The settings file row sits under System and opens the file through the app, sending nothing.
assert.match(page, /Settings file<\/span><span class="small subtle">Templates, webhook headers, terminal and other settings without a control here\.<\/span>(?:(?!<\/div>).)*<button class="btn" data-act="file" >/s);
assert.ok(page.includes(`data-act="file" >${icon("square-top-down-linear")}Open</button>`), "the settings icon, not the plan icon");
assert.ok(!page.includes(icon("document-text-linear")));
let opened = 0;
(globalThis as any).fakeApp.OpenSettingsFile = async (...a: unknown[]) => { assert.deepEqual(a, []); opened++; };
click(ctx as any, {dataset: {act: "file"}} as any);
await new Promise(r => setTimeout(r));
assert.equal(opened, 1);
// Check again is off while the picker sets agents up: a reload mid-run would redraw the queued rows.
let release!: () => void;
const gate = new Promise<void>(r => { release = r; });
(globalThis as any).fakeApp.SetUp = async () => { await gate; return {Message: "", NextStep: "", Warnings: null}; };
const picker = await import("../src/picker.ts");
await picker.load(ctx as any);
assert.match(render(ctx as any), /data-act="check" >/);
click(ctx as any, {dataset: {act: "pk-set"}} as any);
assert.match(render(ctx as any), /data-act="check" disabled>/);
release();
for (let i = 0; i < 5; i++) await new Promise(r => setTimeout(r));
assert.match(render(ctx as any), /data-act="check" >/);
console.log("setup ok");
