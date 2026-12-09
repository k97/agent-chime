// The Routing page: when to notify, for all agents or one, and on All the mute rules.
// Reads and saves join the queue Sounds uses, so each carries the revision the one before returned.
import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import {ObserverState, State} from "../bindings/github.com/777genius/agent-notifications/desktop/engine/models";
import type {DeliveryChange} from "../bindings/github.com/777genius/agent-notifications/desktop/settings/models";
import * as cues from "./cues";
import {box, closed, closeNote, closer, message, mustReload, reloadNotice} from "./cues";
import {chatHint, deliveryHTML, emptyDraft, hookNeeds, introText, limits, presets, ruleOf, withValue, type DeliveryView} from "./deliveryrows";
import {esc} from "./esc";
import {icon, type IconName} from "./icons";
import {agents, agentSeg, events, flush} from "./sounds";
import type {Ctx} from "./main";

const mac = navigator.userAgent.includes("Mac");
let agent: string | null = null; // the tab, read from storage on the first open
const views = new Map<string, DeliveryView>(); // the last read of each tab; a save takes its revision from here
let loadError = "", refused = "";
let notice: {html: string; bad?: boolean} | null = null;
let draft = emptyDraft; // replaced, never changed in place, so a save can tell whether it was edited since
// Text typed on the shown tab and not saved yet, by field: a redraw shows it, not the stored value.
// Numbers, the webhook address and the chat ID. The address is a secret: it is held here only, drawn into
// the field by script after a draw (rendered), and never reaches an attribute, localStorage or a notice.
// sent marks one already being saved, so leaving the field after its change does not save it again.
// The pending service ("webhook.preset": Telegram, chosen while no chat ID is stored) lives here too. It is cleared
// only by picking a service, by a save that carried it (done), by a conflict reload and by open(): never by a save that did not.
const typed = new Map<string, {text: string; sent?: boolean}>();
const queued = new Map<string, number>(); // typed fields with a save waiting or running, so "as the file has it" may be stale
let adding = false; // a rule.add is queued: a second Add would save the rule twice
let eventsOpen = false; // the webhook events fold, kept across redraws, tabs and views
let noteOpen = false; // the fold of what each agent sends, kept the same way
// The service menu's active option while it is open, null while closed: a redraw keeps it as it was.
let menu: string | null = null;
let grab = false; // the button was clicked: it takes focus once, as WebKit gives a clicked button none (it focuses main)
// The service whose save is queued last, shown and compared with until it lands: a quick second pick is never lost to a stale read.
let sending: {value: string} | null = null;
const serviceIcons: Record<string, IconName> = {discord: "discord-logo", telegram: "telegram-logo"}; // Slack and Lark: no logo we may use
const introKey = "routing-intro-closed"; // holds the app version the note was closed on: an update shows it again
const reasonKey = (a: string) => `routing-reason-closed:${a}`; // why a tab has no settings, by agent
let section = "timing"; // the section asked for, kept across agents; deliveryHTML shows the first drawn one when it is not drawn
const sectionIcons: Record<string, IconName> = {timing: "clock-circle-linear", filters: "filter-linear", channels: "plain-linear"};
const glyphs: Record<string, IconName> = {...Object.fromEntries(events.map(([status, , glyph]) => [status, glyph])), agent_stopping: "check-circle-linear"};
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

/** Makes `a` the shown agent and reads it; the caller draws. */
function choose(ctx: Ctx, a: string) {
    agent = a;
    ctx.remember("delivery-agent", a);
    open(ctx);
}

/** Reads the shown tab again: on entering Routing, on an agent change and when the agents have been checked. */
export function open(ctx: Ctx) {
    flush(); // a volume Sounds has not saved yet is saved first, so this read carries its revision
    if (!ctx.installs) return;
    agent ??= ctx.remember("delivery-agent") ?? "";
    if (!tabs(ctx).includes(agent)) agent = "";
    const scope = agent;
    loadError = refused = "";
    typed.clear(); // never shown or saved under another tab, nor over a fresh read
    menu = null;
    enqueue(ctx, () => load(scope));
}

