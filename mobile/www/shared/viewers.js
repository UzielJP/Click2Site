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
    const ext = String(entry.ext || (String(entry.name || '').match(/\.[^.]+$/) || [''])[0] || '').toLowerCase();
    if (ext === '.mmd' || ext === '.mermaid' || ext === '.excalidraw') {
      const diagMod = modules.find((m) => m.id === 'diagram');
      if (diagMod) return diagMod;
    }
    if (entry.viewerId && entry.viewerId !== 'unsupported') {
      const byId = modules.find((m) => m.id === entry.viewerId);
      if (byId) return byId;
    }
    const byExt = ext ? modules.find((m) => Array.isArray(m.extensiones) && m.extensiones.includes(ext)) : null;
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

  async function fetchFileBuffer(archivo, ctx) {
    const cfg = global.__FG_ENGINE__ || null;
    const headers = {};
    if (cfg && cfg.token) {
      headers[cfg.tokenHeader || 'X-Suiso-Token'] = cfg.token;
    } else if (global.__P2S_UI_TOKEN__) {
      headers['X-UI-Token'] = global.__P2S_UI_TOKEN__;
    }
    const target = (archivo && archivo.url) || (ctx && ctx.adapter && ctx.adapter.fileURL(ctx.root, archivo.relPath, false));
    const res = await fetch(target, { headers, cache: 'no-store' });
    if (!res.ok) throw new Error('No se pudo leer el archivo (HTTP ' + res.status + ')');
    return res.arrayBuffer();
  }

  function attachSwipe(targetEl, onNext, onPrev) {
    if (!targetEl) return () => {};
    let startX = 0, startY = 0, active = false;
    const onStart = (ev) => {
      if (!ev.touches || ev.touches.length !== 1) return;
      startX = ev.touches[0].clientX;
      startY = ev.touches[0].clientY;
      active = true;
    };
    const onEnd = (ev) => {
      if (!active || !ev.changedTouches || !ev.changedTouches.length) return;
      active = false;
      const dx = ev.changedTouches[0].clientX - startX;
      const dy = ev.changedTouches[0].clientY - startY;
      if (Math.abs(dx) > 55 && Math.abs(dx) > Math.abs(dy) * 1.4) {
        if (dx < 0 && onNext) onNext();
        else if (dx > 0 && onPrev) onPrev();
      }
    };
    targetEl.addEventListener('touchstart', onStart, { passive: true });
    targetEl.addEventListener('touchend', onEnd, { passive: true });
    return () => {
      targetEl.removeEventListener('touchstart', onStart);
      targetEl.removeEventListener('touchend', onEnd);
    };
  }

  function bytesToBase64(bytes, mime) {
    const u8 = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
    const chunkSize = 0x8000;
    const parts = [];
    for (let i = 0; i < u8.length; i += chunkSize) {
      parts.push(String.fromCharCode.apply(null, u8.subarray(i, i + chunkSize)));
    }
    const b64 = btoa(parts.join(''));
    return mime ? ('data:' + mime + ';base64,' + b64) : b64;
  }

  function downloadBlob(blob, fileName) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName || 'archivo';
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => { try { URL.revokeObjectURL(url); } catch {} }, 4000);
  }

  function sanitizeWinAnsi(str) {
    let out = '';
    const src = String(str || '');
    for (let i = 0; i < src.length; i++) {
      const code = src.charCodeAt(i);
      if ((code >= 32 && code <= 126) || (code >= 160 && code <= 255)) {
        out += src[i];
      } else if (code === 9 || code === 10 || code === 13) {
        out += ' ';
      } else {
        out += '?';
      }
    }
    return out;
  }

  function makeSafeCopyRelPath(relPath, suffix, newExt) {
    const clean = String(relPath || 'documento.pdf');
    const dot = clean.lastIndexOf('.');
    const ext = newExt || (dot >= 0 ? clean.slice(dot) : '.pdf');
    const stem = dot >= 0 ? clean.slice(0, dot) : clean;
    const stamp = new Date().toISOString().replace(/[-:T.Z]/g, '').slice(0, 14);
    const candidate = stem + '-' + (suffix || 'copia') + '-' + stamp + ext;
    if (candidate === clean) {
      return stem + '-copia-' + stamp + '-' + Math.floor(Math.random() * 1000) + ext;
    }
    return candidate;
  }

  async function saveNewBinaryCopy(ctx, relPath, suffix, mime, uint8Bytes, note) {
    const copyPath = makeSafeCopyRelPath(relPath, suffix, mime === 'application/pdf' ? '.pdf' : '');
    if (ctx && ctx.adapter && typeof ctx.adapter.saveBinary === 'function' && !ctx.standalone && ctx.puedeGuardar !== false) {
      const dataUrl = bytesToBase64(uint8Bytes, mime);
      await ctx.adapter.saveBinary(ctx.root, copyPath, dataUrl, { note: note || 'copia nueva generada offline' });
      if (ctx.notificar) ctx.notificar('Copia nueva guardada en ' + copyPath + ' (original intacto).');
      if (ctx.onRefresh) ctx.onRefresh();
      return { saved: true, copyPath };
    }
    const baseName = copyPath.split('/').pop() || 'copia.pdf';
    downloadBlob(new Blob([uint8Bytes], { type: mime }), baseName);
    if (ctx && ctx.notificar) ctx.notificar('Copia nueva descargada como ' + baseName + ' (original intacto).');
    return { saved: false, copyPath: baseName };
  }

  // 1. IMÁGENES + HEIC/TIFF/PSD + EDITOR CANVAS + LIMPIEZA EXIF/GPS (H2-01, H2-05, PEC-807)
  const SPECIAL_IMAGE_EXTS = new Set(['.heic', '.heif', '.tif', '.tiff', '.psd']);

  register({
    id: 'image',
    nombre: 'Imagen',
    extensiones: ['.png', '.jpg', '.jpeg', '.webp', '.gif', '.bmp', '.ico', '.avif', '.heic', '.heif', '.tif', '.tiff', '.psd'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = '';
      const ext = String(archivo.ext || '').toLowerCase() || (String(archivo.name || '').match(/\.[^.]+$/) || [''])[0].toLowerCase();
      const isSpecial = SPECIAL_IMAGE_EXTS.has(ext);
      let specialCleanup = null;

      const bar = el('div', { className: 'v-toolbar' });
      const bZoomOut = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Alejar' }, '−');
      const lblZoom = el('span', { className: 'muted-note' }, 'Ajustar');
      const bZoomIn = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Acercar' }, '+');
      const bZoomFit = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Ajustar');
      const btnEdit = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Editar imagen');
      const btnMeta = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Metadatos / GPS');
      const status = el('span', { className: 'muted-note' });
      bar.append(bZoomOut, lblZoom, bZoomIn, bZoomFit, btnEdit, btnMeta);
      if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
        const btnOCR = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-pack-launch': 'ocr-studio', title: 'Reconocer texto offline con OCR Studio (Tesseract.js)' }, 'OCR');
        btnOCR.onclick = () => global.SuisoPacksUI.openSuiteOverlay('ocr-studio', {
          root: ctx.root,
          relPath: archivo.relPath,
          fileName: archivo.name,
          fileUrl: img.src || archivo.url,
          adapter: ctx.adapter,
          onRefresh: ctx.onRefresh,
          toast: ctx.notificar
        });
        bar.appendChild(btnOCR);
      }
      bar.appendChild(status);

      const stage = el('div', { className: 'v-image-stage' });
      const img = el('img', { alt: archivo.name, className: 'v-image-preview' });
      if (!isSpecial) {
        img.src = archivo.url;
      }
      stage.appendChild(img);
      let imgZoom = 0; // 0 = fit
      function applyImgZoom() {
        if (imgZoom <= 0) {
          img.style.width = '';
          img.style.maxWidth = '100%';
          img.style.maxHeight = 'calc(100vh - 140px)';
          lblZoom.textContent = 'Ajustar';
        } else {
          img.style.maxWidth = 'none';
          img.style.maxHeight = 'none';
          img.style.width = Math.round((img.naturalWidth || 800) * (imgZoom / 100)) + 'px';
          lblZoom.textContent = imgZoom + ' %';
        }
      }
      bZoomIn.onclick = () => { imgZoom = imgZoom <= 0 ? 125 : Math.min(400, imgZoom + 25); applyImgZoom(); };
      bZoomOut.onclick = () => { imgZoom = imgZoom <= 0 ? 75 : Math.max(25, imgZoom - 25); applyImgZoom(); };
      bZoomFit.onclick = () => { imgZoom = 0; applyImgZoom(); };
      const specialBox = el('div', { className: 'v-subpanel hidden' });
      const editorBox = el('div', { className: 'v-subpanel hidden' });
      const metaBox = el('div', { className: 'v-subpanel hidden' });
      contenedor.append(bar, specialBox, stage, editorBox, metaBox);

      if (isSpecial && global.FischglasViewers && typeof global.FischglasViewers.decodeSpecialImage === 'function') {
        status.textContent = 'Decodificando ' + ext.toUpperCase().slice(1) + ' offline…';
        try {
          const decoded = await global.FischglasViewers.decodeSpecialImage(archivo, ctx, {
            ext,
            img,
            bar,
            status,
            specialBox,
            applyImgZoom
          });
          if (decoded && typeof decoded.cleanup === 'function') {
            specialCleanup = decoded.cleanup;
          }
        } catch (err) {
          status.textContent = 'No se pudo decodificar ' + ext + ': ' + (err && err.message || err);
        }
      } else if (isSpecial) {
        img.src = archivo.url;
      }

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

      return {
        irA() {},
        cerrar() {
          if (specialCleanup) {
            try { specialCleanup(); } catch {}
            specialCleanup = null;
          }
        }
      };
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
    if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
      const btnCM = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-pack-launch': 'code-studio', title: 'Abrir en Code Studio (CodeMirror 6)' }, 'CodeMirror');
      btnCM.onclick = () => global.SuisoPacksUI.openSuiteOverlay('code-studio', {
        root: ctx.root,
        relPath: archivo.relPath,
        fileName: archivo.name,
        initialCode: editArea.value,
        version: currentVersion,
        adapter: ctx.adapter,
        onRefresh: ctx.onRefresh,
        toast: ctx.notificar
      });
      bar.appendChild(btnCM);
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
        const ext = String(archivo.ext || '').toLowerCase();
        const isCode = CODE_HL_EXTS.has(ext) && raw.length <= 250000;
        if (isCode) {
          viewPane.appendChild(renderHighlightedCode(raw));
        } else {
          const pre = el('pre', { className: 'v-pre' }, raw);
          viewPane.appendChild(pre);
        }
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
    const blocks = global.FischglasCore && global.FischglasCore.parseMarkdownBlocks
      ? global.FischglasCore.parseMarkdownBlocks(raw)
      : [{ type: 'p', text: raw }];
    blocks.forEach((b) => {
      if (b.type === 'code') container.appendChild(el('pre', { className: 'v-pre' }, b.text));
      else if (b.type === 'h1' || b.type === 'h2' || b.type === 'h3') container.appendChild(el(b.type, {}, b.text));
      else if (b.type === 'li') container.appendChild(el('div', { className: 'v-md-li' }, '• ' + b.text));
      else if (b.type === 'quote') container.appendChild(el('blockquote', { className: 'v-quote' }, b.text));
      else if (b.type === 'spacer') container.appendChild(el('div', { style: { height: '8px' } }));
      else container.appendChild(el('p', {}, b.text));
    });
  }

  function renderCSVTable(container, raw, sep) {
    const filter = el('input', { type: 'search', className: 'aero-input sm', placeholder: 'Filtrar filas...' });
    const wrap = el('div', { className: 'v-table-wrap' });
    const parsed = global.FischglasCore && global.FischglasCore.parseCSV
      ? global.FischglasCore.parseCSV(raw, sep)
      : raw.replace(/\r\n/g, '\n').split('\n').filter(Boolean).map((r) => r.split(sep));
    const rows = parsed.slice(0, 1000);
    function draw(q) {
      wrap.textContent = '';
      const table = el('table', { className: 'v-table' });
      const needle = (q || '').toLowerCase();
      rows.forEach((cols, idx) => {
        if (idx > 0 && needle && !cols.join(' ').toLowerCase().includes(needle)) return;
        const tr = el('tr');
        cols.forEach((c) => tr.appendChild(el(idx === 0 ? 'th' : 'td', {}, c)));
        table.appendChild(tr);
      });
      wrap.appendChild(table);
    }
    filter.oninput = () => draw(filter.value);
    draw('');
    container.append(filter, wrap);
  }

  const CODE_HL_EXTS = new Set([
    '.js', '.mjs', '.cjs', '.ts', '.tsx', '.jsx', '.go', '.py', '.css', '.scss', '.less',
    '.c', '.h', '.cpp', '.hpp', '.cc', '.cs', '.java', '.kt', '.kts', '.rs', '.rb', '.php',
    '.swift', '.dart', '.lua', '.sql', '.sh', '.ps1', '.vue', '.svelte', '.gradle', '.graphql', '.proto'
  ]);
  const CODE_TOKEN_RE = /(\/\/[^\n]*|#[^\n]*|\/\*[\s\S]*?\*\/|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|`(?:\\.|[^`\\])*`|\b(?:function|return|const|let|var|if|else|for|while|switch|case|break|continue|class|import|export|from|default|async|await|try|catch|finally|throw|new|package|func|type|struct|interface|defer|go|select|chan|map|range|def|elif|pass|with|as|lambda|yield|pub|fn|impl|match|enum|val|fun|object|override|private|public|protected|static|final|void|int|string|bool|boolean|float|double|true|false|null|nil|None|SELECT|FROM|WHERE|JOIN|INSERT|UPDATE|DELETE|CREATE|TABLE|ORDER|GROUP|BY|LIMIT)\b|\b\d+(?:\.\d+)?\b)/g;

  function renderHighlightedCode(raw) {
    const pre = el('pre', { className: 'v-pre v-code-hl' });
    const src = String(raw || '');
    let last = 0;
    let m;
    CODE_TOKEN_RE.lastIndex = 0;
    while ((m = CODE_TOKEN_RE.exec(src)) !== null) {
      if (m.index > last) pre.appendChild(document.createTextNode(src.slice(last, m.index)));
      const tok = m[0];
      let cls = 'tok-kw';
      if (tok.startsWith('//') || tok.startsWith('#') || tok.startsWith('/*')) cls = 'tok-com';
      else if (tok[0] === '"' || tok[0] === '\'' || tok[0] === '`') cls = 'tok-str';
      else if (/^\d/.test(tok)) cls = 'tok-num';
      pre.appendChild(el('span', { className: cls }, tok));
      last = m.index + tok.length;
    }
    if (last < src.length) pre.appendChild(document.createTextNode(src.slice(last)));
    return pre;
  }

  register({
    id: 'text',
    nombre: 'Texto y código',
    extensiones: [
      '.txt', '.log', '.js', '.mjs', '.cjs', '.ts', '.tsx', '.jsx', '.go', '.py',
      '.css', '.scss', '.less', '.xml', '.yml', '.yaml', '.ini', '.cfg', '.conf',
      '.toml', '.env', '.sql', '.sh', '.ps1', '.bat', '.cmd', '.c', '.h', '.cpp',
      '.hpp', '.cc', '.cs', '.java', '.kt', '.kts', '.rs', '.rb', '.php', '.swift',
      '.dart', '.lua', '.vue', '.svelte', '.gradle', '.properties', '.graphql',
      '.proto', '.srt', '.vtt', '.m3u', '.m3u8'
    ],
    puedeEditar: true,
    abrir: (c, a, ctx) => openTextBased(c, a, ctx, 'text')
  });
  register({ id: 'markdown', nombre: 'Markdown', extensiones: ['.md', '.markdown'], puedeEditar: true, abrir: (c, a, ctx) => openTextBased(c, a, ctx, 'markdown') });
  register({ id: 'json', nombre: 'JSON', extensiones: ['.json', '.jsonl'], puedeEditar: true, abrir: (c, a, ctx) => openTextBased(c, a, ctx, 'json') });
  register({ id: 'csv', nombre: 'CSV / TSV', extensiones: ['.csv', '.tsv'], puedeEditar: true, abrir: (c, a, ctx) => openTextBased(c, a, ctx, 'csv') });

  // 3. PDF REAL OFFLINE (PDF.js Canvas + Estudio pdf-lib: reordenar, extraer, anotar, rotar + copia nueva sin pisar original)
  async function renderPDFViewer(contenedor, archivo, ctx, opts) {
    const o = opts || {};
    contenedor.textContent = '';

    const bar = el('div', { className: 'v-toolbar' });
    const bPrev = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Página anterior' }, '‹');
    const pageInput = el('input', { type: 'number', min: '1', value: '1', className: 'aero-input', style: { width: '58px', textAlign: 'center', minHeight: '34px', padding: '4px 6px' }, 'aria-label': 'Página actual' });
    const pageTotalLbl = el('span', { className: 'muted-note' }, '/ —');
    const bNext = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Página siguiente' }, '›');
    const bZoomOut = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Alejar' }, '−');
    const zoomLbl = el('span', { className: 'muted-note' }, '100 %');
    const bZoomIn = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Acercar' }, '+');
    const bMode = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Página única');
    const infoLbl = el('span', { className: 'muted-note' }, o.loadingText || 'Cargando PDF…');
    bar.append(bPrev, pageInput, pageTotalLbl, bNext, bZoomOut, zoomLbl, bZoomIn, bMode, infoLbl);

    if (o.downloadUrl !== false) {
      const dlHref = o.downloadUrl || (ctx.adapter && ctx.adapter.fileURL(ctx.root, archivo.relPath, true));
      if (dlHref) {
        bar.appendChild(el('a', { href: dlHref, className: 'pill-btn silver sm' }, 'Descargar'));
      }
    }

    const warnBanner = el('div', { className: 'aero-callout-blue', style: { display: 'none' } });
    const studioPanel = el('div', { className: 'v-subpanel hidden', style: { marginBottom: '8px' } });

    async function askInput(title, msg, defVal) {
      if (global.SuisoShell && typeof global.SuisoShell.promptDialog === 'function') {
        return global.SuisoShell.promptDialog(title, msg, defVal || '');
      }
      return global.prompt(msg || title, defVal || '');
    }

    let rawPdfBytes = null;
    let pdfDoc = null;
    let currentPage = 1;
    let zoomScale = 1.0;
    let singlePage = false;
    let destroyed = false;
    let observer = null;
    let unbindSwipe = null;
    let keyHandler = null;
    const memKey = o.memKey || ('fg_pdf_page_' + archivo.relPath);

    // Botones extra (p. ej. toggles del puente LibreOffice)
    if (Array.isArray(o.extraButtons)) {
      o.extraButtons.forEach((btn) => { if (btn) bar.appendChild(btn); });
    }
    if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
      const btnPdfOCR = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-pack-launch': 'ocr-studio', title: 'Extraer texto de esta página PDF con OCR Studio' }, 'OCR');
      btnPdfOCR.onclick = () => {
        let pageDataUrl = '';
        try {
          const cv = stage.querySelector('[data-page="' + currentPage + '"] canvas') || stage.querySelector('canvas');
          if (cv && typeof cv.toDataURL === 'function') pageDataUrl = cv.toDataURL('image/png');
        } catch (_) {}
        global.SuisoPacksUI.openSuiteOverlay('ocr-studio', {
          root: ctx.root,
          relPath: archivo.relPath,
          fileName: archivo.name,
          fileUrl: archivo.url,
          pageNumber: currentPage,
          imageDataUrl: pageDataUrl || undefined,
          adapter: ctx.adapter,
          onRefresh: ctx.onRefresh,
          toast: ctx.notificar
        });
      };
      bar.appendChild(btnPdfOCR);
    }

    // Estudio cliente pdf-lib (reordenar, extraer, anotar, rotar -> siempre copia nueva, nunca sobrescribe original)
    if (o.enablePdfLibStudio) {
      const bStudio = el('button', { className: 'pill-btn blue sm', type: 'button' }, '✎ Organizar / Anotar PDF');
      bar.appendChild(bStudio);

      if (ctx.adapter && ctx.adapter.pdfMerge && !ctx.standalone) {
        const bMerge = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Unir PDF');
        bMerge.onclick = async () => {
          try {
            const other = await askInput('Unir con otro PDF', 'Ruta relativa del segundo PDF a unir detrás de ' + archivo.relPath + ':', '');
            if (!other || !other.trim()) return;
            const res = await ctx.adapter.pdfMerge(ctx.root, [archivo.relPath, other.trim()], '');
            ctx.notificar('PDF unido guardado en ' + res.entry.relPath + ' (originales intactos).');
            if (ctx.onRefresh) ctx.onRefresh();
          } catch (e) { ctx.notificar(e.message); }
        };
        bar.appendChild(bMerge);
      }

      let studioOpen = false;
      let pageItems = []; // [{ origIdx, selected, rotateDeg }]
      let notes = []; // [{ origIdx, text, pos, color }]

      function initStudioState() {
        const n = pdfDoc ? pdfDoc.numPages : 0;
        pageItems = [];
        for (let i = 0; i < n; i++) {
          pageItems.push({ origIdx: i, selected: true, rotateDeg: 0 });
        }
        notes = [];
      }

      function parseOrderList(raw, total) {
        const seen = new Set();
        const out = [];
        String(raw || '').split(/[\s,;]+/).forEach((tok) => {
          const num = parseInt(tok, 10);
          if (num >= 1 && num <= total && !seen.has(num - 1)) {
            seen.add(num - 1);
            out.push(num - 1);
          }
        });
        return out;
      }

      async function buildAndSaveWithPdfLib(onlySelected) {
        if (!rawPdfBytes) {
          ctx.notificar('Esperá a que termine de cargar el PDF.');
          return;
        }
        const chosen = onlySelected ? pageItems.filter((it) => it.selected) : pageItems.slice();
        if (!chosen.length) {
          ctx.notificar('Seleccioná al menos una página.');
          return;
        }
        const PDFLib = await global.SuisoVendor.loadPDFLib();
        const srcDoc = await PDFLib.PDFDocument.load(rawPdfBytes, { ignoreEncryption: false });
        const outDoc = await PDFLib.PDFDocument.create();
        const indices = chosen.map((it) => it.origIdx);
        const copied = await outDoc.copyPages(srcDoc, indices);

        let font = null;
        if (notes.length > 0) {
          font = await outDoc.embedFont(PDFLib.StandardFonts.Helvetica);
        }

        const colorMap = {
          blue: PDFLib.rgb(0.07, 0.36, 0.65),
          red: PDFLib.rgb(0.75, 0.14, 0.14),
          green: PDFLib.rgb(0.11, 0.49, 0.24),
          dark: PDFLib.rgb(0.12, 0.14, 0.18)
        };

        copied.forEach((pg, outIdx) => {
          const meta = chosen[outIdx];
          if (meta.rotateDeg) {
            const cur = pg.getRotation ? pg.getRotation().angle : 0;
            pg.setRotation(PDFLib.degrees((cur + meta.rotateDeg) % 360));
          }
          const pageNotes = notes.filter((nt) => nt.origIdx === meta.origIdx);
          if (pageNotes.length && font) {
            const sz = pg.getSize();
            pageNotes.forEach((nt, nIdx) => {
              const safeText = sanitizeWinAnsi(nt.text).slice(0, 180);
              if (!safeText.trim()) return;
              const fontSize = 12;
              const padX = 8;
              const padY = 5;
              const textW = Math.min(sz.width - 48, font.widthOfTextAtSize(safeText, fontSize));
              const boxW = Math.min(sz.width - 32, textW + padX * 2);
              const boxH = fontSize + padY * 2;
              const x = 18;
              let y = sz.height - 28 - boxH - (nIdx * (boxH + 6));
              if (nt.pos === 'bottom') y = 18 + (nIdx * (boxH + 6));
              else if (nt.pos === 'center') y = Math.max(20, (sz.height / 2) - (nIdx * (boxH + 6)));
              y = Math.max(12, Math.min(sz.height - boxH - 12, y));
              const col = colorMap[nt.color] || colorMap.blue;
              pg.drawRectangle({
                x,
                y,
                width: boxW,
                height: boxH,
                color: PDFLib.rgb(0.98, 0.99, 1),
                borderColor: col,
                borderWidth: 1,
                opacity: 0.92
              });
              pg.drawText(safeText, {
                x: x + padX,
                y: y + padY + 1,
                size: fontSize,
                font,
                color: col
              });
            });
          }
          outDoc.addPage(pg);
        });

        const savedBytes = await outDoc.save();
        const suffix = onlySelected ? 'extraido' : (notes.length ? 'anotado' : 'editado');
        await saveNewBinaryCopy(
          ctx,
          archivo.relPath,
          suffix,
          'application/pdf',
          savedBytes,
          'edición PDF offline con pdf-lib (copia nueva)'
        );
      }

      function renderStudioUI() {
        studioPanel.textContent = '';
        if (!pdfDoc) {
          studioPanel.appendChild(el('p', { className: 'muted-note' }, 'Cargá un PDF válido para usar el editor offline (pdf-lib).'));
          return;
        }
        if (!pageItems.length) initStudioState();

        const head = el('div', { className: 'v-toolbar', style: { marginBottom: '8px' } });
        head.appendChild(el('strong', {}, 'Estudio PDF offline (siempre guarda copia nueva, original intacto)'));
        const bSelAll = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Todas');
        const bInv = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Invertir');
        const bRotSel = el('button', { className: 'pill-btn silver sm', type: 'button' }, '↻ Rotar seleccionadas +90°');
        const bReset = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Restablecer');
        bSelAll.onclick = () => { pageItems.forEach((it) => { it.selected = true; }); renderStudioUI(); };
        bInv.onclick = () => { pageItems.forEach((it) => { it.selected = !it.selected; }); renderStudioUI(); };
        bRotSel.onclick = () => {
          pageItems.forEach((it) => { if (it.selected) it.rotateDeg = (it.rotateDeg + 90) % 360; });
          renderStudioUI();
        };
        bReset.onclick = () => { initStudioState(); renderStudioUI(); };
        head.append(bSelAll, bInv, bRotSel, bReset);

        // Reordenar rápido por lista (ej. 3,1,2)
        const orderRow = el('div', { className: 'v-toolbar', style: { marginBottom: '8px' } });
        const orderInp = el('input', {
          type: 'text',
          className: 'aero-input',
          style: { maxWidth: '220px', minHeight: '32px', padding: '4px 8px' },
          placeholder: 'Orden ej. ' + pageItems.slice(0, 4).map((p) => p.origIdx + 1).reverse().join(','),
          value: pageItems.map((p) => p.origIdx + 1).join(',')
        });
        const bApplyOrder = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Aplicar orden');
        bApplyOrder.onclick = () => {
          const parsed = parseOrderList(orderInp.value, pdfDoc.numPages);
          if (!parsed.length) {
            ctx.notificar('Ingresá números de página válidos entre 1 y ' + pdfDoc.numPages + '.');
            return;
          }
          const byOrig = new Map(pageItems.map((it) => [it.origIdx, it]));
          pageItems = parsed.map((idx) => byOrig.get(idx) || { origIdx: idx, selected: true, rotateDeg: 0 });
          renderStudioUI();
        };
        orderRow.append(el('span', { className: 'muted-note' }, 'Orden de páginas:'), orderInp, bApplyOrder);

        // Lista visual de páginas con ↑ ↓ y rotación individual
        const listWrap = el('div', {
          style: {
            display: 'flex', flexWrap: 'wrap', gap: '6px',
            maxHeight: '150px', overflowY: 'auto', padding: '4px 0', marginBottom: '8px'
          }
        });
        pageItems.forEach((item, pos) => {
          const chip = el('div', {
            style: {
              display: 'inline-flex', alignItems: 'center', gap: '4px',
              padding: '4px 8px', borderRadius: '8px',
              border: '1px solid ' + (item.selected ? '#2e88d0' : '#c6d9e8'),
              background: item.selected ? '#eaf5ff' : '#f7fafc', fontSize: '12px'
            }
          });
          const chk = el('input', { type: 'checkbox', 'aria-label': 'Seleccionar página ' + (item.origIdx + 1) });
          chk.checked = item.selected;
          chk.onchange = () => { item.selected = chk.checked; renderStudioUI(); };
          const bUp = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Mover antes', style: { padding: '2px 5px', minHeight: '22px' } }, '‹');
          bUp.disabled = pos === 0;
          bUp.onclick = () => {
            if (pos <= 0) return;
            const tmp = pageItems[pos - 1];
            pageItems[pos - 1] = pageItems[pos];
            pageItems[pos] = tmp;
            renderStudioUI();
          };
          const bDn = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Mover después', style: { padding: '2px 5px', minHeight: '22px' } }, '›');
          bDn.disabled = pos === pageItems.length - 1;
          bDn.onclick = () => {
            if (pos >= pageItems.length - 1) return;
            const tmp = pageItems[pos + 1];
            pageItems[pos + 1] = pageItems[pos];
            pageItems[pos] = tmp;
            renderStudioUI();
          };
          const bRot = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Rotar 90°', style: { padding: '2px 5px', minHeight: '22px' } }, '↻' + (item.rotateDeg ? (' ' + item.rotateDeg + '°') : ''));
          bRot.onclick = () => { item.rotateDeg = (item.rotateDeg + 90) % 360; renderStudioUI(); };
          chip.append(chk, el('strong', {}, 'P.' + (item.origIdx + 1)), bUp, bDn, bRot);
          listWrap.appendChild(chip);
        });

        // Anotaciones / notas de texto
        const noteRow = el('div', { className: 'v-toolbar', style: { marginBottom: '6px' } });
        const notePageSel = el('select', { className: 'aero-select sm', 'aria-label': 'Página para la nota' });
        for (let i = 1; i <= pdfDoc.numPages; i++) {
          const opt = el('option', { value: String(i - 1) }, 'Pág. ' + i);
          if (i === currentPage) opt.selected = true;
          notePageSel.appendChild(opt);
        }
        const noteText = el('input', { type: 'text', className: 'aero-input', placeholder: 'Escribir nota/anotación de texto…', style: { flex: '1', minWidth: '180px', minHeight: '32px', padding: '4px 8px' } });
        const notePos = el('select', { className: 'aero-select sm' });
        [['top', 'Arriba'], ['bottom', 'Abajo'], ['center', 'Centro']].forEach(([v, l]) => notePos.appendChild(el('option', { value: v }, l)));
        const noteCol = el('select', { className: 'aero-select sm' });
        [['blue', 'Azul'], ['red', 'Rojo'], ['green', 'Verde'], ['dark', 'Oscuro']].forEach(([v, l]) => noteCol.appendChild(el('option', { value: v }, l)));
        const bAddNote = el('button', { className: 'pill-btn silver sm', type: 'button' }, '+ Agregar nota');
        bAddNote.onclick = () => {
          const txt = noteText.value.trim();
          if (!txt) { ctx.notificar('Escribí el texto de la nota primero.'); return; }
          notes.push({ origIdx: Number(notePageSel.value) || 0, text: txt, pos: notePos.value, color: noteCol.value });
          noteText.value = '';
          renderStudioUI();
        };
        noteRow.append(el('span', { className: 'muted-note' }, 'Nota:'), notePageSel, noteText, notePos, noteCol, bAddNote);

        const notesList = el('div', { style: { display: 'flex', flexWrap: 'wrap', gap: '6px', marginBottom: '8px' } });
        notes.forEach((nt, idx) => {
          const pill = el('span', {
            style: {
              display: 'inline-flex', alignItems: 'center', gap: '6px',
              padding: '3px 8px', borderRadius: '999px', background: '#fff7e0', border: '1px solid #e5c46a', fontSize: '12px'
            }
          });
          const bDel = el('button', { type: 'button', style: { border: 'none', background: 'transparent', cursor: 'pointer', fontWeight: '700' }, title: 'Quitar nota' }, '×');
          bDel.onclick = () => { notes.splice(idx, 1); renderStudioUI(); };
          pill.append(document.createTextNode('P.' + (nt.origIdx + 1) + ' (' + nt.pos + '): ' + nt.text.slice(0, 40)), bDel);
          notesList.appendChild(pill);
        });

        // Botones de guardado (SIEMPRE copia nueva)
        const saveRow = el('div', { className: 'v-toolbar' });
        const selectedCount = pageItems.filter((it) => it.selected).length;
        const bSaveAll = el('button', { className: 'pill-btn green sm', type: 'button' }, 'Guardar copia completa (' + pageItems.length + ' pág.)');
        const bExtract = el('button', { className: 'pill-btn blue sm', type: 'button' }, 'Extraer seleccionadas (' + selectedCount + ' pág.)');
        const busyLbl = el('span', { className: 'muted-note' });

        async function runSave(onlySel) {
          bSaveAll.disabled = true;
          bExtract.disabled = true;
          busyLbl.textContent = 'Generando copia PDF offline…';
          try {
            await buildAndSaveWithPdfLib(onlySel);
            busyLbl.textContent = 'Listo (original intacto).';
          } catch (err) {
            busyLbl.textContent = 'Error: ' + (err && err.message || err);
            ctx.notificar('No se pudo generar el PDF: ' + (err && err.message || err));
          } finally {
            bSaveAll.disabled = false;
            bExtract.disabled = false;
          }
        }
        bSaveAll.onclick = () => runSave(false);
        bExtract.onclick = () => runSave(true);
        saveRow.append(bSaveAll, bExtract, busyLbl);

        studioPanel.append(head, orderRow, listWrap, noteRow);
        if (notes.length) studioPanel.appendChild(notesList);
        studioPanel.appendChild(saveRow);
      }

      bStudio.onclick = () => {
        studioOpen = !studioOpen;
        studioPanel.classList.toggle('hidden', !studioOpen);
        bStudio.textContent = studioOpen ? 'Cerrar estudio PDF' : '✎ Organizar / Anotar PDF';
        if (studioOpen) renderStudioUI();
      };
    }

    const stage = el('div', { className: 'v-pdf-stage' });
    contenedor.append(bar, warnBanner, studioPanel, stage);

    async function renderPageToCard(pageNum, card) {
      if (destroyed || !pdfDoc || card.dataset.rendered === '1') return;
      card.dataset.rendered = '1';
      try {
        const page = await pdfDoc.getPage(pageNum);
        if (destroyed) return;
        const baseVp = page.getViewport({ scale: 1 });
        const availW = Math.max(280, (stage.clientWidth || 720) - 28);
        const fitScale = Math.min(2.2, availW / baseVp.width);
        const cssScale = fitScale * zoomScale;
        const dpr = Math.min(2, global.devicePixelRatio || 1);
        const vp = page.getViewport({ scale: cssScale });
        const hiVp = page.getViewport({ scale: cssScale * dpr });

        const canvas = document.createElement('canvas');
        canvas.width = Math.max(1, Math.floor(hiVp.width));
        canvas.height = Math.max(1, Math.floor(hiVp.height));
        canvas.style.width = Math.floor(vp.width) + 'px';
        canvas.style.height = Math.floor(vp.height) + 'px';

        card.textContent = '';
        card.style.minHeight = '';
        card.appendChild(canvas);
        const c2d = canvas.getContext('2d', { alpha: false });
        await page.render({ canvasContext: c2d, viewport: hiVp }).promise;
      } catch (err) {
        card.dataset.rendered = '0';
        card.textContent = 'Error renderizando página ' + pageNum + ': ' + (err && err.message || err);
      }
    }

    function syncPageControls() {
      const total = pdfDoc ? pdfDoc.numPages : 0;
      pageInput.value = String(currentPage);
      pageInput.max = String(Math.max(1, total));
      pageTotalLbl.textContent = '/ ' + (total || '—');
      bPrev.disabled = currentPage <= 1;
      bNext.disabled = !total || currentPage >= total;
      zoomLbl.textContent = Math.round(zoomScale * 100) + ' %';
      bMode.textContent = singlePage ? 'Todas las páginas' : 'Página única';
      try { localStorage.setItem(memKey, String(currentPage)); } catch {}
      if (ctx.informarPosicion) ctx.informarPosicion('page=' + currentPage);
    }

    async function redrawStage() {
      if (!pdfDoc || destroyed) return;
      if (observer) { observer.disconnect(); observer = null; }
      stage.textContent = '';
      syncPageControls();

      if (singlePage) {
        const card = el('div', { className: 'v-pdf-page-card' }, 'Renderizando página ' + currentPage + '…');
        stage.appendChild(card);
        await renderPageToCard(currentPage, card);
        return;
      }

      const total = pdfDoc.numPages;
      const cards = [];
      for (let i = 1; i <= total; i++) {
        const card = el('div', {
          className: 'v-pdf-page-card',
          'data-page': String(i),
          style: { minHeight: '320px', minWidth: '240px', display: 'grid', placeItems: 'center', color: '#5c7a91', fontSize: '13px' }
        }, 'Página ' + i + ' / ' + total);
        stage.appendChild(card);
        cards.push(card);
      }

      if (typeof IntersectionObserver !== 'undefined') {
        observer = new IntersectionObserver((entries) => {
          entries.forEach((en) => {
            if (en.isIntersecting) {
              const p = Number(en.target.getAttribute('data-page') || '1');
              renderPageToCard(p, en.target);
            }
          });
        }, { root: stage, rootMargin: '420px 0px' });
        cards.forEach((c) => observer.observe(c));
      } else {
        for (let i = 0; i < Math.min(cards.length, 15); i++) {
          await renderPageToCard(i + 1, cards[i]);
        }
      }
      stage.onscroll = () => {
        if (singlePage || !cards.length) return;
        const refY = stage.scrollTop + 48;
        let bestPage = 1;
        for (let i = 0; i < cards.length; i++) {
          if (cards[i].offsetTop <= refY) bestPage = i + 1;
          else break;
        }
        if (bestPage !== currentPage) {
          currentPage = bestPage;
          pageInput.value = String(bestPage);
          bPrev.disabled = bestPage <= 1;
          bNext.disabled = bestPage >= total;
          try { localStorage.setItem(memKey, String(bestPage)); } catch {}
        }
      };
      if (cards[currentPage - 1]) {
        renderPageToCard(currentPage, cards[currentPage - 1]);
        if (currentPage > 1) cards[currentPage - 1].scrollIntoView({ block: 'start' });
      }
      if (cards[currentPage]) renderPageToCard(currentPage + 1, cards[currentPage]);
    }

    function goToPage(n) {
      if (!pdfDoc) return;
      const p = Math.max(1, Math.min(pdfDoc.numPages, Number(n) || 1));
      currentPage = p;
      if (singlePage) {
        redrawStage();
      } else {
        syncPageControls();
        const card = stage.querySelector('[data-page="' + p + '"]');
        if (card) {
          renderPageToCard(p, card);
          card.scrollIntoView({ behavior: 'smooth', block: 'start' });
        }
      }
    }

    bPrev.onclick = () => goToPage(currentPage - 1);
    bNext.onclick = () => goToPage(currentPage + 1);
    pageInput.onchange = () => goToPage(pageInput.value);
    bZoomIn.onclick = () => { zoomScale = Math.min(3.0, Math.round((zoomScale + 0.25) * 100) / 100); redrawStage(); };
    bZoomOut.onclick = () => { zoomScale = Math.max(0.5, Math.round((zoomScale - 0.25) * 100) / 100); redrawStage(); };
    bMode.onclick = () => { singlePage = !singlePage; redrawStage(); };

    unbindSwipe = attachSwipe(stage, () => { if (singlePage) goToPage(currentPage + 1); }, () => { if (singlePage) goToPage(currentPage - 1); });
    keyHandler = (ev) => {
      if (!singlePage) return;
      const tag = (ev.target && ev.target.tagName || '').toLowerCase();
      if (tag === 'input' || tag === 'textarea') return;
      if (ev.key === 'ArrowRight' || ev.key === 'PageDown') { ev.preventDefault(); goToPage(currentPage + 1); }
      else if (ev.key === 'ArrowLeft' || ev.key === 'PageUp') { ev.preventDefault(); goToPage(currentPage - 1); }
    };
    document.addEventListener('keydown', keyHandler);

    try {
      if (!global.SuisoVendor || typeof global.SuisoVendor.loadPDFJS !== 'function') {
        throw new Error('vendor-loader no disponible');
      }
      const loadBuf = typeof o.loadBuffer === 'function' ? o.loadBuffer : () => fetchFileBuffer(archivo, ctx);
      const [pdfjsLib, buf] = await Promise.all([
        global.SuisoVendor.loadPDFJS(),
        loadBuf()
      ]);
      if (destroyed) return { irA() {}, cerrar() {} };
      // Conservar copia independiente para pdf-lib (PDF.js puede transferir el ArrayBuffer al Worker).
      rawPdfBytes = new Uint8Array(buf).slice();
      const loadingTask = pdfjsLib.getDocument({ data: new Uint8Array(buf), useSystemFonts: true });
      pdfDoc = await loadingTask.promise;
      if (destroyed) { try { pdfDoc.destroy(); } catch {} return { irA() {}, cerrar() {} }; }
      const savedP = Number(localStorage.getItem(memKey) || '1');
      currentPage = Math.max(1, Math.min(pdfDoc.numPages, savedP || 1));
      infoLbl.textContent = 'PDF · ' + pdfDoc.numPages + ' pág. (' + (o.badgeText || 'PDF.js offline') + ')';
      await redrawStage();
    } catch (err) {
      if (typeof o.onError === 'function') {
        if (observer) { observer.disconnect(); observer = null; }
        if (unbindSwipe) unbindSwipe();
        if (keyHandler) document.removeEventListener('keydown', keyHandler);
        return o.onError(err);
      }
      stage.textContent = '';
      const errMsg = (err && err.name === 'PasswordException')
        ? 'Este PDF está protegido con contraseña.'
        : 'PDF.js no pudo renderizar este PDF (' + (err && err.message || 'error') + ').';
      infoLbl.textContent = errMsg;
      const obj = el('object', { data: o.fallbackUrl || archivo.url, type: 'application/pdf', className: 'v-pdf-frame' });
      const fallback = el('div', { className: 'v-subpanel' });
      fallback.append(
        el('p', {}, errMsg),
        el('a', { href: ctx.adapter.fileURL(ctx.root, archivo.relPath, true), className: 'pill-btn blue sm' }, 'Descargar ' + archivo.name)
      );
      obj.appendChild(fallback);
      stage.appendChild(obj);
    }

    return {
      irA(pos) {
        if (typeof pos === 'string' && pos.startsWith('page=')) {
          goToPage(Number(pos.slice(5)) || 1);
        }
      },
      cerrar() {
        destroyed = true;
        if (observer) { observer.disconnect(); observer = null; }
        if (unbindSwipe) unbindSwipe();
        if (keyHandler) document.removeEventListener('keydown', keyHandler);
        if (pdfDoc) { try { pdfDoc.destroy(); } catch {} pdfDoc = null; }
        rawPdfBytes = null;
      }
    };
  }

  register({
    id: 'pdf',
    nombre: 'PDF',
    extensiones: ['.pdf'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      return renderPDFViewer(contenedor, archivo, ctx, {
        enablePdfLibStudio: true,
        badgeText: 'PDF.js + pdf-lib offline'
      });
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
      const btnQueue = el('button', { className: 'pill-btn blue sm', type: 'button' }, 'Enviar a la barra de Modo Música');
      btnQueue.onclick = () => { if (ctx.onPlayAudio) ctx.onPlayAudio(archivo); };
      const audioActions = el('div', { className: 'v-toolbar', style: { marginTop: '10px' } });
      audioActions.appendChild(btnQueue);
      if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
        const btnWave = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-pack-launch': 'audio-studio', title: 'Abrir forma de onda y recortador WAV en Audio Studio' }, 'Editar onda');
        btnWave.onclick = () => global.SuisoPacksUI.openSuiteOverlay('audio-studio', {
          root: ctx.root,
          relPath: archivo.relPath,
          fileName: archivo.name,
          fileUrl: archivo.url,
          adapter: ctx.adapter,
          onRefresh: ctx.onRefresh,
          toast: ctx.notificar
        });
        const btnMedia = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-pack-launch': 'media-studio', title: 'Procesar o convertir con Media Studio (FFmpeg)' }, 'Media Studio');
        btnMedia.onclick = () => global.SuisoPacksUI.openSuiteOverlay('media-studio', {
          root: ctx.root,
          relPath: archivo.relPath,
          inputRel: archivo.relPath,
          fileName: archivo.name,
          fileUrl: archivo.url,
          adapter: ctx.adapter,
          onRefresh: ctx.onRefresh,
          toast: ctx.notificar
        });
        audioActions.append(btnWave, btnMedia);
      }
      contenedor.append(msg, audio, audioActions);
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
      if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
        const btnMedia = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-pack-launch': 'media-studio', title: 'Recortar, crear GIF, extraer audio o comprimir en Media Studio' }, 'Media Studio');
        btnMedia.onclick = () => global.SuisoPacksUI.openSuiteOverlay('media-studio', {
          root: ctx.root,
          relPath: archivo.relPath,
          inputRel: archivo.relPath,
          fileName: archivo.name,
          fileUrl: archivo.url,
          adapter: ctx.adapter,
          onRefresh: ctx.onRefresh,
          toast: ctx.notificar
        });
        bar.appendChild(btnMedia);
      }

      const video = el('video', { controls: 'true', src: archivo.url, className: 'v-video-player' });
      video.onerror = () => { msg.textContent = 'Este formato o códec de video no está soportado por el navegador.'; };
      const resumeKey = 'fg_video_' + archivo.relPath;
      let trackObjectUrl = '';

      async function attachSubtitles(subRelPath) {
        const raw = await ctx.adapter.readText(ctx.root, subRelPath);
        const vtt = global.FischglasCore && global.FischglasCore.srtToVtt
          ? global.FischglasCore.srtToVtt(raw)
          : ('WEBVTT\n\n' + raw.replace(/\r\n/g, '\n').replace(/(\d{2}:\d{2}:\d{2}),(\d{3})/g, '$1.$2'));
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
        const pathSub = (global.SuisoShell && global.SuisoShell.promptDialog)
          ? await global.SuisoShell.promptDialog('Cargar subtítulos', 'Ruta relativa del archivo .srt o .vtt:', guess)
          : prompt('Ruta relativa del archivo .srt o .vtt:', guess);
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
      if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
        const btnCM = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-pack-launch': 'code-studio', title: 'Abrir en Code Studio (CodeMirror 6)' }, 'CodeMirror');
        btnCM.onclick = () => global.SuisoPacksUI.openSuiteOverlay('code-studio', {
          root: ctx.root,
          relPath: archivo.relPath,
          fileName: archivo.name,
          adapter: ctx.adapter,
          onRefresh: ctx.onRefresh,
          toast: ctx.notificar
        });
        bar.appendChild(btnCM);
      }
      const iframe = el('iframe', { sandbox: '', src: archivo.url, className: 'v-pdf-frame', title: archivo.name });
      contenedor.append(notice, bar, iframe);
      btnCode.onclick = () => openTextBased(contenedor, archivo, ctx, 'text');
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
        const rawKb = (global.SuisoShell && global.SuisoShell.promptDialog)
          ? await global.SuisoShell.promptDialog('Partir archivo en bloques', 'Tamaño de cada parte en KB (mínimo 2 KB):', '1024')
          : prompt('Tamaño de cada parte en KB (mínimo 2 KB):', '1024');
        const mb = Number(rawKb || '0');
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

  global.FischglasViewers = {
    register,
    findForEntry,
    list: () => modules.slice(),
    el,
    fmtSize,
    fetchFileBuffer,
    attachSwipe,
    bytesToBase64,
    downloadBlob,
    renderPDFViewer
  };
})(window);
