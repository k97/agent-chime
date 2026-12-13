// Run: node checks/cues.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {allNotes, cueHTML} from "../src/cuerows.ts";

const view = {Agent: "opencode", Path: "/c/agent-notifications.json", Revision: "r", DesktopEnabled: true, SystemSound: false,
    DesktopOverridden: false, SoundOverridden: false, ReadOnly: "",
    Events: ["task_complete", "question", "permission_request", "opencode_error"].map(Status => ({Status, Enabled: true, Overridden: false}))};
const seen = {Agent: "opencode", State: "managed", Reason: "", SharedFile: false};
const g = (name: string) => `<svg class="i" data-glyph="${name}"></svg>`; // what cues.ts passes as icon
const html = cueHTML(view, seen, g);
for (const gone of ["<select", 'type="range"', 'type="text"', 'data-act="play"', 'data-act="test"']) assert.ok(!html.includes(gone));
assert.equal(html.match(/data-act="cue-event"/g)!.length, 4);
// no-consent renders no input
assert.ok(!cueHTML(view, {...seen, State: "no-consent", Reason: "off at setup"}, g).includes("<input"));
const ro = cueHTML({...view, ReadOnly: "old engine"}, seen, g);
assert.equal(ro.match(/<input/g)!.length, ro.match(/<input[^>]*disabled/g)!.length);
assert.equal(ro.match(/<button/g)!.length, 2, "the bell and the speaker");
assert.equal((ro.match(/<button[^>]*disabled/g) ?? []).length, 2, "read-only: the icon buttons are off too");
assert.ok(!cueHTML(view, {...seen, State: "damaged", Reason: "<img>"}, g).includes("<img>"));
assert.match(allNotes([seen])[0].text, /don't reach it/);
assert.match(allNotes([{...seen, Agent: "cursor", SharedFile: true}])[0].text, /^Follows these switches unless its own tab overrides them\. It ignores/);
assert.match(allNotes([{...seen, Agent: "cursor"}])[0].text, /^Uses another settings file, so changes here don't reach it\.$/);
assert.equal(allNotes([{...seen, Agent: "pi"}, {...seen, Agent: "cursor"}])[0].text, "Use another settings file, so changes here don't reach them.");
assert.match(allNotes([{...seen, Agent: "qoder"}])[0].text, /^Plays only/);
assert.match(allNotes([{...seen, Agent: "gemini"}, {...seen, Agent: "antigravity"}])[0].text, /^Follow these switches unless their own tab.*They ignore/);
assert.deepEqual(allNotes([{...seen, Agent: "gemini"}, {...seen, Agent: "antigravity"}, seen]).map(n => n.agents), [["gemini", "antigravity"], ["opencode"]]);

// The pinned switches and labels, each switch showing its stored value.
assert.match(html, /OpenCode plays only your system's default sound\. Sound files, volume and titles can't be changed for it\./);
// The note is one spaced block above whatever follows it, for every observer tab that shows it.
assert.match(readFileSync(new URL("../src/style.css", import.meta.url), "utf8"), /^\.intro \{ margin-bottom: 16px; \}$/m);
for (const [agent, state] of [["opencode", "managed"], ["cursor", "managed"], ["opencode", "no-consent"]]) {
    const page = cueHTML(view.Agent === agent ? view : {...view, Agent: agent}, {...seen, Agent: agent, State: state}, g);
    assert.match(page, /^<div class="intro"><p class="subtle">(?:(?!<\/div>).)*<\/p><\/div><(?:div class="master"|p class="notice")/s, `${agent} ${state}`);
}
for (const text of ["Notifications", "System sound", "Task complete", "Question", "Permission request", "Error"]) assert.ok(html.includes(`>${text}</label>`), text);
assert.match(html, /<input[^>]* checked [^>]*data-act="cue-notify"/);
assert.doesNotMatch(html, /<input[^>]* checked [^>]*data-act="cue-sound"/);
assert.ok(html.includes('data-key="opencode_error"'));
assert.ok(!html.includes("Use default") && !html.includes("Grok Build"));

// Cursor: its own line, and overrides that can be undone unless the screen is read-only.
const cursor = {...view, Agent: "cursor", SoundOverridden: true, Events: [{Status: "agent_stopping", Enabled: false, Overridden: true}]};
const own = cueHTML(cursor, {...seen, Agent: "cursor"}, g);
assert.ok(own.includes("Checked with Cursor CLI before the Grok Build rename; newer releases are not yet verified."));
assert.ok(own.includes(">Agent stopped</label>"));
assert.equal(own.match(/Only Cursor CLI · <button[^>]*>Use default/g)!.length, 2);
const locked = cueHTML({...cursor, ReadOnly: "<b>old</b>"}, {...seen, Agent: "cursor"}, g);
assert.equal(locked.match(/<button/g)!.length, locked.match(/<button[^>]*disabled/g)!.length);
assert.ok(locked.includes("&lt;b&gt;old"));
// An unmanaged agent points at its setup guide, even before any settings load.
assert.match(cueHTML(null, {...seen, Agent: "cursor", State: "no-consent", Reason: "off at setup"}, g), /off at setup.*Cursor CLI setup guide/s);
assert.match(cueHTML(null, seen, g), /Loading settings/);
// One agent's settings never draw under another's tab.
const wrong = cueHTML(cursor, seen, g);
assert.match(wrong, /Loading settings/);
assert.ok(!wrong.includes("<input"));
// The guide is a link the app opens, not a repository path.
const unmanaged = cueHTML(null, {...seen, State: "damaged", Reason: "broken"}, g);
assert.match(unmanaged, /data-url="https:\/\/github\.com\/k97\/agent-chime\/blob\/HEAD\/docs\/opencode-notifications\.md">OpenCode setup guide<\/button>/);
assert.ok(!unmanaged.includes("(docs/"));
// With close, the read-only note and an unmanaged agent's reason close per agent, in their own look; null is closed.
const btn = (key: string, name: string) => `<button data-note="${key}" aria-label="Close ${name}">x</button>`;
assert.ok(cueHTML({...view, ReadOnly: "old engine"}, seen, g, btn).includes('<p class="notice"><span>old engine</span><button data-note="sounds-readonly-closed:opencode" aria-label="Close OpenCode read-only note">x</button></p>'));
assert.ok(!cueHTML({...view, ReadOnly: "old engine"}, seen, g, () => null).includes("old engine"), "closed: gone");
assert.match(cueHTML(null, {...seen, Agent: "cursor", State: "no-consent", Reason: "off at setup"}, g, btn), /<p class="notice"><span>off at setup[^]*?<\/span><button data-note="sounds-reason-closed:cursor" aria-label="Close Cursor CLI setup note">x<\/button><\/p>$/);
assert.ok(!cueHTML(null, {...seen, State: "no-consent", Reason: "off at setup"}, g, () => null).includes("off at setup"), "closed: gone");
// reason draws the reason note, as cues.ts does with box(); a closed one stays gone.
const reason = (html: string, key: string, name: string) => `<R ${key} ${name}>${html}</R>`;
assert.match(cueHTML(null, {...seen, Agent: "gemini", State: "no-consent", Reason: "off at setup"}, g, btn, reason), /<R sounds-reason-closed:gemini Gemini CLI setup note>off at setup See the [^]*<\/R>$/);
assert.ok(!cueHTML(null, {...seen, State: "no-consent", Reason: "off at setup"}, g, () => null, reason).includes("off at setup"), "closed: gone");
console.log("cues ok");
