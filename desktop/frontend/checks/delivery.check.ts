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
let rev = 1, refuse = "";
const stored: Record<string, unknown> = {}; // what the file holds for all agents
const overridden: Record<string, Set<string>> = {claude: new Set(["teamMode"])};
let rules: object[] = [{gitBranch: "main", folder: "scratch"}];
const deliveryView = (Agent: string, os = "darwin") => ({Path: "/c/config.json", Revision: `r${rev}`, Agent,
    Fields: keys[os][Agent].map(Key => ({Key, Value: stored[Key] ?? defaults[Key] ?? false, Overridden: !!overridden[Agent]?.has(Key)})),
    Rules: Agent ? null : structuredClone(rules), Webhook: null});
const current = (revision: string) => {
    const error = refuse || (revision === `r${rev}` ? "" : "x.json: ConfigConflict");
    refuse = "";
    if (error) throw new Error(error);
    rev++;
};
Object.assign(globalThis, {
    HTMLElement: class {},
    App: {
        LoadDelivery: async (a: string) => (calls.push(["LoadDelivery", a]), deliveryView(a)),
        SaveDelivery: async (a: string, revision: string, changes: any[]) => {
            calls.push(["SaveDelivery", a, revision, changes]);
            current(revision);
            for (const c of changes) {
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
    },
});
const fake = `data:text/javascript,export const App = globalThis.App, Browser = {}, Clipboard = {};
    export const ObserverState = {ObserverManaged: "managed"};
    export const State = {Ready: "ready", NoHelper: "no-helper", Original: "original", Absent: "absent", NotDownloaded: "not-downloaded"};`;
registerHooks({
    resolve(specifier, context, next) {
        if (specifier.includes("/bindings/") || specifier === "@wailsio/runtime") return {url: fake, shortCircuit: true};
        if (specifier.endsWith(".svg")) return {url: "data:text/javascript,export default ''", shortCircuit: true};
        return next(/^\.\/[a-z]+$/i.test(specifier) ? `${specifier}.ts` : specifier, context);
    },
});
const {deliveryHTML} = await import("../src/deliveryrows.ts");
const delivery = await import("../src/delivery.ts");
const sounds = await import("../src/sounds.ts");

const store = new Map<string, string>();
const seen = (Agent: string, SharedFile = true) => ({Agent, State: "managed", Reason: "", SharedFile});
const ctx: any = {installs: [{Agent: "claude", State: "ready"}, {Agent: "codex", State: "absent"}],
    observers: [seen("cursor"), seen("pi"), seen("qoder"), seen("opencode")], observersError: "", path: "",
    render() {}, check() {}, remember: (k: string, v?: string) => (v !== undefined && store.set(k, v), store.get(k) ?? null)};
const settle = () => new Promise(done => setTimeout(done, 5));
const sent = (name: string) => calls.filter(c => c[0] === name);
const at = (key: string) => ({closest: () => ({dataset: {key}})});
const control = (act: string, key: string, more: object) => ({dataset: {act}, name: "", ...at(key), ...more}) as any;
const draft = (act: string, value: string) => ({dataset: {act}, name: "", value, closest: () => null}) as any;
const button = (act: string, key = "") => ({dataset: {act}, ...(key ? at(key) : {closest: () => null})}) as any;
const tab = (value: string) => delivery.change(ctx, {dataset: {}, name: "delivery-agent", value, closest: () => null} as any, "change");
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
assert.deepEqual([...html.matchAll(/name="delivery-agent" value="([a-z]*)"/g)].map(m => m[1]), ["", "claude", "qoder", "pi"]);
assert.match(html, /Gemini CLI, Cursor CLI and OpenCode ignore these and always notify at once\./);
assert.match(html, /An older engine may ignore some of these\./);

// Only the view's fields are drawn, grouped on All, with the mute rules and the add row last.
const page = (agent: string, mac = true, observers: any[] = []) => ({agent, name: agent ? {claude: "Claude Code", codex: "Codex", qoder: "Qoder", pi: "Pi"}[agent]! : "All", observers, mac});
for (const os of ["darwin", "windows"]) {
    for (const agent of ["", "claude", "codex", "qoder", "pi"]) {
        html = deliveryHTML(deliveryView(agent, os), page(agent, os === "darwin"));
        assert.deepEqual(drawn(html), [...keys[os][agent], ...(agent ? [] : ["rule0", "draft"])], `${os} ${agent}`);
        assert.equal(html.includes("Ghostty is matched exactly. Other terminals are matched by window title and need Screen Recording permission."), os === "darwin", `${os} ${agent}`);
        assert.equal(html.includes("Mute rules"), !agent);
        assert.match(html, /An older engine may ignore some of these\.<\/p>$/);
    }
}
html = deliveryHTML(deliveryView("qoder"), page("qoder"));
assert.doesNotMatch(html, /data-key="clickToFocus"/);
html = deliveryHTML(deliveryView(""), page(""));
assert.match(html, /<h2>When to notify<\/h2><div class="group">(?:(?!<h2>).)*data-key="replaceBanner"(?:(?!<h2>).)*<h2>Claude Code, Codex and Qoder<\/h2><div class="group"><div class="frow" data-key="subagentAlerts"/s);
assert.match(html, /Not Qoder\./);
assert.match(html, /Webhooks are not delayed, except Pi's: Pi waits the same time before its webhook and may drop it\./);
assert.match(html, /Codex's own input prompts are never held\./);
assert.match(html, /Claude Code, Codex and Qoder only\./);
assert.match(html, /Branch main · Folder scratch/);
assert.doesNotMatch(html, /Only All|Use default/);
html = deliveryHTML(deliveryView("claude"), page("claude"));
assert.match(html, /0 to 25 seconds\. A notification that no longer fits the agent's time limit is skipped\. Webhooks are not delayed\.</);
assert.doesNotMatch(html, /Not Qoder|Codex's own input prompts/);
for (const text of ["Notify as usual", "Wait until all are idle", "Stay silent"]) assert.ok(html.includes(`>${text}</option>`), text);
assert.match(deliveryHTML(deliveryView("codex"), page("codex")), /Codex's own input prompts are never held\./);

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

// A switch saves its key and value, at the revision read.
calls.length = 0;
delivery.change(ctx, control("field", "replaceBanner", {checked: true, value: "on"}), "change");
await settle();
assert.deepEqual(sent("SaveDelivery"), [["SaveDelivery", "", "r2", [{Key: "replaceBanner", Value: true, Inherit: false}]]]);
// Numbers are sent as numbers; one out of range is not saved, and the field shows the stored value with the range.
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
const shown = (key: string) => delivery.render(ctx).match(new RegExp(`id="d-${key}"[^>]* value="([^"]*)"`))![1];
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
    assert.equal(shown("delaySeconds"), "0", value);
    assert.match(delivery.render(ctx), /Not saved\. Use a whole number from 0 to 25\./, value);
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
delivery.change(ctx, control("d-branch", "draft", {value: "name"}), "change");
for (const act of ["d-name", "d-folder"]) assert.match(delivery.render(ctx), new RegExp(`<input type="text" data-act="${act}" [^>]*autocorrect="off" autocapitalize="off" spellcheck="false"`), act);
delivery.change(ctx, control("d-branch", "draft", {value: "any"}), "change");

// A stored delay above 25 is shown as stored, with a note, and drawing it saves nothing.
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
const addable = () => !/data-act="rule-add" disabled/.test(delivery.render(ctx));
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

// Use default on an agent tab removes its override, and focus goes to the field.
tab("claude");
await settle();
html = delivery.render(ctx);
assert.match(html, /value="claude" checked/);
assert.equal(store.get("delivery-agent"), "claude");
calls.length = 0;
delivery.click(ctx, button("inherit", "teamMode"));
assert.equal(ctx.focus, '[data-key="teamMode"] [data-act="field"]');
await settle();
assert.deepEqual(sent("SaveDelivery"), [["SaveDelivery", "claude", `r${rev - 1}`, [{Key: "teamMode", Inherit: true}]]]);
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
rev++; // an edit outside the app
calls.length = 0;
number("questionCooldownAfterTask", "4", "input"); // being typed: dropped with the rest, never saved over the new file
delivery.change(ctx, control("field", "teamMode", {value: "never"}), "change");
delivery.change(ctx, control("field", "textReplyAlerts", {checked: false}), "change");
await settle();
number("questionCooldownAfterTask", "4", "focusout");
await settle();
assert.deepEqual(calls.map(c => c[0]), ["SaveDelivery", "LoadDelivery"]);
assert.match(delivery.render(ctx), /<strong>Settings changed outside the app\.<\/strong> They have been reloaded\. Changes not saved yet(?:(?!<\/p>).)*were dropped/);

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
console.log("delivery ok");
