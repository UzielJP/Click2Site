'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const packsUI = require('./packs-ui.js');
const { SuisoSendTo } = require('./tools-suite.js');

// DOM mínimo en memoria para probar Centro de Packs, toggle, filtros, suites y teardown.
class FakeNode {
  constructor(tag, ownerDocument) {
    this.tagName = String(tag || '').toUpperCase();
    this.ownerDocument = ownerDocument;
    this.attrs = {};
    this.style = {};
    this.childNodes = [];
    this.parentNode = null;
    this.className = '';
    this._textContent = '';
    this.value = '';
    this.disabled = false;
    this.checked = false;
    this.onclick = null;
    this.onchange = null;
    this.oninput = null;
  }
  get firstChild() {
    return this.childNodes[0] || null;
  }
  get textContent() {
    if (this.childNodes.length === 0) return this._textContent;
    return this._textContent + this.childNodes.map((c) => c.textContent).join('');
  }
  set textContent(v) {
    this._textContent = String(v == null ? '' : v);
    this.childNodes = [];
  }
  appendChild(child) {
    child.parentNode = this;
    this.childNodes.push(child);
    return child;
  }
  removeChild(child) {
    const idx = this.childNodes.indexOf(child);
    if (idx >= 0) {
      this.childNodes.splice(idx, 1);
      child.parentNode = null;
    }
    return child;
  }
  setAttribute(k, v) {
    this.attrs[k] = String(v);
    if (k === 'value') this.value = String(v);
  }
  getAttribute(k) {
    return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null;
  }
  findAll(predicate, acc) {
    const out = acc || [];
    if (predicate(this)) out.push(this);
    for (const c of this.childNodes) {
      if (c && typeof c.findAll === 'function') c.findAll(predicate, out);
    }
    return out;
  }
}

function createFakeDoc() {
  const doc = {
    head: null,
    body: null,
    createElement(tag) {
      return new FakeNode(tag, doc);
    },
    createTextNode(text) {
      const n = new FakeNode('#text', doc);
      n._textContent = String(text == null ? '' : text);
      return n;
    },
    getElementById(id) {
      return doc.body ? (doc.body.findAll((n) => n.getAttribute('id') === id)[0] || null) : null;
    }
  };
  doc.head = new FakeNode('head', doc);
  doc.body = new FakeNode('body', doc);
  return doc;
}

