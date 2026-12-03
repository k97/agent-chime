// Run: node checks/paths.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
import assert from "node:assert/strict";
import {packOf} from "../src/paths.ts";

assert.equal(packOf("${AGENT_NOTIFICATIONS_ROOT}/sounds/packs/akx-notifications/Calm.wav"), "akx-notifications");
assert.equal(packOf("C:\\x\\sounds\\packs\\uisfx-minimal\\error.mp3"), "uisfx-minimal");
assert.equal(packOf("${AGENT_NOTIFICATIONS_ROOT}/sounds/error.mp3"), undefined);
console.log("paths ok");
