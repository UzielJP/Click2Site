(function () {
  'use strict';

  var TYPE_LABELS = {
    all: 'Todo',
    image: 'Imágenes',
    audio: 'Audio',
    video: 'Video',
    pdf: 'PDF',
    doc: 'Documentos',
    markdown: 'Documentos',
    comic: 'Cómics',
    wasm: 'WASM',
    data: 'Datos',
    other: 'Otros'
  };

  var state = {
    items: [],
    filtered: [],
    searchEntries: {},
    query: '',
    activeType: 'all',
    sortBy: 'name',
    view: 'grid',
    selectedItem: null,
    comic: null // { pages: [], index: 0, mode: 'single' | 'scroll', zoom: 100 }
  };

  var container = document.getElementById('items-container');
  var counterEl = document.getElementById('file-counter');
  var searchInput = document.getElementById('search-input');
  var sortSelect = document.getElementById('sort-select');
  var filtersEl = document.getElementById('type-filters');
  var btnGrid = document.getElementById('view-grid');
  var btnList = document.getElementById('view-list');

  var inspectorTitle = document.getElementById('inspector-title');
  var inspectorBody = document.getElementById('inspector-body');
  var inspectorFooter = document.getElementById('inspector-footer');
  var inspectorDownload = document.getElementById('inspector-download');
  var inspectorExpand = document.getElementById('inspector-expand');

  var modal = document.getElementById('preview-modal');
  var modalTitle = document.getElementById('preview-title');
  var modalBody = document.getElementById('preview-body');
  var modalDownload = document.getElementById('preview-download');

  var TEXT_PREVIEW_EXTS = ['.txt', '.json', '.csv', '.tsv', '.xml', '.yaml', '.yml', '.toml', '.sql', '.log', '.ini', '.cfg'];

  function categoryKey(item) {
    var t = (item && item.type) || 'other';
    if (t === 'markdown' || t === 'pdf' || t === 'doc') return 'doc';
    return t;
  }

  function isTextPreviewable(item) {
    var ext = ((item && item.extra && item.extra.extension) || '').toLowerCase();
    return TEXT_PREVIEW_EXTS.indexOf(ext) !== -1;
  }

  function extBadge(item) {
    var ext = ((item && item.extra && item.extra.extension) || '').replace(/^\./, '').toUpperCase();
    if (ext) return ext.slice(0, 5);
    var t = (item && item.type) || 'other';
    return t.toUpperCase().slice(0, 4);
  }

  function renderFilters() {
    var counts = { all: state.items.length };
    var order = ['all'];
    state.items.forEach(function (it) {
      var cat = categoryKey(it);
      if (!counts[cat]) {
        counts[cat] = 0;
        order.push(cat);
      }
      counts[cat]++;
    });

    filtersEl.innerHTML = order.map(function (cat) {
      var active = state.activeType === cat ? ' active' : '';
      var label = TYPE_LABELS[cat] || cat;
      return '<button type="button" class="fg-filter-btn' + active + '" data-type="' +
        Prompt2siteUtils.escapeHtml(cat) + '">' +
        '<span>' + Prompt2siteUtils.escapeHtml(label) + ' (' + counts[cat] + ')</span>' +
      '</button>';
    }).join('');
  }

  function formatShortDate(iso) {
    if (!iso || typeof iso !== 'string') return '';
    return iso.slice(0, 10);
  }

  function makeSnippet(text, q) {
    if (!text || !q) return '';
    var low = text.toLowerCase();
    var pos = low.indexOf(q);
    if (pos === -1) return '';
    var start = Math.max(0, pos - 30);
    var end = Math.min(text.length, pos + q.length + 55);
    var snip = text.slice(start, end).trim();
    if (start > 0) snip = '…' + snip;
    if (end < text.length) snip = snip + '…';
    return snip;
  }

  function renderItems() {
    var q = state.query.trim().toLowerCase();
    var snippets = {};
    state.filtered = state.items.filter(function (it) {
      var cat = categoryKey(it);
      var matchType = state.activeType === 'all' || cat === state.activeType;
      if (!matchType) return false;
      if (!q) return true;
      var idx = state.searchEntries[it.id] || state.searchEntries[it.entry] || null;
      var matchName = (it.name && it.name.toLowerCase().indexOf(q) !== -1) ||
        (it.entry && it.entry.toLowerCase().indexOf(q) !== -1) ||
        (it.description && it.description.toLowerCase().indexOf(q) !== -1);
      var text = idx && idx.text ? idx.text : '';
      var matchText = text && text.toLowerCase().indexOf(q) !== -1;
      if (matchText) {
        snippets[it.entry] = makeSnippet(text, q);
      }
      return matchName || matchText;
    });

    state.filtered.sort(function (a, b) {
      if (state.sortBy === 'size') {
        var sa = (a.extra && a.extra.size) || 0;
        var sb = (b.extra && b.extra.size) || 0;
        return sb - sa;
      }
      if (state.sortBy === 'date') {
        var da = (a.extra && a.extra.modTime) || '';
        var db = (b.extra && b.extra.modTime) || '';
        return db.localeCompare(da);
      }
      if (state.sortBy === 'type') {
        var ta = (a.type || 'other').localeCompare(b.type || 'other');
        if (ta !== 0) return ta;
      }
      return (a.name || '').localeCompare(b.name || '');
    });

    counterEl.textContent = String(state.filtered.length);
    container.className = state.view === 'list' ? 'fg-list' : 'fg-grid';

    if (state.filtered.length === 0) {
      container.innerHTML = '<div class="sh-empty">No se encontraron archivos que coincidan con el filtro.</div>';
      return;
    }

    container.innerHTML = state.filtered.map(function (it, idx) {
      var t = it.type || 'other';
      var isSel = state.selectedItem && state.selectedItem.entry === it.entry;
      var size = it.extra && it.extra.size ? Prompt2siteUtils.formatBytes(it.extra.size) : '';
      var dateStr = formatShortDate(it.extra && it.extra.modTime);
      var pageCount = it.extra && it.extra.pageCount ? it.extra.pageCount : 0;
      var metaBits = [];
      if (pageCount > 0) metaBits.push(pageCount + ' págs.');
      else if (size) metaBits.push(size);
      if (dateStr) metaBits.push(dateStr);
      var subMeta = metaBits.join(' · ');
      var snip = snippets[it.entry] || '';
      var thumbSrc = it.thumb || (t === 'image' ? it.entry : '');
      var tileInner = thumbSrc
        ? '<img src="' + Prompt2siteUtils.escapeHtml(thumbSrc) + '" alt="' + Prompt2siteUtils.escapeHtml(it.name) + '" loading="lazy">'
        : '<span>' + Prompt2siteUtils.escapeHtml(extBadge(it)) + '</span>';

      return '<article class="fg-card' + (isSel ? ' selected' : '') + '" data-index="' + idx + '" tabindex="0">' +
        '<div class="fg-tile fg-tile-' + Prompt2siteUtils.escapeHtml(t) + '">' + tileInner + '</div>' +
        '<div class="fg-info">' +
          '<div class="fg-name" title="' + Prompt2siteUtils.escapeHtml(it.name) + '">' + Prompt2siteUtils.escapeHtml(it.name) + '</div>' +
          (subMeta ? '<div class="fg-meta">' + Prompt2siteUtils.escapeHtml(subMeta) + '</div>' : '') +
          (snip ? '<div class="fg-snippet">' + Prompt2siteUtils.escapeHtml(snip) + '</div>' : '') +
        '</div>' +
      '</article>';
    }).join('');

    container.querySelectorAll('[data-index]').forEach(function (card) {
      card.addEventListener('click', function () {
        var idx = Number(card.getAttribute('data-index'));
        selectItem(state.filtered[idx]);
      });
      card.addEventListener('dblclick', function () {
        var idx = Number(card.getAttribute('data-index'));
        openModalPreview(state.filtered[idx]);
      });
      card.addEventListener('keydown', function (ev) {
        if (ev.key === 'Enter' || ev.key === ' ') {
          ev.preventDefault();
          var idx = Number(card.getAttribute('data-index'));
          selectItem(state.filtered[idx]);
        }
      });
    });
  }

  function renderInlineComic() {
    var c = state.comic;
    if (!c || !c.pages || c.pages.length === 0) return;
    var total = c.pages.length;
    var cur = Math.max(0, Math.min(c.index, total - 1));
    c.index = cur;

    var stageHtml = '';
    if (c.mode === 'scroll') {
      stageHtml = '<div class="fg-preview-frame"><div class="fg-comic-scroll-inline">' +
        c.pages.map(function (src, i) {
          return '<img src="' + Prompt2siteUtils.escapeHtml(src) + '" alt="Página ' + (i + 1) + '" loading="lazy" style="width:' + c.zoom + '%">';
        }).join('') +
      '</div></div>';
    } else {
      stageHtml = '<div class="fg-preview-frame" id="inline-comic-stage" style="cursor:pointer">' +
        '<img src="' + Prompt2siteUtils.escapeHtml(c.pages[cur]) + '" alt="Página ' + (cur + 1) + '" style="max-width:' + c.zoom + '%">' +
      '</div>';
    }

    var navHtml =
      '<div class="fg-comic-inline-nav">' +
        '<button type="button" class="fg-round-nav" id="in-comic-prev"' + (cur === 0 || c.mode === 'scroll' ? ' disabled' : '') + ' aria-label="Página anterior">‹</button>' +
        '<span class="fg-comic-counter">Página ' + (cur + 1) + ' de ' + total + '</span>' +
        '<button type="button" class="fg-round-nav" id="in-comic-next"' + (cur >= total - 1 || c.mode === 'scroll' ? ' disabled' : '') + ' aria-label="Página siguiente">›</button>' +
      '</div>' +
      '<div class="fg-comic-mode-row">' +
        '<span class="fg-pill-group">Zoom ' + c.zoom + ' %' +
          '<button type="button" class="fg-mini-pill" id="in-zoom-out">−</button>' +
          '<button type="button" class="fg-mini-pill" id="in-zoom-in">+</button>' +
        '</span>' +
        '<span class="fg-pill-group">Modo:' +
          '<button type="button" class="fg-mini-pill' + (c.mode === 'single' ? ' active' : '') + '" id="in-mode-single">Página</button>' +
          '<button type="button" class="fg-mini-pill' + (c.mode === 'scroll' ? ' active' : '') + '" id="in-mode-scroll">Cascada</button>' +
        '</span>' +
      '</div>';

    inspectorBody.innerHTML = stageHtml + navHtml;

    var pBtn = document.getElementById('in-comic-prev');
    var nBtn = document.getElementById('in-comic-next');
    if (pBtn) pBtn.addEventListener('click', function () { if (c.index > 0) { c.index--; renderInlineComic(); } });
    if (nBtn) nBtn.addEventListener('click', function () { if (c.index < total - 1) { c.index++; renderInlineComic(); } });
    document.getElementById('in-mode-single').addEventListener('click', function () { c.mode = 'single'; renderInlineComic(); });
    document.getElementById('in-mode-scroll').addEventListener('click', function () { c.mode = 'scroll'; renderInlineComic(); });
    document.getElementById('in-zoom-out').addEventListener('click', function () { c.zoom = Math.max(50, c.zoom - 15); renderInlineComic(); });
    document.getElementById('in-zoom-in').addEventListener('click', function () { c.zoom = Math.min(180, c.zoom + 15); renderInlineComic(); });

    var st = document.getElementById('inline-comic-stage');
    if (st) {
      st.addEventListener('click', function (ev) {
        var r = st.getBoundingClientRect();
        if (ev.clientX < r.left + r.width * 0.35) {
          if (c.index > 0) { c.index--; renderInlineComic(); }
        } else if (c.index < total - 1) {
          c.index++; renderInlineComic();
        }
      });
    }
  }

  async function selectItem(item) {
    if (!item) return;
    state.selectedItem = item;
    state.comic = null;
    renderItems();

    inspectorTitle.textContent = item.name || 'Archivo';
    inspectorFooter.hidden = !item.entry;
    inspectorExpand.hidden = !item.entry;
    if (item.entry) inspectorDownload.href = item.entry;

    var url = Prompt2siteUtils.escapeHtml(item.entry || '');
    var t = item.type || 'other';
    var sizeLabel = item.extra && item.extra.size ? Prompt2siteUtils.formatBytes(item.extra.size) : '';
    var extLabel = extBadge(item);

    if (t === 'comic') {
      var pages = item.extra && Array.isArray(item.extra.pages) ? item.extra.pages : [];
      if (pages.length > 0) {
        state.comic = { pages: pages, index: 0, mode: 'single', zoom: 100 };
        renderInlineComic();
        return;
      }
      inspectorBody.innerHTML =
        '<div class="fg-preview-frame"><div class="fg-inspector-empty">' +
          '<strong>' + Prompt2siteUtils.escapeHtml(extLabel) + ' listo para descargar</strong><br>' +
          (sizeLabel ? Prompt2siteUtils.escapeHtml(sizeLabel) : '') +
        '</div></div>';
      return;
    }
    if (t === 'image') {
      inspectorBody.innerHTML = '<div class="fg-preview-frame"><img src="' + url + '" alt="' + Prompt2siteUtils.escapeHtml(item.name) + '"></div>';
      return;
    }
    if (t === 'pdf') {
      inspectorBody.innerHTML = '<div class="fg-preview-frame"><iframe src="' + url + '" title="' + Prompt2siteUtils.escapeHtml(item.name) + '"></iframe></div>';
      return;
    }
    if (t === 'audio') {
      inspectorBody.innerHTML = '<div class="fg-preview-frame"><audio controls src="' + url + '"></audio></div>';
      return;
    }
    if (t === 'video') {
      inspectorBody.innerHTML = '<div class="fg-preview-frame"><video controls src="' + url + '"></video></div>';
      return;
    }
    if (t === 'markdown') {
      inspectorBody.innerHTML = '<div class="fg-preview-frame"><div class="fg-inspector-empty">Cargando...</div></div>';
      try {
        var res = await fetch(item.entry);
        var txt = await res.text();
        inspectorBody.innerHTML = '<div class="fg-preview-frame" style="align-items:flex-start"><div class="fg-markdown">' + Prompt2siteUtils.parseMarkdown(txt) + '</div></div>';
      } catch (_) {
        inspectorBody.innerHTML = '<div class="fg-preview-frame"><div class="fg-inspector-empty">No se pudo cargar el documento.</div></div>';
      }
      return;
    }
    if (isTextPreviewable(item)) {
      inspectorBody.innerHTML = '<div class="fg-preview-frame"><div class="fg-inspector-empty">Cargando...</div></div>';
      try {
        var rTxt = await fetch(item.entry);
        var raw = await rTxt.text();
        inspectorBody.innerHTML = '<div class="fg-preview-frame" style="align-items:flex-start"><pre class="fg-markdown"><code>' + Prompt2siteUtils.escapeHtml(raw.slice(0, 12000)) + '</code></pre></div>';
      } catch (_) {
        inspectorBody.innerHTML = '<div class="fg-preview-frame"><div class="fg-inspector-empty">Usá Descargar para abrir este archivo.</div></div>';
      }
      return;
    }

    inspectorBody.innerHTML =
      '<div class="fg-preview-frame"><div class="fg-inspector-empty">' +
        '<div class="fg-tile fg-tile-' + Prompt2siteUtils.escapeHtml(t) + '" style="margin:0 auto 0.8rem">' + Prompt2siteUtils.escapeHtml(extLabel) + '</div>' +
        '<strong>' + Prompt2siteUtils.escapeHtml(item.name) + '</strong><br>' +
        '<span>' + Prompt2siteUtils.escapeHtml(extLabel + (sizeLabel ? ' · ' + sizeLabel : '')) + '</span>' +
      '</div></div>';
  }

  function renderModalComic() {
    var c = state.comic;
    if (!c || !c.pages || c.pages.length === 0) return;
    var total = c.pages.length;
    var cur = Math.max(0, Math.min(c.index, total - 1));
    c.index = cur;

    var toolbar =
      '<div class="fg-comic-bar">' +
        '<div class="fg-comic-nav">' +
          '<button type="button" class="aero-btn" id="comic-prev"' + (cur === 0 || c.mode === 'scroll' ? ' disabled' : '') + '>‹ Anterior</button>' +
          '<span class="fg-comic-counter">Página ' + (cur + 1) + ' de ' + total + '</span>' +
          '<button type="button" class="aero-btn" id="comic-next"' + (cur >= total - 1 || c.mode === 'scroll' ? ' disabled' : '') + '>Siguiente ›</button>' +
        '</div>' +
        '<div class="fg-comic-tools">' +
          '<button type="button" class="aero-btn' + (c.mode === 'single' ? ' aero-btn-blue' : '') + '" id="comic-mode-single">Página</button>' +
          '<button type="button" class="aero-btn' + (c.mode === 'scroll' ? ' aero-btn-blue' : '') + '" id="comic-mode-scroll">Cascada</button>' +
          '<button type="button" class="aero-btn" id="comic-zoom-out">−</button>' +
          '<span class="fg-comic-zoom">' + c.zoom + '%</span>' +
          '<button type="button" class="aero-btn" id="comic-zoom-in">+</button>' +
        '</div>' +
      '</div>';

    var stage = c.mode === 'scroll'
      ? '<div class="fg-comic-scroll">' +
          c.pages.map(function (src, i) {
            return '<figure class="fg-comic-fig"><img src="' + Prompt2siteUtils.escapeHtml(src) + '" alt="Página ' + (i + 1) + '" loading="lazy" style="width:' + c.zoom + '%"><figcaption>Página ' + (i + 1) + ' de ' + total + '</figcaption></figure>';
          }).join('') +
        '</div>'
      : '<div class="fg-comic-stage" id="comic-stage">' +
          '<img class="fg-comic-page" src="' + Prompt2siteUtils.escapeHtml(c.pages[cur]) + '" alt="Página ' + (cur + 1) + '" style="max-width:' + c.zoom + '%">' +
        '</div>' +
        '<div class="fg-comic-slider-row">' +
          '<input type="range" id="comic-slider" min="1" max="' + total + '" value="' + (cur + 1) + '" aria-label="Ir a página">' +
        '</div>';

    modalBody.innerHTML = toolbar + stage;

    var prevBtn = document.getElementById('comic-prev');
    var nextBtn = document.getElementById('comic-next');
    if (prevBtn) prevBtn.addEventListener('click', function () { if (c.index > 0) { c.index--; renderModalComic(); renderInlineComic(); } });
    if (nextBtn) nextBtn.addEventListener('click', function () { if (c.index < total - 1) { c.index++; renderModalComic(); renderInlineComic(); } });
    document.getElementById('comic-mode-single').addEventListener('click', function () { c.mode = 'single'; renderModalComic(); renderInlineComic(); });
    document.getElementById('comic-mode-scroll').addEventListener('click', function () { c.mode = 'scroll'; renderModalComic(); renderInlineComic(); });
    document.getElementById('comic-zoom-out').addEventListener('click', function () { c.zoom = Math.max(50, c.zoom - 15); renderModalComic(); renderInlineComic(); });
    document.getElementById('comic-zoom-in').addEventListener('click', function () { c.zoom = Math.min(180, c.zoom + 15); renderModalComic(); renderInlineComic(); });

    var slider = document.getElementById('comic-slider');
    if (slider) {
      slider.addEventListener('input', function () {
        c.index = Math.max(0, Math.min(total - 1, Number(slider.value) - 1));
        renderModalComic();
        renderInlineComic();
      });
    }
    var stageEl = document.getElementById('comic-stage');
    if (stageEl) {
      stageEl.addEventListener('click', function (ev) {
        var rect = stageEl.getBoundingClientRect();
        if (ev.clientX < rect.left + rect.width * 0.35) {
          if (c.index > 0) { c.index--; renderModalComic(); renderInlineComic(); }
        } else if (c.index < total - 1) {
          c.index++; renderModalComic(); renderInlineComic();
        }
      });
    }
  }

  async function openModalPreview(item) {
    if (!item || !item.entry) return;
    modalTitle.textContent = item.name || 'Vista previa';
    modalDownload.href = item.entry;
    modalBody.innerHTML = '<p>Cargando vista previa...</p>';
    modal.hidden = false;

    var url = Prompt2siteUtils.escapeHtml(item.entry);
    var t = item.type || 'other';

    if (t === 'comic') {
      var pages = item.extra && Array.isArray(item.extra.pages) ? item.extra.pages : [];
      if (pages.length > 0) {
        if (!state.comic || state.comic.pages !== pages) {
          state.comic = { pages: pages, index: 0, mode: 'single', zoom: 100 };
        }
        renderModalComic();
      } else {
        modalBody.innerHTML = '<div class="sh-empty">Este cómic está listo para descargar con el botón superior.</div>';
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
        modalBody.innerHTML = '<div class="fg-markdown">' + Prompt2siteUtils.parseMarkdown(await res.text()) + '</div>';
      } catch (_) {
        modalBody.innerHTML = '<p>No se pudo cargar el documento.</p>';
      }
    } else if (isTextPreviewable(item)) {
      try {
        var rTxt = await fetch(item.entry);
        modalBody.innerHTML = '<pre class="fg-markdown"><code>' + Prompt2siteUtils.escapeHtml(await rTxt.text()) + '</code></pre>';
      } catch (_) {
        modalBody.innerHTML = '<p>No se pudo previsualizar este archivo.</p>';
      }
    } else {
      modalBody.innerHTML = '<div class="sh-empty"><p><strong>' + Prompt2siteUtils.escapeHtml(item.name) + '</strong></p><p>Usá el botón Descargar para abrirlo en tu computadora.</p></div>';
    }
  }

  function closeModal() {
    modal.hidden = true;
    modalBody.innerHTML = '';
  }

  inspectorExpand.addEventListener('click', function () {
    if (state.selectedItem) openModalPreview(state.selectedItem);
  });
  document.getElementById('preview-close').addEventListener('click', closeModal);
  document.getElementById('preview-backdrop').addEventListener('click', closeModal);

  document.addEventListener('keydown', function (e) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      searchInput.focus();
      searchInput.select();
      return;
    }
    if (e.key === '/' && !(e.target && /INPUT|TEXTAREA|SELECT/.test(e.target.tagName))) {
      e.preventDefault();
      searchInput.focus();
      return;
    }
    if (e.target && /INPUT|TEXTAREA|SELECT/.test(e.target.tagName)) return;
    if (!modal.hidden && e.key === 'Escape') { closeModal(); return; }
    if (state.comic && state.comic.mode === 'single') {
      if (e.key === 'ArrowRight' && state.comic.index < state.comic.pages.length - 1) {
        state.comic.index++;
        if (!modal.hidden) renderModalComic();
        renderInlineComic();
      } else if (e.key === 'ArrowLeft' && state.comic.index > 0) {
        state.comic.index--;
        if (!modal.hidden) renderModalComic();
        renderInlineComic();
      }
    }
  });

  searchInput.addEventListener('input', function () {
    state.query = searchInput.value || '';
    renderItems();
  });

  searchInput.addEventListener('keydown', function (ev) {
    if (ev.key === 'Escape') {
      searchInput.value = '';
      state.query = '';
      renderItems();
      searchInput.blur();
    } else if (ev.key === 'Enter' && state.filtered.length > 0) {
      ev.preventDefault();
      selectItem(state.filtered[0]);
    } else if (ev.key === 'ArrowDown' && state.filtered.length > 0) {
      ev.preventDefault();
      var firstCard = container.querySelector('[data-index="0"]');
      if (firstCard) firstCard.focus();
    }
  });

  if (sortSelect) {
    sortSelect.addEventListener('change', function () {
      state.sortBy = sortSelect.value || 'name';
      renderItems();
    });
  }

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

  function loadSearchIndex() {
    fetch('./search-index.json').then(function (r) {
      if (!r.ok) return null;
      return r.json();
    }).then(function (idx) {
      if (idx && Array.isArray(idx.entries)) {
        idx.entries.forEach(function (e) {
          if (e.id) state.searchEntries[e.id] = e;
          if (e.path) state.searchEntries[e.path] = e;
        });
        if (state.query.trim()) renderItems();
      }
    }).catch(function () {});
  }

  Prompt2siteUtils.loadContent().then(function (data) {
    state.items = Array.isArray(data.items) ? data.items : [];
    renderFilters();
    renderItems();
    loadSearchIndex();
    if (state.items.length > 0) {
      var preferred = state.items.find(function (it) { return it.type === 'comic'; }) || state.items[0];
      selectItem(preferred);
    }
  }).catch(function (err) {
    container.innerHTML = '<div class="sh-empty">' + Prompt2siteUtils.escapeHtml(err.message) + '</div>';
  });
})();
