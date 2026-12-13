// Run: node checks/cuetabs.check.ts. Drives src/cues.ts and src/sounds.ts against a fake App.
import assert from "node:assert/strict";
import {registerHooks} from "node:module";

const calls: unknown[][] = [];
const views: Record<string, any> = {};
let refuse = ""; // the error the next SaveCues returns
let silent = false, readFails = false, reads = 0; // what AlertVolumeSilent reads, or that the call itself fails; not in calls, so the call lists below stay as they are
const view = (Agent: string, Revision: string) => ({Agent, Path: `/c/${Agent}.json`, Revision, DesktopEnabled: true, SystemSound: false,
    DesktopOverridden: false, SoundOverridden: false, ReadOnly: "", Events: [{Status: "question", Enabled: true, Overridden: false}]});
const shared = {Agent: "", Path: "/c/config.json", Revision: "s", DesktopEnabled: true, SoundEnabled: true, Volume: 1, DesktopOverridden: {}, Events: []};
const event = (Status: string) => ({Status, Title: "t", Sound: "/s.mp3", Enabled: true, Overridden: false, SoundMissing: false});
// The sound tabs of observers: their own events, and Pi its own file.
const own: Record<string, object> = {pi: {Path: "/pi/config.json", Events: [event("task_complete")]}, qoder: {Events: [event("agent_error")]}};
Object.assign(globalThis, {
    Browser: {OpenURL: async (url: string) => void calls.push(["OpenURL", url])},
    App: {
        LoadCues: async (a: string) => (calls.push(["LoadCues", a]), views[a]),
        SaveCues: async (a: string, revision: string, changes: unknown[]) => {
            calls.push(["SaveCues", a, revision, changes]);
            const error = refuse;
            refuse = "";
            if (error) throw new Error(error);
            return views[a] = view(a, revision + "+");
        },
        Load: async (a: string) => (calls.push(["Load", a]), {...shared, Agent: a, ...own[a]}),
        SoundList: async (a: string) => (calls.push(["SoundList", a]), []),
        AlertVolumeSilent: async () => { reads++; if (readFails) throw new Error("binding gone"); return silent; },
        OpenSoundSettings: async () => void calls.push(["OpenSoundSettings"]),
    },
});
const fake = `data:text/javascript,export const App = globalThis.App, Browser = globalThis.Browser, Clipboard = {};
    export const ObserverState = {ObserverManaged: "managed"};
    export const State = {Ready: "ready", NoHelper: "no-helper", Original: "original", Absent: "absent", NotDownloaded: "not-downloaded"};`;
registerHooks({
    resolve(specifier, context, next) {
        if (specifier.includes("/bindings/") || specifier === "@wailsio/runtime") return {url: fake, shortCircuit: true};
        if (specifier.endsWith(".png")) return {url: "data:text/javascript,export default ''", shortCircuit: true};
        return next(/^\.\/[a-z]+$/i.test(specifier) ? `${specifier}.ts` : specifier, context);
    },
});
const cues = await import("../src/cues.ts");
const sounds = await import("../src/sounds.ts");
const setup = await import("../src/setup.ts");

const store = new Map<string, string>();
const seen = (Agent: string, State = "managed") => ({Agent, State, Reason: State === "managed" ? "" : "off at setup", SharedFile: false});
const ctx: any = {installs: [{Agent: "claude", State: "ready"}], observers: [seen("opencode"), seen("cursor")], path: "",
    render() {}, check() {}, remember: (k: string, v?: string) => (v !== undefined && store.set(k, v), store.get(k) ?? null)};
const settle = () => new Promise(done => setTimeout(done, 5));
const input = (act: string, checked: boolean, status = "") => ({dataset: {act}, checked, name: "", closest: () => status ? {dataset: {key: status}} : null}) as any;
const button = (data: Record<string, string>, status = "") => ({dataset: data, closest: () => status ? {dataset: {key: status}} : null}) as any;
const sent = (name: string) => calls.filter(c => c[0] === name);
views.opencode = view("opencode", "o1");
views.cursor = view("cursor", "c1");

// A tab shows no switches until its own settings arrive.
cues.open(ctx, seen("opencode"));
assert.ok(!cues.render(seen("opencode")).includes("<input"));
await settle();
assert.match(cues.render(seen("opencode")), /<input/);
cues.open(ctx, seen("cursor"));
assert.ok(!cues.render(seen("cursor")).includes("<input"), "the other agent's switches under this tab");
await settle();

// A save queued before a tab switch still goes to its own agent, at its own revision.
cues.open(ctx, seen("opencode"));
await settle();
calls.length = 0;
cues.change(ctx, input("cue-event", false, "question"), "change");
cues.open(ctx, seen("cursor"));
await settle();
assert.deepEqual(sent("SaveCues"), [["SaveCues", "opencode", "o1", [{Status: "question", Field: "enabled", On: false, Inherit: false}]]]);

// The other controls; each save carries the revision the one before returned.
calls.length = 0;
cues.change(ctx, input("cue-notify", false), "change");
cues.change(ctx, input("cue-sound", true), "change");
cues.click(ctx, button({act: "cue-inherit", field: "sound"}));
cues.click(ctx, button({act: "cue-default"}, "question"));
cues.change(ctx, input("cue-notify", true), "input"); // only change saves
await settle();
assert.deepEqual(sent("SaveCues").map(c => [c[2], (c[3] as unknown[])[0]]), [
    ["c1", {Status: "", Field: "enabled", On: false, Inherit: false}],
    ["c1+", {Status: "", Field: "sound", On: true, Inherit: false}],
    ["c1++", {Status: "", Field: "sound", On: false, Inherit: true}],
    ["c1+++", {Status: "question", Field: "enabled", On: false, Inherit: true}],
]);

