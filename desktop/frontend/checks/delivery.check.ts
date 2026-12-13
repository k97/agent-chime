// Run: node checks/delivery.check.ts. Drives src/delivery.ts and src/sounds.ts against a fake App
// that keeps one settings file: a save at an old revision is refused as the engine refuses it.
import assert from "node:assert/strict";
import {registerHooks} from "node:module";

// The fields DeliveryKeys returns, per system and agent (desktop/settings/delivery.go).
const both = ["subagentAlerts", "questionCooldownAfterTask", "questionCooldownAfterAny"];
const claude = ["textReplyAlerts", "agentStartedAlerts", "teamMode"];
const keys: Record<string, Record<string, string[]>> = {
    darwin: {
        "": ["onlyWhenUnfocused", "delaySeconds", "muteWhenDisplaySleeps", "clickToFocus", "replaceBanner", ...both],
        claude: ["onlyWhenUnfocused", "delaySeconds", "muteWhenDisplaySleeps", "clickToFocus", "replaceBanner", ...both, ...claude],
        codex: ["onlyWhenUnfocused", "delaySeconds", "muteWhenDisplaySleeps", "clickToFocus", "replaceBanner", ...both],
        qoder: ["onlyWhenUnfocused", "delaySeconds", "muteWhenDisplaySleeps", "replaceBanner", ...both],
        pi: ["onlyWhenUnfocused", "muteWhenDisplaySleeps", "clickToFocus", "replaceBanner"],
    },
    windows: {
        "": ["onlyWhenUnfocused", "delaySeconds", "terminalBell", ...both],
        claude: ["onlyWhenUnfocused", "delaySeconds", "terminalBell", ...both, ...claude],
        codex: ["onlyWhenUnfocused", "delaySeconds", "terminalBell", ...both],
        qoder: ["onlyWhenUnfocused", "delaySeconds", "terminalBell", ...both],
        pi: ["onlyWhenUnfocused", "terminalBell"],
    },
};
const defaults: Record<string, unknown> = {delaySeconds: 0, questionCooldownAfterTask: 12, questionCooldownAfterAny: 7, teamMode: "always",
    clickToFocus: true, terminalBell: true, textReplyAlerts: true, agentStartedAlerts: true};

const calls: unknown[][] = [];
let rev = 1, refuse = "", openRefused = "", loadFails = false;
let gate: Promise<unknown> = Promise.resolve(); // a save waits here before it is written: a slow disk
const stored: Record<string, unknown> = {}; // what the file holds for all agents
const overridden: Record<string, Set<string>> = {claude: new Set(["teamMode"])};
let rules: object[] = [{gitBranch: "main", folder: "scratch"}];
// The shared webhook as the file holds it. url is the secret: the view only ever shows it masked.
const hook = {enabled: false, preset: "slack", format: "json", chat: "", url: "", variable: false, off: new Set<string>(), muted: new Set<string>()}; // off: the event itself is off; muted: its webhook switch is
const hookEvents = ["task_complete", "review_complete", "question", "plan_ready", "session_limit_reached", "api_error", "api_error_overloaded", "permission_request", "agent_error", "agent_stopping"];
const webhookView = () => ({Enabled: hook.enabled, Preset: hook.preset, Format: hook.format, ChatID: hook.chat, UsesVariable: hook.variable,
    Address: hook.variable ? "${HOOK_URL}" : hook.url ? "https://hooks.example.invalid/…" : "",
    Events: hookEvents.map(Status => ({Status, Enabled: !hook.muted.has(Status), EventOff: hook.off.has(Status)}))});
const deliveryView = (Agent: string, os = "darwin") => ({Path: "/c/config.json", Revision: `r${rev}`, Agent,
    Fields: keys[os][Agent].map(Key => ({Key, Value: stored[Key] ?? defaults[Key] ?? false, Overridden: !!overridden[Agent]?.has(Key)})),
    Rules: Agent ? null : structuredClone(rules), Webhook: Agent ? null : webhookView()});
// The refusals the Go side makes before anything is written (desktop/settings/webhook.go).
const keep = (changes: any[]) => {
    const next = {...hook};
    for (const c of changes) {
        if (c.Key === "webhook.enabled") next.enabled = c.Value;
        else if (c.Key === "webhook.preset") next.preset = c.Value;
        else if (c.Key === "webhook.format") next.format = c.Value;
        else if (c.Key === "webhook.url") next.url = c.Value;
        else if (c.Key === "webhook.chatId") next.chat = c.Value;
        else if (c.Key.startsWith("webhook.event.")) hook.muted[c.Value ? "delete" : "add"](c.Key.slice(14));
    }
    if (next.enabled && !next.url) throw new Error("Enter the webhook address before turning webhooks on.");
    if (next.enabled && next.preset === "telegram" && !next.chat) throw new Error("Telegram also needs a chat ID.");
    Object.assign(hook, next);
};
const current = (revision: string, apply = () => {}) => {
    const error = refuse || (revision === `r${rev}` ? "" : "x.json: ConfigConflict");
    refuse = "";
    if (error) throw new Error(error);
    apply(); // may refuse: then nothing is written and the revision stays
    rev++;
};
// The page's document, for the service menu's press listener: Node's EventTarget, so the listener is really added, run and removed.
// shortcut: no layout, no focus and no WebKit; a press carries its target as an own property (pressAt, below).
const nodes: Record<string, any> = {}; // by id
const doc: any = Object.assign(new EventTarget(), {getElementById: (id: string) => nodes[id] ?? null});
const captured: boolean[] = []; // the capture flag of each pointerdown listener added
const addListener = doc.addEventListener.bind(doc);
doc.addEventListener = (type: string, fn: any, options?: {capture?: boolean}) => { if (type === "pointerdown") captured.push(options?.capture === true); addListener(type, fn, options); };
Object.assign(globalThis, {
    document: doc,
    HTMLElement: class {},
    App: {
        LoadDelivery: async (a: string) => { calls.push(["LoadDelivery", a]); if (loadFails) throw new Error("The settings file could not be read."); return deliveryView(a); },
        SaveDelivery: async (a: string, revision: string, changes: any[]) => {
            calls.push(["SaveDelivery", a, revision, changes]);
            await gate;
            current(revision, () => keep(changes.filter(c => c.Key.startsWith("webhook."))));
            for (const c of changes) {
                if (c.Key.startsWith("webhook.")) continue;
                if (c.Key === "rule.add") rules.push(c.Value);
                else if (c.Key === "rule.remove") rules.splice(c.Value, 1);
                else if (c.Inherit) overridden[a]?.delete(c.Key);
                else stored[c.Key] = c.Value;
            }
            return deliveryView(a);
        },
        Load: async (a: string) => (calls.push(["Load", a]), {Agent: a, Path: "/c/config.json", Revision: `r${rev}`, DesktopEnabled: true, SoundEnabled: true, Volume: 1, DesktopOverridden: {}, Events: []}),
        Save: async (a: string, revision: string, changes: unknown[]) => {
            calls.push(["Save", a, revision, changes]);
            current(revision);
            return {Agent: a, Path: "/c/config.json", Revision: `r${rev}`, DesktopEnabled: true, SoundEnabled: true, Volume: 1, DesktopOverridden: {}, Events: []};
        },
        SoundList: async () => [],
        AlertVolumeSilent: async () => false,
        OpenSettingsFile: async (...args: unknown[]) => { calls.push(["OpenSettingsFile", ...args]); if (openRefused) throw new Error(openRefused); },
    },
});
const fake = `data:text/javascript,export const App = globalThis.App, Browser = {}, Clipboard = {};
    export const ObserverState = {ObserverManaged: "managed"};
    export const State = {Ready: "ready", NoHelper: "no-helper", Original: "original", Absent: "absent", NotDownloaded: "not-downloaded"};`;
registerHooks({
    resolve(specifier, context, next) {
        if (specifier.includes("/bindings/") || specifier === "@wailsio/runtime") return {url: fake, shortCircuit: true};
        if (specifier.endsWith(".png")) return {url: "data:text/javascript,export default ''", shortCircuit: true};
        return next(/^\.\/[a-z]+$/i.test(specifier) ? `${specifier}.ts` : specifier, context);
    },
});
const {deliveryHTML, sectionsFor, sectionOf} = await import("../src/deliveryrows.ts");
const delivery = await import("../src/delivery.ts");
const sounds = await import("../src/sounds.ts");

const store = new Map<string, string>();
const remembered: unknown[][] = []; // everything that was ever sent to localStorage
const seen = (Agent: string, SharedFile = true) => ({Agent, State: "managed", Reason: "", SharedFile});
const ctx: any = {installs: [{Agent: "claude", State: "ready"}, {Agent: "codex", State: "absent"}],
    observers: [seen("cursor"), seen("pi"), seen("qoder"), seen("opencode")], path: "",
    render() {}, check() {}, remember: (k: string, v?: string) => (remembered.push([k, v]), v !== undefined && store.set(k, v), store.get(k) ?? null)};
const settle = () => new Promise(done => setTimeout(done, 5));
const sent = (name: string) => calls.filter(c => c[0] === name);
const at = (key: string) => ({closest: () => ({dataset: {key}})});
const control = (act: string, key: string, more: object) => ({dataset: {act}, name: "", ...at(key), ...more}) as any;
const draft = (act: string, value: string) => ({dataset: {act}, name: "", value, closest: () => null}) as any;
const button = (act: string, key = "") => ({dataset: {act}, ...(key ? at(key) : {closest: () => null})}) as any;
const tab = (value: string) => delivery.change(ctx, {dataset: {}, name: "delivery-agent", value, closest: () => null} as any, "change");
// Like a click on a section pill. It clears the notice and a refused number's note, as any action does: set it before the action under test.
const showSection = (value: string) => delivery.change(ctx, {dataset: {}, name: "delivery-section", value, closest: () => null} as any, "change");
const drawn = (html: string) => [...html.matchAll(/data-key="([^"]*)"/g)].map(m => m[1]);

// With a volume change pending on Sounds, opening Delivery saves it first, then reads.
sounds.refresh(ctx);
await settle();
sounds.change(ctx, {dataset: {act: "volume"}, name: "", value: "40", closest: () => null} as any, "change");
calls.length = 0;
delivery.open(ctx);
await settle();
assert.deepEqual(calls.map(c => c[0]), ["Save", "LoadDelivery"]);

// Tabs: All, Claude Code and Codex when installed, Qoder and Pi when registered.
let html = delivery.render(ctx);
assert.match(html, /<h1>Routing<\/h1>/);
// The agent tabs: the segmented control Sounds draws (icons and names), All first; the old menu is gone.
const agentTabs = /<fieldset class="seg agents" data-act="scope"><legend>Settings for<\/legend>[\s\S]*?<\/fieldset>/.exec(html)![0];
assert.deepEqual([...agentTabs.matchAll(/<input type="radio" name="delivery-agent" value="([a-z]*)"/g)].map(m => m[1]), ["", "claude", "qoder", "pi"]);
assert.match(agentTabs, /<label title="All"><input type="radio" name="delivery-agent" value="" checked aria-label="All"><svg[^]*?<\/svg><span>All<\/span><\/label>/);
assert.doesNotMatch(html, /<select name="delivery-agent"/);
const picked = (h: string) => /name="delivery-agent" value="([a-z]*)" checked/.exec(h)?.[1]; // the agent tab drawn as chosen
assert.match(html, /Gemini CLI, Antigravity, Cursor CLI and OpenCode ignore timing and filters and always notify at once\. An older engine may also ignore some of these settings\./);
assert.doesNotMatch(html, /class="small subtle footnote"/, "the engine line is in the note, not a footnote");

