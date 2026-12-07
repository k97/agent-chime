// Run: node checks/debounce.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
import assert from "node:assert/strict";
import {debounce} from "../src/debounce.ts";

const wait = (ms: number) => new Promise(r => setTimeout(r, ms));
const runs: number[] = [];
const d = debounce(30);

// A burst of arrow presses writes once, with the last value.
for (const v of [1, 2, 3]) d.push(() => runs.push(v));
await wait(60);
assert.deepEqual(runs, [3]);

// flush runs the pending job at once and only once.
d.push(() => runs.push(4));
d.flush();
d.flush();
await wait(60);
assert.deepEqual(runs, [3, 4]);

// A job that flushes again (save() flushes the volume) does not run twice.
d.push(() => { runs.push(5); d.flush(); });
d.flush();
assert.deepEqual(runs, [3, 4, 5]);

// cancel drops the pending job.
d.push(() => runs.push(6));
d.cancel();
await wait(60);
assert.deepEqual(runs, [3, 4, 5]);
console.log("debounce: ok");