// A conflict reloads, says so, and drops what was clicked on the old screen: nothing is retried.
for (const [code, said] of [["ConfigConflict", /Settings changed outside the app\.<\/strong> They have been reloaded/],
    ["ConfigCommitUncertain", /The save may have reached the file, so the settings were reloaded/],
    ["ConfigRecoveryRequired", /The save may have reached the file/]] as const) {
    calls.length = 0;
    refuse = `x.json: ${code}`;
    cues.change(ctx, input("cue-notify", false), "change");
    cues.change(ctx, input("cue-sound", true), "change");
    await settle();
    assert.deepEqual(calls.map(c => c[0]), ["SaveCues", "LoadCues"], code);
    assert.match(cues.render(seen("cursor")), said);
}
// Any other refusal is shown as it is.
calls.length = 0;
refuse = "x.json: <ConfigLockTimeout>";
cues.change(ctx, input("cue-notify", false), "change");
await settle();
assert.deepEqual(calls.map(c => c[0]), ["SaveCues"]);
assert.match(cues.render(seen("cursor")), /&lt;ConfigLockTimeout&gt;/);

// An unmanaged agent loads nothing, and its guide opens in the browser.
calls.length = 0;
cues.open(ctx, seen("opencode", "damaged"));
await settle();
cues.click(ctx, button({url: "https://example.test/guide"}));
assert.deepEqual(calls, [["OpenURL", "https://example.test/guide"]]);

