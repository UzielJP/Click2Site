(function () {
  'use strict';

  var docs = [];
  var activeId = null;
  var query = '';
  var siteTitleText = 'Inicio';

  var sidebar = document.getElementById('doc-sidebar');
  var sidebarToggle = document.getElementById('sidebar-toggle');
  var searchInput = document.getElementById('doc-search');
  var docList = document.getElementById('doc-list');
  var viewer = document.getElementById('doc-viewer');
  var tocList = document.getElementById('doc-toc');

  function getFilteredDocs() {
    var q = query.toLowerCase();
    return docs.filter(function (d) {
      return !q || (d.name && d.name.toLowerCase().indexOf(q) !== -1);
    });
  }

  function renderSidebar() {
    var filtered = getFilteredDocs();
    if (filtered.length === 0) {
      docList.innerHTML = '<div class="sh-empty">Sin documentos</div>';
      return;
    }

    docList.innerHTML = filtered.map(function (d) {
      var isActive = d.id === activeId ? ' active' : '';
      var ext = (d.extra && d.extra.extension) ? d.extra.extension : '';
      return '<button type="button" class="dc-nav-item' + isActive + '" data-id="' + Prompt2siteUtils.escapeHtml(d.id) + '">' +
        '<span>' + Prompt2siteUtils.escapeHtml(d.name) + '</span>' +
        '<small>' + Prompt2siteUtils.escapeHtml(ext) + '</small>' +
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
    var crumb = '<div class="dc-breadcrumb">' +
      '<span>' + Prompt2siteUtils.escapeHtml(siteTitleText) + ' › ' + safeName + '</span>' +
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
    renderSidebar();
  });

  Prompt2siteUtils.loadContent().then(function (data) {
    if (data.title) siteTitleText = data.title;
    docs = Array.isArray(data.items) ? data.items : [];
    renderSidebar();
    if (docs.length > 0) {
      selectDoc(docs[0].id);
    }
  }).catch(function (err) {
    viewer.innerHTML = '<div class="sh-empty">' + Prompt2siteUtils.escapeHtml(err.message) + '</div>';
  });
})();
