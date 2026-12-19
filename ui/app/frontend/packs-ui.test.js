'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const packsUI = require('./packs-ui.js');

// DOM mínimo en memoria para probar renderPackCenter y openSuite sin dependencias externas.
class FakeNode {
  constructor(tag, ownerDocument) {
    this.tagName = String(tag || '').toUpperCase();
    this.ownerDocument = ownerDocument;
    this.attrs = {};
    this.style = {};
    this.childNodes = [];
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
    this.childNodes.push(child);
    return child;
  }
  removeChild(child) {
    const idx = this.childNodes.indexOf(child);
    if (idx >= 0) this.childNodes.splice(idx, 1);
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
    createElement(tag) {
      return new FakeNode(tag, doc);
    },
    createTextNode(text) {
      const n = new FakeNode('#text', doc);
      n._textContent = String(text == null ? '' : text);
      return n;
    }
  };
  return doc;
}

test('OFFICIAL_PACKS expone los 8 paquetes pesados con versiones fijas, licencias seguras y cero CDN', () => {
  const list = packsUI.OFFICIAL_PACKS;
  assert.equal(list.length, 8);
  assert.deepEqual(
    list.map((p) => p.id),
    ['ocr-studio', 'media-studio', 'audio-studio', 'code-studio', 'web-studio', 'diagram-studio', 'collab-yjs', 'office-wasm']
  );

  for (const p of list) {
    assert.ok(p.pinnedVersion && /^\d+\.\d+\.\d+/.test(p.pinnedVersion), p.id);
    assert.ok(p.license && !/agpl/i.test(p.license), p.id + ' no debe usar AGPL');
    assert.ok(p.estimatedSizeMb > 0 && p.maxAndroidRamMb > 0, p.id);
    assert.ok(!p.entryFile.includes('://'), 'cero CDN en entryFile de ' + p.id);
  }

  const media = list.find((p) => p.id === 'media-studio');
  assert.equal(media.needsCrossOriginIsolation, true);
  assert.equal(media.nativeBridge, 'ffmpeg');

  const office = list.find((p) => p.id === 'office-wasm');
  assert.equal(office.needsCrossOriginIsolation, true);
  assert.ok(office.estimatedSizeMb >= 65);
  assert.ok(office.warnings.some((w) => /70\s*MB/i.test(w) && /RAM/i.test(w)));
});

test('checkEnvironmentCompatibility detecta WASM, COOP/COEP, RAM móvil y puente nativo FFmpeg', () => {
  const office = packsUI.OFFICIAL_PACKS.find((p) => p.id === 'office-wasm');
  const phoneCompat = packsUI.checkEnvironmentCompatibility(office, {
    hasWebAssembly: true,
    crossOriginIsolated: false,
    hasSharedArrayBuffer: false,
    deviceMemoryGB: 4,
    isMobile: true
  });
  assert.equal(phoneCompat.compatible, true);
  assert.equal(phoneCompat.level, 'warn');
  assert.ok(phoneCompat.warnings.some((w) => /RAM/i.test(w)));
  assert.ok(phoneCompat.warnings.some((w) => /SharedArrayBuffer|COOP/i.test(w)));

  const noWasmCompat = packsUI.checkEnvironmentCompatibility(office, {
    hasWebAssembly: false
  });
  assert.equal(noWasmCompat.compatible, false);
  assert.equal(noWasmCompat.level, 'blocked');

  const media = packsUI.OFFICIAL_PACKS.find((p) => p.id === 'media-studio');
  const nativeHybrid = packsUI.checkEnvironmentCompatibility(media, {
    hasWebAssembly: false,
    ffmpeg: { available: true, version: 'ffmpeg version 7.0' }
  });
  assert.equal(nativeHybrid.compatible, true);
  assert.ok(nativeHybrid.notes.some((n) => /FFmpeg nativo detectado/i.test(n)));
});

