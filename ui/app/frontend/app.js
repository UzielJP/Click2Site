(function () {
  const token = window.__P2S_UI_TOKEN__ || '';
  let i18n = {};
  let templates = [];
  let showAllTemplates = false;
  let activeTemplateCategory = 'all';
  let selectedTemplate = 'audio-player';
  let suggestedTemplate = '';
  let currentFolder = '';
  let currentMode = 'quick';
  let currentMaxFileSize = '';
  let currentPreviewId = '';
  let currentPreviewUrl = '';
  let preparedReleaseId = '';
  let preparedHasSqlite = false;
  let preparedSecretsBlocked = false;
  let preparedFindings = [];
  let preparedNeedsSwitchConfirm = false;
  let providersCache = [];
  let capabilitiesCache = [];
  let lastPublishedUrl = '';
  let lastPublishedMode = 'quick';
  let knownUrls = {};
  let currentStep = 1;
  let modalResolve = null;
  let toastTimer = null;
  let appVersion = '1.0.0';

  // Estado estricto de validación por paso (nunca permitir saltear ni marcar ✓ en falso).
  let step1Valid = false;
  let step2Valid = false;
  let step3Valid = false;
  let step4Valid = false;
  let hadPreExistingSite = false;
  let hasSiteDir = false;
  let generatedInSession = false;
  let generatedSignature = '';
  let initialDesignSignature = '';
  let daemonRunning = false;
  let lastKnownOnlineCount = 0;
  let pickingFolder = false;
  let isInspecting = false;
  let isScaffolding = false;
  let isPreparing = false;
  let isPublishing = false;

  const SIZE_LADDER = ['256MiB', '512MiB', '1GiB', '2GiB'];
  function nextMaxSize(cur) {
    const idx = SIZE_LADDER.indexOf(cur || '');
    if (idx === -1) return SIZE_LADDER[0];
    return idx + 1 < SIZE_LADDER.length ? SIZE_LADDER[idx + 1] : '';
  }
  function friendlySizeLabel(code) {
    return String(code || '').replace('MiB', ' MiB').replace('GiB', ' GiB');
  }

  // Canal SSE persistente + latido de respaldo: mantiene vivo el servidor local
  // incluso cuando Edge/Chrome minimiza o frena timers en segundo plano.
  function startHeartbeat() {
    const ping = () => fetch('/healthz?hb=1', { cache: 'no-store' }).catch(() => {});
    ping();
    setInterval(ping, 6000);
    document.addEventListener('visibilitychange', () => {
      if (!document.hidden) ping();
    });
    window.addEventListener('focus', ping);

    if (typeof EventSource !== 'undefined' && token) {
      let es = null;
      const connectStream = () => {
        try {
          es = new EventSource('/window-stream?t=' + encodeURIComponent(token));
          es.addEventListener('standalone-open', (ev) => {
            const sid = (ev && ev.data || '').trim();
            if (sid && window.FischglasExplorer && typeof window.FischglasExplorer.openStandaloneSession === 'function') {
              showScreen('explorer');
              window.FischglasExplorer.openStandaloneSession(sid);
            }
          });
          es.onerror = () => {
            // EventSource reintenta automáticamente; reforzamos con un ping.
            ping();
          };
        } catch (_) {}
      };
      connectStream();
      window.addEventListener('pagehide', () => {
        try { if (es) es.close(); } catch (_) {}
        try {
          if (navigator.sendBeacon) {
            navigator.sendBeacon('/window-closed?t=' + encodeURIComponent(token));
          }
        } catch (_) {}
      });
    }
  }

  // Categorías y fichas de las 20 plantillas (con miniaturas SVG reales 176 × 112).
  const TEMPLATE_CATEGORIES = [
    { id: 'all',         label: 'Todas' },
    { id: 'web',         label: 'Web' },
    { id: 'files',       label: 'Archivos' },
    { id: 'docs',        label: 'Documentos' },
    { id: 'data',        label: 'Datos y código' },
    { id: 'interactive', label: 'Interactivas' }
  ];
  const FEATURED_ORDER = ['audio-player', 'photo-wall', 'file-gallery', 'docs', 'landing', 'data-explorer'];
  const FRIENDLY_NAMES = {
    'static':          { title: 'Mi web tal cual',        cat: 'web',         sub: 'Web · tu sitio sin cambios',              sample: 'index.html directo' },
    'landing':         { title: 'Página de presentación', cat: 'web',         sub: 'Web · proyecto o producto',               sample: 'Portada lista' },
    'link-hub':        { title: 'Página de enlaces',      cat: 'web',         sub: 'Web · tus enlaces y contacto',            sample: 'Tarjeta personal y .vcf' },
    'file-gallery':    { title: 'Galería de archivos',    cat: 'files',       sub: 'Archivos · cómics y más',                 sample: 'Lector y descargas' },
    'photo-wall':      { title: 'Muro de fotos',          cat: 'files',       sub: 'Archivos · galería de imágenes',          sample: 'Álbum Polaroid listo' },
    'audio-player':    { title: 'Reproductor de audio',   cat: 'files',       sub: 'Archivos · canciones y podcasts',         sample: 'Tema 01 · 3:42' },
    'before-after':    { title: 'Antes y después',        cat: 'files',       sub: 'Archivos · comparador de imágenes',       sample: 'Cortina y lupa' },
    'docs':            { title: 'Documentación',          cat: 'docs',        sub: 'Documentos · manuales y apuntes',         sample: 'Índice navegable' },
    'slides':          { title: 'Presentación',           cat: 'docs',        sub: 'Documentos · diapositivas desde Markdown', sample: 'Diapositivas en vivo' },
    'changelog':       { title: 'Bitácora y blog',        cat: 'docs',        sub: 'Documentos · novedades por fecha',        sample: 'Entradas por fecha' },
    'kanban':          { title: 'Tablero Kanban',         cat: 'docs',        sub: 'Documentos · tareas en columnas',         sample: 'Tablero de notas' },
    'data-explorer':   { title: 'Explorador de datos',    cat: 'data',        sub: 'Datos · tablas y gráficos',               sample: 'Tabla y gráfico SVG' },
    'notebook-viewer': { title: 'Visor de notebooks',     cat: 'data',        sub: 'Datos · cuadernos Jupyter',               sample: 'Celdas y salidas' },
    'code-viewer':     { title: 'Visor de código',        cat: 'data',        sub: 'Datos · código con vista previa',         sample: 'Código + vista aislada' },
    'api-docs':        { title: 'Documentación de API',   cat: 'data',        sub: 'Datos · endpoints y ejemplos',            sample: 'OpenAPI / Postman' },
    'sqlite-studio':   { title: 'Explorador SQLite',      cat: 'data',        sub: 'Datos · base de datos en memoria',        sample: 'Tablas y consola SQL' },
    '3d-viewer':       { title: 'Visor 3D',               cat: 'interactive', sub: 'Interactivas · modelos para girar',       sample: 'Modelo 3D interactivo' },
    'wasm-games':      { title: 'Juegos WebAssembly',     cat: 'interactive', sub: 'Interactivas · arcade en el navegador',   sample: 'Arcade listo para jugar' },
    'retro-emulator':  { title: 'Consola retro',          cat: 'interactive', sub: 'Interactivas · juegos clásicos',          sample: 'NES / GB / GBA' },
    'app-bundle':      { title: 'App multipanel',         cat: 'interactive', sub: 'Interactivas · texto, datos y simulación', sample: 'Paneles conectados' }
  };
  const ALL_ORDER = Object.keys(FRIENDLY_NAMES);

  function t(path, fallback) {
    const parts = path.split('.');
    let cur = i18n;
    for (const p of parts) {
      if (cur && Object.prototype.hasOwnProperty.call(cur, p)) cur = cur[p];
      else return fallback || path;
    }
    return typeof cur === 'string' ? cur : (fallback || path);
  }

  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }

  function cleanPathInput(raw) {
    let s = String(raw || '').trim();
    while (s.length >= 2 && ((s.startsWith('"') && s.endsWith('"')) || (s.startsWith("'") && s.endsWith("'")))) {
      s = s.slice(1, -1).trim();
    }
    return s;
  }

  function slugifySiteName(raw) {
    const base = String(raw || 'mi-sitio')
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .toLowerCase()
      .replace(/[^a-z0-9-]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 40);
    return base || 'mi-sitio';
  }

  function formatBytes(b) {
    const n = Number(b) || 0;
    if (n < 1024) return n + ' B';
    const units = ['KB', 'MB', 'GB'];
    let v = n / 1024, i = 0;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return (v >= 10 ? Math.round(v) : v.toFixed(1)) + ' ' + units[i];
  }

  function friendlyTplTitle(name) {
    if (FRIENDLY_NAMES[name]) return FRIENDLY_NAMES[name].title;
    const found = templates.find((x) => x.name === name);
    return (found && found.displayName) || name || 'Estilo';
  }

  function friendlyTplSub(tpl) {
    if (FRIENDLY_NAMES[tpl.name]) return FRIENDLY_NAMES[tpl.name].sub;
    return tpl.description || '';
  }

  function extractErrMsg(data, fallback) {
    if (!data) return fallback;
    if (typeof data.error === 'string' && data.error) return data.error;
    if (data.error && typeof data.error.message === 'string' && data.error.message) return data.error.message;
    if (typeof data.message === 'string' && data.message) return data.message;
    return fallback;
  }

  function showToast(msg) {
    const el = document.getElementById('toast');
    el.textContent = msg;
    el.classList.remove('hidden');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.add('hidden'), 2600);
  }

  function showAlert(msg) {
    const el = document.getElementById('global-alert');
    if (!msg) { el.classList.add('hidden'); el.textContent = ''; return; }
    el.textContent = msg;
    el.classList.remove('hidden');
  }

  window.addEventListener('unhandledrejection', (e) => {
    const msg = (e.reason && e.reason.message) || String(e.reason || 'Error inesperado');
    showAlert('Error local: ' + msg);
  });

  // api() nunca cuelga indefinidamente: siempre aplica AbortController y devuelve objeto estructurado.
  async function api(method, path, body, timeoutMs) {
    const ctrl = new AbortController();
    const limit = timeoutMs || 35000;
    const timer = setTimeout(() => ctrl.abort(), limit);
    try {
      const opts = { method: method, headers: { 'X-UI-Token': token }, signal: ctrl.signal };
      if (body !== undefined) {
        opts.headers['Content-Type'] = 'application/json';
        opts.body = JSON.stringify(body);
      }
      const resp = await fetch(path, opts);
      const data = await resp.json().catch(() => ({}));
      return { status: resp.status, ok: resp.ok, data: data };
    } catch (err) {
      const msg = (err && err.name === 'AbortError')
        ? 'La operación tardó demasiado y se canceló. Volvé a intentarlo.'
        : 'No pudimos comunicarnos con el programa local. Si cerraste la app, volvé a abrirla.';
      return { status: 0, ok: false, data: { error: msg } };
    } finally {
      clearTimeout(timer);
    }
  }

  function openModal(opts) {
    return new Promise((resolve) => {
      const bd = document.getElementById('modal-backdrop');
      const dlg = document.getElementById('modal-dialog');
      const bodyEl = document.getElementById('modal-body');
      dlg.classList.toggle('wide', Boolean(opts.wide));
      document.getElementById('modal-title').textContent = opts.title || 'Confirmación';
      bodyEl.innerHTML = opts.html || '';

      const confirmBtn = document.getElementById('modal-confirm');
      const cancelBtn = document.getElementById('modal-cancel');
      if (opts.hideConfirm) {
        confirmBtn.classList.add('hidden');
      } else {
        confirmBtn.classList.remove('hidden');
        confirmBtn.textContent = opts.confirmLabel || 'Confirmar';
        confirmBtn.className = 'pill-btn ' + (opts.variant || 'blue');
      }
      cancelBtn.textContent = opts.cancelLabel || t('common.cancel', 'Cancelar');
      bd.classList.remove('hidden');

      modalResolve = (val) => {
        bd.classList.add('hidden');
        dlg.classList.remove('wide');
        modalResolve = null;
        resolve(val);
      };
      confirmBtn.onclick = () => modalResolve && modalResolve(true);
      cancelBtn.onclick = () => modalResolve && modalResolve(false);
      if (typeof opts.onOpen === 'function') {
        opts.onOpen(bodyEl, () => modalResolve && modalResolve(false));
      }
      (opts.hideConfirm ? cancelBtn : confirmBtn).focus();
    });
  }

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && modalResolve) modalResolve(false);
  });

  function applyI18n() {
    document.querySelectorAll('[data-i18n]').forEach((el) => {
      const val = t(el.getAttribute('data-i18n'), '');
      if (val) el.textContent = val;
    });
  }

  /* ================= NAVEGACIÓN Y VALIDACIÓN ESTRICTA DE PASOS ================= */
  function isStepDone(n) {
    if (n === 1) return step1Valid;
    if (n === 2) return step1Valid && step2Valid;
    if (n === 3) return step1Valid && step2Valid && step3Valid;
    if (n === 4) return step4Valid;
    return false;
  }

  function canAccessStep(n) {
    if (n === 1) return true;
    if (n === 2) return step1Valid;
    if (n === 3) return step1Valid && step2Valid;
    if (n === 4) return step4Valid;
    return false;
  }

  function syncStepper() {
    document.getElementById('stepper-counter').textContent = 'Paso ' + currentStep + ' de 4';
    document.querySelectorAll('.stepper-node').forEach((node) => {
      const n = Number(node.getAttribute('data-step'));
      const isActive = n === currentStep;
      const isDone = !isActive && isStepDone(n);
      const allowed = canAccessStep(n);
      node.classList.toggle('active', isActive);
      node.classList.toggle('done', isDone);
      const btn = node.querySelector('.stepper-btn');
      if (btn) {
        btn.disabled = !allowed && !isActive;
        btn.style.opacity = (allowed || isActive) ? '1' : '0.52';
        btn.style.cursor = (allowed || isActive) ? 'pointer' : 'not-allowed';
      }
      const orb = node.querySelector('.step-orb');
      if (orb) orb.textContent = isDone ? '✓' : String(n);
    });
  }

  function showScreen(name) {
    const isWizard = name === 'wizard';
    const screens = {
      home: 'view-home',
      wizard: 'view-wizard',
      explorer: 'view-explorer',
      sites: 'view-sites',
      help: 'view-help',
      designs: 'view-designs',
      builder: 'view-builder',
      editor: 'view-visual-editor',
      tools: 'view-tools',
      packs: 'view-packs',
      activity: 'view-activity',
      settings: 'view-settings'
    };
    Object.keys(screens).forEach((k) => {
      const el = document.getElementById(screens[k]);
      if (el) el.classList.toggle('hidden', k !== name);
    });

    const activeTab = isWizard ? 'explorer' : name;
    document.querySelectorAll('.aero-tab').forEach((btn) => {
      const isAct = btn.getAttribute('data-tab') === activeTab;
      btn.classList.toggle('active', isAct);
      btn.setAttribute('aria-selected', String(isAct));
    });
    showAlert('');
    if (name === 'sites' || name === 'settings') { loadSites(); loadDaemonStatus(); }
    if (isWizard) syncStepper();
    if (window.SuisoShell && typeof window.SuisoShell.onScreenChanged === 'function') {
      window.SuisoShell.onScreenChanged(name);
    }
  }

  function goToStep(step) {
    if (!canAccessStep(step)) {
      if (step === 2) showAlert('Primero elegí y analizá una carpeta con archivos.');
      else if (step === 3) showAlert('Primero elegí el estilo y tocá «Siguiente: revisar ›».');
      syncStepper();
      return false;
    }
    currentStep = step;
    for (let i = 1; i <= 4; i++) {
      document.getElementById('wizard-step-' + i).classList.toggle('hidden', i !== step);
    }
    syncStepper();
    showAlert('');
    return true;
  }

  function getDesignSignature() {
    return [
      currentFolder,
      selectedTemplate,
      currentMaxFileSize,
      document.getElementById('site-title-input').value.trim(),
      document.getElementById('site-desc-input').value.trim(),
      getSelectedSiteTheme()
    ].join('|');
  }

  function invalidateFromStep2() {
    step2Valid = false;
    step3Valid = false;
    step4Valid = false;
    preparedReleaseId = '';
    syncStepper();
    updatePublishButtonState();
  }

  function resetWizardToEmpty() {
    currentFolder = '';
    currentMaxFileSize = '';
    preparedReleaseId = '';
    preparedHasSqlite = false;
    preparedSecretsBlocked = false;
    preparedFindings = [];
    lastPublishedUrl = '';
    step1Valid = false;
    step2Valid = false;
    step3Valid = false;
    step4Valid = false;
    hadPreExistingSite = false;
    hasSiteDir = false;
    generatedInSession = false;
    generatedSignature = '';
    initialDesignSignature = '';
    const pubBox = document.getElementById('publish-progress-box');
    if (pubBox) pubBox.classList.add('hidden');
    const pubDone = document.getElementById('pub-done-notice');
    if (pubDone) pubDone.classList.add('hidden');

    document.getElementById('folder-input').value = '';
    document.getElementById('dropzone-folder-name').textContent = t('step1.dropEmpty');
    const pickBtn = document.getElementById('btn-pick-folder');
    pickBtn.textContent = t('step1.pickBtn');
    pickBtn.className = 'pill-btn blue';
    document.getElementById('found-empty').classList.remove('hidden');
    document.getElementById('inspect-summary').classList.add('hidden');
    document.getElementById('folder-warnings').innerHTML = '';
    document.getElementById('btn-step1-next').disabled = true;
    document.getElementById('step1-footer-note').textContent = t('step1.footerNote');
    document.getElementById('mini-preview-iframe').classList.add('hidden');
    document.getElementById('mini-preview-iframe').src = 'about:blank';
    document.getElementById('mini-preview-inner').classList.remove('hidden');
    goToStep(1);
  }

  /* ================= MOTOR, DEMONIO LOCAL & CHEQUEO INICIAL ================= */
  function syncDaemonUI(running, ver) {
    daemonRunning = Boolean(running);
    const badge = document.getElementById('home-engine-badge');
    const heading = document.getElementById('daemon-status-heading');
    const desc = document.getElementById('daemon-status-desc');
    const toggleBtn = document.getElementById('daemon-toggle-btn');

    if (daemonRunning) {
      const v = ver || appVersion;
      if (badge) {
        badge.textContent = '● Tus archivos siguen privados';
        badge.title = 'Motor local activo en 127.0.0.1 (v' + v + ') · Tocá para Ajustes';
        badge.classList.remove('err');
      }
      if (heading) heading.textContent = 'Demonio local: activo (v' + v + ')';
      if (desc) desc.textContent = 'Mantiene tus páginas activas en segundo plano aunque cierres esta ventana.';
      if (toggleBtn) {
        toggleBtn.textContent = 'Detener';
        toggleBtn.className = 'btn small';
      }
    } else {
      if (badge) {
        badge.textContent = '● Motor local apagado';
        badge.title = 'Motor local apagado · Tocá para encender en Ajustes';
        badge.classList.add('err');
      }
      if (heading) heading.textContent = 'Demonio local: apagado';
      if (desc) desc.textContent = 'Encendelo para mantener sitios publicados o usar vistas previas.';
      if (toggleBtn) {
        toggleBtn.textContent = 'Encender';
        toggleBtn.className = 'btn primary small';
      }
    }
  }

  async function loadDaemonStatus() {
    const { ok, data } = await api('GET', '/api/daemon/status', undefined, 8000);
    if (ok && data && data.running) {
      syncDaemonUI(true, data.version);
    } else {
      syncDaemonUI(false, '');
    }
  }

  async function toggleDaemon() {
    const btn = document.getElementById('daemon-toggle-btn');
    if (!btn) return;
    if (daemonRunning) {
      const msg = lastKnownOnlineCount > 0
        ? '<p>Tenés <strong>' + lastKnownOnlineCount + (lastKnownOnlineCount === 1 ? ' sitio en línea' : ' sitios en línea') + '</strong>. Si detenés el demonio local, dejarán de verse hasta que lo vuelvas a encender.</p>'
        : '<p>Al detener el demonio local no quedarán procesos en segundo plano. Podés volver a encenderlo cuando quieras.</p>';
      const ok = await openModal({
        title: '¿Detener el demonio local?',
        html: msg,
        confirmLabel: 'Sí, detener',
        cancelLabel: 'Mantener activo',
        variant: 'red'
      });
      if (!ok) return;
      btn.disabled = true;
      btn.textContent = 'Deteniendo...';
      try {
        await api('POST', '/api/daemon/stop', {}, 12000);
        syncDaemonUI(false, '');
        showToast('Demonio local detenido');
        loadSites();
      } finally {
        btn.disabled = false;
      }
    } else {
      btn.disabled = true;
      btn.textContent = 'Encendiendo...';
      try {
        const { ok, data } = await api('POST', '/api/daemon/start', {}, 25000);
        if (!ok || (data && !data.running)) {
          showAlert(extractErrMsg(data, 'No se pudo iniciar el demonio local.'));
          syncDaemonUI(false, '');
        } else {
          syncDaemonUI(true, data.version);
          showToast('Demonio local activo');
          loadSites();
        }
      } finally {
        btn.disabled = false;
      }
    }
  }

  async function loadBootstrap() {
    let { ok, data } = await api('GET', '/api/bootstrap', undefined, 25000);
    appVersion = (data && data.uiVersion) || '1.0.0';
    if (!ok || !data || !data.engine || !data.engine.ok) {
      // Un reintento automático para arranque en frío del demonio local.
      const stRes = await api('POST', '/api/daemon/start', {}, 20000);
      if (stRes.ok && stRes.data && stRes.data.running) {
        syncDaemonUI(true, stRes.data.version || appVersion);
        showAlert('');
      } else {
        syncDaemonUI(false, '');
        showAlert(extractErrMsg(data && data.engine ? data.engine : data, 'No pudimos conectar con el motor local. Tocá la insignia arriba o en Ajustes para encenderlo.'));
      }
    } else {
      syncDaemonUI(true, data.engine.version || appVersion);
    }
    const autoOn = Boolean(data && data.autostart);
    document.getElementById('autostart-toggle').checked = autoOn;
    document.getElementById('autostart-status-heading').textContent = 'Arranque automático: ' + (autoOn ? 'prendido' : 'apagado');
    document.getElementById('help-version-meta').textContent = 'Suiso v' + appVersion + ' · Solo escucha en 127.0.0.1';
  }

  async function loadDoctor() {
    const list = document.getElementById('prep-list');
    const { ok, data } = await api('GET', '/api/doctor', undefined, 20000);
    if (!ok) {
      list.innerHTML = '<div class="prep-row danger"><span class="status-orb err">✕</span><div class="prep-row-body">' +
        esc(extractErrMsg(data, 'No se pudo comprobar el estado del equipo.')) + '</div></div>';
      return;
    }
    const checks = data.checks || [];
    list.innerHTML = '';

    const rowMain = document.createElement('div');
    rowMain.className = 'prep-row';
    rowMain.innerHTML = '<span class="status-orb ok">✓</span><div class="prep-row-body">' + esc(t('step1.engineOk')) + '</div>';
    list.appendChild(rowMain);

    const cfCheck = checks.find((c) => (c.name || '').toLowerCase() === 'cloudflared');
    if (cfCheck && (cfCheck.status || '').toLowerCase() !== 'ok') {
      const rowCf = document.createElement('div');
      rowCf.className = 'prep-row';
      rowCf.innerHTML =
        '<span class="status-orb warn">!</span>' +
        '<div class="prep-row-body">' + esc(t('step1.cfMissing')) + '</div>' +
        '<button id="btn-install-cf" class="pill-btn blue sm" type="button">' + esc(t('step1.cfInstallBtn')) + '</button>';
      list.appendChild(rowCf);
      document.getElementById('btn-install-cf').onclick = runDoctorFix;
    } else {
      const rowOk = document.createElement('div');
      rowOk.className = 'prep-row';
      rowOk.innerHTML = '<span class="status-orb ok">✓</span><div class="prep-row-body">' + esc(t('step1.cfOk')) + '</div>';
      list.appendChild(rowOk);
    }
  }

  async function runDoctorFix() {
    const ok = await openModal({
      title: '¿Instalar herramienta de enlaces?',
      html: '<p>Se va a descargar <strong>cloudflared</strong> desde el repositorio oficial en <code>github.com/cloudflare/cloudflared</code> y verificar su huella SHA-256 antes de usarlo.</p>',
      confirmLabel: 'Sí, instalar',
      cancelLabel: 'Ahora no',
      variant: 'blue'
    });
    if (!ok) return;
    const streamEl = document.getElementById('doctor-stream');
    streamEl.classList.remove('hidden');
    streamEl.textContent = 'Descargando y verificando...\n';
    const { ok: fixOk, data } = await api('POST', '/api/doctor/fix', { confirm: true }, 120000);
    if (!fixOk) {
      streamEl.textContent = extractErrMsg(data, 'No se pudo descargar la herramienta.');
      showAlert(extractErrMsg(data, 'No se pudo descargar cloudflared.'));
      return;
    }
    const lines = (data.events || []).map((ev) => '[' + (ev.step || 'fix') + '] ' + (ev.message || ''));
    streamEl.textContent = lines.join('\n') || 'Instalación finalizada.';
    await loadDoctor();
    showToast('Herramienta instalada');
  }

  /* ================= PASO 1: INSPECCIÓN DE CARPETA ================= */
  function buildHumanSummary(ins) {
    const ft = ins.fileTypes || {};
    const comicN = (ft['.cbr'] || 0) + (ft['.cbz'] || 0);
    const audioN = (ft['.mp3'] || 0) + (ft['.wav'] || 0) + (ft['.ogg'] || 0) + (ft['.flac'] || 0) + (ft['.m4a'] || 0);
    const videoN = (ft['.mp4'] || 0) + (ft['.webm'] || 0) + (ft['.mkv'] || 0) + (ft['.mov'] || 0);
    const imgN = (ft['.jpg'] || 0) + (ft['.jpeg'] || 0) + (ft['.png'] || 0) + (ft['.webp'] || 0) + (ft['.gif'] || 0);
    const docN = (ft['.md'] || 0) + (ft['.txt'] || 0) + (ft['.pdf'] || 0) + (ft['.docx'] || 0) + (ft['.epub'] || 0);
    const parts = [];
    if (comicN) parts.push(comicN + (comicN === 1 ? ' cómic (.cbr/.cbz)' : ' cómics (.cbr/.cbz)'));
    if (audioN) parts.push(audioN + (audioN === 1 ? ' canción' : ' canciones'));
    if (videoN) parts.push(videoN + (videoN === 1 ? ' video' : ' videos'));
    if (imgN) parts.push(imgN + (imgN === 1 ? ' imagen' : ' imágenes'));
    if (docN) parts.push(docN + (docN === 1 ? ' documento' : ' documentos'));
    const rest = Math.max(0, (ins.fileCount || 0) - comicN - audioN - videoN - imgN - docN);
    if (rest && parts.length) parts.push(rest + (rest === 1 ? ' archivo más' : ' archivos más'));
    if (!parts.length) return (ins.fileCount || 0) + ' archivos encontrados (' + formatBytes(ins.totalBytes || 0) + ').';
    return parts.join(', ') + '.';
  }

  async function inspectFolder(rawFolder, opts) {
    const folder = cleanPathInput(rawFolder);
    if (!folder) {
      showAlert('Elegí una carpeta con «Buscar carpeta...» o pegá una ruta válida.');
      return false;
    }
    if (isInspecting) return false;
    isInspecting = true;

    const prevFolder = currentFolder;
    const requestedMax = (opts && opts.maxFileSize !== undefined)
      ? opts.maxFileSize
      : (prevFolder === folder ? currentMaxFileSize : '');

    // Invalidar cualquier estado previo antes de verificar la nueva carpeta.
    currentFolder = '';
    step1Valid = false;
    step2Valid = false;
    step3Valid = false;
    step4Valid = false;
    hadPreExistingSite = false;
    hasSiteDir = false;
    generatedInSession = false;
    generatedSignature = '';
    initialDesignSignature = '';
    preparedReleaseId = '';
    currentMaxFileSize = requestedMax;
    document.getElementById('btn-step1-next').disabled = true;
    syncStepper();

    const inputEl = document.getElementById('folder-input');
    const analyzeBtn = document.getElementById('btn-inspect-folder');
    inputEl.value = folder;
    showAlert('');
    analyzeBtn.disabled = true;
    analyzeBtn.textContent = 'Analizando...';

    try {
      const { ok, data } = await api('POST', '/api/folder/inspect', {
        folder: folder,
        maxFileSize: currentMaxFileSize
      }, 45000);
      if (!ok || data.error) {
        const errMsg = extractErrMsg(data, 'No pudimos leer esa carpeta. Revisá que la ruta exista.');
        document.getElementById('found-empty').classList.add('hidden');
        document.getElementById('inspect-summary').classList.add('hidden');
        const warnBox = document.getElementById('folder-warnings');
        warnBox.innerHTML = '';

        // Si TODOS los archivos superan el límite actual (ej. un cómic .cbr de 107 MB),
        // ofrecemos un botón directo para subir el límite sin bloquear al usuario.
        if (/superan el límite de tamaño/i.test(errMsg)) {
          currentFolder = folder;
          const nextLim = nextMaxSize(currentMaxFileSize);
          const d = document.createElement('div');
          d.className = 'aero-callout-yellow';
          d.innerHTML =
            '<strong>Archivos grandes detectados</strong><div style="margin-top:4px">' + esc(errMsg) + '</div>' +
            (nextLim
              ? '<div style="margin-top:10px"><button id="btn-step1-raise-size" class="pill-btn blue sm" type="button">Incluir archivos grandes (hasta ' + esc(friendlySizeLabel(nextLim)) + ')</button></div>'
              : '');
          warnBox.appendChild(d);
          if (nextLim) {
            document.getElementById('btn-step1-raise-size').onclick = () => {
              inspectFolder(folder, { maxFileSize: nextLim });
            };
          }
          document.getElementById('step1-footer-note').textContent = 'Subí el límite de tamaño para incluir archivos grandes.';
          return false;
        }

        showAlert(errMsg);
        document.getElementById('found-empty').classList.remove('hidden');
        document.getElementById('step1-footer-note').textContent = 'Elegí una carpeta válida para continuar.';
        return false;
      }

      const ins = data.inspect || {};
      const fileCount = ins.fileCount || 0;
      const totalBytes = ins.totalBytes || 0;
      const baseName = folder.replace(/[\\/]+$/, '').split(/[\\/]/).pop() || folder;

      currentFolder = folder;
      hasSiteDir = Boolean(data.hasSiteDir);
      hadPreExistingSite = Boolean(data.hasExistingSite);

      document.getElementById('dropzone-folder-name').textContent = baseName;
      const pickBtn = document.getElementById('btn-pick-folder');
      pickBtn.textContent = t('step1.changeBtn', 'Elegir otra');
      pickBtn.className = 'pill-btn silver';

      document.getElementById('found-empty').classList.add('hidden');
      document.getElementById('inspect-summary').classList.remove('hidden');
      document.getElementById('ins-path').textContent = folder;
      document.getElementById('ins-human-summary').textContent = buildHumanSummary(ins);

      const extSummary = Object.keys(ins.fileTypes || {}).slice(0, 6)
        .map((ext) => ext.replace(/^\./, '') + ' ×' + ins.fileTypes[ext]).join(' · ');
      const limTag = currentMaxFileSize ? ' · límite ' + friendlySizeLabel(currentMaxFileSize) : '';
      document.getElementById('ins-meta-line').textContent =
        fileCount + ' archivos · ' + formatBytes(totalBytes) + (extSummary ? ' · ' + extSummary : '') + limTag;

      suggestedTemplate = ins.suggestedTemplate || 'file-gallery';
      selectedTemplate = suggestedTemplate;
      document.getElementById('ins-rec-title').textContent = 'Te recomendamos el estilo «' + friendlyTplTitle(suggestedTemplate) + '».';
      document.getElementById('ins-reason').textContent = ins.reason || '';

      const warnBox = document.getElementById('folder-warnings');
      warnBox.innerHTML = '';
      (data.uiWarnings || []).forEach((w) => {
        const d = document.createElement('div');
        d.className = 'aero-callout-yellow';
        d.textContent = w;
        warnBox.appendChild(d);
      });

      const excludedList = ins.excluded || [];
      if (excludedList.length > 0) {
        const nextLim = nextMaxSize(currentMaxFileSize);
        const exBox = document.createElement('div');
        exBox.className = 'aero-callout-yellow';
        exBox.innerHTML =
          '<strong>' + excludedList.length + (excludedList.length === 1 ? ' archivo grande quedó afuera: ' : ' archivos grandes quedaron afuera: ') + '</strong>' +
          esc(excludedList.slice(0, 3).join(', ')) + (excludedList.length > 3 ? ' y ' + (excludedList.length - 3) + ' más' : '') +
          (nextLim
            ? '<div style="margin-top:8px"><button id="btn-step1-raise-size" class="pill-btn blue sm" type="button">Incluir archivos grandes (hasta ' + esc(friendlySizeLabel(nextLim)) + ')</button></div>'
            : '');
        warnBox.appendChild(exBox);
        if (nextLim) {
          document.getElementById('btn-step1-raise-size').onclick = () => {
            inspectFolder(folder, { maxFileSize: nextLim });
          };
        }
      }

      const title = (ins.content && ins.content.title) || baseName;
      const desc = (ins.content && ins.content.description) || '';
      document.getElementById('site-title-input').value = title;
      document.getElementById('site-desc-input').value = desc;
      document.getElementById('publish-name-input').value = slugifySiteName(title);

      document.getElementById('existing-site-box').classList.toggle('hidden', !hadPreExistingSite);
      document.getElementById('update-diff-box').classList.add('hidden');

      // Reiniciar la vista previa anterior al cambiar de carpeta.
      document.getElementById('mini-preview-iframe').classList.add('hidden');
      document.getElementById('mini-preview-iframe').src = 'about:blank';
      document.getElementById('mini-preview-inner').classList.remove('hidden');

      step1Valid = fileCount > 0;
      initialDesignSignature = getDesignSignature();
      document.getElementById('btn-step1-next').disabled = !step1Valid;
      document.getElementById('step1-footer-note').textContent = step1Valid
        ? 'Carpeta elegida · tus archivos no se tocan.'
        : 'La carpeta está vacía: elegí una carpeta que tenga archivos.';

      activeTemplateCategory = 'all';
      renderTemplates();
      updateMiniPreview();
      syncStepper();
      return step1Valid;
    } finally {
      isInspecting = false;
      analyzeBtn.disabled = false;
      analyzeBtn.textContent = t('step1.inspectBtn', 'Analizar');
    }
  }

  /* ================= PASO 2: ESTILO Y VISTA PREVIA ================= */
  function renderTemplateCategories() {
    const bar = document.getElementById('template-categories');
    if (!bar) return;
    bar.innerHTML = '';
    const counts = { all: templates.length };
    templates.forEach((tpl) => {
      const cat = (FRIENDLY_NAMES[tpl.name] && FRIENDLY_NAMES[tpl.name].cat) || 'files';
      counts[cat] = (counts[cat] || 0) + 1;
    });
    TEMPLATE_CATEGORIES.forEach((c) => {
      const n = counts[c.id] || 0;
      if (c.id !== 'all' && n === 0) return;
      const btn = document.createElement('button');
      btn.type = 'button';
      const active = activeTemplateCategory === c.id;
      btn.className = 'tpl-cat-pill' + (active ? ' active' : '');
      btn.setAttribute('role', 'tab');
      btn.setAttribute('aria-selected', String(active));
      btn.textContent = c.label + ' (' + n + ')';
      btn.onclick = () => {
        activeTemplateCategory = c.id;
        renderTemplates();
      };
      bar.appendChild(btn);
    });
  }

  function renderTemplates() {
    renderTemplateCategories();
    const grid = document.getElementById('template-grid');
    grid.innerHTML = '';

    let list = [];
    if (activeTemplateCategory !== 'all') {
      list = templates.filter((tpl) => {
        const cat = (FRIENDLY_NAMES[tpl.name] && FRIENDLY_NAMES[tpl.name].cat) || 'files';
        return cat === activeTemplateCategory;
      });
      list.sort((a, b) => {
        if (a.name === suggestedTemplate) return -1;
        if (b.name === suggestedTemplate) return 1;
        const ia = ALL_ORDER.indexOf(a.name);
        const ib = ALL_ORDER.indexOf(b.name);
        return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib);
      });
    } else if (showAllTemplates) {
      list = [...templates].sort((a, b) => {
        if (a.name === suggestedTemplate) return -1;
        if (b.name === suggestedTemplate) return 1;
        const ia = ALL_ORDER.indexOf(a.name);
        const ib = ALL_ORDER.indexOf(b.name);
        return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib);
      });
    } else {
      const wanted = new Set(FEATURED_ORDER);
      if (suggestedTemplate) wanted.add(suggestedTemplate);
      if (selectedTemplate) wanted.add(selectedTemplate);
      list = templates.filter((tpl) => wanted.has(tpl.name));
      list.sort((a, b) => {
        if (a.name === suggestedTemplate) return -1;
        if (b.name === suggestedTemplate) return 1;
        const ia = FEATURED_ORDER.indexOf(a.name);
        const ib = FEATURED_ORDER.indexOf(b.name);
        return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib);
      });
    }

    list.forEach((tpl) => {
      const btn = document.createElement('button');
      btn.type = 'button';
      const isSel = tpl.name === selectedTemplate;
      btn.className = 'style-card' + (isSel ? ' selected' : '');
      btn.setAttribute('role', 'radio');
      btn.setAttribute('aria-checked', String(isSel));
      const thumbSvg = (window.P2SThumbnails && window.P2SThumbnails.render)
        ? window.P2SThumbnails.render(tpl.name)
        : '';
      btn.innerHTML =
        '<div class="style-thumb" aria-hidden="true">' + thumbSvg + '</div>' +
        '<span class="style-title">' + esc(friendlyTplTitle(tpl.name)) + '</span>' +
        (tpl.name === suggestedTemplate ? '<span class="style-rec-tag">Recomendada</span>' : '') +
        '<span class="style-sub">' + esc(friendlyTplSub(tpl)) + '</span>';
      btn.onclick = () => {
        if (selectedTemplate !== tpl.name) {
          selectedTemplate = tpl.name;
          invalidateFromStep2();
          renderTemplates();
          updateMiniPreview();
        }
      };
      grid.appendChild(btn);
    });

    const toggleBtn = document.getElementById('btn-toggle-all-templates');
    if (activeTemplateCategory !== 'all') {
      toggleBtn.classList.add('hidden');
    } else {
      toggleBtn.classList.remove('hidden');
      toggleBtn.textContent = showAllTemplates ? t('step2.showLessBtn') : 'Ver todos los estilos (' + templates.length + ')';
    }
    document.getElementById('step2-footer-note').textContent = 'Elegiste: ' + friendlyTplTitle(selectedTemplate);
  }

  function updateMiniPreview() {
    const title = document.getElementById('site-title-input').value.trim() || 'Mi sitio';
    document.getElementById('mini-preview-title').textContent = title;
    const sample = (FRIENDLY_NAMES[selectedTemplate] && FRIENDLY_NAMES[selectedTemplate].sample) || friendlyTplTitle(selectedTemplate);
    document.getElementById('mini-preview-sample').textContent = sample;
    const miniThumb = document.getElementById('mini-preview-thumb');
    if (miniThumb && window.P2SThumbnails && window.P2SThumbnails.render) {
      miniThumb.innerHTML = window.P2SThumbnails.render(selectedTemplate);
    }
    document.getElementById('step2-footer-note').textContent = 'Elegiste: ' + friendlyTplTitle(selectedTemplate);
  }

  function getSelectedSiteTheme() {
    const checked = document.querySelector('input[name="site-theme"]:checked');
    return checked ? checked.value : 'auto';
  }

  async function runScaffold(mode) {
    if (!step1Valid || !currentFolder) {
      showAlert('Primero elegí y analizá una carpeta válida.');
      return false;
    }
    if (isScaffolding) return false;
    isScaffolding = true;
    showAlert('');
    const st = document.getElementById('scaffold-status');
    st.textContent = 'Preparando diseño y páginas...';

    try {
      const payload = {
        folder: currentFolder,
        template: selectedTemplate,
        title: document.getElementById('site-title-input').value.trim(),
        description: document.getElementById('site-desc-input').value.trim(),
        theme: getSelectedSiteTheme(),
        maxFileSize: currentMaxFileSize,
        mode: mode
      };
      let { ok, data } = await api('POST', '/api/scaffold', payload, 190000);

      // Nunca mostrar al usuario el error técnico de CLI "site/ ya existe":
      // si ocurrió en modo generate, reintentamos automáticamente con --force (respaldo seguro).
      if ((!ok || data.error) && mode === 'generate' && /site\/ ya existe/i.test(extractErrMsg(data, ''))) {
        payload.mode = 'force';
        ({ ok, data } = await api('POST', '/api/scaffold', payload, 190000));
      }

      if (!ok || data.error) {
        showAlert(extractErrMsg(data, 'No se pudo armar el diseño del sitio.'));
        return false;
      }

      if (mode === 'update-preview') {
        const box = document.getElementById('update-diff-box');
        box.classList.remove('hidden');
        const d = data.result || {};
        const addN = (d.added || []).length;
        const modN = (d.modified || []).length;
        const remN = (d.removed || []).length;
        if (addN + modN + remN === 0) {
          box.innerHTML = '<span>Tu sitio en <code>site/</code> ya está al día con tu carpeta.</span>';
          step2Valid = true;
          syncStepper();
          return true;
        }
        box.innerHTML =
          '<span><strong>Cambios detectados:</strong> +' + addN + ' nuevos · ~' + modN + ' actualizados · -' + remN + ' quitados</span>' +
          '<button id="btn-apply-update" class="pill-btn blue sm" type="button">Aplicar cambios</button>';
        document.getElementById('btn-apply-update').onclick = async () => {
          if (await runScaffold('update-apply')) {
            showToast('Sitio actualizado sin perder cambios');
            await startLivePreview(false);
          }
        };
        return true;
      }

      hasSiteDir = true;
      generatedInSession = true;
      generatedSignature = getDesignSignature();
      step2Valid = true;
      document.getElementById('existing-site-box').classList.remove('hidden');
      syncStepper();
      return true;
    } finally {
      isScaffolding = false;
      st.textContent = '';
    }
  }

  // ensureScaffolded genera o actualiza site/ automáticamente (con respaldo previo
  // en el motor si ya existía site/) sin bloquear nunca con "site/ ya existe".
  async function ensureScaffolded() {
    if (!step1Valid || !currentFolder) {
      showAlert('Primero elegí y analizá una carpeta válida.');
      return false;
    }
    const sig = getDesignSignature();
    if (step2Valid && generatedSignature === sig) {
      return true;
    }
    const mode = (generatedInSession || hadPreExistingSite || hasSiteDir) ? 'force' : 'generate';
    return await runScaffold(mode);
  }

  async function startLivePreview(openLargeModal) {
    if (!step1Valid || !currentFolder) return false;
    showAlert('');
    if (currentPreviewId) {
      await api('POST', '/api/preview/stop', { id: currentPreviewId }, 10000);
      currentPreviewId = '';
    }
    const { ok, data } = await api('POST', '/api/preview/start', {
      folder: currentFolder,
      maxFileSize: currentMaxFileSize
    }, 95000);
    if (!ok || data.error || !data.url) {
      showAlert(extractErrMsg(data, 'No se pudo abrir la vista previa local.'));
      return false;
    }
    currentPreviewId = data.id;
    currentPreviewUrl = data.url;
    const miniIframe = document.getElementById('mini-preview-iframe');
    document.getElementById('mini-preview-inner').classList.add('hidden');
    miniIframe.src = data.url;
    miniIframe.classList.remove('hidden');

    if (openLargeModal) {
      const openExt = await openModal({
        title: 'Vista previa — ' + (document.getElementById('site-title-input').value.trim() || 'Tu sitio'),
        html: '<p class="muted-note">Así se ve tu sitio en tu compu (todavía nadie más puede verlo). Podés probar el visor de cómics, PDFs y descargas acá mismo.</p>' +
          '<iframe class="modal-preview-frame" src="' + esc(data.url) + '" title="Vista previa completa"></iframe>',
        confirmLabel: 'Abrir en el navegador',
        cancelLabel: 'Cerrar',
        variant: 'blue',
        wide: true
      });
      if (openExt) await api('POST', '/api/open-url', { url: data.url }, 10000);
    }
    return true;
  }

  /* ================= PROVEEDORES, CAPACIDADES (HE-1..HE-6, PV-1/PV-3) ================= */
  function isExternalProviderMode(mode) {
    return mode === 'netlify' || mode === 'vercel' || mode === 'cloudflare-workers' || mode === 'github-pages';
  }

  function friendlyModeName(mode) {
    switch (mode) {
      case 'named': return 'Enlace propio';
      case 'pinggy': return 'Respaldo Pinggy (443)';
      case 'tunnl': return 'Respaldo tunnl.gg';
      case 'ssh': return 'Respaldo SSH (localhost.run)';
      case 'vps': return 'Servidor propio (VPS)';
      case 'netlify': return 'Netlify';
      case 'vercel': return 'Vercel';
      case 'cloudflare-workers': return 'Cloudflare Workers';
      case 'github-pages': return 'GitHub Pages';
      default: return 'Enlace temporal';
    }
  }

  async function loadProvidersAndCapabilities() {
    const res = await api('GET', '/api/providers', undefined, 15000);
    if (res.ok && res.data) {
      providersCache = res.data.providers || [];
      capabilitiesCache = res.data.capabilities || [];
    } else {
      const capRes = await api('GET', '/api/capabilities', undefined, 15000);
      if (capRes.ok && capRes.data) capabilitiesCache = capRes.data.capabilities || [];
    }
    renderCapabilitiesTable();
    syncStep3ModePanels();
  }

  function renderCapabilitiesTable() {
    const wrap = document.getElementById('capabilities-table-wrap');
    if (!wrap) return;
    if (!capabilitiesCache.length) {
      wrap.innerHTML = '<p class="muted-note">No se pudo cargar la tabla de modos.</p>';
      return;
    }
    const rows = capabilitiesCache.map((c) => {
      const supported = c.passwordProtection === 'supported';
      const badge = supported
        ? '<span class="cap-ok">Sí (protección básica)</span>'
        : '<span class="cap-no">No disponible</span>';
      return '<tr><td><strong>' + esc(c.displayName || c.mode) + '</strong></td><td>' + badge + '</td><td>' + esc(c.passwordProtectionNote || '') + '</td></tr>';
    }).join('');
    wrap.innerHTML =
      '<table class="cap-table"><thead><tr><th>Modo / Proveedor</th><th>Contraseña</th><th>Detalle</th></tr></thead><tbody>' +
      rows + '</tbody></table>' +
      '<p class="muted-note" style="margin-top:6px">Suiso nunca simula protección en proveedores que no la ofrecen en el plan gratuito; si intentás publicar con contraseña ahí, la publicación se bloquea.</p>';
  }

  function syncStep3ModePanels() {
    const ext = isExternalProviderMode(currentMode);
    const namedEl = document.getElementById('named-fields');
    if (namedEl) namedEl.classList.toggle('hidden', currentMode !== 'named');
    const provPanel = document.getElementById('provider-panel');
    if (provPanel) provPanel.classList.toggle('hidden', !ext);
    const vcWrap = document.getElementById('vercel-team-wrap');
    if (vcWrap) vcWrap.classList.toggle('hidden', currentMode !== 'vercel');

    if (ext) {
      const pInfo = providersCache.find((p) => p.provider === currentMode);
      const r11 = document.getElementById('provider-r11-notice');
      const terms = document.getElementById('provider-terms-notice');
      const st = document.getElementById('provider-conn-status');
      const btn = document.getElementById('btn-step3-connect-provider');
      if (r11) {
        r11.textContent = (pInfo && pInfo.guide && pInfo.guide.thirdPartyNotice) ||
          ('Atención (R11): tu contenido quedará alojado en servidores externos de ' + friendlyModeName(currentMode) + ', bajo sus condiciones, y será público.');
      }
      if (terms) {
        terms.textContent = (pInfo && pInfo.guide && pInfo.guide.freeTierNotice) || '';
      }
      if (st) {
        st.innerHTML = (pInfo && pInfo.connected)
          ? '<strong class="cap-ok">✓ Conectado en el llavero seguro</strong>'
          : '<strong class="cap-no">! Sin conectar todavía</strong> · Conectá tu cuenta antes de publicar.';
      }
      if (btn) {
        btn.textContent = (pInfo && pInfo.connected) ? 'Cambiar conexión...' : 'Conectar ' + friendlyModeName(currentMode) + '...';
      }
    }

    // PV-3: sincronizar disponibilidad real de protección básica con contraseña.
    const cap = capabilitiesCache.find((c) => c.mode === currentMode);
    const pwSupported = cap ? cap.passwordProtection === 'supported' : !ext;
    const pwBadge = document.getElementById('pw-cap-badge');
    const pwCheck = document.getElementById('pw-enable-check');
    const pwWrap = document.getElementById('pw-input-wrap');
    const pwInput = document.getElementById('publish-password-input');
    const pwBlocked = document.getElementById('pw-blocked-notice');
    if (pwBadge) {
      pwBadge.textContent = pwSupported ? 'Disponible' : 'No disponible en este modo';
    }
    if (pwCheck) {
      pwCheck.disabled = !pwSupported;
      if (!pwSupported) {
        pwCheck.checked = false;
        if (pwInput) pwInput.value = '';
        if (pwWrap) pwWrap.classList.add('hidden');
      }
    }
    if (pwBlocked) {
      pwBlocked.classList.toggle('hidden', pwSupported);
      if (!pwSupported) {
        pwBlocked.textContent = (cap && cap.passwordProtectionNote) ||
          'Este proveedor no ofrece protección con contraseña en su plan gratuito. Suiso no la simula; si necesitás contraseña, elegí Enlace temporal, Enlace propio o VPS.';
      }
    }
    updatePublishButtonState();
  }

  async function openProviderConnectModal(provName) {
    if (!providersCache.length) await loadProvidersAndCapabilities();
    const pInfo = providersCache.find((p) => p.provider === provName);
    const guide = (pInfo && pInfo.guide) || {
      provider: provName,
      displayName: friendlyModeName(provName),
      tokenUrl: '',
      revokeUrl: '',
      steps: [],
      scopeWarning: '',
      freeTierNotice: '',
      oauthSupported: false
    };

    const stepsHtml = (guide.steps || []).map((st, idx) =>
      '<div class="aero-box" style="padding:8px 10px"><strong>' + (idx + 1) + '.</strong> ' + esc(st) + '</div>'
    ).join('');

    const openBtnLabel = guide.tokenUrlPrefilled
      ? 'Abrir formulario prearmado en ' + guide.displayName + ' (permisos ya elegidos) ↗'
      : 'Abrir página de tokens de ' + guide.displayName + ' ↗';

    const builtInOAuthHtml = (guide.oauthSupported && guide.oauthClientConfigured)
      ? '<div class="aero-callout-blue" style="margin:8px 0">' +
          '<div class="row-between" style="gap:8px;flex-wrap:wrap">' +
            '<div><strong>Conexión automática por navegador (1 clic)</strong><div class="muted-note">Entrá con Google o tu cuenta en ' + esc(guide.displayName) + '; Suiso recibe solo el token en <code>127.0.0.1</code> y nunca ve tu contraseña.</div></div>' +
            '<button id="m-oauth-direct" class="pill-btn green sm" type="button">Iniciar sesión con ' + esc(guide.displayName) + '</button>' +
          '</div>' +
        '</div>'
      : '';

    const oauthHtml = (guide.oauthSupported && !guide.oauthClientConfigured)
      ? '<details class="tweaks-details" style="margin-top:8px"><summary>Opción avanzada: conectar por navegador (OAuth 2.0 + PKCE)</summary>' +
          '<div class="tweaks-body">' +
            '<p class="muted-note">' + esc(guide.oauthNote || '') + ' Podés entrar en ' + esc(guide.displayName) + ' con Google u otro método; Suiso escucha en <code>http://127.0.0.1:48731/callback</code> y se apaga al terminar.</p>' +
            '<label class="aero-field"><span>Client ID registrado en ' + esc(guide.displayName) + '</span><input id="m-oauth-cid" type="text" placeholder="Client ID público (PKCE sin secreto)"></label>' +
            '<button id="m-oauth-go" class="pill-btn silver sm" type="button">Autorizar en el navegador (OAuth)</button>' +
          '</div></details>'
      : '';

    const html =
      '<p class="muted-note">Podés iniciar sesión en <strong>' + esc(guide.displayName) + '</strong> con Google, GitHub o correo. Suiso guarda únicamente el token en el llavero seguro del sistema y nunca lo muestra completo.</p>' +
      builtInOAuthHtml +
      (guide.tokenUrl ? '<div style="margin:8px 0"><button id="m-prov-open-url" class="pill-btn blue sm" type="button">' + esc(openBtnLabel) + '</button></div>' : '') +
      '<div class="stack-sm">' + stepsHtml + '</div>' +
      (guide.scopeWarning ? '<div class="aero-callout-yellow" style="margin-top:8px">' + esc(guide.scopeWarning) + '</div>' : '') +
      (guide.freeTierNotice ? '<div class="aero-callout-blue" style="margin-top:8px">' + esc(guide.freeTierNotice) + '</div>' : '') +
      '<label class="aero-field" style="margin-top:10px"><span>Pegá tu token de ' + esc(guide.displayName) + '</span>' +
        '<div style="display:flex;gap:6px;align-items:center">' +
          '<input id="m-prov-token" type="password" autocomplete="off" style="flex:1" placeholder="Pegá el token aquí (no se muestra completo)">' +
          '<button id="m-prov-paste" class="pill-btn silver sm" type="button" title="Pegar token desde el portapapeles">Pegar</button>' +
        '</div></label>' +
      '<label class="aero-check" style="margin-top:8px"><input id="m-prov-confirm-test" type="checkbox">' +
        '<span>Acepto realizar una llamada de prueba a ' + esc(guide.displayName) + ' para verificar la conexión antes de guardarla en el llavero</span></label>' +
      '<div id="m-prov-err" class="aero-callout-red hidden" style="margin-top:8px"></div>' +
      '<div style="margin-top:10px"><button id="m-prov-save" class="pill-btn green sm" type="button">Probar y guardar conexión</button></div>' +
      oauthHtml;

    await openModal({
      title: 'Conectar ' + guide.displayName,
      html: html,
      hideConfirm: true,
      cancelLabel: 'Cerrar',
      wide: true,
      onOpen: (bodyEl, closeCur) => {
        const openBtn = bodyEl.querySelector('#m-prov-open-url');
        if (openBtn && guide.tokenUrl) {
          openBtn.onclick = () => api('POST', '/api/open-url', { url: guide.tokenUrl }, 10000);
        }
        const pasteBtn = bodyEl.querySelector('#m-prov-paste');
        if (pasteBtn) {
          pasteBtn.onclick = async () => {
            try {
              if (navigator.clipboard && navigator.clipboard.readText) {
                const clip = (await navigator.clipboard.readText() || '').trim();
                if (clip) {
                  bodyEl.querySelector('#m-prov-token').value = clip;
                  showToast('Token pegado (oculto por seguridad)');
                }
              }
            } catch (_) {
              bodyEl.querySelector('#m-prov-token').focus();
              showToast('Presioná Ctrl+V para pegar el token');
            }
          };
        }
        const errEl = bodyEl.querySelector('#m-prov-err');
        const showModalErr = (msg) => {
          errEl.textContent = msg;
          errEl.classList.remove('hidden');
        };
        const runOAuthFlow = async (btnEl, cid) => {
          errEl.classList.add('hidden');
          btnEl.disabled = true;
          const oldTxt = btnEl.textContent;
          btnEl.textContent = 'Esperando autorización en el navegador...';
          try {
            const payload = { provider: provName };
            if (cid) payload.clientId = cid;
            const r = await api('POST', '/api/providers/oauth', payload, 185000);
            if (!r.ok || (r.data && r.data.error)) {
              showModalErr(extractErrMsg(r.data, 'No se pudo completar la conexión OAuth.'));
              return;
            }
            closeCur();
            showToast('¡Conexión OAuth con ' + guide.displayName + ' guardada en el llavero!');
            await loadProvidersAndCapabilities();
          } finally {
            btnEl.disabled = false;
            btnEl.textContent = oldTxt;
          }
        };
        const directOAuthBtn = bodyEl.querySelector('#m-oauth-direct');
        if (directOAuthBtn) {
          directOAuthBtn.onclick = () => runOAuthFlow(directOAuthBtn, '');
        }
        const saveBtn = bodyEl.querySelector('#m-prov-save');
        if (saveBtn) {
          saveBtn.onclick = async () => {
            errEl.classList.add('hidden');
            const tok = bodyEl.querySelector('#m-prov-token').value.trim();
            const confirmTest = bodyEl.querySelector('#m-prov-confirm-test').checked;
            if (!tok) { showModalErr('Pegá primero el token del proveedor.'); return; }
            if (!confirmTest) { showModalErr('Marcá la casilla para aceptar la llamada de prueba al proveedor (HE-1).'); return; }
            saveBtn.disabled = true;
            saveBtn.textContent = 'Probando conexión...';
            try {
              const r = await api('POST', '/api/providers/connect', {
                provider: provName,
                token: tok,
                confirmTest: true
              }, 35000);
              if (!r.ok || (r.data && r.data.error)) {
                showModalErr(extractErrMsg(r.data, 'No se pudo verificar el token con el proveedor.'));
                return;
              }
              closeCur();
              showToast('¡Conexión con ' + guide.displayName + ' verificada y guardada en el llavero!');
              await loadProvidersAndCapabilities();
            } finally {
              saveBtn.disabled = false;
              saveBtn.textContent = 'Probar y guardar conexión';
            }
          };
        }
        const oauthBtn = bodyEl.querySelector('#m-oauth-go');
        if (oauthBtn) {
          oauthBtn.onclick = () => {
            const cid = (bodyEl.querySelector('#m-oauth-cid').value || '').trim();
            if (!cid) { showModalErr('Ingresá el Client ID de tu app OAuth (o usá el enlace prearmado arriba sin registrar nada).'); return; }
            runOAuthFlow(oauthBtn, cid);
          };
        }
      }
    });
  }

  /* ================= PASO 3: REVISIÓN Y PUBLICACIÓN ================= */
  function updatePublishButtonState() {
    const baseOk = document.getElementById('confirm-publish-check').checked;
    const sqlOk = !preparedHasSqlite || document.getElementById('sqlite-confirm-check').checked;
    const switchEl = document.getElementById('provider-switch-check');
    const switchOk = !preparedNeedsSwitchConfirm || (switchEl && switchEl.checked);
    const pwCheck = document.getElementById('pw-enable-check');
    const pwInput = document.getElementById('publish-password-input');
    const pwOk = !(pwCheck && pwCheck.checked) || ((pwInput && pwInput.value.length >= 4));
    const extConnected = !isExternalProviderMode(currentMode) ||
      Boolean(providersCache.find((p) => p.provider === currentMode && p.connected));
    const ready = Boolean(preparedReleaseId) && !preparedSecretsBlocked && !isPreparing && !isPublishing;
    document.getElementById('btn-confirm-publish').disabled = !(ready && baseOk && sqlOk && switchOk && pwOk && extConnected);
  }

  async function preparePublish() {
    if (!step1Valid || !currentFolder) return false;
    if (isPreparing) return false;
    isPreparing = true;
    showAlert('');

    const rows = document.getElementById('review-rows');
    const recheckBtn = document.getElementById('btn-recheck');
    rows.innerHTML = '<div class="prep-row"><span class="status-orb blue">…</span><div class="prep-row-body">Revisando todos los archivos...</div></div>';
    document.getElementById('confirm-publish-check').checked = false;
    document.getElementById('sqlite-confirm-check').checked = false;
    document.getElementById('sqlite-alert').classList.add('hidden');
    const pubBox = document.getElementById('publish-progress-box');
    if (pubBox) pubBox.classList.add('hidden');
    const pubDone = document.getElementById('pub-done-notice');
    if (pubDone) pubDone.classList.add('hidden');
    preparedReleaseId = '';
    preparedHasSqlite = false;
    preparedSecretsBlocked = false;
    preparedFindings = [];
    preparedNeedsSwitchConfirm = false;
    const swBox = document.getElementById('provider-switch-box');
    const swChk = document.getElementById('provider-switch-check');
    if (swBox) swBox.classList.add('hidden');
    if (swChk) swChk.checked = false;
    step3Valid = false;
    recheckBtn.disabled = true;
    syncStepper();
    updatePublishButtonState();

    // Validar campos mínimos de Enlace Propio antes de invocar al motor.
    if (currentMode === 'named') {
      const u = document.getElementById('named-url-input').value.trim();
      if (!u || !/^https?:\/\//i.test(u)) {
        rows.innerHTML = '<div class="prep-row"><span class="status-orb warn">!</span><div class="prep-row-body">Para usar <strong>Enlace propio</strong>, escribí tu dirección web (por ejemplo <code>https://sitio.tudominio.com</code>) y tocá «Revisar de nuevo».</div></div>';
        document.getElementById('step3-footer-note').textContent = 'Completá tu dirección web para revisar.';
        isPreparing = false;
        recheckBtn.disabled = false;
        updatePublishButtonState();
        return false;
      }
    }

    try {
      const nameInput = document.getElementById('publish-name-input');
      const cleanName = slugifySiteName(nameInput.value.trim() || 'mi-sitio');
      nameInput.value = cleanName;

      const pwCheck = document.getElementById('pw-enable-check');
      const pwVal = (pwCheck && pwCheck.checked && !pwCheck.disabled)
        ? (document.getElementById('publish-password-input').value || '')
        : '';

      const { ok, data } = await api('POST', '/api/publish/prepare', {
        folder: currentFolder,
        name: cleanName,
        mode: currentMode,
        maxFileSize: currentMaxFileSize,
        sshFallback: document.getElementById('ssh-fallback-check').checked,
        publicUrl: document.getElementById('named-url-input').value.trim(),
        port: Number(document.getElementById('named-port-input').value || 0),
        tunnelToken: document.getElementById('named-token-input').value.trim(),
        teamId: (document.getElementById('vercel-team-input') && document.getElementById('vercel-team-input').value.trim()) || '',
        password: pwVal
      }, 95000);

      rows.innerHTML = '';

      // Caso 1: secretos detectados (Págs. 3 y 8 del PDF + baldosa Candado naranja)
      if (data && data.error && data.error.code === 'secrets_found') {
        preparedSecretsBlocked = true;
        preparedFindings = data.findings || data.error.findings || [];
        const first = preparedFindings[0] || {};
        const row = document.createElement('div');
        row.className = 'prep-row danger';
        row.innerHTML =
          (window.P2SIcons ? window.P2SIcons.render('lock', 34) : '<span class="status-orb err">✕</span>') +
          '<div class="prep-row-body">' +
            '<strong>Encontramos una contraseña o clave en ' + esc(first.file || 'un archivo') + (first.line ? ' (línea ' + first.line + ')' : '') + '.</strong> ' +
            'Si publicás, cualquiera podría verla.' +
            '<div class="row-actions" style="margin-top:8px">' +
              '<button id="btn-show-secrets" class="pill-btn silver sm" type="button">Mostrame dónde</button>' +
              '<button id="btn-publish-anyway" class="pill-btn silver sm" type="button">' + esc(t('step3.publishAnywayBtn')) + '</button>' +
            '</div>' +
          '</div>';
        rows.appendChild(row);
        document.getElementById('btn-show-secrets').onclick = () => {
          const items = preparedFindings.map((f) =>
            '<li><code>' + esc(f.file) + (f.line ? ':' + f.line : '') + '</code> (' + esc(f.pattern) + '): ' + esc(f.snippet || '[OCULTO]') + '</li>'
          ).join('');
          openModal({
            title: 'Dónde encontramos posibles contraseñas',
            html: '<p>Quitá o mové estas líneas fuera de tu carpeta y después tocá «Revisar de nuevo»:</p><ul class="clean-list">' + items + '</ul>',
            hideConfirm: true,
            cancelLabel: 'Entendido'
          });
        };
        document.getElementById('btn-publish-anyway').onclick = async () => {
          const confirmed = await openModal({
            title: t('step3.secondConfirmTitle'),
            html: '<p>' + esc(t('step3.secondConfirmBody')) + '</p>',
            confirmLabel: t('step3.secondConfirmAction'),
            cancelLabel: 'Cancelar',
            variant: 'red'
          });
          if (confirmed) confirmPublish(true);
        };
        document.getElementById('step3-footer-note').textContent = 'Para publicar falta resolver 1 problema: la contraseña detectada.';
        return false;
      }

      if (!ok || (data && data.error)) {
        const msg = extractErrMsg(data, 'No se pudo completar la revisión de los archivos.');
        rows.innerHTML = '<div class="prep-row danger"><span class="status-orb err">✕</span><div class="prep-row-body">' + esc(msg) + '</div></div>';
        showAlert(msg);
        document.getElementById('step3-footer-note').textContent = 'No se pudo completar la revisión.';
        return false;
      }

      preparedReleaseId = data.releaseId || '';
      if (!preparedReleaseId) {
        const msg = 'No se obtuvo una revisión válida del motor. Tocá «Revisar de nuevo».';
        rows.innerHTML = '<div class="prep-row danger"><span class="status-orb err">✕</span><div class="prep-row-body">' + esc(msg) + '</div></div>';
        showAlert(msg);
        return false;
      }

      const files = data.fileList || [];
      const excluded = data.excluded || [];
      const unreviewed = data.unreviewed || [];
      const warnings = data.warnings || [];
      const fileCount = data.files || files.length;

      document.getElementById('step3-subtitle').textContent =
        t('step3.subtitle') + ' Revisión n.º ' + preparedReleaseId.slice(-6) + '.';

      const typeSummary = data.typeSummary || [];
      const mdChipsHtml = typeSummary.length
        ? '<div class="md-chips">' + typeSummary.map((tb) =>
            '<span class="md-chip">' + esc(String(tb.type || 'other').toUpperCase()) + ': ' + esc(String(tb.count)) + ' (' + esc(formatBytes(tb.bytes || 0)) + ')</span>'
          ).join('') + '</div>'
        : '';
      const okRow = document.createElement('div');
      okRow.className = 'prep-row';
      okRow.innerHTML =
        '<span class="status-orb ok">✓</span>' +
        '<div class="prep-row-body">' +
          '<strong>' + fileCount + ' archivos listos</strong> (' + esc(formatBytes(data.bytes || 0)) + '). Se van a publicar en <strong>' + esc(friendlyModeName(currentMode)) + '</strong>.' +
          mdChipsHtml +
          (files.length ? '<details style="margin-top:6px"><summary class="link-btn" style="font-size:.82rem">Ver lista ordenada de archivos (tipo, tamaño y fecha)</summary><ul class="clean-list">' +
            files.slice(0, 80).map((f) => {
              const dt = f.modTime ? ' · ' + String(f.modTime).slice(0, 10) : '';
              const tp = f.type ? '[' + f.type + '] ' : '';
              return '<li><code>' + esc(f.path) + '</code> <span class="muted-note">' + esc(tp + formatBytes(f.size) + dt) + '</span></li>';
            }).join('') + '</ul></details>' : '') +
        '</div>';
      rows.appendChild(okRow);

      if (data.thirdPartyNotice) {
        const r11Box = document.createElement('div');
        r11Box.className = 'aero-callout-blue';
        r11Box.innerHTML = '<strong>' + esc(data.thirdPartyNotice) + '</strong>' +
          (data.freeTierNotice ? '<div class="muted-note" style="margin-top:4px">' + esc(data.freeTierNotice) + '</div>' : '');
        rows.appendChild(r11Box);
      }

      if (data.requiresProviderSwitchConfirmation && data.switchWarning) {
        preparedNeedsSwitchConfirm = true;
        const swBox = document.getElementById('provider-switch-box');
        const swMsg = document.getElementById('provider-switch-msg');
        if (swMsg) swMsg.textContent = data.switchWarning;
        if (swBox) swBox.classList.remove('hidden');
      }

      if (excluded.length) {
        const hasBig = excluded.some((e) => /tama|size|MiB|MB|grande|límite/i.test(e));
        const exRow = document.createElement('div');
        exRow.className = 'prep-row';
        exRow.innerHTML =
          '<span class="status-orb warn">!</span>' +
          '<div class="prep-row-body">' +
            '<strong>' + excluded.length + (excluded.length === 1 ? ' archivo se queda afuera: ' : ' archivos se quedan afuera: ') + '</strong>' +
            esc(excluded.slice(0, 3).join(', ')) + (excluded.length > 3 ? ' y ' + (excluded.length - 3) + ' más' : '') +
            (hasBig ? ' <button id="btn-allow-bigger" class="link-btn inline-link" type="button">Permitir archivos más grandes</button>' : '') +
          '</div>';
        rows.appendChild(exRow);
        if (hasBig) {
          const nextLim = nextMaxSize(currentMaxFileSize);
          document.getElementById('btn-allow-bigger').onclick = async () => {
            currentMaxFileSize = nextLim || '2GiB';
            showToast('Límite subido a ' + friendlySizeLabel(currentMaxFileSize) + ' · actualizando sitio...');
            await runScaffold('force');
            await preparePublish();
          };
        }
      }

      if (unreviewed.length) {
        const unRow = document.createElement('div');
        unRow.className = 'prep-row';
        unRow.innerHTML =
          '<span class="status-orb warn">!</span>' +
          '<div class="prep-row-body"><strong>' + unreviewed.length + ' sin revisar (binarios):</strong> ' + esc(unreviewed.slice(0, 4).join(', ')) + '</div>';
        rows.appendChild(unRow);
      }

      if (data.panelMapping) {
        const mapBox = document.createElement('div');
        mapBox.className = 'aero-callout-blue';
        mapBox.innerHTML = '<strong>Mapeo en Cloudflare Public Hostnames:</strong> ' +
          esc(data.panelMapping.hostname) + ' → ' + esc(data.panelMapping.serviceType) + ' → <code>' + esc(data.panelMapping.panelTarget) + '</code>';
        rows.appendChild(mapBox);
      }

      if (warnings.length) {
        const wBox = document.createElement('div');
        wBox.className = 'aero-callout-yellow';
        wBox.innerHTML = warnings.map((w) => '<div>• ' + esc(w) + '</div>').join('');
        rows.appendChild(wBox);
      }

      preparedHasSqlite = files.some((f) => /\.(sqlite|sqlite3|db)$/i.test(f.path || '')) ||
        warnings.some((w) => w.includes('SQLite'));
      document.getElementById('sqlite-alert').classList.toggle('hidden', !preparedHasSqlite);

      step3Valid = true;
      document.getElementById('step3-footer-note').textContent = 'Todo revisado. Marcá la casilla para activar Publicar.';
      syncStepper();
      return true;
    } finally {
      isPreparing = false;
      recheckBtn.disabled = false;
      updatePublishButtonState();
    }
  }

  function renderPublishProgress(pct, steps, titleText) {
    const bar = document.getElementById('pub-pbar');
    const role = document.getElementById('pub-pbar-role');
    const pctEl = document.getElementById('pub-pct');
    const titleEl = document.getElementById('pub-prog-title');
    const stepsEl = document.getElementById('pub-steps');
    const safePct = Math.max(8, Math.min(100, Math.round(Number(pct) || 0)));
    if (bar) {
      bar.style.width = safePct + '%';
      bar.classList.toggle('done', safePct >= 100);
    }
    if (role) role.setAttribute('aria-valuenow', String(safePct));
    if (pctEl) pctEl.textContent = safePct + ' %';
    if (titleEl && titleText) titleEl.textContent = titleText;
    if (stepsEl && Array.isArray(steps)) {
      stepsEl.innerHTML = steps.map((st) => {
        const cls = st.status === 'ok' ? 'ok' : (st.status === 'error' ? 'err' : (st.status === 'running' ? 'warn' : 'idle'));
        const sym = st.status === 'ok' ? '✓' : (st.status === 'error' ? '✕' : (st.status === 'running' ? '…' : '·'));
        return '<div class="prog-row"><span class="status-orb sm ' + cls + '">' + sym + '</span><span>' + esc(st.message || st.step) + '</span></div>';
      }).join('');
    }
  }

  async function confirmPublish(allowSecrets) {
    if (!step1Valid || !currentFolder) {
      showAlert('Primero elegí y analizá una carpeta.');
      return;
    }
    if (!allowSecrets && !preparedReleaseId) {
      showAlert('Primero tocá «Revisar de nuevo» para preparar la publicación.');
      return;
    }
    if (isPublishing) return;
    isPublishing = true;
    showAlert('');

    const btn = document.getElementById('btn-confirm-publish');
    const recheckBtn = document.getElementById('btn-recheck');
    const backBtn = document.getElementById('btn-step3-back');
    const progBox = document.getElementById('publish-progress-box');
    const doneNotice = document.getElementById('pub-done-notice');
    btn.disabled = true;
    recheckBtn.disabled = true;
    backBtn.disabled = true;
    btn.textContent = 'Subiendo...';
    if (doneNotice) doneNotice.classList.add('hidden');
    if (progBox) progBox.classList.remove('hidden');
    renderPublishProgress(12, [
      { step: 'prepare', status: 'running', message: 'Preparando archivos y verificando seguridad' },
      { step: 'daemon', status: 'pending', message: 'Conectando con el demonio local' },
      { step: 'publish', status: 'pending', message: 'Activando servidor local de tu página' },
      { step: 'tunnel', status: 'pending', message: 'Creando enlace seguro en internet' }
    ], 'Subiendo tu página...');
    document.getElementById('step3-footer-note').textContent = 'Subiendo tu página y creando el enlace seguro...';

    try {
      const pwCheck = document.getElementById('pw-enable-check');
      const pwVal = (pwCheck && pwCheck.checked && !pwCheck.disabled)
        ? (document.getElementById('publish-password-input').value || '')
        : '';
      const swChk = document.getElementById('provider-switch-check');
      const startRes = await api('POST', '/api/publish/start', {
        folder: currentFolder,
        name: slugifySiteName(document.getElementById('publish-name-input').value.trim() || 'mi-sitio'),
        releaseId: allowSecrets ? '' : preparedReleaseId,
        mode: currentMode,
        maxFileSize: currentMaxFileSize,
        sshFallback: document.getElementById('ssh-fallback-check').checked,
        publicUrl: document.getElementById('named-url-input').value.trim(),
        port: Number(document.getElementById('named-port-input').value || 0),
        tunnelToken: document.getElementById('named-token-input').value.trim(),
        teamId: (document.getElementById('vercel-team-input') && document.getElementById('vercel-team-input').value.trim()) || '',
        confirmProviderSwitch: Boolean(preparedNeedsSwitchConfirm && swChk && swChk.checked),
        password: pwVal,
        allowSecrets: Boolean(allowSecrets),
        confirmSecretsSecondCheck: Boolean(allowSecrets),
        allowPublicDb: Boolean(preparedHasSqlite && document.getElementById('sqlite-confirm-check').checked)
      }, 20000);

      if (!startRes.ok || !startRes.data || !startRes.data.id) {
        const msg = extractErrMsg(startRes.data, 'No se pudo iniciar la publicación.');
        if (progBox) progBox.classList.add('hidden');
        showAlert(msg);
        document.getElementById('step3-footer-note').textContent = 'Ocurrió un problema al publicar.';
        return;
      }

      const jobId = startRes.data.id;
      let shownPct = startRes.data.percent || 12;
      renderPublishProgress(shownPct, startRes.data.steps || [], 'Subiendo tu página...');

      let finalSnap = null;
      const startedAt = Date.now();
      while (Date.now() - startedAt < 105000) {
        await new Promise((r) => setTimeout(r, 260));
        const pRes = await api('GET', '/api/publish/progress?id=' + encodeURIComponent(jobId), undefined, 10000);
        if (!pRes.ok || !pRes.data) continue;
        const snap = pRes.data;
        if (snap.percent > shownPct) {
          shownPct = snap.percent;
        } else if (!snap.done && shownPct >= 74 && shownPct < 94) {
          shownPct += 1;
        }
        renderPublishProgress(shownPct, snap.steps || [], snap.done && snap.ok ? '¡Página subida!' : 'Subiendo tu página...');
        if (snap.done) {
          finalSnap = snap;
          break;
        }
      }

      if (!finalSnap || !finalSnap.ok) {
        const msg = (finalSnap && finalSnap.error) || 'No se pudo publicar el sitio. Revisá tu conexión o el estado en Mis sitios.';
        renderPublishProgress(shownPct, (finalSnap && finalSnap.steps) || [], 'No se pudo completar la subida');
        showAlert(msg);
        document.getElementById('step3-footer-note').textContent = 'Ocurrió un problema al publicar.';
        return;
      }

      renderPublishProgress(100, finalSnap.steps || [], '¡Tu página ya se subió!');
      if (doneNotice) doneNotice.classList.remove('hidden');
      document.getElementById('step3-footer-note').textContent = '¡Listo! Tu página ya se subió y está en línea.';
      showToast('¡Tu página ya se subió y está en línea!');
      syncDaemonUI(true, appVersion);

      await new Promise((r) => setTimeout(r, 850));

      lastPublishedUrl = finalSnap.publicUrl || '';
      lastPublishedMode = currentMode;
      step3Valid = true;
      step4Valid = true;
      document.getElementById('published-url-text').textContent = lastPublishedUrl || '(sitio activo en segundo plano)';
      document.getElementById('step4-temp-warn').classList.toggle('hidden', lastPublishedMode !== 'quick');
      const qrBox = document.getElementById('step4-qr-box');
      if (qrBox && lastPublishedUrl && window.FischglasAdapter) {
        document.getElementById('step4-qr-img').src = window.FischglasAdapter.qrURL(lastPublishedUrl, 'svg');
        document.getElementById('step4-qr-download').href = window.FischglasAdapter.qrURL(lastPublishedUrl, 'png');
        qrBox.classList.remove('hidden');
      } else if (qrBox) {
        qrBox.classList.add('hidden');
      }
      goToStep(4);
      loadSites();
    } finally {
      isPublishing = false;
      btn.textContent = t('step3.publishBtn', 'Publicar');
      recheckBtn.disabled = false;
      backBtn.disabled = false;
      updatePublishButtonState();
    }
  }

  /* ================= MIS SITIOS (Págs. 4, 10 y 11) ================= */
  async function loadSites() {
    const { ok, data } = await api('GET', '/api/sites', undefined, 20000);
    const list = document.getElementById('sites-list');
    const banner = document.getElementById('sites-url-change-banner');
    const badge = document.getElementById('sites-count-badge');
    if (!ok) {
      list.innerHTML = '<div class="aero-callout-red" style="margin:0">' + esc(extractErrMsg(data, 'No se pudo consultar Mis sitios.')) + '</div>';
      return;
    }

    const sites = data.sites || [];
    list.innerHTML = '';

    const isSiteRunning = (s) => {
      const st = (s.status || s.state || '').toLowerCase();
      return st === 'running' || st === 'published';
    };
    const onlineCount = sites.filter(isSiteRunning).length;
    lastKnownOnlineCount = onlineCount;
    badge.textContent = String(onlineCount);
    badge.classList.toggle('hidden', onlineCount === 0);
    document.getElementById('sites-footer-note').textContent =
      sites.length + (sites.length === 1 ? ' sitio · ' : ' sitios · ') + t('sites.footerNote');

    const changed = [];
    sites.forEach((s) => {
      if (s.name && s.publicUrl && knownUrls[s.name] && knownUrls[s.name] !== s.publicUrl) {
        changed.push('La dirección de «' + s.name + '» cambió. Copiá la nueva para compartirla.');
      }
      if (s.name && s.publicUrl) knownUrls[s.name] = s.publicUrl;
    });
    if (changed.length) {
      banner.textContent = changed.join(' ');
      banner.classList.remove('hidden');
    } else {
      banner.classList.add('hidden');
    }

    if (!sites.length) {
      list.innerHTML = '<div class="aero-box" style="text-align:center;padding:28px"><strong>' +
        esc(t('sites.emptyTitle')) + '</strong><p class="muted-note">' + esc(t('sites.emptyDesc')) + '</p></div>';
      document.getElementById('sites-legend').classList.add('hidden');
      return;
    }
    document.getElementById('sites-legend').classList.remove('hidden');

    sites.forEach((s) => {
      const st = (s.status || s.state || 'stopped').toLowerCase();
      const isExtProv = Boolean(s.provider) || isExternalProviderMode(s.mode);
      const online = st === 'running' || (isExtProv && st === 'published');
      const warnState = st === 'waiting_keychain' || st === 'degraded' || (online && !s.publicUrl);
      const modeTxt = friendlyModeName(s.provider || s.mode);
      const stateTxt = online ? (s.publicUrl ? (isExtProv ? 'Publicado' : 'En línea') : 'Conectando...') : (warnState ? 'Atención' : 'Apagado');
      const orbCls = online && s.publicUrl ? 'ok' : (warnState ? 'warn' : 'idle');
      const orbSym = online && s.publicUrl ? '✓' : (warnState ? '!' : '·');
      const displayUrl = (online && s.publicUrl) ? s.publicUrl.replace(/^https?:\/\//, '') : '—';
      const lockBadge = s.passwordProtected ? '<span class="site-lock-badge" title="Protección básica con contraseña (quien tenga la contraseña puede reenviarla)">🔒 Protección básica</span>' : '';
      const pending = s.pendingChanges || null;
      const pendingCount = pending ? (pending.count || 0) : 0;
      const oversizedList = (pending && Array.isArray(pending.oversized)) ? pending.oversized : [];

      let pendingHtml = '';
      if (pendingCount > 0) {
        const addedN = (pending.added || []).length;
        const modN = (pending.modified || []).length;
        const remN = (pending.removed || []).length;
        const parts = [];
        if (addedN) parts.push('+' + addedN + (addedN === 1 ? ' nuevo' : ' nuevos'));
        if (modN) parts.push('~' + modN + (modN === 1 ? ' modificado' : ' modificados'));
        if (remN) parts.push('-' + remN + (remN === 1 ? ' quitado' : ' quitados'));
        const tip = []
          .concat((pending.added || []).map((f) => '+ ' + f))
          .concat((pending.modified || []).map((f) => '~ ' + f))
          .concat((pending.removed || []).map((f) => '- ' + f))
          .slice(0, 12).join('\n');
        pendingHtml += '<div class="site-pending-badge" title="' + esc(tip) + '">● ' + esc(parts.join(' · ') + ' en tu carpeta') + '</div>';
      }
      if (oversizedList.length > 0) {
        pendingHtml += ' <div class="site-pending-badge warn" title="' + esc(oversizedList.slice(0, 6).join('\n')) + '">! ' +
          esc(oversizedList.length + (oversizedList.length === 1 ? ' archivo grande excluido' : ' archivos grandes excluidos')) + '</div>';
      }

      const updCls = (pendingCount > 0 || oversizedList.length > 0) ? 'pill-btn blue sm act-update' : 'pill-btn silver sm act-update';
      const updLabel = pendingCount > 0 ? 'Actualizar ahora' : 'Actualizar';

      const row = document.createElement('div');
      row.className = 'site-row';
      row.innerHTML =
        '<span class="status-orb ' + orbCls + '" title="' + esc(stateTxt) + '" aria-label="' + esc(stateTxt) + '">' + orbSym + '</span>' +
        '<div><div class="site-name">' + esc(s.name) + lockBadge + '</div><div class="site-sub">' + esc(modeTxt + ' · ' + stateTxt) + '</div>' + pendingHtml + '</div>' +
        '<div class="site-url">' + esc(displayUrl) + '</div>' +
        '<div class="row-actions">' +
          (online
            ? '<button class="pill-btn silver sm act-open" type="button"' + (s.publicUrl ? '' : ' disabled') + '>Abrir</button>' +
              '<button class="pill-btn silver sm act-copy" type="button"' + (s.publicUrl ? '' : ' disabled') + '>Copiar</button>' +
              '<button class="pill-btn silver sm act-qr" type="button"' + (s.publicUrl ? '' : ' disabled') + '>QR</button>' +
              (s.folder ? '<button class="pill-btn silver sm act-customize" type="button">Personalizar</button>' : '') +
              (s.folder && !isExtProv ? '<button class="' + updCls + '" type="button">' + updLabel + '</button>' : '') +
              '<button class="pill-btn silver sm act-rollback" type="button">Versiones</button>' +
              (!isExtProv ? '<button class="pill-btn silver sm act-logs" type="button">Registros</button><button class="pill-btn silver sm act-stop" type="button">Apagar</button>' : '<button class="pill-btn silver sm act-remove" type="button">Quitar</button>')
            : '<button class="pill-btn green sm act-start" type="button">Encender</button>' +
              (s.folder ? '<button class="pill-btn silver sm act-customize" type="button">Personalizar</button>' : '') +
              (s.folder ? '<button class="' + updCls + '" type="button">' + updLabel + '</button>' : '') +
              '<button class="pill-btn silver sm act-rollback" type="button">Versiones</button>' +
              '<button class="pill-btn silver sm act-logs" type="button">Registros</button>' +
              '<button class="pill-btn silver sm act-remove" type="button">Quitar</button>') +
        '</div>';

      const openBtn = row.querySelector('.act-open');
      if (openBtn) openBtn.onclick = () => s.publicUrl && api('POST', '/api/open-url', { url: s.publicUrl }, 10000);
      const actionsRow = row.querySelector('.row-actions');
      if (actionsRow && !isExtProv && window.SuisoShareLive && typeof window.SuisoShareLive.renderSiteUsersPanel === 'function') {
        const usersBtn = document.createElement('button');
        usersBtn.type = 'button';
        usersBtn.className = 'pill-btn silver sm act-users';
        usersBtn.textContent = 'Usuarios 2FA';
        usersBtn.title = 'Gestionar cuentas multiusuario, TOTP 2FA y auditoría de accesos';
        usersBtn.onclick = () => {
          openModal({
            title: 'Seguridad y Usuarios 2FA · ' + s.name,
            wide: true,
            hideConfirm: true,
            cancelLabel: 'Cerrar',
            onOpen: (bodyEl) => {
              const client = window.SuisoShareLive.createOwnerClient();
              window.SuisoShareLive.renderSiteUsersPanel(bodyEl, s.name, client);
            }
          });
        };
        actionsRow.appendChild(usersBtn);
      }
      if (actionsRow && s.folder && window.SuisoPacksUI && typeof window.SuisoPacksUI.openSuiteOverlay === 'function') {
        const webStudioBtn = document.createElement('button');
        webStudioBtn.type = 'button';
        webStudioBtn.className = 'pill-btn silver sm act-web-studio';
        webStudioBtn.setAttribute('data-pack-launch', 'web-studio');
        webStudioBtn.textContent = 'Web Studio (GrapesJS)';
        webStudioBtn.title = 'Editar visualmente con bloques arrastrar y soltar en GrapesJS Nivel 2 (preserva custom.css)';
        webStudioBtn.onclick = () => window.SuisoPacksUI.openSuiteOverlay('web-studio', {
          root: s.folder,
          relPath: 'site/index.html',
          siteName: s.name,
          toast: showToast
        });
        actionsRow.appendChild(webStudioBtn);
      }
      const copyBtn = row.querySelector('.act-copy');
      if (copyBtn) copyBtn.onclick = () => s.publicUrl && navigator.clipboard.writeText(s.publicUrl).then(() => showToast(t('common.copied')));
      const qrBtn = row.querySelector('.act-qr');
      if (qrBtn) {
        qrBtn.onclick = () => {
          if (!s.publicUrl || !window.FischglasAdapter) return;
          openModal({
            title: 'Código QR · ' + s.name,
            bodyHtml: '<div style="text-align:center"><img src="' + esc(window.FischglasAdapter.qrURL(s.publicUrl, 'svg')) + '" alt="QR" style="width:200px;height:200px;border-radius:10px;border:1px solid #cde2f3;background:#fff"><p style="word-break:break-all;font-size:13px">' + esc(s.publicUrl) + '</p><a class="pill-btn blue sm" href="' + esc(window.FischglasAdapter.qrURL(s.publicUrl, 'png')) + '" download="' + esc(s.name) + '-qr.png">Descargar QR PNG</a></div>',
            confirmText: 'Cerrar',
            hideCancel: true
          });
        };
      }
      const custBtn = row.querySelector('.act-customize');
      if (custBtn && window.C2SEditor) {
        custBtn.onclick = async () => {
          custBtn.disabled = true;
          custBtn.textContent = 'Abriendo...';
          try {
            await window.C2SEditor.open({ folder: s.folder, siteName: s.name });
          } finally {
            custBtn.disabled = false;
            custBtn.textContent = 'Personalizar';
          }
        };
      }
      const startBtn = row.querySelector('.act-start');
      if (startBtn) {
        startBtn.onclick = async () => {
          startBtn.disabled = true;
          startBtn.textContent = 'Encendiendo...';
          showAlert('');
          try {
            const res = await api('POST', '/api/sites/start', { name: s.name }, 40000);
            if (!res.ok || (res.data && res.data.error)) {
              showAlert(extractErrMsg(res.data, 'No se pudo encender el sitio «' + s.name + '».'));
              return;
            }
            syncDaemonUI(true, appVersion);
            showToast(res.data && res.data.publicUrl
              ? 'Sitio «' + s.name + '» encendido y en línea'
              : 'Sitio «' + s.name + '» encendido · conectando enlace...');
            await loadSites();
            if (!res.data || !res.data.publicUrl) {
              setTimeout(() => loadSites(), 3500);
            }
          } finally {
            startBtn.disabled = false;
            startBtn.textContent = 'Encender';
          }
        };
      }
      const updBtn = row.querySelector('.act-update');
      if (updBtn) {
        const runQuickSiteUpdate = async (extraOpts) => {
          updBtn.disabled = true;
          const prevLabel = updBtn.textContent;
          updBtn.textContent = 'Actualizando...';
          showAlert('');
          try {
            const payload = Object.assign({ name: s.name }, extraOpts || {});
            // Si había archivos grandes excluidos y el usuario no pidió otro límite, incluir hasta 1 GiB si confirma.
            const res = await api('POST', '/api/sites/update', payload, 310000);
            if (!res.ok && res.data && res.data.code === 'secrets_found') {
              const finds = res.data.findings || [];
              const items = finds.map((f) =>
                '<li><code>' + esc(f.file) + (f.line ? ':' + f.line : '') + '</code> (' + esc(f.pattern) + '): ' + esc(f.snippet || '[OCULTO]') + '</li>'
              ).join('');
              const forceSec = await openModal({
                title: 'Posible contraseña detectada al actualizar',
                html: '<p>Se encontraron posibles claves en los archivos nuevos o modificados de <strong>' + esc(s.name) + '</strong>. Si actualizás, cualquiera con el enlace podría verlas:</p><ul class="clean-list">' + items + '</ul>',
                confirmLabel: 'Entiendo y actualizar igual',
                cancelLabel: 'Cancelar',
                variant: 'red'
              });
              if (forceSec) {
                await runQuickSiteUpdate({ allowSecrets: true, confirmSecretsSecondCheck: true, maxFileSize: payload.maxFileSize });
              }
              return;
            }
            if (!res.ok || (res.data && res.data.error)) {
              showAlert(extractErrMsg(res.data, 'No se pudo actualizar el sitio «' + s.name + '».'));
              return;
            }
            const d = res.data || {};
            const totalChg = ((d.added || []).length) + ((d.modified || []).length) + ((d.removed || []).length);
            const chgTxt = totalChg > 0 ? ' (' + totalChg + (totalChg === 1 ? ' cambio' : ' cambios') + ')' : '';
            showToast(d.hotUpdated
              ? '¡Página «' + s.name + '» actualizada' + chgTxt + ' · mismo enlace!'
              : '¡Página «' + s.name + '» actualizada' + chgTxt + '! Tocá «Encender» para verla en línea');
            await loadSites();
          } finally {
            updBtn.disabled = false;
            updBtn.textContent = prevLabel;
          }
        };

        updBtn.onclick = async () => {
          if (oversizedList.length > 0) {
            const incBig = await openModal({
              title: 'Incluir archivos grandes al actualizar',
              html: '<p>Detectamos archivos mayores al límite actual en la carpeta de <strong>' + esc(s.name) + '</strong>:</p>' +
                '<ul class="clean-list">' + oversizedList.slice(0, 6).map((e) => '<li>' + esc(e) + '</li>').join('') + '</ul>' +
                '<p>¿Querés ampliar el límite hasta <strong>1 GiB</strong> e incluirlos al actualizar?</p>',
              confirmLabel: 'Sí, incluir y actualizar',
              cancelLabel: 'Actualizar sin ellos',
              variant: 'blue'
            });
            await runQuickSiteUpdate(incBig ? { maxFileSize: '1GiB' } : {});
            return;
          }
          await runQuickSiteUpdate({});
        };
      }
      const rbBtn = row.querySelector('.act-rollback');
      if (rbBtn) {
        rbBtn.onclick = async () => {
          if (isExtProv) {
            const res = await api('GET', '/api/providers/deploys?name=' + encodeURIComponent(s.name), undefined, 25000);
            const deploys = (res.data && res.data.deploys) || [];
            const listHtml = deploys.length
              ? deploys.map((d) => {
                  const badge = d.active ? '<span class="style-rec-tag">Activa ahora</span>' : '<button class="pill-btn blue sm act-do-rb" data-rel-id="' + esc(d.id) + '" type="button">Activar este despliegue</button>';
                  return '<div class="prep-row"><div class="prep-row-body"><strong>' + esc(d.id) + '</strong><div class="muted-note">' + esc(d.createdAt || '') + ' · ' + esc(d.state || '') + '</div></div>' + badge + '</div>';
                }).join('')
              : '<p class="muted-note">' + esc(extractErrMsg(res.data, 'No se encontraron despliegues previos en ' + modeTxt + '.')) + '</p>';
            await openModal({
              title: 'Despliegues en ' + modeTxt + ' — «' + s.name + '»',
              html: '<p class="muted-note">Activar un despliegue anterior conserva la misma URL en ' + esc(modeTxt) + '.</p><div class="stack-sm">' + listHtml + '</div>',
              hideConfirm: true,
              cancelLabel: 'Cerrar',
              wide: true,
              onOpen: (bodyEl, closeCur) => {
                bodyEl.querySelectorAll('.act-do-rb').forEach((b) => {
                  b.onclick = async () => {
                    const did = b.getAttribute('data-rel-id');
                    closeCur();
                    const ok = await openModal({
                      title: '¿Restaurar despliegue en ' + modeTxt + '?',
                      html: '<p>Se activará el despliegue <code>' + esc(did) + '</code> en <strong>' + esc(modeTxt) + '</strong> conservando la misma URL.</p>',
                      confirmLabel: 'Sí, restaurar',
                      cancelLabel: 'Cancelar',
                      variant: 'blue'
                    });
                    if (!ok) return;
                    const r = await api('POST', '/api/providers/rollback', { name: s.name, deployId: did }, 35000);
                    if (!r.ok || (r.data && r.data.error)) {
                      showAlert(extractErrMsg(r.data, 'No se pudo restaurar ese despliegue.'));
                      return;
                    }
                    showToast('¡Listo! Despliegue ' + did + ' restaurado en ' + modeTxt);
                    loadSites();
                  };
                });
              }
            });
            return;
          }
          const res = await api('GET', '/api/sites/releases?name=' + encodeURIComponent(s.name), undefined, 15000);
          const releases = (res.data && res.data.releases) || [];
          const listHtml = releases.length
            ? releases.map((rel) => {
                const when = rel.createdAt ? new Date(rel.createdAt).toLocaleString() : rel.id;
                const badge = rel.active ? '<span class="style-rec-tag">Activa ahora</span>' : '<button class="pill-btn blue sm act-do-rb" data-rel-id="' + esc(rel.id) + '" type="button">Volver a esta versión</button>';
                return '<div class="prep-row"><div class="prep-row-body"><strong>' + esc(rel.id) + '</strong><div class="muted-note">' + esc(when) + ' · ' + esc(String(rel.files || 0)) + ' archivos · ' + esc(formatBytes(rel.bytes || 0)) + '</div></div>' + badge + '</div>';
              }).join('')
            : '<p class="muted-note">Todavía no hay versiones archivadas anteriores para este sitio. Cada vez que actualizás, Click2Site guarda hasta 3 versiones previas.</p>';
          await openModal({
            title: 'Versiones anteriores de «' + s.name + '»',
            html: '<p class="muted-note">Volver a una versión anterior conserva exactamente el mismo enlace sin reiniciar el túnel.</p><div class="stack-sm">' + listHtml + '</div>',
            hideConfirm: true,
            cancelLabel: 'Cerrar',
            wide: true,
            onOpen: (bodyEl, closeCur) => {
              bodyEl.querySelectorAll('.act-do-rb').forEach((b) => {
                b.onclick = async () => {
                  const rid = b.getAttribute('data-rel-id');
                  closeCur();
                  const ok = await openModal({
                    title: '¿Volver «' + s.name + '» a la versión anterior?',
                    html: '<p>Se activará la release <code>' + esc(rid) + '</code> sin reiniciar el túnel y conservando el mismo enlace.</p>',
                    confirmLabel: 'Sí, volver atrás',
                    cancelLabel: 'Cancelar',
                    variant: 'blue'
                  });
                  if (!ok) return;
                  const r = await api('POST', '/api/sites/rollback', { name: s.name, releaseId: rid, confirm: true }, 20000);
                  if (!r.ok || (r.data && r.data.error)) {
                    showAlert(extractErrMsg(r.data, 'No se pudo restaurar esa versión.'));
                    return;
                  }
                  showToast('¡Listo! «' + s.name + '» volvió a ' + rid + ' (mismo enlace)');
                  loadSites();
                };
              });
            }
          });
        };
      }
      const logsBtn = row.querySelector('.act-logs');
      if (logsBtn) logsBtn.onclick = async () => {
        const res = await api('GET', '/api/sites/logs?name=' + encodeURIComponent(s.name), undefined, 15000);
        const events = (res.data && res.data.events) || [];
        const lines = events.length
          ? events.map((ev) => (ev.ts ? '[' + ev.ts + '] ' : '') + (ev.msg || ''))
          : ((res.data && res.data.lines) || []);
        const text = lines.length ? lines.join('\n') : 'Sin registros recientes para este sitio.';
        openModal({
          title: 'Registros de «' + s.name + '»',
          html: '<pre class="code-log" style="max-height:360px">' + esc(text) + '</pre>',
          hideConfirm: true,
          cancelLabel: 'Cerrar',
          wide: true
        });
      };
      const rmBtn = row.querySelector('.act-remove');
      if (rmBtn) {
        rmBtn.onclick = async () => {
          const confirmed = await openModal({
            title: '¿Quitar «' + s.name + '» de la lista?',
            html: '<p>Solo se quita este registro de <strong>Mis sitios</strong>. Tu carpeta y tus archivos originales en la compu nunca se borran.</p>',
            confirmLabel: 'Sí, quitar de la lista',
            cancelLabel: 'Cancelar',
            variant: 'red'
          });
          if (!confirmed) return;
          const res = await api('POST', '/api/sites/remove', { name: s.name }, 15000);
          if (!res.ok) { showAlert(extractErrMsg(res.data, 'No se pudo quitar el sitio de la lista.')); return; }
          showToast('Sitio «' + s.name + '» quitado de la lista');
          loadSites();
        };
      }
      const stopBtn = row.querySelector('.act-stop');
      if (stopBtn) {
        stopBtn.onclick = async () => {
          const powerIcon = window.P2SIcons ? window.P2SIcons.render('power', 42) : '';
          const confirmed = await openModal({
            title: t('sites.stopModalTitle').replace('{name}', s.name),
            html: '<div class="title-with-tile">' + powerIcon + '<p style="margin:0">' + t('sites.stopModalBody') + '</p></div>',
            confirmLabel: t('sites.stopConfirm'),
            cancelLabel: t('sites.stopCancel'),
            variant: 'red'
          });
          if (!confirmed) return;
          const res = await api('POST', '/api/sites/stop', { name: s.name }, 20000);
          if (!res.ok) { showAlert(extractErrMsg(res.data, 'No se pudo apagar el sitio.')); return; }
          showToast('Sitio «' + s.name + '» apagado');
          loadSites();
        };
      }
      list.appendChild(row);
    });
  }

  /* ================= HERRAMIENTAS AVANZADAS ("Más cosas", Pág. 4) ================= */
  async function openAdvancedTool(tool) {
    if (tool === 'connections') {
      const [cRes, gRes, pRes] = await Promise.all([
        api('GET', '/api/connections'),
        api('GET', '/api/cloudflare/guide'),
        api('GET', '/api/providers')
      ]);
      const conns = (cRes.data && cRes.data.connections) || [];
      const steps = ((gRes.data && gRes.data.guide && gRes.data.guide.steps) || []);
      const provs = (pRes.data && pRes.data.providers) || [];
      if (provs.length) providersCache = provs;
      if (pRes.data && pRes.data.capabilities) capabilitiesCache = pRes.data.capabilities;

      let html = '<h3>Hosting estático (Cloudflare Workers, Netlify, Vercel, GitHub Pages)</h3>' +
        '<p class="muted-note">Publicá sin servidor propio ni terminal. Los tokens se guardan solo en el llavero seguro y nunca se muestran completos.</p>' +
        '<div class="stack-sm">' +
        provs.map((p) => {
          const stBadge = p.connected
            ? '<span class="style-rec-tag">Conectado</span>'
            : '<span class="muted-note">Sin conectar</span>';
          return '<div class="prep-row"><div class="prep-row-body"><strong>' + esc(p.displayName) + '</strong> ' + stBadge +
            '<div class="muted-note">' + esc((p.guide && p.guide.freeTierNotice) || '') + '</div></div>' +
            '<button class="pill-btn blue sm act-connect-prov" data-prov="' + esc(p.provider) + '" type="button">' + (p.connected ? 'Reconectar' : 'Conectar') + '</button></div>';
        }).join('') +
        '</div>';

      html += '<h3 style="margin-top:12px">Credenciales guardadas en el llavero (sin valores)</h3>';
      if (!conns.length) {
        html += '<p class="muted-note">No hay credenciales guardadas todavía.</p>';
      } else {
        html += conns.map((c) => {
          const aff = (c.affectedSites && c.affectedSites.length)
            ? '<div class="muted-note">Sitios que la usan: ' + esc(c.affectedSites.join(', ')) + '</div>'
            : '';
          return '<div class="prep-row"><div class="prep-row-body"><strong>' + esc(c.name) + '</strong> <span class="muted-note">(' + esc(c.type) + ')</span>' + aff + '</div>' +
            '<button class="pill-btn silver sm del-conn" data-name="' + esc(c.name) + '" type="button">Borrar</button></div>';
        }).join('');
      }
      const cfTplUrl = (gRes.data && gRes.data.guide && gRes.data.guide.apiTokenTemplateUrl) || '';
      html += '<h3 style="margin-top:12px">Cómo conectar tu dominio propio con Cloudflare</h3>' +
        (cfTplUrl ? '<div style="margin:6px 0 8px"><button id="m-cf-tunnel-tpl" class="pill-btn blue sm" type="button">Abrir formulario prearmado de API Token (Túnel + DNS) ↗</button></div>' : '') +
        steps.map((st, idx) => '<div class="aero-box"><strong>' + (idx + 1) + '. ' + esc(st.title) + '</strong><p class="muted-note">' + esc(st.detail || st.body || '') + '</p></div>').join('');

      await openModal({
        title: 'Conexiones, hosting estático y dominio propio',
        html: html,
        hideConfirm: true,
        cancelLabel: 'Cerrar',
        wide: true,
        onOpen: (bodyEl, closeCur) => {
          const cfTplBtn = bodyEl.querySelector('#m-cf-tunnel-tpl');
          if (cfTplBtn && cfTplUrl) {
            cfTplBtn.onclick = () => api('POST', '/api/open-url', { url: cfTplUrl }, 10000);
          }
          bodyEl.querySelectorAll('.act-connect-prov').forEach((b) => {
            b.onclick = async () => {
              const prov = b.getAttribute('data-prov');
              closeCur();
              await openProviderConnectModal(prov);
              openAdvancedTool('connections');
            };
          });
          bodyEl.querySelectorAll('.del-conn').forEach((b) => {
            b.onclick = async () => {
              const name = b.getAttribute('data-name');
              closeCur();
              const checkRes = await api('POST', '/api/connections/delete', { name: name, confirm: false });
              const affList = (checkRes.data && checkRes.data.affectedSites) || [];
              const affMsg = affList.length
                ? '<div class="aero-callout-yellow" style="margin-top:8px"><strong>Atención:</strong> estos sitios dejarán de poder actualizarse o reconectarse hasta guardar un token nuevo: <code>' + esc(affList.join(', ')) + '</code>.</div>'
                : '<p>Ningún sitio registrado usa esta credencial actualmente.</p>';
              const ok = await openModal({
                title: '¿Borrar «' + name + '»?',
                html: '<p>Se quitará la credencial del llavero seguro.</p>' + affMsg,
                confirmLabel: 'Sí, borrar',
                cancelLabel: 'Cancelar',
                variant: 'red'
              });
              if (ok) {
                await api('POST', '/api/connections/delete', { name: name, confirm: true });
                showToast('Conexión borrada');
                await loadProvidersAndCapabilities();
              }
              openAdvancedTool('connections');
            };
          });
        }
      });
      return;
    }

    if (tool === 'fallback') {
      const sRes = await api('GET', '/api/sites', undefined, 15000);
      const sites = (sRes.data && sRes.data.sites) || [];
      if (!sites.length) {
        await openModal({
          title: 'Orden de respaldo',
          html: '<p class="muted-note">Todavía no publicaste ningún sitio. Cuando publiques uno, podrás elegir su orden de respaldo (incluyendo Netlify, Vercel y Cloudflare Workers).</p>',
          hideConfirm: true,
          cancelLabel: 'Cerrar'
        });
        return;
      }
      const allModes = [
        { id: 'quick', label: 'Enlace temporal (Cloudflare Quick)' },
        { id: 'named', label: 'Enlace propio (Cloudflare Named)' },
        { id: 'pinggy', label: 'Respaldo rápido Pinggy (SSH 443)' },
        { id: 'tunnl', label: 'Respaldo SSH open source (tunnl.gg)' },
        { id: 'ssh', label: 'Respaldo SSH (localhost.run)' },
        { id: 'cloudflare-workers', label: 'Cloudflare Workers (Static Assets)' },
        { id: 'netlify', label: 'Netlify (hosting estático)' },
        { id: 'vercel', label: 'Vercel (hosting estático)' },
        { id: 'github-pages', label: 'GitHub Pages (API sin Git)' }
      ];
      const optsHtml = sites.map((s) => '<option value="' + esc(s.name) + '">' + esc(s.name + ' (' + friendlyModeName(s.provider || s.mode) + ')') + '</option>').join('');
      const checksHtml = allModes.map((m) =>
        '<label class="aero-check"><input type="checkbox" class="fb-mode-chk" value="' + esc(m.id) + '"><span>' + esc(m.label) + '</span></label>'
      ).join('');
      await openModal({
        title: 'Orden de respaldo con proveedores',
        html:
          '<p class="muted-note">Elegí los modos permitidos para un sitio. Cambiar de proveedor cambia la URL pública y el contenido anterior sigue en el proveedor viejo hasta retirarlo manualmente.</p>' +
          '<label class="aero-field"><span>Sitio</span><select id="fb-site-sel">' + optsHtml + '</select></label>' +
          '<div class="stack-sm" style="margin-top:8px">' + checksHtml + '</div>' +
          '<div id="fb-warn-box" class="aero-callout-yellow hidden" style="margin-top:8px"></div>' +
          '<div style="margin-top:10px"><button id="fb-save-btn" class="pill-btn blue sm" type="button">Guardar orden de respaldo</button></div>',
        hideConfirm: true,
        cancelLabel: 'Cerrar',
        wide: true,
        onOpen: (bodyEl) => {
          const sel = bodyEl.querySelector('#fb-site-sel');
          const warnBox = bodyEl.querySelector('#fb-warn-box');
          const syncChecks = () => {
            const cur = sites.find((s) => s.name === sel.value);
            const active = new Set((cur && cur.modes) || [cur ? (cur.provider || cur.mode) : 'quick']);
            bodyEl.querySelectorAll('.fb-mode-chk').forEach((c) => { c.checked = active.has(c.value); });
          };
          sel.onchange = syncChecks;
          syncChecks();

          bodyEl.querySelector('#fb-save-btn').onclick = async () => {
            const picked = Array.from(bodyEl.querySelectorAll('.fb-mode-chk:checked')).map((c) => c.value);
            if (!picked.length) {
              warnBox.textContent = 'Elegí al menos un modo.';
              warnBox.classList.remove('hidden');
              return;
            }
            let r = await api('POST', '/api/sites/fallback', { name: sel.value, modes: picked });
            if (r.status === 409 && r.data && r.data.requiresConfirmation) {
              const confirmDual = await openModal({
                title: '¿Confirmar dos proveedores externos?',
                html: '<p>' + esc(r.data.error || 'Un sitio nunca se publica en dos proveedores externos a la vez sin confirmación explícita.') + '</p>',
                confirmLabel: 'Sí, confirmo',
                cancelLabel: 'Cancelar',
                variant: 'red'
              });
              if (!confirmDual) return;
              r = await api('POST', '/api/sites/fallback', { name: sel.value, modes: picked, confirmProviderSwitch: true });
            }
            if (!r.ok || (r.data && r.data.error)) {
              warnBox.textContent = extractErrMsg(r.data, 'No se pudo guardar el orden de respaldo.');
              warnBox.classList.remove('hidden');
              return;
            }
            if (r.data && r.data.urlChangeWarning) {
              warnBox.textContent = r.data.urlChangeWarning;
              warnBox.classList.remove('hidden');
            }
            showToast('Orden de respaldo guardado para «' + sel.value + '»');
            loadSites();
          };
        }
      });
      return;
    }

    if (tool === 'vps') {
      const [vRes, aRes] = await Promise.all([api('GET', '/api/vps/list'), api('GET', '/api/vps/audit')]);
      const servers = (vRes.data && vRes.data.servers) || [];
      const audit = (aRes.data && aRes.data.entries) || [];
      const html =
        '<div class="two-col">' +
          '<label class="aero-field"><span>Nombre</span><input id="m-vps-name" type="text" placeholder="mi-servidor"></label>' +
          '<label class="aero-field"><span>IP o host</span><input id="m-vps-host" type="text" placeholder="203.0.113.10"></label>' +
          '<label class="aero-field"><span>Puerto SSH</span><input id="m-vps-port" type="number" value="22"></label>' +
          '<label class="aero-field"><span>Usuario</span><input id="m-vps-user" type="text" value="deploy"></label>' +
        '</div>' +
        '<div><button id="m-vps-save" class="pill-btn blue sm" type="button">Guardar servidor</button></div>' +
        '<div id="m-vps-err" class="aero-callout-red hidden" style="margin:0"></div>' +
        '<h3>Servidores guardados</h3>' +
        (servers.length
          ? servers.map((sv) => '<div class="prep-row"><div class="prep-row-body"><strong>' + esc(sv.name) + '</strong> · ' + esc(sv.user + '@' + sv.host + ':' + sv.port) + '</div>' +
              '<div class="row-actions">' +
              '<button class="pill-btn silver sm m-vps-key" data-name="' + esc(sv.name) + '" type="button">Llave SSH</button>' +
              '<button class="pill-btn silver sm m-vps-trust" data-name="' + esc(sv.name) + '" type="button">Fijar huella</button>' +
              '<button class="pill-btn silver sm m-vps-test" data-name="' + esc(sv.name) + '" type="button">Probar</button>' +
              '<button class="pill-btn silver sm m-vps-boot" data-name="' + esc(sv.name) + '" type="button">Preparar Caddy</button>' +
              '<button class="pill-btn blue sm m-vps-deploy" data-name="' + esc(sv.name) + '" type="button">Publicar</button>' +
              '</div></div>').join('')
          : '<p class="muted-note">Todavía no guardaste ningún servidor VPS.</p>') +
        '<h3>Últimos comandos remotos (sin contraseñas)</h3>' +
        (audit.length
          ? '<pre class="code-log">' + esc(audit.slice(-15).map((e) => '[' + e.timestamp + '] ' + e.server + ' ' + e.action + ': ' + e.command).join('\n')) + '</pre>'
          : '<p class="muted-note">Sin actividad registrada.</p>');

      await openModal({
        title: 'Servidores propios (VPS)',
        html: html,
        hideConfirm: true,
        cancelLabel: 'Cerrar',
        wide: true,
        onOpen: (bodyEl, closeCur) => {
          const saveBtn = bodyEl.querySelector('#m-vps-save');
          if (saveBtn) {
            saveBtn.onclick = async () => {
              const r = await api('POST', '/api/vps/add', {
                name: bodyEl.querySelector('#m-vps-name').value.trim(),
                host: bodyEl.querySelector('#m-vps-host').value.trim(),
                port: Number(bodyEl.querySelector('#m-vps-port').value || 22),
                user: bodyEl.querySelector('#m-vps-user').value.trim()
              });
              if (r.ok) { closeCur(); showToast('Servidor guardado'); openAdvancedTool('vps'); }
              else {
                const er = bodyEl.querySelector('#m-vps-err');
                er.textContent = extractErrMsg(r.data, 'Datos inválidos');
                er.classList.remove('hidden');
              }
            };
          }
          bodyEl.querySelectorAll('.m-vps-key').forEach((b) => {
            b.onclick = async () => {
              const name = b.getAttribute('data-name');
              const r = await api('POST', '/api/vps/keygen', { server: name });
              if (r.ok && r.data.publicKey) {
                closeCur();
                await openModal({
                  title: 'Llave SSH pública para «' + name + '»',
                  html: '<p>Copiá esta línea en <code>~/.ssh/authorized_keys</code> de tu servidor. La clave privada quedó guardada en el llavero seguro:</p><pre class="code-log">' + esc(r.data.publicKey) + '</pre>',
                  hideConfirm: true,
                  cancelLabel: 'Cerrar'
                });
              }
            };
          });
          const showVPSErr = (msg) => {
            const er = bodyEl.querySelector('#m-vps-err');
            if (er) { er.textContent = msg; er.classList.remove('hidden'); }
          };
          bodyEl.querySelectorAll('.m-vps-trust').forEach((b) => {
            b.onclick = async () => {
              const name = b.getAttribute('data-name');
              const r = await api('POST', '/api/vps/trust', { server: name, yes: false }, 35000);
              const fp = (r.data && (r.data.fingerprint || r.data.message)) || extractErrMsg(r.data, '');
              if (r.status === 409 || (r.data && r.data.requiresConfirmation)) {
                const ok = await openModal({
                  title: 'Confirmar huella SSH de «' + name + '»',
                  html: '<p>Verificá la huella del servidor antes de fijarla en <code>known_hosts</code>:</p><pre class="code-log">' + esc(fp) + '</pre>',
                  confirmLabel: 'Sí, confiar en esta huella',
                  cancelLabel: 'Cancelar',
                  variant: 'blue'
                });
                if (!ok) return;
                const r2 = await api('POST', '/api/vps/trust', { server: name, yes: true }, 35000);
                if (r2.ok) showToast('Huella SSH fijada para «' + name + '»');
                else showVPSErr(extractErrMsg(r2.data, 'No se pudo fijar la huella SSH'));
              } else if (r.ok) {
                showToast('Huella SSH ya verificada para «' + name + '»');
              } else {
                showVPSErr(extractErrMsg(r.data, 'No se pudo consultar la huella SSH'));
              }
            };
          });
          bodyEl.querySelectorAll('.m-vps-test').forEach((b) => {
            b.onclick = async () => {
              const name = b.getAttribute('data-name');
              b.disabled = true;
              try {
                const r = await api('POST', '/api/vps/test', { server: name }, 35000);
                if (r.ok) showToast('Conexión SSH verificada con «' + name + '»');
                else showVPSErr(extractErrMsg(r.data, 'Falló la conexión SSH'));
              } finally { b.disabled = false; }
            };
          });
          bodyEl.querySelectorAll('.m-vps-boot').forEach((b) => {
            b.onclick = async () => {
              const name = b.getAttribute('data-name');
              const ok = await openModal({
                title: 'Preparar Caddy en «' + name + '»',
                html: '<p>Se ejecutará el script de preparación de Caddy y carpetas <code>/var/www</code> en tu VPS.</p>',
                confirmLabel: 'Sí, preparar VPS',
                cancelLabel: 'Cancelar',
                variant: 'blue'
              });
              if (!ok) return;
              b.disabled = true;
              try {
                const r = await api('POST', '/api/vps/bootstrap', { server: name, yes: true }, 310000);
                if (r.ok) showToast('VPS «' + name + '» preparado correctamente');
                else showVPSErr(extractErrMsg(r.data, 'Falló la preparación del VPS'));
              } finally { b.disabled = false; }
            };
          });
          bodyEl.querySelectorAll('.m-vps-deploy').forEach((b) => {
            b.onclick = async () => {
              const srvName = b.getAttribute('data-name');
              closeCur();
              await openModal({
                title: 'Publicar en VPS «' + srvName + '»',
                html:
                  '<label class="aero-field"><span>Carpeta local a publicar</span><input id="m-vdep-folder" type="text" value="' + esc(selectedFolder || '') + '" placeholder="C:\\ruta\\a\\tu\\carpeta"></label>' +
                  '<div class="two-col">' +
                    '<label class="aero-field"><span>Nombre del sitio</span><input id="m-vdep-site" type="text" placeholder="mi-sitio"></label>' +
                    '<label class="aero-field"><span>Dominio (apuntando al VPS)</span><input id="m-vdep-domain" type="text" placeholder="sitio.tudominio.com"></label>' +
                  '</div>' +
                  '<div id="m-vdep-out" class="muted-note"></div>',
                confirmLabel: 'Publicar en VPS',
                cancelLabel: 'Cancelar',
                variant: 'blue',
                onOpen: () => {},
                onConfirm: async (mEl) => {
                  const folder = mEl.querySelector('#m-vdep-folder').value.trim();
                  const site = mEl.querySelector('#m-vdep-site').value.trim();
                  const domain = mEl.querySelector('#m-vdep-domain').value.trim();
                  const r = await api('POST', '/api/vps/deploy', { folder, server: srvName, site, domain, yes: true }, 310000);
                  if (r.ok) showToast('Sitio «' + site + '» publicado en https://' + domain);
                  else showAlert(extractErrMsg(r.data, 'No se pudo publicar en el VPS'));
                }
              });
            };
          });
        }
      });
      return;
    }

    if (tool === 'dns') {
      const html =
        '<div class="two-col">' +
          '<label class="aero-field"><span>Tu dominio</span><input id="m-dns-domain" type="text" placeholder="sitio.tudominio.com"></label>' +
          '<label class="aero-field"><span>IPv4 del servidor</span><input id="m-dns-ipv4" type="text" placeholder="203.0.113.10"></label>' +
        '</div>' +
        '<div class="row-actions">' +
          '<button id="m-dns-guide" class="pill-btn silver sm" type="button">Ver registro exacto</button>' +
          '<button id="m-dns-check" class="pill-btn blue sm" type="button">Comprobar propagación</button>' +
        '</div>' +
        '<div id="m-dns-out" class="stack-sm"></div>';

      await openModal({
        title: 'Dominio y registros DNS',
        html: html,
        hideConfirm: true,
        cancelLabel: 'Cerrar',
        wide: true,
        onOpen: (bodyEl) => {
          const gBtn = bodyEl.querySelector('#m-dns-guide');
          const cBtn = bodyEl.querySelector('#m-dns-check');
          const out = bodyEl.querySelector('#m-dns-out');
          if (gBtn) {
            gBtn.onclick = async () => {
              const r = await api('POST', '/api/dns/guide', {
                domain: bodyEl.querySelector('#m-dns-domain').value.trim(),
                ipv4: bodyEl.querySelector('#m-dns-ipv4').value.trim()
              });
              if (!r.ok) { out.innerHTML = '<div class="aero-callout-red" style="margin:0">' + esc(extractErrMsg(r.data, 'Completá dominio e IPv4')) + '</div>'; return; }
              const g = r.data.guide || {};
              out.innerHTML = (g.records || []).map((rec) =>
                '<div class="prep-row"><span class="status-orb ok">✓</span><div class="prep-row-body"><strong>' + esc(rec.type) + ' ' + esc(rec.name) + ' → ' + esc(rec.value) + '</strong> (TTL ' + esc(rec.ttl) + ')</div></div>'
              ).join('') + (g.cloudflareProxyTip ? '<div class="aero-callout-blue">' + esc(g.cloudflareProxyTip) + '</div>' : '');
            };
          }
          if (cBtn) {
            cBtn.onclick = async () => {
              out.innerHTML = '<div class="prep-row"><span class="status-orb blue">…</span><div class="prep-row-body">Consultando propagación DNS...</div></div>';
              const r = await api('POST', '/api/dns/check', {
                domain: bodyEl.querySelector('#m-dns-domain').value.trim(),
                expectedIp: bodyEl.querySelector('#m-dns-ipv4').value.trim(),
                allowExternal: true
              });
              const prop = (r.data && r.data.propagation) || {};
              out.innerHTML =
                '<div class="' + (prop.status === 'ok' ? 'aero-callout-blue' : 'aero-callout-yellow') + '"><strong>' + esc(prop.status || 'aviso') + ':</strong> ' + esc(prop.message || extractErrMsg(r.data, '')) + '</div>';
            };
          }
        }
      });
      return;
    }

    if (tool === 'updates') {
      const ok = await openModal({
        title: 'Buscar nueva versión',
        html: '<p>Esta acción consulta las versiones públicas en <code>api.github.com</code>. Nunca se hace automáticamente.</p>',
        confirmLabel: 'Consultar ahora',
        cancelLabel: 'Cancelar',
        variant: 'blue'
      });
      if (!ok) return;
      const { data } = await api('POST', '/api/updates/check', { confirmExternal: true });
      await openModal({
        title: 'Actualizaciones',
        html: '<p>' + esc(extractErrMsg(data, 'Sin novedades.')) + '</p>',
        hideConfirm: true,
        cancelLabel: 'Cerrar'
      });
    }
  }

  /* ================= EVENTOS ================= */
  function bindEvents() {
    document.getElementById('brand-home-btn').onclick = () => {
      showScreen('explorer');
      if (window.SuisoShell && typeof window.SuisoShell.goToThisPC === 'function') window.SuisoShell.goToThisPC();
    };
    document.querySelectorAll('.aero-tab').forEach((b) => {
      b.onclick = () => showScreen(b.getAttribute('data-tab'));
    });

    // Pantalla Inicio y puente Suiso
    const btnHomeExplore = document.getElementById('btn-home-explore');
    if (btnHomeExplore) btnHomeExplore.onclick = () => showScreen('explorer');
    document.getElementById('btn-home-publish').onclick = () => { showScreen('wizard'); goToStep(1); loadDoctor(); };
    window.__FG_PUBLISH_FOLDER__ = (folderPath, preferredTemplate) => {
      if (preferredTemplate) {
        selectedTemplate = preferredTemplate;
        renderTemplates();
      }
      showScreen('wizard');
      goToStep(1);
      loadDoctor();
      const inp = document.getElementById('folder-input');
      if (inp && folderPath) {
        inp.value = folderPath;
      }
      if (folderPath) {
        inspectFolder(folderPath).then(() => {
          if (preferredTemplate) {
            selectedTemplate = preferredTemplate;
            renderTemplates();
            updateMiniPreview();
          }
        });
      }
    };
    window.__SUISO_APP__ = {
      showScreen,
      api,
      showToast,
      openModal,
      selectTemplate: (id) => { selectedTemplate = id; renderTemplates(); updateMiniPreview(); },
      getSelectedTemplate: () => selectedTemplate,
      getTemplates: () => templates,
      getFriendlyNames: () => FRIENDLY_NAMES,
      publishFolder: (folderPath, preferredTemplate) => window.__FG_PUBLISH_FOLDER__(folderPath, preferredTemplate),
      openAdvancedTool: (name) => openAdvancedTool(name),
      loadSites: () => loadSites()
    };
    document.getElementById('btn-home-sites').onclick = () => showScreen('sites');
    document.getElementById('btn-home-help').onclick = () => showScreen('help');
    document.getElementById('btn-help-home').onclick = () => showScreen('explorer');

    // Stepper: validación estricta — nunca permite saltear pasos incompletos.
    document.querySelectorAll('.stepper-btn').forEach((b) => {
      b.onclick = async () => {
        const n = Number(b.getAttribute('data-step'));
        if (n === currentStep) return;
        if (!canAccessStep(n)) {
          if (n === 2) showAlert('Primero elegí y analizá una carpeta válida.');
          else if (n === 3) showAlert('Primero elegí tu estilo y tocá «Siguiente: revisar ›».');
          return;
        }
        if (n === 3) {
          if (goToStep(3)) await preparePublish();
          return;
        }
        goToStep(n);
      };
    });

    // Paso 1: Selector nativo con guarda single-flight (imposible apilar ventanas)
    document.getElementById('btn-pick-folder').onclick = async (e) => {
      e.stopPropagation();
      if (pickingFolder) {
        showToast('El selector de carpetas ya está abierto');
        return;
      }
      pickingFolder = true;
      const btn = document.getElementById('btn-pick-folder');
      const prevText = btn.textContent;
      btn.disabled = true;
      btn.textContent = 'Abriendo selector...';
      try {
        const { ok, data } = await api('POST', '/api/folder/pick', {}, 300000);
        if (!ok) {
          showAlert(extractErrMsg(data, 'No se pudo abrir el selector de carpetas.'));
        } else if (data && data.folder) {
          await inspectFolder(data.folder);
        }
      } finally {
        pickingFolder = false;
        btn.disabled = false;
        if (!step1Valid) btn.textContent = prevText;
      }
    };

    document.getElementById('btn-inspect-folder').onclick = (e) => {
      e.stopPropagation();
      inspectFolder(document.getElementById('folder-input').value);
    };
    const folderInput = document.getElementById('folder-input');
    folderInput.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') inspectFolder(e.target.value);
    });
    folderInput.addEventListener('input', () => {
      const typed = cleanPathInput(folderInput.value);
      if (typed !== currentFolder) {
        step1Valid = false;
        step2Valid = false;
        step3Valid = false;
        document.getElementById('btn-step1-next').disabled = true;
        syncStepper();
      }
    });
    folderInput.addEventListener('paste', () => {
      setTimeout(() => {
        const val = cleanPathInput(folderInput.value);
        if (val) inspectFolder(val);
      }, 100);
    });

    const dz = document.getElementById('dropzone');
    dz.addEventListener('dragover', (e) => { e.preventDefault(); dz.classList.add('dragover'); });
    dz.addEventListener('dragleave', () => dz.classList.remove('dragover'));
    dz.addEventListener('drop', (e) => {
      e.preventDefault();
      dz.classList.remove('dragover');
      const txt = cleanPathInput(e.dataTransfer.getData('text/plain') || '');
      if (txt && !txt.startsWith('http')) inspectFolder(txt);
      else showAlert(t('step1.dropBrowserNote'));
    });

    document.getElementById('btn-step1-back').onclick = () => showScreen('explorer');
    document.getElementById('btn-step1-next').onclick = () => {
      if (!step1Valid) {
        showAlert('Primero elegí y analizá una carpeta con archivos.');
        return;
      }
      goToStep(2);
    };

    // Paso 2: Estilo y vista previa
    document.getElementById('btn-toggle-all-templates').onclick = () => {
      showAllTemplates = !showAllTemplates;
      renderTemplates();
    };
    document.getElementById('site-title-input').addEventListener('input', () => {
      invalidateFromStep2();
      updateMiniPreview();
    });
    document.getElementById('site-desc-input').addEventListener('input', invalidateFromStep2);
    document.querySelectorAll('input[name="site-theme"]').forEach((r) => {
      r.addEventListener('change', invalidateFromStep2);
    });

    document.getElementById('btn-update-diff').onclick = () => runScaffold('update-preview');
    document.getElementById('btn-replace-site').onclick = async () => {
      const ok = await openModal({
        title: '¿Reemplazar el sitio actual?',
        html: '<p>Se guardará una copia de respaldo automática antes de volver a generar <code>site/</code>.</p>',
        confirmLabel: 'Sí, reemplazar',
        cancelLabel: 'Cancelar',
        variant: 'blue'
      });
      if (ok && await runScaffold('force')) {
        showToast('Sitio regenerado con respaldo');
        await startLivePreview(false);
      }
    };

    document.getElementById('btn-preview-large').onclick = async () => {
      const btn = document.getElementById('btn-preview-large');
      btn.disabled = true;
      btn.textContent = 'Abriendo vista previa...';
      try {
        if (await ensureScaffolded()) {
          await startLivePreview(true);
        }
      } finally {
        btn.disabled = false;
        btn.textContent = t('step2.previewLargeBtn', 'Ver en grande');
      }
    };

    const btnStep2Cust = document.getElementById('btn-step2-customize');
    if (btnStep2Cust && window.C2SEditor) {
      btnStep2Cust.onclick = async () => {
        btnStep2Cust.disabled = true;
        btnStep2Cust.textContent = 'Abriendo editor...';
        try {
          if (await ensureScaffolded()) {
            await window.C2SEditor.open({
              folder: currentFolder,
              template: selectedTemplate,
              title: document.getElementById('site-title-input').value.trim(),
              description: document.getElementById('site-desc-input').value.trim(),
              theme: getSelectedSiteTheme(),
              maxFileSize: currentMaxFileSize
            });
          }
        } finally {
          btnStep2Cust.disabled = false;
          btnStep2Cust.textContent = 'Personalizar página';
        }
      };
    }

    document.getElementById('btn-step2-back').onclick = () => goToStep(1);
    document.getElementById('btn-step2-next').onclick = async () => {
      const btn = document.getElementById('btn-step2-next');
      btn.disabled = true;
      btn.textContent = 'Preparando...';
      try {
        if (await ensureScaffolded()) {
          if (goToStep(3)) {
            await preparePublish();
          }
        }
      } finally {
        btn.disabled = false;
        btn.textContent = t('step2.nextBtn', 'Siguiente: revisar ›');
      }
    };

    // Paso 3: Revisar
    document.querySelectorAll('.mode-box').forEach((b) => {
      b.onclick = () => {
        const nextMode = b.getAttribute('data-mode');
        if (nextMode === currentMode) return;
        currentMode = nextMode;
        document.querySelectorAll('.mode-box').forEach((x) => {
          const sel = x === b;
          x.classList.toggle('selected', sel);
          x.setAttribute('aria-checked', String(sel));
        });
        syncStep3ModePanels();
        preparedReleaseId = '';
        step3Valid = false;
        syncStepper();
        updatePublishButtonState();
        preparePublish();
      };
    });
    const connectStep3Btn = document.getElementById('btn-step3-connect-provider');
    if (connectStep3Btn) {
      connectStep3Btn.onclick = async () => {
        await openProviderConnectModal(currentMode);
        if (step1Valid) await preparePublish();
      };
    }
    const pwChk = document.getElementById('pw-enable-check');
    if (pwChk) {
      pwChk.onchange = () => {
        const wrap = document.getElementById('pw-input-wrap');
        if (wrap) wrap.classList.toggle('hidden', !pwChk.checked);
        if (!pwChk.checked) {
          const inp = document.getElementById('publish-password-input');
          if (inp) inp.value = '';
        }
        updatePublishButtonState();
      };
    }
    const pwInp = document.getElementById('publish-password-input');
    if (pwInp) pwInp.oninput = updatePublishButtonState;
    const swChk = document.getElementById('provider-switch-check');
    if (swChk) swChk.onchange = updatePublishButtonState;
    document.getElementById('confirm-publish-check').onchange = updatePublishButtonState;
    document.getElementById('sqlite-confirm-check').onchange = updatePublishButtonState;
    document.getElementById('btn-step3-back').onclick = () => goToStep(2);
    document.getElementById('btn-recheck').onclick = preparePublish;
    document.getElementById('btn-confirm-publish').onclick = () => confirmPublish(false);

    // Paso 4: ¡Listo!
    document.getElementById('btn-copy-published').onclick = () =>
      lastPublishedUrl && navigator.clipboard.writeText(lastPublishedUrl).then(() => showToast(t('common.copied')));
    document.getElementById('btn-open-published').onclick = () =>
      lastPublishedUrl && api('POST', '/api/open-url', { url: lastPublishedUrl }, 10000);
    document.getElementById('btn-share-whatsapp').onclick = () =>
      lastPublishedUrl && api('POST', '/api/open-url', { url: 'https://wa.me/?text=' + encodeURIComponent('Mirá el sitio que publiqué: ' + lastPublishedUrl) }, 10000);
    document.getElementById('btn-share-email').onclick = () =>
      lastPublishedUrl && api('POST', '/api/open-url', { url: 'mailto:?subject=' + encodeURIComponent('Te comparto mi sitio') + '&body=' + encodeURIComponent(lastPublishedUrl) }, 10000);
    document.getElementById('btn-howto-named').onclick = () => openAdvancedTool('connections');
    document.getElementById('btn-goto-sites').onclick = () => showScreen('sites');
    document.getElementById('btn-publish-another').onclick = resetWizardToEmpty;

    // Mis sitios y Demonio local
    document.getElementById('btn-sites-refresh').onclick = () => { loadSites(); loadDaemonStatus(); };
    // Al volver a enfocar la ventana estando en "Mis sitios", refrescar automáticamente
    // para detectar archivos recién agregados a tus carpetas.
    let lastFocusRefresh = 0;
    window.addEventListener('focus', () => {
      const sitesView = document.getElementById('view-sites');
      if (!sitesView || sitesView.classList.contains('hidden')) return;
      const now = Date.now();
      if (now - lastFocusRefresh > 2000) {
        lastFocusRefresh = now;
        loadSites();
      }
    });
    const daemonBtn = document.getElementById('daemon-toggle-btn');
    if (daemonBtn) daemonBtn.onclick = toggleDaemon;
    const engineBadge = document.getElementById('home-engine-badge');
    if (engineBadge) {
      const handleBadgeActivate = async () => {
        if (!daemonRunning) {
          engineBadge.textContent = '● Encendiendo motor…';
          const res = await api('POST', '/api/daemon/start', {}, 20000);
          if (res.ok && res.data && res.data.running) {
            syncDaemonUI(true, res.data.version || appVersion);
            showAlert('');
            showToast('Motor local activo en 127.0.0.1');
            loadSites();
            return;
          }
          syncDaemonUI(false, '');
        }
        showScreen('settings');
      };
      engineBadge.onclick = handleBadgeActivate;
      engineBadge.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); handleBadgeActivate(); }
      });
    }
    document.getElementById('btn-sites-add').onclick = () => {
      resetWizardToEmpty();
      showScreen('wizard');
      loadDoctor();
    };
    document.getElementById('autostart-toggle').onchange = async (e) => {
      const enabled = e.target.checked;
      const res = await api('POST', '/api/autostart', { enabled: enabled }, 15000);
      if (!res.ok || res.data.error) {
        e.target.checked = !enabled;
        showAlert(extractErrMsg(res.data, 'No se pudo cambiar el arranque automático.'));
      } else {
        document.getElementById('autostart-status-heading').textContent = 'Arranque automático: ' + (enabled ? 'prendido' : 'apagado');
        showToast(enabled ? 'Arranque automático prendido' : 'Arranque automático apagado');
      }
    };
    document.querySelectorAll('[data-tool]').forEach((b) => {
      b.onclick = () => openAdvancedTool(b.getAttribute('data-tool'));
    });
  }

  async function init() {
    startHeartbeat();
    i18n = await fetch('/i18n/es.json').then((r) => r.json()).catch(() => ({}));
    applyI18n();
    if (window.P2SIcons) window.P2SIcons.hydrate(document);
    if (window.C2SEditor) {
      window.C2SEditor.init({
        api: api,
        esc: esc,
        formatBytes: formatBytes,
        showToast: showToast,
        showAlert: showAlert,
        openModal: openModal,
        onSaved: (cfg) => {
          if (cfg && cfg.texts && currentFolder) {
            if (cfg.texts.title) document.getElementById('site-title-input').value = cfg.texts.title;
            if (cfg.texts.subtitle !== undefined) document.getElementById('site-desc-input').value = cfg.texts.subtitle;
            generatedSignature = getDesignSignature();
            step2Valid = true;
            updateMiniPreview();
            syncStepper();
          }
          loadSites();
        },
        onExit: () => {
          const sitesView = document.getElementById('view-sites');
          if (sitesView && !sitesView.classList.contains('hidden')) loadSites();
        }
      });
    }
    bindEvents();
    showScreen('explorer');

    const openSessionId = new URLSearchParams(window.location.search).get('open');
    if (openSessionId && window.FischglasExplorer && typeof window.FischglasExplorer.openStandaloneSession === 'function') {
      // Abrir el pop-up visor en pantalla completa de inmediato, sin esperar diagnósticos de fondo.
      window.FischglasExplorer.openStandaloneSession(openSessionId);
    }

    const [tRes] = await Promise.all([api('GET', '/api/templates'), loadBootstrap()]);
    templates = (tRes.data && tRes.data.templates) || [];
    renderTemplates();
    updateMiniPreview();
    loadDoctor();
    loadSites();
    loadDaemonStatus();
    loadProvidersAndCapabilities();

    if (!openSessionId && new URLSearchParams(window.location.search).get('guide') === '1') {
      openModal({
        title: 'Guía rápida en 3 pasos',
        html:
          '<div class="stack-sm">' +
            '<div class="prep-row"><span class="num-orb green">1</span><div class="prep-row-body"><strong>Elegís una carpeta</strong> de tu compu con fotos, música, documentos o tu web.</div></div>' +
            '<div class="prep-row"><span class="num-orb green">2</span><div class="prep-row-body"><strong>Elegís cómo se ve</strong> y mirás la vista previa antes de publicar.</div></div>' +
            '<div class="prep-row"><span class="num-orb green">3</span><div class="prep-row-body"><strong>Confirmás y recibís tu enlace</strong> para compartir por WhatsApp o correo.</div></div>' +
          '</div>',
        confirmLabel: 'Empezar ahora',
        cancelLabel: 'Cerrar',
        variant: 'green'
      }).then((go) => { if (go) { showScreen('wizard'); goToStep(1); loadDoctor(); } });
    }
  }

  init();
})();