// Implementación mínima fiel a Yjs CRDT en memoria para verificar roundtrip binario en Node sin deps externas.
function createFakeYjsModule() {
  class FakeYText {
    constructor(doc) {
      this._doc = doc;
      this._str = '';
      this._obs = new Set();
    }
    toString() { return this._str; }
    insert(idx, txt) {
      this._str = this._str.slice(0, idx) + txt + this._str.slice(idx);
      this._doc._emitLocal();
      this._obs.forEach((fn) => fn());
    }
    delete(idx, len) {
      this._str = this._str.slice(0, idx) + this._str.slice(idx + len);
      this._doc._emitLocal();
      this._obs.forEach((fn) => fn());
    }
    observe(fn) { this._obs.add(fn); }
  }
  class FakeYArray {
    constructor(doc) {
      this._doc = doc;
      this._items = [];
      this._obs = new Set();
    }
    get length() { return this._items.length; }
    toArray() { return this._items.slice(); }
    push(items) {
      this._items.push(...items);
      this._doc._emitLocal();
      this._obs.forEach((fn) => fn());
    }
    insert(idx, items) {
      this._items.splice(idx, 0, ...items);
      this._doc._emitLocal();
      this._obs.forEach((fn) => fn());
    }
    delete(idx, len) {
      this._items.splice(idx, len);
      this._doc._emitLocal();
      this._obs.forEach((fn) => fn());
    }
    observe(fn) { this._obs.add(fn); }
  }
  class FakeDoc {
    constructor() {
      this._texts = new Map();
      this._arrays = new Map();
      this._listeners = new Set();
      this._inTransact = false;
      this._txOrigin = null;
      this._dirty = false;
      this.destroyed = false;
    }
    getText(name) {
      if (!this._texts.has(name)) this._texts.set(name, new FakeYText(this));
      return this._texts.get(name);
    }
    getArray(name) {
      if (!this._arrays.has(name)) this._arrays.set(name, new FakeYArray(this));
      return this._arrays.get(name);
    }
    on(ev, fn) { if (ev === 'update') this._listeners.add(fn); }
    off(ev, fn) { if (ev === 'update') this._listeners.delete(fn); }
    _emitLocal() {
      if (this._inTransact) { this._dirty = true; return; }
      const bytes = encodeStateAsUpdate(this);
      this._listeners.forEach((fn) => fn(bytes, 'local'));
    }
    transact(fn, origin) {
      this._inTransact = true;
      this._txOrigin = origin || 'local';
      this._dirty = false;
      try { fn(); } finally { this._inTransact = false; }
      if (this._dirty) {
        const bytes = encodeStateAsUpdate(this);
        this._listeners.forEach((l) => l(bytes, this._txOrigin));
      }
    }
    destroy() { this.destroyed = true; this._listeners.clear(); }
  }
  function encodeStateAsUpdate(doc) {
    const snap = {
      markdown: doc.getText('markdown').toString(),
      kanban: doc.getArray('kanban').toArray(),
      strokes: doc.getArray('strokes').toArray()
    };
    return new TextEncoder().encode(JSON.stringify(snap));
  }
  function applyUpdate(doc, bytes, origin) {
    const snap = JSON.parse(new TextDecoder().decode(bytes));
    const t = doc.getText('markdown');
    t._str = String(snap.markdown || '');
    const k = doc.getArray('kanban');
    k._items = Array.isArray(snap.kanban) ? snap.kanban.slice() : [];
    const s = doc.getArray('strokes');
    s._items = Array.isArray(snap.strokes) ? snap.strokes.slice() : [];
    doc._listeners.forEach((fn) => fn(bytes, origin || 'remote'));
    t._obs.forEach((fn) => fn());
    k._obs.forEach((fn) => fn());
    s._obs.forEach((fn) => fn());
  }
  return { Doc: FakeDoc, encodeStateAsUpdate, applyUpdate };
}

test('OFFICIAL_PACKS expone los 8 paquetes de fábrica desactivados por defecto, con UX meta y cero CDN', () => {
  const list = packsUI.OFFICIAL_PACKS;
  assert.equal(list.length, 8);
  assert.deepEqual(
    list.map((p) => p.id),
    ['ocr-studio', 'media-studio', 'audio-studio', 'code-studio', 'web-studio', 'diagram-studio', 'collab-yjs', 'office-wasm']
  );

  for (const p of list) {
    assert.equal(p.bundled, true, p.id + ' viene incluido de fábrica');
    assert.equal(p.enabled, false, p.id + ' arranca desactivado (0 MB RAM)');
    assert.ok(p.pinnedVersion && /^\d+\.\d+\.\d+/.test(p.pinnedVersion), p.id);
    assert.ok(p.license && !/agpl/i.test(p.license), p.id + ' no debe usar AGPL');
    assert.ok(p.estimatedSizeMb > 0 && p.maxAndroidRamMb > 0, p.id);
    assert.ok(!p.entryFile.includes('://'), 'cero CDN en entryFile de ' + p.id);
    assert.ok(packsUI.PACK_UX_META[p.id] && packsUI.PACK_UX_META[p.id].whenToUse, 'falta whenToUse para ' + p.id);
    assert.ok(packsUI.PACK_UX_META[p.id].steps, 'falta steps para ' + p.id);
  }

  assert.equal(list.find((p) => p.id === 'audio-studio').entryFile, 'wavesurfer.min.js');
  assert.equal(list.find((p) => p.id === 'code-studio').entryFile, 'codemirror.bundle.js');
  assert.equal(list.find((p) => p.id === 'diagram-studio').entryFile, 'mermaid.min.js');
  assert.equal(list.find((p) => p.id === 'collab-yjs').entryFile, 'yjs.bundle.js');
  assert.equal(list.find((p) => p.id === 'office-wasm').entryFile, 'host.html');
});

