// The Delivery page: when to notify, for all agents or one, and on All the mute rules.
// Reads and saves join the queue Sounds uses, so each carries the revision the one before returned.
import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import {ObserverState, State} from "../bindings/github.com/777genius/agent-notifications/desktop/engine/models";
import type {DeliveryChange} from "../bindings/github.com/777genius/agent-notifications/desktop/settings/models";
import * as cues from "./cues";
import {box, message, mustReload, reloadNotice} from "./cues";
import {deliveryHTML, emptyDraft, limits, ruleOf, type DeliveryView} from "./deliveryrows";
import {esc} from "./esc";
import {icon} from "./icons";
import {agentIcons, agents, flush} from "./sounds";
import type {Ctx} from "./main";

const mac = navigator.userAgent.includes("Mac");
let agent: string | null = null; // the tab, read from storage on the first open
const views = new Map<string, DeliveryView>(); // the last read of each tab; a save takes its revision from here
let loadError = "", refused = "";
let notice: {html: string; bad?: boolean} | null = null;
let draft = emptyDraft; // replaced, never changed in place, so a save can tell whether it was edited since
// Numbers typed on the shown tab and not saved yet, by field: a redraw shows them, not the stored value.
// sent marks one already being saved, so leaving the field after its change does not save it again.
const typed = new Map<string, {text: string; sent?: boolean}>();
// A conflict reload starts a new screen; changes made on an older one are dropped.
let screen = 0;

const enqueue = (ctx: Ctx, job: () => Promise<void>) => cues.enqueue(ctx, job, n => { notice = n; });

// All, then Claude Code and Codex when installed, Qoder and Pi when registered.
const tabs = (ctx: Ctx) => ["", "claude", "codex", "qoder", "pi"].filter(a => !a
    || ctx.installs?.some(i => i.Agent === a && i.State !== State.Absent) || ctx.observers?.some(o => o.Agent === a));

async function load(scope: string) {
    try {
        views.set(scope, await App.LoadDelivery(scope));
        if (scope === agent) loadError = "";
    } catch (e) {
        views.delete(scope);
        if (scope === agent) loadError = message(e);
    }
}

/** Reads the shown tab again: on entering Delivery, on a tab change and when the agents have been checked. */
export function open(ctx: Ctx) {
    flush(); // a volume Sounds has not saved yet is saved first, so this read carries its revision
    if (!ctx.installs) return;
    agent ??= ctx.remember("delivery-agent") ?? "";
    if (!tabs(ctx).includes(agent)) agent = "";
    const scope = agent;
    loadError = refused = "";
    typed.clear(); // never shown or saved under another tab, nor over a fresh read
    enqueue(ctx, () => load(scope));
}

// value turns the settings read when the save runs into the change, or null to drop it.
// after(saved) runs once the save is done, whether or not it was made.
function save(ctx: Ctx, value: (v: DeliveryView) => DeliveryChange | null, after?: (saved: boolean) => void) {
    const scope = agent!, made = screen;
    enqueue(ctx, async () => {
        let saved = false;
        try {
            if (made !== screen) return; // the conflict notice says it was dropped
            const v = views.get(scope);
            if (!v) return void (notice = {html: "A change was not saved because the settings could not be loaded. Make it again once they load.", bad: true});
            const change = value(v);
            if (!change) return;
            views.set(scope, await App.SaveDelivery(scope, v.Revision, [change]));
            saved = true;
        } catch (e) {
            const text = message(e);
            if (!mustReload(text)) return void (notice = {html: text, bad: true});
            await load(scope); // never retried: the file is shown as it is now
            screen++;
            typed.clear();
            notice = reloadNotice(text, views.has(scope));
        } finally {
            after?.(saved);
        }
    });
}
const set = (Key: string, Value: unknown) => () => ({Key, Value, Inherit: false});

export function render(ctx: Ctx): string {
    const seg = ctx.installs ? `<fieldset class="seg"><legend>Agent</legend>${tabs(ctx).map(a =>
        `<label><input type="radio" name="delivery-agent" value="${a}" ${a === agent ? "checked" : ""}>${icon(agentIcons[a])}${agents[a]}</label>`).join("")}</fieldset>` : "";
    const head = `<div class="head"><h1>Delivery</h1>${seg}</div>`;
    if (!ctx.installs || agent === null) return head + `<p class="subtle" role="status">Looking for installed engines…</p>`;
    const top = head + `<div aria-live="polite">${notice ? box(notice.html, notice.bad) : ""}</div>`;
    const seen = ctx.observers?.find(o => o.Agent === agent);
    if (seen && seen.State !== ObserverState.ObserverManaged) return top + box(esc(seen.Reason));
    if (loadError) return top + box(loadError, true) + `<button class="btn" data-act="reload">${icon("refresh-linear")}Try again</button>`;
    return top + deliveryHTML(views.get(agent) ?? null, {agent, name: agents[agent], observers: ctx.observers ?? [], mac, draft, refused, typed: Object.fromEntries(Array.from(typed, ([k, e]) => [k, e.text]))});
}

