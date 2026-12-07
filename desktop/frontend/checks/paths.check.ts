// Run: node checks/paths.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
import assert from "node:assert/strict";
import {bundledName, packOf} from "../src/paths.ts";

assert.equal(packOf("${AGENT_NOTIFICATIONS_ROOT}/sounds/packs/akx-notifications/Calm.wav"), "akx-notifications");
assert.equal(packOf("C:\\x\\sounds\\packs\\uisfx-minimal\\error.mp3"), "uisfx-minimal");
assert.equal(packOf("${AGENT_NOTIFICATIONS_ROOT}/sounds/error.mp3"), undefined);
// A bundled sound is named as the sound list names it; the user's own file is not bundled.
assert.equal(bundledName("${CLAUDE_PLUGIN_ROOT}/sounds/task-complete.mp3"), "task-complete");
assert.equal(bundledName("${AGENT_NOTIFICATIONS_ROOT}\\sounds\\question.mp3"), "question");
assert.equal(bundledName("${AGENT_NOTIFICATIONS_ROOT}/sounds/packs/akx-notifications/Calm.wav"), "Calm");
assert.equal(bundledName("/Users/me/sounds/task-complete.mp3"), undefined);
console.log("paths ok");