test('createPacksClient soporta togglePack (PC y Android), packFileUrl con ?t= y valida rutas seguras', async () => {
  const calls = [];
  const fakeFetch = async (url, init) => {
    calls.push({ url, init });
    return {
      ok: true,
      status: 200,
      headers: { get: () => 'application/json' },
      json: async () => ({ ok: true, pack: { id: 'ocr-studio', installed: true, enabled: true }, packs: [] })
    };
  };

  // Android / motor loopback
  const mobileClient = packsUI.createPacksClient({
    baseURL: 'http://127.0.0.1:43210',
    token: 'tok-mobile',
    fetch: fakeFetch
  });
  await mobileClient.togglePack('ocr-studio', true);
  assert.equal(calls[0].url, 'http://127.0.0.1:43210/packs/toggle');
  assert.equal(calls[0].init.headers['X-Suiso-Token'], 'tok-mobile');
  assert.deepEqual(JSON.parse(calls[0].init.body), { id: 'ocr-studio', enabled: true });
  assert.equal(
    mobileClient.packFileUrl('office-wasm', 'host.html'),
    'http://127.0.0.1:43210/packs/serve/office-wasm/host.html?t=tok-mobile'
  );

  // PC escritorio (/api/packs/toggle y /packs-serve/<id>/<file>?t=<uiToken>)
  const pcCalls = [];
  const pcClient = packsUI.createPacksClient({
    baseURL: '',
    token: 'ui-tok-pc',
    fetch: async (url, init) => {
      pcCalls.push({ url, init });
      return { ok: true, status: 200, headers: { get: () => 'application/json' }, json: async () => ({ ok: true, packs: [] }) };
    }
  });
  await pcClient.togglePack('code-studio', false);
  assert.equal(pcCalls[0].url, '/api/packs/toggle');
  assert.equal(pcCalls[0].init.headers['X-UI-Token'], 'ui-tok-pc');
  assert.deepEqual(JSON.parse(pcCalls[0].init.body), { id: 'code-studio', enabled: false });
  assert.equal(pcClient.packFileUrl('ocr-studio', 'tesseract.min.js'), '/packs-serve/ocr-studio/tesseract.min.js?t=ui-tok-pc');

  // Seguridad: rutas peligrosas y confirm:true obligatorio en installPack
  await assert.rejects(() => mobileClient.installPack('ocr-studio', 'http://127.0.0.1/idx.json', false), /confirm/i);
  assert.throws(() => mobileClient.packFileUrl('media-studio', '../manifest.json'), /inválida/);
  assert.throws(() => mobileClient.packFileUrl('media-studio', 'https://cdn.evil/x.js'), /inválida/);
  assert.throws(() => mobileClient.packFileUrl('../evil', 'a.js'), /ID de paquete inválido/);
});

