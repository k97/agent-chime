// The Delivery page below its heading: only the fields the view holds, and on All the mute rules.
// No imports, so node can run checks/delivery.check.ts; esc and the chevron repeat esc.ts and icons.ts.

/** A mute rule as stored: a missing or null condition matches anything, and gitBranch "" means no branch. */
export type Rule = {name?: string; status?: string | null; gitBranch?: string | null; folder?: string | null};
export type Field = {Key: string; Value: any; Overridden: boolean};
/** The shared webhook as the page gets it. Address is masked and may be a ${NAME}; the stored address never arrives. */
export type Webhook = {Enabled: boolean; Preset: string; Format: string; ChatID: string; Address: string; UsesVariable: boolean;
    Events: {Status: string; Enabled: boolean; EventOff: boolean}[] | null};
export type DeliveryView = {Path: string; Revision: string; Agent: string; Fields: Field[] | null; Rules: Rule[] | null; Webhook?: Webhook | null};
/** The add row of the mute rules. branch is "any", "none" or "name". */
export type Draft = {status: string; branch: string; name: string; folder: string};
/** The tab on screen. mac picks the macOS captions; refused is the number field whose entry was not saved;
 *  typed holds text being typed, by field, drawn instead of the stored value (never the address: addressTyped says one is);
 *  eventsOpen is the webhook events fold; glyph draws an event's icon; openIcon is the one on Open settings file. */
export type Seen = {agent: string; name: string; observers: {Agent: string; SharedFile: boolean}[]; mac?: boolean; draft?: Draft; refused?: string;
    typed?: Record<string, string>; addressTyped?: boolean; eventsOpen?: boolean; glyph?: (status: string) => string; openIcon?: string};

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
export const presets: [string, string][] = [["slack", "Slack"], ["discord", "Discord"], ["telegram", "Telegram"], ["lark", "Lark"], ["custom", "Custom"]];
const formats: [string, string][] = [["json", "JSON"], ["text", "Text"]];
const hookLabels = Object.fromEntries([...events, ["agent_stopping", "Agent stopped"]]);
const attrs = `autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false"`; // what is typed is a secret or an id: the system must not rewrite it
const hookCopy = "Claude Code, Codex and Qoder send everything above. Pi, Gemini CLI and Antigravity send without your custom headers or payload fields. Cursor CLI sends plain JSON to the address, and only with the Custom service, JSON format and no custom headers. Pi, Gemini CLI, Antigravity and Cursor CLI send webhooks only if webhooks were chosen when they were set up. OpenCode keeps its own settings.";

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
    if (key === "clickToFocus") return all ? "Not Qoder." : "The notification tool server follows the All tab."; // its hooks obey the agent's own value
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

/** Why Enabled can't be turned on yet, or "". address: one has been typed; chat is the chat ID as typed or stored;
 *  preset is the service chosen, which may not be saved yet. */
export function hookNeeds(w: Webhook, address: boolean, chat: string, preset = w.Preset) {
    if (w.Enabled) return ""; // never trap a webhook that is already on
    if (!address && !w.Address) return "Enter the webhook address before turning webhooks on.";
    return preset === "telegram" && !chat.trim() ? "Telegram also needs a chat ID." : "";
}
/** The hint on the service menu while Telegram is chosen and not saved, because it has no chat ID yet. */
export const chatHint = (pending: boolean, chat: string) => pending && !chat.trim() ? "Telegram also needs a chat ID." : "";

// A stored value the menu doesn't offer, empty or unknown, is its own selected option rather than the first one.
const choice = (attrs: string, options: [string, string][], value: string) =>
    menu(attrs, options.some(([v]) => v === value) ? options : [[value, esc(value)], ...options], value);

