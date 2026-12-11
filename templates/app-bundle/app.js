(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const gridEl = document.getElementById('panels-grid');

  // Interfaz documentada de comunicación entre paneles (PL-17):
  // window.P2SBundle.emit(topic, payload) / window.P2SBundle.on(topic, fn)
  const listeners = new Map();
  const bus = {
    on(topic, fn) {
      if (!listeners.has(topic)) listeners.set(topic, new Set());
      listeners.get(topic).add(fn);
      return () => listeners.get(topic).delete(fn);
    },
    emit(topic, payload) {
      const subs = listeners.get(topic);
      if (subs) subs.forEach((fn) => { try { fn(payload); } catch (_) {} });
    }
  };
  window.P2SBundle = bus;

  function resolveAsset(src) {
    if (!src) return '';
    if (src.startsWith('assets/')) return src;
    return 'assets/' + src.replace(/^\.?\//, '');
  }

  async function renderMarkdownPanel(container, panel) {
    const resp = await fetch(resolveAsset(panel.source));
    const md = await resp.text();
    const div = document.createElement('div');
    div.innerHTML = window.P2S.renderMarkdown(md);
    container.appendChild(div);
  }

  async function renderDataPanel(container, panel, connections) {
    const resp = await fetch(resolveAsset(panel.source));
    const txt = await resp.text();
    let rows = [];
    if (panel.source.toLowerCase().endsWith('.json')) {
      const parsed = JSON.parse(txt);
      rows = Array.isArray(parsed) ? parsed : [parsed];
    } else {
      const lines = txt.trim().split(/\r?\n/);
      const hdr = (lines[0] || '').split(',');
      rows = lines.slice(1).map((line) => {
        const vals = line.split(',');
        const obj = {};
        hdr.forEach((h, i) => { obj[h.trim()] = (vals[i] || '').trim(); });
        return obj;
      });
    }
    if (!rows.length) { container.innerHTML = '<p class="muted">Sin datos.</p>'; return; }
    const cols = Object.keys(rows[0]);
    const table = document.createElement('table');
    table.className = 'data-table';
    table.innerHTML = '<thead><tr>' + cols.map((c) => '<th>' + window.P2S.escapeHtml(c) + '</th>').join('') + '</tr></thead>';
    const tb = document.createElement('tbody');
    rows.slice(0, 100).forEach((r) => {
      const tr = document.createElement('tr');
      tr.tabIndex = 0;
      tr.innerHTML = cols.map((c) => '<td>' + window.P2S.escapeHtml(r[c]) + '</td>').join('');
      const publishRow = () => {
        tb.querySelectorAll('tr').forEach((x) => x.classList.remove('selected'));
        tr.classList.add('selected');
        connections.filter((cn) => cn.from === panel.id).forEach((cn) => {
          bus.emit(cn.to + ':' + (cn.event || 'row-selected'), r);
        });
      };
      tr.onclick = publishRow;
      tr.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); publishRow(); } };
      tb.appendChild(tr);
    });
    table.appendChild(tb);
    const wrap = document.createElement('div');
    wrap.style.overflowX = 'auto';
    wrap.appendChild(table);
    container.appendChild(wrap);
  }

  async function renderWasmPanel(container, panel) {
    const box = document.createElement('div');
    box.className = 'wasm-box';
    const out = document.createElement('pre');
    out.className = 'wasm-output';
    out.textContent = 'Cargando módulo WASM...';
    box.appendChild(out);
    container.appendChild(box);

    try {
      const resp = await fetch(resolveAsset(panel.source));
      const bytes = await resp.arrayBuffer();
      const { instance } = await WebAssembly.instantiate(bytes, {});
      const exportsList = Object.keys(instance.exports);
      out.textContent = 'Módulo WASM listo. Exportaciones: ' + (exportsList.join(', ') || '(ninguna)');

      bus.on(panel.id + ':row-selected', (row) => {
        const fnName = panel.entryFunction || exportsList.find((k) => typeof instance.exports[k] === 'function');
        if (fnName && typeof instance.exports[fnName] === 'function') {
          const nums = Object.values(row).map(Number).filter((n) => !Number.isNaN(n));
          const val = instance.exports[fnName](...(nums.slice(0, 2)));
          out.textContent = fnName + '(' + nums.slice(0, 2).join(', ') + ') = ' + val + '\nFila: ' + JSON.stringify(row);
        } else {
          out.textContent = 'Evento recibido desde panel conectado:\n' + JSON.stringify(row, null, 2);
        }
      });
    } catch (err) {
      out.textContent = 'No se pudo instanciar el módulo WASM: ' + err.message;
    }
  }

  window.P2S.initTheme();
  window.P2S.loadContent().then(async (content) => {
    titleEl.textContent = content.title || 'Aplicación interactiva';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;

    const manifestItem = (content.items || []).find((it) => it.extra && it.extra.role === 'manifest') ||
      (content.items || []).find((it) => /app-bundle\.json$/i.test(it.entry || ''));
    if (!manifestItem) {
      gridEl.innerHTML = '<p class="muted">No se encontró el manifiesto explícito app-bundle.json.</p>';
      return;
    }
    const resp = await fetch(manifestItem.entry);
    const manifest = await resp.json();
    if (manifest.title) { titleEl.textContent = manifest.title; document.title = manifest.title; }
    if (manifest.description) descEl.textContent = manifest.description;

    const panels = Array.isArray(manifest.panels) ? manifest.panels : [];
    const connections = Array.isArray(manifest.connections) ? manifest.connections : [];

    for (const panel of panels) {
      const card = document.createElement('section');
      card.className = 'bundle-panel';
      card.id = 'panel-' + panel.id;
      card.innerHTML = '<div class="panel-head"><strong>' + window.P2S.escapeHtml(panel.title || panel.id) +
        '</strong><span class="panel-badge">' + window.P2S.escapeHtml(panel.type || 'panel') + '</span></div>';
      const body = document.createElement('div');
      card.appendChild(body);
      gridEl.appendChild(card);

      try {
        if (panel.type === 'text' || panel.type === 'markdown') await renderMarkdownPanel(body, panel);
        else if (panel.type === 'data') await renderDataPanel(body, panel, connections);
        else if (panel.type === 'wasm') await renderWasmPanel(body, panel);
        else body.innerHTML = '<p class="muted">Tipo de panel desconocido: ' + window.P2S.escapeHtml(panel.type) + '</p>';
      } catch (err) {
        body.innerHTML = '<p class="muted">Error en panel: ' + window.P2S.escapeHtml(err.message) + '</p>';
      }
    }
  });
})();
