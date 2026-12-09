// Run: node checks/picker.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
// Drives src/picker.ts against a fake App and a fake Ctx: no browser, no setup command runs.
import assert from "node:assert/strict";
import {registerHooks} from "node:module";

const version = "9.9.9-check"; // the app version alertvolume.ts reads
const data = (js: string) => ({url: `data:text/javascript,${encodeURIComponent(js)}`, shortCircuit: true});
registerHooks({
    resolve(specifier, context, next) {
        if (specifier.endsWith("/agent-notifications/desktop")) return data("export const App = new Proxy({}, {get: (_, n) => globalThis.fakeApp[n]});");
        if (specifier.endsWith(".png")) return data("export default '';");
        if (specifier === "@wailsio/runtime") return data("export const Browser = {};"); // cues.ts, for box()
        if (specifier === "./about") return data(`export const version = "${version}";`); // the real one draws all of Sounds
        return next(specifier.startsWith(".") && !specifier.endsWith(".ts") ? `${specifier}.ts` : specifier, context);
    },
});

type A = {SetUp: string; Remove: boolean; Reason: string; Folder: string; Notice: string; Found: boolean; Other: boolean};
const act = (o: Partial<A> = {}): A => ({SetUp: "setup", Remove: false, Reason: "", Folder: "/f", Notice: "", Found: true, Other: false, ...o});
const noBundle = "This copy of Agent Chime has no engine inside. Download it again.";
const other = "Set up by another installation. Agent Chime leaves it as it is.";
const notice = "Another notification helper is active on this Mac.";

let table: Record<string, A | Error> = {};
const calls: string[] = [];
let gate: Record<string, Promise<void>> = {}, failing = new Set<string>(), failText = "";
const steps: Record<string, string> = {codex: "Start Codex and trust Agent Chime's hooks when it asks.", opencode: "Restart OpenCode.", gemini: "Restart Gemini CLI.", antigravity: "Restart Antigravity.", claude: "Start a new Claude Code session."};
let running = 0, overlap = false, appOpen = "", restartSays = "", silent = false, reads = 0; // silent: what AlertVolumeSilent reads; reads: how often
const result = (what: string, agent: string) => async () => {
    calls.push(`${what}:${agent}`);
    if (++running > 1) overlap = true;
    await gate[agent];
    running--;
    if (failing.has(agent)) throw new Error(failText || `${agent} failed`);
    return {Message: `${agent} is ${what === "set" ? "set up" : "removed"}.`, NextStep: what === "set" ? steps[agent] : "", Warnings: agent === "gemini" ? ["Careful."] : null};
};
(globalThis as any).fakeApp = {
    // Antigravity reads as another installation's unless a case names it, so older cases keep their rows.
    Actions: async (agent: string) => { const a = table[agent] ?? (agent === "antigravity" ? act({Other: true, SetUp: "", Reason: other}) : undefined); if (a instanceof Error) throw a; return a; },
    SetUp: (agent: string) => result("set", agent)(),
    Remove: (agent: string) => result("remove", agent)(),
    CanRestart: async (agent: string) => agent === appOpen,
    Restart: async (agent: string) => { calls.push(`restart:${agent}`); await gate.restart; if (failing.has("restart")) throw new Error(failText); return restartSays; },
    SendSetupTest: async () => { calls.push("test"); await gate.test; if (failing.has("test")) throw new Error(failText); },
    AlertVolumeSilent: async () => { reads++; return silent; },
    OpenSoundSettings: async () => { calls.push("sound"); if (failing.has("sound")) throw new Error(failText); },
};
const {render, click, change, load, needsFirst, recheck} = await import("../src/picker.ts");