// Only the view's fields are drawn, grouped on All, with the mute rules and the add row last.
// The webhook rows, by the events they carry. The first eight are Claude Code's; Qoder and Cursor CLI add the last two.
const hookKeys = (events = hookEvents.slice(0, 8), middle: string[] = []) => ["webhook.preset", "webhook.url", ...middle, "webhook.enabled", ...events.map(e => `webhook.event.${e}`)];
const page = (agent: string, mac = true, observers: any[] = []) => ({agent, name: agent ? {claude: "Claude Code", codex: "Codex", qoder: "Qoder", pi: "Pi"}[agent]! : "All", observers, mac, openIcon: "<i-open/>"});
// Every section drawn for the view, one after another: for assertions about rows or text on several sections.
const whole = (view: any, s: any) => sectionsFor(view, s.agent).map(section => deliveryHTML(view, {...s, section})).join("");
const rowsOn = (agent: string, section: string, os = "darwin") => drawn(deliveryHTML(deliveryView(agent, os), {...page(agent, os === "darwin"), section}));

// Sections: Timing, Filters and Channels, each drawn alone; a section with no rows for the agent is not drawn.
assert.deepEqual(rowsOn("", "timing"), ["delaySeconds", "questionCooldownAfterTask", "questionCooldownAfterAny"]);
assert.deepEqual(rowsOn("", "filters"), ["onlyWhenUnfocused", "muteWhenDisplaySleeps", "subagentAlerts", "rule0", "draft"]);
assert.deepEqual(rowsOn("", "channels"), ["clickToFocus", "replaceBanner", ...hookKeys()]);
assert.deepEqual(rowsOn("", "channels", "windows"), ["terminalBell", ...hookKeys()]);
// Independent of sectionOf: the Filters rows for Claude Code, in order.
assert.deepEqual(rowsOn("claude", "filters"), ["onlyWhenUnfocused", "muteWhenDisplaySleeps", "subagentAlerts", "textReplyAlerts", "agentStartedAlerts", "teamMode"]);
for (const os of ["darwin", "windows"]) {
    for (const agent of Object.keys(keys[os])) {
        const view = deliveryView(agent, os), drawnOn = sectionsFor(view, agent);
        for (const key of keys[os][agent]) {
            assert.ok(sectionOf[key], `${key} has a section`);
            // Only drawn sections: rowsOn falls back to the first drawn one for any other.
            for (const section of drawnOn) assert.equal(rowsOn(agent, section, os).includes(key), section === sectionOf[key], `${os} ${agent} ${key} on ${section}`);
            assert.ok(drawnOn.includes(sectionOf[key]), `${os} ${agent} ${key} drawn`);
        }
    }
}
assert.deepEqual(sectionsFor(deliveryView("pi"), "pi"), ["filters", "channels"]);
assert.deepEqual(sectionsFor(deliveryView("pi", "windows"), "pi"), ["filters", "channels"]);
assert.deepEqual(rowsOn("qoder", "channels", "windows"), ["terminalBell"]);
assert.deepEqual(rowsOn("qoder", "channels"), ["replaceBanner"]);
// Pi has no Timing: asked for it, Filters is shown and checked, and nothing else is.
html = deliveryHTML(deliveryView("pi"), {...page("pi"), section: "timing"});
assert.match(html, /name="delivery-section" value="filters" checked/);
assert.equal(html.match(/name="delivery-section" value="[a-z]+" checked/g)!.length, 1);
assert.deepEqual(drawn(html), ["onlyWhenUnfocused", "muteWhenDisplaySleeps"]);
// The bar is one group of radios, one checked (switches elsewhere also carry checked), under the legend Section.
for (const agent of ["", "claude", "pi"]) {
    const view = deliveryView(agent);
    html = deliveryHTML(view, {...page(agent), section: "channels"});
    assert.equal(html.match(/name="delivery-section"/g)!.length, sectionsFor(view, agent).length, agent);
    assert.equal(html.match(/name="delivery-section" value="[a-z]+" checked/g)!.length, 1, agent);
    assert.match(html, /<fieldset class="pills"><legend>Section<\/legend>/);
}
assert.deepEqual([...deliveryHTML(deliveryView(""), page("")).matchAll(/name="delivery-section" value="([a-z]+)"[^>]*>([^<]*)<\/label>/g)].map(m => [m[1], m[2]]),
    [["timing", "Timing"], ["filters", "Filters"], ["channels", "Channels"]]);
