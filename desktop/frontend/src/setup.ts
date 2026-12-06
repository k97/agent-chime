import {Browser, Clipboard} from "@wailsio/runtime";
import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import {ObserverState, State, type Install, type Observer} from "../bindings/github.com/777genius/agent-notifications/desktop/engine/models";
import {icon} from "./icons";
import {box, esc} from "./sounds";
import {repo, version} from "./about";
import type {Ctx} from "./main";
import * as picker from "./picker";

const names: Record<string, string> = {claude: "Claude Code", codex: "Codex", opencode: "OpenCode", cursor: "Cursor CLI", gemini: "Gemini CLI", pi: "Pi", qoder: "Qoder"};
const states: Record<string, [build: string, text: string, label: string, ok: boolean]> = {
    [State.Ready]: ["Agent Chime build", "Play and Send test work.", "Ready", true],
    [State.NoHelper]: ["Agent Chime build", "Sounds can be edited and played. Send test needs the notification helper, which isn't installed yet.", "Limited", false],
    [State.Original]: ["Older engine", "This engine predates Send test. Sounds can be edited and played. Send test needs the Agent Chime build.", "Limited", false],
    [State.Absent]: ["Not installed", "Sounds can be edited. Play and Send test need the engine.", "Not found", false],
    [State.NotDownloaded]: ["Codex plugin", "A Codex plugin is installed without its engine, so it may not notify you.", "Limited", false],
};
const mac = navigator.userAgent.includes("Mac");
let failure = "", copied = false, copyReset = 0;
let busy = ""; // the action that is collecting diagnostics

/** Whether Preferences shows the install as Ready. */
const ready = (i: Install) => (states[i.State] ?? states[State.Absent])[3];

const managed = (o: Observer) => o.State === ObserverState.ObserverManaged;

/** The engines in one line, for the sidebar and the banner: icon, words and whether all is well. */
export function engine(installs: Install[] | null, observers: Observer[] | null): {html: string; ok: boolean} {
    if (!installs) return {html: `${icon("refresh-linear")}Checking engines…`, ok: true};
    const found = installs.filter(i => i.State !== State.Absent);
    const present = found.length + (observers?.length ?? 0); // a registered observer is an agent set up too
    const good = found.filter(ready).length + (observers ?? []).filter(managed).length; // the same words as the rows: ready or limited
    if (!present) return {html: `${icon("danger-triangle-linear")}No engine found`, ok: false};
    // Observers alone play no sounds from the Sounds screen, so they are named, not called ready.
    if (!found.length) {
        const set = observers!.map(o => (names[o.Agent] ?? o.Agent) + (managed(o) ? "" : " (limited)"));
        return {html: `${icon("danger-triangle-linear")}Engine: ${esc(set.join(", "))} only`, ok: false};
    }
    if (good === present) return {html: `${icon("check-circle-bold")}Engine: ready`, ok: true};
    return {html: `${icon("danger-triangle-linear")}Engine: ${good ? `${good} ready, ${present - good} limited` : "limited"}`, ok: false};
}

const row = (agent: string, about: string, label: string, ok: boolean) =>
    `<div class="agent"><strong>${names[agent] ?? agent}</strong><span>${about}</span>
      <span class="state ${ok ? "ok" : "limited"}">${icon(ok ? "check-circle-bold" : "danger-triangle-linear")}${label}</span></div>`;

function agent(i: Install) {
    const [build, text, label, ok] = states[i.State] ?? states[State.Absent];
    return row(i.Agent, `${build}<br><span class="subtle">${text}</span>`, label, ok);
}

function observer(o: Observer) {
    const ok = managed(o);
    const about = o.Agent === "pi" || o.Agent === "qoder" ? "Uses the sounds, volume and titles on its Sounds tab." : "Plays only your system's default sound.";
    return row(o.Agent, `<span class="subtle">${ok ? about : esc(o.Reason)}</span>`, ok ? "Ready" : "Limited", ok);
}

// aria-disabled, not disabled: a disabled button would drop keyboard focus while it works.
const setting = (title: string, text: string, act: string, button: string, off = false) =>
    `<div class="frow"><span><span class="name">${title}</span>${text ? `<span class="small subtle">${text}</span>` : ""}</span>
      <button class="btn" data-act="${act}" ${off ? `aria-disabled="true"` : ""}>${button}</button></div>`;

