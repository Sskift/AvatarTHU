'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {DatabaseSync} = require('node:sqlite');
const {createCCSwitch} = require('../ccswitch.cjs');

async function fixture(t) {
  const home = await fs.mkdtemp(path.join(os.tmpdir(), 'avatar-ccswitch-'));
  const shared = path.join(home, 'shared');
  await fs.mkdir(shared);
  const env = {PATH: home, CC_SWITCH_CONFIG_DIR: shared};
  const cli = path.join(home, process.platform === 'win32' ? 'cc-switch.exe' : 'cc-switch');
  await fs.writeFile(cli, '', {mode: 0o700});
  const db = new DatabaseSync(path.join(shared, 'cc-switch.db'));
  t.after(async () => { db.close(); await fs.rm(home, {recursive: true, force: true}); });
  db.exec(`PRAGMA journal_mode=WAL;
    CREATE TABLE providers (app_type TEXT, id TEXT, name TEXT, is_current INTEGER, sort_index INTEGER, settings_config TEXT);
    INSERT INTO providers VALUES ('claude','a','Account A',1,2,'credential-must-stay-private'),
      ('claude','b','Account B',0,1,'{}'),('codex','a','Codex A',1,0,'{}'),('gemini','x','Other tool',1,1,'{}');`);
  const prefs = value => fs.writeFile(path.join(shared, 'settings.json'), JSON.stringify(value));
  const live = value => fs.writeFile(path.join(shared, 'live-state.json'), JSON.stringify(value));
  return {home, env, shared, db, prefs, live};
}

test('CC Switch reflects live changes and returns only display fields', async t => {
  const {home, env, db, shared, prefs, live} = await fixture(t);
  const cc = createCCSwitch({home, env});
  await prefs({currentProviderClaude: 'b', currentProviderCodex: 'removed', token: 'credential-must-stay-private'});
  const data = await cc.list();
  assert.deepEqual(data, {state: 'ready', canSwitch: true, desktopOnly: false, apps: {
    claude: {current: 'b', providers: [{id: 'b', name: 'Account B'}, {id: 'a', name: 'Account A'}]},
    codex: {current: 'a', providers: [{id: 'a', name: 'Codex A'}]}
  }});
  await live({apps: {claude: {mode: 'proxy', proxy_route: 'a'}}});
  assert.equal((await cc.list()).apps.claude.current, 'a');
  db.exec("DELETE FROM providers WHERE app_type='claude' AND id='a'");
  assert.deepEqual((await cc.list()).apps.claude, {current: 'b', providers: [{id: 'b', name: 'Account B'}]});
  await fs.writeFile(path.join(shared, 'settings.json'), '{invalid credential-must-stay-private');
  await assert.rejects(cc.list(), error => /无法读取/.test(error.message) && !error.message.includes('credential-must-stay-private'));
});

test('CC Switch validates the local selection and verifies the result of an explicit switch', async t => {
  const {home, env, shared, prefs} = await fixture(t);
  let calls = 0;
  const started = Promise.withResolvers(), resume = Promise.withResolvers();
  const cc = createCCSwitch({home, env, run: async (_exe, args, options) => {
    calls++;
    assert.deepEqual(args, ['--app', 'claude', 'provider', 'switch', '--', 'b']);
    assert.equal(options.env.CC_SWITCH_CONFIG_DIR, shared);
    started.resolve();
    await resume.promise;
    await prefs({currentProviderClaude: 'b'});
  }});
  await assert.rejects(cc.switchProvider('gemini', 'b', ''), /请选择/);
  await assert.rejects(cc.switchProvider('codex', 'b', 'a'), /已移除/);
  await assert.rejects(cc.switchProvider('claude', 'b', 'stale'), /已改变/);
  await cc.switchProvider('claude', 'a', 'a');
  assert.equal(calls, 0);
  const changing = cc.switchProvider('claude', 'b', 'a');
  await assert.rejects(cc.switchProvider('claude', 'b', 'a'), /正在切换/);
  await Promise.race([started.promise, changing]);
  resume.resolve();
  const after = await changing;
  assert.equal(after.apps.claude.current, 'b');
  assert.equal(after.apps.codex.current, 'a');
  assert.equal(calls, 1);
  const noChange = createCCSwitch({home, env, run: async () => {}});
  await assert.rejects(noChange.switchProvider('claude', 'a', 'b'), /尚未启用/);
  const failed = createCCSwitch({home, env, run: async () => { throw new Error('credential-must-stay-private'); }});
  await assert.rejects(failed.switchProvider('claude', 'a', 'b'), error => /未确认/.test(error.message) && !error.message.includes('credential-must-stay-private'));
});

test('an absent CC Switch installation is optional and listing creates no files', async t => {
  const home = await fs.mkdtemp(path.join(os.tmpdir(), 'avatar-no-ccswitch-'));
  t.after(() => fs.rm(home, {recursive: true, force: true}));
  assert.deepEqual(await createCCSwitch({home, env: {}}).list(), {state: 'missing'});
  assert.deepEqual(await fs.readdir(home), []);
});

test('a relocated desktop database uses the device selection and the desktop switcher', async t => {
  const {home, shared, env} = await fixture(t);
  const store = path.join(home, 'Library', 'Application Support', 'com.ccswitch.desktop');
  await fs.mkdir(store, {recursive: true});
  await fs.writeFile(path.join(store, 'app_paths.json'), JSON.stringify({app_config_dir_override: shared}));
  const device = path.join(home, '.cc-switch');
  await fs.mkdir(device);
  await fs.writeFile(path.join(device, 'settings.json'), JSON.stringify({currentProviderClaude: 'b'}));
  const cc = createCCSwitch({home, platform: 'darwin', env: {PATH: env.PATH}, run: () => assert.fail('wrong device settings')});
  const data = await cc.list();
  assert.equal(data.apps.claude.current, 'b');
  assert.equal(data.desktopOnly, true);
  await assert.rejects(cc.switchProvider('claude', 'a', 'b'), /分开存放/);
});
