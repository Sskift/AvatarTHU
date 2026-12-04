'use strict';
if (window.avatarDesktop) {
  document.documentElement.dataset.desktop = window.avatarDesktop.platform;
  const drag = document.createElement('div'); drag.className = 'desktop-titlebar'; drag.setAttribute('aria-hidden', 'true'); document.body.prepend(drag);
  const paths = {
    overview: '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
    courses: '<path d="M12 5v16M3 4c4-1 7 0 9 2 2-2 5-3 9-2v15c-4-1-7 0-9 2-2-2-5-3-9-2Z"/>',
    files: '<path d="M3 7V5a2 2 0 0 1 2-2h5l3 3h6a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/><path d="M3 9h18"/>',
    artifacts: '<path d="m12 3 9 5-9 5-9-5Zm-9 9 9 5 9-5M3 16l9 5 9-5"/>',
    settings: '<path d="M4 6h16M4 12h16M4 18h16"/><circle cx="9" cy="6" r="2" fill="currentColor"/><circle cx="15" cy="12" r="2" fill="currentColor"/><circle cx="8" cy="18" r="2" fill="currentColor"/>'
  };
  document.querySelectorAll('[data-nav]').forEach(link => {
    const span = link.querySelector('span'); if (span) span.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + paths[link.dataset.nav] + '</svg>';
  });
  const seal = document.querySelector('.seal'); if (seal) seal.innerHTML = '<img src="/desktop/seal.svg" alt="">';
  if (typeof renderSettings === 'function') {
    const ccSwitch = window.avatarDesktop.ccSwitch;
    let syncProviders;
    function mountProviders() {
      const panel = document.createElement('section');
      panel.className = 'panel ccswitch-panel';
      panel.innerHTML = '<div class="ccswitch-heading"><h2>CC Switch 供应商</h2><button type="button" data-open>打开 CC Switch</button></div><p class="hint" data-hint>正在读取本机配置…</p><div data-groups></div><p role="status" class="muted" data-result></p>';
      document.querySelector('#settings-form').after(panel);
      panel.insertAdjacentHTML('beforeend', ccSwitchPanel(true));
      panel.querySelector('.ccswitch-local').addEventListener('toggle', () => syncCCSwitch());
      const groups = panel.querySelector('[data-groups]'), hint = panel.querySelector('[data-hint]'), result = panel.querySelector('[data-result]');
      let snapshot, reading = false, switching = false, version = 0;
      const controls = new Map();
      const message = error => error.message.replace(/^Error invoking remote method '[^']+': Error: /, '');
      panel.querySelector('[data-open]').onclick = () => ccSwitch.open().catch(error => { result.textContent = message(error); });

      function updateButtons() {
        for (const [tool, {select, button}] of controls) {
          const group = snapshot?.apps?.[tool];
          select.disabled = switching || !group?.providers.length;
          button.disabled = switching || !snapshot?.canSwitch || !select.value || select.value === group?.current;
        }
      }
      function show(data) {
        groups.hidden = data.state !== 'ready';
        hint.textContent = groups.hidden ? '未找到本机 CC Switch 配置。添加供应商后会自动显示在这里。'
          : data.desktopOnly ? '已同步自定义数据库。请在 CC Switch 桌面版切换，以使用这台设备的配置。'
          : data.canSwitch ? '切换会更新本机 CLI 的配置。跟随 CC Switch 的新会话会使用它。'
          : '已同步本机配置。切换本机全局供应商需要 CC Switch CLI；只给 AvatarTHU 更换配置可展开下方选项。';
        for (const [tool, {select, active}] of controls) {
          const group = data.apps?.[tool];
          if (!group) continue;
          const previous = snapshot?.apps?.[tool];
          if (JSON.stringify(previous) === JSON.stringify(group)) continue;
          const draft = select.value;
          const name = group.providers.find(p => p.id === group.current)?.name;
          active.textContent = name ? '当前使用 ' + name : '尚未启用供应商';
          select.replaceChildren(...group.providers.map(p => new Option(p.name, p.id)));
          if (!group.current) select.prepend(new Option('请选择供应商', ''));
          select.value = previous?.current === group.current && group.providers.some(p => p.id === draft) ? draft : group.current;
        }
        snapshot = data;
        updateButtons();
      }
      for (const [tool, label] of [['claude', 'Claude Code'], ['codex', 'Codex CLI']]) {
        const row = document.createElement('div');
        row.className = 'ccswitch-provider';
        row.innerHTML = '<label>' + label + '<select aria-label="' + label + ' 供应商" disabled></select></label><button type="button" disabled>切换</button><small class="muted"></small>';
        const select = row.querySelector('select'), button = row.querySelector('button'), active = row.querySelector('small');
        controls.set(tool, {select, button, active});
        select.onchange = () => { result.textContent = ''; updateButtons(); };
        button.onclick = async () => {
          const id = select.value, expected = snapshot.apps[tool].current;
          switching = true; version++; updateButtons(); result.textContent = '正在切换 ' + label + '…';
          try {
            show(await ccSwitch.switchProvider(tool, id, expected));
            result.textContent = label + ' 已切换到 ' + select.selectedOptions[0].textContent;
          } catch (error) { result.textContent = message(error); }
          finally { switching = false; updateButtons(); syncProviders(); }
        };
        groups.append(row);
      }
      groups.hidden = true;
      syncProviders = async () => {
        if (!panel.isConnected || document.hidden || reading || switching) return;
        const request = version;
        reading = true;
        try {
          const data = await ccSwitch.list();
          if (request === version) show(data);
        } catch (error) {
          if (request === version) { show({state: 'error'}); hint.textContent = message(error); }
        } finally { reading = false; }
      };
      syncProviders();
    }
    const refreshProviders = () => syncProviders?.();
    window.addEventListener('focus', refreshProviders);
    document.addEventListener('visibilitychange', refreshProviders);
    setInterval(refreshProviders, 5000);
    const render = renderSettings;
    renderSettings = function (health) {
      render(health);
      if (ccSwitch) mountProviders();
      const panel = document.createElement('section'); panel.className = 'panel desktop-controls';
      panel.innerHTML = '<div><h2>后台与连接</h2><p class="muted">关闭 App 窗口后，课程后台仍会继续工作。</p></div><div class="desktop-control-grid"><button data-desktop-action="start">启动后台</button><button data-desktop-action="stop">停止后台</button><button data-desktop-action="doctor">检查 Claude / Codex</button><button data-desktop-action="keepalive">检查学堂连接</button><button data-desktop-action="retry-codex">恢复 Codex 任务</button><button data-desktop-action="retry-claude">恢复 Claude 任务</button><button data-desktop-action="reconnect-lark">重连飞书</button><button data-desktop-action="login">登录网络学堂</button></div><div class="desktop-folder-actions"><button data-desktop-reveal="courses">在文件管理器中打开课程</button><button data-desktop-reveal="logs">查看日志目录</button></div><p class="desktop-command-result" role="status" hidden></p>';
      document.getElementById('content').append(panel);
    };
  }
  document.addEventListener('click', async event => {
    const button = event.target.closest('[data-desktop-action],[data-desktop-reveal]'); if (!button) return;
    const output = document.querySelector('.desktop-command-result'); button.disabled = true;
    if (output) { output.hidden = false; output.textContent = '正在处理…'; }
    try {
      const result = button.dataset.desktopAction ? await window.avatarDesktop.control(button.dataset.desktopAction) : await window.avatarDesktop.reveal(button.dataset.desktopReveal);
      if (output) output.textContent = result || '已打开';
    } catch (error) { if (output) output.textContent = error.message; }
    finally { button.disabled = false; }
  });
}