test('createPacksClient exige confirm:true en installPack y valida rutas seguras en packFileUrl', async () => {
  const calls = [];
  const fakeFetch = async (url, init) => {
    calls.push({ url, init });
    return {
      ok: true,
      status: 200,
      headers: { get: () => 'application/json' },
      json: async () => ({ ok: true, packs: [] })
    };
  };

  const client = packsUI.createPacksClient({
    baseURL: 'http://127.0.0.1:43210',
    token: 'tok-test',
    fetch: fakeFetch
  });

  await assert.rejects(() => client.installPack('ocr-studio', 'http://127.0.0.1/idx.json', false), /confirm/i);
  assert.equal(calls.length, 0, 'no debe tocar la red sin confirm:true');

  await client.installPack('ocr-studio', 'http://127.0.0.1/idx.json', true);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, 'http://127.0.0.1:43210/packs/install');
  assert.equal(calls[0].init.headers['X-Suiso-Token'], 'tok-test');
  assert.deepEqual(JSON.parse(calls[0].init.body), {
    id: 'ocr-studio',
    indexUrl: 'http://127.0.0.1/idx.json',
    confirm: true
  });

  assert.equal(
    client.packFileUrl('media-studio', 'core/ffmpeg.wasm'),
    'http://127.0.0.1:43210/packs/serve/media-studio/core/ffmpeg.wasm'
  );
  assert.throws(() => client.packFileUrl('media-studio', '../manifest.json'), /inválida/);
  assert.throws(() => client.packFileUrl('media-studio', 'https://cdn.evil/x.js'), /inválida/);
  assert.throws(() => client.packFileUrl('../evil', 'a.js'), /ID de paquete inválido/);

  // En modo escritorio (baseURL vacío), enruta por el proxy local /api/packs/* con X-UI-Token.
  const pcCalls = [];
  const pcClient = packsUI.createPacksClient({
    baseURL: '',
    token: 'ui-tok-pc',
    fetch: async (url, init) => {
      pcCalls.push({ url, init });
      return { ok: true, status: 200, headers: { get: () => 'application/json' }, json: async () => ({ packs: [] }) };
    }
  });
  await pcClient.fetchCatalog();
  assert.equal(pcCalls[0].url, '/api/packs/catalog');
  assert.equal(pcCalls[0].init.headers['X-UI-Token'], 'ui-tok-pc');
  assert.equal(pcClient.packFileUrl('ocr-studio', 'tesseract.min.js'), '/api/packs/serve/ocr-studio/tesseract.min.js');
});

test('buildFFmpegRunPayload valida las 5 operaciones y bloquea sobrescritura o traversal', () => {
  const pTrim = packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'trim', inputRel: 'clip.mp4', startTime: '00:00:02', duration: '5' });
  assert.equal(pTrim.operation, 'trim');
  assert.equal(pTrim.startTime, '00:00:02');

  const pAudio = packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'extract-audio', inputRel: 'clip.mp4', audioFormat: 'ogg' });
  assert.equal(pAudio.audioFormat, 'ogg');

  const pGif = packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'gif', inputRel: 'clip.mp4', fps: 15, width: 320 });
  assert.equal(pGif.fps, 15);
  assert.equal(pGif.width, 320);

  const pComp = packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'compress', inputRel: 'clip.mp4', crf: 26, preset: 'fast' });
  assert.equal(pComp.crf, 26);

  const pConv = packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'convert', inputRel: 'clip.mp4', format: 'webm' });
  assert.equal(pConv.format, 'webm');

  assert.throws(() => packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'trim', inputRel: 'clip.mp4', outputRel: 'clip.mp4', startTime: '1' }), /sobrescribir/);
  assert.throws(() => packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'trim', inputRel: '../secret.mp4', startTime: '1' }), /inválida/);
  assert.throws(() => packsUI.buildFFmpegRunPayload({ root: 'C:/videos', operation: 'rm-rf', inputRel: 'clip.mp4' }), /inválida/);
});

