// The Delivery page below its heading: only the fields the view holds, and on All the mute rules.
// No imports, so node can run checks/delivery.check.ts; esc and the chevron repeat esc.ts and icons.ts.

/** A mute rule as stored: a missing or null condition matches anything, and gitBranch "" means no branch. */
export type Rule = {name?: string; status?: string | null; gitBranch?: string | null; folder?: string | null};
export type Field = {Key: string; Value: any; Overridden: boolean};
export type DeliveryView = {Path: string; Revision: string; Agent: string; Fields: Field[] | null; Rules: Rule[] | null};
/** The add row of the mute rules. branch is "any", "none" or "name". */
export type Draft = {status: string; branch: string; name: string; folder: string};
/** The tab on screen. mac picks the macOS captions; refused is the number field whose entry was not saved;
 *  typed holds numbers being typed, by field, drawn instead of the stored value. */
export type Seen = {agent: string; name: string; observers: {Agent: string; SharedFile: boolean}[]; mac?: boolean; draft?: Draft; refused?: string;
    typed?: Record<string, string>};

export const emptyDraft: Draft = {status: "", branch: "any", name: "", folder: ""};

const labels: Record<string, string> = {
    onlyWhenUnfocused: "Only when the terminal isn't in front",
    delaySeconds: "Wait before notifying",
    muteWhenDisplaySleeps: "No sound while the displays sleep",
    clickToFocus: "Click a notification to return to the terminal",
    replaceBanner: "Replace a chat's previous notification",
    terminalBell: "Ring the terminal bell",
    subagentAlerts: "Alert when a subagent finishes",
    questionCooldownAfterTask: "Hold questions after a finished task",
    questionCooldownAfterAny: "Hold questions after any notification",
    textReplyAlerts: "Alert for replies that used no tools",
    agentStartedAlerts: "Alert for turns you didn't type",
    teamMode: "Agent teams",
};
const sharedOnly = ["subagentAlerts", "questionCooldownAfterTask", "questionCooldownAfterAny"]; // their own group on All
/** The number fields, in seconds, and the most each takes. */
export const limits: Record<string, number> = {delaySeconds: 25, questionCooldownAfterTask: Number.MAX_SAFE_INTEGER, questionCooldownAfterAny: Number.MAX_SAFE_INTEGER};
const teamModes: [string, string][] = [["always", "Notify as usual"], ["wait-all", "Wait until all are idle"], ["never", "Stay silent"]];
// The statuses a mute rule accepts (internal/config/config_validation.go), named as on Sounds.
const events: [string, string][] = [["task_complete", "Task complete"], ["review_complete", "Review ready"], ["question", "Question"],
    ["permission_request", "Permission request"], ["plan_ready", "Plan ready"], ["session_limit_reached", "Session limit"],
    ["agent_error", "Agent error"], ["api_error", "API error"], ["api_error_overloaded", "API overloaded"]];
const others: Record<string, string> = {pi: "Pi", cursor: "Cursor CLI"}; // observers whose own file All may not reach

const esc = (s: string) => s.replace(/[&<>"]/g, c => ({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;"})[c]!);
const notice = (html: string) => `<p class="notice"><span>${html}</span></p>`;
const chevron = `<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M19 9L12 15L5 9"/></svg>`;
const menu = (attrs: string, options: [string, string][], value: string) => `<span class="select"><select ${attrs}>${options.map(([v, label]) =>
    `<option value="${esc(v)}"${v === value ? " selected" : ""}>${label}</option>`).join("")}</select>${chevron}</span>`;

/** The rule the add row describes, or null while it has no condition or a blank branch name. */
export function ruleOf(d: Draft): Rule | null {
    const name = d.name.trim(), folder = d.folder.trim(), rule: Rule = {};
    if (d.branch === "name" && !name) return null; // a blank branch means "no branch" to the engine
    if (d.status) rule.status = d.status;
    if (d.branch !== "any") rule.gitBranch = d.branch === "name" ? name : "";
    if (folder) rule.folder = folder;
    return Object.keys(rule).length ? rule : null;
}

function caption(key: string, s: Seen) {
    const all = !s.agent;
    if (key === "onlyWhenUnfocused" && s.mac) return "Ghostty is matched exactly. Other terminals are matched by window title and need Screen Recording permission.";
    if (key === "delaySeconds") return `0 to 25 seconds. A notification that no longer fits the agent's time limit is skipped. Webhooks are not delayed${all ? ", except Pi's: Pi waits the same time before its webhook and may drop it" : ""}.`;
    if (key === "clickToFocus" && all) return "Not Qoder.";
    if (key === "questionCooldownAfterAny" && (all || s.agent === "codex")) return "Codex's own input prompts are never held.";
    return "";
}

