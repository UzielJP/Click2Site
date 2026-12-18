/* Suisō 2007 Shell Controller — conecta la estética Frutiger Aero 2007 (escritorio + móvil)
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
    locations: [],
    activity: [],
    currentScreen: 'explorer',
    designFilter: 'all',
    designQuery: '',
    builder: {
      name: 'Mi página Suisō',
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
    const icons = { Editor: '✎', Diseños: '✧', Constructor: '🧩', Sitios: '◉', Salas: '🔗' };
    state.activity.unshift({
      text,
      area: area || 'Archivos',
      when: new Date().toLocaleString('es-AR', { dateStyle: 'short', timeStyle: 'short' }),
      icon: icons[area] || '▣'
    });
    state.activity = state.activity.slice(0, 60);
    if (state.currentScreen === 'activity') renderActivity();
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
        '<button class="folder-choice publish-choice" type="button" data-fa-publish>' +
          '<span class="folder-choice-icon">✧</span>' +
          '<span><b>Preparar para publicar</b><small>Revisar privacidad, secretos y elegir uno de los 20 diseños.</small></span>' +
          '<span class="folder-choice-arrow">›</span>' +
        '</button>' +
        '<button class="folder-choice" type="button" data-fa-share>' +
          '<span class="folder-choice-icon">🔗</span>' +
          '<span><b>Compartir sala en vivo (QR)</b><small>Crear enlaces separados de Ver / Editar en 127.0.0.1 o túnel.</small></span>' +
          '<span class="folder-choice-arrow">›</span>' +
        '</button>' +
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
      '<div class="welcome-strip"><span class="welcome-icon">✧</span><span><b>Elegí un diseño o dejá que Suisō sugiera uno:</b> al preparar una carpeta, inspeccionamos tus archivos localmente y te recomendamos la plantilla ideal.</span></div>' +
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
      '<div class="info-note"><span>ℹ️</span><span>Al preparar una carpeta con este diseño, Suisō genera <code>site/</code> sin tocar tus archivos originales y revisa secretos antes de publicar.</span></div>',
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
      const tpl = { name: b.name || 'Mi página Suisō', description: b.description, theme: b.theme, layout: b.layout, modules: b.selected };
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
    const app = global.__SUISO_APP__;
    const currentRoot = global.FischglasExplorer && global.FischglasExplorer.getCurrentRoot ? global.FischglasExplorer.getCurrentRoot() : '';
    if (global.C2SEditor && currentRoot) {
      // Si la carpeta ya tiene sitio o queremos personalizarla, ofrecer elegir entre sitios existentes o la carpeta abierta
      const sitesRes = app ? await app.api('GET', '/api/sites', undefined, 8000) : { ok: false };
      const sites = (sitesRes.ok && sitesRes.data && sitesRes.data.sites) || [];
      const matching = sites.find((s) => s.folder === currentRoot);
      if (matching) {
        await global.C2SEditor.open({ folder: matching.folder, siteName: matching.name, template: matching.template });
        logActivity('Abriste el Editor visual para “' + matching.name + '”', 'Editor');
        return;
      }
    }
    const sitesRes = app ? await app.api('GET', '/api/sites', undefined, 8000) : { ok: false };
    const sites = (sitesRes.ok && sitesRes.data && sitesRes.data.sites) || [];
    const siteBtns = sites.map((s, i) =>
      '<button class="choice" type="button" data-ed-site="' + i + '"><b>✎ ' + esc(s.name || s.folder) + '</b><small>' + esc(s.template || 'sitio') + '</small></button>'
    ).join('');
    openDialog(
      'Editor visual · Elegí qué página editar',
      '<p style="margin:0 0 10px">Personalizá textos, colores, tipografía, portada, secciones y bloques propios sin tocar código (guarda en <code>site/custom.json</code>).</p>' +
      (siteBtns ? '<div class="choice-grid">' + siteBtns + '</div>' : '<div class="info-note"><span>ℹ️</span><span>Todavía no tenés sitios preparados. Elegí una carpeta para preparar y abrir el Editor visual.</span></div>'),
      '<button class="btn" type="button" data-suiso-close>Cancelar</button>' +
      '<button class="btn primary" type="button" id="suiso-ed-pick-folder">＋ Elegir carpeta para personalizar</button>',
      false
    );
    $('suiso-dialog-body').querySelectorAll('[data-ed-site]').forEach((b) => {
      b.onclick = async () => {
        const s = sites[Number(b.getAttribute('data-ed-site'))];
        closeDialog();
        if (s && global.C2SEditor) {
          await global.C2SEditor.open({ folder: s.folder, siteName: s.name, template: s.template });
          logActivity('Abriste el Editor visual para “' + s.name + '”', 'Editor');
        }
      };
    });
    const pickBtn = $('suiso-ed-pick-folder');
    if (pickBtn) {
      pickBtn.onclick = async () => {
        closeDialog();
        if (global.FischglasAdapter && global.FischglasAdapter.pickFolder) {
          const r = await global.FischglasAdapter.pickFolder();
          if (r && r.folder && app && app.publishFolder) {
            app.publishFolder(r.folder);
          }
        }
      };
    }
  }

  function onScreenChanged(name) {
    state.currentScreen = name;
    const explorerMode = name === 'explorer';
    if ($('mainToolbar')) $('mainToolbar').style.display = explorerMode ? '' : 'none';
    if ($('fileActions')) $('fileActions').style.display = explorerMode ? '' : 'none';

    const names = {
      explorer: 'Archivos',
      sites: 'Mis sitios',
      designs: '20 diseños',
      builder: 'Constructor modular',
      activity: 'Actividad',
      settings: 'Ajustes',
      help: 'Ayuda',
      wizard: 'Preparar publicación',
      home: 'Inicio'
    };
    if (!explorerMode && $('titleCaption')) {
      $('titleCaption').textContent = '— ' + (names[name] || 'Suisō');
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
    const clean = String(absPath || '').toLowerCase();
    const match = state.locations.find((l) => l.path && l.path.toLowerCase() === clean);
    syncSidebarLocation(match ? match.id : '');
  }

  async function loadLocations() {
    const token = global.__P2S_UI_TOKEN__ || '';
    try {
      const res = await fetch('/api/locations', { headers: { 'X-UI-Token': token }, cache: 'no-store' });
      if (res.ok) {
        const data = await res.json();
        state.locations = data.locations || [];
      }
    } catch {}
    if (global.FischglasExplorer && global.FischglasExplorer._ctx.st.virtualMode === 'thispc') {
      global.FischglasExplorer.renderThisPC();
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
        const found = state.locations.find((l) => l.id === id);
        if (found && found.path && global.FischglasExplorer) {
          global.FischglasExplorer.openFolder(found.path, true);
        } else {
          toast('Esa carpeta estándar no existe en este usuario. Usá «＋ Importar carpeta».');
        }
      };
    });

    // Barra lateral: secciones Suisō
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
            '<button class="choice" type="button" data-more="tools"><b>⚙ Herramientas y modos</b><small>Copiar, mover, ZIP, papelera, música, fotos y pizarra.</small></button>' +
            '<button class="choice" type="button" data-more="builder"><b>🧩 Constructor modular</b><small>Combinar módulos y exportar HTML.</small></button>' +
            '<button class="choice" type="button" data-more="editor"><b>✎ Editor visual</b><small>Personalizar aspecto y secciones.</small></button>' +
            '<button class="choice" type="button" data-more="share"><b>🔗 Salas y QR</b><small>Compartir carpetas con Ver / Editar.</small></button>' +
            '<button class="choice" type="button" data-more="activity"><b>◴ Actividad</b><small>Ver cambios de esta sesión.</small></button>' +
            '<button class="choice" type="button" data-more="settings"><b>⚙ Ajustes</b><small>Preferencias, demonio y VPS.</small></button>' +
            '<button class="choice" type="button" data-more="help"><b>❔ Ayuda</b><small>Cómo se usa Suisō.</small></button>' +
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
              const strip = $('suiso-tools-strip');
              if (strip) strip.classList.remove('hidden');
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

    // Botón Herramientas en la barra del explorador
    const toolsToggle = $('suiso-tools-toggle');
    const toolsStrip = $('suiso-tools-strip');
    if (toolsToggle && toolsStrip) {
      toolsToggle.onclick = () => {
        const willShow = toolsStrip.classList.contains('hidden');
        toolsStrip.classList.toggle('hidden', !willShow);
        toolsToggle.setAttribute('aria-expanded', String(willShow));
      };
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

    // Diálogo contextual Suisō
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

    // Atajos de teclado Suisō (Esc, Ctrl+F, Ctrl+K)
    document.addEventListener('keydown', (ev) => {
      if (ev.key === 'Escape') closeDialog();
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
    loadSettings();
    wireEvents();
    onScreenChanged('explorer');
    loadLocations();
  }

  global.SuisoShell = {
    settings: state.settings,
    getLocations: () => state.locations,
    logActivity,
    openFolderActions,
    openDialog,
    closeDialog,
    onScreenChanged,
    syncSidebarLocation,
    syncSidebarPath,
    goToThisPC: () => global.FischglasExplorer && global.FischglasExplorer.showThisPC(true)
  };

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})(window);