// Headings: one per section; the old groups are gone.
for (const [section, heading] of [["timing", "How long it waits"], ["filters", "What gets through"], ["channels", "On this computer"]]) {
    html = deliveryHTML(deliveryView(""), {...page(""), section});
    assert.ok(html.includes(`<h2>${heading}</h2>`), section);
    assert.ok(!html.includes("When to notify") && !html.includes("Claude Code, Codex and Qoder</h2>"), section);
}
assert.ok(!whole(deliveryView(""), page("")).includes("When to notify"));
// Still loading: only the status line, no bar.
assert.equal(deliveryHTML(null, {...page(""), section: "filters"}), `<p class="subtle" role="status">Loading settings…</p>`);
for (const os of ["darwin", "windows"]) {
    for (const agent of ["", "claude", "codex", "qoder", "pi"]) {
        html = whole(deliveryView(agent, os), page(agent, os === "darwin"));
        assert.deepEqual(drawn(html).sort(), [...keys[os][agent], ...(agent ? [] : ["rule0", "draft", ...hookKeys()])].sort(), `${os} ${agent}`);
        assert.equal(html.includes("Ghostty is matched exactly. Other terminals are matched by window title and need Screen Recording permission."), os === "darwin", `${os} ${agent}`);
        assert.equal(html.includes("Claude Code, Codex and Qoder only."), !agent); // the All-only line under the Mute rules heading
        assert.equal(html.includes("<h2>Mute rules</h2>"), !agent || ["claude", "codex", "qoder"].includes(agent), `${os} ${agent}`); // agent scopes: a pointer to All, not Pi
        assert.doesNotMatch(html, /class="small subtle footnote"/, `${os} ${agent}: no separate footnote`);
        // The note, engine line included, is on every tab and section.
        for (const section of sectionsFor(deliveryView(agent, os), agent))
            assert.ok(deliveryHTML(deliveryView(agent, os), {...page(agent, os === "darwin"), section}).includes("always notify at once. An older engine may also ignore some of these settings."),
                `${os} ${agent} ${section}`);
        assert.deepEqual(sectionsFor(deliveryView(agent, os), agent), agent === "pi" ? ["filters", "channels"] : ["timing", "filters", "channels"], `${os} ${agent}`);
    }
}
html = whole(deliveryView("qoder"), page("qoder"));
assert.doesNotMatch(html, /data-key="clickToFocus"/);
html = whole(deliveryView(""), page(""));
assert.match(html, /Not Qoder\./);
assert.match(html, /Webhooks are not delayed, except Pi's\. Pi waits the same time before its webhook and may drop it\./);
assert.match(html, /Codex's own input prompts are never held\./);
assert.match(html, /Claude Code, Codex and Qoder only\./);
assert.match(html, /Branch main · Folder scratch/);
assert.doesNotMatch(html, /Only All|Use default/);
html = whole(deliveryView("claude"), page("claude"));
const toolServer = "The notification tool server follows All agents.";
assert.match(html, /id="c-clickToFocus">The notification tool server follows All agents\.</);
for (const agent of ["codex", "pi"]) assert.ok(whole(deliveryView(agent), page(agent)).includes(toolServer), agent);
assert.ok(!whole(deliveryView(""), page("")).includes(toolServer) && !whole(deliveryView("qoder"), page("qoder")).includes(toolServer));
assert.match(html, /0 to 25 seconds\. A notification that no longer fits the agent's time limit is skipped\. Webhooks are not delayed\.</);
assert.doesNotMatch(html, /Not Qoder|Codex's own input prompts/);
for (const text of ["Notify as usual", "Wait until all are idle", "Stay silent"]) assert.ok(html.includes(`>${text}</option>`), text);
assert.match(whole(deliveryView("codex"), page("codex")), /Codex's own input prompts are never held\./);

// The note and Use default of an override are tied to the control and name the setting.
assert.match(html, /<span class="note" id="o-teamMode">Only Claude Code · <button class="linkbtn" data-act="inherit" aria-label="Use default for Agent teams">Use default<\/button><\/span>/);
assert.match(html, /<select id="d-teamMode" data-act="field" aria-describedby="o-teamMode">/);
assert.match(html, /<input type="number" id="d-delaySeconds"[^>]* aria-describedby="c-delaySeconds">/);

// Another settings file: Pi and Cursor CLI are named on All when theirs is not the shared one; Qoder never is.
const other = (o: any[]) => deliveryHTML(deliveryView(""), page("", true, o));
html = other([seen("pi", false), seen("cursor", false), seen("qoder", false), seen("opencode", false)]);
assert.match(html, /Pi uses another settings file, so changes here don't reach it\./);
assert.match(html, /Cursor CLI uses another settings file, so changes here don't reach it\./);
assert.doesNotMatch(html, /(Qoder|OpenCode) uses another settings file/);
assert.doesNotMatch(other([seen("pi"), seen("cursor")]), /another settings file/);
assert.doesNotMatch(deliveryHTML(deliveryView("pi"), {...page("pi"), observers: [seen("pi", false)]}), /another settings file/);

// Per-agent copy. "Not Pi." closes three captions on All and nowhere else.
const count = (h: string, text: string) => h.split(text).length - 1;
const viewAll = deliveryView("");
html = whole(viewAll, page(""));
assert.equal(count(html, "Not Pi."), 3);
for (const key of both) assert.match(html, new RegExp(`id="c-${key}">[^<]*Not Pi\\.<`), key);
assert.match(html, /id="c-questionCooldownAfterAny">Codex's own input prompts are never held\. Not Pi\.</);
for (const agent of ["claude", "codex", "qoder", "pi"]) assert.ok(!whole(deliveryView(agent), page(agent)).includes("Not Pi."), agent);
// The pointer row ends the first Filters group on All, when the menu offers Claude Code.
const scoped = {...page(""), scopes: ["", "claude", "qoder", "pi"]};
const pointer = `<div class="frow" data-key="more"><span><span class="name">Claude Code has more filters.</span></span><button class="btn" data-act="show-claude">Show Claude Code</button></div>`;
html = deliveryHTML(viewAll, {...scoped, section: "filters"});
assert.ok(html.includes(`${pointer}</div><h2>Mute rules</h2>`), "after the last row, before Mute rules");
assert.ok(html.indexOf(`data-key="subagentAlerts"`) < html.indexOf(pointer));
for (const [label, s] of [["no claude in the menu", {...scoped, scopes: ["", "qoder", "pi"], section: "filters"}], ["no menu", {...page(""), section: "filters"}],
    ["timing", {...scoped, section: "timing"}], ["channels", {...scoped, section: "channels"}]] as const)
    assert.ok(!deliveryHTML(viewAll, s).includes(`data-key="more"`) && !deliveryHTML(viewAll, s).includes("show-claude"), label);
for (const agent of ["claude", "codex", "qoder", "pi"]) assert.ok(!whole(deliveryView(agent), {...page(agent), scopes: scoped.scopes}).includes("show-claude"), agent);
// Mute rules on an agent scope are a line, with the way to All; Pi has none.
for (const agent of ["claude", "codex", "qoder"]) {
    html = deliveryHTML(deliveryView(agent), {...page(agent), section: "filters"});
    assert.ok(html.includes(`<h2>Mute rules</h2><p class="sub small subtle">Mute rules are set for all agents. <button class="linkbtn" data-act="show-all">Switch to All agents</button></p>`), agent);
    assert.ok(!html.includes(`data-key="rule0"`) && !html.includes("Claude Code, Codex and Qoder only."), agent);
}
assert.ok(!whole(deliveryView("pi"), page("pi")).includes("Mute rules"));
// Webhooks on an agent scope: a heading and the line that applies.
const sharedLine = `<h2>Webhooks</h2><p class="sub small subtle">Webhooks are set for all agents. <button class="linkbtn" data-act="show-all">Switch to All agents</button></p>`;
for (const agent of ["claude", "codex", "qoder", "pi"]) {
    html = deliveryHTML(deliveryView(agent), {...page(agent, true, [seen("pi")]), section: "channels"});
    assert.ok(html.includes(sharedLine), agent);
    assert.ok(html.includes(`data-act="open-file"`), agent); // the file is the shared one
    assert.ok(!html.includes("Pi uses its own settings file"), agent);
}
html = deliveryHTML(deliveryView("pi"), {...page("pi", true, [seen("pi", false)]), section: "channels"});
assert.ok(html.includes(`<h2>Webhooks</h2><p class="sub small subtle">Pi uses its own settings file. Set webhooks there.</p>`));
assert.ok(!html.includes("show-all") && !html.includes("Webhooks are set for all agents.") && !html.includes(`data-act="open-file"`));
// On All neither line, nor a link to All.
assert.ok(!whole(viewAll, page("")).includes("show-all"));
// The dot: an agent's overridden fields, counted on the section that draws them.
const bar = (h: string, section: string) => h.match(new RegExp(`<label><input type="radio" name="delivery-section" value="${section}"[^>]*>(.*?)</label>`))![1];
const dot = (n: number) => `<span class="dot" aria-hidden="true"></span><span class="sr">, ${n} setting${n === 1 ? "" : "s"} only for Claude Code</span>`;
html = deliveryHTML(deliveryView("claude"), {...page("claude"), section: "timing"});
assert.equal(count(html, `class="dot"`), 1);
assert.equal(bar(html, "filters"), `Filters${dot(1)}`);
assert.equal(bar(html, "timing"), "Timing");
assert.equal(bar(html, "channels"), "Channels");
const several = {...deliveryView("claude"), Fields: deliveryView("claude").Fields.map(f => ({...f, Overridden: ["teamMode", "textReplyAlerts", "questionCooldownAfterTask"].includes(f.Key)}))};
html = deliveryHTML(several, {...page("claude"), section: "channels"});
assert.equal(count(html, `class="dot"`), 2);
assert.equal(bar(html, "filters"), `Filters${dot(2)}`);
assert.equal(bar(html, "timing"), `Timing${dot(1)}`);
assert.equal(bar(html, "channels"), "Channels");
// The same overridden fields under All draw no dot (the twin is the claude scope above, which draws two); under Codex the dot names Codex.
for (const section of ["timing", "filters", "channels"]) assert.ok(!deliveryHTML(several, {...page(""), section}).includes(`class="dot"`), `All ${section}`);
assert.equal(count(deliveryHTML(several, {...page("codex"), section: "timing"}), `, 2 settings only for Codex`), 1);

// A switch saves its key and value, at the revision read.
calls.length = 0;
delivery.change(ctx, control("field", "replaceBanner", {checked: true, value: "on"}), "change");
await settle();
assert.deepEqual(sent("SaveDelivery"), [["SaveDelivery", "", "r2", [{Key: "replaceBanner", Value: true, Inherit: false}]]]);
// Numbers are sent as numbers; one out of range is not saved, and the field shows the stored value with the range.
showSection("timing"); // before the refusals: a switch clears their note
calls.length = 0;
delivery.change(ctx, control("field", "questionCooldownAfterTask", {value: "30"}), "change");
for (const value of ["26", "", "-1", "2.5"]) delivery.change(ctx, control("field", "delaySeconds", {value}), "change");
await settle();
assert.deepEqual(sent("SaveDelivery").map(c => c[3]), [[{Key: "questionCooldownAfterTask", Value: 30, Inherit: false}]]);
html = delivery.render(ctx);
assert.match(html, /id="d-delaySeconds"[^>]* value="0"[^>]*aria-describedby="c-delaySeconds w-delaySeconds"/);
assert.match(html, /id="w-delaySeconds">Not saved\. Use a whole number from 0 to 25\.</);

// A number being typed survives a redraw from a save that finishes meanwhile. The redrawn field starts with
// the typed text, so the browser sends no change on leaving it: focusout, or Enter, saves it, and only once.
const shown = (key: string) => (showSection(sectionOf[key]), delivery.render(ctx)).match(new RegExp(`id="d-${key}"[^>]* value="([^"]*)"`))![1];
const number = (key: string, value: string, type: string) => delivery.change(ctx, control("field", key, {value}), type);
const redraw = async () => (delivery.change(ctx, control("field", "replaceBanner", {checked: true}), "change"), await settle());
number("questionCooldownAfterTask", "20", "input");
number("questionCooldownAfterTask", "20", "change");
number("questionCooldownAfterAny", "9", "input");
await settle();
assert.equal(shown("questionCooldownAfterAny"), "9", "typed digits kept over the redraw");
calls.length = 0;
number("questionCooldownAfterAny", "9", "focusout");
await settle();
assert.deepEqual(sent("SaveDelivery").map(c => c[3]), [[{Key: "questionCooldownAfterAny", Value: 9, Inherit: false}]]);
calls.length = 0;
number("questionCooldownAfterAny", "8", "input");
number("questionCooldownAfterAny", "8", "change");
number("questionCooldownAfterAny", "8", "focusout");
number("questionCooldownAfterAny", "6", "input");
number("questionCooldownAfterAny", "6", "keydown");
number("questionCooldownAfterAny", "6", "focusout");
number("questionCooldownAfterTask", "20", "focusout"); // nothing typed there
await settle();
assert.deepEqual(sent("SaveDelivery").map(c => (c[3] as any[])[0].Value), [8, 6]);
// Once saved, the typed text goes: a later answer from the file shows.
stored.questionCooldownAfterAny = 3;
await redraw();
assert.equal(shown("questionCooldownAfterAny"), "3");
// Out of range, or junk that reads as "", redrawn and then left: not saved; the stored value shows, with the range.
for (const value of ["99", ""]) {
    number("delaySeconds", value, "input");
    await redraw();
    calls.length = 0;
    number("delaySeconds", value, "focusout");
    await settle();
    assert.equal(sent("SaveDelivery").length, 0, value);
    assert.match(delivery.render(ctx), /Not saved\. Use a whole number from 0 to 25\./, value); // before shown(), whose switch clears it
    assert.equal(shown("delaySeconds"), "0", value);
}
// Typed on one tab, never shown on another, nor back on the first after leaving it.
delivery.change(ctx, control("field", "delaySeconds", {value: "5"}), "input");
tab("claude");
await settle();
assert.equal(shown("delaySeconds"), "0");
tab("");
await settle();
assert.equal(shown("delaySeconds"), "0");

// The add row's text is matched exactly by the engine: the system must not correct or capitalise it.
showSection("filters");
delivery.change(ctx, control("d-branch", "draft", {value: "name"}), "change");
for (const act of ["d-name", "d-folder"]) assert.match(delivery.render(ctx), new RegExp(`<input type="text" data-act="${act}" [^>]*autocorrect="off" autocapitalize="off" spellcheck="false"`), act);
delivery.change(ctx, control("d-branch", "draft", {value: "any"}), "change");

// A stored delay above 25 is shown as stored, with a note, and drawing it saves nothing.
showSection("timing");
stored.delaySeconds = 40;
calls.length = 0;
delivery.open(ctx);
await settle();
html = delivery.render(ctx);
delivery.render(ctx);
await settle();
assert.deepEqual(calls.map(c => c[0]), ["LoadDelivery"]);
assert.match(html, /id="d-delaySeconds"[^>]* value="40"/);
assert.match(html, /The file says 40 seconds\. Use 25 or less\./);

// Mute rules: Add needs a condition, and a branch name that is not blank.
const addable = () => {
    showSection("filters");
    const h = delivery.render(ctx);
    assert.match(h, /data-act="rule-add"/); // the add row is drawn, so "not disabled" means something
    return !/data-act="rule-add" disabled/.test(h);
};
assert.equal(addable(), false);
delivery.change(ctx, control("d-branch", "draft", {value: "name"}), "change");
assert.match(delivery.render(ctx), /data-act="d-name"/);
delivery.change(ctx, draft("d-name", "   "), "input");
assert.equal(addable(), false);
delivery.change(ctx, draft("d-folder", "  "), "input");
assert.equal(addable(), false);
delivery.change(ctx, control("d-branch", "draft", {value: "none"}), "change");
assert.equal(addable(), true);
calls.length = 0;
delivery.click(ctx, button("rule-add", "draft"));
await settle();
assert.equal(addable(), false, "the add row is empty again");
delivery.change(ctx, control("d-event", "draft", {value: "question"}), "change");
assert.equal(addable(), true);
delivery.click(ctx, button("rule-add", "draft"));
await settle();
assert.deepEqual(sent("SaveDelivery").map(c => c[3]), [[{Key: "rule.add", Value: {gitBranch: ""}, Inherit: false}],
    [{Key: "rule.add", Value: {status: "question"}, Inherit: false}]]);
html = delivery.render(ctx);
assert.match(html, /aria-label="Remove rule: Any event, No branch · Any folder"/);
assert.match(html, /aria-label="Remove rule: Question, Any branch · Any folder"/);
// Remove names the rule it was clicked on, even after an earlier removal moved it up.
calls.length = 0;
delivery.click(ctx, button("rule-remove", "rule0"));
delivery.click(ctx, button("rule-remove", "rule1"));
await settle();
assert.deepEqual(sent("SaveDelivery").map(c => c[3]), [[{Key: "rule.remove", Value: 0, Inherit: false}], [{Key: "rule.remove", Value: 0, Inherit: false}]]);
assert.deepEqual(rules, [{status: "question"}]);
// After the last rule's Remove, focus goes to a control that is still there.
delivery.click(ctx, button("rule-remove", "rule0"));
assert.equal(ctx.focus, '[data-key="draft"] [data-act="d-event"]');
await settle();

// Webhooks: on the All tab only. The address is a secret: it is never drawn, never in an attribute, never remembered.
const token = "T0-secret-token", addr = `https://hooks.example.invalid/services/${token}`;
const tag = (h: string, id: string) => h.match(new RegExp(`<(?:input|select|button)[^>]*id="${id}"[^>]*>`))?.[0] ?? "";
// The service menu's options, in order: value, whether selected and active, the logo drawn before the name, and the name.
const options = (h: string) => [...h.matchAll(/<button type="button" id="h-preset-opt-(\d+)" role="option" tabindex="-1" data-act="service-pick" data-value="([^"]*)" aria-selected="(true|false)"( class="active")?>(<svg[^]*?<\/svg>)<span>([^<]*)<\/span><\/button>/g)]
    .map(m => ({at: Number(m[1]), value: m[2], selected: m[3] === "true", active: !!m[4], logo: m[5], label: m[6]}));
// The service shown: exactly one option is selected, and the button shows its logo and name.
const chosen = (h: string) => {
    const picked = options(h).filter(o => o.selected);
    assert.equal(picked.length, 1, "exactly one option is selected");
    assert.equal(/<button [^>]*id="h-preset"[^>]*>(.*?)<\/button>/.exec(h)![1], `${picked[0].logo}<span>${picked[0].label}</span>`, "the button shows its logo and name");
    return picked[0].value;
};
const menuOpen = (h: string) => {
    const open = /aria-expanded="true"/.test(tag(h, "h-preset"));
    assert.equal(open, !/id="h-preset-list"[^>]* hidden/.test(h), "the list shows exactly while the button says it is open");
    return open;
};
const active = (h: string) => options(h).filter(o => o.active).map(o => o.value);
const dis = (t: string) => /\sdisabled[\s>]/.test(t);
const addressBox = {value: ""}, foldBox: any = {open: false, ontoggle: null};
const noteBox: any = {open: false, ontoggle: null};
const marks: string[] = []; // what closing the menu in place wrote to the page
const element = (id: string, more = {}) => nodes[id] = {setAttribute: (n: string, v: string) => marks.push(`${id} ${n}=${v}`), removeAttribute: (n: string) => marks.push(`${id} -${n}`), ...more};
const serviceBox: any = element("h-preset", {onkeydown: null, onkeyup: null, focused: 0, focus() { this.focused++; }});
const listBox: any = element("h-preset-list", {shown: [] as unknown[], scrollIntoView(how: unknown) { this.shown.push(how); }});
// A press as the document's capture phase sees it, with the element pressed as its target.
const pressAt = (target: object) => { const e = new Event("pointerdown"); Object.defineProperty(e, "target", {value: target}); doc.dispatchEvent(e); };
const within = (inside: string) => ({closest: (sel: string) => sel.split(", ").includes(inside) ? {} : null});
const outsideEl = {closest: () => null};
const root: any = {querySelector: (sel: string) => sel.includes("webhook.url") ? addressBox : sel === "details.events" ? foldBox : sel === "details.more" ? noteBox : sel.startsWith("#") ? nodes[sel.slice(1)] ?? null : null};
const shownAddress = () => (addressBox.value = "", delivery.rendered(root, ctx), addressBox.value); // what the person sees in the field after a render
const switchBox = {disabled: true}, whyBox = {textContent: "x"}, presetWhyBox = {textContent: "x"};
const hooks = {querySelector: (sel: string) => sel.includes("webhook.enabled") ? switchBox : sel.includes("h-preset-why") ? presetWhyBox : sel.includes("h-why") ? whyBox : null};
const hookEl = (key: string, more: object) => ({dataset: {act: "hook"}, name: "", closest: (sel: string) => sel === ".hooks" ? hooks : {dataset: {key}}, ...more}) as any;
const typeIn = (key: string, value: string, type = "input") => delivery.change(ctx, hookEl(key, {value}), type);
const toggled = (key: string, checked: boolean) => delivery.change(ctx, hookEl(key, {checked}), "change");
const saves = () => sent("SaveDelivery").map(c => (c[3] as any[]).map(x => [x.Key, x.Value]));
const reload = async () => (delivery.open(ctx), await settle());
// The Channels section as drawn now. The switch clears a notice: use delivery.render(ctx) to read one.
const hooksHTML = () => {
    showSection("channels");
    const h = delivery.render(ctx);
    assert.match(h, /data-key="webhook\.preset"/); // the webhook group is drawn, so what is missing from it is really missing
    return h;
};
// Below the group: one short line, closed, and what each agent sends inside the fold, one item each.
const copy = `<details class="more small subtle"><summary data-act="hook-note">Not every agent sends all of this.</summary><ul><li>Claude Code, Codex and Qoder send everything above.</li><li>Pi, Gemini CLI and Antigravity send without your custom headers or payload fields.</li><li>Cursor CLI sends plain JSON to the address. It sends only with the Custom service, JSON format and no custom headers.</li><li>Pi, Gemini CLI, Antigravity and Cursor CLI send webhooks only if webhooks were chosen when they were set up.</li><li>OpenCode keeps its own settings.</li></ul></details>`;

// Agent tabs draw no webhook rows, whatever their view holds; they draw a Webhooks heading and one line (below).
for (const agent of ["claude", "codex", "qoder", "pi"]) assert.doesNotMatch(whole({...deliveryView(agent), Webhook: webhookView()}, page(agent)), /webhook\./, agent);

// The group: service menu, address, Enabled, then the events inside a native details, closed at first.
html = hooksHTML();
assert.match(html, /<h2>Webhooks<\/h2>/);
assert.deepEqual(options(html).map(o => [o.value, o.label]), [["slack", "Slack"], ["discord", "Discord"], ["telegram", "Telegram"], ["lark", "Lark"], ["custom", "Custom"]]);
assert.equal(chosen(html), "slack");
assert.doesNotMatch(html, /id="h-chat"|id="h-format"/, "chat ID only for Telegram, format only for Custom");
assert.ok(html.includes(copy));
assert.ok(html.indexOf("</details>") < html.indexOf(copy) && html.indexOf(copy) < html.indexOf('data-act="open-file"'));
const foldHTML = /<details class="events">\s*<summary[^>]*>Choose events<\/summary>(.*?)<\/details>/s.exec(html)![1];
assert.deepEqual([...foldHTML.matchAll(/data-key="([^"]*)"/g)].map(m => m[1]), hookKeys(hookEvents).filter(k => k.startsWith("webhook.event."))); // this page has Qoder and a shared Cursor CLI
assert.ok(html.indexOf('data-key="webhook.enabled"') < html.indexOf('<details class="events"'), "Enabled sits above the events");
assert.match(html, /data-key="webhook\.enabled" data-hold-focus/);
// The address: a password field, always empty, no value attribute, and the system leaves what is typed alone.
let address = tag(html, "h-url");
assert.match(address, /type="password"/);
assert.doesNotMatch(address, /\svalue=/);
assert.match(address, /autocorrect="off" autocapitalize="off" spellcheck="false"/);
assert.match(address, /autocomplete="off"/);
// With no address, Enabled is off-limits and says why; typing one is enough (in place: a redraw would empty the field).
assert.ok(dis(tag(html, "h-enabled")));
assert.match(tag(html, "h-enabled"), /aria-describedby="h-why"/);
assert.match(html, /id="h-why">Enter the webhook address before turning webhooks on\.</);
typeIn("webhook.url", addr);
assert.deepEqual([switchBox.disabled, whyBox.textContent], [false, ""]);
typeIn("webhook.url", "  ");
assert.deepEqual([switchBox.disabled, whyBox.textContent], [true, "Enter the webhook address before turning webhooks on."], "blank is nothing typed");
typeIn("webhook.url", addr);
html = hooksHTML();
assert.ok(!dis(tag(html, "h-enabled")) && !html.includes("Enter the webhook address"));
assert.doesNotMatch(tag(html, "h-url"), /\svalue=/);
assert.ok(!html.includes(token), "the typed address is not in the page");
assert.equal(shownAddress(), addr, "but the field still has it");
// A redraw never saves a half-typed address: only leaving the field does.
calls.length = 0;
await redraw();
assert.deepEqual(saves().flat().filter(c => c[0] === "webhook.url"), []);
assert.equal(shownAddress(), addr);
// First enable: service, address and switch, in one save.
calls.length = 0;
toggled("webhook.enabled", true);
typeIn("webhook.url", addr, "focusout"); // the field is left before that save is done: nothing is saved twice
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "slack"], ["webhook.url", addr], ["webhook.enabled", true]]]);
assert.equal(hook.url, addr);
// Saved once: nothing typed is left, so leaving the field or Enter saves nothing more, and the field is empty.
calls.length = 0;
typeIn("webhook.url", addr, "focusout");
typeIn("webhook.url", addr, "keydown");
typeIn("webhook.url", addr, "change");
await settle();
assert.equal(sent("SaveDelivery").length, 0);
assert.equal(shownAddress(), "");
html = hooksHTML();
assert.ok(html.includes('placeholder="https://hooks.example.invalid/…"') && !html.includes(token));
// Turning off sends the switch alone.
calls.length = 0;
toggled("webhook.enabled", false);
await settle();
assert.deepEqual(saves(), [[["webhook.enabled", false]]]);

// Leaving the field saves the address by itself (as a click on the switch from another field does): once, however it is left.
calls.length = 0;
const second = `${addr}-2`;
typeIn("webhook.url", second);
typeIn("webhook.url", second, "change");
typeIn("webhook.url", second, "keydown");
typeIn("webhook.url", second, "focusout");
await settle();
assert.deepEqual(saves(), [[["webhook.url", second]]]);
assert.equal(shownAddress(), "");
// An address already stored makes Enabled available at once, and enabling then sends the service and the switch.
assert.ok(!dis(tag(hooksHTML(), "h-enabled")));
calls.length = 0;
toggled("webhook.enabled", true);
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "slack"], ["webhook.enabled", true]]]);
toggled("webhook.enabled", false);
await settle();
// Entering the Enter key alone (the browser sends no change after a redraw) saves a typed address once too.
calls.length = 0;
typeIn("webhook.url", second, "input");
await redraw();
calls.length = 0;
typeIn("webhook.url", second, "keydown");
await settle();
assert.deepEqual(saves(), [[["webhook.url", second]]]);

// Telegram is picked before there is a chat ID: nothing is saved, the Chat ID row appears, and the service and the chat ID go in one save.
calls.length = 0;
delivery.change(ctx, hookEl("webhook.preset", {value: "telegram"}), "change");
await settle();
assert.deepEqual(saves(), [], "pending, not saved");
html = hooksHTML();
assert.equal(chosen(html), "telegram", "the menu shows the pending service");
assert.deepEqual(drawn(html).filter(k => k.startsWith("webhook.")).slice(0, 4), ["webhook.preset", "webhook.url", "webhook.chatId", "webhook.enabled"]);
assert.match(html, /id="h-preset-why">Telegram also needs a chat ID\.</);
assert.doesNotMatch(tag(html, "h-preset"), /aria-describedby/, "the reason is read once, from the switch it blocks");
assert.match(tag(html, "h-enabled"), /aria-describedby="h-why"/);
assert.ok(dis(tag(html, "h-enabled")));
assert.match(html, /id="h-why">Telegram also needs a chat ID\.</);
assert.doesNotMatch(tag(html, "h-chat"), /id="h-chat"[^>]*\svalue="[^"]/);
assert.match(tag(html, "h-chat"), /autocorrect="off" autocapitalize="off" spellcheck="false"/);
typeIn("webhook.chatId", "-100200");
assert.deepEqual([switchBox.disabled, whyBox.textContent, presetWhyBox.textContent], [false, "", ""]);
await redraw();
html = hooksHTML();
assert.match(html, /id="h-chat"[^>]* value="-100200"/, "typed chat ID kept over a redraw");
assert.equal(chosen(html), "telegram", "and so is the pending service");
calls.length = 0;
typeIn("webhook.chatId", "-100200", "keydown");
typeIn("webhook.chatId", "-100200", "focusout");
typeIn("webhook.chatId", "-100200", "change");
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "telegram"], ["webhook.chatId", "-100200"]]], "saved once, with the service");
assert.match(hooksHTML(), /id="h-chat"[^>]* value="-100200"/, "now as the file has it");
assert.doesNotMatch(hooksHTML(), /Telegram also needs a chat ID\./);
// Chat ID typed and not yet left: the first enable carries it.
await reload();
calls.length = 0;
typeIn("webhook.chatId", "-100300");
toggled("webhook.enabled", true);
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "telegram"], ["webhook.chatId", "-100300"], ["webhook.enabled", true]]]);
toggled("webhook.enabled", false);
await settle();
delivery.change(ctx, hookEl("webhook.preset", {value: "custom"}), "change");
await settle();
html = hooksHTML();
assert.doesNotMatch(html, /id="h-chat"/);
assert.ok(html.includes('<option value="json" selected>JSON</option>') && html.includes(">Text</option>"));
calls.length = 0;
delivery.change(ctx, hookEl("webhook.format", {value: "text"}), "change");
await settle();
assert.deepEqual(saves(), [[["webhook.format", "text"]]]);