test('renderPackCenter muestra estado desactivado por defecto (0 MB RAM), filtros, toggle Habilitar/Deshabilitar y 1-clic Abrir', async () => {
  const doc = createFakeDoc();
  const container = doc.createElement('div');
  const calls = [];
  let openedSuiteId = '';

  const livePacks = packsUI.OFFICIAL_PACKS.map((p) => Object.assign({}, p, {
    installed: true,
    verified: true,
    bundled: true,
    enabled: p.id === 'media-studio',
    installedVersion: p.pinnedVersion,
    previousVersion: p.id === 'media-studio' ? '0.12.9' : '',
    canRollback: p.id === 'media-studio'
  }));

  const mockClient = {
    fetchCatalog: async () => ({ packs: livePacks, ffmpeg: { available: false } }),
    togglePack: async (id, enabled) => {
      calls.push({ op: 'toggle', id, enabled });
      const target = livePacks.find((p) => p.id === id);
      if (target) target.enabled = enabled;
      return { ok: true, pack: target, packs: livePacks };
    },
    rollbackPack: async (id) => {
      calls.push({ op: 'rollback', id });
      return { ok: true, manifest: { id, version: '0.12.9' }, packs: livePacks };
    },
    uninstallPack: async (id) => {
      calls.push({ op: 'uninstall', id });
      return { ok: true, packs: livePacks };
    },
    installPack: async (id, idx, confirm) => {
      calls.push({ op: 'install', id, idx, confirm });
      return { ok: true, manifest: { id, version: '5.1.1' }, packs: livePacks };
    },
    importZip: async () => ({ ok: true, packs: livePacks }),
    packBaseUrl: (id) => '/packs-serve/' + id + '/',
    packFileUrl: (id, rel) => '/packs-serve/' + id + '/' + rel + '?t=tok'
  };

  await packsUI.renderPackCenter(container, {
    document: doc,
    client: mockClient,
    confirm: async () => true,
    onOpenSuite: (id) => { openedSuiteId = id; },
    env: { hasWebAssembly: true, hasSharedArrayBuffer: true, crossOriginIsolated: true }
  });

  // Contador inicial: 1 de 8 activos + guía "Cuándo usarlo" en las 8 tarjetas
  const counter = container.findAll((n) => n.getAttribute('data-packs-counter') === '1')[0];
  assert.match(counter.textContent, /1 de 8 activos/);
  const whenBlocks = container.findAll((n) => n.getAttribute('data-pack-when') !== null);
  assert.equal(whenBlocks.length, 8);

  // Badges de estado: desactivado (0 MB RAM) vs activo (~X MB RAM)
  const ocrStatus = container.findAll((n) => n.getAttribute('data-pack-status') === 'ocr-studio')[0];
  assert.equal(ocrStatus.textContent, 'Incluido · Desactivado (0 MB RAM)');
  const mediaStatus = container.findAll((n) => n.getAttribute('data-pack-status') === 'media-studio')[0];
  assert.match(mediaStatus.textContent, /^Activo \(~\d+ MB RAM\)$/);

  // Filtro "Activos" muestra solo 1 tarjeta, "Apagados" muestra 7, "Todos" vuelve a 8
  const filterEnabled = container.findAll((n) => n.getAttribute('data-pack-filter') === 'enabled')[0];
  filterEnabled.onclick();
  assert.equal(container.findAll((n) => n.getAttribute('data-pack-id') !== null).length, 1);

  const filterDisabled = container.findAll((n) => n.getAttribute('data-pack-filter') === 'disabled')[0];
  filterDisabled.onclick();
  assert.equal(container.findAll((n) => n.getAttribute('data-pack-id') !== null).length, 7);

  const filterAll = container.findAll((n) => n.getAttribute('data-pack-filter') === 'all')[0];
  filterAll.onclick();
  assert.equal(container.findAll((n) => n.getAttribute('data-pack-id') !== null).length, 8);

  // Botón Habilitar en ocr-studio llama POST /packs/toggle {enabled:true}
  const ocrCard = container.findAll((n) => n.getAttribute('data-pack-id') === 'ocr-studio')[0];
  const ocrToggle = ocrCard.findAll((n) => n.getAttribute('data-action') === 'toggle')[0];
  assert.equal(ocrToggle.textContent, 'Habilitar');
  await ocrToggle.onclick();
  assert.deepEqual(calls[0], { op: 'toggle', id: 'ocr-studio', enabled: true });

  // Botón Abrir en audio-studio (desactivado) pide confirmación -> habilita -> abre en 1 clic
  const audioCard = container.findAll((n) => n.getAttribute('data-pack-id') === 'audio-studio')[0];
  const audioOpen = audioCard.findAll((n) => n.getAttribute('data-action') === 'open')[0];
  await audioOpen.onclick();
  assert.deepEqual(calls[1], { op: 'toggle', id: 'audio-studio', enabled: true });
  assert.equal(openedSuiteId, 'audio-studio');

  // Opciones avanzadas plegables existen con Rollback
  const adv = container.findAll((n) => n.getAttribute('data-packs-advanced') === '1')[0];
  assert.ok(adv, 'debe existir <details> de opciones avanzadas');
  const rbBtn = adv.findAll((n) => n.getAttribute('data-action') === 'rollback' && n.getAttribute('data-pack-target') === 'media-studio')[0];
  assert.equal(rbBtn.disabled, false);
  await rbBtn.onclick();
  assert.equal(calls[2].op, 'rollback');
});