// Tabs: installed engines, then observers. An observer tab never reaches Load or SoundList.
store.set("agent", "cursor");
calls.length = 0;
sounds.refresh(ctx);
await settle();
assert.ok(!calls.some(c => (c[0] === "Load" || c[0] === "SoundList") && (c[1] === "cursor" || c[1] === "opencode")), JSON.stringify(calls));
let html = sounds.render(ctx);
assert.deepEqual([...html.matchAll(/name="agent" value="([a-z]*)"/g)].map(m => m[1]), ["", "claude", "opencode", "cursor"]);
assert.match(html, /value="cursor" checked/);
assert.match(html, /<fieldset class="seg agents"><legend>/, "four tabs keep their labels");
// Over six tabs are icons only; each input keeps its name for screen readers.
const many = sounds.render({...ctx, observers: ["opencode", "cursor", "gemini", "antigravity", "pi", "qoder"].map(a => seen(a))});
assert.match(many, /<fieldset class="seg agents icons"><legend>/);
const inputs = [...many.matchAll(/<input type="radio" name="agent"[^>]*>/g)].map(m => m[0]);
assert.equal(inputs.length, 8);
for (const i of inputs) assert.match(i, /aria-label="[^"]+"/, i);
assert.match(html, /data-act="cue-notify"/);
assert.doesNotMatch(html, /don't reach it|undefined/);

// Leaving for All: no switches of the agent left behind, and All says what it does not reach.
sounds.change(ctx, {dataset: {}, name: "agent", value: "", closest: () => null} as any, "change");
assert.doesNotMatch(sounds.render(ctx), /data-act="cue-/);
await settle();
html = sounds.render(ctx);
assert.match(html, /Keeps its own settings file, so changes here don't reach it\./);
assert.match(html, /Uses another settings file, so changes here don't reach it\./);

// From an agent's own sounds tab, through an observer tab, to All: the old agent's rows are not shown under All.
const pick = (value: string) => sounds.change(ctx, {dataset: {}, name: "agent", value, closest: () => null} as any, "change");
pick("claude");
await settle();
pick("opencode");
await settle();
pick("");
assert.match(sounds.render(ctx), /Loading settings/);
await settle();

// A remembered tab that is gone falls back to All.
pick("opencode");
await settle();
ctx.observers = [seen("cursor")];
sounds.refresh(ctx);
await settle();
html = sounds.render(ctx);
assert.match(html, /value="" checked/);
assert.doesNotMatch(html, /value="opencode"/);
// A failed observer read is named on the All tab, escaped, and only then.
pick("");
await settle();
assert.doesNotMatch(sounds.render(ctx), /could not check which other agents/);
ctx.observersError = "could not be <read>";
assert.match(sounds.render(ctx), /Agent Chime could not check which other agents are set up: could not be &lt;read&gt;\./);
ctx.observersError = "no access.";
assert.match(sounds.render(ctx), /set up: no access\.</, "one trailing period, not two");
ctx.observersError = "";
assert.doesNotMatch(sounds.render(ctx), /could not check which other agents/);
// Preferences keeps the Ollama note.
assert.ok(setup.render(ctx).includes("Ollama runs models and sends no notifications of its own. An agent started with ollama launch is that agent: set up notifications for it. This combination is not yet verified."));
// Observers alone are not a ready engine: Sounds still needs Claude Code or Codex to play, so warn and name them.
const engineLine = (installs: object[], observers: object[]) => setup.engine(installs as any, observers as any);
for (const installs of [[], [{Agent: "claude", State: "absent"}, {Agent: "codex", State: "absent"}]]) {
    Object.assign(ctx, {installs, observers: [seen("opencode")]});
    assert.match(setup.render(ctx), /<div class="banner warn" id="engine-banner"[^>]*><strong class="status"><svg(?:(?!<\/strong>).)*<\/svg>Engine: OpenCode only<\/strong>/s);
    const line = engineLine(installs, [seen("opencode"), seen("cursor", "no-consent")]);
    assert.equal(line.ok, false);
    assert.ok(line.html.startsWith(engineLine([], []).html.replace("No engine found", "")), "the warning icon");
    assert.match(line.html, /Engine: OpenCode, Cursor CLI \(limited\) only$/);
    assert.doesNotMatch(line.html, /ready/i);
}
// Other cases unchanged: an engine and a managed observer are ready.
assert.deepEqual(engineLine([{Agent: "claude", State: "ready"}], [seen("opencode")]).ok, true);
// A ready engine draws no line in Preferences, not even an empty banner.
Object.assign(ctx, {installs: [{Agent: "claude", State: "ready"}], observers: [seen("opencode")]});
assert.doesNotMatch(setup.render(ctx), /engine-banner|Engine: ready/);
assert.match(engineLine([], []).html, /No engine found$/);
// Observer agents alone, set up fully or limited: All still edits sounds and does not say nothing is set up.
for (const state of ["managed", "no-consent"]) {
    Object.assign(ctx, {installs: [{Agent: "claude", State: "absent"}], observers: [seen("cursor", state)]});
    pick("");
    await settle();
    html = sounds.render(ctx);
    assert.match(html, /<div class="master">/, state);
    assert.doesNotMatch(html, /No engine found/, state);
    assert.match(html, /Play and Send test need the Claude Code or Codex engine/, state);
    assert.match(html, /Set up Claude Code or Codex in Preferences > Agents\./, state);
}
// A native Codex plugin installed without its engine, with OpenCode and no Claude Code engine.
Object.assign(ctx, {installs: [{Agent: "claude", State: "absent"}, {Agent: "codex", State: "not-downloaded"}], observers: [seen("opencode")]});
{
    const line = setup.engine(ctx.installs, ctx.observers);
    assert.equal(line.ok, false);
    assert.match(line.html, /Engine: 1 ready, 1 limited$/);
    pick("");
    await settle();
    html = sounds.render(ctx);
    assert.deepEqual([...html.matchAll(/name="agent" value="([a-z]*)"/g)].map(m => m[1]), ["", "codex", "opencode"]);
    assert.match(html, /Play and Send test need the engine, and the Codex plugin is installed without it\./);
    assert.doesNotMatch(html, /isn't installed|No engine found/);
}
// Pi and Qoder are observers with sound tabs of their own.
Object.assign(ctx, {installs: [{Agent: "claude", State: "ready"}], observers: [seen("pi"), seen("qoder")], path: ""});
pick("");
await settle();
calls.length = 0;
pick("pi");
await settle();
html = sounds.render(ctx);
assert.deepEqual(calls, [["Load", "pi"], ["SoundList", "pi"]], 'pi tab loads with Load("pi")');
assert.deepEqual([...html.matchAll(/name="agent" value="([a-z]*)"/g)].map(m => m[1]), ["", "claude", "pi", "qoder"]);
assert.doesNotMatch(html, /undefined/);
assert.equal(ctx.path, "/c/config.json", "Preferences keeps naming the shared settings file");
assert.match(html, /data-key="task_complete"/);
assert.doesNotMatch(html, /Send test|data-act="test"|older engine/, "pi tab has no Send test");
assert.match(html, /aria-label="Title for Task complete" title="Title for Task complete"/);
assert.match(html, /data-act="title"/);

pick("qoder");
await settle();
html = sounds.render(ctx);
assert.match(html, /data-key="agent_error"(?:(?!<\/li>).)*>Agent error</s, "qoder tab shows agent_error row");
assert.doesNotMatch(html, /data-act="test"/);

// Any engine plays for them, even one that cannot send a test; with none, the usual reason shows.
for (const [state, disabled] of [["original", false], ["absent", true]] as const) {
    ctx.installs = [{Agent: "codex", State: state}];
    html = sounds.render(ctx);
    assert.equal(/data-act="play"[^>]* disabled/.test(html), disabled, state);
    assert.equal(html.includes("Play and Send test need the Claude Code or Codex engine"), disabled, state);
    assert.doesNotMatch(html, /older engine|notification helper/, state);
}

ctx.installs = [{Agent: "claude", State: "ready"}];
ctx.observers = [seen("pi"), {...seen("qoder", "no-consent"), Reason: "off <at> setup"}];
sounds.refresh(ctx);
await settle();
assert.match(sounds.render(ctx), /^<div class="head"><h1>Sounds<\/h1><fieldset(?:(?!<\/fieldset>).)*<\/fieldset><\/div><p class="notice soft"><svg(?:(?!<\/svg>).)*<\/svg><span>off &lt;at&gt; setup<\/span><button class="iconbtn close" data-act="close-note" data-note="sounds-reason-closed:qoder" aria-label="Close Qoder setup note" title="Close">(?:(?!<\/button>).)*<\/button><\/p>$/s,
    "unmanaged qoder shows only its reason, which closes");
{
    const {version} = await import("../src/about.ts");
    sounds.click(ctx, button({act: "close-note", note: "sounds-reason-closed:qoder"}));
    assert.equal(store.get("sounds-reason-closed:qoder"), version);
    assert.equal(ctx.focus, 'input[name="agent"]:checked', "focus goes to the agent tab: no controls follow");
    assert.doesNotMatch(sounds.render(ctx), /off &lt;at&gt; setup/, "closed");
    store.set("sounds-reason-closed:qoder", "0.0.0-older");
    assert.match(sounds.render(ctx), /off &lt;at&gt; setup/, "another version shows it again");
    store.delete("sounds-reason-closed:qoder");
}

pick("");
await settle();
html = sounds.render(ctx);
assert.match(html, /Uses another settings file, so changes here don't reach it\./, "All tab notes Pi's other file");
assert.match(html, /Plays only the five built-in sounds, so a sound pack chosen here stays silent there\./, "All tab notes Qoder plays no packs");
ctx.observers = [{...seen("pi"), SharedFile: true}];
assert.match(sounds.render(ctx), /Follows these settings unless its own tab overrides them\./);

assert.doesNotMatch(setup.render(ctx), /default sound|class="agent"/, "Preferences lists no engines");
// Gemini CLI: a switches tab like Cursor's, read and saved as LoadCues("gemini"); never Load or SoundList.
views.gemini = view("gemini", "g1");
Object.assign(ctx, {installs: [{Agent: "claude", State: "ready"}], observers: [seen("gemini")], path: ""});
pick("");
await settle();
calls.length = 0;
pick("gemini");
await settle();
html = sounds.render(ctx);
assert.deepEqual(calls, [["LoadCues", "gemini"]], 'the gemini tab uses LoadCues("gemini")');
assert.deepEqual([...html.matchAll(/name="agent" value="([a-z]*)"/g)].map(m => m[1]), ["", "claude", "gemini"]);
assert.equal(sounds.agents.gemini, "Gemini CLI");
assert.equal(sounds.agentIcons.gemini, "gemini-cli-logo");
assert.match(html, /value="gemini" checked/);
assert.match(html, /Gemini CLI plays only your system's default sound\./);
assert.doesNotMatch(html, /Grok Build|undefined|data-act="test"/);
calls.length = 0;
sounds.change(ctx, input("cue-event", false, "question"), "change");
await settle();
assert.deepEqual(sent("SaveCues"), [["SaveCues", "gemini", "g1", [{Status: "question", Field: "enabled", On: false, Inherit: false}]]]);
assert.ok(!sent("Load").length && !sent("SoundList").length);
pick("");
await settle();
assert.match(sounds.render(ctx), /Follows these switches unless its own tab overrides them\. It ignores sound files, volume and titles\./);
ctx.observers = [seen("gemini", "no-consent")];
pick("gemini");
assert.match(sounds.render(ctx), /data-url="https:\/\/github\.com\/k97\/agent-chime\/blob\/HEAD\/docs\/gemini-notifications\.md">Gemini CLI setup guide</, "an unmanaged tab links its guide");
// Antigravity: the same kind of tab, with one event (a finished task); never Load or SoundList.
views.antigravity = {...view("antigravity", "a1"), Events: [{Status: "task_complete", Enabled: true, Overridden: false}]};
Object.assign(ctx, {installs: [{Agent: "claude", State: "ready"}], observers: [seen("antigravity")], path: ""});
pick("");
await settle();
calls.length = 0;
pick("antigravity");
await settle();
html = sounds.render(ctx);
assert.deepEqual(calls, [["LoadCues", "antigravity"]], 'the antigravity tab uses LoadCues("antigravity")');
assert.deepEqual([...html.matchAll(/name="agent" value="([a-z]*)"/g)].map(m => m[1]), ["", "claude", "antigravity"]);
assert.equal(sounds.agents.antigravity, "Antigravity");
assert.equal(sounds.agentIcons.antigravity, "antigravity-logo");
assert.match(html, /value="antigravity" checked/);
assert.match(html, /Antigravity plays only your system's default sound\./);
assert.match(html, /data-key="task_complete"/);
assert.doesNotMatch(html, /data-key="question"|undefined|data-act="test"/);
calls.length = 0;
sounds.change(ctx, input("cue-event", false, "task_complete"), "change");
await settle();
assert.deepEqual(sent("SaveCues"), [["SaveCues", "antigravity", "a1", [{Status: "task_complete", Field: "enabled", On: false, Inherit: false}]]]);
assert.ok(!sent("Load").length && !sent("SoundList").length);
pick("");
await settle();
assert.match(sounds.render(ctx), /Follows these switches unless its own tab overrides them\. It ignores sound files, volume and titles\./);
ctx.observers = [seen("antigravity", "no-consent")];
pick("antigravity");
assert.match(sounds.render(ctx), /data-url="https:\/\/github\.com\/k97\/agent-chime\/blob\/HEAD\/desktop\/README\.md#antigravity">Antigravity setup guide</, "an unmanaged tab links its guide");

// All tab: OpenCode, Gemini and Antigravity make one notes banner; Gemini and Antigravity share a line, every icon is named.
Object.assign(ctx, {installs: [{Agent: "claude", State: "ready"}], observers: [seen("opencode"), seen("gemini"), seen("antigravity")], observersError: "", path: ""});
pick("");
await settle();
html = sounds.render(ctx);
const bannerOf = (h: string) => [...h.matchAll(/<p class="notice[^"]*">(?:(?!<\/p>).)*<\/p>/gs)].map(m => m[0]).filter(b => b.includes('class="line"'));
assert.equal(bannerOf(html).length, 1);
const lines = bannerOf(html)[0].split('<span class="line">').slice(1);
assert.equal(lines.length, 2);
const shareLine = lines.find(l => l.includes("Follow these switches"))!;
for (const name of ["Gemini CLI", "Antigravity"]) assert.match(shareLine, new RegExp(`role="img" aria-label="${name}" title="${name}"`));
assert.match(lines.find(l => l.includes("Keeps its own"))!, /aria-label="OpenCode"/);
ctx.observers = [];
assert.doesNotMatch(sounds.render(ctx), /class="line"/, "no notes, no banner");
assert.doesNotMatch(sounds.render(ctx), /data-act="notes"|close-note/, "nothing to show: no toggle by the heading");
assert.match(sounds.render(ctx), /<div class="head"><h1>Sounds<\/h1><fieldset/);

// The engine note and the agents' notes close; closed, they stay closed across launches until the next update,
// and the toggle by the heading brings them back. Action errors never close.
Object.assign(ctx, {installs: [{Agent: "codex", State: "absent"}], observers: [seen("opencode")], observersError: ""});
store.clear();
pick("");
await settle();
const engineNote = "Play and Send test need the Claude Code or Codex engine";
const toggleOf = (h: string) => h.match(/<div class="lbl"><h1>Sounds<\/h1><button class="iconbtn" data-act="notes" aria-label="Notes" aria-pressed="(true|false)" title="(Hide|Show) notes">/)?.slice(1);
html = sounds.render(ctx);
assert.deepEqual(toggleOf(html), ["true", "Hide"]);
assert.match(html, new RegExp(`<p class="notice soft"><svg(?:(?!</p>).)*${engineNote}(?:(?!</p>).)*<button class="iconbtn close" data-act="close-note" data-note="sounds-limit-closed:" aria-label="Close engine note" title="Close">`, "s"));
assert.equal(bannerOf(html).length, 1);
assert.match(bannerOf(html)[0], /^<p class="notice soft">.*data-note="sounds-notes-closed"/s);
sounds.click(ctx, button({act: "close-note", note: "sounds-limit-closed:"}));
html = sounds.render(ctx);
assert.ok(!html.includes(engineNote) && bannerOf(html).length === 1, "only the closed note goes");
assert.equal(ctx.focus, '[data-act="notes"]', "focus moves to the toggle, as the close button is gone");
assert.deepEqual(toggleOf(html), ["true", "Hide"], "a note still shows");
assert.equal(store.get("sounds-limit-closed:"), (await import("../src/about.ts")).version, "closing stores the app version");
sounds.click(ctx, button({act: "close-note", note: "sounds-notes-closed"}));
assert.deepEqual(toggleOf(sounds.render(ctx)), ["false", "Show"]);
assert.equal(bannerOf(sounds.render(ctx)).length, 0);
// A new launch: a fresh module, the same storage.
const relaunched = await import("../src/sounds.ts?relaunch");
relaunched.refresh(ctx);
await settle();
html = relaunched.render(ctx);
assert.ok(html.includes("<fieldset") && html.includes('class="master"'), "the screen is drawn");
assert.ok(!html.includes(engineNote) && bannerOf(html).length === 0, "closed notes stay closed after a relaunch");
assert.deepEqual(toggleOf(html), ["false", "Show"]);
// A different note on the same tab stays closed too: it comes back with the next update, not with its condition.
ctx.installs = [{Agent: "codex", State: "not-downloaded"}];
assert.doesNotMatch(relaunched.render(ctx), /Play and Send test need the engine, and the Codex plugin is installed without it\./);
store.set("sounds-limit-closed:", "0.0.0-older");
assert.match(relaunched.render(ctx), /Play and Send test need the engine, and the Codex plugin is installed without it\./, "another version shows it again");
relaunched.click(ctx, button({act: "close-note", note: "sounds-limit-closed:"}));
ctx.installs = [{Agent: "codex", State: "absent"}];
assert.deepEqual(toggleOf(relaunched.render(ctx)), ["false", "Show"]); // a click acts on the screen as last drawn
// The toggle brings every note back, and hides them all again.
relaunched.click(ctx, button({act: "notes"}));
html = relaunched.render(ctx);
assert.ok(html.includes(engineNote) && bannerOf(html).length === 1);
assert.deepEqual(toggleOf(html), ["true", "Hide"]);
relaunched.click(ctx, button({act: "notes"}));
assert.ok(!relaunched.render(ctx).includes(engineNote));
relaunched.click(ctx, button({act: "notes"}));
// Each tab keeps its own closes: closing or toggling on one tab never reopens a note closed on another.
ctx.installs = [{Agent: "claude", State: "no-helper"}, {Agent: "codex", State: "not-downloaded"}];
ctx.observers = [seen("opencode")];
const helperNote = "Send test needs the notification helper", codexNote = "the Codex plugin is installed without it";
const tab = async (a: string) => { pick(a); await settle(); return sounds.render(ctx); };
html = await tab("");
assert.ok(html.includes(helperNote) && bannerOf(html).length === 1, "All: both notes show");
sounds.click(ctx, button({act: "close-note", note: "sounds-limit-closed:"}));
sounds.click(ctx, button({act: "close-note", note: "sounds-notes-closed"}));
assert.deepEqual(toggleOf(sounds.render(ctx)), ["false", "Show"]);
html = await tab("claude");
assert.ok(html.includes(helperNote) && html.includes('data-note="sounds-limit-closed:claude"'), "Claude: its own note, not closed by All's close");
sounds.click(ctx, button({act: "notes"})); // hides only what this tab shows
assert.ok(!sounds.render(ctx).includes(helperNote));
sounds.click(ctx, button({act: "notes"})); // and brings back only that
assert.ok(sounds.render(ctx).includes(helperNote));
sounds.click(ctx, button({act: "close-note", note: "sounds-limit-closed:claude"}));
html = await tab("codex");
assert.ok(html.includes(codexNote));
sounds.click(ctx, button({act: "close-note", note: "sounds-limit-closed:codex"}));
assert.ok(!(await tab("claude")).includes(helperNote), "Claude: still closed after a close on Codex");
assert.ok(!(await tab("codex")).includes(codexNote), "Codex: still closed after going back");
html = await tab("");
assert.ok(!html.includes(helperNote) && bannerOf(html).length === 0, "All: both notes still closed after the toggle and closes on other tabs");
assert.deepEqual(toggleOf(html), ["false", "Show"]);
ctx.installs = [{Agent: "codex", State: "absent"}];
relaunched.render(ctx);
// A failed save says so in a notice that has no close button, and closing a note keeps it.
(globalThis as any).App.Save = async () => { throw new Error("disk <full>"); };
relaunched.change(ctx, input("notify", false), "change");
await settle();
const failed = () => relaunched.render(ctx).match(/<p class="notice[^"]*">(?:(?!<\/p>).)*disk &lt;full&gt;(?:(?!<\/p>).)*<\/p>/s)?.[0];
assert.ok(failed() && failed()!.startsWith('<p class="notice">') && !failed()!.includes("close-note"), "a failed save is an action error: it cannot be closed");
relaunched.click(ctx, button({act: "close-note", note: "sounds-limit-closed:"}));
relaunched.click(ctx, button({act: "notes"}));
assert.ok(failed(), "closing or hiding the notes leaves the error");
// Alert volume 0: one warning above the master bar, read on each refresh; its button opens Sound settings.
const warning = "Your Mac's alert volume is 0, so notification sounds are silent.";
Object.assign(ctx, {installs: [{Agent: "claude", State: "ready"}], observers: [seen("cursor")]});
for (const on of [false, true]) {
    silent = on;
    sounds.refresh(ctx);
    html = await tab("claude");
    assert.equal(html.includes(warning), on, `claude tab, silent ${on}`);
    if (on) {
        const at = html.indexOf(warning);
        assert.ok(at < html.indexOf('<div class="master">'), "above the master bar");
        assert.ok(html.slice(at, html.indexOf("</p>", at)).includes('data-act="close-note" data-note="alert-volume-closed" aria-label="Close alert volume warning"'), "closable, as Routing's note is");
        assert.match(html, /<button class="linkbtn" data-act="pk-sound">Open Sound Settings<\/button>/);
        assert.match(html, /<div aria-live="polite">(?:(?!<\/div>).)*alert volume is 0/s, "inside the live region, so it is announced");
    }
    html = await tab("cursor");
    assert.equal(html.includes(warning), on, `observer tab, silent ${on}`);
    if (on) assert.ok(html.indexOf(warning) < html.indexOf('<div class="master">'), "above the observer's master bar");
    if (on) assert.match(html, /<div aria-live="polite">(?:(?!<\/div>).)*alert volume is 0/s, "announced on an observer tab too");
}
calls.length = 0;
sounds.click(ctx, button({act: "pk-sound"}));
await settle();
assert.deepEqual(calls, [["OpenSoundSettings"]], "an observer tab passes the button on to Go, not to cues");
assert.ok((await tab("claude")).includes(warning), "the button keeps the warning: it says what is still true");
readFails = true;
sounds.refresh(ctx);
assert.ok(!(await tab("claude")).includes(warning), "a failed read is unknown: the last warning does not stay");
readFails = false;
silent = false;
sounds.refresh(ctx);
assert.ok(!(await tab("claude")).includes(warning), "gone after a refresh that reads it back");
calls.length = 0;
setup.click(ctx, button({act: "pk-sound"}));
await settle();
assert.deepEqual(calls, [["OpenSoundSettings"]], "Preferences passes the picker's button on");
// Back from System Settings (window focus): read again, and draw only when the reading changed.
{
    const draw = ctx.render;
    let drawn = 0;
    ctx.render = () => { drawn++; };
    await tab("claude");
    drawn = 0;
    sounds.recheck(ctx);
    await settle();
    assert.equal(drawn, 0, "unchanged: no redraw, so nothing being edited is reset");
    silent = true;
    sounds.recheck(ctx);
    await settle();
    assert.equal(drawn, 1, "changed to 0: one redraw");
    assert.ok(sounds.render(ctx).includes(warning), "the warning shows");
    sounds.recheck(ctx);
    await settle();
    assert.equal(drawn, 1, "still 0: no second redraw");
    silent = false;
    sounds.recheck(ctx);
    await settle();
    assert.equal(drawn, 2, "raised again: one redraw");
    assert.ok(!sounds.render(ctx).includes(warning), "the warning goes");
    reads = 0;
    sounds.recheck(ctx); sounds.recheck(ctx); sounds.recheck(ctx);
    await settle();
    assert.equal(reads, 1, "focus events while a read runs share it: one osascript");
    ctx.render = draw;
}
// Close: hidden until the next app update, whatever the volume does meanwhile; across launches too.
{
    const {version} = await import("../src/about.ts");
    const shows = async () => { sounds.recheck(ctx); await settle(); return sounds.render(ctx).includes(warning); };
    silent = true;
    assert.ok(await shows(), "at 0: the warning");
    sounds.click(ctx, button({act: "close-note", note: "alert-volume-closed"}));
    assert.ok(!sounds.render(ctx).includes(warning), "closed: hidden");
    assert.equal(store.get("alert-volume-closed"), version, "the version it was closed on");
    assert.equal(ctx.focus, ".master input:enabled", "focus goes to the first master control: the close button is gone");
    assert.ok(!await shows(), "a later read of 0 keeps it hidden");
    silent = false;
    await shows();
    silent = true;
    assert.ok(!await shows(), "above 0 and back to 0: still hidden until an update");
    relaunched.recheck(ctx);
    await settle();
    assert.ok(!relaunched.render(ctx).includes(warning), "the next launch, which reads 0 too, keeps it hidden");
    store.set("alert-volume-closed", "0.0.0-older");
    assert.ok(await shows(), "closed on another version: an update shows it again");
    ctx.focus = undefined;
    setup.click(ctx, button({act: "close-note", note: "alert-volume-closed"}));
    assert.equal(ctx.focus, '[data-act="pk-test"]', "Preferences passes the picker's close on");
    store.delete("alert-volume-closed");
    silent = false;
    await shows();
}
// One helper closes every banner: closed while it holds this app version, shown again on any other.
{
    const {version} = await import("../src/about.ts");
    const {icon} = await import("../src/icons.ts");
    store.delete("some-note");
    assert.equal(cues.closed(ctx, "some-note"), false, "never closed: shown");
    cues.closeNote(ctx, "some-note", "#next");
    assert.equal(store.get("some-note"), version, "closing stores the app version");
    assert.equal(ctx.focus, "#next");
    assert.equal(cues.closed(ctx, "some-note"), true, "same version: hidden");
    store.set("some-note", "0.0.0-older");
    assert.equal(cues.closed(ctx, "some-note"), false, "another version: shown");
    cues.closeNote(ctx, "some-note", "#next", true);
    assert.equal(cues.closed(ctx, "some-note"), false, "opened again");
    store.delete("some-note");
    ctx.focus = undefined;
    // A closable warning keeps its look: the danger icon, the warning surface, and the close button.
    const warn = cues.box("w", true, ["k", "w warning"]);
    assert.ok(warn.startsWith(`<p class="notice">${icon("danger-triangle-linear")}<span>w</span>`) && warn.includes('data-note="k" aria-label="Close w warning" title="Close"'), "bad + close: a warning with a close button named for it");
    assert.ok(cues.box("i", false, ["k", "i note"]).startsWith(`<p class="notice soft">${icon("info-circle-linear")}`), "an informational note closes soft");
    assert.ok(!cues.box("e", true).includes("close-note"), "no key, no close button");
    // The alert volume warning is a warning again.
    silent = true;
    sounds.refresh(ctx);
    html = await tab("claude");
    assert.ok(html.slice(html.lastIndexOf("<p class=", html.indexOf(warning))).startsWith(`<p class="notice">${icon("danger-triangle-linear")}<span>${warning}`), "the danger icon on the warning surface, not soft");
    silent = false;
    sounds.refresh(ctx);
    await settle();

    // The check of the other agents failed: a failed load, a warning with no close button.
    Object.assign(ctx, {installs: [{Agent: "claude", State: "ready"}], observers: [], observersError: "no <access>."});
    html = await tab("");
    const failedCheck = html.match(/<p class="notice[^"]*">(?:(?!<\/p>).)*could not check(?:(?!<\/p>).)*<\/p>/s)?.[0] ?? "";
    assert.ok(failedCheck.startsWith(`<p class="notice">${icon("danger-triangle-linear")}`) && !failedCheck.includes("close-note"), "a failed load cannot be closed");
    ctx.observersError = "";

    // An observer tab's reason, and its read-only note, close per agent; focus goes to the agent tab.
    for (const [agent, state, text, key] of [["cursor", "no-consent", "off at setup", "sounds-reason-closed:cursor"], ["opencode", "managed", "old &lt;engine&gt;", "sounds-readonly-closed:opencode"]]) {
        views.opencode = {...view("opencode", "o9"), ReadOnly: "old <engine>"};
        ctx.observers = [seen("cursor", "no-consent"), seen("opencode")];
        html = await tab(agent);
        assert.ok(html.includes(text) && html.includes(`data-note="${key}"`), `${agent}: closable`);
        if (state === "no-consent") assert.ok(html.slice(html.lastIndexOf('<p class="notice')).startsWith(`<p class="notice soft">${icon("info-circle-linear")}<span>off at setup See the `)
            && html.endsWith(`</span>${cues.closeBtn(key, "Cursor CLI setup note")}</p>`), `${agent}: the reason is the soft info note Pi and Qoder show, its close button named for it`);
        else {
            assert.ok(html.includes(`aria-label="Close OpenCode read-only note"`), `${agent}: its close button is named for it`);
            for (const act of ["cue-notify-turn", "cue-sound-turn"]) assert.match(html, new RegExp(`<button class="iconbtn" data-act="${act}"[^>]* disabled>`), `${agent}: read-only, ${act} is off`);
        }
        sounds.click(ctx, button({act: "close-note", note: key}));
        assert.equal(store.get(key), version, agent);
        assert.equal(ctx.focus, 'input[name="agent"]:checked', `${agent}: focus to the agent tab`);
        assert.ok(!(await tab(agent)).includes(text), `${agent}: closed`);
        store.set(key, "0.0.0-older");
        assert.ok(sounds.render(ctx).includes(text), `${agent}: another version shows it again`);
        store.delete(key);
    }
    views.opencode = view("opencode", "o9");

    // Closing the alert volume warning never sends focus to a disabled switch or to another close button:
    // read-only and reason-only observer tabs send it to the agent tab, an editable one to its first enabled switch.
    silent = true;
    for (const [agent, readOnly, next] of [["opencode", true, 'input[name="agent"]:checked'], ["cursor", false, 'input[name="agent"]:checked'], ["opencode", false, ".master input:enabled"]] as const) {
        views.opencode = {...view("opencode", "o9"), ReadOnly: readOnly ? "old engine" : ""};
        ctx.observers = [seen("cursor", "no-consent"), seen("opencode")];
        sounds.refresh(ctx);
        html = await tab(agent);
        assert.ok(html.includes(warning), `${agent} read-only ${readOnly}: the warning`);
        sounds.click(ctx, button({act: "close-note", note: "alert-volume-closed"}));
        assert.equal(ctx.focus, next, `${agent} read-only ${readOnly}`);
        store.delete("alert-volume-closed");
    }
    silent = false;
    sounds.refresh(ctx);
    await settle();
    views.opencode = view("opencode", "o9");

    // Action errors keep no close button: a load error with Try again, a title not saved, a Preferences failure.
    ctx.observers = [];
    (globalThis as any).App.Load = async () => { throw new Error("unreadable <file>"); };
    store.set("recovered", JSON.stringify([{status: "question", value: "kept", scope: ""}]));
    const fresh = await import("../src/sounds.ts?errors");
    fresh.refresh(ctx);
    await settle();
    html = fresh.render(ctx);
    for (const text of ["unreadable &lt;file&gt;", "was not saved"]) {
        const box = html.match(new RegExp(`<p class="notice[^"]*">(?:(?!</p>).)*${text}(?:(?!</p>).)*</p>`, "s"))?.[0];
        assert.ok(box && !box.includes("close-note"), `${text}: no close button`);
    }
    store.delete("recovered");
    (globalThis as any).App.OpenOSSettings = async () => { throw new Error("no <settings>"); };
    setup.click(ctx, button({act: "os"}));
    await settle();
    const prefs = setup.render(ctx).match(/<div aria-live="polite">(?:(?!<\/div>).)*<\/div>/s)![0];
    assert.ok(prefs.includes("no &lt;settings&gt;") && !prefs.includes("close-note"), "a Preferences failure cannot be closed");
    setup.click(ctx, button({act: "close-note", note: "alert-volume-closed"}));
    assert.ok(setup.render(ctx).includes("no &lt;settings&gt;"), "closing the alert volume warning leaves the failure");
    store.delete("alert-volume-closed");
}

// Sound is one control: the speaker mutes and unmutes, the slider sets the level, and a tab's two overrides each say what they reset.
{
    own.claude = {SoundEnabled: false, Volume: .4, DesktopOverridden: {sound: true, volume: true}};
    (globalThis as any).App.Load = async (a: string) => ({...shared, Agent: a, ...own[a]}); // the block above left it failing
    (globalThis as any).App.Save = async (a: string, revision: string, changes: unknown[]) => (calls.push(["Save", a, revision, changes]), {...shared, Agent: a, ...own[a], Revision: revision + "+"});
    Object.assign(ctx, {installs: [{Agent: "claude", State: "ready"}], observers: [], observersError: "", path: ""});
    pick("claude");
    await settle();
    const html = sounds.render(ctx);
    assert.ok(!html.includes("m-sound") && !html.includes("sound-master"), "no separate Sound switch");
    const {icon} = await import("../src/icons.ts");
    assert.ok(html.includes(`data-act="mute" aria-label="Unmute sound" title="Unmute sound">${icon("volume-cross-linear")}</button>`), "muted: the speaker offers to unmute");
    assert.match(html, /<label for="vol">Sound<\/label>/, "the slider is labelled Sound");
    assert.match(html, /id="vol" data-act="volume" min="0" max="100" value="0" aria-valuetext="Sound off"/, "muted shows 0, not the stored 40%");
    assert.match(html, /Only Claude Code: muted · <button class="linkbtn" data-act="inherit" data-field="sound">Use default/);
    assert.match(html, /Only Claude Code: volume 40% · <button class="linkbtn" data-act="inherit" data-field="volume">Use default/);
    calls.length = 0;
    sounds.click(ctx, button({act: "mute"}));
    await settle();
    assert.deepEqual(sent("Save"), [["Save", "claude", "s", [{Status: "", Field: "sound", Value: true, Inherit: false}]]], "unmute sets only sound: the stored volume comes back");
    // The speaker acts on the level shown, so a volume not saved yet goes first and decides it.
    const slider = (value: string) => ({dataset: {act: "volume"}, value, name: "", closest: () => null}) as any;
    const changes = () => sent("Save").map(c => c[3]);
    calls.length = 0;
    await sounds.change(ctx, slider("60"), "change"); // muted, the slider dragged up: it shows 60%
    sounds.click(ctx, button({act: "mute"}));
    await settle();
    assert.deepEqual(changes(), [[{Status: "", Field: "volume", Value: .6, Inherit: false}], [{Status: "", Field: "sound", Value: false, Inherit: false}]], "the volume first, then mute");
    own.claude = {...own.claude, SoundEnabled: true};
    sounds.click(ctx, button({act: "reload"}));
    await settle();
    calls.length = 0;
    await sounds.change(ctx, slider("0"), "change"); // sound on, the slider dragged to 0: it shows Sound off
    sounds.click(ctx, button({act: "mute"}));
    await settle();
    assert.deepEqual(changes(), [[{Status: "", Field: "volume", Value: 0, Inherit: false}], [{Status: "", Field: "sound", Value: true, Inherit: false}]], "the 0 first, then unmute");
    // The bell flips the Notifications switch the same way, its icon and name following the setting.
    // With no popover API, as here, the help is hidden for screen readers and is the bell's title for everyone else.
    assert.ok(html.includes(`data-act="bell" aria-label="Turn notifications off" aria-describedby="notify-help" title="Notifications off: no desktop banner and no sound.&#10;Sound muted: the banner still appears, without its sound.&#10;Webhooks are not affected by either.">${icon("bell-linear")}</button>`));
    assert.match(html, /<span id="notify-help" hidden>Notifications off: no desktop banner and no sound\. <br>Sound muted: the banner still appears, without its sound\. <br>Webhooks are not affected by either\.<\/span>/);
    calls.length = 0;
    sounds.click(ctx, button({act: "bell"}));
    await settle();
    assert.deepEqual(sent("Save").map(c => c[3]), [[{Status: "", Field: "enabled", Value: false, Inherit: false}]]);
    delete own.claude;
    // An observer tab's icons flip their own switches.
    const page = cues.render(seen("opencode"));
    assert.ok(page.includes(`data-act="cue-notify-turn" data-field="enabled" data-on="false" aria-label="Turn notifications off" title="Turn notifications off" >${icon("bell-linear")}`), "Notifications on: the bell turns it off");
    assert.ok(page.includes(`data-act="cue-sound-turn" data-field="sound" data-on="true" aria-label="Turn system sound on" title="Turn system sound on" >${icon("volume-cross-linear")}`), "System sound off: the speaker turns it on");
    cues.open(ctx, seen("opencode"));
    await settle();
    calls.length = 0;
    cues.click(ctx, button({act: "cue-sound-turn", field: "sound", on: "true"}));
    await settle();
    assert.deepEqual(sent("SaveCues").map(c => c[3]), [[{Status: "", Field: "sound", On: true, Inherit: false}]]);
}
console.log("cue tabs ok");
