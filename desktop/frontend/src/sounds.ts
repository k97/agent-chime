import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import {ObserverState, State, type Install} from "../bindings/github.com/777genius/agent-notifications/desktop/engine/models";
import type {Change, View} from "../bindings/github.com/777genius/agent-notifications/desktop/settings/models";
import type {SoundInfo} from "../bindings/github.com/777genius/agent-notifications/internal/sounds/models";
import {icon, type IconName} from "./icons";
import {debounce} from "./debounce";
import {esc} from "./esc";
import {bundledName, packOf} from "./paths";
import * as cues from "./cues";
import {box, closed, closeNote, message, mustReload, reloadNotice} from "./cues";
import {allNotes} from "./cuerows";
import {closeWarning, readSilent, silentNotice, soundAct} from "./alertvolume";
import type {Ctx} from "./main";

export const events: [string, string, IconName][] = [
    ["task_complete", "Task complete", "check-circle-linear"],
    ["review_complete", "Review ready", "eye-linear"],
    ["question", "Question", "question-circle-linear"],
    ["permission_request", "Permission request", "shield-keyhole-linear"],
    ["plan_ready", "Plan ready", "document-text-linear"],
    ["session_limit_reached", "Session limit", "hourglass-linear"],
    ["agent_error", "Agent error", "danger-triangle-linear"],
    ["api_error", "API error", "danger-triangle-linear"],
    ["api_error_overloaded", "API overloaded", "cloud-linear"],
];
export const agents: Record<string, string> = {"": "All", claude: "Claude Code", codex: "Codex", opencode: "OpenCode", cursor: "Cursor CLI", gemini: "Gemini CLI", antigravity: "Antigravity", pi: "Pi", qoder: "Qoder"};
export const agentIcons: Record<string, IconName> = {"": "boxicons-grid-circle", claude: "claude-code-logo", codex: "codex-logo", opencode: "opencode-logo", cursor: "cursor-logo", gemini: "gemini-cli-logo", antigravity: "antigravity-logo", pi: "pi-logo", qoder: "qoder-logo"};
// Agents that only report events: their tabs are drawn and saved by cues.ts.
const observed = (a: string | null) => a === "opencode" || a === "cursor" || a === "gemini" || a === "antigravity";
// Observers with a sounds tab: they have no engine, so any engine plays for them and none sends their test.
const engineless = (a: string | null) => a === "pi" || a === "qoder";

let agent: string | null = null; // read from storage on the first refresh
let view: View | null = null, list: SoundInfo[] = [], loadError = "";
let notice: {html: string; bad?: boolean} | null = null;
let open = "", playing = "", sent = "";
let silent = false; // macOS alert volume is 0; read on open, on every check and on window focus, never polled
// The notes the Notes toggle acts on, as last drawn: [key, text], with "" for one not drawn on this tab.
let notes: [string, string][] = [];
const reasonKey = (a: string) => `sounds-reason-closed:${a}`; // why an agent's tab has no settings; cuerows.ts names it too
type Draft = {status: string; value: string; scope: string};
// Titles being typed, not saved yet, by scope and event. Each stays until its own save succeeds.
const drafts = new Map<string, Draft>();
const key = (scope: string, status: string) => `${scope}/${status}`;
// Titles left unsaved by the last run. Shown only in a notice; only its Save and Discard act on them.
let recovered: Draft[] = [];
let behind = false; // the settings on hand were read before an observer tab, so they wait to be read again
let jobs = 0; // saves queued or running
// A volume not saved yet, shown instead of the stored one so the slider never jumps back.
let volume: {value: number; scope: string} | null = null;
const volumeSave = debounce(400); // a burst of arrow presses writes once
export const flush = () => volumeSave.flush();
// A conflict reload starts a new screen; saves made on an older one are dropped, since
// the user made them without seeing the outside edit.
let screen = 0;

