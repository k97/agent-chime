import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import type {Actions} from "../bindings/github.com/777genius/agent-notifications/desktop/models";
import iconDark from "./assets/icon-dark.png";
import iconLight from "./assets/icon-light.png";
import {icon, type IconName} from "./icons";
import {esc} from "./esc";
import {closeWarning, readSilent, silentNotice, soundAct} from "./alertvolume";
import type {Ctx} from "./main";

// The agents the app sets up, in the order of a run; then the ones it cannot yet, named on one "can't set these up yet" line.
// Claude Code last: it is the slowest and needs the network, and the first engine setup decides where the shared engine lives.
const supported: [id: string, name: string, logo: IconName][] = [["codex", "Codex", "codex-logo"], ["opencode", "OpenCode", "opencode-logo"], ["gemini", "Gemini CLI", "gemini-cli-logo"], ["antigravity", "Antigravity", "antigravity-logo"], ["claude", "Claude Code", "claude-code-logo"]];
const listed = [...supported].sort((a, b) => a[1].localeCompare(b[1])); // the rows, by name
const soon: [id: string, name: string, logo: IconName][] = [["qoder", "Qoder", "qoder-logo"], ["cursor", "Cursor CLI", "cursor-logo"], ["pi", "Pi", "pi-logo"]];

export const doneKey = "picker-done";
const sentText = "Test notification sent. If you don't see it, check Notifications in System Settings.";
const otherText = "Set up by another installation. Agent Chime leaves it as it is.", notFound = "Not found on this Mac";

// restart: the agent's desktop app was open after its setup, so the row offers Restart; note: what the last Restart said.
type Line = {agent: string; kind: "ok" | "info" | "bad"; text: string; restart?: boolean; note?: {text: string; bad: boolean}};
const rows: Record<string, Actions | string | undefined> = {}; // an Actions, or the error text of the read
const ticks: Record<string, boolean> = {}; // what the user chose; unset means the default
let phase: "ready" | "running" | "results" = "ready", acting = "", current = "", lines: Line[] = []; // acting: the agent being removed; current: being set up
let opened: Record<string, boolean> = {}; // the ticks the picker opened with, for Revert
let testing = false, tested = "", silent = false; // Send test notification after a run: running, what it said, and whether alert volume is 0
let restarting = ""; // the agent whose app a Restart is quitting and opening
/** Starts the ticks over from the defaults, with `to` on top, and takes that as what the picker opened with. */
const reset = (to: Record<string, boolean> = {}) => { for (const k in ticks) delete ticks[k]; Object.assign(ticks, to); opened = {...to}; };

/** A sent test's result is on screen: the only time the alert volume warning can show. */
const resultShown = () => phase === "results" && !testing && tested === sentText;

const name = (agent: string) => [...supported, ...soon].find(r => r[0] === agent)![1];
const found = (agent: string) => { const a = rows[agent]; return typeof a === "object" ? a : null; };
const tickable = (a: Actions | null) => !!a && a.Found && !!a.SetUp && !a.Other;
// Not set up yet, or a newer engine is inside: start ticked. A repair is the user's call.
const ticked = (agent: string) => { const a = found(agent); return tickable(a) && (ticks[agent] ?? (!a!.Remove || a!.SetUp === "update")); };
const loaded = () => supported.some(([id]) => found(id));
const allOther = () => loaded() && supported.every(([id]) => found(id)?.Other);

/** Reads what each agent offers; called with every check. Never rejects. */
export async function load(ctx: Ctx) {
    await Promise.all(supported.map(([id]) => App.Actions(id).then(a => { rows[id] = a; }, e => { rows[id] = e instanceof Error ? e.message : String(e); })));
    ctx.render();
}

/** A Set up or Remove is running: nothing else may read or change the agents. */
export const busy = () => phase === "running";

