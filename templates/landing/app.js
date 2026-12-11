(function () {
  'use strict';

  var brand = document.getElementById('nav-brand');
  var heroVisual = document.getElementById('hero-visual');
  var grid = document.getElementById('features-grid');
  var mdSection = document.getElementById('markdown-section');
  var mdContent = document.getElementById('markdown-content');
  var ctaBtn = document.getElementById('cta-button');
  var orbColors = ['ld-orb-green', 'ld-orb-blue', 'ld-orb-orange'];

  Prompt2siteUtils.loadContent().then(async function (data) {
    if (data.title && brand) brand.textContent = data.title;
    var items = Array.isArray(data.items) ? data.items : [];

    var firstImage = items.find(function (it) { return it.type === 'image' && (it.thumb || it.entry); });
    if (firstImage && heroVisual) {
      var imgSrc = Prompt2siteUtils.escapeHtml(firstImage.thumb || firstImage.entry);
      heroVisual.innerHTML = '<img src="' + imgSrc + '" alt="' + Prompt2siteUtils.escapeHtml(firstImage.name) + '">';
    }

    var firstMd = items.find(function (it) { return it.type === 'markdown' && it.entry; });
    if (firstMd) {
      try {
        var res = await fetch(firstMd.entry);
        if (res.ok) {
          var txt = await res.text();
          mdContent.innerHTML = Prompt2siteUtils.parseMarkdown(txt);
          mdSection.hidden = false;
        }
      } catch (_) {}
    }

    if (items.length === 0) {
      grid.innerHTML = '<div class="sh-empty">Bienvenido a ' + Prompt2siteUtils.escapeHtml(data.title || 'este sitio') + '.</div>';
      return;
    }

    if (items[0] && items[0].entry && ctaBtn) {
      ctaBtn.href = items[0].entry;
    }

    grid.innerHTML = items.map(function (it, idx) {
      var visual = (it.type === 'image' && (it.thumb || it.entry))
        ? '<img class="ld-card-thumb" src="' + Prompt2siteUtils.escapeHtml(it.thumb || it.entry) + '" alt="' + Prompt2siteUtils.escapeHtml(it.name) + '" loading="lazy">'
        : '<div class="ld-orb ' + orbColors[idx % orbColors.length] + '" aria-hidden="true"></div>';
      var desc = it.description || (it.extra && it.extra.size ? Prompt2siteUtils.formatBytes(it.extra.size) : 'Recurso disponible');
      var link = it.entry
        ? '<a class="ld-card-link" href="' + Prompt2siteUtils.escapeHtml(it.entry) + '" target="_blank" rel="noopener">Abrir recurso ›</a>'
        : '';

      return '<article class="ld-card">' +
        visual +
        '<h3 class="ld-card-title">' + Prompt2siteUtils.escapeHtml(it.name) + '</h3>' +
        '<p class="ld-card-desc">' + Prompt2siteUtils.escapeHtml(desc) + '</p>' +
        link +
      '</article>';
    }).join('');
  }).catch(function (err) {
    grid.innerHTML = '<div class="sh-empty">' + Prompt2siteUtils.escapeHtml(err.message) + '</div>';
  });
})();