// The same while webhooks are already on: they stay switchable off, and a blank chat ID never saves.
const pending = async (preset = "telegram") => { calls.length = 0; delivery.change(ctx, hookEl("webhook.preset", {value: preset}), "change"); await settle(); };
const chatRow = () => /id="h-chat"/.test(hooksHTML());
Object.assign(hook, {enabled: true, preset: "slack", format: "json", chat: "", url: addr});
await reload();
await pending();
assert.deepEqual(saves(), []);
html = hooksHTML();
assert.ok(chatRow() && !dis(tag(html, "h-enabled")), "on: the chat ID row is drawn and the switch stays usable");
assert.match(html, /id="h-preset-why">Telegram also needs a chat ID\.</);
for (const blank of ["", "   "]) { // blank is nothing typed
    typeIn("webhook.chatId", blank);
    for (const type of ["change", "keydown", "focusout"]) typeIn("webhook.chatId", blank, type);
}
await settle();
assert.deepEqual(saves(), []);
typeIn("webhook.chatId", "-100500");
typeIn("webhook.chatId", "-100500", "focusout");
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "telegram"], ["webhook.chatId", "-100500"]]]);
assert.deepEqual([hook.preset, hook.chat, hook.enabled], ["telegram", "-100500", true]);
// A stored chat ID is never wiped by a blank field; picking Telegram with one stored needs no chat ID, so it saves at once.
hook.preset = "slack";
await reload();
await pending();
assert.deepEqual(saves(), [[["webhook.preset", "telegram"]]]);
typeIn("webhook.chatId", "");
typeIn("webhook.chatId", "", "focusout");
await settle();
assert.equal(hook.chat, "-100500");
// Picking the stored service again clears the pending one; so does any other service, which saves at once.
Object.assign(hook, {preset: "slack", chat: ""});
await reload();
await pending();
assert.ok(chatRow());
await pending("slack");
assert.deepEqual(saves(), []);
assert.ok(!chatRow() && chosen(hooksHTML()) === "slack");
await pending();
await pending("discord");
assert.deepEqual(saves(), [[["webhook.preset", "discord"]]]);
assert.ok(!chatRow());
// A typed chat ID is dropped with it. A save that ends meanwhile leaves the pending service alone: only a pick, a save that carried it, a conflict or a new read clears it.
Object.assign(hook, {preset: "slack", chat: ""});
await reload();
await pending();
typeIn("webhook.chatId", "-1");
await pending("slack");
await pending();
assert.ok(chatRow() && /id="h-chat"(?![^>]* value="-1")/.test(hooksHTML()), "the old entry went with the pending service");
await redraw(); // a save ends while the chat ID is blank: the service stays pending, and so does the row
assert.ok(chatRow() && chosen(hooksHTML()) === "telegram");
typeIn("webhook.chatId", "-2");
await redraw(); // ... and while one is being typed
assert.ok(chatRow() && /id="h-chat"[^>]* value="-2"/.test(hooksHTML()));
// A conflict reload and a tab change clear it, and nothing typed is saved after.
rev++; // an edit outside the app
calls.length = 0;
toggled("webhook.event.question", true);
await settle();
assert.ok(!chatRow(), "conflict");
typeIn("webhook.chatId", "-2", "focusout");
await settle();
assert.deepEqual(calls.map(c => c[0]), ["SaveDelivery", "LoadDelivery"]);
await pending();
tab("claude");
await settle();
tab("");
await settle();
assert.ok(!chatRow(), "tab change");
assert.deepEqual(saves(), []);
// The pending service goes into the first enable too.
Object.assign(hook, {enabled: false, preset: "slack", chat: "", url: addr});
await reload();
await pending();
assert.ok(dis(tag(hooksHTML(), "h-enabled")));
typeIn("webhook.chatId", "-3");
calls.length = 0;
toggled("webhook.enabled", true);
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "telegram"], ["webhook.chatId", "-3"], ["webhook.enabled", true]]]);
toggled("webhook.enabled", false);
await settle();
Object.assign(hook, {preset: "slack", chat: "", url: addr});
await reload();

