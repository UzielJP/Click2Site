(function () {
  'use strict';

  var TYPE_ICONS = {
    comic: '📚',
    image: '🖼️',
    pdf: '📕',
    doc: '📄',
    markdown: '📝',
    audio: '🎵',
    video: '🎬',
    wasm: '🕹️',
    data: '📊',
    other: '📦'
  };

  var TYPE_LABELS = {
    all: 'Todos',
    comic: 'Cómics',
    image: 'Imágenes',
    pdf: 'PDF',
    doc: 'Documentos',
    markdown: 'Markdown',
    audio: 'Audio',
    video: 'Video',
    wasm: 'WASM',
    data: 'Datos',
    other: 'Otros'
  };

  var state = {
    items: [],
    query: '',
    activeType: 'all',
    view: 'grid',
    comic: null // { pages: [], index: 0, mode: 'single' | 'scroll', zoom: 100 }
  };

  var container = document.getElementById('items-container');
  var counterEl = document.getElementById('file-counter');
  var searchInput = document.getElementById('search-input');
  var filtersEl = document.getElementById('type-filters');
  var btnGrid = document.getElementById('view-grid');
  var btnList = document.getElementById('view-list');
  var modal = document.getElementById('preview-modal');
  var modalTitle = document.getElementById('preview-title');
  var modalBody = document.getElementById('preview-body');
  var modalDownload = document.getElementById('preview-download');

  var TEXT_PREVIEW_EXTS = ['.txt', '.json', '.csv', '.tsv', '.xml', '.yaml', '.yml', '.toml', '.sql', '.log', '.ini', '.cfg'];

  function isTextPreviewable(item) {
    var ext = ((item && item.extra && item.extra.extension) || '').toLowerCase();
    return TEXT_PREVIEW_EXTS.indexOf(ext) !== -1;
  }

  function canPreview(item) {
    var t = (item && item.type) || 'other';
    if (t === 'comic') return true;
    return ['image', 'pdf', 'audio', 'video', 'markdown', 'doc', 'data'].indexOf(t) !== -1;
  }

  function renderFilters() {
    var types = ['all'];
    state.items.forEach(function (it) {
      var t = it.type || 'other';
      if (types.indexOf(t) === -1) types.push(t);
    });

    filtersEl.innerHTML = types.map(function (t) {
      var active = state.activeType === t ? ' active' : '';
      var label = TYPE_LABELS[t] || t;
      return '<button type="button" class="fg-filter-btn' + active + '" data-type="' +
        Prompt2siteUtils.escapeHtml(t) + '">' + Prompt2siteUtils.escapeHtml(label) + '</button>';
    }).join('');
  }

  function renderItems() {
    var q = state.query.toLowerCase();
    var filtered = state.items.filter(function (it) {
      var t = it.type || 'other';
      var matchType = state.activeType === 'all' || t === state.activeType;
      var matchQuery = !q || (it.name && it.name.toLowerCase().indexOf(q) !== -1) ||
        (it.description && it.description.toLowerCase().indexOf(q) !== -1);
      return matchType && matchQuery;
    });

    counterEl.textContent = filtered.length + (filtered.length === 1 ? ' archivo' : ' archivos');
    container.className = state.view === 'list' ? 'fg-list' : 'fg-grid';

    if (filtered.length === 0) {
      container.innerHTML = '<div class="sh-empty">No se encontraron archivos que coincidan con el filtro.</div>';
      return;
    }

    container.innerHTML = filtered.map(function (it, idx) {
      var t = it.type || 'other';
      var icon = TYPE_ICONS[t] || TYPE_ICONS.other;
      var size = it.extra && it.extra.size ? Prompt2siteUtils.formatBytes(it.extra.size) : '';
      var ext = it.extra && it.extra.extension ? it.extra.extension : '';
      var pageCount = it.extra && it.extra.pageCount ? it.extra.pageCount : 0;
      var metaParts = [TYPE_LABELS[t] || t];
      if (pageCount > 0) metaParts.push(pageCount + ' págs.');
      if (ext) metaParts.push(ext);
      if (size) metaParts.push(size);

      var thumbSrc = it.thumb || (t === 'image' ? it.entry : '');
      var thumbHtml = thumbSrc
        ? '<img src="' + Prompt2siteUtils.escapeHtml(thumbSrc) + '" alt="' + Prompt2siteUtils.escapeHtml(it.name) + '" loading="lazy">'
        : '<span>' + icon + '</span>';

      var btnLabel = (t === 'comic' || t === 'pdf' || t === 'markdown' || t === 'doc') ? 'Leer / Vista previa' : 'Vista previa';
      var previewBtn = canPreview(it) && it.entry
        ? '<button type="button" class="fg-btn" data-preview="' + idx + '">' + btnLabel + '</button>'
        : '';

      var downloadBtn = it.entry
        ? '<a class="fg-btn fg-btn-primary" href="' + Prompt2siteUtils.escapeHtml(it.entry) + '" download>Descargar</a>'
        : '';

      return '<article class="fg-card">' +
        '<div class="fg-thumb">' + thumbHtml + '</div>' +
        '<div class="fg-info">' +
          '<div class="fg-name" title="' + Prompt2siteUtils.escapeHtml(it.name) + '">' + Prompt2siteUtils.escapeHtml(it.name) + '</div>' +
          '<div class="fg-meta">' + Prompt2siteUtils.escapeHtml(metaParts.join(' · ')) + '</div>' +
          (it.description ? '<div class="fg-meta">' + Prompt2siteUtils.escapeHtml(it.description) + '</div>' : '') +
        '</div>' +
        '<div class="fg-actions">' + previewBtn + downloadBtn + '</div>' +
      '</article>';
    }).join('');

    container.querySelectorAll('[data-preview]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        var idx = Number(btn.getAttribute('data-preview'));
        openPreview(filtered[idx]);
      });
    });
  }

  function renderComicReader() {
    var c = state.comic;
    if (!c || !c.pages || c.pages.length === 0) return;

    var total = c.pages.length;
    var cur = Math.max(0, Math.min(c.index, total - 1));
    c.index = cur;

    var toolbar =
      '<div class="fg-comic-bar">' +
        '<div class="fg-comic-nav">' +
          '<button type="button" class="fg-btn" id="comic-prev"' + (cur === 0 || c.mode === 'scroll' ? ' disabled' : '') + '>← Anterior</button>' +
          '<span class="fg-comic-counter">Página ' + (cur + 1) + ' / ' + total + '</span>' +
          '<button type="button" class="fg-btn" id="comic-next"' + (cur >= total - 1 || c.mode === 'scroll' ? ' disabled' : '') + '>Siguiente →</button>' +
        '</div>' +
        '<div class="fg-comic-tools">' +
          '<button type="button" class="fg-btn' + (c.mode === 'single' ? ' fg-btn-primary' : '') + '" id="comic-mode-single">Página</button>' +
          '<button type="button" class="fg-btn' + (c.mode === 'scroll' ? ' fg-btn-primary' : '') + '" id="comic-mode-scroll">Cascada</button>' +
          '<button type="button" class="fg-btn" id="comic-zoom-out">−</button>' +
          '<span class="fg-comic-zoom">' + c.zoom + '%</span>' +
          '<button type="button" class="fg-btn" id="comic-zoom-in">+</button>' +
        '</div>' +
      '</div>';

    var stage = '';
    if (c.mode === 'scroll') {
      stage = '<div class="fg-comic-scroll">' +
        c.pages.map(function (src, i) {
          return '<figure class="fg-comic-fig"><img src="' + Prompt2siteUtils.escapeHtml(src) + '" alt="Página ' + (i + 1) + '" loading="lazy" style="width:' + c.zoom + '%"><figcaption>Página ' + (i + 1) + ' de ' + total + '</figcaption></figure>';
        }).join('') +
      '</div>';
    } else {
      stage =
        '<div class="fg-comic-stage" id="comic-stage">' +
          '<img class="fg-comic-page" src="' + Prompt2siteUtils.escapeHtml(c.pages[cur]) + '" alt="Página ' + (cur + 1) + '" style="max-width:' + c.zoom + '%">' +
        '</div>' +
        '<div class="fg-comic-slider-row">' +
          '<input type="range" id="comic-slider" min="1" max="' + total + '" value="' + (cur + 1) + '" aria-label="Ir a página">' +
        '</div>';
    }

    modalBody.innerHTML = toolbar + stage;

    var prevBtn = document.getElementById('comic-prev');
    var nextBtn = document.getElementById('comic-next');
    if (prevBtn) prevBtn.addEventListener('click', function () { if (c.index > 0) { c.index--; renderComicReader(); } });
    if (nextBtn) nextBtn.addEventListener('click', function () { if (c.index < total - 1) { c.index++; renderComicReader(); } });

    document.getElementById('comic-mode-single').addEventListener('click', function () { c.mode = 'single'; renderComicReader(); });
    document.getElementById('comic-mode-scroll').addEventListener('click', function () { c.mode = 'scroll'; renderComicReader(); });
    document.getElementById('comic-zoom-out').addEventListener('click', function () { c.zoom = Math.max(50, c.zoom - 15); renderComicReader(); });
    document.getElementById('comic-zoom-in').addEventListener('click', function () { c.zoom = Math.min(180, c.zoom + 15); renderComicReader(); });

    var slider = document.getElementById('comic-slider');
    if (slider) {
      slider.addEventListener('input', function () {
        c.index = Math.max(0, Math.min(total - 1, Number(slider.value) - 1));
        renderComicReader();
      });
    }
    var stageEl = document.getElementById('comic-stage');
    if (stageEl) {
      stageEl.addEventListener('click', function (ev) {
        var rect = stageEl.getBoundingClientRect();
        if (ev.clientX < rect.left + rect.width * 0.35) {
          if (c.index > 0) { c.index--; renderComicReader(); }
        } else if (c.index < total - 1) {
          c.index++; renderComicReader();
        }
      });
    }
  }

  async function openPreview(item) {
    if (!item || !item.entry) return;
    state.comic = null;
    modalTitle.textContent = item.name || 'Vista previa';
    modalDownload.href = item.entry;
    modalBody.innerHTML = '<p>Cargando vista previa...</p>';
    modal.hidden = false;

    var url = Prompt2siteUtils.escapeHtml(item.entry);
    var t = item.type || 'other';

    if (t === 'comic') {
      var pages = item.extra && Array.isArray(item.extra.pages) ? item.extra.pages : [];
      if (pages.length > 0) {
        state.comic = { pages: pages, index: 0, mode: 'single', zoom: 100 };
        renderComicReader();
      } else {
        modalBody.innerHTML =
          '<div class="sh-empty">' +
            '<p><strong>Este cómic (' + Prompt2siteUtils.escapeHtml((item.extra && item.extra.extension) || '.cbr') + ') está listo para descargar.</strong></p>' +
            '<p>No pudimos extraer páginas de imagen automáticamente en este equipo, pero podés descargarlo completo con el botón superior.</p>' +
          '</div>';
      }
    } else if (t === 'image') {
      modalBody.innerHTML = '<img src="' + url + '" alt="' + Prompt2siteUtils.escapeHtml(item.name) + '">';
    } else if (t === 'pdf') {
      modalBody.innerHTML = '<iframe src="' + url + '" title="' + Prompt2siteUtils.escapeHtml(item.name) + '"></iframe>';
    } else if (t === 'audio') {
      modalBody.innerHTML = '<audio controls autoplay src="' + url + '"></audio>';
    } else if (t === 'video') {
      modalBody.innerHTML = '<video controls autoplay src="' + url + '"></video>';
    } else if (t === 'markdown') {
      try {
        var res = await fetch(item.entry);
        var text = await res.text();
        modalBody.innerHTML = '<div class="fg-markdown">' + Prompt2siteUtils.parseMarkdown(text) + '</div>';
      } catch (e) {
        modalBody.innerHTML = '<p>No se pudo cargar el documento.</p>';
      }
    } else if (isTextPreviewable(item)) {
      try {
        var resTxt = await fetch(item.entry);
        var raw = await resTxt.text();
        modalBody.innerHTML = '<pre class="fg-markdown"><code>' + Prompt2siteUtils.escapeHtml(raw) + '</code></pre>';
      } catch (e) {
        modalBody.innerHTML = '<p>No se pudo previsualizar este archivo. Usá el botón Descargar.</p>';
      }
    } else {
      var extLabel = ((item.extra && item.extra.extension) || '').toUpperCase() || 'ARCHIVO';
      var sizeLabel = (item.extra && item.extra.size) ? Prompt2siteUtils.formatBytes(item.extra.size) : '';
      modalBody.innerHTML =
        '<div class="sh-empty">' +
          '<p style="font-size:2.4rem;margin:0 0 8px">' + (TYPE_ICONS[t] || TYPE_ICONS.other) + '</p>' +
          '<p><strong>' + Prompt2siteUtils.escapeHtml(item.name) + '</strong></p>' +
          '<p>Formato ' + Prompt2siteUtils.escapeHtml(extLabel) + (sizeLabel ? ' · ' + Prompt2siteUtils.escapeHtml(sizeLabel) : '') + '. El navegador no renderiza este formato directamente, pero podés descargarlo completo.</p>' +
          '<p style="margin-top:14px"><a class="fg-btn fg-btn-primary" href="' + url + '" download>Descargar archivo completo</a></p>' +
        '</div>';
    }
  }

  function closePreview() {
    modal.hidden = true;
    state.comic = null;
    modalBody.innerHTML = '';
  }

  document.getElementById('preview-close').addEventListener('click', closePreview);
  document.getElementById('preview-backdrop').addEventListener('click', closePreview);
  document.addEventListener('keydown', function (e) {
    if (modal.hidden) return;
    if (e.key === 'Escape') { closePreview(); return; }
    if (state.comic && state.comic.mode === 'single') {
      if (e.key === 'ArrowRight' && state.comic.index < state.comic.pages.length - 1) {
        state.comic.index++;
        renderComicReader();
      } else if (e.key === 'ArrowLeft' && state.comic.index > 0) {
        state.comic.index--;
        renderComicReader();
      }
    }
  });

  searchInput.addEventListener('input', function () {
    state.query = searchInput.value || '';
    renderItems();
  });

  filtersEl.addEventListener('click', function (e) {
    var btn = e.target.closest('[data-type]');
    if (!btn) return;
    state.activeType = btn.getAttribute('data-type');
    renderFilters();
    renderItems();
  });

  btnGrid.addEventListener('click', function () {
    state.view = 'grid';
    btnGrid.classList.add('active');
    btnGrid.setAttribute('aria-pressed', 'true');
    btnList.classList.remove('active');
    btnList.setAttribute('aria-pressed', 'false');
    renderItems();
  });

  btnList.addEventListener('click', function () {
    state.view = 'list';
    btnList.classList.add('active');
    btnList.setAttribute('aria-pressed', 'true');
    btnGrid.classList.remove('active');
    btnGrid.setAttribute('aria-pressed', 'false');
    renderItems();
  });

  Prompt2siteUtils.loadContent().then(function (data) {
    state.items = Array.isArray(data.items) ? data.items : [];
    renderFilters();
    renderItems();
  }).catch(function (err) {
    container.innerHTML = '<div class="sh-empty">' + Prompt2siteUtils.escapeHtml(err.message) + '</div>';
  });
})();
