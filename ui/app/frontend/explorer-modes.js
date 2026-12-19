/* Modos especializados del Explorador: Compartir salas (H3/H4), Música
 * persistente + .m3u (H9-01..03), Fotos (H9-04), Lectura/Video (H9-05/06),
 * Pizarra Canvas (H10-02) y Constructor Modular de Plantillas (H10-04).
 */
(function (global) {
  'use strict';
  function C() { return (global.FischglasExplorer && global.FischglasExplorer._ctx) || {}; }
  function $(id) { return C().$(id); }
  function adapter() { return C().adapter(); }
  function toast(m) { return C().toast(m); }
  function fmtSize(b) { return C().fmtSize(b); }
  function iconFor(e) { return C().iconFor(e); }
  function openFile(e) { return C().openFile(e); }
  function loadCurrentDir(a) { return C().loadCurrentDir(a); }
  function getSt() { return C().st; }
  function currentFolderPath() {
    if (C().currentFolderPath) return C().currentFolderPath();
    return getSt() ? getSt().root : '';
  }

  async function askConfirm(title, msg, okLbl, danger) {
    if (global.SuisoShell && typeof global.SuisoShell.confirmDialog === 'function') {
      return global.SuisoShell.confirmDialog(title, msg, okLbl, danger);
    }
    return global.confirm(msg || title);
  }

  function modeHeader(titleText) {
    const row = document.createElement('div');
    row.className = 'ex-mode-head';
    const h = document.createElement('h3');
    h.textContent = titleText;
    const back = document.createElement('button');
    back.type = 'button';
    back.className = 'btn small';
    back.textContent = '✕ Cerrar modo';
    back.onclick = () => {
      if (global.FischglasExplorer && global.FischglasExplorer.setMode) global.FischglasExplorer.setMode('files');
    };
    row.append(h, back);
    return row;
  }

  // ---- Compartir salas locales/túnel ----
  async function renderSharePanel() {
    const host = $('ex-mode-panel');
    if (!host) return;
    host.textContent = '';

    const wrap = document.createElement('div');
    wrap.className = 'ex-mode-card';

    const title = modeHeader('Compartir carpeta en vivo (Salas y QR)');
    const note = document.createElement('p');
    note.className = 'muted-note';
    note.textContent = 'Cada sala abre su propio puerto de invitados en 127.0.0.1 con links separados para Ver y Editar, vencimiento, contraseña opcional, QR y sincronización en vivo.';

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
      const targetRoot = currentFolderPath();
      if (!targetRoot) { toast('Abrí una carpeta primero.'); return; }
      if (/^[A-Za-z]:[\\/]?$/.test(targetRoot) || targetRoot === '/') {
        toast('Entrá a una carpeta específica dentro del disco para compartir una sala.');
        return;
      }
      try {
        const scan = await adapter().shareScan(targetRoot);
        let allowSecrets = false;
        if ((scan.findings || []).length > 0) {
          const preview = scan.findings.slice(0, 3).map((f) => f.file + ' (' + f.pattern + ')').join('\n');
          if (!await askConfirm('Posibles secretos detectados', 'Detectamos ' + scan.findings.length + ' posible(s) secreto(s) en la carpeta: ' + preview + '. ¿Querés abrir la sala igual?', 'Abrir igual', true)) {
            return;
          }
          allowSecrets = true;
        }
        const res = await adapter().shareCreate({
          root: targetRoot,
          allowDownload: chkDl.input.checked,
          allowEditLink: chkEdit.input.checked,
          forceFollow: chkForce.input.checked,
          password: pwInp.value || '',
          ttlMinutes: Number(ttlInp.value) || 120,
          allowSecrets
        });
        getSt().activeRoomId = res.summary.id;
        renderCreatedLinks(linkResult, res);
        await refreshRooms(roomsList);
        toast('Sala abierta en puerto de invitados ' + res.summary.guestPort);
      } catch (err) {
        toast(err.message);
      }
    };

    btnCloseAll.onclick = async () => {
      await adapter().shareCloseAll();
      getSt().activeRoomId = '';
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
      getSt().rooms = out.rooms || [];
      container.textContent = '';
      if (!getSt().rooms.length) {
        const p = document.createElement('p');
        p.className = 'muted-note';
        p.textContent = 'No hay salas abiertas en este momento.';
        container.appendChild(p);
        return;
      }
      getSt().rooms.forEach((rm) => {
        const card = document.createElement('div');
        card.className = 'v-subpanel';
        const head = document.createElement('div');
        head.className = 'v-hist-row';
        const info = document.createElement('strong');
        info.textContent = rm.rootName + ' (' + rm.id + ') · 127.0.0.1:' + rm.guestPort + ' · ' + rm.guestCount + ' invitado(s)';
        const bSync = document.createElement('button');
        bSync.type = 'button'; bSync.className = 'pill-btn blue sm'; bSync.textContent = 'Presentar archivo actual';
        bSync.onclick = async () => {
          getSt().activeRoomId = rm.id;
          await syncActiveRoomPresenter(getSt().dir, getSt().activeFile ? getSt().activeFile.relPath : '', '');
          toast('Presentador sincronizado en sala ' + rm.id);
        };
        const bTun = document.createElement('button');
        bTun.type = 'button'; bTun.className = 'pill-btn silver sm'; bTun.textContent = 'Exponer con túnel';
        bTun.onclick = async () => {
          if (!await askConfirm('Exponer sala con túnel temporal', '¿Confirmás abrir un túnel temporal hacia internet para la sala ' + rm.id + ' (puerto 127.0.0.1:' + rm.guestPort + ')?', 'Abrir túnel', true)) return;
          try {
            const out = await adapter().shareTunnelStart(rm.id, 'quick', true);
            toast(out.publicUrl ? ('Túnel activo: ' + out.publicUrl) : ('Túnel iniciado' + (out.error ? ': ' + out.error : '')));
          } catch (err) { toast(err.message); }
        };
        const bClose = document.createElement('button');
        bClose.type = 'button'; bClose.className = 'pill-btn silver sm'; bClose.textContent = 'Cerrar sala';
        bClose.onclick = async () => {
          await adapter().shareClose(rm.id);
          if (getSt().activeRoomId === rm.id) getSt().activeRoomId = '';
          await refreshRooms(container);
          toast('Sala cerrada.');
        };
        head.append(info, bSync, bTun, bClose);
        if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
          const bYjs = document.createElement('button');
          bYjs.type = 'button';
          bYjs.className = 'pill-btn silver sm';
          bYjs.setAttribute('data-pack-launch', 'collab-yjs');
          bYjs.textContent = 'Edición simultánea (Yjs)';
          bYjs.title = 'Abrir Markdown, Kanban y Pizarra colaborativos en vivo sobre el relé Yjs de esta sala';
          bYjs.onclick = () => global.SuisoPacksUI.openSuiteOverlay('collab-yjs', {
            docId: 'room-' + rm.id,
            root: currentFolderPath(),
            toast
          });
          head.insertBefore(bYjs, bTun);
        }
        card.appendChild(head);

        if (global.SuisoShareLive && typeof global.SuisoShareLive.renderOwnerDashboard === 'function') {
          const liveHost = document.createElement('div');
          liveHost.className = 'suiso-room-live-host';
          liveHost.style.marginTop = '8px';
          const isExpanded = !getSt().activeRoomId || getSt().activeRoomId === rm.id;
          let mounted = false;
          const bLive = document.createElement('button');
          bLive.type = 'button';
          bLive.className = 'pill-btn blue sm';
          bLive.textContent = isExpanded ? '▾ Ocultar controles en vivo' : '▸ Ventana compartida en vivo';
          const mountLive = () => {
            if (mounted) return;
            mounted = true;
            global.SuisoShareLive.renderOwnerDashboard(liveHost, { roomId: rm.id });
          };
          bLive.onclick = () => {
            const hidden = liveHost.classList.toggle('hidden');
            bLive.textContent = hidden ? '▸ Ventana compartida en vivo' : '▾ Ocultar controles en vivo';
            if (!hidden) mountLive();
          };
          head.insertBefore(bLive, bTun);
          if (isExpanded) {
            mountLive();
          } else {
            liveHost.classList.add('hidden');
          }
          card.appendChild(liveHost);
        }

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
    if (!getSt().activeRoomId) return;
    try {
      await adapter().sharePresenter({ roomId: getSt().activeRoomId, relDir, relPath, position });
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
    const idx = getSt().musicQueue.findIndex((x) => x.relPath === entry.relPath);
    if (idx >= 0) {
      playMusicAt(idx);
    } else {
      getSt().musicQueue.push(entry);
      playMusicAt(getSt().musicQueue.length - 1);
    }
  }

  function playMusicAt(idx) {
    if (!getSt().musicQueue.length) return;
    getSt().musicIdx = ((idx % getSt().musicQueue.length) + getSt().musicQueue.length) % getSt().musicQueue.length;
    const tr = getSt().musicQueue[getSt().musicIdx];
    const bar = $('fg-music-bar');
    const audio = $('fg-music-audio');
    const lbl = $('fg-music-title');
    if (bar) bar.classList.remove('hidden');
    if (lbl) lbl.textContent = tr.name + ' (' + (getSt().musicIdx + 1) + '/' + getSt().musicQueue.length + ')';
    if (audio) {
      audio.src = adapter().fileURL(getSt().root, tr.relPath, false);
      audio.play().catch(() => {});
    }
    const cov = $('fg-music-cover');
    if (cov) { cov.src = ''; cov.classList.add('hidden'); }
    if (adapter().audioMeta) {
      adapter().audioMeta(getSt().root, tr.relPath).then((m) => {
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
    const res = await adapter().search(getSt().root, { dir: getSt().dir, category: 'audio', limit: 500 });
    getSt().musicQueue = res.entries || [];
    host.textContent = '';
    const card = document.createElement('div');
    card.className = 'ex-mode-card';
    const head = modeHeader('Modo Música (' + getSt().musicQueue.length + ' pistas)');
    const bar = document.createElement('div');
    bar.className = 'v-toolbar';
    const bPlayAll = document.createElement('button');
    bPlayAll.type = 'button'; bPlayAll.className = 'pill-btn green sm'; bPlayAll.textContent = 'Reproducir todo (' + getSt().musicQueue.length + ')';
    bPlayAll.onclick = () => playMusicAt(0);
    const bM3U = document.createElement('button');
    bM3U.type = 'button'; bM3U.className = 'pill-btn silver sm'; bM3U.textContent = 'Guardar lista .m3u';
    bM3U.onclick = async () => {
      if (!getSt().musicQueue.length) return;
      const m3u = '#EXTM3U\n' + getSt().musicQueue.map((e) => e.relPath).join('\n') + '\n';
      const rel = getSt().dir ? getSt().dir + '/lista-musica.m3u' : 'lista-musica.m3u';
      await adapter().saveText(getSt().root, rel, m3u, { note: 'lista M3U generada en Modo Música' });
      toast('Lista guardada en ' + rel);
      await loadCurrentDir(false);
    };
    bar.append(bPlayAll, bM3U);
    card.append(head, bar);
    getSt().musicQueue.forEach((tr, i) => {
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
    const res = await adapter().search(getSt().root, { dir: getSt().dir, category: 'image', limit: 400 });
    const photos = res.entries || [];
    host.textContent = '';
    const card = document.createElement('div');
    card.className = 'ex-mode-card';
    const head = modeHeader('Modo Fotos (' + photos.length + ')');
    let sIdx = 0;
    const bar = document.createElement('div');
    bar.className = 'v-toolbar';
    const bSlide = document.createElement('button');
    bSlide.type = 'button'; bSlide.className = 'pill-btn blue sm'; bSlide.textContent = 'Pase de diapositivas';
    bSlide.onclick = () => {
      if (getSt().slideTimer) {
        clearInterval(getSt().slideTimer); getSt().slideTimer = null;
        bSlide.textContent = 'Pase de diapositivas';
        return;
      }
      if (!photos.length) return;
      bSlide.textContent = 'Detener diapositivas';
      openFile(photos[sIdx]);
      getSt().slideTimer = setInterval(() => {
        sIdx = (sIdx + 1) % photos.length;
        openFile(photos[sIdx]);
      }, 3000);
    };
    bar.append(document.createTextNode(photos.length + ' foto(s)'), bSlide);
    const grid = document.createElement('div');
    grid.className = 'ex-photo-grid';
    photos.forEach((ph) => {
      const img = document.createElement('img');
      img.src = adapter().thumbURL
        ? adapter().thumbURL(getSt().root, ph.relPath)
        : adapter().fileURL(getSt().root, ph.relPath, false);
      img.alt = ph.name;
      img.loading = 'lazy';
      img.onclick = () => openFile(ph);
      grid.appendChild(img);
    });
    card.append(head, bar, grid);
    host.appendChild(card);
  }

  async function renderCategoryShelf(cat, titleText) {
    const host = $('ex-mode-panel');
    host.textContent = 'Buscando...';
    const list = [];
    for (const c of cat) {
      const res = await adapter().search(getSt().root, { dir: getSt().dir, category: c, limit: 300 });
      (res.entries || []).forEach((e) => list.push(e));
    }
    host.textContent = '';
    const card = document.createElement('div');
    card.className = 'ex-mode-card';
    card.appendChild(modeHeader(titleText + ' (' + list.length + ')'));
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
    const head = modeHeader('Pizarra interactiva');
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
      if (!getSt().root) { toast('Abrí una carpeta primero.'); return; }
      const name = 'pizarra-' + new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19) + '.png';
      const rel = getSt().dir ? getSt().dir + '/' + name : name;
      await adapter().saveBinary(getSt().root, rel, canvas.toDataURL('image/png'), { note: 'exportado desde Pizarra' });
      toast('Pizarra guardada en ' + rel);
      await loadCurrentDir(false);
    };

    card.append(head, bar, canvas);
    host.appendChild(card);
  }

  // Constructor modular de plantillas propias (H10-04)
  async function renderModularBuilder() {
    const host = $('ex-mode-panel');
    host.textContent = '';
    const card = document.createElement('div');
    card.className = 'ex-mode-card';
    const h = modeHeader('Constructor modular de plantillas');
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
      const targetRoot = currentFolderPath();
      if (!targetRoot || !adapter().builderList) return;
      const res = await adapter().builderList(targetRoot);
      savedList.textContent = '';
      (res.templates || []).forEach((t) => {
        const row = document.createElement('div');
        row.className = 'v-hist-row';
        row.textContent = '🧩 ' + t.name + ' [' + (t.modules || []).join(', ') + '] · ' + t.theme;
        savedList.appendChild(row);
      });
    }

    bSave.onclick = async () => {
      const targetRoot = currentFolderPath();
      if (!targetRoot) { toast('Abrí una carpeta primero.'); return; }
      try {
        const tpl = buildPayload();
        const fileSlug = tpl.name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'plantilla';
        const out = await adapter().builderSave(targetRoot, tpl, fileSlug + '.fg-template.json');
        toast('Plantilla guardada y exportada en ' + out.exportedPath);
        await loadSaved();
        await loadCurrentDir(false);
      } catch (e) { toast(e.message); }
    };
    bExport.onclick = async () => {
      const targetRoot = currentFolderPath();
      if (!targetRoot) { toast('Abrí una carpeta primero.'); return; }
      try {
        const tpl = buildPayload();
        const out = await adapter().builderExportHTML(targetRoot, tpl, 'pagina-modular.html');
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


  global.FischglasExplorerModes = {
    renderSharePanel,
    syncActiveRoomPresenter,
    startMusicFromEntry,
    playMusicAt,
    renderMusicMode,
    renderPhotosMode,
    renderCategoryShelf,
    renderWhiteboard,
    renderModularBuilder
  };
})(window);
