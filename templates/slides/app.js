(function () {
  'use strict';
  var utils = window.Prompt2siteUtils;
  var stageEl = document.getElementById('stage');
  var slideView = document.getElementById('slide-view');
  var gridView = document.getElementById('grid-view');
  var notesPanel = document.getElementById('notes-panel');
  var notesContent = document.getElementById('notes-content');
  var counterEl = document.getElementById('slide-counter');
  var progressEl = document.getElementById('progress-fill');
  var thumbsEl = document.getElementById('slide-thumbs');

  var slides = [];
  var idx = 0;
  var gridOpen = false;

  function stripFrontmatter(md) {
    var trimmed = md.replace(/^\uFEFF/, '');
    if (trimmed.indexOf('---\n') === 0 || trimmed.indexOf('---\r\n') === 0) {
      var m = trimmed.match(/^---\r?\n[\s\S]*?\r?\n---\r?\n/);
      if (m) return trimmed.slice(m[0].length);
    }
    return trimmed;
  }

  function resolveRelativeImages(md, baseDir) {
    return md.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, function (_, alt, src) {
      var s = src.trim();
      if (/^(?:https?:|data:|\/|#)/i.test(s)) return '![' + alt + '](' + s + ')';
      return '![' + alt + '](' + baseDir + s + ')';
    });
  }

  function extractNotes(raw) {
    var notes = [];
    var clean = raw.replace(/<!--\s*note:\s*([\s\S]*?)-->/gi, function (_, body) {
      notes.push(body.trim());
      return '';
    });
    var noteIdx = clean.search(/\nNote:\s*\n/i);
    if (noteIdx >= 0) {
      notes.push(clean.slice(noteIdx).replace(/^\nNote:\s*\n/i, '').trim());
      clean = clean.slice(0, noteIdx);
    }
    return { body: clean.trim(), notes: notes.join('\n\n') };
  }

  function renderThumbs() {
    if (!thumbsEl) return;
    thumbsEl.innerHTML = '';
    var maxShow = Math.min(slides.length, 10);
    for (var i = 0; i < maxShow; i++) {
      (function (slideIdx) {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'thumb-dot' + (slideIdx === idx ? ' active' : '');
        b.setAttribute('aria-label', 'Ir a diapositiva ' + (slideIdx + 1));
        b.textContent = String(slideIdx + 1);
        b.addEventListener('click', function () {
          idx = slideIdx;
          renderSlide();
        });
        thumbsEl.appendChild(b);
      })(i);
    }
  }

  function renderSlide() {
    if (slides.length === 0) return;
    if (idx < 0) idx = 0;
    if (idx >= slides.length) idx = slides.length - 1;
    var s = slides[idx];
    slideView.innerHTML = utils.parseMarkdown(s.body);
    notesContent.innerHTML = s.notes ? utils.parseMarkdown(s.notes) : '<p>Sin notas para esta diapositiva.</p>';
    counterEl.textContent = 'Diapositiva ' + (idx + 1) + ' de ' + slides.length + ' · ← → para avanzar';
    progressEl.style.width = (((idx + 1) / slides.length) * 100) + '%';
    renderThumbs();
  }

  function renderGrid() {
    gridView.innerHTML = '';
    slides.forEach(function (s, i) {
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'grid-card' + (i === idx ? ' active' : '');
      btn.innerHTML = '<strong>#' + (i + 1) + '</strong>' + utils.parseMarkdown(s.body);
      btn.addEventListener('click', function () {
        idx = i;
        toggleGrid(false);
        renderSlide();
      });
      gridView.appendChild(btn);
    });
  }

  function toggleGrid(force) {
    gridOpen = force !== undefined ? force : !gridOpen;
    gridView.hidden = !gridOpen;
    stageEl.hidden = gridOpen;
    if (gridOpen) renderGrid();
  }

  document.getElementById('btn-prev').addEventListener('click', function () { idx--; renderSlide(); });
  document.getElementById('btn-next').addEventListener('click', function () { idx++; renderSlide(); });
  document.getElementById('btn-grid').addEventListener('click', function () { toggleGrid(); });
  document.getElementById('btn-notes').addEventListener('click', function () { notesPanel.hidden = !notesPanel.hidden; });

  document.addEventListener('keydown', function (ev) {
    if (ev.key === 'Escape') {
      toggleGrid();
    } else if (!gridOpen && (ev.key === 'ArrowRight' || ev.key === ' ' || ev.key === 'PageDown')) {
      ev.preventDefault();
      idx++;
      renderSlide();
    } else if (!gridOpen && (ev.key === 'ArrowLeft' || ev.key === 'PageUp')) {
      ev.preventDefault();
      idx--;
      renderSlide();
    } else if (ev.key === 'p' || ev.key === 'P') {
      notesPanel.hidden = !notesPanel.hidden;
    }
  });

  utils.loadContent().then(async function (data) {
    var items = data.items || [];
    for (var i = 0; i < items.length; i++) {
      var it = items[i];
      var res = await fetch(it.entry);
      var raw = stripFrontmatter(await res.text());
      var lastSlash = it.entry.lastIndexOf('/');
      var baseDir = lastSlash >= 0 ? it.entry.slice(0, lastSlash + 1) : '';
      var splitByHR = Boolean(it.extra && it.extra.splitByHR);
      var parts = splitByHR ? raw.split(/\r?\n---\r?\n/) : [raw];
      parts.forEach(function (part) {
        var parsed = extractNotes(resolveRelativeImages(part, baseDir));
        if (parsed.body) slides.push(parsed);
      });
    }
    renderSlide();
  });
})();