// Telegram is picked, then a new address typed: the address saves alone, and the pending service and its row stay.
Object.assign(hook, {enabled: false, preset: "slack", chat: "", url: ""});
await reload();
await pending();
typeIn("webhook.url", second);
calls.length = 0;
typeIn("webhook.url", second, "focusout");
await settle();
assert.deepEqual(saves(), [[["webhook.url", second]]]);
html = hooksHTML();
assert.ok(chatRow() && chosen(html) === "telegram", "still pending after the address saved");
assert.match(html, /id="h-preset-why">Telegram also needs a chat ID\.</);
calls.length = 0;
typeIn("webhook.chatId", "-100700");
typeIn("webhook.chatId", "-100700", "focusout");
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "telegram"], ["webhook.chatId", "-100700"]]], "service and chat ID in one save");
assert.deepEqual([hook.preset, hook.chat, hook.url], ["telegram", "-100700", second]);

// A refused save keeps what was typed in the address and chat ID fields, next to the error, and leaving the field saves it again.
const refusedText = "The save was refused.";
Object.assign(hook, {enabled: false, preset: "slack", chat: "", url: ""});
await reload();
typeIn("webhook.url", second);
refuse = refusedText;
calls.length = 0;
typeIn("webhook.url", second, "focusout");
await settle();
html = delivery.render(ctx); // not hooksHTML(): its switch would clear the notice; Channels is already shown
assert.match(html, /data-key="webhook\.url"/);
assert.match(html, /The save was refused\./);
assert.ok(!html.includes(token), "the address never reaches the notice or the page");
assert.equal(shownAddress(), second, "the address is still in the field");
typeIn("webhook.url", second, "focusout");
await settle();
assert.deepEqual(saves(), [[["webhook.url", second]], [["webhook.url", second]]]);
assert.equal(shownAddress(), "", "saved: now empty");
await pending();
typeIn("webhook.chatId", "-100800");
refuse = refusedText;
calls.length = 0;
typeIn("webhook.chatId", "-100800", "focusout");
await settle();
html = hooksHTML();
assert.ok(chatRow() && /id="h-chat"[^>]* value="-100800"/.test(html) && chosen(html) === "telegram", "chat ID and service kept");
typeIn("webhook.chatId", "-100800", "focusout");
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "telegram"], ["webhook.chatId", "-100800"]], [["webhook.preset", "telegram"], ["webhook.chatId", "-100800"]]]);
assert.equal(hook.chat, "-100800");
// A refused first enable keeps the address too; the next try carries it.
Object.assign(hook, {enabled: false, preset: "slack", chat: "", url: ""});
await reload();
typeIn("webhook.url", second);
refuse = refusedText;
toggled("webhook.enabled", true);
await settle();
assert.equal(shownAddress(), second);
calls.length = 0;
toggled("webhook.enabled", true);
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "slack"], ["webhook.url", second], ["webhook.enabled", true]]]);
toggled("webhook.enabled", false);
await settle();
// A number refused keeps no text: the stored value shows again.
stored.delaySeconds = 4;
await reload();
number("delaySeconds", "7", "input");
refuse = refusedText;
number("delaySeconds", "7", "focusout");
await settle();
assert.equal(shown("delaySeconds"), "4");
Object.assign(hook, {preset: "slack", chat: "", url: addr});
await reload();

// A stored service or format that is empty or unknown shows as the menu's own value, never as another choice.
for (const preset of ["", "teams"]) {
    hook.preset = preset;
    hook.format = preset ? "xml" : "";
    await reload();
    html = hooksHTML();
    assert.equal(chosen(html), preset, `preset ${preset}`); // the only selected option
    assert.deepEqual(options(html).map(o => [o.value, o.label]).slice(0, 2), [[preset, preset], ["slack", "Slack"]], `preset ${preset}`);
    assert.equal(options(html).length, 6, `preset ${preset}`);
    hook.preset = "custom";
    await reload();
    assert.ok(hooksHTML().includes(hook.format ? '<option value="xml" selected>xml</option>' : '<option value="" selected></option>'), `format ${hook.format}`);
}
hook.preset = "slack";
hook.format = "json";

