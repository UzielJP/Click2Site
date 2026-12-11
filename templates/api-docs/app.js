(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const tryToggle = document.getElementById('try-toggle');
  const corsNotice = document.getElementById('cors-notice');
  const specSel = document.getElementById('spec-select');
  const searchEl = document.getElementById('endpoint-search');
  const baseBadge = document.getElementById('base-url-badge');
  const rootEl = document.getElementById('endpoints-root');

  let specs = [];
  let parsedEndpoints = [];
  let currentBaseUrl = '';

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
    return {
      title: (doc.info && doc.info.title) || 'API OpenAPI',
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
    let cmd = 'curl -X ' + ep.method + ' "' + ep.fullUrl + '" \\\n  -H "Accept: application/json"';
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
    return 'const res = await fetch(' + JSON.stringify(ep.fullUrl) + ', ' + JSON.stringify(opts, null, 2) + ');\nconst data = await res.json();\nconsole.log(data);';
  }

  function renderEndpoints() {
    const q = (searchEl.value || '').trim().toLowerCase();
    const allowTry = tryToggle.checked;
    rootEl.innerHTML = '';

    const groups = new Map();
    parsedEndpoints.forEach((ep) => {
      const hay = (ep.tag + ' ' + ep.method + ' ' + ep.path + ' ' + ep.summary).toLowerCase();
      if (q && !hay.includes(q)) return;
      if (!groups.has(ep.tag)) groups.set(ep.tag, []);
      groups.get(ep.tag).push(ep);
    });

    if (groups.size === 0) {
      rootEl.innerHTML = '<p class="muted">No hay endpoints que coincidan con el filtro.</p>';
      return;
    }

    groups.forEach((eps, tag) => {
      const sec = document.createElement('section');
      sec.className = 'tag-group';
      const h2 = document.createElement('h2');
      h2.textContent = tag;
      sec.appendChild(h2);

      eps.forEach((ep) => {
        const det = document.createElement('details');
        det.className = 'ep-card';

        const sum = document.createElement('summary');
        sum.className = 'ep-summary';
        sum.innerHTML = '<span class="ep-method m-' + ep.method + '">' + window.P2S.escapeHtml(ep.method) + '</span>' +
          '<span class="ep-path">' + window.P2S.escapeHtml(ep.path) + '</span>' +
          '<span class="muted">' + window.P2S.escapeHtml(ep.summary) + '</span>';
        det.appendChild(sum);

        const body = document.createElement('div');
        body.className = 'ep-body';
        if (ep.description) {
          const p = document.createElement('p');
          p.textContent = ep.description;
          body.appendChild(p);
        }

        // Esquema desplegable de parámetros / body / respuestas.
        const schemaDet = document.createElement('details');
        schemaDet.className = 'schema-box';
        const schemaSum = document.createElement('summary');
        schemaSum.textContent = 'Esquemas (parámetros, cuerpo y respuestas)';
        schemaDet.appendChild(schemaSum);
        const schemaPre = document.createElement('pre');
        schemaPre.textContent = JSON.stringify({
          parameters: ep.parameters,
          requestBody: ep.requestBody,
          responses: ep.responses
        }, null, 2);
        schemaDet.appendChild(schemaPre);
        body.appendChild(schemaDet);

        // Ejemplos curl y fetch.
        [['curl', buildCurl(ep)], ['fetch (JS)', buildFetch(ep)]].forEach(([label, code]) => {
          const box = document.createElement('div');
          box.className = 'snippet-box';
          const head = document.createElement('div');
          head.className = 'snippet-head';
          const lbl = document.createElement('strong');
          lbl.textContent = label;
          const copyBtn = document.createElement('button');
          copyBtn.type = 'button';
          copyBtn.className = 'btn';
          copyBtn.textContent = 'Copiar';
          copyBtn.addEventListener('click', () => {
            navigator.clipboard.writeText(code).then(() => {
              copyBtn.textContent = 'Copiado';
              setTimeout(() => { copyBtn.textContent = 'Copiar'; }, 1200);
            });
          });
          head.appendChild(lbl);
          head.appendChild(copyBtn);
          const pre = document.createElement('pre');
          pre.textContent = code;
          box.appendChild(head);
          box.appendChild(pre);
          body.appendChild(box);
        });

        // Probar endpoint solo cuando el usuario enciende explícitamente el interruptor.
        if (allowTry) {
          const panel = document.createElement('div');
          panel.className = 'try-panel';
          const urlIn = document.createElement('input');
          urlIn.type = 'url';
          urlIn.value = ep.fullUrl;
          urlIn.setAttribute('aria-label', 'URL de prueba');
          const hdrIn = document.createElement('input');
          hdrIn.type = 'text';
          hdrIn.placeholder = 'Cabecera opcional (solo en memoria, nunca se guarda), ej. Authorization: Bearer ...';
          hdrIn.autocomplete = 'off';
          const bodyIn = document.createElement('textarea');
          bodyIn.rows = 3;
          bodyIn.placeholder = 'Cuerpo JSON opcional';
          const sendBtn = document.createElement('button');
          sendBtn.type = 'button';
          sendBtn.className = 'btn';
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
          panel.appendChild(urlIn);
          panel.appendChild(hdrIn);
          if (ep.method !== 'GET' && ep.method !== 'HEAD') panel.appendChild(bodyIn);
          panel.appendChild(sendBtn);
          panel.appendChild(resPre);
          body.appendChild(panel);
        }

        det.appendChild(body);
        sec.appendChild(det);
      });
      rootEl.appendChild(sec);
    });
  }

  async function loadSpec(entry) {
    rootEl.innerHTML = '<p class="muted">Cargando especificación...</p>';
    try {
      const resp = await fetch(entry);
      if (!resp.ok) throw new Error('HTTP ' + resp.status);
      const doc = await resp.json();
      const norm = (doc.openapi || doc.swagger) ? normalizeOpenAPI(doc) : normalizePostman(doc);
      currentBaseUrl = norm.baseUrl;
      baseBadge.textContent = currentBaseUrl ? 'Base: ' + currentBaseUrl : 'URL definida por endpoint';
      parsedEndpoints = norm.endpoints;
      renderEndpoints();
    } catch (err) {
      rootEl.innerHTML = '<p class="muted">No se pudo leer la especificación JSON: ' + window.P2S.escapeHtml(err.message) + '</p>';
    }
  }

  tryToggle.checked = false;
  tryToggle.addEventListener('change', () => {
    corsNotice.classList.toggle('hidden', !tryToggle.checked);
    renderEndpoints();
  });
  searchEl.addEventListener('input', renderEndpoints);

  window.P2S.initTheme();
  window.P2S.loadContent().then((content) => {
    titleEl.textContent = content.title || 'Documentación de API';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;
    specs = (content.items || []).filter((it) => it.entry);
    if (specs.length === 0) {
      rootEl.innerHTML = '<p class="muted">No se encontraron archivos OpenAPI/Postman (.json).</p>';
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
