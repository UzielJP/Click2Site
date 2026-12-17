/* Sistema de 12 íconos en baldosa de vidrio Frutiger Aero (PDF 2 · Pág. 2)
 * Un solo estilo: baldosa redondeada de vidrio con reflejo superior, dibujo blanco y color según función. */
(function (global) {
  'use strict';

  const PALETTES = {
    gold:   { top: '#ffe478', mid: '#f3b229', bot: '#d4820a', border: '#b36b06' },
    blue:   { top: '#8bd0ff', mid: '#2f8fef', bot: '#1566ce', border: '#114d9e' },
    green:  { top: '#98ee6e', mid: '#45bb26', bot: '#259111', border: '#1c720c' },
    red:    { top: '#ff9687', mid: '#e54230', bot: '#be1f10', border: '#93160a' },
    orange: { top: '#ffd26a', mid: '#f4961e', bot: '#d46909', border: '#aa5005' },
    gray:   { top: '#dfe6ee', mid: '#a7b4c2', bot: '#7c8a9b', border: '#616e7e' }
  };

  const GLYPHS = {
    folder: {
      palette: 'gold',
      svg: '<path d="M16 22c0-2.2 1.8-4 4-4h9l4 4h11c2.2 0 4 1.8 4 4v18c0 2.2-1.8 4-4 4H20c-2.2 0-4-1.8-4-4V22z" fill="none" stroke="#fff" stroke-width="3.6" stroke-linejoin="round"/>'
    },
    style: {
      palette: 'blue',
      svg: '<rect x="16" y="16" width="32" height="32" rx="4" fill="none" stroke="#fff" stroke-width="3.6"/><line x1="16" y1="27" x2="48" y2="27" stroke="#fff" stroke-width="3.4"/><line x1="28" y1="27" x2="28" y2="48" stroke="#fff" stroke-width="3.4"/>'
    },
    review: {
      palette: 'green',
      svg: '<path d="M32 14l15 5v12c0 10-6.5 16.5-15 19-8.5-2.5-15-9-15-19V19l15-5z" fill="none" stroke="#fff" stroke-width="3.6" stroke-linejoin="round"/><polyline points="24 32 30 38 41 26" fill="none" stroke="#fff" stroke-width="3.8" stroke-linecap="round" stroke-linejoin="round"/>'
    },
    online: {
      palette: 'green',
      svg: '<circle cx="32" cy="32" r="16" fill="none" stroke="#fff" stroke-width="3.5"/><ellipse cx="32" cy="32" rx="8" ry="16" fill="none" stroke="#fff" stroke-width="3.2"/><line x1="16" y1="32" x2="48" y2="32" stroke="#fff" stroke-width="3.2"/>'
    },
    link: {
      palette: 'blue',
      svg: '<path d="M27 37l10-10" stroke="#fff" stroke-width="3.8" stroke-linecap="round"/><path d="M29 23l4-4a7 7 0 0 1 10 10l-4 4" fill="none" stroke="#fff" stroke-width="3.8" stroke-linecap="round"/><path d="M35 41l-4 4a7 7 0 0 1-10-10l4-4" fill="none" stroke="#fff" stroke-width="3.8" stroke-linecap="round"/>'
    },
    copy: {
      palette: 'blue',
      svg: '<rect x="25" y="23" width="21" height="24" rx="3" fill="none" stroke="#fff" stroke-width="3.5"/><path d="M20 40h-2a3 3 0 0 1-3-3V18a3 3 0 0 1 3-3h16a3 3 0 0 1 3 3v2" fill="none" stroke="#fff" stroke-width="3.5" stroke-linecap="round"/>'
    },
    open: {
      palette: 'green',
      svg: '<path d="M36 17h11v11" fill="none" stroke="#fff" stroke-width="3.8" stroke-linecap="round" stroke-linejoin="round"/><line x1="30" y1="34" x2="47" y2="17" stroke="#fff" stroke-width="3.8" stroke-linecap="round"/><path d="M44 35v9a3 3 0 0 1-3 3H20a3 3 0 0 1-3-3V23a3 3 0 0 1 3-3h9" fill="none" stroke="#fff" stroke-width="3.6" stroke-linecap="round"/>'
    },
    power: {
      palette: 'red',
      svg: '<line x1="32" y1="15" x2="32" y2="31" stroke="#fff" stroke-width="4" stroke-linecap="round"/><path d="M22 21a14 14 0 1 0 20 0" fill="none" stroke="#fff" stroke-width="3.8" stroke-linecap="round"/>'
    },
    help: {
      palette: 'orange',
      svg: '<circle cx="32" cy="32" r="16" fill="none" stroke="#fff" stroke-width="3.4"/><path d="M27.5 26.5a5 5 0 0 1 9.5 1.5c0 3-4.5 4-4.5 7" fill="none" stroke="#fff" stroke-width="3.6" stroke-linecap="round"/><circle cx="32.5" cy="41.5" r="2.2" fill="#fff"/>'
    },
    server: {
      palette: 'gray',
      svg: '<rect x="16" y="18" width="32" height="12" rx="3" fill="none" stroke="#fff" stroke-width="3.4"/><rect x="16" y="34" width="32" height="12" rx="3" fill="none" stroke="#fff" stroke-width="3.4"/><circle cx="23" cy="24" r="2" fill="#fff"/><circle cx="23" cy="40" r="2" fill="#fff"/>'
    },
    web: {
      palette: 'blue',
      svg: '<rect x="15" y="17" width="34" height="30" rx="4" fill="none" stroke="#fff" stroke-width="3.5"/><line x1="15" y1="26" x2="49" y2="26" stroke="#fff" stroke-width="3.2"/><circle cx="21" cy="21.5" r="1.5" fill="#fff"/><circle cx="26.5" cy="21.5" r="1.5" fill="#fff"/>'
    },
    lock: {
      palette: 'orange',
      svg: '<rect x="19" y="29" width="26" height="18" rx="3.5" fill="none" stroke="#fff" stroke-width="3.6"/><path d="M24 29v-5a8 8 0 0 1 16 0v5" fill="none" stroke="#fff" stroke-width="3.6" stroke-linecap="round"/>'
    }
  };

  let uid = 0;

  function renderGlassTile(name, size) {
    const def = GLYPHS[name] || GLYPHS.online;
    const pal = PALETTES[def.palette] || PALETTES.blue;
    const sz = size || 40;
    const id = 'gt_' + (++uid);
    return (
      '<svg class="glass-tile" width="' + sz + '" height="' + sz + '" viewBox="0 0 64 64" aria-hidden="true">' +
        '<defs>' +
          '<linearGradient id="' + id + '_bg" x1="0" y1="0" x2="0" y2="1">' +
            '<stop offset="0%" stop-color="' + pal.top + '"/>' +
            '<stop offset="52%" stop-color="' + pal.mid + '"/>' +
            '<stop offset="100%" stop-color="' + pal.bot + '"/>' +
          '</linearGradient>' +
          '<linearGradient id="' + id + '_gl" x1="0" y1="0" x2="0" y2="1">' +
            '<stop offset="0%" stop-color="#ffffff" stop-opacity="0.72"/>' +
            '<stop offset="100%" stop-color="#ffffff" stop-opacity="0.08"/>' +
          '</linearGradient>' +
        '</defs>' +
        '<rect x="3" y="3" width="58" height="58" rx="14" fill="url(#' + id + '_bg)" stroke="' + pal.border + '" stroke-width="2.2"/>' +
        '<path d="M6 16 C6 9 10 6 17 6 L47 6 C54 6 58 9 58 16 L58 29 C45 34 19 34 6 29 Z" fill="url(#' + id + '_gl)"/>' +
        '<rect x="4.5" y="4.5" width="55" height="55" rx="12.5" fill="none" stroke="#ffffff" stroke-opacity="0.45" stroke-width="1.2"/>' +
        def.svg +
      '</svg>'
    );
  }

  function hydrateIcons(root) {
    (root || document).querySelectorAll('[data-icon]').forEach(function (el) {
      const name = el.getAttribute('data-icon');
      const size = Number(el.getAttribute('data-size') || 36);
      el.innerHTML = renderGlassTile(name, size);
    });
  }

  global.P2SIcons = {
    render: renderGlassTile,
    hydrate: hydrateIcons
  };
})(window);