// value turns the settings read when the save runs into the change, or null to drop it.
// after(saved) runs once the save is done, whether or not it was made.
function save(ctx: Ctx, value: (v: DeliveryView) => DeliveryChange | DeliveryChange[] | null, after?: (saved: boolean) => void) {
    const scope = agent!, made = screen;
    enqueue(ctx, async () => {
        let saved = false;
        try {
            if (made !== screen) return; // the conflict notice says it was dropped
            const v = views.get(scope);
            if (!v) return void (notice = {html: "A change was not saved because the settings could not be loaded. Make it again once they load.", bad: true});
            const change = value(v);
            if (!change) return;
            views.set(scope, await App.SaveDelivery(scope, v.Revision, [change].flat()));
            saved = true;
        } catch (e) {
            const text = message(e);
            if (!mustReload(text)) return void (notice = {html: text, bad: true});
            await load(scope); // never retried: the file is shown as it is now
            screen++;
            typed.clear();
            notice = reloadNotice(text, views.has(scope), lost);
        } finally {
            after?.(saved);
        }
    });
}
const set = (Key: string, Value: unknown) => () => ({Key, Value, Inherit: false});
const lost = "Text typed in a field and not saved yet was dropped; type it again if you still want it."; // what a conflict costs on this page
// Typed text of the address and chat ID goes once saved; a refused save leaves it, unsent, to show beside the error and to save again.
function done(key: string, entry: {text: string}, saved: boolean) {
    if (typed.get(key) === entry) saved ? typed.delete(key) : typed.set(key, {text: entry.text});
}
// The pending service goes with a save that carried it, and stays when that save was refused, with the chat ID typed for it.
const carried = (service: {text: string} | undefined, saved: boolean) => { if (saved && typed.get("webhook.preset") === service) typed.delete("webhook.preset"); };

export function render(ctx: Ctx): string {
    // data-act on the fieldset, not the radios: main.ts restores focus by act before value, so the first radio would win.
    const seg = ctx.installs ? agentSeg(tabs(ctx), agent ?? "", "delivery-agent", "Settings for", ' data-act="scope"') : "";
    // The note closes on every tab and section at once and stays closed until the app updates; a toggle by the heading brings it back.
    const seen = ctx.observers?.find(o => o.Agent === agent);
    const view = agent === null ? undefined : views.get(agent);
    const hasIntro = !!view && !loadError && (!seen || seen.State === ObserverState.ObserverManaged); // wherever the note is drawn
    const introOpen = !closed(ctx, introKey);
    const btn = hasIntro ? `<button class="iconbtn" data-act="notes" aria-label="Notes" aria-pressed="${introOpen}" title="${introOpen ? "Hide notes" : "Show notes"}">${icon("info-circle-linear")}</button>` : "";
    const head = `<div class="head">${btn ? `<div class="lbl"><h1>Routing</h1>${btn}</div>` : "<h1>Routing</h1>"}${seg}</div>`;
    if (!ctx.installs || agent === null) return head + `<p class="subtle" role="status">Looking for installed engines…</p>`;
    const top = head + `<div aria-live="polite">${notice ? box(notice.html, notice.bad) : ""}</div>`;
    if (seen && seen.State !== ObserverState.ObserverManaged) return top + (closed(ctx, reasonKey(agent)) ? "" : box(esc(seen.Reason), false, [reasonKey(agent), `${agents[agent]} setup note`]));
    if (loadError) return top + box(loadError, true) + `<button class="btn" data-act="reload">${icon("refresh-linear")}Try again</button>`;
    return top + deliveryHTML(view ?? null, {agent, name: agents[agent], observers: ctx.observers ?? [], mac, draft, refused, eventsOpen,
        intro: introOpen ? box(introText, false, [introKey, "Routing note"]) : "", close: closer(ctx),
        section, sectionIcon: s => icon(sectionIcons[s]), scopes: tabs(ctx), noteOpen, menu, sending: sending?.value,
        serviceIcon: v => icon(serviceIcons[v] ?? "cloud-linear"),
        addressTyped: typed.has("webhook.url"), glyph: status => icon(glyphs[status]), openIcon: icon("square-top-down-linear"),
        typed: Object.fromEntries(Array.from(typed).filter(([k]) => k !== "webhook.url").map(([k, e]) => [k, e.text]))}); // never the address
}