const store: Record<string, string> = {};
let renders = 0, checks = 0;
const ctx: any = {first: true, render: () => renders++, check: () => checks++, remember: (k: string, v?: string) => { if (v !== undefined) store[k] = v; return store[k] ?? null; }};
const settle = () => new Promise(r => setImmediate(r));
const btn = (a: string, agent?: string) => ({dataset: {act: a, agent}}) as any;
const tick = (agent: string, checked: boolean) => change(ctx, {dataset: {act: "pk-tick", agent}, checked} as any, "change");
/** One row's html. */
const rowOf = (html: string, id: string) => html.match(new RegExp(`<div class="frow pick[^"]*" data-key="pk-${id}">[\\s\\S]*?(?=<div class="frow pick|</div>\\s*(?:<p|<div class="pkbar"))`))![0];
const set = (html: string) => html.match(/<button class="btn cta" data-act="pk-set"[^>]*>/)![0];
/** The footer bar, the last thing drawn; "" when there is none. */
const barOf = (html: string) => html.match(/<div class="pkbar">[\s\S]*$/)?.[0] ?? "";
const reset = async (t: Record<string, A | Error>) => {
    table = t; await load(ctx);
    for (const a of ["pk-close"]) { ctx.first = true; if (/data-act="pk-close"/.test(render(ctx, {first: true}))) click(ctx, btn(a)); }
    for (const k in store) delete store[k];
    ctx.first = true; calls.length = 0; failing = new Set(); failText = ""; gate = {}; overlap = false; running = 0;
};
const idle = {codex: act({Notice: notice}), opencode: act(), gemini: act()};

