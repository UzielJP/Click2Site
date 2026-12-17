/* Explorador Universal + Compartir + Modos (Música/Fotos/Lectura/Video)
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
    root: '',
    dir: '',
    entries: [],
    total: 0,
    offset: 0,
    hasMore: false,
    sortBy: 'name',
    desc: false,
    viewMode: loadLS(STORAGE_VIEW, 'list'), // 'list' | 'grid'
    mode: 'files', // 'files' | 'music' | 'photos' | 'reader' | 'video' | 'share' | 'board'
    selected: new Set(),
    activeFile: null,
    activeViewerHandle: null,
    activeRoomId: '',
    rooms: [],
    // Modo Música persistente (H9-01, H9-02)
    musicQueue: [],
    musicIdx: -1,
    musicShuffle: false,
    musicRepeat: false,
    // Modo Fotos diapositivas (H9-04)
    slideTimer: null
  };

  function loadLS(k, def) {
    try { return localStorage.getItem(k) || def; } catch { return def; }
  }
  function saveLS(k, v) {
    try { localStorage.setItem(k, v); } catch {}
  }

  function $(id) { return document.getElementById(id); }
  function adapter() { return global.FischglasAdapter; }

  function toast(msg) {
    const el = $('toast');
    if (el) {
      el.textContent = msg;
      el.classList.remove('hidden');
      clearTimeout(toast._t);
      toast._t = setTimeout(() => el.classList.add('hidden'), 3800);
    }
  }

  function fmtSize(bytes) {
    if (!bytes) return '0 B';
    const u = ['B', 'KB', 'MB', 'GB'];
    let v = bytes, i = 0;
    while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
    return (i === 0 ? v : v.toFixed(1)) + ' ' + u[i];
  }

  function iconFor(entry) {
    if (entry.isDir) return '📁';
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

  async function openFolder(rootPath) {
    const cleaned = (rootPath || '').trim().replace(/^["']|["']$/g, '');
    if (!cleaned) return;
    st.root = cleaned;
    st.dir = '';
    st.selected.clear();
    saveLS(STORAGE_LAST_ROOT, cleaned);
    const inp = $('ex-root-input');
    if (inp) inp.value = cleaned;
    await loadCurrentDir(false);
    if (st.mode !== 'files') renderCurrentMode();
  }

  async function loadCurrentDir(append) {
    if (!st.root) return;
    try {
      const res = await adapter().list(st.root, {
        dir: st.dir,
        sortBy: st.sortBy,
        desc: st.desc,
        offset: append ? st.offset : 0,
        limit: 200
      });
      if (append) st.entries = st.entries.concat(res.entries || []);
      else st.entries = res.entries || [];
      st.total = res.total || 0;
      st.offset = st.entries.length;
      st.hasMore = !!res.hasMore;
      renderBreadcrumbs(res.breadcrumbs || []);
      renderEntries();
      syncActiveRoomPresenter(st.dir, st.activeFile ? st.activeFile.relPath : '', '');
    } catch (err) {
      toast('Error abriendo carpeta: ' + err.message);
    }
  }

  async function runSearch() {
    if (!st.root) { toast('Elegí una carpeta primero.'); return; }
    const query = ($('ex-search-input').value || '').trim();
    const ext = ($('ex-ext-input').value || '').trim();
    if (!query && !ext) {
      await loadCurrentDir(false);
      return;
    }
    try {
      const res = await adapter().search(st.root, {
        query,
        ext,
        sortBy: st.sortBy,
        desc: st.desc,
        limit: 300
      });
      st.entries = res.entries || [];
      st.total = res.total || 0;
      st.hasMore = !!res.hasMore;
      renderEntries('Resultados de búsqueda (' + st.total + ')');
    } catch (err) {
      toast('Error buscando: ' + err.message);
    }
  }

  function renderBreadcrumbs(crumbs) {
    const box = $('ex-breadcrumbs');
    if (!box) return;
    box.textContent = '';
    crumbs.forEach((c, idx) => {
      if (idx > 0) {
        const sep = document.createElement('span');
        sep.textContent = ' › ';
        sep.className = 'muted-note';
        box.appendChild(sep);
      }
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'ex-crumb-btn';
      btn.textContent = c.name;
      btn.onclick = () => { st.dir = c.relPath; st.selected.clear(); loadCurrentDir(false); };
      box.appendChild(btn);
    });
  }

  function renderEntries(customHeader) {
    const list = $('ex-file-list');
    const meta = $('ex-list-meta');
    const loadMoreBtn = $('ex-btn-load-more');
    if (!list) return;
    list.textContent = '';
    list.className = st.viewMode === 'grid' ? 'ex-grid' : 'ex-list';
    if (meta) {
      meta.textContent = customHeader || (st.total + ' elemento(s) · mostrando ' + st.entries.length + ' · ' + (st.selected.size ? st.selected.size + ' seleccionado(s)' : 'sin modificar archivos'));
    }
    if (loadMoreBtn) loadMoreBtn.classList.toggle('hidden', !st.hasMore);

    if (!st.entries.length) {
      const p = document.createElement('p');
      p.className = 'muted-note';
      p.textContent = st.root ? 'Esta carpeta está vacía o no hubo coincidencias.' : 'Elegí una carpeta para abrirla en el explorador.';
      list.appendChild(p);
      return;
    }

    function buildRow(entry) {
      const row = document.createElement('div');
      row.className = 'ex-item' + (st.activeFile && st.activeFile.relPath === entry.relPath ? ' active' : '');
      const cb = document.createElement('input');
      cb.type = 'checkbox';
      cb.checked = st.selected.has(entry.relPath);
      cb.onclick = (ev) => {
        ev.stopPropagation();
        if (cb.checked) st.selected.add(entry.relPath);
        else st.selected.delete(entry.relPath);
        if (meta) meta.textContent = st.total + ' elemento(s) · ' + st.selected.size + ' seleccionado(s)';
      };

      const ico = document.createElement('span');
      ico.className = 'ex-ico';
      if (st.viewMode === 'grid' && entry.category === 'image' && st.root) {
        const thumb = document.createElement('img');
        thumb.className = 'ex-thumb-lazy';
        thumb.loading = 'lazy';
        thumb.decoding = 'async';
        thumb.alt = entry.name;
        thumb.src = adapter().fileURL(st.root, entry.relPath, false);
        ico.appendChild(thumb);
      } else {
        ico.textContent = iconFor(entry);
      }

      const name = document.createElement('span');
      name.className = 'ex-name';
      name.textContent = entry.name;
      name.title = entry.relPath;

      const info = document.createElement('span');
      info.className = 'ex-meta-col';
      info.textContent = entry.isDir ? 'Carpeta' : (fmtSize(entry.size) + ' · ' + (entry.ext || entry.category));

      row.append(cb, ico, name, info);
      row.onclick = () => {
        if (entry.isDir) {
          st.dir = entry.relPath;
          st.selected.clear();
          loadCurrentDir(false);
        } else {
          openFile(entry);
        }
      };
      return row;
    }

    // Virtualización para carpetas de 150..10.000+ archivos en vista lista (presupuesto DOM Android/PC).
    if (st.viewMode === 'list' && st.entries.length > 150 && global.FischglasCore && global.FischglasCore.computeVisibleWindow) {
      const renderSlice = () => {
        const win = global.FischglasCore.computeVisibleWindow(st.entries.length, list.scrollTop, 44, list.clientHeight || 480, 8);
        list.textContent = '';
        if (win.padTop > 0) {
          const topPad = document.createElement('div');
          topPad.style.height = win.padTop + 'px';
          list.appendChild(topPad);
        }
        for (let i = win.start; i < win.end; i++) {
          list.appendChild(buildRow(st.entries[i]));
        }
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
    st.entries.forEach((entry) => list.appendChild(buildRow(entry)));
  }

  async function openFile(entry) {
    if (st.activeViewerHandle && typeof st.activeViewerHandle.cerrar === 'function') {
      try { st.activeViewerHandle.cerrar(); } catch {}
      st.activeViewerHandle = null;
    }
    st.activeFile = entry;
    renderEntries();

    const title = $('ex-viewer-title');
    const sub = $('ex-viewer-sub');
    const body = $('ex-viewer-body');
    const mod = global.FischglasViewers.findForEntry(entry);

    if (title) title.textContent = entry.name;
    if (sub) sub.textContent = entry.relPath + ' · ' + fmtSize(entry.size) + ' · Visor: ' + mod.nombre;
    if (!body) return;

    const archivo = Object.assign({}, entry, {
      url: adapter().fileURL(st.root, entry.relPath, false)
    });
    const contexto = {
      root: st.root,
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
    } catch (err) {
      body.textContent = 'No se pudo abrir el archivo: ' + err.message;
    }
  }

  // ---- Operaciones sobre archivos (H1-04, H1-05, H2-06, H7-07) ----

  async function actionNewFolder() {
    if (!st.root) return;
    const name = prompt('Nombre de la nueva carpeta:');
    if (!name || !name.trim()) return;
    const rel = st.dir ? st.dir + '/' + name.trim() : name.trim();
    try {
      await adapter().mkdir(st.root, rel);
      toast('Carpeta creada: ' + rel);
      await loadCurrentDir(false);
    } catch (err) { toast(err.message); }
  }

  function singleTarget() {
    if (st.selected.size === 1) return Array.from(st.selected)[0];
    if (st.activeFile) return st.activeFile.relPath;
    toast('Seleccioná un archivo o carpeta primero.');
    return '';
  }

  async function actionRename() {
    const src = singleTarget();
    if (!src) return;
    const curName = src.split('/').pop();
    const next = prompt('Nuevo nombre para "' + curName + '":', curName);
    if (!next || next === curName) return;
    try {
      await adapter().rename(st.root, src, next, false);
      toast('Renombrado a ' + next);
      await loadCurrentDir(false);
    } catch (err) {
      if (err.status === 409 && confirm('Ya existe "' + next + '". ¿Querés reemplazarlo? (Se guarda respaldo previo en historial)')) {
        await adapter().rename(st.root, src, next, true);
        toast('Renombrado con respaldo.');
        await loadCurrentDir(false);
      } else {
        toast(err.message);
      }
    }
  }

  async function actionCopyOrMove(isMove) {
    const src = singleTarget();
    if (!src) return;
    const label = isMove ? 'Mover' : 'Copiar';
    const dst = prompt(label + ' "' + src + '" hacia la ruta relativa:', isMove ? src : src.replace(/(\.[^/.]+)?$/, '-copia$1'));
    if (!dst || dst === src) return;
    const fn = isMove ? adapter().move.bind(adapter()) : adapter().copy.bind(adapter());
    try {
      await fn(st.root, src, dst, false);
      toast(label + ' completado: ' + dst);
      await loadCurrentDir(false);
    } catch (err) {
      if (err.status === 409 && confirm('Ya existe "' + dst + '". ¿Sobrescribir guardando respaldo en historial?')) {
        await fn(st.root, src, dst, true);
        toast(label + ' completado con respaldo.');
        await loadCurrentDir(false);
      } else {
        toast(err.message);
      }
    }
  }

  async function actionTrashSelected() {
    const targets = st.selected.size ? Array.from(st.selected) : (st.activeFile ? [st.activeFile.relPath] : []);
    if (!targets.length) { toast('Seleccioná al menos un elemento.'); return; }
    if (!confirm('¿Enviar ' + targets.length + ' elemento(s) a la papelera recuperable?')) return;
    for (const rel of targets) {
      try { await adapter().trash(st.root, rel); } catch (err) { toast(err.message); }
    }
    st.selected.clear();
    st.activeFile = null;
    toast('Enviado a la papelera (podés restaurarlo cuando quieras).');
    await loadCurrentDir(false);
  }

  async function actionShowTrash() {
    if (!st.root) return;
    const body = $('ex-viewer-body');
    const title = $('ex-viewer-title');
    if (title) title.textContent = 'Papelera recuperable';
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
      bRest.type = 'button'; bRest.className = 'pill-btn green sm'; bRest.textContent = 'Restaurar';
      bRest.onclick = async () => {
        try {
          await adapter().restoreTrash(st.root, it.id, false);
        } catch (e) {
          if (e.status === 409 && confirm('Ya existe un archivo en esa ruta. ¿Sobrescribir guardando respaldo?')) {
            await adapter().restoreTrash(st.root, it.id, true);
          } else { toast(e.message); return; }
        }
        toast('Restaurado: ' + it.originalRelPath);
        await loadCurrentDir(false);
        await actionShowTrash();
      };
      const bDel = document.createElement('button');
      bDel.type = 'button'; bDel.className = 'pill-btn silver sm'; bDel.textContent = 'Vaciar';
      bDel.onclick = async () => {
        if (!confirm('¿Eliminar definitivamente "' + it.name + '" de la papelera?')) return;
        await adapter().purgeTrash(st.root, it.id);
        await actionShowTrash();
      };
      row.append(lbl, bRest, bDel);
      body.appendChild(row);
    });
  }

  async function actionCreateZip() {
    const targets = st.selected.size ? Array.from(st.selected) : (st.activeFile ? [st.activeFile.relPath] : []);
    if (!targets.length) { toast('Seleccioná archivos o carpetas para comprimir.'); return; }
    const dest = prompt('Nombre del ZIP a crear (ruta relativa):', (st.dir ? st.dir + '/' : '') + 'archivos.zip');
    if (!dest) return;
    try {
      const e = await adapter().archiveCreate(st.root, targets, dest, false);
      toast('ZIP creado: ' + e.relPath + ' (' + fmtSize(e.size) + ')');
      await loadCurrentDir(false);
    } catch (err) { toast(err.message); }
  }

  async function actionCompareTwoFiles() {
    const targets = Array.from(st.selected);
    if (targets.length !== 2) {
      toast('Seleccioná exactamente 2 archivos de texto para compararlos.');
      return;
    }
    const body = $('ex-viewer-body');
    $('ex-viewer-title').textContent = 'Comparación: ' + targets[0] + ' ↔ ' + targets[1];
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

  // ---- Publicar desde el explorador (H8-01) ----
  function actionPublishOpenFolder() {
    if (!st.root) { toast('Abrí una carpeta primero.'); return; }
    if (typeof global.__FG_PUBLISH_FOLDER__ === 'function') {
      global.__FG_PUBLISH_FOLDER__(st.root);
    } else {
      toast('Usá el botón Publicar en Inicio con la ruta: ' + st.root);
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
    if (!st.root) { panel.textContent = 'Abrí una carpeta para usar este modo.'; return; }
    if (st.mode === 'music') renderMusicMode();
    else if (st.mode === 'photos') renderPhotosMode();
    else if (st.mode === 'reader') renderCategoryShelf(['ebook', 'pdf', 'markdown', 'text'], 'Modo Lectura (EPUB, CBZ, PDF, Markdown)');
    else if (st.mode === 'video') renderCategoryShelf(['video'], 'Modo Video');
  }

  function init() {
    applyAppearance();
    const view = $('view-explorer');
    if (!view) return;

    $('ex-btn-pick').onclick = async () => {
      try {
        const res = await adapter().pickFolder();
        if (res && res.folder) openFolder(res.folder);
      } catch (err) { toast(err.message); }
    };
    $('ex-btn-open').onclick = () => openFolder($('ex-root-input').value);
    $('ex-root-input').addEventListener('keydown', (ev) => { if (ev.key === 'Enter') openFolder(ev.target.value); });

    $('ex-btn-search').onclick = runSearch;
    $('ex-search-input').addEventListener('keydown', (ev) => { if (ev.key === 'Enter') runSearch(); });
    $('ex-btn-clear-search').onclick = () => { $('ex-search-input').value = ''; $('ex-ext-input').value = ''; loadCurrentDir(false); };

    const viewBtn = $('ex-btn-view-mode');
    viewBtn.textContent = st.viewMode === 'grid' ? 'Vista lista' : 'Vista grilla';
    viewBtn.onclick = () => {
      st.viewMode = st.viewMode === 'grid' ? 'list' : 'grid';
      saveLS(STORAGE_VIEW, st.viewMode);
      viewBtn.textContent = st.viewMode === 'grid' ? 'Vista lista' : 'Vista grilla';
      renderEntries();
    };

    $('ex-sort-select').onchange = (ev) => { st.sortBy = ev.target.value; loadCurrentDir(false); };
    $('ex-sort-dir').onclick = () => {
      st.desc = !st.desc;
      $('ex-sort-dir').textContent = st.desc ? '↓' : '↑';
      loadCurrentDir(false);
    };
    $('ex-btn-load-more').onclick = () => loadCurrentDir(true);

    $('ex-btn-mkdir').onclick = actionNewFolder;
    $('ex-btn-rename').onclick = actionRename;
    $('ex-btn-copy').onclick = () => actionCopyOrMove(false);
    $('ex-btn-move').onclick = () => actionCopyOrMove(true);
    $('ex-btn-trash').onclick = actionTrashSelected;
    $('ex-btn-open-trash').onclick = actionShowTrash;
    $('ex-btn-zip').onclick = actionCreateZip;
    $('ex-btn-diff').onclick = actionCompareTwoFiles;
    $('ex-btn-publish').onclick = actionPublishOpenFolder;

    document.querySelectorAll('[data-ex-mode]').forEach((b) => {
      b.onclick = () => { st.mode = b.getAttribute('data-ex-mode'); renderCurrentMode(); };
    });

    $('ex-theme-select').onchange = (ev) => { saveLS(STORAGE_THEME, ev.target.value); applyAppearance(); };
    $('ex-density-select').onchange = (ev) => { saveLS(STORAGE_DENSITY, ev.target.value); applyAppearance(); };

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
      const sess = (sessionId && sessions.find((x) => x.id === sessionId)) || sessions[sessions.length - 1];
      if (!sess) return;

      st.root = sess.containingDir || '';
      st.dir = '';
      if ($('ex-root-input') && st.root) $('ex-root-input').value = st.root;
      if (st.root) await loadCurrentDir(false);

      const entry = {
        name: sess.fileName,
        relPath: sess.relPath,
        size: sess.size || 0,
        ext: sess.ext || '',
        category: sess.executable ? 'unsupported' : (sess.viewerId === 'unsupported' ? 'unsupported' : ''),
        editable: !sess.readOnly && !sess.executable
      };

      const title = $('ex-viewer-title');
      const sub = $('ex-viewer-sub');
      const body = $('ex-viewer-body');
      const mod = sess.executable ? global.FischglasViewers.findForEntry({ ext: '.exe', category: 'unsupported' }) : global.FischglasViewers.findForEntry(entry);

      if (title) title.textContent = sess.fileName;
      if (sub) {
        sub.textContent = (sess.readOnly ? 'Solo lectura (archivo suelto) · ' : 'Edición confirmada · ') +
          fmtSize(sess.size || 0) + ' · Visor: ' + mod.nombre;
      }
      if (!body) return;
      body.textContent = '';

      const banner = document.createElement('div');
      banner.className = 'ex-viewer-note';
      if (sess.executable) {
        banner.textContent = 'FG-104 · Archivo ejecutable (' + (sess.ext || 'bin') + '): solo se muestran metadatos. Fischglas nunca ejecuta programas externos.';
      } else if (sess.readOnly) {
        const msg = document.createElement('span');
        msg.textContent = 'Archivo suelto en modo solo lectura (acceso limitado a su carpeta contenedora). ';
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'pill silver sm';
        btn.textContent = 'Habilitar edición…';
        btn.onclick = async () => {
          if (!global.confirm('¿Habilitar edición para "' + sess.fileName + '"? La cárcel de rutas sigue limitada a esta carpeta.')) return;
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
      body.append(banner, host);

      const fileURL = '/api/standalone/file?id=' + encodeURIComponent(sess.id) + '&path=' + encodeURIComponent(sess.relPath);
      const archivo = Object.assign({}, entry, { url: fileURL });
      const contexto = {
        root: st.root,
        adapter: adapter(),
        puedeGuardar: !sess.readOnly && !sess.executable,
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

  global.FischglasExplorer = { init, openFolder, openStandaloneSession, _ctx: { st, $, adapter, toast, fmtSize, iconFor, openFile, loadCurrentDir } };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})(window);
