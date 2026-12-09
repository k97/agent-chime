import "./style.css";
import {Window} from "@wailsio/runtime";
import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import {type Install, type Observer} from "../bindings/github.com/777genius/agent-notifications/desktop/engine/models";
import {icon, type IconName} from "./icons";
import * as sounds from "./sounds";
import * as sessions from "./sessions";
import * as delivery from "./delivery";
import * as setup from "./setup";
import * as picker from "./picker";
import * as about from "./about";
import type {UsageState} from "./usagerows";

// Shared with the views, which never import this module (only its type).
export interface Ctx {
    installs: Install[] | null; // null until the first check returns
    checking: boolean;
    usage: UsageState | null; // null until read
    observers: Observer[] | null; // agents that only report events; null like installs
    observersError: string;
    path: string;
    render(): void;
    check(): void;
    remember(key: string, value?: string): string | null;
    canUninstall: boolean; // this build has the uninstaller (macOS app)
    first: boolean; // the first-launch picker shows in place of the app
    focus?: string; // a selector the next render focuses, for a control the user acted on that goes away
}

// WebView2 has no native switch; size its checkboxes instead.
document.documentElement.classList.toggle("no-switch", !("switch" in HTMLInputElement.prototype));

const views = {sounds, sessions, delivery, setup, about};
type ViewName = keyof typeof views;
const nav = document.querySelector("nav")!, main = document.querySelector("main")!;

const ctx: Ctx = {
    installs: null,
    checking: false,
    usage: null,
    observers: null,
    observersError: "",
    path: "",
    canUninstall: false,
    first: false,
    render,
    check,
    remember(key, value) { // remembered between runs; storage can be unavailable
        try {
            if (value !== undefined) localStorage.setItem(key, value);
            return localStorage.getItem(key);
        } catch {
            return null;
        }
    },
};
let replacing = false;
const last = ctx.remember("view") ?? "";
let current: ViewName = Object.hasOwn(views, last) ? last as ViewName : "sounds";

// macOS draws the traffic lights over the page (transparent title bar); the strip drags the window.
const mac = navigator.userAgent.includes("Mac");
document.documentElement.classList.toggle("mac", mac);
if (mac) {
    document.body.insertAdjacentHTML("afterbegin", `<div class="titlebar" aria-hidden="true"></div>`);
    rescueDrag(document.querySelector(".titlebar")!);
}

// macOS 27 sometimes refuses the native drag Wails asks for ("Window move completed without
// beginning"). If the pointer has moved and the window has not, move the window from here.
// shortcut: a rescued drag gets no tiling or Spaces drag; remove once macOS stops refusing.
function rescueDrag(bar: Element) {
    type Press = {x: number; y: number; dx: number; dy: number; at: number; from: ReturnType<typeof Window.Position>; refused?: Promise<boolean>; busy?: boolean};
    let press: Press | null = null;

    async function follow(p: Press) {
        p.busy = true;
        p.refused ??= (async () => {
            await new Promise(done => setTimeout(done, p.at + 80 - performance.now())); // time for a native drag to show
            const [from, now, full] = await Promise.all([p.from, Window.Position(), Window.IsFullscreen()]);
            return !full && now.x === from.x && now.y === from.y;
        })();
        if (!await p.refused) return; // macOS has this drag; busy stays set, so the press is done
        const from = await p.from;
        const top = (screen as Screen & {availTop?: number}).availTop ?? 0; // never under the menu bar
        let dx: number, dy: number;
        do { // one move in flight; then catch up with the pointer
            ({dx, dy} = p);
            await Window.SetPosition(Math.round(from.x + dx), Math.round(Math.max(from.y + dy, top)));
        } while (dx !== p.dx || dy !== p.dy);
        p.busy = false;
    }

    addEventListener("mousedown", e => {
        press = e.target === bar && e.button === 0 && e.detail === 1 // a second click is the zoom
            ? {x: e.screenX, y: e.screenY, dx: 0, dy: 0, at: performance.now(), from: Window.Position()} : null;
    }, true);
    function track(e: MouseEvent) {
        const p = press, held = (e.buttons & 1) !== 0;
        if (e.type === "mouseup" || !held) press = null;
        if (!p || e.type === "mousemove" && !held) return; // released unseen: the pointer is only hovering
        p.dx = e.screenX - p.x;
        p.dy = e.screenY - p.y;
        if (!p.busy && (p.refused || Math.hypot(p.dx, p.dy) >= 16)) void follow(p);
    }
    addEventListener("mousemove", track, true);
    addEventListener("mouseup", track, true);
}