test('openSuite ofrece 1-clic "Habilitar y abrir" si está desactivado, monta las 8 suites y hace teardown al deshabilitar', async () => {
  const doc = createFakeDoc();
  const container = doc.createElement('div');
  let toggledId = '';
  let toggledVal = null;
  let cmDestroyed = false;

  const mockClient = {
    togglePack: async (id, enabled) => {
      toggledId = id;
      toggledVal = enabled;
      const spec = packsUI.OFFICIAL_PACKS.find((p) => p.id === id);
      return { ok: true, pack: Object.assign({}, spec, { installed: true, verified: true, enabled: enabled }) };
    },
    packBaseUrl: (id) => '/packs-serve/' + id + '/',
    packFileUrl: (id, rel) => '/packs-serve/' + id + '/' + rel + '?t=tok'
  };

  // 1. Pack incluido pero desactivado -> muestra tarjeta 1-clic "Habilitar ... y abrir"
  const ocrDisabled = Object.assign({}, packsUI.OFFICIAL_PACKS[0], { installed: true, verified: true, enabled: false });
  const resDisabled = await packsUI.openSuite('ocr-studio', container, {
    document: doc,
    client: mockClient,
    pack: ocrDisabled
  });
  assert.equal(resDisabled.mounted, false);
  assert.equal(resDisabled.reason, 'disabled');
  const btnEnableOpen = container.findAll((n) => n.getAttribute('data-action') === 'enable-and-open')[0];
  assert.ok(btnEnableOpen, 'debe existir botón 1-clic habilitar y abrir');
  assert.match(btnEnableOpen.textContent, /Habilitar.*MB RAM.*y abrir/i);

  // Clic en 1-clic "Habilitar y abrir" llama togglePack(true) y monta la suite real
  await btnEnableOpen.onclick();
  assert.equal(toggledId, 'ocr-studio');
  assert.equal(toggledVal, true);
  assert.ok(container.findAll((n) => n.getAttribute('data-suite-id') === 'ocr-studio').length === 1);
  assert.ok(container.findAll((n) => n.getAttribute('data-suite-howto') === 'ocr-studio').length === 1);

  // 2. Montaje de CodeMirror 6 con teardown verificado al llamar destroySuite('code-studio')
  const codeEnabled = Object.assign({}, packsUI.OFFICIAL_PACKS.find((p) => p.id === 'code-studio'), {
    installed: true,
    verified: true,
    enabled: true
  });
  const cmRes = await packsUI.openSuite('code-studio', container, {
    document: doc,
    client: mockClient,
    pack: codeEnabled,
    loadScript: async () => {},
    codeMirror: {
      createEditor: () => ({
        getValue: () => 'const ok = 1;',
        setValue: () => {},
        setLanguage: () => {},
        setTheme: () => {},
        destroy: () => { cmDestroyed = true; }
      })
    }
  });
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(cmRes.mounted, true);
  assert.equal(cmRes.getCode(), 'const ok = 1;');
  assert.equal(packsUI.destroySuite('code-studio'), 1);
  assert.equal(cmDestroyed, true, 'deshabilitar/destruir debe llamar editor.destroy()');

  // 3. Todas las 8 suites montan con su franja "Cómo usarlo" y entryUrl seguro cuando están habilitadas
  for (const spec of packsUI.OFFICIAL_PACKS) {
    const enabledPack = Object.assign({}, spec, { installed: true, verified: true, enabled: true, installedVersion: spec.pinnedVersion });
    const res = await packsUI.openSuite(spec.id, container, {
      document: doc,
      client: mockClient,
      pack: enabledPack,
      skipAutoStart: true,
      loadScript: async () => {},
      loadCSS: async () => {}
    });
    assert.equal(res.mounted, true, 'falló montaje de ' + spec.id);
    assert.equal(res.entryUrl, '/packs-serve/' + spec.id + '/' + spec.entryFile + '?t=tok');
    assert.ok(container.findAll((n) => n.getAttribute('data-suite-howto') === spec.id).length === 1, 'falta guía Cómo usarlo en ' + spec.id);
    res.destroy();
  }
});

