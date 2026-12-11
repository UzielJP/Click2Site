(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const selectEl = document.getElementById('notebook-select');
  const tocEl = document.getElementById('toc-list');
  const cellsEl = document.getElementById('notebook-cells');
  const toggleAllBtn = document.getElementById('toggle-all-outputs');
  let allCollapsed = false;
  let notebooks = [];

  function joinLines(src) {
    if (Array.isArray(src)) return src.join('');
    return typeof src === 'string' ? src : '';
  }

  function stripAnsi(s) {
    return String(s).replace(/\x1b\[[0-9;]*m/g, '');
  }

  function buildSandboxedHtmlDoc(rawHtml) {
    return '<!doctype html><html><head><meta charset="utf-8">' +
      '<meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'; img-src data:;">' +
      '<style>body{font-family:system-ui,sans-serif;margin:8px;color:#111;background:#fff;font-size:14px}table{border-collapse:collapse}th,td{border:1px solid #ccc;padding:4px 8px}</style>' +
      '</head><body>' + rawHtml + '</body></html>';
  }

  function renderOutput(out) {
    const frag = document.createDocumentFragment();
    if (!out || typeof out !== 'object') return frag;

    if (out.output_type === 'stream') {
      const pre = document.createElement('pre');
      pre.className = 'output-text' + (out.name === 'stderr' ? ' output-error' : '');
      pre.textContent = stripAnsi(joinLines(out.text));
      frag.appendChild(pre);
      return frag;
    }

    if (out.output_type === 'error') {
      const pre = document.createElement('pre');
      pre.className = 'output-text output-error';
      const tb = Array.isArray(out.traceback) ? out.traceback.join('\n') : ((out.ename || 'Error') + ': ' + (out.evalue || ''));
      pre.textContent = stripAnsi(tb);
      frag.appendChild(pre);
      return frag;
    }

    const data = out.data || {};
    const imgMimes = ['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/svg+xml'];
    let renderedRich = false;

    for (const mime of imgMimes) {
      if (data[mime]) {
        const img = document.createElement('img');
        img.className = 'output-img';
        img.alt = 'Imagen de salida del notebook';
        const payload = joinLines(data[mime]).trim();
        if (mime === 'image/svg+xml' && !payload.startsWith('data:')) {
          img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(payload);
        } else if (payload.startsWith('data:')) {
          img.src = payload;
        } else {
          img.src = 'data:' + mime + ';base64,' + payload.replace(/\s+/g, '');
        }
        frag.appendChild(img);
        renderedRich = true;
        break;
      }
    }

    if (data['text/html']) {
      // Salidas HTML SIEMPRE aisladas en iframe sandbox="" (sin scripts ni same-origin).
      const iframe = document.createElement('iframe');
      iframe.className = 'output-html-frame';
      iframe.setAttribute('sandbox', '');
      iframe.setAttribute('referrerpolicy', 'no-referrer');
      iframe.setAttribute('title', 'Salida HTML aislada');
      iframe.srcdoc = buildSandboxedHtmlDoc(joinLines(data['text/html']));
      frag.appendChild(iframe);
      renderedRich = true;
    }

    if (!renderedRich && data['text/markdown']) {
      const div = document.createElement('div');
      div.className = 'cell-markdown';
      div.innerHTML = window.P2S.renderMarkdown(joinLines(data['text/markdown']));
      frag.appendChild(div);
      renderedRich = true;
    }

    if (!renderedRich && data['text/plain']) {
      const pre = document.createElement('pre');
      pre.className = 'output-text';
      pre.textContent = stripAnsi(joinLines(data['text/plain']));
      frag.appendChild(pre);
    }
    return frag;
  }

  function renderNotebook(nb) {
    cellsEl.innerHTML = '';
    tocEl.innerHTML = '';
    allCollapsed = false;
    toggleAllBtn.textContent = 'Colapsar salidas';

    const cells = Array.isArray(nb.cells) ? nb.cells : [];
    if (cells.length === 0) {
      cellsEl.innerHTML = '<p class="empty-msg">Este notebook no contiene celdas.</p>';
      return;
    }

    let headingIdx = 0;
    cells.forEach((cell, idx) => {
      const card = document.createElement('article');
      card.className = 'cell';
      card.id = 'cell-' + (idx + 1);
      const src = joinLines(cell.source);

      if (cell.cell_type === 'markdown') {
        const body = document.createElement('div');
        body.className = 'cell-body cell-markdown';
        body.innerHTML = window.P2S.renderMarkdown(src);
        body.querySelectorAll('h1, h2, h3').forEach((h) => {
          headingIdx++;
          const hid = 'sec-' + headingIdx;
          h.id = hid;
          const a = document.createElement('a');
          a.href = '#' + hid;
          a.textContent = h.textContent;
          const lvl = Number(h.tagName.slice(1));
          if (lvl > 1) a.className = 'toc-level-' + Math.min(lvl, 3);
          tocEl.appendChild(a);
        });
        card.appendChild(body);
      } else {
        const header = document.createElement('div');
        header.className = 'cell-header';
        const label = document.createElement('span');
        const execNum = cell.execution_count != null ? '[' + cell.execution_count + ']' : '[ ]';
        label.textContent = (cell.cell_type === 'code' ? 'Código ' + execNum : cell.cell_type || 'Texto');

        const actions = document.createElement('div');
        actions.className = 'header-actions';
        const copyBtn = document.createElement('button');
        copyBtn.type = 'button';
        copyBtn.className = 'btn';
        copyBtn.textContent = 'Copiar celda';
        copyBtn.addEventListener('click', () => {
          navigator.clipboard.writeText(src).then(() => {
            copyBtn.textContent = 'Copiado';
            setTimeout(() => { copyBtn.textContent = 'Copiar celda'; }, 1400);
          });
        });
        actions.appendChild(copyBtn);

        const outputs = Array.isArray(cell.outputs) ? cell.outputs : [];
        let outBox = null;
        if (outputs.length > 0) {
          const toggleBtn = document.createElement('button');
          toggleBtn.type = 'button';
          toggleBtn.className = 'btn';
          toggleBtn.textContent = 'Ocultar salida';
          toggleBtn.addEventListener('click', () => {
            if (!outBox) return;
            const collapsed = outBox.classList.toggle('collapsed');
            toggleBtn.textContent = collapsed ? 'Mostrar salida' : 'Ocultar salida';
          });
          actions.appendChild(toggleBtn);
        }

        header.appendChild(label);
        header.appendChild(actions);
        card.appendChild(header);

        const codeWrap = document.createElement('div');
        codeWrap.className = 'cell-code';
        const pre = document.createElement('pre');
        const code = document.createElement('code');
        code.textContent = src;
        pre.appendChild(code);
        codeWrap.appendChild(pre);
        card.appendChild(codeWrap);

        if (outputs.length > 0) {
          outBox = document.createElement('div');
          outBox.className = 'cell-outputs';
          outputs.forEach((o) => outBox.appendChild(renderOutput(o)));
          card.appendChild(outBox);
        }
      }
      cellsEl.appendChild(card);
    });

    if (tocEl.children.length === 0) {
      const p = document.createElement('p');
      p.className = 'subtitle';
      p.textContent = 'Sin títulos Markdown; ' + cells.length + ' celda(s).';
      tocEl.appendChild(p);
    }
  }

  async function loadNotebook(entry) {
    cellsEl.innerHTML = '<p class="empty-msg">Cargando cuaderno...</p>';
    try {
      const resp = await fetch(entry);
      if (!resp.ok) throw new Error('HTTP ' + resp.status);
      const nb = await resp.json();
      renderNotebook(nb);
    } catch (err) {
      cellsEl.innerHTML = '<p class="empty-msg">No se pudo leer el notebook: ' + window.P2S.escapeHtml(err.message) + '</p>';
    }
  }

  toggleAllBtn.addEventListener('click', () => {
    allCollapsed = !allCollapsed;
    document.querySelectorAll('.cell-outputs').forEach((el) => {
      el.classList.toggle('collapsed', allCollapsed);
    });
    toggleAllBtn.textContent = allCollapsed ? 'Expandir salidas' : 'Colapsar salidas';
  });

  window.P2S.initTheme();
  window.P2S.loadContent().then((content) => {
    titleEl.textContent = content.title || 'Visor de Notebooks';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;
    notebooks = (content.items || []).filter((it) => it.entry);
    if (notebooks.length === 0) {
      cellsEl.innerHTML = '<p class="empty-msg">No se encontraron archivos .ipynb en esta carpeta.</p>';
      return;
    }
    notebooks.forEach((it, idx) => {
      const opt = document.createElement('option');
      opt.value = String(idx);
      opt.textContent = it.name || it.entry;
      selectEl.appendChild(opt);
    });
    selectEl.addEventListener('change', () => {
      const item = notebooks[Number(selectEl.value)];
      if (item) loadNotebook(item.entry);
    });
    loadNotebook(notebooks[0].entry);
  });
})();
