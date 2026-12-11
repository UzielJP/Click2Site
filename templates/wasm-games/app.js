(function () {
  'use strict';

  var ART_CLASSES = ['wg-art-purple', 'wg-art-green', 'wg-art-orange', 'wg-art-blue'];
  var games = [];
  var featuredEl = document.getElementById('featured-game');
  var grid = document.getElementById('games-grid');
  var counter = document.getElementById('game-counter');
  var playerSection = document.getElementById('player-section');
  var playerTitle = document.getElementById('player-title');
  var playerStage = document.getElementById('player-stage');
  var playerOpenTab = document.getElementById('player-open-tab');

  function artMarkup(g, idx) {
    if (g.thumb) {
      return '<img src="' + Prompt2siteUtils.escapeHtml(g.thumb) + '" alt="' + Prompt2siteUtils.escapeHtml(g.name) + '" loading="lazy">';
    }
    return '';
  }

  function render() {
    counter.textContent = games.length + (games.length === 1 ? ' juego' : ' juegos') + ' · se juegan en el navegador';
    if (games.length === 0) {
      featuredEl.hidden = true;
      grid.innerHTML = '<div class="sh-empty">No se detectaron juegos WebAssembly en esta colección.</div>';
      return;
    }

    var hero = games[0];
    featuredEl.hidden = false;
    featuredEl.innerHTML =
      '<div class="wg-featured-art ' + ART_CLASSES[0] + '">' + artMarkup(hero, 0) + '</div>' +
      '<div>' +
        '<span class="wg-featured-badge">Destacado</span>' +
        '<h2 class="wg-featured-title">' + Prompt2siteUtils.escapeHtml(hero.name) + '</h2>' +
        '<p class="wg-featured-desc">' + Prompt2siteUtils.escapeHtml(hero.description || 'Demo interactiva WebAssembly lista para jugar en el navegador.') + '</p>' +
        '<button type="button" class="aero-btn aero-btn-green wg-featured-btn" data-play="0">Jugar ahora ▶</button>' +
      '</div>';

    grid.innerHTML = games.map(function (g, idx) {
      var cls = ART_CLASSES[idx % ART_CLASSES.length];
      return '<article class="wg-card">' +
        '<div class="wg-thumb ' + cls + '">' + artMarkup(g, idx) + '</div>' +
        '<h3 class="wg-card-title">' + Prompt2siteUtils.escapeHtml(g.name) + '</h3>' +
        '<button type="button" class="aero-btn aero-btn-green wg-card-play" data-play="' + idx + '">Jugar</button>' +
      '</article>';
    }).join('');

    document.querySelectorAll('[data-play]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        launchGame(games[Number(btn.getAttribute('data-play'))]);
      });
    });
  }

  async function launchGame(game) {
    if (!game || !game.entry) return;
    playerTitle.textContent = game.name || 'Jugando';
    var entry = game.entry;
    var htmlEntry = (game.extra && game.extra.html) ? game.extra.html : '';
    var targetUrl = entry.toLowerCase().endsWith('.html') ? entry : (htmlEntry || entry);
    playerOpenTab.href = targetUrl;
    playerSection.hidden = false;
    playerSection.scrollIntoView({ behavior: 'smooth', block: 'start' });

    if (targetUrl.toLowerCase().endsWith('.html')) {
      playerStage.innerHTML = '<iframe src="' + Prompt2siteUtils.escapeHtml(targetUrl) + '" title="' + Prompt2siteUtils.escapeHtml(game.name) + '" allow="autoplay; fullscreen; gamepad"></iframe>';
      return;
    }

    if (entry.toLowerCase().endsWith('.wasm') && typeof WebAssembly !== 'undefined') {
      playerStage.innerHTML = '<div class="wg-wasm-status">Cargando módulo WebAssembly ' + Prompt2siteUtils.escapeHtml(entry) + '...</div>';
      try {
        var res = await fetch(entry);
        var buf = await res.arrayBuffer();
        var mod = await WebAssembly.compile(buf);
        var exportsList = WebAssembly.Module.exports(mod).map(function (e) { return e.name + ' (' + e.kind + ')'; });
        playerStage.innerHTML = '<div class="wg-wasm-status">' +
          '<p>✅ Módulo <strong>' + Prompt2siteUtils.escapeHtml(game.name) + '</strong> compilado correctamente (' + Prompt2siteUtils.formatBytes(buf.byteLength) + ').</p>' +
          '<p style="margin-top:0.5rem;color:#9eb8db">Exports detectados: ' + Prompt2siteUtils.escapeHtml(exportsList.join(', ') || 'ninguno') + '</p>' +
          '<p style="margin-top:1rem"><a class="aero-btn aero-btn-green" href="' + Prompt2siteUtils.escapeHtml(entry) + '" download>Descargar binario .wasm</a></p>' +
        '</div>';
      } catch (err) {
        playerStage.innerHTML = '<div class="wg-wasm-status">Error al inicializar WASM: ' + Prompt2siteUtils.escapeHtml(err.message) + '</div>';
      }
      return;
    }

    playerStage.innerHTML = '<iframe src="' + Prompt2siteUtils.escapeHtml(entry) + '" title="' + Prompt2siteUtils.escapeHtml(game.name) + '"></iframe>';
  }

  document.getElementById('player-close').addEventListener('click', function () {
    playerSection.hidden = true;
    playerStage.innerHTML = '';
  });

  document.getElementById('player-fullscreen').addEventListener('click', function () {
    if (playerStage.requestFullscreen) playerStage.requestFullscreen();
  });

  Prompt2siteUtils.loadContent().then(function (data) {
    games = Array.isArray(data.items) ? data.items : [];
    var h1 = document.getElementById('site-title');
    if (h1 && data.title) {
      var parts = data.title.trim().split(/\s+/);
      if (parts.length >= 2) {
        var last = parts.pop();
        h1.innerHTML = Prompt2siteUtils.escapeHtml(parts.join(' ')) + ' <span class="wg-accent-word">' + Prompt2siteUtils.escapeHtml(last) + '</span>';
      }
    }
    render();
  }).catch(function (err) {
    grid.innerHTML = '<div class="sh-empty">' + Prompt2siteUtils.escapeHtml(err.message) + '</div>';
  });
})();
