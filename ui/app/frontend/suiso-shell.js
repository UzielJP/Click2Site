/* Suiso 2007 Shell Controller — conecta la estética Frutiger Aero 2007 (escritorio + móvil)
 * con todas las funciones reales del motor Go (ubicaciones, 20 diseños, constructor modular,
 * editor visual, salas QR, actividad, ajustes y opciones contextuales de carpeta).
 */
(function (global) {
  'use strict';

  const SETTINGS_KEY = 'suiso_ui_settings_v1';
  const $ = (id) => document.getElementById(id);
  const $$ = (sel) => Array.from(document.querySelectorAll(sel));
  const esc = (s) => String(s == null ? '' : s)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

  const MODULES = [
    ['files', 'Explorador de archivos', 'Lista y carpetas'],
    ['gallery', 'Galería', 'Fotos y miniaturas'],
    ['pdf', 'Lector PDF', 'Documentos PDF'],
    ['audio', 'Reproductor', 'Música y podcasts'],
    ['video', 'Videos', 'Reproducción multimedia'],
    ['markdown', 'Markdown', 'Apuntes y texto'],
    ['data', 'Datos', 'Tablas y gráficos'],
    ['board', 'Pizarra', 'Notas y dibujo']
  ];
  const MOD_ICONS = { files: '📁', gallery: '🌄', pdf: '📕', audio: '🎧', video: '🎬', markdown: '📝', data: '📊', board: '🧩' };

  const CAT_LABELS = {
    all: 'Todas',
    web: 'Web',
    files: 'Archivos',
    docs: 'Documentos',
    data: 'Datos y código',
    interactive: 'Interactivas'
  };

  const state = {
    home: '',
    primaryHome: '',
    drives: [],
    userRoots: [],
    locations: [],
    booted: false,
    activity: [],
    currentScreen: 'explorer',
    designFilter: 'all',
    designQuery: '',
    builder: {
      name: 'Mi página Suiso',
      description: 'Una página creada con módulos locales sin CDN.',
      selected: ['files', 'gallery', 'pdf', 'markdown'],
      theme: 'aero',
      layout: 'tabs'
    },
    settings: {
      extensions: true,
      showHidden: false,
      autoPreview: true,
      animations: true,
      confirm: true
    }
  };

  function loadSettings() {
    try {
      const raw = JSON.parse(localStorage.getItem(SETTINGS_KEY) || 'null');
      if (raw && typeof raw === 'object') Object.assign(state.settings, raw);
    } catch {}
    document.documentElement.classList.toggle('no-motion', !state.settings.animations);
    $$('[data-setting]').forEach((btn) => {
      const k = btn.getAttribute('data-setting');
      btn.setAttribute('aria-checked', String(!!state.settings[k]));
    });
  }

  function saveSettings() {
    try { localStorage.setItem(SETTINGS_KEY, JSON.stringify(state.settings)); } catch {}
  }

  function toast(msg) {
    if (global.__SUISO_APP__ && global.__SUISO_APP__.showToast) {
      global.__SUISO_APP__.showToast(msg);
      return;
    }
    const el = $('toast');
    if (el) {
      el.textContent = msg;
      el.classList.remove('hidden');
      clearTimeout(toast._t);
      toast._t = setTimeout(() => el.classList.add('hidden'), 2600);
    }
  }

  function logActivity(text, area) {
    const icons = { Editor: '✎', Diseños: '✧', Constructor: '🧩', Sitios: '◉', Salas: '🔗', Herramientas: '🧰', Packs: '📦' };
    state.activity.unshift({
      text,
      area: area || 'Archivos',
      when: new Date().toLocaleString('es-AR', { dateStyle: 'short', timeStyle: 'short' }),
      icon: icons[area] || '▣'
    });
    state.activity = state.activity.slice(0, 60);
    if (state.currentScreen === 'activity') renderActivity();
  }

  const TILE_PATHS = {
    folder:  'M14 22h12l4 5h20v22H14z',
    photo:   '<rect x="14" y="16" width="36" height="32" rx="4"/><path d="M14 42l10-10 8 8 6-6 12 12"/><circle cx="41" cy="26" r="2"/>',
    music:   'M26 44V20l22-4v24M26 44a5 5 0 1 1-5-5M48 40a5 5 0 1 1-5-5',
    doc:     'M20 14h16l10 10v26H20zM36 14v10h10M26 33h14M26 41h14',
    book:    'M14 18h16c3 0 4 2 4 4v26c0-2-1-4-4-4H14zM50 18H34v30h16z',
    cube:    'M32 12l18 10v20L32 52 14 42V22zM14 22l18 10 18-10M32 32v20',
    globe:   '<circle cx="32" cy="32" r="18"/><path d="M14 32h36M32 14c-9 9-9 27 0 36M32 14c9 9 9 27 0 36"/>',
    link:    'M26 38l12-12M23 30l-3 3a7 7 0 0 0 10 10l3-3M41 34l3-3a7 7 0 0 0-10-10l-3 3',
    play:    'M24 18l22 14-22 14z',
    clock:   '<circle cx="32" cy="32" r="18"/><path d="M32 22v11l8 5"/>',
    down:    'M32 14v26M22 31l10 10 10-10M18 50h28',
    monitor: '<rect x="14" y="16" width="36" height="26" rx="3"/><path d="M26 50h12M32 42v8"/>',
    home:    'M14 30L32 14l18 16M20 28v20h24V28',
    gear:    '<circle cx="32" cy="32" r="7"/><path d="M32 12v8M32 44v8M12 32h8M44 32h8M18 18l6 6M40 40l6 6M46 18l-6 6M24 40l-6 6"/>',
    help:    'M24 26a8 8 0 1 1 11 7c-2 1-3 3-3 5M32 47v1',
    pencil:  'M16 48l4-12 22-22 8 8-22 22zM38 18l8 8',
    spark:   'M32 12l4 14 14 4-14 4-4 14-4-14-14-4 14-4z',
    plus:    'M14 22h12l4 5h20v22H14zM32 33v10M27 38h10',
    zip:     '<rect x="16" y="14" width="32" height="36" rx="4"/><path d="M32 14v36M28 22h8M28 30h8M28 38h8"/>',
    trash:   'M18 22h28M24 22v-4h16v4M22 22l2 28h16l2-28M29 30v12M35 30v12',
    diff:    'M18 22h12v20H18zM34 22h12v20H34z',
    wrench:  'M42 16a11 11 0 0 0-12 15L16 45a4 4 0 0 0 6 6l14-14a11 11 0 0 0 14-13l-6 6-6-6 6-6z',
    box:     'M14 23l18-9 18 9v18l-18 9-18-9zM14 23l18 9 18-9M32 32v18'
  };

  function ensureTileDefs() {
    if ($('suiso-svg-defs')) return;
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.id = 'suiso-svg-defs';
    svg.setAttribute('width', '0');
    svg.setAttribute('height', '0');
    svg.setAttribute('aria-hidden', 'true');
    svg.style.position = 'absolute';
    svg.innerHTML = '<defs>' +
      '<linearGradient id="sgB" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#8fd0ff"/><stop offset=".49" stop-color="#3a8fe2"/><stop offset=".5" stop-color="#1d6fcf"/><stop offset="1" stop-color="#33a0ee"/></linearGradient>' +
      '<linearGradient id="sgG" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#a6e896"/><stop offset=".49" stop-color="#48b43a"/><stop offset=".5" stop-color="#2a9a22"/><stop offset="1" stop-color="#59c84a"/></linearGradient>' +
      '<linearGradient id="sgO" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ffc484"/><stop offset=".49" stop-color="#f08a1c"/><stop offset=".5" stop-color="#dd6809"/><stop offset="1" stop-color="#f59a30"/></linearGradient>' +
      '<linearGradient id="sgY" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ffe792"/><stop offset=".49" stop-color="#f3b224"/><stop offset=".5" stop-color="#dc960a"/><stop offset="1" stop-color="#f8c040"/></linearGradient>' +
      '<linearGradient id="sgR" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ff9e92"/><stop offset=".49" stop-color="#e14630"/><stop offset=".5" stop-color="#c6311e"/><stop offset="1" stop-color="#ef5c46"/></linearGradient>' +
      '<linearGradient id="sgP" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#d7b8ff"/><stop offset=".49" stop-color="#9662e0"/><stop offset=".5" stop-color="#7a44c8"/><stop offset="1" stop-color="#a879ee"/></linearGradient>' +
      '<linearGradient id="sgS" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#e7eef4"/><stop offset=".49" stop-color="#9aa9b9"/><stop offset=".5" stop-color="#7c8b9c"/><stop offset="1" stop-color="#aab8c6"/></linearGradient>' +
      '<linearGradient id="sgGL" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff" stop-opacity=".85"/><stop offset="1" stop-color="#fff" stop-opacity=".08"/></linearGradient>' +
    '</defs>';
    document.body.prepend(svg);
  }

  function renderTileSVG(colorKey, glyphKey, size) {
    const s = size || 24;
    const p = TILE_PATHS[glyphKey] || TILE_PATHS.doc;
    const body = p[0] === '<' ? p : '<path d="' + p + '"/>';
    const c = ['B', 'G', 'O', 'Y', 'R', 'P', 'S'].includes(colorKey) ? colorKey : 'B';
    return '<svg width="' + s + '" height="' + s + '" viewBox="0 0 64 64" aria-hidden="true" class="suiso-tile-svg">' +
      '<rect x="2" y="2" width="60" height="60" rx="14" fill="url(#sg' + c + ')" stroke="rgba(0,25,60,.28)"/>' +
      '<g fill="none" stroke="#fff" stroke-width="4.2" stroke-linecap="round" stroke-linejoin="round">' + body + '</g>' +
      '<path d="M4 20C4 9 10 4 20 4h24c10 0 16 5 16 16-14 10-42 10-56 0z" fill="url(#sgGL)"/>' +
    '</svg>';
  }

  function hydrateNavTiles() {
    ensureTileDefs();
    $$('[data-tile]').forEach((el) => {
      const spec = (el.getAttribute('data-tile') || 'B:doc').split(':');
      el.innerHTML = renderTileSVG(spec[0], spec[1], 24);
    });
  }

  function promptDialog(title, message, defaultValue, placeholder) {
    return new Promise((resolve) => {
      let settled = false;
      const done = (val) => { if (settled) return; settled = true; closeDialog(); resolve(val); };
      openDialog(
        title,
        (message ? '<p style="margin:0 0 10px">' + esc(message) + '</p>' : '') +
        '<input id="suiso-prompt-input" class="suiso-input" type="text" value="' + esc(defaultValue || '') + '" placeholder="' + esc(placeholder || '') + '" autocomplete="off">',
        '<button class="btn" type="button" id="suiso-prompt-cancel">Cancelar</button>' +
        '<button class="btn primary" type="button" id="suiso-prompt-ok">Aceptar</button>',
        false
      );
      const inp = $('suiso-prompt-input');
      const okBtn = $('suiso-prompt-ok');
      const cancelBtn = $('suiso-prompt-cancel');
      const closeBtn = $('suiso-dialog-close');
      if (okBtn) okBtn.onclick = () => done(inp ? inp.value : '');
      if (cancelBtn) cancelBtn.onclick = () => done(null);
      if (closeBtn) closeBtn.onclick = () => done(null);
      if (inp) {
        inp.focus();
        inp.select();
        inp.onkeydown = (ev) => {
          if (ev.key === 'Enter') { ev.preventDefault(); done(inp.value); }
          else if (ev.key === 'Escape') { ev.preventDefault(); done(null); }
        };
      }
    });
  }

  function confirmDialog(title, message, confirmLabel, danger) {
    return new Promise((resolve) => {
      let settled = false;
      const done = (val) => { if (settled) return; settled = true; closeDialog(); resolve(val); };
      openDialog(
        title,
        '<p style="margin:0">' + esc(message || '') + '</p>',
        '<button class="btn" type="button" id="suiso-confirm-cancel">Cancelar</button>' +
        '<button class="btn ' + (danger ? 'danger' : 'primary') + '" type="button" id="suiso-confirm-ok">' + esc(confirmLabel || 'Confirmar') + '</button>',
        false
      );
      const okBtn = $('suiso-confirm-ok');
      const cancelBtn = $('suiso-confirm-cancel');
      const closeBtn = $('suiso-dialog-close');
      if (okBtn) { okBtn.onclick = () => done(true); okBtn.focus(); }
      if (cancelBtn) cancelBtn.onclick = () => done(false);
      if (closeBtn) closeBtn.onclick = () => done(false);
    });
  }

  function closePopoverMenu() {
    const pop = $('suiso-pop');
    const bd = $('suiso-pop-bd');
    if (pop) pop.classList.add('hidden');
    if (bd) bd.classList.add('hidden');
    if ($('suiso-menu-btn')) $('suiso-menu-btn').setAttribute('aria-expanded', 'false');
    if ($('suiso-tools-toggle')) $('suiso-tools-toggle').setAttribute('aria-expanded', 'false');
  }

  function openPopoverMenu(anchorEl) {
    const pop = $('suiso-pop');
    const bd = $('suiso-pop-bd');
    if (!pop || !bd) return;
    if (!pop.classList.contains('hidden')) { closePopoverMenu(); return; }

    const ex = global.FischglasExplorer;
    const exSt = ex && ex._ctx ? ex._ctx.st : { root: '', mode: 'files', viewMode: 'list', sortBy: 'name', selected: new Set() };
    const inFolder = !!exSt.root && exSt.virtualMode === 'folder';
    const hasSel = (exSt.selected && exSt.selected.size > 0) || !!exSt.focusedEntry || !!exSt.activeFile;
    const twoSel = exSt.selected && exSt.selected.size === 2;

    const item = (act, color, glyph, label, checked, disabled) =>
      '<button type="button" role="menuitem" class="' + (glyph ? '' : 'pl') + '" data-pop="' + act + '" ' + (disabled ? 'disabled' : '') + '>' +
        (glyph ? renderTileSVG(color, glyph, 26) : '') +
        '<span>' + esc(label) + '</span>' +
        (checked ? '<span class="ck2">✓</span>' : '') +
      '</button>';

    pop.innerHTML =
      '<div class="lb">Acciones rápidas</div>' +
      item('pick', 'Y', 'folder', 'Importar carpeta…') +
      item('open-path', 'B', 'home', 'Abrir ruta manual…') +
      item('publish', 'G', 'play', 'Publicar esta carpeta', false, !inFolder && !(exSt.focusedEntry && exSt.focusedEntry.isDir)) +
      item('editor', 'O', 'pencil', 'Abrir Editor visual') +
      item('tools', 'O', 'wrench', 'Herramientas locales') +
      item('packs', 'G', 'box', 'Centro de Packs') +
      '<hr><div class="lb">Operaciones de archivo</div>' +
      item('new-folder', 'G', 'plus', 'Nueva carpeta', false, !inFolder) +
      item('copy', 'B', 'doc', 'Copiar selección', false, !inFolder || !hasSel) +
      item('move', 'O', 'folder', 'Mover selección', false, !inFolder || !hasSel) +
      item('rename', 'P', 'pencil', 'Renombrar', false, !inFolder || !hasSel) +
      item('zip', 'Y', 'zip', 'Crear archivo ZIP', false, !inFolder || !hasSel) +
      item('diff', 'S', 'diff', 'Comparar 2 archivos marcados', false, !inFolder || !twoSel) +
      item('trash', 'R', 'trash', 'Enviar a papelera', false, !inFolder || !hasSel) +
      item('open-trash', 'S', 'trash', 'Ver papelera recuperable', false, !inFolder) +
      '<hr><div class="lb">Modos del explorador</div>' +
      item('mode-files', 'B', 'folder', 'Archivos', exSt.mode === 'files') +
      item('mode-share', 'G', 'link', 'Salas y QR en vivo', exSt.mode === 'share') +
      item('mode-music', 'O', 'music', 'Música', exSt.mode === 'music', !inFolder) +
      item('mode-photos', 'Y', 'photo', 'Fotos y diapositivas', exSt.mode === 'photos', !inFolder) +
      item('mode-reader', 'P', 'book', 'Lectura (PDF/EPUB/MD)', exSt.mode === 'reader', !inFolder) +
      item('mode-video', 'R', 'play', 'Video', exSt.mode === 'video', !inFolder) +
      item('mode-board', 'B', 'spark', 'Pizarra interactiva', exSt.mode === 'board') +
      '<hr><div class="lb">Vista</div>' +
      item('v-list', '', '', 'Lista', exSt.viewMode === 'list') +
      item('v-grid', '', '', 'Iconos', exSt.viewMode === 'grid');

    const isMobile = global.matchMedia && global.matchMedia('(max-width:680px)').matches;
    bd.className = 'suiso-pbd' + (isMobile ? ' dim' : '');
    pop.classList.remove('hidden');
    bd.classList.remove('hidden');
    if (anchorEl) anchorEl.setAttribute('aria-expanded', 'true');
    if (!isMobile && anchorEl) {
      const r = anchorEl.getBoundingClientRect();
      pop.style.top = Math.min(r.bottom + 8, global.innerHeight - 360) + 'px';
      pop.style.right = Math.max(12, global.innerWidth - r.right) + 'px';
      pop.style.left = '';
    } else {
      pop.style.top = '';
      pop.style.right = '';
      pop.style.left = '';
    }

    pop.querySelectorAll('[data-pop]').forEach((b) => {
      b.onclick = async () => {
        const act = b.getAttribute('data-pop');
        closePopoverMenu();
        if (act === 'pick' && $('ex-btn-pick')) $('ex-btn-pick').click();
        else if (act === 'open-path') {
          const val = await promptDialog('Abrir carpeta por ruta', 'Pegá la ruta local de tu carpeta (ej. C:\\Users\\...\\Documentos):', exSt.root || '', 'C:\\ruta\\a\\tu\\carpeta');
          if (val && val.trim() && ex && ex.openFolder) ex.openFolder(val.trim());
        } else if (act === 'publish' && ex && ex.actions) ex.actions.publish();
        else if (act === 'editor' && global.__SUISO_APP__) global.__SUISO_APP__.showScreen('editor');
        else if (act === 'tools' && global.__SUISO_APP__) global.__SUISO_APP__.showScreen('tools');
        else if (act === 'packs' && global.__SUISO_APP__) global.__SUISO_APP__.showScreen('packs');
        else if (act === 'new-folder' && ex && ex.actions) ex.actions.newFolder();
        else if (act === 'copy' && ex && ex.actions) ex.actions.copy();
        else if (act === 'move' && ex && ex.actions) ex.actions.move();
        else if (act === 'rename' && ex && ex.actions) ex.actions.rename();
        else if (act === 'zip' && ex && ex.actions) ex.actions.zip();
        else if (act === 'diff' && ex && ex.actions) ex.actions.diff();
        else if (act === 'trash' && ex && ex.actions) ex.actions.trash();
        else if (act === 'open-trash' && ex && ex.actions) ex.actions.openTrash();
        else if (act.startsWith('mode-') && ex && ex.setMode) {
          if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('explorer');
          ex.setMode(act.slice(5));
        } else if (act === 'v-list' && $('suiso-view-list')) $('suiso-view-list').click();
        else if (act === 'v-grid' && $('suiso-view-grid')) $('suiso-view-grid').click();
      };
    });
  }

  function openDialog(title, bodyHTML, footHTML, isFolderSheet) {
    const bd = $('suiso-dialog-backdrop');
    const dlg = $('suiso-dialog');
    if (!bd || !dlg) return;
    bd.classList.toggle('folder-action-backdrop', !!isFolderSheet);
    dlg.classList.toggle('folder-action-dialog', !!isFolderSheet);
    $('suiso-dialog-title').textContent = title;
    $('suiso-dialog-body').innerHTML = bodyHTML;
    $('suiso-dialog-foot').innerHTML = footHTML || '<button class="btn" type="button" data-suiso-close>Cancelar</button>';
    bd.classList.add('show');
    bd.querySelectorAll('[data-suiso-close]').forEach((b) => { b.onclick = closeDialog; });
    $('suiso-dialog-close').focus();
  }

  function closeDialog() {
    const bd = $('suiso-dialog-backdrop');
    const dlg = $('suiso-dialog');
    if (bd) bd.classList.remove('show', 'folder-action-backdrop');
    if (dlg) dlg.classList.remove('folder-action-dialog');
  }

  function openFolderActions(info) {
    const subtitleParts = [];
    if (typeof info.files === 'number') subtitleParts.push(info.files + ' archivos');
    if (typeof info.entries === 'number') subtitleParts.push(info.entries + ' elementos');
    if (!subtitleParts.length) subtitleParts.push('Carpeta local');

    const extraOps = [];
    if (info.onRename) extraOps.push('<button class="btn small" type="button" data-fa-rename>Renombrar</button>');
    if (info.onZip) extraOps.push('<button class="btn small" type="button" data-fa-zip>Crear ZIP</button>');
    if (info.onTrash) extraOps.push('<button class="btn small" type="button" data-fa-trash>Papelera</button>');

    const body =
      '<div class="folder-action-head">' +
        '<div class="folder-action-icon"><span class="folder-icon ' + esc(info.tone || 'blue') + '" style="transform:scale(1.2)"><span class="emoji">' + esc(info.emoji || '📁') + '</span></span></div>' +
        '<div><h3>' + esc(info.name) + '</h3><p>' + esc(subtitleParts.join(' · ')) + '</p></div>' +
      '</div>' +
      '<div class="folder-action-privacy"><span>🔒</span><div><b>Esta carpeta es privada</b><small>Primero podés revisarla. Nada se comparte todavía.</small></div></div>' +
      '<div class="folder-action-choices">' +
        '<button class="folder-choice primary-choice" type="button" data-fa-open>' +
          '<span class="folder-choice-icon">↗</span>' +
          '<span><b>Abrir carpeta</b><small>Entrar y explorar sus archivos con 21 visores.</small></span>' +
          '<span class="folder-choice-arrow">›</span>' +
        '</button>' +
        (info.onPublish ? '<button class="folder-choice publish-choice" type="button" data-fa-publish>' +
          '<span class="folder-choice-icon">✧</span>' +
          '<span><b>Preparar para publicar</b><small>Revisar privacidad, secretos y elegir uno de los 20 diseños.</small></span>' +
          '<span class="folder-choice-arrow">›</span>' +
        '</button>' : '') +
        (info.onShare ? '<button class="folder-choice" type="button" data-fa-share>' +
          '<span class="folder-choice-icon">🔗</span>' +
          '<span><b>Compartir sala en vivo (QR)</b><small>Crear enlaces separados de Ver / Editar en 127.0.0.1 o túnel.</small></span>' +
          '<span class="folder-choice-arrow">›</span>' +
        '</button>' : '') +
      '</div>' +
      (extraOps.length ? '<div style="display:flex;gap:6px;flex-wrap:wrap;margin-top:11px">' + extraOps.join('') + '</div>' : '') +
      '<div class="folder-action-foot">✓ Se revisarán los archivos y secretos antes de compartir. La publicación siempre requiere tu confirmación final.</div>';

    openDialog('Opciones de carpeta · ' + info.name, body, '<button class="btn" type="button" data-suiso-close>Cancelar</button>', true);
    const root = $('suiso-dialog-body');
    const bOpen = root.querySelector('[data-fa-open]');
    const bPub = root.querySelector('[data-fa-publish]');
    const bShare = root.querySelector('[data-fa-share]');
    if (bOpen) bOpen.onclick = () => { closeDialog(); info.onOpen && info.onOpen(); };
    if (bPub) bPub.onclick = () => { closeDialog(); info.onPublish && info.onPublish(); };
    if (bShare) bShare.onclick = () => { closeDialog(); info.onShare && info.onShare(); };
    const bRen = root.querySelector('[data-fa-rename]');
    const bZip = root.querySelector('[data-fa-zip]');
    const bTr = root.querySelector('[data-fa-trash]');
    if (bRen) bRen.onclick = () => { closeDialog(); info.onRename && info.onRename(); };
    if (bZip) bZip.onclick = () => { closeDialog(); info.onZip && info.onZip(); };
    if (bTr) bTr.onclick = () => { closeDialog(); info.onTrash && info.onTrash(); };
  }

  function renderDesignsView() {
    const host = $('view-designs');
    if (!host) return;
    const app = global.__SUISO_APP__;
    const friendly = (app && app.getFriendlyNames && app.getFriendlyNames()) || {};
    const selectedId = (app && app.getSelectedTemplate && app.getSelectedTemplate()) || 'audio-player';
    const allIds = Object.keys(friendly);
    const q = state.designQuery.trim().toLowerCase();
    const shown = allIds.filter((id) => {
      const f = friendly[id];
      const catOk = state.designFilter === 'all' || f.cat === state.designFilter;
      const qOk = !q || (id + ' ' + f.title + ' ' + f.sub + ' ' + f.sample).toLowerCase().includes(q);
      return catOk && qOk;
    });

    const cats = ['all', 'web', 'files', 'docs', 'data', 'interactive'];
    host.innerHTML =
      '<div class="section-intro"><div><h1>20 diseños visuales</h1><p>Experiencias estáticas completas (cero CDN, cero IA) para transformar una carpeta en una página web.</p></div></div>' +
      '<div class="welcome-strip"><span class="welcome-icon">✧</span><span><b>Elegí un diseño o dejá que Suiso sugiera uno:</b> al preparar una carpeta, inspeccionamos tus archivos localmente y te recomendamos la plantilla ideal.</span></div>' +
      '<div style="max-width:400px;margin-bottom:10px"><input id="suiso-design-search" class="suiso-path-input" style="width:100%;height:35px" type="search" placeholder="Buscar entre los 20 diseños…" value="' + esc(state.designQuery) + '" aria-label="Buscar diseños"></div>' +
      '<div class="filter-chips">' + cats.map((c) => '<button type="button" class="filter-chip ' + (state.designFilter === c ? 'active' : '') + '" data-dcat="' + c + '">' + esc(CAT_LABELS[c]) + '</button>').join('') + '</div>' +
      '<div class="design-grid">' + shown.map((id) => {
        const f = friendly[id];
        const svg = (global.P2SThumbnails && global.P2SThumbnails.render) ? global.P2SThumbnails.render(id) : '';
        return '<button type="button" class="template-card ' + (selectedId === id ? 'selected' : '') + '" data-dcard="' + esc(id) + '">' +
          '<div class="template-art">' + svg + '</div>' +
          '<div class="template-info">' +
            '<strong>' + esc(f.title) + '</strong>' +
            '<small>' + esc(f.sub) + '</small>' +
            '<div class="template-foot"><span class="tag">' + esc(CAT_LABELS[f.cat] || f.cat) + '</span>' + (selectedId === id ? '<span class="tag recommended">Elegido</span>' : '') + '<span class="template-arrow">›</span></div>' +
          '</div></button>';
      }).join('') + '</div>' +
      '<div class="info-note" style="margin-top:13px"><span>💡</span><span>Estos 20 diseños son templates completos del motor en <code>site/</code>. El <b>Constructor modular</b> arma otra cosa: una receta combinable y un HTML único autocontenido.</span></div>';

    const searchInp = $('suiso-design-search');
    if (searchInp) {
      searchInp.oninput = (ev) => {
        state.designQuery = ev.target.value;
        const pos = ev.target.selectionStart;
        renderDesignsView();
        const again = $('suiso-design-search');
        if (again) { again.focus(); again.setSelectionRange(pos, pos); }
      };
    }
    host.querySelectorAll('[data-dcat]').forEach((b) => {
      b.onclick = () => { state.designFilter = b.getAttribute('data-dcat'); renderDesignsView(); };
    });
    host.querySelectorAll('[data-dcard]').forEach((b) => {
      b.onclick = () => openDesignDetail(b.getAttribute('data-dcard'));
    });
  }

  function openDesignDetail(id) {
    const app = global.__SUISO_APP__;
    const friendly = (app && app.getFriendlyNames && app.getFriendlyNames()) || {};
    const f = friendly[id];
    if (!f) return;
    const svg = (global.P2SThumbnails && global.P2SThumbnails.render) ? global.P2SThumbnails.render(id) : '';
    const currentRoot = global.FischglasExplorer && global.FischglasExplorer.getCurrentRoot ? global.FischglasExplorer.getCurrentRoot() : '';
    openDialog(
      f.title,
      '<div class="template-art" style="height:130px;border-radius:10px;border:1px solid #c4ddeb">' + svg + '</div>' +
      '<div style="margin:12px 0 6px"><span class="tag">' + esc(CAT_LABELS[f.cat] || f.cat) + '</span> <span class="tag">' + esc(id) + '</span></div>' +
      '<p style="margin:6px 0"><b>' + esc(f.sub) + '</b> — ' + esc(f.sample) + '.</p>' +
      '<div class="info-note"><span>ℹ️</span><span>Al preparar una carpeta con este diseño, Suiso genera <code>site/</code> sin tocar tus archivos originales y revisa secretos antes de publicar.</span></div>',
      '<button class="btn" type="button" data-suiso-close>Volver</button>' +
      '<button class="btn primary" type="button" id="suiso-use-design">' + (currentRoot ? 'Preparar carpeta actual con este diseño' : 'Elegir carpeta y usar diseño') + '</button>',
      false
    );
    const btn = $('suiso-use-design');
    if (btn) {
      btn.onclick = () => {
        closeDialog();
        if (app && app.selectTemplate) app.selectTemplate(id);
        logActivity('Elegiste el diseño “' + f.title + '”', 'Diseños');
        if (app && app.publishFolder) app.publishFolder(currentRoot || '', id);
      };
    }
  }

  function downloadBlob(content, name, type) {
    const blob = new Blob([content], { type });
    const a = document.createElement('a');
    const url = URL.createObjectURL(blob);
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  function renderBuilderView() {
    const host = $('view-builder');
    if (!host) return;
    const b = state.builder;
    const selected = MODULES.filter((m) => b.selected.includes(m[0]));
    const currentRoot = global.FischglasExplorer && global.FischglasExplorer.getCurrentRoot ? global.FischglasExplorer.getCurrentRoot() : '';
    const bgMap = {
      aero: 'linear-gradient(155deg,#f9fdff,#e7f7ff 62%,#effbe9)',
      mint: 'linear-gradient(155deg,#eafff0,#c4eed4)',
      graphite: 'linear-gradient(155deg,#5a6876,#c6d1da)',
      night: 'linear-gradient(155deg,#182d49,#294e70)'
    };

    host.innerHTML =
      '<div class="section-intro"><div><h1>Constructor modular</h1><p>Combiná módulos y armá una receta <code>.fg-template.json</code> o exportá un HTML único sin CDN.</p></div></div>' +
      '<div class="builder-layout">' +
        '<section class="pane builder-panel">' +
          '<h3 class="panel-title">① Elegí qué bloques tendrá tu página <span class="tag">' + selected.length + ' elegidos</span></h3>' +
          '<div style="display:grid;grid-template-columns:1fr 1fr;gap:8px;margin-bottom:10px">' +
            '<input id="sb-name" class="suiso-path-input" value="' + esc(b.name) + '" placeholder="Nombre de la página">' +
            '<input id="sb-desc" class="suiso-path-input" value="' + esc(b.description) + '" placeholder="Descripción breve">' +
          '</div>' +
          '<div class="module-grid">' + MODULES.map((m) =>
            '<label class="module-option"><input type="checkbox" data-sb-mod="' + m[0] + '" ' + (b.selected.includes(m[0]) ? 'checked' : '') + '><span><b>' + esc(m[1]) + '</b><small>' + esc(m[2]) + '</small></span></label>'
          ).join('') + '</div>' +
          '<div class="control-group"><h3 class="panel-title">② Tema visual</h3><div class="seg-control">' +
            [['aero', 'Aero'], ['mint', 'Menta'], ['graphite', 'Grafito'], ['night', 'Noche']].map(([id, lbl]) =>
              '<button type="button" data-sb-theme="' + id + '" class="' + (b.theme === id ? 'active' : '') + '">' + lbl + '</button>'
            ).join('') +
          '</div></div>' +
          '<div class="control-group"><h3 class="panel-title">③ Distribución</h3><div class="seg-control">' +
            [['tabs', 'Pestañas'], ['stacked', 'En columna'], ['grid', 'Cuadrícula']].map(([id, lbl]) =>
              '<button type="button" data-sb-layout="' + id + '" class="' + (b.layout === id ? 'active' : '') + '">' + lbl + '</button>'
            ).join('') +
          '</div></div>' +
          '<div class="builder-actions">' +
            '<button class="btn" type="button" id="sb-save-recipe">↓ Guardar receta .fg-template.json</button>' +
            '<button class="btn primary" type="button" id="sb-export-html">↗ Exportar HTML único' + (currentRoot ? ' en carpeta actual' : '') + '</button>' +
          '</div>' +
          '<p class="panel-sub" style="margin:10px 0 0">' + (currentRoot ? ('Carpeta activa: <b>' + esc(currentRoot) + '</b> (se guardará ahí sin pisar tus archivos).') : 'Si abrís una carpeta en Archivos, se guarda directo ahí; si no, se descarga a tu PC.') + '</p>' +
        '</section>' +
        '<aside class="pane builder-preview">' +
          '<div class="preview-browser"><span>Vista previa en vivo</span><span class="preview-address">pagina-modular.html</span></div>' +
          '<div class="mini-site" style="background:' + bgMap[b.theme] + ';color:' + (b.theme === 'night' ? '#f5fbff' : '#365f7b') + '">' +
            '<div class="mini-hero"><div style="font-size:24px">🌐</div><h3>' + esc(b.name || 'Mi espacio') + '</h3><p>' + esc(b.description || '') + '</p></div>' +
            (b.layout === 'tabs' ? '<div style="display:flex;flex-wrap:wrap;gap:5px;margin-top:10px">' + selected.map((m) => '<span class="tag">' + MOD_ICONS[m[0]] + ' ' + esc(m[1]) + '</span>').join('') + '</div>' : '') +
            '<div class="mini-module-grid" style="grid-template-columns:' + (b.layout === 'grid' ? 'repeat(2,1fr)' : '1fr') + '">' +
              (selected.length ? selected.map((m) => '<div class="mini-module"><b>' + MOD_ICONS[m[0]] + ' ' + esc(m[1]) + '</b>' + esc(m[2]) + '</div>').join('') : '<div class="mini-module">Marcá al menos un módulo.</div>') +
            '</div>' +
          '</div>' +
        '</aside>' +
      '</div>';

    $('sb-name').oninput = (ev) => { b.name = ev.target.value; const h3 = host.querySelector('.mini-hero h3'); if (h3) h3.textContent = b.name || 'Mi espacio'; };
    $('sb-desc').oninput = (ev) => { b.description = ev.target.value; const p = host.querySelector('.mini-hero p'); if (p) p.textContent = b.description; };
    host.querySelectorAll('[data-sb-mod]').forEach((c) => {
      c.onchange = () => {
        const id = c.getAttribute('data-sb-mod');
        b.selected = c.checked ? b.selected.concat(id) : b.selected.filter((x) => x !== id);
        renderBuilderView();
      };
    });
    host.querySelectorAll('[data-sb-theme]').forEach((btn) => {
      btn.onclick = () => { b.theme = btn.getAttribute('data-sb-theme'); renderBuilderView(); };
    });
    host.querySelectorAll('[data-sb-layout]').forEach((btn) => {
      btn.onclick = () => { b.layout = btn.getAttribute('data-sb-layout'); renderBuilderView(); };
    });

    $('sb-save-recipe').onclick = async () => {
      if (!b.selected.length) { toast('Elegí al menos un módulo'); return; }
      const tpl = { name: b.name || 'Mi plantilla', description: b.description, theme: b.theme, layout: b.layout, modules: b.selected };
      const slug = (tpl.name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'suiso-plantilla') + '.fg-template.json';
      if (currentRoot && global.FischglasAdapter && global.FischglasAdapter.builderSave) {
        try {
          const out = await global.FischglasAdapter.builderSave(currentRoot, tpl, slug);
          toast('Receta guardada en ' + (out.exportedPath || slug));
          logActivity('Guardaste receta modular “' + tpl.name + '”', 'Constructor');
          return;
        } catch (err) { toast(err.message); return; }
      }
      downloadBlob(JSON.stringify(Object.assign({ schemaVersion: 1, createdAt: new Date().toISOString() }, tpl), null, 2), slug, 'application/json');
      toast('Receta descargada: ' + slug);
      logActivity('Exportaste receta modular “' + tpl.name + '”', 'Constructor');
    };

    $('sb-export-html').onclick = async () => {
      if (!b.selected.length) { toast('Elegí al menos un módulo'); return; }
      const tpl = { name: b.name || 'Mi página Suiso', description: b.description, theme: b.theme, layout: b.layout, modules: b.selected };
      if (currentRoot && global.FischglasAdapter && global.FischglasAdapter.builderExportHTML) {
        try {
          const out = await global.FischglasAdapter.builderExportHTML(currentRoot, tpl, 'pagina-modular.html');
          toast('HTML sin CDN guardado en ' + out.entry.relPath);
          logActivity('Exportaste HTML modular “' + out.entry.relPath + '”', 'Constructor');
          return;
        } catch (err) { toast(err.message); return; }
      }
      const cards = selected.map((m) => '<section style="background:#fff;border-radius:14px;padding:18px;border:1px solid #c5dce9"><h2>' + MOD_ICONS[m[0]] + ' ' + esc(m[1]) + '</h2><p>' + esc(m[2]) + '</p></section>').join('');
      const html = '<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>' + esc(tpl.name) + '</title></head><body style="margin:0;padding:24px;font-family:Segoe UI,sans-serif;background:' + bgMap[b.theme] + '"><main style="max-width:960px;margin:auto;display:grid;gap:14px"><header style="padding:28px;border-radius:18px;background:linear-gradient(135deg,#1688d7,#67c7f0);color:#fff;text-align:center"><h1>' + esc(tpl.name) + '</h1><p>' + esc(tpl.description) + '</p></header>' + cards + '</main></body></html>';
      downloadBlob(html, 'mi-pagina-suiso.html', 'text/html;charset=utf-8');
      toast('HTML modular descargado');
      logActivity('Exportaste HTML modular autocontenido', 'Constructor');
    };
  }

  function renderActivity() {
    const host = $('view-activity');
    if (!host) return;
    host.innerHTML =
      '<div class="section-intro"><div><h1>Actividad</h1><p>Registro local de las acciones realizadas en esta sesión.</p></div></div>' +
      '<div class="info-note"><span>◷</span><span>Todas las acciones ocurren en tu dispositivo (127.0.0.1). Ningún evento sale de tu computadora.</span></div>' +
      '<div class="activity-list">' +
        (state.activity.length
          ? state.activity.map((a) => '<div class="activity-item"><span class="activity-icon">' + a.icon + '</span><div><b>' + esc(a.text) + '</b><small>' + esc(a.when) + ' · ' + esc(a.area) + '</small></div></div>').join('')
          : '<div class="empty-state"><div class="empty-ico">◴</div><strong>Todavía no hay actividad</strong>Las acciones que hagas en esta sesión aparecerán acá.</div>') +
      '</div>';
  }

  async function openVisualEditorFromNav() {
    if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('editor');
    if (global.SuisoVisualEditor && typeof global.SuisoVisualEditor.render === 'function') {
      global.SuisoVisualEditor.render();
    }
    logActivity('Abriste el Editor visual', 'Editor');
  }

  let activeToolCleanup = null;
  let activeToolSection = 'batch';

  function cleanupToolsView() {
    if (typeof activeToolCleanup === 'function') {
      try { activeToolCleanup(); } catch {}
      activeToolCleanup = null;
    }
  }

  function renderToolsView(initialSection) {
    const host = $('view-tools');
    if (!host) return;
    cleanupToolsView();
    host.textContent = '';

    const suite = global.SuisoToolsSuite;
    const ex = global.FischglasExplorer;
    const currentRoot = (ex && ex._ctx && ex._ctx.st && ex._ctx.st.root) || '';
    const currentDir = (ex && ex._ctx && ex._ctx.st && ex._ctx.st.dir) || '';
    const displayFolder = (ex && ex.getCurrentRoot && ex.getCurrentRoot()) || '';

    const intro = document.createElement('div');
    intro.className = 'section-intro';
    const introLeft = document.createElement('div');
    const h1 = document.createElement('h1');
    h1.textContent = 'Herramientas locales';
    const p = document.createElement('p');
    p.textContent = 'Renombrado en lote, duplicados, cifrado AES-256-GCM, redacción de imágenes, subtítulos, grabador, etiquetas y utilidades Dev 100 % offline.';
    introLeft.append(h1, p);
    const introRight = document.createElement('div');
    introRight.style.display = 'flex';
    introRight.style.gap = '8px';
    introRight.style.alignItems = 'center';
    introRight.style.flexWrap = 'wrap';
    const folderChip = document.createElement('span');
    folderChip.className = 'status-pill' + (displayFolder ? ' ok' : '');
    folderChip.textContent = displayFolder ? ('📁 ' + displayFolder) : 'Sin carpeta abierta (algunas herramientas piden abrir una)';
    introRight.appendChild(folderChip);
    if (!displayFolder) {
      const btnPick = document.createElement('button');
      btnPick.type = 'button';
      btnPick.className = 'btn small primary';
      btnPick.textContent = 'Elegir carpeta';
      btnPick.onclick = async () => {
        if (global.FischglasAdapter && global.FischglasAdapter.pickFolder) {
          try {
            const res = await global.FischglasAdapter.pickFolder();
            if (res && res.folder && ex && ex.openFolder) {
              await ex.openFolder(res.folder);
              renderToolsView(activeToolSection);
            }
          } catch (err) { toast(err.message); }
        }
      };
      introRight.appendChild(btnPick);
    }
    intro.append(introLeft, introRight);
    host.appendChild(intro);

    if (!suite) {
      const note = document.createElement('div');
      note.className = 'info-note';
      note.textContent = 'El módulo SuisoToolsSuite no está cargado en esta vista.';
      host.appendChild(note);
      return;
    }

    const sections = [
      ['batch', '✏ Renombrado masivo', suite.renderBatchRenamePanel],
      ['dups', '🔍 Duplicados', suite.renderDuplicatesPanel],
      ['crypto', '🔒 Cifrado AES-GCM', suite.renderEncryptorPanel],
      ['redact', '🖍️ Tapar datos', suite.renderRedactorPanel],
      ['subs', '💬 Subtítulos', suite.renderSubtitlePanel],
      ['rec', '🎙 Grabador', suite.renderRecorderPanel],
      ['tags', '★ Etiquetas', suite.renderTagsBar],
      ['dev', '🧰 Dev Tools', suite.renderDevToolsPanel]
    ];
    if (initialSection && sections.some((s) => s[0] === initialSection)) {
      activeToolSection = initialSection;
    }

    const chips = document.createElement('div');
    chips.className = 'filter-chips';
    const stage = document.createElement('div');
    stage.className = 'ex-mode-card';
    host.append(chips, stage);

    const mountSection = (sid) => {
      cleanupToolsView();
      activeToolSection = sid;
      chips.textContent = '';
      sections.forEach(([id, lbl]) => {
        const b = document.createElement('button');
        b.type = 'button';
        b.className = 'filter-chip' + (id === activeToolSection ? ' active' : '');
        b.setAttribute('data-tool-tab', id);
        b.textContent = lbl;
        b.onclick = () => mountSection(id);
        chips.appendChild(b);
      });
      const found = sections.find((s) => s[0] === activeToolSection) || sections[0];
      stage.textContent = '';
      const maybeCleanup = found[2](stage, { root: currentRoot, dir: currentDir });
      if (typeof maybeCleanup === 'function') activeToolCleanup = maybeCleanup;
    };

    mountSection(activeToolSection);
  }

  async function renderPacksView() {
    const host = $('view-packs');
    if (!host) return;
    host.textContent = '';

    const intro = document.createElement('div');
    intro.className = 'section-intro';
    const introLeft = document.createElement('div');
    const h1 = document.createElement('h1');
    h1.textContent = 'Centro de Packs';
    const p = document.createElement('p');
    p.textContent = 'Las 8 suites vienen incluidas de fábrica y verificadas con Ed25519 + SHA-256, pero desactivadas por defecto (0 MB RAM). Habilitá solo las que necesites.';
    introLeft.append(h1, p);
    intro.appendChild(introLeft);
    host.appendChild(intro);

    const mount = document.createElement('div');
    host.appendChild(mount);

    if (!global.SuisoPacksUI || typeof global.SuisoPacksUI.renderPackCenter !== 'function') {
      const note = document.createElement('div');
      note.className = 'info-note';
      note.textContent = 'El módulo SuisoPacksUI no está cargado en esta vista.';
      mount.appendChild(note);
      return;
    }

    const currentRoot = (global.FischglasExplorer && global.FischglasExplorer.getCurrentRoot && global.FischglasExplorer.getCurrentRoot()) || '';
    await global.SuisoPacksUI.renderPackCenter(mount, {
      root: currentRoot,
      toast,
      confirm: (msg) => confirmDialog('Confirmar paquete opcional', msg, 'Confirmar', false)
    });
  }

  function onScreenChanged(name) {
    if (state.currentScreen === 'tools' && name !== 'tools') {
      cleanupToolsView();
    }
    if (state.currentScreen === 'packs' && name !== 'packs' && global.SuisoPacksUI && typeof global.SuisoPacksUI.destroyAllSuites === 'function') {
      global.SuisoPacksUI.destroyAllSuites();
    }
    state.currentScreen = name;
    const explorerMode = name === 'explorer';
    if ($('mainToolbar')) $('mainToolbar').style.display = explorerMode ? '' : 'none';
    if ($('fileActions')) $('fileActions').style.display = explorerMode ? '' : 'none';

    const names = {
      explorer: 'Archivos',
      sites: 'Mis sitios',
      designs: '20 diseños',
      builder: 'Constructor modular',
      editor: 'Editor visual',
      tools: 'Herramientas',
      packs: 'Centro de Packs',
      activity: 'Actividad',
      settings: 'Ajustes',
      help: 'Ayuda',
      wizard: 'Preparar publicación',
      home: 'Inicio'
    };
    if ($('titleCaption')) {
      if (!explorerMode) {
        $('titleCaption').textContent = '— ' + (names[name] || 'Suiso');
      } else {
        const exSt = global.FischglasExplorer && global.FischglasExplorer._ctx && global.FischglasExplorer._ctx.st;
        if (exSt && exSt.mode === 'share') {
          $('titleCaption').textContent = '— Salas y QR';
        } else {
          const curLbl = ($('suiso-page-title') && $('suiso-page-title').textContent) || 'Esta PC';
          $('titleCaption').textContent = '— Archivos · ' + curLbl;
        }
      }
    }
    $$('[data-nav]').forEach((b) => {
      const k = b.getAttribute('data-nav');
      b.classList.toggle('active', k === name);
    });
    if (!explorerMode) {
      $$('[data-location]').forEach((b) => b.classList.remove('active'));
    }
    $$('[data-mobile]').forEach((b) => {
      const m = b.getAttribute('data-mobile');
      const isRecent = explorerMode && global.FischglasExplorer && global.FischglasExplorer._ctx.st.virtualMode === 'recent';
      const activeKey = isRecent ? 'recent' : (explorerMode ? 'files' : (m === name ? name : 'more'));
      b.classList.toggle('active', m === activeKey);
    });

    if (name === 'designs') renderDesignsView();
    if (name === 'builder') renderBuilderView();
    if (name === 'editor' && global.SuisoVisualEditor) global.SuisoVisualEditor.render();
    if (name === 'tools') renderToolsView();
    if (name === 'packs') renderPacksView();
    if (name === 'activity') renderActivity();
  }

  function syncSidebarLocation(locId) {
    $$('[data-nav]').forEach((b) => b.classList.toggle('active', locId === 'recent' && b.getAttribute('data-nav') === 'recent'));
    $$('[data-location]').forEach((b) => b.classList.toggle('active', b.getAttribute('data-location') === locId));
    $$('[data-mobile]').forEach((b) => {
      const m = b.getAttribute('data-mobile');
      b.classList.toggle('active', (locId === 'recent' && m === 'recent') || (locId !== 'recent' && m === 'files'));
    });
  }

  function syncSidebarPath(absPath) {
    const norm = (p) => String(p || '').toLowerCase().replace(/[\\/]+$/, '');
    const clean = norm(absPath);
    if (clean && (clean === norm(state.primaryHome) || clean === norm(state.home))) {
      syncSidebarLocation('home');
      return;
    }
    const match = state.locations.find((l) => l.path && norm(l.path) === clean);
    syncSidebarLocation(match ? match.id : '');
  }

  async function loadLocations() {
    const token = global.__P2S_UI_TOKEN__ || '';
    try {
      const res = await fetch('/api/locations', { headers: { 'X-UI-Token': token }, cache: 'no-store' });
      if (res.ok) {
        const data = await res.json();
        state.home = data.home || '';
        state.primaryHome = data.primaryHome || data.home || '';
        state.drives = data.drives || [];
        state.userRoots = data.userRoots || [];
        state.locations = data.locations || [];
      }
    } catch {}
    const ex = global.FischglasExplorer;
    const hasStandalone = !!new URLSearchParams(global.location.search || '').get('open');
    if (!state.booted && !hasStandalone && state.primaryHome && ex && ex._ctx && ex._ctx.st.virtualMode === 'thispc' && !ex._ctx.st.root) {
      state.booted = true;
      await ex.openFolder(state.primaryHome, 'replace', { silentActivity: true });
      return;
    }
    state.booted = true;
    if (ex && ex._ctx.st.virtualMode === 'thispc') {
      ex.renderThisPC();
    }
  }

  function wireEvents() {
    // Barra lateral: ubicaciones del dispositivo
    $$('[data-location]').forEach((btn) => {
      btn.onclick = () => {
        const id = btn.getAttribute('data-location');
        if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('explorer');
        if (id === 'root') {
          if (global.FischglasExplorer) global.FischglasExplorer.showThisPC(true);
          return;
        }
        if (id === 'home') {
          const homeTarget = state.primaryHome || state.home;
          if (homeTarget && global.FischglasExplorer) {
            global.FischglasExplorer.openFolder(homeTarget, true);
          } else if (global.FischglasExplorer) {
            global.FischglasExplorer.showThisPC(true);
          }
          return;
        }
        const found = state.locations.find((l) => l.id === id);
        if (found && found.path && global.FischglasExplorer) {
          global.FischglasExplorer.openFolder(found.path, true);
        } else {
          toast('Esa carpeta estándar no existe en este usuario. Usá «＋ Importar carpeta».');
        }
      };
    });

    // Barra lateral: secciones Suiso
    $$('[data-nav]').forEach((btn) => {
      btn.onclick = () => {
        const target = btn.getAttribute('data-nav');
        if (target === 'recent') {
          if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('explorer');
          if (global.FischglasExplorer) global.FischglasExplorer.showRecent(true);
          return;
        }
        if (target === 'editor') {
          openVisualEditorFromNav();
          return;
        }
        if (target === 'share') {
          if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('explorer');
          if (global.FischglasExplorer) global.FischglasExplorer.setMode('share');
          if ($('titleCaption')) $('titleCaption').textContent = '— Salas y QR';
          return;
        }
        if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen(target);
      };
    });

    // Navegación inferior móvil (5 accesos)
    $$('[data-mobile]').forEach((btn) => {
      btn.onclick = () => {
        const m = btn.getAttribute('data-mobile');
        if (m === 'files') {
          if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('explorer');
          if (global.FischglasExplorer) global.FischglasExplorer.showThisPC(true);
          return;
        }
        if (m === 'recent') {
          if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('explorer');
          if (global.FischglasExplorer) global.FischglasExplorer.showRecent(true);
          return;
        }
        if (m === 'sites' || m === 'designs') {
          if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen(m);
          return;
        }
        // "Más"
        openDialog(
          'Más opciones',
          '<div class="choice-grid">' +
            '<button class="choice" type="button" data-more="tools"><b>⚙ Acciones y modos</b><small>Copiar, mover, ZIP, papelera, música, fotos y pizarra.</small></button>' +
            '<button class="choice" type="button" data-more="tools-suite"><b>🧰 Herramientas locales</b><small>Renombrado en lote, duplicados, AES-GCM, subtítulos y Dev Tools.</small></button>' +
            '<button class="choice" type="button" data-more="packs"><b>📦 Centro de Packs</b><small>Suites opcionales firmadas con Ed25519 (OCR, FFmpeg, CodeMirror, Yjs).</small></button>' +
            '<button class="choice" type="button" data-more="builder"><b>🧩 Constructor modular</b><small>Combinar módulos y exportar HTML.</small></button>' +
            '<button class="choice" type="button" data-more="editor"><b>✎ Editor visual</b><small>Personalizar aspecto y secciones.</small></button>' +
            '<button class="choice" type="button" data-more="share"><b>🔗 Salas y QR</b><small>Compartir carpetas con Ver / Editar.</small></button>' +
            '<button class="choice" type="button" data-more="activity"><b>◴ Actividad</b><small>Ver cambios de esta sesión.</small></button>' +
            '<button class="choice" type="button" data-more="settings"><b>⚙ Ajustes</b><small>Preferencias, demonio y VPS.</small></button>' +
            '<button class="choice" type="button" data-more="help"><b>❔ Ayuda</b><small>Cómo se usa Suiso.</small></button>' +
          '</div>',
          '<button class="btn" type="button" data-suiso-close>Cerrar</button>',
          true
        );
        $('suiso-dialog-body').querySelectorAll('[data-more]').forEach((x) => {
          x.onclick = () => {
            const dest = x.getAttribute('data-more');
            closeDialog();
            if (dest === 'tools') {
              if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('explorer');
              openPopoverMenu($('suiso-menu-btn'));
            } else if (dest === 'tools-suite') {
              if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('tools');
            } else if (dest === 'editor') openVisualEditorFromNav();
            else if (dest === 'share') {
              if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('explorer');
              if (global.FischglasExplorer) global.FischglasExplorer.setMode('share');
            } else if (global.__SUISO_APP__) {
              global.__SUISO_APP__.showScreen(dest);
            }
          };
        });
      };
    });

    // Menú contextual ☰ estilo referencia.html (botón superior + botón Acciones y modos)
    if ($('suiso-menu-btn')) {
      $('suiso-menu-btn').onclick = () => openPopoverMenu($('suiso-menu-btn'));
    }
    if ($('suiso-tools-toggle')) {
      $('suiso-tools-toggle').onclick = () => openPopoverMenu($('suiso-tools-toggle'));
    }
    if ($('suiso-pop-bd')) {
      $('suiso-pop-bd').onclick = closePopoverMenu;
    }

    // Switches de Ajustes
    $$('[data-setting]').forEach((btn) => {
      btn.onclick = () => {
        const key = btn.getAttribute('data-setting');
        state.settings[key] = !state.settings[key];
        btn.setAttribute('aria-checked', String(state.settings[key]));
        document.documentElement.classList.toggle('no-motion', !state.settings.animations);
        saveSettings();
        if (['extensions', 'showHidden'].includes(key) && global.FischglasExplorer) {
          if (global.FischglasExplorer._ctx.st.virtualMode === 'folder') global.FischglasExplorer._ctx.loadCurrentDir(false);
          else global.FischglasExplorer.renderEntries();
        }
        toast('Preferencia actualizada');
      };
    });

    // Acordeón de Ayuda
    $$('#suiso-help-list .help-question').forEach((btn) => {
      btn.onclick = () => {
        const card = btn.closest('.help-card');
        if (!card) return;
        card.classList.toggle('open');
        btn.setAttribute('aria-expanded', String(card.classList.contains('open')));
      };
    });

    // Diálogo contextual Suiso
    if ($('suiso-dialog-close')) $('suiso-dialog-close').onclick = closeDialog;
    if ($('suiso-dialog-backdrop')) {
      $('suiso-dialog-backdrop').onclick = (ev) => {
        if (ev.target && ev.target.id === 'suiso-dialog-backdrop') closeDialog();
      };
    }

    // Controles de ventana en barra de título
    if ($('suiso-win-max')) {
      $('suiso-win-max').onclick = () => {
        const shell = $('appShell');
        if (!shell) return;
        const full = shell.style.width === '100vw';
        shell.style.width = full ? '' : '100vw';
        shell.style.height = full ? '' : '100vh';
        shell.style.borderRadius = full ? '' : '0';
      };
    }
    if ($('suiso-win-close')) {
      $('suiso-win-close').onclick = async () => {
        const token = global.__P2S_UI_TOKEN__ || '';
        await fetch('/api/shutdown', { method: 'POST', headers: { 'X-UI-Token': token } }).catch(() => {});
        window.close();
      };
    }

    // Atajos de teclado Suiso (Esc, Ctrl+F, Ctrl+K)
    document.addEventListener('keydown', (ev) => {
      if (ev.key === 'Escape') { closePopoverMenu(); closeDialog(); }
      if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'f' && state.currentScreen === 'explorer') {
        ev.preventDefault();
        if ($('ex-search-input')) $('ex-search-input').focus();
      }
      if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'k') {
        ev.preventDefault();
        if (global.__SUISO_APP__) global.__SUISO_APP__.showScreen('designs');
        if ($('suiso-design-search')) $('suiso-design-search').focus();
      }
    });
  }

  function init() {
    hydrateNavTiles();
    loadSettings();
    wireEvents();
    onScreenChanged('explorer');
    loadLocations();
  }

  global.SuisoShell = {
    settings: state.settings,
    toast,
    getLocations: () => state.locations,
    getDrives: () => state.drives,
    getUserRoots: () => state.userRoots,
    getPrimaryHome: () => state.primaryHome || state.home,
    logActivity,
    renderToolsView,
    renderPacksView,
    openFolderActions,
    openDialog,
    closeDialog,
    promptDialog,
    confirmDialog,
    openPopoverMenu,
    closePopoverMenu,
    renderTileSVG,
    onScreenChanged,
    syncSidebarLocation,
    syncSidebarPath,
    goToThisPC: () => {
      if (!global.FischglasExplorer) return;
      const homeTarget = state.primaryHome || state.home;
      if (homeTarget) global.FischglasExplorer.openFolder(homeTarget, true);
      else global.FischglasExplorer.showThisPC(true);
    }
  };

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})(window);
