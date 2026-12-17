/* Registro modular de visores y editores (contrato de la Guía §3).
 * Contrato de módulo:
 * {
 *   id: string,
 *   nombre: string,
 *   extensiones: string[],
 *   puedeEditar: boolean,
 *   async abrir(contenedor, archivo, contexto) -> { irA(posicion), cerrar() }
 * }
 * Seguridad: todo texto proveniente del archivo se inserta con textContent;
 * HTML y SVG se muestran aislados dentro de <iframe sandbox=""> (H2-07).
 */
(function (global) {
  'use strict';

  const modules = [];

  function register(mod) {
    modules.push(mod);
  }

  function findForEntry(entry) {
    if (!entry) return modules.find((m) => m.id === 'unsupported');
    const byId = modules.find((m) => m.id === entry.viewerId);
    if (byId) return byId;
    const ext = (entry.ext || '').toLowerCase();
    const byExt = modules.find((m) => Array.isArray(m.extensiones) && m.extensiones.includes(ext));
    return byExt || modules.find((m) => m.id === 'unsupported');
  }

  function el(tag, attrs, text) {
    const node = document.createElement(tag);
    if (attrs) {
      Object.keys(attrs).forEach((k) => {
        if (k === 'className') node.className = attrs[k];
        else if (k === 'style' && typeof attrs[k] === 'object') Object.assign(node.style, attrs[k]);
        else if (k.startsWith('on') && typeof attrs[k] === 'function') node.addEventListener(k.slice(2), attrs[k]);
        else node.setAttribute(k, attrs[k]);
      });
    }
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function fmtSize(bytes) {
    if (!bytes) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB'];
    let v = bytes;
    let i = 0;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return (i === 0 ? v : v.toFixed(1)) + ' ' + units[i];
  }

  // 1. IMÁGENES + EDITOR CANVAS + LIMPIEZA EXIF/GPS (H2-01, H2-05, PEC-807)
  register({
    id: 'image',
    nombre: 'Imagen',
    extensiones: ['.png', '.jpg', '.jpeg', '.webp', '.gif', '.bmp', '.ico', '.avif'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = '';
      const bar = el('div', { className: 'v-toolbar' });
      const btnEdit = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Editar imagen (Canvas)');
      const btnMeta = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Metadatos / GPS');
      const status = el('span', { className: 'muted-note' });
      bar.append(btnEdit, btnMeta, status);

      const stage = el('div', { className: 'v-image-stage' });
      const img = el('img', { src: archivo.url, alt: archivo.name, className: 'v-image-preview' });
      stage.appendChild(img);
      const editorBox = el('div', { className: 'v-subpanel hidden' });
      const metaBox = el('div', { className: 'v-subpanel hidden' });
      contenedor.append(bar, stage, editorBox, metaBox);

      let editOpen = false;
      btnEdit.onclick = () => {
        editOpen = !editOpen;
        editorBox.classList.toggle('hidden', !editOpen);
        if (!editOpen) return;
        editorBox.textContent = '';

        const canvas = el('canvas', { className: 'v-canvas' });
        const c2d = canvas.getContext('2d');
        const state = { rot: 0, scale: 100, filter: 'none', crop: 0, format: 'image/png' };

        function redraw() {
          if (!img.naturalWidth) return;
          const w0 = img.naturalWidth;
          const h0 = img.naturalHeight;
          const inset = Math.round(Math.min(w0, h0) * (state.crop / 200));
          const sx = inset, sy = inset, sw = Math.max(1, w0 - inset * 2), sh = Math.max(1, h0 - inset * 2);
          const sc = state.scale / 100;
          const dw = Math.max(1, Math.round(sw * sc));
          const dh = Math.max(1, Math.round(sh * sc));
          const swap = state.rot % 180 !== 0;
          canvas.width = swap ? dh : dw;
          canvas.height = swap ? dw : dh;
          c2d.save();
          c2d.filter = state.filter;
          c2d.translate(canvas.width / 2, canvas.height / 2);
          c2d.rotate((state.rot * Math.PI) / 180);
          c2d.drawImage(img, sx, sy, sw, sh, -dw / 2, -dh / 2, dw, dh);
          c2d.restore();
          status.textContent = canvas.width + ' × ' + canvas.height + ' px';
        }

        const controls = el('div', { className: 'v-toolbar' });
        const bRot = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Rotar 90°');
        bRot.onclick = () => { state.rot = (state.rot + 90) % 360; redraw(); };

        const selFilter = el('select', { className: 'aero-select sm' });
        [
          ['none', 'Sin filtro'],
          ['grayscale(100%)', 'Blanco y negro'],
          ['sepia(85%)', 'Sepia'],
          ['contrast(125%) saturate(115%)', 'Vívido'],
          ['brightness(115%)', 'Más luz'],
          ['invert(100%)', 'Invertir']
        ].forEach(([val, lbl]) => selFilter.appendChild(el('option', { value: val }, lbl)));
        selFilter.onchange = () => { state.filter = selFilter.value; redraw(); };

        const rngScale = el('input', { type: 'range', min: '25', max: '150', value: '100', title: 'Redimensionar %' });
        rngScale.oninput = () => { state.scale = Number(rngScale.value); redraw(); };

        const rngCrop = el('input', { type: 'range', min: '0', max: '40', value: '0', title: 'Recortar borde %' });
        rngCrop.oninput = () => { state.crop = Number(rngCrop.value); redraw(); };

        const selFmt = el('select', { className: 'aero-select sm' });
        [['image/png', 'PNG'], ['image/jpeg', 'JPEG'], ['image/webp', 'WebP']].forEach(([v, l]) =>
          selFmt.appendChild(el('option', { value: v }, l))
        );
        selFmt.onchange = () => { state.format = selFmt.value; };

        const bSaveCopy = el('button', { className: 'pill-btn green sm', type: 'button' }, 'Guardar copia editada');
        bSaveCopy.onclick = async () => {
          const dataURL = canvas.toDataURL(state.format, 0.92);
          if (state.format === 'image/webp' && !dataURL.startsWith('data:image/webp')) {
            ctx.notificar('Este navegador no soporta exportar WebP; probá PNG o JPEG.');
            return;
          }
          const extMap = { 'image/png': '.png', 'image/jpeg': '.jpg', 'image/webp': '.webp' };
          const stem = archivo.relPath.replace(/\.[^/.]+$/, '');
          const copyPath = stem + '-editada' + (extMap[state.format] || '.png');
          await ctx.adapter.saveBinary(ctx.root, copyPath, dataURL, { note: 'imagen editada con Canvas' });
          ctx.notificar('Copia guardada en ' + copyPath + ' (original intacto).');
          if (ctx.onRefresh) ctx.onRefresh();
        };

        controls.append(
          bRot,
          el('label', { className: 'v-mini-lbl' }, 'Tamaño'), rngScale,
          el('label', { className: 'v-mini-lbl' }, 'Recorte'), rngCrop,
          selFilter, selFmt, bSaveCopy
        );
        editorBox.append(controls, canvas);
        if (img.complete) redraw();
        else img.onload = redraw;
      };

      btnMeta.onclick = async () => {
        metaBox.classList.remove('hidden');
        metaBox.textContent = 'Analizando metadatos...';
        try {
          const rep = await ctx.adapter.imageMeta(ctx.root, archivo.relPath);
          metaBox.textContent = '';
          metaBox.appendChild(el('p', {}, 'Formato: ' + rep.format.toUpperCase() + ' · EXIF: ' + (rep.hasExif ? 'Sí' : 'No') + ' · GPS: ' + (rep.hasGps ? 'Posible ubicación detectada' : 'No detectado')));
          metaBox.appendChild(el('p', { className: 'muted-note' }, 'Bloques encontrados: ' + (rep.metadataBlocks.length ? rep.metadataBlocks.join(', ') : 'ninguno')));
          if (rep.metadataBlocks.length) {
            const btnStrip = el('button', { className: 'pill-btn blue sm', type: 'button' }, 'Crear copia sin ubicación ni metadatos');
            btnStrip.onclick = async () => {
              const out = await ctx.adapter.stripMeta(ctx.root, archivo.relPath, '');
              ctx.notificar('Copia limpia guardada: ' + out.strippedRelPath + ' (bloques restantes: ' + (out.remainingBlocks || []).length + ')');
              if (ctx.onRefresh) ctx.onRefresh();
            };
            metaBox.appendChild(btnStrip);
          }
        } catch (err) {
          metaBox.textContent = err.message;
        }
      };

      return { irA() {}, cerrar() {} };
    }
  });

  // 2. TEXTO / CÓDIGO / MARKDOWN / JSON / CSV (H2-01, H2-04, H7-07)
  async function openTextBased(contenedor, archivo, ctx, kind) {
    contenedor.textContent = 'Cargando...';
    const text = await ctx.adapter.readText(ctx.root, archivo.relPath);
    contenedor.textContent = '';

    const bar = el('div', { className: 'v-toolbar' });
    const btnToggleEdit = el('button', { className: 'pill-btn blue sm', type: 'button' }, 'Editar');
    const btnSave = el('button', { className: 'pill-btn green sm hidden', type: 'button' }, 'Guardar (con respaldo)');
    const btnHistory = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Historial');
    const info = el('span', { className: 'muted-note' }, fmtSize(archivo.size));
    bar.append(btnToggleEdit, btnSave, btnHistory);

    let extraBtn = null;
    if (kind === 'json') {
      extraBtn = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Formatear JSON');
      bar.appendChild(extraBtn);
    }
    bar.appendChild(info);

    const viewPane = el('div', { className: 'v-text-pane' });
    const editArea = el('textarea', { className: 'v-code-editor hidden', spellcheck: 'false' });
    editArea.value = text;
    const histPane = el('div', { className: 'v-subpanel hidden' });

    function renderPreview(raw) {
      viewPane.textContent = '';
      if (kind === 'markdown') {
        renderSafeMarkdown(viewPane, raw);
      } else if (kind === 'csv') {
        renderCSVTable(viewPane, raw, archivo.ext === '.tsv' ? '\t' : ',');
      } else if (kind === 'json') {
        const pre = el('pre', { className: 'v-pre' });
        try {
          pre.textContent = JSON.stringify(JSON.parse(raw), null, 2);
          info.textContent = 'JSON válido · ' + fmtSize(raw.length);
        } catch (e) {
          pre.textContent = raw;
          info.textContent = 'JSON con error: ' + e.message;
        }
        viewPane.appendChild(pre);
      } else {
        const pre = el('pre', { className: 'v-pre' }, raw);
        viewPane.appendChild(pre);
      }
    }

    renderPreview(text);
    let editing = false;
    let currentVersion = archivo.version || '';

    btnToggleEdit.onclick = () => {
      editing = !editing;
      viewPane.classList.toggle('hidden', editing);
      editArea.classList.toggle('hidden', !editing);
      btnSave.classList.toggle('hidden', !editing);
      btnToggleEdit.textContent = editing ? 'Ver vista previa' : 'Editar';
      if (!editing) renderPreview(editArea.value);
    };

    if (extraBtn) {
      extraBtn.onclick = () => {
        try {
          const pretty = JSON.stringify(JSON.parse(editArea.value), null, 2);
          editArea.value = pretty;
          renderPreview(pretty);
          ctx.notificar('JSON formateado y validado.');
        } catch (e) {
          ctx.notificar('JSON inválido: ' + e.message);
        }
      };
    }

    btnSave.onclick = async () => {
      try {
        const res = await ctx.adapter.saveText(ctx.root, archivo.relPath, editArea.value, {
          expectedVersion: currentVersion,
          keepConflictCopy: true,
          note: 'edición manual'
        });
        if (res.conflict) {
          ctx.notificar('Conflicto detectado: se guardó copia paralela en ' + res.conflictCopyPath);
        } else {
          currentVersion = res.entry.version;
          ctx.notificar('Guardado con copia de seguridad previa en historial.');
          renderPreview(editArea.value);
        }
        if (ctx.onRefresh) ctx.onRefresh();
      } catch (err) {
        ctx.notificar('Error al guardar: ' + err.message);
      }
    };

    btnHistory.onclick = async () => {
      histPane.classList.toggle('hidden');
      if (histPane.classList.contains('hidden')) return;
      histPane.textContent = 'Cargando historial...';
      try {
        const out = await ctx.adapter.history(ctx.root, archivo.relPath);
        histPane.textContent = '';
        const list = out.history || [];
        if (!list.length) {
          histPane.appendChild(el('p', { className: 'muted-note' }, 'Todavía no hay versiones anteriores guardadas.'));
          return;
        }
        list.forEach((h) => {
          const row = el('div', { className: 'v-hist-row' });
          row.appendChild(el('span', {}, h.savedAt + ' · ' + (h.author || 'local') + ' · ' + fmtSize(h.size) + (h.note ? ' · ' + h.note : '')));
          const bRest = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Restaurar');
          bRest.onclick = async () => {
            await ctx.adapter.restoreHistory(ctx.root, archivo.relPath, h.versionId);
            const fresh = await ctx.adapter.readText(ctx.root, archivo.relPath);
            editArea.value = fresh;
            renderPreview(fresh);
            ctx.notificar('Versión restaurada (se respaldó el estado previo).');
          };
          row.appendChild(bRest);
          histPane.appendChild(row);
        });
      } catch (err) {
        histPane.textContent = err.message;
      }
    };

    // Recordar scroll en Modo Lectura + reportar posición al presentador.
    const scrollKey = 'fg_scroll_' + archivo.relPath;
    viewPane.onscroll = () => {
      const pct = viewPane.scrollHeight > viewPane.clientHeight
        ? Math.round((viewPane.scrollTop / (viewPane.scrollHeight - viewPane.clientHeight)) * 100)
        : 0;
      try { localStorage.setItem(scrollKey, String(pct)); } catch {}
      if (ctx.informarPosicion) ctx.informarPosicion('scroll=' + pct);
    };

    contenedor.append(bar, histPane, viewPane, editArea);

    try {
      const savedPct = Number(localStorage.getItem(scrollKey) || '0');
      if (savedPct > 0) {
        setTimeout(() => {
          viewPane.scrollTop = Math.round(((viewPane.scrollHeight - viewPane.clientHeight) * savedPct) / 100);
        }, 40);
      }
    } catch {}

    return {
      irA(pos) {
        if (typeof pos === 'string' && pos.startsWith('scroll=')) {
          const pct = Number(pos.slice(7)) || 0;
          viewPane.scrollTop = Math.round(((viewPane.scrollHeight - viewPane.clientHeight) * pct) / 100);
        }
      },
      cerrar() {}
    };
  }

  function renderSafeMarkdown(container, raw) {
    const lines = raw.replace(/\r\n/g, '\n').split('\n');
    let inCode = false;
    let codeBuf = [];
    lines.forEach((line) => {
      if (line.trim().startsWith('```')) {
        if (inCode) {
          container.appendChild(el('pre', { className: 'v-pre' }, codeBuf.join('\n')));
          codeBuf = [];
          inCode = false;
        } else {
          inCode = true;
        }
        return;
      }
      if (inCode) { codeBuf.push(line); return; }
      if (/^###\s+/.test(line)) container.appendChild(el('h3', {}, line.replace(/^###\s+/, '')));
      else if (/^##\s+/.test(line)) container.appendChild(el('h2', {}, line.replace(/^##\s+/, '')));
      else if (/^#\s+/.test(line)) container.appendChild(el('h1', {}, line.replace(/^#\s+/, '')));
      else if (/^[-*]\s+/.test(line)) container.appendChild(el('div', { className: 'v-md-li' }, '• ' + line.replace(/^[-*]\s+/, '')));
      else if (/^>\s+/.test(line)) container.appendChild(el('blockquote', { className: 'v-quote' }, line.replace(/^>\s+/, '')));
      else if (line.trim() === '') container.appendChild(el('div', { style: { height: '8px' } }));
      else container.appendChild(el('p', {}, line));
    });
    if (inCode && codeBuf.length) container.appendChild(el('pre', { className: 'v-pre' }, codeBuf.join('\n')));
  }

  function renderCSVTable(container, raw, sep) {
    const filter = el('input', { type: 'search', className: 'aero-input sm', placeholder: 'Filtrar filas...' });
    const wrap = el('div', { className: 'v-table-wrap' });
    const rows = raw.replace(/\r\n/g, '\n').split('\n').filter(Boolean).slice(0, 1000).map((r) => r.split(sep));
    function draw(q) {
      wrap.textContent = '';
      const table = el('table', { className: 'v-table' });
      const needle = (q || '').toLowerCase();
      rows.forEach((cols, idx) => {
        if (idx > 0 && needle && !cols.join(' ').toLowerCase().includes(needle)) return;
        const tr = el('tr');
        cols.forEach((c) => tr.appendChild(el(idx === 0 ? 'th' : 'td', {}, c.replace(/^"|"$/g, ''))));
        table.appendChild(tr);
      });
      wrap.appendChild(table);
    }
    filter.oninput = () => draw(filter.value);
    draw('');
    container.append(filter, wrap);
  }

  register({ id: 'text', nombre: 'Texto y código', extensiones: ['.txt', '.log', '.js', '.go', '.py', '.css', '.xml', '.yml', '.yaml', '.ini', '.sql', '.sh', '.ps1'], puedeEditar: true, abrir: (c, a, ctx) => openTextBased(c, a, ctx, 'text') });
  register({ id: 'markdown', nombre: 'Markdown', extensiones: ['.md', '.markdown'], puedeEditar: true, abrir: (c, a, ctx) => openTextBased(c, a, ctx, 'markdown') });
  register({ id: 'json', nombre: 'JSON', extensiones: ['.json', '.jsonl'], puedeEditar: true, abrir: (c, a, ctx) => openTextBased(c, a, ctx, 'json') });
  register({ id: 'csv', nombre: 'CSV / TSV', extensiones: ['.csv', '.tsv'], puedeEditar: true, abrir: (c, a, ctx) => openTextBased(c, a, ctx, 'csv') });

  // 3. PDF + ROTAR, SEPARAR Y UNIR SIN PISAR ORIGINAL (FG-102 / H2-03 / H5-05)
  register({
    id: 'pdf',
    nombre: 'PDF',
    extensiones: ['.pdf'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = '';
      const bar = el('div', { className: 'v-toolbar' });
      const infoLbl = el('span', { className: 'muted-note' }, 'Visor PDF local sin internet');
      const dl = el('a', { href: ctx.adapter.fileURL(ctx.root, archivo.relPath, true), className: 'pill-btn silver sm' }, 'Descargar');
      bar.append(infoLbl, dl);

      if (ctx.adapter.pdfInspect) {
        const bRot = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Rotar 90° (copia)');
        const bSplit = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Extraer páginas');
        const bMerge = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Unir con otro PDF');

        bRot.onclick = async () => {
          try {
            const raw = prompt('Páginas a rotar 90° (ej. 1,2 o vacío para todas):', '');
            if (raw === null) return;
            const pages = raw.trim() ? raw.split(',').map((s) => Number(s.trim())).filter((n) => n > 0) : [];
            const res = await ctx.adapter.pdfRotate(ctx.root, archivo.relPath, 90, pages, '');
            ctx.notificar('PDF rotado guardado en ' + res.entry.relPath + ' (original intacto).');
            if (ctx.onRefresh) ctx.onRefresh();
          } catch (e) { ctx.notificar(e.message); }
        };
        bSplit.onclick = async () => {
          try {
            const raw = prompt('¿Qué páginas querés extraer? (ej. 1,2):', '1');
            if (!raw) return;
            const pages = raw.split(',').map((s) => Number(s.trim())).filter((n) => n > 0);
            const res = await ctx.adapter.pdfSplit(ctx.root, archivo.relPath, pages, '');
            ctx.notificar('PDF separado guardado en ' + res.entry.relPath + ' (original intacto).');
            if (ctx.onRefresh) ctx.onRefresh();
          } catch (e) { ctx.notificar(e.message); }
        };
        bMerge.onclick = async () => {
          try {
            const other = prompt('Ruta relativa del segundo PDF a unir detrás de ' + archivo.relPath + ':');
            if (!other || !other.trim()) return;
            const res = await ctx.adapter.pdfMerge(ctx.root, [archivo.relPath, other.trim()], '');
            ctx.notificar('PDF unido guardado en ' + res.entry.relPath + ' (originales intactos).');
            if (ctx.onRefresh) ctx.onRefresh();
          } catch (e) { ctx.notificar(e.message); }
        };
        bar.append(bRot, bSplit, bMerge);

        const warnBanner = el('div', { className: 'aero-callout-blue', style: 'display:none' });
        contenedor.appendChild(warnBanner);

        ctx.adapter.pdfInspect(ctx.root, archivo.relPath).then((pi) => {
          if (pi && pi.unsupportedReason) {
            warnBanner.style.display = '';
            warnBanner.textContent = pi.unsupportedReason;
            bRot.disabled = true;
            bSplit.disabled = true;
            bMerge.disabled = true;
          }
          if (pi && pi.pageCount > 0) {
            infoLbl.textContent = 'PDF ' + pi.version + ' · ' + pi.pageCount + ' pág.' + (pi.usesObjectStream ? ' (ObjStm)' : '');
          }
        }).catch(() => {});
      }

      const obj = el('object', { data: archivo.url, type: 'application/pdf', className: 'v-pdf-frame' });
      const fallback = el('div', { className: 'v-subpanel' });
      fallback.append(
        el('p', {}, 'Este navegador no tiene visor PDF embebido. Podés descargarlo o abrirlo con tu visor habitual.'),
        el('a', { href: ctx.adapter.fileURL(ctx.root, archivo.relPath, true), className: 'pill-btn blue sm' }, 'Descargar ' + archivo.name)
      );
      obj.appendChild(fallback);
      contenedor.append(bar, obj);
      return { irA() {}, cerrar() {} };
    }
  });

  // 4. AUDIO Y VIDEO CON AVISO DE FORMATO NO SOPORTADO Y SUBTÍTULOS (H2-02, H9-06)
  register({
    id: 'audio',
    nombre: 'Audio',
    extensiones: ['.mp3', '.wav', '.ogg', '.oga', '.m4a', '.flac', '.aac', '.opus'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = '';
      const msg = el('div', { className: 'muted-note' }, 'Reproducción local directa (' + fmtSize(archivo.size) + ')');
      const audio = el('audio', { controls: 'true', src: archivo.url, style: { width: '100%', marginTop: '12px' } });
      audio.onerror = () => { msg.textContent = 'Este formato de audio no está soportado por el navegador.'; };
      const btnQueue = el('button', { className: 'pill-btn blue sm', type: 'button', style: { marginTop: '10px' } }, 'Enviar a la barra de Modo Música');
      btnQueue.onclick = () => { if (ctx.onPlayAudio) ctx.onPlayAudio(archivo); };
      contenedor.append(msg, audio, btnQueue);
      return {
        irA(pos) { if (String(pos).startsWith('t=')) audio.currentTime = Number(String(pos).slice(2)) || 0; },
        cerrar() { audio.pause(); }
      };
    }
  });

  register({
    id: 'video',
    nombre: 'Video',
    extensiones: ['.mp4', '.webm', '.ogv', '.mov', '.mkv'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = '';
      const bar = el('div', { className: 'v-toolbar' });
      const msg = el('span', { className: 'muted-note' }, 'Reproductor local (' + fmtSize(archivo.size) + ')');
      const btnSub = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Cargar subtítulos (.srt / .vtt)');
      bar.append(msg, btnSub);

      const video = el('video', { controls: 'true', src: archivo.url, className: 'v-video-player' });
      video.onerror = () => { msg.textContent = 'Este formato o códec de video no está soportado por el navegador.'; };
      const resumeKey = 'fg_video_' + archivo.relPath;
      let trackObjectUrl = '';

      async function attachSubtitles(subRelPath) {
        const raw = await ctx.adapter.readText(ctx.root, subRelPath);
        let vtt = raw.replace(/\r\n/g, '\n');
        if (!vtt.trim().startsWith('WEBVTT')) {
          vtt = 'WEBVTT\n\n' + vtt.replace(/(\d{2}:\d{2}:\d{2}),(\d{3})/g, '$1.$2');
        }
        if (trackObjectUrl) URL.revokeObjectURL(trackObjectUrl);
        trackObjectUrl = URL.createObjectURL(new Blob([vtt], { type: 'text/vtt' }));
        video.querySelectorAll('track').forEach((tr) => tr.remove());
        const tr = document.createElement('track');
        tr.kind = 'subtitles';
        tr.label = subRelPath.split('/').pop();
        tr.default = true;
        tr.src = trackObjectUrl;
        video.appendChild(tr);
        ctx.notificar('Subtítulos cargados: ' + tr.label);
      }

      btnSub.onclick = async () => {
        const guess = archivo.relPath.replace(/\.[^/.]+$/, '.srt');
        const pathSub = prompt('Ruta relativa del archivo .srt o .vtt:', guess);
        if (!pathSub || !pathSub.trim()) return;
        try { await attachSubtitles(pathSub.trim()); } catch (e) { ctx.notificar('No se pudieron cargar subtítulos: ' + e.message); }
      };

      video.onloadedmetadata = () => {
        try {
          const t = Number(localStorage.getItem(resumeKey) || '0');
          if (t > 2 && t < (video.duration || 0) - 2) video.currentTime = t;
        } catch {}
      };
      video.ontimeupdate = () => {
        try { localStorage.setItem(resumeKey, String(Math.floor(video.currentTime))); } catch {}
      };
      contenedor.append(bar, video);
      return {
        irA(pos) { if (String(pos).startsWith('t=')) video.currentTime = Number(String(pos).slice(2)) || 0; },
        cerrar() { video.pause(); if (trackObjectUrl) URL.revokeObjectURL(trackObjectUrl); }
      };
    }
  });

  // 5. HTML Y SVG AISLADOS SIN RIESGO (H2-07)
  register({
    id: 'isolated-web',
    nombre: 'HTML / SVG aislado',
    extensiones: ['.html', '.htm', '.svg'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = '';
      const notice = el('div', { className: 'aero-callout-blue' }, 'Vista aislada (sandbox): este archivo no puede leer tu sesión, cookies ni llamar al motor.');
      const bar = el('div', { className: 'v-toolbar' });
      const btnCode = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Ver / editar código fuente');
      bar.appendChild(btnCode);
      const iframe = el('iframe', { sandbox: '', src: archivo.url, className: 'v-pdf-frame', title: archivo.name });
      contenedor.append(notice, bar, iframe);
      btnCode.onclick = () => openTextBased(contenedor, archivo, ctx, 'text');
      return { irA() {}, cerrar() {} };
    }
  });

  // 6. ARCHIVOS COMPRIMIDOS ZIP/TAR/GZ Y APK (H2-06, H7-06)
  async function openArchiveOrAPK(contenedor, archivo, ctx) {
    contenedor.textContent = 'Leyendo contenido comprimido...';
    const data = await ctx.adapter.archiveList(ctx.root, archivo.relPath);
    contenedor.textContent = '';
    const head = el('div', { className: 'v-toolbar' });
    head.appendChild(el('strong', {}, data.format.toUpperCase() + ' · ' + data.totalFiles + ' archivo(s) · ' + fmtSize(data.totalBytes)));
    if (data.format === 'zip') {
      const btnExt = el('button', { className: 'pill-btn green sm', type: 'button' }, 'Extraer en carpeta nueva');
      btnExt.onclick = async () => {
        const dest = archivo.relPath.replace(/\.zip$/i, '') + '-extraido';
        try {
          const out = await ctx.adapter.archiveExtract(ctx.root, archivo.relPath, dest, false);
          ctx.notificar('Extraídos ' + (out.extracted || []).length + ' archivos en ' + out.destRelDir);
          if (ctx.onRefresh) ctx.onRefresh();
        } catch (e) {
          ctx.notificar('Extracción bloqueada: ' + e.message);
        }
      };
      head.appendChild(btnExt);
    }
    contenedor.appendChild(head);
    if (data.apkSummary) {
      const a = data.apkSummary;
      const card = el('div', { className: 'v-subpanel' });
      if (a.packageName) {
        card.appendChild(el('strong', {}, 'Paquete: ' + a.packageName + (a.versionName ? ' (v' + a.versionName + ')' : '')));
      }
      card.append(
        el('p', {}, 'AndroidManifest.xml: ' + (a.hasManifest ? 'Presente' : 'Ausente') + ' · DEX: ' + a.dexCount + ' · ABIs nativas: ' + ((a.nativeAbis || []).join(', ') || 'ninguna')),
        el('p', { className: 'muted-note' }, a.note)
      );
      if ((a.permissions || []).length) {
        card.appendChild(el('strong', {}, 'Permisos declarados (' + a.permissions.length + '):'));
        const ul = el('ul', { style: { margin: '6px 0 0 18px', fontSize: '12.5px' } });
        a.permissions.forEach((p) => ul.appendChild(el('li', {}, p)));
        card.appendChild(ul);
      }
      contenedor.appendChild(card);
    }
    (data.warnings || []).forEach((w) => contenedor.appendChild(el('div', { className: 'aero-callout-red' }, 'Aviso: ' + w)));
    const tbl = el('table', { className: 'v-table' });
    const th = el('tr');
    ['Entrada', 'Tamaño', 'Estado'].forEach((t) => th.appendChild(el('th', {}, t)));
    tbl.appendChild(th);
    (data.entries || []).slice(0, 500).forEach((it) => {
      const tr = el('tr');
      tr.append(
        el('td', {}, it.name),
        el('td', {}, it.isDir ? 'carpeta' : fmtSize(it.size)),
        el('td', {}, it.safe ? 'OK' : ('Bloqueado: ' + it.warning))
      );
      tbl.appendChild(tr);
    });
    contenedor.appendChild(el('div', { className: 'v-table-wrap' }));
    contenedor.lastChild.appendChild(tbl);
    return { irA() {}, cerrar() {} };
  }
  register({ id: 'archive', nombre: 'ZIP / TAR / GZ', extensiones: ['.zip', '.tar', '.gz', '.tgz'], puedeEditar: false, abrir: openArchiveOrAPK });
  register({ id: 'apk', nombre: 'Inspector APK', extensiones: ['.apk'], puedeEditar: false, abrir: openArchiveOrAPK });

  // 6b. LECTOR EPUB Y CÓMICS CBZ CON MEMORIA DE PÁGINA (H9-05)
  register({
    id: 'epub',
    nombre: 'Libro EPUB',
    extensiones: ['.epub'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Abriendo libro EPUB...';
      const book = await ctx.adapter.readEPUB(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const memKey = 'fg_epub_' + archivo.relPath;
      let chIdx = Math.max(0, Math.min((book.chapters || []).length - 1, Number(localStorage.getItem(memKey) || '0')));
      let fontPx = 15;

      const bar = el('div', { className: 'v-toolbar' });
      const bPrev = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Anterior');
      const sel = el('select', { className: 'aero-select sm' });
      (book.chapters || []).forEach((ch, i) => sel.appendChild(el('option', { value: String(i) }, (i + 1) + '. ' + ch.title)));
      const bNext = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Siguiente ›');
      const bDec = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'A−');
      const bInc = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'A+');
      bar.append(el('strong', {}, book.title + (book.author ? ' — ' + book.author : '')), bPrev, sel, bNext, bDec, bInc);

      const reader = el('div', { className: 'v-text-pane v-subpanel', style: { lineHeight: '1.65', fontSize: fontPx + 'px' } });
      function showChapter(i) {
        if (!book.chapters || !book.chapters.length) { reader.textContent = 'Libro sin capítulos legibles.'; return; }
        chIdx = Math.max(0, Math.min(book.chapters.length - 1, i));
        sel.value = String(chIdx);
        try { localStorage.setItem(memKey, String(chIdx)); } catch {}
        reader.textContent = '';
        reader.appendChild(el('h3', {}, book.chapters[chIdx].title));
        (book.chapters[chIdx].text || '').split('\n\n').forEach((para) => reader.appendChild(el('p', {}, para)));
        reader.scrollTop = 0;
        if (ctx.informarPosicion) ctx.informarPosicion('chapter=' + chIdx);
      }
      bPrev.onclick = () => showChapter(chIdx - 1);
      bNext.onclick = () => showChapter(chIdx + 1);
      sel.onchange = () => showChapter(Number(sel.value));
      bDec.onclick = () => { fontPx = Math.max(12, fontPx - 2); reader.style.fontSize = fontPx + 'px'; };
      bInc.onclick = () => { fontPx = Math.min(26, fontPx + 2); reader.style.fontSize = fontPx + 'px'; };
      contenedor.append(bar, reader);
      showChapter(chIdx);
      return {
        irA(pos) { if (String(pos).startsWith('chapter=')) showChapter(Number(String(pos).slice(8)) || 0); },
        cerrar() {}
      };
    }
  });

  register({
    id: 'cbz',
    nombre: 'Cómic CBZ',
    extensiones: ['.cbz'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Abriendo cómic...';
      const cb = await ctx.adapter.listCBZ(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const memKey = 'fg_cbz_' + archivo.relPath;
      let page = Math.max(0, Math.min(Math.max(0, cb.pageCount - 1), Number(localStorage.getItem(memKey) || '0')));
      let cascade = false;

      const bar = el('div', { className: 'v-toolbar' });
      const bPrev = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Anterior');
      const lbl = el('strong');
      const bNext = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Siguiente ›');
      const bMode = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Modo cascada');
      bar.append(bPrev, lbl, bNext, bMode);

      const stage = el('div', { className: 'v-image-stage' });
      function draw() {
        stage.textContent = '';
        if (!cb.pageCount) { stage.textContent = 'No se encontraron páginas de imagen en el CBZ.'; return; }
        lbl.textContent = 'Página ' + (page + 1) + ' / ' + cb.pageCount;
        try { localStorage.setItem(memKey, String(page)); } catch {}
        if (cascade) {
          for (let i = 0; i < Math.min(cb.pageCount, 80); i++) {
            stage.appendChild(el('img', { src: ctx.adapter.cbzPageURL(ctx.root, archivo.relPath, i), alt: 'Página ' + (i + 1), className: 'v-image-preview', loading: 'lazy', style: { display: 'block', margin: '0 auto 10px' } }));
          }
        } else {
          stage.appendChild(el('img', { src: ctx.adapter.cbzPageURL(ctx.root, archivo.relPath, page), alt: 'Página ' + (page + 1), className: 'v-image-preview' }));
        }
        if (ctx.informarPosicion) ctx.informarPosicion('page=' + page);
      }
      bPrev.onclick = () => { if (page > 0) { page--; draw(); } };
      bNext.onclick = () => { if (page < cb.pageCount - 1) { page++; draw(); } };
      bMode.onclick = () => { cascade = !cascade; bMode.textContent = cascade ? 'Modo página' : 'Modo cascada'; draw(); };
      contenedor.append(bar, stage);
      draw();
      return {
        irA(pos) { if (String(pos).startsWith('page=')) { page = Math.max(0, Math.min(cb.pageCount - 1, Number(String(pos).slice(5)) || 0)); draw(); } },
        cerrar() {}
      };
    }
  });

  // 7. OFFICE OOXML PURO (EXCEL .xlsx, WORD .docx, POWERPOINT .pptx — H5-01..H5-08)
  register({
    id: 'xlsx',
    nombre: 'Excel (.xlsx)',
    extensiones: ['.xlsx'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Leyendo libro Excel...';
      const wb = await ctx.adapter.readXLSX(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      if (wb.hasFormulas || wb.formulaNote) {
        contenedor.appendChild(el('div', { className: 'aero-callout-blue' }, wb.formulaNote || 'Excel no recalcula fórmulas: se muestran los valores cacheados y las fórmulas se conservan intactas.'));
      }
      const pendingEdits = new Map();
      const tabs = el('div', { className: 'v-toolbar' });
      const btnSave = el('button', { className: 'pill-btn green sm', type: 'button' }, 'Guardar celdas editadas');
      const sheetHost = el('div', { className: 'v-table-wrap' });
      let activeIdx = 0;

      function renderSheet(idx) {
        activeIdx = idx;
        sheetHost.textContent = '';
        const sh = wb.sheets[idx];
        if (!sh) return;
        const tbl = el('table', { className: 'v-table' });
        (sh.rows || []).forEach((row) => {
          const tr = el('tr');
          row.forEach((cell) => {
            const td = el('td', { title: cell.ref + (cell.hasFormula ? ' (fórmula protegida: =' + cell.formula + ')' : '') });
            const inp = el('input', {
              className: 'v-cell-input' + (cell.hasFormula ? ' v-cell-formula' : ''),
              value: cell.value
            });
            if (cell.hasFormula) {
              inp.readOnly = true;
              td.appendChild(el('span', { className: 'muted-note' }, 'fx '));
            } else {
              inp.onchange = () => pendingEdits.set(idx + ':' + cell.ref, { sheetIndex: idx, cellRef: cell.ref, value: inp.value });
            }
            td.appendChild(inp);
            tr.appendChild(td);
          });
          tbl.appendChild(tr);
        });
        sheetHost.appendChild(tbl);
      }

      (wb.sheets || []).forEach((sh, i) => {
        const b = el('button', { className: 'pill-btn silver sm', type: 'button' }, sh.name || ('Hoja ' + (i + 1)));
        b.onclick = () => renderSheet(i);
        tabs.appendChild(b);
      });
      btnSave.onclick = async () => {
        if (!pendingEdits.size) { ctx.notificar('No modificaste ninguna celda.'); return; }
        await ctx.adapter.editXLSX(ctx.root, archivo.relPath, Array.from(pendingEdits.values()), wb.version);
        pendingEdits.clear();
        ctx.notificar('Celdas guardadas conservando estilos, gráficos e imágenes (con respaldo en historial).');
      };
      tabs.appendChild(btnSave);
      contenedor.append(tabs, sheetHost);
      if (wb.sheets.length) renderSheet(activeIdx);
      return { irA() {}, cerrar() {} };
    }
  });

  register({
    id: 'docx',
    nombre: 'Word (.docx)',
    extensiones: ['.docx'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Leyendo documento Word...';
      const doc = await ctx.adapter.readDOCX(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const edits = new Map();
      const bar = el('div', { className: 'v-toolbar' });
      const btnSave = el('button', { className: 'pill-btn green sm', type: 'button' }, 'Guardar correcciones');
      bar.append(el('span', { className: 'muted-note' }, (doc.paragraphs || []).length + ' párrafo(s) · ' + (doc.tables || []).length + ' tabla(s)'), btnSave);
      contenedor.appendChild(bar);

      (doc.paragraphs || []).forEach((p) => {
        const ta = el('textarea', { className: 'v-docx-para', rows: Math.max(1, Math.min(6, Math.ceil((p.text || '').length / 90))) });
        ta.value = p.text;
        ta.onchange = () => edits.set(p.index, { index: p.index, text: ta.value });
        contenedor.appendChild(ta);
      });
      (doc.tables || []).forEach((tb) => {
        const table = el('table', { className: 'v-table' });
        (tb.rows || []).forEach((r) => {
          const tr = el('tr');
          r.forEach((c) => tr.appendChild(el('td', {}, c)));
          table.appendChild(tr);
        });
        contenedor.appendChild(table);
      });
      (doc.images || []).forEach((im) => {
        contenedor.appendChild(el('img', { src: im.dataUri, alt: im.name, className: 'v-image-preview', style: { marginTop: '10px' } }));
      });

      btnSave.onclick = async () => {
        if (!edits.size) { ctx.notificar('No hay cambios en párrafos.'); return; }
        await ctx.adapter.editDOCX(ctx.root, archivo.relPath, Array.from(edits.values()), doc.version);
        edits.clear();
        ctx.notificar('Documento guardado conservando formato, tablas e imágenes (con respaldo).');
      };
      return { irA() {}, cerrar() {} };
    }
  });

  register({
    id: 'pptx',
    nombre: 'PowerPoint (.pptx)',
    extensiones: ['.pptx'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Leyendo presentación...';
      const pres = await ctx.adapter.readPPTX(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const edits = new Map();
      let idx = 0;

      const bar = el('div', { className: 'v-toolbar' });
      const bPrev = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Anterior');
      const lbl = el('strong');
      const bNext = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Siguiente ›');
      const bSave = el('button', { className: 'pill-btn green sm', type: 'button' }, 'Guardar textos');
      bar.append(bPrev, lbl, bNext, bSave);
      const stage = el('div', { className: 'v-pptx-stage' });
      const editList = el('div', { className: 'v-subpanel' });
      contenedor.append(bar, stage, editList);

      function renderSlide() {
        const s = pres.slides[idx];
        lbl.textContent = 'Diapositiva ' + (idx + 1) + ' / ' + pres.slides.length;
        stage.textContent = '';
        editList.textContent = '';
        if (!s) return;
        (s.images || []).forEach((im) => stage.appendChild(el('img', { src: im.dataUri, alt: im.name, className: 'v-pptx-img' })));
        (s.boxes || []).forEach((bx) => {
          const boxEl = el('div', { className: 'v-pptx-box' }, bx.text);
          if (bx.wPercent > 0) {
            Object.assign(boxEl.style, {
              position: 'absolute',
              left: bx.xPercent + '%',
              top: bx.yPercent + '%',
              width: bx.wPercent + '%',
              minHeight: bx.hPercent + '%'
            });
          }
          if (bx.colorHex) boxEl.style.color = bx.colorHex;
          if (bx.fontPt) boxEl.style.fontSize = Math.max(12, Math.min(34, bx.fontPt)) + 'px';
          stage.appendChild(boxEl);

          const inp = el('textarea', { className: 'v-docx-para', rows: 2 });
          inp.value = bx.text;
          inp.onchange = () => {
            bx.text = inp.value;
            boxEl.textContent = inp.value;
            edits.set(idx + ':' + bx.index, { slideIndex: idx, boxIndex: bx.index, text: inp.value });
          };
          editList.appendChild(inp);
        });
        if (ctx.informarPosicion) ctx.informarPosicion('slide=' + idx);
      }

      bPrev.onclick = () => { if (idx > 0) { idx--; renderSlide(); } };
      bNext.onclick = () => { if (idx < pres.slides.length - 1) { idx++; renderSlide(); } };
      bSave.onclick = async () => {
        if (!edits.size) { ctx.notificar('No hay cambios de texto.'); return; }
        await ctx.adapter.editPPTX(ctx.root, archivo.relPath, Array.from(edits.values()), pres.version);
        edits.clear();
        ctx.notificar('Presentación guardada con respaldo en historial.');
      };
      renderSlide();
      return {
        irA(pos) { if (String(pos).startsWith('slide=')) { idx = Math.max(0, Math.min(pres.slides.length - 1, Number(String(pos).slice(6)) || 0)); renderSlide(); } },
        cerrar() {}
      };
    }
  });

  // 8. MÓDULOS EXTRA PROPIOS (H7-01..H7-04)
  register({
    id: 'contact-cal',
    nombre: 'Contactos y calendario (.vcf/.ics)',
    extensiones: ['.vcf', '.ics'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      const raw = await ctx.adapter.readText(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const blocks = raw.replace(/\r\n/g, '\n').split(/BEGIN:(?:VCARD|VEVENT)/i).slice(1);
      if (!blocks.length) {
        contenedor.appendChild(el('pre', { className: 'v-pre' }, raw));
        return { irA() {}, cerrar() {} };
      }
      blocks.forEach((blk) => {
        const card = el('div', { className: 'v-subpanel' });
        blk.split('\n').forEach((line) => {
          if (/^END:/i.test(line) || !line.includes(':')) return;
          const idx = line.indexOf(':');
          const key = line.slice(0, idx).split(';')[0].toUpperCase();
          const val = line.slice(idx + 1).trim();
          if (['FN', 'N', 'TEL', 'EMAIL', 'ORG', 'SUMMARY', 'DTSTART', 'DTEND', 'LOCATION', 'DESCRIPTION'].includes(key)) {
            card.appendChild(el('div', {}, key + ': ' + val));
          }
        });
        contenedor.appendChild(card);
      });
      return { irA() {}, cerrar() {} };
    }
  });

  register({
    id: 'eml',
    nombre: 'Correo (.eml)',
    extensiones: ['.eml'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Analizando correo...';
      const msg = await ctx.adapter.parseEML(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const hdr = el('div', { className: 'v-subpanel' });
      hdr.append(
        el('div', {}, 'Asunto: ' + (msg.subject || '(sin asunto)')),
        el('div', {}, 'De: ' + (msg.from || '—')),
        el('div', {}, 'Para: ' + (msg.to || '—')),
        el('div', { className: 'muted-note' }, 'Fecha: ' + (msg.date || '—'))
      );
      contenedor.appendChild(hdr);
      if (msg.textBody) contenedor.appendChild(el('pre', { className: 'v-pre' }, msg.textBody));
      else if (msg.htmlBody) {
        const ifr = el('iframe', { sandbox: '', srcdoc: msg.htmlBody, className: 'v-pdf-frame', title: 'Contenido HTML aislado' });
        contenedor.appendChild(ifr);
      }
      if ((msg.attachments || []).length) {
        const box = el('div', { className: 'v-subpanel' });
        box.appendChild(el('strong', {}, 'Adjuntos (' + msg.attachments.length + ')'));
        msg.attachments.forEach((att) => {
          const row = el('div', { className: 'v-hist-row' });
          row.appendChild(el('span', {}, att.filename + ' (' + fmtSize(att.size) + ')'));
          const b = el('button', { className: 'pill-btn blue sm', type: 'button' }, 'Guardar en carpeta');
          b.onclick = async () => {
            const out = await ctx.adapter.saveEMLAttachment(ctx.root, archivo.relPath, att.index, '');
            ctx.notificar('Adjunto guardado en ' + out.entry.relPath);
            if (ctx.onRefresh) ctx.onRefresh();
          };
          row.appendChild(b);
          box.appendChild(row);
        });
        contenedor.appendChild(box);
      }
      return { irA() {}, cerrar() {} };
    }
  });

  register({
    id: 'font',
    nombre: 'Fuentes',
    extensiones: ['.ttf', '.otf', '.woff', '.woff2'],
    puedeEditar: false,
    async abrir(contenedor, archivo) {
      contenedor.textContent = '';
      const fam = 'FGFont_' + Date.now();
      const inp = el('input', { className: 'aero-input', value: 'El veloz murciélago hindú comía feliz cardillo y kiwi. 0123456789' });
      const sample = el('div', { className: 'v-font-sample' }, inp.value);
      inp.oninput = () => { sample.textContent = inp.value; };
      contenedor.append(inp, sample);
      try {
        const face = new FontFace(fam, 'url("' + archivo.url + '")');
        await face.load();
        document.fonts.add(face);
        sample.style.fontFamily = '"' + fam + '", sans-serif';
      } catch (e) {
        sample.textContent = 'No se pudo cargar la fuente: ' + e.message;
      }
      return { irA() {}, cerrar() {} };
    }
  });

  register({
    id: 'gpx',
    nombre: 'Recorrido GPX',
    extensiones: ['.gpx'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      const xml = await ctx.adapter.readText(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const doc = new DOMParser().parseFromString(xml, 'application/xml');
      const pts = Array.from(doc.querySelectorAll('trkpt')).map((p) => ({
        lat: parseFloat(p.getAttribute('lat')),
        lon: parseFloat(p.getAttribute('lon')),
        ele: parseFloat((p.querySelector('ele') || {}).textContent || '0')
      })).filter((p) => !isNaN(p.lat) && !isNaN(p.lon));
      if (!pts.length) {
        contenedor.appendChild(el('p', {}, 'El archivo GPX no contiene puntos de ruta (<trkpt>).'));
        return { irA() {}, cerrar() {} };
      }
      let distKm = 0, minE = pts[0].ele, maxE = pts[0].ele;
      let minLat = pts[0].lat, maxLat = pts[0].lat, minLon = pts[0].lon, maxLon = pts[0].lon;
      const toRad = (d) => (d * Math.PI) / 180;
      for (let i = 0; i < pts.length; i++) {
        const p = pts[i];
        minLat = Math.min(minLat, p.lat); maxLat = Math.max(maxLat, p.lat);
        minLon = Math.min(minLon, p.lon); maxLon = Math.max(maxLon, p.lon);
        minE = Math.min(minE, p.ele); maxE = Math.max(maxE, p.ele);
        if (i > 0) {
          const q = pts[i - 1];
          const dLat = toRad(p.lat - q.lat), dLon = toRad(p.lon - q.lon);
          const a = Math.sin(dLat / 2) ** 2 + Math.cos(toRad(q.lat)) * Math.cos(toRad(p.lat)) * Math.sin(dLon / 2) ** 2;
          distKm += 6371 * 2 * Math.atan2(Math.sqrt(a), Math.sqrt(1 - a));
        }
      }
      contenedor.appendChild(el('p', {}, 'Puntos: ' + pts.length + ' · Distancia: ' + distKm.toFixed(2) + ' km · Altura: ' + Math.round(minE) + ' m – ' + Math.round(maxE) + ' m'));
      const svgNS = 'http://www.w3.org/2000/svg';
      const svg = document.createElementNS(svgNS, 'svg');
      svg.setAttribute('viewBox', '0 0 600 260');
      svg.style.width = '100%';
      svg.style.background = '#f3faff';
      svg.style.borderRadius = '10px';
      const poly = document.createElementNS(svgNS, 'polyline');
      poly.setAttribute('fill', 'none');
      poly.setAttribute('stroke', '#0f82c4');
      poly.setAttribute('stroke-width', '3');
      const dLonSpan = Math.max(0.0001, maxLon - minLon);
      const dLatSpan = Math.max(0.0001, maxLat - minLat);
      poly.setAttribute('points', pts.map((p) => {
        const x = 20 + ((p.lon - minLon) / dLonSpan) * 560;
        const y = 240 - ((p.lat - minLat) / dLatSpan) * 220;
        return x.toFixed(1) + ',' + y.toFixed(1);
      }).join(' '));
      svg.appendChild(poly);
      contenedor.appendChild(svg);
      return { irA() {}, cerrar() {} };
    }
  });

  // 9. FORMATO NO VISIBLE (FG-104 / H2-08) + HASHES Y PARTIR ARCHIVOS (H7-05, H7-07)
  register({
    id: 'unsupported',
    nombre: 'Formato no previsualizable',
    extensiones: [],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = '';
      const box = el('div', { className: 'v-subpanel' });
      box.append(
        el('h3', {}, 'No podemos previsualizar este formato dentro de la app'),
        el('p', { className: 'muted-note' }, 'El archivo no se dañó ni se modificó. Acá tenés sus datos reales:'),
        el('div', {}, 'Nombre: ' + archivo.name),
        el('div', {}, 'Ruta: ' + archivo.relPath),
        el('div', {}, 'Tamaño: ' + fmtSize(archivo.size) + ' (' + archivo.size + ' bytes)'),
        el('div', {}, 'Tipo MIME: ' + (archivo.mime || 'desconocido')),
        el('div', {}, 'Modificado: ' + (archivo.modTime || '—'))
      );
      const bar = el('div', { className: 'v-toolbar', style: { marginTop: '12px' } });
      const bDl = el('a', { href: ctx.adapter.fileURL(ctx.root, archivo.relPath, true), className: 'pill-btn blue sm' }, 'Descargar / abrir fuera');
      const bHash = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Calcular SHA-256');
      const bSplit = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Partir en bloques');
      const extraOut = el('pre', { className: 'v-pre hidden', style: { marginTop: '10px' } });
      bHash.onclick = async () => {
        const h = await ctx.adapter.hashFile(ctx.root, archivo.relPath);
        extraOut.classList.remove('hidden');
        extraOut.textContent = 'SHA-256: ' + h.sha256 + '\nSHA-1:   ' + h.sha1 + '\nMD5:     ' + h.md5;
      };
      bSplit.onclick = async () => {
        const mb = Number(prompt('Tamaño de cada parte en KB (mínimo 2 KB):', '1024') || '0');
        if (!mb || mb < 2) return;
        const res = await ctx.adapter.splitFile(ctx.root, archivo.relPath, mb * 1024, '');
        extraOut.classList.remove('hidden');
        extraOut.textContent = 'Creadas ' + res.manifest.parts.length + ' partes.\nManifiesto: ' + res.manifestRelPath + '\nSHA-256 original: ' + res.manifest.sha256;
        if (ctx.onRefresh) ctx.onRefresh();
      };
      bar.append(bDl, bHash, bSplit);
      box.append(bar, extraOut);
      contenedor.appendChild(box);
      return { irA() {}, cerrar() {} };
    }
  });

  global.FischglasViewers = { register, findForEntry, list: () => modules.slice() };
})(window);