// The service menu, a select-only combobox: a button named by the Service label, closed at first, with a logo before each name.
Object.assign(hook, {enabled: false, preset: "slack", format: "json", chat: "", url: addr});
await reload();
html = hooksHTML();
assert.ok(!menuOpen(html));
assert.match(tag(html, "h-preset"), /^<button type="button" id="h-preset" role="combobox" tabindex="0" data-act="service" aria-haspopup="listbox" aria-expanded="false" aria-controls="h-preset-list">$/);
assert.match(html, /<label class="name" for="h-preset">Service<\/label>/);
assert.match(html, /<span id="h-preset-list" class="svc-list" role="listbox" aria-label="Service" data-hold-focus hidden>/);
// Discord's and Telegram's marks in their colours; Slack, Lark and Custom share the neutral icon.
const logo = Object.fromEntries(options(html).map(o => [o.value, o.logo]));
assert.match(logo.discord, /fill="#5865F2"/);
assert.match(logo.telegram, /fill="#26A5E4"/);
assert.ok(logo.slack === logo.lark && logo.lark === logo.custom && logo.discord !== logo.telegram && ![logo.discord, logo.telegram].includes(logo.slack));
// Arrows, Home, End and a letter move the active option and save nothing; the first Down opens on the service shown.
const press = (key: string) => delivery.serviceKey(ctx, key);
calls.length = 0;
assert.equal(press("ArrowDown"), true);
html = hooksHTML();
assert.ok(menuOpen(html));
assert.deepEqual([active(html), options(html).length], [["slack"], 5]);
assert.match(tag(html, "h-preset"), /aria-activedescendant="h-preset-opt-0"/);
for (const [key, want] of [["ArrowDown", "discord"], ["ArrowDown", "telegram"], ["ArrowUp", "discord"], ["End", "custom"], ["ArrowDown", "custom"],
    ["Home", "slack"], ["ArrowUp", "slack"], ["l", "lark"], ["T", "telegram"], ["x", "telegram"], ["c", "custom"], ["s", "slack"]]) {
    assert.equal(press(key), true, key);
    html = hooksHTML();
    assert.deepEqual(active(html), [want], key);
    assert.match(tag(html, "h-preset"), new RegExp(`aria-activedescendant="h-preset-opt-${options(html).find(o => o.value === want)!.at}"`), key);
    assert.equal(chosen(html), "slack", key); // the shown service stays until a pick
}
assert.equal(press("Tab"), false, "Tab is left to the browser");
assert.ok(!menuOpen(hooksHTML()), "and closes the menu");
press("ArrowDown");
// Escape closes it, saving nothing; closed, Escape and a letter with no option are not used.
assert.equal(press("Escape"), true);
assert.ok(!menuOpen(hooksHTML()));
assert.deepEqual([press("Escape"), press("q")], [false, false]);
await settle();
assert.deepEqual(calls, [], "moving and closing save nothing");
// Enter opens it, then picks: one save, through the service path, and the menu closes with focus on its button.
assert.equal(press("Enter"), true);
assert.ok(menuOpen(hooksHTML()));
press("ArrowDown");
ctx.focus = undefined;
assert.equal(press("Enter"), true);
assert.equal(ctx.focus, "#h-preset");
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "discord"]]]);
html = hooksHTML();
assert.ok(!menuOpen(html) && chosen(html) === "discord");
// Picking the service shown saves nothing, by Enter, by Space or by a click.
calls.length = 0;
press(" ");
assert.deepEqual(active(hooksHTML()), ["discord"], "Space opens it on the service shown");
press(" ");
delivery.click(ctx, button("service"));
assert.ok(menuOpen(hooksHTML()), "a click on the button opens it");
delivery.click(ctx, {dataset: {act: "service-pick", value: "discord"}, closest: () => null} as any);
await settle();
assert.deepEqual(calls, []);
assert.ok(!menuOpen(hooksHTML()));
// A click on another option saves it once.
delivery.click(ctx, button("service"));
delivery.click(ctx, button("service"));
assert.ok(!menuOpen(hooksHTML()), "a second click on the button closes it");
delivery.click(ctx, button("service"));
delivery.click(ctx, {dataset: {act: "service-pick", value: "lark"}, closest: () => null} as any);
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "lark"]]]);
assert.ok(!menuOpen(html = hooksHTML()) && chosen(html) === "lark");
// A redraw keeps the menu open on the same option.
calls.length = 0;
press("ArrowDown");
press("Home");
await redraw();
html = hooksHTML();
assert.ok(menuOpen(html) && active(html)[0] === "slack", "a redraw keeps it open as it was");
assert.deepEqual(saves(), [[["replaceBanner", true]]], "only the redraw's own save");
press("Escape");
// A press outside closes it where it is drawn and saves nothing, through one capture listener that goes with the menu.
hook.preset = "slack";
await reload();
// Real events on Node's EventTarget and no focus events: closing never waits on where focus goes.
calls.length = captured.length = marks.length = 0;
delivery.click(ctx, button("service"));
shownAddress(); // drawn
assert.ok(menuOpen(hooksHTML()));
assert.deepEqual(captured, [true], "one listener, in the capture phase");
pressAt(within(".svc"));
pressAt(within('label[for="h-preset"]'));
assert.ok(menuOpen(hooksHTML()) && !marks.length, "a press on the menu, its button or its label is left to their click");
pressAt(outsideEl);
assert.ok(!menuOpen(hooksHTML()));
assert.deepEqual(marks, ["h-preset aria-expanded=false", "h-preset -aria-activedescendant", "h-preset-list hidden="], "closed in place, with no redraw");
marks.length = 0;
pressAt(outsideEl);
assert.deepEqual(marks, [], "the listener went with the menu");
// Closed any other way, the next draw takes the listener away.
delivery.click(ctx, button("service"));
shownAddress();
press("Escape");
shownAddress();
pressAt(outsideEl);
assert.deepEqual(marks, []);
// A click on the button toggles the menu once, focus or not: a press on it is not outside, and its click opens or closes.
delivery.click(ctx, button("service"));
shownAddress();
pressAt(within(".svc"));
serviceBox.focused = 0;
delivery.click(ctx, button("service"));
assert.ok(!menuOpen(hooksHTML()), "one click closes it");
shownAddress();
assert.equal(serviceBox.focused, 1, "a click that closes it leaves focus on its button too (WebKit moved it to main)");
serviceBox.focused = 0;
pressAt(within(".svc"));
delivery.click(ctx, button("service"));
assert.ok(menuOpen(hooksHTML()), "one click opens it");
// Opened by a click, its button takes focus once, for the keys; later draws leave focus alone.
listBox.shown.length = 0;
shownAddress();
shownAddress();
assert.equal(serviceBox.focused, 1);
// Each draw while open brings the list into view, at the nearest edge, so it never runs off the bottom; closed, none does.
assert.deepEqual(listBox.shown, [{block: "nearest"}, {block: "nearest"}]);
press("Escape");
shownAddress();
assert.equal(listBox.shown.length, 2);
// Drawn, the button takes the keys (Enter included, which main.ts passes on alone); a key it uses never also clicks it.
let prevented = 0;
const key = (k: string, more = {}) => serviceBox.onkeydown({key: k, altKey: false, ctrlKey: false, metaKey: false, shiftKey: false, preventDefault: () => prevented++, ...more});
key("ArrowDown"); // opens
key("ArrowDown", {metaKey: true}); // a shortcut is left alone
key("ArrowDown", {ctrlKey: true});
key("s", {altKey: true});
assert.equal(prevented, 1);
assert.deepEqual(active(hooksHTML()), ["slack"]);
// Alt+Down opens without moving; Alt+Up closes and, unlike the APG's Alt+Up, saves nothing: no save comes from an arrow.
key("ArrowDown");
key("ArrowDown", {altKey: true});
assert.deepEqual(active(hooksHTML()), ["discord"]);
key("ArrowUp", {altKey: true});
assert.ok(!menuOpen(hooksHTML()));
key("ArrowDown", {altKey: true});
assert.ok(menuOpen(html = hooksHTML()) && active(html)[0] === "slack");
assert.equal(prevented, 5);
// Tab and Shift+Tab close it where it is drawn, save nothing, and let focus move on.
for (const shiftKey of [false, true]) {
    if (!menuOpen(hooksHTML())) key("Enter");
    marks.length = 0;
    prevented = 0;
    key("Tab", {shiftKey});
    assert.ok(prevented === 0 && !menuOpen(hooksHTML()) && marks.includes("h-preset aria-expanded=false"), `shift ${shiftKey}`);
}
// A button clicks on Space's keyup: the menu takes that keyup, so Space acts once.
prevented = 0;
serviceBox.onkeyup({key: " ", preventDefault: () => prevented++});
serviceBox.onkeyup({key: "Enter", preventDefault: () => prevented++});
assert.equal(prevented, 1);
await settle();
assert.deepEqual(calls, [], "none of this saves");
// Telegram picked from the menu with no chat ID still waits: nothing is saved, and the Chat ID row appears.
Object.assign(hook, {preset: "slack", chat: ""});
await reload();
calls.length = 0;
press("t");
press("Enter");
await settle();
assert.deepEqual(saves(), []);
html = hooksHTML();
assert.ok(chatRow() && chosen(html) === "telegram" && !menuOpen(html));
assert.match(html, /id="h-preset-why">Telegram also needs a chat ID\.</);
// Picking the pending Telegram again keeps it and the chat ID being typed for it.
typeIn("webhook.chatId", "-4");
press("Enter");
press("Enter");
await settle();
assert.deepEqual(saves(), []);
html = hooksHTML();
assert.ok(chosen(html) === "telegram" && /id="h-chat"[^>]* value="-4"/.test(html) && !menuOpen(html));
press("Home");
press("Enter"); // the stored service again clears it
await settle();
assert.deepEqual(saves(), []);
assert.ok(!chatRow() && chosen(hooksHTML()) === "slack");
// Slack, Discord, Slack, faster than a save lands: the service shown is the one in flight, so Slack is saved last.
let land!: () => void;
gate = new Promise<void>(done => { land = done; });
press("ArrowDown");
press("ArrowDown");
press("Enter");
html = hooksHTML();
assert.equal(chosen(html), "discord", "the service being saved is shown");
press("Enter");
press("Enter"); // Discord again while it is still being saved: nothing more
press("Enter");
press("ArrowUp");
press("Enter");
land();
gate = Promise.resolve();
await settle();
assert.deepEqual(saves(), [[["webhook.preset", "discord"]], [["webhook.preset", "slack"]]]);
assert.equal(hook.preset, "slack");
assert.equal(chosen(hooksHTML()), "slack");

// An address with a variable says where it must be set.
const variableNote = "The address uses a variable. It must be set where the agent runs.";
hook.variable = true;
await reload();
html = hooksHTML();
assert.ok(html.includes(variableNote));
assert.match(tag(html, "h-url"), /aria-describedby="h-url-var"/);
assert.match(html, /id="h-url-var"[^>]*>The address uses a variable/);
hook.variable = false;
await reload();
assert.ok(!hooksHTML().includes(variableNote));

