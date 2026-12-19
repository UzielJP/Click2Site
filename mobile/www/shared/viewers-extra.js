/* Visores adicionales universales:
 * - OpenDocument (.odt, .odp)
 * - Rich Text Format (.rtf)
 * - Binarios legados OLE2 (.pub, .doc, .ppt) — vista previa de texto e imágenes
 * - Modelos 3D interactivos (.glb, .gltf, .stl, .obj)
 * - Bases de datos SQLite (.sqlite, .sqlite3, .db) con sql.js offline
 * - Jupyter Notebooks (.ipynb)
 * - Diffs / Patches (.diff, .patch)
 * Se registran sobre window.FischglasViewers compartiendo PC y Android.
 */
(function (global) {
  'use strict';
  const V = global.FischglasViewers;
  if (!V) return;
  const { register, el, fmtSize } = V;

  // 0. DECODIFICADORES OFFLINE DE IMÁGENES ESPECIALES (.heic/.heif, .tif/.tiff, .psd)
  async function decodeSpecialImage(archivo, ctx, ui) {
    const ext = String(ui && ui.ext || archivo.ext || '').toLowerCase();
    const cleanups = [];
    const buf = await V.fetchFileBuffer(archivo, ctx);

    if (ext === '.heic' || ext === '.heif') {
      ui.status.textContent = 'Decodificando HEIC/HEIF (heic2any offline)…';
      const heic2any = await global.SuisoVendor.loadHeic2Any();
      const srcBlob = new Blob([buf], { type: ext === '.heif' ? 'image/heif' : 'image/heic' });
      const converted = await heic2any({ blob: srcBlob, toType: 'image/png', quality: 0.92 });
      const outBlob = Array.isArray(converted) ? converted[0] : converted;
      const objUrl = URL.createObjectURL(outBlob);
      cleanups.push(() => { try { URL.revokeObjectURL(objUrl); } catch {} });
      ui.img.src = objUrl;
      ui.img.onload = () => {
        ui.status.textContent = ext.toUpperCase().slice(1) + ' decodificado offline · ' + ui.img.naturalWidth + ' × ' + ui.img.naturalHeight + ' px';
        if (ui.applyImgZoom) ui.applyImgZoom();
      };
      return { cleanup: () => cleanups.forEach((fn) => fn()) };
    }

    if (ext === '.tif' || ext === '.tiff') {
      ui.status.textContent = 'Decodificando TIFF (UTIF2 offline)…';
      const UTIF = await global.SuisoVendor.loadUTIF();
      const ifds = UTIF.decode(buf);
      if (!ifds || !ifds.length) throw new Error('Archivo TIFF vacío o dañado.');

      let activePage = 0;
      const pageUrls = new Map();

      function showTiffPage(idx) {
        activePage = Math.max(0, Math.min(ifds.length - 1, idx));
        const ifd = ifds[activePage];
        if (!pageUrls.has(activePage)) {
          UTIF.decodeImage(buf, ifd);
          const rgba = UTIF.toRGBA8(ifd);
          const w = ifd.width || 1;
          const h = ifd.height || 1;
          const cv = document.createElement('canvas');
          cv.width = w;
          cv.height = h;
          const c2d = cv.getContext('2d');
          const imgData = c2d.createImageData(w, h);
          imgData.data.set(rgba);
          c2d.putImageData(imgData, 0, 0);
          pageUrls.set(activePage, { url: cv.toDataURL('image/png'), w, h });
        }
        const rendered = pageUrls.get(activePage);
        ui.img.src = rendered.url;
        ui.status.textContent = 'TIFF · ' + rendered.w + ' × ' + rendered.h + ' px' + (ifds.length > 1 ? (' · Pág. ' + (activePage + 1) + '/' + ifds.length) : '');
        if (ui.applyImgZoom) ui.applyImgZoom();
      }

      if (ifds.length > 1 && ui.specialBox) {
        ui.specialBox.classList.remove('hidden');
        ui.specialBox.textContent = '';
        const pBar = el('div', { className: 'v-toolbar' });
        const bPrev = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Pág. anterior');
        const pLbl = el('strong', {}, 'Página 1 / ' + ifds.length);
        const bNext = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Pág. siguiente ›');
        const update = (next) => {
          showTiffPage(next);
          pLbl.textContent = 'Página ' + (activePage + 1) + ' / ' + ifds.length;
          bPrev.disabled = activePage <= 0;
          bNext.disabled = activePage >= ifds.length - 1;
        };
        bPrev.onclick = () => update(activePage - 1);
        bNext.onclick = () => update(activePage + 1);
        bPrev.disabled = true;
        pBar.append(bPrev, pLbl, bNext);
        ui.specialBox.appendChild(pBar);
      }

      showTiffPage(0);
      return { cleanup: () => cleanups.forEach((fn) => fn()) };
    }

    if (ext === '.psd') {
      ui.status.textContent = 'Decodificando Photoshop PSD (ag-psd offline)…';
      const agPsd = await global.SuisoVendor.loadAgPsd();
      const psd = agPsd.readPsd(buf, { skipLayerImageData: false, skipCompositeImageData: false });

      function canvasToUrl(cv) {
        return cv && typeof cv.toDataURL === 'function' ? cv.toDataURL('image/png') : '';
      }

      let compositeCanvas = psd.canvas || null;
      if (!compositeCanvas && psd.width && psd.height) {
        compositeCanvas = document.createElement('canvas');
        compositeCanvas.width = psd.width;
        compositeCanvas.height = psd.height;
        const c2d = compositeCanvas.getContext('2d');
        const drawLayers = (list) => {
          (list || []).forEach((ly) => {
            if (ly.hidden) return;
            if (ly.children && ly.children.length) {
              drawLayers(ly.children);
            } else if (ly.canvas) {
              c2d.save();
              c2d.globalAlpha = ly.opacity != null ? ly.opacity : 1;
              c2d.drawImage(ly.canvas, ly.left || 0, ly.top || 0);
              c2d.restore();
            }
          });
        };
        drawLayers(psd.children);
      }

      const compUrl = canvasToUrl(compositeCanvas);
      if (!compUrl) throw new Error('El PSD no contiene imagen compuesta ni capas renderizables.');
      ui.img.src = compUrl;
      ui.status.textContent = 'PSD · ' + (psd.width || ui.img.naturalWidth) + ' × ' + (psd.height || ui.img.naturalHeight) + ' px';
      if (ui.applyImgZoom) ui.applyImgZoom();

      // Panel discreto de capas para inspeccionar composición o capas individuales.
      const flatLayers = [];
      function collectLayers(list, depth) {
        (list || []).forEach((ly) => {
          flatLayers.push({ layer: ly, depth });
          if (ly.children && ly.children.length) collectLayers(ly.children, depth + 1);
        });
      }
      collectLayers(psd.children, 0);

      if (flatLayers.length && ui.specialBox) {
        ui.specialBox.classList.remove('hidden');
        ui.specialBox.textContent = '';
        const lBar = el('div', { className: 'v-toolbar' });
        const selLayer = el('select', { className: 'aero-select sm', style: { maxWidth: '280px' }, 'aria-label': 'Capas PSD' });
        selLayer.appendChild(el('option', { value: '-1' }, 'Vista compuesta (' + flatLayers.length + ' capas)'));
        flatLayers.forEach((item, idx) => {
          const ly = item.layer;
          const prefix = item.depth > 0 ? '  '.repeat(Math.min(3, item.depth)) + '↳ ' : '';
          const vis = ly.hidden ? ' [oculta]' : '';
          selLayer.appendChild(el('option', { value: String(idx) }, prefix + (ly.name || ('Capa ' + (idx + 1))) + vis));
        });
        selLayer.onchange = () => {
          const idx = Number(selLayer.value);
          if (idx < 0) {
            ui.img.src = compUrl;
            ui.status.textContent = 'PSD compuesto · ' + psd.width + ' × ' + psd.height + ' px';
          } else {
            const ly = flatLayers[idx] && flatLayers[idx].layer;
            const u = ly && ly.canvas ? canvasToUrl(ly.canvas) : '';
            if (u) {
              ui.img.src = u;
              ui.status.textContent = 'Capa: ' + (ly.name || ('#' + (idx + 1))) + ' (' + ly.canvas.width + ' × ' + ly.canvas.height + ' px)';
            } else {
              ui.img.src = compUrl;
              ui.status.textContent = 'Capa sin mapa de píxeles propio (mostrando compuesta).';
            }
          }
          if (ui.applyImgZoom) ui.applyImgZoom();
        };
        lBar.append(el('span', { className: 'muted-note' }, 'Capas PSD:'), selLayer);
        ui.specialBox.appendChild(lBar);
      }

      return { cleanup: () => cleanups.forEach((fn) => fn()) };
    }

    ui.img.src = archivo.url;
    return { cleanup: () => {} };
  }
  V.decodeSpecialImage = decodeSpecialImage;

  // Helper natural para puente local LibreOffice en PC (.pub/.doc/.ppt/.odt/.odp):
  // si soffice está instalado en PC, renderiza silenciosamente en PDF.js con un toggle discreto
  // "Vista sin formato / extraer texto"; si no está instalado (o en Android), usa el visor offline sin alertas.
  async function openWithNaturalLibreOffice(contenedor, archivo, ctx, renderOfflineFn) {
    let loAvailable = false;
    if (ctx.adapter && typeof ctx.adapter.officeCapabilities === 'function' && typeof ctx.adapter.fetchOfficePdfBuffer === 'function') {
      try {
        const caps = await ctx.adapter.officeCapabilities();
        loAvailable = !!(caps && caps.available);
      } catch {}
    }

    let closed = false;
    let activeHandle = null;

    async function showOffline(canSwitchBackToLO) {
      if (activeHandle && activeHandle.cerrar) { try { activeHandle.cerrar(); } catch {} activeHandle = null; }
      let actionBtn = null;
      if (canSwitchBackToLO) {
        actionBtn = el('button', { className: 'pill-btn blue sm', type: 'button' }, 'Vista fiel (LibreOffice)');
        actionBtn.onclick = () => { showLibreOffice(); };
      } else if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
        actionBtn = el('button', {
          className: 'pill-btn blue sm',
          type: 'button',
          'data-pack-launch': 'office-wasm',
          title: 'Abrir con renderizado completo LibreOffice WebAssembly sin instalar LibreOffice en el equipo'
        }, 'Abrir con Office WASM');
        actionBtn.onclick = () => global.SuisoPacksUI.openSuiteOverlay('office-wasm', {
          root: ctx.root,
          relPath: archivo.relPath,
          fileName: archivo.name,
          fileUrl: archivo.url,
          adapter: ctx.adapter,
          onRefresh: ctx.onRefresh,
          toast: ctx.notificar
        });
      }
      activeHandle = await renderOfflineFn(actionBtn);
    }

    async function showLibreOffice() {
      if (activeHandle && activeHandle.cerrar) { try { activeHandle.cerrar(); } catch {} activeHandle = null; }
      const bRaw = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Vista sin formato / extraer texto');
      bRaw.onclick = () => { showOffline(true); };
      activeHandle = await V.renderPDFViewer(contenedor, archivo, ctx, {
        loadingText: 'Preparando vista fiel con LibreOffice local…',
        badgeText: 'LibreOffice local',
        memKey: 'fg_office_pdf_' + archivo.relPath,
        extraButtons: [bRaw],
        enablePdfLibStudio: false,
        loadBuffer: () => ctx.adapter.fetchOfficePdfBuffer(ctx.root, archivo.relPath),
        fallbackUrl: ctx.adapter.officePdfURL ? ctx.adapter.officePdfURL(ctx.root, archivo.relPath) : archivo.url,
        onError: async () => {
          // Degradación completamente natural al visor offline Go/JS sin popups de error.
          if (!closed) {
            await showOffline(false);
          }
          return { irA() {}, cerrar() {} };
        }
      });
    }

    if (loAvailable && typeof V.renderPDFViewer === 'function') {
      await showLibreOffice();
    } else {
      await showOffline(false);
    }

    return {
      irA(pos) { if (activeHandle && activeHandle.irA) activeHandle.irA(pos); },
      cerrar() {
        closed = true;
        if (activeHandle && activeHandle.cerrar) { try { activeHandle.cerrar(); } catch {} activeHandle = null; }
      }
    };
  }

  function renderRichDocument(contenedor, doc, extraToolbarBtn) {
    contenedor.textContent = '';
    if (extraToolbarBtn) {
      const bar = el('div', { className: 'v-toolbar' });
      bar.appendChild(extraToolbarBtn);
      contenedor.appendChild(bar);
    }
    if (doc.notice) {
      contenedor.appendChild(el('div', { className: 'aero-callout-blue' }, doc.notice));
    }
    const page = el('div', { className: 'v-epub-reader' });
    const blocks = doc.blocks || [];
    if (!blocks.length && !(doc.tables || []).length && !(doc.images || []).length) {
      page.appendChild(el('p', { className: 'muted-note' }, 'No se encontró texto ni imágenes legibles en este documento.'));
    }
    blocks.forEach((b) => {
      if (b.kind === 'h1' || b.kind === 'h2' || b.kind === 'h3') {
        page.appendChild(el(b.kind, {}, b.text));
      } else if (b.kind === 'li') {
        page.appendChild(el('div', { className: 'v-md-li' }, '• ' + b.text));
      } else {
        page.appendChild(el('p', {}, b.text));
      }
    });
    (doc.tables || []).forEach((tb) => {
      const wrap = el('div', { className: 'v-table-wrap', style: { flex: 'none', margin: '12px 0' } });
      const tbl = el('table', { className: 'v-table' });
      (tb.rows || []).forEach((r, idx) => {
        const tr = el('tr');
        r.forEach((c) => tr.appendChild(el(idx === 0 ? 'th' : 'td', {}, c)));
        tbl.appendChild(tr);
      });
      wrap.appendChild(tbl);
      page.appendChild(wrap);
    });
    (doc.images || []).forEach((im) => {
      page.appendChild(el('img', { src: im.dataUri, alt: im.name || 'Imagen incrustada' }));
    });
    contenedor.appendChild(page);
  }

  // 1. LIBREOFFICE WRITER (.odt) — natural PC bridge + offline Go parser
  register({
    id: 'odt',
    nombre: 'OpenDocument (.odt)',
    extensiones: ['.odt'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      return openWithNaturalLibreOffice(contenedor, archivo, ctx, async (backBtn) => {
        contenedor.textContent = 'Leyendo documento OpenDocument (.odt)…';
        const doc = await ctx.adapter.readODT(ctx.root, archivo.relPath);
        renderRichDocument(contenedor, doc, backBtn);
        return { irA() {}, cerrar() {} };
      });
    }
  });

  // 2. LIBREOFFICE IMPRESS (.odp) — natural PC bridge + pantalla completa offline
  register({
    id: 'odp',
    nombre: 'Presentación (.odp)',
    extensiones: ['.odp'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      return openWithNaturalLibreOffice(contenedor, archivo, ctx, async (backBtn) => {
        contenedor.textContent = 'Leyendo presentación OpenDocument (.odp)…';
        const pres = await ctx.adapter.readODP(ctx.root, archivo.relPath);
        contenedor.textContent = '';
        let idx = 0;

        const bar = el('div', { className: 'v-toolbar' });
        const bPrev = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Anterior');
        const lbl = el('strong');
        const bNext = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Siguiente ›');
        bar.append(bPrev, lbl, bNext);
        if (backBtn) bar.appendChild(backBtn);

        const stageWrap = el('div', { className: 'v-pptx-wrap' });
        const stage = el('div', { className: 'v-pptx-stage' });
        stageWrap.appendChild(stage);
        const thumbs = el('div', { className: 'v-pptx-thumbs' });
        contenedor.append(bar, stageWrap, thumbs);

        function draw() {
          const s = pres.slides[idx];
          lbl.textContent = 'Diapositiva ' + (idx + 1) + ' / ' + pres.slides.length;
          bPrev.disabled = idx <= 0;
          bNext.disabled = idx >= pres.slides.length - 1;
          stage.textContent = '';
          thumbs.textContent = '';
          (pres.slides || []).forEach((_, i) => {
            const b = el('button', { className: 'v-pptx-thumb' + (i === idx ? ' active' : ''), type: 'button' }, String(i + 1));
            b.onclick = () => { idx = i; draw(); };
            thumbs.appendChild(b);
          });
          if (!s) return;
          (s.placedImages || []).forEach((im) => {
            const img = el('img', { src: im.dataUri, alt: im.name, className: 'v-pptx-img' });
            if (im.wPercent > 0 && im.hPercent > 0) {
              Object.assign(img.style, {
                position: 'absolute',
                left: im.xPercent + '%',
                top: im.yPercent + '%',
                width: im.wPercent + '%',
                height: im.hPercent + '%'
              });
            }
            stage.appendChild(img);
          });
          (s.boxes || []).forEach((bx) => {
            const box = el('div', { className: 'v-pptx-box' }, bx.text);
            if (bx.wPercent > 0) {
              Object.assign(box.style, {
                position: 'absolute',
                left: bx.xPercent + '%',
                top: bx.yPercent + '%',
                width: bx.wPercent + '%',
                minHeight: bx.hPercent + '%'
              });
            }
            if (bx.fontPt) box.style.fontSize = Math.max(12, Math.min(28, bx.fontPt)) + 'px';
            stage.appendChild(box);
          });
        }

        bPrev.onclick = () => { if (idx > 0) { idx--; draw(); } };
        bNext.onclick = () => { if (idx < pres.slides.length - 1) { idx++; draw(); } };
        const unbindSwipe = V.attachSwipe ? V.attachSwipe(stageWrap, () => bNext.click(), () => bPrev.click()) : null;
        const keyHandler = (ev) => {
          if (ev.key === 'ArrowRight' || ev.key === ' ') { ev.preventDefault(); bNext.click(); }
          else if (ev.key === 'ArrowLeft') { ev.preventDefault(); bPrev.click(); }
        };
        document.addEventListener('keydown', keyHandler);
        draw();
        return {
          irA(pos) { if (String(pos).startsWith('slide=')) { idx = Math.max(0, Math.min(pres.slides.length - 1, Number(String(pos).slice(6)) || 0)); draw(); } },
          cerrar() { if (unbindSwipe) unbindSwipe(); document.removeEventListener('keydown', keyHandler); }
        };
      });
    }
  });

  // 3. RICH TEXT FORMAT (.rtf)
  register({
    id: 'rtf',
    nombre: 'Documento RTF (.rtf)',
    extensiones: ['.rtf'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Leyendo archivo RTF…';
      const doc = await ctx.adapter.readRTF(ctx.root, archivo.relPath);
      renderRichDocument(contenedor, doc);
      return { irA() {}, cerrar() {} };
    }
  });

  // 4. BINARIOS LEGADOS OLE2 (.pub Publisher, .doc, .ppt) — natural PC bridge + offline Go extractor
  register({
    id: 'legacy-office',
    nombre: 'Documento legado (.pub/.doc/.ppt)',
    extensiones: ['.pub', '.doc', '.ppt'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      return openWithNaturalLibreOffice(contenedor, archivo, ctx, async (backBtn) => {
        contenedor.textContent = 'Extrayendo vista previa del archivo binario legado…';
        const doc = await ctx.adapter.readLegacyDoc(ctx.root, archivo.relPath);
        renderRichDocument(contenedor, doc, backBtn);
        return { irA() {}, cerrar() {} };
      });
    }
  });

  // 5. DIFF / PATCH COLOREADO (.diff, .patch)
  register({
    id: 'diff',
    nombre: 'Diff / Patch',
    extensiones: ['.diff', '.patch'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Cargando diferencias…';
      const raw = await ctx.adapter.readText(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const box = el('div', { className: 'v-diff-box' });
      String(raw || '').replace(/\r\n/g, '\n').split('\n').forEach((ln) => {
        let cls = 'v-diff-eq';
        if (ln.startsWith('+') && !ln.startsWith('+++')) cls = 'v-diff-add';
        else if (ln.startsWith('-') && !ln.startsWith('---')) cls = 'v-diff-del';
        else if (ln.startsWith('@@') || ln.startsWith('diff ')) cls = 'v-diff-eq';
        const row = el('div', { className: cls }, ln || ' ');
        if (ln.startsWith('@@') || ln.startsWith('diff ')) {
          row.style.background = '#e8f4ff';
          row.style.color = '#0d5082';
          row.style.fontWeight = '700';
        }
        box.appendChild(row);
      });
      contenedor.appendChild(box);
      return { irA() {}, cerrar() {} };
    }
  });

  // 6. JUPYTER NOTEBOOK (.ipynb)
  register({
    id: 'notebook',
    nombre: 'Jupyter Notebook (.ipynb)',
    extensiones: ['.ipynb'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Leyendo notebook…';
      const raw = await ctx.adapter.readText(ctx.root, archivo.relPath);
      const nb = JSON.parse(raw);
      contenedor.textContent = '';
      const cells = Array.isArray(nb.cells) ? nb.cells : [];
      const wrap = el('div', { className: 'v-text-pane', style: { background: 'transparent', border: 'none', padding: '0' } });
      const lang = (nb.metadata && nb.metadata.kernelspec && nb.metadata.kernelspec.display_name) || 'Notebook';
      wrap.appendChild(el('div', { className: 'aero-callout-blue', style: { marginBottom: '10px' } }, lang + ' · ' + cells.length + ' celda(s) (salidas HTML aisladas en sandbox)'));

      cells.forEach((cell, idx) => {
        const card = el('div', { className: 'v-nb-cell' });
        const src = Array.isArray(cell.source) ? cell.source.join('') : String(cell.source || '');
        if (cell.cell_type === 'markdown') {
          card.appendChild(el('div', { className: 'v-nb-badge' }, 'Markdown [' + (idx + 1) + ']'));
          const blocks = global.FischglasCore && global.FischglasCore.parseMarkdownBlocks
            ? global.FischglasCore.parseMarkdownBlocks(src)
            : [{ type: 'p', text: src }];
          blocks.forEach((b) => {
            if (b.type === 'code') card.appendChild(el('pre', { className: 'v-pre' }, b.text));
            else if (b.type === 'h1' || b.type === 'h2' || b.type === 'h3') card.appendChild(el(b.type, {}, b.text));
            else if (b.type === 'li') card.appendChild(el('div', {}, '• ' + b.text));
            else if (b.type === 'quote') card.appendChild(el('blockquote', {}, b.text));
            else if (b.text) card.appendChild(el('p', {}, b.text));
          });
        } else {
          const ec = cell.execution_count != null ? cell.execution_count : ' ';
          card.appendChild(el('div', { className: 'v-nb-badge' }, 'In [' + ec + ']:'));
          card.appendChild(el('pre', { className: 'v-pre', style: { minHeight: '0' } }, src));
          (cell.outputs || []).forEach((out) => {
            if (out.output_type === 'stream') {
              const txt = Array.isArray(out.text) ? out.text.join('') : String(out.text || '');
              card.appendChild(el('pre', { className: 'v-pre', style: { minHeight: '0', marginTop: '6px', background: '#f1f6fa' } }, txt));
            } else if (out.output_type === 'error') {
              const tb = Array.isArray(out.traceback) ? out.traceback.join('\n').replace(/\x1b\[[0-9;]*m/g, '') : String(out.evalue || 'Error');
              card.appendChild(el('pre', { className: 'aero-callout-red', style: { marginTop: '6px', whiteSpace: 'pre-wrap' } }, tb));
            } else if (out.data) {
              if (out.data['image/png']) {
                const b64 = Array.isArray(out.data['image/png']) ? out.data['image/png'].join('') : out.data['image/png'];
                card.appendChild(el('img', { src: 'data:image/png;base64,' + b64.trim(), className: 'v-image-preview', style: { marginTop: '8px' } }));
              } else if (out.data['image/jpeg']) {
                const b64 = Array.isArray(out.data['image/jpeg']) ? out.data['image/jpeg'].join('') : out.data['image/jpeg'];
                card.appendChild(el('img', { src: 'data:image/jpeg;base64,' + b64.trim(), className: 'v-image-preview', style: { marginTop: '8px' } }));
              } else if (out.data['text/html']) {
                const html = Array.isArray(out.data['text/html']) ? out.data['text/html'].join('') : String(out.data['text/html']);
                card.appendChild(el('iframe', { sandbox: '', srcdoc: html, style: { width: '100%', height: '240px', border: '1px solid #cde2f3', borderRadius: '6px', marginTop: '8px', background: '#fff' } }));
              } else if (out.data['text/plain']) {
                const txt = Array.isArray(out.data['text/plain']) ? out.data['text/plain'].join('') : String(out.data['text/plain']);
                card.appendChild(el('pre', { className: 'v-pre', style: { minHeight: '0', marginTop: '6px', background: '#f1f6fa' } }, txt));
              }
            }
          });
        }
        wrap.appendChild(card);
      });
      contenedor.appendChild(wrap);
      return { irA() {}, cerrar() {} };
    }
  });

  // 7. MODELOS 3D INTERACTIVOS (.glb, .gltf, .stl, .obj) — Canvas 2D software renderer cero-CDN
  function normalizeMesh(verts, faces) {
    if (!verts.length) return { verts: [], faces: [] };
    let minX = Infinity, minY = Infinity, minZ = Infinity;
    let maxX = -Infinity, maxY = -Infinity, maxZ = -Infinity;
    for (const v of verts) {
      if (v[0] < minX) minX = v[0]; if (v[0] > maxX) maxX = v[0];
      if (v[1] < minY) minY = v[1]; if (v[1] > maxY) maxY = v[1];
      if (v[2] < minZ) minZ = v[2]; if (v[2] > maxZ) maxZ = v[2];
    }
    const cx = (minX + maxX) / 2, cy = (minY + maxY) / 2, cz = (minZ + maxZ) / 2;
    const span = Math.max(maxX - minX, maxY - minY, maxZ - minZ) || 1;
    const scale = 1.6 / span;
    return {
      verts: verts.map((v) => [(v[0] - cx) * scale, (v[1] - cy) * scale, (v[2] - cz) * scale]),
      faces
    };
  }

  function parseOBJ(text) {
    const verts = [], faces = [];
    for (const raw of text.split(/\r?\n/)) {
      const line = raw.trim();
      if (line.startsWith('v ')) {
        const p = line.split(/\s+/);
        verts.push([Number(p[1]) || 0, Number(p[2]) || 0, Number(p[3]) || 0]);
      } else if (line.startsWith('f ')) {
        const p = line.split(/\s+/).slice(1).map((tok) => {
          const idx = parseInt(tok.split('/')[0], 10);
          return idx < 0 ? verts.length + idx : idx - 1;
        });
        for (let i = 1; i + 1 < p.length; i++) faces.push([p[0], p[i], p[i + 1]]);
      }
    }
    return normalizeMesh(verts, faces);
  }

  function parseSTL(buf) {
    const dv = new DataView(buf);
    const verts = [], faces = [];
    const triCount = buf.byteLength >= 84 ? dv.getUint32(80, true) : 0;
    if (84 + triCount * 50 === buf.byteLength && triCount > 0 && triCount <= 300000) {
      let off = 84;
      for (let i = 0; i < triCount; i++) {
        off += 12;
        const base = verts.length;
        for (let k = 0; k < 3; k++) {
          verts.push([dv.getFloat32(off, true), dv.getFloat32(off + 4, true), dv.getFloat32(off + 8, true)]);
          off += 12;
        }
        faces.push([base, base + 1, base + 2]);
        off += 2;
      }
      return normalizeMesh(verts, faces);
    }
    const text = new TextDecoder().decode(buf);
    const re = /vertex\s+([-+0-9.eE]+)\s+([-+0-9.eE]+)\s+([-+0-9.eE]+)/g;
    let m;
    while ((m = re.exec(text)) !== null) {
      verts.push([Number(m[1]), Number(m[2]), Number(m[3])]);
      if (verts.length % 3 === 0) {
        const b = verts.length - 3;
        faces.push([b, b + 1, b + 2]);
      }
    }
    return normalizeMesh(verts, faces);
  }

  function parseGLTFOrGLB(buf, isGLB) {
    let jsonObj, binChunk = null;
    if (isGLB) {
      const dv = new DataView(buf);
      if (buf.byteLength < 20 || dv.getUint32(0, true) !== 0x46546c67) throw new Error('Archivo GLB inválido');
      let off = 12;
      while (off + 8 <= buf.byteLength) {
        const len = dv.getUint32(off, true);
        const type = dv.getUint32(off + 4, true);
        off += 8;
        if (type === 0x4e4f534a) jsonObj = JSON.parse(new TextDecoder().decode(new Uint8Array(buf, off, len)));
        else if (type === 0x004e4942) binChunk = new Uint8Array(buf, off, len);
        off += len;
      }
    } else {
      jsonObj = JSON.parse(new TextDecoder().decode(buf));
    }
    if (!jsonObj) throw new Error('JSON glTF no encontrado');
    const verts = [], faces = [];
    const accessors = jsonObj.accessors || [];
    const views = jsonObj.bufferViews || [];
    const getBuffer = (bv) => {
      if (binChunk) return binChunk.subarray(bv.byteOffset || 0, (bv.byteOffset || 0) + bv.byteLength);
      const bSpec = (jsonObj.buffers || [])[bv.buffer || 0];
      if (bSpec && bSpec.uri && bSpec.uri.startsWith('data:')) {
        const raw = atob(bSpec.uri.split(',')[1] || '');
        const arr = new Uint8Array(raw.length);
        for (let i = 0; i < raw.length; i++) arr[i] = raw.charCodeAt(i);
        return arr.subarray(bv.byteOffset || 0, (bv.byteOffset || 0) + bv.byteLength);
      }
      return null;
    };
    for (const msh of (jsonObj.meshes || [])) {
      for (const prim of (msh.primitives || [])) {
        const posAcc = accessors[prim.attributes && prim.attributes.POSITION];
        if (!posAcc) continue;
        const posBuf = getBuffer(views[posAcc.bufferView]);
        if (!posBuf) continue;
        const dv = new DataView(posBuf.buffer, posBuf.byteOffset + (posAcc.byteOffset || 0));
        const stride = (views[posAcc.bufferView].byteStride) || 12;
        const base = verts.length;
        for (let i = 0; i < posAcc.count; i++) {
          const o = i * stride;
          verts.push([dv.getFloat32(o, true), dv.getFloat32(o + 4, true), dv.getFloat32(o + 8, true)]);
        }
        if (prim.indices != null) {
          const idxAcc = accessors[prim.indices];
          const idxBuf = getBuffer(views[idxAcc.bufferView]);
          if (idxBuf) {
            const idv = new DataView(idxBuf.buffer, idxBuf.byteOffset + (idxAcc.byteOffset || 0));
            const readIdx = (k) => idxAcc.componentType === 5125 ? idv.getUint32(k * 4, true) : (idxAcc.componentType === 5123 ? idv.getUint16(k * 2, true) : idv.getUint8(k));
            for (let i = 0; i + 2 < idxAcc.count; i += 3) {
              faces.push([base + readIdx(i), base + readIdx(i + 1), base + readIdx(i + 2)]);
            }
          }
        } else {
          for (let i = 0; i + 2 < posAcc.count; i += 3) faces.push([base + i, base + i + 1, base + i + 2]);
        }
      }
    }
    return normalizeMesh(verts, faces);
  }

  function hasWebGLSupport() {
    try {
      const testCanvas = document.createElement('canvas');
      return !!(testCanvas.getContext('webgl2') || testCanvas.getContext('webgl') || testCanvas.getContext('experimental-webgl'));
    } catch {
      return false;
    }
  }

  async function openModel3DWebGL(contenedor, buf, ext) {
    const THREE = await global.SuisoVendor.loadThreeJS();
    contenedor.textContent = '';

    let wireframe = false;
    let shadowsOn = true;
    let autoSpin = false;
    let destroyed = false;
    let rafId = 0;

    const bar = el('div', { className: 'v-toolbar' });
    const bWire = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Malla');
    const bShadow = el('button', { className: 'pill-btn blue sm', type: 'button' }, 'Sombras');
    const bSpin = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Auto-girar');
    const bReset = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Restablecer');
    const stats = el('span', { className: 'muted-note' }, 'WebGL PBR (Three.js offline) · Arrastrá para orbitar');
    bar.append(bWire, bShadow, bSpin, bReset, stats);

    const host = el('div', {
      className: 'v-3d-canvas',
      style: { width: '100%', height: 'calc(100vh - 165px)', minHeight: '360px', position: 'relative', overflow: 'hidden', borderRadius: '10px', background: 'linear-gradient(180deg, #e7f3fc 0%, #f5fafe 60%, #ddebf5 100%)' }
    });
    contenedor.append(bar, host);

    const w0 = Math.max(320, host.clientWidth || 720);
    const h0 = Math.max(300, host.clientHeight || 480);

    const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true, preserveDrawingBuffer: false });
    renderer.setPixelRatio(Math.min(2, global.devicePixelRatio || 1));
    renderer.setSize(w0, h0);
    renderer.shadowMap.enabled = true;
    renderer.shadowMap.type = THREE.PCFSoftShadowMap;
    if (THREE.sRGBEncoding) renderer.outputEncoding = THREE.sRGBEncoding;
    if (THREE.ACESFilmicToneMapping) {
      renderer.toneMapping = THREE.ACESFilmicToneMapping;
      renderer.toneMappingExposure = 1.1;
    }
    renderer.domElement.style.display = 'block';
    renderer.domElement.style.width = '100%';
    renderer.domElement.style.height = '100%';
    host.appendChild(renderer.domElement);

    const scene = new THREE.Scene();
    const camera = new THREE.PerspectiveCamera(45, w0 / h0, 0.01, 1000);

    // Iluminación PBR de estudio (hemisferio + luz clave con sombra + luz de relleno)
    const hemi = new THREE.HemisphereLight(0xf5fbff, 0x7c97ad, 0.95);
    scene.add(hemi);
    const keyLight = new THREE.DirectionalLight(0xffffff, 1.35);
    keyLight.position.set(4, 7, 5);
    keyLight.castShadow = true;
    keyLight.shadow.mapSize.width = 1024;
    keyLight.shadow.mapSize.height = 1024;
    keyLight.shadow.bias = -0.0005;
    scene.add(keyLight);
    const rimLight = new THREE.DirectionalLight(0x88cfff, 0.55);
    rimLight.position.set(-5, 3, -4);
    scene.add(rimLight);

    const ground = new THREE.Mesh(
      new THREE.PlaneGeometry(24, 24),
      new THREE.ShadowMaterial({ opacity: 0.18 })
    );
    ground.rotation.x = -Math.PI / 2;
    ground.receiveShadow = true;
    scene.add(ground);

    const grid = new THREE.GridHelper(10, 20, 0x7aa7c7, 0xc3dceb);
    grid.material.opacity = 0.45;
    grid.material.transparent = true;
    scene.add(grid);

    const controls = new THREE.OrbitControls(camera, renderer.domElement);
    controls.enableDamping = true;
    controls.dampingFactor = 0.08;

    let rootObj = null;
    if (ext === '.glb' || ext === '.gltf') {
      const loader = new THREE.GLTFLoader();
      const gltf = await new Promise((resolve, reject) => {
        loader.parse(ext === '.glb' ? buf : new TextDecoder().decode(buf), '', resolve, reject);
      });
      rootObj = gltf.scene || (gltf.scenes && gltf.scenes[0]) || new THREE.Group();
    } else if (ext === '.stl') {
      const loader = new THREE.STLLoader();
      const geom = loader.parse(buf);
      geom.computeVertexNormals();
      const mat = new THREE.MeshStandardMaterial({ color: 0x3b95d6, metalness: 0.25, roughness: 0.45 });
      rootObj = new THREE.Mesh(geom, mat);
    } else if (ext === '.obj') {
      const loader = new THREE.OBJLoader();
      rootObj = loader.parse(new TextDecoder().decode(buf));
    } else {
      throw new Error('Formato 3D no reconocido: ' + ext);
    }

    let meshCount = 0;
    let triCount = 0;
    const materials = [];
    rootObj.traverse((node) => {
      if (!node.isMesh) return;
      meshCount++;
      node.castShadow = true;
      node.receiveShadow = true;
      if (node.geometry) {
        if (!node.geometry.attributes.normal) node.geometry.computeVertexNormals();
        if (node.geometry.index) triCount += Math.floor(node.geometry.index.count / 3);
        else if (node.geometry.attributes.position) triCount += Math.floor(node.geometry.attributes.position.count / 3);
      }
      if (!node.material) {
        node.material = new THREE.MeshStandardMaterial({ color: 0x4ca2e0, metalness: 0.2, roughness: 0.5 });
      }
      const list = Array.isArray(node.material) ? node.material : [node.material];
      list.forEach((m) => materials.push(m));
    });

    // Normalizar tamaño y centrar sobre el plano Y=0
    const box = new THREE.Box3().setFromObject(rootObj);
    const size = box.getSize(new THREE.Vector3());
    const center = box.getCenter(new THREE.Vector3());
    const maxDim = Math.max(size.x, size.y, size.z) || 1;
    const normScale = 2.6 / maxDim;
    rootObj.scale.multiplyScalar(normScale);
    rootObj.position.set(-center.x * normScale, -box.min.y * normScale, -center.z * normScale);
    scene.add(rootObj);

    const fitHeight = Math.max(0.6, (size.y * normScale) * 0.5);
    function resetCamera() {
      camera.position.set(3.2, fitHeight + 1.8, 3.6);
      controls.target.set(0, fitHeight, 0);
      controls.update();
    }
    resetCamera();

    stats.textContent = 'WebGL PBR · ' + meshCount + ' malla(s) · ' + triCount.toLocaleString('es-AR') + ' triángulos · Arrastrá para orbitar';

    bWire.onclick = () => {
      wireframe = !wireframe;
      bWire.textContent = wireframe ? 'Sólido' : 'Malla';
      bWire.className = 'pill-btn ' + (wireframe ? 'blue' : 'silver') + ' sm';
      materials.forEach((m) => { if ('wireframe' in m) m.wireframe = wireframe; });
    };
    bShadow.onclick = () => {
      shadowsOn = !shadowsOn;
      renderer.shadowMap.enabled = shadowsOn;
      keyLight.castShadow = shadowsOn;
      ground.visible = shadowsOn;
      bShadow.className = 'pill-btn ' + (shadowsOn ? 'blue' : 'silver') + ' sm';
      materials.forEach((m) => { m.needsUpdate = true; });
    };
    bSpin.onclick = () => {
      autoSpin = !autoSpin;
      bSpin.className = 'pill-btn ' + (autoSpin ? 'blue' : 'silver') + ' sm';
    };
    bReset.onclick = () => {
      autoSpin = false;
      bSpin.className = 'pill-btn silver sm';
      wireframe = false;
      bWire.textContent = 'Malla';
      bWire.className = 'pill-btn silver sm';
      materials.forEach((m) => { if ('wireframe' in m) m.wireframe = false; });
      resetCamera();
    };

    const onResize = () => {
      if (destroyed) return;
      const w = Math.max(300, host.clientWidth || 720);
      const h = Math.max(280, host.clientHeight || 480);
      camera.aspect = w / h;
      camera.updateProjectionMatrix();
      renderer.setSize(w, h);
    };
    global.addEventListener('resize', onResize);

    function animate() {
      if (destroyed) return;
      rafId = requestAnimationFrame(animate);
      if (autoSpin) rootObj.rotation.y += 0.008;
      controls.update();
      renderer.render(scene, camera);
    }
    animate();

    return {
      irA() {},
      cerrar() {
        destroyed = true;
        if (rafId) cancelAnimationFrame(rafId);
        global.removeEventListener('resize', onResize);
        try { controls.dispose(); } catch {}
        scene.traverse((obj) => {
          if (obj.geometry && obj.geometry.dispose) obj.geometry.dispose();
          if (obj.material) {
            const ms = Array.isArray(obj.material) ? obj.material : [obj.material];
            ms.forEach((m) => { if (m && m.dispose) m.dispose(); });
          }
        });
        try { renderer.dispose(); } catch {}
      }
    };
  }

  register({
    id: 'model3d',
    nombre: 'Modelo 3D (.glb/.gltf/.stl/.obj)',
    extensiones: ['.glb', '.gltf', '.stl', '.obj'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Cargando modelo 3D…';
      const buf = await V.fetchFileBuffer(archivo, ctx);
      const ext = String(archivo.ext || '').toLowerCase() || (String(archivo.name || '').match(/\.[^.]+$/) || [''])[0].toLowerCase();

      // 1. Intentar WebGL 3D real con Three.js (PBR, luces, sombras, texturas, OrbitControls).
      if (hasWebGLSupport() && global.SuisoVendor && typeof global.SuisoVendor.loadThreeJS === 'function') {
        try {
          return await openModel3DWebGL(contenedor, buf, ext);
        } catch (_) {
          // Respaldo limpio al renderizador 2D por software si WebGL o el modelo falla.
        }
      }

      // 2. Respaldo Canvas 2D software renderer cero-CDN (cuando no hay WebGL disponible).
      let mesh;
      if (ext === '.obj') mesh = parseOBJ(new TextDecoder().decode(buf));
      else if (ext === '.stl') mesh = parseSTL(buf);
      else mesh = parseGLTFOrGLB(buf, ext === '.glb');

      contenedor.textContent = '';
      let rotX = -0.35, rotY = 0.6, zoom = 1.0, wireframe = false, lightLevel = 0.8;
      let dragging = false, lx = 0, ly = 0;

      const bar = el('div', { className: 'v-toolbar' });
      const bWire = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Malla');
      const bReset = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Restablecer');
      const bIn = el('button', { className: 'pill-btn silver sm', type: 'button' }, '+');
      const bOut = el('button', { className: 'pill-btn silver sm', type: 'button' }, '−');
      const stats = el('span', { className: 'muted-note' }, 'Modo software 2D · ' + mesh.verts.length + ' vértices · ' + mesh.faces.length + ' caras · Arrastrá para rotar');
      bar.append(bWire, bOut, bIn, bReset, stats);

      const canvas = el('canvas', { className: 'v-3d-canvas' });
      contenedor.append(bar, canvas);

      const c2d = canvas.getContext('2d');
      const maxFaces = Math.min(mesh.faces.length, 45000);

      function render() {
        const w = Math.max(300, canvas.clientWidth || 720);
        const h = Math.max(280, canvas.clientHeight || 480);
        if (canvas.width !== w || canvas.height !== h) {
          canvas.width = w;
          canvas.height = h;
        }
        c2d.clearRect(0, 0, w, h);
        const cx = w / 2, cy = h / 2;
        const scale = Math.min(w, h) * 0.36 * zoom;
        const cosX = Math.cos(rotX), sinX = Math.sin(rotX);
        const cosY = Math.cos(rotY), sinY = Math.sin(rotY);

        const proj = new Array(mesh.verts.length);
        for (let i = 0; i < mesh.verts.length; i++) {
          const v = mesh.verts[i];
          const x1 = v[0] * cosY + v[2] * sinY;
          const z1 = -v[0] * sinY + v[2] * cosY;
          const y2 = v[1] * cosX - z1 * sinX;
          const z2 = v[1] * sinX + z1 * cosX;
          const persp = 3.2 / (3.2 - z2 * 0.6);
          proj[i] = [cx + x1 * scale * persp, cy - y2 * scale * persp, z2];
        }

        const tris = [];
        for (let i = 0; i < maxFaces; i++) {
          const f = mesh.faces[i];
          const p0 = proj[f[0]], p1 = proj[f[1]], p2 = proj[f[2]];
          if (!p0 || !p1 || !p2) continue;
          const ux = p1[0] - p0[0], uy = p1[1] - p0[1];
          const vx = p2[0] - p0[0], vy = p2[1] - p0[1];
          const cross = ux * vy - uy * vx;
          if (!wireframe && cross > 0) continue;
          const zAvg = (p0[2] + p1[2] + p2[2]) / 3;
          tris.push({ p0, p1, p2, z: zAvg, shade: Math.max(0.25, Math.min(1, 0.55 + zAvg * 0.35)) * lightLevel });
        }
        tris.sort((a, b) => a.z - b.z);

        for (const t of tris) {
          c2d.beginPath();
          c2d.moveTo(t.p0[0], t.p0[1]);
          c2d.lineTo(t.p1[0], t.p1[1]);
          c2d.lineTo(t.p2[0], t.p2[1]);
          c2d.closePath();
          if (wireframe) {
            c2d.strokeStyle = '#1264a3';
            c2d.lineWidth = 0.8;
            c2d.stroke();
          } else {
            const r = Math.round(58 + 135 * t.shade);
            const g = Math.round(136 + 98 * t.shade);
            const b = Math.round(196 + 52 * t.shade);
            c2d.fillStyle = 'rgb(' + r + ',' + g + ',' + b + ')';
            c2d.fill();
            c2d.strokeStyle = 'rgba(18, 86, 138, 0.14)';
            c2d.stroke();
          }
        }
      }

      canvas.onpointerdown = (ev) => { dragging = true; lx = ev.clientX; ly = ev.clientY; canvas.setPointerCapture(ev.pointerId); };
      canvas.onpointermove = (ev) => {
        if (!dragging) return;
        rotY += (ev.clientX - lx) * 0.01;
        rotX += (ev.clientY - ly) * 0.01;
        lx = ev.clientX; ly = ev.clientY;
        render();
      };
      canvas.onpointerup = () => { dragging = false; };
      canvas.onwheel = (ev) => { ev.preventDefault(); zoom = Math.max(0.3, Math.min(4, zoom * (ev.deltaY > 0 ? 0.9 : 1.1))); render(); };
      bWire.onclick = () => { wireframe = !wireframe; bWire.textContent = wireframe ? 'Sólido' : 'Malla'; render(); };
      bIn.onclick = () => { zoom = Math.min(4, zoom * 1.2); render(); };
      bOut.onclick = () => { zoom = Math.max(0.3, zoom * 0.8); render(); };
      bReset.onclick = () => { rotX = -0.35; rotY = 0.6; zoom = 1.0; wireframe = false; bWire.textContent = 'Malla'; render(); };

      const onResize = () => render();
      global.addEventListener('resize', onResize);
      setTimeout(render, 20);
      return {
        irA() {},
        cerrar() { global.removeEventListener('resize', onResize); }
      };
    }
  });

  // 8. BASE DE DATOS SQLITE (.sqlite, .sqlite3, .db) con sql.js offline en solo lectura
  register({
    id: 'sqlite',
    nombre: 'SQLite (.sqlite/.db)',
    extensiones: ['.sqlite', '.sqlite3', '.db'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Abriendo base de datos SQLite en memoria (solo lectura)…';
      const buf = await V.fetchFileBuffer(archivo, ctx);
      const u8 = new Uint8Array(buf);
      const magic = new TextDecoder().decode(u8.subarray(0, 16));
      if (!magic.startsWith('SQLite format 3')) {
        contenedor.textContent = 'Este archivo no tiene encabezado SQLite 3 válido (puede ser otro formato binario .db).';
        return { irA() {}, cerrar() {} };
      }

      let db = null;
      try {
        const SQL = await global.SuisoVendor.loadSQLJS();
        db = new SQL.Database(u8);
      } catch (err) {
        contenedor.textContent = 'No se pudo iniciar sql.js offline: ' + (err && err.message || err);
        return { irA() {}, cerrar() {} };
      }

      contenedor.textContent = '';
      const bar = el('div', { className: 'v-toolbar' });
      const tblSel = el('select', { className: 'aero-select sm' });
      const sqlInp = el('input', { type: 'text', className: 'aero-input', style: { flex: '1', minWidth: '180px', minHeight: '34px' }, placeholder: 'SELECT * FROM ... LIMIT 100;' });
      const bRun = el('button', { className: 'pill-btn blue sm', type: 'button' }, 'Ejecutar SELECT');
      const info = el('span', { className: 'muted-note' }, 'Copia en memoria · solo lectura');
      bar.append(tblSel, sqlInp, bRun, info);

      const resHost = el('div', { className: 'v-table-wrap' });
      contenedor.append(bar, resHost);

      const tables = [];
      try {
        const q = db.exec("SELECT type, name FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' ORDER BY name;");
        if (q.length && q[0].values) {
          q[0].values.forEach((row) => tables.push({ type: row[0], name: row[1] }));
        }
      } catch {}

      function runQuery(query) {
        resHost.textContent = '';
        const qStr = String(query || '').trim();
        if (!qStr) return;
        try {
          const out = db.exec(qStr);
          if (!out.length) {
            resHost.appendChild(el('p', { className: 'muted-note', style: { padding: '12px' } }, 'Consulta ejecutada sin filas de resultado.'));
            info.textContent = '0 filas';
            return;
          }
          const cols = out[0].columns || [];
          const vals = out[0].values || [];
          const tbl = el('table', { className: 'v-table' });
          const th = el('tr');
          cols.forEach((c) => th.appendChild(el('th', {}, c)));
          tbl.appendChild(th);
          vals.slice(0, 500).forEach((row) => {
            const tr = el('tr');
            row.forEach((cell) => tr.appendChild(el('td', {}, cell == null ? 'NULL' : String(cell))));
            tbl.appendChild(tr);
          });
          resHost.appendChild(tbl);
          info.textContent = vals.length + ' fila(s) · ' + cols.length + ' col.' + (vals.length > 500 ? ' (mostrando 500)' : '');
        } catch (err) {
          resHost.appendChild(el('div', { className: 'aero-callout-red' }, 'Error SQL: ' + err.message));
        }
      }

      if (!tables.length) {
        tblSel.appendChild(el('option', { value: '' }, '(Sin tablas)'));
        resHost.appendChild(el('p', { className: 'muted-note', style: { padding: '12px' } }, 'La base de datos no contiene tablas de usuario.'));
      } else {
        tables.forEach((t) => tblSel.appendChild(el('option', { value: t.name }, t.name + ' (' + t.type + ')')));
        const selectTable = (name) => {
          const safe = '"' + String(name).replace(/"/g, '""') + '"';
          sqlInp.value = 'SELECT * FROM ' + safe + ' LIMIT 100;';
          runQuery(sqlInp.value);
        };
        tblSel.onchange = () => selectTable(tblSel.value);
        selectTable(tables[0].name);
      }

      bRun.onclick = () => runQuery(sqlInp.value);
      sqlInp.onkeydown = (ev) => { if (ev.key === 'Enter') runQuery(sqlInp.value); };

      return {
        irA() {},
        cerrar() {
          if (db) { try { db.close(); } catch {} db = null; }
        }
      };
    }
  });

  // 9. DIAGRAMAS MERMAID (.mmd, .mermaid) Y BOCETOS EXCALIDRAW (.excalidraw) -> Diagram Studio
  register({
    id: 'diagram',
    nombre: 'Diagrama / Boceto (Diagram Studio)',
    extensiones: ['.mmd', '.mermaid', '.excalidraw'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Cargando archivo de diagrama…';
      const raw = await ctx.adapter.readText(ctx.root, archivo.relPath);
      const ext = String(archivo.ext || (String(archivo.name || '').match(/\.[^.]+$/) || [''])[0] || '').toLowerCase();
      const isExcalidraw = ext === '.excalidraw';
      contenedor.textContent = '';

      let suiteCtrl = null;
      if (global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuite === 'function') {
        const host = el('div', { style: { flex: '1', display: 'flex', flexDirection: 'column', gap: '8px' } });
        contenedor.appendChild(host);
        suiteCtrl = await global.SuisoPacksUI.openSuite('diagram-studio', host, {
          root: ctx.root,
          relPath: archivo.relPath,
          fileName: archivo.name,
          initialTool: isExcalidraw ? 'excalidraw' : 'mermaid',
          initialDiagram: isExcalidraw ? undefined : raw,
          initialExcalidraw: isExcalidraw ? raw : undefined,
          adapter: ctx.adapter,
          onRefresh: ctx.onRefresh,
          toast: ctx.notificar
        });
      } else {
        contenedor.appendChild(el('pre', { className: 'v-pre' }, raw));
      }

      return {
        irA() {},
        cerrar() {
          if (suiteCtrl && typeof suiteCtrl.destroy === 'function') {
            try { suiteCtrl.destroy(); } catch {}
            suiteCtrl = null;
          }
        }
      };
    }
  });
})(window);
