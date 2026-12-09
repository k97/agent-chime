// Run: node checks/launch.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
// The launch screen is plain HTML in index.html. This runs src/main.ts against a fake page and a fake App
// to see when main.ts takes the screen away: after the first load, whichever way it ends, and no sooner or later.
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {registerHooks} from "node:module";

const frontend = new URL("../", import.meta.url);
const html = readFileSync(new URL("index.html", frontend), "utf8");
const css = readFileSync(new URL("src/style.css", frontend), "utf8");

// 1. The page's first HTML: the screen is in the body before the script, with the copy from the brief.
const body = html.slice(html.indexOf("<body"), html.indexOf("<script", html.indexOf("<body")));
const launch = body.match(/<[^>]+id="launch"[^>]*>[\s\S]*<\/(div|section)>/)?.[0] ?? "";
assert.ok(launch, "index.html has no #launch element before the script");
assert.match(launch, /<h1>Agent Chime<\/h1>/);
assert.match(launch, /<p class="subtle">Starting…<\/p>/);
assert.match(launch, /<progress aria-label="Starting Agent Chime"><\/progress>/); // no value: indeterminate
assert.match(launch, /width="128" height="128"/);
assert.match(launch, /<source media="\(prefers-color-scheme: dark\)" srcset="[^"]*icon-dark\.png">/);
assert.match(launch, /<img src="[^"]*icon-light\.png" alt=""/);
assert.ok(body.indexOf('id="launch"') < body.indexOf("<main"), "the screen must come first");
assert.ok(!/<progress[^>]*\svalue=/.test(launch), "the progress bar must be indeterminate");
// The window stays draggable and the sidebar stays out of sight while the screen shows.
assert.match(css, /#launch\s*\{[^}]*--wails-draggable:\s*drag/);
assert.match(css, /body:has\(#launch\)\s*>\s*:is\(nav, main\)\s*\{[^}]*visibility:\s*hidden/);

// 2. main.ts against a fake page.
const data = (js: string) => ({url: `data:text/javascript,${encodeURIComponent(js)}`, shortCircuit: true});
registerHooks({
    resolve(specifier, context, next) {
        if (specifier.endsWith("/agent-notifications/desktop")) return data("export const App = new Proxy({}, {get: (_, name) => globalThis.fakeApp[name]});") // read per call: the second run swaps it;
        if (specifier.endsWith("/engine/models")) return data(`export const State = {Ready: "ready", NoHelper: "no-helper", Original: "original", NotDownloaded: "not-downloaded", Absent: "absent"};
            export const ObserverState = {ObserverManaged: "managed"};`);
        if (specifier === "@wailsio/runtime") return data("export const Window = {}, Browser = {}, Clipboard = {};");
        if (specifier === "./style.css") return data("");
        if (specifier.endsWith(".png")) return data("export default '';");
        if (specifier === "./about") return data("export const repo = '', version = '', render = () => '', click = () => {}, change = () => {};");
        // The other views are not under test; setup is real, because its Agents banner is where a failed engine check shows.
        if (/^\.\/(sounds|sessions|delivery)$/.test(specifier)) return data(`export {esc} from "${new URL("src/esc.ts", frontend)}";
            export const box = h => h, render = () => { if (globalThis.drawThrows) throw new Error("draw failed"); return ""; }, click = () => {}, change = () => {}, refresh = () => {}, flush = () => {}, open = () => {}, rendered = () => {}, recheck = () => globalThis.rechecks.push("sounds");`);
        return next(specifier.startsWith(".") && !/\.ts(\?|$)/.test(specifier) ? `${specifier}.ts` : specifier, context);
    },
    load(url, context, next) { // Vite fills import.meta.env; Node does not
        const loaded = next(url, context);
        return url.includes("/src/main.ts") ? {...loaded, source: String(loaded.source).replace("import.meta.env.VITE_AGENTATION", "undefined")} : loaded;
    },
});

class Fake {
    innerHTML = ""; dataset: Record<string, string> = {}; removed = false;
    classes = new Set<string>(); found = new Map<string, Fake>();
    scrollTop = 0; clientTop = 0; style: Record<string, string> = {}; rect = {top: 0, bottom: 0};
    on: Record<string, {fn: (e?: unknown) => void, opts?: {passive?: boolean}}[]> = {};
    classList = {toggle: (c: string, on?: boolean) => (on ?? !this.classes.has(c)) ? this.classes.add(c) : this.classes.delete(c), contains: (c: string) => this.classes.has(c)};
    querySelector(sel: string) {
        if (sel.includes(":active")) return (globalThis as any).dragging ? new Fake() : null; // a slider held down
        return this.found.get(sel) ?? this.found.set(sel, new Fake()).get(sel)!;
    }
    querySelectorAll() { return []; }
    getBoundingClientRect() { return this.rect; }
    remove() { this.removed = true; }
    addEventListener(type: string, fn: (e?: unknown) => void, opts?: {passive?: boolean}) { (this.on[type] ??= []).push({fn, opts}); }
    setAttribute() {}
    removeAttribute() {}
}
const nav = new Fake(), main = new Fake(), screen = new Fake();
const timers: unknown[][] = [], listeners: Record<string, (() => void)[]> = {};
Object.assign(globalThis, {
    HTMLInputElement: class {},
    addEventListener: (type: string, fn: () => void, opts?: {once?: boolean}) => (listeners[type] ??= []).push(opts?.once ? function once() { listeners[type] = listeners[type].filter(f => f !== once); fn(); } : fn),
    localStorage: {getItem: (k: string) => k === "view" ? "setup" : null, setItem() {}}, // opens on Preferences, where the engine banner is
    setInterval: (...a: unknown[]) => timers.push(["interval", ...a]),
    setTimeout: (...a: unknown[]) => timers.push(["timeout", ...a]),
    document: Object.assign(new Fake(), {
        documentElement: new Fake(), body: Object.assign(new Fake(), {insertAdjacentHTML() {}}), hidden: false,
        querySelector: (sel: string) => sel === "nav" ? nav : sel === "main" ? main : null,
        getElementById: (id: string) => id === "launch" ? screen : null,
    }),
});
Object.defineProperty(globalThis, "navigator", {value: {userAgent: "Linux"}, configurable: true});

const noUsage = {Available: false, On: false}; // a development build
const set = {SetUp: "repair", Remove: true, Reason: "", Folder: "", Notice: "", Found: true, Other: false}; // already set up: no first-launch screen
// Each load answers when the check says so.
const later = <T>() => { let ok!: (v: T) => void, no!: (e: Error) => void; const p = new Promise<T>((a, b) => { ok = a; no = b; }); return {p, ok, no}; };
const installs = later<unknown[]>(), observers = later<unknown[]>();
let asked = 0;
(globalThis as any).fakeApp = {Installs: () => installs.p, Observers: () => observers.p, Actions: () => { asked++; return new Promise(() => {}); }, CanUninstall: async () => false, Usage: async () => noUsage}; // never answers
const settle = () => new Promise(done => setImmediate(done)); // real timers: the fake setTimeout above never fires

await import("../src/main.ts");
await settle();
assert.equal(screen.removed, false, "the screen shows while the first load runs");
assert.equal(asked, 5, "the agents are read at once, not after the engine probe");
assert.match(nav.innerHTML, /data-view="delivery"[^>]*aria-label="Routing"/, "the Delivery screen is the Routing item");
assert.doesNotMatch(nav.innerHTML, /aria-label="Delivery"/);
installs.no(new Error("the engine probe failed"));
await settle();
assert.equal(screen.removed, false, "one load of two is not the end");
observers.no(new Error("the observer list failed"));
await settle();
assert.equal(screen.removed, false, "the agents are still being read");
const cap = timers.filter(t => t[0] === "timeout");
assert.deepEqual(cap.map(t => t[2]), [3000], "3 s after the first load ends, and no more");
(cap[0][1] as () => void)();
await settle();
assert.equal(screen.removed, true, "a failed first load takes the screen away, or the app is stuck on it");
assert.equal((globalThis as any).document.body.classes.has("first"), false, "no picker this run");
assert.doesNotMatch(nav.innerHTML, /class="foot|engine-line|data-act="engine"/, "no engine line in the sidebar: each screen says it in place");
assert.match(main.innerHTML, /<div class="banner warn" id="engine-banner"[^>]*><strong class="status">(?:(?!<\/strong>).)*No engine found<\/strong>/s,
    "a failed engine check still shows: Preferences > Agents says No engine found");
(globalThis as any).localStorage = {getItem: () => null, setItem() {}}; // the runs below open on Sounds

// 3. The page sets no timer of its own but the 5 s sessions poll and the 3 s cap on reading the agents (a maximum, no minimum).
assert.deepEqual(timers.map(t => [t[0], t[2]]), [["interval", 5000], ["timeout", 3000]]);

// 4. A first load that works takes it away too: run main.ts again from a clean module cache.
const ok = later<unknown[]>(), obs = later<unknown[]>(), screen2 = new Fake();
(globalThis as any).fakeApp = {Installs: () => ok.p, Observers: () => obs.p, Actions: async () => set, CanUninstall: async () => false, Usage: async () => noUsage};
(globalThis as any).document.getElementById = () => screen2;
await import("../src/main.ts?again");
await settle();
assert.equal(screen2.removed, false);
ok.ok([]);
obs.ok([]);
await settle();
assert.equal(screen2.removed, true, "a successful first load takes the screen away");

// 5. An error the app does not catch must not leave the screen up either. A throw while a view is imported
// happens before main.ts runs, so index.html carries a tiny script ahead of the module that listens for it.
const bodyAt = html.indexOf("<body"); // the head script sets html.glass
const inline = html.slice(bodyAt).match(/<script>([\s\S]*?)<\/script>/)?.[1] ?? "";
assert.ok(inline, "index.html has no inline script before the module");
assert.ok(html.indexOf("<script>", bodyAt) < html.indexOf('<script type="module"'), "it must run before the module");
const fire = (type: string) => [...(listeners[type] ?? [])].forEach(f => f());
const pending = () => ({Installs: () => new Promise(() => {}), Observers: () => new Promise(() => {}), Actions: async () => set, CanUninstall: async () => false, Usage: async () => noUsage});
(globalThis as any).fakeApp = pending();
for (const type of ["error", "unhandledrejection"]) {
    const s = new Fake();
    (globalThis as any).document.getElementById = (id: string) => id === "launch" ? s : null;
    for (const k in listeners) listeners[k] = [];
    new Function(inline)();
    assert.equal(s.removed, false, "the listener alone does not remove it");
    fire(type);
    assert.equal(s.removed, true, `an uncaught ${type} takes the screen away`);
}
// render() throwing as main.ts starts: the browser reports the throw as an error event.
const stuck = new Fake();
(globalThis as any).document.getElementById = () => stuck;
for (const k in listeners) listeners[k] = [];
new Function(inline)();
(globalThis as any).drawThrows = true;
await assert.rejects(import("../src/main.ts?throws"), /draw failed/);
(globalThis as any).drawThrows = false;
assert.equal(stuck.removed, false, "main.ts never reached its own removal");
fire("error");
assert.equal(stuck.removed, true, "a throw at start takes the screen away");

// 6. First launch: nothing set up and not answered before. The picker is decided before the launch screen goes.
for (const [name, stored, remove, first] of [["fresh", null, false, true], ["answered", "1", false, false], ["set up already", null, true, false]] as const) {
    const answer = later<unknown>(), s = new Fake();
    (globalThis as any).fakeApp = {Installs: async () => [], Observers: async () => [], Actions: () => answer.p, CanUninstall: async () => false, Usage: async () => ({Available: true, On: true})};
    (globalThis as any).document.getElementById = () => s;
    (globalThis as any).localStorage = {getItem: (k: string) => k === "picker-done" ? stored : null, setItem() {}};
    main.innerHTML = "";
    (globalThis as any).document.body.classes.clear();
    await import(`../src/main.ts?first-${name}`);
    await settle();
    assert.equal(s.removed, false, `${name}: the screen waits for the agents`);
    answer.ok({SetUp: "setup", Remove: remove, Reason: "", Folder: "", Notice: "", Found: true, Other: false});
    await settle();
    assert.equal(s.removed, true, name);
    assert.equal(main.innerHTML.includes("Choose your agents"), first, name);
    assert.equal((globalThis as any).document.body.classList.contains("first"), first, name);
    assert.ok(!main.innerHTML.includes("usage-notice"), `${name}: usage is on by default, with no notice to answer`);
}
// 7. Window focus: Sounds reads the alert volume again; other screens do not (the picker reads only while its result shows).
const rechecks: string[] = (globalThis as any).rechecks = [];
for (const [view, want] of [["sounds", ["sounds"]], ["delivery", []], ["setup", []]] as const) {
    (globalThis as any).fakeApp = {Installs: async () => [], Observers: async () => [], Actions: async () => set, CanUninstall: async () => false, Usage: async () => noUsage, Sessions: async () => []};
    (globalThis as any).localStorage = {getItem: (k: string) => k === "view" ? view : k === "picker-done" ? "1" : null, setItem() {}};
    for (const k in listeners) listeners[k] = [];
    await import(`../src/main.ts?focus-${view}`);
    await settle();
    rechecks.length = 0;
    fire("focus");
    assert.deepEqual(rechecks, want, view);
}
// 8. The screen header pins and shrinks: main.scrolled follows main's scrollTop with two thresholds, a render keeps the
// class (it is on main, whose children a render replaces) and reads scrollTop again, and focus stops clear of the header.
const scrolls = main.on.scroll ?? [];
assert.ok(scrolls.length && scrolls.every(l => l.opts?.passive), "one passive scroll listener on main per run");
const scroll = (y: number) => { main.scrollTop = y; scrolls.forEach(l => l.fn()); };
const pinned = () => main.classes.has("scrolled");
const show = (view: string) => nav.on.click.at(-1)!.fn({target: {closest: (s: string) => s === "[data-view]" ? {dataset: {view}} : null}});
scroll(0);
assert.equal(pinned(), false);
scroll(16);
assert.equal(pinned(), false, "not before the header is pinned (16px of its padding scroll away first)");
scroll(17);
assert.equal(pinned(), true);
scroll(8);
assert.equal(pinned(), true, "inside the band it stays shrunk");
scroll(7);
assert.equal(pinned(), false);
scroll(12);
assert.equal(pinned(), false, "inside the band it stays large");
scroll(40);
main.innerHTML = "stale";
show("about");
assert.notEqual(main.innerHTML, "stale", "the view was drawn again");
assert.equal(pinned(), true, "a render keeps the class");
main.scrollTop = 0; // a shorter view clamps scrollTop, and no scroll event says so
show("about");
assert.equal(pinned(), false, "a render reads scrollTop again");
// A render while a slider is dragged waits for the release, then draws once.
(globalThis as any).dragging = true;
main.innerHTML = "held";
show("about"); show("about");
assert.equal(main.innerHTML, "held", "no draw under the pointer: it would replace the slider and end the drag");
assert.ok(listeners.pointerup?.length === 1 && listeners.pointercancel?.length === 1, "one wait, however many renders asked");
(globalThis as any).dragging = false;
fire("pointerup");
assert.equal(main.innerHTML, "held", "not inside the event: :active may still match");
(timers.at(-1)![1] as () => void)();
assert.notEqual(main.innerHTML, "held", "drawn once the slider is let go");
const queued = timers.length;
fire("pointercancel");
assert.equal(timers.length, queued, "the other listener draws nothing more");
// Focus: 10px clear of the header's visible part, whatever its height (one row, or wrapped to two).
Object.assign(main, {rect: {top: 0, bottom: 680}, clientTop: 28});
main.querySelector(":scope > .head").rect = {top: 12, bottom: 130};
scroll(200);
assert.equal(main.style.scrollPaddingTop, "112px");
// The CSS: pinned to the top, in the flow at the same height in both states, and no animation under Reduce motion.
assert.match(css, /^\.head \{[^}]*position: sticky; top: -16px;[^}]*margin: 0 -28px 12px; padding: 24px 28px 8px;/m);
assert.match(css, /^main:has\(> \.head\) \{ padding-top: 0; \}/m, "the head takes main's top padding: nothing shows above it");
assert.match(css, /^main\.scrolled \.head > :is\(h1, \.lbl\) \{ scale: \.773; \}/m);
assert.doesNotMatch(css, /main\.scrolled[^{]*\{[^}]*font-size/, "a narrower title can unwrap the head, dropping it a row in the flow");
assert.doesNotMatch(css, /main\.scrolled \.head \{[^}]*(padding|margin|height)/, "a header that shrinks in the flow clamps the scroll and loops");
assert.match(css, /@media \(prefers-reduced-motion: reduce\) \{ \* \{ transition: none !important; \}/);
assert.match(css, /@media \(prefers-reduced-transparency: reduce\), \(prefers-contrast: more\) \{ \.pkbar, \.head \{ background: var\(--bg\); -webkit-backdrop-filter: none; backdrop-filter: none; \} \}/);
console.log("launch: ok");
process.exit(0); // the page's own 5 s poll would keep Node alive if it were real
