import "./style.css";
import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import {State, type Install} from "../bindings/github.com/777genius/agent-notifications/desktop/engine/models";
import {icon} from "./icons";
import * as sounds from "./sounds";
import * as setup from "./setup";

// Shared with the views, which never import this module (only its type).
export interface Ctx {
    installs: Install[] | null; // null until the first check returns
    checking: boolean;
    path: string;
    render(): void;
    check(): void;
    remember(key: string, value?: string): string | null;
}

// WebView2 has no native switch; size its checkboxes instead.
document.documentElement.classList.toggle("no-switch", !("switch" in HTMLInputElement.prototype));

const views = {sounds, setup};
type ViewName = keyof typeof views;
const nav = document.querySelector("nav")!, main = document.querySelector("main")!;

const ctx: Ctx = {
    installs: null,
    checking: false,
    path: "",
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
let current: ViewName = ctx.remember("view") === "setup" ? "setup" : "sounds";

// macOS draws the traffic lights over the page (transparent title bar); the strip drags the window.
const mac = navigator.userAgent.includes("Mac");
document.documentElement.classList.toggle("mac", mac);
if (mac) document.body.insertAdjacentHTML("afterbegin", `<div class="titlebar" aria-hidden="true"></div>`);

nav.id = "nav";
nav.innerHTML = `<button class="side" data-act="sidebar" aria-label="Sidebar" aria-controls="nav">${icon("panel-left-linear")}</button>
    ${navItem("sounds", "Sounds", "bell")}${navItem("setup", "Setup", "settings")}
    <div class="foot small subtle"><span class="status" id="engine-line"></span><span id="path" translate="no"></span></div>`;

function navItem(view: ViewName, label: string, glyph: "bell" | "settings") {
    return `<button data-view="${view}" aria-label="${label}">${icon(`${glyph}-linear`, "i off")}${icon(`${glyph}-bold`, "i on")}<span class="label">${label}</span></button>`;
}

function engineLine(installs: Install[] | null) {
    if (!installs) return `${icon("refresh-linear")}Checking engines…`;
    const present = installs.filter(i => i.State !== State.Absent);
    const ready = present.filter(setup.ready).length; // the same words as Setup: ready or limited
    if (!present.length) return `${icon("danger-triangle-linear")}No engine found`;
    if (ready === present.length) return `${icon("check-circle-bold")}Engine: ready`;
    return `${icon("danger-triangle-linear")}Engine: ${ready ? `${ready} ready, ${present.length - ready} limited` : "limited"}`;
}

// The sidebar is full (icons and labels) or an icon rail; below 720 px CSS forces the rail.
function sidebar(rail: boolean) {
    document.body.classList.toggle("rail", rail);
    nav.querySelector("[data-act=sidebar]")!.setAttribute("aria-expanded", String(!rail));
}
sidebar(ctx.remember("sidebar") === "rail");

function render() {
    // Re-rendering replaces the controls; put focus back on the same one.
    const f = document.activeElement as HTMLInputElement | null;
    const inMain = !!f && main.contains(f) && f !== main;
    const key = f?.closest<HTMLElement>("[data-key]")?.dataset.key, act = f?.dataset.act, name = f?.name, value = f?.value;
    const caret = f?.type === "text" ? [f.selectionStart, f.selectionEnd] : null;
    replacing = true; // Chromium fires focusout on the removed field; that is not the user leaving it
    try {
        main.innerHTML = views[current].render(ctx);
    } finally {
        replacing = false;
    }
    nav.querySelectorAll<HTMLElement>("[data-view]").forEach(b => b.dataset.view === current ? b.setAttribute("aria-current", "page") : b.removeAttribute("aria-current"));
    nav.querySelector("#engine-line")!.innerHTML = engineLine(ctx.installs);
    nav.querySelector("#path")!.textContent = ctx.path;
    if (!inMain) return;
    const selector = act ? (key ? `[data-key="${key}"] [data-act="${act}"]` : `[data-act="${act}"]`) : name ? `input[name="${name}"][value="${CSS.escape(value ?? "")}"]` : "";
    const next = selector && main.querySelector<HTMLInputElement>(selector) || main;
    next.focus();
    if (caret && next instanceof HTMLInputElement) next.setSelectionRange(caret[0], caret[1]); // keep typing where it was
}

async function check() {
    ctx.checking = true;
    render();
    try {
        ctx.installs = (await App.Installs()) ?? [];
    } catch {
        ctx.installs ??= [];
    } finally {
        ctx.checking = false;
    }
    sounds.refresh(ctx);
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
    current = b.dataset.view as ViewName;
    ctx.remember("view", current);
    render();
});
main.addEventListener("click", e => {
    const b = (e.target as Element).closest("button");
    if (b && !b.disabled) views[current].click(ctx, b);
});
// Enter saves a title even when change does not fire (its value has not changed since focus).
// Not the Enter that confirms an IME candidate (WebKit reports it as keyCode 229).
const enter = (e: Event) => e instanceof KeyboardEvent && e.key === "Enter" && !e.isComposing && e.keyCode !== 229;
for (const type of ["change", "input", "focusout", "keydown"]) main.addEventListener(type, e => {
    if (!replacing && (type !== "keydown" || enter(e))) views[current].change(ctx, e.target as HTMLInputElement, type);
});

// Best effort only: Wails closes the window without waiting for the page (see sounds.recover).
addEventListener("pagehide", sounds.flush);
document.addEventListener("visibilitychange", () => document.hidden && sounds.flush());

render();
check(); // the window is drawn first: probing the engines can take seconds

if (import.meta.env.VITE_AGENTATION === "1") void import("./agentation");