/** First launch: nothing is set up by Agent Chime yet and the screen was not answered before. */
export const needsFirst = (ctx: Ctx) => loaded() && !supported.some(([id]) => found(id)?.Remove) && ctx.remember(doneKey) !== "1";

function stateLine(agent: string): string {
    const a = rows[agent];
    if (a === undefined) return "Checking…";
    if (typeof a === "string") return a;
    if (phase === "running" && acting === agent) return "Removing…"; // also Claude Code's own setup next to the original's
    if (a.Other) return a.Reason || otherText;
    if (a.Reason) return a.Reason;
    if (!a.Found) return notFound;
    if (phase === "running" && acting === "" && ticked(agent) && !lines.some(l => l.agent === agent)) {
        if (agent !== current) return "Waiting…";
        return agent === "claude" ? "Setting up… This can take a minute." : "Setting up…";
    }
    return a.Remove ? "Set up by Agent Chime" + (a.SetUp === "update" ? ". An update is ready." : "") : "Found on this Mac";
}

function row(id: string, name: string, logo: IconName, first: boolean): string {
    const head = `${icon(logo)}<span><span class="name">${name}</span>`;
    const done = lines.find(l => l.agent === id);
    if (phase === "results" && done) {
        const glyph = {ok: "check-circle-bold", info: "info-circle-linear", bad: "danger-triangle-linear"} as const;
        const note = restarting === id ? `<span class="note">Restarting…</span>`
            : done.note ? `<span class="note${done.note.bad ? " bad" : ""}">${esc(done.note.text)}</span>` : "";
        const restart = done.restart ? `<button class="btn" data-act="pk-restart" data-agent="${id}" aria-label="Restart the ${name} app" ${restarting ? `aria-disabled="true"` : ""}>Restart</button>` : "";
        return `<div class="frow pick" data-key="pk-${id}"><div class="pickl"><span class="lead ${done.kind}">${icon(glyph[done.kind])}</span>${head}<span class="small">${lined(done.text)}</span>${note}</span></div>${restart}</div>`;
    }
    const a = found(id), locked = held(); // after a run the other rows still work: see moveOn
    const notice = a && tickable(a) && a.Notice ? `<span class="small subtle">${esc(a.Notice)}</span>` : "";
    const looked = a && stateLine(id) === notFound ? `<span class="small subtle">Looked in ${esc(a.Folder)}</span>` : "";
    const result = done ? `<span class="note${done.kind === "bad" ? " bad" : ""}">${lined(done.text)}</span>` : ""; // a Remove's, until the next run
    const running = phase === "running" && (acting || current) === id;
    // Go offers Remove next to the original's installation only for Agent Chime's own Claude Code setup.
    const remove = !first && a?.Remove && (!a.Other || id === "claude")
        ? `<button class="btn" data-act="pk-remove" data-agent="${id}" aria-label="Remove Agent Chime's setup from ${name}" ${locked ? `aria-disabled="true"` : ""}>Remove</button>` : "";
    return `<div class="frow pick" data-key="pk-${id}"><label class="pickl"><input type="checkbox" data-act="pk-tick" data-agent="${id}" ${ticked(id) ? "checked" : ""} ${locked || !tickable(a) ? "disabled" : ""}>${head}<span class="small subtle">${esc(stateLine(id))}</span>${looked}${result}${notice}</span></label>
      ${running ? `<progress aria-label="${acting ? "Removing" : "Setting up"} ${name}"></progress>` : ""}${remove}</div>`;
}