// Label, caption, warning and override note on the left, the control on the right; every note is tied to the control.
function field(f: Field, s: Seen) {
    const key = esc(f.Key), label = labels[f.Key] ?? key, id = `d-${key}`, max = limits[f.Key], typing = s.typed?.[f.Key];
    const value = esc(typing ?? String(f.Value)), capped = max < Number.MAX_SAFE_INTEGER;
    let warning = typing === undefined && capped && Number(f.Value) > max ? `The file says ${value} seconds. Use ${max} or less.` : "";
    if (s.refused === f.Key) warning = capped ? `Not saved. Use a whole number from 0 to ${max}.` : "Not saved. Use a whole number, 0 or more.";
    const notes = [
        [`c-${key}`, "small subtle", caption(f.Key, s)],
        [`w-${key}`, "note bad", warning],
        [`o-${key}`, "note", s.agent && f.Overridden ? `Only ${esc(s.name)} · <button class="linkbtn" data-act="inherit" aria-label="Use default for ${label}">Use default</button>` : ""],
    ].filter(n => n[2]);
    const tied = notes.length ? ` aria-describedby="${notes.map(n => n[0]).join(" ")}"` : "";
    const control = f.Key === "teamMode" ? menu(`id="${id}" data-act="field"${tied}`, teamModes, String(f.Value))
        : max !== undefined ? `<span class="num"><input type="number" id="${id}" data-act="field" min="0"${capped ? ` max="${max}"` : ""} step="1" value="${value}" aria-label="${label}, seconds"${tied}><span class="small subtle" aria-hidden="true">seconds</span></span>`
        : `<input type="checkbox" switch class="toggle" id="${id}" data-act="field"${f.Value === true ? " checked" : ""}${tied}>`;
    return `<div class="frow" data-key="${key}"><span><label class="name" for="${id}">${label}</label>${notes.map(([nid, cls, html]) =>
        `<span class="${cls}" id="${nid}">${html}</span>`).join("")}</span>${control}</div>`;
}

function rules(list: Rule[], d: Draft) {
    const rows = list.map((r, i) => {
        const title = r.status == null ? "Any event" : esc(events.find(([s]) => s === r.status)?.[1] ?? r.status);
        const branch = r.gitBranch == null ? "Any branch" : r.gitBranch === "" ? "No branch" : `Branch ${esc(r.gitBranch)}`;
        const where = `${branch} · ${r.folder == null ? "Any folder" : `Folder ${esc(r.folder)}`}`;
        return `<div class="frow" data-key="rule${i}"><span><span class="name">${title}</span><span class="small subtle">${where}</span></span>
            <button class="btn" data-act="rule-remove" aria-label="Remove rule: ${title}, ${where}">Remove</button></div>`;
    }).join("");
    const text = (act: string, label: string, value: string, hint = "") =>
        // The engine matches this text exactly, so the system must not correct or capitalise it.
        `<label class="small">${label}<input type="text" data-act="${act}" value="${esc(value)}" autocorrect="off" autocapitalize="off" spellcheck="false"${hint ? ` placeholder="${hint}"` : ""}></label>`;
    return `<h2>Mute rules</h2><p class="sub small subtle">Claude Code, Codex and Qoder only.</p><div class="group">${rows}
      <div class="frow addrule" data-key="draft">
        <label class="small">Event${menu(`data-act="d-event"`, [["", "Any"], ...events], d.status)}</label>
        <label class="small">Branch${menu(`data-act="d-branch"`, [["any", "Any"], ["none", "No branch"], ["name", "A name…"]], d.branch)}</label>
        ${d.branch === "name" ? text("d-name", "Branch name", d.name) : ""}${text("d-folder", "Folder", d.folder, "Any")}
        <button class="btn" data-act="rule-add"${ruleOf(d) ? "" : " disabled"}>Add</button></div></div>`;
}

export function deliveryHTML(view: DeliveryView | null, seen: Seen): string {
    if (!view) return `<p class="subtle" role="status">Loading settings…</p>`;
    const all = !seen.agent, fields = view.Fields ?? [];
    const shared = (f: Field) => all && sharedOnly.includes(f.Key);
    const group = (title: string, list: Field[]) => list.length ? `<h2>${title}</h2><div class="group">${list.map(f => field(f, seen)).join("")}</div>` : "";
    const top = all ? `<p class="intro small subtle">Gemini CLI, Cursor CLI and OpenCode ignore these and always notify at once.</p>`
        + seen.observers.filter(o => others[o.Agent] && !o.SharedFile).map(o => notice(`${others[o.Agent]} uses another settings file, so changes here don't reach it.`)).join("") : "";
    return top + group("When to notify", fields.filter(f => !shared(f))) + group("Claude Code, Codex and Qoder", fields.filter(shared))
        + (all ? rules(view.Rules ?? [], seen.draft ?? emptyDraft) : "")
        + `<p class="small subtle footnote">An older engine may ignore some of these.</p>`;
}
