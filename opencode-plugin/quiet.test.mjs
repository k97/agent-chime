import assert from 'node:assert/strict';
import { test } from 'node:test';
import { build } from 'esbuild';

// The V1 hooks of plugin.mjs with the owned host, delivery and observer stubbed.
// The quiet engine is the owned registry's `quiet`, recorded here instead of run.
const key = 'TEST-agent-chime-quiet-' + process.pid;
const ports = `globalThis[${JSON.stringify(key)}]`;
const stubs = {
  './owned-host.mjs': `export const prepareOwnedHost=async()=>${ports}.owned;`,
  './clock-cells.mjs': 'export const selectClockCell=()=>({});',
  './platform-clock.mjs': 'export const createPlatformClock=()=>{};',
  './ipc.mjs': 'export const createPreparedDelivery=()=>({activate:async()=>true,clock:{},dispose(){},beginIngress(){},allowsBirth:()=>true});',
  './native-v1.mjs': 'export const createNativeV1=()=>({dispose(){},ingest(){}});',
  './native-v2.mjs': 'export const createNativeV2=()=>{};export const createRPCCheckpoint=()=>{};',
  'universal-agent-plugins-opencode-events/v1': 'export const createObserver=()=>({dispose(){},observe:()=>Promise.resolve()});',
  'universal-agent-plugins-opencode-events/v2': 'export const createV2Observer=()=>{};',
};
const built = await build({ entryPoints: [new URL('./plugin.mjs', import.meta.url).pathname], bundle: true, write: false,
  platform: 'node', format: 'esm', plugins: [{ name: 'quiet-ports', setup(b) {
    b.onResolve({ filter: /.*/ }, (a) => Object.hasOwn(stubs, a.path) ? { path: a.path, namespace: 'fixture' } : undefined);
    b.onLoad({ filter: /.*/, namespace: 'fixture' }, (a) => ({ contents: stubs[a.path], loader: 'js' }));
  } }] });
const { default: plugin } = await import('data:text/javascript;base64,' + Buffer.from(built.outputFiles[0].text).toString('base64'));

const applied = Buffer.from('{"status":"applied"}\n');
async function start({ hostVersion = '1.18.33', session = (id) => ({ data: { id } }), receipt = applied } = {}) {
  const runs = [];
  globalThis[key] = { owned: { hostVersion, origin: 'a'.repeat(64), isOwned: () => true, runtimeEligibility: () => 'supported',
    registry: { quiet: async (options) => { runs.push(options); return { status: 'ok', output: receipt }; } },
    dispose: async () => ({ reaped: true }) } };
  const client = { session: { get: async ({ path }) => session(path.id), messages() {} } };
  return { hooks: await plugin.server({ client, directory: '/TEST-quiet' }), runs };
}
const call = (asks, ask) => ({ sessionID: 'ses_root', messageID: 'msg_1', callID: 'call_1', abort: new AbortController().signal,
  ask: (input) => { asks.push(input); return ask(); } });
const asked = (hooks, c, level = 'quiet') => hooks.event({ event: { type: 'permission.asked', properties: { id: 'per_1', sessionID: c.sessionID,
  permission: 'agent_chime_quiet', patterns: [level], always: [], metadata: {}, tool: { messageID: c.messageID, callID: c.callID } } } });
const quiet = (hooks, c, level = 'quiet') => hooks.tool.set_session_quiet.execute({ level }, c);

test('ask resolved, prompt observed for this callID → engine run once', async () => {
  const { hooks, runs } = await start(); const asks = [];
  const c = call(asks, () => {
    // The host publishes permission.asked inside ask, before it waits for the reply.
    assert.equal(asked(hooks, c), undefined, 'the event hook records synchronously');
    return Promise.resolve();
  });
  assert.equal(await quiet(hooks, c), 'Agent Chime: this session is now Quiet.');
  assert.deepEqual(asks, [{ permission: 'agent_chime_quiet', patterns: ['quiet'], always: [], metadata: { level: 'quiet' } }]);
  assert.equal(runs.length, 1);
  assert.deepEqual({ ...runs[0], signal: undefined, isCurrent: undefined }, { sessionID: 'ses_root', level: 'quiet', signal: undefined, isCurrent: undefined });
  // The record was used up: a second call that is not asked changes nothing.
  assert.equal(await quiet(hooks, call(asks, () => Promise.resolve())), 'OpenCode did not ask you, so nothing changed.');
  assert.equal(runs.length, 1);
});

