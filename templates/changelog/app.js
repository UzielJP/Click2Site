(function () {
  'use strict';
  var utils = window.Prompt2siteUtils;
  var feedEl = document.getElementById('feed');
  var detailEl = document.getElementById('detail-view');
  var detailMeta = document.getElementById('detail-meta');
  var detailBody = document.getElementById('detail-body');
  var searchBox = document.getElementById('search-box');
  var tagBar = document.getElementById('tag-bar');
  var prevBtn = document.getElementById('btn-prev-entry');
  var nextBtn = document.getElementById('btn-next-entry');

  var entries = [];
  var activeTag = '';
  var currentDetailIdx = -1;

  function stripFrontmatter(md) {
    var m = md.replace(/^\uFEFF/, '').match(/^---\r?\n[\s\S]*?\r?\n---\r?\n/);
    return m ? md.slice(m[0].length) : md;
  }

  function filteredEntries() {
    var q = searchBox.value.trim().toLowerCase();
    return entries.filter(function (e) {
      if (activeTag && e.tags.indexOf(activeTag) < 0) return false;
      if (q && (e.name.toLowerCase().indexOf(q) < 0 && e.body.toLowerCase().indexOf(q) < 0)) return false;
      return true;
    });
  }

  function renderTags() {
    var seen = {};
    var tags = [];
    entries.forEach(function (e) {
      e.tags.forEach(function (t) {
        if (!seen[t]) { seen[t] = true; tags.push(t); }
      });
    });
    tagBar.innerHTML = '';
    if (tags.length === 0) return;
    [''].concat(tags).forEach(function (tag) {
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'tag-pill' + (activeTag === tag ? ' active' : '');
      btn.textContent = tag || 'Todas';
      btn.addEventListener('click', function () {
        activeTag = tag;
        renderTags();
        renderFeed();
      });
      tagBar.appendChild(btn);
    });
  }

  function openEntryByID(id) {
    var idx = entries.findIndex(function (e) { return e.id === id; });
    if (idx < 0) {
      detailEl.hidden = true;
      feedEl.hidden = false;
      return;
    }
    currentDetailIdx = idx;
    var e = entries[idx];
    detailMeta.innerHTML =
      '<span>' + utils.escapeHtml(e.date || 'Sin fecha') + '</span>' +
      '<span>' + e.minutes + ' min de lectura</span>' +
      (e.tags.length ? '<span>' + utils.escapeHtml(e.tags.join(', ')) + '</span>' : '');
    detailBody.innerHTML = '<h2>' + utils.escapeHtml(e.name) + '</h2>' + utils.parseMarkdown(e.body);
    prevBtn.disabled = idx <= 0;
    nextBtn.disabled = idx >= entries.length - 1;
    feedEl.hidden = true;
    detailEl.hidden = false;
  }

  function renderFeed() {
    var list = filteredEntries();
    feedEl.innerHTML = '';
    if (list.length === 0) {
      feedEl.innerHTML = '<p class="subtitle">No hay entradas que coincidan con el filtro.</p>';
      return;
    }
    list.forEach(function (e) {
      var card = document.createElement('article');
      card.className = 'entry-card';
      card.innerHTML =
        '<a class="entry-link" href="#' + encodeURIComponent(e.id) + '">' + utils.escapeHtml(e.name) + '</a>' +
        '<div class="entry-meta">' +
          '<span>' + utils.escapeHtml(e.date || 'Sin fecha') + '</span>' +
          '<span>' + e.minutes + ' min de lectura</span>' +
          (e.tags.length ? '<span>' + utils.escapeHtml(e.tags.join(' · ')) + '</span>' : '') +
        '</div>' +
        '<div class="entry-body">' + utils.parseMarkdown(e.body.slice(0, 420)) + '</div>';
      feedEl.appendChild(card);
    });
  }

  document.getElementById('btn-back').addEventListener('click', function () {
    location.hash = '';
  });
  prevBtn.addEventListener('click', function () {
    if (currentDetailIdx > 0) location.hash = '#' + encodeURIComponent(entries[currentDetailIdx - 1].id);
  });
  nextBtn.addEventListener('click', function () {
    if (currentDetailIdx + 1 < entries.length) location.hash = '#' + encodeURIComponent(entries[currentDetailIdx + 1].id);
  });
  searchBox.addEventListener('input', renderFeed);
  window.addEventListener('hashchange', function () {
    var id = decodeURIComponent(location.hash.replace(/^#/, ''));
    if (id) openEntryByID(id);
    else { detailEl.hidden = true; feedEl.hidden = false; }
  });

  utils.loadContent().then(async function (data) {
    var items = data.items || [];
    for (var i = 0; i < items.length; i++) {
      var it = items[i];
      var res = await fetch(it.entry);
      var body = stripFrontmatter(await res.text());
      var words = body.trim().split(/\s+/).filter(Boolean).length;
      entries.push({
        id: it.id,
        name: it.name,
        date: (it.extra && it.extra.date) || '',
        tags: (it.extra && Array.isArray(it.extra.tags)) ? it.extra.tags : [],
        minutes: Math.max(1, Math.round(words / 200)),
        body: body
      });
    }
    renderTags();
    renderFeed();
    var initialID = decodeURIComponent(location.hash.replace(/^#/, ''));
    if (initialID) openEntryByID(initialID);
  });
})();
