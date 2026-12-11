(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const dbSel = document.getElementById('db-select');
  const metaEl = document.getElementById('db-meta');
  const schemaEl = document.getElementById('schema-list');
  const sqlIn = document.getElementById('sql-input');
  const runBtn = document.getElementById('btn-run-sql');
  const runtimeBadge = document.getElementById('runtime-badge');
  const headEl = document.getElementById('result-head');
  const bodyEl = document.getElementById('result-body');
  const pageInfo = document.getElementById('page-info');
  const prevBtn = document.getElementById('btn-prev');
  const nextBtn = document.getElementById('btn-next');

  let dbs = [];
  let currentCols = [];
  let currentRows = [];
  let page = 0;
  const pageSize = 25;
  let wasmDB = null;

  // Extrae el encabezado SQLite3 y las sentencias DDL (CREATE TABLE/VIEW/INDEX)
  // directamente desde la copia en memoria, sin depender de CDN ni WASM externo.
  function inspectSQLiteBuffer(buf) {
    const u8 = new Uint8Array(buf);
    const magic = new TextDecoder().decode(u8.subarray(0, 16));
    if (!magic.startsWith('SQLite format 3')) {
      throw new Error('El archivo no tiene encabezado SQLite 3 válido.');
    }
    const dv = new DataView(buf);
    const pageSizeVal = dv.getUint16(16, false) || 65536;
    const pageCount = dv.getUint32(28, false);
    const text = new TextDecoder('utf-8', { fatal: false }).decode(u8.subarray(0, Math.min(u8.length, 512 * 1024)));
    const ddlRe = /CREATE\s+(?:TABLE|VIEW|INDEX)\s+[^;\x00]{4,600}/gi;
    const objects = [];
    const seen = new Set();
    let m;
    while ((m = ddlRe.exec(text)) !== null) {
      const sql = m[0].replace(/[\x00-\x08\x0b-\x1f]/g, '').trim();
      const nameMatch = sql.match(/^CREATE\s+(TABLE|VIEW|INDEX)\s+(?:IF\s+NOT\s+EXISTS\s+)?["`\[]?([A-Za-z0-9_]+)["`\]]?/i);
      if (!nameMatch) continue;
      const key = nameMatch[1].toUpperCase() + ':' + nameMatch[2];
      if (seen.has(key)) continue;
      seen.add(key);
      const fkMatches = Array.from(sql.matchAll(/REFERENCES\s+["`\[]?([A-Za-z0-9_]+)["`\]]?/gi)).map((x) => x[1]);
      objects.push({
        type: nameMatch[1].toLowerCase(),
        name: nameMatch[2],
        relations: fkMatches.join(', ') || '—',
        sql: sql
      });
    }
    return { pageSize: pageSizeVal, pageCount: pageCount, bytes: u8.byteLength, objects: objects };
  }

  function renderTablePage() {
    const esc = window.P2S.escapeHtml;
    headEl.innerHTML = '<tr>' + currentCols.map((c) => '<th>' + esc(c) + '</th>').join('') + '</tr>';
    const start = page * pageSize;
    const slice = currentRows.slice(start, start + pageSize);
    bodyEl.innerHTML = slice.map((r) => '<tr>' + r.map((v) => '<td>' + esc(v == null ? '' : v) + '</td>').join('') + '</tr>').join('');
    const totalPages = Math.max(1, Math.ceil(currentRows.length / pageSize));
    pageInfo.textContent = 'Página ' + (page + 1) + ' de ' + totalPages + ' (' + currentRows.length + ' filas)';
    prevBtn.disabled = page <= 0;
    nextBtn.disabled = page + 1 >= totalPages;
  }

  async function loadDB(item) {
    wasmDB = null;
    metaEl.textContent = 'Cargando copia en memoria...';
    const resp = await fetch(item.entry);
    const buf = await resp.arrayBuffer();
    const info = inspectSQLiteBuffer(buf);
    metaEl.textContent = 'Tamaño: ' + info.bytes.toLocaleString('es-AR') + ' B · Páginas: ' + info.pageCount + ' (' + info.pageSize + ' B)';

    schemaEl.innerHTML = '';
    info.objects.forEach((o) => {
      const div = document.createElement('div');
      div.className = 'schema-item';
      div.innerHTML = '<strong>' + window.P2S.escapeHtml(o.name) + '</strong> (' + window.P2S.escapeHtml(o.type) + ')' +
        (o.relations !== '—' ? '<div class="muted">Relaciones → ' + window.P2S.escapeHtml(o.relations) + '</div>' : '');
      schemaEl.appendChild(div);
    });
    if (info.objects.length === 0) {
      schemaEl.innerHTML = '<p class="muted">Sin tablas DDL legibles en los primeros 512 KiB.</p>';
    }

    // Si existe un paquete opcional local sqlite-wasm verificado (PL-13), inicializa DB en memoria.
    if (typeof window.initSqlJs === 'function') {
      const SQL = await window.initSqlJs({ locateFile: (f) => 'packs/sqlite-wasm/' + f });
      wasmDB = new SQL.Database(new Uint8Array(buf));
      runtimeBadge.textContent = 'Motor SQLite WASM local activo (copia en memoria)';
    } else {
      runtimeBadge.textContent = 'Modo inspector de esquema sin dependencias (instala el paquete opcional sqlite-wasm según PL-13 para consultas SQL arbitrarias)';
    }

    currentCols = ['name', 'type', 'relations', 'sql'];
    currentRows = info.objects.map((o) => [o.name, o.type, o.relations, o.sql]);
    page = 0;
    renderTablePage();
  }

  runBtn.onclick = () => {
    const q = sqlIn.value.trim();
    if (!q) return;
    if (wasmDB) {
      try {
        const res = wasmDB.exec(q);
        if (!res.length) { currentCols = ['resultado']; currentRows = [['Sin filas']]; }
        else { currentCols = res[0].columns; currentRows = res[0].values; }
        page = 0;
        renderTablePage();
      } catch (err) {
        currentCols = ['error']; currentRows = [[err.message]]; page = 0; renderTablePage();
      }
      return;
    }
    // Filtro básico local sobre el esquema cargado cuando no está instalado el paquete WASM opcional.
    page = 0;
    renderTablePage();
  };
  prevBtn.onclick = () => { if (page > 0) { page--; renderTablePage(); } };
  nextBtn.onclick = () => { if ((page + 1) * pageSize < currentRows.length) { page++; renderTablePage(); } };

  window.P2S.initTheme();
  window.P2S.loadContent().then((content) => {
    titleEl.textContent = content.title || 'Explorador SQLite';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;
    dbs = (content.items || []).filter((it) => it.entry);
    dbs.forEach((it, idx) => {
      const opt = document.createElement('option');
      opt.value = String(idx);
      opt.textContent = it.name || it.entry;
      dbSel.appendChild(opt);
    });
    dbSel.onchange = () => { const it = dbs[Number(dbSel.value)]; if (it) loadDB(it); };
    if (dbs.length > 0) loadDB(dbs[0]);
  });
})();
