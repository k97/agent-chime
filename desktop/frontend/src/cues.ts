// The Sounds tab of an agent that only reports events: its switches, read and saved through
// LoadCues and SaveCues. Also holds what every Sounds tab shares: the queue and the notices.
import {Browser} from "@wailsio/runtime";
import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import type {CueChange} from "../bindings/github.com/777genius/agent-notifications/desktop/settings/models";
import {cueHTML, type CueView, type Seen} from "./cuerows";
import {esc} from "./esc";
import {version} from "./about";
import {icon} from "./icons";
import type {Ctx} from "./main";

type Notice = {html: string; bad?: boolean};

export const message = (e: unknown) => esc(e instanceof Error ? e.message : String(e));
/** The button that closes the note `key`; name says which note to a screen reader. The page's click handler calls closeNote. */
export const closeBtn = (key: string, name: string) => `<button class="iconbtn close" data-act="close-note" data-note="${key}" aria-label="Close ${name}" title="Close">${icon("close-linear")}</button>`;
/** close, [key, name], adds the note's close button; never for an error. A closable note is soft; a closable warning (bad) keeps its look. */
export const box = (html: string, bad = false, close?: [key: string, name: string]) => `<p class="notice${close && !bad ? " soft" : ""}">${icon(bad ? "danger-triangle-linear" : "info-circle-linear")}<span>${html}</span>${close ? closeBtn(...close) : ""}</p>`;
/** Whether the note `key` was closed on this app version: closed, it stays hidden whatever its condition does, until the next update. */
export const closed = (ctx: Ctx, key: string) => ctx.remember(key) === version;
/** The close button of the note `key`, or null while it is closed: what cuerows.ts and deliveryrows.ts take, having no imports. */
export const closer = (ctx: Ctx) => (key: string, name: string) => closed(ctx, key) ? null : closeBtn(key, name);
/** Closes the notes `keys` (open: shows them again), puts focus on `next` since a close button goes away, and draws. */
export function closeNote(ctx: Ctx, keys: string | string[], next: string, open = false) {
    for (const key of [keys].flat()) ctx.remember(key, open ? "" : version);
    ctx.focus = next;
    ctx.render();
}

/** Whether the tab of `seen` draws master switches that can take focus: read since it opened (so managed), and not read-only. */
export function editable(seen: Seen) {
    const view = fresh ? views.get(seen.Agent) : undefined;
    return !loadError && view?.Agent === seen.Agent && !view.ReadOnly;
}

let queue = Promise.resolve();
/** Loads and saves of every tab run one at a time: Cursor can edit the file the other tabs edit. */
export function enqueue(ctx: Ctx, job: () => Promise<void>, failed: (n: Notice) => void) {
    queue = queue.then(job).catch(e => failed({html: message(e), bad: true})).then(() => ctx.render());
}

const dropped = "Changes not saved yet, including a title being typed, were dropped; make them again if you still want them.";
/** Whether a failed save leaves the screen unsure of the file, so it is read again. */
export const mustReload = (text: string) => /ConfigConflict|ConfigCommitUncertain|ConfigRecoveryRequired/.test(text);
/** What to say once it has been; reloaded is false when that read failed too; lost says what a page loses. */
export const reloadNotice = (text: string, reloaded: boolean, lost = dropped): Notice => text.includes("ConfigConflict")
    ? {html: `<strong>Settings changed outside the app.</strong> ${reloaded ? "They have been reloaded. " : ""}${lost}`}
    : {html: `The save may have reached the file, ${reloaded ? "so the settings were reloaded" : "and the settings could not be reloaded"}. Check them before changing anything else. ${lost} ${text}`, bad: true};

let shown = ""; // the agent of the tab on screen
let fresh = false; // its settings have been read since the tab opened
let loadError = "";
const views = new Map<string, CueView>(); // the last read of each agent; a save takes its revision from here
const notices = new Map<string, Notice>(); // by agent: a late failure waits for its own tab
const screens = new Map<string, number>(); // by agent: a conflict reload starts a new screen
const say = (agent: string) => (n: Notice) => void notices.set(agent, n);

async function load(agent: string) {
    try {
        views.set(agent, await App.LoadCues(agent));
        if (agent !== shown) return;
        loadError = "";
        fresh = true;
    } catch (e) {
        views.delete(agent);
        if (agent === shown) loadError = message(e);
    }
}

function reread(ctx: Ctx, agent: string) {
    loadError = "";
    enqueue(ctx, () => load(agent), say(agent));
}

/** Called when the tab is chosen and when the agents have been checked again. */
export function open(ctx: Ctx, seen: Seen) {
    shown = seen.Agent;
    fresh = false;
    loadError = "";
    if (seen.State === "managed") reread(ctx, seen.Agent);
}

export function render(seen: Seen, ctx?: Ctx): string {
    const note = notices.get(seen.Agent);
    const top = `<div aria-live="polite">${note ? box(note.html, note.bad) : ""}</div>`;
    if (seen.State === "managed" && loadError) return top + box(loadError, true) + `<button class="btn" data-act="reload">${icon("refresh-linear")}Try again</button>`;
    return top + cueHTML(fresh ? views.get(seen.Agent) ?? null : null, seen, icon, ctx && closer(ctx), ctx && ((html, key, name) => box(html, false, [key, name])));
}

function save(ctx: Ctx, change: CueChange) {
    const agent = shown, made = screens.get(agent) ?? 0; // the tab the user acted on, whatever is shown when it runs
    const failed = say(agent);
    enqueue(ctx, async () => {
        if (made !== (screens.get(agent) ?? 0)) return; // the conflict notice says it was dropped
        const view = views.get(agent);
        if (!view) return failed({html: "A change was not saved because the settings could not be loaded. Make it again once they load.", bad: true});
        try {
            views.set(agent, await App.SaveCues(agent, view.Revision, [change]));
        } catch (e) {
            const text = message(e);
            if (!mustReload(text)) return failed({html: text, bad: true});
            await load(agent); // never retried: the file is shown as it is now
            screens.set(agent, made + 1);
            failed(reloadNotice(text, views.has(agent)));
        }
    }, failed);
}

export function click(ctx: Ctx, b: HTMLButtonElement) {
    notices.delete(shown); // a notice stays until the user's next action
    const url = b.dataset.url;
    const failed = say(shown);
    if (url) return void Browser.OpenURL(url).catch(e => { failed({html: message(e), bad: true}); ctx.render(); });
    const Status = b.closest<HTMLElement>("[data-key]")?.dataset.key ?? "";
    switch (b.dataset.act) {
        case "cue-inherit":
            return save(ctx, {Status: "", Field: b.dataset.field!, On: false, Inherit: true});
        case "cue-default":
            return save(ctx, {Status, Field: "enabled", On: false, Inherit: true});
        case "cue-notify-turn": // a master switch, from its icon
        case "cue-sound-turn":
            return save(ctx, {Status: "", Field: b.dataset.field!, On: b.dataset.on === "true", Inherit: false});
        case "reload":
            reread(ctx, shown);
            return ctx.render();
    }
}

export function change(ctx: Ctx, t: HTMLInputElement, type: string) {
    if (type !== "change") return;
    notices.delete(shown);
    const Status = t.closest<HTMLElement>("[data-key]")?.dataset.key ?? "";
    const set = (status: string, Field: string) => save(ctx, {Status: status, Field, On: t.checked, Inherit: false});
    switch (t.dataset.act) {
        case "cue-notify":
            return set("", "enabled");
        case "cue-sound":
            return set("", "sound");
        case "cue-event":
            return set(Status, "enabled");
    }
}
