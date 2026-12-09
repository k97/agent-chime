import {Browser, Clipboard} from "@wailsio/runtime";
import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import {ObserverState, State, type Install, type Observer} from "../bindings/github.com/777genius/agent-notifications/desktop/engine/models";
import {icon, type IconName} from "./icons";
import {box, esc} from "./sounds";
import {repo, version} from "./about";
import {usageRow} from "./usagerows";
import type {Ctx} from "./main";
import * as picker from "./picker";
import {closeKey} from "./alertvolume";
import {closeBtn, closed, closeNote} from "./cues";

const names: Record<string, string> = {claude: "Claude Code", codex: "Codex", opencode: "OpenCode", cursor: "Cursor CLI", gemini: "Gemini CLI", antigravity: "Antigravity", pi: "Pi", qoder: "Qoder"};
const mac = navigator.userAgent.includes("Mac");
let failure = "", copied = false, copyReset = 0;
let busy = ""; // the action that is collecting diagnostics
let section = "agents"; // the section shown, kept across redraws, as Routing keeps its own
const bannerKey = "engine-banner-closed";
const sections: [string, string, IconName][] = [["agents", "Agents", "boxicons-grid-circle"], ["general", "General", "settings-linear"], ["help", "Help", "question-circle-linear"]];

const ready = (i: Install) => i.State === State.Ready;

const managed = (o: Observer) => o.State === ObserverState.ObserverManaged;

/** The engines in one line, for the banner: icon, words and whether all is well. */
export function engine(installs: Install[] | null, observers: Observer[] | null): {html: string; ok: boolean} {
    if (!installs) return {html: `${icon("refresh-linear")}Checking engines…`, ok: true};
    const found = installs.filter(i => i.State !== State.Absent);
    const present = found.length + (observers?.length ?? 0); // a registered observer is an agent set up too
    const good = found.filter(ready).length + (observers ?? []).filter(managed).length;
    if (!present) return {html: `${icon("danger-triangle-linear")}No engine found`, ok: false};
    // Observers alone play no sounds from the Sounds screen, so they are named, not called ready.
    if (!found.length) {
        const set = observers!.map(o => (names[o.Agent] ?? o.Agent) + (managed(o) ? "" : " (limited)"));
        return {html: `${icon("danger-triangle-linear")}Engine: ${esc(set.join(", "))} only`, ok: false};
    }
    if (good === present) return {html: `${icon("check-circle-bold")}Engine: ready`, ok: true};
    return {html: `${icon("danger-triangle-linear")}Engine: ${good ? `${good} ready, ${present - good} limited` : "limited"}`, ok: false};
}

// aria-disabled, not disabled: a disabled button would drop keyboard focus while it works.
const setting = (title: string, text: string, act: string, button: string, off = false) =>
    `<div class="frow"><span><span class="name">${title}</span>${text ? `<span class="small subtle">${text}</span>` : ""}</span>
      <button class="btn" data-act="${act}" ${off ? `aria-disabled="true"` : ""}>${button}</button></div>`;

export function render(ctx: Ctx): string {
    const {html, ok} = engine(ctx.installs, ctx.observers);
    let copyLabel = copied ? "Copied" : "Copy";
    if (busy === "copy") copyLabel = "Copying…";
    const bar = `<fieldset class="pills"><legend>Section</legend>${sections.map(([id, label, name]) =>
        `<label><input type="radio" name="prefs-section" value="${id}"${id === section ? " checked" : ""}>${icon(name)}${label}</label>`).join("")}</fieldset>`;
    const body: Record<string, () => string> = {
        // A ready engine needs nothing from the user, so only a warning gets a line. Closed, it stays hidden until the next update.
        agents: () => `${ok || closed(ctx, bannerKey) ? "" : `<div class="banner warn" id="engine-banner" tabindex="-1"><strong class="status">${html}</strong>${closeBtn(bannerKey, "engine status")}</div>`}
      ${picker.render(ctx, {first: false, note: `<p class="small subtle footnote">Ollama runs models and sends no notifications of its own. An agent started with ollama launch is that agent: set up notifications for it. This combination is not yet verified.</p>`})}`,
        general: () => `<h2>System</h2>
      <div class="group">${setting("System notification settings", mac ? "Focus settings apply automatically." : "", "os", `${icon("square-top-down-linear")}Open`)}
        ${setting("Settings file", `Templates, webhook headers, terminal and other settings without a control here.${ctx.path ? `<br><span class="path" translate="no">${esc(ctx.path)}</span>` : ""}`, "file", `${icon("square-top-down-linear")}Open`)}</div>
      <h2>Privacy</h2>
      <div class="group">${usageRow(ctx.usage)}</div>${ctx.canUninstall ? `<h2 class="danger">Danger zone</h2>
      <div class="group danger">${setting("Uninstall Agent Chime", "Removes it from every agent, forgets its settings and moves the app to the Trash.", "uninstall", "Uninstall Agent Chime…")}</div>` : ""}`,
        help: () => `<h2>Support</h2>
      <div class="group">
        ${setting("Copy diagnostics", "System, engine and settings details, with recent engine errors", "copy", copyLabel, !!busy)}
        ${setting("Report a bug", "Copies diagnostics, then opens a GitHub issue to paste them into", "bug", busy === "bug" ? "Copying…" : "Report…", !!busy)}
        ${setting("Request a feature", "Suggest a new feature or improvement", "feature", "Request…")}
      </div>`,
    };
    return `<div class="head"><h1>Preferences</h1><button class="btn cta" data-act="check" ${ctx.checking || picker.busy() ? "disabled" : ""}>${icon("refresh-linear")}${ctx.checking ? "Scanning…" : "Scan agents"}</button></div>
      <div aria-live="polite">${failure ? box(failure, true) : ""}</div>
      ${bar}${body[section]()}`;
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
    // A close is no action: a failure stays. The banner's button goes away: focus goes to the section bar above it.
    if (b.dataset.note === bannerKey) return closeNote(ctx, bannerKey, 'input[name="prefs-section"]:checked');
    if (b.dataset.note === closeKey) return picker.click(ctx, b); // the picker's warning closes there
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
        case "uninstall": // Go asks first; on yes the app quits
            return void App.Uninstall().catch(failed);
        case "feature":
            return void issue({template: "feature_request.yml"}).catch(failed);
    }
}

/** The Preferences switch. */
export async function setUsage(ctx: Ctx, on: boolean) {
    failure = "";
    try {
        await App.SetUsage(on);
    } catch (e) {
        failure = esc(e instanceof Error ? e.message : String(e));
    }
    ctx.usage = await App.Usage();
    ctx.render();
}

export function change(ctx: Ctx, t: HTMLInputElement, type: string) {
    if (t.name === "prefs-section") { // a switch draws again: nothing is read or saved
        if (type === "change" && !picker.busy()) section = t.value; // a setup run (started on Agents) stays in sight
        return type === "change" ? ctx.render() : undefined;
    }
    if (t.dataset.act === "usage") return type === "change" ? void setUsage(ctx, t.checked) : undefined;
    picker.change(ctx, t, type);
}