test('ask rejected → engine not run, record removed, rejection propagated', async () => {
  const { hooks, runs } = await start(); const asks = [];
  const rejection = new Error('PermissionRejectedError');
  const c = call(asks, () => { asked(hooks, c); return Promise.reject(rejection); });
  await assert.rejects(quiet(hooks, c), (error) => error === rejection);
  assert.equal(await quiet(hooks, call(asks, () => Promise.resolve())), 'OpenCode did not ask you, so nothing changed.');
  assert.equal(runs.length, 0);
});

test('ask resolved, no permission.asked for this callID → engine not run', async () => {
  const { hooks, runs } = await start(); const asks = [];
  assert.equal(await quiet(hooks, call(asks, () => Promise.resolve())), 'OpenCode did not ask you, so nothing changed.');
  assert.equal(asks.length, 1); assert.equal(runs.length, 0);
});

test('prompt observed for another callID → engine not run', async () => {
  const { hooks, runs } = await start(); const asks = [];
  const c = call(asks, () => { asked(hooks, { ...c, callID: 'call_other' }); return Promise.resolve(); });
  assert.equal(await quiet(hooks, c), 'OpenCode did not ask you, so nothing changed.');
  // A call with no call ID never applies, even if an event without one was seen.
  const bare = call(asks, () => { asked(hooks, bare); return Promise.resolve(); }); bare.callID = undefined;
  assert.equal(await quiet(hooks, bare), 'OpenCode did not ask you, so nothing changed.');
  assert.equal(runs.length, 0);
});

test('a prompt for another level with the same IDs → engine not run', async () => {
  // Two calls sharing a call ID, with rules such as {"*":"ask","quiet":"allow"}: only the
  // mute_all call prompts, so the allowed quiet call must not use up that prompt's record.
  const { hooks, runs } = await start(); const asks = [];
  const c = call(asks, () => { asked(hooks, c, 'mute_all'); return Promise.resolve(); });
  assert.equal(await quiet(hooks, c, 'quiet'), 'OpenCode did not ask you, so nothing changed.');
  assert.equal(runs.length, 0);
});

test('child session refused, and a failed lookup refuses, before asking', async () => {
  for (const session of [(id) => ({ data: { id, parentID: 'ses_parent' } }), () => { throw new Error('lookup'); },
    () => ({ error: { name: 'NotFoundError' } }), (id) => ({ id: id + 'x' })]) {
    const { hooks, runs } = await start({ session }); const asks = [];
    const c = call(asks, () => { asked(hooks, c); return Promise.resolve(); });
    assert.equal(await quiet(hooks, c), 'This session cannot be quieted from chat, so nothing changed.');
    assert.equal(asks.length, 0); assert.equal(runs.length, 0);
  }
});

test('the plugin checks the level itself', async () => {
  const { hooks, runs } = await start(); const asks = [];
  for (const level of ['loud', '', undefined, 'QUIET', ['quiet']]) {
    const c = call(asks, () => { asked(hooks, c); return Promise.resolve(); });
    assert.match(await hooks.tool.set_session_quiet.execute({ level }, c), /^Unknown level, so nothing changed\./);
  }
  assert.equal(asks.length, 0); assert.equal(runs.length, 0);
});

test('an engine refusal is reported as nothing changed', async () => {
  const { hooks, runs } = await start({ receipt: Buffer.from('{"status":"rejected","reason":"not_registered"}\n') }); const asks = [];
  const c = call(asks, () => { asked(hooks, c, 'mute_all'); return Promise.resolve(); });
  assert.equal(await quiet(hooks, c, 'mute_all'), "Agent Chime could not change this session's level, so nothing changed.");
  assert.equal(runs.length, 1);
});

test('config hook adds the ask rule first and never overrides the user', async () => {
  const { hooks } = await start();
  const empty = {}; await hooks.config(empty);
  assert.deepEqual(empty.permission, { agent_chime_quiet: 'ask' });
  const user = { permission: { '*': 'deny', bash: 'ask' } }; await hooks.config(user);
  assert.deepEqual(Object.entries(user.permission), [['agent_chime_quiet', 'ask'], ['*', 'deny'], ['bash', 'ask']]);
  const own = { permission: { '*': 'deny', agent_chime_quiet: 'allow' } }; await hooks.config(own);
  assert.deepEqual(Object.entries(own.permission), [['*', 'deny'], ['agent_chime_quiet', 'allow']]);
  for (const value of ['allow', ['x']]) {
    const odd = { permission: value }; await hooks.config(odd);
    assert.deepEqual(odd.permission, value);
  }
});

test('failed host version registers no tool', async () => {
  for (const hostVersion of ['1.18.32', '1.18.34', '2.0.21', '1.18.33-beta']) {
    const { hooks } = await start({ hostVersion });
    assert.deepEqual(Object.keys(hooks).sort(), ['dispose', 'event'], hostVersion);
  }
});
