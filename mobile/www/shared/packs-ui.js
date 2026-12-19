/* Centro de Packs Opcionales + Lanzadores de Suites Pesadas + Puente FFmpeg PC + Collab Yjs.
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
      entryFile: 'tesseract.min.js',
      estimatedSizeMb: 14,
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
      purpose: 'Visualización de forma de onda, marcadores y recorte preciso de regiones de audio sin subir archivos.',
      category: 'audio',
      pinnedVersion: '7.8.11',
      packages: ['wavesurfer.js@7.8.11'],
      license: 'BSD-3-Clause',
      attribution: 'wavesurfer.js 7.8.11 — katspaugh and contributors (BSD-3-Clause)',
      optional: true,
      entryFile: 'wavesurfer.esm.min.js',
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
      entryFile: 'codemirror.bundle.mjs',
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
      entryFile: 'grapes.min.js',
      estimatedSizeMb: 4,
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
      displayName: 'Diagram Studio (Mermaid + Fabric + Excalidraw)',
      purpose: 'Diagramas técnicos con Mermaid, lienzo vectorial con Fabric.js y bocetos libres con Excalidraw 100% offline.',
      category: 'diagram',
      pinnedVersion: '11.4.1',
      packages: ['mermaid@11.4.1', 'fabric@6.5.4', '@excalidraw/excalidraw@0.17.6'],
      license: 'MIT',
      attribution: 'Mermaid 11.4.1 (MIT) + Fabric.js 6.5.4 (MIT) + Excalidraw 0.17.6 (MIT)',
      optional: true,
      entryFile: 'diagram-studio.mjs',
      estimatedSizeMb: 12,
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
      entryFile: 'yjs.bundle.mjs',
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
      entryFile: 'zetajs.mjs',
      estimatedSizeMb: 70,
      maxInstallerBudgetMb: 95,
      maxAndroidRamMb: 384,
      capabilities: ['office-pub', 'office-doc', 'office-ppt', 'office-odp', 'office-wasm'],
      needsCrossOriginIsolation: true,
      minEngine: '1.0.0',
      warnings: [
        'Paquete muy pesado (~70 MB de descarga) y alto uso de RAM (~384 MB en teléfonos). En PC preferí LibreOffice local si ya lo tenés instalado; requiere COOP/COEP.'
      ]
    }
  ];

  const FFMPEG_OPERATIONS = ['trim', 'extract-audio', 'gif', 'compress', 'convert'];
  const PACK_ID_RE = /^[a-z0-9][a-z0-9_-]{1,63}$/;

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
        } else if (k === 'onclick' || k === 'onchange' || k === 'oninput') {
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
      return Buffer.from(arr).toString('base64');
    }
    let bin = '';
    for (let i = 0; i < arr.length; i++) {
      bin += String.fromCharCode(arr[i]);
    }
    return global.btoa(bin);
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

  /**
   * Evalúa compatibilidad local (WebAssembly, SharedArrayBuffer/COOP-COEP, RAM y puente FFmpeg).
   */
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
        notes.push('Aislamiento COOP/COEP activado automáticamente al abrir desde /packs/serve/.');
      } else {
        notes.push('Cross-Origin Isolation (COOP/COEP) activo.');
      }
    }

    const ramMB = Number(pack.maxAndroidRamMb || 0);
    const sizeMB = Number(pack.estimatedSizeMb || 0);
    if (sizeMB >= 50) {
      warnings.push('Descarga grande (~' + sizeMB + ' MB): asegurate de tener espacio libre.');
    }
    if (ramMB >= 250 && (env.isMobile || (env.deviceMemoryGB !== null && env.deviceMemoryGB <= 4))) {
      warnings.push('Alto consumo de RAM estimado (~' + ramMB + ' MB); en teléfonos con poca memoria puede ir lento.');
    }

    if (pack.nativeBridge === 'ffmpeg') {
      if (env.ffmpeg && env.ffmpeg.available) {
        notes.push('FFmpeg nativo detectado en PC (' + (env.ffmpeg.version || 'disponible') + '): funciona rápido sin descargar WASM.');
      } else {
        notes.push('FFmpeg nativo no detectado en PC; podés instalar Media Studio (WASM) o instalar ffmpeg en tu sistema.');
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

  function buildConfirmInstallMessage(pack, compat) {
    const lines = [
      'Vas a instalar el paquete opcional "' + (pack.displayName || pack.id) + '" v' + (pack.pinnedVersion || '1.0.0') + '.',
      'Tamaño estimado: ~' + (pack.estimatedSizeMb || 1) + ' MB · Licencia: ' + (pack.license || 'desconocida') + '.',
      'Se verificará firma Ed25519 y checksum SHA-256 antes de activar (cero CDN, versión previa protegida).'
    ];
    if (compat && Array.isArray(compat.warnings) && compat.warnings.length > 0) {
      lines.push('Advertencias: ' + compat.warnings.join(' '));
    }
    lines.push('¿Confirmás la descarga e instalación?');
    return lines.join('\n');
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

    return {
      fetchCatalog: function () {
        return requestJSON('/packs/catalog', { method: 'GET' });
      },
      installPack: function (id, indexUrl, confirm) {
        if (confirm !== true) {
          return Promise.reject(new Error('Confirmación explícita requerida (confirm: true) antes de instalar.'));
        }
        return requestJSON('/packs/install', {
          method: 'POST',
          body: { id: id, indexUrl: indexUrl || '', confirm: true }
        });
      },
      importZip: function (fileOrPath) {
        if (typeof fileOrPath === 'string') {
          return requestJSON('/packs/import-zip', {
            method: 'POST',
            body: { zipPath: fileOrPath }
          });
        }
        return requestJSON('/packs/import-zip', {
          method: 'POST',
          headers: { 'Content-Type': 'application/zip' },
          body: fileOrPath
        });
      },
      rollbackPack: function (id) {
        return requestJSON('/packs/rollback', {
          method: 'POST',
          body: { id: id }
        });
      },
      uninstallPack: function (id) {
        return requestJSON('/packs/uninstall', {
          method: 'POST',
          body: { id: id }
        });
      },
      packFileUrl: function (id, relPath) {
        const cleanId = String(id || '').trim().toLowerCase();
        if (!PACK_ID_RE.test(cleanId)) {
          throw new Error('ID de paquete inválido: ' + id);
        }
        const cleanRel = validateRelPackPath(relPath);
        return endpoint('/packs/serve/' + encodeURIComponent(cleanId) + '/' + cleanRel.split('/').map(encodeURIComponent).join('/'));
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

  /**
   * Construye y valida la carga útil para POST /packs/ffmpeg/run (5 operaciones seguras).
   */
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

  /**
   * Cliente HTTP para el relé binario opaco Yjs en Go stdlib:
   * - POST /yjs/update?doc=<id>
   * - GET  /yjs/updates?doc=<id>&since=<seq>
   */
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

  function statusBadgeFor(pack) {
    if (pack.revoked) {
      return { text: 'Revocado', cls: 'status-pill err' };
    }
    if (pack.installed && pack.verifyError) {
      return { text: 'Verificación fallida', cls: 'status-pill err' };
    }
    if (pack.installed && pack.verified) {
      return { text: 'Instalado v' + (pack.installedVersion || pack.pinnedVersion), cls: 'status-pill ok' };
    }
    return { text: 'Disponible', cls: 'status-pill' };
  }

  /**
   * Renderiza el Centro de Packs Opcionales en estilo Frutiger Aero de Suiso.
   */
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
      : (suiteId, pack) => openSuite(suiteId, container, Object.assign({}, opts, { client: client, pack: pack }));

    let catalogState = {
      packs: OFFICIAL_PACKS.map((p) => Object.assign({ installed: false, verified: false }, p)),
      ffmpeg: opts.ffmpeg || { available: false },
      indexUrl: opts.indexUrl || ''
    };

    const root = el(doc, 'div', { className: 'ex-mode-card suiso-packs-center', 'data-suiso-packs-center': '1' });
    const statusBanner = el(doc, 'div', { className: 'info-note', textContent: 'Todos los paquetes son 100% opcionales (cero CDN). Se descargan solo con tu confirmación o importando un .zip firmado con Ed25519.' });
    const listWrap = el(doc, 'div', { className: 'suiso-packs-list' });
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
        renderCards();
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
      renderCards();
    }

    function renderCards() {
      clearNode(listWrap);
      catalogState.packs.forEach((pack) => {
        const badge = statusBadgeFor(pack);
        const compat = checkEnvironmentCompatibility(pack, Object.assign({}, opts.env, { ffmpeg: catalogState.ffmpeg }));

        const card = el(doc, 'section', {
          className: 'v-subpanel suiso-pack-card',
          'data-pack-id': pack.id
        });

        const header = el(doc, 'div', { className: 'ex-mode-head' }, [
          el(doc, 'div', {}, [
            el(doc, 'strong', { textContent: pack.displayName || pack.id }),
            el(doc, 'span', { className: 'muted-note', textContent: ' · v' + (pack.pinnedVersion || '') + ' · ~' + (pack.estimatedSizeMb || 1) + ' MB · RAM ~' + (pack.maxAndroidRamMb || 64) + ' MB · ' + (pack.license || '') })
          ]),
          el(doc, 'span', { className: badge.cls, 'data-pack-status': pack.id, textContent: badge.text })
        ]);

        const desc = el(doc, 'p', { className: 'muted-note', textContent: pack.purpose || '' });

        const capsRow = el(doc, 'div', { className: 'v-toolbar' },
          (pack.capabilities || []).map((cap) => el(doc, 'span', { className: 'status-pill', textContent: cap }))
        );

        const notices = [];
        if (pack.revoked) {
          notices.push(el(doc, 'div', { className: 'aero-callout-red', textContent: 'Advertencia de revocación: ' + (pack.revokedReason || 'versión revocada') }));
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

        const btnInstall = el(doc, 'button', {
          type: 'button',
          className: 'pill-btn blue sm',
          'data-action': 'install',
          textContent: 'Instalar (con confirmación)',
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
              renderCards();
            } catch (err) {
              statusBanner.textContent = 'No se pudo instalar ' + pack.id + ': ' + err.message;
              notify(statusBanner.textContent);
            }
          }
        });

        const btnImport = el(doc, 'button', {
          type: 'button',
          className: 'pill-btn silver sm',
          'data-action': 'import-zip',
          textContent: 'Importar .zip offline',
          onclick: () => {
            if (typeof hiddenZipInput.click === 'function') hiddenZipInput.click();
          }
        });

        const btnRollback = el(doc, 'button', {
          type: 'button',
          className: 'pill-btn silver sm',
          'data-action': 'rollback',
          textContent: pack.previousVersion ? ('Volver versión anterior (v' + pack.previousVersion + ')') : 'Volver versión anterior',
          disabled: !(pack.canRollback && pack.previousVersion),
          onclick: async () => {
            const ok = await confirmFn('¿Restaurar ' + pack.id + ' a la versión anterior verificada v' + pack.previousVersion + '?');
            if (!ok) return;
            try {
              const res = await client.rollbackPack(pack.id);
              if (res && Array.isArray(res.packs)) catalogState.packs = res.packs;
              statusBanner.textContent = 'Rollback completado en ' + pack.id + ' -> v' + (res.manifest ? res.manifest.version : pack.previousVersion);
              notify(statusBanner.textContent);
              renderCards();
            } catch (err) {
              statusBanner.textContent = 'Error en rollback: ' + err.message;
              notify(statusBanner.textContent);
            }
          }
        });

        const btnUninstall = el(doc, 'button', {
          type: 'button',
          className: 'btn small',
          'data-action': 'uninstall',
          textContent: 'Desinstalar',
          disabled: !pack.installed,
          onclick: async () => {
            const ok = await confirmFn('¿Desinstalar el paquete opcional "' + (pack.displayName || pack.id) + '"? Tus archivos personales no se tocan.');
            if (!ok) return;
            try {
              const res = await client.uninstallPack(pack.id);
              if (res && Array.isArray(res.packs)) catalogState.packs = res.packs;
              statusBanner.textContent = 'Paquete desinstalado: ' + pack.id;
              notify(statusBanner.textContent);
              renderCards();
            } catch (err) {
              statusBanner.textContent = 'Error desinstalando: ' + err.message;
              notify(statusBanner.textContent);
            }
          }
        });

        const btnOpen = el(doc, 'button', {
          type: 'button',
          className: 'pill-btn green sm',
          'data-action': 'open',
          textContent: 'Abrir',
          onclick: () => onOpenSuite(pack.id, pack, catalogState)
        });

        const actions = el(doc, 'div', { className: 'v-toolbar' }, [
          btnInstall,
          btnImport,
          btnRollback,
          btnUninstall,
          btnOpen
        ]);

        card.appendChild(header);
        card.appendChild(desc);
        if (capsRow.childNodes.length > 0) card.appendChild(capsRow);
        notices.forEach((n) => card.appendChild(n));
        card.appendChild(actions);
        listWrap.appendChild(card);
      });
    }

    const head = el(doc, 'div', { className: 'ex-mode-head' }, [
      el(doc, 'h3', { textContent: 'Centro de Packs Opcionales' }),
      el(doc, 'span', { className: 'status-pill ok', textContent: 'Ed25519 + SHA-256 · Cero CDN' })
    ]);

    const topTools = el(doc, 'div', { className: 'v-toolbar' }, [
      indexInput,
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn silver sm',
        textContent: 'Actualizar catálogo',
        onclick: refreshCatalog
      }),
      el(doc, 'button', {
        type: 'button',
        className: 'pill-btn blue sm',
        textContent: 'Importar .zip offline',
        onclick: () => {
          if (typeof hiddenZipInput.click === 'function') hiddenZipInput.click();
        }
      }),
      hiddenZipInput
    ]);

    clearNode(container);
    root.appendChild(head);
    root.appendChild(statusBanner);
    root.appendChild(topTools);
    root.appendChild(listWrap);
    container.appendChild(root);

    if (opts.initialCatalog) {
      if (Array.isArray(opts.initialCatalog.packs)) catalogState.packs = opts.initialCatalog.packs;
      if (opts.initialCatalog.ffmpeg) catalogState.ffmpeg = opts.initialCatalog.ffmpeg;
      renderCards();
    } else if (opts.skipInitialFetch) {
      renderCards();
    } else {
      await refreshCatalog();
    }

    return {
      refresh: refreshCatalog,
      getState: () => catalogState
    };
  }

  /**
   * Lanza el espacio de trabajo de una suite opcional. Si el paquete aún no está
   * instalado, muestra una explicación clara con botón de 1 clic al Centro de Packs
   * (jamás falla en silencio).
   */
  async function openSuite(suiteId, container, options) {
    if (!container) throw new Error('Se requiere contenedor DOM para abrir suite.');
    const opts = options || {};
    const doc = opts.document || container.ownerDocument || global.document;
    const client = opts.client || createPacksClient(opts);
    const openPackCenterFn = typeof opts.onOpenPackCenter === 'function'
      ? opts.onOpenPackCenter
      : () => renderPackCenter(container, opts);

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
      pack = base ? Object.assign({ installed: false, verified: false }, base) : null;
    }
    if (!pack) {
      clearNode(container);
      container.appendChild(el(doc, 'div', { className: 'v-subpanel', textContent: 'Suite desconocida: ' + suiteId }));
      return { mounted: false, reason: 'unknown_suite' };
    }

    const canRunNativeMedia = suiteId === 'media-studio' && ffmpeg && ffmpeg.available;
    const isReady = Boolean(pack.installed && pack.verified && !pack.revoked);

    if (!isReady && !canRunNativeMedia) {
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
            : ('Este módulo pesado no viene incrustado en el núcleo liviano de Suiso (licencia ' + (pack.license || '') + '). Instalalo desde el Centro de Packs con verificación Ed25519 o importá su .zip offline.')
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
      return { mounted: false, reason: pack.revoked ? 'revoked' : 'not_installed', pack: pack };
    }

    clearNode(container);
    const entryUrl = isReady ? client.packFileUrl(pack.id, pack.entryFile || 'index.mjs') : '';
    const wrapper = el(doc, 'section', {
      className: 'ex-mode-card suiso-suite-host',
      'data-suite-id': pack.id,
      'data-pack-entry': entryUrl
    });

    const header = el(doc, 'div', { className: 'ex-mode-head' }, [
      el(doc, 'div', {}, [
        el(doc, 'h3', { textContent: pack.displayName || pack.id }),
        el(doc, 'span', {
          className: 'muted-note',
          textContent: isReady
            ? ('Verificado Ed25519 · v' + (pack.installedVersion || pack.pinnedVersion) + ' · ' + (pack.license || ''))
            : 'Modo puente FFmpeg nativo en PC (sin pack WASM)'
        })
      ]),
      el(doc, 'div', { className: 'v-toolbar' }, [
        el(doc, 'button', {
          type: 'button',
          className: 'pill-btn silver sm',
          textContent: 'Centro de Packs',
          onclick: () => openPackCenterFn(pack.id)
        })
      ])
    ]);
    wrapper.appendChild(header);

    let controller = { mounted: true, suiteId: pack.id, entryUrl: entryUrl };
    switch (suiteId) {
      case 'ocr-studio':
        controller = Object.assign(controller, mountOCRStudio(doc, wrapper, pack, entryUrl, opts));
        break;
      case 'media-studio':
        controller = Object.assign(controller, mountMediaStudio(doc, wrapper, pack, entryUrl, client, ffmpeg, opts));
        break;
      case 'audio-studio':
        controller = Object.assign(controller, mountAudioStudio(doc, wrapper, pack, entryUrl, opts));
        break;
      case 'code-studio':
        controller = Object.assign(controller, mountCodeStudio(doc, wrapper, pack, entryUrl, opts));
        break;
      case 'web-studio':
        controller = Object.assign(controller, mountWebStudio(doc, wrapper, pack, entryUrl, opts));
        break;
      case 'diagram-studio':
        controller = Object.assign(controller, mountDiagramStudio(doc, wrapper, pack, entryUrl, opts));
        break;
      case 'collab-yjs':
        controller = Object.assign(controller, mountCollabYjsStudio(doc, wrapper, pack, entryUrl, opts));
        break;
      case 'office-wasm':
        controller = Object.assign(controller, mountOfficeWasmStudio(doc, wrapper, pack, entryUrl, opts));
        break;
      default:
        wrapper.appendChild(el(doc, 'div', { className: 'v-subpanel', textContent: 'Host listo en ' + entryUrl }));
    }

    container.appendChild(wrapper);
    return controller;
  }

  function mountOCRStudio(doc, host, pack, entryUrl, opts) {
    const langSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Idioma OCR' }, [
      el(doc, 'option', { value: 'spa', textContent: 'Español (spa)' }),
      el(doc, 'option', { value: 'eng', textContent: 'Inglés (eng)' }),
      el(doc, 'option', { value: 'spa+eng', textContent: 'Español + Inglés (spa+eng)' })
    ]);
    const status = el(doc, 'div', { className: 'info-note', textContent: 'Motor local Tesseract.js listo (' + entryUrl + '). Seleccioná una imagen o página PDF para extraer texto sin internet.' });
    const output = el(doc, 'textarea', { className: 'aero-input', rows: '8', placeholder: 'El texto reconocido aparecerá acá…', 'aria-label': 'Texto extraído por OCR' });
    const fileInput = el(doc, 'input', { type: 'file', accept: 'image/*,.pdf', 'aria-label': 'Archivo para OCR' });

    const btnRun = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn blue sm',
      textContent: 'Reconocer texto (OCR)',
      onclick: async () => {
        status.textContent = 'Ejecutando OCR local (' + langSel.value + ')…';
        if (typeof opts.onRunOCR === 'function') {
          try {
            const text = await opts.onRunOCR({ lang: langSel.value, file: fileInput.files && fileInput.files[0], entryUrl: entryUrl });
            output.value = String(text || '');
            status.textContent = 'OCR completado localmente.';
          } catch (err) {
            status.textContent = 'Error en OCR: ' + err.message;
          }
        } else {
          status.textContent = 'Módulo verificado en ' + entryUrl + ' listo para ejecutar worker de Tesseract.js (' + langSel.value + ').';
        }
      }
    });

    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [fileInput, langSel, btnRun]));
    host.appendChild(status);
    host.appendChild(output);
    return { getLanguage: () => langSel.value, getText: () => output.value };
  }

  function mountMediaStudio(doc, host, pack, entryUrl, client, ffmpeg, opts) {
    const hasNative = Boolean(ffmpeg && ffmpeg.available);
    const hasWasm = Boolean(pack.installed && pack.verified);
    let activeEngine = hasNative ? 'native' : 'wasm';

    const engineBadge = el(doc, 'span', {
      className: hasNative ? 'status-pill ok' : 'status-pill',
      textContent: hasNative ? ('Motor híbrido: FFmpeg nativo PC (' + (ffmpeg.version || 'listo') + ')') : 'Motor híbrido: FFmpeg WASM aislado (COOP/COEP)'
    });

    const opSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Operación multimedia' }, [
      el(doc, 'option', { value: 'trim', textContent: 'Recortar (trim)' }),
      el(doc, 'option', { value: 'extract-audio', textContent: 'Extraer audio (extract-audio)' }),
      el(doc, 'option', { value: 'gif', textContent: 'Crear GIF (gif)' }),
      el(doc, 'option', { value: 'compress', textContent: 'Comprimir video (compress)' }),
      el(doc, 'option', { value: 'convert', textContent: 'Convertir formato (convert)' })
    ]);
    const rootInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: opts.root || '', placeholder: 'Carpeta raíz (root)' });
    const inInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: opts.inputRel || '', placeholder: 'Archivo relativo (ej. video.mp4)' });
    const startInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: '00:00:00', placeholder: 'Inicio (00:00:05)' });
    const durInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: '10', placeholder: 'Duración (s)' });
    const fmtInput = el(doc, 'input', { type: 'text', className: 'aero-input sm', value: 'mp3', placeholder: 'Formato (mp3/mp4/webm/gif)' });
    const crfInput = el(doc, 'input', { type: 'number', className: 'aero-input sm', value: '28', min: '18', max: '40' });
    const status = el(doc, 'div', { className: 'info-note', textContent: 'Nunca sobrescribe el archivo original: siempre genera una copia nueva verificada dentro de tu carpeta.' });

    const btnRun = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn green sm',
      textContent: 'Procesar copia segura',
      onclick: async () => {
        try {
          const payload = buildFFmpegRunPayload({
            root: rootInput.value,
            operation: opSel.value,
            inputRel: inInput.value,
            startTime: startInput.value,
            duration: durInput.value,
            format: fmtInput.value,
            audioFormat: fmtInput.value,
            crf: Number(crfInput.value) || 28
          });
          if (activeEngine === 'native') {
            status.textContent = 'Ejecutando FFmpeg nativo en PC (' + payload.operation + ')…';
            const res = await client.ffmpegRun(payload);
            status.textContent = 'Listo: copia creada en ' + (res.result ? res.result.outputRel : 'carpeta destino') + ' (original intacto).';
          } else {
            status.textContent = 'Ejecutando FFmpeg WASM aislado desde ' + entryUrl + ' (' + payload.operation + ')…';
          }
        } catch (err) {
          status.textContent = 'Error en Media Studio: ' + err.message;
        }
      }
    });

    const engineSel = el(doc, 'select', {
      className: 'aero-select sm',
      'aria-label': 'Motor multimedia',
      onchange: () => {
        activeEngine = engineSel.value;
      }
    }, [
      el(doc, 'option', { value: 'native', textContent: 'FFmpeg nativo PC', disabled: !hasNative, selected: activeEngine === 'native' }),
      el(doc, 'option', { value: 'wasm', textContent: 'FFmpeg WASM (COOP/COEP)', disabled: !hasWasm, selected: activeEngine === 'wasm' })
    ]);

    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [engineBadge, engineSel]));
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [opSel, rootInput, inInput]));
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [startInput, durInput, fmtInput, crfInput, btnRun]));
    host.appendChild(status);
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
      })
    };
  }

  function mountAudioStudio(doc, host, pack, entryUrl, opts) {
    const startSec = el(doc, 'input', { type: 'number', className: 'aero-input sm', value: '0', min: '0', step: '0.1', 'aria-label': 'Inicio de región en segundos' });
    const endSec = el(doc, 'input', { type: 'number', className: 'aero-input sm', value: '10', min: '0', step: '0.1', 'aria-label': 'Fin de región en segundos' });
    const waveBox = el(doc, 'div', { className: 'v-subpanel', 'data-wavesurfer-mount': '1', textContent: 'Forma de onda WaveSurfer.js lista (' + entryUrl + ').' });
    const status = el(doc, 'div', { className: 'muted-note', textContent: 'Seleccioná inicio y fin para recortar una región como copia nueva.' });
    const btnCut = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn blue sm',
      textContent: 'Recortar región',
      onclick: () => {
        const s = Number(startSec.value) || 0;
        const e = Number(endSec.value) || 0;
        if (e <= s) {
          status.textContent = 'El fin de la región debe ser mayor al inicio.';
          return;
        }
        status.textContent = 'Región seleccionada: ' + s + 's → ' + e + 's (' + (e - s).toFixed(1) + 's).';
        if (typeof opts.onRegionCut === 'function') opts.onRegionCut({ start: s, end: e });
      }
    });
    host.appendChild(waveBox);
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [startSec, endSec, btnCut]));
    host.appendChild(status);
    return { getRegion: () => ({ start: Number(startSec.value) || 0, end: Number(endSec.value) || 0 }) };
  }

  function mountCodeStudio(doc, host, pack, entryUrl, opts) {
    const langSel = el(doc, 'select', { className: 'aero-select sm', 'aria-label': 'Lenguaje de código' },
      ['javascript', 'go', 'python', 'html', 'css', 'json', 'markdown', 'sql'].map((l) => el(doc, 'option', { value: l, textContent: l }))
    );
    const searchInput = el(doc, 'input', { type: 'search', className: 'aero-input sm', placeholder: 'Buscar en el código…', 'aria-label': 'Buscar en el código' });
    const editorArea = el(doc, 'textarea', { className: 'aero-input', rows: '12', value: opts.initialCode || '', 'data-codemirror-mount': entryUrl, 'aria-label': 'Editor CodeMirror 6' });
    const previewFrame = el(doc, 'iframe', {
      sandbox: '',
      title: 'Vista previa aislada',
      className: 'v-subpanel hidden'
    });
    const status = el(doc, 'div', { className: 'muted-note', textContent: 'CodeMirror 6 listo (' + entryUrl + '). Vista previa HTML estrictamente aislada con sandbox.' });
    const btnPreview = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn silver sm',
      textContent: 'Vista previa aislada',
      onclick: () => {
        previewFrame.className = 'v-subpanel';
        previewFrame.setAttribute('srcdoc', editorArea.value || '');
        status.textContent = 'Vista previa renderizada en sandbox sin permisos de script.';
      }
    });
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [langSel, searchInput, btnPreview]));
    host.appendChild(editorArea);
    host.appendChild(previewFrame);
    host.appendChild(status);
    return { getCode: () => editorArea.value, getLanguage: () => langSel.value };
  }

  function mountWebStudio(doc, host, pack, entryUrl, opts) {
    const keepCustomCSS = el(doc, 'input', { type: 'checkbox', checked: true, 'aria-label': 'Respetar custom.css del sitio Suiso' });
    const canvasHost = el(doc, 'div', { className: 'v-subpanel', 'data-grapesjs-mount': entryUrl, textContent: 'Lienzo visual GrapesJS (Nivel 2) montado desde ' + entryUrl + '. Respalda historial y conserva custom.css intacto.' });
    const status = el(doc, 'div', { className: 'info-note', textContent: 'Respeta custom.css e historial de versiones de Suiso al guardar cambios visuales.' });
    const btnSave = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn green sm',
      textContent: 'Guardar con copia en historial',
      onclick: () => {
        if (typeof opts.onSaveSite === 'function') {
          opts.onSaveSite({ preserveCustomCSS: Boolean(keepCustomCSS.checked), entryUrl: entryUrl });
        }
        status.textContent = 'Guardado seguro solicitado (custom.css preservado: ' + (keepCustomCSS.checked ? 'sí' : 'no') + ').';
      }
    });
    const lbl = el(doc, 'label', { className: 'muted-note' }, [keepCustomCSS, ' Preservar custom.css']);
    host.appendChild(el(doc, 'div', { className: 'v-toolbar' }, [lbl, btnSave]));
    host.appendChild(canvasHost);
    host.appendChild(status);
    return { preservesCustomCSS: () => Boolean(keepCustomCSS.checked) };
  }

  function mountDiagramStudio(doc, host, pack, entryUrl, opts) {
    let activeTool = 'mermaid';
    const stage = el(doc, 'div', { className: 'v-subpanel', 'data-diagram-stage': 'mermaid', textContent: 'Mermaid 11.4.1 listo (' + entryUrl + ').' });
    const srcArea = el(doc, 'textarea', { className: 'aero-input', rows: '6', value: opts.initialDiagram || 'flowchart LR\n  A[Archivo local] --> B[Suiso Offline]', 'aria-label': 'Código Mermaid' });

    function setTool(tool) {
      activeTool = tool;
      stage.setAttribute('data-diagram-stage', tool);
      if (tool === 'mermaid') {
        stage.textContent = 'Modo Mermaid (diagramas técnicos offline desde ' + entryUrl + ').';
      } else if (tool === 'fabric') {
        stage.textContent = 'Modo Fabric.js 6.5.4 (lienzo vectorial por capas offline).';
      } else {
        stage.textContent = 'Modo Excalidraw (pizarra de bocetos a mano alzada offline).';
      }
    }

    const tabs = el(doc, 'div', { className: 'v-toolbar' }, [
      el(doc, 'button', { type: 'button', className: 'pill-btn blue sm', textContent: 'Mermaid', onclick: () => setTool('mermaid') }),
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Fabric.js', onclick: () => setTool('fabric') }),
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Excalidraw', onclick: () => setTool('excalidraw') })
    ]);
    host.appendChild(tabs);
    host.appendChild(srcArea);
    host.appendChild(stage);
    return { getTool: () => activeTool, setTool: setTool };
  }

  function mountCollabYjsStudio(doc, host, pack, entryUrl, opts) {
    let mode = opts.mode || 'markdown';
    const docId = opts.docId || 'suiso-collab-doc';
    const statusPill = el(doc, 'span', { className: 'status-pill', textContent: 'Sin conectar · seq 0' });
    const stage = el(doc, 'div', { className: 'v-subpanel', 'data-collab-mode': mode });
    const mdArea = el(doc, 'textarea', { className: 'aero-input', rows: '8', value: opts.initialMarkdown || '', placeholder: 'Markdown colaborativo en vivo (Yjs CRDT)…', 'aria-label': 'Documento Markdown colaborativo' });
    const kanbanState = { todo: ['Revisar archivos'], doing: [], done: [] };

    const relay = new YjsRelayClient({
      baseURL: opts.yjsBaseURL !== undefined ? opts.yjsBaseURL : opts.baseURL,
      docId: docId,
      token: opts.token,
      tokenHeader: opts.tokenHeader,
      fetch: opts.fetch,
      onUpdate: (bytes, seq) => {
        statusPill.textContent = 'Sincronizado · seq ' + seq;
        if (typeof opts.onYjsUpdate === 'function') opts.onYjsUpdate(bytes, seq);
      },
      onStatus: (st) => {
        statusPill.textContent = st.connected ? ('Conectado · seq ' + st.seq) : ('Desconectado · seq ' + st.seq);
      }
    });

    function renderMode() {
      clearNode(stage);
      stage.setAttribute('data-collab-mode', mode);
      if (mode === 'markdown') {
        stage.appendChild(mdArea);
      } else if (mode === 'kanban') {
        const cols = el(doc, 'div', { className: 'v-toolbar' }, [
          el(doc, 'div', { className: 'v-subpanel', textContent: 'Pendiente (' + kanbanState.todo.length + '): ' + kanbanState.todo.join(', ') }),
          el(doc, 'div', { className: 'v-subpanel', textContent: 'En curso (' + kanbanState.doing.length + '): ' + kanbanState.doing.join(', ') }),
          el(doc, 'div', { className: 'v-subpanel', textContent: 'Listo (' + kanbanState.done.length + '): ' + kanbanState.done.join(', ') })
        ]);
        stage.appendChild(cols);
      } else {
        stage.appendChild(el(doc, 'div', { className: 'info-note', textContent: 'Pizarra colaborativa Yjs lista (sincroniza trazos sobre /yjs/update y /yjs/updates).' }));
      }
    }

    const btnSync = el(doc, 'button', {
      type: 'button',
      className: 'pill-btn green sm',
      textContent: 'Enviar actualización Yjs',
      onclick: async () => {
        const enc = typeof TextEncoder === 'function'
          ? new TextEncoder().encode(JSON.stringify({ mode: mode, markdown: mdArea.value, kanban: kanbanState }))
          : new Uint8Array([1]);
        try {
          await relay.pushUpdate(enc);
          statusPill.textContent = 'Enviado · seq ' + relay.since;
        } catch (err) {
          statusPill.textContent = 'Error relé Yjs: ' + err.message;
        }
      }
    });

    const toolbar = el(doc, 'div', { className: 'v-toolbar' }, [
      el(doc, 'button', { type: 'button', className: 'pill-btn blue sm', textContent: 'Markdown', onclick: () => { mode = 'markdown'; renderMode(); } }),
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Kanban', onclick: () => { mode = 'kanban'; renderMode(); } }),
      el(doc, 'button', { type: 'button', className: 'pill-btn silver sm', textContent: 'Pizarra', onclick: () => { mode = 'whiteboard'; renderMode(); } }),
      btnSync,
      statusPill
    ]);

    renderMode();
    host.appendChild(toolbar);
    host.appendChild(stage);
    host.appendChild(el(doc, 'div', { className: 'muted-note', textContent: 'Relé Yjs Go stdlib: GET /yjs/updates?doc=' + docId + ' · POST /yjs/update?doc=' + docId + ' · Pack ' + entryUrl }));
    return {
      relay: relay,
      getMode: () => mode,
      setMode: (m) => { mode = m; renderMode(); },
      destroy: () => relay.stop()
    };
  }

  function mountOfficeWasmStudio(doc, host, pack, entryUrl, opts) {
    const warn = el(doc, 'div', {
      className: 'info-note',
      textContent: 'LibreOffice WebAssembly (zetajs, ~70 MB · alta RAM en teléfonos). Soporta .pub, .doc, .ppt y .odp completamente offline bajo aislamiento COOP/COEP.'
    });
    const mount = el(doc, 'div', {
      className: 'v-subpanel',
      'data-office-wasm-mount': entryUrl,
      textContent: 'Contenedor aislado zetajs listo para ' + (opts.filePath || 'documento Office') + '.'
    });
    host.appendChild(warn);
    host.appendChild(mount);
    return { entryUrl: entryUrl };
  }

  const SuisoPacksUI = {
    OFFICIAL_PACKS: OFFICIAL_PACKS,
    FFMPEG_OPERATIONS: FFMPEG_OPERATIONS,
    checkEnvironmentCompatibility: checkEnvironmentCompatibility,
    buildConfirmInstallMessage: buildConfirmInstallMessage,
    createPacksClient: createPacksClient,
    buildFFmpegRunPayload: buildFFmpegRunPayload,
    YjsRelayClient: YjsRelayClient,
    renderPackCenter: renderPackCenter,
    openSuite: openSuite,
    bytesToBase64: bytesToBase64,
    base64ToBytes: base64ToBytes
  };

  global.SuisoPacksUI = SuisoPacksUI;
  if (typeof module === 'object' && module.exports) {
    module.exports = SuisoPacksUI;
  }
})(typeof window !== 'undefined' ? window : globalThis);
