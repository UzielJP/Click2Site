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

})(window);
