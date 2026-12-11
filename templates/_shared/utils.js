/* Utilidades compartidas para los templates de prompt2site */
(function (global) {
  'use strict';

  function escapeHtml(str) {
    if (str === null || str === undefined) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  // sanitizeUrl bloquea esquemas peligrosos (javascript:, vbscript:, data:text/html,
  // incluso con espacios, mayúsculas o entidades HTML) en enlaces e imágenes (PL-1).
  function sanitizeUrl(rawUrl, isImage) {
    if (!rawUrl) return '#';
    var decoded = String(rawUrl)
      .replace(/&#x([0-9a-f]+);?/gi, function (_, hex) { return String.fromCharCode(parseInt(hex, 16)); })
      .replace(/&#(\d+);?/g, function (_, dec) { return String.fromCharCode(parseInt(dec, 10)); })
      .replace(/[\u0000-\u0020]+/g, '')
      .trim();
    var lower = decoded.toLowerCase();
    if (lower.indexOf('javascript:') === 0 || lower.indexOf('vbscript:') === 0) {
      return '#';
    }
    if (lower.indexOf('data:') === 0) {
      if (isImage && /^data:image\/(?:png|jpeg|jpg|gif|webp|avif);base64,/i.test(lower)) {
        return String(rawUrl).trim();
      }
      return '#';
    }
    if (/^[a-z][a-z0-9+.-]*:/i.test(lower)) {
      if (lower.indexOf('http://') === 0 || lower.indexOf('https://') === 0 || lower.indexOf('mailto:') === 0) {
        return String(rawUrl).trim();
      }
      return '#';
    }
    return String(rawUrl).trim();
  }

  function formatBytes(bytes) {
    var b = Number(bytes);
    if (!b || b <= 0) return '';
    var units = ['B', 'KB', 'MB', 'GB', 'TB'];
    var i = 0;
    while (b >= 1024 && i < units.length - 1) {
      b /= 1024;
      i++;
    }
    return (i === 0 ? b : b.toFixed(1)) + ' ' + units[i];
  }

  function applyTheme(theme) {
    var root = document.documentElement;
    if (theme === 'dark' || theme === 'light') {
      root.setAttribute('data-theme', theme);
    } else {
      root.removeAttribute('data-theme');
    }
    var btn = document.getElementById('theme-toggle');
    if (btn) {
      var isDark = root.getAttribute('data-theme') === 'dark';
      btn.textContent = isDark ? '☀️ Claro' : '🌙 Oscuro';
      btn.setAttribute('aria-label', isDark ? 'Cambiar a modo claro' : 'Cambiar a modo oscuro');
    }
  }

  function initTheme(defaultTheme) {
    var saved = null;
    try {
      saved = localStorage.getItem('prompt2site-theme');
    } catch (_) {}
    var initial = saved || defaultTheme || 'light';
    if (initial === 'auto') initial = 'light';
    applyTheme(initial);

    var btn = document.getElementById('theme-toggle');
    if (btn && !btn.dataset.p2sThemeBound) {
      btn.dataset.p2sThemeBound = '1';
      btn.addEventListener('click', function () {
        var root = document.documentElement;
        var isDark = root.getAttribute('data-theme') === 'dark';
        var next = isDark ? 'light' : 'dark';
        try {
          localStorage.setItem('prompt2site-theme', next);
        } catch (_) {}
        applyTheme(next);
      });
    }
  }

  async function loadContent() {
    var res = await fetch('./content.json', { cache: 'no-cache' });
    if (!res.ok) {
      throw new Error('No se pudo cargar content.json (HTTP ' + res.status + ')');
    }
    var data = await res.json();
    if (data.title) {
      document.title = data.title;
      var titleEl = document.getElementById('site-title');
      if (titleEl) titleEl.textContent = data.title;
    }
    var descEl = document.getElementById('site-description');
    if (descEl) {
      descEl.textContent = data.description || '';
      descEl.style.display = data.description ? '' : 'none';
    }
    initTheme(data.theme || 'auto');
    if (typeof window !== 'undefined') {
      window.__P2S_LAST_CONTENT__ = data;
      // Cargar personalizaciones de Nivel 1 (custom.json) tras el primer render del template.
      setTimeout(function () {
        initCustomizations(data);
      }, 0);
    }
    return data;
  }

  /* ================= PERSONALIZACIÓN VISUAL (CLICK2SITE EDITOR NIVEL 1) ================= */
  var C2S_THEMES = {
    cielo: {
      dark: false,
      accent: '#1b6ec2',
      accentHover: '#0f4c9c',
      accentSoft: '#d4e8fd',
      navy: '#0d3b72',
      headerBg: 'linear-gradient(180deg, #3b9df2 0%, #1971cf 48%, #0e52a8 52%, #135cb8 100%)',
      btnBg: 'linear-gradient(180deg, #6ec0ff 0%, #2d8ced 49%, #146bd1 51%, #2686ea 100%)',
      btnBorder: '#0e52a8',
      bg: '#edf2f8'
    },
    menta: {
      dark: false,
      accent: '#289919',
      accentHover: '#1d7810',
      accentSoft: '#d9f5d2',
      navy: '#12531c',
      headerBg: 'linear-gradient(180deg, #72df54 0%, #38b522 48%, #228f10 52%, #32a81d 100%)',
      btnBg: 'linear-gradient(180deg, #8be55b 0%, #49c226 49%, #2da113 51%, #51cf2d 100%)',
      btnBorder: '#227e0d',
      bg: '#edf6ee'
    },
    atardecer: {
      dark: false,
      accent: '#d64161',
      accentHover: '#ab2846',
      accentSoft: '#fde0e7',
      navy: '#731e38',
      headerBg: 'linear-gradient(135deg, #f7942e 0%, #e44d63 55%, #b92a76 100%)',
      btnBg: 'linear-gradient(180deg, #ff9f68 0%, #ea5565 49%, #ca3157 51%, #e6496e 100%)',
      btnBorder: '#a32346',
      bg: '#faf1f3'
    },
    uva: {
      dark: false,
      accent: '#7c3aed',
      accentHover: '#5b21b6',
      accentSoft: '#ebe0ff',
      navy: '#431c82',
      headerBg: 'linear-gradient(180deg, #ab79f5 0%, #7d44df 48%, #6028c4 52%, #7439d6 100%)',
      btnBg: 'linear-gradient(180deg, #b88bff 0%, #864ee8 49%, #692fd1 51%, #7e44e2 100%)',
      btnBorder: '#5321ad',
      bg: '#f3effa'
    },
    grafito: {
      dark: false,
      accent: '#4a5c72',
      accentHover: '#334155',
      accentSoft: '#dde5ee',
      navy: '#1e2c3d',
      headerBg: 'linear-gradient(180deg, #8b9db1 0%, #5f7186 48%, #48586b 52%, #596b80 100%)',
      btnBg: 'linear-gradient(180deg, #98a9bc 0%, #64778d 49%, #4a5b70 51%, #5c6f85 100%)',
      btnBorder: '#3b4a5c',
      bg: '#eef1f5'
    },
    noche: {
      dark: true,
      accent: '#5cb3ff',
      accentHover: '#8acaff',
      accentSoft: 'rgba(74, 159, 255, 0.24)',
      navy: '#b8dcff',
      headerBg: 'linear-gradient(180deg, #274a7c 0%, #163159 48%, #0e2242 52%, #153057 100%)',
      btnBg: 'linear-gradient(180deg, #4f9ef2 0%, #2471cc 49%, #1658ab 51%, #256ec7 100%)',
      btnBorder: '#164b91',
      bg: '#0c172b'
    }
  };

  var C2S_FONTS = {
    redonda: '"Segoe UI Rounded", "Trebuchet MS", "Nunito", "Segoe UI", system-ui, -apple-system, sans-serif',
    clasica: 'Georgia, "Palatino Linotype", "Book Antiqua", Cambria, serif',
    moderna: '"Segoe UI", -apple-system, BlinkMacSystemFont, "Helvetica Neue", Arial, sans-serif'
  };

  var C2S_COVER_PRESETS = {
    'preset:sunset': 'linear-gradient(135deg, #f99a3b 0%, #eb5365 55%, #c53181 100%)',
    'preset:meadow': 'linear-gradient(180deg, #93d5fa 0%, #93d5fa 52%, #488542 52%, #3a7535 100%)',
    'preset:horizon': 'linear-gradient(180deg, #fcaa55 0%, #f58845 48%, #285f94 48%, #1d4e7d 100%)',
    'preset:lagoon': 'linear-gradient(180deg, #9ce687 0%, #8cd978 48%, #3495ea 48%, #2580d6 100%)',
    'preset:sky': 'linear-gradient(180deg, #dceafc 0%, #d2e4f8 50%, #6d8199 50%, #5e7289 100%)',
    'preset:dusk': 'linear-gradient(135deg, #fa9d4d 0%, #e55072 58%, #be2f84 100%)'
  };

  var c2sActiveConfig = null;
  var c2sSelectedTarget = '';
  var c2sOriginals = null;
  var c2sEditorMode = false;
  var c2sListenerBound = false;

  function c2sHexToRgb(hex) {
    var m = String(hex || '').trim().match(/^#?([0-9a-f]{6})$/i);
    if (!m) return null;
    var n = parseInt(m[1], 16);
    return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
  }

  function c2sShadeHex(hex, factor) {
    var rgb = c2sHexToRgb(hex);
    if (!rgb) return '#1b6ec2';
    var clamp = function (v) { return Math.max(0, Math.min(255, Math.round(v))); };
    var r, g, b;
    if (factor >= 0) {
      r = clamp(rgb.r + (255 - rgb.r) * factor);
      g = clamp(rgb.g + (255 - rgb.g) * factor);
      b = clamp(rgb.b + (255 - rgb.b) * factor);
    } else {
      r = clamp(rgb.r * (1 + factor));
      g = clamp(rgb.g * (1 + factor));
      b = clamp(rgb.b * (1 + factor));
    }
    return '#' + [r, g, b].map(function (v) { return (v < 16 ? '0' : '') + v.toString(16); }).join('');
  }

  function c2sFindPrimaryButton() {
    var selectors = [
      '#download-album',
      '#hero-cta',
      '#btn-download',
      '#btn-download-all',
      '.fg-dl-big',
      '.wg-featured-btn',
      '.lh-primary-btn',
      '.aero-btn-blue',
      '.aero-btn-green'
    ];
    for (var i = 0; i < selectors.length; i++) {
      var el = document.querySelector(selectors[i]);
      if (el && !el.closest('#c2s-custom-blocks') && !el.closest('.c2s-inline-bar')) {
        return el;
      }
    }
    return null;
  }

  function c2sCaptureOriginals() {
    if (c2sOriginals) return;
    var titleEl = document.getElementById('site-title');
    var descEl = document.getElementById('site-description');
    var btnEl = c2sFindPrimaryButton();
    var coverImg = document.getElementById('cover-img') || document.querySelector('.lh-avatar img, .hero-img');
    c2sOriginals = {
      title: titleEl ? titleEl.textContent : document.title,
      subtitle: descEl ? descEl.textContent : '',
      buttonText: btnEl ? btnEl.textContent.trim() : '',
      coverSrc: coverImg ? (coverImg.getAttribute('src') || '') : '',
      coverHidden: coverImg ? coverImg.hidden : true
    };
  }

  function c2sResolveSectionElements() {
    var header = document.querySelector('header, .deck-header, .site-header, .hero-header, .fg-topbar, .pw-header, .docs-header, .blog-header, .lh-banner');
    var cover = document.querySelector('.cover-wrap, #c2s-cover-banner, .hero-visual, .lh-avatar');
    var main = document.querySelector('.playlist-card, .fg-layout, .pw-grid, .docs-layout, .blog-list, .de-workspace, .kb-board, .lh-links, .ba-stage, .sl-stage, .nb-body, .cv-layout, .api-layout, .sq-layout, .v3-stage, .wg-grid, .re-stage, .ab-layout, main > section:nth-of-type(2), main');
    var action = document.querySelector('.deck-actions, .hero-actions, .lh-actions, .fg-detail-actions');
    if (!action) {
      var btn = c2sFindPrimaryButton();
      if (btn && btn.parentElement && btn.parentElement !== document.body) {
        action = btn.parentElement;
      }
    }
    var footer = document.querySelector('footer:not(#c2s-site-footer)') || document.getElementById('c2s-site-footer');
    return {
      header: header,
      cover: cover,
      main: main,
      action: action,
      footer: footer
    };
  }

  function c2sEnsureCustomBlocksContainer() {
    var box = document.getElementById('c2s-custom-blocks');
    if (!box) {
      box = document.createElement('div');
      box.id = 'c2s-custom-blocks';
      box.className = 'c2s-custom-blocks';
      box.style.order = '90';
      var anchor = document.querySelector('main') || document.body;
      if (anchor.tagName === 'MAIN' && anchor.parentElement) {
        anchor.parentElement.insertBefore(box, anchor.nextSibling);
      } else {
        document.body.appendChild(box);
      }
    }
    return box;
  }

  function c2sRenderBlocks(blocks) {
    var existing = document.getElementById('c2s-custom-blocks');
    if (!Array.isArray(blocks) || blocks.length === 0) {
      if (existing) existing.innerHTML = '';
      return;
    }
    var box = c2sEnsureCustomBlocksContainer();
    box.innerHTML = '';
    blocks.forEach(function (blk) {
      if (!blk || blk.visible === false) return;
      var card = document.createElement('section');
      card.className = 'c2s-block c2s-block-' + (blk.type || 'text');
      card.setAttribute('data-c2s-block-id', blk.id || '');
      card.setAttribute('data-c2s-edit', 'block:' + (blk.id || ''));

      if (blk.type === 'text') {
        card.innerHTML =
          (blk.title ? '<h3>' + escapeHtml(blk.title) + '</h3>' : '') +
          '<p>' + escapeHtml(blk.body || 'Escribí tu texto desde el panel de la derecha.') + '</p>';
      } else if (blk.type === 'photo') {
        var imgSrc = blk.image || '';
        var isPreset = imgSrc.indexOf('preset:') === 0 && C2S_COVER_PRESETS[imgSrc];
        var mediaHtml = isPreset
          ? '<div class="c2s-cover-preset-fill" style="height:220px;border-radius:calc(var(--radius) * 0.7);background:' + C2S_COVER_PRESETS[imgSrc] + '"></div>'
          : (imgSrc
            ? '<img src="' + escapeHtml(sanitizeUrl(imgSrc, true)) + '" alt="' + escapeHtml(blk.imageAlt || blk.title || 'Imagen') + '" loading="lazy">'
            : '<div class="sh-empty">Elegí una foto para este bloque desde la pestaña Secciones.</div>');
        card.innerHTML =
          '<figure>' + mediaHtml +
          (blk.title || blk.imageAlt ? '<figcaption>' + escapeHtml(blk.title || blk.imageAlt) + '</figcaption>' : '') +
          '</figure>';
      } else if (blk.type === 'button') {
        var href = sanitizeUrl(blk.buttonUrl || '#', false);
        var targetAttr = href.indexOf('http') === 0 ? ' target="_blank" rel="noopener noreferrer"' : '';
        card.innerHTML =
          '<div>' + (blk.title ? '<h3>' + escapeHtml(blk.title) + '</h3>' : '') +
          (blk.body ? '<p>' + escapeHtml(blk.body) + '</p>' : '') + '</div>' +
          '<a class="aero-btn aero-btn-blue c2s-btn-cta" href="' + escapeHtml(href) + '"' + targetAttr + '>' +
          escapeHtml(blk.buttonLabel || 'Abrir enlace') + '</a>';
      } else if (blk.type === 'links') {
        var items = Array.isArray(blk.links) ? blk.links : [];
        var listHtml = items.map(function (ln) {
          var safe = sanitizeUrl(ln.url || '#', false);
          var tAttr = safe.indexOf('http') === 0 ? ' target="_blank" rel="noopener noreferrer"' : '';
          return '<li><a class="aero-btn" href="' + escapeHtml(safe) + '"' + tAttr + '>' + escapeHtml(ln.label || ln.url || 'Enlace') + '</a></li>';
        }).join('');
        card.innerHTML =
          (blk.title ? '<h3>' + escapeHtml(blk.title) + '</h3>' : '') +
          '<ul>' + (listHtml || '<li class="muted-note">Agregá enlaces desde el editor</li>') + '</ul>';
      } else if (blk.type === 'divider') {
        card.innerHTML = '<hr>';
      }
      box.appendChild(card);
    });
  }

  function c2sApplyCover(cover, coverAlt) {
    var nativeImg = document.getElementById('cover-img');
    var fallback = document.getElementById('cover-fallback');
    var existingBanner = document.getElementById('c2s-cover-banner');
    var presetGrad = (cover && cover.indexOf('preset:') === 0) ? C2S_COVER_PRESETS[cover] : '';

    if (nativeImg) {
      if (existingBanner) existingBanner.remove();
      var box = nativeImg.parentElement;
      if (presetGrad) {
        nativeImg.hidden = true;
        if (fallback) {
          fallback.hidden = false;
          fallback.style.background = presetGrad;
        }
        if (box) box.setAttribute('data-c2s-edit', 'cover');
      } else if (cover) {
        nativeImg.src = sanitizeUrl(cover, true);
        nativeImg.alt = coverAlt || 'Portada';
        nativeImg.hidden = false;
        if (fallback) fallback.hidden = true;
        if (box) box.setAttribute('data-c2s-edit', 'cover');
      } else {
        if (fallback) fallback.style.background = '';
        if (c2sOriginals && c2sOriginals.coverSrc) {
          nativeImg.src = c2sOriginals.coverSrc;
          nativeImg.hidden = c2sOriginals.coverHidden;
          if (fallback) fallback.hidden = !c2sOriginals.coverHidden;
        } else {
          nativeImg.hidden = true;
          if (fallback) fallback.hidden = false;
        }
      }
      return;
    }

    // Plantillas sin #cover-img nativo: banner de portada elegante encima del contenido.
    if (!cover) {
      if (existingBanner) existingBanner.remove();
      return;
    }
    if (!existingBanner) {
      existingBanner = document.createElement('div');
      existingBanner.id = 'c2s-cover-banner';
      existingBanner.className = 'c2s-cover-banner';
      existingBanner.setAttribute('data-c2s-edit', 'cover');
      var hdr = document.querySelector('header');
      if (hdr && hdr.parentElement) {
        hdr.parentElement.insertBefore(existingBanner, hdr.nextSibling);
      } else {
        document.body.insertBefore(existingBanner, document.body.firstChild);
      }
    }
    if (presetGrad) {
      existingBanner.innerHTML = '<div class="c2s-cover-preset-fill" style="height:185px;background:' + presetGrad + '" aria-label="' + escapeHtml(coverAlt || 'Portada') + '"></div>';
    } else {
      existingBanner.innerHTML = '<img src="' + escapeHtml(sanitizeUrl(cover, true)) + '" alt="' + escapeHtml(coverAlt || 'Portada') + '">';
    }
  }

  function c2sApplyBackground(bg) {
    var styleEl = document.getElementById('c2s-bg-style');
    if (!bg) {
      document.body.classList.remove('c2s-has-bg');
      if (styleEl) styleEl.remove();
      return;
    }
    if (!styleEl) {
      styleEl = document.createElement('style');
      styleEl.id = 'c2s-bg-style';
      document.head.appendChild(styleEl);
    }
    document.body.classList.add('c2s-has-bg');
    var presetGrad = bg.indexOf('preset:') === 0 ? C2S_COVER_PRESETS[bg] : '';
    if (presetGrad) {
      styleEl.textContent = 'body.c2s-has-bg { background-image: linear-gradient(rgba(255,255,255,0.68), rgba(255,255,255,0.68)), ' + presetGrad + ' !important; }';
    } else {
      var safe = sanitizeUrl(bg, true).replace(/["'()\\]/g, '');
      styleEl.textContent = 'body.c2s-has-bg { background-image: linear-gradient(rgba(244,248,253,0.78), rgba(244,248,253,0.78)), url("' + safe + '") !important; }';
    }
  }

  function applyCustomizations(cfg) {
    if (!cfg || typeof cfg !== 'object') return;
    c2sCaptureOriginals();
    c2sActiveConfig = cfg;

    var root = document.documentElement;
    var texts = cfg.texts || {};
    var style = cfg.style || {};
    var images = cfg.images || {};

    // 1. Textos (título, subtítulo, botón principal + formato inline)
    var titleEl = document.getElementById('site-title');
    if (titleEl) {
      if (typeof texts.title === 'string' && texts.title.trim() !== '') {
        titleEl.textContent = texts.title;
        document.title = texts.title;
      } else if (c2sOriginals && c2sOriginals.title) {
        titleEl.textContent = c2sOriginals.title;
        document.title = c2sOriginals.title;
      }
      titleEl.style.fontWeight = texts.titleBold === false ? '400' : (texts.titleBold === true ? '800' : '');
      titleEl.style.fontStyle = texts.titleItalic ? 'italic' : '';
      titleEl.style.fontSize = (texts.titleScale && texts.titleScale !== 100) ? (texts.titleScale + '%') : '';
      var fbText = document.getElementById('cover-fallback-text');
      if (fbText && titleEl.textContent) fbText.textContent = titleEl.textContent;
    }

    var descEl = document.getElementById('site-description');
    if (descEl) {
      if (typeof texts.subtitle === 'string') {
        descEl.textContent = texts.subtitle;
        descEl.style.display = texts.subtitle.trim() ? '' : 'none';
      } else if (c2sOriginals) {
        descEl.textContent = c2sOriginals.subtitle;
        descEl.style.display = c2sOriginals.subtitle ? '' : 'none';
      }
    }

    var primaryBtn = c2sFindPrimaryButton();
    if (primaryBtn && typeof texts.buttonText === 'string' && texts.buttonText.trim() !== '') {
      primaryBtn.textContent = texts.buttonText;
    } else if (primaryBtn && c2sOriginals && c2sOriginals.buttonText && texts.buttonText === '') {
      primaryBtn.textContent = c2sOriginals.buttonText;
    }

    // 2. Estilo: tema preset + color propio + tipografía + esquinas + botones
    var themeKey = style.theme || 'cielo';
    var pal = C2S_THEMES[themeKey] || C2S_THEMES.cielo;
    var hasCustomColor = Boolean(style.customColor && c2sHexToRgb(style.customColor));

    if (pal.dark) {
      applyTheme('dark');
    } else if (themeKey !== 'cielo' || hasCustomColor || cfg.version) {
      applyTheme('light');
    }

    var accent = hasCustomColor ? style.customColor : pal.accent;
    var accentHover = hasCustomColor ? c2sShadeHex(accent, -0.22) : pal.accentHover;
    var accentSoft = hasCustomColor ? c2sShadeHex(accent, 0.82) : pal.accentSoft;
    var navy = hasCustomColor ? (pal.dark ? c2sShadeHex(accent, 0.55) : c2sShadeHex(accent, -0.42)) : pal.navy;
    var headerBg = hasCustomColor
      ? 'linear-gradient(180deg, ' + c2sShadeHex(accent, 0.25) + ' 0%, ' + accent + ' 48%, ' + c2sShadeHex(accent, -0.18) + ' 52%, ' + c2sShadeHex(accent, -0.06) + ' 100%)'
      : pal.headerBg;
    var btnBg = hasCustomColor
      ? 'linear-gradient(180deg, ' + c2sShadeHex(accent, 0.35) + ' 0%, ' + accent + ' 49%, ' + c2sShadeHex(accent, -0.15) + ' 51%, ' + c2sShadeHex(accent, 0.08) + ' 100%)'
      : pal.btnBg;
    var btnBorder = hasCustomColor ? c2sShadeHex(accent, -0.3) : pal.btnBorder;

    var themeCss = [];
    if (themeKey !== 'cielo' || hasCustomColor) {
      themeCss.push(
        ':root {' +
          '--accent:' + accent + ';' +
          '--accent-hover:' + accentHover + ';' +
          '--accent-soft:' + accentSoft + ';' +
          '--text-navy:' + navy + ';' +
          '--aero-header-bg:' + headerBg + ';' +
          '--aero-btn-blue:' + btnBg + ';' +
          '--aero-btn-blue-hover:' + btnBg + ';' +
          (pal.dark ? '' : '--bg:' + pal.bg + ';') +
        '}'
      );
      themeCss.push(
        'header.site-header, .aero-header, .fg-topbar, .pw-header, .docs-header, .blog-header, .lh-banner, .de-header, .kb-header, .ba-header, .sl-topbar, .nb-header, .cv-header, .api-header, .sq-header, .v3-header, .wg-header, .re-header, .ab-header, .deck-header-colored {' +
          'background:' + headerBg + ' !important;' +
        '}'
      );
      if (!pal.dark) {
        themeCss.push(
          'body:not(.c2s-has-bg) {' +
            'background: linear-gradient(180deg, ' + c2sShadeHex(accent, 0.88) + ' 0%, ' + pal.bg + ' 100%) !important;' +
          '}'
        );
      }
      themeCss.push(
        '.aero-btn-blue, .c2s-btn-cta, .play-orb-btn, .wg-featured-btn {' +
          'background:' + btnBg + ' !important; border-color:' + btnBorder + ' !important;' +
        '}'
      );
      themeCss.push(
        '.track-row.active, .fg-item.active, .doc-nav a.active {' +
          'background:' + accentSoft + ' !important;' +
        '}'
      );
    }

    if (style.font && C2S_FONTS[style.font]) {
      themeCss.push(':root { --font-sans: ' + C2S_FONTS[style.font] + '; } html, body { font-family: ' + C2S_FONTS[style.font] + ' !important; }');
    }

    if (typeof style.radius === 'number' && isFinite(style.radius)) {
      var rPx = Math.max(0, Math.min(24, Math.round(style.radius)));
      themeCss.push(
        ':root { --radius: ' + rPx + 'px; }' +
        '.hero-deck, .playlist-card, .c2s-block, .c2s-cover-banner, .cover-box, .card, .photo-card, .blog-card, .kb-col, .wg-card, .fg-shell, .aero-card {' +
          'border-radius: ' + rPx + 'px !important;' +
        '}'
      );
    }

    if (style.buttons === 'planos') {
      root.setAttribute('data-c2s-buttons', 'planos');
    } else {
      root.removeAttribute('data-c2s-buttons');
    }

    var themeStyleEl = document.getElementById('c2s-theme-overrides');
    if (themeCss.length > 0) {
      if (!themeStyleEl) {
        themeStyleEl = document.createElement('style');
        themeStyleEl.id = 'c2s-theme-overrides';
        document.head.appendChild(themeStyleEl);
      }
      themeStyleEl.textContent = themeCss.join('\n');
    } else if (themeStyleEl) {
      themeStyleEl.remove();
    }

    // 3. Imágenes (portada y fondo)
    c2sApplyCover(images.cover || '', images.coverAlt || '');
    c2sApplyBackground(images.background || '');

    // 4. Bloques personalizados
    c2sRenderBlocks(cfg.blocks || []);

    // 5. Secciones: visibilidad y orden
    if (Array.isArray(cfg.sections) && cfg.sections.length > 0) {
      var hasExplicitFooter = cfg.sections.some(function (s) { return s.id === 'footer'; });
      var footerRule = cfg.sections.find(function (s) { return s.id === 'footer'; });
      var nativeFooter = document.querySelector('footer:not(#c2s-site-footer)');
      var autoFooter = document.getElementById('c2s-site-footer');
      if (hasExplicitFooter && !nativeFooter) {
        if (footerRule && footerRule.visible !== false) {
          if (!autoFooter) {
            autoFooter = document.createElement('footer');
            autoFooter.id = 'c2s-site-footer';
            autoFooter.className = 'c2s-site-footer';
            autoFooter.textContent = (texts.title || document.title || 'Mi sitio') + ' · Creado con Click2Site';
            document.body.appendChild(autoFooter);
          }
        } else if (autoFooter) {
          autoFooter.remove();
        }
      }

      var map = c2sResolveSectionElements();
      cfg.sections.forEach(function (sec, idx) {
        if (!sec || !sec.id) return;
        var el = null;
        if (sec.id.indexOf('blk-') === 0) {
          el = document.querySelector('[data-c2s-block-id="' + sec.id + '"]');
        } else {
          el = map[sec.id] || null;
        }
        if (!el) return;
        if (sec.visible === false && !sec.locked) {
          el.classList.add('c2s-section-hidden');
        } else {
          el.classList.remove('c2s-section-hidden');
        }
        if (sec.id === 'footer') {
          el.style.order = '100';
        } else {
          el.style.order = String(idx + 1);
        }
      });
    }

    // 6. CSS personalizado de experto
    var expertEl = document.getElementById('c2s-custom-css');
    if (typeof cfg.customCSS === 'string' && cfg.customCSS.trim() !== '') {
      if (!expertEl) {
        expertEl = document.createElement('style');
        expertEl.id = 'c2s-custom-css';
        document.head.appendChild(expertEl);
      }
      expertEl.textContent = cfg.customCSS.replace(/<\/style/gi, '');
    } else if (expertEl) {
      expertEl.remove();
    }

    if (c2sEditorMode) {
      c2sTagEditableElements();
      c2sHighlightSelected(c2sSelectedTarget);
    }
  }

  function c2sTagEditableElements() {
    var titleEl = document.getElementById('site-title');
    if (titleEl) titleEl.setAttribute('data-c2s-edit', 'title');
    var descEl = document.getElementById('site-description');
    if (descEl) descEl.setAttribute('data-c2s-edit', 'subtitle');
    var btnEl = c2sFindPrimaryButton();
    if (btnEl) btnEl.setAttribute('data-c2s-edit', 'buttonText');
    var coverBox = document.getElementById('cover-box') || document.getElementById('c2s-cover-banner');
    if (coverBox) coverBox.setAttribute('data-c2s-edit', 'cover');
  }

  function c2sRemoveInlineBar() {
    var bar = document.getElementById('c2s-inline-bar');
    if (bar) bar.remove();
  }

  function c2sHighlightSelected(target) {
    c2sSelectedTarget = target || '';
    document.querySelectorAll('.c2s-selected').forEach(function (el) {
      el.classList.remove('c2s-selected');
    });
    c2sRemoveInlineBar();
    if (!c2sEditorMode || !target) return;
    var el = document.querySelector('[data-c2s-edit="' + target + '"]');
    if (!el) return;
    el.classList.add('c2s-selected');

    if (target === 'title') {
      var rect = el.getBoundingClientRect();
      var bar = document.createElement('div');
      bar.id = 'c2s-inline-bar';
      bar.className = 'c2s-inline-bar';
      var top = Math.min(window.innerHeight - 38, Math.max(8, rect.bottom + 8));
      var left = Math.min(window.innerWidth - 210, Math.max(8, rect.left));
      bar.style.top = top + 'px';
      bar.style.left = left + 'px';
      var tCfg = (c2sActiveConfig && c2sActiveConfig.texts) || {};
      bar.innerHTML =
        '<button type="button" data-fmt="bold" class="' + (tCfg.titleBold ? 'active' : '') + '" title="Negrita">N</button>' +
        '<button type="button" data-fmt="italic" class="' + (tCfg.titleItalic ? 'active' : '') + '" title="Cursiva"><i>K</i></button>' +
        '<button type="button" data-fmt="smaller" title="Achicar">A−</button>' +
        '<button type="button" data-fmt="larger" title="Agrandar">A+</button>';
      bar.addEventListener('click', function (ev) {
        ev.stopPropagation();
        var btn = ev.target.closest('button[data-fmt]');
        if (!btn) return;
        window.parent.postMessage({ type: 'c2s-inline-format', action: btn.getAttribute('data-fmt') }, '*');
      });
      document.body.appendChild(bar);
    }
  }

  function c2sCollectAudit() {
    var titleEl = document.getElementById('site-title');
    var bodyFs = parseFloat(window.getComputedStyle(document.body).fontSize || '16') || 16;
    var minBtn = 44;
    var btns = document.querySelectorAll('a.aero-btn, button.aero-btn, .pill-btn, .play-orb-btn, .c2s-btn-cta');
    btns.forEach(function (b) {
      var r = b.getBoundingClientRect();
      if (r.width > 20 && r.height > 0 && r.height < minBtn) {
        minBtn = Math.round(r.height);
      }
    });
    return {
      bodyFontPx: Math.round(bodyFs),
      titleLength: titleEl ? titleEl.textContent.trim().length : 0,
      minButtonPx: minBtn,
      scrollOverflow: document.documentElement.scrollWidth > window.innerWidth + 12
    };
  }

  function c2sEnableEditorMode() {
    c2sEditorMode = true;
    document.body.classList.add('c2s-editor-mode');
    c2sTagEditableElements();

    if (!c2sListenerBound) {
      c2sListenerBound = true;
      document.addEventListener('click', function (ev) {
        if (!c2sEditorMode) return;
        if (ev.target.closest('#c2s-inline-bar')) return;
        var hit = ev.target.closest('[data-c2s-edit]');
        if (!hit) return;
        ev.preventDefault();
        ev.stopPropagation();
        var target = hit.getAttribute('data-c2s-edit');
        c2sHighlightSelected(target);
        if (window.parent && window.parent !== window) {
          window.parent.postMessage({ type: 'c2s-select', target: target }, '*');
        }
      }, true);

      window.addEventListener('message', function (ev) {
        if (ev.origin !== window.location.origin && ev.origin.indexOf('http://127.0.0.1:') !== 0) {
          return;
        }
        var msg = ev.data || {};
        if (msg.type === 'c2s-apply-custom' && msg.config) {
          applyCustomizations(msg.config);
          if (msg.selectedTarget !== undefined) {
            c2sHighlightSelected(msg.selectedTarget);
          }
        } else if (msg.type === 'c2s-highlight') {
          c2sHighlightSelected(msg.target || '');
        } else if (msg.type === 'c2s-audit-req') {
          if (window.parent && window.parent !== window) {
            window.parent.postMessage({ type: 'c2s-audit-res', audit: c2sCollectAudit() }, '*');
          }
        }
      });
    }

    if (window.parent && window.parent !== window) {
      window.parent.postMessage({
        type: 'c2s-ready',
        originals: c2sOriginals,
        audit: c2sCollectAudit()
      }, '*');
    }
  }

  async function initCustomizations() {
    c2sCaptureOriginals();
    try {
      var res = await fetch('./custom.json', { cache: 'no-cache' });
      if (res.ok) {
        var cfg = await res.json();
        applyCustomizations(cfg);
      }
    } catch (_) {
      // Sin custom.json: el sitio se ve exactamente con el estilo base de la plantilla.
    }
    try {
      var cssRes = await fetch('./custom.css', { cache: 'no-cache' });
      if (cssRes.ok) {
        var cssTxt = await cssRes.text();
        if (cssTxt && cssTxt.trim() && (!c2sActiveConfig || !c2sActiveConfig.customCSS)) {
          var el = document.getElementById('c2s-custom-css-file');
          if (!el) {
            el = document.createElement('style');
            el.id = 'c2s-custom-css-file';
            document.head.appendChild(el);
          }
          el.textContent = cssTxt.replace(/<\/style/gi, '');
        }
      }
    } catch (_) {}

    if (typeof window !== 'undefined' && /[?&]editor=1\b/.test(window.location.search || '')) {
      c2sEnableEditorMode();
    }
  }

  function splitTableRow(line) {
    var s = line.trim();
    if (s.charAt(0) === '|') s = s.slice(1);
    if (s.charAt(s.length - 1) === '|') s = s.slice(0, -1);
    return s.split('|').map(function (c) { return c.trim(); });
  }

  function isTableSeparator(line) {
    var trimmed = line.trim();
    if (trimmed.indexOf('|') < 0 && trimmed.indexOf('-') < 0) return false;
    var cells = splitTableRow(trimmed);
    if (cells.length === 0) return false;
    for (var i = 0; i < cells.length; i++) {
      if (!/^:?-{3,}:?$/.test(cells[i])) return false;
    }
    return true;
  }

  // Parser de Markdown a HTML seguro (sin dependencias externas, con tablas GFM
  // y bloqueo estricto de URLs javascript:).
  function parseMarkdown(md) {
    if (!md) return '';
    var lines = String(md).replace(/\r\n/g, '\n').split('\n');
    var html = [];
    var inCode = false;
    var codeBuf = [];
    var listType = null;

    function closeList() {
      if (listType) {
        html.push('</' + listType + '>');
        listType = null;
      }
    }

    function inlineFormat(text) {
      var s = escapeHtml(text);
      // Imágenes ![alt](src)
      s = s.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, function (_, alt, url) {
        var safe = escapeHtml(sanitizeUrl(url, true));
        return '<img src="' + safe + '" alt="' + alt + '" loading="lazy">';
      });
      // Enlaces [texto](url)
      s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, function (_, label, url) {
        var safe = escapeHtml(sanitizeUrl(url, false));
        if (safe === '#') {
          return '<span class="blocked-link">' + label + '</span>';
        }
        return '<a href="' + safe + '" target="_blank" rel="noopener noreferrer">' + label + '</a>';
      });
      // Código inline `code`
      s = s.replace(/`([^`]+)`/g, '<code>$1</code>');
      // Negrita **texto**
      s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
      // Cursiva *texto*
      s = s.replace(/\*([^*]+)\*/g, '<em>$1</em>');
      return s;
    }

    for (var i = 0; i < lines.length; i++) {
      var line = lines[i];
      if (line.trim().indexOf('```') === 0) {
        closeList();
        if (!inCode) {
          inCode = true;
          codeBuf = [];
        } else {
          html.push('<pre><code>' + escapeHtml(codeBuf.join('\n')) + '</code></pre>');
          inCode = false;
        }
        continue;
      }
      if (inCode) {
        codeBuf.push(line);
        continue;
      }

      var trimmed = line.trim();
      if (!trimmed) {
        closeList();
        continue;
      }

      // Tablas GFM: fila de encabezado + separador | --- | --- |
      if (trimmed.indexOf('|') >= 0 && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
        closeList();
        var headers = splitTableRow(trimmed);
        var aligns = splitTableRow(lines[i + 1]).map(function (sep) {
          var left = sep.charAt(0) === ':';
          var right = sep.charAt(sep.length - 1) === ':';
          if (left && right) return 'center';
          if (right) return 'right';
          return '';
        });
        html.push('<div class="table-wrap"><table><thead><tr>');
        for (var h = 0; h < headers.length; h++) {
          var aAttr = aligns[h] ? ' style="text-align:' + aligns[h] + '"' : '';
          html.push('<th' + aAttr + '>' + inlineFormat(headers[h]) + '</th>');
        }
        html.push('</tr></thead><tbody>');
        i += 2;
        while (i < lines.length && lines[i].trim() !== '' && lines[i].indexOf('|') >= 0) {
          var cols = splitTableRow(lines[i]);
          html.push('<tr>');
          for (var c = 0; c < headers.length; c++) {
            var caAttr = aligns[c] ? ' style="text-align:' + aligns[c] + '"' : '';
            html.push('<td' + caAttr + '>' + inlineFormat(cols[c] || '') + '</td>');
          }
          html.push('</tr>');
          i++;
        }
        html.push('</tbody></table></div>');
        i--; // compensar incremento del for
        continue;
      }

      var hMatch = trimmed.match(/^(#{1,6})\s+(.*)$/);
      if (hMatch) {
        closeList();
        var level = hMatch[1].length;
        html.push('<h' + level + '>' + inlineFormat(hMatch[2]) + '</h' + level + '>');
        continue;
      }

      if (/^---+$/.test(trimmed) || /^\*\*\*+$/.test(trimmed)) {
        closeList();
        html.push('<hr>');
        continue;
      }

      var ulMatch = trimmed.match(/^[-*+]\s+(.*)$/);
      if (ulMatch) {
        if (listType !== 'ul') {
          closeList();
          listType = 'ul';
          html.push('<ul>');
        }
        html.push('<li>' + inlineFormat(ulMatch[1]) + '</li>');
        continue;
      }

      var olMatch = trimmed.match(/^\d+\.\s+(.*)$/);
      if (olMatch) {
        if (listType !== 'ol') {
          closeList();
          listType = 'ol';
          html.push('<ol>');
        }
        html.push('<li>' + inlineFormat(olMatch[1]) + '</li>');
        continue;
      }

      var bqMatch = trimmed.match(/^>\s?(.*)$/);
      if (bqMatch) {
        closeList();
        html.push('<blockquote>' + inlineFormat(bqMatch[1]) + '</blockquote>');
        continue;
      }

      closeList();
      html.push('<p>' + inlineFormat(trimmed) + '</p>');
    }

    closeList();
    if (inCode) {
      html.push('<pre><code>' + escapeHtml(codeBuf.join('\n')) + '</code></pre>');
    }
    return html.join('\n');
  }

  var api = {
    escapeHtml: escapeHtml,
    sanitizeUrl: sanitizeUrl,
    formatBytes: formatBytes,
    initTheme: initTheme,
    applyTheme: applyTheme,
    loadContent: loadContent,
    applyCustomizations: applyCustomizations,
    parseMarkdown: parseMarkdown,
    renderMarkdown: parseMarkdown
  };

  global.Prompt2siteUtils = api;
  global.P2S = api;
})(typeof window !== 'undefined' ? window : globalThis);