export {box, esc};
// Both root placeholders name the same folder, and Windows defaults use backslashes.
// Windows paths ignore case; elsewhere case is significant.
const win = navigator.userAgent.includes("Windows");
const same = (s: string) => {
    const p = s.replace("${CLAUDE_PLUGIN_ROOT}", "${AGENT_NOTIFICATIONS_ROOT}").replaceAll("\\", "/");
    return win ? p.toLowerCase() : p;
};
const set = (Status: string, Field: string, Value: string | boolean | number): Change => ({Status, Field, Value, Inherit: false});
// No Value at all: Save never receives a null.
const inherit = (Status: string, Field: string) => ({Status, Field, Inherit: true}) as Change;

// Loads and saves run one at a time, so each save carries the revision the one before returned.
const enqueue = (ctx: Ctx, job: () => Promise<void>) => cues.enqueue(ctx, job, n => { notice = n; });

async function load(ctx: Ctx) {
    // An observer tab has no sounds: the shared settings are read, so a queued save keeps their revision current.
    const scope = observed(agent) ? "" : agent!;
    try {
        [view, list] = await Promise.all([App.Load(scope), App.SoundList(scope).then(l => l ?? [])]);
        loadError = "";
        if (scope !== "pi") ctx.path = view.Path; // Preferences names the shared file, not Pi's own
    } catch (e) {
        view = null;
        loadError = message(e);
    }
    if (scope === agent) behind = false;
}

// Marks storage while a change is unsaved, so the next start can say if the window closed first.
const mark = (ctx: Ctx) => ctx.remember("unsaved", jobs || volume ? "1" : "");

// Both kept in storage: Wails closes the window without waiting for the page.
const keepDrafts = (ctx: Ctx) => ctx.remember("draft", drafts.size ? JSON.stringify(Array.from(drafts.values())) : "");
const keepRecovered = (ctx: Ctx) => ctx.remember("recovered", recovered.length ? JSON.stringify(recovered) : "");

// On start, titles typed before the window closed join the recovered ones, and other changes
// that may not have reached the file are reported.
function recover(ctx: Ctx) {
    const read = (k: string): Draft[] => {
        try { return [].concat(JSON.parse(ctx.remember(k) || "[]")); } catch { return []; }
    };
    recovered = [...read("recovered"), ...read("draft")].filter(d => d?.value?.trim());
    keepRecovered(ctx);
    ctx.remember("draft", "");
    if (ctx.remember("unsaved") === "1") notice = {html: "Changes made just before the window closed may not have been saved. Check the settings below.", bad: true};
    ctx.remember("unsaved", "");
}

const eventName = (status: string) => events.find(([s]) => s === status)?.[1] ?? status;
const recoveredBoxes = () => recovered.map((d, i) => box(`A title you typed for ${esc(eventName(d.status))} on the ${esc(agents[d.scope] ?? d.scope)} tab was not saved: “${esc(d.value)}”.
    <button class="linkbtn" data-act="recovered-save" data-i="${i}">Save</button> · <button class="linkbtn" data-act="recovered-discard" data-i="${i}">Discard</button>`)).join("");

function dropRecovered(ctx: Ctx, d: Draft) {
    recovered = recovered.filter(x => x !== d);
    keepRecovered(ctx);
}

function choose(a: string) {
    behind ||= observed(agent) && !observed(a);
    agent = a;
}

const listed = (ctx: Ctx) => ctx.observers?.find(o => o.Agent === agent);
const observer = (ctx: Ctx) => observed(agent) ? listed(ctx) : undefined; // the tabs cues.ts draws

function showTab(ctx: Ctx, a: string) {
    volumeSave.flush(); // a volume burst belongs to the tab it was made on
    const redraw = observed(agent) || observed(a); // neither kind of screen may linger under the other's tab
    choose(a);
    ctx.remember("agent", a);
    open = "";
    const seen = observer(ctx);
    if (seen) cues.open(ctx, seen);
    else enqueue(ctx, () => load(ctx));
    if (redraw) ctx.render();
}

