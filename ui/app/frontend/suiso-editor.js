/* Suisō Visual Editor — funciona 100% por sí solo (vista previa instantánea + exportación HTML/JSON/CSS)
 * y también conecta sin fricción con sitios reales en Mis sitios o cualquier carpeta (vía C2SEditor).
 */
(function (global) {
  'use strict';

  const DRAFT_KEY = 'suiso_visual_editor_draft_v2';
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s == null ? '' : s)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

  const PALETTES = [
    { id: 'cielo',     label: 'Cielo',     accent: '#1a7de0', grad: 'linear-gradient(135deg,#47b2f8,#1670cb)', bg: 'linear-gradient(180deg,#eef8ff,#f8fcff)' },
    { id: 'menta',     label: 'Menta',     accent: '#2ea546', grad: 'linear-gradient(135deg,#66d76c,#27983b)', bg: 'linear-gradient(180deg,#effdf2,#f9fffb)' },
    { id: 'atardecer', label: 'Atardecer', accent: '#e05848', grad: 'linear-gradient(135deg,#fba044,#dc4367)', bg: 'linear-gradient(180deg,#fff5ee,#fffaf7)' },
    { id: 'uva',       label: 'Uva',       accent: '#7c48dd', grad: 'linear-gradient(135deg,#a97cf8,#6b35cc)', bg: 'linear-gradient(180deg,#f5f0ff,#fbf9ff)' },
    { id: 'grafito',   label: 'Grafito',   accent: '#54687d', grad: 'linear-gradient(135deg,#7c90a6,#48596b)', bg: 'linear-gradient(180deg,#f1f5f9,#fafbfd)' },
    { id: 'noche',     label: 'Noche',     accent: '#3b8ef0', grad: 'linear-gradient(135deg,#1d4577,#0f2648)', bg: 'linear-gradient(180deg,#11243f,#173256)', dark: true }
  ];

  const FONTS = [
    { id: 'redonda', label: 'Redonda', stack: '"Trebuchet MS","Segoe UI",sans-serif' },
    { id: 'clasica', label: 'Clásica', stack: 'Georgia,"Times New Roman",serif' },
    { id: 'moderna', label: 'Moderna', stack: '"Segoe UI",-apple-system,BlinkMacSystemFont,Arial,sans-serif' }
  ];

  const COVERS = [
    { id: '',               label: 'Por defecto', grad: '' },
    { id: 'preset:lagoon',  label: 'Laguna Aero', grad: 'linear-gradient(135deg,#8ee6ff 0%,#48b9f2 46%,#69d490 100%)' },
    { id: 'preset:sunset',  label: 'Atardecer',   grad: 'linear-gradient(135deg,#fcaa58 0%,#ec5d6f 54%,#b83c8d 100%)' },
    { id: 'preset:meadow',  label: 'Pradera',     grad: 'linear-gradient(160deg,#8fd8ff 0%,#bcecff 46%,#70cb68 78%,#3ea246 100%)' },
    { id: 'preset:horizon', label: 'Horizonte',   grad: 'linear-gradient(160deg,#febe6d 0%,#f08c54 44%,#3c7db8 78%,#1e5388 100%)' },
    { id: 'preset:sky',     label: 'Bruma',       grad: 'linear-gradient(160deg,#e4f1fe 0%,#bad9f5 48%,#7b99b7 100%)' },
    { id: 'preset:dusk',    label: 'Coral',       grad: 'linear-gradient(135deg,#fbad60 0%,#e75c7d 56%,#ad3a88 100%)' }
  ];

  function defaultConfig() {
    return {
      version: 1,
      texts: {
        title: 'Mi página Suisō',
        subtitle: 'Fotos, apuntes y archivos organizados en un lugar limpio y privado.',
        buttonText: 'Explorar archivos',
        titleBold: true,
        titleItalic: false,
        titleScale: 100
      },
      style: {
        theme: 'cielo',
        font: 'redonda',
        radius: 14,
        buttons: 'brillantes',
        customColor: ''
      },
      images: {
        cover: 'preset:lagoon',
        coverAlt: 'Portada de mi página',
        background: ''
      },
      sections: [
        { id: 'header', label: 'Encabezado', visible: true, locked: true },
        { id: 'cover',  label: 'Portada visual', visible: true },
        { id: 'main',   label: 'Contenido principal', visible: true },
        { id: 'action', label: 'Botón principal', visible: true },
        { id: 'footer', label: 'Pie de página', visible: true }
      ],
      blocks: [
        {
          id: 'blk-intro',
          type: 'text',
          title: 'Bienvenido',
          body: 'Esta página funciona sin dependencias externas ni rastreo. Podés editar cualquier texto, cambiar la paleta y exportar el resultado cuando quieras.',
          visible: true
        }
      ],
      customCSS: ''
    };
  }

  function clone(v) { return JSON.parse(JSON.stringify(v)); }

  const st = {
    cfg: defaultConfig(),
    tab: 'textos', // 'textos' | 'estilo' | 'imagenes' | 'secciones' | 'css'
    viewport: 'desktop', // 'desktop' | 'tablet' | 'mobile'
    undo: [],
    redo: [],
    sites: [],
    focusField: 'title'
  };

  function loadDraft() {
    try {
      const raw = JSON.parse(localStorage.getItem(DRAFT_KEY) || 'null');
      if (raw && raw.texts && raw.style) {
        st.cfg = Object.assign(defaultConfig(), raw);
        st.cfg.texts = Object.assign(defaultConfig().texts, raw.texts);
        st.cfg.style = Object.assign(defaultConfig().style, raw.style);
        st.cfg.images = Object.assign(defaultConfig().images, raw.images);
        if (!Array.isArray(st.cfg.sections) || !st.cfg.sections.length) st.cfg.sections = defaultConfig().sections;
        if (!Array.isArray(st.cfg.blocks)) st.cfg.blocks = [];
      }
    } catch (_) {}
  }

  function saveDraft() {
    try { localStorage.setItem(DRAFT_KEY, JSON.stringify(st.cfg)); } catch (_) {}
  }

  function toast(msg) {
    if (global.__SUISO_APP__ && global.__SUISO_APP__.showToast) global.__SUISO_APP__.showToast(msg);
  }

  function mutate(fn, skipHistory) {
    if (!skipHistory) {
      st.undo.push(clone(st.cfg));
      if (st.undo.length > 40) st.undo.shift();
      st.redo = [];
    }
    fn(st.cfg);
    saveDraft();
    updatePreviewOnly();
    syncHistoryButtons();
  }

  function doUndo() {
    if (!st.undo.length) return;
    st.redo.push(clone(st.cfg));
    st.cfg = st.undo.pop();
    saveDraft();
    render();
    toast('Cambio deshecho');
  }

  function doRedo() {
    if (!st.redo.length) return;
    st.undo.push(clone(st.cfg));
    st.cfg = st.redo.pop();
    saveDraft();
    render();
    toast('Cambio rehecho');
  }

  function syncHistoryButtons() {
    const u = $('sve-undo');
    const r = $('sve-redo');
    if (u) u.disabled = st.undo.length === 0;
    if (r) r.disabled = st.redo.length === 0;
  }

  function getPalette(cfg) {
    const p = PALETTES.find((x) => x.id === (cfg.style.theme || 'cielo')) || PALETTES[0];
    if (cfg.style.customColor && /^#[0-9a-f]{6}$/i.test(cfg.style.customColor)) {
      return Object.assign({}, p, {
        accent: cfg.style.customColor,
        grad: 'linear-gradient(135deg,' + cfg.style.customColor + ',#104d86)'
      });
    }
    return p;
  }

  function getFontStack(cfg) {
    const f = FONTS.find((x) => x.id === (cfg.style.font || 'redonda')) || FONTS[0];
    return f.stack;
  }

  function coverStyleFor(val, fallbackGrad) {
    if (!val) return fallbackGrad;
    const preset = COVERS.find((c) => c.id === val);
    if (preset && preset.grad) return preset.grad;
    if (/^(data:image\/|https?:\/\/|\/)/.test(val)) {
      return 'url("' + val.replace(/"/g, '%22') + '") center/cover no-repeat';
    }
    return fallbackGrad;
  }

  function buildGeneratedCSS(cfg) {
    const pal = getPalette(cfg);
    const font = getFontStack(cfg);
    const rad = Math.max(0, Math.min(24, Number(cfg.style.radius ?? 14)));
    const scale = Math.max(80, Math.min(140, Number(cfg.texts.titleScale ?? 100))) / 100;
    const btnBg = cfg.style.buttons === 'planos'
      ? pal.accent
      : 'linear-gradient(180deg,rgba(255,255,255,.42) 0%,' + pal.accent + ' 49%,' + pal.accent + ' 100%)';
    return [
      '/* Generado por Suisō Editor visual (cero CDN) */',
      ':root {',
      '  --suiso-accent: ' + pal.accent + ';',
      '  --suiso-font: ' + font + ';',
      '  --suiso-radius: ' + rad + 'px;',
      '  --suiso-title-scale: ' + scale.toFixed(2) + ';',
      '  --suiso-btn-bg: ' + btnBg + ';',
      '}',
      cfg.customCSS ? '\n/* CSS personalizado */\n' + cfg.customCSS : ''
    ].join('\n');
  }

  function buildPreviewMarkup(cfg, interactive) {
    const pal = getPalette(cfg);
    const font = getFontStack(cfg);
    const rad = Math.max(0, Math.min(24, Number(cfg.style.radius ?? 14)));
    const scale = Math.max(80, Math.min(140, Number(cfg.texts.titleScale ?? 100))) / 100;
    const titleWeight = cfg.texts.titleBold ? '800' : '500';
    const titleStyle = cfg.texts.titleItalic ? 'italic' : 'normal';
    const textColor = pal.dark ? '#eef7ff' : '#173b59';
    const mutedColor = pal.dark ? '#9fc0de' : '#5e7c94';
    const cardBg = pal.dark ? 'rgba(22,45,77,.88)' : 'rgba(255,255,255,.94)';
    const cardBorder = pal.dark ? 'rgba(130,185,240,.28)' : '#c7deec';
    const btnStyle = cfg.style.buttons === 'planos'
      ? 'background:' + pal.accent + ';box-shadow:0 2px 6px rgba(0,0,0,.18);border:1px solid rgba(0,0,0,.12);'
      : 'background:linear-gradient(180deg,rgba(255,255,255,.42) 0%,rgba(255,255,255,.08) 48%,rgba(0,0,0,.08) 50%,rgba(255,255,255,.16) 100%),' + pal.accent + ';box-shadow:inset 0 1px rgba(255,255,255,.75),0 3px 8px rgba(10,50,95,.25);border:1px solid rgba(0,0,0,.18);';
    const coverBg = coverStyleFor(cfg.images.cover, pal.grad);
    const pageBg = cfg.images.background ? coverStyleFor(cfg.images.background, pal.bg) : pal.bg;

    const clickAttr = (target) => interactive ? ' data-sve-pick="' + target + '"' : '';
    const blocksHTML = (cfg.blocks || []).filter((b) => b.visible !== false).map((b) => {
      if (b.type === 'divider') {
        return '<hr style="border:0;border-top:1px solid ' + cardBorder + ';margin:12px 0">';
      }
      if (b.type === 'button') {
        const href = b.buttonUrl && /^https?:\/\//i.test(b.buttonUrl) ? b.buttonUrl : '#';
        return '<div style="text-align:center;margin:10px 0"><a href="' + esc(href) + '" onclick="return false" style="display:inline-block;padding:10px 22px;border-radius:' + Math.max(6, rad) + 'px;color:#fff;font-weight:700;text-decoration:none;' + btnStyle + '">' + esc(b.buttonLabel || 'Abrir enlace') + '</a></div>';
      }
      if (b.type === 'photo') {
        const imgBg = b.image ? coverStyleFor(b.image, pal.grad) : pal.grad;
        return '<article style="padding:12px;border-radius:' + rad + 'px;background:' + cardBg + ';border:1px solid ' + cardBorder + ';margin-top:10px">' +
          '<div style="height:120px;border-radius:' + Math.max(4, rad - 4) + 'px;background:' + imgBg + ';display:grid;place-items:center;color:#fff;font-weight:700">' + (b.image ? '' : '🖼️ ' + esc(b.title || 'Foto')) + '</div>' +
          (b.title ? '<h4 style="margin:8px 0 2px;font-size:14px">' + esc(b.title) + '</h4>' : '') +
          (b.body ? '<p style="margin:0;font-size:12px;color:' + mutedColor + '">' + esc(b.body) + '</p>' : '') +
        '</article>';
      }
      if (b.type === 'links') {
        const items = (b.links || [{ label: 'Mi sitio', url: 'https://ejemplo.com' }]).map((l) =>
          '<a href="' + esc(l.url || '#') + '" onclick="return false" style="display:flex;justify-content:space-between;align-items:center;padding:9px 12px;border-radius:' + Math.max(6, rad - 4) + 'px;background:' + (pal.dark ? 'rgba(255,255,255,.06)' : '#f2f9fe') + ';border:1px solid ' + cardBorder + ';color:' + textColor + ';text-decoration:none;font-size:12.5px;font-weight:600"><span>' + esc(l.label || 'Enlace') + '</span><span>↗</span></a>'
        ).join('');
        return '<article style="padding:14px;border-radius:' + rad + 'px;background:' + cardBg + ';border:1px solid ' + cardBorder + ';margin-top:10px">' +
          (b.title ? '<h4 style="margin:0 0 8px;font-size:14px">' + esc(b.title) + '</h4>' : '') +
          '<div style="display:grid;gap:6px">' + items + '</div></article>';
      }
      return '<article style="padding:14px;border-radius:' + rad + 'px;background:' + cardBg + ';border:1px solid ' + cardBorder + ';margin-top:10px">' +
        (b.title ? '<h4 style="margin:0 0 5px;font-size:15px">' + esc(b.title) + '</h4>' : '') +
        '<p style="margin:0;font-size:12.5px;line-height:1.55;color:' + mutedColor + '">' + esc(b.body || '') + '</p></article>';
    }).join('');

    const sectionRender = {
      header: () =>
        '<header class="sve-p-hero" style="padding:26px 20px;border-radius:' + rad + 'px;background:' + pal.grad + ';color:#fff;text-align:center;box-shadow:inset 0 1px rgba(255,255,255,.55),0 6px 18px rgba(10,55,105,.2)">' +
          '<h2' + clickAttr('title') + ' style="margin:0;font-size:' + Math.round(26 * scale) + 'px;font-weight:' + titleWeight + ';font-style:' + titleStyle + ';color:#fff;text-shadow:0 1px 3px rgba(0,0,0,.3);cursor:' + (interactive ? 'pointer' : 'default') + '">' + esc(cfg.texts.title || 'Sin título') + '</h2>' +
          '<p' + clickAttr('subtitle') + ' style="margin:8px auto 0;max-width:520px;font-size:13px;color:rgba(255,255,255,.92);cursor:' + (interactive ? 'pointer' : 'default') + '">' + esc(cfg.texts.subtitle || '') + '</p>' +
        '</header>',
      cover: () =>
        '<div' + clickAttr('cover') + ' style="height:112px;margin-top:12px;border-radius:' + rad + 'px;background:' + coverBg + ';border:1px solid ' + cardBorder + ';display:flex;align-items:flex-end;padding:10px 14px;cursor:' + (interactive ? 'pointer' : 'default') + '">' +
          '<span style="padding:3px 10px;border-radius:12px;background:rgba(12,35,62,.55);color:#fff;font-size:11px;backdrop-filter:blur(4px)">' + esc(cfg.images.coverAlt || 'Portada visual') + '</span>' +
        '</div>',
      main: () =>
        '<div style="display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px;margin-top:12px">' +
          [['📁', 'Archivos', 'Organizados'], ['🖼️', 'Galería', 'Vista rápida'], ['📝', 'Notas', 'Sin rastreo']].map(([ic, t, s]) =>
            '<div style="padding:12px;border-radius:' + rad + 'px;background:' + cardBg + ';border:1px solid ' + cardBorder + ';text-align:center">' +
              '<div style="font-size:22px">' + ic + '</div>' +
              '<strong style="display:block;margin-top:4px;font-size:12.5px">' + t + '</strong>' +
              '<small style="color:' + mutedColor + ';font-size:10.5px">' + s + '</small>' +
            '</div>'
          ).join('') +
        '</div>' + blocksHTML,
      action: () =>
        '<div style="text-align:center;margin-top:14px">' +
          '<button type="button"' + clickAttr('buttonText') + ' style="padding:10px 24px;border-radius:' + Math.max(8, rad) + 'px;color:#fff;font-weight:700;font-size:13px;cursor:pointer;' + btnStyle + '">' + esc(cfg.texts.buttonText || 'Explorar') + '</button>' +
        '</div>',
      footer: () =>
        '<footer style="margin-top:16px;padding-top:10px;border-top:1px solid ' + cardBorder + ';text-align:center;font-size:11px;color:' + mutedColor + '">Creado con Suisō · 100% local y sin rastreo</footer>'
    };

    const bodySections = (cfg.sections || [])
      .filter((s) => s.visible !== false && sectionRender[s.id])
      .map((s) => sectionRender[s.id]())
      .join('');

    const customStyleTag = cfg.customCSS ? '<style>' + cfg.customCSS.replace(/<\/style>/gi, '') + '</style>' : '';
    return customStyleTag +
      '<div class="sve-page-root" style="min-height:100%;padding:18px;font-family:' + font + ';color:' + textColor + ';background:' + pageBg + ';border-radius:' + Math.max(8, rad) + 'px">' +
        bodySections +
      '</div>';
  }

  function buildStandaloneHTML(cfg) {
    const title = cfg.texts.title || 'Mi página Suisō';
    return '<!doctype html>\n<html lang="es">\n<head>\n<meta charset="utf-8">\n<meta name="viewport" content="width=device-width,initial-scale=1">\n<title>' + esc(title) + '</title>\n<style>body{margin:0;padding:20px;background:#e8f5fd;box-sizing:border-box}*{box-sizing:border-box}main{max-width:860px;margin:0 auto}</style>\n</head>\n<body>\n<main>' +
      buildPreviewMarkup(cfg, false) +
      '</main>\n</body>\n</html>\n';
  }

  function downloadFile(content, name, mime) {
    const blob = new Blob([content], { type: mime });
    const a = document.createElement('a');
    const url = URL.createObjectURL(blob);
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  function updatePreviewOnly() {
    const stage = $('sve-preview-canvas');
    if (!stage) return;
    stage.innerHTML = buildPreviewMarkup(st.cfg, true);
    wirePreviewClicks(stage);
  }

  function wirePreviewClicks(stage) {
    stage.querySelectorAll('[data-sve-pick]').forEach((el) => {
      el.onclick = () => {
        const tgt = el.getAttribute('data-sve-pick');
        if (tgt === 'cover') {
          st.tab = 'imagenes';
          renderControls();
          return;
        }
        st.tab = 'textos';
        st.focusField = tgt;
        renderControls();
        const inp = $('sve-in-' + tgt);
        if (inp) { inp.focus(); inp.select(); }
      };
    });
  }

  function renderControls() {
    const tabsEl = $('sve-tabs');
    const bodyEl = $('sve-controls-body');
    if (!tabsEl || !bodyEl) return;

    const tabs = [
      ['textos', 'Textos'],
      ['estilo', 'Estilo'],
      ['imagenes', 'Portada'],
      ['secciones', 'Bloques'],
      ['css', 'CSS']
    ];
    tabsEl.innerHTML = tabs.map(([id, lbl]) =>
      '<button type="button" class="sve-tab ' + (st.tab === id ? 'active' : '') + '" data-sve-tab="' + id + '">' + lbl + '</button>'
    ).join('');
    tabsEl.querySelectorAll('[data-sve-tab]').forEach((b) => {
      b.onclick = () => { st.tab = b.getAttribute('data-sve-tab'); renderControls(); };
    });

    const cfg = st.cfg;
    if (st.tab === 'textos') {
      bodyEl.innerHTML =
        '<div class="sve-field"><label for="sve-in-title">Título principal</label><input id="sve-in-title" class="suiso-input" type="text" value="' + esc(cfg.texts.title) + '"></div>' +
        '<div class="sve-field"><label for="sve-in-subtitle">Subtítulo / descripción</label><textarea id="sve-in-subtitle" class="suiso-input" rows="3">' + esc(cfg.texts.subtitle) + '</textarea></div>' +
        '<div class="sve-field"><label for="sve-in-buttonText">Texto del botón principal</label><input id="sve-in-buttonText" class="suiso-input" type="text" value="' + esc(cfg.texts.buttonText) + '"></div>' +
        '<div class="sve-field"><label>Formato del título</label><div class="sve-inline">' +
          '<button type="button" id="sve-bold" class="btn small ' + (cfg.texts.titleBold ? 'primary' : '') + '"><b>B</b> Negrita</button>' +
          '<button type="button" id="sve-italic" class="btn small ' + (cfg.texts.titleItalic ? 'primary' : '') + '"><i>I</i> Cursiva</button>' +
        '</div></div>' +
        '<div class="sve-field"><label for="sve-scale">Tamaño del título: <strong id="sve-scale-val">' + (cfg.texts.titleScale || 100) + '%</strong></label>' +
          '<input id="sve-scale" type="range" min="80" max="140" value="' + (cfg.texts.titleScale || 100) + '"></div>' +
        '<p class="panel-sub" style="margin-top:8px">Tip: también podés tocar directamente el título, subtítulo o botón en la vista previa para editarlos.</p>';

      $('sve-in-title').oninput = (e) => mutate((c) => { c.texts.title = e.target.value; }, true);
      $('sve-in-title').onchange = () => mutate(() => {}, false);
      $('sve-in-subtitle').oninput = (e) => mutate((c) => { c.texts.subtitle = e.target.value; }, true);
      $('sve-in-buttonText').oninput = (e) => mutate((c) => { c.texts.buttonText = e.target.value; }, true);
      $('sve-bold').onclick = () => { mutate((c) => { c.texts.titleBold = !c.texts.titleBold; }); renderControls(); };
      $('sve-italic').onclick = () => { mutate((c) => { c.texts.titleItalic = !c.texts.titleItalic; }); renderControls(); };
      $('sve-scale').oninput = (e) => {
        const v = Number(e.target.value);
        $('sve-scale-val').textContent = v + '%';
        mutate((c) => { c.texts.titleScale = v; }, true);
      };
      return;
    }

    if (st.tab === 'estilo') {
      bodyEl.innerHTML =
        '<div class="sve-field"><label>Paleta de colores</label><div class="sve-swatches">' +
          PALETTES.map((p) =>
            '<button type="button" class="sve-swatch ' + (cfg.style.theme === p.id && !cfg.style.customColor ? 'active' : '') + '" data-sve-theme="' + p.id + '" title="' + p.label + '"><span style="background:' + p.grad + '"></span><small>' + p.label + '</small></button>'
          ).join('') +
        '</div></div>' +
        '<div class="sve-field"><label>Color propio (opcional)</label><div class="sve-inline">' +
          '<input id="sve-color" type="color" value="' + esc(cfg.style.customColor || getPalette(cfg).accent) + '" style="width:44px;height:34px;border:1px solid #aac7dc;border-radius:8px;padding:2px;background:#fff">' +
          '<button type="button" id="sve-color-clear" class="btn small">Usar color de paleta</button>' +
        '</div></div>' +
        '<div class="sve-field"><label>Tipografía</label><div class="seg-control">' +
          FONTS.map((f) => '<button type="button" data-sve-font="' + f.id + '" class="' + (cfg.style.font === f.id ? 'active' : '') + '">' + f.label + '</button>').join('') +
        '</div></div>' +
        '<div class="sve-field"><label for="sve-radius">Redondez de esquinas: <strong id="sve-radius-val">' + (cfg.style.radius ?? 14) + ' px</strong></label>' +
          '<input id="sve-radius" type="range" min="0" max="24" value="' + (cfg.style.radius ?? 14) + '"></div>' +
        '<div class="sve-field"><label>Estilo de botones</label><div class="seg-control">' +
          '<button type="button" data-sve-btn="brillantes" class="' + (cfg.style.buttons !== 'planos' ? 'active' : '') + '">Brillantes · Aqua</button>' +
          '<button type="button" data-sve-btn="planos" class="' + (cfg.style.buttons === 'planos' ? 'active' : '') + '">Planos</button>' +
        '</div></div>';

      bodyEl.querySelectorAll('[data-sve-theme]').forEach((b) => {
        b.onclick = () => { mutate((c) => { c.style.theme = b.getAttribute('data-sve-theme'); c.style.customColor = ''; }); renderControls(); };
      });
      $('sve-color').oninput = (e) => mutate((c) => { c.style.customColor = e.target.value; }, true);
      $('sve-color-clear').onclick = () => { mutate((c) => { c.style.customColor = ''; }); renderControls(); };
      bodyEl.querySelectorAll('[data-sve-font]').forEach((b) => {
        b.onclick = () => { mutate((c) => { c.style.font = b.getAttribute('data-sve-font'); }); renderControls(); };
      });
      $('sve-radius').oninput = (e) => {
        const v = Number(e.target.value);
        $('sve-radius-val').textContent = v + ' px';
        mutate((c) => { c.style.radius = v; }, true);
      };
      bodyEl.querySelectorAll('[data-sve-btn]').forEach((b) => {
        b.onclick = () => { mutate((c) => { c.style.buttons = b.getAttribute('data-sve-btn'); }); renderControls(); };
      });
      return;
    }

    if (st.tab === 'imagenes') {
      bodyEl.innerHTML =
        '<div class="sve-field"><label>Portada Frutiger Aero</label><div class="sve-cover-grid">' +
          COVERS.map((cv) =>
            '<button type="button" class="sve-cover-opt ' + ((cfg.images.cover || '') === cv.id ? 'active' : '') + '" data-sve-cover="' + esc(cv.id) + '">' +
              '<span style="background:' + (cv.grad || getPalette(cfg).grad) + '"></span><small>' + cv.label + '</small>' +
            '</button>'
          ).join('') +
        '</div></div>' +
        '<div class="sve-field"><label>O subí una foto propia desde tu compu</label>' +
          '<input id="sve-upload-cover" type="file" accept="image/*" class="suiso-input" style="padding:6px"></div>' +
        '<div class="sve-field"><label for="sve-cover-alt">Texto sobre la portada</label>' +
          '<input id="sve-cover-alt" class="suiso-input" type="text" value="' + esc(cfg.images.coverAlt || '') + '"></div>';

      bodyEl.querySelectorAll('[data-sve-cover]').forEach((b) => {
        b.onclick = () => { mutate((c) => { c.images.cover = b.getAttribute('data-sve-cover'); }); renderControls(); };
      });
      $('sve-cover-alt').oninput = (e) => mutate((c) => { c.images.coverAlt = e.target.value; }, true);
      $('sve-upload-cover').onchange = (e) => {
        const file = e.target.files && e.target.files[0];
        if (!file) return;
        const fr = new FileReader();
        fr.onload = () => {
          mutate((c) => { c.images.cover = String(fr.result || ''); });
          toast('Imagen cargada en la portada');
        };
        fr.readAsDataURL(file);
      };
      return;
    }

    if (st.tab === 'secciones') {
      const secRows = (cfg.sections || []).map((s, idx) =>
        '<div class="sve-sec-row">' +
          '<label><input type="checkbox" data-sve-sec-vis="' + idx + '" ' + (s.visible !== false ? 'checked' : '') + ' ' + (s.locked ? 'disabled' : '') + '> <span>' + esc(s.label) + '</span></label>' +
          '<div class="sve-sec-btns">' +
            '<button type="button" class="btn small" data-sve-sec-up="' + idx + '" ' + (idx === 0 ? 'disabled' : '') + ' title="Subir">↑</button>' +
            '<button type="button" class="btn small" data-sve-sec-dn="' + idx + '" ' + (idx === cfg.sections.length - 1 ? 'disabled' : '') + ' title="Bajar">↓</button>' +
          '</div>' +
        '</div>'
      ).join('');

      const blkRows = (cfg.blocks || []).map((b, idx) =>
        '<div class="sve-blk-card">' +
          '<div class="sve-blk-head"><strong>' + esc(b.type.toUpperCase() + (b.title ? ' · ' + b.title : '')) + '</strong>' +
          '<button type="button" class="btn small danger" data-sve-blk-del="' + idx + '">Quitar</button></div>' +
          (b.type !== 'divider' ? '<input class="suiso-input" data-sve-blk-title="' + idx + '" placeholder="Título" value="' + esc(b.title || '') + '">' : '') +
          (b.type === 'text' || b.type === 'photo' ? '<textarea class="suiso-input" rows="2" data-sve-blk-body="' + idx + '" placeholder="Contenido…">' + esc(b.body || '') + '</textarea>' : '') +
          (b.type === 'button' ? '<input class="suiso-input" data-sve-blk-blbl="' + idx + '" placeholder="Texto del botón" value="' + esc(b.buttonLabel || '') + '">' : '') +
        '</div>'
      ).join('');

      bodyEl.innerHTML =
        '<div class="sve-field"><label>Orden y visibilidad de secciones</label><div class="sve-sec-list">' + secRows + '</div></div>' +
        '<div class="sve-field"><label>Agregar bloque propio</label><div class="sve-inline" style="flex-wrap:wrap">' +
          '<button type="button" class="btn small" data-sve-add="text">＋ Texto</button>' +
          '<button type="button" class="btn small" data-sve-add="photo">＋ Foto</button>' +
          '<button type="button" class="btn small" data-sve-add="button">＋ Botón</button>' +
          '<button type="button" class="btn small" data-sve-add="links">＋ Enlaces</button>' +
          '<button type="button" class="btn small" data-sve-add="divider">＋ Separador</button>' +
        '</div></div>' +
        '<div class="sve-blk-list">' + (blkRows || '<p class="panel-sub">Todavía no agregaste bloques extra.</p>') + '</div>';

      bodyEl.querySelectorAll('[data-sve-sec-vis]').forEach((cb) => {
        cb.onchange = () => mutate((c) => { c.sections[Number(cb.getAttribute('data-sve-sec-vis'))].visible = cb.checked; });
      });
      bodyEl.querySelectorAll('[data-sve-sec-up]').forEach((b) => {
        b.onclick = () => {
          const i = Number(b.getAttribute('data-sve-sec-up'));
          if (i <= 0) return;
          mutate((c) => { const t = c.sections[i - 1]; c.sections[i - 1] = c.sections[i]; c.sections[i] = t; });
          renderControls();
        };
      });
      bodyEl.querySelectorAll('[data-sve-sec-dn]').forEach((b) => {
        b.onclick = () => {
          const i = Number(b.getAttribute('data-sve-sec-dn'));
          if (i >= cfg.sections.length - 1) return;
          mutate((c) => { const t = c.sections[i + 1]; c.sections[i + 1] = c.sections[i]; c.sections[i] = t; });
          renderControls();
        };
      });
      bodyEl.querySelectorAll('[data-sve-add]').forEach((b) => {
        b.onclick = () => {
          const type = b.getAttribute('data-sve-add');
          const id = 'blk-' + Date.now();
          const def = type === 'button' ? { id, type, title: '', buttonLabel: 'Ver más', buttonUrl: 'https://ejemplo.com', visible: true }
            : type === 'links' ? { id, type, title: 'Enlaces útiles', links: [{ label: 'Mi portafolio', url: 'https://ejemplo.com' }, { label: 'Contacto', url: 'mailto:hola@ejemplo.com' }], visible: true }
            : type === 'photo' ? { id, type, title: 'Imagen destacada', body: 'Descripción breve de la imagen.', visible: true }
            : type === 'divider' ? { id, type, visible: true }
            : { id, type: 'text', title: 'Nuevo bloque', body: 'Escribí acá lo que quieras contar en tu página.', visible: true };
          mutate((c) => { c.blocks.push(def); });
          renderControls();
        };
      });
      bodyEl.querySelectorAll('[data-sve-blk-del]').forEach((b) => {
        b.onclick = () => { mutate((c) => { c.blocks.splice(Number(b.getAttribute('data-sve-blk-del')), 1); }); renderControls(); };
      });
      bodyEl.querySelectorAll('[data-sve-blk-title]').forEach((inp) => {
        inp.oninput = () => mutate((c) => { c.blocks[Number(inp.getAttribute('data-sve-blk-title'))].title = inp.value; }, true);
      });
      bodyEl.querySelectorAll('[data-sve-blk-body]').forEach((inp) => {
        inp.oninput = () => mutate((c) => { c.blocks[Number(inp.getAttribute('data-sve-blk-body'))].body = inp.value; }, true);
      });
      bodyEl.querySelectorAll('[data-sve-blk-blbl]').forEach((inp) => {
        inp.oninput = () => mutate((c) => { c.blocks[Number(inp.getAttribute('data-sve-blk-blbl'))].buttonLabel = inp.value; }, true);
      });
      return;
    }

    // Tab CSS avanzado
    bodyEl.innerHTML =
      '<div class="sve-field"><label for="sve-css-area">CSS personalizado en vivo (custom.css)</label>' +
      '<textarea id="sve-css-area" class="suiso-input sve-code" rows="10" placeholder=".sve-p-hero { border: 2px solid #fff; }">' + esc(cfg.customCSS || '') + '</textarea></div>' +
      '<p class="panel-sub">Los estilos que escribas acá se aplican al instante sobre la vista previa y se incluyen al exportar <code>custom.css</code> o el HTML.</p>';
    $('sve-css-area').oninput = (e) => mutate((c) => { c.customCSS = e.target.value; }, true);
  }

  async function refreshSitesDropdown() {
    const sel = $('sve-source-select');
    if (!sel || !global.__SUISO_APP__) return;
    const res = await global.__SUISO_APP__.api('GET', '/api/sites', undefined, 8000);
    st.sites = (res.ok && res.data && res.data.sites) || [];
    const curVal = sel.value || '__free__';
    sel.innerHTML = '<option value="__free__">✦ Modo libre (vista previa instantánea)</option>' +
      st.sites.map((s, i) => '<option value="site:' + i + '">🌐 Sitio real: ' + esc(s.name || s.folder) + '</option>').join('') +
      '<option value="__pick__">📂 Abrir carpeta real en el editor completo…</option>';
    sel.value = curVal === '__pick__' ? '__free__' : curVal;
  }

  function render() {
    const host = $('view-visual-editor');
    if (!host) return;
    const currentRoot = global.FischglasExplorer && global.FischglasExplorer.getCurrentRoot ? global.FischglasExplorer.getCurrentRoot() : '';

    host.innerHTML =
      '<div class="section-intro">' +
        '<div><h1>Editor visual</h1><p>Editá textos, colores, portada, secciones y bloques en vivo. Funciona solo al instante o conectado a tus sitios reales.</p></div>' +
        '<div class="sve-head-actions">' +
          '<select id="sve-source-select" class="aero-select sm" aria-label="Origen del editor"><option value="__free__">✦ Modo libre (vista previa instantánea)</option></select>' +
          '<button type="button" id="sve-undo" class="btn small" title="Deshacer">↶</button>' +
          '<button type="button" id="sve-redo" class="btn small" title="Rehacer">↷</button>' +
          '<button type="button" id="sve-reset" class="btn small">↺ Restablecer</button>' +
        '</div>' +
      '</div>' +
      '<div class="sve-toolbar">' +
        '<div class="view-switch" role="group" aria-label="Tamaño de vista previa">' +
          '<button type="button" data-sve-vp="desktop" class="' + (st.viewport === 'desktop' ? 'active' : '') + '">Compu</button>' +
          '<button type="button" data-sve-vp="tablet" class="' + (st.viewport === 'tablet' ? 'active' : '') + '">Tablet</button>' +
          '<button type="button" data-sve-vp="mobile" class="' + (st.viewport === 'mobile' ? 'active' : '') + '">Celular</button>' +
        '</div>' +
        '<span class="tool-spacer"></span>' +
        '<button type="button" id="sve-save-json" class="btn small">↓ Guardar custom.json</button>' +
        '<button type="button" id="sve-save-css" class="btn small">↓ Exportar custom.css</button>' +
        '<button type="button" id="sve-export-html" class="btn primary small">↗ Exportar página HTML' + (currentRoot ? ' en carpeta' : '') + '</button>' +
      '</div>' +
      '<div class="sve-layout">' +
        '<section class="pane sve-preview-pane" aria-label="Vista previa en vivo">' +
          '<div class="preview-browser"><span>Vista previa en vivo</span><span class="preview-address">mi-pagina.html · ' + st.viewport + '</span></div>' +
          '<div class="sve-stage"><div id="sve-preview-canvas" class="sve-frame vp-' + st.viewport + '"></div></div>' +
        '</section>' +
        '<aside class="pane sve-controls-pane" aria-label="Controles del editor">' +
          '<div id="sve-tabs" class="sve-tabs" role="tablist"></div>' +
          '<div id="sve-controls-body" class="sve-controls-body"></div>' +
        '</aside>' +
      '</div>';

    $('sve-undo').onclick = doUndo;
    $('sve-redo').onclick = doRedo;
    $('sve-reset').onclick = async () => {
      const ok = global.SuisoShell && global.SuisoShell.confirmDialog
        ? await global.SuisoShell.confirmDialog('¿Restablecer el editor?', 'Se volverá al diseño inicial del editor libre.')
        : true;
      if (!ok) return;
      mutate(() => { st.cfg = defaultConfig(); });
      render();
      toast('Editor restablecido');
    };

    host.querySelectorAll('[data-sve-vp]').forEach((b) => {
      b.onclick = () => { st.viewport = b.getAttribute('data-sve-vp'); render(); };
    });

    $('sve-source-select').onchange = async (e) => {
      const val = e.target.value;
      if (val === '__free__') return;
      if (val === '__pick__') {
        e.target.value = '__free__';
        if (global.FischglasAdapter && global.FischglasAdapter.pickFolder) {
          const r = await global.FischglasAdapter.pickFolder();
          if (r && r.folder && global.C2SEditor) {
            await global.C2SEditor.open({ folder: r.folder });
          }
        }
        return;
      }
      if (val.startsWith('site:')) {
        const s = st.sites[Number(val.slice(5))];
        e.target.value = '__free__';
        if (s && global.C2SEditor) {
          await global.C2SEditor.open({ folder: s.folder, siteName: s.name, template: s.template });
        }
      }
    };

    $('sve-save-json').onclick = async () => {
      const jsonStr = JSON.stringify(st.cfg, null, 2) + '\n';
      if (currentRoot && global.FischglasAdapter && global.FischglasAdapter.saveText) {
        try {
          await global.FischglasAdapter.saveText(currentRoot, 'custom.json', jsonStr, { note: 'guardado desde Editor visual' });
          toast('Guardado custom.json en tu carpeta abierta');
          return;
        } catch (_) {}
      }
      downloadFile(jsonStr, 'custom.json', 'application/json;charset=utf-8');
      toast('custom.json descargado');
    };

    $('sve-save-css').onclick = async () => {
      const cssStr = buildGeneratedCSS(st.cfg);
      if (currentRoot && global.FischglasAdapter && global.FischglasAdapter.saveText) {
        try {
          await global.FischglasAdapter.saveText(currentRoot, 'custom.css', cssStr, { note: 'exportado desde Editor visual' });
          toast('Guardado custom.css en tu carpeta abierta');
          return;
        } catch (_) {}
      }
      downloadFile(cssStr, 'custom.css', 'text/css;charset=utf-8');
      toast('custom.css descargado');
    };

    $('sve-export-html').onclick = async () => {
      const htmlStr = buildStandaloneHTML(st.cfg);
      const slug = (st.cfg.texts.title || 'mi-pagina').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'mi-pagina';
      const fileName = slug + '.html';
      if (currentRoot && global.FischglasAdapter && global.FischglasAdapter.saveText) {
        try {
          await global.FischglasAdapter.saveText(currentRoot, fileName, htmlStr, { note: 'exportado desde Editor visual' });
          toast('Página guardada en ' + fileName);
          if (global.FischglasExplorer && global.FischglasExplorer._ctx) {
            global.FischglasExplorer._ctx.loadCurrentDir(false);
          }
          return;
        } catch (_) {}
      }
      downloadFile(htmlStr, fileName, 'text/html;charset=utf-8');
      toast('Página descargada: ' + fileName);
    };

    const sveBar = host.querySelector('.sve-toolbar');
    if (sveBar && global.SuisoPacksUI && typeof global.SuisoPacksUI.openSuiteOverlay === 'function') {
      const btnGjs = document.createElement('button');
      btnGjs.type = 'button';
      btnGjs.className = 'btn small';
      btnGjs.setAttribute('data-pack-launch', 'web-studio');
      btnGjs.textContent = 'Web Studio (GrapesJS)';
      btnGjs.title = 'Abrir en el editor visual avanzado de bloques arrastrar y soltar (GrapesJS Nivel 2)';
      btnGjs.onclick = () => global.SuisoPacksUI.openSuiteOverlay('web-studio', {
        root: currentRoot,
        initialHtml: buildStandaloneHTML(st.cfg),
        siteName: st.cfg.texts.title || 'Mi página Suiso',
        toast
      });
      sveBar.appendChild(btnGjs);
    }

    updatePreviewOnly();
    renderControls();
    syncHistoryButtons();
    refreshSitesDropdown();
  }

  loadDraft();
  global.SuisoVisualEditor = {
    render,
    getConfig: () => clone(st.cfg)
  };
})(window);