test('renderPackCenter muestra badges, confirmación de instalación, rollback y desinstalación', async () => {
  const doc = createFakeDoc();
  const container = doc.createElement('div');
  const calls = [];
  const samplePacks = packsUI.OFFICIAL_PACKS.map((p) => {
    if (p.id === 'media-studio') {
      return Object.assign({}, p, {
        installed: true,
        verified: true,
        installedVersion: '0.12.10',
        previousVersion: '0.12.9',
        canRollback: true
      });
    }
    if (p.id === 'audio-studio') {
      return Object.assign({}, p, {
        installed: true,
        verified: false,
        installedVersion: '7.8.10',
        revoked: true,
        revokedReason: 'bug crítico'
      });
    }
    return Object.assign({}, p, { installed: false, verified: false });
  });

  const mockClient = {
    fetchCatalog: async () => ({ packs: samplePacks, ffmpeg: { available: true, version: 'ffmpeg 7.0' } }),
    installPack: async (id, idx, confirm) => {
      calls.push({ op: 'install', id, idx, confirm });
      return { ok: true, manifest: { id, version: '5.1.1' }, packs: samplePacks };
    },
    rollbackPack: async (id) => {
      calls.push({ op: 'rollback', id });
      return { ok: true, manifest: { id, version: '0.12.9' }, packs: samplePacks };
    },
    uninstallPack: async (id) => {
      calls.push({ op: 'uninstall', id });
      return { ok: true, packs: samplePacks };
    },
    importZip: async () => ({ ok: true, packs: samplePacks }),
    packFileUrl: (id, rel) => '/packs/serve/' + id + '/' + rel
  };

  let allowConfirm = false;
  await packsUI.renderPackCenter(container, {
    document: doc,
    client: mockClient,
    indexUrl: 'http://127.0.0.1:9999/packs-index.json',
    confirm: async () => allowConfirm,
    env: { hasWebAssembly: true, hasSharedArrayBuffer: true, crossOriginIsolated: true }
  });

  const cards = container.findAll((n) => n.getAttribute('data-pack-id') !== null);
  assert.equal(cards.length, 8);

  const ocrStatus = container.findAll((n) => n.getAttribute('data-pack-status') === 'ocr-studio')[0];
  assert.equal(ocrStatus.textContent, 'Disponible');

  const mediaStatus = container.findAll((n) => n.getAttribute('data-pack-status') === 'media-studio')[0];
  assert.equal(mediaStatus.textContent, 'Instalado v0.12.10');

  const audioStatus = container.findAll((n) => n.getAttribute('data-pack-status') === 'audio-studio')[0];
  assert.equal(audioStatus.textContent, 'Revocado');

  // Si el usuario cancela la confirmación, NO instala.
  const ocrCard = cards.find((c) => c.getAttribute('data-pack-id') === 'ocr-studio');
  const installBtn = ocrCard.findAll((n) => n.getAttribute('data-action') === 'install')[0];
  await installBtn.onclick();
  assert.equal(calls.length, 0);

  // Si el usuario confirma explícitamente, llama installPack con confirm:true.
  allowConfirm = true;
  await installBtn.onclick();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].op, 'install');
  assert.equal(calls[0].id, 'ocr-studio');
  assert.equal(calls[0].confirm, true);

  // Rollback y Uninstall sobre media-studio.
  const mediaCard = cards.find((c) => c.getAttribute('data-pack-id') === 'media-studio');
  const rbBtn = mediaCard.findAll((n) => n.getAttribute('data-action') === 'rollback')[0];
  assert.equal(rbBtn.disabled, false);
  await rbBtn.onclick();
  assert.equal(calls[1].op, 'rollback');

  const unBtn = mediaCard.findAll((n) => n.getAttribute('data-action') === 'uninstall')[0];
  await unBtn.onclick();
  assert.equal(calls[2].op, 'uninstall');
});