/** Run by main.ts after each draw of this view, before focus returns: puts back what the HTML must not hold. */
export function rendered(root: ParentNode, ctx: Ctx) {
    const address = root.querySelector<HTMLInputElement>('[data-key="webhook.url"] input');
    if (address) address.value = typed.get("webhook.url")?.text ?? ""; // a property, not an attribute
    const fold = root.querySelector<HTMLDetailsElement>("details.events");
    if (fold) fold.ontoggle = () => { eventsOpen = fold.open; };
    const note = root.querySelector<HTMLDetailsElement>("details.more");
    if (note) note.ontoggle = () => { noteOpen = note.open; };
    // Open, a press outside closes the menu; the listener goes with the menu, whatever closed it.
    if (menu !== null) document.addEventListener("pointerdown", outside, capture);
    else document.removeEventListener("pointerdown", outside, capture);
    const service = root.querySelector<HTMLButtonElement>("#h-preset");
    if (!service) return;
    service.onkeydown = e => { // main.ts passes on Enter only; serviceKey uses no Alt key but Alt+Down and Alt+Up
        if (!e.ctrlKey && !e.metaKey && serviceKey(ctx, e.altKey ? `Alt+${e.key}` : e.key)) e.preventDefault(); // no click follows a key used here
    };
    service.onkeyup = e => { if (e.key === " ") e.preventDefault(); }; // a button clicks on Space's keyup: the keydown already acted
    if (grab) service.focus();
    grab = false;
    // In view while open, as at the smallest window the list runs past the bottom. Nearest: no scroll when it shows.
    if (menu !== null) root.querySelector("#h-preset-list")?.scrollIntoView({block: "nearest"});
}

const capture = {capture: true}; // an object, not true: Node's EventTarget, which the checks use, removes nothing given true
// Closes the menu where it is drawn and saves nothing. No redraw: the press that closed it still reaches its target.
function shut() {
    menu = null;
    document.removeEventListener("pointerdown", outside, capture);
    const button = document.getElementById("h-preset"), list = document.getElementById("h-preset-list");
    button?.setAttribute("aria-expanded", "false");
    button?.removeAttribute("aria-activedescendant");
    list?.setAttribute("hidden", "");
}
// The button and its label toggle the menu by their click, and the options pick by theirs: a press on them is not outside.
function outside(e: Event) {
    if (!(e.target as Element).closest?.('.svc, label[for="h-preset"]')) shut();
}

const shownService = () => typed.get("webhook.preset")?.text ?? sending?.value ?? views.get(agent!)?.Webhook?.Preset ?? "";
// A pick goes the way a service chosen in the old menu went, so Telegram still waits for its chat ID; the service shown saves nothing.
function pick(ctx: Ctx, value: string) {
    menu = null;
    ctx.focus = "#h-preset";
    if (value !== shownService()) hook(ctx, {value} as HTMLInputElement, "webhook.preset", "change"); // the one shown keeps what was typed for it
    ctx.render(); // a save draws only once it lands
}

/** The service menu's keys, as the APG select-only combobox: arrows, Home, End and a letter move and save nothing;
 *  Enter or Space opens the menu, then picks; Escape and Alt+Up close it, saving nothing; Alt+Down opens it; Tab closes it
 *  and moves on. Returns whether the key was used. */
export function serviceKey(ctx: Ctx, key: string): boolean {
    const shown = shownService(), options = withValue(presets, shown), last = options.length - 1;
    const at = options.findIndex(([v]) => v === (menu ?? shown));
    let to = at;
    if (menu !== null && (key === "Enter" || key === " ")) return pick(ctx, menu), true;
    if (key === "Tab") { // focus moves on
        if (menu !== null) shut();
        return false;
    }
    if (key === "Escape" || key === "Alt+ArrowUp") {
        if (menu === null) return false;
        menu = null;
        return ctx.render(), true;
    }
    if (key === "ArrowDown" && menu !== null) to = Math.min(at + 1, last);
    else if (key === "ArrowUp" && menu !== null) to = Math.max(at - 1, 0);
    else if (key === "Home") to = 0;
    else if (key === "End") to = last;
    else if (key.length === 1 && key !== " ") { // the next option starting with the letter, after the active one
        const order = [...options.slice(at + 1), ...options.slice(0, at + 1)];
        const hit = order.find(([, label]) => label.toLowerCase().startsWith(key.toLowerCase()));
        if (!hit) return menu !== null;
        to = options.indexOf(hit);
    } else if (!["ArrowDown", "ArrowUp", "Alt+ArrowDown", "Enter", " "].includes(key)) return false; // these open the menu on the service shown
    menu = options[to][0];
    ctx.render();
    return true;
}

