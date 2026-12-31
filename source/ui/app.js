(() => {
  const hashToken = location.hash.slice(1);
  // Opened in the launcher's own window rather than a browser
  if (new URLSearchParams(location.search).get('w') === 'app') sessionStorage.setItem('w', 'app');
  const IN_APP_WINDOW = sessionStorage.getItem('w') === 'app';
  if (hashToken) {
    sessionStorage.setItem('t', hashToken);
    history.replaceState(null, '', location.pathname);
  }
  const TOKEN = hashToken || sessionStorage.getItem('t') || '';

  const $ = (s, el = document) => el.querySelector(s);
  const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const store = {
    get: (k, d) => { try { return localStorage.getItem(k) ?? d; } catch { return d; } },
    set: (k, v) => { try { localStorage.setItem(k, v); } catch {} },
  };

  let state = null;
  let shelf = store.get('shelf', 'games') === 'programs' ? 'programs' : 'games';
  let selected = store.get('selected-' + shelf, store.get('selected', ''));
  const noun = () => shelf === 'programs' ? 'program' : 'game';
  let tab = 'overview';
  let filter = store.get('filter', 'all');
  let sort = store.get('sort', 'recent');
  let query = '';
  let eventSeq = -1;
  let artFor = '';
  let lastInfo = '';
  let lastShelf = '';
  let lastBanners = '';
  let lost = '';
  function setLost(kind) {
    if (lost === kind) return;
    lost = kind;
    lastBanners = '';
    if (state) renderBanners();
    else $('#banners').innerHTML = lostBanner();
  }
  const lostBanner = () => lost === 'stale'
    ? `<div class="notice off"><span>This window is from an older launcher session, so it can't install or play games. Close it and open Cadieux Creations from your app menu.</span></div>`
    : lost ? `<div class="notice off"><span>Lost connection to the launcher. Reconnecting… If this doesn't clear, open Cadieux Creations from your app menu.</span></div>` : '';

  // ---------- helpers ----------

  async function api(action, id, body) {
    const opts = { method: action === 'state' ? 'GET' : 'POST', headers: { 'X-Launcher-Token': TOKEN } };
    if (body instanceof FormData) opts.body = body;
    else if (body) { opts.body = JSON.stringify(body); opts.headers['Content-Type'] = 'application/json'; }
    const qs = action === 'state' ? '?since=' + Math.max(eventSeq, 0) : '';
    let r;
    try {
      r = await fetch('/api/' + action + (id ? '/' + id : '') + qs, opts);
    } catch {
      setLost('gone');
      throw new Error("Can't reach the launcher right now. Open Cadieux Creations from your app menu, then try again.");
    }
    if (r.status === 403) {
      setLost('stale');
      throw new Error('This window is from an older launcher session. Open Cadieux Creations from your app menu.');
    }
    const data = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(data.error || 'Something went wrong');
    if (lost) { lost = ''; location.reload(); }
    return data;
  }

  function toast(msg) {
    const t = $('#toast');
    t.textContent = msg;
    t.hidden = false;
    clearTimeout(toast.h);
    toast.h = setTimeout(() => (t.hidden = true), 4200);
  }

  function fmtBytes(n) {
    if (!n || n < 0) return '0 MB';
    if (n >= 1 << 30) return (n / (1 << 30)).toFixed(2) + ' GB';
    if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + ' MB';
    return Math.max(1, Math.round(n / 1024)) + ' KB';
  }
  function fmtDur(sec) {
    sec = Math.max(0, Math.round(sec));
    if (sec < 60) return sec + ' s';
    if (sec < 3600) return Math.round(sec / 60) + ' min';
    return Math.floor(sec / 3600) + ' hr ' + Math.round((sec % 3600) / 60) + ' min';
  }
  function fmtPlay(sec) {
    if (!sec) return 'Not played yet';
    const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60);
    if (h) return `${h} hr ${m} min`;
    return m ? `${m} min` : 'Under a minute';
  }
  function fmtAgo(ts) {
    if (!ts) return 'Never';
    const d = Date.now() / 1000 - ts;
    if (d < 120) return 'Just now';
    if (d < 3600) return Math.round(d / 60) + ' minutes ago';
    if (d < 86400) return Math.round(d / 3600) + ' hours ago';
    if (d < 86400 * 2) return 'Yesterday';
    return fmtDate(ts);
  }
  const fmtDate = (ts) => new Date(ts * 1000).toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' });
  const ordinal = (n) => n + (['th', 'st', 'nd', 'rd'][(n % 100 > 10 && n % 100 < 14) ? 0 : (n % 10 < 4 ? n % 10 : 0)] || 'th');
  // drawn cover, with the game's own cover picture on top when it has one
  const coverHTML = (g) => window.gameArt(g) + (g.cover ? `<img class="cover-img" src="/cover/${encodeURIComponent(g.id)}" alt="" onerror="this.remove()">` : '');
  const kindName = (g) => (g.installedKind || g.kind) === 'web' ? 'Browser game' : state.platform + ' app';
  const current = () => {
    if (!state) return null;
    const vis = visibleGames();
    return vis.find((x) => x.id === selected) || vis[0] || null;
  };

  // ---------- what to show ----------

  function visibleGames() {
    if (!state) return [];
    const q = query.trim().toLowerCase();
    let list = state.games.filter((g) => {
      if ((g.shelf || 'games') !== shelf) return false;
      if (filter === 'installed' && !g.installed) return false;
      if (filter === 'updates' && !g.updateAvailable && !(g.job && g.job.phase !== 'Failed')) return false;
      if (q && !(g.title + ' ' + (g.genre || '') + ' ' + (g.tagline || '')).toLowerCase().includes(q)) return false;
      return true;
    });
    const by = {
      name: (a, b) => a.title.localeCompare(b.title),
      recent: (a, b) => (b.lastPlayed - a.lastPlayed) || (b.installed - a.installed) || a.title.localeCompare(b.title),
      played: (a, b) => (b.playtimeSec - a.playtimeSec) || a.title.localeCompare(b.title),
    }[sort] || ((a, b) => 0);
    list.sort((a, b) => (b.favorite - a.favorite) || by(a, b));
    return list;
  }

  function jobLine(j, g) {
    if (!j) return '';
    if (j.phase === 'Queued') return g.queuePos > 1 ? `Waiting, ${ordinal(g.queuePos)} in line` : 'Waiting to start';
    if (j.phase === 'Paused') return j.total > 0 ? `Paused at ${fmtBytes(j.done)} of ${fmtBytes(j.total)}` : 'Paused';
    if (j.phase === 'Installing') return 'Unpacking and installing';
    if (j.phase === 'Downloading') {
      if (!j.done && !(j.total > 0)) return 'Connecting…';
      let s = j.total > 0 ? `${fmtBytes(j.done)} of ${fmtBytes(j.total)}` : fmtBytes(j.done);
      if (j.speed > 1024) {
        s += `, ${fmtBytes(j.speed)}/s`;
        if (j.total > 0) s += `, about ${fmtDur((j.total - j.done) / j.speed)} left`;
      }
      return s;
    }
    return '';
  }

  function actions(g) {
    const j = g.job;
    if (j && j.phase !== 'Failed' && g.kind !== 'app') {
      const pct = j.phase === 'Installing' ? 100 : j.total > 0 ? Math.floor((j.done / j.total) * 100) : 0;
      const label = { Queued: 'Waiting…', Downloading: `Downloading ${pct}%`, Installing: 'Installing…', Paused: `Paused at ${pct}%` }[j.phase];
      const side = [];
      if (j.phase === 'Downloading' || j.phase === 'Queued') side.push(['Pause', 'pause']);
      if (j.phase === 'Paused') side.push(['Resume', 'resume']);
      if (j.phase !== 'Installing') side.push(['Cancel', 'cancel']);
      return { main: { label, act: null, cls: 'primary busy', pct }, side, line: jobLine(j, g) };
    }
    if (g.kind === 'app') {
      if (j && j.phase === 'Installing') return { main: { label: 'Installing…', act: null, cls: 'primary busy', pct: 100 }, side: [], line: 'Installing the Ubuntu version in WSL. This can take a few minutes the first time.' };
      const err = j && j.phase === 'Failed' ? j.error : '';
      if (g.installed && g.viaWSL && !g.running) return { main: { label: 'Open', act: 'play', cls: 'primary play' }, side: [], line: 'Opens the Ubuntu version through WSL.', err };
      if (!g.installed && g.canWSL && !g.url) {
        return { main: { label: 'Not installed', act: null, cls: 'primary off' }, side: [['Use the Ubuntu version', 'wslPanel']],
          line: "The Windows version isn't installed. You can install it, or run the Ubuntu version through WSL instead.", err };
      }
      if (g.running) return { main: { label: 'Stop', act: 'stop', cls: 'stop' }, side: [], line: 'Open now' };
      if (g.installed) return { main: { label: 'Open', act: 'play', cls: 'primary play' }, side: g.url ? [['Open online', 'openweb']] : [], line: 'Installed on this computer. It updates itself.' };
      if (g.url) return { main: { label: 'Open online', act: 'play', cls: 'primary play' }, side: [], line: "Not installed on this computer, so this opens the online version." };
      const here = state.platform.toLowerCase();
      const names = { linux: 'Ubuntu', windows: 'Windows', mac: 'Mac' };
      const made = (g.appPlatforms || []).map((p) => esc(names[p] || p));
      const line = made.length && !(g.appPlatforms || []).includes(here)
        ? `Made for ${made.join(' and ')}, so it isn't available on ${state.platform} yet.`
        : `Not installed on this computer. Once it's installed, it shows up here to open.`;
      return { main: { label: 'Not installed', act: null, cls: 'primary off' }, side: [], line };
    }
    if (j && j.phase === 'Failed') return { main: { label: 'Try again', act: 'install', cls: 'primary' }, side: [], err: j.error };
    if (g.running && (g.installedKind || g.kind) === 'web') {
      return { main: { label: 'Play', act: 'play', cls: 'primary play' }, side: [], line: g.updateAvailable ? `Playing now. Version ${g.latestVersion} installs when you close the game.` : 'Playing now' };
    }
    if (g.running) return { main: { label: 'Stop game', act: 'stop', cls: 'stop' }, side: [], line: g.updateAvailable ? `Playing now. Version ${g.latestVersion} installs when you close the game.` : 'Playing now' };
    if (g.installed && g.updateAvailable) return { main: { label: `Update to ${g.latestVersion}`, act: 'install', cls: 'primary' }, side: [['Play this version', 'play']] };
    if (g.installed) return { main: { label: 'Play', act: 'play', cls: 'primary play' }, side: [] };
    if (g.available) return { main: { label: 'Install', act: 'install', cls: 'primary' }, side: [] };
    return { main: { label: 'Not available yet', act: null, cls: 'primary off' }, side: [] };
  }

  // ---------- feature panel ----------

  function overviewHTML(g) {
    const a = actions(g);
    const facts = [];
    if (g.installed && g.version) facts.push(['Installed', 'Version ' + g.version]);
    if (g.latestVersion && (!g.installed || g.updateAvailable)) facts.push(['Latest', 'Version ' + g.latestVersion]);
    if (g.kind === 'app') facts.push(['Runs as', g.viaWSL ? 'Ubuntu app, through WSL' : g.installed ? state.platform + ' app' : 'Online']);
    else if (g.available || g.installed) facts.push(['Runs as', kindName(g)]);
    if (g.sizeBytes) facts.push(['Size on disk', fmtBytes(g.sizeBytes)]);
    facts.push(g.shelf === 'programs' ? ['Time used', g.playtimeSec ? fmtPlay(g.playtimeSec) : 'Not used yet'] : ['Played', fmtPlay(g.playtimeSec)]);
    facts.push([g.shelf === 'programs' ? 'Last opened' : 'Last played', fmtAgo(g.lastPlayed)]);

    let unavailable = '';
    if (!g.available && !g.installed) {
      unavailable = g.feedError && g.feedError !== 'not published yet'
        ? `<p class="warn">Couldn't reach the download server. Check your connection, then choose Check for updates.</p>`
        : `<p class="muted">This game hasn't been published for ${esc(state.platform)} yet. It shows up here as soon as it is.</p>`;
    }
    const crash = g.lastCrash && !g.running ? `
      <div class="crash">
        <p><strong>${esc(g.title)} closed unexpectedly</strong> ${esc(fmtAgo(g.lastCrash.at).toLowerCase())}${g.lastCrash.code >= 0 ? ` (exit code ${g.lastCrash.code})` : ''}.</p>
        ${g.lastCrash.tail ? `<pre>${esc(g.lastCrash.tail)}</pre>` : ''}
        <div class="crash-actions"><button class="link" data-act="log">Open full log</button>${g.local ? '' : '<button class="link" data-act="repair">Repair game files</button>'}</div>
      </div>` : '';

    return `
      <p class="tagline">${esc(g.tagline || '')}</p>
      ${g.description ? `<p class="desc ${g.local ? 'path' : ''}">${esc(g.description)}</p>` : ''}
      <div class="actions">
        <button class="${a.main.cls}" data-act="${a.main.act || ''}" ${a.main.act ? '' : 'disabled'} id="mainBtn">
          ${a.main.pct != null ? `<span class="fill" style="width:${a.main.pct}%"></span>` : ''}<span class="lbl">${esc(a.main.label)}</span>
        </button>
        ${a.side.map(([l, act]) => `<button class="ghost" data-act="${act}">${esc(l)}</button>`).join('')}
      </div>
      ${a.line ? `<p class="jobline">${esc(a.line)}</p>` : ''}
      ${a.err ? `<p class="warn">${esc(a.err)}</p>` : ''}
      ${unavailable}${crash}
      <dl class="facts">${facts.map(([k, v]) => `<div><dt>${k}</dt><dd>${esc(v)}</dd></div>`).join('')}</dl>
      ${g.notes ? `<div class="notes"><h3>${g.updateAvailable ? "What's new in " + esc(g.latestVersion) : 'Latest changes'}</h3><p>${esc(g.notes)}</p></div>` : ''}
      ${g.installed && g.kind !== 'app' ? `<div class="links">
        ${!(g.local && (g.installedKind || g.kind) === 'native') ? '<button class="link" data-act="folder">Open game folder</button>' : ''}
        <button class="link danger" data-act="uninstall" ${g.running || (g.job && g.job.phase !== 'Failed' && g.job.phase !== 'Paused') ? 'disabled' : ''}>${g.local ? 'Remove from launcher' : 'Uninstall'}</button>
      </div>` : ''}`;
  }

  // a styled yes/no box (the browser's own confirm looks out of place)
  function askConfirm(title, body, ok, danger) {
    return new Promise((resolve) => {
      const d = $('#confirmDlg');
      $('#cTitle').textContent = title;
      $('#cBody').textContent = body;
      const okBtn = $('#cOk');
      okBtn.textContent = ok;
      okBtn.classList.toggle('danger-btn', !!danger);
      d.returnValue = '';
      d.onclose = () => resolve(d.returnValue === 'ok');
      d.showModal();
      okBtn.focus();
    });
  }

  function changesHTML(g) {
    const hist = g.history || [];
    if (!hist.length) return `<p class="muted">No release notes yet. They appear here each time a new version comes out.</p>`;
    return `<ol class="history">${hist.map((c) => `
      <li>
        <div class="h-head"><strong>Version ${esc(c.version)}</strong>${c.version === g.version ? '<span class="tag">Installed</span>' : ''}<span class="muted">${fmtDate(c.seen)}</span></div>
        <p>${esc(c.notes || 'No notes for this version.')}</p>
      </li>`).join('')}</ol>`;
  }

  function optionsHTML(g) {
    if (g.kind === 'app') {
      return `<div class="opts">
        ${g.installed ? `<label class="opt">Launch options
          <span class="opt-row"><input id="argsInput" value="${esc(g.args)}" placeholder="e.g. --start-fullscreen" autocomplete="off"><button class="ghost" data-act="saveArgs">Save</button></span>
          <small>Added after the program's name each time it starts.</small></label>` : ''}
        <label class="opt">Shelf
          <select id="shelfSel">
            <option value="games" ${(g.shelf || 'games') === 'games' ? 'selected' : ''}>Games</option>
            <option value="programs" ${g.shelf === 'programs' ? 'selected' : ''}>Programs</option>
          </select>
        </label>
        <label class="check"><input type="checkbox" id="favChk" ${g.favorite ? 'checked' : ''}> <span>Pin to the front of the shelf</span></label>
        <div class="opt-buttons">
          ${g.url ? '<button class="ghost" data-act="openweb">Open the online version</button>' : ''}
          ${g.installed ? '<button class="ghost" data-act="log">Open last log</button>' : ''}
        </div>
        ${wslHTML(g)}
        <p class="muted small">${esc(g.title)} installs and updates itself, so the launcher doesn't download or uninstall it.${g.appPath ? ` Found at ${esc(g.appPath)}.` : ''}</p>
      </div>`;
    }
    function wslHTML(g) {
      if (!g.canWSL || !state.wsl) return '';
      const w = state.wsl;
      let body;
      if (!w.checked) body = '<p class="muted small">Looking for WSL…</p>';
      else if (!w.available) body = `<p class="muted small">WSL (Windows Subsystem for Linux) runs Ubuntu programs on Windows. It isn't set up on this PC yet. Setting it up needs Windows 10 version 21H2 or later, asks for permission, and may need a restart.</p>
          <div class="opt-buttons"><button class="ghost" data-act="wslSetup">Set up WSL</button><button class="ghost" data-act="wslCheck">Check again</button></div>`;
      else if (!g.wslPath) body = `<p class="muted small">Choose ${esc(g.title)}'s Ubuntu package (the .deb file) and the launcher installs it in WSL for you.</p>
          <span class="opt-row"><input type="file" id="wslDeb" accept=".deb"><button class="ghost" data-act="wslInstall">Install in WSL</button></span>
          <div class="opt-buttons"><button class="link" data-act="wslCheck">Already installed it there? Check again</button></div>`;
      else body = `<p class="muted small">Found in Ubuntu at ${esc(g.wslPath)}.</p>
          ${g.appPath ? `<label class="check"><input type="checkbox" id="wslChk" ${g.useWSL ? 'checked' : ''}> <span>Open the Ubuntu version instead of the Windows one<small>Use this if the Windows version won't start or misbehaves.</small></span></label>` : '<p class="muted small">The Windows version isn\'t installed, so Open uses this one.</p>'}`;
      return `<div class="opt wsl-box"><span>Ubuntu version (WSL)</span>${body}</div>`;
    }
    const native = (g.installedKind || g.kind) === 'native';
    const web = (g.installedKind || g.kind) === 'web';
    const saves = web && g.installed ? `
        <div class="opt saves-box"><span>Saves</span>
          <p class="muted small">${g.saveAt ? `Backed up ${esc(fmtAgo(g.saveAt).toLowerCase())} (${fmtBytes(g.saveBytes)}). The launcher copies your progress while you play and puts it back if the browser ever loses it.` : "The launcher backs up your progress while you play, and puts it back if the browser ever loses it. There's no backup yet: play the game once to make one."}</p>
          <div class="opt-buttons">
            ${g.saveAt ? '<button class="ghost" data-act="restoreSave">Restore last backup</button>' : ''}
            ${g.savePrev ? '<button class="ghost" data-act="restorePrev">Restore older backup</button>' : ''}
            <button class="link" data-act="savesFolder">Open saves folder</button>
          </div>
        </div>` : '';
    return `
      <div class="opts">
        ${native ? `
        <label class="opt">Launch options
          <span class="opt-row"><input id="argsInput" value="${esc(g.args)}" placeholder="e.g. --fullscreen --width 2560" autocomplete="off"><button class="ghost" data-act="saveArgs">Save</button></span>
          <small>Added after the program's name each time it starts.</small>
        </label>` : ''}
        ${g.canBrowser ? `
        <label class="opt">Play in
          <select id="playSel">
            <option value="" ${!g.playIn ? 'selected' : ''}>Desktop app for ${esc(state.platform)} (recommended)</option>
            <option value="browser" ${g.playIn === 'browser' ? 'selected' : ''}>Browser</option>
          </select>
          <small>${g.installed ? 'Switching downloads the other version.' : ''}${state.platform === 'Ubuntu' || state.platform === 'Linux' ? ' The desktop app installs like a normal Ubuntu package, so it asks for your password.' : ''}</small>
        </label>` : ''}
        ${g.local ? '' : `
        <label class="opt">Updates
          <select id="autoSel">
            <option value="" ${!g.autoUpdate ? 'selected' : ''}>Follow launcher setting (${state.settings.autoUpdate ? 'automatic' : 'ask first'})</option>
            <option value="on" ${g.autoUpdate === 'on' ? 'selected' : ''}>Always update automatically</option>
            <option value="off" ${g.autoUpdate === 'off' ? 'selected' : ''}>Never update automatically</option>
          </select>
        </label>`}
        <label class="opt">Shelf
          <select id="shelfSel">
            <option value="games" ${(g.shelf || 'games') === 'games' ? 'selected' : ''}>Games</option>
            <option value="programs" ${g.shelf === 'programs' ? 'selected' : ''}>Programs</option>
          </select>
        </label>
        <label class="check"><input type="checkbox" id="favChk" ${g.favorite ? 'checked' : ''}> <span>Pin to the front of the shelf</span></label>
        ${saves}
        <div class="opt-buttons">
          ${g.installed && !g.local ? `<button class="ghost" data-act="repair">Repair game files</button>` : ''}
          ${g.installed ? `<button class="ghost" data-act="folder">${g.local && native ? 'Open program folder' : 'Open game folder'}</button>` : ''}
          ${native && g.installed ? `<button class="ghost" data-act="log">Open last log</button>` : ''}
        </div>
        ${g.installed ? `<div class="opt-danger"><button class="link danger" data-act="uninstall">${g.local ? 'Remove from launcher' : 'Uninstall'}</button><small>${g.local ? 'The file itself stays where it is.' : 'Your saves and settings stay on this computer.'}</small></div>` : ''}
        ${g.launches ? `<p class="muted small">Launched ${g.launches} time${g.launches > 1 ? 's' : ''}${g.installedAt ? `. Installed ${fmtDate(g.installedAt)}` : ''}.</p>` : ''}
      </div>`;
  }

  function renderFeature() {
    const g = current();
    if (!g) {
      const others = state.games.some((g) => (g.shelf || 'games') === shelf);
      $('#feature').innerHTML = shelf === 'programs' && !others
        ? `<div class="empty"><h1>No programs yet</h1><p>Programs live here, apart from your games. Add one with Add a program, or move something here from its Options tab.</p></div>`
        : others ? `<div class="empty"><h1>Nothing matches</h1><p>Try a different search or show All.</p></div>`
        : `<div class="empty"><h1>No games yet</h1><p>Add a game to get started.</p></div>`;
      artFor = '';
      return;
    }
    selected = g.id;
    if (artFor !== g.id) {
      artFor = g.id;
      lastInfo = '';
      $('#feature').style.setProperty('--accent', g.accent || '#d4a63a');
      $('#feature').innerHTML = `
        <div class="art">${coverHTML(g)}<h1 class="title">${esc(g.title)}</h1></div>
        <div class="info">
          <div class="info-head">
            <p class="genre">${esc(g.genre || '')}</p>
            <div class="tabs" role="tablist">
              <button role="tab" data-tab="overview">Overview</button>
              ${g.local || g.kind === 'app' ? '' : '<button role="tab" data-tab="changes">Changes</button>'}
              <button role="tab" data-tab="options">Options</button>
            </div>
          </div>
          <div class="pane" id="pane" role="tabpanel"></div>
        </div>`;
    }
    document.querySelectorAll('.tabs [data-tab]').forEach((b) => setAttr(b, 'aria-selected', b.dataset.tab === tab));
    const html = tab === 'changes' ? changesHTML(g) : tab === 'options' ? optionsHTML(g) : overviewHTML(g);
    if (html !== lastInfo) {
      // don't wipe out something the player is typing
      if (document.activeElement && document.activeElement.id === 'argsInput' && tab === 'options') return;
      if (tab === 'options' && $('#wslDeb')?.files?.length) return; // keep the chosen file
      const focusedAct = document.activeElement?.dataset?.act;
      $('#pane').innerHTML = html;
      lastInfo = html;
      if (focusedAct) $('#pane').querySelector(`[data-act="${focusedAct}"]`)?.focus();
    }
  }

  // ---------- shelf ----------

  function badge(g) {
    const j = g.job;
    if (j && j.phase === 'Failed') return '<span class="chip err">Failed</span>';
    if (j && j.phase === 'Paused') return '<span class="chip busy">Paused</span>';
    if (j && j.phase === 'Queued') return '<span class="chip busy">Waiting</span>';
    if (j) return '';
    if (g.running) return '<span class="chip live">Playing</span>';
    if (g.lastCrash) return '<span class="chip err">Crashed</span>';
    if (g.updateAvailable) return '<span class="chip upd">Update</span>';
    if (g.installed) return '';
    if (g.kind === 'app' && g.available) return '<span class="chip">Online</span>';
    if (g.kind === 'app') return '<span class="chip dim">Not installed</span>';
    if (g.available) return '<span class="chip">Not installed</span>';
    return '<span class="chip dim">Coming soon</span>';
  }

  function renderShelf() {
    const list = visibleGames();
    const key = JSON.stringify([list.map((g) => [g.id, g.title, g.accent, badge(g), g.favorite, g.installed, g.id === selected,
      g.job && g.job.phase === 'Downloading' ? Math.floor((g.job.done / (g.job.total || 1)) * 50) : g.job?.phase]), query, filter]);
    if (key === lastShelf) return;
    lastShelf = key;
    let html = list.map((g) => {
      const j = g.job;
      const pct = j && j.phase !== 'Failed' ? (j.phase === 'Installing' ? 100 : j.total > 0 ? (j.done / j.total) * 100 : 0) : null;
      return `
      <button class="box ${g.id === selected ? 'sel' : ''} ${g.installed ? 'have' : ''}" role="option" aria-selected="${g.id === selected}" data-id="${esc(g.id)}" style="--accent:${esc(g.accent || '#d4a63a')}">
        <span class="cover">${coverHTML(g)}${pct != null ? `<span class="bar-p"><span style="width:${pct.toFixed(1)}%"></span></span>` : ''}</span>
        <span class="name">${g.favorite ? '<span class="pin" title="Pinned">★</span>' : ''}${esc(g.title)}</span>
        ${badge(g)}
      </button>`;
    }).join('');
    if (!list.length) {
      html = `<p class="shelf-empty">${query ? `No ${noun()}s match “${esc(query)}”.` : filter === 'updates' ? `Every ${noun()} is up to date.` : filter === 'installed' ? `No ${noun()}s installed yet.` : `No ${noun()}s here yet.`}</p>`;
    }
    $('#shelf').innerHTML = html + `<button class="box add" id="shelfAdd"><span class="cover plus" aria-hidden="true">+</span><span class="name">Add a ${noun()}</span></button>`;
  }

  // ---------- top bar & banners ----------

  // Change the page only where something actually changed: the window then
  // has nothing to redraw between updates.
  function setProp(el, k, v) {
    if (!el) return;
    if (k === 'innerHTML') { if (el._html !== v) { el._html = v; el.innerHTML = v; } return; } // the browser rewrites markup it reads back
    if (el[k] !== v) el[k] = v;
  }
  function setAttr(el, k, v) { v = String(v); if (el && el.getAttribute(k) !== v) el.setAttribute(k, v); }

  function renderBar() {
    const active = state.games.filter((g) => g.job && g.job.phase !== 'Failed' && g.job.phase !== 'Paused');
    const chip = $('#dlChip');
    if (!active.length) { setProp(chip, 'hidden', true); }
    else {
      const done = active.reduce((s, g) => s + (g.job.done || 0), 0);
      const total = active.reduce((s, g) => s + (g.job.total > 0 ? g.job.total : 0), 0);
      const pct = total ? Math.floor((done / total) * 100) : 0;
      setProp(chip, 'hidden', false);
      setProp(chip, 'innerHTML', `<span class="ring" style="--p:${pct}"></span>${active.length === 1 ? esc(active[0].title) : active.length + ' downloads'} ${pct}%`);
      chip.dataset.id = active[0].id;
    }
    document.querySelectorAll('.seg [data-filter]').forEach((b) => setAttr(b, 'aria-pressed', b.dataset.filter === filter));
    const onShelf = (s) => state.games.filter((g) => (g.shelf || 'games') === s);
    const n = onShelf(shelf).filter((g) => g.updateAvailable).length;
    setProp($('.seg [data-filter="updates"]'), 'textContent', n ? `Updates (${n})` : 'Updates');
    for (const s of ['games', 'programs']) {
      const b = document.querySelector(`.shelves [data-shelf="${s}"]`);
      const ups = onShelf(s).filter((g) => g.updateAvailable).length;
      setAttr(b, 'aria-selected', s === shelf);
      setProp(b.querySelector('.count'), 'textContent', String(onShelf(s).length));
      b.classList.toggle('has-updates', ups > 0 && s !== shelf);
      setProp(b, 'title', ups ? `${ups} update${ups > 1 ? 's' : ''} ready` : '');
    }
    setProp($('#search'), 'placeholder', `Search ${noun()}s`);
    setAttr($('#search'), 'aria-label', `Search ${noun()}s`);
    setProp($('#addBtn'), 'textContent', `Add a ${noun()}`);
  }

  function renderBanners() {
    let html = lostBanner();
    if (state.offline) html += `<div class="notice off"><span>You're offline. Installed games still play; updates will be checked when you're back online.</span></div>`;
    const u = state.launcherUpdate;
    if (u) {
      const j = u.job;
      let right = '';
      if (j && j.phase !== 'Failed') {
        const pct = j.total > 0 ? Math.floor((j.done / j.total) * 100) : 0;
        right = `<span class="muted">${j.phase === 'Installing' ? 'Installing…' : `Downloading ${pct}%`}</span>`;
      } else if (u.canInstall) {
        right = `<button class="ghost" data-act="launcherUpdate">${j ? 'Try again' : 'Update and restart'}</button>`;
      }
      html += `<div class="notice"><span>Cadieux Creations ${esc(u.version)} is ready${u.notes ? ': ' + esc(u.notes) : '.'}${j && j.error ? ` <span class="warn-inline">${esc(j.error)}</span>` : ''}</span>${right}</div>`;
    }
    if (html !== lastBanners) { $('#banners').innerHTML = html; lastBanners = html; }
  }

  function handleEvents(evs) {
    for (const e of evs || []) {
      if (eventSeq < 0) continue; // don't replay old news when the window opens
      toast(e.text);
      if (state.settings.notify && document.hidden && IN_APP_WINDOW) {
        api('notify', '', { text: e.text }).catch(() => {});
      } else if (state.settings.notify && document.hidden && 'Notification' in window && Notification.permission === 'granted') {
        try { new Notification('Cadieux Creations', { body: e.text, icon: 'icon.svg' }); } catch {}
      }
    }
  }

  function render() {
    if (!state) return;
    renderBar();
    renderBanners();
    renderFeature();
    renderShelf();
  }

  // Check often only while something is happening; ease off when idle, and
  // more when the window is hidden (say, while you're playing a game).
  let polling = null, pollTimer = 0;
  const busy = () => !!state && (state.games.some((g) => g.job) || !!state.launcherUpdate?.job);
  function poll() {
    // callers wanting fresh state share one request instead of stacking them
    return polling || (polling = pollOnce().finally(() => {
      polling = null;
      clearTimeout(pollTimer);
      pollTimer = setTimeout(poll, document.hidden ? 5000 : busy() ? 700 : 2000);
    }));
  }
  async function pollOnce() {
    try {
      const s = await api('state');
      state = s;
      handleEvents(s.events);
      eventSeq = s.eventSeq;
      render();
      if (!s.savesMoved) moveSharedSaves();
    } catch { /* launcher restarting */ }
  }

  // Browser games used to share this window's address, so their saves are in
  // this window's storage. Hand them to the launcher once, which gives each
  // game its own copy at its new address.
  let moving = false;
  async function moveSharedSaves() {
    if (moving) return;
    moving = true;
    try {
      const all = {};
      for (let i = 0; i < localStorage.length; i++) { const k = localStorage.key(i); all[k] = localStorage.getItem(k); }
      const r = await api('legacy-saves', '', all);
      const n = Object.keys(r.moved || {}).length;
      if (n) toast(`Moved saves for ${n} game${n > 1 ? 's' : ''} to their own space`);
    } catch (e) { moving = false; }
  }

  // ---------- actions ----------

  async function act(action, id = selected) {
    const g = state.games.find((x) => x.id === id);
    try {
      switch (action) {
        case 'uninstall': {
          const size = g.sizeBytes ? ` This frees ${fmtBytes(g.sizeBytes)}.` : '';
          const ok = g.local
            ? await askConfirm(`Remove ${g.title}?`, (g.kind === 'native' ? 'It comes off the launcher; the program itself stays where it is on your computer.' : 'Its copy in the launcher is deleted.') + size, 'Remove', true)
            : await askConfirm(`Uninstall ${g.title}?`, `Its files are deleted from this computer.${size} Your saves and play time are kept, so they're still there if you install it again.`, 'Uninstall', true);
          if (!ok) return;
          await api('uninstall', id);
          toast(g.local ? `Removed ${g.title}` : `Uninstalled ${g.title}${g.sizeBytes ? `, freed ${fmtBytes(g.sizeBytes)}` : ''}`);
          if ($('#settingsDlg').open) setTimeout(renderInstalledList, 300);
          break;
        }
        case 'repair':
          if (!(await askConfirm(`Repair ${g.title}?`, "It's downloaded again and its files are replaced. Saves aren't touched.", 'Repair'))) return;
          await api('repair', id);
          tab = 'overview';
          break;
        case 'play':
          await api('play', id);
          toast('Starting ' + g.title + '…');
          break;
        case 'saveArgs':
          await api('game', id, { args: $('#argsInput').value });
          $('#argsInput').blur();
          toast('Launch options saved');
          break;
        case 'restoreSave':
        case 'restorePrev': {
          const prev = action === 'restorePrev';
          const ok = await askConfirm(prev ? `Go back to the older backup of ${g.title}?` : `Restore ${g.title}'s last backup?`,
            (prev ? "The game goes back to the save before the latest one. The latest is kept in the saves folder, in case you change your mind. " : "")
            + 'It takes effect the next time you start the game, replacing whatever progress the browser has now.', 'Restore');
          if (!ok) return;
          await api('restore-saves', id, { previous: prev });
          toast('Restored. Start the game to pick up from there.');
          break;
        }
        case 'savesFolder':
          await api('saves-folder');
          break;
        case 'wslPanel':
          tab = 'options'; lastInfo = ''; render();
          if (state.wsl && !state.wsl.checked) api('wsl-check').then(poll);
          return;
        case 'wslCheck':
          toast('Checking WSL…');
          state = await api('wsl-check');
          lastInfo = ''; render();
          toast(state.games.find((x) => x.id === id)?.wslPath ? `Found ${g.title} in Ubuntu` : (state.wsl.available ? `${g.title} isn't installed in Ubuntu yet` : "WSL isn't set up yet"));
          return;
        case 'wslSetup':
          await api('wsl-setup');
          break;
        case 'wslInstall': {
          const f = $('#wslDeb')?.files?.[0];
          if (!f) { toast("Choose the program's .deb file first"); return; }
          const fd = new FormData(); fd.append('file', f);
          await api('wsl-install', id, fd);
          tab = 'overview'; lastInfo = '';
          toast(`Installing ${g.title} in WSL…`);
          break;
        }
        case 'openweb':
          await api('open', '', { URL: g.url });
          break;
        case 'launcherUpdate':
          await api('launcher-update');
          break;
        case 'cancel':
          await api('cancel', id);
          toast('Download cancelled');
          break;
        default:
          await api(action, id);
      }
      poll();
    } catch (e) { toast(e.message); }
  }

  function setShelf(s) {
    if (s === shelf) return;
    shelf = s;
    store.set('shelf', s);
    selected = store.get('selected-' + s, '');
    tab = 'overview';
    query = ''; $('#search').value = '';
    lastShelf = ''; artFor = '';
    render();
  }

  function select(id, focus) {
    const g = state?.games.find((x) => x.id === id);
    if (g && (g.shelf || 'games') !== shelf) setShelf(g.shelf || 'games');
    if (id !== selected) tab = 'overview';
    selected = id;
    store.set('selected-' + shelf, id);
    render();
    if (focus) document.querySelector(`.box[data-id="${CSS.escape(id)}"]`)?.focus();
    document.querySelector(`.box[data-id="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }

  document.addEventListener('click', (e) => {
    hideMenu();
    const box = e.target.closest('.box[data-id]');
    if (box) return select(box.dataset.id);
    if (e.target.closest('#shelfAdd')) return openAdd();
    const t = e.target.closest('[data-tab]');
    if (t) { tab = t.dataset.tab; lastInfo = ''; render(); return; }
    const f = e.target.closest('[data-filter]');
    if (f) { filter = f.dataset.filter; store.set('filter', filter); lastShelf = ''; render(); return; }
    if (e.target.closest('#dlChip')) return select($('#dlChip').dataset.id);
    const sh = e.target.closest('[data-shelf]');
    if (sh) return setShelf(sh.dataset.shelf);
    const b = e.target.closest('[data-act]');
    if (b && b.dataset.act) act(b.dataset.act, b.dataset.id || selected);
  });

  document.addEventListener('change', (e) => {
    if (e.target.id === 'playSel') api('game', selected, { playIn: e.target.value }).then(() => { toast(e.target.value === 'browser' ? 'Switching to the browser version' : 'Switching to the desktop app'); poll(); }).catch((err) => toast(err.message));
    if (e.target.id === 'autoSel') api('game', selected, { autoUpdate: e.target.value }).then(() => { toast('Saved'); poll(); }).catch((err) => toast(err.message));
    if (e.target.id === 'shelfSel') {
      const g = state.games.find((x) => x.id === selected);
      api('game', selected, { shelf: e.target.value }).then(async () => {
        toast(`Moved ${g.title} to ${e.target.value === 'programs' ? 'Programs' : 'Games'}`);
        await poll();
        select(g.id);
        tab = 'options'; lastInfo = ''; render(); // stay where the change was made
      }).catch((err) => toast(err.message));
    }
    if (e.target.id === 'wslChk') api('game', selected, { useWSL: e.target.checked }).then(() => { toast(e.target.checked ? 'Opens the Ubuntu version from now on' : 'Opens the Windows version from now on'); poll(); }).catch((err) => toast(err.message));
    if (e.target.id === 'favChk') api('game', selected, { favorite: e.target.checked }).then(poll).catch((err) => toast(err.message));
  });
  document.addEventListener('keydown', (e) => {
    if (e.target.id === 'argsInput' && e.key === 'Enter') { e.preventDefault(); act('saveArgs'); }
  });

  // right-click menu on a game
  function hideMenu() { $('#ctxMenu').hidden = true; }
  document.addEventListener('contextmenu', (e) => {
    const box = e.target.closest('.box[data-id]');
    if (!box) return;
    e.preventDefault();
    const g = state.games.find((x) => x.id === box.dataset.id);
    const a = actions(g);
    const items = [];
    if (a.main.act) items.push([a.main.label, a.main.act]);
    a.side.forEach(([l, act]) => items.push([l, act]));
    if (g.installed) items.push(['Open folder', 'folder']);
    items.push([g.favorite ? 'Unpin' : 'Pin to front', 'togglePin']);
    if (g.installed) items.push([g.local ? 'Remove from launcher' : 'Uninstall', 'uninstall']);
    const m = $('#ctxMenu');
    m.innerHTML = items.map(([l, act]) => `<button role="menuitem" data-menu="${act}" data-id="${esc(g.id)}" class="${act === 'uninstall' ? 'danger' : ''}">${esc(l)}</button>`).join('');
    m.hidden = false;
    const r = m.getBoundingClientRect();
    m.style.left = Math.min(e.clientX, innerWidth - r.width - 8) + 'px';
    m.style.top = Math.min(e.clientY, innerHeight - r.height - 8) + 'px';
    m.querySelector('button')?.focus();
  });
  $('#ctxMenu').addEventListener('click', (e) => {
    const b = e.target.closest('[data-menu]');
    if (!b) return;
    e.stopPropagation();
    hideMenu();
    const id = b.dataset.id;
    if (b.dataset.menu === 'togglePin') {
      const g = state.games.find((x) => x.id === id);
      api('game', id, { favorite: !g.favorite }).then(poll);
    } else act(b.dataset.menu, id);
  });

  // keyboard
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') hideMenu();
    if (document.querySelector('dialog[open]') || !state) return;
    if (e.target.matches('input, textarea, select')) {
      if (e.key === 'Escape' && e.target.id === 'search') { e.target.value = ''; query = ''; lastShelf = ''; render(); e.target.blur(); }
      return;
    }
    if (e.key === '/') { e.preventDefault(); $('#search').focus(); return; }
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') { move(e.key === 'ArrowRight' ? 1 : -1, true); e.preventDefault(); }
    if (e.key === 'Enter' && e.target.closest('.box[data-id]')) { $('#mainBtn')?.click(); e.preventDefault(); }
  });

  function move(dir, focus) {
    const list = visibleGames();
    if (!list.length) return;
    const i = list.findIndex((g) => g.id === selected);
    select(list[(i + dir + list.length) % list.length].id, focus);
  }

  $('#search').addEventListener('input', (e) => { query = e.target.value; lastShelf = ''; render(); });
  $('#sort').value = sort;
  $('#sort').addEventListener('change', (e) => { sort = e.target.value; store.set('sort', sort); lastShelf = ''; render(); });

  $('#refreshBtn').onclick = async () => {
    const b = $('#refreshBtn');
    b.disabled = true; b.textContent = 'Checking…';
    try {
      state = await api('refresh');
      eventSeq = Math.max(eventSeq, state.eventSeq);
      render();
      const n = state.games.filter((g) => g.updateAvailable).length;
      toast(state.offline ? "Couldn't reach the update server" : n ? `${n} update${n > 1 ? 's' : ''} ready` : 'Everything is up to date');
    } catch (e) { toast(e.message); }
    b.disabled = false; b.textContent = 'Check for updates';
  };

  // ---------- controller ----------
  // D-pad or left stick moves along the shelf, A presses the main button,
  // B closes a dialog, LB/RB switch tabs, Y checks for updates.

  const pads = { last: {}, t: 0 };
  function padLoop(ts) {
    const gp = [...(navigator.getGamepads?.() || [])].find(Boolean);
    if (gp) {
      const b = (i) => !!gp.buttons[i]?.pressed;
      const ax = gp.axes[0] || 0;
      const now = {
        left: b(14) || ax < -0.6, right: b(15) || ax > 0.6,
        a: b(0), b: b(1), y: b(3), lb: b(4), rb: b(5),
      };
      const pressed = (k) => now[k] && !pads.last[k];
      const repeat = (k) => now[k] && ts - pads.t > 220;
      const open = document.querySelector('dialog[open]');
      if (open) {
        if (pressed('b')) open.close();
      } else {
        if (pressed('left') || repeat('left')) { move(-1, true); pads.t = ts; }
        if (pressed('right') || repeat('right')) { move(1, true); pads.t = ts; }
        if (pressed('a')) $('#mainBtn')?.click();
        if (pressed('y')) $('#refreshBtn').click();
        if (pressed('lb') || pressed('rb')) {
          const tabs = ['overview', 'changes', 'options'];
          tab = tabs[(tabs.indexOf(tab) + (pressed('rb') ? 1 : 2)) % 3];
          lastInfo = ''; render();
        }
        if (pressed('b')) hideMenu();
      }
      if (!now.left && !now.right) pads.t = 0;
      pads.last = now;
      document.body.classList.add('pad');
    }
    requestAnimationFrame(padLoop);
  }
  addEventListener('gamepadconnected', () => { toast('Controller connected'); });
  requestAnimationFrame(padLoop);
  addEventListener('mousemove', () => document.body.classList.remove('pad'));

  // ---------- add a game ----------

  const SW = ['#d4a63a', '#f2a516', '#e2735c', '#c45ab3', '#3b8bff', '#19c2b0', '#5fbf5a', '#94a2b8'];
  let accent = SW[0];
  $('#swatches').innerHTML = SW.map((c) => `<button type="button" class="sw" data-c="${c}" style="--c:${c}" aria-label="Colour ${c}"></button>`).join('');
  $('#swatches').addEventListener('click', (e) => {
    const b = e.target.closest('.sw');
    if (!b) return;
    accent = b.dataset.c;
    document.querySelectorAll('.sw').forEach((x) => x.setAttribute('aria-pressed', x === b));
  });

  function openAdd() {
    $('#addForm').reset();
    $('#addError').textContent = '';
    $('#dropText').textContent = 'Choose or drop a .html or .zip file';
    accent = SW[Math.floor(Math.random() * SW.length)];
    document.querySelectorAll('.sw').forEach((x) => x.setAttribute('aria-pressed', x.dataset.c === accent));
    document.querySelector(`#addForm input[name="type"][value="${shelf === 'programs' ? 'program' : 'game'}"]`).checked = true;
    $('#addDlg').showModal();
  }
  $('#addBtn').onclick = openAdd;
  $('#fileInput').addEventListener('change', (e) => {
    const f = e.target.files[0];
    $('#dropText').textContent = f ? `${f.name} (${fmtBytes(f.size)})` : 'Choose or drop a .html or .zip file';
  });
  const drop = $('#drop');
  ['dragenter', 'dragover'].forEach((ev) => drop.addEventListener(ev, (e) => { e.preventDefault(); drop.classList.add('over'); }));
  ['dragleave', 'drop'].forEach((ev) => drop.addEventListener(ev, () => drop.classList.remove('over')));
  drop.addEventListener('drop', (e) => {
    e.preventDefault();
    if (e.dataTransfer.files.length) { $('#fileInput').files = e.dataTransfer.files; $('#fileInput').dispatchEvent(new Event('change')); }
  });
  // dropping a file anywhere on the window opens Add a game with it
  addEventListener('dragover', (e) => e.preventDefault());
  addEventListener('drop', (e) => {
    if (e.target.closest('#drop')) return;
    e.preventDefault();
    if (!e.dataTransfer.files.length) return;
    openAdd();
    $('#fileInput').files = e.dataTransfer.files;
    $('#fileInput').dispatchEvent(new Event('change'));
  });

  $('#addForm').addEventListener('submit', async (e) => {
    if (e.submitter?.value !== 'add') return;
    e.preventDefault();
    const fd = new FormData($('#addForm'));
    if (!fd.get('file')?.size) fd.delete('file');
    if (!fd.get('file') && !String(fd.get('path')).trim()) {
      $('#addError').textContent = 'Choose a browser game file, or type the path to a program.';
      return;
    }
    fd.set('accent', accent);
    $('#addSubmit').disabled = true;
    $('#addSubmit').textContent = 'Adding…';
    try {
      const r = await api('add', '', fd);
      $('#addDlg').close();
      await poll();
      if (r.id) { filter = 'all'; select(r.id); }
      toast(fd.get('type') === 'program' ? 'Program added' : 'Game added');
    } catch (err) {
      $('#addError').textContent = err.message;
    }
    $('#addSubmit').disabled = false;
    $('#addSubmit').textContent = 'Add';
  });

  // ---------- settings ----------

  $('#settingsBtn').onclick = () => {
    const s = state?.settings || {};
    $('#setAuto').checked = !!s.autoUpdate;
    $('#setKeep').checked = !!s.keepRunning;
    $('#setLogin').checked = !!s.startOnLogin;
    $('#setNotify').checked = !!s.notify;
    $('#setBrowser').checked = !!s.openInBrowser;
    $('#setBrowserRow').hidden = !state?.nativeWindow;
    $('#setLoginRow').hidden = !state?.canStartOnLogin;
    renderInstalledList();
    $('#aboutText').textContent = state ? `Cadieux Creations ${state.version} for ${state.platform}. Keyboard: / to search, arrow keys to move, Enter to play.` : '';
    $('#settingsDlg').showModal();
  };
  async function saveSettings(e) {
    const s = { autoUpdate: $('#setAuto').checked, keepRunning: $('#setKeep').checked, startOnLogin: $('#setLogin').checked, notify: $('#setNotify').checked, openInBrowser: $('#setBrowser').checked };
    if (e?.target?.id === 'setNotify' && s.notify && !IN_APP_WINDOW && 'Notification' in window && Notification.permission === 'default') {
      try { await Notification.requestPermission(); } catch {}
    }
    try { await api('settings', '', s); poll(); }
    catch (err) { toast(err.message); if (e?.target) e.target.checked = !e.target.checked; }
  }
  ['#setAuto', '#setKeep', '#setLogin', '#setNotify', '#setBrowser'].forEach((id) => $(id).addEventListener('change', saveSettings));
  function renderInstalledList() {
    const list = (state?.games || []).filter((g) => g.installed && g.kind !== 'app').sort((a, b) => b.sizeBytes - a.sizeBytes);
    $('#installedList').innerHTML = list.length
      ? list.map((g) => `<li><span class="il-name">${esc(g.title)}</span><span class="muted">${g.sizeBytes ? fmtBytes(g.sizeBytes) : ''}</span>
          <button type="button" class="ghost small-btn" data-uninstall="${esc(g.id)}" ${g.running ? 'disabled title="Close the game first"' : ''}>${g.local ? 'Remove' : 'Uninstall'}</button></li>`).join('')
      : '<li class="muted">No games installed.</li>';
    $('#whereText').textContent = state ? `Games are installed in ${state.gamesDir} and use ${fmtBytes(state.totalSize)}.` : '';
  }
  $('#installedList').addEventListener('click', async (e) => {
    const b = e.target.closest('[data-uninstall]');
    if (!b) return;
    e.preventDefault();
    await act('uninstall', b.dataset.uninstall);
    await poll();
    renderInstalledList();
  });

  $('#openGames').onclick = () => api('folder').catch((err) => toast(err.message));

  // In the launcher's own window: remember its size, and let the launcher
  // shrink it if it's bigger than this screen.
  if (IN_APP_WINDOW) {
    let sizeTimer = 0;
    const reportSize = () => api('window', '', { w: innerWidth, h: innerHeight, sw: screen.availWidth, sh: screen.availHeight, dpr: devicePixelRatio }).catch(() => {});
    setTimeout(reportSize, 500);
    addEventListener('resize', () => { clearTimeout(sizeTimer); sizeTimer = setTimeout(reportSize, 800); });
  }
  document.addEventListener('visibilitychange', () => { if (!document.hidden) poll(); });
  window.addEventListener('focus', () => poll());
  poll();
})();
