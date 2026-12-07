// Run: node checks/usage.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
import assert from "node:assert/strict";
import {usageRow} from "../src/usagerows.ts";

const on = {Available: true, On: true};
// On by default from the first start: the switch shows on, with no notice and no buttons to answer.
assert.match(usageRow(on), /<input[^>]* checked [^>]*>/);
assert.doesNotMatch(usageRow(on), /disabled|<button|usage-notice/);
for (const said of ["Google Analytics", "app version", "operating system", "random ID", "Never file paths", "Off also deletes the ID"]) assert.ok(usageRow(on).includes(said), said);

// The switch shows the choice; a build that sends nothing has it off and disabled.
assert.doesNotMatch(usageRow({...on, On: false}), /checked/);
const dev = usageRow({Available: false, On: true});
assert.match(dev, /disabled/);
assert.doesNotMatch(dev, /checked/);
assert.match(dev, /sends no usage counts/);
assert.match(usageRow(null), /disabled/);
console.log("usage checks passed");