test('encodeWavFromPCM y sliceAudioBufferToWav generan cabecera RIFF/WAVE PCM 16-bit válida', () => {
  const sr = 8000;
  const ch0 = new Float32Array(sr); // 1 segundo
  const ch1 = new Float32Array(sr);
  for (let i = 0; i < sr; i++) {
    ch0[i] = Math.sin((2 * Math.PI * 440 * i) / sr);
    ch1[i] = -ch0[i];
  }
  const fakeAudioBuf = {
    sampleRate: sr,
    length: sr,
    numberOfChannels: 2,
    getChannelData: (c) => (c === 0 ? ch0 : ch1)
  };
  const cut = packsUI.sliceAudioBufferToWav(fakeAudioBuf, 0.25, 0.75);
  assert.equal(cut.frames, 4000);
  assert.equal(cut.channels, 2);
  assert.equal(cut.sampleRate, 8000);
  assert.equal(cut.bytes.byteLength, 44 + 4000 * 2 * 2);

  const dv = new DataView(cut.bytes.buffer, cut.bytes.byteOffset, cut.bytes.byteLength);
  const ascii = (o, n) => String.fromCharCode(...cut.bytes.subarray(o, o + n));
  assert.equal(ascii(0, 4), 'RIFF');
  assert.equal(dv.getUint32(4, true), 36 + 4000 * 4);
  assert.equal(ascii(8, 4), 'WAVE');
  assert.equal(ascii(12, 4), 'fmt ');
  assert.equal(dv.getUint16(20, true), 1);    // PCM
  assert.equal(dv.getUint16(22, true), 2);    // Stereo
  assert.equal(dv.getUint32(24, true), 8000); // Sample rate
  assert.equal(dv.getUint16(34, true), 16);   // Bits per sample
  assert.equal(ascii(36, 4), 'data');
  assert.equal(dv.getUint32(40, true), 4000 * 4);

  assert.throws(() => packsUI.sliceAudioBufferToWav(fakeAudioBuf, 0.8, 0.2), /mayor al inicio/);
});

test('exportExcalidrawJSON, parseExcalidrawJSON y renderSketchElementsToSVG soportan roundtrip seguro', () => {
  const sample = [
    { id: 'r1', type: 'rectangle', x: 10, y: 20, width: 120, height: 80, strokeColor: '#1a7de0', backgroundColor: '#dff1ff' },
    { id: 'a1', type: 'arrow', x: 130, y: 60, width: 80, height: 0, points: [[0, 0], [80, 0]], strokeColor: '#103c64' },
    { id: 't1', type: 'text', x: 220, y: 50, text: '<script>alert(1)</script>', strokeColor: 'javascript:evil' }
  ];
  const exported = packsUI.exportExcalidrawJSON(sample);
  assert.equal(exported.type, 'excalidraw');
  assert.equal(exported.version, 2);
  assert.equal(exported.elements.length, 3);
  assert.equal(exported.elements[2].strokeColor, '#103c64', 'debe sanear colores inválidos');

  const parsed = packsUI.parseExcalidrawJSON(JSON.stringify(exported));
  assert.equal(parsed.elements.length, 3);
  assert.equal(parsed.elements[0].type, 'rectangle');
  assert.equal(parsed.elements[1].type, 'arrow');
  assert.equal(parsed.elements[2].text, '<script>alert(1)</script>');

  const svg = packsUI.renderSketchElementsToSVG(parsed.elements);
  assert.match(svg, /^<svg /);
  assert.ok(!svg.includes('<script>'), 'el texto en SVG debe ir escapado');
  assert.ok(svg.includes('&lt;script&gt;alert(1)&lt;/script&gt;'));
});

