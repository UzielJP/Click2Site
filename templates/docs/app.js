(function () {
  'use strict';

  var docs = [];
  var searchEntries = {};
  var activeId = null;
  var highlightIdx = -1;
  var query = '';
  var siteTitleText = 'Inicio';

  var sidebar = document.getElementById('doc-sidebar');
  var sidebarToggle = document.getElementById('sidebar-toggle');
  var searchInput = document.getElementById('doc-search');
  var docList = document.getElementById('doc-list');
  var viewer = document.getElementById('doc-viewer');
  var tocList = document.getElementById('doc-toc');

  function formatShortDate(iso) {
    if (!iso || typeof iso !== 'string') return '';
    return iso.slice(0, 10);
  }

  function makeSnippet(text, q) {
    if (!text || !q) return '';
    var low = text.toLowerCase();
    var pos = low.indexOf(q);
    if (pos === -1) return '';
    var start = Math.max(0, pos - 40);
    var end = Math.min(text.length, pos + q.length + 70);
    var snip = text.slice(start, end).trim();
    if (start > 0) snip = '…' + snip;
    if (end < text.length) snip = snip + '…';
    return snip;
  }

  function getFilteredDocs() {
    var q = query.trim().toLowerCase();
    if (!q) {
      return docs.map(function (d) { return { doc: d, snippet: '' }; });
    }
    var out = [];
    docs.forEach(function (d) {
      var idx = searchEntries[d.id] || searchEntries[d.entry] || null;
      var titleMatch = d.name && d.name.toLowerCase().indexOf(q) !== -1;
      var fileMatch = (idx && idx.filename && idx.filename.toLowerCase().indexOf(q) !== -1) ||
        (d.entry && d.entry.toLowerCase().indexOf(q) !== -1);
      var text = (idx && idx.text) ? idx.text : '';
      var textMatch = text && text.toLowerCase().indexOf(q) !== -1;
      if (titleMatch || fileMatch || textMatch) {
        out.push({ doc: d, snippet: textMatch ? makeSnippet(text, q) : '' });
      }
    });
    return out;
  }

  function renderSidebar() {
    var filtered = getFilteredDocs();
    if (filtered.length === 0) {
      docList.innerHTML = '<div class="sh-empty">Sin coincidencias</div>';
      highlightIdx = -1;
      return;
    }
    if (highlightIdx >= filtered.length) highlightIdx = filtered.length - 1;

    docList.innerHTML = filtered.map(function (row, idx) {
      var d = row.doc;
      var isActive = d.id === activeId ? ' active' : '';
      var isKeySel = idx === highlightIdx ? ' kb-focus' : '';
      var ext = (d.extra && d.extra.extension) ? d.extra.extension : '';
      var size = (d.extra && d.extra.size) ? Prompt2siteUtils.formatBytes(d.extra.size) : '';
      var date = formatShortDate(d.extra && d.extra.modTime);
      var metaParts = [ext, size, date].filter(Boolean).join(' · ');
      var snipHtml = row.snippet
        ? '<span class="dc-nav-snippet">' + Prompt2siteUtils.escapeHtml(row.snippet) + '</span>'
        : '';
      return '<button type="button" class="dc-nav-item' + isActive + isKeySel + '" data-id="' + Prompt2siteUtils.escapeHtml(d.id) + '" data-idx="' + idx + '">' +
        '<span class="dc-nav-main">' +
          '<span class="dc-nav-label">' + Prompt2siteUtils.escapeHtml(d.name) + '</span>' +
          (metaParts ? '<small class="dc-nav-meta">' + Prompt2siteUtils.escapeHtml(metaParts) + '</small>' : '') +
          snipHtml +
        '</span>' +
      '</button>';
    }).join('');

    docList.querySelectorAll('[data-id]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        selectDoc(btn.getAttribute('data-id'));
        sidebar.classList.remove('open');
      });
    });
  }

  function enhanceArticle(article, docIdx) {
    // Agregar botón Copiar en bloques <pre> y detectar callouts de atención.
    article.querySelectorAll('pre').forEach(function (pre) {
      var wrap = document.createElement('div');
      wrap.className = 'dc-code-wrap';
      pre.parentNode.insertBefore(wrap, pre);
      wrap.appendChild(pre);
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'aero-btn dc-copy-btn';
      btn.textContent = 'Copiar';
      btn.addEventListener('click', function () {
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(pre.textContent || '').then(function () {
            btn.textContent = 'Copiado';
            setTimeout(function () { btn.textContent = 'Copiar'; }, 1400);
          }).catch(function () {});
        }
      });
      wrap.appendChild(btn);
    });

    article.querySelectorAll('blockquote').forEach(function (bq) {
      if (/atenci[oó]n|aviso|cuidado|warning|peligro/i.test(bq.textContent || '')) {
        bq.classList.add('is-warn');
      }
    });

    // Poblar TOC derecho "En esta página".
    if (tocList) {
      tocList.innerHTML = '';
      var headings = article.querySelectorAll('h2, h3');
      if (headings.length === 0) {
        tocList.innerHTML = '<span style="font-size:.82rem;color:var(--text-muted)">Sin subsecciones</span>';
      } else {
        headings.forEach(function (h, i) {
          var hid = 'doc-sec-' + (i + 1);
          h.id = hid;
          var a = document.createElement('a');
          a.href = '#' + hid;
          a.textContent = h.textContent;
          if (h.tagName === 'H3') a.className = 'toc-sub';
          tocList.appendChild(a);
        });
      }
    }

    // Navegación inferior Anterior / Siguiente.
    if (docs.length > 1) {
      var pager = document.createElement('nav');
      pager.className = 'dc-pager';
      var prevDoc = docIdx > 0 ? docs[docIdx - 1] : null;
      var nextDoc = docIdx < docs.length - 1 ? docs[docIdx + 1] : null;
      if (prevDoc) {
        var bPrev = document.createElement('button');
        bPrev.type = 'button';
        bPrev.className = 'aero-btn';
        bPrev.textContent = '‹ ' + prevDoc.name;
        bPrev.addEventListener('click', function () { selectDoc(prevDoc.id); });
        pager.appendChild(bPrev);
      } else {
        pager.appendChild(document.createElement('span'));
      }
      if (nextDoc) {
        var bNext = document.createElement('button');
        bNext.type = 'button';
        bNext.className = 'aero-btn aero-btn-blue';
        bNext.textContent = 'Siguiente: ' + nextDoc.name + ' ›';
        bNext.addEventListener('click', function () { selectDoc(nextDoc.id); });
        pager.appendChild(bNext);
      }
      article.appendChild(pager);
    }
  }

  async function selectDoc(id) {
    var docIdx = docs.findIndex(function (d) { return d.id === id; });
    if (docIdx < 0) return;
    var doc = docs[docIdx];
    activeId = doc.id;
    renderSidebar();

    if (!doc.entry) {
      viewer.innerHTML = '<div class="sh-empty">Este documento no tiene archivo asociado.</div>';
      return;
    }

    var ext = (doc.extra && doc.extra.extension ? doc.extra.extension : '').toLowerCase();
    var type = doc.type || '';
    var safeUrl = Prompt2siteUtils.escapeHtml(doc.entry);
    var safeName = Prompt2siteUtils.escapeHtml(doc.name);
    var metaBits = [];
    if (doc.type) metaBits.push(doc.type.toUpperCase());
    if (doc.extra && doc.extra.size) metaBits.push(Prompt2siteUtils.formatBytes(doc.extra.size));
    if (doc.extra && doc.extra.modTime) metaBits.push(formatShortDate(doc.extra.modTime));
    var metaTag = metaBits.length ? ' <small class="dc-crumb-meta">(' + Prompt2siteUtils.escapeHtml(metaBits.join(' · ')) + ')</small>' : '';
    var crumb = '<div class="dc-breadcrumb">' +
      '<span>' + Prompt2siteUtils.escapeHtml(siteTitleText) + ' › ' + safeName + metaTag + '</span>' +
      '<a href="' + safeUrl + '" download class="aero-btn" style="padding:0.24rem 0.75rem;font-size:0.8rem">Descargar</a>' +
    '</div>';

    if (type === 'pdf' || ext === '.pdf') {
      viewer.innerHTML = '<article class="dc-article">' +
        crumb +
        '<h1>' + safeName + '</h1>' +
        '<iframe class="dc-pdf-frame" src="' + safeUrl + '" title="' + safeName + '"></iframe>' +
      '</article>';
      enhanceArticle(viewer.querySelector('.dc-article'), docIdx);
      return;
    }

    viewer.innerHTML = '<div class="dc-article"><p>Cargando ' + safeName + '...</p></div>';
    try {
      var res = await fetch(doc.entry);
      if (!res.ok) throw new Error('HTTP ' + res.status);
      var text = await res.text();

      if (type === 'markdown' || ext === '.md' || ext === '.markdown') {
        var html = Prompt2siteUtils.parseMarkdown(text);
        var hasH1 = /<h1[\s>]/i.test(html);
        viewer.innerHTML = '<article class="dc-article">' +
          crumb +
          (hasH1 ? '' : '<h1>' + safeName + '</h1>') +
          html +
        '</article>';
      } else {
        viewer.innerHTML = '<article class="dc-article">' +
          crumb +
          '<h1>' + safeName + '</h1>' +
          '<pre><code>' + Prompt2siteUtils.escapeHtml(text) + '</code></pre>' +
        '</article>';
      }
      enhanceArticle(viewer.querySelector('.dc-article'), docIdx);
    } catch (e) {
      viewer.innerHTML = '<div class="dc-article"><p>No se pudo cargar el documento (' +
        Prompt2siteUtils.escapeHtml(e.message) + '). <a href="' + safeUrl + '" download>Descargar archivo</a></p></div>';
    }
  }

  sidebarToggle.addEventListener('click', function () {
    sidebar.classList.toggle('open');
  });

  searchInput.addEventListener('input', function () {
    query = searchInput.value || '';
    highlightIdx = query.trim() ? 0 : -1;
    renderSidebar();
    if (query.trim() && window.innerWidth <= 920) {
      sidebar.classList.add('open');
    }
  });

  searchInput.addEventListener('keydown', function (ev) {
    var filtered = getFilteredDocs();
    if (ev.key === 'ArrowDown') {
      ev.preventDefault();
      if (filtered.length > 0) {
        highlightIdx = (highlightIdx + 1) % filtered.length;
        renderSidebar();
      }
    } else if (ev.key === 'ArrowUp') {
      ev.preventDefault();
      if (filtered.length > 0) {
        highlightIdx = (highlightIdx - 1 + filtered.length) % filtered.length;
        renderSidebar();
      }
    } else if (ev.key === 'Enter') {
      if (filtered.length > 0) {
        ev.preventDefault();
        var pick = highlightIdx >= 0 && highlightIdx < filtered.length ? filtered[highlightIdx] : filtered[0];
        selectDoc(pick.doc.id);
        sidebar.classList.remove('open');
      }
    } else if (ev.key === 'Escape') {
      searchInput.value = '';
      query = '';
      highlightIdx = -1;
      renderSidebar();
      searchInput.blur();
    }
  });

  document.addEventListener('keydown', function (ev) {
    if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'k') {
      ev.preventDefault();
      searchInput.focus();
      searchInput.select();
      return;
    }
    if (ev.key === '/' && !(ev.target && /INPUT|TEXTAREA|SELECT/.test(ev.target.tagName))) {
      ev.preventDefault();
      searchInput.focus();
    }
  });

  function loadSearchIndex() {
    return fetch('./search-index.json').then(function (r) {
      if (!r.ok) return null;
      return r.json();
    }).then(function (idx) {
      if (idx && Array.isArray(idx.entries)) {
        idx.entries.forEach(function (e) {
          if (e.id) searchEntries[e.id] = e;
          if (e.path) searchEntries[e.path] = e;
        });
        if (query.trim()) renderSidebar();
      }
    }).catch(function () {});
  }

  Prompt2siteUtils.loadContent().then(function (data) {
    if (data.title) siteTitleText = data.title;
    docs = Array.isArray(data.items) ? data.items : [];
    renderSidebar();
    loadSearchIndex();
    if (docs.length > 0) {
      selectDoc(docs[0].id);
    }
  }).catch(function (err) {
    viewer.innerHTML = '<div class="sh-empty">' + Prompt2siteUtils.escapeHtml(err.message) + '</div>';
  });
})();
