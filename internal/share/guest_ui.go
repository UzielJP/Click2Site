package share

// guestPageHTML es la interfaz autocontenida que se sirve en el puerto de
// invitados (sin CDN, sin SSE: usa long polling y borra el #token de la URL).
const guestPageHTML = `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Carpeta compartida · Suiso</title>
<style>
*{box-sizing:border-box}
body{margin:0;min-height:100vh;font-family:"Segoe UI",system-ui,sans-serif;background:linear-gradient(160deg,#dff3ff 0%,#eef9ff 52%,#d6f4e4 100%);color:#102a43}
header{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:10px;padding:12px 18px;background:rgba(255,255,255,.88);border-bottom:1px solid #b9dbf2;backdrop-filter:blur(8px)}
.pill{display:inline-flex;align-items:center;gap:6px;padding:4px 11px;border-radius:999px;font-size:12px;font-weight:700;background:#e6f6ff;border:1px solid #9bd3f4;color:#0b5d8a}
.pill.live{background:#e9fbf0;border-color:#84d9a6;color:#146c43}
button{padding:7px 14px;border-radius:9px;border:1px solid #1d75b8;background:linear-gradient(180deg,#52b7f7,#1c85d0);color:#fff;font-weight:700;cursor:pointer}
button.sec{background:linear-gradient(180deg,#fff,#e8f1f8);color:#123859;border-color:#9bc0dc}
button.ok{background:linear-gradient(180deg,#59d185,#239954);border-color:#167346}
button:disabled{opacity:.55;cursor:not-allowed}
main{max-width:1240px;margin:18px auto;padding:0 16px;display:grid;grid-template-columns:300px 1fr;gap:16px}
@media(max-width:860px){main{grid-template-columns:1fr}}
.card{background:rgba(255,255,255,.92);border:1px solid #c6e2f5;border-radius:14px;padding:16px;box-shadow:0 10px 28px rgba(15,61,94,.1)}
.stack{display:flex;flex-direction:column;gap:14px}
.list-item{display:flex;justify-content:space-between;align-items:center;padding:8px 10px;border-radius:8px;cursor:pointer;border:1px solid transparent}
.list-item:hover{background:#edf7ff;border-color:#bfe0f7}
.viewer-wrap{position:relative;min-height:360px}
.laser-stage{position:relative}
.laser-svg{position:absolute;inset:0;width:100%;height:100%;pointer-events:none;z-index:9}
.pointer-dot{position:absolute;width:18px;height:18px;border-radius:50%;background:rgba(239,68,68,.82);border:2px solid #fff;box-shadow:0 0 0 6px rgba(239,68,68,.25);transform:translate(-50%,-50%);pointer-events:none;z-index:10;transition:left .08s linear,top .08s linear}
.pointer-label{position:absolute;left:18px;top:-6px;white-space:nowrap;padding:2px 7px;border-radius:999px;font-size:11px;font-weight:700;background:#102a43;color:#fff}
textarea{width:100%;min-height:320px;font-family:Consolas,monospace;font-size:13px;padding:10px;border-radius:8px;border:1px solid #9bc0dc}
iframe.sandboxed{width:100%;height:480px;border:1px solid #b9dbf2;border-radius:8px;background:#fff}
.gate{max-width:420px;margin:60px auto}
input{width:100%;padding:9px 11px;border-radius:8px;border:1px solid #8eb8d6;margin:6px 0 12px}
.err{background:#fff1f0;border:1px solid #f4a4a0;color:#9b1c1c;padding:9px 11px;border-radius:8px;margin-bottom:10px;font-size:13px}
.sub-card{margin-top:12px;padding:12px;border-radius:12px;background:#f4faff;border:1px solid #c6e2f5}
.sub-card h3{margin:0 0 8px;font-size:14px;color:#0f3a5c}
.wp-bar{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:8px;margin-bottom:8px}
.poll-box{padding:10px;border-radius:10px;background:#fff;border:1px solid #cde4f6;margin-bottom:10px}
.poll-opt{display:flex;align-items:center;justify-content:space-between;gap:8px;width:100%;margin-top:6px;padding:7px 10px;border-radius:8px;border:1px solid #b7d7ee;background:linear-gradient(180deg,#fff,#eef7ff);color:#102a43;font-weight:600;text-align:left}
.poll-opt.voted{border-color:#1f8e4d;background:linear-gradient(180deg,#effdf4,#d8f7e4);color:#104d2b}
.poll-bar-wrap{height:6px;border-radius:999px;background:#e4f0f9;overflow:hidden;margin-top:4px}
.poll-bar-fill{height:100%;background:linear-gradient(90deg,#2da3ef,#24a761)}
.muted{font-size:12px;color:#486581}
</style>
</head>
<body>
<div id="gate" class="card gate" hidden>
  <h2 style="margin-top:0">Entrar a la carpeta compartida</h2>
  <div id="gate-err" class="err" hidden></div>
  <label for="nick">Tu apodo (visible para el dueño)</label>
  <input id="nick" placeholder="Ej. Ana" maxlength="32">
  <div id="pw-wrap" hidden>
    <label for="pw">Contraseña de la sala</label>
    <input id="pw" type="password" placeholder="Ingresá la contraseña">
  </div>
  <button id="join-btn" class="ok" style="width:100%">Entrar</button>
</div>

<div id="app" hidden>
  <header>
    <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap">
      <strong id="room-title">Carpeta compartida</strong>
      <span id="role-pill" class="pill">Ver</span>
      <span id="follow-pill" class="pill">Siguiendo al presentador</span>
      <span id="pos-pill" class="pill" hidden></span>
    </div>
    <div style="display:flex;gap:8px;flex-wrap:wrap">
      <button id="toggle-follow" class="sec">Pasar a libre</button>
      <label id="upload-label" class="pill" style="cursor:pointer" hidden>Subir archivo <input id="upload-input" type="file" hidden></label>
      <button id="logout-btn" class="sec">Salir</button>
    </div>
  </header>
  <main>
    <div class="stack">
      <section class="card">
        <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px">
          <strong id="cur-dir">/</strong>
          <button id="up-btn" class="sec" style="padding:4px 9px;font-size:12px">Subir</button>
        </div>
        <div id="file-list"></div>
      </section>

      <section class="card" id="inbox-card">
        <h3 style="margin:0 0 6px;font-size:15px">Buzón de entrega</h3>
        <div class="muted" style="margin-bottom:8px">Enviá un archivo al dueño. Queda aislado hasta su aprobación explícita.</div>
        <input id="inbox-note" placeholder="Nota opcional (ej. entrega TP1)" maxlength="200" style="margin:0 0 8px">
        <input id="inbox-file" type="file" style="margin:0 0 8px">
        <button id="inbox-send-btn" class="ok" type="button" style="width:100%">Enviar al buzón</button>
        <div id="inbox-status" class="muted" style="margin-top:6px"></div>
      </section>

      <section class="card" id="polls-card" hidden>
        <h3 style="margin:0 0 8px;font-size:15px">Encuestas en vivo</h3>
        <div id="polls-list"></div>
      </section>
    </div>

    <div class="stack">
      <section class="card" id="watchparty-card" hidden>
        <div class="wp-bar">
          <div>
            <strong>Sala de cine sincronizada</strong>
            <span id="wp-badge" class="pill live">En vivo</span>
          </div>
          <div style="display:flex;gap:8px;align-items:center">
            <span id="wp-info" class="muted"></span>
            <button id="wp-sync-btn" class="sec" type="button">Sincronizar</button>
          </div>
        </div>
        <div id="wp-player-host"></div>
      </section>

      <section class="card viewer-wrap" id="viewer-card">
        <div id="viewer-head" style="display:flex;justify-content:space-between;align-items:center;gap:8px;margin-bottom:10px">
          <strong id="viewer-title">Elegí un archivo</strong>
          <div style="display:flex;gap:8px">
            <button id="save-btn" class="ok" hidden>Guardar</button>
            <a id="dl-link" hidden><button class="sec" type="button">Descargar</button></a>
          </div>
        </div>
        <div id="viewer-status" style="font-size:12px;color:#3c5b74;margin-bottom:8px"></div>
        <div class="laser-stage" id="laser-stage">
          <div id="viewer-body"></div>
          <svg id="laser-svg" class="laser-svg" viewBox="0 0 100 100" preserveAspectRatio="none"></svg>
          <div id="pointer-dot" class="pointer-dot" hidden><span id="pointer-label" class="pointer-label" hidden></span></div>
        </div>
      </section>
    </div>
  </main>
</div>

<script>
(function(){
  let tokenFromHash = '';
  if (location.hash) {
    const p = new URLSearchParams(location.hash.slice(1));
    tokenFromHash = p.get('token') || '';
    if (tokenFromHash) history.replaceState(null, '', '/');
  }
  const state = {
    me: null,
    dir: '',
    currentFile: null,
    following: true,
    seq: 0,
    forceFollow: false,
    laser: null,
    watchParty: null,
    wpMediaEl: null,
    wpMediaPath: '',
    clockOffsetMs: 0,
    polls: []
  };
  const $ = (id) => document.getElementById(id);

  async function tryMe() {
    const res = await fetch('/__share/api/me', { credentials: 'same-origin' });
    if (res.ok) {
      state.me = await res.json();
      startApp();
      return;
    }
    $('gate').hidden = false;
  }

  async function doJoin() {
    $('gate-err').hidden = true;
    const res = await fetch('/__share/join', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'same-origin',
      body: JSON.stringify({ token: tokenFromHash, nickname: $('nick').value, password: $('pw').value })
    });
    if (!res.ok) {
      let msg = await res.text();
      try {
        const j = JSON.parse(msg);
        if (j.passwordRequired) $('pw-wrap').hidden = false;
        msg = j.error || msg;
      } catch {}
      $('gate-err').textContent = msg;
      $('gate-err').hidden = false;
      return;
    }
    tokenFromHash = '';
    await tryMe();
  }

  function startApp() {
    $('gate').hidden = true;
    $('app').hidden = false;
    $('room-title').textContent = state.me.rootName || 'Carpeta compartida';
    $('role-pill').textContent = state.me.role === 'edit' ? 'Editar' : 'Solo ver';
    state.forceFollow = !!state.me.forceFollow;
    state.following = state.forceFollow || state.me.role === 'view';
    if (state.me.role === 'edit') $('upload-label').hidden = false;
    if (state.me.serverNowMs) state.clockOffsetMs = state.me.serverNowMs - Date.now();
    syncFollowUI();
    applyLivePayload(state.me);
    loadDir(state.dir);
    setInterval(renderLaserOverlay, 500);
    setInterval(syncWatchPartyDrift, 1200);
    pollLoop();
  }

  function syncFollowUI() {
    if (state.forceFollow) {
      $('follow-pill').textContent = 'Seguimiento obligatorio';
      $('toggle-follow').hidden = true;
    } else {
      $('follow-pill').textContent = state.following ? 'Siguiendo al presentador' : 'Modo libre';
      $('toggle-follow').hidden = false;
      $('toggle-follow').textContent = state.following ? 'Pasar a libre' : 'Volver a seguir';
    }
  }

  async function loadDir(dir) {
    state.dir = dir || '';
    $('cur-dir').textContent = '/' + state.dir;
    const res = await fetch('/__share/api/list?dir=' + encodeURIComponent(state.dir), { credentials: 'same-origin' });
    if (!res.ok) return;
    const data = await res.json();
    const list = $('file-list');
    list.textContent = '';
    (data.entries || []).forEach((e) => {
      const row = document.createElement('div');
      row.className = 'list-item';
      const left = document.createElement('span');
      left.textContent = (e.isDir ? '📁 ' : '📄 ') + e.name;
      const right = document.createElement('small');
      right.textContent = e.isDir ? '' : (e.size + ' B');
      row.append(left, right);
      row.onclick = () => e.isDir ? loadDir(e.relPath) : openFile(e.relPath);
      list.appendChild(row);
    });
  }

  async function openFile(relPath) {
    const res = await fetch('/__share/api/stat?path=' + encodeURIComponent(relPath), { credentials: 'same-origin' });
    if (!res.ok) { $('viewer-status').textContent = await res.text(); return; }
    const entry = await res.json();
    state.currentFile = entry;
    $('viewer-title').textContent = entry.relPath;
    $('viewer-status').textContent = entry.size + ' bytes · ' + (entry.mime || entry.category);
    const body = $('viewer-body');
    body.textContent = '';
    $('save-btn').hidden = true;
    const fileURL = '/__share/api/file?path=' + encodeURIComponent(entry.relPath);
    if (state.me.allowDownload) {
      $('dl-link').href = fileURL + '&download=1';
      $('dl-link').hidden = false;
    } else {
      $('dl-link').hidden = true;
    }
    if (entry.viewerId === 'image') {
      const img = document.createElement('img');
      img.src = fileURL;
      img.style.maxWidth = '100%';
      body.appendChild(img);
    } else if (entry.viewerId === 'pdf') {
      const iframe = document.createElement('iframe');
      iframe.src = fileURL;
      iframe.className = 'sandboxed';
      body.appendChild(iframe);
    } else if (entry.viewerId === 'isolated-web') {
      const iframe = document.createElement('iframe');
      iframe.sandbox = '';
      iframe.src = fileURL;
      iframe.className = 'sandboxed';
      body.appendChild(iframe);
    } else if (entry.viewerId === 'audio') {
      const a = document.createElement('audio');
      a.controls = true; a.src = fileURL; a.style.width = '100%';
      body.appendChild(a);
    } else if (entry.viewerId === 'video') {
      const v = document.createElement('video');
      v.controls = true; v.src = fileURL; v.style.maxWidth = '100%';
      body.appendChild(v);
    } else if (entry.editable) {
      const txt = await (await fetch(fileURL, { credentials: 'same-origin' })).text();
      if (state.me.role === 'edit') {
        const ta = document.createElement('textarea');
        ta.value = txt;
        body.appendChild(ta);
        $('save-btn').hidden = false;
        $('save-btn').onclick = async () => {
          const sr = await fetch('/__share/api/save', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'same-origin',
            body: JSON.stringify({ relPath: entry.relPath, content: ta.value, expectedVersion: entry.version })
          });
          if (!sr.ok) { $('viewer-status').textContent = await sr.text(); return; }
          const out = await sr.json();
          if (out.conflict) {
            $('viewer-status').textContent = 'Conflicto detectado: se conservaron ambas versiones (' + out.conflictCopyPath + ')';
          } else {
            state.currentFile = out.entry;
            $('viewer-status').textContent = 'Guardado con respaldo en historial.';
          }
        };
      } else {
        const pre = document.createElement('pre');
        pre.style.whiteSpace = 'pre-wrap';
        pre.textContent = txt;
        body.appendChild(pre);
      }
    } else {
      const p = document.createElement('p');
      p.textContent = 'Este formato no se puede previsualizar acá. Datos: ' + entry.name + ' (' + entry.size + ' bytes, ' + entry.modTime + ').';
      body.appendChild(p);
    }
  }

  function applyLivePayload(data) {
    if (!data) return;
    if (data.serverNowMs) state.clockOffsetMs = data.serverNowMs - Date.now();
    if (data.seq && data.seq > state.seq) state.seq = data.seq;
    if (data.presenter) applyPresenter(data.presenter);
    if (data.laser) {
      state.laser = data.laser;
      renderLaserOverlay();
    }
    if (data.watchParty) {
      state.watchParty = data.watchParty;
      renderWatchParty();
    }
    if (Array.isArray(data.polls)) {
      state.polls = data.polls;
      renderPolls();
    }
  }

  function applyPresenter(pres) {
    if (!pres) return;
    if (pres.seq && pres.seq > state.seq) state.seq = pres.seq;
    if (pres.position) {
      $('pos-pill').textContent = pres.position;
      $('pos-pill').hidden = false;
    } else {
      $('pos-pill').hidden = true;
    }
    if (pres.pointer && (!state.laser || !state.laser.active)) {
      $('pointer-dot').style.left = pres.pointer.x + '%';
      $('pointer-dot').style.top = pres.pointer.y + '%';
      $('pointer-dot').hidden = false;
    } else if (!state.laser || !state.laser.active) {
      $('pointer-dot').hidden = true;
    }
    if (!state.following) return;
    if (pres.relDir !== undefined && pres.relDir !== state.dir) loadDir(pres.relDir);
    if (pres.relPath && (!state.currentFile || state.currentFile.relPath !== pres.relPath)) openFile(pres.relPath);
  }

  function renderLaserOverlay() {
    const laser = state.laser;
    const dot = $('pointer-dot');
    const lbl = $('pointer-label');
    const svg = $('laser-svg');
    while (svg.firstChild) svg.removeChild(svg.firstChild);
    if (!laser) return;
    if (laser.active) {
      dot.style.left = laser.x + '%';
      dot.style.top = laser.y + '%';
      if (laser.color) dot.style.background = laser.color;
      dot.hidden = false;
      if (laser.label) {
        lbl.textContent = laser.label;
        lbl.hidden = false;
      } else {
        lbl.hidden = true;
      }
    } else {
      dot.hidden = true;
    }
    const nowMs = Date.now() + state.clockOffsetMs;
    (laser.strokes || []).forEach((s) => {
      if (!s.points || s.points.length < 2) return;
      const expMs = s.expiresAt ? Date.parse(s.expiresAt) : 0;
      if (expMs && nowMs > expMs) return;
      let opacity = 0.85;
      if (expMs && expMs - nowMs < 2000) {
        opacity = Math.max(0.1, ((expMs - nowMs) / 2000) * 0.85);
      }
      const pl = document.createElementNS('http://www.w3.org/2000/svg', 'polyline');
      pl.setAttribute('fill', 'none');
      pl.setAttribute('stroke', s.color || '#f59e0b');
      pl.setAttribute('stroke-width', String(Math.max(0.4, (s.width || 4) * 0.18)));
      pl.setAttribute('stroke-linecap', 'round');
      pl.setAttribute('stroke-linejoin', 'round');
      pl.setAttribute('opacity', opacity.toFixed(2));
      pl.setAttribute('points', s.points.map((pt) => pt.x + ',' + pt.y).join(' '));
      svg.appendChild(pl);
    });
  }

  function computeLiveWPTime(wp) {
    if (!wp || !wp.active) return 0;
    const rate = wp.rate > 0 ? wp.rate : 1;
    if (!wp.playing || !wp.updatedAtMs) return wp.currentTime || 0;
    const nowServer = Date.now() + state.clockOffsetMs;
    const elapsed = Math.max(0, (nowServer - wp.updatedAtMs) / 1000);
    return (wp.currentTime || 0) + elapsed * rate;
  }

  function renderWatchParty() {
    const wp = state.watchParty;
    const card = $('watchparty-card');
    if (!wp || !wp.active || !wp.relPath) {
      card.hidden = true;
      if (state.wpMediaEl) { try { state.wpMediaEl.pause(); } catch {} }
      return;
    }
    card.hidden = false;
    $('wp-badge').textContent = wp.playing ? 'Reproduciendo' : 'En pausa';
    $('wp-info').textContent = wp.relPath + ' · ' + (wp.rate || 1) + 'x';
    if (state.wpMediaPath !== wp.relPath || !state.wpMediaEl) {
      state.wpMediaPath = wp.relPath;
      const host = $('wp-player-host');
      host.textContent = '';
      const lower = wp.relPath.toLowerCase();
      const isAudio = /\.(mp3|wav|ogg|flac|m4a|opus)$/.test(lower);
      const el = document.createElement(isAudio ? 'audio' : 'video');
      el.controls = true;
      el.playsInline = true;
      el.style.width = '100%';
      el.style.maxHeight = '420px';
      el.style.borderRadius = '10px';
      el.src = '/__share/api/file?path=' + encodeURIComponent(wp.relPath);
      el.addEventListener('loadedmetadata', () => syncWatchPartyDrift(true));
      host.appendChild(el);
      state.wpMediaEl = el;
    }
    syncWatchPartyDrift(true);
  }

  function syncWatchPartyDrift(force) {
    const wp = state.watchParty;
    const el = state.wpMediaEl;
    if (!wp || !wp.active || !el) return;
    const target = computeLiveWPTime(wp);
    if (el.readyState >= 1) {
      const drift = Math.abs((el.currentTime || 0) - target);
      if (force ? drift > 0.8 : drift > 1.5) {
        try { el.currentTime = target; } catch {}
      }
    }
    const rate = wp.rate > 0 ? wp.rate : 1;
    if (Math.abs(el.playbackRate - rate) > 0.01) el.playbackRate = rate;
    if (wp.playing && el.paused) {
      el.play().catch(() => {
        $('wp-info').textContent = wp.relPath + ' · Tocá Sincronizar para iniciar audio/video';
      });
    } else if (!wp.playing && !el.paused) {
      el.pause();
    }
  }

  function renderPolls() {
    const card = $('polls-card');
    const list = $('polls-list');
    list.textContent = '';
    if (!state.polls || state.polls.length === 0) {
      card.hidden = true;
      return;
    }
    card.hidden = false;
    state.polls.forEach((poll) => {
      const box = document.createElement('div');
      box.className = 'poll-box';
      const title = document.createElement('strong');
      title.textContent = poll.question;
      const meta = document.createElement('div');
      meta.className = 'muted';
      meta.textContent = (poll.closed ? 'Cerrada' : 'Abierta') + ' · ' + poll.totalVotes + ' voto(s)';
      box.append(title, meta);
      (poll.options || []).forEach((opt) => {
        const pct = poll.totalVotes > 0 ? Math.round((opt.votes * 100) / poll.totalVotes) : 0;
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'poll-opt' + (poll.myVote === opt.index ? ' voted' : '');
        btn.disabled = poll.closed || poll.myVote !== undefined && poll.myVote !== null;
        const left = document.createElement('span');
        left.textContent = opt.label;
        const right = document.createElement('small');
        right.textContent = opt.votes + ' (' + pct + '%)';
        btn.append(left, right);
        btn.onclick = () => votePoll(poll.id, opt.index);
        const barW = document.createElement('div');
        barW.className = 'poll-bar-wrap';
        const barF = document.createElement('div');
        barF.className = 'poll-bar-fill';
        barF.style.width = pct + '%';
        barW.appendChild(barF);
        box.append(btn, barW);
      });
      list.appendChild(box);
    });
  }

  async function votePoll(pollId, optionIndex) {
    const res = await fetch('/__share/api/polls/vote', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'same-origin',
      body: JSON.stringify({ pollId, optionIndex })
    });
    if (res.ok) {
      const out = await res.json();
      if (out.poll) {
        state.polls = state.polls.map((p) => p.id === out.poll.id ? out.poll : p);
        renderPolls();
      }
    }
  }

  async function pollLoop() {
    while (true) {
      try {
        const res = await fetch('/__share/api/poll?since=' + state.seq + '&following=' + (state.following ? '1' : '0'), { credentials: 'same-origin' });
        if (res.status === 401 || res.status === 410) {
          $('viewer-status').textContent = 'Tu acceso finalizó o la sala fue cerrada.';
          break;
        }
        if (res.ok) {
          const data = await res.json();
          state.forceFollow = !!data.forceFollow;
          if (state.forceFollow) state.following = true;
          syncFollowUI();
          applyLivePayload(data);
        }
      } catch {
        await new Promise((r) => setTimeout(r, 1500));
      }
    }
  }

  $('join-btn').onclick = doJoin;
  $('toggle-follow').onclick = () => { state.following = !state.following; syncFollowUI(); };
  $('wp-sync-btn').onclick = () => syncWatchPartyDrift(true);
  $('up-btn').onclick = () => {
    if (!state.dir) return;
    const parts = state.dir.split('/'); parts.pop();
    loadDir(parts.join('/'));
  };
  $('logout-btn').onclick = async () => {
    await fetch('/__share/logout', { method: 'POST', credentials: 'same-origin' });
    location.reload();
  };
  $('upload-input').onchange = async (ev) => {
    const f = ev.target.files[0];
    if (!f) return;
    const relPath = state.dir ? (state.dir + '/' + f.name) : f.name;
    const initRes = await fetch('/__share/api/upload/init', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'same-origin',
      body: JSON.stringify({ relPath, size: f.size })
    });
    if (!initRes.ok) { $('viewer-status').textContent = await initRes.text(); return; }
    const { uploadId, chunkMaxBytes } = await initRes.json();
    for (let off = 0; off < f.size; off += chunkMaxBytes) {
      const slice = f.slice(off, off + chunkMaxBytes);
      const cr = await fetch('/__share/api/upload/chunk?id=' + encodeURIComponent(uploadId), { method: 'PUT', credentials: 'same-origin', body: slice });
      if (!cr.ok) { $('viewer-status').textContent = await cr.text(); return; }
    }
    const fr = await fetch('/__share/api/upload/finish?id=' + encodeURIComponent(uploadId), { method: 'POST', credentials: 'same-origin' });
    $('viewer-status').textContent = fr.ok ? 'Archivo subido correctamente.' : await fr.text();
    loadDir(state.dir);
  };
  $('inbox-send-btn').onclick = async () => {
    const f = $('inbox-file').files[0];
    if (!f) { $('inbox-status').textContent = 'Elegí un archivo primero.'; return; }
    $('inbox-send-btn').disabled = true;
    $('inbox-status').textContent = 'Preparando envío al buzón…';
    try {
      const initRes = await fetch('/__share/api/inbox/init', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'same-origin',
        body: JSON.stringify({ fileName: f.name, size: f.size, note: $('inbox-note').value })
      });
      if (!initRes.ok) { $('inbox-status').textContent = await initRes.text(); return; }
      const { uploadId, chunkMaxBytes } = await initRes.json();
      for (let off = 0; off < f.size; off += chunkMaxBytes) {
        const slice = f.slice(off, off + chunkMaxBytes);
        const cr = await fetch('/__share/api/inbox/chunk?id=' + encodeURIComponent(uploadId), { method: 'PUT', credentials: 'same-origin', body: slice });
        if (!cr.ok) { $('inbox-status').textContent = await cr.text(); return; }
        const pct = f.size > 0 ? Math.min(100, Math.round(((off + slice.size) * 100) / f.size)) : 100;
        $('inbox-status').textContent = 'Subiendo al buzón: ' + pct + '%';
      }
      const fr = await fetch('/__share/api/inbox/finish?id=' + encodeURIComponent(uploadId), { method: 'POST', credentials: 'same-origin' });
      if (!fr.ok) { $('inbox-status').textContent = await fr.text(); return; }
      $('inbox-status').textContent = 'Enviado al buzón. Queda pendiente de aprobación del dueño.';
      $('inbox-file').value = '';
      $('inbox-note').value = '';
    } finally {
      $('inbox-send-btn').disabled = false;
    }
  };

  tryMe();
})();
</script>
</body>
</html>`

