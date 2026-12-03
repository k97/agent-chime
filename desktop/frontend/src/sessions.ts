import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import {esc} from "./esc";
import {icon, type IconName} from "./icons";
import {box} from "./sounds";
import {mcpHTML} from "./mcpinfo";
import {ago, levels, rowHTML, type Row} from "./sessionrows";
import type {Ctx} from "./main";

type View = {default: string; sessions: Row[] | null};
let view: View | null = null, loadError = "", saveError = "";
let tab = "active"; // or "mcp"
let drawn = ""; // what is on screen
let queue = Promise.resolve(), polling = false; // reads and saves run one at a time, so an old read never lands last

const message = (e: unknown) => esc(e instanceof Error ? e.message : String(e));
// A step that throws must not stop the steps queued after it.
const enqueue = (step: () => Promise<void>) => { queue = queue.then(step).catch(console.error); };
// The MCP tab is static, so a poll never redraws it under a reader.
const state = () => JSON.stringify(tab === "mcp" ? [tab] : [tab, view, loadError, saveError]);

async function load() {
    try {
        view = await App.Sessions();
        loadError = "";
    } catch (e) {
        view = null; // levels that could not be read are not shown as current
        loadError = message(e);
    }
}

/** Reads the sessions again, and redraws only if they changed, so focus and an open select survive. */
export function refresh(ctx: Ctx) {
    if (polling) return;
    polling = true;
    enqueue(async () => {
        await load();
        polling = false;
        if (state() !== drawn) return ctx.render();
        document.querySelectorAll<HTMLElement>("[data-seen]").forEach(el => el.textContent = ago(Number(el.dataset.seen), Date.now()));
    });
}

function save(ctx: Ctx, job: () => Promise<View>) {
    saveError = ""; // an error stays until the user's next action
    enqueue(async () => {
        try {
            view = await job();
            loadError = "";
        } catch {
            // The store's own wording names files and checks, not what to do.
            saveError = "Could not confirm that the level was saved. Choose it again.";
            await load();
        }
        ctx.render(); // even if the data is unchanged: the control already shows the choice
    });
}

// The select for the level of sessions first seen from now on.
function startAs(current: string) {
    const options = levels.map(([value, label]) => `<option value="${value}" ${value === current ? "selected" : ""}>${label}</option>`).join("");
    return `<label class="start">New sessions start as
        <span class="select"><select data-act="default-level">${options}</select>${icon("alt-arrow-down-linear")}</span></label>`;
}

function list(rows: Row[]) {
    if (!rows.length) return `<p class="subtle">No sessions yet. A session appears after its first alert, or once you set its level from chat.</p>`;
    const now = Date.now();
    return `<div class="group"><ul class="rows">${rows.map(r => rowHTML(r, now)).join("")}</ul></div>`;
}

const tabChoices: [value: string, label: string, glyph: IconName][] = [["active", "Active sessions", "session-prompt"], ["mcp", "MCP server", "mcp-logo"]];

function tabs() {
    const choices = tabChoices.map(([value, label, glyph]) =>
        `<label><input type="radio" name="sessions-tab" value="${value}" ${value === tab ? "checked" : ""}>${icon(glyph)}${label}</label>`).join("");
    return `<fieldset class="seg"><legend>Sessions view</legend>${choices}</fieldset>`;
}

export function render(_ctx: Ctx): string {
    drawn = state();
    const top = `<div class="head"><h1>Sessions</h1>${tabs()}</div>`;
    if (tab === "mcp") return top + mcpHTML();
    const head = `${top}${view ? startAs(view.default) : ""}
      <div aria-live="polite">${saveError ? box(saveError, true) : ""}${loadError ? box(loadError, true) : ""}</div>`;
    if (loadError) return head + `<button class="btn" data-act="reload">${icon("refresh-linear")}Try again</button>`;
    if (!view) return head + `<p class="subtle" role="status">Loading sessions…</p>`;
    return head + list(view.sessions ?? [])
        + `<p class="small subtle footnote">Quiet stops “done” and “review” alerts. Questions, permission requests and errors still come through.</p>`;
}

export function click(ctx: Ctx, b: HTMLButtonElement) {
    if (b.dataset.act !== "reload") return;
    saveError = "";
    refresh(ctx);
}

export function change(ctx: Ctx, t: HTMLInputElement, type: string) {
    if (type !== "change") return;
    if (t.name === "sessions-tab") { // no data-act: render() puts focus back by name and value
        tab = t.value;
        return ctx.render();
    }
    if (t.dataset.act === "default-level") return save(ctx, () => App.SetDefaultLevel(t.value));
    const key = t.closest<HTMLElement>("[data-key]")?.dataset.key;
    if (key) save(ctx, () => App.SetSessionLevel(key, t.value));
}