// 1. Rows, order and states.
await reset({codex: act({Notice: notice}), opencode: act({Found: false}), gemini: act({SetUp: "", Reason: noBundle})});
let html = render(ctx, {first: true});
const order = ["Antigravity", "Claude Code", "Codex", "Gemini CLI", "OpenCode"].map(n => html.indexOf(`<span class="name">${n}</span>`));
assert.ok(order.every((n, i) => n > 0 && (!i || n > order[i - 1])), "five rows, by name");
assert.match(html, /<h1>Choose your agents<\/h1>/);
assert.ok(html.includes("Agent Chime sets up the agents you tick. You can change this later in Preferences."));
assert.match(rowOf(html, "codex"), /Found on this Mac/);
assert.match(rowOf(html, "codex"), /type="checkbox" data-act="pk-tick" data-agent="codex" checked >/); // tickable: starts ticked
assert.ok(rowOf(html, "codex").includes(notice), "Codex's helper notice shows beside its row");
assert.match(rowOf(html, "opencode"), /Not found on this Mac/);
assert.match(rowOf(html, "opencode"), /type="checkbox"[^>]*disabled/);
assert.ok(!/checked/.test(rowOf(html, "opencode")));
assert.ok(rowOf(html, "gemini").includes(noBundle) && /disabled/.test(rowOf(html, "gemini")), "any other reason is the state line and blocks the tick");
assert.match(rowOf(html, "claude"), /Checking…/, "Claude Code is set up from the app");
// The agents not available yet fold into one line under the list, never a row.
assert.equal(html.match(/can't set these up yet/g)!.length, 1);
assert.ok(html.includes('</div>\n      <p class="small subtle sub">Agent Chime can\'t set these up yet: Qoder, Cursor CLI, Pi</p>'), "right under the list");
for (const id of ["qoder", "cursor", "pi"]) assert.ok(!html.includes(`pk-${id}`), `${id} has no row and never reaches the app`);
assert.ok(html.includes("Not now") && !html.includes("Continue") && !html.includes("sounds and delivery"));
// The buttons sit in the footer bar, after the list, with a count of the ticks.
assert.ok(barOf(html).includes('data-act="pk-close" >Not now<') && barOf(html).includes('data-act="pk-set" >Set up<'), "both buttons in the bar");
assert.ok(html.indexOf("can't set these up yet") < html.indexOf('<div class="pkbar">') && !html.includes('<div class="pkbtns">'), "the bar comes after the list");
assert.match(barOf(html), /<span class="small subtle" aria-live="polite">1 agent ticked<\/span>/);
assert.ok(!html.includes("Remove"), "Remove is Preferences only");
// Row text is escaped.
await reset({codex: act({Reason: "<b>x</b>", SetUp: ""}), opencode: act(), gemini: act()});
assert.ok(!render(ctx, {first: true}).includes("<b>"));

// 2. Default ticks and Set up runs the ticked agents, in order, only those.
await reset({...idle});
tick("opencode", false);
assert.ok(!/checked/.test(rowOf(render(ctx, {first: true}), "opencode")));
click(ctx, btn("pk-set"));
await settle();
assert.deepEqual(calls, ["set:codex", "set:gemini"]);
assert.equal(store["picker-done"], "1", "Set up stores the answer");
assert.ok(!overlap, "one after another");
assert.equal(ctx.focus, '[data-act="pk-close"]', "focus goes to Done");
assert.match(render(ctx, {first: true}), /aria-live="polite"/);
html = render(ctx, {first: true});
assert.ok(html.includes("codex is set up. " + steps.codex) && html.includes("gemini is set up. Restart Gemini CLI.<br>Careful."));
assert.ok(barOf(html).includes('<button class="btn" data-act="pk-test" >Send test notification</button><button class="btn cta" data-act="pk-close">Done</button>') && !html.includes("data-act=\"pk-set\"") && !html.includes("Not now"), "after a run the bar holds Send test and Done");
assert.equal(checks, 1, "the app reads the agents again after");
click(ctx, btn("pk-close"));
assert.equal(ctx.first, false);
table = {...idle}; await load(ctx);
assert.ok(/ checked/.test(rowOf(render(ctx, {first: true}), "opencode")), "the unticked box is forgotten after a run");

// 3. A failure moves on: three ticked, the second fails, three result lines.
await reset({...idle});
failing.add("opencode");
click(ctx, btn("pk-set"));
await settle();
assert.deepEqual(calls, ["set:codex", "set:opencode", "set:gemini"]);
html = render(ctx, {first: true});
for (const t of ["codex is set up.", "OpenCode was not set up. opencode failed", "gemini is set up."]) assert.ok(html.includes(t), t);
assert.equal([...html.matchAll(/<span class="lead (ok|info|bad)">/g)].map(m => m[1]).join(), "info,info,bad"); // by name: a step inside Codex, a success with a warning (a note, never the triangle), error
click(ctx, btn("pk-close"));
// Only Codex has a step inside the agent; any other success is the green tick, though Go always sends a next step.
await reset({codex: act(), opencode: act(), gemini: act({Found: false})});
click(ctx, btn("pk-set"));
await settle();
html = render(ctx, {first: true});
assert.equal([...html.matchAll(/<span class="lead (ok|info|bad)">/g)].map(m => m[1]).join(), "info,ok");
assert.ok(html.includes("opencode is set up. Restart OpenCode."));
click(ctx, btn("pk-close"));
// An engine error is escaped.
await reset({...idle});
failing.add("gemini"); failText = "<b>x</b>";
click(ctx, btn("pk-set"));
await settle();
html = render(ctx, {first: true});
assert.ok(!html.includes("<b>") && html.includes("Gemini CLI was not set up. &lt;b&gt;x&lt;/b&gt;"));
click(ctx, btn("pk-close"));

// 4. While running the button is off, boxes are locked, and a double press runs once.
await reset({...idle});
let release!: () => void;
gate.codex = new Promise(r => { release = r; });
click(ctx, btn("pk-set"));
click(ctx, btn("pk-set"));
html = render(ctx, {first: true});
assert.match(set(html), /aria-disabled="true"/);
assert.ok(/Setting up…/.test(rowOf(html, "codex")) && /type="checkbox"[^>]*disabled/.test(rowOf(html, "codex")));
tick("opencode", false); // ignored while it runs
assert.match(rowOf(render(ctx, {first: true}), "opencode"), /checked/);
click(ctx, btn("pk-close")); // so is closing
assert.equal(ctx.first, true);
release();
await settle();
assert.deepEqual(calls, ["set:codex", "set:opencode", "set:gemini"], "the second press did nothing");
click(ctx, btn("pk-close"));

// 5. Other rows: not tickable, never removable; the line and the closing button change.
const o = act({Other: true, SetUp: "", Reason: other});
await reset({codex: o, opencode: o, gemini: o, antigravity: o, claude: o});
html = render(ctx, {first: true});
assert.ok(rowOf(html, "codex").includes(other) && !/checked/.test(rowOf(html, "codex")) && /type="checkbox"[^>]*disabled/.test(rowOf(html, "codex")));
assert.ok(html.includes("You can still change sounds and delivery in Agent Chime.") && html.includes(">Continue<") && !html.includes("Not now"));
assert.match(set(html), /disabled/);
click(ctx, btn("pk-set")); await settle();
assert.deepEqual(calls, [], "Set up stays off");
assert.ok(!render(ctx, {first: false}).includes("Remove"), "no Remove for Other even if Go said so");
table = {codex: o, opencode: o, gemini: o, antigravity: o, claude: o}; await load(ctx);
assert.equal(needsFirst(ctx), true, "all Other: the screen shows, with Continue");
click(ctx, btn("pk-close"));
assert.equal(store["picker-done"], "1");

// 6. No engine in the build (and Windows): Set up is off, Not now closes and stores.
const none = act({SetUp: "", Reason: noBundle});
await reset({codex: none, opencode: none, gemini: none, antigravity: none});
html = render(ctx, {first: true});
assert.match(set(html), /disabled/);
assert.ok(html.includes(noBundle) && html.includes(">Not now<"));
assert.equal(needsFirst(ctx), true);
click(ctx, btn("pk-close"));
assert.equal(ctx.first, false);
assert.equal(store["picker-done"], "1");
assert.equal(needsFirst(ctx), false, "answered once");

// 7. When the first-launch screen shows: nothing set up, not answered, storage may be missing.
await reset({...idle});
assert.equal(needsFirst(ctx), true);
await reset({codex: act({Remove: true, SetUp: "repair"}), opencode: act(), gemini: act()});
assert.equal(needsFirst(ctx), false, "something is set up by Agent Chime");
await reset({...idle});
const keep = ctx.remember;
ctx.remember = () => null; // storage unavailable: only the "nothing set up" rule
assert.equal(needsFirst(ctx), true);
click(ctx, btn("pk-close"));
assert.equal(needsFirst(ctx), true, "no memory: shows again");
await reset({codex: act({Remove: true}), opencode: act(), gemini: act()});
assert.equal(needsFirst(ctx), false);
ctx.remember = keep;
await reset({codex: new Error("boom"), opencode: new Error("boom"), gemini: new Error("boom"), antigravity: new Error("boom")});
assert.equal(needsFirst(ctx), false, "nothing could be read: do not ask");
assert.ok(render(ctx, {first: false}).includes("boom"));

// 8. Preferences: the same rows with the Agents heading, Remove per agent, and a bar while Apply has something to do.
// Nothing pending (set up, or not found): no bar, no Set up.
await reset({codex: act({Remove: true, SetUp: "repair"}), opencode: act({Found: false}), gemini: act({Found: false})});
ctx.first = false;
html = render(ctx, {first: false});
assert.ok(html.startsWith("<h2>Agents</h2>") && !html.includes("Choose your agents") && !html.includes("Not now"));
assert.ok(html.includes("Agent Chime can't set these up yet: Qoder, Cursor CLI, Pi"));
assert.ok(!/ checked/.test(rowOf(html, "codex")), "a repair row starts unticked");
assert.equal(barOf(html), "", "nothing pending: no bar");
assert.match(rowOf(html, "codex"), /Set up by Agent Chime</);
assert.match(rowOf(html, "codex"), /data-act="pk-remove" data-agent="codex"/);
assert.ok(!/pk-remove/.test(rowOf(html, "opencode")) && !/pk-remove/.test(rowOf(html, "gemini")));
assert.ok(rowOf(html, "gemini").includes("Not found on this Mac"));
// A pending agent: found and not set up, or an update inside, starts ticked, and the bar shows on open with what Apply does.
await reset({codex: act({Remove: true, SetUp: "repair"}), opencode: act(), gemini: act({Remove: true, SetUp: "update"})});
html = render(ctx, {first: false});
assert.ok(/ checked/.test(rowOf(html, "opencode")) && / checked/.test(rowOf(html, "gemini")) && !/ checked/.test(rowOf(html, "codex")));
assert.ok(rowOf(html, "gemini").includes("Set up by Agent Chime. An update is ready."));
assert.match(barOf(html), /<span class="small subtle" aria-live="polite">Set up OpenCode · Update Gemini CLI<\/span>/);
assert.ok(barOf(html).includes('data-act="pk-revert" >Revert<') && barOf(html).includes('data-act="pk-set" >Apply<'));
assert.ok(!barOf(html).includes("Remove"), "a tick never removes");
// A repair ticked by hand is a Set up; Revert brings back the opening ticks, the bar stays, focus to the first box.
tick("codex", true); tick("gemini", false);
assert.match(barOf(render(ctx, {first: false})), /aria-live="polite">Set up Codex, OpenCode</);
click(ctx, btn("pk-revert"));
html = render(ctx, {first: false});
assert.ok(!/ checked/.test(rowOf(html, "codex")) && / checked/.test(rowOf(html, "gemini")), "Revert: the opening ticks");
assert.match(barOf(html), /aria-live="polite">Set up OpenCode · Update Gemini CLI</);
assert.equal(ctx.focus, '[data-act="pk-tick"]:enabled', "focus to the first box");
assert.deepEqual(calls, [], "Revert runs nothing");
// Untick all: no bar.
tick("opencode", false); tick("gemini", false);
assert.equal(barOf(render(ctx, {first: false})), "", "nothing ticked: no bar");
click(ctx, btn("pk-set"));
assert.deepEqual(calls, [], "Apply with nothing ticked runs nothing");
// A first-launch tick does not carry into Preferences.
render(ctx, {first: true}); tick("opencode", false); click(ctx, btn("pk-close"));
assert.ok(/ checked/.test(rowOf(render(ctx, {first: false}), "opencode")), "the defaults again after first launch closes");
// Apply runs the ticked agents in order; a repair row does not run.
click(ctx, btn("pk-set"));
await settle();
assert.deepEqual(calls, ["set:opencode", "set:gemini"], "Codex is not set up again");
html = render(ctx, {first: false});
assert.ok(barOf(html).includes('data-act="pk-close">Done<'), "Done in the bar after a run");
assert.ok(rowOf(html, "codex").includes("Set up by Agent Chime") && !/type="checkbox"[^>]*disabled/.test(rowOf(html, "codex")), "a row that did not run can still be ticked");
tick("codex", true);
html = render(ctx, {first: false});
assert.ok(!html.includes('data-act="pk-close"') && barOf(html).includes('data-act="pk-set" >Apply<') && / checked/.test(rowOf(html, "codex")), "the tick leaves the results: Apply, not Done");
tick("codex", false);
click(ctx, btn("pk-set")); await settle(); // results again
click(ctx, btn("pk-remove", "codex")); await settle();
assert.ok(calls.includes("remove:codex") && !render(ctx, {first: false}).includes('data-act="pk-close"'), "Remove after a run works and leaves the results");
// A Remove: one at a time while it runs; then the result shows on its row and the other rows work again, no Done.
const setUpRow = act({Remove: true, SetUp: "repair"});
await reset({codex: setUpRow, opencode: setUpRow, gemini: act({Found: false})});
gate.codex = new Promise(r => { release = r; });
click(ctx, btn("pk-remove", "codex"));
html = render(ctx, {first: false});
assert.match(rowOf(html, "codex"), /Removing…/);
assert.match(rowOf(html, "opencode"), /data-act="pk-remove"[^>]*aria-disabled="true"/, "locked while a Remove runs: run() would ignore it");
table = {codex: act(), opencode: setUpRow, gemini: act({Found: false})}; // what Go says after
release();
await settle();
assert.deepEqual(calls, ["remove:codex"]);
html = render(ctx, {first: false});
assert.ok(!html.includes(">Done<") && barOf(html) === "", "no Done and no bar after a Remove");
assert.ok(rowOf(html, "codex").includes('<span class="note">codex is removed.</span>') && !/pk-remove/.test(rowOf(html, "codex")), "the result on its row, read again");
assert.ok(!/ checked/.test(rowOf(html, "codex")), "the agent just removed is not ticked to be set up again");
assert.match(rowOf(html, "opencode"), /data-act="pk-remove" data-agent="opencode" aria-label="[^"]*" >/);
assert.equal(ctx.focus, '[data-key="pk-codex"] [data-act="pk-tick"]');
click(ctx, btn("pk-revert"));
assert.ok(!/ checked/.test(rowOf(render(ctx, {first: false}), "codex")), "nor after Revert: unticked is how the view opened");
failing.add("opencode");
click(ctx, btn("pk-remove", "opencode"));
await settle();
assert.deepEqual(calls, ["remove:codex", "remove:opencode"], "the next Remove works without Done");
html = render(ctx, {first: false});
assert.ok(rowOf(html, "opencode").includes('<span class="note bad">OpenCode was not removed. opencode failed</span>'));
assert.ok(!html.includes("codex is removed."), "only the latest result shows");

// 9. A row whose folder was not found says where the app looked, as Go gives it (home already ~), escaped.
await reset({codex: act({Found: false, Folder: "~/.codex"}), opencode: act({Found: false, Folder: "/opt/<b>oc"}), gemini: act({Folder: "/home/someone/.gemini"})});
html = render(ctx, {first: true});
assert.ok(rowOf(html, "codex").includes('<span class="small subtle">Looked in ~/.codex</span>'));
assert.ok(rowOf(html, "opencode").includes("Looked in /opt/&lt;b&gt;oc") && !html.includes("<b>"));
await reset({codex: act({Found: false, Folder: "/Users/someone-else/.codex"}), opencode: act(), gemini: act()});
assert.ok(rowOf(render(ctx, {first: true}), "codex").includes("Looked in /Users/someone-else/.codex"), "another user's folder is never shortened here");
assert.ok(!rowOf(html, "gemini").includes("Looked in"), "found rows do not say it");
await reset({codex: act({Found: false, Other: true, SetUp: "", Reason: other}), opencode: act({Found: false, SetUp: "", Reason: noBundle}), gemini: act()});
html = render(ctx, {first: true});
assert.ok(!html.includes("Looked in"), "only rows that read Not found on this Mac");

// 10. Claude Code: tickable when found; it runs last; the row running says so, queued rows wait.
await reset({...idle, claude: act()});
html = render(ctx, {first: true});
assert.match(rowOf(html, "claude"), /type="checkbox" data-act="pk-tick" data-agent="claude" checked >/);
let releaseClaude!: () => void;
gate.codex = new Promise(r => { release = r; });
gate.claude = new Promise(r => { releaseClaude = r; });
click(ctx, btn("pk-set"));
html = render(ctx, {first: true});
assert.ok(/Setting up…</.test(rowOf(html, "codex")) && /<progress/.test(rowOf(html, "codex")));
for (const id of ["opencode", "gemini", "claude"]) assert.ok(rowOf(html, id).includes("Waiting…") && !/<progress/.test(rowOf(html, id)), `${id} waits`);
assert.equal(html.match(/<progress/g)!.length, 1, "one bar: the agent being set up");
release();
await settle();
html = render(ctx, {first: true});
assert.ok(rowOf(html, "claude").includes("Setting up… This can take a minute.") && /<progress/.test(rowOf(html, "claude")));
assert.ok(!html.includes("Waiting…"));
releaseClaude();
await settle();
assert.deepEqual(calls, ["set:codex", "set:opencode", "set:gemini", "set:claude"], "Claude Code last");
assert.ok(render(ctx, {first: true}).includes("claude is set up. Start a new Claude Code session."));
click(ctx, btn("pk-close"));
// Not found, or the original installed: not tickable.
await reset({...idle, claude: act({Found: false, Folder: "~/.claude"})});
html = render(ctx, {first: true});
assert.ok(rowOf(html, "claude").includes("Not found on this Mac") && /type="checkbox"[^>]*disabled/.test(rowOf(html, "claude")));
// The original installed after ours: only Claude Code's row still offers Remove, for Agent Chime's own setup.
await reset({codex: act({Other: true, SetUp: "", Reason: other, Remove: true}), opencode: o, gemini: o, claude: act({Other: true, SetUp: "", Reason: other, Remove: true})});
ctx.first = false;
html = render(ctx, {first: false});
assert.ok(rowOf(html, "claude").includes(other) && !/ checked/.test(rowOf(html, "claude")) && /type="checkbox"[^>]*disabled/.test(rowOf(html, "claude")));
assert.match(rowOf(html, "claude"), /data-act="pk-remove" data-agent="claude"/);
assert.ok(!/pk-remove/.test(rowOf(html, "codex")), "no Remove for another agent of the original's");
gate.claude = new Promise(r => { releaseClaude = r; });
click(ctx, btn("pk-remove", "codex"));
click(ctx, btn("pk-remove", "claude"));
assert.match(rowOf(render(ctx, {first: false}), "claude"), /Removing…/);
releaseClaude();
await settle();
assert.deepEqual(calls, ["remove:claude"]);
// Antigravity: a row of its own, listed first by name, set up after Gemini CLI and before Claude Code.
await reset({codex: act({Found: false}), opencode: act({Found: false}), gemini: act({Found: false}), antigravity: act({Folder: "~/.gemini/antigravity-cli"}), claude: act({Found: false})});
html = render(ctx, {first: true});
assert.ok(rowOf(html, "antigravity").includes("Antigravity") && / checked/.test(rowOf(html, "antigravity")), "Antigravity starts ticked when found");
assert.ok(html.indexOf('<span class="name">Antigravity</span>') < html.indexOf('<span class="name">Claude Code</span>'));
click(ctx, btn("pk-set"));
await settle();
assert.deepEqual(calls, ["set:antigravity"]);
assert.ok(render(ctx, {first: true}).includes("antigravity is set up. Restart Antigravity."));
// 11. Send test notification: beside Done after a run that set something up; one at a time; what it said shows in the bar.
await reset({...idle});
click(ctx, btn("pk-set"));
await settle();
calls.length = 0;
let releaseTest!: () => void;
gate.test = new Promise(r => { releaseTest = r; });
click(ctx, btn("pk-test"));
click(ctx, btn("pk-test"));
html = render(ctx, {first: true});
assert.match(barOf(html), /aria-live="polite">Sending…<[\s\S]*data-act="pk-test" aria-disabled="true"/);
releaseTest();
await settle();
assert.deepEqual(calls, ["test"], "a second press while sending does nothing");
assert.ok(barOf(render(ctx, {first: true})).includes("Test notification sent. If you don't see it, check Notifications in System Settings."));
failing.add("test"); failText = "desktop notifications <b>off</b>"; gate = {};
click(ctx, btn("pk-test"));
await settle();
assert.ok(barOf(render(ctx, {first: true})).includes("desktop notifications &lt;b&gt;off&lt;/b&gt;"), "the error, escaped");
// Alert volume 0: after a test that was sent, the warning and its button show above the bar, first launch and Preferences alike.
const warning = "Your Mac's alert volume is 0, so notification sounds are silent.";
const sendTest = async (on: boolean, fails = false) => { silent = on; failing = new Set(fails ? ["test"] : []); gate = {}; click(ctx, btn("pk-test")); await settle(); };
await sendTest(false);
for (const first of [true, false]) assert.ok(!render(ctx, {first}).includes(warning), `not silent: no warning (first ${first})`);
await sendTest(true);
for (const first of [true, false]) {
    html = render(ctx, {first});
    assert.ok(html.includes(warning) && html.indexOf(warning) < html.indexOf('<div class="pkbar">'), `silent: the warning, above the bar (first ${first})`);
    assert.ok(html.includes(`<p role="status" class="notice">${(await import("../src/icons.ts")).icon("danger-triangle-linear")}<span>${warning}`), "announced: the bar's live region is a span, which cannot hold it; a warning, not a soft note");
    assert.ok(html.includes('data-act="close-note" data-note="alert-volume-closed" aria-label="Close alert volume warning"'), "closable");
    assert.match(html, /<button class="linkbtn" data-act="pk-sound">Open Sound Settings<\/button>/);
    assert.ok(barOf(html).includes("Test notification sent."), "with the result");
}
calls.length = 0;
click(ctx, btn("pk-sound"));
await settle();
assert.deepEqual(calls, ["sound"], "the button opens Sound settings");
// Opening Sound settings fails: the bar says why, and the warning goes with the result it belonged to.
failing = new Set(["sound"]); failText = "no <pane>";
click(ctx, btn("pk-sound"));
await settle();
html = render(ctx, {first: true});
assert.ok(barOf(html).includes("no &lt;pane&gt;") && !html.includes(warning), "the error, not the warning");
// A second test while the first one's warning shows: none while it sends.
await sendTest(true);
let releaseSecond!: () => void;
gate.test = new Promise(r => { releaseSecond = r; });
click(ctx, btn("pk-test"));
assert.ok(!render(ctx, {first: true}).includes(warning), "no warning from the last test while this one sends");
releaseSecond();
await settle();
await sendTest(true, true);
assert.ok(!render(ctx, {first: true}).includes(warning), "a failed test says only why it failed");
// Window focus: read again only while a sent test's result shows; redraw only on a change.
reads = 0;
recheck(ctx);
await settle();
assert.equal(reads, 0, "after a failed test the warning cannot show: nothing read");
await sendTest(false);
reads = 0; renders = 0;
recheck(ctx);
await settle();
assert.deepEqual([reads, renders], [1, 0], "unchanged: read, no redraw");
silent = true;
recheck(ctx);
await settle();
assert.equal(renders, 1, "changed to 0: one redraw");
assert.ok(render(ctx, {first: true}).includes(warning), "the warning shows");
silent = false;
recheck(ctx);
await settle();
assert.equal(renders, 2, "raised again: one redraw");
assert.ok(!render(ctx, {first: true}).includes(warning), "the warning goes");
// Close: hidden until the next app update, whatever the volume does meanwhile.
{
    const shows = async () => { recheck(ctx); await settle(); return render(ctx, {first: true}).includes(warning); };
    const closeBtn = {dataset: {act: "close-note", note: "alert-volume-closed"}} as any;
    silent = true;
    assert.ok(await shows(), "at 0: the warning");
    click(ctx, closeBtn);
    assert.ok(!render(ctx, {first: true}).includes(warning), "closed: hidden");
    assert.equal(store["alert-volume-closed"], version, "the version it was closed on, kept across launches");
    assert.equal(ctx.focus, '[data-act="pk-test"]', "focus goes to Send test: the close button is gone");
    assert.ok(!await shows(), "a later read of 0 keeps it hidden");
    await sendTest(true);
    assert.ok(!render(ctx, {first: true}).includes(warning), "so does a new test that reads 0");
    silent = false;
    await shows();
    silent = true;
    assert.ok(!await shows(), "above 0 and back to 0: still hidden until an update");
    store["alert-volume-closed"] = "0.0.0-older";
    assert.ok(await shows(), "closed on another version: an update shows it again");
    silent = false;
    await shows();
}
click(ctx, btn("pk-close"));
await reset({...idle});
click(ctx, btn("pk-test"));
assert.deepEqual(calls, [], "no test before a run");
reads = 0;
recheck(ctx);
assert.equal(reads, 0, "no result on screen: nothing read");
// Every agent failed: nothing to test.
failing = new Set(["codex", "opencode", "gemini"]);
click(ctx, btn("pk-set"));
await settle();
html = render(ctx, {first: true});
assert.ok(!html.includes("pk-test") && barOf(html).includes(">Done<"));
click(ctx, btn("pk-close"));
// 12. Restart: only a row whose desktop app was open after its setup, in place of the step; Go asks and says what happened.
await reset({...idle});
appOpen = "opencode";
click(ctx, btn("pk-set"));
await settle();
html = render(ctx, {first: true});
assert.ok(rowOf(html, "opencode").includes("opencode is set up. If it also runs in a terminal, restart it there.") && !rowOf(html, "opencode").includes("Restart OpenCode."));
assert.match(rowOf(html, "opencode"), /<\/div><button class="btn" data-act="pk-restart" data-agent="opencode" aria-label="Restart the OpenCode app" >Restart<\/button><\/div>/, "a real button at the row's right edge");
assert.ok(!/pk-restart/.test(rowOf(html, "gemini")) && rowOf(html, "gemini").includes("Restart Gemini CLI."), "a CLI keeps its line");
assert.ok(!/pk-restart/.test(rowOf(html, "codex")));
calls.length = 0;
let releaseRestart!: () => void;
gate.restart = new Promise(r => { releaseRestart = r; });
restartSays = "OpenCode restarted.";
click(ctx, btn("pk-restart", "opencode"));
click(ctx, btn("pk-restart", "opencode"));
html = render(ctx, {first: true});
assert.match(rowOf(html, "opencode"), /data-act="pk-restart"[^>]*aria-disabled="true"/);
assert.ok(rowOf(html, "opencode").includes('<span class="note">Restarting…</span>'), "the row says it is busy");
releaseRestart();
await settle();
assert.deepEqual(calls, ["restart:opencode"], "one at a time");
assert.ok(rowOf(render(ctx, {first: true}), "opencode").includes('<span class="note">OpenCode restarted.</span>'));
restartSays = ""; gate = {}; // cancelled in the dialog: the last note stays, nothing new
click(ctx, btn("pk-restart", "opencode"));
await settle();
assert.ok(rowOf(render(ctx, {first: true}), "opencode").includes("OpenCode restarted."));
failing.add("restart"); failText = "Could not quit <b>";
click(ctx, btn("pk-restart", "opencode"));
await settle();
assert.ok(rowOf(render(ctx, {first: true}), "opencode").includes('<span class="note bad">Could not quit &lt;b&gt;</span>'));
click(ctx, btn("pk-restart", "gemini"));
assert.equal(calls.filter(c => c === "restart:gemini").length, 0, "no Restart for a row without the button");
click(ctx, btn("pk-close"));
appOpen = "";
console.log("picker ok");