test('createYjsCollabSession sincroniza Markdown, Kanban y Pizarra en binario vía YjsRelayClient', async () => {
  const Y = createFakeYjsModule();
  const serverLog = [];
  let seqCounter = 0;

  const fakeFetch = async (url, init) => {
    if (init.method === 'POST') {
      const body = JSON.parse(init.body);
      seqCounter += 1;
      serverLog.push({ seq: seqCounter, data: body.update });
      return { ok: true, status: 200, json: async () => ({ ok: true, seq: seqCounter }) };
    }
    const since = Number(new URL('http://127.0.0.1' + url).searchParams.get('since') || 0);
    return {
      ok: true,
      status: 200,
      json: async () => ({ lastSeq: seqCounter, updates: serverLog.filter((u) => u.seq > since) })
    };
  };

  const relayA = new packsUI.YjsRelayClient({ docId: 'sala-42', token: 'tok', fetch: fakeFetch });
  const relayB = new packsUI.YjsRelayClient({ docId: 'sala-42', token: 'tok', fetch: fakeFetch });
  const sessA = packsUI.createYjsCollabSession(Y, relayA);
  const sessB = packsUI.createYjsCollabSession(Y, relayB);

  sessA.setMarkdown('# Acta de reunión\n- Punto 1');
  const card = sessA.addKanbanCard('Revisar packs', 'todo');
  sessA.moveKanbanCard(card.id, 'doing');
  sessA.addStroke({ color: '#1675d1', width: 4, points: [[10, 10], [50, 40]] });
  await sessA.flush();

  await relayB.pollOnce();
  const stB = sessB.getState();
  assert.equal(stB.markdown, '# Acta de reunión\n- Punto 1');
  assert.equal(stB.kanban.length, 1);
  assert.equal(stB.kanban[0].col, 'doing');
  assert.equal(stB.strokes.length, 1);

  sessA.destroy();
  sessB.destroy();
  assert.equal(sessA.ydoc.destroyed, true);
  assert.equal(sessB.ydoc.destroyed, true);
});

test('syncSendToTargets registra solo los packs habilitados en SuisoSendTo y los quita al deshabilitar', () => {
  const packs = packsUI.OFFICIAL_PACKS.map((p) => Object.assign({}, p, {
    installed: true,
    verified: true,
    enabled: p.id === 'ocr-studio' || p.id === 'code-studio'
  }));
  const registered = packsUI.syncSendToTargets(packs, { available: false }, SuisoSendTo);
  assert.deepEqual(registered, ['pack-ocr-studio', 'pack-code-studio']);

  const imgTargets = SuisoSendTo.listTargets({ name: 'factura.png', mime: 'image/png' }).map((t) => t.id);
  assert.ok(imgTargets.includes('pack-ocr-studio'));
  assert.ok(!imgTargets.includes('pack-audio-studio'));

  const jsTargets = SuisoSendTo.listTargets({ name: 'app.js', mime: 'text/javascript' }).map((t) => t.id);
  assert.ok(jsTargets.includes('pack-code-studio'));

  // Al deshabilitar todo, los targets desaparecen del bus
  const offPacks = packs.map((p) => Object.assign({}, p, { enabled: false }));
  const afterOff = packsUI.syncSendToTargets(offPacks, { available: false }, SuisoSendTo);
  assert.deepEqual(afterOff, []);
});

test('buildFFmpegRunPayload valida las 5 operaciones y bloquea sobrescritura o traversal', () => {
  const pTrim = packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'trim', inputRel: 'clip.mp4', startTime: '00:00:02', duration: '5' });
  assert.equal(pTrim.operation, 'trim');
  assert.throws(() => packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'trim', inputRel: 'clip.mp4', outputRel: 'clip.mp4', startTime: '1' }), /sobrescribir/);
  assert.throws(() => packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'trim', inputRel: '../secret.mp4', startTime: '1' }), /inválida/);
  assert.throws(() => packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'rm-rf', inputRel: 'clip.mp4' }), /inválida/);
});

test('packs-ui.js no usa innerHTML ni URLs de CDN externas', () => {
  const src = fs.readFileSync(path.join(__dirname, 'packs-ui.js'), 'utf8');
  assert.ok(!/\binnerHTML\b/.test(src), 'prohibido innerHTML en packs-ui.js');
  assert.ok(!/https?:\/\/(cdn\.|unpkg\.com|jsdelivr\.net|cdnjs\.|fonts\.googleapis)/i.test(src), 'prohibido CDN en packs-ui.js');
});
