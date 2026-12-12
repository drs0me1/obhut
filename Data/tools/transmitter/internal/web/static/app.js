(() => {
  const $ = (s, r = document) => r.querySelector(s);
  const el = (tag, attrs = {}, ...kids) => {
    const n = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (k === 'class') n.className = v; else if (k.startsWith('on')) n.addEventListener(k.slice(2), v); else n.setAttribute(k, v);
    }
    for (const k of kids) n.append(k);
    return n;
  };
  const state = { status: null, agents: [], rules: [], migration: null, hubAddrs: null, view: 'machines', timer: null, migCmd: '' };
  // Panel-only interaction state; kept outside the DOM so the 5 s refresh does not lose it.
  const ui = { confirm: null, rename: null };

  async function api(method, path, body) {
    const r = await fetch('/api/v1' + path, {
      method, headers: { 'X-Requested-With': 'transmitter', ...(body ? { 'Content-Type': 'application/json' } : {}) },
      body: body ? JSON.stringify(body) : undefined, credentials: 'same-origin',
    });
    if (r.status === 401 && path !== '/me' && path !== '/login') { showLogin(); throw new Error('giriş gerekli'); }
    if (r.status === 204) return null;
    const data = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(data.error || ('HTTP ' + r.status));
    return data;
  }

  const fmtTime = (s) => s ? new Date(s).toLocaleString('tr-TR') : '—';
  const ago = (s) => {
    if (!s) return '';
    const d = Math.round((Date.now() - new Date(s)) / 1000);
    if (d < 60) return d + ' sn önce'; if (d < 3600) return Math.round(d / 60) + ' dk önce'; return fmtTime(s);
  };
  const port = (addr) => addr.slice(addr.lastIndexOf(':') + 1);

  // ---- feedback: toast and in-page confirm (no browser dialogs) -----------
  function toast(msg, isErr) {
    const t = $('#toast'); t.textContent = msg; t.className = 'show' + (isErr ? ' err' : '');
    clearTimeout(toast.t); toast.t = setTimeout(() => (t.className = ''), isErr ? 6000 : 2600);
  }
  // ask shows a long warning in the confirm dialog; Esc or "Vazgeç" resolves false.
  function ask(text, okLabel = 'Devam') {
    const d = $('#confirmDlg');
    $('#confirmText').textContent = text; $('#confirmOK').textContent = okLabel;
    d.returnValue = ''; d.showModal();
    return new Promise((res) => d.addEventListener('close', () => res(d.returnValue === 'yes'), { once: true }));
  }
  // Delete asks in place: the control turns into "Silinsin mi? Evet, sil / Vazgeç".
  function confirmSpan(note, onYes) {
    return el('span', { class: 'confirm' }, 'Silinsin mi? ' + (note || ''),
      el('button', { class: 'small danger', onclick: async (e) => { e.stopPropagation(); ui.confirm = null; await onYes(); } }, 'Evet, sil'),
      el('button', { class: 'small ghost', onclick: (e) => { e.stopPropagation(); ui.confirm = null; redraw(); } }, 'Vazgeç'));
  }
  function askDelete(key) { ui.confirm = key; redraw(); $('.confirm button.ghost')?.focus(); }
  function redraw() { renderAgents(); renderRules(); }

  // ---- auth ---------------------------------------------------------------
  function showLogin() { clearInterval(state.timer); state.timer = null; $('#app').classList.add('hidden'); $('#login').classList.remove('hidden'); }
  function showApp() { $('#login').classList.add('hidden'); $('#app').classList.remove('hidden'); refresh(); if (!state.timer) state.timer = setInterval(refresh, 5000); }
  $('#loginForm').addEventListener('submit', async (e) => {
    e.preventDefault(); $('#loginError').textContent = '';
    try { await api('POST', '/login', { password: $('#loginPassword').value }); $('#loginPassword').value = ''; showApp(); }
    catch (err) { $('#loginError').textContent = err.message; }
  });
  $('#logout').addEventListener('click', async () => { await api('POST', '/logout').catch(() => {}); showLogin(); });

  // ---- navigation ---------------------------------------------------------
  // Old bookmarks (#overview, #agents, #rules, #settings) land on the new tabs.
  const ALIAS = { overview: 'machines', agents: 'machines', rules: 'tunnels', settings: 'hub' };
  function setView(v) {
    v = ALIAS[v] || v;
    if (!document.getElementById('view-' + v)) v = 'machines';
    state.view = v;
    document.querySelectorAll('.view').forEach((s) => s.classList.toggle('hidden', s.id !== 'view-' + v));
    document.querySelectorAll('nav a').forEach((a) => {
      const on = a.dataset.view === v; a.classList.toggle('active', on);
      if (on) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
    });
  }
  window.addEventListener('hashchange', () => setView(location.hash.slice(1)));
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') document.querySelectorAll('.menu[open]').forEach((m) => { m.open = false; m.querySelector('summary').focus(); }); });
  document.body.addEventListener('click', (e) => {
    // an open "⋯" menu closes on any click but its own toggle, so picking an item closes it too
    document.querySelectorAll('.menu[open]').forEach((m) => { if (!m.querySelector('summary').contains(e.target)) m.open = false; });
    const c = e.target.closest('[data-close]'); if (c) c.closest('dialog').close();
    const b = e.target.closest('[data-copy]'); if (!b) return;
    navigator.clipboard?.writeText($(b.dataset.copy).textContent.trim()).then(() => { const t = b.textContent; b.textContent = 'Kopyalandı'; setTimeout(() => (b.textContent = t), 1200); });
  });

  // ---- data ---------------------------------------------------------------
  async function refresh() {
    try {
      [state.status, state.agents, state.rules, state.migration, state.hubAddrs] = await Promise.all([api('GET', '/status'), api('GET', '/agents'), api('GET', '/rules'), api('GET', '/migrate/status'), api('GET', '/hub-addrs')]);
    } catch { return; }
    // The redraw rebuilds the in-place delete question; keep keyboard focus on it.
    const f = document.activeElement, fi = f && f.closest('.confirm') ? [...document.querySelectorAll('.confirm button')].indexOf(f) : -1;
    renderBanner(); renderStatus(); renderRules(); renderHub(); renderMigration(); renderHubAddrs(); updateDialogStatus();
    // An open menu or a name being edited must survive the periodic refresh.
    if (!ui.rename && !$('#agentList .menu[open]')) renderAgents();
    if (fi >= 0) document.querySelectorAll('.confirm button')[fi]?.focus();
  }

  function renderBanner() {
    const b = $('#banner'); const s = state.status;
    if (s.readonly) {
      b.className = 'banner lock';
      b.replaceChildren('Taşıma sürüyor: hub salt-okunur, makine ve tünel değişiklikleri kapalı. ', el('a', { href: '#hub' }, 'Hub › Hub\'ı başka sunucuya taşı'));
      return;
    }
    if (!s.warning) { b.classList.add('hidden'); return; }
    b.className = 'banner ' + s.warning_level; b.textContent = s.warning;
  }

  const TLS_LABEL = { acme: "Let's Encrypt", proxy: 'Ters vekil', self: 'Kendinden imzalı' };
  function ruleStatus(r) {
    if (!r.enabled) return { text: 'durduruldu', cls: 'muted' };
    if (r.error) return { text: 'dinlenemiyor: ' + r.error, cls: 'rule-err' };
    if (!r.listen_online) return { text: 'dinleyen makine çevrimdışı', cls: 'rule-warn' };
    if (!r.target_online) return { text: 'hedef makine çevrimdışı', cls: 'rule-warn' };
    return { text: 'hazır', cls: 'rule-ok' };
  }

  // The one-line summary above every page: what is up, and what is not by name.
  function renderStatus() {
    const on = state.agents.filter((a) => a.online).length;
    const off = state.agents.filter((a) => !a.online).map((a) => a.label || a.name);
    const ready = state.rules.filter((r) => ruleStatus(r).cls === 'rule-ok').length;
    const bad = state.rules.filter((r) => r.enabled && ruleStatus(r).cls !== 'rule-ok').map((r) => (r.name || r.id) + ': ' + ruleStatus(r).text);
    const line = $('#statusLine');
    line.className = 'statusline' + (bad.length ? ' warn' : '');
    line.replaceChildren(el('strong', {}, on + ' / ' + state.agents.length), ' makine çevrimiçi' + (off.length ? ' (çevrimdışı: ' + off.join(', ') + ')' : '') + ' · ',
      el('strong', {}, ready + ' / ' + state.rules.length), ' tünel hazır' + (bad.length ? ' · ' + bad.join(' · ') : ''));
  }

  // ---- machines page ----------------------------------------------------
  // Display name: the panel label if set, otherwise the internal name (the agent's identity).
  const agentLabel = (name) => { const a = state.agents.find((x) => x.name === name); return (a && a.label) || name; };
  const OPEN_KEY = 'tx.agents.open';
  function openSet() { try { return new Set(JSON.parse(localStorage.getItem(OPEN_KEY) || '[]')); } catch { return new Set(); } }
  function saveOpen(set) { try { localStorage.setItem(OPEN_KEY, JSON.stringify([...set])); } catch {} }
  const td = (label, attrs, ...kids) => el('td', { 'data-label': label, ...attrs }, ...kids);

  function renderAgents() {
    const box = $('#agentList'); box.replaceChildren();
    const open = openSet();
    $('#agentEmpty').classList.toggle('hidden', state.agents.some((a) => !a.local));
    for (const a of state.agents) {
      const isOpen = open.has(a.name);
      const via = a.via ? ' · via ' + a.via.replace(/^wss:\/\//, '').replace(/:443$/, '') : '';
      const meta = a.online ? `${a.os || ''} · ${a.version || ''} · son görülme ${ago(a.last_seen)}${via}` : 'bağlı değil';
      const row = el('div', { class: 'agent-row' });
      const panel = el('div', { class: 'agent-services card' + (isOpen ? '' : ' hidden') });
      const toggleBtn = el('button', { class: 'rowtoggle', 'aria-expanded': String(isOpen) },
        el('span', { class: 'chev', 'aria-hidden': 'true' }, '▸'), el('span', { class: 'name' }, a.label || a.name),
        a.label ? el('span', { class: 'mono small muted', title: 'iç ad (makinenin kimliği; değişmez)' }, a.name) : '');
      const toggle = () => { const now = toggleBtn.getAttribute('aria-expanded') !== 'true'; toggleBtn.setAttribute('aria-expanded', String(now)); panel.classList.toggle('hidden', !now); const o = openSet(); now ? o.add(a.name) : o.delete(a.name); saveOpen(o); };
      // The whole row toggles, except its own controls.
      row.addEventListener('click', (e) => { if (!e.target.closest('.actions, .rename')) toggle(); });
      row.append(ui.rename === a.name ? renameForm(a) : toggleBtn,
        el('span', { class: 'badge ' + (a.online ? 'on' : 'off') }, a.online ? 'çevrimiçi' : 'çevrimdışı'));
      if (a.local) row.append(el('span', { class: 'badge local' }, "hub'ın kendisi"));
      row.append(el('span', { class: 'meta' }, meta + (!a.online ? '' : a.scanned_at ? ` · ${a.services.length} servis · denetim ${ago(a.scanned_at)}` : ' · denetlenmedi')));
      const actions = el('span', { class: 'actions' });
      if (ui.confirm === 'a:' + a.name) actions.append(confirmSpan('Token geçersiz olur. ', () => deleteAgent(a)));
      else {
        if (a.online) actions.append(el('button', { class: 'small', title: 'Dinleyen portları ve konteynerleri şimdi bir kez tara', onclick: (e) => scanAgent(a, e.currentTarget) }, 'Denetle'));
        const items = el('div', { class: 'menu-items' }, el('button', { onclick: () => { ui.rename = a.name; renderAgents(); $('.rename input')?.focus(); } }, 'Adlandır'));
        if (!a.local) items.append(el('button', { onclick: () => reinstallAgent(a) }, a.online ? 'Yeniden kur' : 'Kur'), el('button', { class: 'danger', onclick: () => askDelete('a:' + a.name) }, 'Sil'));
        actions.append(el('details', { class: 'menu' }, el('summary', { 'aria-label': (a.label || a.name) + ': diğer işlemler', title: 'Diğer işlemler' }, '⋯'), items));
      }
      row.append(actions);
      if (!a.online) panel.append(el('p', { class: 'muted small' }, 'Makine bağlı değil.'));
      else if (!a.scanned_at) panel.append(el('p', { class: 'muted small' }, 'Henüz denetlenmedi. Makine kendiliğinden tarama yapmaz; portları ve konteynerleri görmek için "Denetle"ye basın.'));
      else if (!a.services.length) panel.append(el('p', { class: 'muted small' }, 'Dinleyen port bulunamadı.'));
      else {
        const tb = el('tbody');
        // Suggested listening side: the hub itself, else a machine that is online.
        const other = state.agents.find((x) => x.name !== a.name && x.local) || state.agents.find((x) => x.name !== a.name && x.online) || state.agents.find((x) => x.name !== a.name);
        for (const g of groupServices(a.services)) {
          tb.append(el('tr', { class: 'group-row' }, el('td', { colspan: '5' }, g.title + ' · ' + g.items.length)));
          for (const svc of g.items) {
            const unknown = !svc.kind || svc.kind === 'other';
            const kindCell = td('Tür', { class: 'kind' }, el('span', { class: 'badge kind-' + (svc.kind || 'other') + (svc.probed ? ' probed' : '') },
              svc.label || (unknown ? '?' : svc.kind)), svc.probed ? el('span', { class: 'muted small', title: 'etkin tanıma sonucu' }, ' ✓') : '');
            const cell = td('', { class: 'actions' });
            cell.append(el('button', { class: 'small ghost', onclick: (e) => probeService(a, svc, e.currentTarget) }, 'Tanı'), ' ');
            const has = state.rules.some((r) => r.target_agent === a.name && port(r.target) === port(svc.addr));
            cell.append(has ? el('span', { class: 'muted small' }, 'tünel var') : el('button', { class: 'small', onclick: () => prefillRule(a, svc, other) }, 'Tünel aç'));
            tb.append(el('tr', {}, td('Adres', { class: 'mono' }, svc.addr), kindCell, td('Konteyner', {}, svc.container || ''), td('Süreç', {}, svc.process || ''), cell));
          }
        }
        panel.append(el('table', { class: 'table' }, el('thead', {}, el('tr', {}, el('th', {}, 'Dinleyen adres'), el('th', {}, 'Tür'), el('th', {}, 'Konteyner'), el('th', {}, 'Süreç / imaj'), el('th'))), tb));
      }
      box.append(row, panel);
    }
  }

  // The label is panel-only: the internal name (token, tunnels, the machine's env file) stays, so no reinstall.
  function renameForm(a) {
    const input = el('input', { value: a.label || '', maxlength: '40', placeholder: a.name, 'aria-label': `"${a.name}" için görünen ad` });
    const done = () => { ui.rename = null; renderAgents(); };
    return el('form', { class: 'rename', onsubmit: async (e) => {
      e.preventDefault();
      try { await api('PUT', '/agents/' + a.name + '/label', { label: input.value.trim() }); ui.rename = null; refresh(); } catch (err) { toast(err.message, true); }
    } }, input, el('button', { type: 'submit', class: 'small primary' }, 'Kaydet'), el('button', { type: 'button', class: 'small ghost', onclick: done }, 'Vazgeç'));
  }

  // Service grouping for the machine row; order matters.
  const GROUPS = [
    { title: 'Uzak erişim', kinds: ['ssh', 'vnc', 'rdp'] },
    { title: 'Web', kinds: ['http', 'https'] },
    { title: 'Veritabanı', kinds: ['db'] },
    { title: 'Konteyner', kinds: ['container'] },
    { title: 'Diğer', kinds: ['mail', 'printer', 'other'] },
  ];
  function groupServices(services) {
    return GROUPS.map((g) => ({ title: g.title, items: services.filter((s) => g.kinds.includes(s.kind || 'other')) })).filter((g) => g.items.length);
  }
  // The machine scans its ports and containers only when asked here.
  async function scanAgent(a, btn) {
    btn.disabled = true; btn.textContent = 'denetleniyor…';
    try { await api('POST', '/agents/' + a.name + '/scan'); const o = openSet(); o.add(a.name); saveOpen(o); }
    catch (e) { toast('Denetleme başarısız: ' + e.message, true); }
    await refresh();
  }
  // One row, one port: the machine probes only this address, on request.
  async function probeService(a, svc, btn) {
    btn.disabled = true; const label = btn.textContent; btn.textContent = 'tanınıyor…';
    try { await api('POST', '/agents/' + a.name + '/probe', { addr: svc.addr }); await refresh(); }
    catch (e) { btn.textContent = label; btn.disabled = false; toast('Tanıma başarısız: ' + e.message, true); }
  }

  async function deleteAgent(a) { try { await api('DELETE', '/agents/' + a.name); } catch (e) { toast(e.message, true); } refresh(); }
  async function reinstallAgent(a) {
    // Always confirm: an offline machine may be a sleeping one whose install this would break.
    if (!await ask(`"${a.label || a.name}" için yeni token üretilir. Mevcut kurulum en fazla 15 dakika (yeni komut çalışana kadar) bağlı kalır. Komut makinede temiz kurulum yapar: eski kurulumu (servis, binary, ayar, durum) siler, yenisini kurar. Komutu bu makinenin taşıdığı SSH oturumundan çalıştırırsanız oturum kopar; kurulum yine tamamlanır, makinenin geri geldiğini buradan izleyin.`, 'Yeni komut üret')) return;
    try { showInstall(await api('POST', '/agents/' + a.name + '/install')); } catch (e) { toast(e.message, true); }
  }

  // ---- install dialog ---------------------------------------------------
  const dlg = $('#installDlg');
  const inst = { name: '', cmds: null, tab: 'linux' };
  $('#newAgent').addEventListener('click', () => { inst.name = ''; inst.cmds = null; $('#dlgTitle').textContent = 'Yeni makine'; $('#dlgStep1').classList.remove('hidden'); $('#dlgStep2').classList.add('hidden'); $('#dlgError').textContent = ''; $('#dlgName').value = ''; dlg.showModal(); $('#dlgName').focus(); });
  $('#dlgCreate').addEventListener('click', async () => {
    $('#dlgError').textContent = '';
    try { showInstall(await api('POST', '/agents', { name: $('#dlgName').value.trim() })); refresh(); }
    catch (e) { $('#dlgError').textContent = e.message; }
  });
  $('#dlgName').addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); $('#dlgCreate').click(); } });
  $('#dlgTabs').addEventListener('click', (e) => { const b = e.target.closest('[data-tab]'); if (!b) return; inst.tab = b.dataset.tab; renderInstall(); });

  function showInstall(r) {
    inst.name = r.name; inst.cmds = r.install; inst.tab = 'linux';
    $('#dlgTitle').textContent = 'Kurulum: ' + agentLabel(r.name) + (agentLabel(r.name) !== r.name ? ' (' + r.name + ')' : '');
    $('#dlgStep1').classList.add('hidden'); $('#dlgStep2').classList.remove('hidden');
    renderInstall();
    if (!dlg.open) dlg.showModal();
  }
  function renderInstall() {
    const c = inst.cmds; if (!c) return;
    $('#dlgTabs [data-tab=windows]').classList.toggle('hidden', !c.windows);
    document.querySelectorAll('#dlgTabs [data-tab]').forEach((b) => b.classList.toggle('active', b.dataset.tab === inst.tab));
    $('#dlgCmd').textContent = c[inst.tab] || '';
    $('#dlgHint').textContent = (inst.tab === 'windows' ? 'Hedef makinede yönetici olarak açılmış PowerShell\'e yapıştırın (Başlat › PowerShell › Yönetici olarak çalıştır).' : 'Hedef makinede konsola yapıştırın.') + ' Komut token içerir; yalnızca bu makine için kullanın.';
    $('#dlgDistWarn').classList.toggle('hidden', !!state.status?.dist_available);
    const mins = Math.max(0, Math.round((new Date(c.expires_at) - Date.now()) / 60000));
    $('#dlgExpires').textContent = `kod ${c.code} · ${mins} dk geçerli`;
    updateDialogStatus();
  }
  function updateDialogStatus() {
    if (!inst.name) return;
    const a = state.agents.find((x) => x.name === inst.name);
    const on = !!(a && a.online);
    const b = $('#dlgStatus'); b.textContent = on ? 'çevrimiçi' : 'bağlantı bekleniyor'; b.className = 'badge ' + (on ? 'on' : 'off');
  }

  // ---- tunnels page -----------------------------------------------------
  const ruleDlg = $('#ruleDlg');
  function openRuleDlg(focus) { $('#ruleError').textContent = ''; showListenHint(); ruleDlg.showModal(); $(focus).focus(); }
  $('#newRule').addEventListener('click', () => { $('#rfName').value = $('#rfListen').value = $('#rfTarget').value = ''; openRuleDlg('#rfName'); });

  // "Tünel aç" on a service opens the same dialog, filled in.
  function prefillRule(agent, svc, listenAgent) {
    const i = svc.addr.lastIndexOf(':'); let host = svc.addr.slice(0, i); const p = svc.addr.slice(i + 1);
    if (host === '0.0.0.0' || host === '[::]' || host === '*') host = '127.0.0.1';
    if (host === '[::1]') host = '127.0.0.1';
    $('#rfName').value = (svc.container || svc.process ? (svc.container || svc.process) + ' ' : '') + (agent.label || agent.name) + ':' + p;
    $('#rfTargetAgent').value = agent.name; $('#rfTarget').value = host + ':' + p;
    if (listenAgent) $('#rfListenAgent').value = listenAgent.name;
    // Ports below 1024 need root on the listening side; machines run unprivileged, so suggest 10000+port.
    $('#rfListen').value = '127.0.0.1:' + (Number(p) < 1024 ? 10000 + Number(p) : p);
    openRuleDlg('#rfListen');
  }

  // Warns (without blocking) when the listen port is privileged.
  function showListenHint() {
    const p = Number(port($('#rfListen').value.trim()));
    const hint = $('#rfListenHint');
    if (p > 0 && p < 1024) {
      hint.textContent = `${p} portu 1024 altı: makine kök olmadan dinleyemez. Öneri: ${10000 + p} (ör. ssh -p ${10000 + p}).`;
      hint.className = 'small rule-warn';
    } else { hint.textContent = ''; hint.className = 'small muted'; }
  }
  $('#rfListen').addEventListener('input', showListenHint);

  function fillAgentSelects() {
    for (const id of ['rfListenAgent', 'rfTargetAgent']) {
      const sel = $('#' + id); const cur = sel.value;
      sel.replaceChildren(...state.agents.map((a) => el('option', { value: a.name }, a.label ? a.label + ' (' + a.name + ')' : a.name + (a.local ? " (hub'ın kendisi)" : ''))));
      if (cur) sel.value = cur;
    }
  }

  function renderRules() {
    fillAgentSelects();
    const tb = $('#ruleTable tbody'); tb.replaceChildren();
    $('#ruleEmpty').classList.toggle('hidden', state.rules.length > 0);
    $('#ruleTable').classList.toggle('hidden', state.rules.length === 0);
    for (const r of state.rules) {
      const { text: st, cls } = ruleStatus(r);
      const actions = ui.confirm === 'r:' + r.id ? confirmSpan('', () => deleteRule(r)) : el('span', {},
        el('button', { class: 'small', onclick: () => toggleRule(r) }, r.enabled ? 'Durdur' : 'Etkinleştir'), ' ',
        el('button', { class: 'small danger', onclick: () => askDelete('r:' + r.id) }, 'Sil'));
      tb.append(el('tr', {},
        td('Ad', {}, r.name || el('span', { class: 'muted' }, r.id)),
        td('Dinleyen', { class: 'mono small', title: r.listen_agent }, agentLabel(r.listen_agent) + ' ' + r.listen), td('', { class: 'arrow', 'aria-hidden': 'true' }, '→'),
        td('Hedef', { class: 'mono small', title: r.target_agent }, agentLabel(r.target_agent) + ' ' + r.target),
        td('Durum', { class: cls + ' small' }, st),
        td('', { class: 'actions' }, actions)));
    }
  }
  async function toggleRule(r) { try { await api('PUT', '/rules/' + r.id, { ...r, enabled: !r.enabled, listen_online: undefined, target_online: undefined, error: undefined }); } catch (e) { toast(e.message, true); } refresh(); }
  async function deleteRule(r) { try { await api('DELETE', '/rules/' + r.id); } catch (e) { toast(e.message, true); } refresh(); }
  $('#ruleForm').addEventListener('submit', async (e) => {
    e.preventDefault(); $('#ruleError').textContent = '';
    try {
      await api('POST', '/rules', { name: $('#rfName').value.trim(), listen_agent: $('#rfListenAgent').value, listen: $('#rfListen').value.trim(), target_agent: $('#rfTargetAgent').value, target: $('#rfTarget').value.trim(), enabled: true });
      ruleDlg.close(); location.hash = 'tunnels'; refresh();
    } catch (err) { $('#ruleError').textContent = err.message; }
  });

  // ---- hub page ---------------------------------------------------------
  function renderHub() {
    const s = state.status;
    $('#hubURL').textContent = s.hub_url;
    const panelNote = s.panel_listen ? ' · Panel yalnızca ' + s.panel_listen + ' (SSH/tünel); bu port sadece makinelere' : '';
    $('#hubURLNote').textContent = (s.hub_url_source === 'config'
      ? 'TRANSMITTER_PUBLIC_URL ile ayarlandı'
      : 'Yönlendirici: WAN TCP ' + s.public_port + ' → ' + (s.lan_ip || '<LAN-ip>') + ':' + s.listen_port) + panelNote;
    $('#hubTLS').textContent = TLS_LABEL[s.tls_mode] || s.tls_mode;
    $('#hubTLSNote').textContent = s.tls_error ? 'Sertifika alınamadı: ' + s.tls_error : (s.tls_mode === 'self' ? 'Makineler parmak izini sabitler' : 'Makineler normal CA doğrulaması kullanır');
    $('#hubTLSNote').className = 'small ' + (s.tls_error ? 'rule-err' : 'muted');
    $('#hubFPBox').classList.toggle('hidden', s.tls_mode !== 'self');
    $('#hubFP').textContent = s.fingerprint;
    $('#hubVersion').textContent = s.version + ' · ' + fmtTime(s.started_at) + ' tarihinden beri çalışıyor' + (s.local_agent ? " · hub'ın kendi makinesi: " + s.local_agent : '');
    $('#hubDist').textContent = s.dist_available ? 'sunuluyor (/dl)' : "Sunulmuyor: hub'da TRANSMITTER_DIST_DIR ayarlayın";
  }
  $('#pwForm').addEventListener('submit', async (e) => {
    e.preventDefault(); $('#pwMsg').textContent = '';
    try { await api('POST', '/settings/password', { current: $('#pwCurrent').value, new: $('#pwNew').value }); $('#pwCurrent').value = $('#pwNew').value = ''; $('#pwMsg').textContent = 'Şifre değiştirildi.'; }
    catch (err) { $('#pwMsg').textContent = err.message; }
  });

  // ---- hub addresses (fallback list pushed to machines) -------------------
  let addrDraft = null; // null = mirror server list
  function renderHubAddrs() {
    if (!state.hubAddrs) return;
    if (addrDraft === null) addrDraft = (state.hubAddrs.addrs || []).map((a) => ({ ...a }));
    const tb = $('#hubAddrsTable tbody'); tb.replaceChildren();
    addrDraft.forEach((a, i) => {
      tb.append(el('tr', {}, td('#', {}, String(i + 1)), td('Adres', { class: 'mono small' }, a.url),
        td('Parmak izi', { class: 'mono small muted' }, a.fingerprint ? a.fingerprint.slice(0, 23) + '…' : (/^wss:\/\/(\d+\.){3}\d+|^wss:\/\/\[/.test(a.url) ? "hub'ınki" : 'CA')),
        td('', {}, el('button', { type: 'button', class: 'small danger', onclick: () => { addrDraft.splice(i, 1); renderHubAddrs(); } }, 'Sil'))));
    });
    $('#hubAddrsTable').classList.toggle('hidden', addrDraft.length === 0);
  }
  // Moves whatever is typed in the add row into the draft (so "Kaydet" never silently drops it).
  function takePendingAddr() {
    const url = $('#hubAddrURL').value.trim(), fp = $('#hubAddrFP').value.trim();
    if (!url) return false;
    addrDraft = addrDraft || [];
    addrDraft.push({ url, fingerprint: fp || undefined });
    $('#hubAddrURL').value = $('#hubAddrFP').value = '';
    return true;
  }
  $('#hubAddrAdd').addEventListener('submit', (e) => { e.preventDefault(); if (takePendingAddr()) renderHubAddrs(); });
  $('#hubAddrsSave').addEventListener('click', async () => {
    $('#hubAddrsError').textContent = '';
    takePendingAddr();
    const addrs = addrDraft || [];
    if (addrs.length === 0 && !await ask('Liste boş: makinelerdeki yedek adresler silinecek.', 'Boş listeyi gönder')) return;
    $('#hubAddrsMsg').textContent = 'gönderiliyor…';
    try {
      const r = await api('PUT', '/hub-addrs', { addrs });
      addrDraft = null;
      $('#hubAddrsMsg').textContent = addrs.length
        ? `kaydedildi · ${addrs.length} adres · ${r.sent}/${r.online} çevrimiçi makineye gönderildi`
        : `boş liste gönderildi · ${r.sent}/${r.online} makinenin yedek adresleri silindi`;
      refresh();
    } catch (err) { $('#hubAddrsMsg').textContent = ''; $('#hubAddrsError').textContent = err.message; }
  });

  // ---- migration ----------------------------------------------------------
  function migTarget() { return { host: $('#migHost').value.trim(), port: Number($('#migPort').value) || 443, mode: $('#migMode').value }; }
  $('#migCheckForm').addEventListener('submit', async (e) => {
    e.preventDefault(); $('#migError').textContent = ''; $('#migStart').disabled = true;
    const tb = $('#migChecks tbody'); tb.replaceChildren(el('tr', {}, el('td', { class: 'muted' }, 'kontrol ediliyor…')));
    $('#migChecks').classList.remove('hidden');
    try {
      const r = await api('POST', '/migrate/check', migTarget());
      tb.replaceChildren(...r.checks.map((c) => el('tr', {},
        td('Kontrol', { class: c.ok ? 'check-ok' : 'check-bad' }, (c.ok ? '✓ ' : '✗ ') + c.name),
        td('Sonuç', { class: 'small' }, c.detail),
        td('Öneri', { class: 'small muted' }, c.hint || ''))));
      $('#migStart').disabled = !r.ok;
      if (!r.ok) $('#migError').textContent = 'Kırmızı satırları düzeltin; taşıma başlatılamaz.';
    } catch (err) { $('#migError').textContent = err.message; }
  });
  $('#migStart').addEventListener('click', async () => {
    const t = migTarget();
    if (!await ask(`Hub ${t.host}:${t.port} adresine taşınacak (${t.mode === 'proxy' ? 'vekil arkasında' : 'doğrudan 443'}). Bu hub taşıma boyunca salt-okunur olur.`, 'Taşımaya başla')) return;
    $('#migError').textContent = '';
    try { const r = await api('POST', '/migrate/start', t); state.migCmd = r.command; refresh(); }
    catch (err) { $('#migError').textContent = err.message; }
  });
  $('#migCancel').addEventListener('click', async () => {
    const m = state.migration; const moved = m && m.phase === 'moved';
    const msg = moved ? 'Taşıma kapatılsın mı? Bu hub yeniden yazılabilir olur; artık yeni hub kullanılıyorsa bu hub\'ı durdurabilirsiniz.' : 'Taşıma iptal edilsin mi? Komut geçersiz olur, bu hub yeniden yazılabilir olur.';
    if (!await ask(msg, moved ? 'Taşımayı kapat' : 'İptal et')) return;
    try { await api('POST', '/migrate/cancel'); state.migCmd = ''; refresh(); } catch (err) { $('#migError').textContent = err.message; }
  });
  function renderMigration() {
    const m = state.migration;
    if (!m) return;
    $('#migForm').classList.toggle('hidden', m.active);
    $('#migProgress').classList.toggle('hidden', !m.active);
    if (!m.active) return;
    $('#migFold').open = true; // a running migration is never hidden behind the fold
    const order = ['issued', 'bundle_sent', 'ready', 'moved'];
    const labels = {
      issued: 'Komut üretildi, yeni sunucuda çalıştırılması bekleniyor',
      bundle_sent: 'Kimlik paketi indirildi (' + m.agents + ' makine, ' + m.rules + ' tünel)',
      ready: 'Yeni hub hazır' + (m.report ? ` — sürüm ${m.report.version || '?'}, ${m.report.agents_registered} makine, ${m.report.rules} tünel` + (m.counts_match === false ? ' (SAYILAR EŞLEŞMİYOR)' : m.counts_match ? ' (eşleşiyor)' : '') : ''),
      moved: m.dns.domain ? `Taşındı: ${m.dns.domain} → ${m.target}` : 'Taşındı',
    };
    const idx = order.indexOf(m.phase);
    $('#migSteps').replaceChildren(...order.map((k, i) => el('li', { class: i < idx ? 'done' : i === idx ? 'now' : '' }, labels[k])));
    $('#migCmdBox').classList.toggle('hidden', m.phase !== 'issued');
    $('#migCmd').textContent = state.migCmd || 'Komut yalnızca taşımayı başlatan sayfada gösterilir. Yeni komut için iptal edip yeniden başlatın.';
    $('#migNext').textContent = (m.next_step || '') + (m.mode === 'proxy' && m.phase !== 'issued' ? ' Vekil modunda Caddy/nginx yapılandırmasını yeni sunucuda siz yaparsınız; betik örnek parçayı yazdı.' : '');
    let dns = '';
    if (m.dns.domain) dns = m.dns.error ? `DNS: ${m.dns.domain} çözülemedi (${m.dns.error})` : m.dns.ips && m.dns.ips.length ? `DNS: ${m.dns.domain} → ${m.dns.ips.join(', ')}${m.dns.on_target ? ' (hedef)' : ''} · ${ago(m.dns.checked_at)}` : 'DNS izleniyor…';
    const rep = m.report && m.report.phase === 'error' ? `Yeni hub hata bildirdi: ${m.report.error}` : '';
    $('#migReport').textContent = [dns, rep].filter(Boolean).join(' · ');
    $('#migCancel').textContent = m.phase === 'moved' ? 'Taşımayı kapat' : 'İptal et';
    const offline = Math.max(0, (state.status?.agents_registered || 0) - (m.agents_online || 0));
    $('#migAddrs').textContent = (m.phase === 'ready' || m.phase === 'moved')
      ? `Yeni adres makinelere gönderildi: ${m.addrs_acked || 0}/${m.agents_online || 0} aldı.` + (offline ? ` ${offline} makine çevrimdışı: eski hub açıkken bağlanırlarsa alır, yoksa elle güncelleyin.` : '')
      : '';
  }

  // ---- boot ---------------------------------------------------------------
  setView(location.hash.slice(1));
  api('GET', '/me').then((m) => (m.authenticated ? showApp() : showLogin())).catch(showLogin);
})();
