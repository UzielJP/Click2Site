/* Centro de Packs Integrados (Desactivados por defecto · 0 MB RAM) + 8 Suites Offline Reales
 * + Puente FFmpeg PC/WASM + Collab Yjs CRDT + Overlay lanzador + Integración SuisoSendTo.
 * Registra window.SuisoPacksUI (y module.exports en Node para node --test).
 * Cero CDN, cero AI, cero telemetría, construcción DOM segura con createElement/textContent.
 */
(function (global) {
  'use strict';

  const OFFICIAL_PACKS = [
    {
      order: 1,
      id: 'ocr-studio',
      displayName: 'OCR Studio (Tesseract.js)',
      purpose: 'Reconocimiento óptico de texto offline en español e inglés sobre imágenes y PDFs escaneados sin IA ni nube.',
      category: 'ocr',
      pinnedVersion: '5.1.1',
      packages: ['tesseract.js@5.1.1', 'tessdata-spa', 'tessdata-eng'],
      license: 'Apache-2.0',
      attribution: 'Tesseract.js 5.1.1 & Tesseract OCR (spa/eng) — Apache-2.0',
      optional: true,
      bundled: true,
      enabled: false,
      entryFile: 'tesseract.min.js',
      estimatedSizeMb: 13,
      maxInstallerBudgetMb: 20,
      maxAndroidRamMb: 120,
      capabilities: ['ocr-image', 'ocr-pdf', 'lang-spa', 'lang-eng'],
      needsCrossOriginIsolation: false,
      minEngine: '1.0.0',
      warnings: []
    },
    {
      order: 2,
      id: 'media-studio',
      displayName: 'Media Studio (FFmpeg WASM + Híbrido PC)',
      purpose: 'Recorte, extracción de audio, GIF, compresión y conversión multimedia local con ffmpeg.wasm o FFmpeg nativo en PC.',
      category: 'media',
      pinnedVersion: '0.12.10',
      packages: ['@ffmpeg/ffmpeg@0.12.10', '@ffmpeg/core@0.12.6'],
      license: 'MIT AND LGPL-2.1',
      attribution: '@ffmpeg/ffmpeg 0.12.10 (MIT) + FFmpeg WebAssembly core (LGPL-2.1, paquete externo opcional)',
      optional: true,
      bundled: true,
      enabled: false,
      entryFile: 'ffmpeg.min.js',
      estimatedSizeMb: 31,
      maxInstallerBudgetMb: 36,
      maxAndroidRamMb: 256,
      capabilities: ['video-trim', 'extract-audio', 'video-to-gif', 'video-compress', 'media-convert', 'native-pc-ffmpeg'],
      needsCrossOriginIsolation: true,
      nativeBridge: 'ffmpeg',
      minEngine: '1.0.0',
      warnings: [
        'Requiere Cross-Origin Isolation (COOP/COEP) para modo WASM multihilo; en PC usa automáticamente FFmpeg nativo si está instalado.'
      ]
    },
    {
      order: 3,
      id: 'audio-studio',
      displayName: 'Audio Studio (WaveSurfer.js)',
      purpose: 'Visualización de forma de onda, marcadores y recorte preciso de regiones de audio en WAV sin subir archivos.',
      category: 'audio',
      pinnedVersion: '7.8.11',
      packages: ['wavesurfer.js@7.8.11'],
      license: 'BSD-3-Clause',
      attribution: 'wavesurfer.js 7.8.11 — katspaugh and contributors (BSD-3-Clause)',
      optional: true,
      bundled: true,
      enabled: false,
      entryFile: 'wavesurfer.min.js',
      estimatedSizeMb: 1,
      maxInstallerBudgetMb: 4,
      maxAndroidRamMb: 64,
      capabilities: ['audio-waveform', 'region-cut', 'audio-markers', 'wav-export'],
      needsCrossOriginIsolation: false,
      minEngine: '1.0.0',
      warnings: []
    },
    {
      order: 4,
      id: 'code-studio',
      displayName: 'Code Studio (CodeMirror 6)',
      purpose: 'Editor de código con resaltado de sintaxis, búsqueda/reemplazo y vista previa aislada en sandbox.',
      category: 'code',
      pinnedVersion: '6.0.1',
      packages: ['codemirror@6.0.1'],
      license: 'MIT',
      attribution: 'CodeMirror 6 (6.0.1) — Marijn Haverbeke and contributors (MIT)',
      optional: true,
      bundled: true,
      enabled: false,
      entryFile: 'codemirror.bundle.js',
      estimatedSizeMb: 2,
      maxInstallerBudgetMb: 6,
      maxAndroidRamMb: 55,
      capabilities: ['syntax-highlight', 'search-replace', 'code-folding', 'isolated-preview'],
      needsCrossOriginIsolation: false,
      minEngine: '1.0.0',
      warnings: []
    },
    {
      order: 5,
      id: 'web-studio',
      displayName: 'Web Studio Nivel 2 (GrapesJS)',
      purpose: 'Editor visual arrastrar y soltar de bloques web sobre sitios Suiso respetando custom.css e historial.',
      category: 'web',
      pinnedVersion: '0.22.5',
      packages: ['grapesjs@0.22.5'],
      license: 'BSD-3-Clause',
      attribution: 'GrapesJS 0.22.5 — Artur Arseniev and contributors (BSD-3-Clause)',
      optional: true,
      bundled: true,
      enabled: false,
      entryFile: 'grapes.min.js',
      estimatedSizeMb: 2,
      maxInstallerBudgetMb: 10,
      maxAndroidRamMb: 110,
      capabilities: ['drag-drop-blocks', 'custom-css-safe', 'site-history-backup', 'responsive-preview'],
      needsCrossOriginIsolation: false,
      minEngine: '1.0.0',
      warnings: []
    },
    {
      order: 6,
      id: 'diagram-studio',
      displayName: 'Diagram Studio (Mermaid + Fabric + Bocetos)',
      purpose: 'Diagramas técnicos con Mermaid, lienzo vectorial con Fabric.js y pizarra de bocetos compatible con .excalidraw 100% offline.',
      category: 'diagram',
      pinnedVersion: '11.4.1',
      packages: ['mermaid@11.4.1', 'fabric@6.5.4', 'roughjs@4.6.6'],
      license: 'MIT',
      attribution: 'Mermaid 11.4.1 (MIT) + Fabric.js 6.5.4 (MIT) + Rough.js 4.6.6 (MIT)',
      optional: true,
      bundled: true,
      enabled: false,
      entryFile: 'mermaid.min.js',
      estimatedSizeMb: 3,
      maxInstallerBudgetMb: 18,
      maxAndroidRamMb: 150,
      capabilities: ['mermaid-diagrams', 'fabric-canvas', 'excalidraw-sketch', 'svg-png-export'],
      needsCrossOriginIsolation: false,
      minEngine: '1.0.0',
      warnings: []
    },
    {
      order: 7,
      id: 'collab-yjs',
      displayName: 'Collab Studio (Yjs CRDT)',
      purpose: 'Edición simultánea local de Markdown, Kanban y Pizarra mediante el relé Yjs en Go stdlib sin nube.',
      category: 'collab',
      pinnedVersion: '13.6.20',
      packages: ['yjs@13.6.20'],
      license: 'MIT',
      attribution: 'Yjs 13.6.20 — Kevin Jahns and contributors (MIT)',
      optional: true,
      bundled: true,
      enabled: false,
      entryFile: 'yjs.bundle.js',
      estimatedSizeMb: 1,
      maxInstallerBudgetMb: 4,
      maxAndroidRamMb: 48,
      capabilities: ['collab-markdown', 'collab-kanban', 'collab-whiteboard', 'yjs-relay'],
      needsCrossOriginIsolation: false,
      minEngine: '1.0.0',
      warnings: []
    },
    {
      order: 8,
      id: 'office-wasm',
      displayName: 'Office WASM (zetajs / LibreOffice WebAssembly)',
      purpose: 'Apertura completa de .pub, .doc, .ppt y .odp en WebAssembly sin instalar LibreOffice en el equipo.',
      category: 'office',
      pinnedVersion: '1.1.0',
      packages: ['zetajs@1.1.0', 'libreoffice-wasm'],
      license: 'MPL-2.0',
      attribution: 'zetajs / LibreOffice WebAssembly (MPL-2.0, paquete externo opcional)',
      optional: true,
      bundled: true,
      enabled: false,
      entryFile: 'host.html',
      estimatedSizeMb: 51,
      maxInstallerBudgetMb: 95,
      maxAndroidRamMb: 384,
      capabilities: ['office-pub', 'office-doc', 'office-ppt', 'office-odp', 'office-wasm'],
      needsCrossOriginIsolation: true,
      minEngine: '1.0.0',
      warnings: [
        'Paquete pesado (~51 MB comprimido Brotli) y alto uso de RAM (~384 MB en teléfonos). En PC preferí LibreOffice local si ya lo tenés instalado; requiere COOP/COEP.'
      ]
    }
  ];

  const PACK_UX_META = {
    'ocr-studio': {
      whenToUse: 'Cuando tenés una foto de un documento, factura o PDF escaneado y querés copiar o guardar su texto sin subirlo a internet.',
      steps: '1. Elegí una imagen o PDF (o abrí uno en el explorador) → 2. Elegí el idioma (Español / Inglés) → 3. Tocá «Reconocer texto» y guardá la copia .txt.'
    },
    'media-studio': {
      whenToUse: 'Cuando querés recortar un video, sacar el audio en MP3, armar un GIF rápido, comprimir peso o convertir formato sin instalar programas aparte.',
      steps: '1. Elegí el video o audio y la operación → 2. Ajustá inicio, duración o formato → 3. Tocá «Procesar copia segura» (tu archivo original queda intacto).'
    },
    'audio-studio': {
      whenToUse: 'Cuando necesitás ver la forma de onda de una grabación o tema musical y recortar un fragmento exacto en formato WAV limpio.',
      steps: '1. Elegí tu audio para ver la onda → 2. Arrastrá la región azul o ajustá Inicio/Fin en segundos → 3. Tocá «Recortar y generar .wav» y guardá la copia.'
    },
    'code-studio': {
      whenToUse: 'Cuando querés editar código, JSON, Markdown o HTML con colores por sintaxis, búsqueda/reemplazo y vista previa HTML aislada.',
      steps: '1. Elegí un archivo de tu carpeta y el lenguaje → 2. Editá con Ctrl+F para buscar/reemplazar → 3. Tocá «Guardar (con respaldo)» o probá la vista previa aislada.'
    },
    'web-studio': {
      whenToUse: 'Cuando querés armar o retocar páginas de tus sitios Suiso arrastrando bloques visuales (Hero, tarjetas, galería) sin perder tu custom.css.',
      steps: '1. Elegí el HTML de tu sitio o usá los bloques Suiso Aero → 2. Arrastrá, editá y probá Compu/Tablet/Celular → 3. Guardá con copia en historial preservando custom.css.'
    },
    'diagram-studio': {
      whenToUse: 'Cuando querés dibujar diagramas de flujo con texto (Mermaid), componer piezas vectoriales (Fabric.js) o hacer bocetos estilo pizarra (.excalidraw).',
      steps: '1. Elegí pestaña (Mermaid, Fabric.js o Bocetos) → 2. Editá o dibujá en el lienzo → 3. Exportá en SVG, PNG o .excalidraw directo a tu carpeta.'
    },
    'collab-yjs': {
      whenToUse: 'Cuando estás compartiendo una sala local y querés escribir apuntes Markdown, organizar un Kanban o dibujar en pizarra al mismo tiempo con otros.',
      steps: '1. Usá el ID de sala y tocá «Conectar sala» → 2. Elegí Markdown, Kanban o Pizarra → 3. Todo se sincroniza por tu motor local y podés guardar un snapshot.'
    },
    'office-wasm': {
      whenToUse: 'Cuando recibís un .pub, .doc, .ppt, .odt o .odp y NO tenés LibreOffice instalado en tu compu (consume bastante RAM, cerralo al terminar).',
      steps: '1. Elegí el documento Office (.pub/.doc/.ppt/.odp/.odt) → 2. Tocá «Abrir / Convertir documento» y esperá la conversión offline → 3. Leelo o guardá su copia PDF.'
    }
  };

  // Mapa centralizado de archivos runtime dentro de /packs-serve/<id>/ (sincronizado con packs-assets).
  const PACK_RUNTIME_ASSETS = {
    'ocr-studio': {
      script: 'tesseract.min.js',
      worker: 'worker.min.js',
      core: 'tesseract-core-lstm.wasm.js',
      coreSimd: 'tesseract-core-simd-lstm.wasm.js',
      langDir: 'lang-data'
    },
    'media-studio': {
      script: 'ffmpeg.min.js',
      core: 'ffmpeg-core.js',
      wasm: 'ffmpeg-core.wasm',
      worker: 'ffmpeg-worker.js'
    },
    'audio-studio': {
      script: 'wavesurfer.min.js',
      regionsScript: 'regions.min.js'
    },
    'code-studio': {
      script: 'codemirror.bundle.js'
    },
    'web-studio': {
      script: 'grapes.min.js',
      css: 'grapes.min.css'
    },
    'diagram-studio': {
      mermaidScript: 'mermaid.min.js',
      fabricScript: 'fabric.min.js',
      roughScript: 'rough.min.js'
    },
    'collab-yjs': {
      script: 'yjs.bundle.js'
    },
    'office-wasm': {
      hostHtml: 'host.html',
      script: 'zeta.js'
    }
  };

  const FFMPEG_OPERATIONS = ['trim', 'extract-audio', 'gif', 'compress', 'convert'];
  const PACK_ID_RE = /^[a-z0-9][a-z0-9_-]{1,63}$/;

  // Registro vivo de suites montadas y recursos cargados para liberar RAM al cerrar o deshabilitar.
  const activeSuiteControllers = new Map(); // suiteId -> Set<controller>
  const loadedScriptPromises = new Map();   // key -> Promise
  const loadedStyleNodes = new Map();       // packId -> Set<HTMLLinkElement>
  const packStateCache = {
    packs: OFFICIAL_PACKS.map((p) => Object.assign({ installed: true, verified: true }, p)),
    ffmpeg: { available: false },
    synced: false
  };

  // ============================================================================
  // 1. UTILIDADES DOM SEGURAS Y HELPERS PUROS
  // ============================================================================

  function el(doc, tag, attrs, children) {
    const node = doc.createElement(tag);
    if (attrs && typeof attrs === 'object') {
      Object.keys(attrs).forEach((k) => {
        const v = attrs[k];
        if (v === undefined || v === null || v === false) return;
        if (k === 'className') {
          node.className = String(v);
        } else if (k === 'textContent') {
          node.textContent = String(v);
        } else if (k === 'disabled' || k === 'checked' || k === 'selected' || k === 'hidden') {
          node[k] = Boolean(v);
          if (v) node.setAttribute(k, '');
        } else if (k === 'value') {
          node.value = String(v);
          node.setAttribute('value', String(v));
        } else if (k === 'onclick' || k === 'onchange' || k === 'oninput' || k === 'onkeydown') {
          node[k] = v;
        } else if (k === 'style' && typeof v === 'object') {
          Object.keys(v).forEach((sk) => {
            node.style[sk] = v[sk];
          });
        } else {
          node.setAttribute(k, String(v));
        }
      });
    }
    if (Array.isArray(children)) {
      children.forEach((child) => {
        if (child === null || child === undefined || child === false) return;
        if (typeof child === 'string') {
          node.appendChild(doc.createTextNode(child));
        } else {
          node.appendChild(child);
        }
      });
    }
    return node;
  }

  function clearNode(node) {
    if (!node) return;
    while (node.firstChild) {
      node.removeChild(node.firstChild);
    }
  }

  function validateRelPackPath(relPath) {
    const s = String(relPath || '').trim();
    if (!s || s.startsWith('/') || s.includes('\\') || s.includes('..') || s.includes(':') || s.includes('\0')) {
      throw new Error('Ruta de archivo de paquete inválida: ' + relPath);
    }
    return s;
  }

  function bytesToBase64(bytes) {
    const arr = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes || []);
    if (typeof Buffer !== 'undefined') {
      return Buffer.from(arr.buffer, arr.byteOffset, arr.byteLength).toString('base64');
    }
    const chunkSize = 0x8000;
    const parts = [];
    for (let i = 0; i < arr.length; i += chunkSize) {
      parts.push(String.fromCharCode.apply(null, arr.subarray(i, Math.min(i + chunkSize, arr.length))));
    }
    return global.btoa(parts.join(''));
  }

  function base64ToBytes(b64) {
    const s = String(b64 || '').trim();
    if (!s) return new Uint8Array(0);
    if (typeof Buffer !== 'undefined') {
      const buf = Buffer.from(s, 'base64');
      return new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength);
    }
    const bin = global.atob(s);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) {
      out[i] = bin.charCodeAt(i);
    }
    return out;
  }

  function stampNow() {
    return new Date().toISOString().replace(/[-:T.Z]/g, '').slice(0, 14);
  }

  function makeSuffixedRelPath(baseRel, suffix, newExt) {
    const clean = String(baseRel || 'archivo').replace(/\\/g, '/').replace(/^\/+/, '');
    const slash = clean.lastIndexOf('/');
    const dir = slash >= 0 ? clean.slice(0, slash + 1) : '';
    const file = slash >= 0 ? clean.slice(slash + 1) : clean;
    const dot = file.lastIndexOf('.');
    const stem = dot > 0 ? file.slice(0, dot) : (file || 'archivo');
    const ext = newExt !== undefined && newExt !== null
      ? (newExt.startsWith('.') ? newExt : '.' + newExt)
      : (dot > 0 ? file.slice(dot) : '.bin');
    return dir + stem + '-' + (suffix || 'copia') + '-' + stampNow() + ext;
  }

  function triggerLocalDownload(blobOrBytes, fileName, mime) {
    if (typeof document === 'undefined' || typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') {
      return false;
    }
    const blob = blobOrBytes instanceof Blob ? blobOrBytes : new Blob([blobOrBytes], { type: mime || 'application/octet-stream' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName || 'archivo';
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => { try { URL.revokeObjectURL(url); } catch (_) {} }, 4000);
    return true;
  }

  function getFileAdapter(opts) {
    return (opts && opts.adapter) || global.FischglasAdapter || null;
  }

  function resolveActiveRoot(opts) {
    if (opts && opts.root) return String(opts.root);
    if (global.FischglasExplorer && typeof global.FischglasExplorer.getCurrentRoot === 'function') {
      return String(global.FischglasExplorer.getCurrentRoot() || '');
    }
    return '';
  }

  async function saveTextCopySafe(opts, suggestedRel, text, note) {
    const adapter = getFileAdapter(opts);
    const root = resolveActiveRoot(opts);
    const notify = (opts && typeof opts.toast === 'function') ? opts.toast : () => {};
    if (adapter && typeof adapter.saveText === 'function' && root) {
      const res = await adapter.saveText(root, suggestedRel, String(text || ''), {
        keepConflictCopy: true,
        note: note || 'generado offline por Suiso Packs'
      });
      if (opts && typeof opts.onRefresh === 'function') opts.onRefresh();
      else if (global.FischglasExplorer && global.FischglasExplorer._ctx && typeof global.FischglasExplorer._ctx.loadCurrentDir === 'function') {
        global.FischglasExplorer._ctx.loadCurrentDir(false);
      }
      const savedPath = (res && res.entry && res.entry.relPath) || suggestedRel;
      notify('Guardado en ' + savedPath);
      return { savedToFolder: true, relPath: savedPath, res: res };
    }
    const baseName = String(suggestedRel || 'salida.txt').split('/').pop();
    triggerLocalDownload(new Blob([String(text || '')], { type: 'text/plain;charset=utf-8' }), baseName, 'text/plain;charset=utf-8');
    notify('Descargado localmente: ' + baseName);
    return { savedToFolder: false, relPath: baseName };
  }

  async function saveBinaryCopySafe(opts, suggestedRel, bytesOrBlob, mime, note) {
    const adapter = getFileAdapter(opts);
    const root = resolveActiveRoot(opts);
    const notify = (opts && typeof opts.toast === 'function') ? opts.toast : () => {};
    let u8;
    if (bytesOrBlob instanceof Uint8Array) {
      u8 = bytesOrBlob;
    } else if (typeof Blob !== 'undefined' && bytesOrBlob instanceof Blob) {
      u8 = new Uint8Array(await bytesOrBlob.arrayBuffer());
    } else if (bytesOrBlob instanceof ArrayBuffer) {
      u8 = new Uint8Array(bytesOrBlob);
    } else {
      u8 = new Uint8Array(bytesOrBlob || []);
    }
    if (adapter && typeof adapter.saveBinary === 'function' && root) {
      const dataUrl = 'data:' + (mime || 'application/octet-stream') + ';base64,' + bytesToBase64(u8);
      const res = await adapter.saveBinary(root, suggestedRel, dataUrl, {
        note: note || 'copia binaria offline generada por Suiso Packs'
      });
      if (opts && typeof opts.onRefresh === 'function') opts.onRefresh();
      else if (global.FischglasExplorer && global.FischglasExplorer._ctx && typeof global.FischglasExplorer._ctx.loadCurrentDir === 'function') {
        global.FischglasExplorer._ctx.loadCurrentDir(false);
      }
      const savedPath = (res && res.entry && res.entry.relPath) || suggestedRel;
      notify('Copia guardada en ' + savedPath + ' (original intacto).');
      return { savedToFolder: true, relPath: savedPath, res: res };
    }
    const baseName = String(suggestedRel || 'copia.bin').split('/').pop();
    triggerLocalDownload(new Blob([u8], { type: mime || 'application/octet-stream' }), baseName, mime);
    notify('Copia descargada: ' + baseName);
    return { savedToFolder: false, relPath: baseName };
  }

  async function fetchLocalFileArrayBuffer(fileUrl, opts) {
    const fetchImpl = (opts && opts.fetch) || global.fetch.bind(global);
    const cfg = global.__FG_ENGINE__ || null;
    const headers = {};
    if (cfg && cfg.token) {
      headers[cfg.tokenHeader || 'X-Suiso-Token'] = cfg.token;
    } else if (global.__P2S_UI_TOKEN__) {
      headers['X-UI-Token'] = global.__P2S_UI_TOKEN__;
    }
    const res = await fetchImpl(fileUrl, { headers: headers, cache: 'no-store' });
    if (!res.ok) throw new Error('No se pudo leer el archivo local (HTTP ' + res.status + ')');
    return res.arrayBuffer();
  }

  // ============================================================================
  // 2. ENCODER WAV PCM 16-BIT PURO (Audio Studio)
  // ============================================================================

  function encodeWavFromPCM(channels, sampleRate) {
    if (!Array.isArray(channels) || channels.length === 0) {
      throw new Error('Se requiere al menos un canal PCM para codificar WAV.');
    }
    const sr = Math.floor(Number(sampleRate) || 0);
    if (sr <= 0 || sr > 384000) {
      throw new Error('Frecuencia de muestreo WAV inválida: ' + sampleRate);
    }
    const numChannels = channels.length;
    const numFrames = channels[0] ? channels[0].length : 0;
    const bytesPerSample = 2; // PCM 16-bit signed LE
    const blockAlign = numChannels * bytesPerSample;
    const byteRate = sr * blockAlign;
    const dataBytes = numFrames * blockAlign;
    const buf = new ArrayBuffer(44 + dataBytes);
    const dv = new DataView(buf);

    function writeAscii(offset, str) {
      for (let i = 0; i < str.length; i++) dv.setUint8(offset + i, str.charCodeAt(i));
    }

    writeAscii(0, 'RIFF');
    dv.setUint32(4, 36 + dataBytes, true);
    writeAscii(8, 'WAVE');
    writeAscii(12, 'fmt ');
    dv.setUint32(16, 16, true);            // Subchunk1Size (PCM)
    dv.setUint16(20, 1, true);             // AudioFormat = 1 (PCM)
    dv.setUint16(22, numChannels, true);   // NumChannels
    dv.setUint32(24, sr, true);            // SampleRate
    dv.setUint32(28, byteRate, true);      // ByteRate
    dv.setUint16(32, blockAlign, true);    // BlockAlign
    dv.setUint16(34, 16, true);            // BitsPerSample
    writeAscii(36, 'data');
    dv.setUint32(40, dataBytes, true);

    let offset = 44;
    for (let i = 0; i < numFrames; i++) {
      for (let ch = 0; ch < numChannels; ch++) {
        const chData = channels[ch];
        const raw = chData && i < chData.length ? chData[i] : 0;
        const clamped = Math.max(-1, Math.min(1, Number.isFinite(raw) ? raw : 0));
        const int16 = clamped < 0 ? Math.round(clamped * 32768) : Math.round(clamped * 32767);
        dv.setInt16(offset, int16, true);
        offset += 2;
      }
    }
    return new Uint8Array(buf);
  }

  function sliceAudioBufferToWav(audioBuffer, startSec, endSec) {
    if (!audioBuffer || typeof audioBuffer.getChannelData !== 'function') {
      throw new Error('AudioBuffer inválido para recorte.');
    }
    const sr = Number(audioBuffer.sampleRate) || 44100;
    const totalFrames = Number(audioBuffer.length) || 0;
    const s = Math.max(0, Number(startSec) || 0);
    const e = Math.min(totalFrames / sr, Number(endSec) || (totalFrames / sr));
    if (e <= s) {
      throw new Error('El fin de la región debe ser mayor al inicio.');
    }
    const startIdx = Math.max(0, Math.min(totalFrames, Math.floor(s * sr)));
    const endIdx = Math.max(startIdx + 1, Math.min(totalFrames, Math.floor(e * sr)));
    const channels = [];
    const numCh = Math.max(1, Number(audioBuffer.numberOfChannels) || 1);
    for (let ch = 0; ch < numCh; ch++) {
      channels.push(audioBuffer.getChannelData(ch).subarray(startIdx, endIdx));
    }
    return {
      bytes: encodeWavFromPCM(channels, sr),
      durationSec: (endIdx - startIdx) / sr,
      sampleRate: sr,
      channels: numCh,
      frames: endIdx - startIdx
    };
  }

  // ============================================================================
  // 3. HELPERS PUROS EXCALIDRAW JSON + SVG (Diagram Studio Bocetos)
  // ============================================================================

  const EXCALIDRAW_ALLOWED_TYPES = new Set(['rectangle', 'ellipse', 'diamond', 'arrow', 'line', 'freedraw', 'text']);

  function sanitizeColor(c, fallback) {
    const s = String(c || '').trim();
    if (/^#[0-9a-fA-F]{3,8}$/.test(s) || s === 'transparent') return s;
    return fallback || '#103c64';
  }

  function exportExcalidrawJSON(elements, appState) {
    const list = Array.isArray(elements) ? elements : [];
    const outEls = list.map((it, idx) => {
      const type = EXCALIDRAW_ALLOWED_TYPES.has(it && it.type) ? it.type : 'rectangle';
      const base = {
        id: String((it && it.id) || ('suiso-el-' + (idx + 1))),
        type: type,
        x: Number(it && it.x) || 0,
        y: Number(it && it.y) || 0,
        width: Number(it && it.width) || 0,
        height: Number(it && it.height) || 0,
        angle: Number(it && it.angle) || 0,
        strokeColor: sanitizeColor(it && it.strokeColor, '#103c64'),
        backgroundColor: sanitizeColor(it && it.backgroundColor, 'transparent'),
        fillStyle: String((it && it.fillStyle) || 'hachure'),
        strokeWidth: Math.max(1, Math.min(20, Number(it && it.strokeWidth) || 2)),
        strokeStyle: 'solid',
        roughness: Math.max(0, Math.min(4, Number(it && it.roughness !== undefined ? it.roughness : 1.4))),
        opacity: Math.max(0, Math.min(100, Number(it && it.opacity !== undefined ? it.opacity : 100))),
        seed: Number(it && it.seed) || (1000 + idx * 37),
        version: Number(it && it.version) || 1,
        isDeleted: false
      };
      if (type === 'line' || type === 'arrow' || type === 'freedraw') {
        const pts = Array.isArray(it && it.points) && it.points.length
          ? it.points.map((p) => [Number(p[0]) || 0, Number(p[1]) || 0])
          : [[0, 0], [base.width, base.height]];
        base.points = pts;
      }
      if (type === 'text') {
        base.text = String((it && it.text) || '');
        base.fontSize = Math.max(10, Math.min(72, Number(it && it.fontSize) || 18));
        base.fontFamily = 1;
      }
      return base;
    });
    return {
      type: 'excalidraw',
      version: 2,
      source: 'suiso-offline',
      elements: outEls,
      appState: {
        viewBackgroundColor: sanitizeColor(appState && appState.viewBackgroundColor, '#ffffff'),
        gridSize: null
      },
      files: {}
    };
  }

  function parseExcalidrawJSON(raw) {
    const data = typeof raw === 'string' ? JSON.parse(raw) : raw;
    if (!data || typeof data !== 'object' || !Array.isArray(data.elements)) {
      throw new Error('Archivo .excalidraw inválido: falta arreglo elements.');
    }
    const elements = [];
    data.elements.forEach((it, idx) => {
      if (!it || it.isDeleted) return;
      const type = EXCALIDRAW_ALLOWED_TYPES.has(it.type) ? it.type : null;
      if (!type) return;
      const elObj = {
        id: String(it.id || ('imp-' + (idx + 1))),
        type: type,
        x: Number(it.x) || 0,
        y: Number(it.y) || 0,
        width: Number(it.width) || 0,
        height: Number(it.height) || 0,
        angle: Number(it.angle) || 0,
        strokeColor: sanitizeColor(it.strokeColor, '#103c64'),
        backgroundColor: sanitizeColor(it.backgroundColor, 'transparent'),
        fillStyle: String(it.fillStyle || 'hachure'),
        strokeWidth: Math.max(1, Math.min(20, Number(it.strokeWidth) || 2)),
        roughness: Math.max(0, Math.min(4, Number(it.roughness !== undefined ? it.roughness : 1.4))),
        opacity: Math.max(0, Math.min(100, Number(it.opacity !== undefined ? it.opacity : 100))),
        seed: Number(it.seed) || (1000 + idx * 37),
        version: Number(it.version) || 1
      };
      if (type === 'line' || type === 'arrow' || type === 'freedraw') {
        elObj.points = Array.isArray(it.points) && it.points.length
          ? it.points.map((p) => [Number(p[0]) || 0, Number(p[1]) || 0])
          : [[0, 0], [elObj.width, elObj.height]];
      }
      if (type === 'text') {
        elObj.text = String(it.text || '');
        elObj.fontSize = Math.max(10, Math.min(72, Number(it.fontSize) || 18));
      }
      elements.push(elObj);
    });
    return {
      elements: elements,
      appState: {
        viewBackgroundColor: sanitizeColor(data.appState && data.appState.viewBackgroundColor, '#ffffff')
      }
    };
  }

  function escapeXml(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function renderSketchElementsToSVG(elements, opts) {
    const o = opts || {};
    const w = Math.max(200, Number(o.width) || 860);
    const h = Math.max(200, Number(o.height) || 460);
    const bg = sanitizeColor(o.backgroundColor, '#ffffff');
    const parts = [
      '<svg xmlns="http://www.w3.org/2000/svg" width="' + w + '" height="' + h + '" viewBox="0 0 ' + w + ' ' + h + '">',
      '<rect x="0" y="0" width="' + w + '" height="' + h + '" fill="' + bg + '"/>'
    ];
    (elements || []).forEach((it) => {
      const stroke = sanitizeColor(it.strokeColor, '#103c64');
      const fill = it.backgroundColor && it.backgroundColor !== 'transparent' ? sanitizeColor(it.backgroundColor, 'none') : 'none';
      const sw = Math.max(1, Number(it.strokeWidth) || 2);
      if (it.type === 'rectangle') {
        const rx = it.width < 0 ? it.x + it.width : it.x;
        const ry = it.height < 0 ? it.y + it.height : it.y;
        parts.push('<rect x="' + rx + '" y="' + ry + '" width="' + Math.abs(it.width) + '" height="' + Math.abs(it.height) + '" rx="4" fill="' + fill + '" stroke="' + stroke + '" stroke-width="' + sw + '"/>');
      } else if (it.type === 'ellipse') {
        const cx = it.x + it.width / 2;
        const cy = it.y + it.height / 2;
        parts.push('<ellipse cx="' + cx + '" cy="' + cy + '" rx="' + Math.abs(it.width / 2) + '" ry="' + Math.abs(it.height / 2) + '" fill="' + fill + '" stroke="' + stroke + '" stroke-width="' + sw + '"/>');
      } else if (it.type === 'diamond') {
        const cx = it.x + it.width / 2;
        const cy = it.y + it.height / 2;
        const pts = [
          cx + ',' + it.y,
          (it.x + it.width) + ',' + cy,
          cx + ',' + (it.y + it.height),
          it.x + ',' + cy
        ].join(' ');
        parts.push('<polygon points="' + pts + '" fill="' + fill + '" stroke="' + stroke + '" stroke-width="' + sw + '"/>');
      } else if (it.type === 'line' || it.type === 'arrow' || it.type === 'freedraw') {
        const pts = Array.isArray(it.points) && it.points.length
          ? it.points.map((p) => (it.x + p[0]) + ',' + (it.y + p[1]))
          : [it.x + ',' + it.y, (it.x + it.width) + ',' + (it.y + it.height)];
        parts.push('<polyline points="' + pts.join(' ') + '" fill="none" stroke="' + stroke + '" stroke-width="' + sw + '" stroke-linecap="round" stroke-linejoin="round"/>');
        if (it.type === 'arrow' && pts.length >= 2) {
          const last = it.points ? it.points[it.points.length - 1] : [it.width, it.height];
          const prev = it.points && it.points.length >= 2 ? it.points[it.points.length - 2] : [0, 0];
          const x2 = it.x + last[0], y2 = it.y + last[1];
          const ang = Math.atan2(last[1] - prev[1], last[0] - prev[0]);
          const hl = 12;
          const ax1 = (x2 - hl * Math.cos(ang - 0.5)).toFixed(1);
          const ay1 = (y2 - hl * Math.sin(ang - 0.5)).toFixed(1);
          const ax2 = (x2 - hl * Math.cos(ang + 0.5)).toFixed(1);
          const ay2 = (y2 - hl * Math.sin(ang + 0.5)).toFixed(1);
          parts.push('<polyline points="' + ax1 + ',' + ay1 + ' ' + x2 + ',' + y2 + ' ' + ax2 + ',' + ay2 + '" fill="none" stroke="' + stroke + '" stroke-width="' + sw + '" stroke-linecap="round"/>');
        }
      } else if (it.type === 'text') {
        const fs = Math.max(10, Number(it.fontSize) || 18);
        parts.push('<text x="' + it.x + '" y="' + (it.y + fs) + '" fill="' + stroke + '" font-family="Segoe UI, sans-serif" font-size="' + fs + '">' + escapeXml(it.text || '') + '</text>');
      }
    });
    parts.push('</svg>');
    return parts.join('\n');
  }

  // ============================================================================
  // 4. COMPATIBILIDAD, CLIENTE API Y RELÉ YJS
  // ============================================================================

  function detectRuntimeEnv(overrides) {
    const nav = global.navigator || {};
    const ua = String(nav.userAgent || '');
    const isMobile = /android|iphone|ipad|mobile/i.test(ua);
    return Object.assign({
      hasWebAssembly: typeof global.WebAssembly === 'object',
      crossOriginIsolated: Boolean(global.crossOriginIsolated),
      hasSharedArrayBuffer: typeof global.SharedArrayBuffer === 'function',
      deviceMemoryGB: typeof nav.deviceMemory === 'number' ? nav.deviceMemory : null,
      isMobile: isMobile,
      ffmpeg: null
    }, overrides || {});
  }

  function checkEnvironmentCompatibility(pack, envOverrides) {
    const env = detectRuntimeEnv(envOverrides);
    const warnings = [];
    const notes = [];
    let blocked = false;

    if (!env.hasWebAssembly && pack.id !== 'audio-studio' && pack.id !== 'code-studio' && pack.id !== 'web-studio' && pack.id !== 'collab-yjs') {
      warnings.push('WebAssembly no está disponible en este entorno.');
      if (!(pack.nativeBridge === 'ffmpeg' && env.ffmpeg && env.ffmpeg.available)) {
        blocked = true;
      }
    }

    if (pack.needsCrossOriginIsolation) {
      if (!env.hasSharedArrayBuffer) {
        warnings.push('SharedArrayBuffer no disponible en la ventana actual; el paquete se servirá aislado con cabeceras COOP/COEP desde 127.0.0.1.');
      } else if (!env.crossOriginIsolated) {
        notes.push('Aislamiento COOP/COEP activado automáticamente al abrir desde /packs-serve/.');
      } else {
        notes.push('Cross-Origin Isolation (COOP/COEP) activo.');
      }
    }

    const ramMB = Number(pack.maxAndroidRamMb || 0);
    const sizeMB = Number(pack.estimatedSizeMb || 0);
    if (sizeMB >= 50) {
      warnings.push('Módulo pesado (~' + sizeMB + ' MB): activalo solo cuando necesites abrir documentos legados sin LibreOffice.');
    }
    if (ramMB >= 250 && (env.isMobile || (env.deviceMemoryGB !== null && env.deviceMemoryGB <= 4))) {
      warnings.push('Alto consumo de RAM estimado (~' + ramMB + ' MB); en teléfonos con poca memoria puede ir lento.');
    }

    if (pack.nativeBridge === 'ffmpeg') {
      if (env.ffmpeg && env.ffmpeg.available) {
        notes.push('FFmpeg nativo detectado en PC (' + (env.ffmpeg.version || 'disponible') + '): funciona rápido sin cargar WASM.');
      } else {
        notes.push('FFmpeg nativo no detectado en PC; habilitá Media Studio para procesar offline con FFmpeg WASM.');
      }
    }

    if (Array.isArray(pack.warnings)) {
      pack.warnings.forEach((w) => {
        if (w && warnings.indexOf(w) === -1) warnings.push(w);
      });
    }

    const level = blocked ? 'blocked' : (warnings.length > 0 ? 'warn' : 'ok');
    return {
      compatible: !blocked,
      level: level,
      warnings: warnings,
      notes: notes
    };
  }

  function packRamEstimateMb(pack) {
    if (!pack) return 64;
    return Number(pack.maxAndroidRamMb || pack.estimatedSizeMb || 64);
  }

  function buildConfirmInstallMessage(pack, compat) {
    const lines = [
      'Vas a instalar/actualizar el paquete opcional "' + (pack.displayName || pack.id) + '" v' + (pack.pinnedVersion || '1.0.0') + '.',
      'Tamaño estimado: ~' + (pack.estimatedSizeMb || 1) + ' MB · Licencia: ' + (pack.license || 'desconocida') + '.',
      'Se verificará firma Ed25519 y checksum SHA-256 antes de activar (cero CDN, versión previa protegida).'
    ];
    if (compat && Array.isArray(compat.warnings) && compat.warnings.length > 0) {
      lines.push('Advertencias: ' + compat.warnings.join(' '));
    }
    lines.push('¿Confirmás la descarga e instalación?');
    return lines.join('\n');
  }

  function buildConfirmEnableAndOpenMessage(pack) {
    const ramMb = packRamEstimateMb(pack);
    const sizeMb = Number(pack.estimatedSizeMb || 1);
    return [
      '"' + (pack.displayName || pack.id) + '" viene incluido de fábrica, pero está desactivado para mantener 0 MB de RAM al iniciar.',
      'Presupuesto estimado al habilitarlo: ~' + ramMb + ' MB RAM (~' + sizeMb + ' MB en disco, cero descargas externas).',
      'Podés deshabilitarlo en cualquier momento para liberar la memoria al instante.',
      '¿Querés habilitarlo y abrirlo ahora?'
    ].join('\n');
  }

  function createPacksClient(options) {
    const opts = options || {};
    const fetchImpl = opts.fetch || (typeof global.fetch === 'function' ? global.fetch.bind(global) : null);

    function resolveConfig() {
      const eng = global.__FG_ENGINE__ || null;
      const baseURL = opts.baseURL !== undefined
        ? String(opts.baseURL).replace(/\/+$/, '')
        : (eng && eng.baseURL ? String(eng.baseURL).replace(/\/+$/, '') : '');
      const token = opts.token !== undefined
        ? String(opts.token)
        : ((eng && eng.token) || global.__P2S_UI_TOKEN__ || '');
      const tokenHeader = opts.tokenHeader || (eng && eng.tokenHeader) || (baseURL ? 'X-Suiso-Token' : 'X-UI-Token');
      return { baseURL: baseURL, token: token, tokenHeader: tokenHeader };
    }

    function endpoint(path) {
      const cfg = resolveConfig();
      if (cfg.baseURL) return cfg.baseURL + path;
      return '/api' + path;
    }

    async function requestJSON(path, reqOpts) {
      if (!fetchImpl) throw new Error('fetch no disponible en este entorno');
      const cfg = resolveConfig();
      const o = Object.assign({ method: 'GET', headers: {} }, reqOpts || {});
      o.headers = Object.assign({}, o.headers || {});
      if (cfg.token) o.headers[cfg.tokenHeader] = cfg.token;
      if (o.body && typeof o.body === 'object' && !(o.body instanceof Uint8Array) && !(typeof Blob !== 'undefined' && o.body instanceof Blob)) {
        o.headers['Content-Type'] = 'application/json';
        o.body = JSON.stringify(o.body);
      }
      const res = await fetchImpl(endpoint(path), o);
      const ct = (res.headers && typeof res.headers.get === 'function' ? res.headers.get('content-type') : '') || '';
      const data = ct.includes('application/json') ? await res.json().catch(() => ({})) : await res.text().catch(() => '');
      if (!res.ok) {
        const err = new Error((data && data.error) || (typeof data === 'string' && data) || ('HTTP ' + res.status));
        err.status = res.status;
        err.code = (data && data.code) || '';
        err.payload = data;
        throw err;
      }
      return data;
    }

    function updateCacheFromResponse(res) {
      if (res && Array.isArray(res.packs)) {
        packStateCache.packs = res.packs;
        packStateCache.synced = true;
      }
      if (res && res.ffmpeg) {
        packStateCache.ffmpeg = res.ffmpeg;
      }
      syncSendToTargets(packStateCache.packs, packStateCache.ffmpeg);
      return res;
    }

    return {
      getConfig: resolveConfig,
      fetchCatalog: function () {
        return requestJSON('/packs/catalog', { method: 'GET' }).then(updateCacheFromResponse);
      },
      togglePack: function (id, enabled) {
        const cleanId = String(id || '').trim().toLowerCase();
        if (!PACK_ID_RE.test(cleanId)) {
          return Promise.reject(new Error('ID de paquete inválido: ' + id));
        }
        return requestJSON('/packs/toggle', {
          method: 'POST',
          body: { id: cleanId, enabled: Boolean(enabled) }
        }).then(updateCacheFromResponse);
      },
      installPack: function (id, indexUrl, confirm) {
        if (confirm !== true) {
          return Promise.reject(new Error('Confirmación explícita requerida (confirm: true) antes de instalar.'));
        }
        return requestJSON('/packs/install', {
          method: 'POST',
          body: { id: id, indexUrl: indexUrl || '', confirm: true }
        }).then(updateCacheFromResponse);
      },
      importZip: function (fileOrPath) {
        const p = typeof fileOrPath === 'string'
          ? requestJSON('/packs/import-zip', { method: 'POST', body: { zipPath: fileOrPath } })
          : requestJSON('/packs/import-zip', {
              method: 'POST',
              headers: { 'Content-Type': 'application/zip' },
              body: fileOrPath
            });
        return p.then(updateCacheFromResponse);
      },
      rollbackPack: function (id) {
        return requestJSON('/packs/rollback', {
          method: 'POST',
          body: { id: id }
        }).then(updateCacheFromResponse);
      },
      uninstallPack: function (id) {
        return requestJSON('/packs/uninstall', {
          method: 'POST',
          body: { id: id }
        }).then(updateCacheFromResponse);
      },
      packBaseUrl: function (id) {
        const cleanId = String(id || '').trim().toLowerCase();
        if (!PACK_ID_RE.test(cleanId)) {
          throw new Error('ID de paquete inválido: ' + id);
        }
        const cfg = resolveConfig();
        if (cfg.baseURL) {
          return cfg.baseURL + '/packs/serve/' + encodeURIComponent(cleanId) + '/';
        }
        return '/packs-serve/' + encodeURIComponent(cleanId) + '/';
      },
      packFileUrl: function (id, relPath) {
        const cleanId = String(id || '').trim().toLowerCase();
        if (!PACK_ID_RE.test(cleanId)) {
          throw new Error('ID de paquete inválido: ' + id);
        }
        const cleanRel = validateRelPackPath(relPath);
        const encodedRel = cleanRel.split('/').map(encodeURIComponent).join('/');
        const cfg = resolveConfig();
        const base = cfg.baseURL
          ? (cfg.baseURL + '/packs/serve/' + encodeURIComponent(cleanId) + '/' + encodedRel)
          : ('/packs-serve/' + encodeURIComponent(cleanId) + '/' + encodedRel);
        return cfg.token ? (base + '?t=' + encodeURIComponent(cfg.token)) : base;
      },
      ffmpegStatus: function () {
        return requestJSON('/packs/ffmpeg/status', { method: 'GET' });
      },
      ffmpegRun: function (req) {
        return requestJSON('/packs/ffmpeg/run', {
          method: 'POST',
          body: req
        });
      }
    };
  }

  function buildFFmpegRunPayload(opts) {
    const o = opts || {};
    const op = String(o.operation || '').trim().toLowerCase();
    if (FFMPEG_OPERATIONS.indexOf(op) === -1) {
      throw new Error('Operación FFmpeg inválida: ' + op);
    }
    const root = String(o.root || '').trim();
    const inputRel = validateRelPackPath(o.inputRel || '');
    if (!root) {
      throw new Error('Falta carpeta raíz (root) para FFmpeg.');
    }
    const payload = {
      root: root,
      operation: op,
      inputRel: inputRel
    };
    if (o.outputRel && String(o.outputRel).trim()) {
      const outRel = validateRelPackPath(o.outputRel);
      if (outRel.toLowerCase() === inputRel.toLowerCase()) {
        throw new Error('La salida nunca puede sobrescribir el archivo original.');
      }
      payload.outputRel = outRel;
    }
    if (op === 'trim') {
      if (o.startTime) payload.startTime = String(o.startTime).trim();
      if (o.duration) payload.duration = String(o.duration).trim();
      if (o.endTime) payload.endTime = String(o.endTime).trim();
      if (!payload.startTime && !payload.duration && !payload.endTime) {
        throw new Error('Recortar requiere tiempo de inicio, duración o fin.');
      }
    } else if (op === 'extract-audio') {
      payload.audioFormat = String(o.audioFormat || o.format || 'mp3').trim().toLowerCase();
    } else if (op === 'gif') {
      if (o.startTime) payload.startTime = String(o.startTime).trim();
      if (o.duration) payload.duration = String(o.duration).trim();
      payload.fps = Number(o.fps) || 12;
      payload.width = Number(o.width) || 480;
    } else if (op === 'compress') {
      payload.crf = Number(o.crf) || 28;
      payload.preset = String(o.preset || 'fast').trim().toLowerCase();
      if (o.width) payload.width = Number(o.width);
    } else if (op === 'convert') {
      const fmt = String(o.format || '').trim().toLowerCase();
      if (!fmt) throw new Error('Convertir requiere un formato de destino.');
      payload.format = fmt;
    }
    return payload;
  }

  class YjsRelayClient {
    constructor(options) {
      const opts = options || {};
      const eng = global.__FG_ENGINE__ || null;
      const resolvedBase = opts.baseURL !== undefined
        ? String(opts.baseURL || '')
        : (eng && eng.baseURL ? String(eng.baseURL) : (global.__P2S_UI_TOKEN__ ? '/api' : ''));
      this.baseURL = resolvedBase.replace(/\/+$/, '');
      this.docId = String(opts.docId || 'default').trim();
      this.token = opts.token !== undefined
        ? String(opts.token || '')
        : String((eng && eng.token) || global.__P2S_UI_TOKEN__ || '');
      this.tokenHeader = opts.tokenHeader || (eng && eng.tokenHeader) || (!eng && global.__P2S_UI_TOKEN__ ? 'X-UI-Token' : 'X-Suiso-Token');
      this.fetchImpl = opts.fetch || (typeof global.fetch === 'function' ? global.fetch.bind(global) : null);
      this.onUpdate = typeof opts.onUpdate === 'function' ? opts.onUpdate : () => {};
      this.onStatus = typeof opts.onStatus === 'function' ? opts.onStatus : () => {};
      this.since = Number(opts.since || 0);
      this.running = false;
      this._abort = null;
      this._timer = null;
    }

    _headers(extra) {
      const h = Object.assign({}, extra || {});
      if (this.token) h[this.tokenHeader] = this.token;
      return h;
    }

    _url(path) {
      return (this.baseURL || '') + path;
    }

    async pushUpdate(updateBytes) {
      if (!this.fetchImpl) throw new Error('fetch no disponible');
      const bytes = updateBytes instanceof Uint8Array ? updateBytes : new Uint8Array(updateBytes || []);
      const url = this._url('/yjs/update?doc=' + encodeURIComponent(this.docId));
      const res = await this.fetchImpl(url, {
        method: 'POST',
        headers: this._headers({ 'Content-Type': 'application/json' }),
        body: JSON.stringify({
          doc: this.docId,
          update: bytesToBase64(bytes)
        })
      });
      if (!res.ok) {
        const text = await res.text().catch(() => '');
        throw new Error('Error enviando actualización Yjs (HTTP ' + res.status + '): ' + text);
      }
      const data = await res.json().catch(() => ({}));
      if (typeof data.seq === 'number' && data.seq > this.since) {
        this.since = data.seq;
      }
      return data;
    }

    async pollOnce(signal) {
      if (!this.fetchImpl) throw new Error('fetch no disponible');
      const url = this._url('/yjs/updates?doc=' + encodeURIComponent(this.docId) + '&since=' + encodeURIComponent(String(this.since)));
      const res = await this.fetchImpl(url, {
        method: 'GET',
        headers: this._headers(),
        signal: signal
      });
      if (!res.ok) {
        throw new Error('Error consultando /yjs/updates (HTTP ' + res.status + ')');
      }
      const data = await res.json().catch(() => ({}));
      const list = Array.isArray(data.updates) ? data.updates : [];
      const applied = [];
      for (let i = 0; i < list.length; i++) {
        const item = list[i];
        const seq = typeof item.seq === 'number' ? item.seq : (this.since + 1);
        const rawB64 = typeof item === 'string' ? item : (item.data || item.update || item.payload || '');
        const bytes = base64ToBytes(rawB64);
        if (seq > this.since) this.since = seq;
        applied.push({ seq: seq, bytes: bytes });
        this.onUpdate(bytes, seq);
      }
      const topSeq = typeof data.lastSeq === 'number' ? data.lastSeq : data.seq;
      if (typeof topSeq === 'number' && topSeq > this.since) {
        this.since = topSeq;
      }
      this.onStatus({ connected: true, seq: this.since });
      return { seq: this.since, lastSeq: this.since, updates: applied };
    }

    start() {
      if (this.running) return;
      this.running = true;
      const loop = async () => {
        while (this.running) {
          this._abort = typeof AbortController === 'function' ? new AbortController() : null;
          try {
            await this.pollOnce(this._abort ? this._abort.signal : undefined);
          } catch (err) {
            if (!this.running) break;
            this.onStatus({ connected: false, seq: this.since, error: err && err.message ? err.message : String(err) });
            await new Promise((resolve) => {
              this._timer = setTimeout(resolve, 1200);
            });
          }
        }
      };
      loop();
    }

    stop() {
      this.running = false;
      if (this._abort) {
        try { this._abort.abort(); } catch (_) {}
        this._abort = null;
      }
      if (this._timer) {
        clearTimeout(this._timer);
        this._timer = null;
      }
      this.onStatus({ connected: false, seq: this.since });
    }
  }

  /**
   * Sesión CRDT real sobre Y.Doc sincronizada con YjsRelayClient.
   * Evita bucles de eco etiquetando las actualizaciones remotas con origin === 'remote'.
   */
  function createYjsCollabSession(Y, relay, callbacks) {
    if (!Y || typeof Y.Doc !== 'function' || typeof Y.applyUpdate !== 'function' || typeof Y.encodeStateAsUpdate !== 'function') {
      throw new Error('Librería Yjs no inicializada (falta Doc/applyUpdate/encodeStateAsUpdate).');
    }
    const cb = callbacks || {};
    const ydoc = new Y.Doc();
    const yMarkdown = ydoc.getText('markdown');
    const yKanban = ydoc.getArray('kanban');
    const yStrokes = ydoc.getArray('strokes');
    let destroyed = false;
    let pushChain = Promise.resolve();

    const onDocUpdate = (update, origin) => {
      if (destroyed || origin === 'remote') return;
      if (relay && typeof relay.pushUpdate === 'function') {
        const copy = update instanceof Uint8Array ? update : new Uint8Array(update);
        pushChain = pushChain
          .then(() => relay.pushUpdate(copy))
          .catch((err) => {
            if (typeof cb.onError === 'function') cb.onError(err);
          });
      }
    };
    ydoc.on('update', onDocUpdate);

    const notifyChange = () => {
      if (destroyed) return;
      if (typeof cb.onChange === 'function') {
        cb.onChange({
          markdown: yMarkdown.toString(),
          kanban: yKanban.toArray(),
          strokes: yStrokes.toArray()
        });
      }
    };

    if (typeof yMarkdown.observe === 'function') yMarkdown.observe(notifyChange);
    if (typeof yKanban.observe === 'function') yKanban.observe(notifyChange);
    if (typeof yStrokes.observe === 'function') yStrokes.observe(notifyChange);

    if (relay) {
      const prevOnUpdate = relay.onUpdate;
      relay.onUpdate = (bytes, seq) => {
        if (!destroyed && bytes && bytes.length > 0) {
          try {
            Y.applyUpdate(ydoc, bytes, 'remote');
          } catch (err) {
            if (typeof cb.onError === 'function') cb.onError(err);
          }
        }
        if (typeof prevOnUpdate === 'function') prevOnUpdate(bytes, seq);
      };
    }

    return {
      ydoc: ydoc,
      yMarkdown: yMarkdown,
      yKanban: yKanban,
      yStrokes: yStrokes,
      setMarkdown: function (nextText) {
        const target = String(nextText == null ? '' : nextText);
        const current = yMarkdown.toString();
        if (target === current) return;
        ydoc.transact(() => {
          if (current.length > 0) yMarkdown.delete(0, current.length);
          if (target.length > 0) yMarkdown.insert(0, target);
        }, 'local');
      },
      addKanbanCard: function (title, col) {
        const clean = String(title || '').trim();
        if (!clean) return null;
        const column = (col === 'doing' || col === 'done') ? col : 'todo';
        const card = {
          id: 'k-' + Date.now() + '-' + Math.floor(Math.random() * 10000),
          title: clean,
          col: column
        };
        ydoc.transact(() => {
          yKanban.push([card]);
        }, 'local');
        return card;
      },
      moveKanbanCard: function (cardId, nextCol) {
        if (nextCol !== 'todo' && nextCol !== 'doing' && nextCol !== 'done') return false;
        const arr = yKanban.toArray();
        const idx = arr.findIndex((c) => c && c.id === cardId);
        if (idx < 0) return false;
        const updated = Object.assign({}, arr[idx], { col: nextCol });
        ydoc.transact(() => {
          yKanban.delete(idx, 1);
          yKanban.insert(idx, [updated]);
        }, 'local');
        return true;
      },
      deleteKanbanCard: function (cardId) {
        const arr = yKanban.toArray();
        const idx = arr.findIndex((c) => c && c.id === cardId);
        if (idx < 0) return false;
        ydoc.transact(() => {
          yKanban.delete(idx, 1);
        }, 'local');
        return true;
      },
      addStroke: function (stroke) {
        if (!stroke || !Array.isArray(stroke.points) || stroke.points.length === 0) return;
        const clean = {
          id: String(stroke.id || ('st-' + Date.now() + '-' + Math.floor(Math.random() * 1000))),
          color: sanitizeColor(stroke.color, '#1675d1'),
          width: Math.max(1, Math.min(30, Number(stroke.width) || 3)),
          points: stroke.points.map((p) => [Math.round(Number(p[0]) || 0), Math.round(Number(p[1]) || 0)])
        };
        ydoc.transact(() => {
          yStrokes.push([clean]);
        }, 'local');
      },
      clearStrokes: function () {
        const len = yStrokes.length;
        if (len <= 0) return;
        ydoc.transact(() => {
          yStrokes.delete(0, len);
        }, 'local');
      },
      encodeSnapshot: function () {
        return Y.encodeStateAsUpdate(ydoc);
      },
      applyRemoteUpdate: function (bytes) {
        if (destroyed || !bytes || !bytes.length) return;
        Y.applyUpdate(ydoc, bytes, 'remote');
      },
      flush: function () {
        return pushChain;
      },
      getState: function () {
        return {
          markdown: yMarkdown.toString(),
          kanban: yKanban.toArray(),
          strokes: yStrokes.toArray()
        };
      },
      destroy: function () {
        if (destroyed) return;
        destroyed = true;
        if (relay && typeof relay.stop === 'function') relay.stop();
        try { ydoc.off('update', onDocUpdate); } catch (_) {}
        try { ydoc.destroy(); } catch (_) {}
      }
    };
  }

  // ============================================================================
  // 5. CARGA PEREZOSA DE ASSETS DE PACK + REGISTRO DE CICLO DE VIDA (TEARDOWN)
  // ============================================================================

  function registerActiveSuite(suiteId, controller) {
    if (!suiteId || !controller) return controller;
    if (!activeSuiteControllers.has(suiteId)) {
      activeSuiteControllers.set(suiteId, new Set());
    }
    const set = activeSuiteControllers.get(suiteId);
    const origDestroy = typeof controller.destroy === 'function' ? controller.destroy.bind(controller) : () => {};
    let cleaned = false;
    controller.destroy = () => {
      if (cleaned) return;
      cleaned = true;
      set.delete(controller);
      try { origDestroy(); } catch (_) {}
    };
    set.add(controller);
    return controller;
  }

  function destroySuite(suiteId) {
    let count = 0;
    const set = activeSuiteControllers.get(suiteId);
    if (set) {
      Array.from(set).forEach((ctrl) => {
        try { ctrl.destroy(); } catch (_) {}
        count += 1;
      });
      set.clear();
    }
    // Liberar hojas CSS del paquete si se inyectaron
    const styles = loadedStyleNodes.get(suiteId);
    if (styles) {
      styles.forEach((lnk) => {
        try { if (lnk.parentNode) lnk.parentNode.removeChild(lnk); } catch (_) {}
      });
      styles.clear();
    }
    // Limpiar caché de scripts del pack deshabilitado
    for (const key of Array.from(loadedScriptPromises.keys())) {
      if (key.startsWith(suiteId + ':')) {
        loadedScriptPromises.delete(key);
      }
    }
    return count;
  }

  function destroyAllSuites() {
    let total = 0;
    Array.from(activeSuiteControllers.keys()).forEach((id) => {
      total += destroySuite(id);
    });
    return total;
  }

  function loadPackScript(client, packId, relPath, doc, opts) {
    const url = client.packFileUrl(packId, relPath);
    if (opts && typeof opts.loadScript === 'function') {
      return Promise.resolve(opts.loadScript(url, packId, relPath));
    }
    const cacheKey = packId + ':' + relPath;
    if (loadedScriptPromises.has(cacheKey)) {
      return loadedScriptPromises.get(cacheKey);
    }
    const d = doc || global.document;
    if (!d || typeof d.createElement !== 'function' || !d.head) {
      return Promise.reject(new Error('DOM no disponible para cargar script local: ' + relPath));
    }
    const promise = new Promise((resolve, reject) => {
      const s = d.createElement('script');
      s.src = url;
      s.async = true;
      s.setAttribute('data-suiso-pack-script', packId);
      s.onload = () => resolve(url);
      s.onerror = () => {
        loadedScriptPromises.delete(cacheKey);
        reject(new Error('No se pudo cargar ' + relPath + ' desde el pack "' + packId + '". Verificá que esté habilitado.'));
      };
      d.head.appendChild(s);
    });
    loadedScriptPromises.set(cacheKey, promise);
    return promise;
  }

  function loadPackCSS(client, packId, relPath, doc, opts) {
    const url = client.packFileUrl(packId, relPath);
    if (opts && typeof opts.loadCSS === 'function') {
      return Promise.resolve(opts.loadCSS(url, packId, relPath));
    }
    const d = doc || global.document;
    if (!d || typeof d.createElement !== 'function' || !d.head) {
      return Promise.resolve(url);
    }
    if (!loadedStyleNodes.has(packId)) loadedStyleNodes.set(packId, new Set());
    const set = loadedStyleNodes.get(packId);
    for (const existing of set) {
      if (existing.getAttribute('data-suiso-pack-css') === relPath) return Promise.resolve(url);
    }
    return new Promise((resolve) => {
      const lnk = d.createElement('link');
      lnk.rel = 'stylesheet';
      lnk.href = url;
      lnk.setAttribute('data-suiso-pack-css', relPath);
      lnk.onload = () => resolve(url);
      lnk.onerror = () => resolve(url);
      d.head.appendChild(lnk);
      set.add(lnk);
    });
  }

  async function fetchPackAssetBlobUrl(client, packId, relPath, mime, opts) {
    const url = client.packFileUrl(packId, relPath);
    const fetchImpl = (opts && opts.fetch) || global.fetch.bind(global);
    const cfg = client.getConfig ? client.getConfig() : {};
    const headers = {};
    if (cfg.token) headers[cfg.tokenHeader || 'X-UI-Token'] = cfg.token;
    const res = await fetchImpl(url, { headers: headers, cache: 'no-store' });
    if (!res.ok) {
      throw new Error('No se pudo cargar recurso del pack ' + packId + '/' + relPath + ' (HTTP ' + res.status + ')');
    }
    const buf = await res.arrayBuffer();
    const blob = new Blob([buf], { type: mime || 'application/octet-stream' });
    const objUrl = URL.createObjectURL(blob);
    return {
      url: objUrl,
      revoke: () => { try { URL.revokeObjectURL(objUrl); } catch (_) {} }
    };
  }

  async function createTokenizedWorkerBlobUrl(client, packId, relPath, opts) {
    const url = client.packFileUrl(packId, relPath);
    const fetchImpl = (opts && opts.fetch) || global.fetch.bind(global);
    const cfg = client.getConfig ? client.getConfig() : {};
    const headers = {};
    if (cfg.token) headers[cfg.tokenHeader || 'X-UI-Token'] = cfg.token;
    const res = await fetchImpl(url, { headers: headers, cache: 'no-store' });
    if (!res.ok) {
      throw new Error('No se pudo cargar worker local ' + packId + '/' + relPath + ' (HTTP ' + res.status + ')');
    }
    const code = await res.text();
    const pageOrigin = (global.location && global.location.origin) ? global.location.origin : '';
    const preamble = [
      '(function(){',
      '  var __tok = ' + JSON.stringify(cfg.token || '') + ';',
      '  var __hdr = ' + JSON.stringify(cfg.tokenHeader || 'X-UI-Token') + ';',
      '  var __base = ' + JSON.stringify(cfg.baseURL || '') + ';',
      '  var __origin = ' + JSON.stringify(pageOrigin) + ';',
      '  function __rewrite(u){',
      '    try{',
      '      var s = typeof u === "string" ? u : (u && u.url ? u.url : "");',
      '      if(!s || !__tok) return s;',
      '      var p = new URL(s, __origin || "http://127.0.0.1");',
      '      if(!__base && __origin && p.origin === __origin && p.pathname.indexOf("/packs-serve/") === 0 && !p.searchParams.has("t")){',
      '        p.searchParams.set("t", __tok);',
      '        return p.toString();',
      '      }',
      '      return s;',
      '    }catch(_){ return u; }',
      '  }',
      '  var __origFetch = self.fetch;',
      '  if(typeof __origFetch === "function"){',
      '    self.fetch = function(input, init){',
      '      var rawUrl = typeof input === "string" ? input : (input && input.url ? input.url : "");',
      '      var nextUrl = __rewrite(rawUrl);',
      '      var opts = init ? Object.assign({}, init) : {};',
      '      if(__tok && ((__base && nextUrl.indexOf(__base) === 0) || (!__base && nextUrl.indexOf("/packs-serve/") >= 0))){',
      '        var h = new Headers(opts.headers || (input && input.headers) || {});',
      '        if(!h.has(__hdr)) h.set(__hdr, __tok);',
      '        opts.headers = h;',
      '      }',
      '      if(typeof input === "string") return __origFetch.call(this, nextUrl, opts);',
      '      if(nextUrl !== rawUrl) return __origFetch.call(this, new Request(nextUrl, input), opts);',
      '      return __origFetch.call(this, input, opts);',
      '    };',
      '  }',
      '  var __origImport = self.importScripts;',
      '  if(typeof __origImport === "function"){',
      '    self.importScripts = function(){',
      '      var args = Array.prototype.map.call(arguments, __rewrite);',
      '      return __origImport.apply(this, args);',
      '    };',
      '  }',
      '})();\n'
    ].join('\n');
    const blob = new Blob([preamble, code], { type: 'application/javascript' });
    const objUrl = URL.createObjectURL(blob);
    return {
      url: objUrl,
      revoke: () => { try { URL.revokeObjectURL(objUrl); } catch (_) {} }
    };
  }

  // ============================================================================
  // 6. BADGES Y CENTRO DE PACKS (INCLUIDOS DE FÁBRICA, DESACTIVADOS 0 MB RAM)
  // ============================================================================

  function statusBadgeFor(pack) {
    if (pack.revoked) {
      return { text: 'Revocado', cls: 'status-pill err' };
    }
    if (pack.installed && pack.verifyError) {
      return { text: 'Verificación fallida', cls: 'status-pill err' };
    }
    if (pack.installed && pack.enabled) {
      return { text: 'Activo (~' + packRamEstimateMb(pack) + ' MB RAM)', cls: 'status-pill ok' };
    }
    if (pack.installed && !pack.enabled) {
      return { text: 'Incluido · Desactivado (0 MB RAM)', cls: 'status-pill' };
    }
    return { text: 'Disponible', cls: 'status-pill' };
  }

  async function renderPackCenter(container, options) {
    if (!container) throw new Error('Se requiere un contenedor DOM para Centro de Packs.');
    const opts = options || {};
    const doc = opts.document || container.ownerDocument || global.document;
    const client = opts.client || createPacksClient(opts);
    const confirmFn = typeof opts.confirm === 'function'
      ? opts.confirm
      : (msg) => Promise.resolve(typeof global.confirm === 'function' ? global.confirm(msg) : false);
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    const onOpenSuite = typeof opts.onOpenSuite === 'function'
      ? opts.onOpenSuite
      : (suiteId, pack, state) => openSuite(suiteId, container, Object.assign({}, opts, {
          client: client,
          pack: pack,
          ffmpeg: state && state.ffmpeg ? state.ffmpeg : opts.ffmpeg,
          onOpenPackCenter: () => renderPackCenter(container, opts)
        }));

    let catalogState = {
      packs: OFFICIAL_PACKS.map((p) => Object.assign({ installed: true, verified: true, bundled: true, enabled: false }, p)),
      ffmpeg: opts.ffmpeg || { available: false },
      indexUrl: opts.indexUrl || '',
      filter: 'all' // 'all' | 'enabled' | 'disabled'
    };

    const root = el(doc, 'div', { className: 'ex-mode-card suiso-packs-center', 'data-suiso-packs-center': '1' });
    const summaryBar = el(doc, 'div', { className: 'suiso-packs-summary' });
    const filterBar = el(doc, 'div', { className: 'v-toolbar suiso-packs-filters', role: 'group', 'aria-label': 'Filtrar packs' });
    const statusBanner = el(doc, 'div', {
      className: 'info-note',
      textContent: 'Todos los packs ya vienen instalados de fábrica (sin descargar nada), pero arrancan apagados para no consumir RAM. Tocá Habilitar → Abrir; cuando termines, Deshabilitar libera la memoria.'
    });
    const listWrap = el(doc, 'div', { className: 'suiso-packs-list' });
    const advBody = el(doc, 'div', { className: 'suiso-packs-adv-body' });

    const indexInput = el(doc, 'input', {
      type: 'url',
      className: 'aero-input sm',
      value: catalogState.indexUrl,
      placeholder: 'URL de índice firmado packs-index.json (opcional)',
      'aria-label': 'URL de índice firmado packs-index.json'
    });
    indexInput.oninput = () => {
      catalogState.indexUrl = indexInput.value.trim();
    };

    const hiddenZipInput = el(doc, 'input', {
      type: 'file',
      accept: '.zip,application/zip',
      className: 'hidden',
      'aria-label': 'Importar paquete .zip offline'
    });
    hiddenZipInput.onchange = async () => {
      const file = hiddenZipInput.files && hiddenZipInput.files[0];
      if (!file) return;
      try {
        statusBanner.textContent = 'Verificando firma Ed25519 y SHA-256 de ' + (file.name || 'paquete.zip') + '…';
        const res = await client.importZip(file);
        if (res && Array.isArray(res.packs)) catalogState.packs = res.packs;
        statusBanner.textContent = 'Paquete importado y verificado correctamente: ' + (res.manifest ? res.manifest.id + '@' + res.manifest.version : 'OK');
        notify(statusBanner.textContent);
        renderAll();
      } catch (err) {
        statusBanner.textContent = 'Error importando .zip: ' + err.message;
        notify(statusBanner.textContent);
      } finally {
        hiddenZipInput.value = '';
      }
    };

    async function refreshCatalog() {
      try {
        const res = await client.fetchCatalog();
        if (res && Array.isArray(res.packs) && res.packs.length > 0) {
          catalogState.packs = res.packs;
        }
        if (res && res.ffmpeg) {
          catalogState.ffmpeg = res.ffmpeg;
        }
      } catch (err) {
        statusBanner.textContent = 'Catálogo local sin conexión al demonio (' + err.message + '). Mostrando especificaciones offline.';
      }
      renderAll();
    }

    async function handleToggle(pack, targetEnabled) {
      try {
        if (!targetEnabled) {
          destroySuite(pack.id);
        }
        statusBanner.textContent = targetEnabled
          ? ('Habilitando ' + (pack.displayName || pack.id) + '…')
          : ('Deshabilitando ' + (pack.displayName || pack.id) + ' y liberando RAM…');
        const res = await client.togglePack(pack.id, targetEnabled);
        if (res && Array.isArray(res.packs)) {
          catalogState.packs = res.packs;
        } else {
          pack.enabled = targetEnabled;
        }
        statusBanner.textContent = targetEnabled
          ? ((pack.displayName || pack.id) + ' habilitado (sin descargas externas).')
          : ((pack.displayName || pack.id) + ' deshabilitado · RAM liberada (0 MB RAM).');
        notify(statusBanner.textContent);
        renderAll();
        return (res && res.pack) || catalogState.packs.find((p) => p.id === pack.id) || pack;
      } catch (err) {
        statusBanner.textContent = 'No se pudo cambiar estado de ' + pack.id + ': ' + err.message;
        notify(statusBanner.textContent);
        return null;
      }
    }

    function renderSummary() {
      clearNode(summaryBar);
      const enabledCount = catalogState.packs.filter((p) => p.installed && p.enabled).length;
      const disabledCount = catalogState.packs.length - enabledCount;
      const estRam = catalogState.packs
        .filter((p) => p.installed && p.enabled)
        .reduce((acc, p) => acc + packRamEstimateMb(p), 0);
      summaryBar.appendChild(el(doc, 'strong', {
        'data-packs-counter': '1',
        textContent: enabledCount + ' de ' + catalogState.packs.length + ' activos · RAM estimada: ' + (enabledCount ? ('~' + estRam + ' MB RAM') : '0 MB RAM (apagados)')
      }));
      summaryBar.appendChild(el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        'data-action': 'refresh',
        textContent: 'Actualizar estado',
        onclick: refreshCatalog
      }));

      clearNode(filterBar);
      [
        ['all', 'Todos (' + catalogState.packs.length + ')'],
        ['enabled', 'Activos (' + enabledCount + ')'],
        ['disabled', 'Apagados (' + disabledCount + ')']
      ].forEach(([fid, lbl]) => {
        filterBar.appendChild(el(doc, 'button', {
          type: 'button',
          className: catalogState.filter === fid ? 'pill-btn blue sm' : 'pill-btn silver sm',
          'data-pack-filter': fid,
          textContent: lbl,
          onclick: () => {
            catalogState.filter = fid;
            renderSummary();
            renderCards();
          }
        }));
      });
    }

    function renderCards() {
      clearNode(listWrap);
      const filteredPacks = catalogState.packs.filter((pack) => {
        const on = Boolean(pack.installed && pack.enabled && !pack.revoked && !pack.verifyError);
        if (catalogState.filter === 'enabled') return on;
        if (catalogState.filter === 'disabled') return !on;
        return true;
      });
      if (filteredPacks.length === 0) {
        listWrap.appendChild(el(doc, 'div', {
          className: 'v-subpanel muted-note',
          textContent: catalogState.filter === 'enabled'
            ? 'No tenés ningún pack activo ahora (0 MB RAM en uso). Tocá «Todos» o «Apagados» para habilitar uno.'
            : 'Todos los packs están activos en este momento.'
        }));
        return;
      }
      filteredPacks.forEach((pack) => {
        const badge = statusBadgeFor(pack);
        const compat = checkEnvironmentCompatibility(pack, Object.assign({}, opts.env, { ffmpeg: catalogState.ffmpeg }));
        const isEnabled = Boolean(pack.installed && pack.enabled && !pack.revoked && !pack.verifyError);
        const isBundledDisabled = Boolean(pack.installed && !pack.enabled && !pack.revoked && !pack.verifyError);
        const canNativeMedia = pack.id === 'media-studio' && catalogState.ffmpeg && catalogState.ffmpeg.available;
        const uxMeta = PACK_UX_META[pack.id] || null;
        const ramLabel = isEnabled
          ? ('~' + packRamEstimateMb(pack) + ' MB RAM')
          : '0 MB RAM (apagado)';

        const card = el(doc, 'section', {
          className: 'suiso-pack-card' + (isEnabled ? ' is-enabled' : ''),
          'data-pack-id': pack.id,
          'data-pack-enabled': isEnabled ? 'true' : 'false'
        });

        const header = el(doc, 'div', { className: 'suiso-pack-card-head' }, [
          el(doc, 'div', {}, [
            el(doc, 'span', { className: 'suiso-pack-title', textContent: pack.displayName || pack.id }),
            el(doc, 'span', {
              className: 'suiso-pack-meta',
              textContent: 'v' + (pack.installedVersion || pack.pinnedVersion || '') + ' · ~' + (pack.estimatedSizeMb || 1) + ' MB disco · ' + ramLabel + ' · ' + (pack.license || '')
            })
          ]),
          el(doc, 'span', { className: badge.cls, 'data-pack-status': pack.id, textContent: badge.text })
        ]);

        const desc = el(doc, 'p', { className: 'muted-note', textContent: pack.purpose || '' });
        const whenNote = uxMeta && uxMeta.whenToUse
          ? el(doc, 'div', { className: 'suiso-pack-when', 'data-pack-when': pack.id, textContent: 'Cuándo usarlo: ' + uxMeta.whenToUse })
          : null;

        const capsRow = el(doc, 'div', { className: 'suiso-pack-caps' },
          (pack.capabilities || []).map((cap) => el(doc, 'span', { className: 'suiso-pack-cap-chip', textContent: cap }))
        );

        const notices = [];
        if (pack.revoked) {
          notices.push(el(doc, 'div', { className: 'aero-callout-red', textContent: 'Revocado: ' + (pack.revokedReason || 'versión bloqueada por seguridad') }));
        }
        if (pack.verifyError && !pack.revoked) {
          notices.push(el(doc, 'div', { className: 'aero-callout-red', textContent: 'Verificación fallida: ' + pack.verifyError }));
        }
        compat.warnings.forEach((w) => {
          notices.push(el(doc, 'div', { className: 'info-note', textContent: 'Aviso: ' + w }));
        });
        compat.notes.forEach((n) => {
          notices.push(el(doc, 'div', { className: 'muted-note', textContent: n }));
        });

        const actions = el(doc, 'div', { className: 'suiso-pack-actions' });

        if (pack.installed) {
          const btnToggle = el(doc, 'button', {
            type: 'button',
            className: isEnabled ? 'pill-btn silver sm suiso-pack-disable-btn' : 'pill-btn blue sm',
            'data-action': 'toggle',
            'data-target-enabled': isEnabled ? 'false' : 'true',
            textContent: isEnabled ? 'Deshabilitar' : 'Habilitar',
            disabled: Boolean(pack.revoked || pack.verifyError || (!isEnabled && !compat.compatible)),
            onclick: () => handleToggle(pack, !isEnabled)
          });
          actions.appendChild(btnToggle);
        }

        const btnOpen = el(doc, 'button', {
          type: 'button',
          className: (isEnabled || canNativeMedia) ? 'pill-btn green sm' : 'pill-btn silver sm',
          'data-action': 'open',
          textContent: 'Abrir',
          onclick: async () => {
            if (isEnabled || canNativeMedia) {
              onOpenSuite(pack.id, pack, catalogState);
              return;
            }
            if (isBundledDisabled) {
              const ok = await confirmFn(buildConfirmEnableAndOpenMessage(pack));
              if (!ok) return;
              const updated = await handleToggle(pack, true);
              if (updated && updated.enabled) {
                onOpenSuite(pack.id, updated, catalogState);
              }
              return;
            }
            onOpenSuite(pack.id, pack, catalogState);
          }
        });
        actions.appendChild(btnOpen);

        card.appendChild(header);
        card.appendChild(desc);
        if (whenNote) card.appendChild(whenNote);
        if (capsRow.childNodes.length > 0) card.appendChild(capsRow);
        notices.forEach((n) => card.appendChild(n));
        card.appendChild(actions);
        listWrap.appendChild(card);
      });
    }

    function renderAdvancedSection() {
      clearNode(advBody);
      const topTools = el(doc, 'div', { className: 'v-toolbar' }, [
        indexInput,
        el(doc, 'button', {
          type: 'button',
          className: 'pill-btn blue sm',
          'data-action': 'import-zip-global',
          textContent: 'Importar .zip offline',
          onclick: () => {
            if (typeof hiddenZipInput.click === 'function') hiddenZipInput.click();
          }
        }),
        hiddenZipInput
      ]);
      advBody.appendChild(topTools);

      catalogState.packs.forEach((pack) => {
        const compat = checkEnvironmentCompatibility(pack, Object.assign({}, opts.env, { ffmpeg: catalogState.ffmpeg }));
        const btnInstall = el(doc, 'button', {
          type: 'button',
          className: 'pill-btn silver sm',
          'data-action': 'install',
          'data-pack-target': pack.id,
          textContent: pack.installed ? 'Actualizar' : 'Instalar (con confirmación)',
          disabled: !compat.compatible,
          onclick: async () => {
            const approved = await confirmFn(buildConfirmInstallMessage(pack, compat));
            if (!approved) {
              statusBanner.textContent = 'Instalación cancelada por el usuario (' + pack.id + ').';
              return;
            }
            const url = (catalogState.indexUrl || indexInput.value || '').trim();
            if (!url) {
              statusBanner.textContent = 'Ingresá la URL de packs-index.json firmado o usá "Importar .zip offline".';
              notify(statusBanner.textContent);
              return;
            }
            try {
              statusBanner.textContent = 'Descargando y verificando firma Ed25519 de ' + pack.id + '…';
              const res = await client.installPack(pack.id, url, true);
              if (res && Array.isArray(res.packs)) catalogState.packs = res.packs;
              statusBanner.textContent = 'Instalado y verificado: ' + pack.id + ' v' + (res.manifest ? res.manifest.version : pack.pinnedVersion);
              notify(statusBanner.textContent);
              renderAll();
            } catch (err) {
              statusBanner.textContent = 'No se pudo instalar ' + pack.id + ': ' + err.message;
              notify(statusBanner.textContent);
            }
          }
        });

        const btnRollback = el(doc, 'button', {
          type: 'button',
          className: 'pill-btn silver sm',
          'data-action': 'rollback',
          'data-pack-target': pack.id,
          textContent: pack.previousVersion ? ('Rollback v' + pack.previousVersion) : 'Rollback',
          disabled: !(pack.canRollback && pack.previousVersion),
          onclick: async () => {
            const ok = await confirmFn('¿Restaurar ' + pack.id + ' a la versión anterior verificada v' + pack.previousVersion + '?');
            if (!ok) return;
            try {
              destroySuite(pack.id);
              const res = await client.rollbackPack(pack.id);
              if (res && Array.isArray(res.packs)) catalogState.packs = res.packs;
              statusBanner.textContent = 'Rollback completado en ' + pack.id + ' -> v' + (res.manifest ? res.manifest.version : pack.previousVersion);
              notify(statusBanner.textContent);
              renderAll();
            } catch (err) {
              statusBanner.textContent = 'Error en rollback: ' + err.message;
              notify(statusBanner.textContent);
            }
          }
        });

        const btnUninstall = el(doc, 'button', {
          type: 'button',
          className: 'pill-btn silver sm',
          'data-action': 'uninstall',
          'data-pack-target': pack.id,
          textContent: pack.bundled ? 'Restaurar fábrica' : 'Desinstalar',
          disabled: !pack.installed,
          onclick: async () => {
            const ok = await confirmFn('¿Eliminar la versión de usuario de "' + (pack.displayName || pack.id) + '"? Tus archivos personales no se tocan.');
            if (!ok) return;
            try {
              destroySuite(pack.id);
              const res = await client.uninstallPack(pack.id);
              if (res && Array.isArray(res.packs)) catalogState.packs = res.packs;
              statusBanner.textContent = 'Paquete actualizado/desinstalado: ' + pack.id;
              notify(statusBanner.textContent);
              renderAll();
            } catch (err) {
              statusBanner.textContent = 'Error desinstalando: ' + err.message;
              notify(statusBanner.textContent);
            }
          }
        });

        const row = el(doc, 'div', { className: 'suiso-packs-adv-row', 'data-adv-pack': pack.id }, [
          el(doc, 'span', { textContent: (pack.displayName || pack.id) + ' (v' + (pack.installedVersion || pack.pinnedVersion || '') + ')' }),
          el(doc, 'div', { className: 'v-toolbar' }, [btnInstall, btnRollback, btnUninstall])
        ]);
        advBody.appendChild(row);
      });
    }

    function renderAll() {
      renderSummary();
      renderCards();
      renderAdvancedSection();
    }

    const head = el(doc, 'div', { className: 'ex-mode-head' }, [
      el(doc, 'h3', { textContent: 'Centro de Packs Integrados' }),
      el(doc, 'span', { className: 'status-pill ok', textContent: 'Ed25519 + SHA-256 · 0 MB RAM inactivos · Cero CDN' })
    ]);

    const advancedDetails = el(doc, 'details', { className: 'suiso-packs-advanced', 'data-packs-advanced': '1' }, [
      el(doc, 'summary', { textContent: 'Opciones avanzadas (actualizar / importar .zip / rollback)' }),
      advBody
    ]);

    clearNode(container);
    root.appendChild(head);
    root.appendChild(statusBanner);
    root.appendChild(summaryBar);
    root.appendChild(filterBar);
    root.appendChild(listWrap);
    root.appendChild(advancedDetails);
    container.appendChild(root);

    if (opts.initialCatalog) {
      if (Array.isArray(opts.initialCatalog.packs)) catalogState.packs = opts.initialCatalog.packs;
      if (opts.initialCatalog.ffmpeg) catalogState.ffmpeg = opts.initialCatalog.ffmpeg;
      renderAll();
    } else if (opts.skipInitialFetch) {
      renderAll();
    } else {
      await refreshCatalog();
    }

    return {
      refresh: refreshCatalog,
      getState: () => catalogState
    };
  }

  // ============================================================================
  // 7. LANZADOR DE SUITES + 1-CLIC "HABILITAR Y ABRIR" + OVERLAY AERO
  // ============================================================================

  async function openSuite(suiteId, container, options) {
    if (!container) throw new Error('Se requiere contenedor DOM para abrir suite.');
    const opts = options || {};
    const doc = opts.document || container.ownerDocument || global.document;
    const client = opts.client || createPacksClient(opts);
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    const openPackCenterFn = typeof opts.onOpenPackCenter === 'function'
      ? opts.onOpenPackCenter
      : () => renderPackCenter(container, opts);

    if (typeof container._suisoSuiteCleanup === 'function') {
      try { container._suisoSuiteCleanup(); } catch (_) {}
      container._suisoSuiteCleanup = null;
    }

    let pack = opts.pack || null;
    let ffmpeg = opts.ffmpeg || null;
    if (!pack && !opts.skipCatalogFetch) {
      try {
        const cat = await client.fetchCatalog();
        if (cat && Array.isArray(cat.packs)) {
          pack = cat.packs.find((p) => p.id === suiteId) || null;
        }
        if (cat && cat.ffmpeg) ffmpeg = cat.ffmpeg;
      } catch (_) {}
    }
    if (!pack) {
      const base = OFFICIAL_PACKS.find((p) => p.id === suiteId);
      pack = base ? Object.assign({ installed: false, verified: false, enabled: false }, base) : null;
    }
    if (!pack) {
      clearNode(container);
      container.appendChild(el(doc, 'div', { className: 'v-subpanel', textContent: 'Suite desconocida: ' + suiteId }));
      return { mounted: false, reason: 'unknown_suite', destroy: () => {} };
    }

    const canRunNativeMedia = suiteId === 'media-studio' && ffmpeg && ffmpeg.available;
    const isInstalledVerified = Boolean(pack.installed && pack.verified && !pack.revoked && !pack.verifyError);
    // Compatibilidad: si el llamador pasa explicitamente pack sin campo `enabled` en tests antiguos,
    // respetamos enabled === false como desactivado; cuando `enabled` no está definido, se trata como desactivado por defecto.
    const isEnabled = Boolean(pack.enabled === true);

    if (isInstalledVerified && !isEnabled && !canRunNativeMedia) {
      clearNode(container);
      const ramMb = packRamEstimateMb(pack);
      const enableAndOpen = async () => {
        try {
          const res = await client.togglePack(pack.id, true);
          const nextPack = (res && res.pack) ||
            (res && Array.isArray(res.packs) && res.packs.find((p) => p.id === pack.id)) ||
            Object.assign({}, pack, { enabled: true });
          notify((pack.displayName || pack.id) + ' habilitado.');
          return openSuite(suiteId, container, Object.assign({}, opts, {
            client: client,
            pack: nextPack,
            ffmpeg: ffmpeg
          }));
        } catch (err) {
          statusMsg.textContent = 'No se pudo habilitar ' + pack.id + ': ' + err.message;
          notify(statusMsg.textContent);
          return { mounted: false, reason: 'enable_failed', error: err.message, destroy: () => {} };
        }
      };

      const statusMsg = el(doc, 'div', {
        className: 'info-note',
        textContent: 'Este módulo viene incluido de fábrica (sin descargas externas) pero permanece desactivado para mantener 0 MB de RAM al iniciar. Al habilitarlo usará ~' + ramMb + ' MB de RAM; podés deshabilitarlo después en 1 clic.'
      });
      const btnEnableOpen = el(doc, 'button', {
        type: 'button',
        className: 'pill-btn blue sm',
        'data-action': 'enable-and-open',
        textContent: 'Habilitar ' + (pack.displayName || pack.id) + ' (~' + ramMb + ' MB RAM) y abrir',
        onclick: enableAndOpen
      });
      const btnCenter = el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        'data-action': 'open-pack-center',
        textContent: 'Ir al Centro de Packs',
        onclick: () => openPackCenterFn(pack.id)
      });

      const disabledCard = el(doc, 'section', {
        className: 'ex-mode-card suiso-suite-disabled',
        'data-suite-disabled': pack.id
      }, [
        el(doc, 'div', { className: 'ex-mode-head' }, [
          el(doc, 'h3', { textContent: (pack.displayName || pack.id) + ' — Desactivado (0 MB RAM)' }),
          el(doc, 'span', { className: 'status-pill', textContent: 'Incluido · ~' + ramMb + ' MB RAM' })
        ]),
        el(doc, 'p', { textContent: pack.purpose || '' }),
        statusMsg,
        el(doc, 'div', { className: 'v-toolbar' }, [btnEnableOpen, btnCenter])
      ]);
      container.appendChild(disabledCard);
      return { mounted: false, reason: 'disabled', pack: pack, enableAndOpen: enableAndOpen, destroy: () => {} };
    }

    if (!isInstalledVerified && !canRunNativeMedia) {
      clearNode(container);
      const notInstalled = el(doc, 'section', {
        className: 'ex-mode-card suiso-suite-missing',
        'data-suite-missing': pack.id
      }, [
        el(doc, 'div', { className: 'ex-mode-head' }, [
          el(doc, 'h3', { textContent: (pack.displayName || pack.id) + ' — Paquete no instalado' }),
          el(doc, 'span', { className: 'status-pill', textContent: 'Opcional · ~' + (pack.estimatedSizeMb || 1) + ' MB' })
        ]),
        el(doc, 'p', { textContent: pack.purpose || '' }),
        el(doc, 'div', {
          className: 'info-note',
          textContent: pack.revoked
            ? ('La versión instalada fue revocada (' + (pack.revokedReason || 'seguridad') + '). Abrí el Centro de Packs para actualizar o volver a una versión segura.')
            : ('Este módulo pesado no está disponible en disco todavía (licencia ' + (pack.license || '') + '). Abrí el Centro de Packs para habilitarlo o importar su .zip firmado con Ed25519.')
        }),
        el(doc, 'div', { className: 'v-toolbar' }, [
          el(doc, 'button', {
            type: 'button',
            className: 'pill-btn blue sm',
            'data-action': 'open-pack-center',
            textContent: 'Abrir Centro de Packs',
            onclick: () => openPackCenterFn(pack.id)
          })
        ])
      ]);
      container.appendChild(notInstalled);
      return { mounted: false, reason: pack.revoked ? 'revoked' : 'not_installed', pack: pack, destroy: () => {} };
    }

    clearNode(container);
    const runtimeSpec = PACK_RUNTIME_ASSETS[suiteId] || {};
    const entryRel = pack.entryFile || runtimeSpec.script || runtimeSpec.hostHtml || 'index.js';
    const entryUrl = (isInstalledVerified && isEnabled) ? client.packFileUrl(pack.id, entryRel) : '';
    const wrapper = el(doc, 'section', {
      className: 'ex-mode-card suiso-suite-host',
      'data-suite-id': pack.id,
      'data-pack-entry': entryUrl
    });

    const disableBtn = (isInstalledVerified && isEnabled)
      ? el(doc, 'button', {
          type: 'button',
          className: 'pill-btn silver sm suiso-pack-disable-btn',
          'data-action': 'disable-from-suite',
          textContent: 'Deshabilitar y liberar RAM',
          onclick: async () => {
            destroySuite(pack.id);
            try {
              await client.togglePack(pack.id, false);
              notify((pack.displayName || pack.id) + ' deshabilitado · RAM liberada.');
            } catch (err) {
              notify('Error deshabilitando: ' + err.message);
            }
            if (typeof opts.onCloseOverlay === 'function') opts.onCloseOverlay();
            else openPackCenterFn(pack.id);
          }
        })
      : null;

    const headerBtns = [];
    if (disableBtn) headerBtns.push(disableBtn);
    headerBtns.push(el(doc, 'button', {
      type: 'button',
      className: 'pill-btn silver sm',
      textContent: 'Volver al Centro de Packs',
      onclick: () => {
        if (controller && typeof controller.destroy === 'function') controller.destroy();
        openPackCenterFn(pack.id);
      }
    }));

    const header = el(doc, 'div', { className: 'ex-mode-head' }, [
      el(doc, 'div', {}, [
        el(doc, 'h3', { textContent: pack.displayName || pack.id }),
        el(doc, 'span', {
          className: 'muted-note',
          textContent: (isInstalledVerified && isEnabled)
            ? ('Verificado Ed25519 · v' + (pack.installedVersion || pack.pinnedVersion) + ' · ~' + packRamEstimateMb(pack) + ' MB RAM · ' + (pack.license || ''))
            : 'Modo puente FFmpeg nativo en PC (sin cargar WASM)'
        })
      ]),
      el(doc, 'div', { className: 'v-toolbar' }, headerBtns)
    ]);
    wrapper.appendChild(header);

    const suiteUx = PACK_UX_META[pack.id];
    if (suiteUx && suiteUx.steps) {
      wrapper.appendChild(el(doc, 'div', {
        className: 'info-note suiso-suite-howto',
        'data-suite-howto': pack.id,
        textContent: 'Cómo usarlo: ' + suiteUx.steps
      }));
    }

    let controller = { mounted: true, suiteId: pack.id, entryUrl: entryUrl, destroy: () => {} };
    switch (suiteId) {
      case 'ocr-studio':
        controller = Object.assign(controller, mountOCRStudio(doc, wrapper, pack, entryUrl, client, opts));
        break;
      case 'media-studio':
        controller = Object.assign(controller, mountMediaStudio(doc, wrapper, pack, entryUrl, client, ffmpeg, opts));
        break;
      case 'audio-studio':
        controller = Object.assign(controller, mountAudioStudio(doc, wrapper, pack, entryUrl, client, opts));
        break;
      case 'code-studio':
        controller = Object.assign(controller, mountCodeStudio(doc, wrapper, pack, entryUrl, client, opts));
        break;
      case 'web-studio':
        controller = Object.assign(controller, mountWebStudio(doc, wrapper, pack, entryUrl, client, opts));
        break;
      case 'diagram-studio':
        controller = Object.assign(controller, mountDiagramStudio(doc, wrapper, pack, entryUrl, client, opts));
        break;
      case 'collab-yjs':
        controller = Object.assign(controller, mountCollabYjsStudio(doc, wrapper, pack, entryUrl, client, opts));
        break;
      case 'office-wasm':
        controller = Object.assign(controller, mountOfficeWasmStudio(doc, wrapper, pack, entryUrl, client, opts));
        break;
      default:
        wrapper.appendChild(el(doc, 'div', { className: 'v-subpanel', textContent: 'Host listo en ' + entryUrl }));
    }

    registerActiveSuite(pack.id, controller);
    container._suisoSuiteCleanup = () => controller.destroy();
    container.appendChild(wrapper);
    return controller;
  }

  /**
   * Abre cualquier suite en un modal/overlay Frutiger Aero dedicado desde cualquier
   * visor, editor, sala compartida o menú "Enviar a…" sin perder el contexto actual.
   */
  async function openSuiteOverlay(suiteId, options) {
    const opts = options || {};
    const doc = opts.document || global.document;
    if (!doc || !doc.body) {
      throw new Error('DOM no disponible para abrir overlay de suite.');
    }
    const existing = doc.getElementById('suiso-suite-overlay');
    if (existing) {
      if (typeof existing._closeOverlay === 'function') existing._closeOverlay();
      else existing.remove();
    }

    const spec = OFFICIAL_PACKS.find((p) => p.id === suiteId);
    const overlay = el(doc, 'div', {
      id: 'suiso-suite-overlay',
      className: 'suiso-suite-overlay',
      role: 'dialog',
      'aria-modal': 'true',
      'aria-label': (spec ? spec.displayName : suiteId)
    });
    const modal = el(doc, 'section', { className: 'suiso-suite-modal' });
    const body = el(doc, 'div', { className: 'suiso-suite-body' });

    let mountedCtrl = null;
    let keyListener = null;

    const closeOverlay = () => {
      if (keyListener && typeof doc.removeEventListener === 'function') {
        doc.removeEventListener('keydown', keyListener);
        keyListener = null;
      }
      if (mountedCtrl && typeof mountedCtrl.destroy === 'function') {
        try { mountedCtrl.destroy(); } catch (_) {}
        mountedCtrl = null;
      }
      if (typeof body._suisoSuiteCleanup === 'function') {
        try { body._suisoSuiteCleanup(); } catch (_) {}
        body._suisoSuiteCleanup = null;
      }
      if (overlay.parentNode) overlay.parentNode.removeChild(overlay);
      if (typeof opts.onClose === 'function') opts.onClose();
    };
    overlay._closeOverlay = closeOverlay;

    const topbar = el(doc, 'header', { className: 'suiso-suite-topbar' }, [
      el(doc, 'strong', { textContent: (spec ? spec.displayName : suiteId) + (opts.fileName ? (' · ' + opts.fileName) : '') }),
      el(doc, 'div', { className: 'v-toolbar' }, [
        el(doc, 'button', {
          type: 'button',
          className: 'pill-btn silver sm ex-viewer-close-btn',
          'data-action': 'close-suite-overlay',
          textContent: '✕ Cerrar',
          onclick: closeOverlay
        })
      ])
    ]);

    modal.appendChild(topbar);
    modal.appendChild(body);
    overlay.appendChild(modal);
    doc.body.appendChild(overlay);

    keyListener = (ev) => {
      if (ev.key === 'Escape') {
        const tag = ev.target && ev.target.tagName ? ev.target.tagName.toLowerCase() : '';
        if (tag === 'input' || tag === 'textarea' || tag === 'select') return;
        ev.preventDefault();
        closeOverlay();
      }
    };
    if (typeof doc.addEventListener === 'function') {
      doc.addEventListener('keydown', keyListener);
    }

    const toastFn = opts.toast ||
      (global.SuisoShell && global.SuisoShell.toast) ||
      (global.__SUISO_APP__ && global.__SUISO_APP__.showToast) ||
      (() => {});

    mountedCtrl = await openSuite(suiteId, body, Object.assign({}, opts, {
      document: doc,
      toast: toastFn,
      onCloseOverlay: closeOverlay,
      onOpenPackCenter: () => {
        closeOverlay();
        if (global.__SUISO_APP__ && typeof global.__SUISO_APP__.showScreen === 'function') {
          global.__SUISO_APP__.showScreen('packs');
        }
      }
    }));

    return {
      overlay: overlay,
      controller: mountedCtrl,
      close: closeOverlay
    };
  }

  // Helper reutilizable para poblar selector de archivos de la carpeta activa en cada suite
  function populateFolderFileSelect(doc, selectEl, opts, allowedExts) {
    const adapter = getFileAdapter(opts);
    const st = global.FischglasExplorer && global.FischglasExplorer._ctx && global.FischglasExplorer._ctx.st;
    const hasExplicitRoot = Boolean(opts && opts.root);
    const root = hasExplicitRoot ? String(opts.root) : ((st && st.root) ? String(st.root) : resolveActiveRoot(opts));
    if (!adapter || typeof adapter.list !== 'function' || !root) return;
    const extSet = new Set((allowedExts || []).map((e) => e.toLowerCase()));
    const dir = (opts && opts.dir !== undefined)
      ? String(opts.dir || '')
      : ((!hasExplicitRoot && st && st.root && st.dir) ? String(st.dir) : '');
    adapter.list(root, { dir: dir, limit: 200 }).then((res) => {
      const entries = (res && res.entries) || [];
      const matching = entries.filter((e) => {
        if (!e || e.isDir) return false;
        if (extSet.size === 0) return true;
        const m = String(e.name || '').toLowerCase().match(/\.[^.]+$/);
        return m ? extSet.has(m[0]) : false;
      });
      matching.forEach((e) => {
        const opt = el(doc, 'option', { value: e.relPath, textContent: '📁 ' + e.name });
        if (opts && opts.relPath === e.relPath) opt.selected = true;
        selectEl.appendChild(opt);
      });
    }).catch(() => {});
  }

  function makeProgressWidget(doc) {
    const wrap = el(doc, 'div', { className: 'suiso-progress-wrap hidden' });
    const bar = el(doc, 'div', { className: 'suiso-progress-bar' });
    wrap.appendChild(bar);
    return {
      wrap: wrap,
      set: function (pct) {
        const clamped = Math.max(0, Math.min(100, Math.round(Number(pct) || 0)));
        wrap.className = 'suiso-progress-wrap';
        bar.style.width = clamped + '%';
      },
      hide: function () {
        wrap.className = 'suiso-progress-wrap hidden';
        bar.style.width = '0%';
      }
    };
  }

  // ============================================================================
  // 8. SUITE 1: OCR STUDIO (TESSERACT.JS 100% OFFLINE)
  // ============================================================================

  function mountOCRStudio(doc, host, pack, entryUrl, client, opts) {
    const assets = PACK_RUNTIME_ASSETS['ocr-studio'];
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    let activeWorker = null;
    let workerShimHandle = null;
    let previewObjUrl = '';
    let destroyed = false;

    const langSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Idioma OCR' }, [
      el(doc, 'option', { value: 'spa', textContent: 'Español (spa)' }),
      el(doc, 'option', { value: 'eng', textContent: 'Inglés (eng)' }),
      el(doc, 'option', { value: 'spa+eng', textContent: 'Español + Inglés (spa+eng)' })
    ]);
    const folderSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Archivo de la carpeta activa' }, [
      el(doc, 'option', { value: '', textContent: opts.relPath ? ('Actual: ' + opts.relPath) : 'Elegir imagen/PDF de la carpeta…' })
    ]);
    if (opts.relPath) {
      folderSel.appendChild(el(doc, 'option', { value: opts.relPath, textContent: '📄 ' + opts.relPath, selected: true }));
    }
    populateFolderFileSelect(doc, folderSel, opts, ['.png', '.jpg', '.jpeg', '.webp', '.bmp', '.gif', '.tif', '.tiff', '.pdf']);

    const fileInput = el(doc, 'input', { type: 'file', accept: 'image/*,.pdf', 'aria-label': 'Archivo local para OCR' });
    const pdfPageInp = el(doc, 'input', {
      type: 'number',
      className: 'aero-input sm',
      min: '1',
      value: String(opts.pageNumber || 1),
      style: { width: '76px' },
      title: 'Número de página si es PDF',
      'aria-label': 'Página PDF para OCR'
    });
    const progress = makeProgressWidget(doc);
    const status = el(doc, 'div', {
      className: 'info-note',
      textContent: 'Tesseract.js offline listo (sin internet). Elegí una imagen o página PDF y tocá "Reconocer texto".'
    });
    const previewImg = el(doc, 'img', { className: 'suiso-ocr-preview hidden', alt: 'Vista previa para OCR' });
    const output = el(doc, 'textarea', {
      className: 'aero-input',
      rows: '10',
      placeholder: 'El texto reconocido aparecerá acá…',
      'aria-label': 'Texto extraído por OCR'
    });

    if (opts.imageDataUrl) {
      previewImg.src = opts.imageDataUrl;
      previewImg.className = 'suiso-ocr-preview';
    } else if (opts.fileUrl && !/\.pdf(\?|$)/i.test(opts.relPath || opts.fileName || '')) {
      previewImg.src = opts.fileUrl;
      previewImg.className = 'suiso-ocr-preview';
    }

    async function resolveInputImageSource() {
      const localFile = fileInput.files && fileInput.files[0];
      if (localFile) {
        if (/\.pdf$/i.test(localFile.name || '') || localFile.type === 'application/pdf') {
          return renderPdfPageToCanvas(await localFile.arrayBuffer(), Number(pdfPageInp.value) || 1);
        }
        if (previewObjUrl) { try { URL.revokeObjectURL(previewObjUrl); } catch (_) {} }
        previewObjUrl = URL.createObjectURL(localFile);
        previewImg.src = previewObjUrl;
        previewImg.className = 'suiso-ocr-preview';
        return localFile;
      }
      if (opts.imageDataUrl && (!folderSel.value || folderSel.value === opts.relPath)) {
        return opts.imageDataUrl;
      }
      if (opts.fileBlob) {
        return opts.fileBlob;
      }
      const rel = folderSel.value || opts.relPath || '';
      const adapter = getFileAdapter(opts);
      const root = resolveActiveRoot(opts);
      const targetUrl = (rel && adapter && root)
        ? adapter.fileURL(root, rel, false)
        : (opts.fileUrl || '');
      if (!targetUrl) {
        throw new Error('Elegí primero una imagen o un archivo PDF.');
      }
      if (/\.pdf$/i.test(rel || opts.fileName || '')) {
        const ab = await fetchLocalFileArrayBuffer(targetUrl, opts);
        return renderPdfPageToCanvas(ab, Number(pdfPageInp.value) || 1);
      }
      const ab = await fetchLocalFileArrayBuffer(targetUrl, opts);
      const blob = new Blob([ab]);
      if (previewObjUrl) { try { URL.revokeObjectURL(previewObjUrl); } catch (_) {} }
      previewObjUrl = URL.createObjectURL(blob);
      previewImg.src = previewObjUrl;
      previewImg.className = 'suiso-ocr-preview';
      return blob;
    }

    async function renderPdfPageToCanvas(arrayBuffer, pageNum) {
      if (!global.SuisoVendor || typeof global.SuisoVendor.loadPDFJS !== 'function') {
        throw new Error('PDF.js local no disponible para rasterizar la página PDF.');
      }
      status.textContent = 'Renderizando página ' + pageNum + ' del PDF para OCR…';
      const pdfjsLib = await global.SuisoVendor.loadPDFJS();
      const pdfDoc = await pdfjsLib.getDocument({ data: new Uint8Array(arrayBuffer), useSystemFonts: true }).promise;
      try {
        const clamped = Math.max(1, Math.min(pdfDoc.numPages, Number(pageNum) || 1));
        const page = await pdfDoc.getPage(clamped);
        const vp = page.getViewport({ scale: 2.0 });
        const cv = doc.createElement('canvas');
        cv.width = Math.max(1, Math.floor(vp.width));
        cv.height = Math.max(1, Math.floor(vp.height));
        const c2d = cv.getContext('2d', { alpha: false });
        await page.render({ canvasContext: c2d, viewport: vp }).promise;
        try {
          previewImg.src = cv.toDataURL('image/png');
          previewImg.className = 'suiso-ocr-preview';
        } catch (_) {}
        return cv;
      } finally {
        try { pdfDoc.destroy(); } catch (_) {}
      }
    }

    async function terminateWorker() {
      if (activeWorker) {
        try { await activeWorker.terminate(); } catch (_) {}
        activeWorker = null;
      }
      if (workerShimHandle) {
        workerShimHandle.revoke();
        workerShimHandle = null;
      }
    }

    const btnRun = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn blue sm',
      'data-action': 'ocr-run',
      textContent: 'Reconocer texto (OCR)',
      onclick: async () => {
        btnRun.disabled = true;
        progress.set(5);
        try {
          if (typeof opts.onRunOCR === 'function') {
            const text = await opts.onRunOCR({ lang: langSel.value, file: fileInput.files && fileInput.files[0], entryUrl: entryUrl });
            output.value = String(text || '');
            progress.set(100);
            status.textContent = 'OCR completado localmente.';
            return;
          }
          const sourceInput = await resolveInputImageSource();
          status.textContent = 'Cargando motor Tesseract.js offline…';
          await loadPackScript(client, 'ocr-studio', assets.script, doc, opts);
          const Tesseract = opts.tesseract || global.Tesseract;
          if (!Tesseract || typeof Tesseract.createWorker !== 'function') {
            throw new Error('Tesseract.js no expuso createWorker().');
          }
          await terminateWorker();
          workerShimHandle = await createTokenizedWorkerBlobUrl(client, 'ocr-studio', assets.worker, opts);
          const baseOrigin = (global.location && global.location.origin) ? global.location.origin : '';
          const packBase = client.packBaseUrl('ocr-studio');
          const absBase = /^https?:\/\//i.test(packBase) ? packBase : (baseOrigin + packBase);
          const supportsSimd = (() => {
            try {
              return typeof global.WebAssembly === 'object' && typeof global.WebAssembly.validate === 'function' &&
                global.WebAssembly.validate(new Uint8Array([0, 97, 115, 109, 1, 0, 0, 0, 1, 5, 1, 96, 0, 1, 123, 3, 2, 1, 0, 10, 10, 1, 8, 0, 65, 0, 253, 15, 253, 98, 11]));
            } catch (_) { return false; }
          })();
          const corePath = absBase + (supportsSimd && assets.coreSimd ? assets.coreSimd : assets.core);
          const langPath = absBase + assets.langDir;

          status.textContent = 'Inicializando worker Tesseract (' + langSel.value + ')…';
          activeWorker = await Tesseract.createWorker(langSel.value, 1, {
            workerPath: workerShimHandle.url,
            corePath: corePath,
            langPath: langPath,
            gzip: true,
            cacheMethod: 'none',
            logger: (m) => {
              if (destroyed || !m) return;
              const pct = Math.round((Number(m.progress) || 0) * 100);
              progress.set(pct);
              status.textContent = (m.status || 'Procesando OCR') + ' (' + pct + '%)';
            }
          });
          if (destroyed) {
            await terminateWorker();
            return;
          }
          const result = await activeWorker.recognize(sourceInput);
          const text = (result && result.data && result.data.text) ? result.data.text : '';
          const conf = result && result.data && typeof result.data.confidence === 'number'
            ? (' · confianza ' + Math.round(result.data.confidence) + '%')
            : '';
          output.value = text;
          progress.set(100);
          status.textContent = 'OCR completado localmente (' + text.length + ' caracteres' + conf + ').';
          await terminateWorker();
        } catch (err) {
          progress.hide();
          status.textContent = 'Error en OCR: ' + (err && err.message ? err.message : String(err));
          notify(status.textContent);
        } finally {
          btnRun.disabled = false;
        }
      }
    });

    const btnCopy = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn silver sm',
      'data-action': 'ocr-copy',
      textContent: 'Copiar texto',
      onclick: async () => {
        if (!output.value) { notify('Todavía no hay texto reconocido.'); return; }
        try {
          if (global.navigator && global.navigator.clipboard && global.navigator.clipboard.writeText) {
            await global.navigator.clipboard.writeText(output.value);
            notify('Texto copiado al portapapeles.');
          }
        } catch (err) {
          notify('No se pudo copiar: ' + err.message);
        }
      }
    });

    const btnSaveTxt = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn green sm',
      'data-action': 'ocr-save-txt',
      textContent: 'Guardar copia .txt',
      onclick: async () => {
        if (!output.value.trim()) { notify('No hay texto para guardar.'); return; }
        try {
          const baseName = folderSel.value || opts.relPath || (fileInput.files && fileInput.files[0] && fileInput.files[0].name) || 'documento';
          const outRel = makeSuffixedRelPath(baseName, 'ocr', '.txt');
          const res = await saveTextCopySafe(opts, outRel, output.value, 'texto extraído offline con OCR Studio (Tesseract.js)');
          status.textContent = 'Copia guardada en ' + res.relPath + ' (original intacto).';
        } catch (err) {
          status.textContent = 'Error guardando .txt: ' + err.message;
        }
      }
    });

    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [folderSel, fileInput, el(doc, 'span', { className: 'muted-note', textContent: 'Pág. PDF:' }), pdfPageInp, langSel, btnRun]));
    host.appendChild(progress.wrap);
    host.appendChild(status);
    host.appendChild(previewImg);
    host.appendChild(output);
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [btnCopy, btnSaveTxt]));

    return {
      getLanguage: () => langSel.value,
      getText: () => output.value,
      destroy: () => {
        destroyed = true;
        terminateWorker();
        if (previewObjUrl) { try { URL.revokeObjectURL(previewObjUrl); } catch (_) {} previewObjUrl = ''; }
      }
    };
  }

  // ============================================================================
  // 9. SUITE 2: MEDIA STUDIO (FFMPEG WASM + NATIVO PC HÍBRIDO)
  // ============================================================================

  function buildFFmpegWasmArgs(op, inName, outName, params) {
    const p = params || {};
    if (op === 'trim') {
      const args = [];
      if (p.startTime) args.push('-ss', String(p.startTime));
      args.push('-i', inName);
      if (p.duration) args.push('-t', String(p.duration));
      args.push('-c', 'copy', outName);
      return args;
    }
    if (op === 'extract-audio') {
      return ['-i', inName, '-vn', outName];
    }
    if (op === 'gif') {
      const args = [];
      if (p.startTime) args.push('-ss', String(p.startTime));
      args.push('-i', inName);
      if (p.duration) args.push('-t', String(p.duration));
      const fps = Math.max(2, Math.min(30, Number(p.fps) || 12));
      const width = Math.max(120, Math.min(1280, Number(p.width) || 480));
      args.push('-vf', 'fps=' + fps + ',scale=' + width + ':-1:flags=lanczos', outName);
      return args;
    }
    if (op === 'compress') {
      const crf = Math.max(18, Math.min(40, Number(p.crf) || 28));
      return ['-i', inName, '-crf', String(crf), '-preset', String(p.preset || 'fast'), outName];
    }
    return ['-i', inName, outName];
  }

  function guessMediaMime(ext) {
    const e = String(ext || '').toLowerCase().replace(/^\./, '');
    const map = {
      mp4: 'video/mp4', webm: 'video/webm', mov: 'video/quicktime', mkv: 'video/x-matroska',
      mp3: 'audio/mpeg', wav: 'audio/wav', ogg: 'audio/ogg', m4a: 'audio/mp4', flac: 'audio/flac',
      gif: 'image/gif'
    };
    return map[e] || 'application/octet-stream';
  }

  function mountMediaStudio(doc, host, pack, entryUrl, client, ffmpegInfo, opts) {
    const assets = PACK_RUNTIME_ASSETS['media-studio'];
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    const hasNative = Boolean(ffmpegInfo && ffmpegInfo.available);
    const hasWasm = Boolean(pack.installed && pack.verified && pack.enabled);
    let activeEngine = hasNative ? 'native' : 'wasm';
    let wasmInstance = null;
    let wasmRevokers = [];
    let lastResultBlob = null;
    let lastResultName = '';
    let lastResultMime = '';
    let previewUrl = '';

    const engineBadge = el(doc, 'span', {
      className: hasNative ? 'status-pill ok' : 'status-pill',
      textContent: hasNative
        ? ('Motor híbrido: FFmpeg nativo PC (' + (ffmpegInfo.version || 'listo') + ')')
        : 'Motor híbrido: FFmpeg WASM offline'
    });

    const engineSel = el(doc, 'select', {
      className: 'aero-select sm',
      'aria-label': 'Motor multimedia',
      onchange: () => { activeEngine = engineSel.value; }
    }, [
      el(doc, 'option', { value: 'native', textContent: 'FFmpeg nativo PC', disabled: !hasNative, selected: activeEngine === 'native' }),
      el(doc, 'option', { value: 'wasm', textContent: 'FFmpeg WASM offline', disabled: !hasWasm, selected: activeEngine === 'wasm' })
    ]);

    const opSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Operación multimedia' }, [
      el(doc, 'option', { value: 'trim', textContent: 'Recortar (trim)' }),
      el(doc, 'option', { value: 'extract-audio', textContent: 'Extraer audio (extract-audio)' }),
      el(doc, 'option', { value: 'gif', textContent: 'Crear GIF (gif)' }),
      el(doc, 'option', { value: 'compress', textContent: 'Comprimir video (compress)' }),
      el(doc, 'option', { value: 'convert', textContent: 'Convertir formato (convert)' })
    ]);

    const rootInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: resolveActiveRoot(opts), placeholder: 'Carpeta raíz (root)' });
    const inInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: opts.inputRel || opts.relPath || '', placeholder: 'Archivo relativo (ej. video.mp4)' });
    const folderSel = el(doc, 'select', {
      className: 'aero-select sm',
      'aria-label': 'Multimedia de la carpeta activa',
      onchange: () => { if (folderSel.value) inInput.value = folderSel.value; }
    }, [
      el(doc, 'option', { value: '', textContent: 'Elegir archivo de la carpeta…' })
    ]);
    populateFolderFileSelect(doc, folderSel, opts, ['.mp4', '.webm', '.mov', '.mkv', '.ogv', '.mp3', '.wav', '.ogg', '.m4a', '.flac', '.aac']);

    const localFileInput = el(doc, 'input', { type: 'file', accept: 'video/*,audio/*', 'aria-label': 'Archivo multimedia local' });
    const startInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: '00:00:00', placeholder: 'Inicio (00:00:05)', style: { width: '105px' } });
    const durInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: '10', placeholder: 'Duración (s)', style: { width: '90px' } });
    const fmtInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: 'mp3', placeholder: 'Formato (mp3/mp4/webm/gif)', style: { width: '115px' } });
    const crfInput = el(doc, 'input', { type: 'number', className: 'aero-input sm', value: '28', min: '18', max: '40', style: { width: '74px' } });
    const progress = makeProgressWidget(doc);
    const status = el(doc, 'div', { className: 'info-note', textContent: 'Nunca sobrescribe el archivo original: siempre genera una copia nueva verificada.' });
    const previewHost = el(doc, 'div', { className: 'v-subpanel hidden' });

    function showResultPreview(blobOrUrl, mime, name) {
      clearNode(previewHost);
      previewHost.className = 'v-subpanel';
      if (previewUrl) { try { URL.revokeObjectURL(previewUrl); } catch (_) {} previewUrl = ''; }
      let srcUrl = '';
      if (typeof blobOrUrl === 'string') {
        srcUrl = blobOrUrl;
      } else {
        previewUrl = URL.createObjectURL(blobOrUrl);
        srcUrl = previewUrl;
      }
      if (mime.startsWith('image/')) {
        previewHost.appendChild(el(doc, 'img', { src: srcUrl, alt: name, className: 'suiso-media-preview' }));
      } else if (mime.startsWith('audio/')) {
        previewHost.appendChild(el(doc, 'audio', { controls: 'true', src: srcUrl, style: { width: '100%' } }));
      } else {
        previewHost.appendChild(el(doc, 'video', { controls: 'true', src: srcUrl, className: 'suiso-media-preview' }));
      }
      if (lastResultBlob) {
        const bar = el(doc, 'div', { className: 'v-toolbar', style: { marginTop: '8px' } }, [
          el(doc, 'button', {
            type: 'button',
            className: 'pill-btn green sm',
            textContent: 'Guardar copia en carpeta',
            onclick: async () => {
              const baseRel = inInput.value.trim() || lastResultName;
              const ext = '.' + (lastResultName.split('.').pop() || 'mp4');
              const outRel = makeSuffixedRelPath(baseRel, opSel.value, ext);
              const res = await saveBinaryCopySafe(opts, outRel, lastResultBlob, lastResultMime, 'procesado offline con Media Studio (FFmpeg WASM)');
              status.textContent = 'Guardado en ' + res.relPath + ' (original intacto).';
            }
          }),
          el(doc, 'button', {
            type: 'button',
            className: 'pill-btn silver sm',
            textContent: 'Descargar copia',
            onclick: () => triggerLocalDownload(lastResultBlob, lastResultName, lastResultMime)
          })
        ]);
        previewHost.appendChild(bar);
      }
    }

    async function ensureWasmLoaded() {
      if (wasmInstance) return wasmInstance;
      status.textContent = 'Cargando FFmpeg WASM offline desde /packs-serve/media-studio/…';
      await loadPackScript(client, 'media-studio', assets.script, doc, opts);
      const ns = opts.ffmpegWasm || global.SuisoFFmpeg || global.FFmpegWASM || global.FFmpeg;
      const FFmpegCtor = (ns && (ns.FFmpeg || ns.default)) || (typeof ns === 'function' ? ns : null);
      if (!FFmpegCtor) {
        throw new Error('FFmpeg WASM no expuso constructor FFmpeg.');
      }
      const ff = new FFmpegCtor();
      if (typeof ff.on === 'function') {
        ff.on('progress', (ev) => {
          const pct = Math.round(((ev && ev.progress) || 0) * 100);
          progress.set(pct);
          status.textContent = 'FFmpeg WASM procesando… ' + pct + '%';
        });
      }
      const coreHandle = await fetchPackAssetBlobUrl(client, 'media-studio', assets.core, 'text/javascript', opts);
      const wasmHandle = await fetchPackAssetBlobUrl(client, 'media-studio', assets.wasm, 'application/wasm', opts);
      wasmRevokers.push(coreHandle.revoke, wasmHandle.revoke);
      const loadOpts = { coreURL: coreHandle.url, wasmURL: wasmHandle.url };
      if (assets.worker) {
        try {
          const workerHandle = await fetchPackAssetBlobUrl(client, 'media-studio', assets.worker, 'text/javascript', opts);
          wasmRevokers.push(workerHandle.revoke);
          loadOpts.classWorkerURL = workerHandle.url;
        } catch (_) {}
      }
      await ff.load(loadOpts);
      wasmInstance = ff;
      return ff;
    }

    const btnRun = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn green sm',
      'data-action': 'media-run',
      textContent: 'Procesar copia segura',
      onclick: async () => {
        btnRun.disabled = true;
        progress.set(8);
        try {
          const op = opSel.value;
          const localFile = localFileInput.files && localFileInput.files[0];

          if (activeEngine === 'native' && !localFile) {
            const payload = buildFFmpegRunPayload({
              root: rootInput.value,
              operation: op,
              inputRel: inInput.value,
              startTime: startInput.value,
              duration: durInput.value,
              format: fmtInput.value,
              audioFormat: fmtInput.value,
              crf: Number(crfInput.value) || 28
            });
            status.textContent = 'Ejecutando FFmpeg nativo en PC (' + payload.operation + ')…';
            const res = await client.ffmpegRun(payload);
            progress.set(100);
            const outRel = (res && res.result && res.result.outputRel) || '';
            status.textContent = 'Listo: copia creada en ' + (outRel || 'carpeta destino') + ' (original intacto).';
            const adapter = getFileAdapter(opts);
            if (outRel && adapter && typeof adapter.fileURL === 'function' && rootInput.value) {
              const outExt = outRel.split('.').pop() || 'mp4';
              lastResultBlob = null;
              showResultPreview(adapter.fileURL(rootInput.value, outRel, false), guessMediaMime(outExt), outRel);
            }
            if (opts && typeof opts.onRefresh === 'function') opts.onRefresh();
            return;
          }

          // Modo WASM 100% offline (funciona en PC y Android)
          let inputBytes;
          let inputName = '';
          if (localFile) {
            inputBytes = new Uint8Array(await localFile.arrayBuffer());
            inputName = localFile.name || 'entrada.mp4';
          } else {
            const adapter = getFileAdapter(opts);
            const rel = inInput.value.trim();
            const r = rootInput.value.trim();
            const srcUrl = (rel && adapter && r) ? adapter.fileURL(r, rel, false) : (opts.fileUrl || '');
            if (!srcUrl) throw new Error('Elegí un archivo de tu carpeta o del dispositivo.');
            inputBytes = new Uint8Array(await fetchLocalFileArrayBuffer(srcUrl, opts));
            inputName = (rel || opts.fileName || 'entrada.mp4').split('/').pop();
          }

          const inExt = (inputName.match(/\.[^.]+$/) || ['.mp4'])[0].toLowerCase();
          const outExt = op === 'gif'
            ? '.gif'
            : (op === 'extract-audio' || op === 'convert'
                ? ('.' + (fmtInput.value.trim().toLowerCase().replace(/^\./, '') || 'mp3'))
                : inExt);
          const safeIn = 'in' + inExt;
          const safeOut = 'out' + outExt;

          const ff = await ensureWasmLoaded();
          await ff.writeFile(safeIn, inputBytes);
          const args = buildFFmpegWasmArgs(op, safeIn, safeOut, {
            startTime: startInput.value.trim(),
            duration: durInput.value.trim(),
            crf: Number(crfInput.value) || 28,
            preset: 'fast',
            fps: 12,
            width: 480
          });
          status.textContent = 'Ejecutando FFmpeg WASM (' + op + ')…';
          await ff.exec(args);
          const outData = await ff.readFile(safeOut);
          try { await ff.deleteFile(safeIn); } catch (_) {}
          try { await ff.deleteFile(safeOut); } catch (_) {}

          const outBytes = outData instanceof Uint8Array ? outData : new Uint8Array(outData);
          lastResultMime = guessMediaMime(outExt);
          lastResultName = (inputName.replace(/\.[^.]+$/, '') || 'media') + '-' + op + outExt;
          lastResultBlob = new Blob([outBytes], { type: lastResultMime });
          progress.set(100);
          status.textContent = 'Procesado con FFmpeg WASM (' + Math.round(outBytes.byteLength / 1024) + ' KB). Guardá o descargá la copia abajo.';
          showResultPreview(lastResultBlob, lastResultMime, lastResultName);
        } catch (err) {
          progress.hide();
          status.textContent = 'Error en Media Studio: ' + (err && err.message ? err.message : String(err));
          notify(status.textContent);
        } finally {
          btnRun.disabled = false;
        }
      }
    });

    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [engineBadge, engineSel]));
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [opSel, folderSel, localFileInput]));
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [rootInput, inInput]));
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [
      el(doc, 'span', { className: 'muted-note', textContent: 'Inicio:' }), startInput,
      el(doc, 'span', { className: 'muted-note', textContent: 'Duración:' }), durInput,
      el(doc, 'span', { className: 'muted-note', textContent: 'Formato:' }), fmtInput,
      el(doc, 'span', { className: 'muted-note', textContent: 'CRF:' }), crfInput,
      btnRun
    ]));
    host.appendChild(progress.wrap);
    host.appendChild(status);
    host.appendChild(previewHost);

    return {
      getEngine: () => activeEngine,
      buildPayload: () => buildFFmpegRunPayload({
        root: rootInput.value,
        operation: opSel.value,
        inputRel: inInput.value,
        startTime: startInput.value,
        duration: durInput.value,
        format: fmtInput.value,
        audioFormat: fmtInput.value,
        crf: Number(crfInput.value) || 28
      }),
      destroy: () => {
        if (wasmInstance && typeof wasmInstance.terminate === 'function') {
          try { wasmInstance.terminate(); } catch (_) {}
          wasmInstance = null;
        }
        wasmRevokers.forEach((fn) => { try { fn(); } catch (_) {} });
        wasmRevokers = [];
        if (previewUrl) { try { URL.revokeObjectURL(previewUrl); } catch (_) {} previewUrl = ''; }
      }
    };
  }

  // ============================================================================
  // 10. SUITE 3: AUDIO STUDIO (WAVESURFER.JS + RECORTADOR REAL WAV PCM)
  // ============================================================================

  function mountAudioStudio(doc, host, pack, entryUrl, client, opts) {
    const assets = PACK_RUNTIME_ASSETS['audio-studio'];
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    let ws = null;
    let regionsPlugin = null;
    let activeRegion = null;
    let currentAudioArrayBuffer = null;
    let currentFileName = opts.relPath || opts.fileName || 'audio.wav';
    let audioObjUrl = '';
    let croppedObjUrl = '';
    let lastCroppedBytes = null;
    let audioCtx = null;

    const folderSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Audio de la carpeta activa' }, [
      el(doc, 'option', { value: '', textContent: 'Elegir audio de la carpeta…' })
    ]);
    if (opts.relPath) {
      folderSel.appendChild(el(doc, 'option', { value: opts.relPath, textContent: '🎵 ' + opts.relPath, selected: true }));
    }
    populateFolderFileSelect(doc, folderSel, opts, ['.mp3', '.wav', '.ogg', '.oga', '.m4a', '.flac', '.aac', '.opus']);

    const fileInput = el(doc, 'input', { type: 'file', accept: 'audio/*', 'aria-label': 'Cargar audio local' });
    const waveBox = el(doc, 'div', { className: 'suiso-wave-host', 'data-wavesurfer-mount': '1', textContent: 'Elegí un audio para renderizar la forma de onda con WaveSurfer.js.' });
    const timeLbl = el(doc, 'span', { className: 'muted-note', textContent: '00:00.0 / 00:00.0' });
    const zoomSlider = el(doc, 'input', { type: 'range', min: '10', max: '200', value: '40', title: 'Zoom de onda', 'aria-label': 'Zoom de forma de onda' });
    const startSec = el(doc, 'input', { type: 'number', className: 'aero-input sm', value: '0', min: '0', step: '0.1', style: { width: '88px' }, 'aria-label': 'Inicio de región en segundos' });
    const endSec = el(doc, 'input', { type: 'number', className: 'aero-input sm', value: '10', min: '0', step: '0.1', style: { width: '88px' }, 'aria-label': 'Fin de región en segundos' });
    const status = el(doc, 'div', { className: 'info-note', textContent: 'Arrastrá la región en la onda o ajustá Inicio/Fin para exportar un recorte WAV sin alterar el original.' });
    const croppedHost = el(doc, 'div', { className: 'v-subpanel hidden' });

    function fmtTime(sec) {
      const s = Math.max(0, Number(sec) || 0);
      const m = Math.floor(s / 60);
      const rem = (s % 60).toFixed(1).padStart(4, '0');
      return String(m).padStart(2, '0') + ':' + rem;
    }

    function syncRegionFromInputs() {
      if (!activeRegion) return;
      const s = Math.max(0, Number(startSec.value) || 0);
      const e = Math.max(s + 0.1, Number(endSec.value) || (s + 1));
      if (typeof activeRegion.setOptions === 'function') {
        activeRegion.setOptions({ start: s, end: e });
      }
    }
    startSec.onchange = syncRegionFromInputs;
    endSec.onchange = syncRegionFromInputs;

    async function loadAudioIntoWaveSurfer(arrayBuffer, name) {
      currentAudioArrayBuffer = arrayBuffer.slice(0);
      currentFileName = name || 'audio.wav';
      status.textContent = 'Cargando WaveSurfer.js offline…';
      await loadPackScript(client, 'audio-studio', assets.script, doc, opts);
      if (assets.regionsScript && !(global.SuisoWaveSurfer && global.SuisoWaveSurfer.RegionsPlugin) && !(global.WaveSurfer && global.WaveSurfer.Regions)) {
        try { await loadPackScript(client, 'audio-studio', assets.regionsScript, doc, opts); } catch (_) {}
      }
      const WS = (opts.wavesurfer) ||
        (global.SuisoWaveSurfer && global.SuisoWaveSurfer.WaveSurfer) ||
        global.WaveSurfer;
      const RegionsMod = (global.SuisoWaveSurfer && global.SuisoWaveSurfer.RegionsPlugin) ||
        (WS && WS.Regions) ||
        global.RegionsPlugin;
      if (!WS || typeof WS.create !== 'function') {
        throw new Error('WaveSurfer.js no se inicializó correctamente.');
      }

      if (ws) { try { ws.destroy(); } catch (_) {} ws = null; activeRegion = null; regionsPlugin = null; }
      clearNode(waveBox);

      const plugins = [];
      if (RegionsMod && typeof RegionsMod.create === 'function') {
        regionsPlugin = RegionsMod.create();
        plugins.push(regionsPlugin);
      }
      ws = WS.create({
        container: waveBox,
        waveColor: '#4da8e8',
        progressColor: '#1365ba',
        cursorColor: '#e0483a',
        height: 124,
        barWidth: 2,
        barRadius: 2,
        normalize: true,
        plugins: plugins
      });

      if (audioObjUrl) { try { URL.revokeObjectURL(audioObjUrl); } catch (_) {} }
      audioObjUrl = URL.createObjectURL(new Blob([arrayBuffer]));

      ws.on('ready', () => {
        const dur = Number(ws.getDuration()) || 10;
        const initEnd = Math.min(dur, Math.max(1, Number((dur * 0.5).toFixed(1))));
        startSec.value = '0';
        endSec.value = String(initEnd);
        timeLbl.textContent = '00:00.0 / ' + fmtTime(dur);
        if (regionsPlugin && typeof regionsPlugin.addRegion === 'function') {
          if (typeof regionsPlugin.clearRegions === 'function') regionsPlugin.clearRegions();
          activeRegion = regionsPlugin.addRegion({
            start: 0,
            end: initEnd,
            color: 'rgba(26, 125, 224, 0.24)',
            drag: true,
            resize: true
          });
          activeRegion.on('update-end', () => {
            startSec.value = activeRegion.start.toFixed(2);
            endSec.value = activeRegion.end.toFixed(2);
          });
        }
        status.textContent = 'Forma de onda lista (' + currentFileName + ' · ' + fmtTime(dur) + ').';
      });
      ws.on('timeupdate', (cur) => {
        const dur = ws ? ws.getDuration() : 0;
        timeLbl.textContent = fmtTime(cur) + ' / ' + fmtTime(dur);
      });
      await ws.load(audioObjUrl);
    }

    folderSel.onchange = async () => {
      if (!folderSel.value) return;
      try {
        const adapter = getFileAdapter(opts);
        const root = resolveActiveRoot(opts);
        const ab = await fetchLocalFileArrayBuffer(adapter.fileURL(root, folderSel.value, false), opts);
        await loadAudioIntoWaveSurfer(ab, folderSel.value);
      } catch (err) {
        status.textContent = 'Error cargando audio: ' + err.message;
      }
    };

    fileInput.onchange = async () => {
      const f = fileInput.files && fileInput.files[0];
      if (!f) return;
      try {
        await loadAudioIntoWaveSurfer(await f.arrayBuffer(), f.name);
      } catch (err) {
        status.textContent = 'Error cargando audio: ' + err.message;
      }
    };

    zoomSlider.oninput = () => {
      if (ws && typeof ws.zoom === 'function') {
        try { ws.zoom(Number(zoomSlider.value)); } catch (_) {}
      }
    };

    const btnPlay = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn blue sm',
      textContent: '▶ Reproducir / Pausa',
      onclick: () => { if (ws && typeof ws.playPause === 'function') ws.playPause(); }
    });
    const btnPlayReg = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn silver sm',
      textContent: '▶ Escuchar región',
      onclick: () => {
        if (activeRegion && typeof activeRegion.play === 'function') {
          activeRegion.play();
        } else if (ws && typeof ws.play === 'function') {
          ws.play(Number(startSec.value) || 0, Number(endSec.value) || undefined);
        }
      }
    });
    const btnStop = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn silver sm',
      textContent: '■ Detener',
      onclick: () => { if (ws && typeof ws.stop === 'function') ws.stop(); }
    });

    const btnCut = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn green sm',
      'data-action': 'audio-cut',
      textContent: 'Recortar y generar .wav',
      onclick: async () => {
        const s = Number(startSec.value) || 0;
        const e = Number(endSec.value) || 0;
        if (e <= s) {
          status.textContent = 'El fin de la región debe ser mayor al inicio.';
          return;
        }
        if (typeof opts.onRegionCut === 'function') opts.onRegionCut({ start: s, end: e });
        if (!currentAudioArrayBuffer) {
          status.textContent = 'Región seleccionada: ' + s + 's → ' + e + 's. Cargá un archivo de audio para exportar el .wav.';
          return;
        }
        try {
          status.textContent = 'Decodificando PCM y generando recorte WAV (' + s + 's → ' + e + 's)…';
          const AudioCtx = global.AudioContext || global.webkitAudioContext;
          if (!AudioCtx) throw new Error('Web Audio API (AudioContext) no disponible.');
          if (!audioCtx) audioCtx = new AudioCtx();
          const decoded = await audioCtx.decodeAudioData(currentAudioArrayBuffer.slice(0));
          const cropped = sliceAudioBufferToWav(decoded, s, e);
          lastCroppedBytes = cropped.bytes;
          const wavBlob = new Blob([cropped.bytes], { type: 'audio/wav' });
          if (croppedObjUrl) { try { URL.revokeObjectURL(croppedObjUrl); } catch (_) {} }
          croppedObjUrl = URL.createObjectURL(wavBlob);

          clearNode(croppedHost);
          croppedHost.className = 'v-subpanel';
          croppedHost.appendChild(el(doc, 'strong', { textContent: 'Recorte WAV listo (' + cropped.durationSec.toFixed(2) + 's · ' + cropped.sampleRate + ' Hz · ' + cropped.channels + ' canal(es) · ' + Math.round(cropped.bytes.byteLength / 1024) + ' KB)' }));
          croppedHost.appendChild(el(doc, 'audio', { controls: 'true', src: croppedObjUrl, style: { width: '100%', marginTop: '6px' } }));
          croppedHost.appendChild(el(doc, 'div', { className: 'v-toolbar', style: { marginTop: '8px' } }, [
            el(doc, 'button', {
              type: 'button',
              className: 'pill-btn green sm',
              textContent: 'Guardar copia .wav en carpeta',
              onclick: async () => {
                const outRel = makeSuffixedRelPath(currentFileName, 'recorte', '.wav');
                const res = await saveBinaryCopySafe(opts, outRel, lastCroppedBytes, 'audio/wav', 'audio recortado en Audio Studio');
                status.textContent = 'Recorte guardado en ' + res.relPath + ' (original intacto).';
              }
            }),
            el(doc, 'button', {
              type: 'button',
              className: 'pill-btn silver sm',
              textContent: 'Descargar .wav',
              onclick: () => triggerLocalDownload(wavBlob, makeSuffixedRelPath(currentFileName, 'recorte', '.wav').split('/').pop(), 'audio/wav')
            })
          ]));
          status.textContent = 'Recorte WAV generado localmente sin pérdida PCM (' + s + 's → ' + e + 's).';
        } catch (err) {
          status.textContent = 'Error recortando audio: ' + (err && err.message ? err.message : String(err));
          notify(status.textContent);
        }
      }
    });

    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [folderSel, fileInput]));
    host.appendChild(waveBox);
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [
      btnPlay, btnPlayReg, btnStop, timeLbl,
      el(doc, 'span', { className: 'muted-note', textContent: 'Zoom:' }), zoomSlider
    ]));
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [
      el(doc, 'span', { className: 'muted-note', textContent: 'Inicio (s):' }), startSec,
      el(doc, 'span', { className: 'muted-note', textContent: 'Fin (s):' }), endSec,
      btnCut
    ]));
    host.appendChild(status);
    host.appendChild(croppedHost);

    // Auto-cargar si llegó desde visor de audio
    if (opts.fileUrl || (opts.relPath && getFileAdapter(opts) && resolveActiveRoot(opts))) {
      const adapter = getFileAdapter(opts);
      const url = opts.fileUrl || adapter.fileURL(resolveActiveRoot(opts), opts.relPath, false);
      fetchLocalFileArrayBuffer(url, opts)
        .then((ab) => loadAudioIntoWaveSurfer(ab, opts.relPath || opts.fileName))
        .catch((err) => { status.textContent = 'Listo para abrir audio (' + err.message + ').'; });
    }

    return {
      getRegion: () => ({ start: Number(startSec.value) || 0, end: Number(endSec.value) || 0 }),
      destroy: () => {
        if (ws) { try { ws.destroy(); } catch (_) {} ws = null; }
        activeRegion = null;
        regionsPlugin = null;
        if (audioCtx && typeof audioCtx.close === 'function') { try { audioCtx.close(); } catch (_) {} audioCtx = null; }
        if (audioObjUrl) { try { URL.revokeObjectURL(audioObjUrl); } catch (_) {} audioObjUrl = ''; }
        if (croppedObjUrl) { try { URL.revokeObjectURL(croppedObjUrl); } catch (_) {} croppedObjUrl = ''; }
      }
    };
  }

  // ============================================================================
  // 11. SUITE 4: CODE STUDIO (CODEMIRROR 6 REAL + SANDBOX PREVIEW)
  // ============================================================================

  function guessCodeLanguage(fileName) {
    const m = String(fileName || '').toLowerCase().match(/\.[^.]+$/);
    const ext = m ? m[0] : '';
    const map = {
      '.js': 'javascript', '.mjs': 'javascript', '.cjs': 'javascript', '.jsx': 'javascript',
      '.ts': 'typescript', '.tsx': 'typescript',
      '.go': 'go', '.py': 'python', '.html': 'html', '.htm': 'html', '.svg': 'xml', '.xml': 'xml',
      '.css': 'css', '.scss': 'css', '.json': 'json', '.jsonl': 'json',
      '.md': 'markdown', '.markdown': 'markdown', '.sql': 'sql',
      '.c': 'cpp', '.h': 'cpp', '.cpp': 'cpp', '.hpp': 'cpp', '.cc': 'cpp'
    };
    return map[ext] || 'javascript';
  }

  function mountCodeStudio(doc, host, pack, entryUrl, client, opts) {
    const assets = PACK_RUNTIME_ASSETS['code-studio'];
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    let cmEditor = null;
    let currentRelPath = opts.relPath || '';
    let currentVersion = opts.version || '';
    let darkTheme = false;
    let codeValue = String(opts.initialCode || '');

    const initialLang = opts.language || guessCodeLanguage(currentRelPath || opts.fileName);
    const langSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Lenguaje de código' },
      ['javascript', 'typescript', 'go', 'python', 'html', 'css', 'json', 'markdown', 'sql', 'xml', 'cpp', 'text'].map((l) =>
        el(doc, 'option', { value: l, textContent: l, selected: l === initialLang })
      )
    );
    const folderSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Archivo de código de la carpeta' }, [
      el(doc, 'option', { value: '', textContent: currentRelPath ? ('Actual: ' + currentRelPath) : 'Abrir archivo de la carpeta…' })
    ]);
    populateFolderFileSelect(doc, folderSel, opts, ['.js', '.ts', '.go', '.py', '.html', '.htm', '.css', '.json', '.md', '.sql', '.xml', '.cpp', '.c', '.h', '.txt', '.yml', '.yaml', '.sh', '.ps1']);

    const cmMount = el(doc, 'div', { className: 'suiso-cm-host', 'data-codemirror-mount': entryUrl });
    const fallbackArea = el(doc, 'textarea', {
      className: 'aero-input',
      rows: '14',
      value: codeValue,
      spellcheck: 'false',
      'aria-label': 'Editor de código'
    });
    cmMount.appendChild(fallbackArea);

    const previewFrame = el(doc, 'iframe', {
      sandbox: '',
      title: 'Vista previa HTML aislada',
      className: 'v-subpanel hidden',
      style: { width: '100%', minHeight: '280px', background: '#fff' }
    });
    const status = el(doc, 'div', { className: 'muted-note', textContent: 'Cargando CodeMirror 6 offline…' });

    function getCode() {
      if (cmEditor && typeof cmEditor.getValue === 'function') return cmEditor.getValue();
      return fallbackArea.value || '';
    }
    function setCode(nextVal) {
      codeValue = String(nextVal == null ? '' : nextVal);
      fallbackArea.value = codeValue;
      if (cmEditor && typeof cmEditor.setValue === 'function') {
        cmEditor.setValue(codeValue);
      }
    }

    async function initCodeMirror() {
      try {
        await loadPackScript(client, 'code-studio', assets.script, doc, opts);
        const CM = opts.codeMirror || global.SuisoCodeMirror;
        if (!CM || typeof CM.createEditor !== 'function') {
          status.textContent = 'CodeMirror 6 en espera de bundle (' + entryUrl + ').';
          return;
        }
        clearNode(cmMount);
        cmEditor = CM.createEditor(cmMount, {
          value: getCode(),
          language: langSel.value,
          theme: darkTheme ? 'dark' : 'light',
          dark: darkTheme,
          onChange: (val) => { codeValue = val; }
        });
        status.textContent = 'CodeMirror 6 activo (' + langSel.value + ') · Ctrl+F para buscar/reemplazar.';
      } catch (err) {
        status.textContent = 'No se pudo inicializar CodeMirror 6: ' + err.message;
      }
    }

    langSel.onchange = () => {
      if (cmEditor && typeof cmEditor.setLanguage === 'function') {
        cmEditor.setLanguage(langSel.value);
        status.textContent = 'Sintaxis actualizada: ' + langSel.value;
      }
    };

    const btnTheme = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn silver sm',
      textContent: 'Tema: Claro',
      onclick: () => {
        darkTheme = !darkTheme;
        btnTheme.textContent = darkTheme ? 'Tema: Oscuro' : 'Tema: Claro';
        if (cmEditor && typeof cmEditor.setTheme === 'function') cmEditor.setTheme(darkTheme ? 'dark' : 'light');
        else if (cmEditor && typeof cmEditor.setDark === 'function') cmEditor.setDark(darkTheme);
      }
    });

    const btnSearch = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn silver sm',
      textContent: 'Buscar / Reemplazar',
      onclick: () => {
        if (cmEditor && typeof cmEditor.openSearch === 'function') {
          cmEditor.openSearch();
        } else {
          notify('Usá Ctrl+F dentro del editor CodeMirror 6.');
        }
      }
    });

    const btnSave = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn green sm',
      'data-action': 'code-save',
      textContent: 'Guardar (con respaldo)',
      onclick: async () => {
        try {
          const adapter = getFileAdapter(opts);
          const root = resolveActiveRoot(opts);
          const content = getCode();
          if (adapter && typeof adapter.saveText === 'function' && root && currentRelPath) {
            const res = await adapter.saveText(root, currentRelPath, content, {
              expectedVersion: currentVersion,
              keepConflictCopy: true,
              note: 'editado con Code Studio (CodeMirror 6)'
            });
            if (res && res.conflict) {
              status.textContent = 'Conflicto detectado: guardado en copia ' + res.conflictCopyPath;
            } else {
              if (res && res.entry && res.entry.version) currentVersion = res.entry.version;
              status.textContent = 'Guardado atómico con copia en historial: ' + currentRelPath;
            }
            notify(status.textContent);
            if (opts && typeof opts.onRefresh === 'function') opts.onRefresh();
            return;
          }
          const outName = currentRelPath || ('codigo-' + stampNow() + '.' + (langSel.value === 'javascript' ? 'js' : langSel.value));
          await saveTextCopySafe(opts, outName, content, 'creado en Code Studio');
          status.textContent = 'Archivo guardado: ' + outName;
        } catch (err) {
          status.textContent = 'Error al guardar: ' + err.message;
          notify(status.textContent);
        }
      }
    });

    const btnPreview = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn silver sm',
      'data-action': 'code-preview',
      textContent: 'Vista previa HTML aislada',
      onclick: () => {
        const showing = previewFrame.className.indexOf('hidden') >= 0;
        previewFrame.className = showing ? 'v-subpanel' : 'v-subpanel hidden';
        if (showing) {
          previewFrame.setAttribute('srcdoc', getCode());
          status.textContent = 'Vista previa renderizada en <iframe sandbox=""> sin permisos de script.';
        }
      }
    });

    folderSel.onchange = async () => {
      if (!folderSel.value) return;
      const adapter = getFileAdapter(opts);
      const root = resolveActiveRoot(opts);
      if (!adapter || !root) return;
      try {
        const txt = await adapter.readText(root, folderSel.value);
        currentRelPath = folderSel.value;
        currentVersion = '';
        setCode(txt);
        const detected = guessCodeLanguage(currentRelPath);
        langSel.value = detected;
        if (cmEditor && typeof cmEditor.setLanguage === 'function') cmEditor.setLanguage(detected);
        status.textContent = 'Abierto: ' + currentRelPath + ' (' + detected + ').';
      } catch (err) {
        status.textContent = 'Error leyendo archivo: ' + err.message;
      }
    };

    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [folderSel, langSel, btnTheme, btnSearch, btnPreview, btnSave]));
    host.appendChild(cmMount);
    host.appendChild(previewFrame);
    host.appendChild(status);

    // Cargar texto si nos pasaron relPath sin initialCode
    if (!codeValue && currentRelPath && getFileAdapter(opts) && resolveActiveRoot(opts)) {
      getFileAdapter(opts).readText(resolveActiveRoot(opts), currentRelPath)
        .then((txt) => { setCode(txt); })
        .catch(() => {});
    }
    initCodeMirror();

    return {
      getCode: getCode,
      setCode: setCode,
      getLanguage: () => langSel.value,
      destroy: () => {
        if (cmEditor && typeof cmEditor.destroy === 'function') {
          try { cmEditor.destroy(); } catch (_) {}
          cmEditor = null;
        }
      }
    };
  }

  // ============================================================================
  // 12. SUITE 5: WEB STUDIO NIVEL 2 (GRAPESJS REAL)
  // ============================================================================

  const SUISO_GRAPES_BLOCKS = [
    {
      id: 'suiso-hero',
      label: 'Hero Aero',
      category: 'Suiso Aero',
      content: '<section style="padding:44px 24px;border-radius:16px;background:linear-gradient(135deg,#3ea9f5,#1568bf);color:#fff;text-align:center;font-family:Segoe UI,sans-serif"><h1 style="margin:0 0 10px;font-size:32px">Mi Sitio Suiso</h1><p style="margin:0 auto 18px;max-width:560px;opacity:.92">Página visual rápida, liviana y 100% offline sin rastreadores ni CDN.</p><a href="#" style="display:inline-block;padding:10px 24px;border-radius:999px;background:linear-gradient(180deg,#9cf06e,#38a919);color:#fff;font-weight:700;text-decoration:none">Explorar</a></section>'
    },
    {
      id: 'suiso-2col',
      label: '2 Columnas',
      category: 'Suiso Aero',
      content: '<div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:16px;padding:14px 0"><div style="padding:18px;border-radius:12px;border:1px solid #c3dbee;background:#f7fbff"><h3>Columna izquierda</h3><p>Editá este bloque haciendo doble clic sobre el texto.</p></div><div style="padding:18px;border-radius:12px;border:1px solid #c3dbee;background:#f7fbff"><h3>Columna derecha</h3><p>Podés arrastrar más bloques o ajustar estilos en el panel lateral.</p></div></div>'
    },
    {
      id: 'suiso-card',
      label: 'Tarjeta Cristal',
      category: 'Suiso Aero',
      content: '<article style="padding:20px;border-radius:14px;border:1px solid #b5d5ec;background:linear-gradient(180deg,#ffffff,#eef7ff);box-shadow:0 6px 18px rgba(15,58,104,.1);margin:12px 0"><h3 style="margin:0 0 8px;color:#113d66">Tarjeta destacada</h3><p style="margin:0;color:#45647d">Contenido limpio con estilo Frutiger Aero.</p></article>'
    },
    {
      id: 'suiso-gallery',
      label: 'Galería 3x',
      category: 'Suiso Aero',
      content: '<div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:12px;padding:12px 0"><figure style="margin:0;padding:10px;border-radius:10px;border:1px solid #cde2f3;background:#fff;text-align:center"><div style="height:100px;border-radius:8px;background:linear-gradient(135deg,#8ee6ff,#48b9f2)"></div><figcaption style="margin-top:6px;font-size:13px">Imagen 1</figcaption></figure><figure style="margin:0;padding:10px;border-radius:10px;border:1px solid #cde2f3;background:#fff;text-align:center"><div style="height:100px;border-radius:8px;background:linear-gradient(135deg,#a7e896,#45b539)"></div><figcaption style="margin-top:6px;font-size:13px">Imagen 2</figcaption></figure><figure style="margin:0;padding:10px;border-radius:10px;border:1px solid #cde2f3;background:#fff;text-align:center"><div style="height:100px;border-radius:8px;background:linear-gradient(135deg,#ffd392,#ec7d3a)"></div><figcaption style="margin-top:6px;font-size:13px">Imagen 3</figcaption></figure></div>'
    },
    {
      id: 'suiso-btn',
      label: 'Botón Aero',
      category: 'Suiso Aero',
      content: '<div style="padding:10px 0"><a href="#" style="display:inline-block;padding:10px 22px;border-radius:999px;border:1px solid #1668b0;background:linear-gradient(180deg,#7bc9ff,#1f7dd8 50%,#1465be);color:#fff;font-weight:700;text-decoration:none">Botón principal</a></div>'
    },
    {
      id: 'suiso-quote',
      label: 'Cita',
      category: 'Suiso Aero',
      content: '<blockquote style="margin:14px 0;padding:14px 18px;border-left:4px solid #1d7de2;border-radius:0 10px 10px 0;background:#eef7ff;color:#18456c;font-style:italic">"Tus archivos, tu ritmo y tu sitio web — siempre bajo tu control."</blockquote>'
    },
    {
      id: 'suiso-footer',
      label: 'Pie de página',
      category: 'Suiso Aero',
      content: '<footer style="margin-top:24px;padding:18px;border-top:1px solid #cde2f3;text-align:center;color:#55738c;font-size:13px">Hecho localmente con Suiso · Sin rastreo ni CDN externos.</footer>'
    }
  ];

  function buildCleanExportedSiteHtml(bodyHtml, cssText, opts) {
    const o = opts || {};
    const title = escapeXml(o.title || 'Mi sitio Suiso');
    const customLink = o.preserveCustomCSS ? '  <link rel="stylesheet" href="custom.css">\n' : '';
    return [
      '<!doctype html>',
      '<html lang="es">',
      '<head>',
      '  <meta charset="utf-8">',
      '  <meta name="viewport" content="width=device-width,initial-scale=1">',
      '  <title>' + title + '</title>',
      '  <style>',
      String(cssText || ''),
      '  </style>',
      customLink + '</head>',
      '<body>',
      String(bodyHtml || ''),
      '</body>',
      '</html>'
    ].join('\n');
  }

  function mountWebStudio(doc, host, pack, entryUrl, client, opts) {
    const assets = PACK_RUNTIME_ASSETS['web-studio'];
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    let editor = null;
    let targetRelPath = opts.relPath || 'index.html';

    const keepCustomCSS = el(doc, 'input', { type: 'checkbox', checked: true, 'aria-label': 'Respetar custom.css del sitio Suiso' });
    const folderSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Archivo HTML a editar' }, [
      el(doc, 'option', { value: targetRelPath, textContent: '📄 ' + targetRelPath })
    ]);
    populateFolderFileSelect(doc, folderSel, opts, ['.html', '.htm']);

    const canvasHost = el(doc, 'div', { className: 'suiso-gjs-host', 'data-grapesjs-mount': entryUrl, textContent: 'Cargando lienzo visual GrapesJS Nivel 2…' });
    const status = el(doc, 'div', { className: 'info-note', textContent: 'GrapesJS Nivel 2 respeta custom.css e historial de versiones de Suiso al guardar.' });

    function loadHtmlIntoEditor(rawHtml) {
      if (!editor) return;
      const str = String(rawHtml || '');
      const styleMatch = str.match(/<style[^>]*>([\s\S]*?)<\/style>/i);
      const bodyMatch = str.match(/<body[^>]*>([\s\S]*?)<\/body>/i);
      editor.setComponents(bodyMatch ? bodyMatch[1] : str);
      if (styleMatch) editor.setStyle(styleMatch[1]);
    }

    async function initGrapes() {
      try {
        await loadPackCSS(client, 'web-studio', assets.css, doc, opts);
        await loadPackScript(client, 'web-studio', assets.script, doc, opts);
        const gjs = opts.grapesjs || global.grapesjs;
        if (!gjs || typeof gjs.init !== 'function') {
          status.textContent = 'GrapesJS cargado en ' + entryUrl + ' (esperando instancia en navegador).';
          return;
        }
        clearNode(canvasHost);
        // Bloquear telemetría incorporada de GrapesJS en 127.0.0.1 (regla estricta: cero telemetría / cero red externa).
        try {
          if (global.sessionStorage) {
            const ver = String(gjs.version || (pack && pack.pinnedVersion) || '0.22.5');
            global.sessionStorage.setItem('gjs_telemetry_sent_' + ver, '1');
            global.sessionStorage.setItem('gjs_telemetry_sent_0.22.5', '1');
          }
        } catch (_) {}
        editor = gjs.init({
          container: canvasHost,
          height: '540px',
          width: 'auto',
          fromElement: false,
          storageManager: false,
          noticeOnUnload: false,
          telemetry: false,
          canvas: { styles: [], scripts: [] },
          deviceManager: {
            devices: [
              { id: 'desktop', name: 'Compu', width: '' },
              { id: 'tablet', name: 'Tablet', width: '768px', widthMedia: '992px' },
              { id: 'mobile', name: 'Celular', width: '375px', widthMedia: '480px' }
            ]
          }
        });
        SUISO_GRAPES_BLOCKS.forEach((blk) => {
          editor.BlockManager.add(blk.id, blk);
        });
        if (opts.initialHtml) {
          loadHtmlIntoEditor(opts.initialHtml);
        } else if (opts.relPath) {
          const adapter = getFileAdapter(opts);
          const root = resolveActiveRoot(opts);
          if (adapter && typeof adapter.readText === 'function' && root) {
            try {
              const existing = await adapter.readText(root, targetRelPath);
              if (existing) loadHtmlIntoEditor(existing);
            } catch (_) {
              editor.setComponents(SUISO_GRAPES_BLOCKS[0].content + SUISO_GRAPES_BLOCKS[1].content);
            }
          } else {
            editor.setComponents(SUISO_GRAPES_BLOCKS[0].content + SUISO_GRAPES_BLOCKS[1].content);
          }
        } else {
          editor.setComponents(SUISO_GRAPES_BLOCKS[0].content + SUISO_GRAPES_BLOCKS[1].content);
        }
        status.textContent = 'Web Studio Nivel 2 (GrapesJS) listo: arrastrá bloques desde el panel derecho.';
      } catch (err) {
        status.textContent = 'No se pudo iniciar GrapesJS: ' + err.message;
      }
    }

    folderSel.onchange = async () => {
      const rel = folderSel.value;
      if (!rel) return;
      targetRelPath = rel;
      const adapter = getFileAdapter(opts);
      const root = resolveActiveRoot(opts);
      if (adapter && root) {
        try {
          const txt = await adapter.readText(root, rel);
          loadHtmlIntoEditor(txt);
          status.textContent = 'Cargado ' + rel + ' en Web Studio.';
        } catch (err) {
          status.textContent = 'No se pudo cargar ' + rel + ': ' + err.message;
        }
      }
    };

    const setDevice = (devName) => {
      if (editor && typeof editor.setDevice === 'function') editor.setDevice(devName);
    };

    const btnSave = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn green sm',
      'data-action': 'web-save',
      textContent: 'Guardar con copia en historial',
      onclick: async () => {
        const htmlBody = editor && typeof editor.getHtml === 'function' ? editor.getHtml() : '';
        const cssOut = editor && typeof editor.getCss === 'function' ? editor.getCss() : '';
        const fullDoc = buildCleanExportedSiteHtml(htmlBody, cssOut, {
          title: opts.siteName || 'Mi sitio Suiso',
          preserveCustomCSS: Boolean(keepCustomCSS.checked)
        });
        if (typeof opts.onSaveSite === 'function') {
          opts.onSaveSite({
            preserveCustomCSS: Boolean(keepCustomCSS.checked),
            entryUrl: entryUrl,
            html: fullDoc,
            bodyHtml: htmlBody,
            css: cssOut
          });
        }
        try {
          const res = await saveTextCopySafe(opts, targetRelPath || 'pagina-web-studio.html', fullDoc, 'editado en Web Studio (GrapesJS, custom.css preservado)');
          status.textContent = 'Guardado seguro en ' + res.relPath + ' (custom.css preservado: ' + (keepCustomCSS.checked ? 'sí' : 'no') + ').';
        } catch (err) {
          status.textContent = 'Error guardando sitio: ' + err.message;
          notify(status.textContent);
        }
      }
    });

    const btnExport = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn silver sm',
      textContent: 'Descargar HTML+CSS',
      onclick: () => {
        const htmlBody = editor && typeof editor.getHtml === 'function' ? editor.getHtml() : '';
        const cssOut = editor && typeof editor.getCss === 'function' ? editor.getCss() : '';
        const fullDoc = buildCleanExportedSiteHtml(htmlBody, cssOut, {
          title: opts.siteName || 'Mi sitio Suiso',
          preserveCustomCSS: Boolean(keepCustomCSS.checked)
        });
        triggerLocalDownload(new Blob([fullDoc], { type: 'text/html;charset=utf-8' }), 'suiso-web-studio.html', 'text/html;charset=utf-8');
        notify('HTML+CSS limpio descargado (cero CDN).');
      }
    });

    const lbl = el(doc, 'label', { className: 'muted-note' }, [keepCustomCSS, ' Preservar custom.css']);
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [
      folderSel,
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Compu', onclick: () => setDevice('Compu') }),
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Tablet', onclick: () => setDevice('Tablet') }),
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Celular', onclick: () => setDevice('Celular') }),
      lbl,
      btnExport,
      btnSave
    ]));
    host.appendChild(canvasHost);
    host.appendChild(status);

    initGrapes();

    return {
      preservesCustomCSS: () => Boolean(keepCustomCSS.checked),
      getHtml: () => (editor && typeof editor.getHtml === 'function' ? editor.getHtml() : ''),
      getCss: () => (editor && typeof editor.getCss === 'function' ? editor.getCss() : ''),
      destroy: () => {
        if (editor && typeof editor.destroy === 'function') {
          try { editor.destroy(); } catch (_) {}
          editor = null;
        }
      }
    };
  }

  // ============================================================================
  // 13. SUITE 6: DIAGRAM STUDIO (MERMAID + FABRIC.JS + BOCETOS EXCALIDRAW)
  // ============================================================================

  const MERMAID_PRESETS = {
    flowchart: 'flowchart LR\n  A[Carpeta local] --> B{Suiso Offline}\n  B --> C[Visores 100% locales]\n  B --> D[Publicar con confirmación]',
    sequence: 'sequenceDiagram\n  Usuario->>Suiso: Abrir archivo local\n  Suiso->>MotorGo: Leer en 127.0.0.1\n  MotorGo-->>Usuario: Render offline seguro',
    state: 'stateDiagram-v2\n  [*] --> Privado\n  Privado --> Revision: Preparar\n  Revision --> Publicado: Confirmación usuario\n  Publicado --> Privado: Apagar',
    class: 'classDiagram\n  class Pack {\n    +string id\n    +bool enabled\n    +toggle()\n  }',
    er: 'erDiagram\n  CARPETA ||--o{ ARCHIVO : contiene\n  CARPETA ||--o{ SALA : comparte'
  };

  function safeMountSvgString(doc, targetEl, svgMarkup) {
    clearNode(targetEl);
    if (typeof DOMParser !== 'function') {
      targetEl.textContent = svgMarkup;
      return null;
    }
    const parser = new DOMParser();
    const parsed = parser.parseFromString(String(svgMarkup || ''), 'image/svg+xml');
    const svgRoot = parsed && parsed.documentElement && parsed.documentElement.tagName.toLowerCase() === 'svg'
      ? parsed.documentElement
      : null;
    if (!svgRoot) {
      targetEl.textContent = 'No se pudo interpretar el SVG generado.';
      return null;
    }
    // Eliminar cualquier nodo peligroso o manejador de evento inline antes de insertar.
    const dangerous = svgRoot.querySelectorAll('script, iframe, object, embed');
    dangerous.forEach((n) => n.remove());
    const allNodes = svgRoot.querySelectorAll('*');
    allNodes.forEach((n) => {
      Array.from(n.attributes || []).forEach((at) => {
        const name = at.name.toLowerCase();
        const val = String(at.value || '').trim().toLowerCase();
        if (name.startsWith('on') || ((name === 'href' || name === 'xlink:href') && val.startsWith('javascript:'))) {
          n.removeAttribute(at.name);
        }
      });
    });
    const imported = typeof doc.importNode === 'function' ? doc.importNode(svgRoot, true) : svgRoot;
    targetEl.appendChild(imported);
    return imported;
  }

  async function svgStringToPngBlob(doc, svgMarkup, fallbackW, fallbackH) {
    const svgBlob = new Blob([svgMarkup], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(svgBlob);
    try {
      const img = await new Promise((resolve, reject) => {
        const im = new Image();
        im.onload = () => resolve(im);
        im.onerror = () => reject(new Error('No se pudo rasterizar SVG a PNG'));
        im.src = url;
      });
      const cv = doc.createElement('canvas');
      cv.width = Math.max(100, img.naturalWidth || fallbackW || 900);
      cv.height = Math.max(100, img.naturalHeight || fallbackH || 520);
      const c2d = cv.getContext('2d');
      c2d.fillStyle = '#ffffff';
      c2d.fillRect(0, 0, cv.width, cv.height);
      c2d.drawImage(img, 0, 0, cv.width, cv.height);
      return await new Promise((resolve) => cv.toBlob((b) => resolve(b), 'image/png'));
    } finally {
      try { URL.revokeObjectURL(url); } catch (_) {}
    }
  }

  function mountDiagramStudio(doc, host, pack, entryUrl, client, opts) {
    const assets = PACK_RUNTIME_ASSETS['diagram-studio'];
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    let activeTool = opts.initialTool || (/\.excalidraw$/i.test(opts.relPath || '') ? 'excalidraw' : 'mermaid');
    let fabricCanvas = null;
    let lastMermaidSvg = '';
    let mermaidCounter = 0;
    let renderDebounce = null;
    const cleanups = [];

    // --- Tab 1: Mermaid ---
    const mermaidPane = el(doc, 'div', { className: 'suiso-suite-host' });
    const presetSel = el(doc, 'select', {
      className: 'aero-select sm',
      'aria-label': 'Plantilla Mermaid',
      onchange: () => {
        if (MERMAID_PRESETS[presetSel.value]) {
          srcArea.value = MERMAID_PRESETS[presetSel.value];
          renderMermaidLive();
        }
      }
    }, [
      el(doc, 'option', { value: '', textContent: 'Plantillas Mermaid…' }),
      el(doc, 'option', { value: 'flowchart', textContent: 'Diagrama de flujo' }),
      el(doc, 'option', { value: 'sequence', textContent: 'Secuencia' }),
      el(doc, 'option', { value: 'state', textContent: 'Estados' }),
      el(doc, 'option', { value: 'class', textContent: 'Clases' }),
      el(doc, 'option', { value: 'er', textContent: 'Entidad-Relación' })
    ]);
    const srcArea = el(doc, 'textarea', {
      className: 'aero-input',
      rows: '6',
      value: opts.initialDiagram || MERMAID_PRESETS.flowchart,
      'aria-label': 'Código Mermaid'
    });
    const mermaidStage = el(doc, 'div', { className: 'suiso-diagram-svg-stage', textContent: 'Mermaid listo. Tocá "Renderizar" para dibujar el diagrama.' });
    const mermaidStatus = el(doc, 'div', { className: 'muted-note', textContent: 'Mermaid con securityLevel: strict (cero scripts, cero CDN).' });

    async function renderMermaidLive() {
      try {
        await loadPackScript(client, 'diagram-studio', assets.mermaidScript, doc, opts);
        const mmd = opts.mermaid || global.mermaid;
        if (!mmd || typeof mmd.render !== 'function') {
          mermaidStatus.textContent = 'Mermaid no disponible en este entorno.';
          return;
        }
        if (typeof mmd.initialize === 'function') {
          mmd.initialize({ startOnLoad: false, securityLevel: 'strict', theme: 'default' });
        }
        mermaidCounter += 1;
        const out = await mmd.render('suiso-mmd-' + Date.now() + '-' + mermaidCounter, srcArea.value || '');
        const svgText = typeof out === 'string' ? out : (out && out.svg ? out.svg : '');
        lastMermaidSvg = svgText;
        safeMountSvgString(doc, mermaidStage, svgText);
        mermaidStatus.textContent = 'Diagrama Mermaid renderizado localmente.';
      } catch (err) {
        mermaidStatus.textContent = 'Error de sintaxis Mermaid: ' + (err && err.message ? err.message : String(err));
      }
    }

    srcArea.oninput = () => {
      clearTimeout(renderDebounce);
      renderDebounce = setTimeout(renderMermaidLive, 450);
    };

    mermaidPane.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [
      presetSel,
      el(doc, 'button', { type: 'button', className: 'pill-btn blue sm', textContent: 'Renderizar', onclick: renderMermaidLive }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: 'Guardar .mmd',
        onclick: () => saveTextCopySafe(opts, opts.relPath && /\.mmd$|\.mermaid$/i.test(opts.relPath) ? opts.relPath : ('diagrama-' + stampNow() + '.mmd'), srcArea.value, 'diagrama Mermaid')
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn green sm',
        textContent: 'Exportar SVG',
        onclick: () => {
          if (!lastMermaidSvg) { notify('Renderizá el diagrama primero.'); return; }
          saveTextCopySafe(opts, 'diagrama-' + stampNow() + '.svg', lastMermaidSvg, 'SVG exportado desde Mermaid');
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: 'Exportar PNG',
        onclick: async () => {
          if (!lastMermaidSvg) { notify('Renderizá el diagrama primero.'); return; }
          try {
            const png = await svgStringToPngBlob(doc, lastMermaidSvg, 960, 540);
            await saveBinaryCopySafe(opts, 'diagrama-' + stampNow() + '.png', png, 'image/png', 'PNG exportado desde Mermaid');
          } catch (err) {
            mermaidStatus.textContent = 'Error exportando PNG: ' + err.message;
          }
        }
      })
    ]));
    mermaidPane.appendChild(srcArea);
    mermaidPane.appendChild(mermaidStage);
    mermaidPane.appendChild(mermaidStatus);

    // --- Tab 2: Fabric.js ---
    const fabricPane = el(doc, 'div', { className: 'suiso-suite-host hidden' });
    const fabColor = el(doc, 'input', { type: 'color', value: '#1a7de0', title: 'Color Fabric.js', 'aria-label': 'Color del objeto' });
    const fabSize = el(doc, 'input', { type: 'range', min: '1', max: '20', value: '3', title: 'Grosor de trazo' });
    const fabImgInput = el(doc, 'input', { type: 'file', accept: 'image/*', className: 'hidden' });
    const fabCanvasEl = el(doc, 'canvas', { width: '860', height: '460' });
    const fabStatus = el(doc, 'div', { className: 'muted-note', textContent: 'Lienzo vectorial Fabric.js offline.' });

    async function ensureFabricCanvas() {
      if (fabricCanvas) return fabricCanvas;
      await loadPackScript(client, 'diagram-studio', assets.fabricScript, doc, opts);
      const F = opts.fabric || global.fabric;
      if (!F || !F.Canvas) {
        fabStatus.textContent = 'Fabric.js no disponible en este entorno.';
        return null;
      }
      fabricCanvas = new F.Canvas(fabCanvasEl, {
        width: 860,
        height: 460,
        backgroundColor: '#ffffff',
        isDrawingMode: false
      });
      fabStatus.textContent = 'Fabric.js activo: seleccioná, dibujá o agregá formas vectoriales.';
      return fabricCanvas;
    }

    fabImgInput.onchange = async () => {
      const f = fabImgInput.files && fabImgInput.files[0];
      if (!f) return;
      const cv = await ensureFabricCanvas();
      const F = opts.fabric || global.fabric;
      if (!cv || !F) return;
      const objUrl = URL.createObjectURL(f);
      try {
        const ImgCls = F.FabricImage || F.Image;
        if (ImgCls && typeof ImgCls.fromURL === 'function') {
          const maybePromise = ImgCls.fromURL(objUrl, { crossOrigin: 'anonymous' });
          const imgObj = (maybePromise && typeof maybePromise.then === 'function')
            ? await maybePromise
            : await new Promise((res) => ImgCls.fromURL(objUrl, res));
          if (imgObj) {
            imgObj.scaleToWidth(Math.min(320, imgObj.width || 320));
            cv.add(imgObj);
            cv.renderAll();
          }
        }
      } catch (err) {
        fabStatus.textContent = 'Error insertando imagen: ' + err.message;
      } finally {
        fabImgInput.value = '';
      }
    };

    fabricPane.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Seleccionar', onclick: async () => { const cv = await ensureFabricCanvas(); if (cv) cv.isDrawingMode = false; } }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn blue sm',
        textContent: 'Dibujo libre',
        onclick: async () => {
          const cv = await ensureFabricCanvas();
          const F = opts.fabric || global.fabric;
          if (!cv) return;
          cv.isDrawingMode = true;
          if (!cv.freeDrawingBrush && F && F.PencilBrush) cv.freeDrawingBrush = new F.PencilBrush(cv);
          if (cv.freeDrawingBrush) {
            cv.freeDrawingBrush.color = fabColor.value;
            cv.freeDrawingBrush.width = Number(fabSize.value) || 3;
          }
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: '+ Rect',
        onclick: async () => {
          const cv = await ensureFabricCanvas();
          const F = opts.fabric || global.fabric;
          if (!cv || !F) return;
          cv.isDrawingMode = false;
          cv.add(new F.Rect({ left: 80, top: 80, width: 140, height: 90, fill: 'transparent', stroke: fabColor.value, strokeWidth: Number(fabSize.value) || 2, rx: 6, ry: 6 }));
          cv.renderAll();
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: '+ Círculo',
        onclick: async () => {
          const cv = await ensureFabricCanvas();
          const F = opts.fabric || global.fabric;
          if (!cv || !F) return;
          cv.isDrawingMode = false;
          cv.add(new F.Circle({ left: 160, top: 120, radius: 54, fill: 'transparent', stroke: fabColor.value, strokeWidth: Number(fabSize.value) || 2 }));
          cv.renderAll();
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: '+ Triángulo',
        onclick: async () => {
          const cv = await ensureFabricCanvas();
          const F = opts.fabric || global.fabric;
          if (!cv || !F) return;
          cv.isDrawingMode = false;
          cv.add(new F.Triangle({ left: 240, top: 100, width: 110, height: 100, fill: 'transparent', stroke: fabColor.value, strokeWidth: Number(fabSize.value) || 2 }));
          cv.renderAll();
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: '+ Texto',
        onclick: async () => {
          const cv = await ensureFabricCanvas();
          const F = opts.fabric || global.fabric;
          if (!cv || !F) return;
          cv.isDrawingMode = false;
          const TxtCls = F.IText || F.Textbox || F.Text;
          cv.add(new TxtCls('Etiqueta Suiso', { left: 120, top: 140, fill: fabColor.value, fontSize: 22, fontFamily: 'Segoe UI, sans-serif' }));
          cv.renderAll();
        }
      }),
      fabColor,
      fabSize,
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: '+ Imagen', onclick: () => fabImgInput.click() }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: 'Borrar sel.',
        onclick: () => {
          if (!fabricCanvas) return;
          const act = fabricCanvas.getActiveObjects ? fabricCanvas.getActiveObjects() : [];
          act.forEach((o) => fabricCanvas.remove(o));
          if (fabricCanvas.discardActiveObject) fabricCanvas.discardActiveObject();
          fabricCanvas.renderAll();
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: 'Limpiar',
        onclick: () => { if (fabricCanvas) { fabricCanvas.clear(); fabricCanvas.backgroundColor = '#ffffff'; fabricCanvas.renderAll(); } }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn green sm',
        textContent: 'Exportar PNG',
        onclick: async () => {
          const cv = await ensureFabricCanvas();
          if (!cv) return;
          const dataUrl = cv.toDataURL({ format: 'png' });
          const bytes = base64ToBytes(dataUrl.split(',')[1] || '');
          await saveBinaryCopySafe(opts, 'lienzo-fabric-' + stampNow() + '.png', bytes, 'image/png', 'exportado desde Fabric.js');
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: 'Exportar SVG',
        onclick: async () => {
          const cv = await ensureFabricCanvas();
          if (!cv) return;
          await saveTextCopySafe(opts, 'lienzo-fabric-' + stampNow() + '.svg', cv.toSVG(), 'SVG exportado desde Fabric.js');
        }
      }),
      fabImgInput
    ]));
    fabricPane.appendChild(el(doc, 'div', { className: 'suiso-diagram-canvas-wrap' }, [fabCanvasEl]));
    fabricPane.appendChild(fabStatus);

    // --- Tab 3: Bocetos / Excalidraw (Rough.js + JSON .excalidraw) ---
    const sketchPane = el(doc, 'div', { className: 'suiso-suite-host hidden' });
    let sketchTool = 'rectangle';
    let sketchElements = [];
    let undoStack = [];
    let redoStack = [];
    let roughLib = null;
    let draftEl = null;

    if (opts.initialExcalidraw) {
      try {
        sketchElements = parseExcalidrawJSON(opts.initialExcalidraw).elements;
      } catch (_) {}
    }

    const skToolSel = el(doc, 'select', {
      className: 'aero-select sm',
      'aria-label': 'Herramienta de boceto',
      onchange: () => { sketchTool = skToolSel.value; }
    }, [
      ['rectangle', 'Rectángulo'],
      ['ellipse', 'Elipse'],
      ['diamond', 'Rombo'],
      ['arrow', 'Flecha'],
      ['line', 'Línea'],
      ['freedraw', 'Trazo libre'],
      ['text', 'Texto']
    ].map(([v, l]) => el(doc, 'option', { value: v, textContent: l })));

    const skColor = el(doc, 'input', { type: 'color', value: '#103c64', title: 'Color de trazo' });
    const skFill = el(doc, 'input', { type: 'color', value: '#dff1ff', title: 'Color de relleno' });
    const skFillChk = el(doc, 'input', { type: 'checkbox', checked: false, 'aria-label': 'Usar relleno' });
    const skCanvas = el(doc, 'canvas', { width: '860', height: '460', className: 'suiso-sketch-canvas' });
    const skImportInp = el(doc, 'input', { type: 'file', accept: '.excalidraw,.json,application/json', className: 'hidden' });
    const skStatus = el(doc, 'div', { className: 'muted-note', textContent: 'Pizarra de bocetos Rough.js compatible con formato .excalidraw (v2).' });

    function pushUndoSnapshot() {
      undoStack.push(JSON.parse(JSON.stringify(sketchElements)));
      if (undoStack.length > 50) undoStack.shift();
      redoStack = [];
    }

    function redrawSketch() {
      const c2d = skCanvas.getContext ? skCanvas.getContext('2d') : null;
      if (!c2d) return;
      c2d.fillStyle = '#ffffff';
      c2d.fillRect(0, 0, skCanvas.width, skCanvas.height);
      const rc = roughLib && typeof roughLib.canvas === 'function' ? roughLib.canvas(skCanvas) : null;
      const list = draftEl ? sketchElements.concat([draftEl]) : sketchElements;
      list.forEach((it) => {
        const ropts = {
          stroke: it.strokeColor || '#103c64',
          strokeWidth: it.strokeWidth || 2,
          roughness: it.roughness !== undefined ? it.roughness : 1.4,
          seed: it.seed || 42,
          fill: it.backgroundColor && it.backgroundColor !== 'transparent' ? it.backgroundColor : undefined,
          fillStyle: it.fillStyle || 'hachure'
        };
        if (it.type === 'rectangle') {
          if (rc) rc.rectangle(it.x, it.y, it.width, it.height, ropts);
          else { c2d.strokeStyle = ropts.stroke; c2d.strokeRect(it.x, it.y, it.width, it.height); }
        } else if (it.type === 'ellipse') {
          if (rc) rc.ellipse(it.x + it.width / 2, it.y + it.height / 2, Math.abs(it.width), Math.abs(it.height), ropts);
          else { c2d.beginPath(); c2d.ellipse(it.x + it.width / 2, it.y + it.height / 2, Math.abs(it.width / 2), Math.abs(it.height / 2), 0, 0, Math.PI * 2); c2d.stroke(); }
        } else if (it.type === 'diamond') {
          const pts = [
            [it.x + it.width / 2, it.y],
            [it.x + it.width, it.y + it.height / 2],
            [it.x + it.width / 2, it.y + it.height],
            [it.x, it.y + it.height / 2]
          ];
          if (rc) rc.polygon(pts, ropts);
          else { c2d.beginPath(); c2d.moveTo(pts[0][0], pts[0][1]); pts.slice(1).forEach((p) => c2d.lineTo(p[0], p[1])); c2d.closePath(); c2d.stroke(); }
        } else if (it.type === 'line' || it.type === 'arrow') {
          const x2 = it.x + it.width;
          const y2 = it.y + it.height;
          if (rc) rc.line(it.x, it.y, x2, y2, ropts);
          else { c2d.beginPath(); c2d.moveTo(it.x, it.y); c2d.lineTo(x2, y2); c2d.stroke(); }
          if (it.type === 'arrow') {
            const ang = Math.atan2(y2 - it.y, x2 - it.x);
            const hl = 14;
            const p1 = [x2 - hl * Math.cos(ang - 0.45), y2 - hl * Math.sin(ang - 0.45)];
            const p2 = [x2 - hl * Math.cos(ang + 0.45), y2 - hl * Math.sin(ang + 0.45)];
            if (rc) {
              rc.line(x2, y2, p1[0], p1[1], ropts);
              rc.line(x2, y2, p2[0], p2[1], ropts);
            } else {
              c2d.beginPath(); c2d.moveTo(p1[0], p1[1]); c2d.lineTo(x2, y2); c2d.lineTo(p2[0], p2[1]); c2d.stroke();
            }
          }
        } else if (it.type === 'freedraw' && Array.isArray(it.points) && it.points.length > 1) {
          c2d.save();
          c2d.strokeStyle = ropts.stroke;
          c2d.lineWidth = ropts.strokeWidth;
          c2d.lineCap = 'round';
          c2d.lineJoin = 'round';
          c2d.beginPath();
          c2d.moveTo(it.x + it.points[0][0], it.y + it.points[0][1]);
          for (let i = 1; i < it.points.length; i++) {
            c2d.lineTo(it.x + it.points[i][0], it.y + it.points[i][1]);
          }
          c2d.stroke();
          c2d.restore();
        } else if (it.type === 'text') {
          c2d.save();
          c2d.fillStyle = ropts.stroke;
          c2d.font = (it.fontSize || 18) + 'px "Segoe UI", sans-serif';
          c2d.fillText(it.text || '', it.x, it.y + (it.fontSize || 18));
          c2d.restore();
        }
      });
    }

    async function ensureRoughReady() {
      if (roughLib) return roughLib;
      try {
        await loadPackScript(client, 'diagram-studio', assets.roughScript, doc, opts);
        roughLib = opts.rough || global.rough || null;
        if (roughLib) skStatus.textContent = 'Rough.js activo · dibujá libremente o importá/exportá .excalidraw.';
      } catch (err) {
        skStatus.textContent = 'Rough.js pendiente (' + err.message + '), usando trazado Canvas 2D.';
      }
      redrawSketch();
      return roughLib;
    }

    if (typeof skCanvas.addEventListener === 'function') {
      const toPt = (ev) => {
        const r = skCanvas.getBoundingClientRect();
        const src = ev.touches ? ev.touches[0] : ev;
        return {
          x: ((src.clientX - r.left) / (r.width || 1)) * skCanvas.width,
          y: ((src.clientY - r.top) / (r.height || 1)) * skCanvas.height
        };
      };
      const onDown = (ev) => {
        const pt = toPt(ev);
        if (sketchTool === 'text') {
          const txt = typeof global.prompt === 'function' ? global.prompt('Texto para el boceto:', 'Idea clave') : 'Nota';
          if (txt && txt.trim()) {
            pushUndoSnapshot();
            sketchElements.push({
              id: 'sk-' + Date.now(),
              type: 'text',
              x: pt.x,
              y: pt.y,
              width: txt.length * 10,
              height: 24,
              text: txt.trim(),
              fontSize: 18,
              strokeColor: skColor.value,
              backgroundColor: 'transparent',
              strokeWidth: 2,
              roughness: 1.4,
              seed: Math.floor(Math.random() * 99999)
            });
            redrawSketch();
          }
          return;
        }
        draftEl = {
          id: 'sk-' + Date.now(),
          type: sketchTool,
          x: pt.x,
          y: pt.y,
          width: 0,
          height: 0,
          strokeColor: skColor.value,
          backgroundColor: skFillChk.checked ? skFill.value : 'transparent',
          strokeWidth: 2,
          roughness: 1.4,
          seed: Math.floor(Math.random() * 99999),
          points: sketchTool === 'freedraw' ? [[0, 0]] : undefined
        };
      };
      const onMove = (ev) => {
        if (!draftEl) return;
        if (ev.cancelable) ev.preventDefault();
        const pt = toPt(ev);
        if (draftEl.type === 'freedraw') {
          draftEl.points.push([pt.x - draftEl.x, pt.y - draftEl.y]);
        } else {
          draftEl.width = pt.x - draftEl.x;
          draftEl.height = pt.y - draftEl.y;
          if (draftEl.type === 'line' || draftEl.type === 'arrow') {
            draftEl.points = [[0, 0], [draftEl.width, draftEl.height]];
          }
        }
        redrawSketch();
      };
      const onUp = () => {
        if (!draftEl) return;
        pushUndoSnapshot();
        sketchElements.push(draftEl);
        draftEl = null;
        redrawSketch();
      };
      skCanvas.addEventListener('mousedown', onDown);
      skCanvas.addEventListener('mousemove', onMove);
      if (typeof global.addEventListener === 'function') {
        global.addEventListener('mouseup', onUp);
        cleanups.push(() => global.removeEventListener('mouseup', onUp));
      }
      skCanvas.addEventListener('touchstart', onDown, { passive: false });
      skCanvas.addEventListener('touchmove', onMove, { passive: false });
      skCanvas.addEventListener('touchend', onUp);
    }

    skImportInp.onchange = async () => {
      const f = skImportInp.files && skImportInp.files[0];
      if (!f) return;
      try {
        const parsed = parseExcalidrawJSON(await f.text());
        pushUndoSnapshot();
        sketchElements = parsed.elements;
        redrawSketch();
        skStatus.textContent = 'Importado .excalidraw (' + sketchElements.length + ' elementos).';
      } catch (err) {
        skStatus.textContent = 'Error importando .excalidraw: ' + err.message;
      } finally {
        skImportInp.value = '';
      }
    };

    sketchPane.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [
      skToolSel,
      skColor,
      el(doc, 'label', { className: 'muted-note' }, [skFillChk, ' Relleno']),
      skFill,
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: '↶ Deshacer',
        onclick: () => {
          if (!undoStack.length) return;
          redoStack.push(JSON.parse(JSON.stringify(sketchElements)));
          sketchElements = undoStack.pop();
          redrawSketch();
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: '↷ Rehacer',
        onclick: () => {
          if (!redoStack.length) return;
          undoStack.push(JSON.parse(JSON.stringify(sketchElements)));
          sketchElements = redoStack.pop();
          redrawSketch();
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: 'Limpiar',
        onclick: () => { pushUndoSnapshot(); sketchElements = []; redrawSketch(); }
      }),
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Importar .excalidraw', onclick: () => skImportInp.click() }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn green sm',
        textContent: 'Guardar .excalidraw',
        onclick: () => {
          const json = JSON.stringify(exportExcalidrawJSON(sketchElements), null, 2);
          const target = (opts.relPath && /\.excalidraw$/i.test(opts.relPath)) ? opts.relPath : ('boceto-' + stampNow() + '.excalidraw');
          saveTextCopySafe(opts, target, json, 'boceto guardado desde Diagram Studio');
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: 'Exportar SVG',
        onclick: () => {
          const svg = renderSketchElementsToSVG(sketchElements, { width: skCanvas.width, height: skCanvas.height });
          saveTextCopySafe(opts, 'boceto-' + stampNow() + '.svg', svg, 'SVG exportado desde Bocetos');
        }
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: 'Exportar PNG',
        onclick: async () => {
          const dataUrl = skCanvas.toDataURL('image/png');
          const bytes = base64ToBytes(dataUrl.split(',')[1] || '');
          await saveBinaryCopySafe(opts, 'boceto-' + stampNow() + '.png', bytes, 'image/png', 'PNG exportado desde Bocetos');
        }
      }),
      skImportInp
    ]));
    sketchPane.appendChild(el(doc, 'div', { className: 'suiso-diagram-canvas-wrap' }, [skCanvas]));
    sketchPane.appendChild(skStatus);

    const btnTabMmd = el(doc, 'button', { type: 'button', className: 'pill-btn blue sm', textContent: 'Mermaid', onclick: () => setTool('mermaid') });
    const btnTabFab = el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Fabric.js', onclick: () => setTool('fabric') });
    const btnTabEx = el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Bocetos / Excalidraw', onclick: () => setTool('excalidraw') });
    const stageWrap = el(doc, 'div', { 'data-diagram-stage': activeTool }, [mermaidPane, fabricPane, sketchPane]);

    function setTool(tool) {
      activeTool = tool;
      stageWrap.setAttribute('data-diagram-stage', tool);
      mermaidPane.className = tool === 'mermaid' ? 'suiso-suite-host' : 'suiso-suite-host hidden';
      fabricPane.className = tool === 'fabric' ? 'suiso-suite-host' : 'suiso-suite-host hidden';
      sketchPane.className = tool === 'excalidraw' ? 'suiso-suite-host' : 'suiso-suite-host hidden';
      btnTabMmd.className = 'pill-btn ' + (tool === 'mermaid' ? 'blue' : 'silver') + ' sm';
      btnTabFab.className = 'pill-btn ' + (tool === 'fabric' ? 'blue' : 'silver') + ' sm';
      btnTabEx.className = 'pill-btn ' + (tool === 'excalidraw' ? 'blue' : 'silver') + ' sm';
      if (tool === 'mermaid') renderMermaidLive();
      else if (tool === 'fabric') ensureFabricCanvas();
      else if (tool === 'excalidraw') ensureRoughReady();
    }

    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [btnTabMmd, btnTabFab, btnTabEx]));
    host.appendChild(stageWrap);
    setTool(activeTool);

    return {
      getTool: () => activeTool,
      setTool: setTool,
      getSketchElements: () => sketchElements.slice(),
      destroy: () => {
        clearTimeout(renderDebounce);
        cleanups.forEach((fn) => { try { fn(); } catch (_) {} });
        if (fabricCanvas && typeof fabricCanvas.dispose === 'function') {
          try { fabricCanvas.dispose(); } catch (_) {}
          fabricCanvas = null;
        }
      }
    };
  }

  // ============================================================================
  // 14. SUITE 7: COLLAB STUDIO (YJS CRDT REAL SOBRE RELÉ GO STDLIB)
  // ============================================================================

  function mountCollabYjsStudio(doc, host, pack, entryUrl, client, opts) {
    const assets = PACK_RUNTIME_ASSETS['collab-yjs'];
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    let mode = opts.mode || 'markdown';
    let docId = opts.docId || 'suiso-collab-doc';
    let session = null;
    let relay = null;
    let drawing = false;
    let activePoints = [];

    const docInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: docId, placeholder: 'ID de documento o sala', 'aria-label': 'ID de documento colaborativo' });
    const statusPill = el(doc, 'span', { className: 'status-pill', textContent: 'Inicializando Yjs…' });
    const stage = el(doc, 'div', { className: 'v-subpanel', 'data-collab-mode': mode });

    // Markdown UI
    const mdArea = el(doc, 'textarea', {
      className: 'aero-input',
      rows: '9',
      value: opts.initialMarkdown || '',
      placeholder: 'Escribí Markdown colaborativo en vivo (sincronizado vía Yjs CRDT)…',
      'aria-label': 'Markdown colaborativo'
    });
    const mdPreview = el(doc, 'div', { className: 'v-text-pane', style: { minHeight: '140px', maxHeight: '240px' } });

    // Kanban UI
    const kbInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', placeholder: 'Nueva tarjeta Kanban…', 'aria-label': 'Nueva tarjeta Kanban' });
    const kbColSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Columna inicial' }, [
      el(doc, 'option', { value: 'todo', textContent: 'Pendiente' }),
      el(doc, 'option', { value: 'doing', textContent: 'En curso' }),
      el(doc, 'option', { value: 'done', textContent: 'Listo' })
    ]);
    const kbGrid = el(doc, 'div', { className: 'suiso-kanban-grid' });

    // Pizarra colaborativa UI
    const wbColor = el(doc, 'input', { type: 'color', value: '#1675d1', title: 'Color del trazo' });
    const wbWidth = el(doc, 'input', { type: 'range', min: '2', max: '16', value: '4', title: 'Grosor del trazo' });
    const wbCanvas = el(doc, 'canvas', { width: '820', height: '380', className: 'suiso-sketch-canvas' });

    function renderMdPreview(raw) {
      clearNode(mdPreview);
      const blocks = (global.FischglasCore && typeof global.FischglasCore.parseMarkdownBlocks === 'function')
        ? global.FischglasCore.parseMarkdownBlocks(raw)
        : [{ type: 'p', text: raw }];
      blocks.forEach((b) => {
        if (b.type === 'code') mdPreview.appendChild(el(doc, 'pre', { className: 'v-pre', textContent: b.text }));
        else if (b.type === 'h1' || b.type === 'h2' || b.type === 'h3') mdPreview.appendChild(el(doc, b.type, { textContent: b.text }));
        else if (b.type === 'li') mdPreview.appendChild(el(doc, 'div', { textContent: '• ' + b.text }));
        else if (b.type === 'quote') mdPreview.appendChild(el(doc, 'blockquote', { textContent: b.text }));
        else if (b.text) mdPreview.appendChild(el(doc, 'p', { textContent: b.text }));
      });
    }

    function renderKanban(cards) {
      clearNode(kbGrid);
      const cols = [
        ['todo', 'Pendiente'],
        ['doing', 'En curso'],
        ['done', 'Listo']
      ];
      const list = Array.isArray(cards) ? cards : [];
      cols.forEach(([colId, label], cIdx) => {
        const colCards = list.filter((c) => c && (c.col || 'todo') === colId);
        const colBox = el(doc, 'div', { className: 'suiso-kanban-col', 'data-kanban-col': colId }, [
          el(doc, 'strong', { textContent: label + ' (' + colCards.length + ')' })
        ]);
        colCards.forEach((card) => {
          const btns = [];
          if (cIdx > 0) {
            btns.push(el(doc, 'button', {
              type: 'button',
              className: 'pill-btn silver sm',
              textContent: '←',
              title: 'Mover a ' + cols[cIdx - 1][1],
              onclick: () => session && session.moveKanbanCard(card.id, cols[cIdx - 1][0])
            }));
          }
          if (cIdx < cols.length - 1) {
            btns.push(el(doc, 'button', {
              type: 'button',
              className: 'pill-btn silver sm',
              textContent: '→',
              title: 'Mover a ' + cols[cIdx + 1][1],
              onclick: () => session && session.moveKanbanCard(card.id, cols[cIdx + 1][0])
            }));
          }
          btns.push(el(doc, 'button', {
            type: 'button',
            className: 'pill-btn silver sm',
            textContent: '✕',
            title: 'Quitar tarjeta',
            onclick: () => session && session.deleteKanbanCard(card.id)
          }));
          colBox.appendChild(el(doc, 'div', { className: 'suiso-kanban-card' }, [
            el(doc, 'span', { textContent: card.title }),
            el(doc, 'div', { className: 'v-toolbar' }, btns)
          ]));
        });
        kbGrid.appendChild(colBox);
      });
    }

    function redrawWhiteboard(strokes) {
      const c2d = wbCanvas.getContext ? wbCanvas.getContext('2d') : null;
      if (!c2d) return;
      c2d.fillStyle = '#ffffff';
      c2d.fillRect(0, 0, wbCanvas.width, wbCanvas.height);
      (strokes || []).forEach((st) => {
        if (!st || !Array.isArray(st.points) || st.points.length === 0) return;
        c2d.save();
        c2d.strokeStyle = sanitizeColor(st.color, '#1675d1');
        c2d.lineWidth = Math.max(1, Number(st.width) || 3);
        c2d.lineCap = 'round';
        c2d.lineJoin = 'round';
        c2d.beginPath();
        c2d.moveTo(st.points[0][0], st.points[0][1]);
        for (let i = 1; i < st.points.length; i++) c2d.lineTo(st.points[i][0], st.points[i][1]);
        c2d.stroke();
        c2d.restore();
      });
    }

    function syncViewsFromSession() {
      if (!session) return;
      const st = session.getState();
      if (mdArea.value !== st.markdown) mdArea.value = st.markdown;
      renderMdPreview(st.markdown);
      renderKanban(st.kanban);
      redrawWhiteboard(st.strokes);
    }

    mdArea.oninput = () => {
      renderMdPreview(mdArea.value);
      if (session) session.setMarkdown(mdArea.value);
    };

    const btnAddCard = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn blue sm',
      textContent: '+ Agregar tarjeta',
      onclick: () => {
        if (!session) return;
        const added = session.addKanbanCard(kbInput.value, kbColSel.value);
        if (added) kbInput.value = '';
      }
    });

    if (typeof wbCanvas.addEventListener === 'function') {
      const getPos = (ev) => {
        const r = wbCanvas.getBoundingClientRect();
        const src = ev.touches ? ev.touches[0] : ev;
        return [
          ((src.clientX - r.left) / (r.width || 1)) * wbCanvas.width,
          ((src.clientY - r.top) / (r.height || 1)) * wbCanvas.height
        ];
      };
      wbCanvas.addEventListener('mousedown', (ev) => { drawing = true; activePoints = [getPos(ev)]; });
      wbCanvas.addEventListener('mousemove', (ev) => {
        if (!drawing) return;
        const p = getPos(ev);
        activePoints.push(p);
        const c2d = wbCanvas.getContext('2d');
        if (c2d && activePoints.length >= 2) {
          const prev = activePoints[activePoints.length - 2];
          c2d.strokeStyle = wbColor.value;
          c2d.lineWidth = Number(wbWidth.value) || 4;
          c2d.lineCap = 'round';
          c2d.beginPath();
          c2d.moveTo(prev[0], prev[1]);
          c2d.lineTo(p[0], p[1]);
          c2d.stroke();
        }
      });
      const finishStroke = () => {
        if (!drawing) return;
        drawing = false;
        if (session && activePoints.length > 0) {
          session.addStroke({ color: wbColor.value, width: Number(wbWidth.value) || 4, points: activePoints });
        }
        activePoints = [];
      };
      wbCanvas.addEventListener('mouseup', finishStroke);
      wbCanvas.addEventListener('mouseleave', finishStroke);
      wbCanvas.addEventListener('touchstart', (ev) => { ev.preventDefault(); drawing = true; activePoints = [getPos(ev)]; }, { passive: false });
      wbCanvas.addEventListener('touchmove', (ev) => {
        if (!drawing) return;
        ev.preventDefault();
        activePoints.push(getPos(ev));
      }, { passive: false });
      wbCanvas.addEventListener('touchend', finishStroke);
    }

    function renderMode() {
      clearNode(stage);
      stage.setAttribute('data-collab-mode', mode);
      if (mode === 'markdown') {
        stage.appendChild(mdArea);
        stage.appendChild(mdPreview);
        renderMdPreview(mdArea.value);
      } else if (mode === 'kanban') {
        stage.appendChild(el(doc, 'div', { className: 'v-toolbar', style: { marginBottom: '8px' } }, [kbInput, kbColSel, btnAddCard]));
        stage.appendChild(kbGrid);
        renderKanban(session ? session.getState().kanban : []);
      } else {
        stage.appendChild(el(doc, 'div', { className: 'v-toolbar', style: { marginBottom: '8px' } }, [
          el(doc, 'span', { className: 'muted-note', textContent: 'Trazo:' }),
          wbColor,
          wbWidth,
          el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Limpiar pizarra', onclick: () => session && session.clearStrokes() })
        ]));
        stage.appendChild(wbCanvas);
        redrawWhiteboard(session ? session.getState().strokes : []);
      }
    }

    async function connectDoc(nextDocId) {
      if (session) { session.destroy(); session = null; }
      if (relay) { relay.stop(); relay = null; }
      docId = String(nextDocId || 'suiso-collab-doc').trim() || 'suiso-collab-doc';
      docInput.value = docId;

      relay = new YjsRelayClient({
        baseURL: opts.yjsBaseURL !== undefined ? opts.yjsBaseURL : opts.baseURL,
        docId: docId,
        token: opts.token,
        tokenHeader: opts.tokenHeader,
        fetch: opts.fetch,
        onUpdate: (bytes, seq) => {
          statusPill.className = 'status-pill ok';
          statusPill.textContent = 'Sincronizado · seq ' + seq;
          if (typeof opts.onYjsUpdate === 'function') opts.onYjsUpdate(bytes, seq);
        },
        onStatus: (st) => {
          statusPill.className = st.connected ? 'status-pill ok' : 'status-pill';
          statusPill.textContent = st.connected ? ('Conectado · seq ' + st.seq) : ('Sin conexión · seq ' + st.seq);
        }
      });

      try {
        await loadPackScript(client, 'collab-yjs', assets.script, doc, opts);
        const Y = opts.yjs || global.SuisoYjs || global.Y;
        if (!Y || typeof Y.Doc !== 'function') {
          statusPill.textContent = 'Relé listo · esperando Yjs bundle';
          return;
        }
        session = createYjsCollabSession(Y, relay, {
          onChange: syncViewsFromSession,
          onError: (err) => { statusPill.textContent = 'Error Yjs: ' + (err && err.message || err); }
        });
        if (opts.initialMarkdown && !session.getState().markdown) {
          session.setMarkdown(opts.initialMarkdown);
        }
        if (!opts.skipAutoStart) {
          relay.start();
        }
        statusPill.className = 'status-pill ok';
        statusPill.textContent = 'Yjs CRDT activo · doc "' + docId + '"';
        syncViewsFromSession();
      } catch (err) {
        statusPill.className = 'status-pill err';
        statusPill.textContent = 'Error cargando Yjs: ' + err.message;
      }
    }

    const btnSaveSnap = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn green sm',
      textContent: 'Guardar snapshot',
      onclick: async () => {
        if (mode === 'markdown') {
          await saveTextCopySafe(opts, docId + '-' + stampNow() + '.md', mdArea.value, 'snapshot Markdown colaborativo Yjs');
        } else if (mode === 'kanban') {
          const data = session ? session.getState().kanban : [];
          await saveTextCopySafe(opts, docId + '-kanban-' + stampNow() + '.json', JSON.stringify(data, null, 2), 'snapshot Kanban colaborativo Yjs');
        } else {
          const dataUrl = wbCanvas.toDataURL('image/png');
          await saveBinaryCopySafe(opts, docId + '-pizarra-' + stampNow() + '.png', base64ToBytes(dataUrl.split(',')[1] || ''), 'image/png', 'snapshot Pizarra colaborativa Yjs');
        }
        notify('Snapshot colaborativo guardado.');
      }
    });

    const toolbar = el(doc, 'div', { className: 'v-toolbar' }, [
      docInput,
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Conectar sala', onclick: () => connectDoc(docInput.value) }),
      el(doc, 'button', { type: 'button', className: 'pill-btn blue sm', textContent: 'Markdown', onclick: () => { mode = 'markdown'; renderMode(); } }),
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Kanban', onclick: () => { mode = 'kanban'; renderMode(); } }),
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Pizarra', onclick: () => { mode = 'whiteboard'; renderMode(); } }),
      btnSaveSnap,
      statusPill
    ]);

    renderMode();
    host.appendChild(toolbar);
    host.appendChild(stage);
    host.appendChild(el(doc, 'div', { className: 'muted-note', textContent: 'Relé binario Yjs Go stdlib en 127.0.0.1: /yjs/update y /yjs/updates.' }));

    connectDoc(docId);

    return {
      getRelay: () => relay,
      getSession: () => session,
      getMode: () => mode,
      setMode: (m) => { mode = m; renderMode(); },
      destroy: () => {
        if (session) { session.destroy(); session = null; }
        if (relay) { relay.stop(); relay = null; }
      }
    };
  }

  // ============================================================================
  // 15. SUITE 8: OFFICE WASM (ZETAJS / LIBREOFFICE WEBASSEMBLY AISLADO)
  // ============================================================================

  function mountOfficeWasmStudio(doc, host, pack, entryUrl, client, opts) {
    const assets = PACK_RUNTIME_ASSETS['office-wasm'];
    const notify = typeof opts.toast === 'function' ? opts.toast : () => {};
    let iframe = null;
    let msgListener = null;
    let activePdfHandle = null;
    let lastPdfBytes = null;
    let currentFileName = opts.relPath || opts.fileName || '';
    let pendingPayload = null;
    let hostReady = false;

    const warn = el(doc, 'div', {
      className: 'info-note',
      textContent: 'LibreOffice WebAssembly (zetajs · ~384 MB RAM estimados). Corre aislado en un iframe con COOP/COEP para abrir .pub, .doc, .ppt, .odp y .odt sin instalar LibreOffice. Cerrá o deshabilitá el pack al terminar para liberar RAM.'
    });

    const folderSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Documento Office de la carpeta' }, [
      el(doc, 'option', { value: '', textContent: currentFileName ? ('Actual: ' + currentFileName) : 'Elegir documento Office de la carpeta…' })
    ]);
    populateFolderFileSelect(doc, folderSel, opts, ['.pub', '.doc', '.ppt', '.odp', '.odt', '.pptx', '.docx', '.xlsx', '.rtf']);

    const fileInput = el(doc, 'input', { type: 'file', accept: '.pub,.doc,.ppt,.odp,.odt,.pptx,.docx,.xlsx,.rtf', 'aria-label': 'Documento Office local' });
    const progress = makeProgressWidget(doc);
    const status = el(doc, 'div', { className: 'muted-note', textContent: 'Listo para iniciar el entorno aislado Office WASM.' });
    const frameStage = el(doc, 'div', { 'data-office-wasm-mount': entryUrl });
    const pdfStage = el(doc, 'div', { className: 'v-subpanel hidden' });

    let reqSeq = 0;

    function resolveTargetOrigin() {
      try {
        const hostUrl = client.packFileUrl('office-wasm', assets.hostHtml);
        if (/^https?:\/\//i.test(hostUrl)) return new URL(hostUrl).origin;
      } catch (_) {}
      const cfg = client.getConfig ? client.getConfig() : null;
      if (cfg && cfg.baseURL) {
        try { return new URL(cfg.baseURL).origin; } catch (_) {}
      }
      if (global.location && global.location.origin && global.location.origin !== 'null') {
        return global.location.origin;
      }
      return '';
    }

    function sendConvertToHost(fileName, arrayBuffer) {
      if (!iframe || !iframe.contentWindow) return;
      const targetOrigin = resolveTargetOrigin();
      if (!targetOrigin) return;
      const copy = arrayBuffer.slice(0);
      reqSeq += 1;
      iframe.contentWindow.postMessage({
        type: 'suiso-office-convert',
        id: 'off-' + Date.now() + '-' + reqSeq,
        name: fileName || 'documento.odt',
        buffer: copy
      }, targetOrigin, [copy]);
      progress.set(25);
      status.textContent = 'Convirtiendo "' + fileName + '" en Office WASM (COOP/COEP)…';
    }

    async function renderConvertedPdf(pdfBytes, srcFileName) {
      lastPdfBytes = pdfBytes instanceof Uint8Array ? pdfBytes : new Uint8Array(pdfBytes);
      progress.set(100);
      clearNode(pdfStage);
      pdfStage.className = 'v-subpanel';

      const saveBar = el(doc, 'div', { className: 'v-toolbar', style: { marginBottom: '8px' } }, [
        el(doc, 'strong', { textContent: 'Documento convertido a PDF offline (' + Math.round(lastPdfBytes.byteLength / 1024) + ' KB)' }),
        el(doc, 'button', {
          type: 'button',
          className: 'pill-btn green sm',
          textContent: 'Guardar copia PDF en carpeta',
          onclick: async () => {
            const outRel = makeSuffixedRelPath(srcFileName || 'documento', 'office-wasm', '.pdf');
            await saveBinaryCopySafe(opts, outRel, lastPdfBytes, 'application/pdf', 'convertido con Office WASM');
          }
        }),
        el(doc, 'button', {
          type: 'button',
          className: 'pill-btn silver sm',
          textContent: 'Descargar PDF',
          onclick: () => triggerLocalDownload(new Blob([lastPdfBytes], { type: 'application/pdf' }), makeSuffixedRelPath(srcFileName || 'documento', 'office-wasm', '.pdf').split('/').pop(), 'application/pdf')
        })
      ]);
      const pdfHost = el(doc, 'div', { style: { minHeight: '480px', display: 'flex', flexDirection: 'column', gap: '8px' } });
      pdfStage.appendChild(saveBar);
      pdfStage.appendChild(pdfHost);

      if (activePdfHandle && typeof activePdfHandle.cerrar === 'function') {
        try { activePdfHandle.cerrar(); } catch (_) {}
        activePdfHandle = null;
      }
      if (global.FischglasViewers && typeof global.FischglasViewers.renderPDFViewer === 'function') {
        activePdfHandle = await global.FischglasViewers.renderPDFViewer(pdfHost, {
          name: (srcFileName || 'documento') + '.pdf',
          relPath: (srcFileName || 'documento') + '.pdf'
        }, {
          root: resolveActiveRoot(opts),
          adapter: getFileAdapter(opts),
          notificar: notify
        }, {
          badgeText: 'Office WASM -> PDF.js offline',
          downloadUrl: false,
          enablePdfLibStudio: false,
          loadBuffer: async () => lastPdfBytes.buffer.slice(lastPdfBytes.byteOffset, lastPdfBytes.byteOffset + lastPdfBytes.byteLength)
        });
      } else {
        pdfHost.textContent = 'PDF generado (' + lastPdfBytes.byteLength + ' bytes). Usá el botón "Descargar PDF" o "Guardar copia PDF".';
      }
    }

    function ensureIframeMounted() {
      if (iframe) return;
      const hostUrl = client.packFileUrl('office-wasm', assets.hostHtml);
      iframe = el(doc, 'iframe', {
        src: hostUrl,
        title: 'Office WASM aislado (COOP/COEP)',
        className: 'suiso-office-frame',
        allow: 'cross-origin-isolated'
      });
      clearNode(frameStage);
      frameStage.appendChild(iframe);

      const expectedOrigin = resolveTargetOrigin();

      msgListener = (ev) => {
        if (!iframe || ev.source !== iframe.contentWindow) return;
        if (expectedOrigin && ev.origin && ev.origin !== expectedOrigin) return;
        const msg = ev.data;
        if (!msg || typeof msg !== 'object') return;
        if (msg.type === 'suiso-office-ready' || msg.type === 'ready') {
          hostReady = true;
          status.textContent = 'Entorno aislado Office WASM (LibreOffice + zetajs) listo.';
          if (pendingPayload) {
            const p = pendingPayload;
            pendingPayload = null;
            sendConvertToHost(p.fileName, p.buffer);
          }
        } else if (msg.type === 'suiso-office-progress' || msg.type === 'progress') {
          progress.set(msg.percent || 55);
          status.textContent = msg.status || msg.message || 'Procesando en Office WASM…';
        } else if ((msg.type === 'suiso-office-result' && msg.pdfBuffer) || (msg.type === 'pdf' && msg.buffer)) {
          const rawBuf = msg.pdfBuffer || msg.buffer;
          status.textContent = 'Conversión completada en Office WASM.';
          renderConvertedPdf(new Uint8Array(rawBuf), msg.name || msg.fileName || currentFileName);
        } else if (msg.type === 'rendered') {
          progress.set(100);
          status.textContent = msg.message || 'Documento renderizado en Office WASM.';
        } else if (msg.type === 'suiso-office-error' || msg.type === 'error') {
          progress.hide();
          status.textContent = 'Office WASM: ' + (msg.error || msg.message || 'No se pudo convertir el documento.');
          notify(status.textContent);
        }
      };
      if (typeof global.addEventListener === 'function') {
        global.addEventListener('message', msgListener);
      }
    }

    async function openDocumentBuffer(fileName, arrayBuffer) {
      currentFileName = fileName;
      ensureIframeMounted();
      if (hostReady) {
        sendConvertToHost(fileName, arrayBuffer);
      } else {
        pendingPayload = { fileName: fileName, buffer: arrayBuffer };
        progress.set(10);
        status.textContent = 'Iniciando motor aislado Office WASM para "' + fileName + '"…';
      }
    }

    const btnOpen = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn blue sm',
      'data-action': 'office-open',
      textContent: 'Abrir / Convertir documento',
      onclick: async () => {
        try {
          const localFile = fileInput.files && fileInput.files[0];
          if (localFile) {
            await openDocumentBuffer(localFile.name, await localFile.arrayBuffer());
            return;
          }
          const rel = folderSel.value || opts.relPath || '';
          const adapter = getFileAdapter(opts);
          const root = resolveActiveRoot(opts);
          const targetUrl = (rel && adapter && root) ? adapter.fileURL(root, rel, false) : (opts.fileUrl || '');
          if (!targetUrl) {
            status.textContent = 'Elegí un documento (.pub, .doc, .ppt, .odp, .odt) primero.';
            return;
          }
          const ab = await fetchLocalFileArrayBuffer(targetUrl, opts);
          await openDocumentBuffer(rel || opts.fileName || 'documento', ab);
        } catch (err) {
          status.textContent = 'Error leyendo documento: ' + err.message;
        }
      }
    });

    host.appendChild(warn);
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [folderSel, fileInput, btnOpen]));
    host.appendChild(progress.wrap);
    host.appendChild(status);
    host.appendChild(pdfStage);
    host.appendChild(frameStage);

    // Si vino con un archivo ya abierto desde viewers-extra.js, iniciar automáticamente.
    if (opts.fileUrl || (opts.relPath && getFileAdapter(opts) && resolveActiveRoot(opts))) {
      const adapter = getFileAdapter(opts);
      const url = opts.fileUrl || adapter.fileURL(resolveActiveRoot(opts), opts.relPath, false);
      fetchLocalFileArrayBuffer(url, opts)
        .then((ab) => openDocumentBuffer(opts.relPath || opts.fileName || 'documento', ab))
        .catch((err) => { status.textContent = 'Listo para abrir documento (' + err.message + ').'; });
    }

    return {
      entryUrl: entryUrl,
      destroy: () => {
        if (activePdfHandle && typeof activePdfHandle.cerrar === 'function') {
          try { activePdfHandle.cerrar(); } catch (_) {}
          activePdfHandle = null;
        }
        if (msgListener && typeof global.removeEventListener === 'function') {
          global.removeEventListener('message', msgListener);
          msgListener = null;
        }
        if (iframe) {
          try {
            const targetOrigin = resolveTargetOrigin();
            if (iframe.contentWindow && targetOrigin) {
              iframe.contentWindow.postMessage({ type: 'suiso-office-shutdown' }, targetOrigin);
            }
          } catch (_) {}
          try { iframe.src = 'about:blank'; } catch (_) {}
          try { if (iframe.parentNode) iframe.parentNode.removeChild(iframe); } catch (_) {}
          iframe = null;
        }
        pendingPayload = null;
        hostReady = false;
      }
    };
  }

  // ============================================================================
  // 16. INTEGRACIÓN CON BUS "ENVIAR A…" (window.SuisoSendTo)
  // ============================================================================

  const SENDTO_PACK_DEFS = [
    {
      packId: 'ocr-studio',
      id: 'pack-ocr-studio',
      label: 'OCR Studio (Tesseract.js)',
      icon: '🔎',
      description: 'Extraer texto offline de imágenes y PDFs',
      accepts: (p) => {
        const mime = String((p && p.mime) || '').toLowerCase();
        const name = String((p && (p.name || p.relPath)) || '').toLowerCase();
        return mime.startsWith('image/') || mime === 'application/pdf' ||
          /\.(png|jpe?g|webp|bmp|gif|tif|tiff|pdf)$/i.test(name);
      }
    },
    {
      packId: 'media-studio',
      id: 'pack-media-studio',
      label: 'Media Studio (FFmpeg)',
      icon: '🎬',
      description: 'Recortar, extraer audio, GIF o convertir multimedia offline',
      accepts: (p) => {
        const mime = String((p && p.mime) || '').toLowerCase();
        const name = String((p && (p.name || p.relPath)) || '').toLowerCase();
        return mime.startsWith('video/') || mime.startsWith('audio/') ||
          /\.(mp4|webm|mov|mkv|ogv|mp3|wav|ogg|oga|m4a|flac|aac|opus)$/i.test(name);
      }
    },
    {
      packId: 'audio-studio',
      id: 'pack-audio-studio',
      label: 'Audio Studio (WaveSurfer)',
      icon: '🎵',
      description: 'Editar forma de onda y recortar región WAV',
      accepts: (p) => {
        const mime = String((p && p.mime) || '').toLowerCase();
        const name = String((p && (p.name || p.relPath)) || '').toLowerCase();
        return mime.startsWith('audio/') || /\.(mp3|wav|ogg|oga|m4a|flac|aac|opus)$/i.test(name);
      }
    },
    {
      packId: 'diagram-studio',
      id: 'pack-diagram-studio',
      label: 'Diagram Studio (Mermaid/Bocetos)',
      icon: '📐',
      description: 'Abrir en Mermaid, Fabric.js o pizarra .excalidraw',
      accepts: (p) => {
        const name = String((p && (p.name || p.relPath)) || '').toLowerCase();
        const mime = String((p && p.mime) || '').toLowerCase();
        return /\.(mmd|mermaid|excalidraw|svg)$/i.test(name) || mime.startsWith('image/');
      }
    },
    {
      packId: 'code-studio',
      id: 'pack-code-studio',
      label: 'Code Studio (CodeMirror 6)',
      icon: '💻',
      description: 'Editar con resaltado de sintaxis, búsqueda y vista previa aislada',
      accepts: (p) => {
        const name = String((p && (p.name || p.relPath)) || '').toLowerCase();
        const mime = String((p && p.mime) || '').toLowerCase();
        return mime.startsWith('text/') || mime === 'application/json' ||
          /\.(txt|log|js|mjs|cjs|ts|tsx|jsx|go|py|html|htm|css|scss|json|jsonl|md|markdown|sql|xml|svg|yml|yaml|c|h|cpp|hpp|sh|ps1)$/i.test(name);
      }
    }
  ];

  function syncSendToTargets(packsList, ffmpegInfo, sendToBus) {
    const bus = sendToBus || global.SuisoSendTo;
    if (!bus || typeof bus.registerTarget !== 'function' || typeof bus.unregisterTarget !== 'function') {
      return [];
    }
    const list = Array.isArray(packsList) ? packsList : packStateCache.packs;
    const byId = new Map(list.map((p) => [p.id, p]));
    const registered = [];

    SENDTO_PACK_DEFS.forEach((def) => {
      const p = byId.get(def.packId);
      const nativeMediaOk = def.packId === 'media-studio' && ffmpegInfo && ffmpegInfo.available;
      const isEnabled = Boolean((p && p.installed && p.enabled && !p.revoked && !p.verifyError) || nativeMediaOk);
      if (isEnabled) {
        bus.registerTarget({
          id: def.id,
          label: def.label,
          icon: def.icon,
          description: def.description,
          accepts: def.accepts,
          handler: (payload) => {
            const p0 = payload || {};
            const root = p0.root || resolveActiveRoot({});
            const adapter = getFileAdapter({});
            const fileUrl = p0.url || (adapter && root && p0.relPath ? adapter.fileURL(root, p0.relPath, false) : '');
            openSuiteOverlay(def.packId, {
              root: root,
              relPath: p0.relPath || '',
              inputRel: p0.relPath || '',
              fileName: p0.name || (p0.relPath ? p0.relPath.split('/').pop() : ''),
              fileUrl: fileUrl,
              fileBlob: p0.blob || null
            });
            return { forwarded: def.packId, name: p0.name || p0.relPath || '' };
          }
        });
        registered.push(def.id);
      } else {
        bus.unregisterTarget(def.id);
      }
    });
    return registered;
  }

  // Sincronización perezosa al iniciar en navegador para que "↗ Enviar a…" conozca los packs activos.
  function initBrowserSync() {
    if (typeof global.fetch !== 'function') return;
    const hasSession = Boolean((global.__FG_ENGINE__ && global.__FG_ENGINE__.baseURL) || global.__P2S_UI_TOKEN__);
    if (!hasSession) return;
    const client = createPacksClient();
    client.fetchCatalog().catch(() => {});
  }

  const SuisoPacksUI = {
    OFFICIAL_PACKS: OFFICIAL_PACKS,
    PACK_RUNTIME_ASSETS: PACK_RUNTIME_ASSETS,
    PACK_UX_META: PACK_UX_META,
    FFMPEG_OPERATIONS: FFMPEG_OPERATIONS,
    checkEnvironmentCompatibility: checkEnvironmentCompatibility,
    buildConfirmInstallMessage: buildConfirmInstallMessage,
    buildConfirmEnableAndOpenMessage: buildConfirmEnableAndOpenMessage,
    packRamEstimateMb: packRamEstimateMb,
    statusBadgeFor: statusBadgeFor,
    createPacksClient: createPacksClient,
    buildFFmpegRunPayload: buildFFmpegRunPayload,
    buildFFmpegWasmArgs: buildFFmpegWasmArgs,
    encodeWavFromPCM: encodeWavFromPCM,
    sliceAudioBufferToWav: sliceAudioBufferToWav,
    exportExcalidrawJSON: exportExcalidrawJSON,
    parseExcalidrawJSON: parseExcalidrawJSON,
    renderSketchElementsToSVG: renderSketchElementsToSVG,
    buildCleanExportedSiteHtml: buildCleanExportedSiteHtml,
    YjsRelayClient: YjsRelayClient,
    createYjsCollabSession: createYjsCollabSession,
    renderPackCenter: renderPackCenter,
    openSuite: openSuite,
    openSuiteOverlay: openSuiteOverlay,
    destroySuite: destroySuite,
    destroyAllSuites: destroyAllSuites,
    syncSendToTargets: syncSendToTargets,
    bytesToBase64: bytesToBase64,
    base64ToBytes: base64ToBytes
  };

  global.SuisoPacksUI = SuisoPacksUI;
  if (typeof module === 'object' && module.exports) {
    module.exports = SuisoPacksUI;
  } else if (typeof global.document !== 'undefined') {
    if (global.document.readyState === 'loading') {
      global.document.addEventListener('DOMContentLoaded', initBrowserSync);
    } else {
      setTimeout(initBrowserSync, 50);
    }
  }
})(typeof window !== 'undefined' ? window : globalThis);