/** note: Preferences' own words under the list, above the bar. */
export function render(ctx: Ctx, {first, note = ""}: {first: boolean; note?: string}): string {
    const rowsHtml = listed.map(([id, name, logo]) => row(id, name, logo, first)).join("");
    const other = allOther(), jobs = supported.filter(([id]) => ticked(id));
    const off = phase === "running" ? `aria-disabled="true"` : "";
    const set = `<button class="btn cta" data-act="pk-set" ${phase === "ready" && jobs.length ? "" : off || "disabled"}>${first ? "Set up" : "Apply"}</button>`;
    let meta = "", buttons = `<button class="btn cta" data-act="pk-close">Done</button>`;
    if (phase === "results") {
        if (lines.some(l => l.kind !== "bad")) { // something was set up: offer a test beside Done
            meta = testing ? "Sending…" : esc(tested);
            buttons = `<button class="btn" data-act="pk-test" ${testing ? `aria-disabled="true"` : ""}>Send test notification</button>` + buttons;
        }
    } else if (first) {
        meta = jobs.length ? `${jobs.length} agent${jobs.length === 1 ? "" : "s"} ticked` : "No agents ticked";
        buttons = `<button class="btn" data-act="pk-close" ${off}>${other ? "Continue" : "Not now"}</button>` + set;
    } else {
        // What Apply runs, as Go names it: a tick only ever sets up or updates; Remove is the row's own button.
        const names = (update: boolean) => jobs.filter(([id]) => (found(id)!.SetUp === "update") === update).map(([, name]) => name).join(", ");
        meta = [names(false) && `Set up ${names(false)}`, names(true) && `Update ${names(true)}`].filter(Boolean).join(" · ");
        buttons = `<button class="btn" data-act="pk-revert" ${off}>Revert</button>` + set;
    }
    // In Preferences the bar shows only while Apply has something to do, or for Done after a run.
    // Only with a test that was sent. Announced by its own role: the bar's live region is a span, which cannot hold a
    // <p>, and a live wrapper would be a flex item in main's column, doubling the 16px gap above the bar.
    const warn = resultShown() && silent ? silentNotice(ctx).replace("<p ", '<p role="status" ') : "";
    const bar = warn + (first || phase === "results" || jobs.length ? `<div class="pkbar"><span class="small subtle" aria-live="polite">${meta}</span><span class="pkbtns">${buttons}</span></div>` : "");
    const list = `<div class="group" role="group" aria-label="Agents" aria-live="polite" aria-busy="${phase === "running"}">${rowsHtml}</div>
      <p class="small subtle sub">Agent Chime can't set these up yet: ${soon.map(([, name]) => name).join(", ")}</p>
      ${other ? `<p class="small subtle after">You can still change sounds and delivery in Agent Chime.</p>` : ""}`;
    if (!first) return `<h2>Agents</h2>${list}${note}${bar}`;
    return `<div class="pickwrap"><div class="pickhead"><picture><source media="(prefers-color-scheme: dark)" srcset="${iconDark}"><img src="${iconLight}" alt="" width="44" height="44"></picture>
      <h1>Choose your agents</h1><p class="small subtle">Agent Chime sets up the agents you tick. You can change this later in Preferences.</p></div>${list}</div>${bar}`;
}

// Warnings go on their own line: "\n" here, a <br> where it is shown.
const text = (r: {Message: string; NextStep: string; Warnings: string[] | null}) => [[r.Message, r.NextStep].filter(Boolean).join(" "), ...(r.Warnings ?? [])].filter(Boolean).join("\n");
const lined = (s: string) => esc(s).replace(/\n/g, "<br>");

// One at a time, never in parallel: each job rewrites shared files. A failure moves on to the next.
async function run(ctx: Ctx, jobs: [string, () => ReturnType<typeof App.SetUp>][], removing = false) {
    if (phase === "running") return;
    phase = "running";
    lines = [];
    tested = "";
    ctx.render();
    for (const [agent, job] of jobs) {
        if (!removing) {
            current = agent;
            ctx.render();
        }
        try {
            const r = await job();
            // An open desktop app gets a Restart button in place of the step; a terminal the app cannot restart.
            const restart = !removing && await App.CanRestart(agent).catch(() => false);
            const step = restart ? "If it also runs in a terminal, restart it there." : r.NextStep;
            lines.push({agent, kind: r.Warnings?.length || agent === "codex" && !removing ? "info" : "ok", text: text({...r, NextStep: step}), restart});
        } catch (e) {
            lines.push({agent, kind: "bad", text: `${name(agent)} was not ${removing ? "removed" : "set up"}. ${e instanceof Error ? e.message : String(e)}`});
        }
    }
    reset(removing ? {[acting]: false} : {}); // the next time starts from the defaults; the agent just removed is not set up again unless ticked
    if (removing) { // no Done: read the rows again while locked, so no stale Remove shows, then every row works again
        await load(ctx);
        ctx.focus = `[data-key="pk-${acting}"] [data-act="pk-tick"]`;
    } else ctx.focus = '[data-act="pk-close"]';
    phase = removing ? "ready" : "results";
    acting = current = "";
    ctx.render();
    ctx.check(); // setup changes what each agent offers: read it again
}

