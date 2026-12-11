(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const imageSec = document.getElementById('image-section');
  const diffSec = document.getElementById('diff-section');
  const emptyEl = document.getElementById('empty-state');

  const pairSel = document.getElementById('pair-select');
  const pairCards = document.getElementById('pair-cards');
  const toggleFixBtn = document.getElementById('toggle-fix-pairs');
  const fixPanel = document.getElementById('fix-pairs-panel');
  const beforeSel = document.getElementById('before-select');
  const afterSel = document.getElementById('after-select');
  const swapBtn = document.getElementById('swap-btn');
  const modeCurtainBtn = document.getElementById('mode-curtain');
  const modeDiffBtn = document.getElementById('mode-diff');
  const loupeToggle = document.getElementById('loupe-toggle');

  const stage = document.getElementById('curtain-stage');
  const imgBefore = document.getElementById('img-before');
  const imgAfter = document.getElementById('img-after');
  const beforeClip = document.getElementById('before-clip');
  const divider = document.getElementById('divider');
  const loupe = document.getElementById('loupe');
  const rangeEl = document.getElementById('curtain-range');
  const pctEl = document.getElementById('curtain-pct');
  const pixelWrap = document.getElementById('pixel-diff-wrap');
  const pixelStats = document.getElementById('pixel-diff-stats');
  const pixelCanvas = document.getElementById('pixel-diff-canvas');

  const diffSel = document.getElementById('diff-select');
  const diffUnifiedBtn = document.getElementById('diff-unified');
  const diffSplitBtn = document.getElementById('diff-split');
  const diffOutput = document.getElementById('diff-output');

  let pairs = [];
  let allImages = [];
  let diffFiles = [];
  let diffMode = 'unified';
  let currentDiffText = '';
  let pct = 50;

  function setPosition(val) {
    pct = Math.max(0, Math.min(100, Math.round(val)));
    rangeEl.value = String(pct);
    pctEl.textContent = pct + '%';
    beforeClip.style.clipPath = 'inset(0 ' + (100 - pct) + '% 0 0)';
    divider.style.left = pct + '%';
  }

  function updateImages() {
    imgBefore.src = beforeSel.value;
    imgAfter.src = afterSel.value;
    if (!pixelWrap.classList.contains('hidden')) {
      computePixelDiff();
    }
  }

  function computePixelDiff() {
    const a = new Image();
    const b = new Image();
    let loaded = 0;
    const onLoad = () => {
      loaded++;
      if (loaded < 2) return;
      const w = Math.max(a.naturalWidth, b.naturalWidth) || 1;
      const h = Math.max(a.naturalHeight, b.naturalHeight) || 1;
      pixelCanvas.width = w;
      pixelCanvas.height = h;
      const c1 = document.createElement('canvas');
      c1.width = w; c1.height = h;
      const ctx1 = c1.getContext('2d');
      ctx1.drawImage(a, 0, 0, w, h);
      const d1 = ctx1.getImageData(0, 0, w, h).data;

      const c2 = document.createElement('canvas');
      c2.width = w; c2.height = h;
      const ctx2 = c2.getContext('2d');
      ctx2.drawImage(b, 0, 0, w, h);
      const d2 = ctx2.getImageData(0, 0, w, h).data;

      const outCtx = pixelCanvas.getContext('2d');
      const out = outCtx.createImageData(w, h);
      let changed = 0;
      for (let i = 0; i < d1.length; i += 4) {
        const diff = Math.abs(d1[i] - d2[i]) + Math.abs(d1[i + 1] - d2[i + 1]) + Math.abs(d1[i + 2] - d2[i + 2]);
        if (diff > 24) {
          changed++;
          out.data[i] = 255;
          out.data[i + 1] = 45;
          out.data[i + 2] = 95;
          out.data[i + 3] = 255;
        } else {
          const gray = Math.round((d2[i] + d2[i + 1] + d2[i + 2]) / 6);
          out.data[i] = gray;
          out.data[i + 1] = gray;
          out.data[i + 2] = gray;
          out.data[i + 3] = 255;
        }
      }
      outCtx.putImageData(out, 0, 0);
      const total = w * h;
      const ratio = ((changed / total) * 100).toFixed(2);
      pixelStats.textContent = changed.toLocaleString('es-AR') + ' píxeles distintos de ' + total.toLocaleString('es-AR') + ' (' + ratio + '%).';
    };
    a.onload = onLoad;
    b.onload = onLoad;
    a.src = beforeSel.value;
    b.src = afterSel.value;
  }

  let dragging = false;
  function updateFromPointer(e) {
    const rect = stage.getBoundingClientRect();
    if (!rect.width) return;
    const x = Math.max(0, Math.min(rect.width, e.clientX - rect.left));
    setPosition((x / rect.width) * 100);
  }
  stage.addEventListener('pointerdown', (e) => {
    dragging = true;
    stage.setPointerCapture(e.pointerId);
    updateFromPointer(e);
  });
  stage.addEventListener('pointermove', (e) => {
    if (dragging) updateFromPointer(e);
    if (loupeToggle.checked) {
      const rect = stage.getBoundingClientRect();
      const x = e.clientX - rect.left;
      const y = e.clientY - rect.top;
      if (x >= 0 && y >= 0 && x <= rect.width && y <= rect.height) {
        loupe.classList.remove('hidden');
        const showBefore = (x / rect.width) * 100 <= pct;
        const src = showBefore ? imgBefore.src : imgAfter.src;
        loupe.style.left = x + 'px';
        loupe.style.top = y + 'px';
        loupe.style.backgroundImage = 'url("' + src + '")';
        loupe.style.backgroundSize = (rect.width * 2) + 'px ' + (rect.height * 2) + 'px';
        loupe.style.backgroundPosition = (-x * 2 + 75) + 'px ' + (-y * 2 + 75) + 'px';
      }
    }
  });
  stage.addEventListener('pointerup', () => { dragging = false; });
  stage.addEventListener('pointerleave', () => { dragging = false; loupe.classList.add('hidden'); });
  stage.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowLeft') { e.preventDefault(); setPosition(pct - 5); }
    else if (e.key === 'ArrowRight') { e.preventDefault(); setPosition(pct + 5); }
    else if (e.key === 'Home') { e.preventDefault(); setPosition(0); }
    else if (e.key === 'End') { e.preventDefault(); setPosition(100); }
  });
  rangeEl.addEventListener('input', () => setPosition(Number(rangeEl.value)));

  swapBtn.addEventListener('click', () => {
    const tmp = beforeSel.value;
    beforeSel.value = afterSel.value;
    afterSel.value = tmp;
    updateImages();
  });
  beforeSel.addEventListener('change', updateImages);
  afterSel.addEventListener('change', updateImages);
  modeCurtainBtn.addEventListener('click', () => {
    modeCurtainBtn.classList.add('active', 'aero-btn-blue');
    modeDiffBtn.classList.remove('active', 'aero-btn-blue');
    stage.classList.remove('hidden');
    pixelWrap.classList.add('hidden');
  });
  modeDiffBtn.addEventListener('click', () => {
    modeDiffBtn.classList.add('active', 'aero-btn-blue');
    modeCurtainBtn.classList.remove('active', 'aero-btn-blue');
    stage.classList.add('hidden');
    pixelWrap.classList.remove('hidden');
    computePixelDiff();
  });
  if (toggleFixBtn && fixPanel) {
    toggleFixBtn.addEventListener('click', () => {
      fixPanel.classList.toggle('hidden');
    });
  }

  function renderDiff(text) {
    const esc = window.P2S.escapeHtml;
    const lines = text.replace(/\r\n/g, '\n').split('\n');
    if (diffMode === 'unified') {
      let oldLn = 0, newLn = 0;
      const rows = lines.map((line) => {
        const hunk = line.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/);
        if (hunk) {
          oldLn = Number(hunk[1]);
          newLn = Number(hunk[2]);
          return '<tr class="diff-hunk"><td class="diff-ln"></td><td class="diff-ln"></td><td>' + esc(line) + '</td></tr>';
        }
        if (line.startsWith('+') && !line.startsWith('+++')) {
          return '<tr class="diff-add"><td class="diff-ln"></td><td class="diff-ln">' + (newLn++) + '</td><td>' + esc(line) + '</td></tr>';
        }
        if (line.startsWith('-') && !line.startsWith('---')) {
          return '<tr class="diff-del"><td class="diff-ln">' + (oldLn++) + '</td><td class="diff-ln"></td><td>' + esc(line) + '</td></tr>';
        }
        const a = oldLn ? oldLn++ : '';
        const b = newLn ? newLn++ : '';
        return '<tr><td class="diff-ln">' + a + '</td><td class="diff-ln">' + b + '</td><td>' + esc(line) + '</td></tr>';
      }).join('');
      diffOutput.innerHTML = '<table class="diff-table"><tbody>' + rows + '</tbody></table>';
      return;
    }

    // Vista dividida (lado a lado).
    let oldLn = 0, newLn = 0;
    const outRows = [];
    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      const hunk = line.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/);
      if (hunk) {
        oldLn = Number(hunk[1]);
        newLn = Number(hunk[2]);
        outRows.push('<tr class="diff-hunk"><td colspan="4">' + esc(line) + '</td></tr>');
        continue;
      }
      if (line.startsWith('-') && !line.startsWith('---')) {
        const next = lines[i + 1];
        if (next && next.startsWith('+') && !next.startsWith('+++')) {
          outRows.push('<tr><td class="diff-ln diff-del">' + (oldLn++) + '</td><td class="diff-del">' + esc(line.slice(1)) + '</td><td class="diff-ln diff-add">' + (newLn++) + '</td><td class="diff-add">' + esc(next.slice(1)) + '</td></tr>');
          i++;
        } else {
          outRows.push('<tr><td class="diff-ln diff-del">' + (oldLn++) + '</td><td class="diff-del">' + esc(line.slice(1)) + '</td><td class="diff-ln"></td><td></td></tr>');
        }
      } else if (line.startsWith('+') && !line.startsWith('+++')) {
        outRows.push('<tr><td class="diff-ln"></td><td></td><td class="diff-ln diff-add">' + (newLn++) + '</td><td class="diff-add">' + esc(line.slice(1)) + '</td></tr>');
      } else {
        const a = oldLn ? oldLn++ : '';
        const b = newLn ? newLn++ : '';
        const txt = line.startsWith(' ') ? line.slice(1) : line;
        outRows.push('<tr><td class="diff-ln">' + a + '</td><td>' + esc(txt) + '</td><td class="diff-ln">' + b + '</td><td>' + esc(txt) + '</td></tr>');
      }
    }
    diffOutput.innerHTML = '<table class="diff-table"><tbody>' + outRows.join('') + '</tbody></table>';
  }

  async function loadDiff(entry) {
    diffOutput.textContent = 'Cargando diff...';
    const resp = await fetch(entry);
    currentDiffText = await resp.text();
    renderDiff(currentDiffText);
  }

  diffUnifiedBtn.addEventListener('click', () => {
    diffMode = 'unified';
    diffUnifiedBtn.classList.add('active', 'aero-btn-blue');
    diffSplitBtn.classList.remove('active', 'aero-btn-blue');
    renderDiff(currentDiffText);
  });
  diffSplitBtn.addEventListener('click', () => {
    diffMode = 'split';
    diffSplitBtn.classList.add('active', 'aero-btn-blue');
    diffUnifiedBtn.classList.remove('active', 'aero-btn-blue');
    renderDiff(currentDiffText);
  });

  window.P2S.initTheme();
  window.P2S.loadContent().then((content) => {
    titleEl.textContent = content.title || 'Antes / Después';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;

    const items = content.items || [];
    const imgSet = new Map();
    items.forEach((it) => {
      const kind = it.extra && it.extra.kind;
      if (kind === 'image-pair') {
        pairs.push({
          name: it.name,
          before: it.extra.beforeEntry || it.entry,
          after: it.extra.afterEntry || it.thumb,
          beforeLabel: it.extra.beforeLabel || 'antes',
          afterLabel: it.extra.afterLabel || 'después'
        });
        imgSet.set(it.extra.beforeEntry || it.entry, it.extra.beforeLabel || it.entry);
        imgSet.set(it.extra.afterEntry || it.thumb, it.extra.afterLabel || it.thumb);
      } else if (kind === 'diff' || /\.(diff|patch)$/i.test(it.entry || '')) {
        diffFiles.push(it);
      } else if (it.type === 'image') {
        imgSet.set(it.entry, it.name || it.entry);
      }
    });
    allImages = Array.from(imgSet.entries());

    if (allImages.length >= 2) {
      imageSec.classList.remove('hidden');
      allImages.forEach(([entry, label]) => {
        const o1 = document.createElement('option');
        o1.value = entry; o1.textContent = label;
        beforeSel.appendChild(o1);
        const o2 = document.createElement('option');
        o2.value = entry; o2.textContent = label;
        afterSel.appendChild(o2);
      });
      if (pairs.length === 0) {
        pairs.push({ name: 'Par manual', before: allImages[0][0], after: allImages[1][0], beforeLabel: allImages[0][1], afterLabel: allImages[1][1] });
      }
      const esc = window.P2S.escapeHtml;
      function selectPair(idx) {
        const p = pairs[idx];
        if (!p) return;
        pairSel.value = String(idx);
        beforeSel.value = p.before;
        afterSel.value = p.after;
        updateImages();
        if (pairCards) {
          pairCards.querySelectorAll('.pair-card').forEach((c, i) => {
            c.classList.toggle('active', i === idx);
          });
        }
      }
      pairs.forEach((p, idx) => {
        const opt = document.createElement('option');
        opt.value = String(idx);
        opt.textContent = p.name;
        pairSel.appendChild(opt);
        if (pairCards) {
          const btn = document.createElement('button');
          btn.type = 'button';
          btn.className = 'pair-card' + (idx === 0 ? ' active' : '');
          const sub = (p.beforeLabel && p.afterLabel) ? (p.beforeLabel + ' → ' + p.afterLabel) : 'antes → después';
          btn.innerHTML = '<span class="pair-card-name">' + esc(p.name) + '</span><span class="pair-card-sub">' + esc(sub) + '</span>';
          btn.addEventListener('click', () => selectPair(idx));
          pairCards.appendChild(btn);
        }
      });
      pairSel.addEventListener('change', () => selectPair(Number(pairSel.value)));
      selectPair(0);
      setPosition(50);
    }

    if (diffFiles.length > 0) {
      diffSec.classList.remove('hidden');
      diffFiles.forEach((df, idx) => {
        const opt = document.createElement('option');
        opt.value = String(idx);
        opt.textContent = df.name || df.entry;
        diffSel.appendChild(opt);
      });
      diffSel.addEventListener('change', () => {
        const df = diffFiles[Number(diffSel.value)];
        if (df) loadDiff(df.entry);
      });
      loadDiff(diffFiles[0].entry);
    }

    if (allImages.length < 2 && diffFiles.length === 0) {
      emptyEl.classList.remove('hidden');
    }
  });
})();