// Events: one switch each; a switch whose event is off is disabled and says so, tied to it.
hook.off.add("plan_ready");
await reload();
html = hooksHTML();
assert.ok(dis(tag(html, "h-ev-plan_ready")));
assert.match(tag(html, "h-ev-plan_ready"), /aria-describedby="h-off-plan_ready"/);
assert.match(html, /id="h-off-plan_ready"[^>]*>This event is off\.</);
assert.ok(!dis(tag(html, "h-ev-question")) && !html.includes('id="h-off-question"'));
assert.equal((html.match(/This event is off\./g) ?? []).length, 1);
hook.off.clear();
calls.length = 0;
toggled("webhook.event.question", false);
await settle();
assert.deepEqual(saves(), [[["webhook.event.question", false]]]);
assert.ok(!/id="h-ev-question"[^>]* checked/.test(hooksHTML()));
// Agent error is for Qoder, Agent stopped for Cursor CLI on the shared file.
const rowsFor = (observers: any[]) => drawn(deliveryHTML(deliveryView(""), {...page("", true, observers), section: "channels"})).filter(k => k.startsWith("webhook.event."));
assert.deepEqual(rowsFor([]), hookKeys().filter(k => k.startsWith("webhook.event.")));
assert.deepEqual(rowsFor([seen("qoder")]).slice(8), ["webhook.event.agent_error"]);
assert.deepEqual(rowsFor([seen("cursor")]).slice(8), ["webhook.event.agent_stopping"]);
assert.deepEqual(rowsFor([seen("cursor", false), seen("pi"), seen("opencode")]).slice(8), []);
assert.deepEqual(rowsFor([seen("qoder"), seen("cursor")]).slice(8), ["webhook.event.agent_error", "webhook.event.agent_stopping"]);

// The fold: closed at first, and once opened it stays open across redraws, tabs and views.
delivery.rendered(root, ctx);
assert.doesNotMatch(hooksHTML(), /<details class="events" open>/);
foldBox.open = true;
foldBox.ontoggle();
await redraw();
assert.match(hooksHTML(), /<details class="events" open>/);
tab("claude");
await settle();
tab("");
await settle();
assert.match(hooksHTML(), /<details class="events" open>/);
foldBox.open = false;
foldBox.ontoggle();
assert.doesNotMatch(hooksHTML(), /<details class="events" open>/);
// The note on what each agent sends folds the same way, on its own: opening it leaves the events fold shut.
delivery.rendered(root, ctx);
noteBox.open = true;
noteBox.ontoggle();
html = hooksHTML();
assert.match(html, /<details class="more small subtle" open>/);
assert.doesNotMatch(html, /<details class="events" open>/);
tab("claude");
await settle();
tab("");
await settle();
assert.match(hooksHTML(), /<details class="more small subtle" open>/);
noteBox.open = false;
noteBox.ontoggle();
assert.doesNotMatch(hooksHTML(), /<details class="more small subtle" open>/);

// A conflict drops what was typed: neither shown afterwards nor saved over the new file.
// Telegram is stored, so the Chat ID row is drawn before and after the reload and the typed ID could show.
Object.assign(hook, {preset: "telegram", chat: ""});
await reload();
typeIn("webhook.url", `${addr}-3`);
typeIn("webhook.chatId", "-100999");
assert.match(hooksHTML(), /id="h-chat"[^>]* value="-100999"/, "typed chat ID drawn before the conflict");
rev++; // an edit outside the app
calls.length = 0;
delivery.change(ctx, control("field", "replaceBanner", {checked: true}), "change");
await settle();
assert.equal(shownAddress(), "");
html = hooksHTML();
assert.match(html, /id="h-chat"/, "the row is still drawn, so the next check can fail");
assert.doesNotMatch(html, /value="-100999"/);
typeIn("webhook.url", `${addr}-3`, "focusout");
typeIn("webhook.chatId", "-100999", "focusout");
await settle();
assert.deepEqual(calls.map(c => c[0]), ["SaveDelivery", "LoadDelivery"]);
Object.assign(hook, {preset: "slack", chat: ""});
await reload();

// Nothing the address held went to storage.
assert.ok(!JSON.stringify(remembered).includes("secret") && !JSON.stringify(remembered).includes("hooks.example"));

// Use default on an agent tab removes its override, and focus goes to the field.
tab("claude");
await settle();
showSection("filters");
html = delivery.render(ctx);
assert.equal(picked(html), "claude");
assert.match(html, /Use default/); // teamMode's, on Filters: the check after the click can fail
assert.equal(store.get("delivery-agent"), "claude");
calls.length = 0;
delivery.click(ctx, button("inherit", "teamMode"));
assert.equal(ctx.focus, '[data-key="teamMode"] [data-act="field"]');
await settle();
assert.deepEqual(sent("SaveDelivery"), [["SaveDelivery", "claude", `r${rev - 1}`, [{Key: "teamMode", Inherit: true}]]]);
showSection("filters");
assert.doesNotMatch(delivery.render(ctx), /Use default/);
// Edited and put back as it was: leaving it saves nothing, and Use default then shows the value All gives.
overridden.claude.add("questionCooldownAfterTask");
tab("claude");
await settle();
calls.length = 0;
number("questionCooldownAfterTask", "28", "input");
number("questionCooldownAfterTask", "20", "input");
number("questionCooldownAfterTask", "20", "focusout");
await settle();
assert.equal(sent("SaveDelivery").length, 0);
number("questionCooldownAfterTask", "28", "input");
number("questionCooldownAfterTask", "20", "input"); // put back, and not left
stored.questionCooldownAfterTask = 12; // what All gives once the override is gone
delivery.click(ctx, button("inherit", "questionCooldownAfterTask"));
await settle();
assert.deepEqual(sent("SaveDelivery").map(c => c[3]), [[{Key: "questionCooldownAfterTask", Inherit: true}]]);
assert.equal(shown("questionCooldownAfterTask"), "12");