// remotePageHTML es la interfaz táctil liviana para controlar diapositivas,
// páginas, láser y sala de cine desde el teléfono tras escanear el QR (PEC-804).
const remotePageHTML = `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1,user-scalable=no">
<title>Control remoto · Suiso</title>
<style>
*{box-sizing:border-box}
body{margin:0;min-height:100vh;padding:16px;font-family:"Segoe UI",system-ui,sans-serif;background:linear-gradient(160deg,#d8f1ff 0%,#eef9ff 52%,#d2f3e1 100%);color:#0f2d48}
.shell{max-width:460px;margin:0 auto;display:flex;flex-direction:column;gap:14px}
.card{background:rgba(255,255,255,.94);border:1px solid #b9dbf2;border-radius:16px;padding:16px;box-shadow:0 12px 30px rgba(15,61,94,.12)}
.head{display:flex;align-items:center;justify-content:space-between;gap:8px}
.badge{padding:4px 10px;border-radius:999px;font-size:12px;font-weight:700;background:#e6f6ff;border:1px solid #9bd3f4;color:#0b5d8a}
.nav-grid{display:grid;grid-template-columns:1fr 1fr;gap:12px}
button{padding:16px 14px;border-radius:14px;border:1px solid #1d75b8;background:linear-gradient(180deg,#52b7f7,#1c85d0);color:#fff;font-size:16px;font-weight:700;cursor:pointer;touch-action:manipulation}
button.sec{background:linear-gradient(180deg,#fff,#e8f1f8);color:#123859;border-color:#9bc0dc}
button.ok{background:linear-gradient(180deg,#59d185,#239954);border-color:#167346}
button.laser-on{background:linear-gradient(180deg,#fb7185,#dc2626);border-color:#991b1b}
.row{display:flex;gap:8px;align-items:center}
input[type=number]{flex:1;padding:12px;border-radius:10px;border:1px solid #8eb8d6;font-size:16px}
.pad{position:relative;height:190px;border-radius:14px;border:2px dashed #7db8df;background:radial-gradient(circle at 50% 40%,#ffffff,#e6f5ff);touch-action:none;user-select:none;display:grid;place-items:center;color:#486581;font-size:13px;font-weight:600}
.pad-dot{position:absolute;width:18px;height:18px;border-radius:50%;background:#ef4444;border:2px solid #fff;box-shadow:0 0 0 5px rgba(239,68,68,.25);transform:translate(-50%,-50%);pointer-events:none}
.err{background:#fff1f0;border:1px solid #f4a4a0;color:#9b1c1c;padding:10px 12px;border-radius:10px;font-size:13px}
.muted{font-size:12px;color:#486581}
</style>
</head>
<body>
<div class="shell">
  <section class="card">
    <div class="head">
      <strong id="rm-title">Control remoto</strong>
      <span id="rm-pos" class="badge">Página 1</span>
    </div>
    <div id="rm-status" class="muted" style="margin-top:6px">Conectando…</div>
    <div id="rm-err" class="err" hidden style="margin-top:10px"></div>
  </section>

  <section id="rm-controls" class="card" hidden>
    <div class="nav-grid" style="margin-bottom:12px">
      <button id="btn-prev" type="button">◀ Anterior</button>
      <button id="btn-next" type="button">Siguiente ▶</button>
    </div>
    <div class="row" style="margin-bottom:12px">
      <input id="page-num" type="number" min="1" max="100000" value="1" aria-label="Ir a página">
      <button id="btn-page" class="ok" type="button" style="padding:12px 18px">Ir</button>
    </div>
    <div class="nav-grid" style="margin-bottom:12px">
      <button id="btn-laser" class="sec" type="button">Láser: OFF</button>
      <button id="btn-play" class="sec" type="button">⏯ Cine</button>
    </div>
    <div id="laser-pad" class="pad" aria-label="Panel táctil de láser">
      Deslizá el dedo aquí para mover el láser
      <div id="pad-dot" class="pad-dot" hidden></div>
    </div>
    <button id="btn-clear" class="sec" type="button" style="width:100%;margin-top:10px;padding:10px">Limpiar resaltados</button>
  </section>
</div>
<script>
(function(){
  const $ = (id) => document.getElementById(id);
  let laserActive = false;
  let lastMoveTs = 0;

  function extractToken() {
    if (!location.hash) return '';
    const raw = location.hash.slice(1);
    let tok = raw;
    if (raw.includes('=')) {
      const p = new URLSearchParams(raw);
      tok = p.get('token') || raw;
    }
    if (tok) history.replaceState(null, '', '/remote');
    return tok.trim();
  }

  function showErr(msg) {
    $('rm-err').textContent = msg;
    $('rm-err').hidden = !msg;
  }

  function applyState(st, rootName) {
    if (rootName) $('rm-title').textContent = 'Control · ' + rootName;
    if (!st) return;
    const pos = (st.presenter && st.presenter.position) || 'page=1';
    $('rm-pos').textContent = pos;
    const m = /page=(\d+)/i.exec(pos);
    if (m) $('page-num').value = m[1];
    laserActive = !!(st.laser && st.laser.active);
    $('btn-laser').textContent = laserActive ? 'Láser: ON' : 'Láser: OFF';
    $('btn-laser').className = laserActive ? 'laser-on' : 'sec';
    if (laserActive && st.laser) {
      $('pad-dot').style.left = st.laser.x + '%';
      $('pad-dot').style.top = st.laser.y + '%';
      $('pad-dot').hidden = false;
    } else {
      $('pad-dot').hidden = true;
    }
    const fileLabel = (st.presenter && st.presenter.relPath) || 'Sin archivo activo';
    $('rm-status').textContent = 'Mostrando: ' + fileLabel;
  }

  async function sendCmd(payload) {
    showErr('');
    const res = await fetch('/__share/remote/command', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'same-origin',
      body: JSON.stringify(payload)
    });
    if (!res.ok) {
      showErr(await res.text());
      return;
    }
    const out = await res.json();
    applyState(out.state);
  }

  async function boot() {
    const tok = extractToken();
    if (tok) {
      const res = await fetch('/__share/remote/auth', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'same-origin',
        body: JSON.stringify({ token: tok })
      });
      if (!res.ok) {
        showErr(await res.text());
        $('rm-status').textContent = 'Enlace vencido o inválido.';
        return;
      }
      const data = await res.json();
      $('rm-controls').hidden = false;
      applyState(data.state, data.rootName);
      return;
    }
    const sr = await fetch('/__share/remote/state', { credentials: 'same-origin' });
    if (!sr.ok) {
      showErr('Escaneá el QR de control remoto desde Suiso para conectar.');
      $('rm-status').textContent = 'Sin sesión activa.';
      return;
    }
    const data = await sr.json();
    $('rm-controls').hidden = false;
    applyState(data.state, data.rootName);
  }

  $('btn-prev').onclick = () => sendCmd({ action: 'prev' });
  $('btn-next').onclick = () => sendCmd({ action: 'next' });
  $('btn-page').onclick = () => sendCmd({ action: 'page', page: Number($('page-num').value) || 1 });
  $('btn-laser').onclick = () => sendCmd({ action: 'laser_toggle' });
  $('btn-clear').onclick = () => sendCmd({ action: 'clear_laser' });
  $('btn-play').onclick = () => sendCmd({ action: 'play_toggle' });

  const pad = $('laser-pad');
  function handlePadPointer(ev) {
    const now = Date.now();
    if (now - lastMoveTs < 80) return;
    lastMoveTs = now;
    const rect = pad.getBoundingClientRect();
    const x = Math.max(0, Math.min(100, ((ev.clientX - rect.left) / rect.width) * 100));
    const y = Math.max(0, Math.min(100, ((ev.clientY - rect.top) / rect.height) * 100));
    $('pad-dot').style.left = x + '%';
    $('pad-dot').style.top = y + '%';
    $('pad-dot').hidden = false;
    sendCmd({ action: 'laser_move', x: Math.round(x * 10) / 10, y: Math.round(y * 10) / 10 });
  }
  pad.addEventListener('pointerdown', (ev) => { pad.setPointerCapture(ev.pointerId); handlePadPointer(ev); });
  pad.addEventListener('pointermove', (ev) => { if (ev.buttons > 0) handlePadPointer(ev); });

  boot();
})();
</script>
</body>
</html>`
