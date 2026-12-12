(function () {
  'use strict';

  var photos = [];
  var currentIndex = 0;

  var grid = document.getElementById('masonry-grid');
  var counter = document.getElementById('photo-counter');
  var bottomNav = document.getElementById('pw-bottom-nav');
  var lightbox = document.getElementById('lightbox');
  var lbImg = document.getElementById('lightbox-img');
  var lbCaption = document.getElementById('lightbox-caption');

  function highlightSelected() {
    grid.querySelectorAll('.pw-item').forEach(function (el, idx) {
      el.classList.toggle('is-selected', idx === currentIndex);
    });
  }

  function render() {
    counter.textContent = photos.length + (photos.length === 1 ? ' foto' : ' fotos');
    if (photos.length === 0) {
      grid.className = '';
      grid.innerHTML = '<div class="sh-empty">No hay fotos para mostrar en esta galería.</div>';
      if (bottomNav) bottomNav.hidden = true;
      return;
    }
    if (bottomNav) bottomNav.hidden = false;
    grid.className = 'pw-polaroids';
    grid.innerHTML = photos.map(function (item, idx) {
      var src = Prompt2siteUtils.escapeHtml(item.thumb || item.entry);
      var name = Prompt2siteUtils.escapeHtml(item.name || ('Foto ' + (idx + 1)));
      var metaBits = [];
      if (item.extra && item.extra.size) metaBits.push(Prompt2siteUtils.formatBytes(item.extra.size));
      if (item.extra && item.extra.modTime) metaBits.push(String(item.extra.modTime).slice(0, 10));
      var metaHtml = metaBits.length ? '<div class="pw-item-meta" style="font-size:.72rem;opacity:.75;margin-top:2px">' + Prompt2siteUtils.escapeHtml(metaBits.join(' · ')) + '</div>' : '';
      return '<button type="button" class="pw-item" data-index="' + idx + '" aria-label="Ver ' + name + '">' +
        '<img src="' + src + '" alt="' + name + '" loading="lazy">' +
        '<div class="pw-item-caption">' + name + metaHtml + '</div>' +
      '</button>';
    }).join('');

    grid.querySelectorAll('[data-index]').forEach(function (el) {
      el.addEventListener('click', function () {
        openLightbox(Number(el.getAttribute('data-index')));
      });
    });
    highlightSelected();
  }

  function openLightbox(idx) {
    if (idx < 0 || idx >= photos.length) return;
    currentIndex = idx;
    highlightSelected();
    var item = photos[currentIndex];
    lbImg.src = item.entry || item.thumb || '';
    lbImg.alt = item.name || '';
    lbCaption.textContent = item.name + (item.description ? ' — ' + item.description : '') +
      ' (' + (currentIndex + 1) + ' / ' + photos.length + ')';
    lightbox.hidden = false;
  }

  function closeLightbox() {
    lightbox.hidden = true;
    lbImg.src = 'data:image/gif;base64,R0lGODlhAQABAAAAACw=';
  }

  function stepSelection(delta) {
    if (photos.length === 0) return;
    currentIndex = (currentIndex + delta + photos.length) % photos.length;
    if (!lightbox.hidden) {
      openLightbox(currentIndex);
    } else {
      highlightSelected();
      var card = grid.querySelector('[data-index="' + currentIndex + '"]');
      if (card && card.scrollIntoView) card.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }
  }

  document.getElementById('lightbox-close').addEventListener('click', closeLightbox);
  document.getElementById('lightbox-backdrop').addEventListener('click', closeLightbox);
  document.getElementById('lightbox-prev').addEventListener('click', function () { stepSelection(-1); });
  document.getElementById('lightbox-next').addEventListener('click', function () { stepSelection(1); });
  document.getElementById('btn-grid-prev').addEventListener('click', function () { stepSelection(-1); });
  document.getElementById('btn-grid-next').addEventListener('click', function () { stepSelection(1); });
  document.getElementById('btn-grid-full').addEventListener('click', function () { openLightbox(currentIndex); });

  document.addEventListener('keydown', function (e) {
    if (lightbox.hidden) return;
    if (e.key === 'Escape') closeLightbox();
    if (e.key === 'ArrowLeft') stepSelection(-1);
    if (e.key === 'ArrowRight') stepSelection(1);
  });

  Prompt2siteUtils.loadContent().then(function (data) {
    photos = Array.isArray(data.items) ? data.items : [];
    render();
  }).catch(function (err) {
    grid.innerHTML = '<div class="sh-empty">' + Prompt2siteUtils.escapeHtml(err.message) + '</div>';
  });
})();