test('openSuite muestra aviso claro con botón al Centro de Packs si falta el pack y monta todas las suites instaladas', async () => {
  const doc = createFakeDoc();
  const container = doc.createElement('div');
  let openedPackCenterFor = '';

  // 1. Pack no instalado: nunca falla en silencio, ofrece botón de 1 clic al Centro de Packs.
  const missingRes = await packsUI.openSuite('ocr-studio', container, {
    document: doc,
    skipCatalogFetch: true,
    onOpenPackCenter: (id) => { openedPackCenterFor = id; }
  });
  assert.equal(missingRes.mounted, false);
  assert.equal(missingRes.reason, 'not_installed');
  const openCenterBtn = container.findAll((n) => n.getAttribute('data-action') === 'open-pack-center')[0];
  assert.ok(openCenterBtn, 'debe existir botón de 1 clic al Centro de Packs');
  openCenterBtn.onclick();
  assert.equal(openedPackCenterFor, 'ocr-studio');

  // 2. Media Studio funciona en modo híbrido nativo incluso sin pack WASM instalado.
  const nativeMedia = await packsUI.openSuite('media-studio', container, {
    document: doc,
    skipCatalogFetch: true,
    ffmpeg: { available: true, version: 'ffmpeg 7.1' }
  });
  assert.equal(nativeMedia.mounted, true);
  assert.equal(nativeMedia.getEngine(), 'native');

  // 3. Todas las 8 suites se montan correctamente cuando están instaladas y verificadas.
  for (const spec of packsUI.OFFICIAL_PACKS) {
    const installedPack = Object.assign({}, spec, {
      installed: true,
      verified: true,
      installedVersion: spec.pinnedVersion
    });
    const res = await packsUI.openSuite(spec.id, container, {
      document: doc,
      pack: installedPack,
      baseURL: 'http://127.0.0.1:43210'
    });
    assert.equal(res.mounted, true, 'falló montaje de ' + spec.id);
    assert.equal(res.entryUrl, 'http://127.0.0.1:43210/packs/serve/' + spec.id + '/' + spec.entryFile);
  }
});

test('YjsRelayClient sincroniza actualizaciones binarias vía /yjs/update y /yjs/updates', async () => {
  const serverLog = [];
  let seqCounter = 0;

  const fakeFetch = async (url, init) => {
    if (init.method === 'POST') {
      assert.match(url, /\/yjs\/update\?doc=notas-equipo$/);
      const body = JSON.parse(init.body);
      seqCounter += 1;
      serverLog.push({ seq: seqCounter, data: body.update });
      return {
        ok: true,
        status: 200,
        json: async () => ({ ok: true, seq: seqCounter })
      };
    }
    assert.match(url, /\/yjs\/updates\?doc=notas-equipo&since=\d+$/);
    const since = Number(new URL('http://127.0.0.1' + url).searchParams.get('since') || 0);
    const pending = serverLog.filter((u) => u.seq > since);
    return {
      ok: true,
      status: 200,
      json: async () => ({ seq: seqCounter, updates: pending })
    };
  };

  const received = [];
  const clientA = new packsUI.YjsRelayClient({
    docId: 'notas-equipo',
    token: 'room-tok',
    fetch: fakeFetch
  });
  const clientB = new packsUI.YjsRelayClient({
    docId: 'notas-equipo',
    token: 'room-tok',
    fetch: fakeFetch,
    onUpdate: (bytes, seq) => received.push({ seq, bytes: Array.from(bytes) })
  });

  await clientA.pushUpdate(new Uint8Array([1, 2, 3, 42]));
  assert.equal(clientA.since, 1);

  const poll1 = await clientB.pollOnce();
  assert.equal(poll1.seq, 1);
  assert.equal(clientB.since, 1);
  assert.deepEqual(received, [{ seq: 1, bytes: [1, 2, 3, 42] }]);

  // Segunda consulta sin cambios nuevos mantiene seq=1 y no duplica.
  const poll2 = await clientB.pollOnce();
  assert.equal(poll2.updates.length, 0);
  assert.equal(clientB.since, 1);

  // También acepta respuestas del relé Go con el campo `lastSeq` (incluso cuando updates=[]).
  const clientC = new packsUI.YjsRelayClient({
    docId: 'notas-equipo',
    token: 'room-tok',
    fetch: async () => ({
      ok: true,
      status: 200,
      json: async () => ({ doc: 'notas-equipo', lastSeq: 7, updates: [] })
    })
  });
  const pollLastSeq = await clientC.pollOnce();
  assert.equal(clientC.since, 7);
  assert.equal(pollLastSeq.lastSeq, 7);
  assert.equal(pollLastSeq.seq, 7);
});

test('packs-ui.js no usa innerHTML ni URLs de CDN externas', () => {
  const src = fs.readFileSync(path.join(__dirname, 'packs-ui.js'), 'utf8');
  assert.ok(!/\binnerHTML\b/.test(src), 'prohibido innerHTML en packs-ui.js');
  assert.ok(!/https?:\/\/(cdn\.|unpkg\.com|jsdelivr\.net|cdnjs\.)/i.test(src), 'prohibido CDN en packs-ui.js');
});