export function render(ctx: Ctx): string {
    const {html, ok} = engine(ctx.installs, ctx.observers);
    let copyLabel = copied ? "Copied" : "Copy";
    if (busy === "copy") copyLabel = "Copying…";
    return `<div class="head"><h1>Preferences</h1><button class="btn cta" data-act="check" ${ctx.checking || picker.busy() ? "disabled" : ""}>${icon("refresh-linear")}${ctx.checking ? "Checking…" : "Check again"}</button></div>
      <div aria-live="polite">${failure ? box(failure, true) : ""}</div>
      <div class="banner ${ok ? "" : "warn"}" id="engine-banner" tabindex="-1"><strong class="status">${html}</strong>
        ${ctx.path ? `<span class="small subtle">Settings file: <span translate="no">${esc(ctx.path)}</span></span>` : ""}</div>
      ${picker.render(ctx, {first: false})}
      <div class="group" aria-busy="${ctx.checking}">${ctx.installs ? ctx.installs.map(agent).join("") : `<p class="frow subtle" role="status">Looking for installed engines…</p>`}
        ${(ctx.observers ?? []).map(observer).join("")}${ctx.observersError ? `<p class="frow subtle">${esc(ctx.observersError)}</p>` : ""}</div>
      <p class="small subtle footnote">Ollama runs models and sends no notifications of its own. An agent started with ollama launch is that agent: set up notifications for it. This combination is not yet verified.</p>
      <h2>System</h2>
      <div class="group">${setting("System notification settings", mac ? "Focus settings apply automatically." : "", "os", `${icon("square-top-down-linear")}Open`)}
        ${setting("Settings file", "Templates, webhook headers, terminal and other settings without a control here.", "file", `${icon("square-top-down-linear")}Open`)}</div>
      <h2>Support</h2>
      <div class="group">
        ${setting("Copy diagnostics", "System, engine and settings details, with recent engine errors", "copy", copyLabel, !!busy)}
        ${setting("Report a bug", "Copies diagnostics, then opens a GitHub issue to paste them into", "bug", busy === "bug" ? "Copying…" : "Report…", !!busy)}
        ${setting("Request a feature", "Suggest a new feature or improvement", "feature", "Request…")}
      </div>`;
}

const issue = (query: Record<string, string>) => Browser.OpenURL(`${repo}/issues/new?${new URLSearchParams(query)}`);

// Go collects the text off the UI thread, so the rest of the app stays usable. It goes to the
// clipboard, never into a link: it is long, and the user should read it before it is public.
async function collect(ctx: Ctx, act: "copy" | "bug", failed: (e: unknown) => void) {
    if (busy) return;
    busy = act;
    copied = false;
    ctx.render();
    let ok = false;
    try {
        await Clipboard.SetText(await App.Diagnostics(navigator.userAgent));
        ok = true;
        if (act === "copy") {
            copied = true;
            clearTimeout(copyReset);
            copyReset = setTimeout(() => { copied = false; ctx.render(); }, 2000);
        }
    } catch (e) {
        failed(e);
    }
    busy = "";
    ctx.render();
    if (act !== "bug") return;
    // The query keys are the field ids in .github/ISSUE_TEMPLATE/bug_report.yml.
    const paste: Record<string, string> = ok ? {diagnostics: "Replace this line by pasting: the diagnostics are on your clipboard."} : {};
    await issue({template: "bug_report.yml", "app-version": version, ...paste}).catch(failed);
}

export function click(ctx: Ctx, b: HTMLButtonElement) {
    failure = "";
    if (b.dataset.act?.startsWith("pk-")) return picker.click(ctx, b);
    const failed = (e: unknown) => { failure = esc(e instanceof Error ? e.message : String(e)); ctx.render(); };
    switch (b.dataset.act) {
        case "check":
            return picker.busy() || ctx.check(); // a reload mid-run would redraw the queued rows from new reads
        case "os":
            return void App.OpenOSSettings().catch(failed);
        case "file":
            return void App.OpenSettingsFile().catch(failed);
        case "copy":
        case "bug":
            return void collect(ctx, b.dataset.act, failed);
        case "feature":
            return void issue({template: "feature_request.yml"}).catch(failed);
    }
}

export const change = picker.change;
