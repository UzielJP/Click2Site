/* Explorador Universal Suisō 2007 + Compartir + Modos (Música/Fotos/Lectura/Video)
 * + Pizarra propia en Canvas + Apariencia (H1, H2, H3, H4, H5, H7, H8, H9, H10).
 * Usa exclusivamente window.FischglasAdapter y window.FischglasViewers.
 */
(function (global) {
  'use strict';

  const STORAGE_VIEW = 'fg_explorer_view_mode';
  const STORAGE_THEME = 'fg_ui_theme';
  const STORAGE_DENSITY = 'fg_ui_density';
  const STORAGE_LAST_ROOT = 'fg_explorer_last_root';

  const st = {
    root: '',       // '' = vista raíz "Esta PC" (ubicaciones del dispositivo)
    dir: '',
    virtualMode: 'thispc', // 'thispc' | 'folder' | 'recent'
    entries: [],
    total: 0,
    offset: 0,
    hasMore: false,
    sortBy: 'name',
    desc: false,
    viewMode: loadLS(STORAGE_VIEW, 'list'), // 'list' | 'grid'
    mode: 'files', // 'files' | 'music' | 'photos' | 'reader' | 'video' | 'share' | 'board' | 'builder'
    selected: new Set(),
    focusedEntry: null,
    activeFile: null,
    activeViewerHandle: null,
    activeRoomId: '',
    rooms: [],
    history: [{ virtualMode: 'thispc', root: '', dir: '' }],
    historyIdx: 0,
    recentFiles: [],
    // Modo Música persistente (H9-01, H9-02)
    musicQueue: [],
    musicIdx: -1,
    musicShuffle: false,
    musicRepeat: false,
    // Modo Fotos diapositivas (H9-04)
    slideTimer: null,
    listSeq: 0
  };

  function loadLS(k, def) {
    try { return localStorage.getItem(k) || def; } catch { return def; }
  }
  function saveLS(k, v) {
    try { localStorage.setItem(k, v); } catch {}
  }

  function $(id) { return document.getElementById(id); }
  function adapter() { return global.FischglasAdapter; }
  function shell() { return global.SuisoShell || null; }
  function uiSettings() { return (shell() && shell().settings) || { extensions: true, showHidden: false, autoPreview: true }; }

  function toast(msg) {
    const el = $('toast');
    if (el) {
      el.textContent = msg;
      el.classList.remove('hidden');
      clearTimeout(toast._t);
      toast._t = setTimeout(() => el.classList.add('hidden'), 3200);
    }
  }

  function logActivity(text, area) {
    if (shell() && typeof shell().logActivity === 'function') shell().logActivity(text, area);
  }

  function fmtSize(bytes) {
    if (!bytes) return '0 B';
    const u = ['B', 'KB', 'MB', 'GB'];
    let v = bytes, i = 0;
    while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
    return (i === 0 ? v : v.toFixed(1)) + ' ' + u[i];
  }

  function fmtDate(iso) {
    if (!iso) return 'Hoy';
    const d = new Date(iso);
    if (isNaN(d.getTime())) return 'Hoy';
    const now = new Date();
    if (d.toDateString() === now.toDateString()) return 'Hoy';
    return d.toLocaleDateString('es-AR', { day: '2-digit', month: 'short' });
  }

  function displayName(entry) {
    if (!entry) return '';
    if (entry.isDir || uiSettings().extensions !== false) return entry.name;
    return entry.name.replace(/\.[^.]+$/, '');
  }

  function iconFor(entry) {
    if (entry.isDir) return entry.emoji || '📁';
    switch (entry.category) {
      case 'image': return '🖼️';
      case 'pdf': return '📕';
      case 'markdown': return '📝';
      case 'text': return '📄';
      case 'data': return '📊';
      case 'audio': return '🎵';
      case 'video': return '🎬';
      case 'archive': return '🗜️';
      case 'office': return '📑';
      case 'web': return '🌐';
      case 'extra': return '🧩';
      default: return '📦';
    }
  }

  function extBadge(entry) {
    const raw = (entry.ext || '').replace(/^\./, '').toUpperCase();
    if (raw) return raw.slice(0, 5);
    const parts = (entry.name || '').split('.');
    return parts.length > 1 ? parts.pop().toUpperCase().slice(0, 5) : 'FILE';
  }

  function chipTone(entry) {
    const c = (entry.category || '').toLowerCase();
    if (c === 'audio') return 'audio';
    if (c === 'image') return 'image';
    if (c === 'video') return 'video';
    if (c === 'data' || c === 'web' || c === 'code') return 'code';
    return 'doc';
  }

  function folderTone(entry) {
    if (entry.tone) return entry.tone;
    const n = (entry.name || '').toLowerCase();
    if (n.includes('descarg') || n.includes('download') || n.includes('escrit') || n.includes('desktop')) return 'gold';
    if (n.includes('músic') || n.includes('music') || n.includes('audio')) return 'green';
    if (n.includes('imág') || n.includes('imag') || n.includes('foto') || n.includes('pict')) return 'purple';
    if (n.includes('video')) return 'orange';
    return 'blue';
  }

  function buildFolderNode(entry, withLaunch) {
    const tone = folderTone(entry);
    const glyph = entry.emoji || '📁';
    const art = document.createElement('span');
    art.className = 'folder-icon ' + tone;
    const em = document.createElement('span');
    em.className = 'emoji';
    em.textContent = glyph;
    art.appendChild(em);

    if (!withLaunch) return art;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'folder-launch';
    btn.setAttribute('aria-label', 'Opciones de la carpeta ' + entry.name);
    btn.title = 'Abrir opciones de ' + entry.name;
    const dots = document.createElement('span');
    dots.className = 'folder-menu-dots';
    dots.setAttribute('aria-hidden', 'true');
    dots.textContent = '•••';
    btn.append(art, dots);
    btn.onclick = (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      openFolderOptionsFor(entry);
    };
    return btn;
  }

  function buildFileChip(entry) {
    const chip = document.createElement('span');
    chip.className = 'file-chip ' + chipTone(entry);
    if (entry.category === 'image' && (entry._root || st.root)) {
      const thumb = document.createElement('img');
      thumb.loading = 'lazy';
      thumb.decoding = 'async';
      thumb.alt = entry.name;
      thumb.src = adapter().thumbURL
        ? adapter().thumbURL(entry._root || st.root, entry.relPath)
        : adapter().fileURL(entry._root || st.root, entry.relPath, false);
      chip.appendChild(thumb);
    } else {
      chip.textContent = extBadge(entry);
    }
    return chip;
  }

  function joinRootAndRel(root, relPath) {
    if (!root) return '';
    const isWin = /^[A-Za-z]:/.test(root) || root.includes('\\');
    const sep = isWin ? '\\' : '/';
    const cleanRel = String(relPath || '').replace(/^[\\/]+/, '').replace(/[\\/]+/g, sep);
    if (!cleanRel) {
      if (isWin && /^[A-Za-z]:[\\/]?$/.test(root)) return root.slice(0, 2) + '\\';
      if (!isWin && /^\/+$/.test(root)) return '/';
      return root.replace(/[\\/]+$/, '') || sep;
    }
    if (isWin && /^[A-Za-z]:[\\/]?$/.test(root)) return root.slice(0, 2) + '\\' + cleanRel;
    if (!isWin && /^\/+$/.test(root)) return '/' + cleanRel;
    return root.replace(/[\\/]+$/, '') + sep + cleanRel;
  }

  function decomposeDiskPath(absPath) {
    const raw = String(absPath || '').trim().replace(/^["']|["']$/g, '');
    if (!raw) return { root: '', dir: '' };
    const winMatch = raw.match(/^([A-Za-z]:)(?:[\\/](.*))?$/);
    if (winMatch) {
      const drive = winMatch[1].toUpperCase() + '\\';
      const rel = (winMatch[2] || '').replace(/\\/g, '/').replace(/^\/+|\/+$/g, '');
      return { root: drive, dir: rel };
    }
    if (raw.startsWith('/') && !raw.startsWith('//')) {
      const rel = raw.replace(/^\/+|\/+$/g, '');
      return { root: '/', dir: rel };
    }
    return { root: raw, dir: '' };
  }

  function currentFolderPath() {
    if (!st.root) return '';
    return joinRootAndRel(st.root, st.dir);
  }

  function isSystemNoise(name) {
    if (!name) return false;
    const low = name.toLowerCase();
    if (low.startsWith('.') || low.startsWith('$')) return true;
    return low === 'desktop.ini' || low === 'thumbs.db' || low === 'ntuser.dat' ||
      low.startsWith('ntuser.dat.') || low === 'pagefile.sys' || low === 'hiberfil.sys' ||
      low === 'swapfile.sys' || low === 'dumpstack.log.tmp' || low === 'system volume information' ||
      low === 'config.msi' || low === 'recovery' || low === 'msocache';
  }

  function isWholeDrivePath(p) {
    const s = String(p || '').trim();
    return /^[A-Za-z]:[\\/]?$/.test(s) || s === '/';
  }

  function fullPathOf(entry) {
    if (!entry) return currentFolderPath();
    if (entry.absPath) return entry.absPath;
    if (!st.root) return '';
    return joinRootAndRel(st.root, entry.relPath || '');
  }

  function openFolderOptionsFor(entry) {
    const absPath = fullPathOf(entry);
    if (shell() && typeof shell().openFolderActions === 'function') {
      shell().openFolderActions({
        name: entry.name,
        absPath: absPath,
        relPath: entry.relPath || '',
        tone: folderTone(entry),
        emoji: entry.emoji || '📁',
        files: entry.files,
        entries: entry.entries,
        size: entry.size || 0,
        isRootLocation: !!entry._isLocation,
        onOpen: () => {
          if (entry._isLocation && entry.absPath) {
            openFolder(entry.absPath);
          } else {
            navigateToDir(entry.relPath);
          }
        },
        onPublish: !isWholeDrivePath(absPath) ? () => {
          if (typeof global.__FG_PUBLISH_FOLDER__ === 'function') {
            global.__FG_PUBLISH_FOLDER__(absPath);
          }
        } : null,
        onShare: !isWholeDrivePath(absPath) ? async () => {
          await openFolder(absPath);
          st.mode = 'share';
          renderCurrentMode();
        } : null,
        onRename: !entry._isLocation ? () => { st.selected.clear(); st.selected.add(entry.relPath); actionRename(); } : null,
        onZip: !entry._isLocation ? () => { st.selected.clear(); st.selected.add(entry.relPath); actionCreateZip(); } : null,
        onTrash: !entry._isLocation ? () => { st.selected.clear(); st.selected.add(entry.relPath); actionTrashSelected(); } : null
      });
    }
  }

  function applyAppearance() {
    const theme = loadLS(STORAGE_THEME, 'aero');
    const density = loadLS(STORAGE_DENSITY, 'normal');
    document.documentElement.setAttribute('data-fg-theme', theme);
    document.documentElement.setAttribute('data-fg-density', density);
    const tSel = $('ex-theme-select');
    if (tSel) tSel.value = theme;
    const dSel = $('ex-density-select');
    if (dSel) dSel.value = density;
  }

  function pushHistory(snap) {
    const cur = st.history[st.historyIdx];
    if (cur && cur.virtualMode === snap.virtualMode && cur.root === snap.root && cur.dir === snap.dir) return;
    st.history = st.history.slice(0, st.historyIdx + 1);
    st.history.push(snap);
    st.historyIdx = st.history.length - 1;
    syncNavButtons();
  }

  function syncNavButtons() {
    const back = $('suiso-back-btn');
    const fwd = $('suiso-forward-btn');
    const up = $('suiso-up-btn');
    if (back) back.disabled = st.historyIdx <= 0;
    if (fwd) fwd.disabled = st.historyIdx >= st.history.length - 1;
    if (up) up.disabled = st.virtualMode === 'thispc' || st.virtualMode === 'recent';
  }

  function syncViewSwitch() {
    const listBtn = $('suiso-view-list');
    const gridBtn = $('suiso-view-grid');
    if (listBtn) {
      listBtn.classList.toggle('active', st.viewMode === 'list');
      listBtn.setAttribute('aria-pressed', String(st.viewMode === 'list'));
    }
    if (gridBtn) {
      gridBtn.classList.toggle('active', st.viewMode === 'grid');
      gridBtn.setAttribute('aria-pressed', String(st.viewMode === 'grid'));
    }
    const legacy = $('ex-btn-view-mode');
    if (legacy) legacy.textContent = st.viewMode === 'grid' ? 'Vista lista' : 'Vista grilla';
  }

  function hideViewerDrawer() {
    if (st.activeViewerHandle && typeof st.activeViewerHandle.cerrar === 'function') {
      try { st.activeViewerHandle.cerrar(); } catch {}
      st.activeViewerHandle = null;
    }
    if (document.fullscreenElement) {
      try { document.exitFullscreen(); } catch {}
    }
    const drawer = $('ex-viewer-drawer');
    if (drawer) drawer.classList.add('hidden');
    const goBtn = $('ex-viewer-go-explorer');
    if (goBtn) goBtn.classList.add('hidden');
    const sendBtn = $('ex-viewer-sendto');
    if (sendBtn) {
      sendBtn.classList.add('hidden');
      sendBtn.onclick = null;
    }
  }

  function wireViewerSendTo(payload) {
    const sendBtn = $('ex-viewer-sendto');
    if (!sendBtn) return;
    if (payload && global.SuisoSendTo && typeof global.SuisoSendTo.openMenu === 'function') {
      sendBtn.classList.remove('hidden');
      sendBtn.onclick = () => {
        global.SuisoSendTo.openMenu(payload);
      };
    } else {
      sendBtn.classList.add('hidden');
      sendBtn.onclick = null;
    }
  }

  function showViewerDrawer(isStandalone) {
    wireViewerSendTo(null);
    const drawer = $('ex-viewer-drawer');
    if (drawer) {
      drawer.classList.remove('hidden');
    }
    const goBtn = $('ex-viewer-go-explorer');
    if (goBtn) goBtn.classList.toggle('hidden', !isStandalone);
  }

  function showThisPC(recordHistory) {
    hideViewerDrawer();
    st.virtualMode = 'thispc';
    st.root = '';
    st.dir = '';
    st.selected.clear();
    st.focusedEntry = null;
    st.activeFile = null;
    st.mode = 'files';
    renderCurrentMode();
    if (recordHistory !== false) pushHistory({ virtualMode: 'thispc', root: '', dir: '' });
    renderThisPC();
  }

  function showRecent(recordHistory) {
    hideViewerDrawer();
    st.virtualMode = 'recent';
    st.selected.clear();
    st.focusedEntry = null;
    st.mode = 'files';
    renderCurrentMode();
    if (recordHistory !== false) pushHistory({ virtualMode: 'recent', root: '', dir: '' });
    renderRecent();
  }

  function renderThisPC() {
    const s = shell();
    const userRoots = (s && s.getUserRoots ? s.getUserRoots() : []);
    const drives = (s && s.getDrives ? s.getDrives() : []);
    const locs = (s && s.getLocations ? s.getLocations() : []);
    const q = ($('ex-search-input') && $('ex-search-input').value || '').trim().toLowerCase();

    const seen = new Set();
    const mapLoc = (l, defaultKind) => ({
      name: l.name,
      relPath: l.id,
      absPath: l.path,
      isDir: true,
      tone: l.tone || 'blue',
      emoji: l.emoji || '📁',
      entries: l.entries,
      files: l.files,
      date: 'Hoy',
      kind: l.kind || defaultKind,
      _isLocation: true
    });
    const combined = [];
    const pushUnique = (arr, kind) => {
      arr.forEach((l) => {
        if (!l || !l.path) return;
        const key = String(l.path).toLowerCase().replace(/[\\/]+$/, '') || '/';
        if (seen.has(key)) return;
        seen.add(key);
        combined.push(mapLoc(l, kind));
      });
    };
    pushUnique(userRoots, 'home');
    pushUnique(drives, 'drive');
    pushUnique(locs, 'known');

    let items = combined;
    if (q) items = items.filter((x) => x.name.toLowerCase().includes(q) || String(x.absPath || '').toLowerCase().includes(q));
    if (st.desc) items = items.slice().reverse();

    st.entries = items;
    st.total = items.length;
    st.hasMore = false;

    const crumbs = $('ex-breadcrumbs');
    if (crumbs) crumbs.innerHTML = '<span class="crumb current">Esta PC</span>';
    if ($('ex-search-input')) $('ex-search-input').placeholder = 'Buscar discos o carpetas en Esta PC…';
    if ($('suiso-page-title')) $('suiso-page-title').textContent = 'Esta PC';
    if ($('suiso-page-sub')) $('suiso-page-sub').textContent = 'Tus unidades de disco y carpetas de usuario, accesibles para moverte libremente.';
    if ($('suiso-page-meta')) $('suiso-page-meta').textContent = '🔒 Privado · ' + items.length + (items.length === 1 ? ' ubicación' : ' ubicaciones');
    if ($('suiso-pane-title')) $('suiso-pane-title').textContent = 'Discos y carpetas del equipo';
    if ($('titleCaption')) $('titleCaption').textContent = '— Archivos · Esta PC';
    if ($('statusLeft')) $('statusLeft').textContent = drives.length + ' disco(s) y ' + locs.length + ' carpetas estándar · privado por defecto';
    if ($('statusRight')) $('statusRight').textContent = 'Tocá cualquier disco o carpeta para explorar';

    const totalFiles = locs.reduce((n, l) => n + (l.files || 0), 0);
    if ($('suiso-m-folders')) $('suiso-m-folders').textContent = String(items.length);
    if ($('suiso-m-files')) $('suiso-m-files').textContent = totalFiles.toLocaleString('es-AR');
    if ($('suiso-mobile-space-summary')) {
      $('suiso-mobile-space-summary').textContent = drives.length + ' discos · ' + locs.length + ' carpetas · privado';
    }
    const mobileInfo = $('suiso-mobile-space-info');
    if (mobileInfo) mobileInfo.classList.remove('hidden');

    renderEntries();
    renderDetailPane();
    syncNavButtons();
    if (shell() && shell().syncSidebarLocation) shell().syncSidebarLocation('root');
  }

  function renderRecent() {
    const q = ($('ex-search-input') && $('ex-search-input').value || '').trim().toLowerCase();
    let items = st.recentFiles.slice();
    if (q) items = items.filter((x) => x.name.toLowerCase().includes(q));
    st.entries = items;
    st.total = items.length;
    st.hasMore = false;

    const crumbs = $('ex-breadcrumbs');
    if (crumbs) crumbs.innerHTML = '<span class="crumb current">Recientes</span>';
    if ($('ex-search-input')) $('ex-search-input').placeholder = 'Buscar en Recientes…';
    if ($('suiso-page-title')) $('suiso-page-title').textContent = 'Recientes';
    if ($('suiso-page-sub')) $('suiso-page-sub').textContent = 'Los archivos que abriste hace poco en esta sesión.';
    if ($('suiso-page-meta')) $('suiso-page-meta').textContent = items.length + (items.length === 1 ? ' archivo' : ' archivos');
    if ($('suiso-pane-title')) $('suiso-pane-title').textContent = 'Archivos recientes';
    if ($('titleCaption')) $('titleCaption').textContent = '— Recientes';
    if ($('statusLeft')) $('statusLeft').textContent = items.length + ' archivo(s) recientes';
    if ($('statusRight')) $('statusRight').textContent = 'Tus archivos originales no se modifican';
    const mobileInfo = $('suiso-mobile-space-info');
    if (mobileInfo) mobileInfo.classList.add('hidden');

    renderEntries();
    renderDetailPane();
    syncNavButtons();
    if (shell() && shell().syncSidebarLocation) shell().syncSidebarLocation('recent');
  }

  async function openFolder(rootPath, recordHistory, opts) {
    const cleaned = (rootPath || '').trim().replace(/^["']|["']$/g, '');
    if (!cleaned) return;
    hideViewerDrawer();
    const keepExact = !!(opts && opts.keepExactRoot);
    const parts = keepExact ? { root: cleaned, dir: '' } : decomposeDiskPath(cleaned);

    st.virtualMode = 'folder';
    st.root = parts.root || cleaned;
    st.dir = parts.dir || '';
    st.selected.clear();
    st.focusedEntry = null;
    st.activeFile = null;
    saveLS(STORAGE_LAST_ROOT, cleaned);
    const inp = $('ex-root-input');
    if (inp) inp.value = cleaned;

    const mobileInfo = $('suiso-mobile-space-info');
    if (mobileInfo) mobileInfo.classList.add('hidden');

    const ok = await loadCurrentDir(false, true);
    if (!ok && parts.dir) {
      // Respaldo si el disco padre tiene permisos restringidos: abrir la carpeta exacta como raíz.
      st.root = cleaned;
      st.dir = '';
      await loadCurrentDir(false, false);
    }
    if (recordHistory === 'replace') {
      st.history = [{ virtualMode: 'folder', root: st.root, dir: st.dir }];
      st.historyIdx = 0;
      syncNavButtons();
    } else if (recordHistory !== false) {
      pushHistory({ virtualMode: 'folder', root: st.root, dir: st.dir });
    }
    if (st.mode !== 'files') renderCurrentMode();
    if (!(opts && opts.silentActivity)) {
      logActivity('Abriste la carpeta “' + (cleaned.split(/[\\/]/).filter(Boolean).pop() || cleaned) + '”', 'Archivos');
    }
    if (shell() && shell().syncSidebarPath) shell().syncSidebarPath(currentFolderPath());
  }

  function navigateToDir(relDir) {
    hideViewerDrawer();
    st.dir = relDir || '';
    st.selected.clear();
    st.focusedEntry = null;
    pushHistory({ virtualMode: 'folder', root: st.root, dir: st.dir });
    loadCurrentDir(false);
    if (shell() && shell().syncSidebarPath) shell().syncSidebarPath(currentFolderPath());
  }

  async function goHistory(delta) {
    const idx = st.historyIdx + delta;
    if (idx < 0 || idx >= st.history.length) return;
    st.historyIdx = idx;
    const snap = st.history[idx];
    if (snap.virtualMode === 'thispc') {
      showThisPC(false);
    } else if (snap.virtualMode === 'recent') {
      showRecent(false);
    } else {
      st.virtualMode = 'folder';
      st.root = snap.root;
      st.dir = snap.dir;
      st.selected.clear();
      st.focusedEntry = null;
      if ($('ex-root-input')) $('ex-root-input').value = currentFolderPath();
      await loadCurrentDir(false);
      if (shell() && shell().syncSidebarPath) shell().syncSidebarPath(currentFolderPath());
    }
    syncNavButtons();
  }

  async function goUp() {
    if (st.virtualMode !== 'folder') return;
    if (!st.dir) {
      showThisPC(true);
      return;
    }
    const parts = st.dir.split('/').filter(Boolean);
    parts.pop();
    navigateToDir(parts.join('/'));
  }

  async function loadCurrentDir(append, silentOnError) {
    if (!st.root) {
      renderThisPC();
      return true;
    }
    const seq = ++st.listSeq;
    try {
      const res = await adapter().list(st.root, {
        dir: st.dir,
        sortBy: st.sortBy,
        desc: st.desc,
        offset: append ? st.offset : 0,
        limit: 200
      });
      if (seq !== st.listSeq) return true;
      let entries = res.entries || [];
      if (!uiSettings().showHidden) {
        entries = entries.filter((e) => !isSystemNoise(e.name));
      }
      if (append) st.entries = st.entries.concat(entries);
      else st.entries = entries;
      st.total = uiSettings().showHidden ? (res.total || st.entries.length) : st.entries.length;
      st.offset = st.entries.length;
      st.hasMore = !!res.hasMore;

      const folderLabel = st.dir
        ? st.dir.split('/').pop()
        : (res.rootName || st.root.split(/[\\/]/).filter(Boolean).pop() || st.root);
      const fullPath = currentFolderPath();

      renderBreadcrumbs(res.breadcrumbs || []);
      if ($('ex-search-input')) $('ex-search-input').placeholder = 'Buscar en ' + folderLabel + '…';
      if ($('suiso-page-title')) $('suiso-page-title').textContent = folderLabel;
      if ($('suiso-page-sub')) $('suiso-page-sub').textContent = fullPath + ' · Usá ↑ o la ruta superior para moverte por tu disco.';
      if ($('suiso-page-meta')) $('suiso-page-meta').textContent = '🔒 Privado · ' + st.total + (st.total === 1 ? ' elemento' : ' elementos');
      if ($('suiso-pane-title')) $('suiso-pane-title').textContent = 'Elementos';
      if ($('titleCaption')) $('titleCaption').textContent = '— Archivos · ' + folderLabel;
      if ($('statusLeft')) $('statusLeft').textContent = st.total + ' elementos en ' + folderLabel + ' · privado por defecto';
      if ($('statusRight')) $('statusRight').textContent = 'Tus archivos originales no se modifican';

      renderEntries();
      renderDetailPane();
      syncNavButtons();
      syncActiveRoomPresenter(st.dir, st.activeFile ? st.activeFile.relPath : '', '');
      return true;
    } catch (err) {
      if (!silentOnError) toast('Error abriendo carpeta: ' + err.message);
      return false;
    }
  }

  async function runSearch() {
    if (st.virtualMode === 'thispc') { renderThisPC(); return; }
    if (st.virtualMode === 'recent') { renderRecent(); return; }
    if (!st.root) { toast('Elegí una carpeta primero.'); return; }
    const query = ($('ex-search-input').value || '').trim();
    const ext = ($('ex-ext-input') && $('ex-ext-input').value || '').trim();
    if (!query && !ext) {
      await loadCurrentDir(false);
      return;
    }
    try {
      const res = await adapter().search(st.root, {
        dir: st.dir,
        query,
        ext,
        sortBy: st.sortBy,
        desc: st.desc,
        limit: 300
      });
      st.entries = res.entries || [];
      st.total = res.total || 0;
      st.hasMore = !!res.hasMore;
      if ($('suiso-pane-title')) $('suiso-pane-title').textContent = 'Resultados de búsqueda (' + st.total + ')';
      renderEntries('Resultados de búsqueda (' + st.total + ')');
      renderDetailPane();
    } catch (err) {
      toast('Error buscando: ' + err.message);
    }
  }

  function renderBreadcrumbs(crumbs) {
    const box = $('ex-breadcrumbs');
    if (!box) return;
    box.textContent = '';

    const rootBtn = document.createElement('button');
    rootBtn.type = 'button';
    rootBtn.className = 'crumb';
    rootBtn.textContent = 'Esta PC';
    rootBtn.onclick = () => showThisPC(true);
    box.appendChild(rootBtn);

    crumbs.forEach((c, idx) => {
      const sep = document.createElement('span');
      sep.textContent = '›';
      sep.className = 'crumb-sep';
      box.appendChild(sep);

      const isLast = idx === crumbs.length - 1;
      if (isLast) {
        const span = document.createElement('span');
        span.className = 'crumb current';
        span.textContent = c.name;
        box.appendChild(span);
      } else {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'crumb';
        btn.textContent = c.name;
        btn.onclick = () => navigateToDir(c.relPath);
        box.appendChild(btn);
      }
    });
    box.scrollLeft = box.scrollWidth;
  }

  function renderEntries(customHeader) {
    const list = $('ex-file-list');
    const meta = $('ex-list-meta');
    const loadWrap = $('ex-load-more-wrap');
    const loadBtn = $('ex-btn-load-more');
    if (!list) return;
    list.textContent = '';
    list.className = st.viewMode === 'grid' ? 'grid-view' : 'file-list';
    if (meta) {
      meta.textContent = customHeader || (st.total + ' elemento(s)');
    }
    if (loadWrap) loadWrap.classList.toggle('hidden', !st.hasMore);
    if (loadBtn) loadBtn.classList.toggle('hidden', !st.hasMore);

    if (!st.entries.length) {
      const empty = document.createElement('div');
      empty.className = 'empty-state';
      const ico = document.createElement('div');
      ico.className = 'empty-ico';
      ico.textContent = st.virtualMode === 'recent' ? '◷' : '📂';
      const stg = document.createElement('strong');
      stg.textContent = st.virtualMode === 'recent'
        ? 'Todavía no abriste archivos'
        : (st.root ? 'Esta carpeta está vacía o no hubo coincidencias' : 'No se encontraron ubicaciones estándar');
      const hint = document.createElement('span');
      hint.textContent = st.virtualMode === 'recent'
        ? 'Los archivos que abras desde el explorador aparecerán acá.'
        : 'Tocá «＋ Importar carpeta» arriba para abrir cualquier carpeta de tu computadora.';
      empty.append(ico, stg, hint);
      list.appendChild(empty);
      return;
    }

    const isMobile = () => global.matchMedia && global.matchMedia('(max-width:650px)').matches;
    const isRealFolder = st.virtualMode === 'folder';

    function buildItem(entry) {
      const isFolder = !!entry.isDir;
      const isSel = (st.focusedEntry && st.focusedEntry.relPath === entry.relPath && st.focusedEntry.absPath === entry.absPath) ||
        (st.activeFile && st.activeFile.relPath === entry.relPath);

      const el = document.createElement('div');
      el.setAttribute('role', 'button');
      el.tabIndex = 0;
      el.setAttribute('aria-pressed', String(!!isSel));

      const iconNode = isFolder ? buildFolderNode(entry, true) : buildFileChip(entry);
      const subText = isFolder
        ? (entry._isLocation && typeof entry.entries === 'number'
            ? ((entry.kind === 'drive' ? 'Unidad' : entry.kind === 'home' ? 'Carpeta de usuario' : 'Carpeta') + ' · ' + entry.entries + ' elementos')
            : 'Carpeta')
        : (extBadge(entry) + ' · ' + fmtSize(entry.size || 0));

      if (st.viewMode === 'grid') {
        el.className = 'grid-card' + (isSel ? ' selected' : '');
        if (isRealFolder) {
          const cb = document.createElement('input');
          cb.type = 'checkbox';
          cb.className = 'file-check';
          cb.checked = st.selected.has(entry.relPath);
          cb.onclick = (ev) => {
            ev.stopPropagation();
            if (cb.checked) st.selected.add(entry.relPath); else st.selected.delete(entry.relPath);
          };
          el.appendChild(cb);
        }
        const b = document.createElement('b');
        b.textContent = displayName(entry);
        const sm = document.createElement('small');
        sm.textContent = subText;
        const gh = document.createElement('span');
        gh.className = 'grid-hint';
        gh.textContent = isFolder ? 'Tocá el nombre para abrir' : 'Tocá para abrir';
        el.append(iconNode, b, sm, gh);
      } else {
        el.className = 'file-row' + (isRealFolder ? ' with-check' : '') + (isSel ? ' selected' : '');
        if (isRealFolder) {
          const cb = document.createElement('input');
          cb.type = 'checkbox';
          cb.className = 'file-check';
          cb.checked = st.selected.has(entry.relPath);
          cb.onclick = (ev) => {
            ev.stopPropagation();
            if (cb.checked) st.selected.add(entry.relPath); else st.selected.delete(entry.relPath);
            if ($('statusLeft')) $('statusLeft').textContent = st.total + ' elementos · ' + st.selected.size + ' seleccionado(s)';
          };
          el.appendChild(cb);
        }
        const body = document.createElement('span');
        const nm = document.createElement('span');
        nm.className = 'file-name';
        nm.textContent = displayName(entry);
        nm.title = entry.absPath || entry.relPath;
        const sb = document.createElement('span');
        sb.className = 'file-sub';
        sb.textContent = subText;
        body.append(nm, sb);
        if (isFolder) {
          const mh = document.createElement('span');
          mh.className = 'mobile-open-hint';
          mh.textContent = 'Tocá el nombre para abrir';
          body.appendChild(mh);
        }
        const rightMeta = document.createElement('span');
        rightMeta.className = 'file-meta';
        const dB = document.createElement('b');
        dB.textContent = entry.date || fmtDate(entry.modTime);
        rightMeta.append(dB, document.createTextNode(isFolder ? 'Carpeta' : extBadge(entry)));

        const arrow = document.createElement('span');
        arrow.className = 'row-arrow';
        arrow.textContent = '›';
        el.append(iconNode, body, rightMeta, arrow);
      }

      const openThis = () => {
        if (isFolder) {
          if (entry._isLocation && entry.absPath) openFolder(entry.absPath);
          else navigateToDir(entry.relPath);
        } else {
          openFile(entry);
        }
      };

      el.onclick = () => {
        st.focusedEntry = entry;
        if (isMobile()) {
          openThis();
        } else {
          renderEntries();
          renderDetailPane();
        }
      };
      el.ondblclick = () => openThis();
      el.onkeydown = (ev) => {
        if (ev.key === 'Enter' || ev.key === ' ') {
          ev.preventDefault();
          openThis();
        }
      };
      return el;
    }

    // Virtualización DOM para carpetas con 150..10.000+ elementos
    if (st.viewMode === 'list' && st.entries.length > 150 && global.FischglasCore && global.FischglasCore.computeVisibleWindow) {
      const renderSlice = () => {
        const win = global.FischglasCore.computeVisibleWindow(st.entries.length, list.scrollTop, 67, list.clientHeight || 520, 8);
        list.textContent = '';
        if (win.padTop > 0) {
          const topPad = document.createElement('div');
          topPad.style.height = win.padTop + 'px';
          list.appendChild(topPad);
        }
        for (let i = win.start; i < win.end; i++) list.appendChild(buildItem(st.entries[i]));
        if (win.padBottom > 0) {
          const botPad = document.createElement('div');
          botPad.style.height = win.padBottom + 'px';
          list.appendChild(botPad);
        }
      };
      list.onscroll = renderSlice;
      renderSlice();
      return;
    }

    list.onscroll = null;
    st.entries.forEach((e) => list.appendChild(buildItem(e)));
  }

  function renderDetailPane() {
    const pane = $('suiso-detail-pane');
    if (!pane) return;
    pane.textContent = '';

    const item = st.focusedEntry;
    if (!item && st.virtualMode === 'thispc') {
      const locs = (shell() && shell().getLocations ? shell().getLocations() : []);
      const totalFiles = locs.reduce((n, l) => n + (l.files || 0), 0);
      pane.innerHTML =
        '<div class="space-overview">' +
          '<img class="space-logo" src="/icon-256.png" width="68" height="68" alt="Suisō">' +
          '<h2>Tu espacio</h2>' +
          '<div class="detail-subtitle">Todo empieza por tus carpetas.</div>' +
          '<div class="space-metrics">' +
            '<div><b>' + locs.length + '</b><span>Carpetas principales</span></div>' +
            '<div><b>' + totalFiles.toLocaleString('es-AR') + '</b><span>Archivos</span></div>' +
          '</div>' +
          '<div class="space-privacy"><span>🔒</span><div><b>Privado por defecto</b><small>Nada se comparte sin tu confirmación.</small></div></div>' +
          '<div class="detail-tip">Elegí una carpeta. Su ícono <b>•••</b> abre las opciones; su nombre te lleva adentro.</div>' +
          '<div class="detail-actions"><button id="suiso-detail-import" class="btn primary" type="button">＋ Importar carpeta</button></div>' +
        '</div>';
      const imp = $('suiso-detail-import');
      if (imp) imp.onclick = () => $('ex-btn-pick').click();
      return;
    }

    if (!item && st.virtualMode === 'recent') {
      pane.innerHTML =
        '<div class="detail-preview"><span class="folder-icon orange"><span class="emoji">◷</span></span></div>' +
        '<h2>Recientes</h2>' +
        '<div class="detail-subtitle">Elegí un archivo para abrirlo en el visor.</div>' +
        '<div class="detail-tip">Tus archivos permanecen privados mientras no los prepares para compartir.</div>';
      return;
    }

    const target = item || {
      name: (st.dir ? st.dir.split('/').pop() : (st.root.split(/[\\/]/).filter(Boolean).pop() || 'Carpeta')),
      isDir: true,
      absPath: st.dir ? fullPathOf({ relPath: st.dir }) : st.root,
      relPath: st.dir,
      tone: 'blue',
      emoji: '📁',
      entries: st.total
    };

    const preview = document.createElement('div');
    preview.className = 'detail-preview';
    preview.appendChild(target.isDir ? buildFolderNode(target, false) : buildFileChip(target));

    const h2 = document.createElement('h2');
    h2.textContent = target.name;
    const sub = document.createElement('div');
    sub.className = 'detail-subtitle';
    sub.textContent = target.isDir
      ? (typeof target.entries === 'number' ? (target.entries + ' elementos') : 'Carpeta local')
      : (extBadge(target) + ' · ' + fmtSize(target.size || 0));

    const div = document.createElement('div');
    div.className = 'detail-divider';

    const facts = document.createElement('div');
    if (target.isDir) {
      facts.innerHTML =
        '<div class="detail-fact"><span class="status-dot"></span>Carpeta privada (solo lectura)</div>' +
        '<div class="detail-fact">◷ ' + (target.date || fmtDate(target.modTime)) + '</div>' +
        '<div class="suggestion"><b>Lista para explorar o publicar</b>Abrila con 21 visores integrados o preparala con cualquiera de los 20 diseños sin IA.</div>';
    } else {
      const viewerMod = global.FischglasViewers ? global.FischglasViewers.findForEntry(target) : null;
      facts.innerHTML =
        '<div class="detail-fact"><span class="status-dot"></span>Archivo de esta carpeta</div>' +
        '<div class="detail-fact">◫ ' + fmtSize(target.size || 0) + '</div>' +
        '<div class="detail-fact">Visor: ' + (viewerMod ? viewerMod.nombre : (target.category || 'archivo')) + '</div>';
    }

    const actions = document.createElement('div');
    actions.className = 'detail-actions';

    const btnOpen = document.createElement('button');
    btnOpen.type = 'button';
    btnOpen.className = 'btn primary';
    btnOpen.textContent = target.isDir ? '◉ Abrir carpeta' : '◉ Abrir en visor';
    btnOpen.onclick = () => {
      if (target.isDir) {
        if (target._isLocation && target.absPath) openFolder(target.absPath);
        else if (target.relPath && target.relPath !== st.dir) navigateToDir(target.relPath);
        else loadCurrentDir(false);
      } else {
        openFile(target);
      }
    };
    actions.appendChild(btnOpen);

    if (target.isDir) {
      const absTarget = fullPathOf(target);
      if (!isWholeDrivePath(absTarget)) {
        const btnPub = document.createElement('button');
        btnPub.type = 'button';
        btnPub.className = 'btn success';
        btnPub.textContent = '▶ Preparar para publicar';
        btnPub.onclick = () => {
          if (typeof global.__FG_PUBLISH_FOLDER__ === 'function') global.__FG_PUBLISH_FOLDER__(absTarget);
        };
        const btnShare = document.createElement('button');
        btnShare.type = 'button';
        btnShare.className = 'btn';
        btnShare.textContent = '🔗 Compartir sala (QR)';
        btnShare.onclick = async () => {
          await openFolder(absTarget);
          st.mode = 'share';
          renderCurrentMode();
        };
        actions.append(btnPub, btnShare);
      }
      const btnDesigns = document.createElement('button');
      btnDesigns.type = 'button';
      btnDesigns.className = 'btn';
      btnDesigns.textContent = '✧ Ver 20 diseños';
      btnDesigns.onclick = () => {
        if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('designs');
      };
      actions.append(btnDesigns);
    } else if (global.SuisoSendTo && typeof global.SuisoSendTo.openMenu === 'function' && (target._root || st.root)) {
      const targetRoot = target._root || st.root;
      const btnSendTo = document.createElement('button');
      btnSendTo.type = 'button';
      btnSendTo.className = 'btn';
      btnSendTo.textContent = '↗ Enviar a…';
      btnSendTo.onclick = () => {
        global.SuisoSendTo.openMenu({
          root: targetRoot,
          relPath: target.relPath,
          name: target.name,
          mime: target.mime || '',
          source: 'explorer'
        });
      };
      actions.appendChild(btnSendTo);

      if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
        const extLow = String(target.ext || (String(target.name || '').match(/\.[^.]+$/) || [''])[0] || '').toLowerCase();
        const catLow = String(target.category || '').toLowerCase();
        let quickSuite = null;
        if (catLow === 'image' || extLow === '.pdf') quickSuite = ['ocr-studio', '🔎 OCR Studio'];
        else if (catLow === 'audio') quickSuite = ['audio-studio', '🎵 Audio Studio'];
        else if (catLow === 'video') quickSuite = ['media-studio', '🎬 Media Studio'];
        else if (extLow === '.mmd' || extLow === '.mermaid' || extLow === '.excalidraw') quickSuite = ['diagram-studio', '📐 Diagram Studio'];
        else if (catLow === 'text' || catLow === 'markdown' || catLow === 'data' || catLow === 'web' || ['.js', '.ts', '.go', '.py', '.html', '.css', '.json', '.md', '.sql', '.xml', '.cpp', '.txt'].includes(extLow)) {
          quickSuite = ['code-studio', '💻 CodeMirror 6'];
        } else if (['.pub', '.doc', '.ppt', '.odt', '.odp'].includes(extLow)) {
          quickSuite = ['office-wasm', '📄 Office WASM'];
        }
        if (quickSuite) {
          const btnPack = document.createElement('button');
          btnPack.type = 'button';
          btnPack.className = 'btn';
          btnPack.setAttribute('data-pack-launch', quickSuite[0]);
          btnPack.textContent = quickSuite[1];
          btnPack.onclick = () => global.SuisoPacksUI.openSuiteOverlay(quickSuite[0], {
            root: targetRoot,
            relPath: target.relPath,
            inputRel: target.relPath,
            fileName: target.name,
            fileUrl: adapter().fileURL(targetRoot, target.relPath, false),
            adapter: adapter(),
            onRefresh: () => loadCurrentDir(false),
            toast
          });
          actions.appendChild(btnPack);
        }
      }
    }

    const tip = document.createElement('div');
    tip.className = 'detail-tip';
    tip.textContent = target.isDir
      ? 'Nada se comparte ni modifica hasta que vos lo confirmes explícitamente.'
      : 'Tus archivos originales no se mueven ni alteran al abrir el visor.';

    pane.append(preview, h2, sub, div, facts, actions, tip);
  }

  async function openFile(entry) {
    if (!uiSettings().autoPreview) {
      toast('La vista previa al abrir archivos está desactivada en Ajustes.');
      return;
    }
    if (st.activeViewerHandle && typeof st.activeViewerHandle.cerrar === 'function') {
      try { st.activeViewerHandle.cerrar(); } catch {}
      st.activeViewerHandle = null;
    }
    const useRoot = entry._root || st.root;
    st.activeFile = entry;
    st.focusedEntry = entry;
    st.recentFiles = [Object.assign({}, entry, { _root: useRoot })]
      .concat(st.recentFiles.filter((x) => !(x.relPath === entry.relPath && x._root === useRoot)))
      .slice(0, 20);
    renderEntries();
    renderDetailPane();
    showViewerDrawer();

    const title = $('ex-viewer-title');
    const sub = $('ex-viewer-sub');
    const body = $('ex-viewer-body');
    const mod = global.FischglasViewers.findForEntry(entry);

    if (title) title.textContent = entry.name;
    if (sub) sub.textContent = entry.relPath + ' · ' + fmtSize(entry.size) + ' · Visor: ' + mod.nombre;
    if (!body) return;
    body.textContent = '';

    const archivo = Object.assign({}, entry, {
      url: adapter().fileURL(useRoot, entry.relPath, false)
    });
    wireViewerSendTo({
      root: useRoot,
      relPath: entry.relPath,
      name: entry.name,
      mime: entry.mime || '',
      source: 'viewer'
    });
    const contexto = {
      root: useRoot,
      adapter: adapter(),
      puedeGuardar: !!entry.editable,
      notificar: toast,
      onRefresh: () => loadCurrentDir(false),
      onPlayAudio: (a) => startMusicFromEntry(a),
      informarPosicion: (pos) => syncActiveRoomPresenter(st.dir, entry.relPath, pos)
    };
    try {
      st.activeViewerHandle = await mod.abrir(body, archivo, contexto);
      syncActiveRoomPresenter(st.dir, entry.relPath, '');
      logActivity('Abriste “' + entry.name + '” (' + mod.nombre + ')', 'Archivos');
    } catch (err) {
      body.textContent = 'No se pudo abrir el archivo: ' + err.message;
    }
  }

  // ---- Operaciones sobre archivos (H1-04, H1-05, H2-06, H7-07) ----

  async function askPrompt(title, msg, defVal, ph) {
    if (shell() && typeof shell().promptDialog === 'function') {
      return shell().promptDialog(title, msg, defVal, ph);
    }
    return global.prompt(msg || title, defVal || '');
  }

  async function askConfirm(title, msg, okLbl, danger) {
    if (shell() && typeof shell().confirmDialog === 'function') {
      return shell().confirmDialog(title, msg, okLbl, danger);
    }
    return global.confirm(msg || title);
  }

  async function actionNewFolder() {
    if (!st.root) {
      toast('Primero entrá a una carpeta (o importá una) para crear subcarpetas reales.');
      return;
    }
    const name = await askPrompt('Nueva carpeta', 'Escribí el nombre de la nueva subcarpeta:', 'Nueva carpeta', 'Nombre de carpeta');
    if (!name || !name.trim()) return;
    const rel = st.dir ? st.dir + '/' + name.trim() : name.trim();
    try {
      await adapter().mkdir(st.root, rel);
      toast('Carpeta creada: ' + rel);
      logActivity('Creaste la carpeta “' + name.trim() + '”', 'Archivos');
      await loadCurrentDir(false);
    } catch (err) { toast(err.message); }
  }

  function singleTarget() {
    if (st.selected.size === 1) return Array.from(st.selected)[0];
    if (st.focusedEntry && !st.focusedEntry._isLocation) return st.focusedEntry.relPath;
    if (st.activeFile) return st.activeFile.relPath;
    toast('Seleccioná un archivo o carpeta primero.');
    return '';
  }

  async function actionRename() {
    if (!st.root) { toast('Abrí una carpeta primero.'); return; }
    const src = singleTarget();
    if (!src) return;
    const curName = src.split('/').pop();
    const next = await askPrompt('Renombrar', 'Nuevo nombre para “' + curName + '”:', curName);
    if (!next || !next.trim() || next.trim() === curName) return;
    try {
      await adapter().rename(st.root, src, next.trim(), false);
      toast('Renombrado a ' + next.trim());
      logActivity('Renombraste “' + curName + '” → “' + next.trim() + '”', 'Archivos');
      await loadCurrentDir(false);
    } catch (err) {
      if (err.status === 409 && await askConfirm('Archivo existente', 'Ya existe “' + next.trim() + '”. ¿Querés reemplazarlo? (Se guarda respaldo previo en historial)', 'Reemplazar', true)) {
        await adapter().rename(st.root, src, next.trim(), true);
        toast('Renombrado con respaldo.');
        await loadCurrentDir(false);
      } else {
        toast(err.message);
      }
    }
  }

  async function actionCopyOrMove(isMove) {
    if (!st.root) { toast('Abrí una carpeta primero.'); return; }
    const src = singleTarget();
    if (!src) return;
    const label = isMove ? 'Mover' : 'Copiar';
    const dst = await askPrompt(label + ' archivo', label + ' “' + src + '” hacia la ruta relativa:', isMove ? src : src.replace(/(\.[^/.]+)?$/, '-copia$1'));
    if (!dst || !dst.trim() || dst.trim() === src) return;
    const fn = isMove ? adapter().move.bind(adapter()) : adapter().copy.bind(adapter());
    try {
      await fn(st.root, src, dst.trim(), false);
      toast(label + ' completado: ' + dst.trim());
      logActivity(label + ': ' + dst.trim(), 'Archivos');
      await loadCurrentDir(false);
    } catch (err) {
      if (err.status === 409 && await askConfirm('Destino existente', 'Ya existe “' + dst.trim() + '”. ¿Sobrescribir guardando respaldo en historial?', 'Sobrescribir', true)) {
        await fn(st.root, src, dst.trim(), true);
        toast(label + ' completado con respaldo.');
        await loadCurrentDir(false);
      } else {
        toast(err.message);
      }
    }
  }

  async function actionTrashSelected() {
    if (!st.root) { toast('Abrí una carpeta primero.'); return; }
    const targets = st.selected.size
      ? Array.from(st.selected)
      : (st.focusedEntry && !st.focusedEntry._isLocation ? [st.focusedEntry.relPath] : (st.activeFile ? [st.activeFile.relPath] : []));
    if (!targets.length) { toast('Seleccioná al menos un elemento.'); return; }
    if (!await askConfirm('Enviar a la papelera', '¿Enviar ' + targets.length + ' elemento(s) a la papelera recuperable?', 'Enviar a papelera', true)) return;
    for (const rel of targets) {
      try { await adapter().trash(st.root, rel); } catch (err) { toast(err.message); }
    }
    st.selected.clear();
    st.focusedEntry = null;
    st.activeFile = null;
    toast('Enviado a la papelera (podés restaurarlo cuando quieras).');
    logActivity('Enviaste ' + targets.length + ' elemento(s) a la papelera', 'Archivos');
    await loadCurrentDir(false);
  }

  async function actionShowTrash() {
    if (!st.root) { toast('Abrí una carpeta primero.'); return; }
    showViewerDrawer();
    const body = $('ex-viewer-body');
    const title = $('ex-viewer-title');
    const sub = $('ex-viewer-sub');
    if (title) title.textContent = 'Papelera recuperable';
    if (sub) sub.textContent = 'Elementos borrados externamente sin crear archivos ocultos en tu carpeta.';
    body.textContent = 'Cargando papelera...';
    const out = await adapter().listTrash(st.root);
    const items = out.items || [];
    body.textContent = '';
    if (!items.length) {
      body.textContent = 'La papelera está vacía.';
      return;
    }
    items.forEach((it) => {
      const row = document.createElement('div');
      row.className = 'v-hist-row';
      const lbl = document.createElement('span');
      lbl.textContent = (it.isDir ? '📁 ' : '📄 ') + it.originalRelPath + ' · ' + it.deletedAt;
      const bRest = document.createElement('button');
      bRest.type = 'button'; bRest.className = 'btn success small'; bRest.textContent = 'Restaurar';
      bRest.onclick = async () => {
        try {
          await adapter().restoreTrash(st.root, it.id, false);
        } catch (e) {
          if (e.status === 409 && await askConfirm('Archivo existente', 'Ya existe un archivo en esa ruta. ¿Sobrescribir guardando respaldo?', 'Restaurar y reemplazar', true)) {
            await adapter().restoreTrash(st.root, it.id, true);
          } else { toast(e.message); return; }
        }
        toast('Restaurado: ' + it.originalRelPath);
        await loadCurrentDir(false);
        await actionShowTrash();
      };
      const bDel = document.createElement('button');
      bDel.type = 'button'; bDel.className = 'btn small danger'; bDel.textContent = 'Vaciar';
      bDel.onclick = async () => {
        if (!await askConfirm('Eliminar definitivamente', '¿Eliminar definitivamente “' + it.name + '” de la papelera?', 'Eliminar', true)) return;
        await adapter().purgeTrash(st.root, it.id);
        await actionShowTrash();
      };
      row.append(lbl, bRest, bDel);
      body.appendChild(row);
    });
  }

  async function actionCreateZip() {
    if (!st.root) { toast('Abrí una carpeta primero.'); return; }
    const targets = st.selected.size
      ? Array.from(st.selected)
      : (st.focusedEntry && !st.focusedEntry._isLocation ? [st.focusedEntry.relPath] : (st.activeFile ? [st.activeFile.relPath] : []));
    if (!targets.length) { toast('Seleccioná archivos o carpetas para comprimir.'); return; }
    const dest = await askPrompt('Crear archivo ZIP', 'Nombre del archivo ZIP a crear (ruta relativa):', (st.dir ? st.dir + '/' : '') + 'archivos.zip');
    if (!dest || !dest.trim()) return;
    try {
      const e = await adapter().archiveCreate(st.root, targets, dest.trim(), false);
      toast('ZIP creado: ' + e.relPath + ' (' + fmtSize(e.size) + ')');
      logActivity('Creaste el comprimido “' + e.relPath + '”', 'Archivos');
      await loadCurrentDir(false);
    } catch (err) { toast(err.message); }
  }

  async function actionCompareTwoFiles() {
    if (!st.root) { toast('Abrí una carpeta primero.'); return; }
    const targets = Array.from(st.selected);
    if (targets.length !== 2) {
      toast('Marcá la casilla de exactamente 2 archivos de texto para compararlos.');
      return;
    }
    showViewerDrawer();
    const body = $('ex-viewer-body');
    $('ex-viewer-title').textContent = 'Comparación: ' + targets[0] + ' ↔ ' + targets[1];
    $('ex-viewer-sub').textContent = 'Diferencias línea por línea';
    body.textContent = 'Calculando diferencias...';
    try {
      const res = await adapter().diffTexts({ root: st.root, pathA: targets[0], pathB: targets[1] });
      body.textContent = '';
      const pre = document.createElement('div');
      pre.className = 'v-diff-box';
      (res.lines || []).forEach((ln) => {
        const div = document.createElement('div');
        div.className = 'v-diff-' + ln.kind;
        div.textContent = (ln.kind === 'add' ? '+ ' : ln.kind === 'del' ? '- ' : '  ') + ln.text;
        pre.appendChild(div);
      });
      body.appendChild(pre);
    } catch (err) {
      body.textContent = err.message;
    }
  }

  function actionPublishOpenFolder() {
    const targetPath = (st.focusedEntry && st.focusedEntry.isDir) ? fullPathOf(st.focusedEntry) : currentFolderPath();
    if (!targetPath || isWholeDrivePath(targetPath)) {
      if (isWholeDrivePath(targetPath)) {
        toast('Abrí una carpeta específica dentro del disco antes de publicarla.');
        return;
      }
      if (typeof global.__FG_PUBLISH_FOLDER__ === 'function') global.__FG_PUBLISH_FOLDER__('');
      return;
    }
    if (typeof global.__FG_PUBLISH_FOLDER__ === 'function') {
      global.__FG_PUBLISH_FOLDER__(targetPath);
    }
  }

  function modes() { return global.FischglasExplorerModes || {}; }
  function syncActiveRoomPresenter(a, b, c) { if (modes().syncActiveRoomPresenter) modes().syncActiveRoomPresenter(a, b, c); }
  function startMusicFromEntry(e) { if (modes().startMusicFromEntry) modes().startMusicFromEntry(e); }
  function playMusicAt(i) { if (modes().playMusicAt) modes().playMusicAt(i); }
  function renderSharePanel() { if (modes().renderSharePanel) modes().renderSharePanel(); }
  function renderMusicMode() { if (modes().renderMusicMode) modes().renderMusicMode(); }
  function renderPhotosMode() { if (modes().renderPhotosMode) modes().renderPhotosMode(); }
  function renderCategoryShelf(c, t) { if (modes().renderCategoryShelf) modes().renderCategoryShelf(c, t); }
  function renderWhiteboard() { if (modes().renderWhiteboard) modes().renderWhiteboard(); }
  function renderModularBuilder() { if (modes().renderModularBuilder) modes().renderModularBuilder(); }

  function renderCurrentMode() {
    if (st.slideTimer) { clearInterval(st.slideTimer); st.slideTimer = null; }
    const panel = $('ex-mode-panel');
    if (!panel) return;
    document.querySelectorAll('[data-ex-mode]').forEach((b) => {
      b.classList.toggle('active', b.getAttribute('data-ex-mode') === st.mode);
    });
    if (st.mode === 'files') {
      panel.classList.add('hidden');
      panel.textContent = '';
      return;
    }
    panel.classList.remove('hidden');
    if (st.mode === 'share') { renderSharePanel(); return; }
    if (st.mode === 'board') { renderWhiteboard(); return; }
    if (st.mode === 'builder') { renderModularBuilder(); return; }
    if (st.mode === 'tools' && global.__SUISO_APP__) {
      st.mode = 'files';
      panel.classList.add('hidden');
      global.__SUISO_APP__.showScreen('tools');
      return;
    }
    if (st.mode === 'packs' && global.__SUISO_APP__) {
      st.mode = 'files';
      panel.classList.add('hidden');
      global.__SUISO_APP__.showScreen('packs');
      return;
    }
    if (!st.root) {
      panel.innerHTML = '<div class="info-note"><span>ℹ️</span><span>Abrí una carpeta de tu computadora para usar este modo.</span></div>';
      return;
    }
    if (st.mode === 'music') renderMusicMode();
    else if (st.mode === 'photos') renderPhotosMode();
    else if (st.mode === 'reader') renderCategoryShelf(['ebook', 'pdf', 'markdown', 'text'], 'Modo Lectura (EPUB, CBZ, PDF, Markdown)');
    else if (st.mode === 'video') renderCategoryShelf(['video'], 'Modo Video');
  }

  function setViewMode(mode) {
    st.viewMode = mode === 'grid' ? 'grid' : 'list';
    saveLS(STORAGE_VIEW, st.viewMode);
    syncViewSwitch();
    renderEntries();
  }

  let _inited = false;
  function init() {
    if (_inited) return;
    applyAppearance();
    const view = $('view-explorer');
    if (!view) return;
    _inited = true;

    if ($('ex-btn-pick')) {
      $('ex-btn-pick').onclick = async () => {
        try {
          const res = await adapter().pickFolder();
          if (res && res.folder) openFolder(res.folder);
        } catch (err) { toast(err.message); }
      };
    }
    if ($('ex-btn-open')) $('ex-btn-open').onclick = () => openFolder($('ex-root-input').value);
    if ($('ex-root-input')) $('ex-root-input').addEventListener('keydown', (ev) => { if (ev.key === 'Enter') openFolder(ev.target.value); });

    if ($('suiso-back-btn')) $('suiso-back-btn').onclick = () => goHistory(-1);
    if ($('suiso-forward-btn')) $('suiso-forward-btn').onclick = () => goHistory(1);
    if ($('suiso-up-btn')) $('suiso-up-btn').onclick = () => goUp();
    if ($('ex-viewer-close')) $('ex-viewer-close').onclick = hideViewerDrawer;
    if ($('ex-viewer-go-explorer')) $('ex-viewer-go-explorer').onclick = () => {
      const targetDir = st.standaloneDir || currentFolderPath();
      hideViewerDrawer();
      if (targetDir) openFolder(targetDir, true);
    };
    if ($('ex-viewer-fullscreen')) $('ex-viewer-fullscreen').onclick = () => {
      const overlay = $('ex-viewer-drawer');
      if (!overlay) return;
      if (document.fullscreenElement) {
        try { document.exitFullscreen(); } catch {}
      } else if (overlay.requestFullscreen) {
        overlay.requestFullscreen().catch(() => {});
      }
    };
    document.addEventListener('keydown', (ev) => {
      const overlay = $('ex-viewer-drawer');
      if (!overlay || overlay.classList.contains('hidden')) return;
      if (ev.key === 'Escape') {
        const tag = (ev.target && ev.target.tagName) ? ev.target.tagName.toLowerCase() : '';
        if (tag === 'input' || tag === 'textarea' || tag === 'select') return;
        ev.preventDefault();
        hideViewerDrawer();
      }
    });

    if ($('ex-btn-search')) $('ex-btn-search').onclick = runSearch;
    const syncSearchClear = () => {
      const box = $('suiso-searchbox');
      const inp = $('ex-search-input');
      if (box && inp) box.classList.toggle('has', !!inp.value);
    };
    if ($('ex-search-input')) {
      $('ex-search-input').addEventListener('keydown', (ev) => { if (ev.key === 'Enter') runSearch(); });
      $('ex-search-input').addEventListener('input', () => {
        syncSearchClear();
        if (st.virtualMode === 'thispc') renderThisPC();
        else if (st.virtualMode === 'recent') renderRecent();
        else if (!$('ex-search-input').value.trim()) loadCurrentDir(false);
      });
    }
    const clearSearchAction = () => {
      if ($('ex-search-input')) $('ex-search-input').value = '';
      if ($('ex-ext-input')) $('ex-ext-input').value = '';
      syncSearchClear();
      if (st.virtualMode === 'thispc') renderThisPC();
      else if (st.virtualMode === 'recent') renderRecent();
      else loadCurrentDir(false);
      if ($('ex-search-input')) $('ex-search-input').focus();
    };
    if ($('ex-search-clear')) $('ex-search-clear').onclick = clearSearchAction;
    if ($('ex-btn-clear-search')) $('ex-btn-clear-search').onclick = clearSearchAction;

    if ($('suiso-view-list')) $('suiso-view-list').onclick = () => setViewMode('list');
    if ($('suiso-view-grid')) $('suiso-view-grid').onclick = () => setViewMode('grid');
    if ($('ex-btn-view-mode')) $('ex-btn-view-mode').onclick = () => setViewMode(st.viewMode === 'grid' ? 'list' : 'grid');
    syncViewSwitch();

    if ($('ex-sort-select')) {
      $('ex-sort-select').onchange = (ev) => {
        st.sortBy = ev.target.value;
        if (st.virtualMode === 'thispc') renderThisPC();
        else if (st.virtualMode === 'folder') loadCurrentDir(false);
      };
    }
    if ($('ex-sort-dir')) {
      $('ex-sort-dir').onclick = () => {
        st.desc = !st.desc;
        $('ex-sort-dir').textContent = st.desc ? '↓' : '↑';
        if (st.virtualMode === 'thispc') renderThisPC();
        else if (st.virtualMode === 'folder') loadCurrentDir(false);
      };
    }
    if ($('ex-btn-load-more')) $('ex-btn-load-more').onclick = () => loadCurrentDir(true);

    if ($('ex-btn-mkdir')) $('ex-btn-mkdir').onclick = actionNewFolder;
    if ($('ex-btn-rename')) $('ex-btn-rename').onclick = actionRename;
    if ($('ex-btn-copy')) $('ex-btn-copy').onclick = () => actionCopyOrMove(false);
    if ($('ex-btn-move')) $('ex-btn-move').onclick = () => actionCopyOrMove(true);
    if ($('ex-btn-trash')) $('ex-btn-trash').onclick = actionTrashSelected;
    if ($('ex-btn-open-trash')) $('ex-btn-open-trash').onclick = actionShowTrash;
    if ($('ex-btn-zip')) $('ex-btn-zip').onclick = actionCreateZip;
    if ($('ex-btn-diff')) $('ex-btn-diff').onclick = actionCompareTwoFiles;
    if ($('ex-btn-publish')) $('ex-btn-publish').onclick = actionPublishOpenFolder;

    document.querySelectorAll('[data-ex-mode]').forEach((b) => {
      b.onclick = () => { st.mode = b.getAttribute('data-ex-mode'); renderCurrentMode(); };
    });

    if ($('ex-theme-select')) $('ex-theme-select').onchange = (ev) => { saveLS(STORAGE_THEME, ev.target.value); applyAppearance(); };
    if ($('ex-density-select')) $('ex-density-select').onchange = (ev) => { saveLS(STORAGE_DENSITY, ev.target.value); applyAppearance(); };

    // Barra persistente de Modo Música (H9-01)
    const audio = $('fg-music-audio');
    if (audio) {
      audio.onended = () => {
        if (st.musicRepeat) { audio.currentTime = 0; audio.play().catch(() => {}); return; }
        if (st.musicShuffle && st.musicQueue.length > 1) {
          playMusicAt(Math.floor(Math.random() * st.musicQueue.length));
        } else {
          playMusicAt(st.musicIdx + 1);
        }
      };
    }
    if ($('fg-music-prev')) $('fg-music-prev').onclick = () => playMusicAt(st.musicIdx - 1);
    if ($('fg-music-next')) $('fg-music-next').onclick = () => playMusicAt(st.musicIdx + 1);
    if ($('fg-music-shuffle')) $('fg-music-shuffle').onclick = (ev) => { st.musicShuffle = !st.musicShuffle; ev.target.classList.toggle('active', st.musicShuffle); };
    if ($('fg-music-repeat')) $('fg-music-repeat').onclick = (ev) => { st.musicRepeat = !st.musicRepeat; ev.target.classList.toggle('active', st.musicRepeat); };
    if ($('fg-music-close')) $('fg-music-close').onclick = () => { if (audio) audio.pause(); $('fg-music-bar').classList.add('hidden'); };

    const last = loadLS(STORAGE_LAST_ROOT, '');
    if (last && $('ex-root-input')) $('ex-root-input').value = last;
  }

  async function openStandaloneSession(sessionId) {
    init();
    const token = global.__P2S_UI_TOKEN__ || '';
    try {
      const res = await fetch('/api/standalone/list', {
        headers: { 'X-UI-Token': token },
        cache: 'no-store'
      });
      if (!res.ok) return;
      const data = await res.json();
      const sessions = data.sessions || [];
      if (!sessions.length) return;
      const sess = (sessionId && sessionId !== 'latest' && sessions.find((x) => x.id === sessionId)) || sessions[sessions.length - 1];
      if (!sess) return;

      st.standaloneDir = sess.containingDir || '';
      const decomp = decomposeDiskPath(st.standaloneDir);
      st.virtualMode = 'folder';
      st.root = decomp.root || st.standaloneDir;
      st.dir = decomp.dir || '';
      if ($('ex-root-input') && st.standaloneDir) $('ex-root-input').value = st.standaloneDir;

      const entry = {
        name: sess.fileName,
        relPath: sess.relPath,
        size: sess.size || 0,
        ext: sess.ext || '',
        viewerId: sess.viewerId || '',
        category: sess.executable ? 'unsupported' : (sess.viewerId === 'unsupported' ? 'unsupported' : ''),
        editable: !sess.readOnly && !sess.executable
      };

      showViewerDrawer(true);
      const title = $('ex-viewer-title');
      const sub = $('ex-viewer-sub');
      const body = $('ex-viewer-body');
      const mod = sess.executable ? global.FischglasViewers.findForEntry({ ext: '.exe', category: 'unsupported' }) : global.FischglasViewers.findForEntry(entry);

      if (title) title.textContent = sess.fileName;
      if (sub) {
        sub.textContent = (sess.readOnly ? 'Solo lectura (Abrir con Suiso) · ' : 'Edición confirmada · ') +
          fmtSize(sess.size || 0) + ' · Visor: ' + mod.nombre;
      }
      if (!body) return;
      body.textContent = '';

      const banner = document.createElement('div');
      banner.className = 'info-note';
      if (sess.executable) {
        banner.textContent = 'FG-104 · Archivo ejecutable (' + (sess.ext || 'bin') + '): solo se muestran metadatos. Suiso nunca ejecuta programas externos.';
      } else if (sess.readOnly) {
        const msg = document.createElement('span');
        msg.textContent = 'Archivo abierto con Suiso en modo solo lectura. ';
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'btn small';
        btn.textContent = 'Habilitar edición…';
        btn.onclick = async () => {
          if (!await askConfirm('Habilitar edición', '¿Habilitar edición para “' + sess.fileName + '”? La cárcel de rutas sigue limitada a esta carpeta.', 'Habilitar edición', false)) return;
          const r = await fetch('/api/standalone/confirm-edit', {
            method: 'POST',
            headers: { 'X-UI-Token': token, 'Content-Type': 'application/json' },
            body: JSON.stringify({ id: sess.id, confirm: true })
          });
          if (r.ok) {
            toast('Edición habilitada para ' + sess.fileName);
            openStandaloneSession(sess.id);
          }
        };
        banner.append(msg, btn);
      } else {
        banner.textContent = 'Edición habilitada tras confirmación explícita (cárcel de rutas en la carpeta contenedora).';
      }
      const host = document.createElement('div');
      host.style.cssText = 'flex:1;min-height:0;display:flex;flex-direction:column;gap:8px';
      body.append(banner, host);

      const fileURL = '/standalone-file?id=' + encodeURIComponent(sess.id) + '&path=' + encodeURIComponent(sess.relPath) + '&t=' + encodeURIComponent(token);
      const archivo = Object.assign({}, entry, { url: fileURL });
      if (!sess.executable) {
        wireViewerSendTo({
          root: sess.containingDir,
          relPath: sess.relPath,
          name: sess.fileName,
          mime: '',
          source: 'standalone-viewer'
        });
      } else {
        wireViewerSendTo(null);
      }
      const contexto = {
        root: sess.containingDir,
        adapter: adapter(),
        puedeGuardar: !sess.readOnly && !sess.executable,
        standalone: true,
        notificar: toast,
        onRefresh: () => loadCurrentDir(false),
        onPlayAudio: (a) => startMusicFromEntry(a),
        informarPosicion: () => {}
      };
      st.activeViewerHandle = await mod.abrir(host, archivo, contexto);
    } catch (err) {
      toast('Error abriendo archivo suelto: ' + err.message);
    }
  }

  global.FischglasExplorer = {
    init,
    openFolder,
    openStandaloneSession,
    showThisPC,
    showRecent,
    renderThisPC,
    renderEntries,
    renderCurrentMode,
    setMode: (m) => { st.mode = m; renderCurrentMode(); },
    getCurrentRoot: () => currentFolderPath(),
    getCurrentFolderPath: () => currentFolderPath(),
    actions: {
      newFolder: actionNewFolder,
      rename: actionRename,
      copy: () => actionCopyOrMove(false),
      move: () => actionCopyOrMove(true),
      trash: actionTrashSelected,
      openTrash: actionShowTrash,
      zip: actionCreateZip,
      diff: actionCompareTwoFiles,
      publish: actionPublishOpenFolder
    },
    _ctx: { st, $, adapter, toast, fmtSize, iconFor, openFile, loadCurrentDir, currentFolderPath }
  };
  if ($('view-explorer')) init();
  else if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})(window);