nav.id = "nav";
nav.innerHTML = `<button class="side" data-act="sidebar" aria-label="Sidebar" aria-controls="nav">${icon("panel-left-linear")}</button>
    ${navItem("sounds", "Sounds", "bell-linear", "bell-bold")}${navItem("sessions", "Sessions", "session-prompt")}${navItem("delivery", "Routing", "tuning-2-linear", "tuning-2-bold")}${navItem("setup", "Preferences", "settings-linear", "settings-bold")}${navItem("about", "About", "info-circle-linear", "info-circle-bold")}`;

// An icon with no bold form is the same selected or not.
function navItem(view: ViewName, label: string, off: IconName, on = off) {
    return `<button data-view="${view}" aria-label="${label}">${icon(off, "i off")}${icon(on, "i on")}<span class="label">${label}</span></button>`;
}

// The sidebar is full (icons and labels) or an icon rail; below 720 px CSS forces the rail.
function sidebar(rail: boolean) {
    document.body.classList.toggle("rail", rail);
    const toggle = nav.querySelector<HTMLElement>("[data-act=sidebar]")!;
    toggle.setAttribute("aria-expanded", String(!rail));
    toggle.title = rail ? "Show sidebar" : "Hide sidebar";
    nav.querySelectorAll<HTMLElement>("[data-view]").forEach(b => b.title = rail ? b.ariaLabel! : ""); // icons alone need a tooltip
}
sidebar(ctx.remember("sidebar") === "rail");

let waiting = false; // a render is waiting for a slider to be let go
function release() {
    if (!waiting) return; // the other of the two listeners: already drawn
    waiting = false;
    setTimeout(render); // after the event, so :active no longer matches
}
function render() {
    // A render replaces the slider under the pointer and ends the drag, so it waits for the release.
    if (main.querySelector("input[type=range]:active")) {
        if (!waiting) for (const type of ["pointerup", "pointercancel"]) addEventListener(type, release, {once: true});
        waiting = true;
        return;
    }
    // Re-rendering replaces the controls; put focus back on the same one.
    const f = document.activeElement as HTMLInputElement | null;
    const inMain = !!f && main.contains(f) && f !== main;
    const key = f?.closest<HTMLElement>("[data-key]")?.dataset.key, act = f?.dataset.act, name = f?.name, value = f?.value;
    const caret = f?.type === "text" || f?.type === "password" ? [f.selectionStart, f.selectionEnd] : null;
    const hint = ctx.focus; // used by this render only, so it never fires on a later one
    ctx.focus = undefined;
    replacing = true; // Chromium fires focusout on the removed field; that is not the user leaving it
    try {
        main.innerHTML = ctx.first ? picker.render(ctx, {first: true}) : views[current].render(ctx);
    } finally {
        replacing = false;
    }
    collapse(); // a shorter view can clamp scrollTop without a scroll event
    document.body.classList.toggle("first", ctx.first);
    if (current === "delivery" && !ctx.first) delivery.rendered(main, ctx); // before focus returns, so the caret lands in the text put back
    nav.querySelectorAll<HTMLElement>("[data-view]").forEach(b => b.dataset.view === current ? b.setAttribute("aria-current", "page") : b.removeAttribute("aria-current"));
    if (!inMain) return;
    const selector = act ? (key ? `[data-key="${key}"] [data-act="${act}"]` : `[data-act="${act}"]`) : name ? `input[name="${name}"][value="${CSS.escape(value ?? "")}"]` : "";
    const next = hint && main.querySelector<HTMLInputElement>(hint) || selector && main.querySelector<HTMLInputElement>(selector) || main;
    next.focus();
    if (caret && next instanceof HTMLInputElement) next.setSelectionRange(caret[0], caret[1]); // keep typing where it was
}

