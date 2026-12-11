(function () {
  'use strict';

  var docs = [];
  var activeId = null;
  var query = '';

  var sidebar = document.getElementById('doc-sidebar');
  var sidebarToggle = document.getElementById('sidebar-toggle');
  var searchInput = document.getElementById('doc-search');
  var docList = document.getElementById('doc-list');
  var viewer = document.getElementById('doc-viewer');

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

  async function selectDoc(id) {
    var doc = docs.find(function (d) { return d.id === id; });
    if (!doc) return;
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

    var dlBar = '<div style="display:flex;justify-content:space-between;align-items:center;gap:12px;flex-wrap:wrap;margin-bottom:12px">' +
      '<h1 style="margin:0">' + safeName + '</h1>' +
      '<a href="' + safeUrl + '" download style="padding:6px 14px;border-radius:8px;border:1px solid var(--sh-border);text-decoration:none;font-size:.9rem">Descargar</a>' +
    '</div>';

    if (type === 'pdf' || ext === '.pdf') {
      viewer.innerHTML = '<div class="dc-article">' +
        dlBar +
        '<iframe class="dc-pdf-frame" src="' + safeUrl + '" title="' + safeName + '"></iframe>' +
      '</div>';
      return;
    }

    viewer.innerHTML = '<div class="dc-article"><p>Cargando ' + safeName + '...</p></div>';
    try {
      var res = await fetch(doc.entry);
      if (!res.ok) throw new Error('HTTP ' + res.status);
      var text = await res.text();

      if (type === 'markdown' || ext === '.md' || ext === '.markdown') {
        viewer.innerHTML = '<article class="dc-article">' +
          '<div style="display:flex;justify-content:flex-end;margin-bottom:8px"><a href="' + safeUrl + '" download style="padding:6px 14px;border-radius:8px;border:1px solid var(--sh-border);text-decoration:none;font-size:.88rem">Descargar</a></div>' +
          Prompt2siteUtils.parseMarkdown(text) + '</article>';
      } else {
        viewer.innerHTML = '<article class="dc-article">' +
          dlBar +
          '<pre>' + Prompt2siteUtils.escapeHtml(text) + '</pre>' +
        '</article>';
      }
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
    docs = Array.isArray(data.items) ? data.items : [];
    renderSidebar();
    if (docs.length > 0) {
      selectDoc(docs[0].id);
    }
  }).catch(function (err) {
    viewer.innerHTML = '<div class="sh-empty">' + Prompt2siteUtils.escapeHtml(err.message) + '</div>';
  });
})();