// scope is the agent scope of the controls the user acted on, so a queued save
// never follows a tab switch into another scope of the file. made is the screen the
// user acted on; after(saved) runs once the save is done, whether or not it was made.
function save(ctx: Ctx, scope: string, changes: Change[], made = screen, after?: (saved: boolean) => void) {
    volumeSave.flush(); // a pending volume goes first, in the order the user made the changes
    jobs++;
    mark(ctx);
    enqueue(ctx, async () => {
        let saved = false;
        try {
            if (made !== screen) return; // the conflict notice says it was dropped
            if (!view) return void (notice = {html: "A change was not saved because the settings could not be loaded. Make it again once they load.", bad: true});
            const result = await App.Save(scope, view.Revision, changes);
            if (scope === agent) view = result;
            else await load(ctx); // the tab changed meanwhile: show the current one
            saved = true;
        } catch (e) {
            const text = message(e);
            if (!mustReload(text)) return void (notice = {html: text, bad: true});
            await load(ctx); // never retried: the file is shown as it is now
            // Only now, with the reloaded settings about to be drawn, does the new screen start:
            // anything the user did while it loaded was done on the old one.
            screen++;
            drafts.clear();
            keepDrafts(ctx);
            volumeSave.cancel();
            volume = null;
            notice = reloadNotice(text, !loadError);
        } finally {
            jobs--;
            after?.(saved); // after view is updated, so anything it draws shows the saved settings
            mark(ctx);
        }
    });
}

async function play(ctx: Ctx, scope: string, status: string, sound: string) {
    playing = status;
    ctx.render();
    try {
        await App.Play(scope, sound, view!.Volume);
    } catch (e) {
        notice = {html: message(e), bad: true};
    }
    playing = "";
    ctx.render();
}

/** Called when the engines have been (re)checked. */
export function refresh(ctx: Ctx) {
    if (agent === null) recover(ctx);
    agent ??= ctx.remember("agent") ?? "";
    if (!tabs(ctx).includes(agent)) choose("");
    const seen = observer(ctx);
    if (seen) cues.open(ctx, seen);
    enqueue(ctx, () => load(ctx));
    recheck(ctx);
}

/** Reads macOS alert volume again, also when the window regains focus. Draws only on a change: a draw replaces
 *  all of main, and a read must not disturb what is being edited. A failed read is unknown, which shows nothing. */
let reading: Promise<void> | null = null; // one osascript at a time, however many focus events arrive
export function recheck(ctx: Ctx) {
    reading ??= readSilent().then(s => {
        if (s === silent) return;
        silent = s;
        ctx.render();
    }).finally(() => { reading = null; });
}

// An agent gets a tab once its engine is installed, an observer once it is registered.
const tabs = (ctx: Ctx): string[] => ["", ...(ctx.installs ?? []).filter(i => i.State !== State.Absent).map(i => i.Agent),
    ...(ctx.observers ?? []).map(o => o.Agent)];
// The installs the controls act on: the agent's own, or for all agents every one.
const scoped = (ctx: Ctx) => (ctx.installs ?? []).filter(i => !agent || engineless(agent) || i.Agent === agent);

// "Only <agent> · Use default" under a control the agent tab overrides; attrs say what to inherit.
// what names the value, where one control holds two overrides.
function only(over: boolean | undefined, attrs: string, what = "") {
    return agent && over ? `<span class="note">Only ${agents[agent]}${what && `: ${what}`} · <button class="linkbtn" ${attrs}>Use default</button></span>` : "";
}
const toggle = (checked: boolean, act: string, label: string) =>
    `<input type="checkbox" switch class="toggle" ${checked ? "checked" : ""} data-act="${act}" ${label}>`;

const groupNames: Record<string, string> = {builtin: "Included", system: "System"};
const packNames: Record<string, string> = {"akx-notifications": "Chimes", "kenney-interface-sounds": "Interface", "uisfx-minimal": "Minimal"};

type Event = NonNullable<View["Events"]>[number];