/** On window focus: reads alert volume again while its warning can show, and draws only on a change. */
export function recheck(ctx: Ctx) {
    if (!resultShown()) return;
    void readSilent().then(s => {
        if (!resultShown() || s === silent) return; // a test started meanwhile reads its own
        silent = s;
        ctx.render();
    });
}

export function click(ctx: Ctx, b: HTMLButtonElement) {
    if (closeWarning(ctx, b, '[data-act="pk-test"]')) return; // Send test: the close button is gone
    const agent = b.dataset.agent ?? "";
    switch (b.dataset.act) {
        case "pk-set":
            const jobs = supported.filter(([id]) => ticked(id)).map(([id]): [string, () => ReturnType<typeof App.SetUp>] => [id, () => App.SetUp(id)]);
            if (phase !== "ready" || !jobs.length) return;
            ctx.remember(doneKey, "1");
            return void run(ctx, jobs);
        case "pk-remove":
            if (held() || !found(agent)?.Remove || found(agent)?.Other && agent !== "claude") return;
            moveOn();
            acting = agent;
            return void run(ctx, [[agent, () => App.Remove(agent)]], true);
        case "pk-revert": // back to the ticks the picker opened with
            if (phase !== "ready") return;
            reset(opened);
            ctx.focus = '[data-act="pk-tick"]:enabled'; // the bar and its button may go away
            return ctx.render();
        case "pk-test":
            if (phase !== "results" || testing) return;
            testing = true;
            silent = false;
            ctx.render();
            return void App.SendSetupTest().then(async () => { tested = sentText; silent = await readSilent(); }, e => { tested = e instanceof Error ? e.message : String(e); })
                .finally(() => { testing = false; ctx.render(); });
        case soundAct:
            return void App.OpenSoundSettings().catch(e => { tested = e instanceof Error ? e.message : String(e); ctx.render(); });
        case "pk-restart": { // Go asks first, quits the app the normal way and opens it again
            const line = lines.find(l => l.agent === agent && l.restart);
            if (phase !== "results" || !line || restarting) return;
            restarting = agent;
            ctx.render();
            return void App.Restart(agent).then(said => { if (said) line.note = {text: said, bad: false}; }, e => { line.note = {text: e instanceof Error ? e.message : String(e), bad: true}; })
                .finally(() => { restarting = ""; ctx.render(); });
        }
        case "pk-close":
            if (phase === "running") return;
            ctx.remember(doneKey, "1");
            phase = "ready";
            lines = [];
            reset(); // a first-launch tick does not carry into Preferences
            ctx.first = false;
            return ctx.render();
    }
}

/** A run, test or Restart in progress: rows wait for it. */
const held = () => phase === "running" || testing || restarting !== "";
/** A tick or Remove after a run leaves its results, as Done would, instead of a row that ignores the click. */
function moveOn() {
    if (phase !== "results") return;
    phase = "ready";
    lines = [];
}

export function change(ctx: Ctx, t: HTMLInputElement, type: string) {
    if (type !== "change" || t.dataset.act !== "pk-tick" || held()) return;
    moveOn();
    ticks[t.dataset.agent!] = t.checked;
    ctx.render();
}