export function click(ctx: Ctx, b: HTMLButtonElement) {
    notice = null; // a notice, or a number not saved, stays until the user's next action
    refused = "";
    const key = b.closest<HTMLElement>("[data-key]")?.dataset.key ?? "";
    const rules = views.get(agent!)?.Rules ?? [];
    switch (b.dataset.act) {
        case "inherit": // the button goes away: focus moves to the field
            typed.delete(key); // the field shows the inherited value, not text typed over the override
            ctx.focus = `[data-key="${key}"] [data-act="field"]`;
            return save(ctx, () => ({Key: key, Inherit: true}) as DeliveryChange); // no Value at all
        case "rule-add": {
            const rule = ruleOf(draft), d = draft;
            if (!rule) return;
            ctx.focus = `[data-key="draft"] [data-act="d-event"]`; // Add is disabled once the row empties
            return save(ctx, set("rule.add", rule), saved => { if (saved && draft === d) draft = emptyDraft; });
        }
        case "rule-remove": {
            // By the rule, not its place: a removal queued before this one moves the rules up.
            const i = Number(key.slice(4)), rule = JSON.stringify(rules[i]);
            // The next rule takes this one's place; after the last, focus goes to the one above or to the add row.
            if (i === rules.length - 1) ctx.focus = i ? `[data-key="rule${i - 1}"] [data-act="rule-remove"]` : `[data-key="draft"] [data-act="d-event"]`;
            return save(ctx, v => {
                const at = (v.Rules ?? []).findIndex(r => JSON.stringify(r) === rule);
                return at < 0 ? null : {Key: "rule.remove", Value: at, Inherit: false};
            });
        }
        case "reload":
            open(ctx);
            return ctx.render();
    }
}

/** type is the DOM event; switches and menus save on change, numbers go to number(), the add row's text is kept on input. */
export function change(ctx: Ctx, t: HTMLInputElement, type: string) {
    const act = t.dataset.act, key = t.closest<HTMLElement>("[data-key]")?.dataset.key ?? "";
    if (act === "field" && key in limits) return number(ctx, key, t.value, type);
    if (type === "input" && (act === "d-name" || act === "d-folder")) {
        draft = {...draft, [act.slice(2)]: t.value};
        const add = t.closest(".addrule")?.querySelector<HTMLButtonElement>('[data-act="rule-add"]');
        if (add) add.disabled = !ruleOf(draft); // in place: a render would move the caret
        return;
    }
    if (type !== "change") return;
    notice = null;
    refused = "";
    if (t.name === "delivery-agent") {
        agent = t.value;
        ctx.remember("delivery-agent", agent);
        open(ctx);
        return ctx.render();
    }
    switch (act) {
        case "d-event":
            draft = {...draft, status: t.value};
            return ctx.render();
        case "d-branch":
            draft = {...draft, branch: t.value};
            return ctx.render();
        case "field":
            return save(ctx, set(key, key === "teamMode" ? t.value : t.checked));
    }
}

// A number is kept on input and saved when the field is left with text typed in it. A redraw rebuilds the
// field with that text, after which the browser sends no change, so focusout and Enter save it too. main.ts
// passes on no focusout from a field a redraw removes, so a half-typed number is never saved.
function number(ctx: Ctx, key: string, text: string, type: string) {
    if (type === "input") return void typed.set(key, {text});
    const entry = typed.get(key);
    if ((type !== "change" && !entry) || (entry?.sent && entry.text === text)) return; // nothing typed, or already being saved
    notice = null;
    refused = "";
    if (text === String(views.get(agent!)?.Fields?.find(f => f.Key === key)?.Value)) return void typed.delete(key); // as the file has it
    // Junk in a number field reads as "", which Number turns into 0: the text is checked.
    if (!/^\d+$/.test(text) || Number(text) > limits[key]) {
        typed.delete(key); // the stored value is shown again, with the range
        refused = key;
        return void setTimeout(() => ctx.render()); // after focus has moved on, so Tab is not undone
    }
    const sent = {text, sent: true};
    typed.set(key, sent);
    save(ctx, set(key, Number(text)), () => { if (typed.get(key) === sent) typed.delete(key); });
}
