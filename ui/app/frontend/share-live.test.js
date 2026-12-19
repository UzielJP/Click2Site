'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const live = require('./share-live.js');

function createMockDocument() {
  function makeNode(tag) {
    return {
      tagName: String(tag || 'div').toUpperCase(),
      className: '',
      children: [],
      _text: '',
      value: '',
      checked: false,
      src: '',
      alt: '',
      onclick: null,
      appendChild(child) {
        this.children.push(child);
        return child;
      },
      get textContent() {
        return this._text;
      },
      set textContent(v) {
        this._text = String(v);
        if (v === '') this.children = [];
      }
    };
  }
  return { createElement: makeNode };
}

test('clampPercent, sanitizeHexColor y pruneExpiredStrokes validan láser efímero', () => {
  assert.equal(live.clampPercent(-12), 0);
  assert.equal(live.clampPercent(150.9), 100);
  assert.equal(live.clampPercent(42.567), 42.57);
  assert.equal(live.clampPercent('abc'), 0);

  assert.equal(live.sanitizeHexColor('#22c55e'), '#22c55e');
  assert.equal(live.sanitizeHexColor('javascript:alert(1)', '#ef4444'), '#ef4444');

  const now = Date.parse('2026-12-19T10:00:10.000Z');
  const strokes = [
    { id: 's1', points: [{ x: 1, y: 1 }, { x: 2, y: 2 }], expiresAt: '2026-12-19T10:00:05.000Z' },
    { id: 's2', points: [{ x: 1, y: 1 }, { x: 2, y: 2 }], expiresAt: '2026-12-19T10:00:15.000Z' },
    { id: 's3', points: [{ x: 1, y: 1 }] } // menos de 2 puntos
  ];
  const kept = live.pruneExpiredStrokes(strokes, now);
  assert.equal(kept.length, 1);
  assert.equal(kept[0].id, 's2');
});

test('computeWatchPartyLiveTime y shouldCorrectDrift corrigen desfase <2s', () => {
  const wp = {
    active: true,
    playing: true,
    currentTime: 20,
    rate: 1.5,
    updatedAtMs: 1000000
  };
  // 4 segundos después a 1.5x => 20 + 6 = 26s
  const liveTime = live.computeWatchPartyLiveTime(wp, 1004000);
  assert.equal(liveTime, 26);

  const okDrift = live.shouldCorrectDrift(25.2, wp, 1004000, 1.5);
  assert.equal(okDrift.seek, false);
  assert.ok(Math.abs(okDrift.drift - 0.8) < 1e-9);

  const needsSeek = live.shouldCorrectDrift(22.0, wp, 1004000, 1.5);
  assert.equal(needsSeek.seek, true);
  assert.equal(needsSeek.targetTime, 26);

  // En pausa no avanza el reloj
  const paused = Object.assign({}, wp, { playing: false });
  assert.equal(live.computeWatchPartyLiveTime(paused, 1010000), 20);
});

test('formatPollResults, buildRemoteCommandPayload, validateUserForm y svgToSafeDataURL', () => {
  const emptyPoll = live.formatPollResults({ options: [{ label: 'A', votes: 0 }, { label: 'B', votes: 0 }] });
  assert.equal(emptyPoll.totalVotes, 0);
  assert.equal(emptyPoll.options[0].percent, 0);

  const votedPoll = live.formatPollResults({ totalVotes: 4, options: [{ label: 'A', votes: 3 }, { label: 'B', votes: 1 }] });
  assert.equal(votedPoll.options[0].percent, 75);
  assert.equal(votedPoll.options[1].percent, 25);

  assert.deepEqual(live.buildRemoteCommandPayload('page', { page: 5 }), { action: 'page', page: 5 });
  assert.deepEqual(live.buildRemoteCommandPayload('laser_move', { x: 120, y: -5 }), { action: 'laser_move', x: 100, y: 0 });
  assert.throws(() => live.buildRemoteCommandPayload('rm_rf'), /inválida/);
  assert.throws(() => live.buildRemoteCommandPayload('page', { page: 0 }), /página/);

  const badUser = live.validateUserForm({ username: 'X', password: '123', role: 'root' });
  assert.equal(badUser.ok, false);
  assert.equal(badUser.errors.length, 3);

  const okUser = live.validateUserForm({ username: 'Ana.1', password: 'password-segura', role: 'admin', enableTotp: true });
  assert.equal(okUser.ok, true);
  assert.equal(okUser.normalized.username, 'ana.1');

  assert.ok(live.svgToSafeDataURL('<svg xmlns="http://www.w3.org/2000/svg"></svg>').startsWith('data:image/svg+xml;charset=utf-8,'));
  assert.equal(live.svgToSafeDataURL('<svg><script>alert(1)</script></svg>'), '');
  assert.equal(live.svgToSafeDataURL('<svg onload="alert(1)"></svg>'), '');
});

