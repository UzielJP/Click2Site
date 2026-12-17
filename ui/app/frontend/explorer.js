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

    st.entries.forEach((entry) => {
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
      ico.textContent = iconFor(entry);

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
      list.appendChild(row);
    });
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

  // ---- Compartir salas locales/túnel (H3 y H4, PEC-810) ----
  async function renderSharePanel() {
    const host = $('ex-mode-panel');
    if (!host) return;
    host.textContent = '';

    const wrap = document.createElement('div');
    wrap.className = 'ex-mode-card';

    const title = document.createElement('h3');
    title.textContent = 'Compartir carpeta en vivo (H3 / H4)';
    const note = document.createElement('p');
    note.className = 'muted-note';
    note.textContent = 'Cada sala abre su propio puerto de invitados en 127.0.0.1 con links separados para Ver y Editar, vencimiento, contraseña opcional, QR y sincronización por long polling (compatible con Quick Tunnels).';

    const form = document.createElement('div');
    form.className = 'ex-share-form';
    const chkDl = makeCheck('Permitir descargar en link de Ver', true);
    const chkEdit = makeCheck('Crear también link separado de Editar', false);
    const chkForce = makeCheck('Obligar a seguir al presentador (solo entrega el archivo actual)', false);
    const pwInp = document.createElement('input');
    pwInp.type = 'password'; pwInp.className = 'aero-input sm'; pwInp.placeholder = 'Contraseña opcional (mínimo 8 caracteres)';
    const ttlInp = document.createElement('input');
    ttlInp.type = 'number'; ttlInp.className = 'aero-input sm'; ttlInp.value = '120'; ttlInp.min = '5'; ttlInp.title = 'Vencimiento en minutos';

    const btnCreate = document.createElement('button');
    btnCreate.type = 'button'; btnCreate.className = 'pill-btn green sm'; btnCreate.textContent = 'Revisar secretos y abrir sala';
    const btnCloseAll = document.createElement('button');
    btnCloseAll.type = 'button'; btnCloseAll.className = 'pill-btn silver sm'; btnCloseAll.textContent = 'Cerrar todas las salas';
    const linkResult = document.createElement('div');
    const roomsList = document.createElement('div');

    btnCreate.onclick = async () => {
      if (!st.root) { toast('Abrí una carpeta primero.'); return; }
      try {
        const scan = await adapter().shareScan(st.root);
        let allowSecrets = false;
        if ((scan.findings || []).length > 0) {
          const preview = scan.findings.slice(0, 3).map((f) => f.file + ' (' + f.pattern + ')').join('\n');
          if (!confirm('Detectamos ' + scan.findings.length + ' posible(s) secreto(s) en la carpeta:\n' + preview + '\n\n¿Querés abrir la sala igual?')) {
            return;
          }
          allowSecrets = true;
        }
        const res = await adapter().shareCreate({
          root: st.root,
          allowDownload: chkDl.input.checked,
          allowEditLink: chkEdit.input.checked,
          forceFollow: chkForce.input.checked,
          password: pwInp.value || '',
          ttlMinutes: Number(ttlInp.value) || 120,
          allowSecrets
        });
        st.activeRoomId = res.summary.id;
        renderCreatedLinks(linkResult, res);
        await refreshRooms(roomsList);
        toast('Sala abierta en puerto de invitados ' + res.summary.guestPort);
      } catch (err) {
        toast(err.message);
      }
    };

    btnCloseAll.onclick = async () => {
      await adapter().shareCloseAll();
      st.activeRoomId = '';
      linkResult.textContent = '';
      await refreshRooms(roomsList);
      toast('Todas las salas fueron cerradas e invalidadas.');
    };

    const rowBtns = document.createElement('div');
    rowBtns.className = 'v-toolbar';
    rowBtns.append(btnCreate, btnCloseAll);

    form.append(chkDl.label, chkEdit.label, chkForce.label, pwInp, ttlInp, rowBtns);
    wrap.append(title, note, form, linkResult, roomsList);
    host.appendChild(wrap);
    await refreshRooms(roomsList);
  }

  function renderCreatedLinks(container, res) {
    container.textContent = '';
    const box = document.createElement('div');
    box.className = 'v-subpanel';
    const addLinkRow = (label, url) => {
      if (!url) return;
      const r = document.createElement('div');
      r.className = 'ex-qr-row';
      const left = document.createElement('div');
      const strong = document.createElement('strong');
      strong.textContent = label + ': ';
      const code = document.createElement('code');
      code.textContent = url;
      const dlPng = document.createElement('a');
      dlPng.href = adapter().qrURL(url, 'png');
      dlPng.className = 'pill-btn silver sm';
      dlPng.textContent = 'Descargar QR PNG';
      left.append(strong, code, document.createElement('br'), dlPng);

      const qrImg = document.createElement('img');
      qrImg.src = adapter().qrURL(url, 'svg');
      qrImg.alt = 'QR ' + label;
      qrImg.className = 'ex-qr-img';
      r.append(left, qrImg);
      box.appendChild(r);
    };
    addLinkRow('Link Ver', res.viewUrl);
    addLinkRow('Link Editar', res.editUrl);
    container.appendChild(box);
  }

  async function refreshRooms(container) {
    try {
      const out = await adapter().shareList();
      st.rooms = out.rooms || [];
      container.textContent = '';
      if (!st.rooms.length) {
        const p = document.createElement('p');
        p.className = 'muted-note';
        p.textContent = 'No hay salas abiertas en este momento.';
        container.appendChild(p);
        return;
      }
      st.rooms.forEach((rm) => {
        const card = document.createElement('div');
        card.className = 'v-subpanel';
        const head = document.createElement('div');
        head.className = 'v-hist-row';
        const info = document.createElement('strong');
        info.textContent = rm.rootName + ' (' + rm.id + ') · 127.0.0.1:' + rm.guestPort + ' · ' + rm.guestCount + ' invitado(s)';
        const bSync = document.createElement('button');
        bSync.type = 'button'; bSync.className = 'pill-btn blue sm'; bSync.textContent = 'Presentar archivo actual';
        bSync.onclick = async () => {
          st.activeRoomId = rm.id;
          await syncActiveRoomPresenter(st.dir, st.activeFile ? st.activeFile.relPath : '', '');
          toast('Presentador sincronizado en sala ' + rm.id);
        };
        const bTun = document.createElement('button');
        bTun.type = 'button'; bTun.className = 'pill-btn silver sm'; bTun.textContent = 'Exponer con túnel';
        bTun.onclick = async () => {
          if (!confirm('¿Confirmás abrir un túnel temporal hacia internet para la sala ' + rm.id + ' (puerto 127.0.0.1:' + rm.guestPort + ')?')) return;
          try {
            const out = await adapter().shareTunnelStart(rm.id, 'quick', true);
            toast(out.publicUrl ? ('Túnel activo: ' + out.publicUrl) : ('Túnel iniciado' + (out.error ? ': ' + out.error : '')));
          } catch (err) { toast(err.message); }
        };
        const bClose = document.createElement('button');
        bClose.type = 'button'; bClose.className = 'pill-btn silver sm'; bClose.textContent = 'Cerrar sala';
        bClose.onclick = async () => {
          await adapter().shareClose(rm.id);
          if (st.activeRoomId === rm.id) st.activeRoomId = '';
          await refreshRooms(container);
          toast('Sala cerrada.');
        };
        head.append(info, bSync, bTun, bClose);
        card.appendChild(head);

        (rm.guests || []).forEach((g) => {
          const grow = document.createElement('div');
          grow.className = 'v-hist-row';
          const glbl = document.createElement('span');
          glbl.textContent = '● ' + g.nickname + ' (' + g.role + ')';
          glbl.style.color = g.color || '#0b5d8a';
          const bKick = document.createElement('button');
          bKick.type = 'button'; bKick.className = 'pill-btn silver sm'; bKick.textContent = 'Expulsar';
          bKick.onclick = async () => {
            await adapter().shareKick(rm.id, g.id);
            await refreshRooms(container);
            toast('Invitado expulsado.');
          };
          grow.append(glbl, bKick);
          card.appendChild(grow);
        });
        container.appendChild(card);
      });
    } catch {}
  }

  async function syncActiveRoomPresenter(relDir, relPath, position) {
    if (!st.activeRoomId) return;
    try {
      await adapter().sharePresenter({ roomId: st.activeRoomId, relDir, relPath, position });
    } catch {}
  }

  function makeCheck(labelText, checked) {
    const label = document.createElement('label');
    label.className = 'ex-check';
    const input = document.createElement('input');
    input.type = 'checkbox';
    input.checked = !!checked;
    label.append(input, document.createTextNode(' ' + labelText));
    return { label, input };
  }

  // ---- Modos de uso (H9-01..H9-06) y Pizarra Canvas (H10-02) ----

  function startMusicFromEntry(entry) {
    const idx = st.musicQueue.findIndex((x) => x.relPath === entry.relPath);
    if (idx >= 0) {
      playMusicAt(idx);
    } else {
      st.musicQueue.push(entry);
      playMusicAt(st.musicQueue.length - 1);
    }
  }

  function playMusicAt(idx) {
    if (!st.musicQueue.length) return;
    st.musicIdx = ((idx % st.musicQueue.length) + st.musicQueue.length) % st.musicQueue.length;
    const tr = st.musicQueue[st.musicIdx];
    const bar = $('fg-music-bar');
    const audio = $('fg-music-audio');
    const lbl = $('fg-music-title');
    if (bar) bar.classList.remove('hidden');
    if (lbl) lbl.textContent = tr.name + ' (' + (st.musicIdx + 1) + '/' + st.musicQueue.length + ')';
    if (audio) {
      audio.src = adapter().fileURL(st.root, tr.relPath, false);
      audio.play().catch(() => {});
    }
    const cov = $('fg-music-cover');
    if (cov) { cov.src = ''; cov.classList.add('hidden'); }
    if (adapter().audioMeta) {
      adapter().audioMeta(st.root, tr.relPath).then((m) => {
        if (!m) return;
        if (lbl && (m.title || m.artist)) {
          lbl.textContent = [m.title || tr.name, m.artist, m.album].filter(Boolean).join(' — ');
        }
        if (cov && m.coverDataUri) {
          cov.src = m.coverDataUri;
          cov.classList.remove('hidden');
        }
      }).catch(() => {});
    }
  }

  async function renderMusicMode() {
    const host = $('ex-mode-panel');
    host.textContent = 'Buscando pistas de audio...';
    const res = await adapter().search(st.root, { category: 'audio', limit: 500 });
    st.musicQueue = res.entries || [];
    host.textContent = '';
    const card = document.createElement('div');
    card.className = 'ex-mode-card';
    const bar = document.createElement('div');
    bar.className = 'v-toolbar';
    const bPlayAll = document.createElement('button');
    bPlayAll.type = 'button'; bPlayAll.className = 'pill-btn green sm'; bPlayAll.textContent = 'Reproducir todo (' + st.musicQueue.length + ')';
    bPlayAll.onclick = () => playMusicAt(0);
    const bM3U = document.createElement('button');
    bM3U.type = 'button'; bM3U.className = 'pill-btn silver sm'; bM3U.textContent = 'Guardar lista .m3u';
    bM3U.onclick = async () => {
      if (!st.musicQueue.length) return;
      const m3u = '#EXTM3U\n' + st.musicQueue.map((e) => e.relPath).join('\n') + '\n';
      await adapter().saveText(st.root, 'lista-musica.m3u', m3u, { note: 'lista M3U generada en Modo Música' });
      toast('Lista guardada en lista-musica.m3u');
      await loadCurrentDir(false);
    };
    bar.append(bPlayAll, bM3U);
    card.appendChild(bar);
    st.musicQueue.forEach((tr, i) => {
      const row = document.createElement('div');
      row.className = 'v-hist-row';
      row.appendChild(document.createTextNode('🎵 ' + tr.relPath + ' (' + fmtSize(tr.size) + ')'));
      const bp = document.createElement('button');
      bp.type = 'button'; bp.className = 'pill-btn blue sm'; bp.textContent = 'Reproducir';
      bp.onclick = () => playMusicAt(i);
      row.appendChild(bp);
      card.appendChild(row);
    });
    host.appendChild(card);
  }

  async function renderPhotosMode() {
    const host = $('ex-mode-panel');
    host.textContent = 'Cargando galería de fotos...';
    const res = await adapter().search(st.root, { category: 'image', limit: 400 });
    const photos = res.entries || [];
    host.textContent = '';
    const card = document.createElement('div');
    card.className = 'ex-mode-card';
    let sIdx = 0;
    const bar = document.createElement('div');
    bar.className = 'v-toolbar';
    const bSlide = document.createElement('button');
    bSlide.type = 'button'; bSlide.className = 'pill-btn blue sm'; bSlide.textContent = 'Pase de diapositivas';
    bSlide.onclick = () => {
      if (st.slideTimer) {
        clearInterval(st.slideTimer); st.slideTimer = null;
        bSlide.textContent = 'Pase de diapositivas';
        return;
      }
      if (!photos.length) return;
      bSlide.textContent = 'Detener diapositivas';
      openFile(photos[sIdx]);
      st.slideTimer = setInterval(() => {
        sIdx = (sIdx + 1) % photos.length;
        openFile(photos[sIdx]);
      }, 3000);
    };
    bar.append(document.createTextNode(photos.length + ' foto(s)'), bSlide);
    const grid = document.createElement('div');
    grid.className = 'ex-photo-grid';
    photos.forEach((ph) => {
      const img = document.createElement('img');
      img.src = adapter().fileURL(st.root, ph.relPath, false);
      img.alt = ph.name;
      img.loading = 'lazy';
      img.onclick = () => openFile(ph);
      grid.appendChild(img);
    });
    card.append(bar, grid);
    host.appendChild(card);
  }

  async function renderCategoryShelf(cat, titleText) {
    const host = $('ex-mode-panel');
    host.textContent = 'Buscando...';
    const list = [];
    for (const c of cat) {
      const res = await adapter().search(st.root, { category: c, limit: 300 });
      (res.entries || []).forEach((e) => list.push(e));
    }
    host.textContent = '';
    const card = document.createElement('div');
    card.className = 'ex-mode-card';
    const h = document.createElement('h3');
    h.textContent = titleText + ' (' + list.length + ')';
    card.appendChild(h);
    list.forEach((e) => {
      const row = document.createElement('div');
      row.className = 'v-hist-row';
      row.appendChild(document.createTextNode(iconFor(e) + ' ' + e.relPath + ' · ' + fmtSize(e.size)));
      const b = document.createElement('button');
      b.type = 'button'; b.className = 'pill-btn blue sm'; b.textContent = 'Abrir';
      b.onclick = () => openFile(e);
      row.appendChild(b);
      card.appendChild(row);
    });
    host.appendChild(card);
  }

  // Pizarra propia en Canvas (H10-02)
  function renderWhiteboard() {
    const host = $('ex-mode-panel');
    host.textContent = '';
    const card = document.createElement('div');
    card.className = 'ex-mode-card';
    const bar = document.createElement('div');
    bar.className = 'v-toolbar';
    const colorInp = document.createElement('input');
    colorInp.type = 'color'; colorInp.value = '#0f62fe';
    const sizeInp = document.createElement('input');
    sizeInp.type = 'range'; sizeInp.min = '2'; sizeInp.max = '24'; sizeInp.value = '4';
    const bClear = document.createElement('button');
    bClear.type = 'button'; bClear.className = 'pill-btn silver sm'; bClear.textContent = 'Limpiar';
    const bExport = document.createElement('button');
    bExport.type = 'button'; bExport.className = 'pill-btn green sm'; bExport.textContent = 'Guardar PNG en carpeta';
    bar.append(document.createTextNode('Pizarra:'), colorInp, sizeInp, bClear, bExport);

    const canvas = document.createElement('canvas');
    canvas.width = 900; canvas.height = 420;
    canvas.className = 'v-board-canvas';
    const c2d = canvas.getContext('2d');
    c2d.fillStyle = '#ffffff';
    c2d.fillRect(0, 0, canvas.width, canvas.height);

    let drawing = false;
    const pos = (ev) => {
      const r = canvas.getBoundingClientRect();
      const pt = ev.touches ? ev.touches[0] : ev;
      return { x: ((pt.clientX - r.left) / r.width) * canvas.width, y: ((pt.clientY - r.top) / r.height) * canvas.height };
    };
    const start = (ev) => {
      drawing = true;
      const p = pos(ev);
      c2d.beginPath();
      c2d.moveTo(p.x, p.y);
    };
    const move = (ev) => {
      if (!drawing) return;
      ev.preventDefault();
      const p = pos(ev);
      c2d.strokeStyle = colorInp.value;
      c2d.lineWidth = Number(sizeInp.value);
      c2d.lineCap = 'round';
      c2d.lineTo(p.x, p.y);
      c2d.stroke();
    };
    const end = () => { drawing = false; };
    canvas.addEventListener('mousedown', start);
    canvas.addEventListener('mousemove', move);
    window.addEventListener('mouseup', end);
    canvas.addEventListener('touchstart', start, { passive: false });
    canvas.addEventListener('touchmove', move, { passive: false });
    canvas.addEventListener('touchend', end);

    bClear.onclick = () => { c2d.fillStyle = '#ffffff'; c2d.fillRect(0, 0, canvas.width, canvas.height); };
    bExport.onclick = async () => {
      if (!st.root) { toast('Abrí una carpeta primero.'); return; }
      const name = 'pizarra-' + new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19) + '.png';
      const rel = st.dir ? st.dir + '/' + name : name;
      await adapter().saveBinary(st.root, rel, canvas.toDataURL('image/png'), { note: 'exportado desde Pizarra' });
      toast('Pizarra guardada en ' + rel);
      await loadCurrentDir(false);
    };

    card.append(bar, canvas);
    host.appendChild(card);
  }

  // Constructor modular de plantillas propias (H10-04)
  async function renderModularBuilder() {
    const host = $('ex-mode-panel');
    host.textContent = '';
    const card = document.createElement('div');
    card.className = 'ex-mode-card';
    const h = document.createElement('h3');
    h.textContent = 'Constructor modular de plantillas (H10-04)';
    const note = document.createElement('p');
    note.className = 'muted-note';
    note.textContent = 'Combiná módulos para armar tu propia plantilla reutilizable (.fg-template.json) o exportar una página HTML sin CDN.';

    const nameInp = document.createElement('input');
    nameInp.className = 'aero-input sm'; nameInp.placeholder = 'Nombre de tu plantilla (ej. Mi Portal)'; nameInp.value = 'Mi plantilla';
    const descInp = document.createElement('input');
    descInp.className = 'aero-input sm'; descInp.placeholder = 'Descripción breve (opcional)';
    const themeSel = document.createElement('select');
    themeSel.className = 'aero-select sm';
    [['aero', 'Tema Aero'], ['mint', 'Tema Menta'], ['night', 'Tema Noche']].forEach(([v, l]) => {
      const o = document.createElement('option'); o.value = v; o.textContent = l; themeSel.appendChild(o);
    });

    const modsWrap = document.createElement('div');
    modsWrap.className = 'v-toolbar';
    const modDefs = [
      ['files', 'Archivos', true],
      ['gallery', 'Galería', true],
      ['pdf', 'PDF', true],
      ['audio', 'Música', false],
      ['video', 'Video', false],
      ['markdown', 'Notas', false],
      ['data', 'CSV / JSON', false],
      ['board', 'Pizarra', false]
    ];
    const checks = modDefs.map(([id, lbl, def]) => {
      const c = makeCheck(lbl, def);
      c.id = id;
      modsWrap.appendChild(c.label);
      return c;
    });

    const bSave = document.createElement('button');
    bSave.type = 'button'; bSave.className = 'pill-btn blue sm'; bSave.textContent = 'Guardar plantilla (.fg-template.json)';
    const bExport = document.createElement('button');
    bExport.type = 'button'; bExport.className = 'pill-btn green sm'; bExport.textContent = 'Exportar página HTML';
    const savedList = document.createElement('div');

    function buildPayload() {
      return {
        name: nameInp.value.trim() || 'Mi plantilla',
        description: descInp.value.trim(),
        theme: themeSel.value,
        layout: 'stacked',
        modules: checks.filter((c) => c.input.checked).map((c) => c.id)
      };
    }

    async function loadSaved() {
      if (!st.root || !adapter().builderList) return;
      const res = await adapter().builderList(st.root);
      savedList.textContent = '';
      (res.templates || []).forEach((t) => {
        const row = document.createElement('div');
        row.className = 'v-hist-row';
        row.textContent = '🧩 ' + t.name + ' [' + (t.modules || []).join(', ') + '] · ' + t.theme;
        savedList.appendChild(row);
      });
    }

    bSave.onclick = async () => {
      if (!st.root) { toast('Abrí una carpeta primero.'); return; }
      try {
        const tpl = buildPayload();
        const fileSlug = tpl.name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'plantilla';
        const out = await adapter().builderSave(st.root, tpl, fileSlug + '.fg-template.json');
        toast('Plantilla guardada y exportada en ' + out.exportedPath);
        await loadSaved();
        await loadCurrentDir(false);
      } catch (e) { toast(e.message); }
    };
    bExport.onclick = async () => {
      if (!st.root) { toast('Abrí una carpeta primero.'); return; }
      try {
        const tpl = buildPayload();
        const out = await adapter().builderExportHTML(st.root, tpl, 'pagina-modular.html');
        toast('Página HTML sin CDN exportada en ' + out.entry.relPath);
        await loadCurrentDir(false);
      } catch (e) { toast(e.message); }
    };

    const rowInputs = document.createElement('div');
    rowInputs.className = 'v-toolbar';
    rowInputs.append(nameInp, descInp, themeSel);
    const rowBtns = document.createElement('div');
    rowBtns.className = 'v-toolbar';
    rowBtns.append(bSave, bExport);

    card.append(h, note, rowInputs, modsWrap, rowBtns, savedList);
    host.appendChild(card);
    await loadSaved();
  }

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

  global.FischglasExplorer = { init, openFolder };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})(window);
