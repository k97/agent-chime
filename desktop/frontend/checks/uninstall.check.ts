// Run: node checks/uninstall.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
import assert from "node:assert/strict";
import {registerHooks} from "node:module";

const data = (js: string) => ({url: `data:text/javascript,${encodeURIComponent(js)}`, shortCircuit: true});
registerHooks({
    resolve(specifier, context, next) {
        if (specifier.endsWith("/agent-notifications/desktop")) return data("export const App = globalThis.fakeApp;");
        if (specifier.endsWith("/engine/models")) return data(`export const State = {Ready: "ready", Absent: "absent"}; export const ObserverState = {ObserverManaged: "managed"};`);
        if (specifier === "@wailsio/runtime") return data("export const Browser = {}, Clipboard = {};");
        if (specifier === "./sounds") return data(`export const box = html => html; export {esc} from "${new URL("../src/esc.ts", import.meta.url)}";`);
        if (specifier.endsWith(".svg")) return data("export default '';");
        if (specifier === "./about") return data("export const repo = '', version = '';");
        return next(specifier.startsWith(".") && !specifier.endsWith(".ts") ? `${specifier}.ts` : specifier, context);
    },
});
let asked = 0;
(globalThis as any).fakeApp = {Actions: async () => ({SetUp: "setup", Remove: false, Reason: "", Folder: "", Notice: "", Found: true, Other: false}),
    Uninstall: async () => { asked++; }};
const {render, click, change} = await import("../src/setup.ts");

const ctx = {installs: [], observers: [], checking: false, path: "", canUninstall: true, render() {}, check() {}, remember: () => null};
change(ctx as any, {name: "prefs-section", value: "general", dataset: {}} as any, "change"); // Uninstall is under General
// Offered where the app has the uninstaller; none where it does not (Windows, a dev build).
assert.match(render(ctx as any), /<h2 class="danger">Danger zone<\/h2>\s*<div class="group danger">(?:(?!<\/div>).)*<button class="btn" data-act="uninstall" >Uninstall Agent Chime…<\/button>/s);
assert.ok(!render({...ctx, canUninstall: false} as any).includes('data-act="uninstall"'));
click(ctx as any, {dataset: {act: "uninstall"}} as any);
assert.equal(asked, 1);
// A refusal shows in the page.
(globalThis as any).fakeApp.Uninstall = async () => { throw new Error("This build has no uninstaller."); };
let redraws = 0;
click({...ctx, render: () => redraws++} as any, {dataset: {act: "uninstall"}} as any);
await new Promise(r => setTimeout(r));
assert.equal(redraws, 1);