test('createOwnerClient y paneles del dueño interactúan con todos los endpoints protegidos', async () => {
  const calls = [];
  const mockFetch = async (url, init) => {
    calls.push({ url, method: init.method, headers: init.headers, body: init.body });
    let respObj = { ok: true };
    if (url.includes('/remote/token')) {
      respObj = { roomId: 'sala-1', url: 'http://127.0.0.1:9999/remote#abc', qrSvg: '<svg></svg>', expiresAt: '2026-12-19T12:00:00Z' };
    } else if (url.includes('/inbox/list')) {
      respObj = { items: [{ id: 'inb-0123456789ab', relTarget: 'tp.pdf', size: 128, author: 'Ana' }] };
    } else if (url.includes('/polls') && !url.includes('/create')) {
      respObj = { polls: [{ id: 'poll-1', question: '¿Listos?', closed: false, totalVotes: 2, options: [{ index: 0, label: 'Sí', votes: 2 }] }] };
    } else if (url.includes('/sites/users/add')) {
      respObj = { user: { username: 'carla', role: 'admin', totpEnabled: true }, totpSecret: 'JBSWY3DPEHPK3PXP', otpauthUri: 'otpauth://totp/Suiso:carla?secret=JBSWY3DPEHPK3PXP', qrSvg: '<svg></svg>' };
    } else if (url.includes('/sites/users/audit')) {
      respObj = { events: [{ timestamp: '2026-12-19T10:00:00Z', username: 'carla', action: 'login_ok', outcome: 'allow' }] };
    } else if (url.includes('/sites/users')) {
      respObj = { users: [{ username: 'carla', role: 'admin', totpEnabled: true, revoked: false }] };
    } else if (url.includes('/watchparty')) {
      respObj = { watchParty: { active: true, relPath: 'clip.mp4', playing: true } };
    }
    return {
      ok: true,
      status: 200,
      headers: { get: () => 'application/json' },
      json: async () => respObj,
      text: async () => JSON.stringify(respObj)
    };
  };

  const client = live.createOwnerClient({ fetch: mockFetch, baseURL: 'http://127.0.0.1:43123', token: 'tok-test' });
  const doc = createMockDocument();

  // Panel Remote QR
  const c1 = doc.createElement('div');
  const remUI = live.renderRemoteQRPanel(c1, 'sala-1', client, doc);
  await remUI.btnGen.onclick();
  assert.ok(remUI.status.textContent.includes('QR activo'));

  // Panel Láser y Cine
  const c2 = doc.createElement('div');
  const lcUI = live.renderLaserCinemaPanel(c2, 'sala-1', client, doc);
  lcUI.fileInput.value = 'clip.mp4';
  await lcUI.btnLaserOn.onclick();
  await lcUI.btnPlay.onclick();
  assert.ok(lcUI.status.textContent.includes('clip.mp4'));

  // Panel Buzón
  const c3 = doc.createElement('div');
  const inbUI = await live.renderInboxPanel(c3, 'sala-1', client, doc);
  assert.equal(inbUI.listHost.children.length, 1);

  // Panel Encuestas
  const c4 = doc.createElement('div');
  const pollUI = await live.renderPollsPanel(c4, 'sala-1', client, doc);
  assert.equal(pollUI.listHost.children.length, 1);

  // Panel Usuarios y TOTP 2FA
  const c5 = doc.createElement('div');
  const uUI = await live.renderSiteUsersPanel(c5, 'mi-sitio', client, doc);
  uUI.uInput.value = 'carla';
  uUI.pInput.value = 'clave-super-segura';
  uUI.rSelect.value = 'admin';
  uUI.totpCheck.checked = true;
  await uUI.btnAdd.onclick();
  assert.ok(uUI.enrollBox.children.length >= 3);

  // Yjs push/pull
  await client.yjsPushUpdate('doc-1', new Uint8Array([1, 2, 3]), 'sala-1');
  await client.yjsPullUpdates('doc-1', 0, { roomId: 'sala-1', timeoutMs: 100 });

  // Todas las llamadas enviaron X-Suiso-Token al motor loopback
  assert.ok(calls.length >= 9);
  for (const call of calls) {
    assert.equal(call.headers['X-Suiso-Token'], 'tok-test');
    assert.ok(call.url.startsWith('http://127.0.0.1:43123/share/'));
  }
});