function options(ev: Event) {
    const current = same(ev.Sound), groups: Record<string, string> = {};
    let known = false;
    for (const s of list) {
        // A pack sound is listed under its pack's heading, so its name needs no "(pack)" suffix.
        const pack = packOf(s.path);
        const group = pack ? packNames[pack] ?? pack : groupNames[s.source] ?? "Other";
        const name = pack ? s.name.replace(` (${pack})`, "") : s.name;
        const selected = !ev.SoundMissing && same(s.path) === current;
        known ||= selected;
        groups[group] = (groups[group] ?? "") + `<option value="${esc(s.path)}" ${selected ? "selected" : ""}>${esc(name)}</option>`;
    }
    // A bundled sound kept while no engine folder lists it: named, not passed off as the user's file.
    const bundled = bundledName(ev.Sound);
    const mine = known || ev.SoundMissing ? "" : `<optgroup label="${bundled ? "Needs the engine" : "Your files"}"><option value="${esc(ev.Sound)}" selected>${esc(bundled ?? (ev.Sound.split(/[\\/]/).pop() || "None"))}</option></optgroup>`;
    return (ev.SoundMissing ? `<option value="" selected>File missing</option>` : "")
        + Object.entries(groups).sort(([a], [b]) => Number(a === "System") - Number(b === "System"))
            .map(([g, o]) => `<optgroup label="${esc(g)}">${o}</optgroup>`).join("")
        + mine + `<option value="__file">Choose file…</option>`;
}

function row(ev: Event, label: string, glyph: IconName, canPlay: boolean, canTest: boolean) {
    const status = ev.Status, isOpen = open === status;
    const typed = drafts.get(key(view!.Agent, status));
    let playTitle = canPlay ? "Play sound" : "Play needs the engine";
    if (ev.SoundMissing) playTitle = "Sound file is missing";
    const tests = !engineless(agent), more = `${tests ? "Title and test" : "Title"} for ${label}`;
    // Dimmed when it cannot notify: its own switch or the desktop master switch is off.
    return `<li data-key="${status}" class="${playing === status ? "playing" : ""}"><div class="row ${ev.Enabled && view!.DesktopEnabled ? "" : "off-row"}">
        ${icon(glyph)}
        <span><span class="name" title="${label}">${label}</span>${only(ev.Overridden, `data-act="default"`)}
          ${ev.SoundMissing ? `<span class="note bad" translate="no">File missing: ${esc(ev.Sound)}</span>` : ""}</span>
        <span class="select"><select data-act="sound" aria-label="Sound for ${label}" ${ev.SoundMissing ? `class="missing"` : ""}>${options(ev)}</select>${icon("alt-arrow-down-linear")}</span>
        <button class="iconbtn play" data-act="play" aria-label="Play ${label} sound" title="${playTitle}" ${canPlay && !ev.SoundMissing ? "" : "disabled"}>${icon("play-linear")}</button>
        <button class="iconbtn" data-act="more" aria-label="${more}" title="${tests ? "Title and test" : more}" aria-expanded="${isOpen}">${icon("menu-dots-bold")}</button>
        ${toggle(ev.Enabled, "enabled", `aria-label="${label} notifications"`)}
      </div>
      <div class="extra" ${isOpen ? "" : "hidden"}><input type="text" data-act="title" aria-label="Title for ${label}" value="${esc(typed ? typed.value : ev.Title)}">
        ${tests ? `<button class="btn" data-act="test" ${canTest ? "" : "disabled"}>Send test</button>` : ""}${sent === status ? `<span class="small subtle" role="status">Test sent</span>` : ""}</div></li>`;
}

// Why Play or Send test is off, if either is, from the state of the installs in scope.
function limitText(installs: Install[], canPlay: boolean, canTest: boolean, observers: boolean): string {
    // An observer agent (Cursor, Gemini CLI, Antigravity, OpenCode) is set up, but cannot play these sounds.
    if (!canPlay && installs.some(i => i.State === State.NotDownloaded)) return "Play and Send test need the engine, and the Codex plugin is installed without it. You can still edit sounds.";
    if (!canPlay && observers) return "Play and Send test need the Claude Code or Codex engine, which isn't installed. You can still edit sounds. Set up Claude Code or Codex in Preferences > Agents.";
    if (!canPlay) return "No engine found. You can still edit sounds. Set up Claude Code or Codex in Preferences > Agents to play sounds and send tests.";
    if (canTest) return "";
    if (installs.some(i => i.State === State.NoHelper)) return "Sounds can be edited and played. Send test needs the notification helper, which isn't installed yet.";
    if (agent) return `${agents[agent]} runs an older engine that predates Send test. You can edit and play sounds. Send test needs the Agent Chime build.`;
    return "No engine has the Agent Chime build. You can edit and play sounds. Send test needs it.";
}

