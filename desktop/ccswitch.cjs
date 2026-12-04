'use strict';
const fs = require('node:fs/promises');
const {constants} = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {DatabaseSync} = require('node:sqlite');
const {execFile} = require('node:child_process');
const {promisify} = require('node:util');
const runFile = promisify(execFile);

// Device-local selections stay in ~/.cc-switch even when the shared database moves.
async function optionalJSON(file) {
  try { return JSON.parse(await fs.readFile(file, 'utf8')); }
  catch (error) { if (error.code === 'ENOENT') return {}; throw error; }
}

function deviceStore(home, platform, env) {
  if (platform === 'darwin') return path.join(home, 'Library', 'Application Support');
  if (platform === 'win32') return env.APPDATA || path.join(home, 'AppData', 'Roaming');
  return env.XDG_DATA_HOME || path.join(home, '.local', 'share');
}

async function configLocations(home, platform, env) {
  if (env.CC_SWITCH_CONFIG_DIR && path.isAbsolute(env.CC_SWITCH_CONFIG_DIR)) {
    return {directory: env.CC_SWITCH_CONFIG_DIR, device: env.CC_SWITCH_CONFIG_DIR};
  }
  const device = path.join(home, '.cc-switch');
  const store = await optionalJSON(path.join(deviceStore(home, platform, env), 'com.ccswitch.desktop', 'app_paths.json'));
  let custom = store.app_config_dir_override;
  if (typeof custom === 'string' && custom.trim()) {
    custom = custom.trim();
    if (/^~[\\/]/.test(custom)) custom = path.join(home, custom.slice(2));
    if (path.isAbsolute(custom) && (await fs.stat(custom).catch(() => null))?.isDirectory()) {
      return {directory: custom, device};
    }
  }
  return {directory: device, device};
}

async function installedCLI(home, platform, env) {
  const dirs = [path.join(home, '.local', 'bin'), ...(env.PATH || '').split(path.delimiter)];
  if (platform !== 'win32') dirs.push('/opt/homebrew/bin', '/usr/local/bin');
  const name = platform === 'win32' ? 'cc-switch.exe' : 'cc-switch';
  for (const dir of new Set(dirs.filter(p => path.isAbsolute(p)))) {
    const candidate = path.join(dir, name);
    try {
      const real = await fs.realpath(candidate);
      if (real.includes('.app/Contents/MacOS/') || /[\\/]CC Switch[\\/]cc-switch\.exe$/i.test(real) || !(await fs.stat(real)).isFile()) continue;
      await fs.access(real, constants.X_OK);
      return real;
    } catch { /* Check the next installation directory. */ }
  }
  return '';
}

function readProviders(file) {
  const db = new DatabaseSync(file, {readOnly: true});
  try {
    return db.prepare(`SELECT app_type, id, name, is_current FROM providers
      WHERE app_type IN ('claude', 'codex')
      ORDER BY sort_index IS NULL, sort_index, name, id`).all();
  } finally { db.close(); }
}

function createCCSwitch({home = os.homedir(), platform = process.platform, env = process.env, run = runFile} = {}) {
  async function catalog() {
    const {directory, device} = await configLocations(home, platform, env);
    const file = path.join(directory, 'cc-switch.db');
    try { await fs.access(file); }
    catch (error) {
      if (error.code === 'ENOENT') return {state: 'missing'};
      throw error;
    }
    const [prefs, live, cli] = await Promise.all([
      optionalJSON(path.join(device, 'settings.json')), optionalJSON(path.join(device, 'live-state.json')),
      installedCLI(home, platform, env)
    ]);
    const rows = readProviders(file);
    const apps = {};
    for (const [app, key] of [['claude', 'currentProviderClaude'], ['codex', 'currentProviderCodex']]) {
      const providers = rows.filter(p => p.app_type === app);
      const mode = live.apps?.[app];
      const current = [mode?.mode === 'proxy' && mode.proxy_route, prefs[key]].find(id => providers.some(p => p.id === id))
        || providers.find(p => p.is_current)?.id || '';
      apps[app] = {current, providers: providers.map(({id, name}) => ({id, name}))};
    }
    // The CLI keeps settings.json beside its database. With a relocated desktop
    // database it would apply credentials against a different set of device settings.
    const desktopOnly = path.resolve(directory) !== path.resolve(device);
    return {state: 'ready', directory, cli, desktopOnly, apps};
  }

  async function load() {
    try { return await catalog(); }
    catch { throw new Error('无法读取本机 CC Switch 配置。请打开 CC Switch 检查数据库，设置页会自动重试。'); }
  }

  function view(data) {
    if (data.state === 'missing') return {state: 'missing'};
    return {state: 'ready', canSwitch: Boolean(data.cli) && !data.desktopOnly, desktopOnly: data.desktopOnly, apps: data.apps};
  }

  let switching = false;
  return {
    async list() { return view(await load()); },
    async switchProvider(app, id, expected) {
      if (!['claude', 'codex'].includes(app) || typeof id !== 'string' || !id || typeof expected !== 'string')
        throw new Error('请选择 Claude 或 Codex 列表中的供应商。');
      if (switching) throw new Error('正在切换供应商，请稍候。');
      switching = true;
      try {
        const data = await load(), group = data.apps?.[app];
        if (!group?.providers.some(p => p.id === id)) throw new Error('该供应商已移除，请重新选择。');
        if (group.current === id) return view(data);
        if (group.current !== expected) throw new Error('CC Switch 的当前供应商已改变，请重新选择。');
        if (data.desktopOnly) throw new Error('共享数据库与本机设置分开存放，请在 CC Switch 桌面版中切换。');
        if (!data.cli) throw new Error('在此切换需要安装 CC Switch CLI。');
        // Let CC Switch apply authentication and live files. Its output can contain credentials.
        try {
          await run(data.cli, ['--app', app, 'provider', 'switch', '--', id], {
            env: {...env, CC_SWITCH_CONFIG_DIR: data.directory}, timeout: 15000, windowsHide: true, maxBuffer: 256 * 1024
          });
        } catch {
          throw new Error('CC Switch CLI 未确认切换。请检查 CLI 与桌面版的数据库版本是否兼容，或在 CC Switch 中切换。');
        }
        const after = await load();
        if (after.apps?.[app]?.current !== id) throw new Error('CC Switch 尚未启用该供应商，请在 CC Switch 中核对当前配置。');
        return view(after);
      } finally { switching = false; }
    }
  };
}

module.exports = {createCCSwitch};
