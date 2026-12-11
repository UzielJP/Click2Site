(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const dbSel = document.getElementById('db-select');
  const dbSelWrap = document.getElementById('db-select-wrap');
  const metaEl = document.getElementById('db-meta');
  const schemaEl = document.getElementById('schema-list');
  const relEl = document.getElementById('relations-list');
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
  let lastMs = 0;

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
        relations: fkMatches,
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
    const secStr = (lastMs / 1000).toFixed(3).replace('.', ',');
    pageInfo.textContent = currentRows.length + ' filas · ' + secStr + ' s · Pág. ' + (page + 1) + '/' + totalPages;
    prevBtn.disabled = page <= 0;
    nextBtn.disabled = page + 1 >= totalPages;
  }

  function runCurrentQuery() {
    const t0 = performance.now();
    const q = sqlIn.value.trim();
    if (!q) return;
    if (wasmDB) {
      try {
        const res = wasmDB.exec(q);
        if (!res.length) { currentCols = ['resultado']; currentRows = [['Sin filas']]; }
        else { currentCols = res[0].columns; currentRows = res[0].values; }
      } catch (err) {
        currentCols = ['error']; currentRows = [[err.message]];
      }
    }
    lastMs = performance.now() - t0;
    page = 0;
    renderTablePage();
  }

  async function loadDB(item) {
    wasmDB = null;
    const t0 = performance.now();
    metaEl.textContent = 'Cargando copia en memoria...';
    const resp = await fetch(item.entry);
    const buf = await resp.arrayBuffer();
    const info = inspectSQLiteBuffer(buf);
    metaEl.textContent = info.bytes.toLocaleString('es-AR') + ' B · ' + info.pageCount + ' páginas';

    schemaEl.innerHTML = '';
    relEl.innerHTML = '';
    const rels = [];
    info.objects.forEach((o, idx) => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'schema-btn' + (idx === 0 ? ' active' : '');
      btn.textContent = o.name;
      btn.addEventListener('click', () => {
        schemaEl.querySelectorAll('.schema-btn').forEach((b) => b.classList.remove('active'));
        btn.classList.add('active');
        sqlIn.value = 'SELECT * FROM ' + o.name + ' LIMIT 50;';
        if (wasmDB) runCurrentQuery();
      });
      schemaEl.appendChild(btn);
      o.relations.forEach((target) => rels.push(o.name + ' → ' + target));
    });

    if (info.objects.length > 0) {
      sqlIn.value = 'SELECT * FROM ' + info.objects[0].name + ' LIMIT 50;';
    } else {
      schemaEl.innerHTML = '<p class="muted">Sin tablas DDL legibles.</p>';
    }

    if (rels.length > 0) {
      relEl.innerHTML = rels.map((r) => '<div>' + window.P2S.escapeHtml(r) + '</div>').join('');
    } else {
      relEl.innerHTML = '<div class="muted">Sin claves foráneas declaradas</div>';
    }

    if (typeof window.initSqlJs === 'function') {
      const SQL = await window.initSqlJs({ locateFile: (f) => 'packs/sqlite-wasm/' + f });
      wasmDB = new SQL.Database(new Uint8Array(buf));
      runtimeBadge.textContent = 'Motor SQLite WASM activo';
      runCurrentQuery();
      return;
    }

    runtimeBadge.textContent = 'Inspector de esquema en memoria (paquete opcional sqlite-wasm habilita consultas SQL)';
    currentCols = ['tabla', 'tipo', 'relaciones', 'definición'];
    currentRows = info.objects.map((o) => [o.name, o.type, o.relations.join(', ') || '—', o.sql]);
    lastMs = performance.now() - t0;
    page = 0;
    renderTablePage();
  }

  runBtn.onclick = runCurrentQuery;
  prevBtn.onclick = () => { if (page > 0) { page--; renderTablePage(); } };
  nextBtn.onclick = () => { if ((page + 1) * pageSize < currentRows.length) { page++; renderTablePage(); } };

  window.P2S.initTheme();
  window.P2S.loadContent().then((content) => {
    titleEl.textContent = content.title || 'Base de datos';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;
    dbs = (content.items || []).filter((it) => it.entry);
    if (dbSelWrap) dbSelWrap.hidden = dbs.length <= 1;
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