function webhook(w: Webhook, s: Seen) {
    const line = (key: string, id: string, label: string, control: string, notes = "", extra = "") =>
        `<div class="frow" data-key="${key}"${extra}><span><label class="name" for="${id}">${label}</label>${notes}</span>${control}</div>`;
    // A service chosen but not saved: Telegram, until its chat ID is typed (delivery.ts).
    const pending = s.typed?.["webhook.preset"], preset = pending ?? w.Preset;
    const chat = s.typed?.["webhook.chatId"] ?? w.ChatID, why = hookNeeds(w, !!s.addressTyped, chat, preset);
    const variable = w.UsesVariable ? `<span class="note" id="h-url-var">The address uses a variable. It must be set where the agent runs.</span>` : "";
    // The address is never a value attribute: the page puts what was typed back after a draw (delivery.rendered).
    const rows = [
        line("webhook.preset", "h-preset", "Service", choice(`id="h-preset" data-act="hook"`, presets, preset),
            `<span class="small subtle" id="h-preset-why">${chatHint(!!pending, chat)}</span>`),
        line("webhook.url", "h-url", "Address", `<input type="password" id="h-url" data-act="hook" placeholder="${esc(w.Address || "https://…")}" ${attrs}${variable ? ` aria-describedby="h-url-var"` : ""}>`, variable),
        preset === "telegram" ? line("webhook.chatId", "h-chat", "Chat ID", `<input type="text" id="h-chat" data-act="hook" value="${esc(chat)}" ${attrs}>`) : "",
        preset === "custom" ? line("webhook.format", "h-format", "Format", choice(`id="h-format" data-act="hook"`, formats, w.Format)) : "",
        // data-hold-focus: pressing the switch leaves the field being typed in, so its text goes with the switch in one save.
        line("webhook.enabled", "h-enabled", "Enabled", `<input type="checkbox" switch class="toggle" id="h-enabled" data-act="hook"${w.Enabled ? " checked" : ""}${why ? " disabled" : ""} aria-describedby="h-why">`,
            `<span class="small subtle" id="h-why">${why}</span>`, " data-hold-focus"),
    ].join("");
    const registered = (agent: string) => s.observers.some(o => o.Agent === agent);
    const shown = (e: {Status: string}) => e.Status === "agent_error" ? registered("qoder")
        : e.Status !== "agent_stopping" || s.observers.some(o => o.Agent === "cursor" && o.SharedFile);
    const event = (e: {Status: string; Enabled: boolean; EventOff: boolean}) => {
        const id = `h-ev-${e.Status}`, off = `h-off-${e.Status}`;
        return `<div class="frow${e.EventOff ? " off-row" : ""}" data-key="webhook.event.${e.Status}">${s.glyph?.(e.Status) ?? ""}<span><label class="name" for="${id}">${hookLabels[e.Status] ?? esc(e.Status)}</label>${
            e.EventOff ? `<span class="small subtle" id="${off}">This event is off.</span>` : ""}</span><input type="checkbox" switch class="toggle" id="${id}" data-act="hook"${
            e.Enabled ? " checked" : ""}${e.EventOff ? ` disabled aria-describedby="${off}"` : ""}></div>`;
    };
    return `<h2>Webhooks</h2><div class="group hooks">${rows}<details class="events"${s.eventsOpen ? " open" : ""}><summary data-act="events">Choose events</summary>${
        (w.Events ?? []).filter(shown).map(event).join("")}</details></div><p class="sub small subtle">${hookCopy}</p>`;
}

// Every Delivery tab edits the shared file except Pi's, which edits its own: the flag is checked for Pi only.
// Qoder's Config is empty, so its flag is always false though it reads the shared file.
const openable = (s: Seen) => s.agent !== "pi" || s.observers.some(o => o.Agent === "pi" && o.SharedFile);

export function deliveryHTML(view: DeliveryView | null, seen: Seen): string {
    if (!view) return `<p class="subtle" role="status">Loading settings…</p>`;
    const all = !seen.agent, fields = view.Fields ?? [];
    const shared = (f: Field) => all && sharedOnly.includes(f.Key);
    const group = (title: string, list: Field[]) => list.length ? `<h2>${title}</h2><div class="group">${list.map(f => field(f, seen)).join("")}</div>` : "";
    const top = all ? `<p class="intro small subtle">Gemini CLI, Antigravity, Cursor CLI and OpenCode ignore these and always notify at once.</p>`
        + seen.observers.filter(o => others[o.Agent] && !o.SharedFile).map(o => notice(`${others[o.Agent]} uses another settings file, so changes here don't reach it.`)).join("") : "";
    return top + group("When to notify", fields.filter(f => !shared(f))) + group("Claude Code, Codex and Qoder", fields.filter(shared))
        + (all ? rules(view.Rules ?? [], seen.draft ?? emptyDraft) : "") + (all && view.Webhook ? webhook(view.Webhook, seen) : "")
        + (openable(seen) ? `<p class="footnote"><button class="btn" data-act="open-file">${seen.openIcon ?? ""}Open settings file</button></p>` : "")
        + `<p class="small subtle footnote">An older engine may ignore some of these.</p>`;
}
