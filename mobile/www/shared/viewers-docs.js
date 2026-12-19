/* Visores modulares de archivos comprimidos, APK, libros EPUB/CBZ, OOXML
 * (.xlsx/.docx/.pptx) y formatos especializados (.vcf/.ics/.eml/fuentes/.gpx).
 * Se registran sobre window.FischglasViewers sin duplicar lógica del núcleo.
 */
(function (global) {
  'use strict';
  const V = global.FischglasViewers;
  if (!V) return;
  const { register, el, fmtSize } = V;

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

  // 6b. LECTOR EPUB ENRIQUECIDO Y CÓMICS CBZ/CBR PANTALLA COMPLETA (H9-05)
  register({
    id: 'epub',
    nombre: 'Libro EPUB',
    extensiones: ['.epub'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Abriendo libro EPUB…';
      const book = await ctx.adapter.readEPUB(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const memKey = 'fg_epub_' + archivo.relPath;
      let chIdx = Math.max(0, Math.min((book.chapters || []).length - 1, Number(localStorage.getItem(memKey) || '0')));
      let fontPx = 16;
      let theme = 'light';
      try { theme = localStorage.getItem('fg_epub_theme') || 'light'; } catch {}

      const bar = el('div', { className: 'v-toolbar' });
      const bPrev = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Anterior');
      const sel = el('select', { className: 'aero-select sm', style: { maxWidth: '240px' } });
      (book.chapters || []).forEach((ch, i) => sel.appendChild(el('option', { value: String(i) }, (i + 1) + '. ' + ch.title)));
      const bNext = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Siguiente ›');
      const bDec = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Reducir letra' }, 'A−');
      const bInc = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Agrandar letra' }, 'A+');
      const bLight = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-epub-theme': 'light' }, '☀ Claro');
      const bSepia = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-epub-theme': 'sepia' }, '📜 Sepia');
      const bDark = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-epub-theme': 'dark' }, '🌙 Oscuro');
      bar.append(el('strong', {}, book.title + (book.author ? ' — ' + book.author : '')), bPrev, sel, bNext, bDec, bInc, bLight, bSepia, bDark);

      const reader = el('div', { className: 'v-epub-reader', style: { fontSize: fontPx + 'px' } });
      function applyTheme() {
        reader.className = 'v-epub-reader' + (theme === 'sepia' ? ' theme-sepia' : (theme === 'dark' ? ' theme-dark' : ''));
        bLight.className = 'pill-btn ' + (theme === 'light' ? 'blue' : 'silver') + ' sm';
        bSepia.className = 'pill-btn ' + (theme === 'sepia' ? 'blue' : 'silver') + ' sm';
        bDark.className = 'pill-btn ' + (theme === 'dark' ? 'blue' : 'silver') + ' sm';
        try { localStorage.setItem('fg_epub_theme', theme); } catch {}
      }
      bLight.onclick = () => { theme = 'light'; applyTheme(); };
      bSepia.onclick = () => { theme = 'sepia'; applyTheme(); };
      bDark.onclick = () => { theme = 'dark'; applyTheme(); };
      function showChapter(i) {
        if (!book.chapters || !book.chapters.length) { reader.textContent = 'Libro sin capítulos legibles.'; return; }
        chIdx = Math.max(0, Math.min(book.chapters.length - 1, i));
        sel.value = String(chIdx);
        bPrev.disabled = chIdx <= 0;
        bNext.disabled = chIdx >= book.chapters.length - 1;
        try { localStorage.setItem(memKey, String(chIdx)); } catch {}
        reader.textContent = '';

        if (chIdx === 0 && book.coverDataUri) {
          reader.appendChild(el('img', { src: book.coverDataUri, alt: 'Portada de ' + book.title, style: { maxHeight: '340px', marginBottom: '18px' } }));
        }
        const ch = book.chapters[chIdx];
        const firstHeading = Array.isArray(ch.blocks) && ch.blocks.length && (ch.blocks[0].kind === 'h1' || ch.blocks[0].kind === 'h2' || ch.blocks[0].kind === 'h3')
          ? String(ch.blocks[0].text || '').trim().toLowerCase()
          : '';
        if (ch.title && firstHeading !== String(ch.title).trim().toLowerCase()) {
          reader.appendChild(el('h2', { style: { marginTop: '0' } }, ch.title));
        }
        if (Array.isArray(ch.blocks) && ch.blocks.length) {
          ch.blocks.forEach((b) => {
            if (b.kind === 'img' && b.dataUri) {
              reader.appendChild(el('img', { src: b.dataUri, alt: b.alt || '' }));
            } else if (b.kind === 'h1' || b.kind === 'h2' || b.kind === 'h3') {
              reader.appendChild(el(b.kind, {}, b.text));
            } else if (b.kind === 'quote') {
              reader.appendChild(el('blockquote', { className: 'v-quote' }, b.text));
            } else if (b.kind === 'li') {
              reader.appendChild(el('div', { className: 'v-md-li' }, '• ' + b.text));
            } else if (b.text) {
              reader.appendChild(el('p', {}, b.text));
            }
          });
        } else {
          (ch.text || '').split('\n\n').forEach((para) => reader.appendChild(el('p', {}, para)));
        }
        reader.scrollTop = 0;
        if (ctx.informarPosicion) ctx.informarPosicion('chapter=' + chIdx);
      }
      bPrev.onclick = () => showChapter(chIdx - 1);
      bNext.onclick = () => showChapter(chIdx + 1);
      sel.onchange = () => showChapter(Number(sel.value));
      bDec.onclick = () => { fontPx = Math.max(12, fontPx - 2); reader.style.fontSize = fontPx + 'px'; };
      bInc.onclick = () => { fontPx = Math.min(28, fontPx + 2); reader.style.fontSize = fontPx + 'px'; };

      const unbindSwipe = V.attachSwipe ? V.attachSwipe(reader, () => showChapter(chIdx + 1), () => showChapter(chIdx - 1)) : null;
      const keyHandler = (ev) => {
        const tag = (ev.target && ev.target.tagName || '').toLowerCase();
        if (tag === 'input' || tag === 'textarea' || tag === 'select') return;
        if (ev.key === 'ArrowRight') { ev.preventDefault(); showChapter(chIdx + 1); }
        else if (ev.key === 'ArrowLeft') { ev.preventDefault(); showChapter(chIdx - 1); }
      };
      document.addEventListener('keydown', keyHandler);
      contenedor.append(bar, reader);
      applyTheme();
      showChapter(chIdx);
      return {
        irA(pos) { if (String(pos).startsWith('chapter=')) showChapter(Number(String(pos).slice(8)) || 0); },
        cerrar() {
          if (unbindSwipe) unbindSwipe();
          document.removeEventListener('keydown', keyHandler);
        }
      };
    }
  });

  register({
    id: 'cbz',
    nombre: 'Cómic CBZ / CBR',
    extensiones: ['.cbz', '.cbr'],
    puedeEditar: false,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Abriendo cómic…';
      const cb = await ctx.adapter.listCBZ(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const memKey = 'fg_cbz_' + archivo.relPath;
      let page = Math.max(0, Math.min(Math.max(0, cb.pageCount - 1), Number(localStorage.getItem(memKey) || '0')));
      let cascade = false;
      let zoomPct = 0; // 0 = ajustar

      const bar = el('div', { className: 'v-toolbar' });
      const bPrev = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Anterior');
      const lbl = el('strong');
      const bNext = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Siguiente ›');
      const slider = el('input', { type: 'range', min: '1', max: String(Math.max(1, cb.pageCount)), value: String(page + 1), style: { width: '110px' }, 'aria-label': 'Ir a página' });
      const bZoomOut = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Alejar' }, '−');
      const zoomLbl = el('span', { className: 'muted-note' }, 'Ajustar');
      const bZoomIn = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Acercar' }, '+');
      const bMode = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Modo cascada');
      bar.append(bPrev, lbl, bNext, slider, bZoomOut, zoomLbl, bZoomIn, bMode);

      const stage = el('div', { className: 'v-comic-stage' });
      let observer = null;

      function applyImgSize(img) {
        if (zoomPct <= 0) {
          img.style.width = '';
          img.style.maxWidth = '100%';
          img.style.maxHeight = cascade ? 'none' : 'calc(100vh - 140px)';
        } else {
          img.style.maxWidth = 'none';
          img.style.maxHeight = 'none';
          img.style.width = zoomPct + '%';
        }
      }

      function draw() {
        if (observer) { observer.disconnect(); observer = null; }
        stage.textContent = '';
        zoomLbl.textContent = zoomPct <= 0 ? 'Ajustar' : (zoomPct + ' %');
        if (!cb.pageCount) { stage.textContent = 'No se encontraron páginas de imagen en el cómic.'; return; }
        lbl.textContent = 'Pág. ' + (page + 1) + ' / ' + cb.pageCount;
        slider.value = String(page + 1);
        bPrev.disabled = !cascade && page <= 0;
        bNext.disabled = !cascade && page >= cb.pageCount - 1;
        try { localStorage.setItem(memKey, String(page)); } catch {}

        if (cascade) {
          const imgs = [];
          for (let i = 0; i < cb.pageCount; i++) {
            const img = el('img', {
              alt: 'Página ' + (i + 1),
              className: 'v-comic-img',
              loading: 'lazy',
              'data-pg': String(i),
              'data-src': ctx.adapter.cbzPageURL(ctx.root, archivo.relPath, i),
              style: { minHeight: '280px' }
            });
            applyImgSize(img);
            stage.appendChild(img);
            imgs.push(img);
          }
          if (typeof IntersectionObserver !== 'undefined') {
            observer = new IntersectionObserver((entries) => {
              entries.forEach((en) => {
                if (en.isIntersecting) {
                  const im = en.target;
                  if (!im.getAttribute('src')) {
                    im.setAttribute('src', im.getAttribute('data-src'));
                    im.style.minHeight = '';
                  }
                  const p = Number(im.getAttribute('data-pg') || '0');
                  page = p;
                  lbl.textContent = 'Pág. ' + (p + 1) + ' / ' + cb.pageCount;
                  slider.value = String(p + 1);
                  try { localStorage.setItem(memKey, String(p)); } catch {}
                }
              });
            }, { root: stage, rootMargin: '600px 0px' });
            imgs.forEach((im) => observer.observe(im));
          } else {
            imgs.forEach((im) => im.setAttribute('src', im.getAttribute('data-src')));
          }
          if (imgs[page]) {
            imgs[page].setAttribute('src', imgs[page].getAttribute('data-src'));
            if (page > 0) imgs[page].scrollIntoView({ block: 'start' });
          }
        } else {
          const img = el('img', {
            src: ctx.adapter.cbzPageURL(ctx.root, archivo.relPath, page),
            alt: 'Página ' + (page + 1),
            className: 'v-comic-img',
            style: { cursor: 'pointer' }
          });
          applyImgSize(img);
          img.onclick = (ev) => {
            const rect = img.getBoundingClientRect();
            const relX = (ev.clientX - rect.left) / Math.max(1, rect.width);
            if (relX < 0.3) { if (page > 0) { page--; draw(); } }
            else { if (page < cb.pageCount - 1) { page++; draw(); } }
          };
          stage.appendChild(img);
          stage.scrollTop = 0;
          // Precargar página siguiente en caché del navegador para paso instantáneo.
          if (page + 1 < cb.pageCount) {
            const pre = new Image();
            pre.src = ctx.adapter.cbzPageURL(ctx.root, archivo.relPath, page + 1);
          }
        }
        if (ctx.informarPosicion) ctx.informarPosicion('page=' + page);
      }

      bPrev.onclick = () => { if (page > 0) { page--; draw(); } };
      bNext.onclick = () => { if (page < cb.pageCount - 1) { page++; draw(); } };
      slider.onchange = () => { page = Math.max(0, Math.min(cb.pageCount - 1, Number(slider.value) - 1)); draw(); };
      bZoomIn.onclick = () => { zoomPct = zoomPct <= 0 ? 120 : Math.min(240, zoomPct + 20); draw(); };
      bZoomOut.onclick = () => { zoomPct = zoomPct <= 60 ? 0 : Math.max(0, zoomPct - 20); draw(); };
      bMode.onclick = () => { cascade = !cascade; bMode.textContent = cascade ? 'Modo página' : 'Modo cascada'; draw(); };

      const unbindSwipe = V.attachSwipe ? V.attachSwipe(stage, () => { if (!cascade && page < cb.pageCount - 1) { page++; draw(); } }, () => { if (!cascade && page > 0) { page--; draw(); } }) : null;
      const keyHandler = (ev) => {
        if (cascade) return;
        const tag = (ev.target && ev.target.tagName || '').toLowerCase();
        if (tag === 'input' || tag === 'textarea') return;
        if (ev.key === 'ArrowRight' || ev.key === 'PageDown' || ev.key === ' ') { ev.preventDefault(); if (page < cb.pageCount - 1) { page++; draw(); } }
        else if (ev.key === 'ArrowLeft' || ev.key === 'PageUp') { ev.preventDefault(); if (page > 0) { page--; draw(); } }
      };
      document.addEventListener('keydown', keyHandler);
      contenedor.append(bar, stage);
      draw();
      return {
        irA(pos) { if (String(pos).startsWith('page=')) { page = Math.max(0, Math.min(cb.pageCount - 1, Number(String(pos).slice(5)) || 0)); draw(); } },
        cerrar() {
          if (observer) { observer.disconnect(); observer = null; }
          if (unbindSwipe) unbindSwipe();
          document.removeEventListener('keydown', keyHandler);
        }
      };
    }
  });

  // 7. OFFICE Y PLANILLAS (EXCEL .xlsx/.xls/.ods con SheetJS + edición quirúrgica Go,
  //    WORD .docx con docx-preview + edición quirúrgica Go, POWERPOINT .pptx pantalla completa)
  register({
    id: 'xlsx',
    nombre: 'Hoja de cálculo (.xlsx/.xls/.ods)',
    extensiones: ['.xlsx', '.xls', '.ods', '.xlsm', '.xlsb', '.fods'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Leyendo hoja de cálculo…';
      const isXlsx = String(archivo.ext || archivo.name || '').toLowerCase().endsWith('.xlsx');
      const canSurgicalEdit = isXlsx && ctx.puedeGuardar !== false && !ctx.standalone && ctx.adapter && ctx.adapter.readXLSX;

      let editMode = false;

      async function renderSheetJSView() {
        contenedor.textContent = 'Cargando planilla con SheetJS offline…';
        const [XLSX, buf] = await Promise.all([
          global.SuisoVendor.loadSheetJS(),
          V.fetchFileBuffer(archivo, ctx)
        ]);
        const wb = XLSX.read(new Uint8Array(buf), { type: 'array', cellDates: true, cellFormula: true });
        contenedor.textContent = '';

        const bar = el('div', { className: 'v-toolbar' });
        const sheetTabs = el('div', { style: { display: 'flex', flexWrap: 'wrap', gap: '5px', alignItems: 'center' } });
        const searchInp = el('input', { type: 'search', className: 'aero-input', placeholder: 'Filtrar filas…', style: { maxWidth: '190px', minHeight: '34px', padding: '4px 8px' } });
        const metaLbl = el('span', { className: 'muted-note' });
        bar.append(sheetTabs, searchInp, metaLbl);
        if (canSurgicalEdit) {
          const btnEdit = el('button', { className: 'pill-btn blue sm', type: 'button' }, '✎ Editar celdas (.xlsx)');
          btnEdit.onclick = () => { editMode = true; renderSurgicalEditor(); };
          bar.appendChild(btnEdit);
        }

        const host = el('div', { className: 'v-table-wrap' });
        contenedor.append(bar, host);

        let activeName = (wb.SheetNames && wb.SheetNames[0]) || '';
        let rowLimit = 400;

        function drawSheet(name, filterText) {
          activeName = name;
          sheetTabs.querySelectorAll('button').forEach((b) => {
            b.className = 'pill-btn ' + (b.dataset.sheet === name ? 'blue' : 'silver') + ' sm';
          });
          host.textContent = '';
          const ws = wb.Sheets[name];
          if (!ws || !ws['!ref']) {
            host.appendChild(el('p', { className: 'muted-note', style: { padding: '14px' } }, 'Esta hoja está vacía.'));
            metaLbl.textContent = '0 filas';
            return;
          }
          const range = XLSX.utils.decode_range(ws['!ref']);
          const totalRows = range.e.r - range.s.r + 1;
          const totalCols = Math.min(range.e.c - range.s.c + 1, 80);

          // Mapa de celdas combinadas (!merges)
          const mergeStart = Object.create(null);
          const mergeCovered = Object.create(null);
          (ws['!merges'] || []).forEach((m) => {
            const k0 = m.s.r + ':' + m.s.c;
            mergeStart[k0] = { rowSpan: m.e.r - m.s.r + 1, colSpan: m.e.c - m.s.c + 1 };
            for (let r = m.s.r; r <= m.e.r; r++) {
              for (let c = m.s.c; c <= m.e.c; c++) {
                if (r !== m.s.r || c !== m.s.c) mergeCovered[r + ':' + c] = true;
              }
            }
          });

          const tbl = el('table', { className: 'v-table' });
          const needle = (filterText || '').trim().toLowerCase();
          let shown = 0;
          const maxR = Math.min(range.e.r, range.s.r + rowLimit - 1);

          // Encabezado de columnas (A, B, C...)
          const hdrRow = el('tr');
          hdrRow.appendChild(el('th', { style: { width: '38px', textAlign: 'center', color: '#587890' } }, '#'));
          for (let c = range.s.c; c < range.s.c + totalCols; c++) {
            hdrRow.appendChild(el('th', {}, XLSX.utils.encode_col(c)));
          }
          tbl.appendChild(hdrRow);

          for (let r = range.s.r; r <= maxR; r++) {
            const rowTexts = [];
            for (let c = range.s.c; c < range.s.c + totalCols; c++) {
              const cell = ws[XLSX.utils.encode_cell({ r, c })];
              const txt = cell ? (cell.w != null ? String(cell.w) : (cell.v != null ? String(cell.v) : '')) : '';
              rowTexts.push(txt);
            }
            if (needle && !rowTexts.join(' ').toLowerCase().includes(needle)) continue;
            const tr = el('tr');
            tr.appendChild(el('td', { style: { background: '#f1f8fd', color: '#587890', textAlign: 'center', fontWeight: '700' } }, String(r + 1)));
            for (let c = range.s.c; c < range.s.c + totalCols; c++) {
              const key = r + ':' + c;
              if (mergeCovered[key]) continue;
              const cell = ws[XLSX.utils.encode_cell({ r, c })];
              const txt = cell ? (cell.w != null ? String(cell.w) : (cell.v instanceof Date ? cell.v.toLocaleDateString('es-AR') : (cell.v != null ? String(cell.v) : ''))) : '';
              const td = el('td', {}, txt);
              if (mergeStart[key]) {
                if (mergeStart[key].rowSpan > 1) td.rowSpan = mergeStart[key].rowSpan;
                if (mergeStart[key].colSpan > 1) td.colSpan = mergeStart[key].colSpan;
              }
              if (cell && cell.f) {
                td.className = 'v-cell-formula';
                td.title = 'Fórmula: =' + cell.f;
              }
              if (cell && cell.t === 'n') td.style.textAlign = 'right';
              tr.appendChild(td);
            }
            tbl.appendChild(tr);
            shown++;
          }
          host.appendChild(tbl);
          metaLbl.textContent = shown + ' de ' + totalRows + ' filas · ' + totalCols + ' col.';
          if (range.s.r + rowLimit <= range.e.r && !needle) {
            const moreBtn = el('button', { className: 'pill-btn silver sm', type: 'button', style: { margin: '10px' } }, 'Mostrar más filas (+400)');
            moreBtn.onclick = () => { rowLimit += 400; drawSheet(activeName, searchInp.value); };
            host.appendChild(moreBtn);
          }
        }

        (wb.SheetNames || []).forEach((nm) => {
          const b = el('button', { className: 'pill-btn silver sm', type: 'button', 'data-sheet': nm }, nm);
          b.onclick = () => { rowLimit = 400; drawSheet(nm, searchInp.value); };
          sheetTabs.appendChild(b);
        });
        searchInp.oninput = () => drawSheet(activeName, searchInp.value);
        if (activeName) drawSheet(activeName, '');
      }

      async function renderSurgicalEditor() {
        contenedor.textContent = 'Cargando editor quirúrgico (.xlsx)…';
        const wb = await ctx.adapter.readXLSX(ctx.root, archivo.relPath);
        contenedor.textContent = '';
        if (wb.hasFormulas || wb.formulaNote) {
          contenedor.appendChild(el('div', { className: 'aero-callout-blue' }, wb.formulaNote || 'Excel no recalcula fórmulas: se muestran los valores cacheados y las fórmulas se conservan intactas.'));
        }
        const pendingEdits = new Map();
        const tabs = el('div', { className: 'v-toolbar' });
        const btnView = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Volver a vista');
        btnView.onclick = () => { editMode = false; openMain(); };
        const btnSave = el('button', { className: 'pill-btn green sm', type: 'button' }, 'Guardar celdas editadas');
        tabs.appendChild(btnView);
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
      }

      async function openMain() {
        if (editMode && canSurgicalEdit) {
          await renderSurgicalEditor();
          return;
        }
        try {
          if (!global.SuisoVendor || !global.SuisoVendor.loadSheetJS) throw new Error('SheetJS no disponible');
          await renderSheetJSView();
        } catch (err) {
          if (isXlsx && ctx.adapter && ctx.adapter.readXLSX) {
            await renderSurgicalEditor();
          } else {
            contenedor.textContent = 'No se pudo abrir la planilla: ' + (err && err.message || err);
          }
        }
      }

      await openMain();
      return { irA() {}, cerrar() {} };
    }
  });

  register({
    id: 'docx',
    nombre: 'Word (.docx)',
    extensiones: ['.docx'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Abriendo documento Word…';
      const canEdit = ctx.puedeGuardar !== false && !ctx.standalone && ctx.adapter && ctx.adapter.readDOCX;

      async function renderFaithfulDocx() {
        contenedor.textContent = 'Renderizando documento Word (docx-preview offline)…';
        const [docxLib, buf] = await Promise.all([
          global.SuisoVendor.loadDocxPreview(),
          V.fetchFileBuffer(archivo, ctx)
        ]);
        contenedor.textContent = '';

        let zoomPct = 100;
        const bar = el('div', { className: 'v-toolbar' });
        const bOut = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Alejar' }, '−');
        const lblZ = el('span', { className: 'muted-note' }, '100 %');
        const bIn = el('button', { className: 'pill-btn silver sm', type: 'button', title: 'Acercar' }, '+');
        bar.append(bOut, lblZ, bIn, el('span', { className: 'muted-note' }, 'Vista fiel Word offline'));
        if (canEdit) {
          const btnEdit = el('button', { className: 'pill-btn blue sm', type: 'button' }, '✎ Editar párrafos');
          btnEdit.onclick = () => renderParagraphEditor();
          bar.appendChild(btnEdit);
        }

        const stage = el('div', { className: 'v-docx-render' });
        const inner = el('div', { style: { transformOrigin: 'top center', transition: 'transform 0.12s ease' } });
        stage.appendChild(inner);
        contenedor.append(bar, stage);

        await docxLib.renderAsync(buf, inner, null, {
          inWrapper: true,
          ignoreWidth: false,
          ignoreHeight: false,
          ignoreFonts: false,
          breakPages: true,
          useBase64URL: true
        });

        function applyZoom() {
          lblZ.textContent = zoomPct + ' %';
          inner.style.transform = zoomPct === 100 ? '' : ('scale(' + (zoomPct / 100) + ')');
        }
        bIn.onclick = () => { zoomPct = Math.min(200, zoomPct + 15); applyZoom(); };
        bOut.onclick = () => { zoomPct = Math.max(55, zoomPct - 15); applyZoom(); };
      }

      async function renderParagraphEditor() {
        contenedor.textContent = 'Cargando editor rápido de párrafos…';
        const doc = await ctx.adapter.readDOCX(ctx.root, archivo.relPath);
        contenedor.textContent = '';
        const edits = new Map();
        const bar = el('div', { className: 'v-toolbar' });
        const btnBack = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Volver a vista Word');
        btnBack.onclick = () => openMain();
        const btnSave = el('button', { className: 'pill-btn green sm', type: 'button' }, 'Guardar correcciones');
        bar.append(btnBack, el('span', { className: 'muted-note' }, (doc.paragraphs || []).length + ' párrafo(s) · ' + (doc.tables || []).length + ' tabla(s)'), btnSave);
        contenedor.appendChild(bar);

        const bodyWrap = el('div', { className: 'v-text-pane' });
        (doc.paragraphs || []).forEach((p) => {
          const ta = el('textarea', { className: 'v-docx-para', rows: Math.max(1, Math.min(6, Math.ceil((p.text || '').length / 90))) });
          ta.value = p.text;
          ta.onchange = () => edits.set(p.index, { index: p.index, text: ta.value });
          bodyWrap.appendChild(ta);
        });
        (doc.tables || []).forEach((tb) => {
          const table = el('table', { className: 'v-table', style: { marginTop: '10px' } });
          (tb.rows || []).forEach((r) => {
            const tr = el('tr');
            r.forEach((c) => tr.appendChild(el('td', {}, c)));
            table.appendChild(tr);
          });
          bodyWrap.appendChild(table);
        });
        (doc.images || []).forEach((im) => {
          bodyWrap.appendChild(el('img', { src: im.dataUri, alt: im.name, className: 'v-image-preview', style: { marginTop: '10px' } }));
        });
        contenedor.appendChild(bodyWrap);

        btnSave.onclick = async () => {
          if (!edits.size) { ctx.notificar('No hay cambios en párrafos.'); return; }
          await ctx.adapter.editDOCX(ctx.root, archivo.relPath, Array.from(edits.values()), doc.version);
          edits.clear();
          ctx.notificar('Documento guardado conservando formato, tablas e imágenes (con respaldo).');
        };
      }

      async function openMain() {
        try {
          if (!global.SuisoVendor || !global.SuisoVendor.loadDocxPreview) throw new Error('docx-preview no disponible');
          await renderFaithfulDocx();
        } catch (_) {
          await renderParagraphEditor();
        }
      }

      await openMain();
      return { irA() {}, cerrar() {} };
    }
  });

  register({
    id: 'pptx',
    nombre: 'PowerPoint (.pptx)',
    extensiones: ['.pptx'],
    puedeEditar: true,
    async abrir(contenedor, archivo, ctx) {
      contenedor.textContent = 'Leyendo presentación PowerPoint…';
      const pres = await ctx.adapter.readPPTX(ctx.root, archivo.relPath);
      contenedor.textContent = '';
      const edits = new Map();
      let idx = 0;
      let showEditor = false;
      const canEdit = ctx.puedeGuardar !== false && !ctx.standalone;

      const bar = el('div', { className: 'v-toolbar' });
      const bPrev = el('button', { className: 'pill-btn silver sm', type: 'button' }, '‹ Anterior');
      const lbl = el('strong');
      const bNext = el('button', { className: 'pill-btn silver sm', type: 'button' }, 'Siguiente ›');
      bar.append(bPrev, lbl, bNext);

      const bToggleEdit = el('button', { className: 'pill-btn silver sm', type: 'button' }, '✎ Editar textos');
      const bSave = el('button', { className: 'pill-btn green sm hidden', type: 'button' }, 'Guardar textos');
      if (canEdit) bar.append(bToggleEdit, bSave);

      const stageWrap = el('div', { className: 'v-pptx-wrap' });
      const stage = el('div', { className: 'v-pptx-stage' });
      if (pres.aspectRatio && pres.aspectRatio > 0.5 && pres.aspectRatio < 3) {
        stage.style.aspectRatio = pres.aspectRatio.toFixed(4);
      }
      stageWrap.appendChild(stage);

      const thumbs = el('div', { className: 'v-pptx-thumbs' });
      const editList = el('div', { className: 'v-subpanel hidden' });
      contenedor.append(bar, stageWrap, thumbs, editList);

      function renderThumbs() {
        thumbs.textContent = '';
        (pres.slides || []).forEach((_, i) => {
          const b = el('button', { className: 'v-pptx-thumb' + (i === idx ? ' active' : ''), type: 'button' }, String(i + 1));
          b.onclick = () => { idx = i; renderSlide(); };
          thumbs.appendChild(b);
        });
      }

      function renderSlide() {
        const s = pres.slides[idx];
        lbl.textContent = 'Diapositiva ' + (idx + 1) + ' / ' + pres.slides.length;
        bPrev.disabled = idx <= 0;
        bNext.disabled = idx >= pres.slides.length - 1;
        stage.textContent = '';
        stage.style.background = (s && s.bgColorHex) ? s.bgColorHex : '#ffffff';
        editList.textContent = '';
        renderThumbs();
        if (!s) return;

        // 1. Imágenes posicionadas con coordenadas reales (o fallback si no tienen coords).
        if (s.placedImages && s.placedImages.length) {
          s.placedImages.forEach((im) => {
            const imgEl = el('img', { src: im.dataUri, alt: im.name, className: 'v-pptx-img' });
            if (im.wPercent > 0 && im.hPercent > 0) {
              Object.assign(imgEl.style, {
                position: 'absolute',
                left: im.xPercent + '%',
                top: im.yPercent + '%',
                width: im.wPercent + '%',
                height: im.hPercent + '%'
              });
            }
            stage.appendChild(imgEl);
          });
        } else if (s.images && s.images.length) {
          s.images.forEach((im) => stage.appendChild(el('img', { src: im.dataUri, alt: im.name, className: 'v-pptx-img', style: { maxWidth: '45%', maxHeight: '45%', margin: '8px' } })));
        }

        // 2. Cuadros de texto / formas con posición, relleno, negrita, alineación y color.
        const stageW = stage.clientWidth || 960;
        const scaleFactor = Math.max(0.45, Math.min(1.2, stageW / 960));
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
          if (bx.fillHex) {
            boxEl.style.background = bx.fillHex;
            boxEl.style.borderRadius = '6px';
          }
          if (bx.colorHex) boxEl.style.color = bx.colorHex;
          if (bx.bold) boxEl.style.fontWeight = '700';
          if (bx.align) boxEl.style.textAlign = bx.align;
          if (bx.fontPt) boxEl.style.fontSize = Math.max(10, Math.round(bx.fontPt * 1.15 * scaleFactor)) + 'px';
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

        // 3. Tablas incrustadas en la diapositiva.
        (s.tables || []).forEach((tb) => {
          const table = el('table', { className: 'v-table', style: { position: 'relative', zIndex: '2', margin: '12px auto', width: '90%', background: 'rgba(255,255,255,0.94)' } });
          (tb.rows || []).forEach((r, rIdx) => {
            const tr = el('tr');
            r.forEach((c) => tr.appendChild(el(rIdx === 0 ? 'th' : 'td', {}, c)));
            table.appendChild(tr);
          });
          stage.appendChild(table);
        });

        if (ctx.informarPosicion) ctx.informarPosicion('slide=' + idx);
      }

      bPrev.onclick = () => { if (idx > 0) { idx--; renderSlide(); } };
      bNext.onclick = () => { if (idx < pres.slides.length - 1) { idx++; renderSlide(); } };
      bToggleEdit.onclick = () => {
        showEditor = !showEditor;
        editList.classList.toggle('hidden', !showEditor);
        bSave.classList.toggle('hidden', !showEditor);
        bToggleEdit.textContent = showEditor ? 'Ocultar editor' : '✎ Editar textos';
      };
      bSave.onclick = async () => {
        if (!edits.size) { ctx.notificar('No hay cambios de texto.'); return; }
        await ctx.adapter.editPPTX(ctx.root, archivo.relPath, Array.from(edits.values()), pres.version);
        edits.clear();
        ctx.notificar('Presentación guardada con respaldo en historial.');
      };

      const unbindSwipe = V.attachSwipe ? V.attachSwipe(stageWrap, () => bNext.click(), () => bPrev.click()) : null;
      const keyHandler = (ev) => {
        const tag = (ev.target && ev.target.tagName || '').toLowerCase();
        if (tag === 'input' || tag === 'textarea') return;
        if (ev.key === 'ArrowRight' || ev.key === 'PageDown' || ev.key === ' ') { ev.preventDefault(); bNext.click(); }
        else if (ev.key === 'ArrowLeft' || ev.key === 'PageUp') { ev.preventDefault(); bPrev.click(); }
      };
      document.addEventListener('keydown', keyHandler);
      renderSlide();
      return {
        irA(pos) { if (String(pos).startsWith('slide=')) { idx = Math.max(0, Math.min(pres.slides.length - 1, Number(String(pos).slice(6)) || 0)); renderSlide(); } },
        cerrar() {
          if (unbindSwipe) unbindSwipe();
          document.removeEventListener('keydown', keyHandler);
        }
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
      const core = global.FischglasCore;
      const cards = core && core.parseVCF ? core.parseVCF(raw) : [];
      const events = core && core.parseICS ? core.parseICS(raw) : [];
      if (!cards.length && !events.length) {
        contenedor.appendChild(el('pre', { className: 'v-pre' }, raw));
        return { irA() {}, cerrar() {} };
      }
      cards.forEach((c) => {
        const card = el('div', { className: 'v-subpanel' });
        if (c.fn) card.appendChild(el('div', {}, 'Nombre: ' + c.fn));
        if (c.org) card.appendChild(el('div', {}, 'Organización: ' + c.org));
        c.tel.forEach((t) => card.appendChild(el('div', {}, 'Tel: ' + t)));
        c.email.forEach((e) => card.appendChild(el('div', {}, 'Correo: ' + e)));
        contenedor.appendChild(card);
      });
      events.forEach((ev) => {
        const card = el('div', { className: 'v-subpanel' });
        if (ev.summary) card.appendChild(el('div', {}, 'Evento: ' + ev.summary));
        if (ev.dtstart) card.appendChild(el('div', {}, 'Inicio: ' + ev.dtstart));
        if (ev.dtend) card.appendChild(el('div', {}, 'Fin: ' + ev.dtend));
        if (ev.location) card.appendChild(el('div', {}, 'Lugar: ' + ev.location));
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
      const core = global.FischglasCore;
      const pts = core && core.parseGPXPoints ? core.parseGPXPoints(xml) : [];
      if (!pts.length) {
        contenedor.appendChild(el('p', {}, 'El archivo GPX no contiene puntos de ruta (<trkpt>).'));
        return { irA() {}, cerrar() {} };
      }
      const stats = core.computeGPXStats(pts);
      contenedor.appendChild(el('p', {}, 'Puntos: ' + stats.count + ' · Distancia: ' + stats.distKm.toFixed(2) + ' km · Altura: ' + Math.round(stats.minEle) + ' m – ' + Math.round(stats.maxEle) + ' m'));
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
      poly.setAttribute('points', stats.polyline);
      svg.appendChild(poly);
      contenedor.appendChild(svg);
      return { irA() {}, cerrar() {} };
    }
  });

})(window);
