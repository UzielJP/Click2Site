(function () {
  'use strict';
  var utils = window.Prompt2siteUtils;
  var boardEl = document.getElementById('board');
  var timelineEl = document.getElementById('timeline');
  var toggleTlBtn = document.getElementById('toggle-timeline');
  var progressLabel = document.getElementById('progress-label');
  var progressBar = document.getElementById('progress-bar');
  var tagFiltersEl = document.getElementById('tag-filters');

  var columns = [];
  var activeTag = '';
  var showTimeline = false;

  function parseKanban(md) {
    var lines = String(md).replace(/\r\n/g, '\n').split('\n');
    var cols = [];
    var current = null;
    lines.forEach(function (line) {
      var h = line.match(/^##\s+(.+)$/);
      if (h) {
        current = { title: h[1].trim(), cards: [] };
        cols.push(current);
        return;
      }
      var t = line.match(/^\s*[-*]\s+\[([ xX])\]\s+(.+)$/);
      if (t) {
        if (!current) {
          current = { title: 'Tareas', cards: [] };
          cols.push(current);
        }
        var done = t[1].toLowerCase() === 'x';
        var rawText = t[2].trim();
        var tags = [];
        var cleanText = rawText.replace(/#([a-zA-Z0-9_-]+)/g, function (_, tag) {
          tags.push(tag.toLowerCase());
          return '';
        });
        var dateMatch = cleanText.match(/\b(\d{4}-\d{2}-\d{2})\b/);
        var date = dateMatch ? dateMatch[1] : '';
        current.cards.push({
          text: cleanText.trim(),
          done: done,
          tags: tags,
          date: date,
          column: current.title
        });
      }
    });
    return cols;
  }

  function render() {
    var total = 0, done = 0;
    var allTags = {};
    var dated = [];

    columns.forEach(function (col) {
      col.cards.forEach(function (c) {
        total++;
        if (c.done) done++;
        c.tags.forEach(function (t) { allTags[t] = true; });
        if (c.date) dated.push(c);
      });
    });

    var pct = total > 0 ? Math.round((done / total) * 100) : 0;
    progressLabel.textContent = pct + ' % completado (' + done + ' / ' + total + ')';
    progressBar.style.width = pct + '%';

    tagFiltersEl.innerHTML = '';
    var tagList = Object.keys(allTags).sort();
    if (tagList.length > 0) {
      [''].concat(tagList).forEach(function (tag) {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'tag-btn' + (activeTag === tag ? ' active' : '');
        b.textContent = tag ? '#' + tag : 'Todas';
        b.addEventListener('click', function () { activeTag = tag; render(); });
        tagFiltersEl.appendChild(b);
      });
    }

    toggleTlBtn.hidden = dated.length === 0;
    boardEl.hidden = showTimeline;
    timelineEl.hidden = !showTimeline;

    boardEl.innerHTML = '';
    columns.forEach(function (col) {
      var visible = col.cards.filter(function (c) {
        return !activeTag || c.tags.indexOf(activeTag) >= 0;
      });
      var sec = document.createElement('section');
      sec.className = 'column';
      sec.innerHTML = '<h2><span>' + utils.escapeHtml(col.title) + '</span><span>' + visible.length + '</span></h2>';
      visible.forEach(function (c) {
        var div = document.createElement('div');
        div.className = 'card' + (c.done ? ' done' : '');
        var meta = [];
        if (c.date) meta.push('📅 ' + utils.escapeHtml(c.date));
        c.tags.forEach(function (t) { meta.push('#' + utils.escapeHtml(t)); });
        div.innerHTML =
          '<div>' + (c.done ? '☑ ' : '☐ ') + utils.escapeHtml(c.text) + '</div>' +
          (meta.length ? '<div class="card-meta">' + meta.join(' · ') + '</div>' : '');
        sec.appendChild(div);
      });
      boardEl.appendChild(sec);
    });

    if (showTimeline) {
      dated.sort(function (a, b) { return a.date.localeCompare(b.date); });
      timelineEl.innerHTML = dated.map(function (c) {
        return '<div class="tl-item"><span class="tl-date">' + utils.escapeHtml(c.date) + '</span>' +
          '<span>' + (c.done ? '☑ ' : '☐ ') + utils.escapeHtml(c.text) + ' (' + utils.escapeHtml(c.column) + ')</span></div>';
      }).join('');
    }
  }

  toggleTlBtn.addEventListener('click', function () {
    showTimeline = !showTimeline;
    toggleTlBtn.textContent = showTimeline ? 'Ver tablero' : 'Línea de tiempo';
    render();
  });

  utils.loadContent().then(async function (data) {
    var items = data.items || [];
    if (items.length === 0) return;
    var res = await fetch(items[0].entry);
    columns = parseKanban(await res.text());
    render();
  });
})();