const volumeText = (level: number) => level ? `${level}%` : "Sound off"; // 0% turns sound off
// The icon that leads a master control is a button that turns it off or on.
const lead = (act: string, text: string, glyph: IconName, attrs = `title="${text}"`) => `<button class="iconbtn" data-act="${act}" aria-label="${text}" ${attrs}>${icon(glyph)}</button>`;
// The speaker mutes or unmutes what the slider shows, which may be a volume not saved yet.
const speaker = (on: boolean) => lead("mute", on ? "Mute sound" : "Unmute sound", on ? "volume-loud-linear" : "volume-cross-linear");
// The bell's help is its popover on hover; without popover it is the title, so sighted users still get it.
const bell = (on: boolean) => lead("bell", on ? "Turn notifications off" : "Turn notifications on", on ? "bell-linear" : "bell-off-linear",
    `aria-describedby="notify-help"${popovers ? "" : ` title="${helpText.replaceAll(" <br>", "&#10;")}"`}`);

// What turning each off does, under the bell on hover and keyboard focus. Manual, so a click on the bell still turns
// Notifications off and on. Web views without popover (Safari before 17) keep it hidden, for screen readers only.
const helpText = "Notifications off: no desktop banner and no sound. <br>Sound muted: the banner still appears, without its sound. <br>Webhooks are not affected by either.";
const popovers = "popover" in (globalThis.HTMLElement?.prototype ?? {});
const notifyHelp = () => popovers ? `<span id="notify-help" class="pop small" popover="manual">${helpText}</span>` : `<span id="notify-help" hidden>${helpText}</span>`;
let helpTimer: ReturnType<typeof setTimeout> | undefined;
function showHelp(bellBtn: Element) {
    // A render during the hover delay replaced the bell: place the popover under the new one, never at 0,0.
    if (!bellBtn.isConnected) bellBtn = document.querySelector('[data-act="bell"]') ?? bellBtn;
    const pop = document.getElementById("notify-help");
    if (!pop || !bellBtn.isConnected || pop.matches(":popover-open")) return;
    const at = bellBtn.getBoundingClientRect();
    pop.style.top = `${at.bottom + 6}px`;
    pop.style.left = `${at.left}px`;
    pop.showPopover();
}
function hideHelp() {
    clearTimeout(helpTimer);
    const pop = document.getElementById("notify-help");
    if (pop?.matches(":popover-open")) pop.hidePopover();
}
if (popovers) { // once, on document: every render replaces the bell
    const bellOf = (e: UIEvent) => (e.target as Element).closest?.('[data-act="bell"]');
    const crossing = (e: PointerEvent) => { const b = bellOf(e); return b && !b.contains(e.relatedTarget as Node | null) ? b : null; };
    document.addEventListener("pointerover", e => {
        const b = crossing(e);
        if (!b) return;
        clearTimeout(helpTimer);
        helpTimer = setTimeout(() => showHelp(b), 400); // a pointer passing over does not open it
    });
    document.addEventListener("pointerout", e => crossing(e) && hideHelp());
    document.addEventListener("focusin", e => { const b = bellOf(e); if (b?.matches(":focus-visible")) showHelp(b); });
    document.addEventListener("focusout", e => bellOf(e) && hideHelp());
    document.addEventListener("keydown", e => e.key === "Escape" && hideHelp());
    document.addEventListener("pointerdown", hideHelp); // a click anywhere, the bell's own included
}

// One banner line: the agents' icons (named for screen readers), then what they share.
const noteLine = (n: {agents: string[]; text: string}) => `<span class="line">${n.agents.map(a =>
    `<span role="img" aria-label="${agents[a]}" title="${agents[a]}">${icon(agentIcons[a])}</span>`).join('<span class="sr">, </span>')}<span class="sr">: </span>${n.text}</span>`;

/** The agent tabs of a page heading, as radios named `name`; Routing uses it too. */
export const agentSeg = (list: string[], current: string | null, name: string, legend = "Agent", attrs = "") => // over six labelled tabs do not fit the default window: icons only, names in aria-label and title
    `<fieldset class="seg agents${list.length > 6 ? " icons" : ""}"${attrs}><legend>${legend}</legend>${list.map(a =>
        `<label title="${agents[a]}"><input type="radio" name="${name}" value="${a}" ${a === current ? "checked" : ""} aria-label="${agents[a]}">${icon(agentIcons[a])}<span>${agents[a]}</span></label>`).join("")}</fieldset>`;

export function render(ctx: Ctx): string {
    const seg = ctx.installs ? agentSeg(tabs(ctx), agent, "agent") : "";
    // With a note to show, a toggle by the heading shows or hides the notes; it brings back a closed one.
    const head = (btn = "") => `<div class="head">${btn ? `<div class="lbl"><h1>Sounds</h1>${btn}</div>` : "<h1>Sounds</h1>"}${seg}</div>`;
    if (!ctx.installs) return head() + `<p class="subtle" role="status">Looking for installed engines…</p>`;
    const seen = observer(ctx);
    const warn = silent ? silentNotice(ctx) : "";
    if (seen) return head() + (notice ? box(notice.html, notice.bad) : "") + (warn && `<div aria-live="polite">${warn}</div>`) + cues.render(seen, ctx);
    const found = listed(ctx); // by now only a Pi or Qoder tab can still match an observer
    if (found && found.State !== ObserverState.ObserverManaged) return head() + (closed(ctx, reasonKey(found.Agent)) ? "" : box(esc(found.Reason), false, [reasonKey(found.Agent), `${agents[found.Agent]} setup note`]));
    const loading = head() + `<p class="subtle" role="status">Loading settings…</p>`;
    if (behind) return loading;
    if (loadError) return head() + recoveredBoxes() + (notice ? box(notice.html, notice.bad) : "") + box(loadError, true) + `<button class="btn" data-act="reload">${icon("refresh-linear")}Try again</button>`;
    if (!view) return loading;

    const installs = scoped(ctx);
    const canPlay = installs.some(i => i.State !== State.Absent && i.State !== State.NotDownloaded), canTest = installs.some(i => i.State === State.Ready);
    const limit = limitText(installs, canPlay, canTest || engineless(agent), !!ctx.observers?.length); // an absent Send test is no limit
    const o = view.DesktopOverridden ?? {};
    const level = Math.round(shownLevel() * 100);
    const byStatus = new Map((view.Events ?? []).map(e => [e.Status, e]));
    const lines = agent ? [] : allNotes(ctx.observers ?? []);
    // Set here for click(), which acts on the notes as last drawn. The engine note differs per tab, so each tab closes its own.
    notes = [[`sounds-limit-closed:${agent ?? ""}`, limit], ["sounds-notes-closed", lines.length ? "lines" : ""]];
    const [limitNote, linesNote] = notes.map(([k, text]) => !!text && !closed(ctx, k));
    const shown = limitNote || linesNote;
    const notesBtn = notes.some(n => n[1]) ? `<button class="iconbtn" data-act="notes" aria-label="Notes" aria-pressed="${shown}" title="${shown ? "Hide notes" : "Show notes"}">${icon("info-circle-linear")}</button>` : "";
    const others = agent ? "" : (ctx.observersError ? box(`Agent Chime could not check which other agents are set up: ${esc(ctx.observersError.replace(/\.$/, ""))}.`, true) : "") // a failed load: never closes
        + (linesNote ? box(lines.map(noteLine).join(""), false, [notes[1][0], "other agents note"]) : "");
    return head(notesBtn) + `<div aria-live="polite">${recoveredBoxes()}${notice ? box(notice.html, notice.bad) : ""}${limitNote ? box(limit, false, [notes[0][0], "engine note"]) : ""}${warn}</div>${others}
      <div class="master">
        <div class="mc">${bell(view.DesktopEnabled)}${notifyHelp()}<span class="ctl"><label for="m-enabled">Notifications</label>${only(o.enabled, `data-act="inherit" data-field="enabled"`)}</span>${toggle(view.DesktopEnabled, "notify", `id="m-enabled"`)}</div>
        <div class="mc">${speaker(level > 0)}<span class="ctl"><label for="vol">Sound</label>${only(o.sound, `data-act="inherit" data-field="sound"`, view.SoundEnabled ? "sound on" : "muted")}${only(o.volume, `data-act="inherit" data-field="volume"`, `volume ${Math.round(view.Volume * 100)}%`)}</span>
          <span class="level"><input type="range" id="vol" data-act="volume" min="0" max="100" value="${level}" aria-valuetext="${volumeText(level)}"><output for="vol">${volumeText(level)}</output></span></div>
      </div>
      <div class="group"><div class="cols small subtle" aria-hidden="true"><span>Event</span><span>Sound</span><span>On</span></div>
      <ul class="rows">${events.filter(([s]) => byStatus.has(s)).map(([s, label, glyph]) => row(byStatus.get(s)!, label, glyph, canPlay, canTest)).join("")}</ul></div>`;
}

// The scope of the controls on screen: after a tab switch the old rows stay until the new tab loads.
const shownScope = () => view?.Agent ?? agent!;
// The level the slider shows, 0 to 1: a volume not saved yet, else 0 while muted.
const shownLevel = () => (volume?.scope === shownScope() ? volume.value : null) ?? (view?.SoundEnabled ? view.Volume : 0);

export function click(ctx: Ctx, b: HTMLButtonElement) {
    // The close button goes away: focus goes to the first master control while one can take it, else to the agent tab,
    // never to another close button. A read-only observer tab disables its switches; a reason-only tab has none.
    const seen = observer(ctx);
    if (closeWarning(ctx, b, (seen ? cues.editable(seen) : !behind && !loadError && !!view) ? ".master input:enabled" : 'input[name="agent"]:checked')) return;
    // A note's close button goes away, so focus moves on: to the Notes toggle for the notes it brings back, else to the
    // agent tab, as the master controls are absent or disabled beside those notes. A notice stays.
    if (b.dataset.act === "close-note") {
        const note = b.dataset.note ?? "";
        return closeNote(ctx, note, notes.some(([k]) => k === note) ? `[data-act="notes"]` : 'input[name="agent"]:checked');
    }
    if (b.dataset.act === soundAct) return void App.OpenSoundSettings().catch(e => { notice = {html: message(e), bad: true}; ctx.render(); });
    if (observed(agent)) {
        notice = null;
        return cues.click(ctx, b);
    }
    const scope = shownScope();
    if (b.dataset.act === "notes") { // no action on the settings: a notice stays. Only this tab's notes.
        const shown = notes.some(([k, text]) => text && !closed(ctx, k));
        return closeNote(ctx, notes.filter(n => n[1]).map(n => n[0]), `[data-act="notes"]`, !shown);
    }
    notice = null; // a notice stays until the user's next action
    const status = b.closest<HTMLElement>("[data-key]")?.dataset.key ?? "";
    const ev = view?.Events?.find(e => e.Status === status);
    switch (b.dataset.act) {
        case "play":
            if (ev) void play(ctx, scope, status, ev.Sound);
            break;
        case "more":
            open = open === status ? "" : status;
            sent = "";
            ctx.render();
            break;
        case "default":
            save(ctx, scope, ["sound", "title", "enabled"].map(f => inherit(status, f)));
            break;
        case "inherit":
            save(ctx, scope, [inherit("", b.dataset.field!)]);
            break;
        case "bell": // the Notifications switch, from its icon
            if (view) save(ctx, scope, [set("", "enabled", !view.DesktopEnabled)]);
            break;
        case "mute": // unmuting restores the stored volume: a slider at 0 saves sound off, never volume 0 (settings.Save)
            if (view) save(ctx, scope, [set("", "sound", !shownLevel())]);
            break;
        case "test":
            sent = "";
            App.SendTest(scope, status).then(() => { sent = status; }, e => { notice = {html: message(e), bad: true}; }).finally(() => ctx.render());
            break;
        case "reload":
            enqueue(ctx, () => load(ctx));
            break;
        case "recovered-save": { // into exactly the scope it was typed in, on its own tab
            const d = recovered[Number(b.dataset.i)];
            if (!d) break;
            if (d.scope !== shownScope()) showTab(ctx, d.scope);
            save(ctx, d.scope, [set(d.status, "title", d.value)], screen, saved => saved && dropRecovered(ctx, d));
            break;
        }
        case "recovered-discard":
            dropRecovered(ctx, recovered[Number(b.dataset.i)]);
            ctx.render();
            break;
    }
}

/** type is the DOM event: "change", "input" (title and volume), or "focusout" and "keydown" (Enter only), which only the title uses. */
export async function change(ctx: Ctx, t: HTMLInputElement, type: string) {
    if (observed(agent) && t.name !== "agent") {
        if (type === "change") notice = null;
        return cues.change(ctx, t, type);
    }
    const scope = shownScope();
    const status = t.closest<HTMLElement>("[data-key]")?.dataset.key ?? "";
    const ev = view?.Events?.find(e => e.Status === status);
    if (type === "input" && t.dataset.act === "volume") { // in place: a render would replace the slider mid-drag
        const text = volumeText(Number(t.value));
        t.setAttribute("aria-valuetext", text);
        t.nextElementSibling!.textContent = text;
        t.closest(".mc")!.querySelector('[data-act="mute"]')!.outerHTML = speaker(t.value !== "0");
        return;
    }
    if (type !== "change" && t.dataset.act !== "title") return;
    if (type === "input") {
        drafts.set(key(scope, status), {status, value: t.value, scope});
        return keepDrafts(ctx);
    }
    if (type === "change" || type === "keydown") notice = null; // a notice stays until the user's next action
    if (t.name === "agent") return showTab(ctx, t.value);
    switch (t.dataset.act) {
        case "enabled":
            return save(ctx, scope, [set(status, "enabled", t.checked)]);
        case "notify":
            return save(ctx, scope, [set("", "enabled", t.checked)]);
        case "volume": {
            const v = volume = {value: Number(t.value) / 100, scope}, made = screen;
            mark(ctx); // the label already follows the slider: "input" set it in place
            return volumeSave.push(() => save(ctx, scope, [set("", "volume", v.value)], made, () => {
                if (volume === v) volume = null; // no newer press: show the stored volume again
            }));
        }
        case "title": {
            // Committed by change, Enter or, after a re-render replaced the field, by focusout,
            // into the scope it was typed in. The text stays until the save succeeds.
            const k = key(scope, status), d = drafts.get(k);
            if (!d) return;
            if (!ev || !d.value.trim() || d.value === ev.Title) { // a blank title is not saved
                drafts.delete(k);
                keepDrafts(ctx);
                return ctx.render();
            }
            return save(ctx, scope, [set(status, "title", d.value)], screen, saved => {
                if (!saved || drafts.get(k) !== d) return; // failed, or typed on meanwhile: keep the text
                drafts.delete(k);
                keepDrafts(ctx);
            });
        }
        case "sound": {
            let sound = t.value;
            const made = screen; // the screen the user chose on, not the one when the dialog returns
            if (sound === "__file") {
                sound = await App.ChooseSoundFile().catch(e => { notice = {html: message(e), bad: true}; return ""; });
                if (!sound) return ctx.render(); // cancelled: the menu shows the stored sound again
            }
            if (sound) save(ctx, scope, [set(status, "sound", sound)], made, saved => saved && void play(ctx, scope, status, sound));
        }
    }
}
