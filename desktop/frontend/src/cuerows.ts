// The switches-only screen of an agent that plays just the system's default sound.
// No imports, so node can run checks/cues.check.ts; esc therefore repeats the one in sounds.ts.

export type CueView = {Agent: string; Path: string; Revision: string; DesktopEnabled: boolean; SystemSound: boolean;
    DesktopOverridden: boolean; SoundOverridden: boolean; ReadOnly: string;
    Events: {Status: string; Enabled: boolean; Overridden: boolean}[] | null};
export type Seen = {Agent: string; State: string; Reason: string; SharedFile: boolean};
type Lead = "bell-linear" | "bell-off-linear" | "volume-loud-linear" | "volume-cross-linear"; // icons.ts names

const agents: Record<string, [name: string, guide: string]> = {
    opencode: ["OpenCode", "docs/opencode-notifications.md"],
    cursor: ["Cursor CLI", "docs/cursor-notifications.md"],
    gemini: ["Gemini CLI", "docs/gemini-notifications.md"],
    antigravity: ["Antigravity", "desktop/README.md#antigravity"],
};
const docs = "https://github.com/k97/agent-chime/blob/HEAD/"; // guide paths are from the repository root; opened in the browser by cues.ts
const events: Record<string, string> = {task_complete: "Task complete", question: "Question", permission_request: "Permission request",
    opencode_error: "Error", agent_stopping: "Agent stopped"};

const esc = (s: string) => s.replace(/[&<>"]/g, c => ({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;"})[c]!);
const notice = (html: string, close?: string | null) => close === null ? "" : `<p class="notice"><span>${html}</span>${close ?? ""}</p>`; // null: closed

/** The screen below the heading. Without a managed agent and its settings it has no controls.
 *  glyph draws the icon that leads each master switch, a button that flips it as on the Sounds tab; required, as the card's
 *  grid keeps a column for it.
 *  close gives the close button of the note it names, or null while that note is closed (unset draws the notes plain).
 *  reason draws the reason note, closable by its key, in the look every reason shares (unset draws it plain). */
export function cueHTML(view: CueView | null, seen: Seen, glyph: (name: Lead) => string, close?: (key: string, name: string) => string | null,
    reason?: (html: string, key: string, name: string) => string): string {
    const [name, guide] = agents[seen.Agent] ?? [esc(seen.Agent), ""];
    const intro = `<div class="intro"><p class="subtle">${name} plays only your system's default sound. Sound files, volume and titles can't be changed for it.</p>`
        + (seen.Agent === "cursor" ? `<p class="subtle">Checked with Cursor CLI before the Grok Build rename; newer releases are not yet verified.</p>` : "") + `</div>`;
    const link = guide ? `<button class="linkbtn" data-url="${docs}${guide}">${name} setup guide</button>` : `${name} setup guide`;
    if (seen.State !== "managed") {
        const key = `sounds-reason-closed:${seen.Agent}`, html = `${esc(seen.Reason)} See the ${link}.`, what = `${name} setup note`, btn = close?.(key, what);
        return intro + (btn !== null && reason ? reason(html, key, what) : notice(html, btn));
    }
    if (!view || view.Agent !== seen.Agent) return intro + `<p class="subtle" role="status">Loading settings…</p>`;

    const off = view.ReadOnly ? "disabled" : "";
    const toggle = (checked: boolean, act: string, id: string) =>
        `<input type="checkbox" switch class="toggle" ${checked ? "checked" : ""} ${off} data-act="${act}" id="${id}">`;
    // "Only <agent> · Use default" under a control this agent overrides; attrs say what to inherit.
    const only = (over: boolean, attrs: string) =>
        over ? `<span class="note">Only ${name} · <button class="linkbtn" ${attrs} ${off}>Use default</button></span>` : "";
    const master = ([on, offGlyph]: [Lead, Lead], label: string, act: string, checked: boolean, over: boolean, field: string) => {
        const turn = `Turn ${label.toLowerCase()} ${checked ? "off" : "on"}`;
        const lead = `<button class="iconbtn" data-act="${act}-turn" data-field="${field}" data-on="${!checked}" aria-label="${turn}" title="${turn}" ${off}>${glyph(checked ? on : offGlyph)}</button>`;
        return `<div class="mc">${lead}<span class="ctl"><label for="${act}">${label}</label>${only(over, `data-act="cue-inherit" data-field="${field}"`)}</span>${toggle(checked, act, act)}</div>`;
    };
    // data-key sits on the row, where main.ts looks for it to put focus back after a render.
    const rows = (view.Events ?? []).map(e => {
        const status = esc(e.Status), id = `cue-${status}`;
        return `<li class="frow ${e.Enabled && view.DesktopEnabled ? "" : "off-row"}" data-key="${status}">
            <span><label class="name" for="${id}">${events[e.Status] ?? status}</label>${only(e.Overridden, `data-act="cue-default"`)}</span>${toggle(e.Enabled, "cue-event", id)}</li>`;
    }).join("");
    return intro + (view.ReadOnly ? notice(esc(view.ReadOnly), close?.(`sounds-readonly-closed:${seen.Agent}`, `${name} read-only note`)) : "")
        + `<div class="master">${master(["bell-linear", "bell-off-linear"], "Notifications", "cue-notify", view.DesktopEnabled, view.DesktopOverridden, "enabled")}
          ${master(["volume-loud-linear", "volume-cross-linear"], "System sound", "cue-sound", view.SystemSound, view.SoundOverridden, "sound")}</div>
          <h2>Events</h2><div class="group"><ul class="rows">${rows}</ul></div>`;
}

/** What the All tab says about agents whose switches it does not hold: one line per behaviour, with the agents it covers. */
export function allNotes(observers: Seen[]): {agents: string[]; text: string}[] {
    const lines = new Map<string, {agents: string[]; many: string}>();
    for (const o of observers) {
        const note = {
            opencode: [OPENCODE, OPENCODE],
            pi: o.SharedFile ? ["Follows these settings unless its own tab overrides them.", "Follow these settings unless their own tab overrides them."] : OTHER,
            gemini: FOLLOW, antigravity: FOLLOW,
            qoder: ["Plays only the five built-in sounds, so a sound pack chosen here stays silent there.", "Play only the five built-in sounds, so a sound pack chosen here stays silent there."],
            cursor: o.SharedFile ? FOLLOW : OTHER,
        }[o.Agent];
        if (!note) continue;
        const line = lines.get(note[0]) ?? {agents: [], many: note[1]};
        line.agents.push(o.Agent);
        lines.set(note[0], line);
    }
    return Array.from(lines, ([one, l]) => ({agents: l.agents, text: l.agents.length > 1 ? l.many : one}));
}
// [one agent, several agents]
const OPENCODE = "Keeps its own settings file, so changes here don't reach it.";
const FOLLOW = ["Follows these switches unless its own tab overrides them. It ignores sound files, volume and titles.", "Follow these switches unless their own tab overrides them. They ignore sound files, volume and titles."];
const OTHER = ["Uses another settings file, so changes here don't reach it.", "Use another settings file, so changes here don't reach them."];
