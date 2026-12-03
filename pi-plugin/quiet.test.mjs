import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { copyFileSync, constants, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { test } from "node:test";

// The installed primary is a copy of node, so argv[1] "pi-quiet" runs the
// script of that name in the session's working directory.
async function fixture(t, reply, session = "native-session") {
  const root = realpathSync(mkdtempSync(join(tmpdir(), "TEST-pi-quiet-")));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  for (const part of ["active/com.universal-agent-plugins.pi", "data", "runtime/bin", "project"]) mkdirSync(join(root, part), { recursive: true, mode: 0o700 });
  const executable = join(root, "runtime/bin/helper" + (process.platform === "win32" ? ".exe" : ""));
  copyFileSync(process.execPath, executable, constants.COPYFILE_FICLONE);
  const primaryHash = createHash("sha256").update(readFileSync(executable)).digest("hex");
  const source = join(root, "active/com.universal-agent-plugins.pi/index.ts");
  copyFileSync(new URL("../portable-package/com.universal-agent-plugins.pi/index.ts", import.meta.url), source);
  writeFileSync(join(root, "active/package.json"), '{"type":"module"}');
  writeFileSync(join(root, "project/package.json"), '{"type":"module"}');
  const descriptor = { schema_version: 1, bootstrap_version: 1, active_path: join(root, "active"), package_root: join(root, "active"), data_root: join(root, "data"), canonical_tree_digest: "sha256:" + "2".repeat(64) };
  const revision = { projection_digest: "sha256:" + "1".repeat(64), canonical_digest: descriptor.canonical_tree_digest, bootstrap_version: 1, binding_id: "binding", runtime_root: join(root, "runtime"), primary_sha256: primaryHash };
  const locator = "agent-notify-" + "a".repeat(64) + ".json";
  const publish = loaded => writeFileSync(join(root, "data/pi-runtime.json"), JSON.stringify({ schema_version: 1, locator, executable, primary_sha256: primaryHash, loaded_revision: loaded }));
  publish(revision);
  writeFileSync(join(root, "data", locator), JSON.stringify({ version: 1, integration: "pi", bindingID: "binding", dataRoot: descriptor.data_root, runtimeRoot: revision.runtime_root, primary: "bin/" + executable.split(/[\\/]/).at(-1) }));
  const invoked = join(root, "invoked.json");
  writeFileSync(join(root, "project/pi-quiet"), `import { writeFileSync } from 'node:fs';
    let raw=''; process.stdin.setEncoding('utf8'); process.stdin.on('data', b => raw += b);
    process.stdin.on('end', () => { writeFileSync(${JSON.stringify(invoked)}, JSON.stringify({frame:JSON.parse(raw), argv:process.argv.slice(2), parent:process.ppid}));
      process.stdout.write(${JSON.stringify(reply)}); });`);
  const tools = [];
  const extension = await import(pathToFileURL(source));
  extension.default({ on() {}, registerTool(tool) { tools.push(tool); } }, descriptor);
  const context = { mode: "tui", cwd: join(root, "project"), sessionManager: { getSessionId: () => session } };
  const run = level => tools[0].execute("call", { level }, undefined, undefined, context);
  return { extension, descriptor, revision, publish, tools, run, selector: join(descriptor.data_root, locator), invocation: () => JSON.parse(readFileSync(invoked, "utf8")), invoked };
}

test("registers set_session_quiet with the shared levels and description", async t => {
  const f = await fixture(t, "{}");
  assert.equal(f.tools.length, 1);
  const [tool] = f.tools;
  assert.equal(tool.name, "set_session_quiet");
  assert.equal(typeof tool.label, "string");
  const shared = readFileSync(new URL("../internal/agentnotify/mcp/run.go", import.meta.url), "utf8");
  assert.ok(shared.includes(`Description: ${JSON.stringify(tool.description)}`));
  assert.deepEqual(tool.parameters, { type: "object", additionalProperties: false, required: ["level"], properties: { level: { type: "string", enum: ["notify", "sound_off", "quiet", "mute_all"] } } });
});

test("a host that refuses the tool still gets the notification handlers", async t => {
  const f = await fixture(t, "{}");
  const events = [];
  f.extension.default({ on(event) { events.push(event); }, registerTool() { throw new Error("TEST refused"); } }, f.descriptor);
  assert.ok(events.includes("agent_settled"));
});

test("execution spawns the installed engine with the native session", async t => {
  const f = await fixture(t, '{"status":"applied"}\n');
  const result = await f.run("quiet");
  assert.match(result.content[0].text, /applied.*quiet/iu);
  const { frame, argv, parent } = f.invocation();
  assert.deepEqual(argv, ["--binding", f.selector]);
  assert.deepEqual(frame, { piPid: process.pid, sessionId: "native-session", level: "quiet", loaded_revision: f.revision });
  assert.equal(parent, process.pid);
});

test("a rejected or unreadable reply reaches the model as not applied", async t => {
  for (const [reply, reason] of [['{"status":"rejected","reason":"authority_denied"}', "authority_denied"], ['{"status":"rejected"}', "unavailable"], ["{}", "unavailable"], ["", "unavailable"], ["not json", "unavailable"]]) {
    const f = await fixture(t, reply);
    await assert.rejects(f.run("mute_all"), new RegExp(`^Error: Not applied: ${reason}\\.`, "u"));
  }
});

test("an extension loaded before an update still names the revision it loaded", async t => {
  const f = await fixture(t, '{"status":"rejected","reason":"authority_denied"}');
  f.publish({ ...f.revision, projection_digest: "sha256:" + "9".repeat(64) });
  await assert.rejects(f.run("quiet"), /Not applied: authority_denied\./u);
  assert.deepEqual(f.invocation().frame.loaded_revision, f.revision);
});

test("a missing session ID spawns nothing", async t => {
  const f = await fixture(t, '{"status":"applied"}', "");
  await assert.rejects(f.run("quiet"), /Not applied: session_unavailable\./u);
  assert.throws(f.invocation, /ENOENT/u);
});