export function click(ctx: Ctx, b: HTMLButtonElement) {
    // No action on the settings: a notice stays. A closed note's button is gone: focus goes to the control before it.
    if (b.dataset.act === "notes") return closeNote(ctx, introKey, `[data-act="notes"]`, closed(ctx, introKey));
    if (b.dataset.act === "close-note") {
        const note = b.dataset.note ?? "";
        return closeNote(ctx, note, note === introKey ? `[data-act="notes"]` : note === reasonKey(agent!) ? '[data-act="scope"] input:checked' : 'input[name="delivery-section"]:checked');
    }
    notice = null; // a notice, or a number not saved, stays until the user's next action
    refused = "";
    const key = b.closest<HTMLElement>("[data-key]")?.dataset.key ?? "";
    const rules = views.get(agent!)?.Rules ?? [];
    switch (b.dataset.act) {
        case "service": // a click opens or closes the menu; focus goes to its button
            menu = menu === null ? shownService() : null;
            grab = true;
            ctx.focus = "#h-preset";
            return ctx.render();
        case "service-pick":
            return pick(ctx, b.dataset.value ?? "");
        case "inherit": // the button goes away: focus moves to the field
            typed.delete(key); // the field shows the inherited value, not text typed over the override
            ctx.focus = `[data-key="${key}"] [data-act="field"]`;
            return save(ctx, () => ({Key: key, Inherit: true}) as DeliveryChange); // no Value at all
        case "rule-add": {
            const rule = ruleOf(draft), d = draft;
            if (!rule || adding) return;
            adding = true;
            ctx.focus = `[data-key="draft"] [data-act="d-event"]`; // Add is disabled once the row empties
            return save(ctx, set("rule.add", rule), saved => { adding = false; if (saved && draft === d) draft = emptyDraft; });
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
        case "open-file": // sends nothing: the app finds the file itself
            return void App.OpenSettingsFile().catch(e => { notice = {html: message(e), bad: true}; ctx.render(); });
        case "show-claude": // the link goes away: focus returns to the agent tabs
        case "show-all":
            choose(ctx, b.dataset.act === "show-all" ? "" : "claude");
            ctx.focus = '[data-act="scope"] input:checked';
            return ctx.render();
        case "reload":
            open(ctx);
            return ctx.render();
    }
}

/** type is the DOM event; switches and menus save on change, typed text goes to typing(), the add row's text is kept on input. */
export function change(ctx: Ctx, t: HTMLInputElement, type: string) {
    const act = t.dataset.act, key = t.closest<HTMLElement>("[data-key]")?.dataset.key ?? "";
    if (act === "field" && key in limits) return typing(ctx, key, t.value, type);
    if (act === "hook") return hook(ctx, t, key, type);
    if (type === "input" && (act === "d-name" || act === "d-folder")) {
        draft = {...draft, [act.slice(2)]: t.value};
        const add = t.closest(".addrule")?.querySelector<HTMLButtonElement>('[data-act="rule-add"]');
        if (add) add.disabled = !ruleOf(draft); // in place: a render would move the caret
        return;
    }
    if (type !== "change") return;
    notice = null;
    refused = "";
    if (t.name === "delivery-section") { // a switch draws again: nothing is read or saved
        section = t.value;
        return ctx.render();
    }
    if (t.name === "delivery-agent") {
        choose(ctx, t.value);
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

// Text is kept on input and saved when the field is left with text typed in it. A redraw rebuilds the
// field with that text, after which the browser sends no change, so focusout and Enter save it too. main.ts
// passes on no focusout from a field a redraw removes, so a half-typed entry is never saved.
function typing(ctx: Ctx, key: string, text: string, type: string, t?: HTMLInputElement) {
    const address = key === "webhook.url", chat = key === "webhook.chatId";
    if (type === "input") {
        if ((address || chat) && !text.trim()) typed.delete(key); // blank is nothing typed: a stored address or chat ID stays
        else typed.set(key, {text});
        return t && reflect(t);
    }
    const entry = typed.get(key);
    if ((type !== "change" && !entry) || ((address || chat) && !entry) || (entry?.sent && entry.text === text)) return; // nothing typed, or already being saved
    notice = null;
    refused = "";
    const view = views.get(agent!);
    const stored = address ? undefined : chat ? view?.Webhook?.ChatID : String(view?.Fields?.find(f => f.Key === key)?.Value); // the address is never known
    if (text === stored && !queued.has(key)) return void typed.delete(key); // as the file has it, and no save of this field still to land
    if (!address && !chat) {
        // Junk in a number field reads as "", which Number turns into 0: the text is checked.
        if (!/^\d+$/.test(text) || Number(text) > limits[key]) {
            typed.delete(key); // the stored value is shown again, with the range
            refused = key;
            return void setTimeout(() => ctx.render()); // after focus has moved on, so Tab is not undone
        }
    }
    const sent = {text, sent: true}, service = chat ? typed.get("webhook.preset") : undefined;
    typed.set(key, sent);
    queued.set(key, (queued.get(key) ?? 0) + 1);
    // The chat ID goes with the service chosen for it, in one save.
    save(ctx, service ? v => [{Key: "webhook.preset", Value: service.text, Inherit: false}, {Key: key, Value: text, Inherit: false}] : set(key, address || chat ? text : Number(text)),
        saved => {
            const left = queued.get(key)! - 1;
            if (left) queued.set(key, left); else queued.delete(key);
            if (address || chat) done(key, sent, saved);
            else if (typed.get(key) === sent) typed.delete(key); // a number refused shows the stored value again
            carried(service, saved);
        });
}

// Enabled, and the reason it can't be turned on, follow what is typed without a redraw, which would empty the address field.
function reflect(t: HTMLInputElement) {
    const w = views.get(agent!)?.Webhook, group = t.closest(".hooks");
    if (!w || !group) return;
    const chat = typed.get("webhook.chatId")?.text ?? w.ChatID, pending = typed.get("webhook.preset");
    const why = hookNeeds(w, typed.has("webhook.url"), chat, pending?.text ?? w.Preset);
    const toggle = group.querySelector<HTMLInputElement>('[data-key="webhook.enabled"] input'), note = group.querySelector("#h-why"), hint = group.querySelector("#h-preset-why");
    if (toggle) toggle.disabled = !!why;
    if (note) note.textContent = why;
    if (hint) hint.textContent = chatHint(!!pending, chat);
}

/** The webhook controls: menus and switches save on change; the address and chat ID are typed text. */
function hook(ctx: Ctx, t: HTMLInputElement, key: string, type: string) {
    if (key === "webhook.url" || key === "webhook.chatId") return typing(ctx, key, t.value, type, t);
    if (type !== "change") return;
    notice = null;
    refused = "";
    const on = key === "webhook.enabled" || key.startsWith("webhook.event.");
    if (key === "webhook.preset") {
        const w = views.get(agent!)?.Webhook;
        typed.delete(key);
        if (!typed.get("webhook.chatId")?.sent) typed.delete("webhook.chatId"); // typed for the service that is gone
        if (w && t.value === (sending?.value ?? w.Preset)) return ctx.render(); // the stored service again: nothing pending
        if (w && t.value === "telegram" && !w.ChatID.trim()) { // it needs a chat ID first: both are saved together
            typed.set(key, {text: t.value});
            return ctx.render();
        }
        const mine = sending = {value: t.value};
        return save(ctx, set(key, t.value), () => { if (sending === mine) sending = null; });
    }
    if (key !== "webhook.enabled" || !t.checked) return save(ctx, set(key, on ? t.checked : t.value));
    // Turning webhooks on sends the service, the address and chat ID typed and not saved yet, and the switch, in one save.
    const mine = ["webhook.url", "webhook.chatId"].flatMap(k => { const e = typed.get(k); return e && !e.sent ? [{key: k, entry: e}] : []; });
    mine.forEach(m => m.entry.sent = true); // leaving the field afterwards saves nothing more
    const service = typed.get("webhook.preset");
    save(ctx, v => {
        const preset = service?.text ?? v.Webhook?.Preset ?? "";
        return [...presets.some(([p]) => p === preset) ? [{Key: "webhook.preset", Value: preset, Inherit: false}] : [],
            ...mine.map(m => ({Key: m.key, Value: m.entry.text, Inherit: false})), {Key: key, Value: true, Inherit: false}] as DeliveryChange[];
    }, saved => {
        mine.forEach(m => done(m.key, m.entry, saved));
        carried(service, saved);
    });
}
