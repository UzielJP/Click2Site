(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const romList = document.getElementById('rom-list');
  const screen = document.getElementById('emu-screen');
  const ctx = screen.getContext('2d');
  const coreStatus = document.getElementById('core-status');
  const saveStatus = document.getElementById('save-status');
  const saveBtn = document.getElementById('btn-save-slot');
  const loadBtn = document.getElementById('btn-load-slot');
  const crtChk = document.getElementById('chk-crt');
  const screenWrap = document.getElementById('screen-crt');

  if (crtChk && screenWrap) {
    crtChk.addEventListener('change', () => {
      screenWrap.classList.toggle('crt', crtChk.checked);
    });
  }

  let currentRom = null;
  let currentBytes = null;
  let activeRuntime = null;
  const pressedKeys = new Set();

  function storageKey(rom) {
    return 'p2s-retro-save:' + (rom ? rom.entry : 'none');
  }

  function drawStandbyScreen(rom, msg) {
    ctx.fillStyle = '#98bd0e';
    ctx.fillRect(0, 0, screen.width, screen.height);
    ctx.fillStyle = '#315416';
    ctx.fillRect(0, screen.height - 34, screen.width, 34);
    ctx.fillStyle = '#1b3a0d';
    ctx.fillRect(28, screen.height - 74, 28, 40);
    ctx.fillRect(156, 26, 56, 12);
    ctx.fillStyle = '#142c08';
    ctx.font = 'bold 14px monospace';
    ctx.fillText((rom && rom.extra && rom.extra.system) || 'CONSOLA RETRO', 14, 40);
    ctx.font = 'bold 12px monospace';
    ctx.fillText((rom && rom.name) || 'Sin ROM seleccionada', 14, 66);
    ctx.font = '11px monospace';
    ctx.fillText(msg.slice(0, 34), 14, 102);
    if (msg.length > 34) ctx.fillText(msg.slice(34, 68), 14, 120);
  }

  async function selectRom(rom) {
    currentRom = rom;
    romList.querySelectorAll('.rom-btn').forEach((b) => b.classList.toggle('active', b.dataset.entry === rom.entry));
    const resp = await fetch(rom.entry);
    currentBytes = new Uint8Array(await resp.arrayBuffer());
    const sys = (rom.extra && rom.extra.system) || 'ROM';

    // Si existe un núcleo opcional verificado instalado localmente (PL-13), lo inicia.
    if (window.P2SRetroCore && typeof window.P2SRetroCore.start === 'function') {
      activeRuntime = await window.P2SRetroCore.start({ canvas: screen, system: sys, rom: currentBytes });
      coreStatus.textContent = 'Ejecutando ' + rom.name + ' (' + sys + ', ' + currentBytes.byteLength + ' bytes).';
    } else {
      activeRuntime = null;
      drawStandbyScreen(rom, 'ROM cargada (' + currentBytes.byteLength + ' B). Instala el paquete opcional.');
      coreStatus.textContent = 'ROM lista (' + sys + ', ' + currentBytes.byteLength + ' bytes). Según la política PL-13, los núcleos emuladores con licencia GPL/MPL se instalan como paquete opcional verificado con SHA-256 (nunca desde CDN).';
    }
    const existing = localStorage.getItem(storageKey(rom));
    saveStatus.textContent = existing ? 'Hay una partida guardada en este navegador.' : 'Sin partida guardada todavía.';
  }

  saveBtn.onclick = () => {
    if (!currentRom) return;
    const payload = (activeRuntime && activeRuntime.saveState)
      ? activeRuntime.saveState()
      : JSON.stringify({ rom: currentRom.entry, savedAt: new Date().toISOString() });
    localStorage.setItem(storageKey(currentRom), String(payload));
    saveStatus.textContent = 'Partida guardada localmente en este navegador.';
  };

  loadBtn.onclick = () => {
    if (!currentRom) return;
    const saved = localStorage.getItem(storageKey(currentRom));
    if (!saved) { saveStatus.textContent = 'No hay partida guardada para esta ROM.'; return; }
    if (activeRuntime && activeRuntime.loadState) activeRuntime.loadState(saved);
    saveStatus.textContent = 'Partida cargada desde el navegador.';
  };

  function setInput(code, down) {
    if (down) pressedKeys.add(code); else pressedKeys.delete(code);
    if (activeRuntime && activeRuntime.setKey) activeRuntime.setKey(code, down);
  }

  window.addEventListener('keydown', (e) => setInput(e.code, true));
  window.addEventListener('keyup', (e) => setInput(e.code, false));
  document.querySelectorAll('.pad-btn').forEach((btn) => {
    const code = btn.getAttribute('data-key');
    btn.addEventListener('pointerdown', (e) => { e.preventDefault(); btn.classList.add('pressed'); setInput(code, true); });
    btn.addEventListener('pointerup', () => { btn.classList.remove('pressed'); setInput(code, false); });
    btn.addEventListener('pointercancel', () => { btn.classList.remove('pressed'); setInput(code, false); });
  });

  window.P2S.initTheme();
  window.P2S.loadContent().then((content) => {
    titleEl.textContent = content.title || 'Consola Retro';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;
    const roms = (content.items || []).filter((it) => it.entry);
    roms.forEach((rom) => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'rom-btn';
      btn.dataset.entry = rom.entry;
      btn.textContent = rom.name + ' (' + ((rom.extra && rom.extra.system) || 'ROM') + ')';
      btn.onclick = () => selectRom(rom);
      romList.appendChild(btn);
    });
    if (roms.length > 0) selectRom(roms[0]);
  });
})();
