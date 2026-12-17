package share

// guestPageHTML es la interfaz autocontenida que se sirve en el puerto de
// invitados (sin CDN, sin SSE: usa long polling y borra el #token de la URL).
const guestPageHTML = `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Carpeta compartida</title>
<style>
*{box-sizing:border-box}
body{margin:0;min-height:100vh;font-family:"Segoe UI",system-ui,sans-serif;background:linear-gradient(160deg,#dff3ff 0%,#eef9ff 52%,#d6f4e4 100%);color:#102a43}
header{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:10px;padding:12px 18px;background:rgba(255,255,255,.88);border-bottom:1px solid #b9dbf2;backdrop-filter:blur(8px)}
.pill{display:inline-flex;align-items:center;gap:6px;padding:4px 11px;border-radius:999px;font-size:12px;font-weight:700;background:#e6f6ff;border:1px solid #9bd3f4;color:#0b5d8a}
button{padding:7px 14px;border-radius:9px;border:1px solid #1d75b8;background:linear-gradient(180deg,#52b7f7,#1c85d0);color:#fff;font-weight:700;cursor:pointer}
button.sec{background:linear-gradient(180deg,#fff,#e8f1f8);color:#123859;border-color:#9bc0dc}
button.ok{background:linear-gradient(180deg,#59d185,#239954);border-color:#167346}
main{max-width:1180px;margin:18px auto;padding:0 16px;display:grid;grid-template-columns:300px 1fr;gap:16px}
@media(max-width:820px){main{grid-template-columns:1fr}}
.card{background:rgba(255,255,255,.92);border:1px solid #c6e2f5;border-radius:14px;padding:16px;box-shadow:0 10px 28px rgba(15,61,94,.1)}
.list-item{display:flex;justify-content:space-between;align-items:center;padding:8px 10px;border-radius:8px;cursor:pointer;border:1px solid transparent}
.list-item:hover{background:#edf7ff;border-color:#bfe0f7}
.viewer-wrap{position:relative;min-height:360px}
.pointer-dot{position:absolute;width:18px;height:18px;border-radius:50%;background:rgba(239,68,68,.75);border:2px solid #fff;box-shadow:0 0 0 6px rgba(239,68,68,.25);transform:translate(-50%,-50%);pointer-events:none;z-index:10}
textarea{width:100%;min-height:320px;font-family:Consolas,monospace;font-size:13px;padding:10px;border-radius:8px;border:1px solid #9bc0dc}
iframe.sandboxed{width:100%;height:480px;border:1px solid #b9dbf2;border-radius:8px;background:#fff}
.gate{max-width:420px;margin:60px auto}
input{width:100%;padding:9px 11px;border-radius:8px;border:1px solid #8eb8d6;margin:6px 0 12px}
.err{background:#fff1f0;border:1px solid #f4a4a0;color:#9b1c1c;padding:9px 11px;border-radius:8px;margin-bottom:10px;font-size:13px}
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
    <div>
      <strong id="room-title">Carpeta compartida</strong>
      <span id="role-pill" class="pill">Ver</span>
      <span id="follow-pill" class="pill">Siguiendo al presentador</span>
    </div>
    <div style="display:flex;gap:8px;flex-wrap:wrap">
      <button id="toggle-follow" class="sec">Pasar a libre</button>
      <label id="upload-label" class="pill" style="cursor:pointer" hidden>Subir archivo <input id="upload-input" type="file" hidden></label>
      <button id="logout-btn" class="sec">Salir</button>
    </div>
  </header>
  <main>
    <section class="card">
      <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px">
        <strong id="cur-dir">/</strong>
        <button id="up-btn" class="sec" style="padding:4px 9px;font-size:12px">Subir</button>
      </div>
      <div id="file-list"></div>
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
      <div id="viewer-body"></div>
      <div id="pointer-dot" class="pointer-dot" hidden></div>
    </section>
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
  const state = { me: null, dir: '', currentFile: null, following: true, seq: 0, forceFollow: false };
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
    syncFollowUI();
    applyPresenter(state.me.presenter);
    loadDir(state.dir);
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

  function applyPresenter(pres) {
    if (!pres) return;
    state.seq = pres.seq || state.seq;
    if (pres.pointer) {
      $('pointer-dot').style.left = pres.pointer.x + '%';
      $('pointer-dot').style.top = pres.pointer.y + '%';
      $('pointer-dot').hidden = false;
    } else {
      $('pointer-dot').hidden = true;
    }
    if (!state.following) return;
    if (pres.relDir !== undefined && pres.relDir !== state.dir) loadDir(pres.relDir);
    if (pres.relPath && (!state.currentFile || state.currentFile.relPath !== pres.relPath)) openFile(pres.relPath);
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
          applyPresenter(data.presenter);
        }
      } catch {
        await new Promise((r) => setTimeout(r, 1500));
      }
    }
  }

  $('join-btn').onclick = doJoin;
  $('toggle-follow').onclick = () => { state.following = !state.following; syncFollowUI(); };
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

  tryMe();
})();
</script>
</body>
</html>`
