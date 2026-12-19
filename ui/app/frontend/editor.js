/* Click2Site — Editor Visual de Páginas (Nivel 1, estilo Frutiger Aero) */
(function () {
  'use strict';

  const THEMES = [
    { id: 'cielo',     label: 'Cielo',     grad: 'linear-gradient(180deg, #5ab8ff 0%, #1d7de2 50%, #1668cc 100%)' },
    { id: 'menta',     label: 'Menta',     grad: 'linear-gradient(180deg, #86e865 0%, #42bd26 52%, #2fa016 100%)' },
    { id: 'atardecer', label: 'Atardecer', grad: 'linear-gradient(135deg, #f89831 0%, #e44e65 55%, #b92a76 100%)' },
    { id: 'uva',       label: 'Uva',       grad: 'linear-gradient(180deg, #b584fa 0%, #7d43df 52%, #632bc7 100%)' },
    { id: 'grafito',   label: 'Grafito',   grad: 'linear-gradient(180deg, #98a8ba 0%, #63758a 52%, #4a5b70 100%)' },
    { id: 'noche',     label: 'Noche',     grad: 'linear-gradient(180deg, #2b4e82 0%, #163057 52%, #0c1d38 100%)' }
  ];

  const FONTS = [
    { id: 'redonda', label: 'Redonda', family: '"Segoe UI Rounded", "Trebuchet MS", "Segoe UI", sans-serif' },
    { id: 'clasica', label: 'Clásica', family: 'Georgia, "Palatino Linotype", Cambria, serif' },
    { id: 'moderna', label: 'Moderna', family: '"Segoe UI", -apple-system, BlinkMacSystemFont, Arial, sans-serif' }
  ];

  const COVER_PRESETS = [
    { id: 'preset:sunset',  label: 'Atardecer', grad: 'linear-gradient(135deg, #f99a3b 0%, #eb5365 55%, #c53181 100%)' },
    { id: 'preset:meadow',  label: 'Pradera',   grad: 'linear-gradient(180deg, #93d5fa 0%, #93d5fa 52%, #488542 52%, #3a7535 100%)' },
    { id: 'preset:horizon', label: 'Horizonte', grad: 'linear-gradient(180deg, #fcaa55 0%, #f58845 48%, #285f94 48%, #1d4e7d 100%)' },
    { id: 'preset:lagoon',  label: 'Laguna',    grad: 'linear-gradient(180deg, #9ce687 0%, #8cd978 48%, #3495ea 48%, #2580d6 100%)' },
    { id: 'preset:sky',     label: 'Bruma',     grad: 'linear-gradient(180deg, #dceafc 0%, #d2e4f8 50%, #6d8199 50%, #5e7289 100%)' },
    { id: 'preset:dusk',    label: 'Coral',     grad: 'linear-gradient(135deg, #fa9d4d 0%, #e55072 58%, #be2f84 100%)' }
  ];

  const THEME_LABELS = Object.fromEntries(THEMES.map((x) => [x.id, x.label]));
  const FONT_LABELS = Object.fromEntries(FONTS.map((x) => [x.id, x.label]));

  let host = null; // puente inyectado desde app.js { api, esc, formatBytes, showToast, showAlert, openModal, onExit, onSaved }
  let state = {
    open: false,
    sessionId: '',
    previewUrl: '',
    previewClean: '',
    folder: '',
    siteName: '',
    template: '',
    isRunning: false,
    publicUrl: '',
    supportsLive: true,
    viewMode: 'home',   // 'home' | 'tabs' | 'mobile-review'
    activeTab: 'textos', // 'textos' | 'estilo' | 'imagenes' | 'secciones' | 'mas'
    viewport: 'desktop', // 'desktop' | 'tablet' | 'mobile'
    selectedTarget: 'title',
    savedConfig: null,
    config: null,
    undoStack: [],
    redoStack: [],
    images: [],
    history: [],
    mediaIssues: [],
    domAudit: null,
    editingBlockId: '',
    statusMessage: 'Los cambios todavía no se guardaron.',
    dragIdx: -1
  };

  function clone(obj) {
    return JSON.parse(JSON.stringify(obj));
  }

  function themeLabel(id) {
    return THEME_LABELS[id] || id || 'Cielo';
  }

  function fontLabel(id) {
    return FONT_LABELS[id] || id || 'Redonda';
  }

  function presetName(val) {
    const f = COVER_PRESETS.find((p) => p.id === val);
    return f ? f.label : (val ? String(val).split('/').pop() : 'Sin imagen');
  }

  function formatHistoryDate(iso) {
    if (!iso) return 'Reciente';
    const d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    const now = new Date();
    const hh = String(d.getHours()).padStart(2, '0');
    const mm = String(d.getMinutes()).padStart(2, '0');
    const sameDay = d.toDateString() === now.toDateString();
    if (sameDay) return 'Hoy ' + hh + ':' + mm;
    const yest = new Date(now);
    yest.setDate(now.getDate() - 1);
    if (d.toDateString() === yest.toDateString()) return 'Ayer ' + hh + ':' + mm;
    const days = ['Domingo', 'Lunes', 'Martes', 'Miércoles', 'Jueves', 'Viernes', 'Sábado'];
    return days[d.getDay()] + ' ' + hh + ':' + mm;
  }

  /* ================= DIFF HUMANO PARA "REVISÁ TUS CAMBIOS" (PÁG. 7) ================= */
  function computeChanges(before, after) {
    if (!before || !after) return [];
    const changes = [];
    const bt = before.texts || {};
    const at = after.texts || {};
    if ((bt.title || '') !== (at.title || '')) {
      changes.push({
        label: 'título principal',
        html: 'Cambiaste el título: “' + host.esc(bt.title || 'Sin título') + '” → <strong>“' + host.esc(at.title || 'Sin título') + '”</strong>'
      });
    }
    if ((bt.subtitle || '') !== (at.subtitle || '')) {
      changes.push({
        label: 'subtítulo',
        html: 'Cambiaste el subtítulo a <strong>“' + host.esc(at.subtitle || '(vacío)') + '”</strong>'
      });
    }
    if ((bt.buttonText || '') !== (at.buttonText || '')) {
      changes.push({
        label: 'texto del botón',
        html: 'Cambiaste el botón: <strong>“' + host.esc(at.buttonText || 'Por defecto') + '”</strong>'
      });
    }
    if (Boolean(bt.titleBold) !== Boolean(at.titleBold) || Boolean(bt.titleItalic) !== Boolean(at.titleItalic) || (bt.titleScale || 100) !== (at.titleScale || 100)) {
      changes.push({ label: 'formato del título', html: 'Ajustaste el formato del título principal' });
    }

    const bs = before.style || {};
    const as = after.style || {};
    if ((bs.theme || 'cielo') !== (as.theme || 'cielo')) {
      changes.push({
        label: 'tema',
        html: 'Cambiaste el tema: ' + host.esc(themeLabel(bs.theme)) + ' → <strong>' + host.esc(themeLabel(as.theme)) + '</strong>'
      });
    }
    if ((bs.customColor || '') !== (as.customColor || '')) {
      changes.push({
        label: 'color propio',
        html: as.customColor
          ? 'Elegiste un color propio: <strong>' + host.esc(as.customColor) + '</strong>'
          : 'Volviste al color del tema'
      });
    }
    if ((bs.font || 'redonda') !== (as.font || 'redonda')) {
      changes.push({
        label: 'letra',
        html: 'Cambiaste la letra: ' + host.esc(fontLabel(bs.font)) + ' → <strong>' + host.esc(fontLabel(as.font)) + '</strong>'
      });
    }
    if (Number(bs.radius ?? 12) !== Number(as.radius ?? 12)) {
      changes.push({
        label: 'esquinas',
        html: 'Ajustaste las esquinas (' + Number(as.radius ?? 12) + ' px)'
      });
    }
    if ((bs.buttons || 'brillantes') !== (as.buttons || 'brillantes')) {
      changes.push({
        label: 'estilo de botones',
        html: 'Cambiaste los botones a <strong>' + (as.buttons === 'planos' ? 'Planos' : 'Brillantes') + '</strong>'
      });
    }

    const bi = before.images || {};
    const ai = after.images || {};
    if ((bi.cover || '') !== (ai.cover || '')) {
      changes.push({
        label: 'portada',
        html: ai.cover
          ? 'Agregaste una foto: <strong>' + host.esc(presetName(ai.cover)) + '</strong>'
          : 'Quitaste la portada personalizada'
      });
    } else if ((bi.coverAlt || '') !== (ai.coverAlt || '') && ai.cover) {
      changes.push({ label: 'descripción de portada', html: 'Actualizaste la descripción de la portada' });
    }
    if ((bi.background || '') !== (ai.background || '')) {
      changes.push({
        label: 'fondo',
        html: ai.background
          ? 'Agregaste un fondo: <strong>' + host.esc(presetName(ai.background)) + '</strong>'
          : 'Quitaste la imagen de fondo'
      });
    }

    // Secciones ocultadas/mostradas o reordenadas
    const bSec = before.sections || [];
    const aSec = after.sections || [];
    const bById = Object.fromEntries(bSec.map((s) => [s.id, s]));
    aSec.forEach((s) => {
      const prev = bById[s.id];
      if (prev && Boolean(prev.visible) !== Boolean(s.visible)) {
        changes.push({
          label: s.label,
          html: (s.visible ? 'Mostraste' : 'Ocultaste') + ' la sección <strong>' + host.esc(s.label) + '</strong>'
        });
      }
    });
    const bOrder = bSec.filter((s) => !s.id.startsWith('blk-')).map((s) => s.id).join(',');
    const aOrder = aSec.filter((s) => !s.id.startsWith('blk-')).map((s) => s.id).join(',');
    if (bOrder !== aOrder) {
      changes.push({ label: 'orden de secciones', html: 'Cambiaste el orden de las secciones' });
    }

    const bBlocks = before.blocks || [];
    const aBlocks = after.blocks || [];
    if (JSON.stringify(bBlocks) !== JSON.stringify(aBlocks)) {
      const diffN = aBlocks.length - bBlocks.length;
      if (diffN > 0) {
        changes.push({
          label: 'bloques nuevos',
          html: 'Agregaste ' + diffN + (diffN === 1 ? ' bloque nuevo' : ' bloques nuevos')
        });
      } else if (diffN < 0) {
        changes.push({ label: 'bloques', html: 'Quitaste ' + Math.abs(diffN) + (Math.abs(diffN) === 1 ? ' bloque' : ' bloques') });
      } else {
        changes.push({ label: 'bloques', html: 'Editaste el contenido de tus bloques' });
      }
    }

    if ((before.customCSS || '').trim() !== (after.customCSS || '').trim()) {
      changes.push({ label: 'código CSS', html: 'Editaste el estilo avanzado (CSS)' });
    }
    return changes;
  }

  /* ================= SINCRONIZACIÓN CON EL IFRAME EN VIVO ================= */
  function postToPreview(msg) {
    const iframe = document.getElementById('editor-preview-iframe');
    if (!iframe || !iframe.contentWindow) return;
    try {
      iframe.contentWindow.postMessage(msg, window.location.origin);
    } catch (_) {}
  }

  function pushConfigToPreview() {
    if (!state.config) return;
    postToPreview({
      type: 'c2s-apply-custom',
      config: state.config,
      selectedTarget: (state.viewMode === 'tabs' && state.activeTab === 'textos') ? state.selectedTarget : ''
    });
  }

  function mutateConfig(mutator, statusText, skipSnapshot) {
    if (!state.config) return;
    if (!skipSnapshot) {
      state.undoStack.push(clone(state.config));
      if (state.undoStack.length > 60) state.undoStack.shift();
      state.redoStack = [];
    }
    mutator(state.config);
    if (statusText) {
      state.statusMessage = statusText;
    } else {
      const ch = computeChanges(state.savedConfig, state.config);
      state.statusMessage = ch.length === 0
        ? 'Todo guardado.'
        : (ch.length === 1 ? 'Cambio sin guardar: ' + ch[0].label : ch.length + ' cambios sin guardar');
    }
    pushConfigToPreview();
    syncTopAndStatus();
  }

  function undo() {
    if (!state.undoStack.length) return;
    state.redoStack.push(clone(state.config));
    state.config = state.undoStack.pop();
    state.statusMessage = 'Deshiciste el último cambio.';
    pushConfigToPreview();
    renderPanel();
    syncTopAndStatus();
  }

  function redo() {
    if (!state.redoStack.length) return;
    state.undoStack.push(clone(state.config));
    state.config = state.redoStack.pop();
    state.statusMessage = 'Rehiciste el cambio.';
    pushConfigToPreview();
    renderPanel();
    syncTopAndStatus();
  }

  /* ================= ACTUALIZACIÓN DE BARRAS SUPERIOR / INFERIOR ================= */
  function syncTopAndStatus() {
    const titleEl = document.getElementById('ed-editing-title');
    if (titleEl && state.config) {
      titleEl.textContent = state.config.texts.title || state.siteName || 'Mi página';
    }
    const undoBtn = document.getElementById('ed-btn-undo');
    const redoBtn = document.getElementById('ed-btn-redo');
    if (undoBtn) undoBtn.disabled = state.undoStack.length === 0;
    if (redoBtn) redoBtn.disabled = state.redoStack.length === 0;

    document.querySelectorAll('.ed-vp-btn').forEach((b) => {
      const active = b.getAttribute('data-vp') === state.viewport;
      b.classList.toggle('active', active);
      b.setAttribute('aria-pressed', String(active));
    });

    const shell = document.getElementById('editor-frame-shell');
    if (shell) {
      shell.className = 'editor-frame-shell vp-' + state.viewport;
    }

    const stEl = document.getElementById('ed-status-text');
    if (stEl) {
      if (state.viewport === 'mobile') {
        stEl.textContent = 'Vista de celular · tocá Compu para volver';
      } else if (state.viewport === 'tablet') {
        stEl.textContent = 'Vista de tablet · tocá Compu para volver';
      } else {
        stEl.textContent = state.statusMessage;
      }
    }

    const ch = computeChanges(state.savedConfig, state.config);
    const saveBtn = document.getElementById('ed-btn-save');
    if (saveBtn) {
      saveBtn.setAttribute('data-dirty', ch.length > 0 ? '1' : '0');
    }
  }

  function setViewport(vp) {
    state.viewport = vp;
    if (vp === 'mobile') {
      state.viewMode = 'mobile-review';
      postToPreview({ type: 'c2s-highlight', target: '' });
      setTimeout(() => postToPreview({ type: 'c2s-audit-req' }), 180);
    } else if (state.viewMode === 'mobile-review') {
      state.viewMode = 'tabs';
    }
    renderPanel();
    syncTopAndStatus();
  }

  function openTab(tabName) {
    state.viewMode = 'tabs';
    state.activeTab = tabName;
    renderPanel();
    if (tabName === 'textos') {
      postToPreview({ type: 'c2s-highlight', target: state.selectedTarget || 'title' });
    } else if (tabName === 'imagenes') {
      postToPreview({ type: 'c2s-highlight', target: 'cover' });
    } else {
      postToPreview({ type: 'c2s-highlight', target: '' });
    }
    if (tabName === 'estilo') {
      state.statusMessage = 'Probá los temas: la página cambia al instante.';
    }
    syncTopAndStatus();
  }

  /* ================= RENDERIZADO DEL PANEL DERECHO ================= */
  function renderPanel() {
    const tabsBar = document.getElementById('ed-panel-tabs');
    const homeTag = document.getElementById('ed-panel-home-label');
    const body = document.getElementById('ed-panel-body');
    if (!tabsBar || !body || !state.config) return;

    if (state.viewMode === 'home') {
      tabsBar.classList.add('hidden');
      if (homeTag) homeTag.classList.remove('hidden');
      renderHomeMenu(body);
      return;
    }

    tabsBar.classList.remove('hidden');
    if (homeTag) homeTag.classList.add('hidden');

    tabsBar.querySelectorAll('.ed-tab').forEach((btn) => {
      const isAct = state.viewMode !== 'mobile-review' && btn.getAttribute('data-ed-tab') === state.activeTab;
      btn.classList.toggle('active', isAct);
      btn.setAttribute('aria-selected', String(isAct));
    });

    if (state.viewMode === 'mobile-review') {
      renderMobileReview(body);
      return;
    }

    switch (state.activeTab) {
      case 'textos':    renderTabTextos(body); break;
      case 'estilo':    renderTabEstilo(body); break;
      case 'imagenes':  renderTabImagenes(body); break;
      case 'secciones': renderTabSecciones(body); break;
      case 'mas':       renderTabMas(body); break;
      default:          renderTabTextos(body); break;
    }
  }

  function renderHomeMenu(body) {
    const legacyWarn = !state.supportsLive
      ? '<div class="aero-callout-yellow" style="margin-bottom:10px;font-size:.82rem">Este sitio se creó con una versión anterior: algunos cambios visuales se verán al regenerar la plantilla en Paso 2.</div>'
      : '';
    body.innerHTML =
      '<h2 class="ed-panel-title">Personalizá tu página</h2>' +
      '<div class="ed-tip-yellow">Tocá cualquier cosa de la página para cambiarla. Podés deshacer todo.</div>' +
      legacyWarn +
      '<div class="ed-menu-list">' +
        '<button type="button" class="ed-menu-card" data-open-tab="textos">' +
          '<span class="num-orb green">1</span>' +
          '<span class="ed-menu-text"><strong>Cambiar textos</strong><span>Títulos, descripciones y botones</span></span>' +
          '<span class="ed-chev">›</span>' +
        '</button>' +
        '<button type="button" class="ed-menu-card" data-open-tab="estilo">' +
          '<span class="num-orb green">2</span>' +
          '<span class="ed-menu-text"><strong>Cambiar colores y letras</strong><span>Elegí un tema o armá el tuyo</span></span>' +
          '<span class="ed-chev">›</span>' +
        '</button>' +
        '<button type="button" class="ed-menu-card" data-open-tab="imagenes">' +
          '<span class="num-orb green">3</span>' +
          '<span class="ed-menu-text"><strong>Cambiar imágenes</strong><span>Portada, fondo y fotos</span></span>' +
          '<span class="ed-chev">›</span>' +
        '</button>' +
        '<button type="button" class="ed-menu-card" data-open-tab="secciones">' +
          '<span class="num-orb green">4</span>' +
          '<span class="ed-menu-text"><strong>Ordenar secciones</strong><span>Mover, ocultar o agregar bloques</span></span>' +
          '<span class="ed-chev">›</span>' +
        '</button>' +
      '</div>' +
      '<div class="ed-expert-foot">¿Sabés de código? <button type="button" class="link-btn" id="ed-open-expert-home">Editar el código (para expertos)</button></div>';

    body.querySelectorAll('[data-open-tab]').forEach((btn) => {
      btn.onclick = () => openTab(btn.getAttribute('data-open-tab'));
    });
    const expBtn = body.querySelector('#ed-open-expert-home');
    if (expBtn) expBtn.onclick = openExpertCodeModal;
  }

  function renderTabTextos(body) {
    const t = state.config.texts || {};
    const targetNames = {
      title: 'Título principal',
      subtitle: 'Subtítulo',
      buttonText: 'Texto del botón'
    };
    const changingLabel = targetNames[state.selectedTarget] || 'Título principal';

    body.innerHTML =
      '<h2 class="ed-panel-title">Textos</h2>' +
      '<div class="ed-panel-sub">Estás cambiando: <strong id="ed-changing-label">' + host.esc(changingLabel) + '</strong></div>' +
      '<div class="ed-form">' +
        '<label class="ed-field"><span>Título</span>' +
          '<input id="ed-in-title" type="text" value="' + host.esc(t.title || '') + '" placeholder="Ej. Mis demos 2026">' +
        '</label>' +
        '<div class="ed-fmt-row" aria-label="Formato del título">' +
          '<button type="button" class="ed-mini-pill' + (t.titleBold ? ' active' : '') + '" data-fmt="bold" title="Negrita"><strong>N</strong></button>' +
          '<button type="button" class="ed-mini-pill' + (t.titleItalic ? ' active' : '') + '" data-fmt="italic" title="Cursiva"><em>K</em></button>' +
          '<button type="button" class="ed-mini-pill" data-fmt="smaller" title="Achicar título">A−</button>' +
          '<button type="button" class="ed-mini-pill" data-fmt="larger" title="Agrandar título">A+</button>' +
          '<span class="muted-note" style="margin-left:auto;font-size:.76rem">' + (t.titleScale || 100) + '%</span>' +
        '</div>' +
        '<label class="ed-field"><span>Subtítulo</span>' +
          '<input id="ed-in-subtitle" type="text" value="' + host.esc(t.subtitle || '') + '" placeholder="Breve descripción o autor">' +
        '</label>' +
        '<label class="ed-field"><span>Texto del botón</span>' +
          '<input id="ed-in-button" type="text" value="' + host.esc(t.buttonText || '') + '" placeholder="Ej. Descargar álbum">' +
        '</label>' +
      '</div>' +
      '<div class="ed-tip-yellow">Tip: los títulos cortos se leen mejor en el celular.</div>';

    const titleIn = body.querySelector('#ed-in-title');
    const subIn = body.querySelector('#ed-in-subtitle');
    const btnIn = body.querySelector('#ed-in-button');
    const lblEl = body.querySelector('#ed-changing-label');

    const focusTarget = (tgt, human) => {
      state.selectedTarget = tgt;
      if (lblEl) lblEl.textContent = human;
      postToPreview({ type: 'c2s-highlight', target: tgt });
    };

    let typingSnapTimer = null;
    let typingSavedSnap = false;
    const onTextEdit = (key, val, label) => {
      const skip = typingSavedSnap;
      typingSavedSnap = true;
      clearTimeout(typingSnapTimer);
      typingSnapTimer = setTimeout(() => { typingSavedSnap = false; }, 900);
      mutateConfig((c) => { c.texts[key] = val; }, 'Cambio sin guardar: ' + label, skip);
    };

    titleIn.onfocus = () => focusTarget('title', 'Título principal');
    subIn.onfocus = () => focusTarget('subtitle', 'Subtítulo');
    btnIn.onfocus = () => focusTarget('buttonText', 'Texto del botón');

    titleIn.oninput = () => onTextEdit('title', titleIn.value, 'título principal');
    subIn.oninput = () => onTextEdit('subtitle', subIn.value, 'subtítulo');
    btnIn.oninput = () => onTextEdit('buttonText', btnIn.value, 'texto del botón');

    body.querySelectorAll('[data-fmt]').forEach((b) => {
      b.onclick = () => applyInlineFormat(b.getAttribute('data-fmt'));
    });
  }

  function applyInlineFormat(action) {
    mutateConfig((c) => {
      if (!c.texts) c.texts = {};
      if (action === 'bold') {
        c.texts.titleBold = !c.texts.titleBold;
      } else if (action === 'italic') {
        c.texts.titleItalic = !c.texts.titleItalic;
      } else if (action === 'smaller') {
        c.texts.titleScale = Math.max(75, (c.texts.titleScale || 100) - 10);
      } else if (action === 'larger') {
        c.texts.titleScale = Math.min(150, (c.texts.titleScale || 100) + 10);
      }
    }, 'Cambio sin guardar: formato del título');
    if (state.activeTab === 'textos') renderPanel();
  }

  function renderTabEstilo(body) {
    const st = state.config.style || {};
    const curTheme = st.theme || 'cielo';
    const curFont = st.font || 'redonda';
    const curRadius = typeof st.radius === 'number' ? st.radius : 12;
    const curButtons = st.buttons || 'brillantes';
    const curColor = st.customColor || '';

    body.innerHTML =
      '<h2 class="ed-panel-title">Colores y letras</h2>' +
      '<div class="ed-subhead">Temas listos</div>' +
      '<div class="ed-theme-grid">' +
        THEMES.map((th) =>
          '<button type="button" class="ed-theme-item' + (curTheme === th.id && !curColor ? ' selected' : '') + '" data-theme="' + th.id + '">' +
            '<span class="ed-theme-swatch" style="background:' + th.grad + '"></span>' +
            '<span class="ed-theme-name">' + th.label + '</span>' +
          '</button>'
        ).join('') +
      '</div>' +
      '<div class="ed-subhead">Letras</div>' +
      '<div class="ed-font-grid">' +
        FONTS.map((f) =>
          '<button type="button" class="ed-font-card' + (curFont === f.id ? ' selected' : '') + '" data-font="' + f.id + '">' +
            '<span class="ed-font-aa" style="font-family:' + host.esc(f.family) + '">Aa</span>' +
            '<span class="ed-font-label">' + f.label + '</span>' +
          '</button>'
        ).join('') +
      '</div>' +
      '<div class="ed-subhead">Esquinas</div>' +
      '<div class="ed-slider-row">' +
        '<span class="ed-slider-lbl">Rectas</span>' +
        '<input id="ed-radius-slider" type="range" min="0" max="20" step="2" value="' + curRadius + '" aria-label="Redondeo de esquinas">' +
        '<span class="ed-slider-lbl">Redondas</span>' +
      '</div>' +
      '<div class="ed-subhead">Botones</div>' +
      '<div class="ed-btn-toggle-row">' +
        '<button type="button" class="ed-choice-pill' + (curButtons === 'brillantes' ? ' active' : '') + '" data-btn-style="brillantes">Brillantes</button>' +
        '<button type="button" class="ed-choice-pill' + (curButtons === 'planos' ? ' active' : '') + '" data-btn-style="planos">Planos</button>' +
      '</div>' +
      '<div class="ed-custom-color-row">' +
        '<span>¿Querés un color propio?</span>' +
        '<button type="button" class="link-btn" id="ed-pick-color-btn">Elegir uno</button>' +
        '<input type="color" id="ed-color-native" class="sr-only-color" value="' + host.esc(curColor || '#1b6ec2') + '" aria-label="Elegir color propio">' +
        (curColor
          ? '<span class="ed-color-dot" style="background:' + host.esc(curColor) + '"></span>' +
            '<button type="button" class="link-btn" id="ed-clear-color-btn" style="font-size:.78rem">Quitar</button>'
          : '') +
      '</div>';

    body.querySelectorAll('[data-theme]').forEach((b) => {
      b.onclick = () => {
        const id = b.getAttribute('data-theme');
        mutateConfig((c) => {
          c.style.theme = id;
          c.style.customColor = '';
        }, 'Probá los temas: elegiste ' + themeLabel(id));
        renderPanel();
      };
    });
    body.querySelectorAll('[data-font]').forEach((b) => {
      b.onclick = () => {
        const id = b.getAttribute('data-font');
        mutateConfig((c) => { c.style.font = id; }, 'Cambio sin guardar: letra ' + fontLabel(id));
        renderPanel();
      };
    });
    const slider = body.querySelector('#ed-radius-slider');
    if (slider) {
      slider.oninput = () => {
        mutateConfig((c) => { c.style.radius = Number(slider.value); }, 'Cambio sin guardar: esquinas (' + slider.value + ' px)');
      };
    }
    body.querySelectorAll('[data-btn-style]').forEach((b) => {
      b.onclick = () => {
        const v = b.getAttribute('data-btn-style');
        mutateConfig((c) => { c.style.buttons = v; }, 'Cambio sin guardar: botones ' + v);
        renderPanel();
      };
    });
    const pickBtn = body.querySelector('#ed-pick-color-btn');
    const colorIn = body.querySelector('#ed-color-native');
    if (pickBtn && colorIn) {
      pickBtn.onclick = () => colorIn.click();
      colorIn.oninput = () => {
        mutateConfig((c) => { c.style.customColor = colorIn.value; }, 'Cambio sin guardar: color propio ' + colorIn.value);
      };
      colorIn.onchange = () => renderPanel();
    }
    const clearBtn = body.querySelector('#ed-clear-color-btn');
    if (clearBtn) {
      clearBtn.onclick = () => {
        mutateConfig((c) => { c.style.customColor = ''; }, 'Volviste al color del tema');
        renderPanel();
      };
    }
  }

  function renderImagePreviewThumb(val) {
    if (!val) return '<div class="ed-img-thumb empty">Sin foto</div>';
    const preset = COVER_PRESETS.find((p) => p.id === val);
    if (preset) {
      return '<div class="ed-img-thumb" style="background:' + preset.grad + '"></div>';
    }
    const src = (val.startsWith('http') || val.startsWith('/')) ? val : (state.previewClean + val);
    return '<div class="ed-img-thumb"><img src="' + host.esc(src) + '" alt=""></div>';
  }

  function renderTabImagenes(body) {
    const imgs = state.config.images || {};
    const coverLabel = presetName(imgs.cover);
    const bgLabel = presetName(imgs.background);

    body.innerHTML =
      '<h2 class="ed-panel-title">Imágenes</h2>' +
      '<div class="ed-img-card">' +
        '<div class="ed-img-card-top">' +
          renderImagePreviewThumb(imgs.cover) +
          '<div class="ed-img-meta"><strong>Portada</strong><span>' + host.esc(coverLabel) + '</span></div>' +
        '</div>' +
        '<div class="row-actions">' +
          '<button type="button" class="pill-btn silver sm" id="ed-btn-pick-cover">' + (imgs.cover ? 'Cambiar' : 'Agregar') + '</button>' +
          (imgs.cover ? '<button type="button" class="link-btn" id="ed-btn-clear-cover" style="font-size:.8rem">Quitar</button>' : '') +
        '</div>' +
      '</div>' +
      '<div class="ed-img-card">' +
        '<div class="ed-img-card-top">' +
          renderImagePreviewThumb(imgs.background) +
          '<div class="ed-img-meta"><strong>Fondo</strong><span>' + host.esc(bgLabel) + '</span></div>' +
        '</div>' +
        '<div class="row-actions">' +
          '<button type="button" class="pill-btn silver sm" id="ed-btn-pick-bg">' + (imgs.background ? 'Cambiar' : 'Agregar') + '</button>' +
          (imgs.background ? '<button type="button" class="link-btn" id="ed-btn-clear-bg" style="font-size:.8rem">Quitar</button>' : '') +
        '</div>' +
      '</div>' +
      '<div class="ed-tip-yellow">Las fotos que subas se guardan dentro de la carpeta del sitio. Tus archivos originales no se modifican.</div>';

    body.querySelector('#ed-btn-pick-cover').onclick = () => openPhotoPickerModal({
      role: 'cover',
      current: imgs.cover || '',
      alt: imgs.coverAlt || 'Portada del álbum',
      onSelect: (chosenPath, altText) => {
        mutateConfig((c) => {
          c.images.cover = chosenPath;
          c.images.coverAlt = altText;
        }, 'Agregaste una foto: ' + presetName(chosenPath));
        renderPanel();
      }
    });
    const clearCover = body.querySelector('#ed-btn-clear-cover');
    if (clearCover) {
      clearCover.onclick = () => {
        mutateConfig((c) => { c.images.cover = ''; c.images.coverAlt = ''; }, 'Quitaste la portada');
        renderPanel();
      };
    }
    body.querySelector('#ed-btn-pick-bg').onclick = () => openPhotoPickerModal({
      role: 'background',
      current: imgs.background || '',
      alt: 'Fondo de página',
      onSelect: (chosenPath) => {
        mutateConfig((c) => { c.images.background = chosenPath; }, 'Cambiaste el fondo: ' + presetName(chosenPath));
        renderPanel();
      }
    });
    const clearBg = body.querySelector('#ed-btn-clear-bg');
    if (clearBg) {
      clearBg.onclick = () => {
        mutateConfig((c) => { c.images.background = ''; }, 'Quitaste la imagen de fondo');
        renderPanel();
      };
    }
  }

  /* ================= MODAL "ELEGÍ UNA FOTO" (PÁG. 5 DEL PDF) ================= */
  function openPhotoPickerModal(opts) {
    let activeMode = 'folder'; // 'folder' | 'upload'
    let selectedPath = opts.current || '';
    let selectedAlt = opts.alt || '';
    let uploading = false;

    const renderGridHtml = () => {
      const tiles = [];
      // 1. Imágenes reales de la carpeta / sitio
      (state.images || []).forEach((im) => {
        const isSel = selectedPath === im.path;
        const preview = im.previewUrl
          ? '<img src="' + host.esc(im.previewUrl) + '" alt="' + host.esc(im.name) + '">'
          : '<div class="ed-photo-folder-ph">' + host.esc(im.name) + '</div>';
        tiles.push(
          '<button type="button" class="ed-photo-tile' + (isSel ? ' selected' : '') + '" data-img-path="' + host.esc(im.path) + '" data-img-source="' + host.esc(im.source) + '" title="' + host.esc(im.name) + '">' +
            preview +
            '<span class="ed-photo-cap">' + host.esc(im.name) + '</span>' +
          '</button>'
        );
      });
      // 2. Portadas degradadas Frutiger Aero listas (como en la Pág. 5 del PDF)
      COVER_PRESETS.forEach((p) => {
        const isSel = selectedPath === p.id;
        tiles.push(
          '<button type="button" class="ed-photo-tile preset' + (isSel ? ' selected' : '') + '" data-img-path="' + host.esc(p.id) + '" data-img-source="preset" title="' + host.esc(p.label) + '">' +
            '<span class="ed-preset-fill" style="background:' + p.grad + '"></span>' +
          '</button>'
        );
      });
      return tiles.join('');
    };

    host.openModal({
      title: 'Elegí una foto',
      html:
        '<div class="ed-photo-tabs">' +
          '<button type="button" class="ed-choice-pill active" id="ed-pm-tab-folder">De tu carpeta</button>' +
          '<button type="button" class="ed-choice-pill" id="ed-pm-tab-upload">Subir otra</button>' +
        '</div>' +
        '<div id="ed-pm-folder-pane">' +
          '<div id="ed-pm-grid" class="ed-photo-grid">' + renderGridHtml() + '</div>' +
        '</div>' +
        '<div id="ed-pm-upload-pane" class="hidden">' +
          '<div class="ed-upload-drop">' +
            '<p style="margin:0 0 10px">Elegí una foto JPG, PNG, WebP o GIF desde tu compu (hasta 15 MB).</p>' +
            '<input id="ed-pm-file-in" type="file" accept="image/jpeg,image/png,image/webp,image/gif" class="hidden">' +
            '<button type="button" class="pill-btn blue" id="ed-pm-file-btn">Elegir foto de tu compu...</button>' +
            '<div id="ed-pm-upload-status" class="muted-note" style="margin-top:8px">Se guarda solo en la carpeta del sitio.</div>' +
          '</div>' +
        '</div>' +
        '<label class="ed-field" style="margin-top:12px">' +
          '<span>Descripción de la imagen</span>' +
          '<input id="ed-pm-alt" type="text" value="' + host.esc(selectedAlt) + '" placeholder="Ej. Portada del álbum">' +
          '<small class="muted-note">Ayuda a quienes no pueden ver la imagen.</small>' +
        '</label>',
      confirmLabel: 'Usar esta foto',
      cancelLabel: 'Cancelar',
      variant: 'blue',
      onOpen: (bodyEl) => {
        const tabFolder = bodyEl.querySelector('#ed-pm-tab-folder');
        const tabUpload = bodyEl.querySelector('#ed-pm-tab-upload');
        const paneFolder = bodyEl.querySelector('#ed-pm-folder-pane');
        const paneUpload = bodyEl.querySelector('#ed-pm-upload-pane');
        const gridEl = bodyEl.querySelector('#ed-pm-grid');
        const fileIn = bodyEl.querySelector('#ed-pm-file-in');
        const fileBtn = bodyEl.querySelector('#ed-pm-file-btn');
        const upStatus = bodyEl.querySelector('#ed-pm-upload-status');
        const altIn = bodyEl.querySelector('#ed-pm-alt');

        const bindTiles = () => {
          gridEl.querySelectorAll('.ed-photo-tile').forEach((tile) => {
            tile.onclick = async () => {
              const path = tile.getAttribute('data-img-path');
              const src = tile.getAttribute('data-img-source');
              if (src === 'folder') {
                upStatus.textContent = 'Copiando imagen al sitio...';
                const res = await host.api('POST', '/api/editor/upload-image', {
                  sessionId: state.sessionId,
                  folderFile: path
                }, 25000);
                if (res.ok && res.data && res.data.image) {
                  state.images.unshift(res.data.image);
                  selectedPath = res.data.image.path;
                  gridEl.innerHTML = renderGridHtml();
                  bindTiles();
                }
                return;
              }
              selectedPath = path;
              gridEl.querySelectorAll('.ed-photo-tile').forEach((x) => x.classList.toggle('selected', x === tile));
            };
          });
        };
        bindTiles();

        const switchMode = (m) => {
          activeMode = m;
          tabFolder.classList.toggle('active', m === 'folder');
          tabUpload.classList.toggle('active', m === 'upload');
          paneFolder.classList.toggle('hidden', m !== 'folder');
          paneUpload.classList.toggle('hidden', m !== 'upload');
        };
        tabFolder.onclick = () => switchMode('folder');
        tabUpload.onclick = () => switchMode('upload');

        fileBtn.onclick = () => fileIn.click();
        fileIn.onchange = () => {
          const file = fileIn.files && fileIn.files[0];
          if (!file || uploading) return;
          if (file.size > 15 * 1024 * 1024) {
            upStatus.textContent = 'La imagen supera los 15 MB. Elegí una más liviana.';
            return;
          }
          uploading = true;
          fileBtn.disabled = true;
          upStatus.textContent = 'Subiendo ' + file.name + '...';
          const reader = new FileReader();
          reader.onload = async () => {
            try {
              const res = await host.api('POST', '/api/editor/upload-image', {
                sessionId: state.sessionId,
                filename: file.name,
                dataBase64: String(reader.result || '')
              }, 35000);
              if (!res.ok || !res.data || !res.data.image) {
                upStatus.textContent = (res.data && res.data.error) || 'No se pudo subir la imagen.';
                return;
              }
              state.images.unshift(res.data.image);
              selectedPath = res.data.image.path;
              if (res.data.image.size >= 800 * 1024) {
                state.mediaIssues.unshift({
                  path: res.data.image.path,
                  name: res.data.image.name,
                  size: res.data.image.size,
                  role: opts.role || 'cover',
                  canShrink: true
                });
              }
              upStatus.textContent = '✓ Lista: ' + res.data.image.name + ' (' + host.formatBytes(res.data.image.size) + ')';
              gridEl.innerHTML = renderGridHtml();
              bindTiles();
              switchMode('folder');
            } finally {
              uploading = false;
              fileBtn.disabled = false;
            }
          };
          reader.readAsDataURL(file);
        };

        altIn.oninput = () => { selectedAlt = altIn.value; };
      }
    }).then((confirmed) => {
      if (confirmed && selectedPath && typeof opts.onSelect === 'function') {
        opts.onSelect(selectedPath, selectedAlt.trim());
      }
    });
  }

  /* ================= PESTAÑA "SECCIONES" + BLOQUES NUEVOS (PÁG. 4 DEL PDF) ================= */
  function renderTabSecciones(body) {
    const sections = state.config.sections || [];
    const blocks = state.config.blocks || [];
    const blockById = Object.fromEntries(blocks.map((b) => [b.id, b]));

    const rowsHtml = sections.map((sec, idx) => {
      const isCustom = sec.id.startsWith('blk-');
      const blk = isCustom ? blockById[sec.id] : null;
      const isEditing = isCustom && state.editingBlockId === sec.id;
      const visCls = sec.visible ? 'visible' : 'hidden-pill';
      const visText = sec.visible ? 'Visible' : 'Oculto';

      let editorHtml = '';
      if (isEditing && blk) {
        editorHtml = renderInlineBlockEditor(blk);
      }

      return (
        '<div class="ed-sec-card' + (sec.visible ? '' : ' is-hidden') + '" draggable="true" data-sec-idx="' + idx + '" data-sec-id="' + host.esc(sec.id) + '">' +
          '<div class="ed-sec-row">' +
            '<span class="ed-grip" title="Arrastrá para reordenar" aria-hidden="true">⋮⋮</span>' +
            '<div class="ed-sec-info">' +
              '<strong>' + host.esc(sec.label) + '</strong>' +
              (sec.locked ? '<span class="ed-sec-sub">Siempre visible</span>' : '') +
              (isCustom ? '<button type="button" class="link-btn ed-blk-edit-btn" data-blk-id="' + host.esc(sec.id) + '" style="font-size:.76rem;text-align:left">' + (isEditing ? 'Cerrar edición' : 'Editar contenido') + '</button>' : '') +
            '</div>' +
            '<div class="ed-sec-controls">' +
              '<button type="button" class="ed-move-btn" data-move="up" data-idx="' + idx + '"' + (idx === 0 ? ' disabled' : '') + ' title="Subir" aria-label="Subir sección">↑</button>' +
              '<button type="button" class="ed-move-btn" data-move="down" data-idx="' + idx + '"' + (idx === sections.length - 1 ? ' disabled' : '') + ' title="Bajar" aria-label="Bajar sección">↓</button>' +
              '<button type="button" class="ed-vis-pill ' + visCls + '" data-toggle-idx="' + idx + '"' + (sec.locked ? ' disabled' : '') + '>' + visText + '</button>' +
            '</div>' +
          '</div>' +
          editorHtml +
        '</div>'
      );
    }).join('');

    body.innerHTML =
      '<h2 class="ed-panel-title">Secciones</h2>' +
      '<div class="ed-panel-sub">Arrastrá para cambiar el orden. Funciona igual en cualquier estilo.</div>' +
      '<div id="ed-sec-list" class="ed-sec-list">' + rowsHtml + '</div>' +
      '<div class="ed-subhead" style="margin-top:12px">Agregar algo nuevo</div>' +
      '<div class="ed-add-blocks">' +
        '<button type="button" class="ed-add-pill" data-add-blk="text">+ Texto</button>' +
        '<button type="button" class="ed-add-pill" data-add-blk="photo">+ Foto</button>' +
        '<button type="button" class="ed-add-pill" data-add-blk="button">+ Botón</button>' +
        '<button type="button" class="ed-add-pill" data-add-blk="links">+ Enlaces</button>' +
        '<button type="button" class="ed-add-pill" data-add-blk="divider">+ Separador</button>' +
      '</div>';

    // Reordenamiento con Drag & Drop + flechas ↑ / ↓
    const listEl = body.querySelector('#ed-sec-list');
    listEl.querySelectorAll('.ed-sec-card').forEach((card) => {
      card.addEventListener('dragstart', (e) => {
        state.dragIdx = Number(card.getAttribute('data-sec-idx'));
        card.classList.add('dragging');
        e.dataTransfer.effectAllowed = 'move';
      });
      card.addEventListener('dragend', () => {
        card.classList.remove('dragging');
        listEl.querySelectorAll('.ed-sec-card').forEach((x) => x.classList.remove('drag-over'));
        state.dragIdx = -1;
      });
      card.addEventListener('dragover', (e) => {
        e.preventDefault();
        card.classList.add('drag-over');
      });
      card.addEventListener('dragleave', () => card.classList.remove('drag-over'));
      card.addEventListener('drop', (e) => {
        e.preventDefault();
        card.classList.remove('drag-over');
        const toIdx = Number(card.getAttribute('data-sec-idx'));
        if (state.dragIdx >= 0 && toIdx >= 0 && state.dragIdx !== toIdx) {
          reorderSection(state.dragIdx, toIdx);
        }
      });
    });

    body.querySelectorAll('[data-move]').forEach((btn) => {
      btn.onclick = () => {
        const idx = Number(btn.getAttribute('data-idx'));
        const dir = btn.getAttribute('data-move');
        const target = dir === 'up' ? idx - 1 : idx + 1;
        if (target >= 0 && target < state.config.sections.length) {
          reorderSection(idx, target);
        }
      };
    });

    body.querySelectorAll('[data-toggle-idx]').forEach((btn) => {
      btn.onclick = () => {
        const idx = Number(btn.getAttribute('data-toggle-idx'));
        const sec = state.config.sections[idx];
        if (!sec || sec.locked) return;
        const nextVis = !sec.visible;
        mutateConfig((c) => {
          c.sections[idx].visible = nextVis;
          const blk = (c.blocks || []).find((b) => b.id === sec.id);
          if (blk) blk.visible = nextVis;
        }, (nextVis ? 'Mostraste: ' : 'Ocultaste: ') + sec.label);
        renderPanel();
      };
    });

    body.querySelectorAll('.ed-blk-edit-btn').forEach((btn) => {
      btn.onclick = () => {
        const id = btn.getAttribute('data-blk-id');
        state.editingBlockId = (state.editingBlockId === id) ? '' : id;
        renderPanel();
      };
    });

    body.querySelectorAll('[data-add-blk]').forEach((btn) => {
      btn.onclick = () => addNewBlock(btn.getAttribute('data-add-blk'));
    });

    bindInlineBlockEditor(body);
  }

  function reorderSection(fromIdx, toIdx) {
    mutateConfig((c) => {
      const moved = c.sections.splice(fromIdx, 1)[0];
      c.sections.splice(toIdx, 0, moved);
      // Mantener el orden de blocks sincronizado con sections
      const blkMap = Object.fromEntries((c.blocks || []).map((b) => [b.id, b]));
      const orderedBlocks = [];
      c.sections.forEach((s) => {
        if (blkMap[s.id]) orderedBlocks.push(blkMap[s.id]);
      });
      c.blocks = orderedBlocks;
    }, 'Cambiaste el orden de las secciones');
    renderPanel();
  }

  function addNewBlock(type) {
    const id = 'blk-' + Date.now().toString(36).slice(-5);
    const defaults = {
      text:    { label: 'Bloque de texto', block: { id, type: 'text', title: 'Sobre este proyecto', body: 'Contá de qué trata tu carpeta o dejá un mensaje para quienes visiten tu página.', visible: true } },
      photo:   { label: 'Foto destacada',  block: { id, type: 'photo', title: 'Imagen destacada', image: 'preset:sunset', imageAlt: 'Imagen destacada', visible: true } },
      button:  { label: 'Botón de acción', block: { id, type: 'button', title: '¿Querés saber más?', buttonLabel: 'Visitar enlace', buttonUrl: 'https://', visible: true } },
      links:   { label: 'Lista de enlaces', block: { id, type: 'links', title: 'Enlaces útiles', links: [{ label: 'Mi sitio web', url: 'https://example.com' }], visible: true } },
      divider: { label: 'Separador',       block: { id, type: 'divider', visible: true } }
    };
    const spec = defaults[type] || defaults.text;
    mutateConfig((c) => {
      if (!Array.isArray(c.blocks)) c.blocks = [];
      c.blocks.push(spec.block);
      // Insertar antes del pie de página si existe
      const footIdx = c.sections.findIndex((s) => s.id === 'footer');
      const secEntry = { id: id, label: spec.label, visible: true };
      if (footIdx >= 0) c.sections.splice(footIdx, 0, secEntry);
      else c.sections.push(secEntry);
    }, 'Agregaste: ' + spec.label);
    state.editingBlockId = (type === 'divider') ? '' : id;
    renderPanel();
  }

  function renderInlineBlockEditor(blk) {
    let fields = '';
    if (blk.type === 'text') {
      fields =
        '<label class="ed-field"><span>Título</span><input class="ed-blk-in" data-k="title" type="text" value="' + host.esc(blk.title || '') + '"></label>' +
        '<label class="ed-field"><span>Texto</span><textarea class="ed-blk-in" data-k="body" rows="3">' + host.esc(blk.body || '') + '</textarea></label>';
    } else if (blk.type === 'photo') {
      fields =
        '<label class="ed-field"><span>Pie de foto</span><input class="ed-blk-in" data-k="title" type="text" value="' + host.esc(blk.title || '') + '"></label>' +
        '<button type="button" class="pill-btn silver sm" id="ed-blk-choose-photo">Elegir foto...</button>';
    } else if (blk.type === 'button') {
      fields =
        '<label class="ed-field"><span>Título opcional</span><input class="ed-blk-in" data-k="title" type="text" value="' + host.esc(blk.title || '') + '"></label>' +
        '<label class="ed-field"><span>Texto del botón</span><input class="ed-blk-in" data-k="buttonLabel" type="text" value="' + host.esc(blk.buttonLabel || '') + '"></label>' +
        '<label class="ed-field"><span>Enlace (https:// o mailto:)</span><input class="ed-blk-in" data-k="buttonUrl" type="url" value="' + host.esc(blk.buttonUrl || '') + '" placeholder="https://..."></label>';
    } else if (blk.type === 'links') {
      const lines = (blk.links || []).map((l) => (l.label || '') + ' | ' + (l.url || '')).join('\n');
      fields =
        '<label class="ed-field"><span>Título</span><input class="ed-blk-in" data-k="title" type="text" value="' + host.esc(blk.title || '') + '"></label>' +
        '<label class="ed-field"><span>Enlaces (uno por línea: Nombre | URL)</span><textarea class="ed-blk-links-in" rows="3">' + host.esc(lines) + '</textarea></label>';
    }
    return (
      '<div class="ed-blk-editor" data-edit-blk-id="' + host.esc(blk.id) + '">' +
        fields +
        '<div class="row-between" style="margin-top:6px">' +
          '<button type="button" class="link-btn ed-blk-del-btn" style="color:#b92b1d;font-size:.78rem">Quitar este bloque</button>' +
        '</div>' +
      '</div>'
    );
  }

  function bindInlineBlockEditor(body) {
    const ed = body.querySelector('.ed-blk-editor');
    if (!ed) return;
    const id = ed.getAttribute('data-edit-blk-id');
    const findBlk = (c) => (c.blocks || []).find((b) => b.id === id);

    ed.querySelectorAll('.ed-blk-in').forEach((inp) => {
      inp.oninput = () => {
        const key = inp.getAttribute('data-k');
        mutateConfig((c) => {
          const b = findBlk(c);
          if (b) b[key] = inp.value;
          if (key === 'title' && inp.value.trim()) {
            const s = c.sections.find((x) => x.id === id);
            if (s) s.label = inp.value.trim().slice(0, 28);
          }
        }, 'Cambio sin guardar: bloque actualizado', true);
      };
    });

    const linksArea = ed.querySelector('.ed-blk-links-in');
    if (linksArea) {
      linksArea.oninput = () => {
        mutateConfig((c) => {
          const b = findBlk(c);
          if (!b) return;
          b.links = linksArea.value.split('\n').map((ln) => ln.trim()).filter(Boolean).map((ln) => {
            const parts = ln.split('|');
            if (parts.length >= 2) return { label: parts[0].trim(), url: parts.slice(1).join('|').trim() };
            return { label: ln, url: ln };
          });
        }, 'Cambio sin guardar: enlaces actualizados', true);
      };
    }

    const pickPhoto = ed.querySelector('#ed-blk-choose-photo');
    if (pickPhoto) {
      pickPhoto.onclick = () => {
        const cur = findBlk(state.config) || {};
        openPhotoPickerModal({
          role: 'block',
          current: cur.image || '',
          alt: cur.imageAlt || cur.title || '',
          onSelect: (chosenPath, altText) => {
            mutateConfig((c) => {
              const b = findBlk(c);
              if (b) { b.image = chosenPath; b.imageAlt = altText; }
            }, 'Foto del bloque actualizada');
            renderPanel();
          }
        });
      };
    }

    const delBtn = ed.querySelector('.ed-blk-del-btn');
    if (delBtn) {
      delBtn.onclick = () => {
        mutateConfig((c) => {
          c.blocks = (c.blocks || []).filter((b) => b.id !== id);
          c.sections = (c.sections || []).filter((s) => s.id !== id);
        }, 'Quitaste un bloque');
        state.editingBlockId = '';
        renderPanel();
      };
    }
  }

  /* ================= PESTAÑA "MÁS" (BLOG, VERSIONES, CÓDIGO, RESTABLECER) ================= */
  function renderTabMas(body) {
    const isBlogFriendly = state.template === 'changelog' || state.template === 'docs' || state.template === 'slides';
    const today = new Date().toISOString().slice(0, 10);

    body.innerHTML =
      '<h2 class="ed-panel-title">Más opciones</h2>' +
      '<div class="ed-mas-stack">' +
        '<div class="ed-mas-card">' +
          '<strong>Nueva entrada o artículo' + (isBlogFriendly ? ' (Blog / Bitácora)' : '') + '</strong>' +
          '<p class="muted-note">Creá una nota en Markdown que se suma a tu carpeta y aparece al instante en tu sitio.</p>' +
          '<button type="button" class="pill-btn blue sm" id="ed-btn-new-post">+ Escribir entrada</button>' +
        '</div>' +
        '<div class="ed-mas-card">' +
          '<strong>Versiones anteriores</strong>' +
          '<p class="muted-note">Tenés ' + (state.history || []).length + ' versiones guardadas para volver atrás si lo necesitás.</p>' +
          '<button type="button" class="pill-btn silver sm" id="ed-btn-open-history">Ver versiones</button>' +
        '</div>' +
        '<div class="ed-mas-card">' +
          '<strong>Editar el código (para expertos)</strong>' +
          '<p class="muted-note">Modificá <code>custom.css</code>, <code>custom.json</code> o <code>index.html</code> dentro de <code>site/</code>.</p>' +
          '<button type="button" class="pill-btn silver sm" id="ed-btn-open-code">Abrir editor de código</button>' +
        '</div>' +
        '<div class="ed-mas-card">' +
          '<strong>Restablecer diseño original</strong>' +
          '<p class="muted-note">Vuelve los colores, letras y secciones al estilo base. Podés deshacerlo.</p>' +
          '<button type="button" class="pill-btn silver sm" id="ed-btn-reset-style">Restablecer</button>' +
        '</div>' +
      '</div>';

    body.querySelector('#ed-btn-new-post').onclick = () => openNewPostModal(today);
    body.querySelector('#ed-btn-open-history').onclick = openSaveReviewModal;
    body.querySelector('#ed-btn-open-code').onclick = openExpertCodeModal;
    body.querySelector('#ed-btn-reset-style').onclick = () => {
      mutateConfig((c) => {
        c.style = { theme: 'cielo', font: 'redonda', radius: 12, buttons: 'brillantes', customColor: '' };
        c.images = { cover: '', coverAlt: '', background: '' };
        c.blocks = [];
        c.sections = (c.sections || []).filter((s) => !s.id.startsWith('blk-')).map((s) => Object.assign({}, s, { visible: true }));
        c.customCSS = '';
      }, 'Restableciste el estilo original');
      host.showToast('Estilo original restablecido (podés usar Deshacer)');
      renderPanel();
    };
  }

  /* ================= REVISIÓN RÁPIDA EN VISTA CELULAR (PÁG. 6 DEL PDF) ================= */
  function renderMobileReview(body) {
    const audit = state.domAudit || {};
    const titleLen = (state.config && state.config.texts && state.config.texts.title ? state.config.texts.title.length : 0);
    const fontOk = !audit.bodyFontPx || audit.bodyFontPx >= 13;
    const btnOk = !audit.minButtonPx || audit.minButtonPx >= 28;
    const issues = state.mediaIssues || [];

    const mediaRows = issues.length > 0
      ? issues.map((iss, idx) => {
          const roleLbl = iss.role === 'cover' ? 'La portada' : (iss.role === 'background' ? 'El fondo' : 'La imagen ' + iss.name);
          return (
            '<div class="ed-check-row">' +
              '<span class="status-orb warn">!</span>' +
              '<div class="ed-check-txt">' +
                host.esc(roleLbl + ' pesa ' + host.formatBytes(iss.size) + ': puede tardar en cargar. ') +
                (iss.canShrink ? '<button type="button" class="link-btn ed-shrink-btn" data-issue-idx="' + idx + '">Achicar</button>' : '') +
              '</div>' +
            '</div>'
          );
        }).join('')
      : '<div class="ed-check-row"><span class="status-orb ok">✓</span><div class="ed-check-txt">Las imágenes son livianas y cargan rápido</div></div>';

    body.innerHTML =
      '<h2 class="ed-panel-title">Revisión rápida</h2>' +
      '<div class="ed-panel-sub">Así se ve en un celular. Todo se acomoda solo.</div>' +
      '<div class="ed-check-list">' +
        '<div class="ed-check-row">' +
          '<span class="status-orb ' + (fontOk && titleLen <= 70 ? 'ok' : 'warn') + '">' + (fontOk && titleLen <= 70 ? '✓' : '!') + '</span>' +
          '<div class="ed-check-txt">' + (titleLen > 70 ? 'El título es un poco largo para pantallas chicas' : 'Las letras se leen bien') + '</div>' +
        '</div>' +
        '<div class="ed-check-row">' +
          '<span class="status-orb ' + (btnOk ? 'ok' : 'warn') + '">' + (btnOk ? '✓' : '!') + '</span>' +
          '<div class="ed-check-txt">Los botones son fáciles de tocar</div>' +
        '</div>' +
        mediaRows +
      '</div>' +
      '<div style="margin-top:16px">' +
        '<button type="button" class="pill-btn silver sm" id="ed-back-desktop-btn">Volver a vista de compu</button>' +
      '</div>';

    body.querySelector('#ed-back-desktop-btn').onclick = () => setViewport('desktop');

    body.querySelectorAll('.ed-shrink-btn').forEach((btn) => {
      btn.onclick = async () => {
        const idx = Number(btn.getAttribute('data-issue-idx'));
        const iss = state.mediaIssues[idx];
        if (!iss) return;
        btn.disabled = true;
        btn.textContent = 'Achicando...';
        try {
          const res = await host.api('POST', '/api/editor/compress-image', {
            sessionId: state.sessionId,
            imagePath: iss.path
          }, 30000);
          if (!res.ok || !res.data || !res.data.newPath) {
            host.showAlert((res.data && res.data.error) || 'No se pudo achicar la imagen.');
            return;
          }
          const d = res.data;
          mutateConfig((c) => {
            if (iss.role === 'cover' || c.images.cover === iss.path) {
              c.images.cover = d.newPath;
            }
            if (iss.role === 'background' || c.images.background === iss.path) {
              c.images.background = d.newPath;
            }
          }, 'Achicaste ' + iss.name + ' a ' + host.formatBytes(d.newSize));
          state.images.unshift({
            path: d.newPath,
            name: d.name,
            size: d.newSize,
            source: 'custom',
            previewUrl: d.previewUrl
          });
          state.mediaIssues.splice(idx, 1);
          host.showToast('Imagen optimizada (' + host.formatBytes(d.oldSize) + ' → ' + host.formatBytes(d.newSize) + ')');
          renderPanel();
        } finally {
          btn.disabled = false;
        }
      };
    });
  }

  /* ================= MODAL "REVISÁ TUS CAMBIOS" + VERSIONES (PÁG. 7 DEL PDF) ================= */
  function openSaveReviewModal() {
    const changes = computeChanges(state.savedConfig, state.config);
    const changesHtml = changes.length
      ? changes.map((c) =>
          '<div class="ed-diff-row"><span class="status-orb ok sm">+</span><span>' + c.html + '</span></div>'
        ).join('')
      : '<div class="ed-diff-row"><span class="status-orb ok sm">✓</span><span>No hay cambios sin guardar todavía. Podés guardar una nueva versión o volver a una anterior.</span></div>';

    let showRestoreBtns = false;
    const renderHistoryBox = () => {
      const list = state.history || [];
      if (!list.length) {
        return '<div class="muted-note">Sin versiones anteriores aún.</div>';
      }
      return list.slice(0, 6).map((h, i) =>
        '<div class="ed-ver-row">' +
          '<div><strong>' + host.esc(formatHistoryDate(h.timestamp)) + '</strong> · ' + host.esc(i === 0 ? 'Versión actual' : h.summary) + '</div>' +
          (showRestoreBtns && i > 0
            ? '<button type="button" class="pill-btn silver sm ed-restore-ver-btn" data-ver-id="' + host.esc(h.id) + '">Restaurar</button>'
            : '') +
        '</div>'
      ).join('');
    };

    host.openModal({
      title: 'Revisá tus cambios',
      wide: true,
      html:
        '<p class="muted-note" style="margin-top:-4px">Se guardan en la carpeta del sitio. Tus archivos originales no se tocan.</p>' +
        '<div class="ed-review-grid">' +
          '<div class="ed-review-changes">' + changesHtml + '</div>' +
          '<aside class="ed-versions-box">' +
            '<h3>Versiones anteriores</h3>' +
            '<div id="ed-ver-list" class="ed-ver-list">' + renderHistoryBox() + '</div>' +
            '<button type="button" class="link-btn" id="ed-toggle-restore-btn" style="margin-top:8px">Volver a una versión</button>' +
          '</aside>' +
        '</div>' +
        '<div class="ed-tip-yellow" style="margin-top:12px">Si tu sitio está en línea, se actualiza con el mismo enlace.</div>',
      confirmLabel: 'Guardar y actualizar',
      cancelLabel: 'Seguir editando',
      variant: 'green',
      onOpen: (bodyEl, closeCur) => {
        const verList = bodyEl.querySelector('#ed-ver-list');
        const toggleBtn = bodyEl.querySelector('#ed-toggle-restore-btn');

        const bindRestore = () => {
          verList.querySelectorAll('.ed-restore-ver-btn').forEach((btn) => {
            btn.onclick = async () => {
              const verId = btn.getAttribute('data-ver-id');
              btn.disabled = true;
              btn.textContent = 'Restaurando...';
              const res = await host.api('POST', '/api/editor/restore', {
                sessionId: state.sessionId,
                versionId: verId,
                hotUpdate: true
              }, 65000);
              if (!res.ok || !res.data || !res.data.custom) {
                host.showAlert((res.data && res.data.error) || 'No se pudo restaurar esa versión.');
                btn.disabled = false;
                btn.textContent = 'Restaurar';
                return;
              }
              state.config = clone(res.data.custom);
              state.savedConfig = clone(res.data.custom);
              state.history = res.data.history || state.history;
              state.undoStack = [];
              state.redoStack = [];
              state.statusMessage = 'Versión anterior restaurada.';
              pushConfigToPreview();
              renderPanel();
              syncTopAndStatus();
              closeCur();
              host.showToast(res.data.hotUpdated ? 'Versión restaurada y actualizada en línea' : 'Versión anterior restaurada');
              if (typeof host.onSaved === 'function') host.onSaved(state.config, res.data);
            };
          });
        };

        toggleBtn.onclick = () => {
          showRestoreBtns = !showRestoreBtns;
          verList.innerHTML = renderHistoryBox();
          toggleBtn.textContent = showRestoreBtns ? 'Ocultar botones de restauración' : 'Volver a una versión';
          bindRestore();
        };
      }
    }).then(async (confirmed) => {
      if (!confirmed) return;
      await saveChangesToDisk(changes);
    });
  }

  async function saveChangesToDisk(changes) {
    const saveBtn = document.getElementById('ed-btn-save');
    if (saveBtn) { saveBtn.disabled = true; saveBtn.textContent = 'Guardando...'; }
    try {
      const summary = changes && changes.length
        ? (changes.length === 1 ? 'Cambio en ' + changes[0].label : changes.length + ' cambios (' + changes[0].label + ')')
        : 'Cambios guardados';
      const res = await host.api('POST', '/api/editor/save', {
        sessionId: state.sessionId,
        custom: state.config,
        summary: summary,
        hotUpdate: true
      }, 65000);
      if (!res.ok || !res.data || !res.data.ok) {
        host.showAlert((res.data && res.data.error) || 'No se pudieron guardar los cambios.');
        return;
      }
      state.savedConfig = clone(state.config);
      state.history = res.data.history || state.history;
      state.mediaIssues = res.data.mediaIssues || state.mediaIssues;
      state.statusMessage = res.data.hotUpdated
        ? 'Cambios guardados y actualizados en línea con el mismo enlace.'
        : 'Cambios guardados en tu sitio.';
      syncTopAndStatus();
      if (res.data.warning) host.showAlert(res.data.warning);
      host.showToast(res.data.hotUpdated ? '¡Guardado y actualizado en línea!' : '¡Cambios guardados en tu sitio!');
      if (typeof host.onSaved === 'function') host.onSaved(state.config, res.data);
    } finally {
      if (saveBtn) { saveBtn.disabled = false; saveBtn.textContent = 'Guardar cambios'; }
    }
  }

  /* ================= MODAL EXPERTO ("EDITAR EL CÓDIGO") ================= */
  async function openExpertCodeModal() {
    let curFile = 'custom.css';
    const loadFile = async (file) => {
      const r = await host.api('GET', '/api/editor/code?sessionId=' + encodeURIComponent(state.sessionId) + '&file=' + encodeURIComponent(file), undefined, 15000);
      return (r.ok && r.data) ? (r.data.content || '') : '';
    };
    const initial = await loadFile(curFile);

    let areaEl = null;
    const confirmed = await host.openModal({
      title: 'Editar el código (para expertos)',
      wide: true,
      html:
        '<p class="muted-note">Solo se editan archivos dentro de <code>site/</code>. Tus archivos originales no se tocan.</p>' +
        '<div class="ed-photo-tabs" id="ed-code-tabs">' +
          '<button type="button" class="ed-choice-pill active" data-code-file="custom.css">custom.css</button>' +
          '<button type="button" class="ed-choice-pill" data-code-file="custom.json">custom.json</button>' +
          '<button type="button" class="ed-choice-pill" data-code-file="index.html">index.html</button>' +
        '</div>' +
        '<textarea id="ed-code-area" class="ed-code-area" spellcheck="false" placeholder="/* Escribí tu CSS personalizado acá... */">' + host.esc(initial) + '</textarea>',
      confirmLabel: 'Aplicar código',
      cancelLabel: 'Cerrar',
      variant: 'blue',
      onOpen: (bodyEl) => {
        areaEl = bodyEl.querySelector('#ed-code-area');
        bodyEl.querySelectorAll('[data-code-file]').forEach((b) => {
          b.onclick = async () => {
            curFile = b.getAttribute('data-code-file');
            bodyEl.querySelectorAll('[data-code-file]').forEach((x) => x.classList.toggle('active', x === b));
            areaEl.value = await loadFile(curFile);
          };
        });
      }
    });
    if (!confirmed || !areaEl) return;

    const codeVal = areaEl.value;
    if (curFile === 'custom.css') {
      mutateConfig((c) => { c.customCSS = codeVal; }, 'Editaste custom.css');
    }
    const saveRes = await host.api('POST', '/api/editor/code', {
      sessionId: state.sessionId,
      file: curFile,
      content: codeVal
    }, 20000);
    if (!saveRes.ok) {
      host.showAlert((saveRes.data && saveRes.data.error) || 'No se pudo guardar el archivo.');
      return;
    }
    if (curFile === 'custom.json') {
      try {
        const parsed = JSON.parse(codeVal);
        state.config = parsed;
        state.savedConfig = clone(parsed);
        pushConfigToPreview();
        renderPanel();
      } catch (_) {}
    } else if (curFile === 'index.html') {
      const iframe = document.getElementById('editor-preview-iframe');
      if (iframe) iframe.src = state.previewUrl + '&t=' + Date.now();
    }
    host.showToast('Código aplicado en ' + curFile);
  }

  /* ================= MODAL NUEVA ENTRADA DE BLOG / BITÁCORA ================= */
  async function openNewPostModal(defaultDate) {
    let tIn, dIn, tagsIn, bodyIn;
    const confirmed = await host.openModal({
      title: 'Nueva entrada (Markdown)',
      wide: true,
      html:
        '<p class="muted-note">Se crea un archivo <code>.md</code> ordenado por fecha en tu carpeta y se actualiza tu sitio automáticamente.</p>' +
        '<div class="two-col">' +
          '<label class="ed-field"><span>Título de la entrada</span><input id="ed-post-title" type="text" placeholder="Ej. Novedades de la semana"></label>' +
          '<label class="ed-field"><span>Fecha</span><input id="ed-post-date" type="date" value="' + host.esc(defaultDate) + '"></label>' +
        '</div>' +
        '<label class="ed-field"><span>Etiquetas (separadas por coma, opcional)</span><input id="ed-post-tags" type="text" placeholder="anuncio, diario, notas"></label>' +
        '<label class="ed-field"><span>Contenido</span><textarea id="ed-post-body" rows="6" placeholder="Escribí tu artículo acá. Podés usar **negrita**, listas y enlaces..."></textarea></label>',
      confirmLabel: 'Crear entrada',
      cancelLabel: 'Cancelar',
      variant: 'green',
      onOpen: (el) => {
        tIn = el.querySelector('#ed-post-title');
        dIn = el.querySelector('#ed-post-date');
        tagsIn = el.querySelector('#ed-post-tags');
        bodyIn = el.querySelector('#ed-post-body');
      }
    });
    if (!confirmed || !tIn) return;
    const res = await host.api('POST', '/api/editor/create-post', {
      sessionId: state.sessionId,
      title: tIn.value.trim(),
      date: dIn.value.trim(),
      tags: tagsIn.value.trim(),
      body: bodyIn.value
    }, 45000);
    if (!res.ok) {
      host.showAlert((res.data && res.data.error) || 'No se pudo crear la entrada.');
      return;
    }
    host.showToast('Entrada creada: ' + (res.data.fileName || 'nueva.md'));
    const iframe = document.getElementById('editor-preview-iframe');
    if (iframe) iframe.src = state.previewUrl + '&t=' + Date.now();
  }

  /* ================= APERTURA / CIERRE Y EVENTOS GLOBALES ================= */
  async function openEditor(opts) {
    host.showAlert('');
    const res = await host.api('POST', '/api/editor/load', {
      folder: opts.folder,
      siteName: opts.siteName || '',
      template: opts.template || '',
      title: opts.title || '',
      description: opts.description || '',
      theme: opts.theme || '',
      maxFileSize: opts.maxFileSize || ''
    }, 120000);
    if (!res.ok || !res.data || !res.data.sessionId) {
      host.showAlert((res.data && res.data.error) || 'No pudimos abrir el editor para esta carpeta.');
      return false;
    }
    const d = res.data;
    state.open = true;
    state.sessionId = d.sessionId;
    state.previewUrl = d.previewUrl;
    state.previewClean = d.previewClean;
    state.folder = d.folder;
    state.siteName = d.siteName || '';
    state.template = d.template || '';
    state.isRunning = Boolean(d.isRunning);
    state.publicUrl = d.publicUrl || '';
    state.supportsLive = Boolean(d.supportsLive);
    state.viewMode = 'home';
    state.activeTab = 'textos';
    state.viewport = 'desktop';
    state.selectedTarget = 'title';
    state.config = clone(d.custom);
    state.savedConfig = clone(d.custom);
    state.undoStack = [];
    state.redoStack = [];
    state.images = d.images || [];
    state.history = d.history || [];
    state.mediaIssues = d.mediaIssues || [];
    state.domAudit = null;
    state.editingBlockId = '';
    state.statusMessage = 'Los cambios todavía no se guardaron.';

    document.body.classList.add('editor-open');
    document.getElementById('view-editor').classList.remove('hidden');

    const iframe = document.getElementById('editor-preview-iframe');
    iframe.src = d.previewUrl;
    iframe.onload = () => pushConfigToPreview();

    renderPanel();
    syncTopAndStatus();
    return true;
  }

  async function requestCloseEditor() {
    if (!state.open) return;
    const dirty = computeChanges(state.savedConfig, state.config);
    if (dirty.length > 0) {
      const leave = await host.openModal({
        title: 'Tenés ' + dirty.length + (dirty.length === 1 ? ' cambio sin guardar' : ' cambios sin guardar'),
        html: '<p>Si salís ahora, vas a perder los retoques que todavía no guardaste. ¿Querés salir igual?</p>',
        confirmLabel: 'Salir sin guardar',
        cancelLabel: 'Seguir editando',
        variant: 'red'
      });
      if (!leave) return;
    }
    state.open = false;
    document.body.classList.remove('editor-open');
    document.getElementById('view-editor').classList.add('hidden');
    const iframe = document.getElementById('editor-preview-iframe');
    if (iframe) iframe.src = 'about:blank';
    if (typeof host.onExit === 'function') host.onExit();
  }

  function bindEditorChrome() {
    const backBtn = document.getElementById('ed-btn-back');
    if (backBtn) backBtn.onclick = requestCloseEditor;

    const brandBtn = document.getElementById('ed-brand-btn');
    if (brandBtn) brandBtn.onclick = requestCloseEditor;

    const undoBtn = document.getElementById('ed-btn-undo');
    const redoBtn = document.getElementById('ed-btn-redo');
    if (undoBtn) undoBtn.onclick = undo;
    if (redoBtn) redoBtn.onclick = redo;

    document.querySelectorAll('.ed-vp-btn').forEach((b) => {
      b.onclick = () => setViewport(b.getAttribute('data-vp'));
    });

    document.querySelectorAll('.ed-tab').forEach((b) => {
      b.onclick = () => openTab(b.getAttribute('data-ed-tab'));
    });

    const largeBtn = document.getElementById('ed-btn-large');
    if (largeBtn) {
      largeBtn.onclick = async () => {
        if (!state.previewClean) return;
        const openExt = await host.openModal({
          title: 'Vista previa — ' + ((state.config && state.config.texts && state.config.texts.title) || 'Tu página'),
          wide: true,
          html:
            '<p class="muted-note">Así se ve tu página en pantalla completa con tus personalizaciones actuales.</p>' +
            '<iframe id="ed-large-frame" class="modal-preview-frame" src="' + host.esc(state.previewClean + '?editor=1') + '" title="Vista previa en grande"></iframe>',
          confirmLabel: 'Abrir en el navegador',
          cancelLabel: 'Cerrar',
          variant: 'blue',
          onOpen: (bodyEl) => {
            const fr = bodyEl.querySelector('#ed-large-frame');
            if (fr) {
              fr.onload = () => {
                try {
                  fr.contentWindow.postMessage({ type: 'c2s-apply-custom', config: state.config, selectedTarget: '' }, window.location.origin);
                } catch (_) {}
              };
            }
          }
        });
        if (openExt) {
          const fullUrl = window.location.origin + state.previewClean;
          await host.api('POST', '/api/open-url', { url: fullUrl }, 10000);
        }
      };
    }

    const saveBtn = document.getElementById('ed-btn-save');
    if (saveBtn) saveBtn.onclick = openSaveReviewModal;
    if (saveBtn && saveBtn.parentNode && !document.getElementById('ed-btn-web-studio') && window.SuisoPacksUI && typeof window.SuisoPacksUI.openSuiteOverlay === 'function') {
      const wsBtn = document.createElement('button');
      wsBtn.id = 'ed-btn-web-studio';
      wsBtn.type = 'button';
      wsBtn.className = 'ed-pill-action silver';
      wsBtn.setAttribute('data-pack-launch', 'web-studio');
      wsBtn.textContent = 'Web Studio (GrapesJS)';
      wsBtn.title = 'Abrir este sitio en Web Studio Nivel 2 (GrapesJS) respetando custom.css';
      wsBtn.onclick = () => window.SuisoPacksUI.openSuiteOverlay('web-studio', {
        root: state.folder || '',
        relPath: 'site/index.html',
        siteName: state.siteName || 'Mi sitio',
        toast: host && host.showToast
      });
      saveBtn.parentNode.insertBefore(wsBtn, saveBtn);
    }

    // Mensajes desde el iframe en vivo (?editor=1)
    window.addEventListener('message', (ev) => {
      if (!state.open) return;
      if (ev.origin !== window.location.origin) return;
      const msg = ev.data || {};
      if (msg.type === 'c2s-ready') {
        if (msg.audit) state.domAudit = msg.audit;
        if (msg.originals && state.config) {
          if (!state.config.texts.buttonText && msg.originals.buttonText) {
            state.config.texts.buttonText = msg.originals.buttonText;
            state.savedConfig.texts.buttonText = msg.originals.buttonText;
          }
        }
        pushConfigToPreview();
      } else if (msg.type === 'c2s-select') {
        const tgt = msg.target || 'title';
        if (tgt === 'cover') {
          openTab('imagenes');
        } else if (tgt.startsWith('block:')) {
          state.editingBlockId = tgt.slice('block:'.length);
          openTab('secciones');
        } else {
          state.selectedTarget = tgt;
          openTab('textos');
        }
      } else if (msg.type === 'c2s-inline-format') {
        applyInlineFormat(msg.action);
      } else if (msg.type === 'c2s-audit-res' && msg.audit) {
        state.domAudit = msg.audit;
        if (state.viewMode === 'mobile-review') renderPanel();
      }
    });

    // Atajos Ctrl+Z / Ctrl+Y / Ctrl+S dentro del editor
    document.addEventListener('keydown', (e) => {
      if (!state.open) return;
      const tag = (e.target && e.target.tagName) || '';
      const inInput = tag === 'INPUT' || tag === 'TEXTAREA';
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
        e.preventDefault();
        openSaveReviewModal();
      } else if (!inInput && (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'z') {
        e.preventDefault();
        if (e.shiftKey) redo();
        else undo();
      } else if (!inInput && (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'y') {
        e.preventDefault();
        redo();
      }
    });
  }

  window.C2SEditor = {
    init: function (deps) {
      host = deps;
      bindEditorChrome();
    },
    open: openEditor,
    close: requestCloseEditor,
    isOpen: function () { return state.open; }
  };
})();
