// Run: node checks/usage.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
import assert from "node:assert/strict";
import {usageNotice, usageRow, withUsageNotice} from "../src/usagerows.ts";

const first = {Available: true, On: true, Noticed: false};
// The notice shows only in a build that sends, until answered, and offers Turn off right there.
const notice = usageNotice(first);
assert.match(notice, /data-act="usage-off"[^>]*>Turn off</);
assert.match(notice, /data-act="usage-on"[^>]*>OK</);
for (const said of ["Google Analytics", "app version", "operating system", "random ID", "Never file paths", "Nothing has been sent yet", "Preferences"]) assert.ok(notice.includes(said), said);
assert.equal(usageNotice({...first, Noticed: true}), "");
assert.equal(usageNotice({...first, Available: false}), "");
assert.equal(usageNotice(null), "");

// The switch shows the choice; a build that sends nothing has it off and disabled.
assert.match(usageRow(first), /<input[^>]* checked [^>]*>/);
assert.doesNotMatch(usageRow(first), /disabled/);
assert.doesNotMatch(usageRow({...first, On: false}), /checked/);
const dev = usageRow({Available: false, On: true, Noticed: false});
assert.match(dev, /disabled/);
assert.doesNotMatch(dev, /checked/);
assert.match(dev, /sends no usage counts/);
assert.match(usageRow(null), /disabled/);

// The notice is always reached: above every screen of the app, and so after the first-launch picker's
// Done or Not now (the picker alone is drawn in place of the app, with no notice, and never hides it).
assert.ok(withUsageNotice(first, "<h1>Sounds</h1>").startsWith(notice));
assert.ok(withUsageNotice(first, "<h1>Sounds</h1>").endsWith("<h1>Sounds</h1>"));
assert.equal(withUsageNotice({...first, Noticed: true}, "<h1>Sounds</h1>"), "<h1>Sounds</h1>");
console.log("usage checks passed");
