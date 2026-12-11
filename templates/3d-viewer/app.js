(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const listEl = document.getElementById('model-list');
  const heavyEl = document.getElementById('heavy-warning');
  const statsEl = document.getElementById('model-stats');
  const canvas = document.getElementById('canvas3d');
  const ctx = canvas.getContext('2d');
  const wireBtn = document.getElementById('btn-wireframe');
  const lightSlider = document.getElementById('light-slider');
  const resetBtn = document.getElementById('btn-reset');

  let mesh = { verts: [], faces: [] }; // verts: [[x,y,z]], faces: [[i0,i1,i2]]
  let rotX = -0.35, rotY = 0.6, zoom = 1.0;
  let wireframe = false, lightLevel = 0.75;
  let pointers = new Map(), lastDist = 0, dragX = 0, dragY = 0;

  function normalizeMesh(verts, faces) {
    if (!verts.length) return { verts: [], faces: [] };
    let minX = Infinity, minY = Infinity, minZ = Infinity;
    let maxX = -Infinity, maxY = -Infinity, maxZ = -Infinity;
    for (const v of verts) {
      if (v[0] < minX) minX = v[0]; if (v[0] > maxX) maxX = v[0];
      if (v[1] < minY) minY = v[1]; if (v[1] > maxY) maxY = v[1];
      if (v[2] < minZ) minZ = v[2]; if (v[2] > maxZ) maxZ = v[2];
    }
    const cx = (minX + maxX) / 2, cy = (minY + maxY) / 2, cz = (minZ + maxZ) / 2;
    const span = Math.max(maxX - minX, maxY - minY, maxZ - minZ) || 1;
    const scale = 1.6 / span;
    const nv = verts.map((v) => [(v[0] - cx) * scale, (v[1] - cy) * scale, (v[2] - cz) * scale]);
    return { verts: nv, faces: faces };
  }

  function parseOBJ(text) {
    const verts = [], faces = [];
    for (const raw of text.split(/\r?\n/)) {
      const line = raw.trim();
      if (line.startsWith('v ')) {
        const p = line.split(/\s+/);
        verts.push([Number(p[1]) || 0, Number(p[2]) || 0, Number(p[3]) || 0]);
      } else if (line.startsWith('f ')) {
        const p = line.split(/\s+/).slice(1).map((tok) => {
          const idx = parseInt(tok.split('/')[0], 10);
          return idx < 0 ? verts.length + idx : idx - 1;
        });
        for (let i = 1; i + 1 < p.length; i++) faces.push([p[0], p[i], p[i + 1]]);
      }
    }
    return normalizeMesh(verts, faces);
  }

  function parseSTL(buf) {
    const dv = new DataView(buf);
    const verts = [], faces = [];
    // Detectar STL binario vs ASCII.
    const triCount = buf.byteLength >= 84 ? dv.getUint32(80, true) : 0;
    if (84 + triCount * 50 === buf.byteLength && triCount > 0) {
      let off = 84;
      for (let i = 0; i < triCount; i++) {
        off += 12; // normal
        const base = verts.length;
        for (let k = 0; k < 3; k++) {
          verts.push([dv.getFloat32(off, true), dv.getFloat32(off + 4, true), dv.getFloat32(off + 8, true)]);
          off += 12;
        }
        faces.push([base, base + 1, base + 2]);
        off += 2;
      }
      return normalizeMesh(verts, faces);
    }
    const text = new TextDecoder().decode(buf);
    const re = /vertex\s+([-+0-9.eE]+)\s+([-+0-9.eE]+)\s+([-+0-9.eE]+)/g;
    let m;
    while ((m = re.exec(text)) !== null) {
      verts.push([Number(m[1]), Number(m[2]), Number(m[3])]);
      if (verts.length % 3 === 0) {
        const b = verts.length - 3;
        faces.push([b, b + 1, b + 2]);
      }
    }
    return normalizeMesh(verts, faces);
  }

  function parseGLTFOrGLB(buf, isGLB) {
    let jsonObj, binChunk = null;
    if (isGLB) {
      const dv = new DataView(buf);
      if (buf.byteLength < 20 || dv.getUint32(0, true) !== 0x46546c67) {
        throw new Error('Archivo GLB inválido');
      }
      let off = 12;
      while (off + 8 <= buf.byteLength) {
        const len = dv.getUint32(off, true);
        const type = dv.getUint32(off + 4, true);
        off += 8;
        if (type === 0x4e4f534a) {
          jsonObj = JSON.parse(new TextDecoder().decode(new Uint8Array(buf, off, len)));
        } else if (type === 0x004e4942) {
          binChunk = new Uint8Array(buf, off, len);
        }
        off += len;
      }
    } else {
      jsonObj = JSON.parse(new TextDecoder().decode(buf));
    }
    if (!jsonObj) throw new Error('JSON glTF no encontrado');
    const verts = [], faces = [];
    const accessors = jsonObj.accessors || [];
    const views = jsonObj.bufferViews || [];
    const getBuffer = (bv) => {
      if (binChunk) return binChunk.subarray(bv.byteOffset || 0, (bv.byteOffset || 0) + bv.byteLength);
      const bSpec = (jsonObj.buffers || [])[bv.buffer || 0];
      if (bSpec && bSpec.uri && bSpec.uri.startsWith('data:')) {
        const b64 = bSpec.uri.split(',')[1] || '';
        const raw = atob(b64);
        const arr = new Uint8Array(raw.length);
        for (let i = 0; i < raw.length; i++) arr[i] = raw.charCodeAt(i);
        return arr.subarray(bv.byteOffset || 0, (bv.byteOffset || 0) + bv.byteLength);
      }
      return null;
    };
    (jsonObj.meshes || []).forEach((m) => {
      (m.primitives || []).forEach((prim) => {
        if (!prim.attributes || prim.attributes.POSITION == null) return;
        const posAcc = accessors[prim.attributes.POSITION];
        const posView = views[posAcc.bufferView];
        const bytes = posView ? getBuffer(posView) : null;
        if (!bytes) return;
        const dv = new DataView(bytes.buffer, bytes.byteOffset + (posAcc.byteOffset || 0));
        const base = verts.length;
        for (let i = 0; i < posAcc.count; i++) {
          const o = i * 12;
          verts.push([dv.getFloat32(o, true), dv.getFloat32(o + 4, true), dv.getFloat32(o + 8, true)]);
        }
        if (prim.indices != null) {
          const idxAcc = accessors[prim.indices];
          const idxView = views[idxAcc.bufferView];
          const ib = idxView ? getBuffer(idxView) : null;
          if (ib) {
            const idv = new DataView(ib.buffer, ib.byteOffset + (idxAcc.byteOffset || 0));
            const readIdx = (k) => idxAcc.componentType === 5125 ? idv.getUint32(k * 4, true) : (idxAcc.componentType === 5123 ? idv.getUint16(k * 2, true) : idv.getUint8(k));
            for (let i = 0; i + 2 < idxAcc.count; i += 3) {
              faces.push([base + readIdx(i), base + readIdx(i + 1), base + readIdx(i + 2)]);
            }
          }
        } else {
          for (let i = 0; i + 2 < posAcc.count; i += 3) faces.push([base + i, base + i + 1, base + i + 2]);
        }
      });
    });
    return normalizeMesh(verts, faces);
  }

  function render() {
    const dpr = window.devicePixelRatio || 1;
    const w = canvas.clientWidth || 640, h = canvas.clientHeight || 420;
    if (canvas.width !== Math.round(w * dpr) || canvas.height !== Math.round(h * dpr)) {
      canvas.width = Math.round(w * dpr);
      canvas.height = Math.round(h * dpr);
    }
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);

    if (!mesh.verts.length) {
      ctx.fillStyle = '#cbd5e1';
      ctx.font = '15px system-ui, sans-serif';
      ctx.fillText('Sin geometría cargada.', 20, 40);
      return;
    }

    const cx = w / 2, cy = h / 2, scale = Math.min(w, h) * 0.30 * zoom;
    const cosY = Math.cos(rotY), sinY = Math.sin(rotY);
    const cosX = Math.cos(rotX), sinX = Math.sin(rotX);

    const proj = mesh.verts.map((v) => {
      const x1 = v[0] * cosY - v[2] * sinY;
      const z1 = v[0] * sinY + v[2] * cosY;
      const y2 = v[1] * cosX - z1 * sinX;
      const z2 = v[1] * sinX + z1 * cosX;
      const persp = 3.2 / (3.2 - z2 * 0.5);
      return [cx + x1 * scale * persp, cy - y2 * scale * persp, z2];
    });

    const tris = [];
    for (const f of mesh.faces) {
      const a = proj[f[0]], b = proj[f[1]], c = proj[f[2]];
      if (!a || !b || !c) continue;
      const ux = b[0] - a[0], uy = b[1] - a[1], vx = c[0] - a[0], vy = c[1] - a[1];
      const crossZ = ux * vy - uy * vx;
      const depth = (a[2] + b[2] + c[2]) / 3;
      const baseLit = 0.35 + lightLevel * 0.65;
      const shade = Math.max(0.25, Math.min(1, (0.38 + Math.abs(crossZ) / (Math.hypot(ux, uy) * Math.hypot(vx, vy) + 1) * 0.62) * baseLit));
      tris.push({ a, b, c, depth, shade });
    }
    tris.sort((p, q) => p.depth - q.depth);

    for (const t of tris) {
      ctx.beginPath();
      ctx.moveTo(t.a[0], t.a[1]);
      ctx.lineTo(t.b[0], t.b[1]);
      ctx.lineTo(t.c[0], t.c[1]);
      ctx.closePath();
      if (!wireframe) {
        const r = Math.round(45 + t.shade * 165);
        const g = Math.round(110 + t.shade * 135);
        const b = Math.round(185 + t.shade * 70);
        ctx.fillStyle = 'rgb(' + r + ',' + g + ',' + b + ')';
        ctx.fill();
      }
      ctx.strokeStyle = wireframe ? '#7dd3fc' : 'rgba(235, 246, 255, 0.55)';
      ctx.lineWidth = wireframe ? 1.15 : 0.75;
      ctx.stroke();
    }
  }

  async function loadModel(item) {
    heavyEl.classList.toggle('hidden', !(item.extra && item.extra.heavy));
    statsEl.textContent = 'Cargando modelo...';
    listEl.querySelectorAll('.model-btn').forEach((b) => b.classList.toggle('active', b.dataset.entry === item.entry));
    try {
      const resp = await fetch(item.entry);
      if (!resp.ok) throw new Error('HTTP ' + resp.status);
      const buf = await resp.arrayBuffer();
      const fmt = ((item.extra && item.extra.format) || item.entry.split('.').pop() || '').toLowerCase();
      if (fmt === 'obj') mesh = parseOBJ(new TextDecoder().decode(buf));
      else if (fmt === 'stl') mesh = parseSTL(buf);
      else if (fmt === 'glb') mesh = parseGLTFOrGLB(buf, true);
      else mesh = parseGLTFOrGLB(buf, false);
      statsEl.textContent = mesh.verts.length.toLocaleString('es-AR') + ' vértices · ' + mesh.faces.length.toLocaleString('es-AR') + ' triángulos (' + fmt.toUpperCase() + ')';
      render();
    } catch (err) {
      statsEl.textContent = 'No se pudo cargar el modelo: ' + err.message;
    }
  }

  canvas.addEventListener('pointerdown', (e) => {
    canvas.setPointerCapture(e.pointerId);
    pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    dragX = e.clientX; dragY = e.clientY;
  });
  canvas.addEventListener('pointermove', (e) => {
    if (!pointers.has(e.pointerId)) return;
    pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (pointers.size === 2) {
      const pts = Array.from(pointers.values());
      const dist = Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
      if (lastDist > 0) zoom = Math.max(0.3, Math.min(4, zoom * (dist / lastDist)));
      lastDist = dist;
    } else {
      rotY += (e.clientX - dragX) * 0.01;
      rotX += (e.clientY - dragY) * 0.01;
      dragX = e.clientX; dragY = e.clientY;
    }
    render();
  });
  canvas.addEventListener('pointerup', (e) => { pointers.delete(e.pointerId); if (pointers.size < 2) lastDist = 0; });
  canvas.addEventListener('wheel', (e) => {
    e.preventDefault();
    zoom = Math.max(0.3, Math.min(4, zoom * (e.deltaY > 0 ? 0.9 : 1.1)));
    render();
  }, { passive: false });
  canvas.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowLeft') rotY -= 0.15;
    else if (e.key === 'ArrowRight') rotY += 0.15;
    else if (e.key === 'ArrowUp') rotX -= 0.15;
    else if (e.key === 'ArrowDown') rotX += 0.15;
    else if (e.key === '+' || e.key === '=') zoom = Math.min(4, zoom * 1.15);
    else if (e.key === '-') zoom = Math.max(0.3, zoom * 0.85);
    else return;
    e.preventDefault();
    render();
  });
  wireBtn.onclick = () => {
    wireframe = !wireframe;
    wireBtn.classList.toggle('aero-btn-blue', wireframe);
    render();
  };
  if (lightSlider) {
    lightSlider.addEventListener('input', () => {
      lightLevel = Number(lightSlider.value) / 100;
      render();
    });
  }
  resetBtn.onclick = () => { rotX = -0.35; rotY = 0.6; zoom = 1.0; render(); };
  window.addEventListener('resize', render);

  window.P2S.initTheme();
  window.P2S.loadContent().then((content) => {
    titleEl.textContent = content.title || 'Visor 3D';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;
    const items = content.items || [];
    items.forEach((it) => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'model-btn';
      btn.dataset.entry = it.entry;
      btn.textContent = it.name || it.entry;
      btn.onclick = () => loadModel(it);
      listEl.appendChild(btn);
    });
    if (items.length > 0) loadModel(items[0]);
  });
})();