// The screen header shrinks once content scrolls under it (.head in style.css). Two thresholds, so a scroll resting near
// one does not flip it back and forth. The class is on main, which a render keeps: only main's children are replaced.
function collapse() {
    const y = main.scrollTop, head = main.querySelector(":scope > .head");
    if (y > 16 || y < 8) main.classList.toggle("scrolled", y > 16);
    // A control brought into view stops 10px clear of the header's visible part, which grows when it wraps to two rows.
    main.style.scrollPaddingTop = head ? `${head.getBoundingClientRect().bottom - main.getBoundingClientRect().top - main.clientTop + 10}px` : "";
}
main.addEventListener("scroll", collapse, {passive: true});

let decided = false;
async function check() {
    ctx.checking = true;
    render();
    const agents = picker.load(ctx); // with the engine probe, not after it: the wait is the longer, not the sum
    const [installs, observers] = await Promise.allSettled([App.Installs(), App.Observers()]);
    ctx.installs = installs.status === "fulfilled" ? installs.value ?? [] : ctx.installs ?? [];
    ctx.observers = observers.status === "fulfilled" ? observers.value ?? [] : []; // never stale: it could not be verified
    ctx.observersError = observers.status === "fulfilled" ? "" : String(observers.reason?.message ?? observers.reason);
    ctx.checking = false;
    sounds.refresh(ctx);
    if (!decided) {
        decided = true;
        // The agents decide the first-launch screen. Not known 3 s after the first load: draw the app, ask next launch.
        const known = await Promise.race([agents.then(() => true), new Promise<boolean>(done => setTimeout(() => done(false), 3000))]);
        ctx.first = known && picker.needsFirst(ctx);
    }
    if (current === "delivery") delivery.open(ctx);
    render();
}

nav.addEventListener("click", e => {
    if ((e.target as Element).closest("[data-act=sidebar]")) {
        const rail = !document.body.classList.contains("rail");
        ctx.remember("sidebar", rail ? "rail" : "full");
        return sidebar(rail);
    }
    const b = (e.target as Element).closest<HTMLElement>("[data-view]");
    if (!b) return;
    if (current === "sounds") sounds.flush(); // a volume burst is saved before another view reads the file
    current = b.dataset.view as ViewName;
    ctx.remember("view", current);
    // Each reads its settings again: the other may have saved since.
    if (current === "sounds" && ctx.installs) sounds.refresh(ctx);
    if (current === "delivery") delivery.open(ctx);
    render();
    reloadSessions();
});
main.addEventListener("click", e => {
    const b = (e.target as Element).closest("button");
    if (b && !b.disabled) (ctx.first ? picker : views[current]).click(ctx, b);
});
// Pressing a switch marked data-hold-focus leaves the field being typed in, so that field's text goes with the switch
// in one save, and no save redraws the switch between the press and the release.
main.addEventListener("mousedown", e => (e.target as Element).closest("[data-hold-focus]") && e.preventDefault());
// Enter saves a title even when change does not fire (its value has not changed since focus).
// Not the Enter that confirms an IME candidate (WebKit reports it as keyCode 229).
const enter = (e: Event) => e instanceof KeyboardEvent && e.key === "Enter" && !e.isComposing && e.keyCode !== 229;
for (const type of ["change", "input", "focusout", "keydown"]) main.addEventListener(type, e => {
    if (!replacing && (type !== "keydown" || enter(e))) (ctx.first ? picker : views[current]).change(ctx, e.target as HTMLInputElement, type);
});

// Best effort only: Wails closes the window without waiting for the page (see sounds.recover).
addEventListener("pagehide", sounds.flush);
document.addEventListener("visibilitychange", () => document.hidden && sounds.flush());

// Sessions change behind the app's back: read them again on open, on focus and every 5 s while shown.
function reloadSessions() {
    if (current === "sessions") sessions.refresh(ctx);
}
// Back in the window: the alert volume may have been changed in System Settings meanwhile.
addEventListener("focus", () => {
    reloadSessions();
    if (ctx.first || current === "setup") picker.recheck(ctx);
    else if (current === "sounds") sounds.recheck(ctx);
});
setInterval(() => document.hidden || reloadSessions(), 5000);

render();
reloadSessions();
void App.CanUninstall().then(c => { ctx.canUninstall = c; render(); });
void App.Usage().then(u => { ctx.usage = u; render(); });
// The launch screen stays only while the first check runs, however it ends: no minimum time, no fade.
check().finally(() => document.getElementById("launch")?.remove()); // the window is drawn first: probing the engines can take seconds

if (import.meta.env.VITE_AGENTATION === "1") void import("./agentation");
