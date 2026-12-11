(function () {
  'use strict';
  var utils = window.Prompt2siteUtils;
  var feedEl = document.getElementById('feed');
  var detailEl = document.getElementById('detail-view');
  var detailMeta = document.getElementById('detail-meta');
  var detailBody = document.getElementById('detail-body');
  var searchBox = document.getElementById('search-box');
  var tagBar = document.getElementById('tag-bar');
  var catCard = document.getElementById('cat-card');
  var prevBtn = document.getElementById('btn-prev-entry');
  var nextBtn = document.getElementById('btn-next-entry');
  var subBtn = document.getElementById('btn-subscribe');
  var subLabel = document.getElementById('subscribe-label');

  var MONTHS_ES = ['ENE', 'FEB', 'MAR', 'ABR', 'MAY', 'JUN', 'JUL', 'AGO', 'SEP', 'OCT', 'NOV', 'DIC'];
  var entries = [];
  var activeTag = '';
  var currentDetailIdx = -1;

  function stripFrontmatter(md) {
    var m = md.replace(/^\uFEFF/, '').match(/^---\r?\n[\s\S]*?\r?\n---\r?\n/);
    return m ? md.slice(m[0].length) : md;
  }

  function dateParts(dateStr) {
    var m = String(dateStr || '').match(/^(\d{4})-(\d{2})-(\d{2})/);
    if (!m) return { month: 'LOG', day: '•' };
    var mo = parseInt(m[2], 10);
    return {
      month: MONTHS_ES[(mo >= 1 && mo <= 12) ? mo - 1 : 0],
      day: m[3]
    };
  }

  function plainExcerpt(md) {
    var lines = String(md || '').split(/\r?\n/).map(function (l) { return l.trim(); }).filter(function (l) {
      return l && l.charAt(0) !== '#';
    });
    var text = lines.join(' ').replace(/[*_`>#\[\]]/g, '').trim();
    return text.length > 180 ? text.slice(0, 177) + '...' : text;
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
    var counts = {};
    var tags = [];
    entries.forEach(function (e) {
      e.tags.forEach(function (t) {
        if (!counts[t]) { counts[t] = 0; tags.push(t); }
        counts[t]++;
      });
    });
    tagBar.innerHTML = '';
    if (tags.length === 0) {
      if (catCard) catCard.hidden = true;
      return;
    }
    if (catCard) catCard.hidden = false;
    [''].concat(tags).forEach(function (tag) {
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'tag-pill' + (activeTag === tag ? ' active' : '');
      btn.textContent = tag ? (tag + ' (' + counts[tag] + ')') : ('Todas (' + entries.length + ')');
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
      '<span>· ' + e.minutes + ' min de lectura</span>' +
      e.tags.map(function (t) { return '<span class="entry-tag-pill">' + utils.escapeHtml(t) + '</span>'; }).join('');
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
      feedEl.innerHTML = '<div class="sh-empty">No hay entradas que coincidan con el filtro.</div>';
      return;
    }
    list.forEach(function (e) {
      var dp = dateParts(e.date);
      var card = document.createElement('article');
      card.className = 'entry-card';
      var href = '#' + encodeURIComponent(e.id);
      card.innerHTML =
        '<div class="cal-badge" aria-label="' + utils.escapeHtml(e.date || 'Entrada') + '">' +
          '<div class="cal-month">' + utils.escapeHtml(dp.month) + '</div>' +
          '<div class="cal-day">' + utils.escapeHtml(dp.day) + '</div>' +
        '</div>' +
        '<div class="entry-content">' +
          '<a class="entry-link" href="' + href + '">' + utils.escapeHtml(e.name) + '</a>' +
          '<div class="entry-excerpt">' + utils.escapeHtml(plainExcerpt(e.body)) + '</div>' +
          '<div class="entry-meta">' +
            e.tags.map(function (t) { return '<span class="entry-tag-pill">' + utils.escapeHtml(t) + '</span>'; }).join('') +
            '<span>· ' + e.minutes + ' min de lectura ·</span>' +
            '<a class="entry-more" href="' + href + '">Leer más »</a>' +
          '</div>' +
        '</div>';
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
  if (subBtn) {
    subBtn.addEventListener('click', function () {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(window.location.href).then(function () {
          if (subLabel) subLabel.textContent = 'Enlace copiado';
          setTimeout(function () { if (subLabel) subLabel.textContent = 'Suscribirse'; }, 1800);
        }).catch(function () {});
      }
    });
  }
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