// A save refused because the file changed reloads it and says the change was dropped; nothing is retried.
showSection("filters"); // before the conflict: the switch would clear its notice
rev++; // an edit outside the app
calls.length = 0;
number("questionCooldownAfterTask", "4", "input"); // being typed: dropped with the rest, never saved over the new file
delivery.change(ctx, control("field", "teamMode", {value: "never"}), "change");
delivery.change(ctx, control("field", "textReplyAlerts", {checked: false}), "change");
await settle();
number("questionCooldownAfterTask", "4", "focusout");
await settle();
assert.deepEqual(calls.map(c => c[0]), ["SaveDelivery", "LoadDelivery"]);
assert.match(delivery.render(ctx), /<strong>Settings changed outside the app\.<\/strong> They have been reloaded\. Text typed in a field and not saved yet was dropped\. Type it again if you still want it\.<\/span><\/p>/);
assert.doesNotMatch(delivery.render(ctx), /title(?!=")/); // the word, not the tabs' title attributes

// After a Delivery save, opening Sounds reads again before its next save, which carries the new revision.
calls.length = 0;
delivery.change(ctx, control("field", "teamMode", {value: "never"}), "change");
await settle();
sounds.refresh(ctx);
sounds.change(ctx, {dataset: {act: "enabled"}, name: "", checked: false, closest: () => ({dataset: {key: "question"}})} as any, "change");
await settle();
assert.deepEqual(calls.map(c => c[0]), ["SaveDelivery", "Load", "Save"]);
assert.equal(sent("Save")[0][2], `r${rev - 1}`);
assert.doesNotMatch(sounds.render(ctx), /changed outside/);
// Putting a number back to the file's value while its own save is still waiting must still save it.
stored.delaySeconds = 5;
await reload(); // the Claude Code tab
let release!: () => void;
gate = new Promise<void>(done => { release = done; });
calls.length = 0;
number("delaySeconds", "9", "input");
number("delaySeconds", "9", "change");
number("delaySeconds", "5", "input");
number("delaySeconds", "5", "focusout");
release();
gate = Promise.resolve();
await settle();
assert.deepEqual(sent("SaveDelivery").map(c => (c[3] as any[])[0].Value), [9, 5]);
assert.equal(stored.delaySeconds, 5);
// With nothing waiting, the value as the file has it is still not saved again.
calls.length = 0;
number("delaySeconds", "6", "input");
number("delaySeconds", "5", "input");
number("delaySeconds", "5", "focusout");
await settle();
assert.equal(sent("SaveDelivery").length, 0);

// Add twice while the first save is still being written: one rule.
tab("");
await settle();
delivery.change(ctx, control("d-event", "draft", {value: "api_error"}), "change");
gate = new Promise<void>(done => { release = done; });
calls.length = 0;
const before = rules.length;
delivery.click(ctx, button("rule-add", "draft"));
delivery.click(ctx, button("rule-add", "draft"));
release();
gate = Promise.resolve();
await settle();
assert.deepEqual(sent("SaveDelivery").map(c => c[3]), [[{Key: "rule.add", Value: {status: "api_error"}, Inherit: false}]]);
assert.equal(rules.length, before + 1);
// Add works again afterwards.
delivery.change(ctx, control("d-event", "draft", {value: "question"}), "change");
delivery.click(ctx, button("rule-add", "draft"));
await settle();
assert.equal(rules.length, before + 2);
tab("claude");
await settle();

// The footer button opens the shared settings file. It is drawn on All and on tabs that use that file, not on a
// tab with a file of its own (a Pi that sets its own file has SharedFile false). Qoder's flag is always false: it still uses the shared file.
const open = "Open settings file";
for (const [agent, observers, want] of [["", [], true], ["claude", [], true], ["codex", [], true],
    ["qoder", [{Agent: "qoder", SharedFile: true}], true], ["pi", [{Agent: "pi", SharedFile: true}], true],
    ["pi", [{Agent: "pi", SharedFile: false}], false], ["pi", [], false], ["qoder", [{Agent: "qoder", SharedFile: false}], true]] as const) {
    html = deliveryHTML(deliveryView(agent), page(agent, true, [...observers]));
    assert.equal(html.includes(`data-act="open-file"`), want, `${agent} ${JSON.stringify(observers)}`);
    if (want) assert.match(html, new RegExp(`<button class="btn" data-act="open-file"><i-open/>${open}</button>`));
    assert.doesNotMatch(html, /class="small subtle footnote"/); // the engine line is in the note
}
// A click sends nothing: the path is the app's to find. A refusal is shown as a notice.
showSection("channels"); // before the click: the switch would clear its notice
calls.length = 0;
delivery.click(ctx, button("open-file"));
await settle();
assert.deepEqual(calls, [["OpenSettingsFile"]]);
openRefused = "There is no settings file yet. Open Sounds once to create it.";
delivery.click(ctx, button("open-file"));
await settle();
assert.match(delivery.render(ctx), /<p class="notice[^"]*[^>]*>(?:(?!<\/p>).)*There is no settings file yet\. Open Sounds once to create it\./s);
openRefused = "";
delivery.click(ctx, button("reload")); // the next action clears the notice
await settle();
assert.doesNotMatch(delivery.render(ctx), /There is no settings file yet/);

// Routing: the scope menu, the section switch, the two links and the fallback.
calls.length = 0;
tab("");
await settle();
assert.deepEqual(sent("LoadDelivery"), [["LoadDelivery", ""]]); // an agent change reads once, as before
// A section switch reads and saves nothing, and draws the other section.
showSection("filters");
html = delivery.render(ctx);
assert.ok(html.includes("<h2>Mute rules</h2>") && !html.includes("<h2>Webhooks</h2>"));
calls.length = 0;
showSection("channels");
await settle();
assert.deepEqual(calls, []);
html = delivery.render(ctx);
assert.ok(html.includes("<h2>Webhooks</h2>") && !html.includes("Mute rules"));
// The add row's text and a chosen Telegram survive a switch; an agent change drops Telegram and keeps the text.
showSection("filters");
delivery.change(ctx, draft("d-folder", "keep-me"), "input");
showSection("channels");
delivery.change(ctx, hookEl("webhook.preset", {value: "telegram"}), "change");
assert.equal(chosen(hooksHTML()), "telegram");
showSection("filters");
assert.match(delivery.render(ctx), /data-act="d-folder" value="keep-me"/);
assert.equal(chosen(hooksHTML()), "telegram");
tab("claude");
await settle();
tab("");
await settle();
assert.equal(chosen(html = hooksHTML()), "slack");
showSection("filters");
assert.match(delivery.render(ctx), /data-act="d-folder" value="keep-me"/);
delivery.change(ctx, draft("d-folder", ""), "input");
// A number refused on one section is not left behind by a switch: the stored value shows, with no Not saved.
showSection("timing");
number("delaySeconds", "99", "input");
number("delaySeconds", "99", "focusout");
await settle();
assert.match(delivery.render(ctx), /Not saved\. Use a whole number from 0 to 25\./);
showSection("filters");
showSection("timing");
html = delivery.render(ctx);
assert.match(html, new RegExp(`id="d-delaySeconds"[^>]* value="${stored.delaySeconds ?? 0}"`));
assert.doesNotMatch(html, /Not saved/);
// Nothing to switch before the agents are known, on an observer that is not managed, or when the read failed.
const installs = ctx.installs;
ctx.installs = null;
html = delivery.render(ctx);
assert.ok(!html.includes('data-act="scope"') && !html.includes('name="delivery-section"'));
ctx.installs = installs;
html = delivery.render(ctx);
assert.ok(html.includes('data-act="scope"') && html.includes('name="delivery-section"'));
const observers = ctx.observers;
ctx.observers = observers.map((o: any) => o.Agent === "pi" ? {Agent: "pi", State: "unmanaged", Reason: "Pi is not set up here."} : o);
tab("pi");
await settle();
html = delivery.render(ctx);
assert.ok(html.includes("Pi is not set up here.") && html.includes('data-act="scope"') && !html.includes('name="delivery-section"'));
ctx.observers = observers;
loadFails = true;
tab("qoder");
await settle();
html = delivery.render(ctx);
assert.ok(html.includes("The settings file could not be read.") && html.includes('data-act="scope"') && !html.includes('name="delivery-section"'));
loadFails = false;
delivery.click(ctx, button("reload"));
await settle();
assert.ok(delivery.render(ctx).includes('name="delivery-section"'));
// The in-page links choose the agent, read it once, remember it, and send focus back to the menu.
tab("");
await settle();
showSection("filters");
assert.ok(delivery.render(ctx).includes('data-act="show-claude"'));
calls.length = 0;
remembered.length = 0;
ctx.focus = "";
delivery.click(ctx, button("show-claude"));
await settle();
assert.deepEqual(sent("LoadDelivery"), [["LoadDelivery", "claude"]]);
assert.deepEqual(remembered.filter(r => r[0] === "delivery-agent"), [["delivery-agent", "claude"]]);
assert.equal(ctx.focus, '[data-act="scope"] input:checked');
assert.equal(picked(delivery.render(ctx)), "claude");
showSection("filters");
assert.ok(delivery.render(ctx).includes('data-act="show-all"'));
calls.length = 0;
remembered.length = 0;
ctx.focus = "";
delivery.click(ctx, button("show-all"));
await settle();
assert.deepEqual(sent("LoadDelivery"), [["LoadDelivery", ""]]);
assert.deepEqual(remembered.filter(r => r[0] === "delivery-agent"), [["delivery-agent", ""]]);
assert.equal(ctx.focus, '[data-act="scope"] input:checked');
assert.equal(picked(delivery.render(ctx)), "");
// The section asked for is kept across agents: Pi has no Timing, so Filters shows there, and All shows Timing again.
showSection("timing");
tab("pi");
await settle();
html = delivery.render(ctx);
assert.match(html, /name="delivery-section" value="filters" checked/);
assert.doesNotMatch(html, /name="delivery-section" value="timing"/);
tab("");
await settle();
assert.match(delivery.render(ctx), /name="delivery-section" value="timing" checked/);

// The note shows on every tab and section. One close hides it on all of them until the app updates (a different version
// stored shows it again); the toggle by the heading, on any tab, brings it back everywhere.
const {version} = await import("../src/about.ts");
const intro = "Gemini CLI, Antigravity, Cursor CLI and OpenCode ignore timing and filters and always notify at once. An older engine may also ignore some of these settings.";
const toggle = (h: string) => /<div class="lbl"><h1>Routing<\/h1><button class="iconbtn" data-act="notes" aria-label="Notes" aria-pressed="(true|false)"/.exec(h)?.[1];
// Every tab and section: [tab/section, note drawn, toggle state].
const everywhere = async () => {
    const out: [string, boolean, string | undefined][] = [];
    for (const [a, secs] of [["", ["timing", "filters", "channels"]], ["claude", ["timing", "filters", "channels"]], ["pi", ["filters", "channels"]]] as const) {
        tab(a);
        await settle();
        for (const sec of secs) {
            showSection(sec);
            const h = delivery.render(ctx);
            assert.match(h, new RegExp(`name="delivery-section" value="${sec}" checked`), `${a} ${sec}`);
            out.push([`${a || "all"}/${sec}`, h.includes(intro), toggle(h)]);
        }
    }
    return out;
};
html = delivery.render(ctx);
assert.match(html, /<p class="notice soft">(?:(?!<\/p>).)*Gemini CLI, Antigravity(?:(?!<\/p>).)*data-act="close-note" data-note="routing-intro-closed" aria-label="Close Routing note"/s);
let all = await everywhere();
assert.deepEqual(all.filter(([, note, t]) => !note || t !== "true"), [], "open: the note and a pressed toggle on every tab and section");
tab("claude");
await settle();
showSection("channels");
delivery.click(ctx, {dataset: {act: "close-note", note: "routing-intro-closed"}, closest: () => null} as any);
assert.equal(store.get("routing-intro-closed"), version, "closing stores the app version");
assert.equal(ctx.focus, '[data-act="notes"]');
all = await everywhere();
assert.deepEqual(all.filter(([, note, t]) => note || t !== "false"), [], "one close hides it on every tab and section; the toggle stays");
tab("pi");
await settle();
delivery.click(ctx, button("notes"));
all = await everywhere();
assert.deepEqual(all.filter(([, note, t]) => !note || t !== "true"), [], "Notes on any tab brings it back everywhere");
delivery.click(ctx, button("notes"));
assert.ok(!delivery.render(ctx).includes(intro), "Notes hides it again");
store.set("routing-intro-closed", "0.0.1");
assert.ok(delivery.render(ctx).includes(intro), "closed on another version: an update shows it again");
store.set("routing-intro-closed", intro);
assert.ok(delivery.render(ctx).includes(intro), "the old stored text counts as another version");
// An unmanaged tab draws its reason, not the note: no toggle there.
ctx.observers = observers.map((o: any) => o.Agent === "pi" ? {Agent: "pi", State: "unmanaged", Reason: "Pi is not set up here."} : o);
tab("pi");
await settle();
html = delivery.render(ctx);
assert.ok(html.includes("Pi is not set up here.") && !html.includes(intro) && !html.includes('data-act="notes"'), "unmanaged: no note, no toggle");
ctx.observers = observers;
tab("");
await settle();
// A load error draws no note and no toggle.
loadFails = true;
tab("qoder");
await settle();
html = delivery.render(ctx);
assert.ok(html.includes("The settings file could not be read.") && !html.includes(intro) && !html.includes('data-act="notes"'), "load error: no note, no toggle");
loadFails = false;
tab("");
await settle();
store.delete("routing-intro-closed");

// Every other Routing banner closes too, until the app updates, each under its own key; errors never close.
const noteOf = (h: string, text: string) => h.match(new RegExp(`<p class="notice[^"]*">(?:(?!</p>).)*${text}(?:(?!</p>).)*</p>`, "s"))?.[0];
const closeOn = (note: string) => delivery.click(ctx, {dataset: {act: "close-note", note}, closest: () => null} as any);
{
    // The other settings file, one note per agent: closing Pi's keeps Cursor's, in the notice's own look.
    ctx.observers = [seen("cursor", false), seen("pi", false)];
    tab("");
    await settle();
    html = delivery.render(ctx);
    const piNote = noteOf(html, "Pi uses another settings file")!;
    assert.match(piNote, /^<p class="notice"><span>[^<]*<\/span><button class="iconbtn close" data-act="close-note" data-note="routing-other-file-closed:pi" aria-label="Close Pi settings file note"/);
    closeOn("routing-other-file-closed:pi");
    assert.equal(store.get("routing-other-file-closed:pi"), version);
    assert.equal(ctx.focus, 'input[name="delivery-section"]:checked', "focus goes to the section bar above: the close button is gone");
    html = delivery.render(ctx);
    assert.ok(!noteOf(html, "Pi uses another settings file") && noteOf(html, "Cursor CLI uses another settings file"), "only Pi's closes");
    assert.ok(html.includes(intro), "the Routing note stays");
    delivery.click(ctx, button("notes"));
    delivery.click(ctx, button("notes"));
    assert.ok(!noteOf(delivery.render(ctx), "Pi uses another settings file"), "the Notes toggle leaves it closed");
    store.set("routing-other-file-closed:pi", "0.0.1");
    assert.ok(noteOf(delivery.render(ctx), "Pi uses another settings file"), "closed on another version: an update shows it again");
    // Why a tab has no settings, per agent.
    ctx.observers = [{Agent: "pi", State: "unmanaged", Reason: "Pi is not set up here.", SharedFile: false}];
    tab("pi");
    await settle();
    assert.match(noteOf(delivery.render(ctx), "Pi is not set up here")!, /data-note="routing-reason-closed:pi" aria-label="Close Pi setup note"/);
    closeOn("routing-reason-closed:pi");
    assert.equal(store.get("routing-reason-closed:pi"), version);
    assert.equal(ctx.focus, '[data-act="scope"] input:checked', "focus goes to the agent tabs");
    assert.ok(!delivery.render(ctx).includes("Pi is not set up here."), "closed");
    store.set("routing-reason-closed:pi", "0.0.1");
    assert.ok(delivery.render(ctx).includes("Pi is not set up here."), "another version shows it again");
    // A load error and a refused save have no close button.
    ctx.observers = observers;
    loadFails = true;
    tab("qoder");
    await settle();
    html = delivery.render(ctx);
    assert.ok(noteOf(html, "could not be read") && !noteOf(html, "could not be read")!.includes("close-note"), "a load error cannot be closed");
    loadFails = false;
    tab("");
    await settle();
    refuse = "disk full";
    delivery.change(ctx, control("field", "onlyWhenUnfocused", {checked: true}), "change");
    await settle();
    html = delivery.render(ctx);
    assert.ok(noteOf(html, "disk full") && !noteOf(html, "disk full")!.includes("close-note"), "a refused save cannot be closed");
    for (const k of ["routing-other-file-closed:pi", "routing-reason-closed:pi"]) store.delete(k);
}
console.log("delivery ok");
