(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const specSel = document.getElementById('spec-select');
  const searchEl = document.getElementById('endpoint-search');
  const baseBadge = document.getElementById('base-url-badge');
  const navEl = document.getElementById('endpoints-nav');
  const rootEl = document.getElementById('endpoints-root');

  let specs = [];
  let parsedEndpoints = [];
  let selectedIdx = 0;
  let tryEnabled = false;

  function normalizeOpenAPI(doc) {
    const servers = Array.isArray(doc.servers) ? doc.servers : [];
    let base = (servers[0] && servers[0].url) || '';
    if (!base && doc.host) {
      const scheme = (Array.isArray(doc.schemes) && doc.schemes[0]) || 'https';
      base = scheme + '://' + doc.host + (doc.basePath || '');
    }
    const endpoints = [];
    const paths = doc.paths || {};
    const methods = ['get', 'post', 'put', 'patch', 'delete', 'head', 'options'];
    Object.keys(paths).forEach((p) => {
      const pathObj = paths[p] || {};
      methods.forEach((m) => {
        if (!pathObj[m]) return;
        const op = pathObj[m];
        const tag = (Array.isArray(op.tags) && op.tags[0]) || 'General';
        endpoints.push({
          tag: tag,
          method: m.toUpperCase(),
          path: p,
          fullUrl: (base ? base.replace(/\/$/, '') : 'https://api.ejemplo.com') + p,
          summary: op.summary || op.operationId || '',
          description: op.description || '',
          parameters: op.parameters || [],
          requestBody: op.requestBody || null,
          responses: op.responses || {}
        });
      });
    });
    const ver = doc.info && doc.info.version ? ' · v' + doc.info.version : '';
    return {
      title: ((doc.info && doc.info.title) || 'API OpenAPI') + ver,
      description: (doc.info && doc.info.description) || '',
      baseUrl: base,
      endpoints: endpoints
    };
  }

  function normalizePostman(doc) {
    const endpoints = [];
    function walk(items, folder) {
      if (!Array.isArray(items)) return;
      items.forEach((it) => {
        if (Array.isArray(it.item)) {
          walk(it.item, it.name || folder);
          return;
        }
        const req = it.request || {};
        const method = (req.method || 'GET').toUpperCase();
        let rawUrl = '';
        if (typeof req.url === 'string') rawUrl = req.url;
        else if (req.url && typeof req.url.raw === 'string') rawUrl = req.url.raw;
        endpoints.push({
          tag: folder || 'Colección',
          method: method,
          path: rawUrl || it.name || '/',
          fullUrl: rawUrl || 'https://api.ejemplo.com/',
          summary: it.name || '',
          description: typeof req.description === 'string' ? req.description : '',
          parameters: (req.url && req.url.query) || [],
          requestBody: req.body || null,
          responses: it.response || []
        });
      });
    }
    walk(doc.item, '');
    return {
      title: (doc.info && doc.info.name) || 'Colección Postman',
      description: (doc.info && doc.info.description) || '',
      baseUrl: '',
      endpoints: endpoints
    };
  }

  function buildCurl(ep) {
    let cmd = 'curl -X ' + ep.method + ' "' + ep.fullUrl + '"';
    if (ep.method !== 'GET' && ep.method !== 'HEAD') {
      cmd += ' \\\n  -H "Content-Type: application/json" \\\n  -d \'{}\'';
    }
    return cmd;
  }

  function buildFetch(ep) {
    const opts = { method: ep.method, headers: { Accept: 'application/json' } };
    if (ep.method !== 'GET' && ep.method !== 'HEAD') {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = '{}';
    }
    return 'const res = await fetch(' + JSON.stringify(ep.fullUrl) + ', ' + JSON.stringify(opts, null, 2) + ');\nconst data = await res.json();';
  }

  function renderSelectedEndpoint(ep) {
    const esc = window.P2S.escapeHtml;
    rootEl.innerHTML = '';
    if (!ep) {
      rootEl.innerHTML = '<div class="sh-empty">No hay endpoints disponibles.</div>';
      return;
    }

    const head = document.createElement('div');
    head.className = 'ep-detail-head';
    head.innerHTML = '<span class="ep-method m-' + esc(ep.method) + '">' + esc(ep.method) + '</span>' +
      '<h2 class="ep-detail-path">' + esc(ep.path) + '</h2>';
    rootEl.appendChild(head);

    if (ep.description || ep.summary) {
      const p = document.createElement('p');
      p.className = 'ep-detail-desc';
      p.textContent = ep.description || ep.summary;
      rootEl.appendChild(p);
    }

    if (Array.isArray(ep.parameters) && ep.parameters.length > 0) {
      const pCard = document.createElement('div');
      pCard.className = 'param-card';
      const rows = ep.parameters.map((param) => {
        const name = param.name || param.key || 'param';
        const tipo = (param.schema && param.schema.type) || param.type || param.in || 'texto';
        const d = param.description || param.value || '—';
        return '<tr><td><strong>' + esc(name) + '</strong></td><td>' + esc(tipo) + '</td><td>' + esc(d) + '</td></tr>';
      }).join('');
      pCard.innerHTML = '<table class="param-table"><thead><tr><th>Parámetro</th><th>Tipo</th><th>Descripción</th></tr></thead><tbody>' + rows + '</tbody></table>';
      rootEl.appendChild(pCard);
    }

    // Tabs curl / fetch + caja oscura de código
    let activeLang = 'curl';
    const curlCode = buildCurl(ep);
    const fetchCode = buildFetch(ep);

    const tabsRow = document.createElement('div');
    tabsRow.className = 'snippet-tabs';
    const tabGroup = document.createElement('div');
    tabGroup.className = 'snippet-tab-group';
    const btnCurl = document.createElement('button');
    btnCurl.type = 'button';
    btnCurl.className = 'aero-btn aero-btn-blue';
    btnCurl.textContent = 'curl';
    const btnFetch = document.createElement('button');
    btnFetch.type = 'button';
    btnFetch.className = 'aero-btn';
    btnFetch.textContent = 'fetch';
    tabGroup.appendChild(btnCurl);
    tabGroup.appendChild(btnFetch);

    const copyBtn = document.createElement('button');
    copyBtn.type = 'button';
    copyBtn.className = 'aero-btn';
    copyBtn.textContent = 'Copiar';
    tabsRow.appendChild(tabGroup);
    tabsRow.appendChild(copyBtn);
    rootEl.appendChild(tabsRow);

    const codePre = document.createElement('pre');
    codePre.className = 'snippet-dark-box';
    codePre.textContent = curlCode;
    rootEl.appendChild(codePre);

    btnCurl.addEventListener('click', () => {
      activeLang = 'curl';
      btnCurl.classList.add('aero-btn-blue');
      btnFetch.classList.remove('aero-btn-blue');
      codePre.textContent = curlCode;
    });
    btnFetch.addEventListener('click', () => {
      activeLang = 'fetch';
      btnFetch.classList.add('aero-btn-blue');
      btnCurl.classList.remove('aero-btn-blue');
      codePre.textContent = fetchCode;
    });
    copyBtn.addEventListener('click', () => {
      navigator.clipboard.writeText(activeLang === 'curl' ? curlCode : fetchCode).then(() => {
        copyBtn.textContent = 'Copiado';
        setTimeout(() => { copyBtn.textContent = 'Copiar'; }, 1200);
      });
    });

    // Acordeón de respuestas / esquemas
    const respKeys = ep.responses && !Array.isArray(ep.responses) ? Object.keys(ep.responses) : [];
    const firstCode = respKeys[0] || '200';
    const firstDesc = (ep.responses && ep.responses[firstCode] && ep.responses[firstCode].description) || 'esquema de respuesta';
    const schemaDet = document.createElement('details');
    schemaDet.className = 'schema-box';
    const schemaSum = document.createElement('summary');
    schemaSum.textContent = 'Respuesta ' + firstCode + ' · ' + firstDesc;
    schemaDet.appendChild(schemaSum);
    const schemaPre = document.createElement('pre');
    schemaPre.textContent = JSON.stringify({
      parameters: ep.parameters,
      requestBody: ep.requestBody,
      responses: ep.responses
    }, null, 2);
    schemaDet.appendChild(schemaPre);
    rootEl.appendChild(schemaDet);

    // Botón Probar endpoint (apagado por defecto, credenciales solo en memoria)
    const tryRow = document.createElement('div');
    tryRow.className = 'try-row';
    const tryBtn = document.createElement('button');
    tryBtn.type = 'button';
    tryBtn.className = 'aero-btn try-btn-soft' + (tryEnabled ? ' enabled' : '');
    tryBtn.textContent = tryEnabled ? 'Ocultar probador' : 'Probar endpoint';
    const hint = document.createElement('span');
    hint.className = 'try-hint';
    hint.textContent = 'Apagado por defecto. Para probar, el servidor debe permitir CORS.';
    tryRow.appendChild(tryBtn);
    tryRow.appendChild(hint);
    rootEl.appendChild(tryRow);

    const tryPanel = document.createElement('div');
    tryPanel.className = 'try-panel' + (tryEnabled ? '' : ' hidden');
    tryPanel.innerHTML = '<div class="notice"><strong>Solo en memoria:</strong> las cabeceras que escribas nunca se guardan en el navegador.</div>';
    const urlIn = document.createElement('input');
    urlIn.type = 'url';
    urlIn.value = ep.fullUrl;
    urlIn.setAttribute('aria-label', 'URL de prueba');
    const hdrIn = document.createElement('input');
    hdrIn.type = 'text';
    hdrIn.placeholder = 'Cabecera opcional (ej. Authorization: Bearer ...)';
    hdrIn.autocomplete = 'off';
    const bodyIn = document.createElement('textarea');
    bodyIn.rows = 3;
    bodyIn.placeholder = 'Cuerpo JSON opcional';
    const sendBtn = document.createElement('button');
    sendBtn.type = 'button';
    sendBtn.className = 'aero-btn aero-btn-blue';
    sendBtn.textContent = 'Enviar solicitud ' + ep.method;
    const resPre = document.createElement('pre');
    resPre.textContent = 'Esperando ejecución...';

    sendBtn.addEventListener('click', async () => {
      resPre.textContent = 'Consultando...';
      try {
        const headers = {};
        const rawHdr = hdrIn.value.trim();
        if (rawHdr.includes(':')) {
          const idx = rawHdr.indexOf(':');
          headers[rawHdr.slice(0, idx).trim()] = rawHdr.slice(idx + 1).trim();
        }
        const opts = { method: ep.method, headers: headers };
        if (ep.method !== 'GET' && ep.method !== 'HEAD' && bodyIn.value.trim()) {
          headers['Content-Type'] = headers['Content-Type'] || 'application/json';
          opts.body = bodyIn.value;
        }
        const resp = await fetch(urlIn.value.trim(), opts);
        const txt = await resp.text();
        resPre.textContent = 'HTTP ' + resp.status + ' ' + resp.statusText + '\n\n' + txt.slice(0, 8000);
      } catch (err) {
        resPre.textContent = 'Error de red o CORS: ' + err.message;
      }
    });

    tryPanel.appendChild(urlIn);
    tryPanel.appendChild(hdrIn);
    if (ep.method !== 'GET' && ep.method !== 'HEAD') tryPanel.appendChild(bodyIn);
    tryPanel.appendChild(sendBtn);
    tryPanel.appendChild(resPre);
    rootEl.appendChild(tryPanel);

    tryBtn.addEventListener('click', () => {
      tryEnabled = !tryEnabled;
      tryBtn.classList.toggle('enabled', tryEnabled);
      tryBtn.textContent = tryEnabled ? 'Ocultar probador' : 'Probar endpoint';
      tryPanel.classList.toggle('hidden', !tryEnabled);
    });
  }

  function renderNav() {
    const q = (searchEl.value || '').trim().toLowerCase();
    navEl.innerHTML = '';

    const groups = new Map();
    const visible = [];
    parsedEndpoints.forEach((ep, idx) => {
      const hay = (ep.tag + ' ' + ep.method + ' ' + ep.path + ' ' + ep.summary).toLowerCase();
      if (q && !hay.includes(q)) return;
      visible.push({ ep: ep, idx: idx });
      if (!groups.has(ep.tag)) groups.set(ep.tag, []);
      groups.get(ep.tag).push({ ep: ep, idx: idx });
    });

    if (visible.length === 0) {
      navEl.innerHTML = '<p class="subtitle">Sin coincidencias.</p>';
      renderSelectedEndpoint(null);
      return;
    }

    if (!visible.some((v) => v.idx === selectedIdx)) {
      selectedIdx = visible[0].idx;
    }

    const esc = window.P2S.escapeHtml;
    groups.forEach((list, tag) => {
      const wrap = document.createElement('div');
      const h = document.createElement('div');
      h.className = 'nav-group-title';
      h.textContent = tag;
      wrap.appendChild(h);

      list.forEach(({ ep, idx }) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'nav-ep-btn' + (idx === selectedIdx ? ' active' : '');
        btn.innerHTML = '<span class="ep-method m-' + esc(ep.method) + '">' + esc(ep.method) + '</span>' +
          '<span class="nav-ep-path">' + esc(ep.path) + '</span>';
        btn.addEventListener('click', () => {
          selectedIdx = idx;
          renderNav();
        });
        wrap.appendChild(btn);
      });
      navEl.appendChild(wrap);
    });

    renderSelectedEndpoint(parsedEndpoints[selectedIdx]);
  }

  async function loadSpec(entry) {
    rootEl.innerHTML = '<div class="sh-empty">Cargando especificación...</div>';
    try {
      const resp = await fetch(entry);
      if (!resp.ok) throw new Error('HTTP ' + resp.status);
      const doc = await resp.json();
      const norm = (doc.openapi || doc.swagger) ? normalizeOpenAPI(doc) : normalizePostman(doc);
      if (norm.title) titleEl.textContent = norm.title;
      baseBadge.textContent = norm.baseUrl ? norm.baseUrl : '';
      parsedEndpoints = norm.endpoints;
      selectedIdx = 0;
      renderNav();
    } catch (err) {
      rootEl.innerHTML = '<div class="sh-empty">No se pudo leer la especificación JSON: ' + window.P2S.escapeHtml(err.message) + '</div>';
    }
  }

  searchEl.addEventListener('input', renderNav);

  window.P2S.initTheme();
  window.P2S.loadContent().then((content) => {
    titleEl.textContent = content.title || 'Mi API';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;
    specs = (content.items || []).filter((it) => it.entry);
    specSel.hidden = specs.length <= 1;
    if (specs.length === 0) {
      rootEl.innerHTML = '<div class="sh-empty">No se encontraron archivos OpenAPI/Postman (.json).</div>';
      return;
    }
    specs.forEach((it, idx) => {
      const opt = document.createElement('option');
      opt.value = String(idx);
      opt.textContent = it.name || it.entry;
      specSel.appendChild(opt);
    });
    specSel.addEventListener('change', () => {
      const s = specs[Number(specSel.value)];
      if (s) loadSpec(s.entry);
    });
    loadSpec(specs[0].entry);
  });
})();
