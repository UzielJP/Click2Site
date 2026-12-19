/* Suiso Etapa 2B — Utilidades cotidianas locales sin dependencias externas:
 * - Batch Rename (vista previa en vivo + aplicar + deshacer)
 * - Buscador de duplicados (solo lectura + mover seleccionados a Papelera Suiso)
 * - Cifrado / Descifrado AES-256-GCM (Web Crypto API, PBKDF2-SHA256 600.000 iter, SUISOENC\x01)
 * - Redactor de datos sensibles ("Tapar datos") en Canvas -> PNG plano sin EXIF
 * - Editor de subtítulos (.srt / .vtt) con desplazamiento +/- ms, validación y respaldo
 * - Grabador de pantalla / cámara / micrófono (MediaRecorder API -> .webm)
 * - Bus "Enviar a..." (PEC-801, window.SuisoSendTo)
 * - Barra/chips de Etiquetas y Favoritos (<stateDir>/explorer-meta/tags.json)
 * - Quick Dev Tools (Regex, JWT offline, Base64, UUID v4, Cron, Paleta + WCAG + Favicon PNG)
 *
 * Cero CDN, cero librerías externas, cero IA, cero telemetría, cero innerHTML sin sanear.
 */
(function (global) {
  'use strict';

  const SUISOENC_MAGIC = new Uint8Array([0x53, 0x55, 0x49, 0x53, 0x4f, 0x45, 0x4e, 0x43, 0x01]); // "SUISOENC\x01"
  const SUISOENC_SALT_LEN = 16;
  const SUISOENC_IV_LEN = 12;
  const SUISOENC_HEADER_LEN = SUISOENC_MAGIC.length + SUISOENC_SALT_LEN + SUISOENC_IV_LEN; // 37 bytes
  const SUISOENC_PBKDF2_ITERATIONS = 600000;

  const WIN_RESERVED = new Set([
    'CON', 'PRN', 'AUX', 'NUL',
    'COM1', 'COM2', 'COM3', 'COM4', 'COM5', 'COM6', 'COM7', 'COM8', 'COM9',
    'LPT1', 'LPT2', 'LPT3', 'LPT4', 'LPT5', 'LPT6', 'LPT7', 'LPT8', 'LPT9'
  ]);

  function getWebCrypto() {
    const c = (global && global.crypto) || (typeof crypto !== 'undefined' ? crypto : null);
    if (!c || !c.subtle || typeof c.getRandomValues !== 'function') {
      throw new Error('Web Crypto API no disponible en este entorno.');
    }
    return c;
  }

  function fmtSize(bytes) {
    const n = Number(bytes) || 0;
    if (n <= 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let v = n;
    let i = 0;
    while (v >= 1024 && i < units.length - 1) {
      v /= 1024;
      i++;
    }
    return (i === 0 ? String(Math.round(v)) : v.toFixed(i >= 3 ? 2 : 1)) + ' ' + units[i];
  }

  function sanitizeFilename(raw, fallback) {
    const base = String(raw || '')
      .replace(/\\/g, '/')
      .split('/')
      .pop()
      .replace(/[\x00-\x1f\x7f:*?"<>|]/g, '_')
      .trim()
      .replace(/[. ]+$/, '');
    if (!base || base === '.' || base === '..') {
      return fallback || 'archivo.bin';
    }
    const stemCheck = base.split('.')[0].toUpperCase();
    if (WIN_RESERVED.has(stemCheck)) {
      return '_' + base;
    }
    return base.slice(0, 200);
  }

  function joinRelPath(dir, name) {
    const cleanDir = String(dir || '').replace(/\\/g, '/').replace(/^\/+|\/+$/g, '');
    const cleanName = String(name || '').replace(/\\/g, '/').replace(/^\/+/, '');
    if (!cleanDir) return cleanName;
    if (!cleanName) return cleanDir;
    return cleanDir + '/' + cleanName;
  }

  function dirOfRel(relPath) {
    const clean = String(relPath || '').replace(/\\/g, '/').replace(/^\/+|\/+$/g, '');
    const idx = clean.lastIndexOf('/');
    return idx < 0 ? '' : clean.slice(0, idx);
  }

  function baseOfRel(relPath) {
    const clean = String(relPath || '').replace(/\\/g, '/').replace(/^\/+|\/+$/g, '');
    const idx = clean.lastIndexOf('/');
    return idx < 0 ? clean : clean.slice(idx + 1);
  }

  function splitStemExt(name, isDir, includeExt) {
    if (isDir || includeExt) return { stem: name, ext: '' };
    const dot = name.lastIndexOf('.');
    if (dot <= 0) return { stem: name, ext: '' };
    return { stem: name.slice(0, dot), ext: name.slice(dot) };
  }

  // ==========================================================================
  // 1. BASE64 UTF-8 & BINARIO (cero dependencias, seguro con archivos grandes)
  // ==========================================================================

  function bytesToBase64(input) {
    const bytes = input instanceof Uint8Array ? input : new Uint8Array(input || 0);
    if (typeof Buffer !== 'undefined' && typeof Buffer.from === 'function') {
      return Buffer.from(bytes.buffer, bytes.byteOffset, bytes.byteLength).toString('base64');
    }
    const chunkSize = 0x8000;
    const parts = [];
    for (let i = 0; i < bytes.length; i += chunkSize) {
      const sub = bytes.subarray(i, Math.min(i + chunkSize, bytes.length));
      parts.push(String.fromCharCode.apply(null, sub));
    }
    return btoa(parts.join(''));
  }

  function base64ToBytes(b64) {
    const cleaned = String(b64 || '').replace(/\s+/g, '');
    if (cleaned.length === 0) return new Uint8Array(0);
    if (!/^[A-Za-z0-9+/]*={0,2}$/.test(cleaned) || cleaned.length % 4 !== 0) {
      throw new Error('Cadena Base64 inválida.');
    }
    if (typeof Buffer !== 'undefined' && typeof Buffer.from === 'function') {
      const buf = Buffer.from(cleaned, 'base64');
      return new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength);
    }
    const bin = atob(cleaned);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }

  function encodeBase64UTF8(text) {
    const enc = new TextEncoder();
    return bytesToBase64(enc.encode(String(text == null ? '' : text)));
  }

  function decodeBase64UTF8(b64) {
    const bytes = base64ToBytes(b64);
    const dec = new TextDecoder('utf-8', { fatal: false });
    return dec.decode(bytes);
  }

  function decodeBase64URLToString(segment) {
    let s = String(segment || '').replace(/-/g, '+').replace(/_/g, '/');
    const pad = s.length % 4;
    if (pad === 2) s += '==';
    else if (pad === 3) s += '=';
    else if (pad === 1) throw new Error('Segmento Base64URL inválido.');
    return decodeBase64UTF8(s);
  }

  // ==========================================================================
  // 2. BATCH RENAME (reglas deterministas espejo del motor Go)
  // ==========================================================================

  function escapeRegExp(s) {
    return String(s).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  }

  function joinSlugWords(str, sep) {
    const chars = Array.from(String(str || ''));
    let out = '';
    let prevSep = true;
    for (let i = 0; i < chars.length; i++) {
      const ch = chars[i];
      if (/\s/.test(ch) || ch === '-' || ch === '_') {
        if (!prevSep) {
          out += sep;
          prevSep = true;
        }
        continue;
      }
      const isUpper = ch !== ch.toLowerCase() && ch === ch.toUpperCase();
      if (i > 0 && isUpper && !prevSep) {
        const prev = chars[i - 1];
        const prevLower = prev === prev.toLowerCase() && prev !== prev.toUpperCase();
        const prevDigit = /[0-9]/.test(prev);
        const prevUpper = prev !== prev.toLowerCase() && prev === prev.toUpperCase();
        const next = chars[i + 1];
        const nextLower = next && next === next.toLowerCase() && next !== next.toUpperCase();
        if (prevLower || prevDigit || (prevUpper && nextLower)) {
          out += sep;
        }
      }
      out += ch.toLowerCase();
      prevSep = false;
    }
    while (out.startsWith(sep)) out = out.slice(sep.length);
    while (out.endsWith(sep)) out = out.slice(0, out.length - sep.length);
    return out;
  }

  function transformCase(str, mode) {
    const s = String(str || '');
    switch (String(mode || '').trim().toLowerCase()) {
      case '':
      case 'none':
        return s;
      case 'lower':
        return s.toLowerCase();
      case 'upper':
        return s.toUpperCase();
      case 'title': {
        let out = '';
        let newWord = true;
        for (const ch of Array.from(s)) {
          if (/\s/.test(ch) || ch === '-' || ch === '_' || ch === '.') {
            out += ch;
            newWord = true;
          } else if (newWord) {
            out += ch.toUpperCase();
            newWord = false;
          } else {
            out += ch.toLowerCase();
          }
        }
        return out;
      }
      case 'kebab':
        return joinSlugWords(s, '-');
      case 'snake':
        return joinSlugWords(s, '_');
      default:
        return s;
    }
  }

  function validateBatchFileName(name) {
    const n = String(name || '');
    if (!n || n === '.' || n === '..') return 'nombre de archivo inválido';
    if (n.length > 255) return 'nombre de archivo demasiado largo';
    if (/[\\/:*?"<>|\x00-\x1f]/.test(n)) return 'el nombre contiene caracteres prohibidos';
    if (n.endsWith(' ') || n.endsWith('.')) return 'el nombre no puede terminar en espacio ni punto';
    const base = n.split('.')[0].toUpperCase();
    if (WIN_RESERVED.has(base)) return 'nombre reservado del sistema';
    return '';
  }

  function applyBatchRenameRule(name, isDir, idx, rule) {
    const r = rule || {};
    const parts = splitStemExt(String(name || ''), !!isDir, !!r.includeExt);
    let stem = parts.stem;
    let ext = parts.ext;

    if (r.find) {
      const repl = String(r.replace == null ? '' : r.replace);
      if (r.caseInsensitive) {
        const re = new RegExp(escapeRegExp(r.find), 'gi');
        stem = stem.replace(re, () => repl);
      } else {
        stem = stem.split(String(r.find)).join(repl);
      }
    }

    stem = transformCase(stem, r.caseTransform);
    stem = String(r.prefix || '') + stem + String(r.suffix || '');

    const numCfg = r.numbering || {};
    if (numCfg.enabled) {
      const step = Number(numCfg.step) > 0 ? Math.floor(Number(numCfg.step)) : 1;
      const start = Number(numCfg.start) >= 0 ? Math.floor(Number(numCfg.start)) : 0;
      const padding = Math.min(12, Math.max(1, Number(numCfg.padding) > 0 ? Math.floor(Number(numCfg.padding)) : 1));
      const numStr = String(start + idx * step).padStart(padding, '0');
      const sep = String(numCfg.separator == null ? '' : numCfg.separator);
      if (String(numCfg.position || '').toLowerCase() === 'prefix') {
        stem = numStr + sep + stem;
      } else {
        stem = stem + sep + numStr;
      }
    }

    if (r.lowerExt && ext) {
      ext = ext.toLowerCase();
    }
    return stem + ext;
  }

  function computeBatchRenamePreview(entries, rule, existingSet) {
    const list = Array.isArray(entries) ? entries : [];
    const existing = existingSet instanceof Set ? existingSet : new Set(existingSet || []);
    const items = [];
    const conflicts = [];
    const targetOwners = new Map();
    const vacated = new Set();
    let changeCount = 0;

    list.forEach((entry, idx) => {
      const rel = typeof entry === 'string' ? entry : String(entry.relPath || entry.name || '');
      const isDir = !!(entry && typeof entry === 'object' && entry.isDir);
      const oldName = baseOfRel(rel);
      const parent = dirOfRel(rel);
      const newName = applyBatchRenameRule(oldName, isDir, idx, rule);
      const newRel = joinRelPath(parent, newName);
      const changed = newRel !== rel;
      if (changed) {
        changeCount++;
        vacated.add(rel.toLowerCase());
      }
      const item = {
        oldRelPath: rel,
        newRelPath: newRel,
        oldName,
        newName,
        isDir,
        changed,
        conflict: ''
      };
      const bad = validateBatchFileName(newName);
      if (bad) {
        item.conflict = bad;
        conflicts.push({ oldRelPath: rel, newRelPath: newRel, reason: bad });
      } else {
        const key = newRel.toLowerCase();
        if (!targetOwners.has(key)) targetOwners.set(key, []);
        targetOwners.get(key).push(idx);
      }
      items.push(item);
    });

    targetOwners.forEach((owners) => {
      if (owners.length > 1) {
        owners.forEach((idx) => {
          const reason = 'destino duplicado dentro del mismo lote';
          if (!items[idx].conflict) items[idx].conflict = reason;
          conflicts.push({ oldRelPath: items[idx].oldRelPath, newRelPath: items[idx].newRelPath, reason });
        });
      }
    });

    items.forEach((it) => {
      if (!it.changed || it.conflict) return;
      const dstLow = it.newRelPath.toLowerCase();
      const srcLow = it.oldRelPath.toLowerCase();
      let existsOnDisk = false;
      existing.forEach((ex) => {
        if (String(ex).toLowerCase() === dstLow) existsOnDisk = true;
      });
      if (existsOnDisk && dstLow !== srcLow && !vacated.has(dstLow)) {
        const reason = 'ya existe un archivo o carpeta en el destino';
        it.conflict = reason;
        conflicts.push({ oldRelPath: it.oldRelPath, newRelPath: it.newRelPath, reason });
      }
    });

    return {
      items,
      conflicts,
      totalCount: items.length,
      changeCount,
      canApply: conflicts.length === 0 && changeCount > 0
    };
  }

  // ==========================================================================
  // 3. CIFRADO / DESCIFRADO AES-256-GCM (Web Crypto API, SUISOENC\x01)
  // ==========================================================================

  async function deriveAesGcmKey(password, salt, usages) {
    const wc = getWebCrypto();
    const enc = new TextEncoder();
    const keyMaterial = await wc.subtle.importKey(
      'raw',
      enc.encode(password),
      { name: 'PBKDF2' },
      false,
      ['deriveKey']
    );
    return wc.subtle.deriveKey(
      {
        name: 'PBKDF2',
        salt,
        iterations: SUISOENC_PBKDF2_ITERATIONS,
        hash: 'SHA-256'
      },
      keyMaterial,
      { name: 'AES-GCM', length: 256 },
      false,
      usages
    );
  }

  function parseSuisoEncHeader(data) {
    const bytes = data instanceof Uint8Array ? data : new Uint8Array(data || 0);
    if (bytes.byteLength < SUISOENC_HEADER_LEN + 16) {
      throw new Error('Archivo .suisoenc demasiado corto o inválido.');
    }
    for (let i = 0; i < SUISOENC_MAGIC.length; i++) {
      if (bytes[i] !== SUISOENC_MAGIC[i]) {
        throw new Error('Cabecera inválida: no es un archivo SUISOENC v1.');
      }
    }
    const salt = bytes.slice(SUISOENC_MAGIC.length, SUISOENC_MAGIC.length + SUISOENC_SALT_LEN);
    const iv = bytes.slice(SUISOENC_MAGIC.length + SUISOENC_SALT_LEN, SUISOENC_HEADER_LEN);
    const header = bytes.slice(0, SUISOENC_HEADER_LEN);
    const ciphertext = bytes.slice(SUISOENC_HEADER_LEN);
    return { version: 1, salt, iv, header, ciphertext };
  }

  async function encryptBytes(plainInput, password, meta) {
    if (typeof password !== 'string' || password.length === 0) {
      throw new Error('La contraseña no puede estar vacía.');
    }
    const wc = getWebCrypto();
    const plain = plainInput instanceof Uint8Array ? plainInput : new Uint8Array(plainInput || 0);
    const salt = wc.getRandomValues(new Uint8Array(SUISOENC_SALT_LEN));
    const iv = wc.getRandomValues(new Uint8Array(SUISOENC_IV_LEN));

    const header = new Uint8Array(SUISOENC_HEADER_LEN);
    header.set(SUISOENC_MAGIC, 0);
    header.set(salt, SUISOENC_MAGIC.length);
    header.set(iv, SUISOENC_MAGIC.length + SUISOENC_SALT_LEN);

    const safeMeta = {
      filename: sanitizeFilename((meta && meta.filename) || 'archivo.bin', 'archivo.bin'),
      mime: String((meta && meta.mime) || 'application/octet-stream').slice(0, 120),
      size: plain.byteLength,
      createdAt: new Date().toISOString()
    };
    const metaBytes = new TextEncoder().encode(JSON.stringify(safeMeta));
    const envelope = new Uint8Array(4 + metaBytes.byteLength + plain.byteLength);
    const dv = new DataView(envelope.buffer);
    dv.setUint32(0, metaBytes.byteLength, false);
    envelope.set(metaBytes, 4);
    envelope.set(plain, 4 + metaBytes.byteLength);

    const key = await deriveAesGcmKey(password, salt, ['encrypt']);
    const cipherBuf = await wc.subtle.encrypt(
      { name: 'AES-GCM', iv, additionalData: header, tagLength: 128 },
      key,
      envelope
    );
    const cipherBytes = new Uint8Array(cipherBuf);
    const out = new Uint8Array(header.byteLength + cipherBytes.byteLength);
    out.set(header, 0);
    out.set(cipherBytes, header.byteLength);
    return out;
  }

  async function decryptBytes(encInput, password) {
    if (typeof password !== 'string' || password.length === 0) {
      throw new Error('Ingresá la contraseña para descifrar.');
    }
    const wc = getWebCrypto();
    const parsed = parseSuisoEncHeader(encInput);
    const key = await deriveAesGcmKey(password, parsed.salt, ['decrypt']);

    let plainBuf;
    try {
      plainBuf = await wc.subtle.decrypt(
        { name: 'AES-GCM', iv: parsed.iv, additionalData: parsed.header, tagLength: 128 },
        key,
        parsed.ciphertext
      );
    } catch (_err) {
      throw new Error('Contraseña incorrecta o archivo .suisoenc alterado.');
    }

    const envelope = new Uint8Array(plainBuf);
    if (envelope.byteLength < 4) {
      throw new Error('Contenido descifrado corrupto.');
    }
    const dv = new DataView(envelope.buffer, envelope.byteOffset, envelope.byteLength);
    const metaLen = dv.getUint32(0, false);
    if (metaLen > envelope.byteLength - 4 || metaLen > 65536) {
      throw new Error('Metadatos de archivo .suisoenc corruptos.');
    }
    let meta = {};
    try {
      meta = JSON.parse(new TextDecoder('utf-8').decode(envelope.slice(4, 4 + metaLen)));
    } catch (_err) {
      throw new Error('Metadatos JSON de .suisoenc inválidos.');
    }
    const fileBytes = envelope.slice(4 + metaLen);
    return {
      version: parsed.version,
      filename: sanitizeFilename(meta.filename, 'archivo-descifrado.bin'),
      mime: String(meta.mime || 'application/octet-stream'),
      createdAt: String(meta.createdAt || ''),
      bytes: fileBytes
    };
  }

  function buildEncryptedCopyName(relPath, existingNames) {
    const existing = new Set(Array.from(existingNames || []).map((x) => String(x).toLowerCase()));
    const dir = dirOfRel(relPath);
    const base = sanitizeFilename(baseOfRel(relPath), 'archivo');
    let candidate = base + '.suisoenc';
    let n = 1;
    while (existing.has(joinRelPath(dir, candidate).toLowerCase()) || existing.has(candidate.toLowerCase())) {
      candidate = base + '-copia-' + n + '.suisoenc';
      n++;
    }
    return joinRelPath(dir, candidate);
  }

  function buildDecryptedCopyName(restoredFilename, encRelPath, existingNames) {
    const existing = new Set(Array.from(existingNames || []).map((x) => String(x).toLowerCase()));
    const dir = dirOfRel(encRelPath);
    const encBase = baseOfRel(encRelPath).toLowerCase();
    const safeName = sanitizeFilename(restoredFilename, 'archivo-descifrado.bin');
    const parts = splitStemExt(safeName, false, false);

    let candidate = safeName;
    const collides = (c) => {
      const cl = c.toLowerCase();
      return cl === encBase || existing.has(cl) || existing.has(joinRelPath(dir, c).toLowerCase());
    };
    if (collides(candidate)) {
      candidate = parts.stem + '-descifrado' + parts.ext;
      let n = 2;
      while (collides(candidate)) {
        candidate = parts.stem + '-descifrado-' + n + parts.ext;
        n++;
      }
    }
    return joinRelPath(dir, candidate);
  }

  // ==========================================================================
  // 4. EDITOR DE SUBTÍTULOS (.srt / .vtt)
  // ==========================================================================

  function parseTimestampMs(raw) {
    const s = String(raw || '').trim();
    const mFull = s.match(/^(\d{1,2}):(\d{2}):(\d{2})[,.](\d{1,3})$/);
    if (mFull) {
      const h = Number(mFull[1]);
      const min = Number(mFull[2]);
      const sec = Number(mFull[3]);
      const ms = Number(mFull[4].padEnd(3, '0'));
      if (min > 59 || sec > 59) return NaN;
      return ((h * 60 + min) * 60 + sec) * 1000 + ms;
    }
    const mShort = s.match(/^(\d{1,2}):(\d{2})\.(\d{1,3})$/);
    if (mShort) {
      const min = Number(mShort[1]);
      const sec = Number(mShort[2]);
      const ms = Number(mShort[3].padEnd(3, '0'));
      if (min > 59 || sec > 59) return NaN;
      return (min * 60 + sec) * 1000 + ms;
    }
    return NaN;
  }

  function formatTimestampMs(ms, format) {
    const safe = Math.max(0, Math.round(Number(ms) || 0));
    const h = Math.floor(safe / 3600000);
    const min = Math.floor((safe % 3600000) / 60000);
    const sec = Math.floor((safe % 60000) / 1000);
    const rem = safe % 1000;
    const sep = String(format || 'srt').toLowerCase() === 'vtt' ? '.' : ',';
    return (
      String(h).padStart(2, '0') + ':' +
      String(min).padStart(2, '0') + ':' +
      String(sec).padStart(2, '0') + sep +
      String(rem).padStart(3, '0')
    );
  }

  function parseSubtitles(rawText, formatHint) {
    const cleaned = String(rawText || '').replace(/^\uFEFF/, '').replace(/\r\n/g, '\n').replace(/\r/g, '\n');
    const trimmedStart = cleaned.trimStart();
    let format = String(formatHint || '').toLowerCase();
    if (trimmedStart.startsWith('WEBVTT')) {
      format = 'vtt';
    } else if (format !== 'vtt') {
      format = 'srt';
    }

    const blocks = cleaned.split(/\n{2,}/);
    const cues = [];
    for (let b = 0; b < blocks.length; b++) {
      const lines = blocks[b].split('\n');
      while (lines.length && lines[0].trim() === '') lines.shift();
      while (lines.length && lines[lines.length - 1].trim() === '') lines.pop();
      if (lines.length === 0) continue;

      if (b === 0 && /^WEBVTT(\s|$)/i.test(lines[0])) {
        lines.shift();
        while (lines.length && !lines[0].includes('-->')) {
          if (lines.length > 1 && lines[1].includes('-->')) break;
          lines.shift();
        }
        if (lines.length === 0) continue;
      }
      if (/^(NOTE|STYLE|REGION)(\s|$)/i.test(lines[0])) continue;

      let timeLineIdx = -1;
      for (let i = 0; i < Math.min(2, lines.length); i++) {
        if (lines[i].includes('-->')) {
          timeLineIdx = i;
          break;
        }
      }
      if (timeLineIdx < 0) continue;

      const id = timeLineIdx === 1 ? lines[0].trim() : '';
      const timeParts = lines[timeLineIdx].split('-->');
      if (timeParts.length < 2) continue;
      const startToken = timeParts[0].trim();
      const endTokens = timeParts[1].trim().split(/\s+/);
      const endToken = endTokens[0] || '';
      const settings = endTokens.slice(1).join(' ');

      const startMs = parseTimestampMs(startToken);
      const endMs = parseTimestampMs(endToken);
      const text = lines.slice(timeLineIdx + 1).join('\n');

      cues.push({
        index: cues.length + 1,
        id,
        startMs,
        endMs,
        settings,
        text
      });
    }
    return { format, cues };
  }

  function shiftSubtitles(cues, deltaMs) {
    const delta = Math.round(Number(deltaMs) || 0);
    return (Array.isArray(cues) ? cues : []).map((cue, idx) => ({
      index: idx + 1,
      id: cue.id || '',
      startMs: Math.max(0, Math.round((Number(cue.startMs) || 0) + delta)),
      endMs: Math.max(0, Math.round((Number(cue.endMs) || 0) + delta)),
      settings: cue.settings || '',
      text: String(cue.text == null ? '' : cue.text)
    }));
  }

  function validateSubtitles(cues) {
    const list = Array.isArray(cues) ? cues : [];
    const errors = [];
    const warnings = [];
    for (let i = 0; i < list.length; i++) {
      const c = list[i];
      const num = i + 1;
      if (!Number.isFinite(c.startMs) || !Number.isFinite(c.endMs)) {
        errors.push({ cueIndex: num, message: 'Marca de tiempo inválida en el bloque #' + num });
        continue;
      }
      if (c.startMs < 0) {
        errors.push({ cueIndex: num, message: 'Inicio negativo en el bloque #' + num });
      }
      if (c.endMs <= c.startMs) {
        errors.push({ cueIndex: num, message: 'El tiempo de fin debe ser mayor al inicio en el bloque #' + num });
      }
      if (i > 0 && Number.isFinite(list[i - 1].endMs) && c.startMs < list[i - 1].endMs) {
        warnings.push({ cueIndex: num, message: 'El bloque #' + num + ' se solapa con el bloque #' + (num - 1) });
      }
      if (!String(c.text || '').trim()) {
        warnings.push({ cueIndex: num, message: 'Texto vacío en el bloque #' + num });
      }
    }
    return { valid: errors.length === 0, errors, warnings };
  }

  function serializeSubtitles(cues, format) {
    const fmt = String(format || 'srt').toLowerCase() === 'vtt' ? 'vtt' : 'srt';
    const list = Array.isArray(cues) ? cues : [];
    const blocks = list.map((c, idx) => {
      const startStr = formatTimestampMs(c.startMs, fmt);
      const endStr = formatTimestampMs(c.endMs, fmt);
      const settingsSuffix = fmt === 'vtt' && c.settings ? ' ' + c.settings : '';
      const timeLine = startStr + ' --> ' + endStr + settingsSuffix;
      const body = String(c.text == null ? '' : c.text);
      if (fmt === 'vtt') {
        return (c.id ? c.id + '\n' : '') + timeLine + '\n' + body;
      }
      return String(idx + 1) + '\n' + timeLine + '\n' + body;
    });
    if (fmt === 'vtt') {
      return 'WEBVTT\n\n' + blocks.join('\n\n') + (blocks.length ? '\n' : '');
    }
    return blocks.join('\n\n') + (blocks.length ? '\n' : '');
  }

  // ==========================================================================
  // 5. QUICK DEV TOOLS (Regex, JWT offline, UUID v4, Cron, WCAG, Favicon PNG)
  // ==========================================================================

  function runRegexTest(pattern, flags, text) {
    const rawPat = String(pattern == null ? '' : pattern);
    const allowedFlags = new Set(['g', 'i', 'm', 's', 'u', 'd']);
    const cleanFlags = Array.from(new Set(String(flags || '').split('').filter((f) => allowedFlags.has(f)))).join('');
    let re;
    try {
      re = new RegExp(rawPat, cleanFlags);
    } catch (err) {
      return { ok: false, error: err.message, flags: cleanFlags, count: 0, truncated: false, matches: [] };
    }
    const input = String(text == null ? '' : text);
    const matches = [];
    const maxMatches = 2000;
    let truncated = false;

    if (cleanFlags.includes('g')) {
      let m;
      while ((m = re.exec(input)) !== null) {
        matches.push({
          index: m.index,
          end: m.index + m[0].length,
          match: m[0],
          groups: m.slice(1),
          namedGroups: m.groups ? Object.assign({}, m.groups) : null
        });
        if (matches.length >= maxMatches) {
          truncated = true;
          break;
        }
        if (m[0].length === 0) {
          re.lastIndex++;
          if (re.lastIndex > input.length) break;
        }
      }
    } else {
      const m = re.exec(input);
      if (m) {
        matches.push({
          index: m.index,
          end: m.index + m[0].length,
          match: m[0],
          groups: m.slice(1),
          namedGroups: m.groups ? Object.assign({}, m.groups) : null
        });
      }
    }
    return { ok: true, flags: cleanFlags, count: matches.length, truncated, matches };
  }

  function decodeJWT(rawToken, nowSec) {
    const token = String(rawToken || '').trim();
    if (!token) throw new Error('Pegá un token JWT para decodificar.');
    const parts = token.split('.');
    if (parts.length < 2 || parts.length > 3) {
      throw new Error('Formato JWT inválido (se esperan 3 partes separadas por punto).');
    }
    let header;
    let payload;
    try {
      header = JSON.parse(decodeBase64URLToString(parts[0]));
    } catch (_e) {
      throw new Error('Header JWT inválido o no es JSON UTF-8.');
    }
    try {
      payload = JSON.parse(decodeBase64URLToString(parts[1]));
    } catch (_e) {
      throw new Error('Payload JWT inválido o no es JSON UTF-8.');
    }
    const refNow = typeof nowSec === 'number' && Number.isFinite(nowSec) ? nowSec : Math.floor(Date.now() / 1000);
    const dates = {};
    if (typeof payload.iat === 'number') dates.iat = new Date(payload.iat * 1000).toISOString();
    if (typeof payload.nbf === 'number') dates.nbf = new Date(payload.nbf * 1000).toISOString();
    if (typeof payload.exp === 'number') dates.exp = new Date(payload.exp * 1000).toISOString();

    const expired = typeof payload.exp === 'number' ? refNow >= payload.exp : null;
    const notYetValid = typeof payload.nbf === 'number' ? refNow < payload.nbf : null;

    return {
      header,
      payload,
      signature: parts[2] || '',
      hasSignature: !!(parts[2] && parts[2].length > 0),
      verified: false,
      expired,
      notYetValid,
      dates,
      note: 'Decodificado 100% offline; la firma criptográfica no se verificó.'
    };
  }

  function generateUUIDv4() {
    const wc = getWebCrypto();
    const b = wc.getRandomValues(new Uint8Array(16));
    b[6] = (b[6] & 0x0f) | 0x40; // versión 4
    b[8] = (b[8] & 0x3f) | 0x80; // variante RFC 4122
    const hex = [];
    for (let i = 0; i < 16; i++) hex.push(b[i].toString(16).padStart(2, '0'));
    return (
      hex.slice(0, 4).join('') + '-' +
      hex.slice(4, 6).join('') + '-' +
      hex.slice(6, 8).join('') + '-' +
      hex.slice(8, 10).join('') + '-' +
      hex.slice(10, 16).join('')
    );
  }

  // ---- Cron Expression Parser & Spanish Humanizer ----

  const CRON_ALIASES = {
    '@yearly': '0 0 1 1 *',
    '@annually': '0 0 1 1 *',
    '@monthly': '0 0 1 * *',
    '@weekly': '0 0 * * 0',
    '@daily': '0 0 * * *',
    '@midnight': '0 0 * * *',
    '@hourly': '0 * * * *'
  };

  const CRON_MONTH_MAP = {
    JAN: 1, FEB: 2, MAR: 3, APR: 4, MAY: 5, JUN: 6,
    JUL: 7, AUG: 8, SEP: 9, OCT: 10, NOV: 11, DEC: 12
  };
  const CRON_MONTH_NAMES = [
    '', 'enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio',
    'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre'
  ];
  const CRON_DOW_MAP = { SUN: 0, MON: 1, TUE: 2, WED: 3, THU: 4, FRI: 5, SAT: 6 };
  const CRON_DOW_NAMES = ['domingo', 'lunes', 'martes', 'miércoles', 'jueves', 'viernes', 'sábado'];

  function parseCronField(raw, min, max, nameMap, isDow) {
    const token = String(raw || '').trim().toUpperCase();
    if (!token) throw new Error('campo cron vacío');
    const values = new Set();
    const segments = token.split(',');

    const resolveVal = (v) => {
      if (nameMap && Object.prototype.hasOwnProperty.call(nameMap, v)) {
        return nameMap[v];
      }
      if (!/^\d+$/.test(v)) throw new Error('valor cron inválido: ' + v);
      let n = Number(v);
      if (isDow && n === 7) n = 0;
      if (n < min || n > max) throw new Error('valor fuera de rango (' + min + '-' + max + '): ' + v);
      return n;
    };

    for (const seg of segments) {
      if (!seg) throw new Error('segmento cron vacío');
      const slashParts = seg.split('/');
      if (slashParts.length > 2) throw new Error('paso cron inválido: ' + seg);
      const base = slashParts[0];
      const step = slashParts.length === 2 ? Number(slashParts[1]) : 1;
      if (!Number.isInteger(step) || step <= 0) throw new Error('paso cron inválido: ' + seg);

      if (base === '*') {
        for (let v = min; v <= max; v += step) values.add(isDow && v === 7 ? 0 : v);
        continue;
      }
      if (base.includes('-')) {
        const range = base.split('-');
        if (range.length !== 2) throw new Error('rango cron inválido: ' + seg);
        let a = resolveVal(range[0]);
        let b = resolveVal(range[1]);
        if (isDow && range[1] === '7') b = 7;
        if (a > b) throw new Error('rango invertido en cron: ' + seg);
        for (let v = a; v <= b; v += step) values.add(isDow && v === 7 ? 0 : v);
        continue;
      }
      const single = resolveVal(base);
      if (slashParts.length === 2) {
        for (let v = single; v <= max; v += step) values.add(isDow && v === 7 ? 0 : v);
      } else {
        values.add(single);
      }
    }
    return {
      raw: String(raw || '').trim(),
      wildcard: token === '*',
      values: Array.from(values).sort((a, b) => a - b)
    };
  }

  function humanizeCron(expr) {
    const raw = String(expr || '').trim();
    if (!raw) return { valid: false, error: 'Ingresá una expresión cron de 5 campos.' };
    const normalized = CRON_ALIASES[raw.toLowerCase()] || raw.replace(/\s+/g, ' ');
    const parts = normalized.split(' ');
    if (parts.length !== 5) {
      return { valid: false, error: 'Se esperan exactamente 5 campos (minuto hora día-mes mes día-semana).' };
    }
    let fields;
    try {
      fields = {
        minute: parseCronField(parts[0], 0, 59, null, false),
        hour: parseCronField(parts[1], 0, 23, null, false),
        dom: parseCronField(parts[2], 1, 31, null, false),
        month: parseCronField(parts[3], 1, 12, CRON_MONTH_MAP, false),
        dow: parseCronField(parts[4], 0, 7, CRON_DOW_MAP, true)
      };
    } catch (err) {
      return { valid: false, error: err.message };
    }

    const segments = [];
    const mRaw = parts[0];
    const hRaw = parts[1];
    const domRaw = parts[2];
    const monRaw = parts[3];
    const dowRaw = parts[4];

    // Tiempo (minuto y hora)
    if (mRaw === '*' && hRaw === '*') {
      segments.push('Cada minuto');
    } else if (/^\*\/(\d+)$/.test(mRaw) && hRaw === '*') {
      const step = Number(mRaw.slice(2));
      segments.push(step === 1 ? 'Cada minuto' : 'Cada ' + step + ' minutos');
    } else if (fields.minute.values.length === 1 && hRaw === '*') {
      const mm = fields.minute.values[0];
      segments.push(mm === 0 ? 'Cada hora en punto' : 'Cada hora al minuto :' + String(mm).padStart(2, '0'));
    } else if (fields.minute.values.length === 1 && /^\*\/(\d+)$/.test(hRaw)) {
      const stepH = Number(hRaw.slice(2));
      const mm = fields.minute.values[0];
      segments.push('Cada ' + stepH + ' horas (minuto :' + String(mm).padStart(2, '0') + ')');
    } else if (fields.minute.values.length === 1 && fields.hour.values.length === 1) {
      const hh = String(fields.hour.values[0]).padStart(2, '0');
      const mm = String(fields.minute.values[0]).padStart(2, '0');
      segments.push('A las ' + hh + ':' + mm);
    } else {
      const mDesc = mRaw === '*' ? 'cada minuto' : 'en minuto(s) ' + fields.minute.values.join(', ');
      const hDesc = hRaw === '*' ? 'todas las horas' : 'a la(s) ' + fields.hour.values.map((h) => String(h).padStart(2, '0') + 'h').join(', ');
      segments.push(mDesc.charAt(0).toUpperCase() + mDesc.slice(1) + ', ' + hDesc);
    }

    // Día del mes
    if (domRaw !== '*') {
      if (fields.dom.values.length === 1) {
        segments.push('el día ' + fields.dom.values[0] + ' de cada mes');
      } else {
        segments.push('los días ' + fields.dom.values.join(', ') + ' del mes');
      }
    }

    // Mes
    if (monRaw !== '*') {
      const mNames = fields.month.values.map((m) => CRON_MONTH_NAMES[m]);
      segments.push('en ' + mNames.join(', '));
    }

    // Día de la semana
    if (dowRaw !== '*') {
      const dVals = fields.dow.values;
      if (dVals.length === 5 && dVals.join(',') === '1,2,3,4,5') {
        segments.push('de lunes a viernes');
      } else if (dVals.length === 2 && dVals.join(',') === '0,6') {
        segments.push('fines de semana (sábado y domingo)');
      } else {
        segments.push('los ' + dVals.map((d) => CRON_DOW_NAMES[d]).join(', '));
      }
    }

    return {
      valid: true,
      normalized,
      description: segments.join(', '),
      fields
    };
  }

  function nextCronDates(expr, count, fromDate) {
    const parsed = humanizeCron(expr);
    if (!parsed.valid) return [];
    const want = Math.min(20, Math.max(1, Number(count) || 5));
    const f = parsed.fields;
    const minSet = new Set(f.minute.values);
    const hourSet = new Set(f.hour.values);
    const domSet = new Set(f.dom.values);
    const monSet = new Set(f.month.values);
    const dowSet = new Set(f.dow.values);

    const start = fromDate instanceof Date ? new Date(fromDate.getTime()) : new Date();
    start.setUTCSeconds(0, 0);
    start.setUTCMinutes(start.getUTCMinutes() + 1);

    const results = [];
    const maxSteps = 525600 * 2; // hasta 2 años de búsqueda acotada
    let cur = new Date(start.getTime());

    for (let step = 0; step < maxSteps && results.length < want; step++) {
      const mon = cur.getUTCMonth() + 1;
      if (!monSet.has(mon)) {
        cur.setUTCMonth(cur.getUTCMonth() + 1, 1);
        cur.setUTCHours(0, 0, 0, 0);
        continue;
      }
      const dom = cur.getUTCDate();
      const dow = cur.getUTCDay();
      const dayMatch = (!f.dom.wildcard && !f.dow.wildcard)
        ? (domSet.has(dom) || dowSet.has(dow))
        : (domSet.has(dom) && dowSet.has(dow));
      if (!dayMatch) {
        cur.setUTCDate(cur.getUTCDate() + 1);
        cur.setUTCHours(0, 0, 0, 0);
        continue;
      }
      if (!hourSet.has(cur.getUTCHours())) {
        cur.setUTCHours(cur.getUTCHours() + 1, 0, 0, 0);
        continue;
      }
      if (!minSet.has(cur.getUTCMinutes())) {
        cur.setUTCMinutes(cur.getUTCMinutes() + 1, 0, 0);
        continue;
      }
      results.push(new Date(cur.getTime()));
      cur.setUTCMinutes(cur.getUTCMinutes() + 1, 0, 0);
    }
    return results;
  }

  // ---- Color Palette + WCAG 2.1 Contrast Checker ----

  function parseHexColor(input) {
    const raw = String(input || '').trim().replace(/^#/, '');
    if (/^[0-9a-fA-F]{3}$/.test(raw)) {
      const r = parseInt(raw[0] + raw[0], 16);
      const g = parseInt(raw[1] + raw[1], 16);
      const b = parseInt(raw[2] + raw[2], 16);
      return { r, g, b, hex: '#' + (raw[0] + raw[0] + raw[1] + raw[1] + raw[2] + raw[2]).toLowerCase() };
    }
    if (/^[0-9a-fA-F]{6}$/.test(raw)) {
      const r = parseInt(raw.slice(0, 2), 16);
      const g = parseInt(raw.slice(2, 4), 16);
      const b = parseInt(raw.slice(4, 6), 16);
      return { r, g, b, hex: '#' + raw.toLowerCase() };
    }
    return null;
  }

  function rgbToHex(r, g, b) {
    const clamp = (v) => Math.max(0, Math.min(255, Math.round(v)));
    return '#' +
      clamp(r).toString(16).padStart(2, '0') +
      clamp(g).toString(16).padStart(2, '0') +
      clamp(b).toString(16).padStart(2, '0');
  }

  function relativeLuminance(rgb) {
    const lin = (channel) => {
      const c = channel / 255;
      return c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
    };
    return 0.2126 * lin(rgb.r) + 0.7152 * lin(rgb.g) + 0.0722 * lin(rgb.b);
  }

  function contrastRatio(fgHex, bgHex) {
    const fg = parseHexColor(fgHex);
    const bg = parseHexColor(bgHex);
    if (!fg || !bg) throw new Error('Color hexadecimal inválido (use #RRGGBB o #RGB).');
    const l1 = relativeLuminance(fg);
    const l2 = relativeLuminance(bg);
    const lighter = Math.max(l1, l2);
    const darker = Math.min(l1, l2);
    return (lighter + 0.05) / (darker + 0.05);
  }

  function evaluateWCAG(fgHex, bgHex) {
    const ratio = contrastRatio(fgHex, bgHex);
    const rounded = Math.round(ratio * 100) / 100;
    const aaLarge = ratio >= 3.0;
    const aaNormal = ratio >= 4.5;
    const aaaLarge = ratio >= 4.5;
    const aaaNormal = ratio >= 7.0;
    let grade = 'Insuficiente';
    if (aaaNormal) grade = 'AAA';
    else if (aaNormal) grade = 'AA';
    else if (aaLarge) grade = 'AA Grande';
    return {
      fg: parseHexColor(fgHex).hex,
      bg: parseHexColor(bgHex).hex,
      ratio: rounded,
      ratioText: rounded.toFixed(2) + ':1',
      aaNormal,
      aaLarge,
      aaaNormal,
      aaaLarge,
      grade
    };
  }

  function generateColorPalette(baseHex) {
    const c = parseHexColor(baseHex) || { r: 22, g: 121, b: 202, hex: '#1679ca' };
    const mix = (a, b, t) => rgbToHex(
      a.r + (b.r - a.r) * t,
      a.g + (b.g - a.g) * t,
      a.b + (b.b - a.b) * t
    );
    const white = { r: 255, g: 255, b: 255 };
    const black = { r: 12, g: 28, b: 44 };
    const comp = rgbToHex(255 - c.r, 255 - c.g, 255 - c.b);
    const bestText = contrastRatio('#ffffff', c.hex) >= contrastRatio('#173b59', c.hex) ? '#ffffff' : '#173b59';
    return {
      base: c.hex,
      bestText,
      swatches: [
        { label: 'Brillo', hex: mix(c, white, 0.78) },
        { label: 'Claro', hex: mix(c, white, 0.42) },
        { label: 'Base', hex: c.hex },
        { label: 'Oscuro', hex: mix(c, black, 0.35) },
        { label: 'Profundo', hex: mix(c, black, 0.65) },
        { label: 'Complementario', hex: comp }
      ]
    };
  }

  // ---- Pure JS PNG Favicon Encoder (zero dependencies, zero EXIF) ----

  const CRC32_TABLE = (function () {
    const table = new Uint32Array(256);
    for (let n = 0; n < 256; n++) {
      let c = n;
      for (let k = 0; k < 8; k++) {
        c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
      }
      table[n] = c >>> 0;
    }
    return table;
  })();

  function crc32(bytes) {
    let c = 0xffffffff;
    for (let i = 0; i < bytes.length; i++) {
      c = CRC32_TABLE[(c ^ bytes[i]) & 0xff] ^ (c >>> 8);
    }
    return (c ^ 0xffffffff) >>> 0;
  }

  function adler32(bytes) {
    let a = 1;
    let b = 0;
    const MOD = 65521;
    for (let i = 0; i < bytes.length; i++) {
      a = (a + bytes[i]) % MOD;
      b = (b + a) % MOD;
    }
    return ((b << 16) | a) >>> 0;
  }

  function makePngChunk(type, data) {
    const chunk = new Uint8Array(12 + data.length);
    const dv = new DataView(chunk.buffer);
    dv.setUint32(0, data.length, false);
    for (let i = 0; i < 4; i++) chunk[4 + i] = type.charCodeAt(i);
    chunk.set(data, 8);
    const crc = crc32(chunk.subarray(4, 8 + data.length));
    dv.setUint32(8 + data.length, crc, false);
    return chunk;
  }

  function zlibStore(raw) {
    const maxBlock = 65535;
    const numBlocks = Math.max(1, Math.ceil(raw.length / maxBlock));
    const out = new Uint8Array(2 + raw.length + numBlocks * 5 + 4);
    out[0] = 0x78; // CMF: deflate, 32K window
    out[1] = 0x01; // FLG: no preset dict, FCHECK valid (0x7801 % 31 === 0)
    let pos = 2;
    let offset = 0;
    for (let b = 0; b < numBlocks; b++) {
      const len = Math.min(maxBlock, raw.length - offset);
      const isLast = b === numBlocks - 1 ? 1 : 0;
      out[pos++] = isLast;
      out[pos++] = len & 0xff;
      out[pos++] = (len >>> 8) & 0xff;
      const nlen = (~len) & 0xffff;
      out[pos++] = nlen & 0xff;
      out[pos++] = (nlen >>> 8) & 0xff;
      out.set(raw.subarray(offset, offset + len), pos);
      pos += len;
      offset += len;
    }
    const sum = adler32(raw);
    const dv = new DataView(out.buffer);
    dv.setUint32(pos, sum, false);
    return out;
  }

  // Genera un favicon PNG RGBA válido (estética cristal Aero redondeado, 0 EXIF).
  function generateFaviconPNGBytes(opts) {
    const o = opts || {};
    const size = Math.min(128, Math.max(16, Math.round(Number(o.size) || 32)));
    const bg = parseHexColor(o.bgHex || '#1679ca') || { r: 22, g: 121, b: 202 };
    const fg = parseHexColor(o.fgHex || '#ffffff') || { r: 255, g: 255, b: 255 };
    const radius = size * 0.22;

    const stride = 1 + size * 4;
    const raw = new Uint8Array(stride * size);
    const cx = size / 2;
    const cy = size / 2;
    const innerR = size * 0.24;

    for (let y = 0; y < size; y++) {
      const rowOff = y * stride;
      raw[rowOff] = 0; // filter None
      for (let x = 0; x < size; x++) {
        const px = rowOff + 1 + x * 4;
        // Esquinas redondeadas
        const rx = Math.max(radius - x - 0.5, x + 0.5 - (size - radius), 0);
        const ry = Math.max(radius - y - 0.5, y + 0.5 - (size - radius), 0);
        const cornerDist = Math.hypot(rx, ry);
        if (cornerDist > radius) {
          raw[px] = 0; raw[px + 1] = 0; raw[px + 2] = 0; raw[px + 3] = 0;
          continue;
        }
        // Brillo superior Aero + degradado vertical
        const t = y / Math.max(1, size - 1);
        const gloss = y < size * 0.46 ? 0.28 * (1 - y / (size * 0.46)) : 0;
        let r = bg.r * (1 - t * 0.22) + (255 - bg.r) * gloss;
        let g = bg.g * (1 - t * 0.22) + (255 - bg.g) * gloss;
        let b = bg.b * (1 - t * 0.22) + (255 - bg.b) * gloss;

        // Orbe/símbolo central en color de primer plano
        const dCenter = Math.hypot(x + 0.5 - cx, y + 0.5 - cy);
        if (dCenter <= innerR) {
          r = fg.r; g = fg.g; b = fg.b;
        }
        raw[px] = Math.max(0, Math.min(255, Math.round(r)));
        raw[px + 1] = Math.max(0, Math.min(255, Math.round(g)));
        raw[px + 2] = Math.max(0, Math.min(255, Math.round(b)));
        raw[px + 3] = 255;
      }
    }

    const ihdr = new Uint8Array(13);
    const idv = new DataView(ihdr.buffer);
    idv.setUint32(0, size, false);
    idv.setUint32(4, size, false);
    ihdr[8] = 8; // bit depth
    ihdr[9] = 6; // RGBA
    ihdr[10] = 0;
    ihdr[11] = 0;
    ihdr[12] = 0;

    const sig = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
    const cIHDR = makePngChunk('IHDR', ihdr);
    const cIDAT = makePngChunk('IDAT', zlibStore(raw));
    const cIEND = makePngChunk('IEND', new Uint8Array(0));

    const png = new Uint8Array(sig.length + cIHDR.length + cIDAT.length + cIEND.length);
    let p = 0;
    png.set(sig, p); p += sig.length;
    png.set(cIHDR, p); p += cIHDR.length;
    png.set(cIDAT, p); p += cIDAT.length;
    png.set(cIEND, p);
    return png;
  }

  // ==========================================================================
  // 6. BUS "ENVIAR A..." (PEC-801 — window.SuisoSendTo)
  // ==========================================================================

  function createSendToBus() {
    const targets = new Map();
    const listeners = new Map();

    function on(eventName, fn) {
      if (typeof fn !== 'function') return () => {};
      if (!listeners.has(eventName)) listeners.set(eventName, new Set());
      listeners.get(eventName).add(fn);
      return () => off(eventName, fn);
    }

    function off(eventName, fn) {
      const set = listeners.get(eventName);
      if (set) set.delete(fn);
    }

    function emit(eventName, detail) {
      const set = listeners.get(eventName);
      if (!set) return;
      Array.from(set).forEach((fn) => {
        try { fn(detail); } catch (_e) {}
      });
    }

    function registerTarget(def) {
      if (!def || !def.id || typeof def.handler !== 'function') {
        throw new Error('Target de SuisoSendTo inválido (requiere id y handler).');
      }
      targets.set(String(def.id), {
        id: String(def.id),
        label: String(def.label || def.id),
        icon: String(def.icon || '➜'),
        description: String(def.description || ''),
        accepts: typeof def.accepts === 'function' ? def.accepts : () => true,
        handler: def.handler
      });
      emit('targets-changed', { id: def.id });
    }

    function unregisterTarget(id) {
      targets.delete(String(id));
      emit('targets-changed', { id });
    }

    function listTargets(payload) {
      const p = payload || {};
      const out = [];
      targets.forEach((t) => {
        let ok = true;
        try { ok = !!t.accepts(p); } catch (_e) { ok = false; }
        if (ok) out.push({ id: t.id, label: t.label, icon: t.icon, description: t.description });
      });
      return out;
    }

    async function ensureBytes(payload) {
      const p = payload || {};
      if (p.bytes instanceof Uint8Array) return p.bytes;
      if (p.bytes instanceof ArrayBuffer) return new Uint8Array(p.bytes);
      if (p.blob && typeof p.blob.arrayBuffer === 'function') {
        return new Uint8Array(await p.blob.arrayBuffer());
      }
      if (typeof p.text === 'string') {
        return new TextEncoder().encode(p.text);
      }
      if (p.root && p.relPath && global.FischglasAdapter && typeof global.FischglasAdapter.fileURL === 'function') {
        const cfg = global.__FG_ENGINE__ || null;
        const headers = cfg && cfg.token ? { [cfg.tokenHeader || 'X-Suiso-Token']: cfg.token } : undefined;
        const res = await fetch(global.FischglasAdapter.fileURL(p.root, p.relPath, false), headers ? { headers } : undefined);
        if (!res.ok) throw new Error('No se pudo leer el archivo origen (HTTP ' + res.status + ')');
        return new Uint8Array(await res.arrayBuffer());
      }
      throw new Error('Payload sin datos (se requiere blob, bytes, text o root+relPath).');
    }

    async function ensureBlob(payload) {
      const p = payload || {};
      if (p.blob && typeof Blob !== 'undefined' && p.blob instanceof Blob) return p.blob;
      const bytes = await ensureBytes(p);
      return new Blob([bytes], { type: p.mime || 'application/octet-stream' });
    }

    async function ensureText(payload) {
      const p = payload || {};
      if (typeof p.text === 'string') return p.text;
      const bytes = await ensureBytes(p);
      return new TextDecoder('utf-8').decode(bytes);
    }

    async function send(targetId, payload) {
      const t = targets.get(String(targetId));
      if (!t) throw new Error('Destino "Enviar a..." no encontrado: ' + targetId);
      const enriched = Object.assign({}, payload || {});
      if (!enriched.name && enriched.relPath) enriched.name = baseOfRel(enriched.relPath);
      const result = await t.handler(enriched);
      emit('sent', { targetId: t.id, payload: enriched, result });
      return result;
    }

    function openMenu(payload, container) {
      if (typeof document === 'undefined') return null;
      const list = listTargets(payload);
      const wrap = document.createElement('div');
      wrap.className = 'v-subpanel';
      wrap.setAttribute('role', 'menu');
      wrap.setAttribute('aria-label', 'Enviar a otra herramienta');

      const title = document.createElement('div');
      title.className = 'info-note';
      const b = document.createElement('b');
      b.textContent = 'Enviar a…';
      const span = document.createElement('span');
      span.textContent = 'Elegí una herramienta para continuar sin descargar ni volver a subir (' + sanitizeFilename((payload && payload.name) || 'archivo') + ').';
      title.append(b, span);
      wrap.appendChild(title);

      const bar = document.createElement('div');
      bar.className = 'v-toolbar';
      if (list.length === 0) {
        const empty = document.createElement('span');
        empty.className = 'muted-note';
        empty.textContent = 'No hay destinos compatibles para este archivo.';
        bar.appendChild(empty);
      } else {
        list.forEach((t) => {
          const btn = document.createElement('button');
          btn.type = 'button';
          btn.className = 'btn small';
          btn.textContent = t.icon + ' ' + t.label;
          if (t.description) btn.title = t.description;
          btn.onclick = () => {
            send(t.id, payload).catch((err) => showToast(err.message));
          };
          bar.appendChild(btn);
        });
      }
      wrap.appendChild(bar);

      if (container && typeof container.appendChild === 'function') {
        container.textContent = '';
        container.appendChild(wrap);
      } else {
        openOverlayModal('Enviar a…', (body) => body.appendChild(wrap));
      }
      return wrap;
    }

    return {
      registerTarget,
      unregisterTarget,
      listTargets,
      send,
      on,
      off,
      emit,
      ensureBytes,
      ensureBlob,
      ensureText,
      openMenu
    };
  }

  const SuisoSendTo = createSendToBus();

  // ==========================================================================
  // 7. CAPA HTTP LOCAL (127.0.0.1 — PC proxy /api/explorer/* y Android engine)
  // ==========================================================================

  function engineCfg() {
    return (global && global.__FG_ENGINE__) || null;
  }

  function getUIToken() {
    const cfg = engineCfg();
    return (cfg && cfg.token) || (global && global.__P2S_UI_TOKEN__) || '';
  }

  function resolveApiPath(urlPath) {
    const cfg = engineCfg();
    if (!cfg || !cfg.baseURL) return urlPath;
    const base = String(cfg.baseURL).replace(/\/+$/, '');
    if (urlPath.startsWith('/api/explorer/')) {
      return base + '/explorer/' + urlPath.slice('/api/explorer/'.length);
    }
    return base + urlPath;
  }

  function buildQS(params) {
    const sp = new URLSearchParams();
    Object.keys(params || {}).forEach((k) => {
      const v = params[k];
      if (v !== undefined && v !== null && v !== '') sp.set(k, String(v));
    });
    return sp.toString();
  }

  async function localFetch(urlPath, opts) {
    const cfg = engineCfg();
    const tokenHeader = (cfg && cfg.tokenHeader) || 'X-UI-Token';
    const o = Object.assign({ headers: {} }, opts || {});
    o.headers = Object.assign({ [tokenHeader]: getUIToken() }, (opts && opts.headers) || {});
    if (o.body && typeof o.body === 'object' && !(typeof FormData !== 'undefined' && o.body instanceof FormData) && !(typeof Blob !== 'undefined' && o.body instanceof Blob)) {
      o.headers['Content-Type'] = 'application/json';
      o.body = JSON.stringify(o.body);
    }
    const res = await fetch(resolveApiPath(urlPath), o);
    const ct = res.headers.get('content-type') || '';
    const payload = ct.includes('application/json') ? await res.json().catch(() => ({})) : await res.text();
    if (!res.ok) {
      const err = new Error((payload && payload.error) || (typeof payload === 'string' && payload) || ('HTTP ' + res.status));
      err.status = res.status;
      err.payload = payload;
      throw err;
    }
    return payload;
  }

  const ToolsAPI = {
    batchRenamePreview(root, paths, rule) {
      return localFetch('/api/explorer/tools/batch-rename/preview', {
        method: 'POST',
        body: { root, paths, rule }
      });
    },
    batchRenameApply(root, paths, rule) {
      return localFetch('/api/explorer/tools/batch-rename/apply', {
        method: 'POST',
        body: { root, paths, rule }
      });
    },
    batchRenameUndo(root, batchId) {
      return localFetch('/api/explorer/tools/batch-rename/undo', {
        method: 'POST',
        body: { root, batchId }
      });
    },
    findDuplicates(root, opts) {
      const o = opts || {};
      return localFetch('/api/explorer/tools/duplicates?' + buildQS({
        root,
        dir: o.dir || '',
        maxFiles: o.maxFiles || '',
        minSize: o.minSize || '',
        includeEmpty: o.includeEmpty ? '1' : '',
        timeoutSec: o.timeoutSec || ''
      }));
    },
    getTags(root, opts) {
      const o = opts || {};
      return localFetch('/api/explorer/tags?' + buildQS({
        root: root || '',
        path: o.relPath || '',
        tag: o.tag || '',
        favorites: o.favoritesOnly ? '1' : ''
      }));
    },
    mutateTags(payload) {
      return localFetch('/api/explorer/tags', {
        method: 'POST',
        body: payload
      });
    },
    async saveBinaryCopy(root, relPath, bytes, note) {
      const b64 = bytesToBase64(bytes);
      if (global.FischglasAdapter && typeof global.FischglasAdapter.saveBinary === 'function') {
        return global.FischglasAdapter.saveBinary(root, relPath, b64, { note: note || 'copia generada por Suiso' });
      }
      return localFetch('/api/explorer/save-binary', {
        method: 'POST',
        body: { root, relPath, dataBase64: b64, note: note || 'copia generada por Suiso' }
      });
    },
    async saveTextWithBackup(root, relPath, content, opts) {
      const o = opts || {};
      if (global.FischglasAdapter && typeof global.FischglasAdapter.saveText === 'function') {
        return global.FischglasAdapter.saveText(root, relPath, content, o);
      }
      return localFetch('/api/explorer/save', {
        method: 'POST',
        body: {
          root,
          relPath,
          content,
          expectedVersion: o.expectedVersion || '',
          keepConflictCopy: !!o.keepConflictCopy,
          note: o.note || 'edición desde Suiso Tools'
        }
      });
    },
    async trashPath(root, relPath) {
      if (global.FischglasAdapter && typeof global.FischglasAdapter.trash === 'function') {
        return global.FischglasAdapter.trash(root, relPath);
      }
      return localFetch('/api/explorer/trash', {
        method: 'POST',
        body: { root, relPath }
      });
    }
  };

  // ==========================================================================
  // 8. UTILIDADES DOM SEGURAS (cero innerHTML) + OVERLAY AERO
  // ==========================================================================

  function showToast(msg) {
    if (typeof document === 'undefined') return;
    if (global.SuisoShell && typeof global.SuisoShell.toast === 'function') {
      global.SuisoShell.toast(msg);
      return;
    }
    const el = document.getElementById('toast');
    if (el) {
      el.textContent = String(msg || '');
      el.classList.remove('hidden');
      clearTimeout(showToast._t);
      showToast._t = setTimeout(() => el.classList.add('hidden'), 3200);
    }
  }

  function getActiveExplorerContext() {
    const ctx = global.FischglasExplorer && global.FischglasExplorer._ctx;
    if (!ctx || !ctx.st) return { root: '', dir: '', entries: [], selected: [] };
    return {
      root: ctx.st.root || '',
      dir: ctx.st.dir || '',
      entries: Array.isArray(ctx.st.entries) ? ctx.st.entries : [],
      selected: ctx.st.selected ? Array.from(ctx.st.selected) : [],
      refresh: () => { if (typeof ctx.loadCurrentDir === 'function') ctx.loadCurrentDir(); }
    };
  }

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function makeInfoNote(lead, body) {
    const box = el('div', 'info-note');
    const b = el('b', '', lead);
    const s = el('span', '', body);
    box.append(b, s);
    return box;
  }

  function makeLabeledInput(labelText, inputEl) {
    const wrap = el('label');
    wrap.style.display = 'flex';
    wrap.style.flexDirection = 'column';
    wrap.style.gap = '4px';
    wrap.style.fontSize = '11px';
    wrap.style.fontWeight = '600';
    wrap.append(el('span', '', labelText), inputEl);
    return wrap;
  }

  function openOverlayModal(titleText, renderBody, onClose) {
    if (typeof document === 'undefined') return null;
    const prev = document.getElementById('suiso-tools-modal-overlay');
    if (prev && prev._cleanup) prev._cleanup();
    if (prev && prev.parentNode) prev.parentNode.removeChild(prev);

    const overlay = el('div', 'ex-viewer-overlay');
    overlay.id = 'suiso-tools-modal-overlay';
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-label', titleText);

    const modal = el('section', 'ex-viewer-modal');
    const topbar = el('header', 'ex-viewer-topbar');
    const meta = el('div', 'ex-viewer-meta');
    const titles = el('div', 'ex-viewer-titles');
    titles.append(
      el('strong', '', titleText),
      el('div', 'ex-viewer-sub', '100% local · sin internet · tus originales protegidos')
    );
    meta.appendChild(titles);

    const closeBtn = el('button', 'btn small ex-viewer-close-btn', '✕ Cerrar');
    closeBtn.type = 'button';
    const close = () => {
      if (overlay._cleanup) {
        try { overlay._cleanup(); } catch (_e) {}
      }
      if (typeof onClose === 'function') {
        try { onClose(); } catch (_e) {}
      }
      if (overlay.parentNode) overlay.parentNode.removeChild(overlay);
      document.removeEventListener('keydown', onKey);
    };
    const onKey = (ev) => {
      if (ev.key === 'Escape') close();
    };
    closeBtn.onclick = close;
    overlay.onclick = (ev) => {
      if (ev.target === overlay) close();
    };
    document.addEventListener('keydown', onKey);

    const ctrls = el('div', 'ex-viewer-controls');
    ctrls.appendChild(closeBtn);
    topbar.append(meta, ctrls);

    const body = el('div', 'ex-viewer-body');
    body.style.padding = '14px';
    body.style.overflow = 'auto';

    modal.append(topbar, body);
    overlay.appendChild(modal);
    document.body.appendChild(overlay);

    const cleanup = renderBody(body, close);
    if (typeof cleanup === 'function') overlay._cleanup = cleanup;
    return { overlay, body, close };
  }

  // ==========================================================================
  // 9. PANEL: BATCH RENAME (vista previa en vivo + aplicar + deshacer)
  // ==========================================================================

  function renderBatchRenamePanel(host, opts) {
    const o = opts || {};
    const ctx = getActiveExplorerContext();
    const root = o.root || ctx.root;
    const initialPaths = (Array.isArray(o.paths) && o.paths.length)
      ? o.paths.slice()
      : (ctx.selected.length ? ctx.selected.slice() : ctx.entries.map((e) => e.relPath));

    host.textContent = '';
    host.appendChild(makeInfoNote(
      'Renombrado masivo seguro:',
      'Revisá la vista previa y conflictos antes de tocar el disco. Cada lote guarda un punto para deshacer en un clic.'
    ));

    let lastBatchId = '';
    let selectedPaths = initialPaths.slice();

    const grid = el('div', 'v-subpanel');
    grid.style.display = 'grid';
    grid.style.gridTemplateColumns = 'repeat(auto-fit, minmax(170px, 1fr))';
    grid.style.gap = '10px';

    const prefixIn = el('input', 'aero-input sm');
    prefixIn.placeholder = 'Ej. 2026_';
    const suffixIn = el('input', 'aero-input sm');
    suffixIn.placeholder = 'Ej. _final';
    const findIn = el('input', 'aero-input sm');
    findIn.placeholder = 'Texto a buscar';
    const replaceIn = el('input', 'aero-input sm');
    replaceIn.placeholder = 'Reemplazar por';

    const ciCheck = el('input');
    ciCheck.type = 'checkbox';
    ciCheck.checked = true;
    const ciLabel = el('label');
    ciLabel.style.display = 'flex';
    ciLabel.style.alignItems = 'center';
    ciLabel.style.gap = '6px';
    ciLabel.append(ciCheck, el('span', '', 'Ignorar mayúsculas al buscar'));

    const caseSel = el('select', 'aero-select sm');
    [
      ['', 'Sin cambiar mayúsculas'],
      ['lower', 'minúsculas'],
      ['upper', 'MAYÚSCULAS'],
      ['title', 'Tipo Título'],
      ['kebab', 'kebab-case'],
      ['snake', 'snake_case']
    ].forEach(([val, lbl]) => {
      const opt = el('option', '', lbl);
      opt.value = val;
      caseSel.appendChild(opt);
    });

    const lowerExtCheck = el('input');
    lowerExtCheck.type = 'checkbox';
    const lowerExtLabel = el('label');
    lowerExtLabel.style.display = 'flex';
    lowerExtLabel.style.alignItems = 'center';
    lowerExtLabel.style.gap = '6px';
    lowerExtLabel.append(lowerExtCheck, el('span', '', 'Extensión en minúsculas'));

    const numEnable = el('input');
    numEnable.type = 'checkbox';
    const numEnableLabel = el('label');
    numEnableLabel.style.display = 'flex';
    numEnableLabel.style.alignItems = 'center';
    numEnableLabel.style.gap = '6px';
    numEnableLabel.append(numEnable, el('span', '', 'Numeración secuencial'));

    const numStart = el('input', 'aero-input sm');
    numStart.type = 'number'; numStart.value = '1'; numStart.min = '0';
    const numPad = el('input', 'aero-input sm');
    numPad.type = 'number'; numPad.value = '3'; numPad.min = '1'; numPad.max = '12';
    const numSep = el('input', 'aero-input sm');
    numSep.value = '-';
    const numPos = el('select', 'aero-select sm');
    [['suffix', 'Al final (sufijo)'], ['prefix', 'Al inicio (prefijo)']].forEach(([v, l]) => {
      const opt = el('option', '', l);
      opt.value = v;
      numPos.appendChild(opt);
    });

    grid.append(
      makeLabeledInput('Prefijo', prefixIn),
      makeLabeledInput('Sufijo (antes de extensión)', suffixIn),
      makeLabeledInput('Buscar', findIn),
      makeLabeledInput('Reemplazar', replaceIn),
      makeLabeledInput('Transformar texto', caseSel),
      makeLabeledInput('Inicio secuencia', numStart),
      makeLabeledInput('Ceros (padding)', numPad),
      makeLabeledInput('Separador número', numSep),
      makeLabeledInput('Posición número', numPos)
    );

    const flagsRow = el('div', 'v-toolbar');
    flagsRow.style.marginTop = '8px';
    flagsRow.append(ciLabel, lowerExtLabel, numEnableLabel);

    const actions = el('div', 'v-toolbar');
    actions.style.marginTop = '10px';
    const btnPreview = el('button', 'btn small', '↻ Verificar con disco');
    btnPreview.type = 'button';
    const btnApply = el('button', 'pill-btn green sm', 'Aplicar renombrado');
    btnApply.type = 'button';
    btnApply.disabled = true;
    const btnUndo = el('button', 'pill-btn silver sm', '↶ Deshacer último lote');
    btnUndo.type = 'button';
    btnUndo.disabled = true;
    actions.append(btnPreview, btnApply, btnUndo);

    const statusLine = el('div', 'muted-note');
    statusLine.style.marginBottom = '8px';
    const tableWrap = el('div', 'v-subpanel');
    tableWrap.style.maxHeight = '320px';
    tableWrap.style.overflow = 'auto';

    host.append(grid, flagsRow, actions, statusLine, tableWrap);

    function currentRule() {
      return {
        prefix: prefixIn.value,
        suffix: suffixIn.value,
        find: findIn.value,
        replace: replaceIn.value,
        caseInsensitive: ciCheck.checked,
        caseTransform: caseSel.value,
        lowerExt: lowerExtCheck.checked,
        numbering: {
          enabled: numEnable.checked,
          start: Number(numStart.value) || 0,
          step: 1,
          padding: Number(numPad.value) || 1,
          position: numPos.value,
          separator: numSep.value
        }
      };
    }

    function renderPreviewResult(res) {
      tableWrap.textContent = '';
      const items = (res && res.items) || [];
      const conflicts = (res && res.conflicts) || [];
      statusLine.textContent =
        items.length + ' elemento(s) · ' + (res.changeCount || 0) + ' con cambios · ' +
        conflicts.length + ' conflicto(s).';
      btnApply.disabled = !res.canApply || !root;

      if (items.length === 0) {
        tableWrap.appendChild(el('div', 'muted-note', 'Seleccioná archivos o abrí una carpeta para previsualizar.'));
        return;
      }

      const table = el('table');
      table.style.width = '100%';
      table.style.borderCollapse = 'collapse';
      table.style.fontSize = '12px';

      const thead = el('thead');
      const hrow = el('tr');
      ['Original', 'Nuevo nombre', 'Estado'].forEach((h) => {
        const th = el('th', '', h);
        th.style.textAlign = 'left';
        th.style.padding = '6px 8px';
        th.style.borderBottom = '1px solid #cde0ed';
        hrow.appendChild(th);
      });
      thead.appendChild(hrow);
      table.appendChild(thead);

      const tbody = el('tbody');
      items.forEach((it) => {
        const tr = el('tr');
        tr.style.borderBottom = '1px solid #e6f0f7';
        const tdOld = el('td', '', it.oldRelPath);
        tdOld.style.padding = '5px 8px';
        const tdNew = el('td', '', it.newRelPath);
        tdNew.style.padding = '5px 8px';
        tdNew.style.fontWeight = it.changed ? '700' : '400';
        const tdSt = el('td');
        tdSt.style.padding = '5px 8px';
        if (it.conflict) {
          tdSt.textContent = '⚠ ' + it.conflict;
          tdSt.style.color = '#b91c1c';
        } else if (it.changed) {
          tdSt.textContent = '✓ Cambiará';
          tdSt.style.color = '#166534';
        } else {
          tdSt.textContent = '— Sin cambios';
          tdSt.style.color = '#638097';
        }
        tr.append(tdOld, tdNew, tdSt);
        tbody.appendChild(tr);
      });
      table.appendChild(tbody);
      tableWrap.appendChild(table);
    }

    let previewTimer = null;
    async function refreshPreview(remote) {
      if (selectedPaths.length === 0) {
        renderPreviewResult({ items: [], conflicts: [], changeCount: 0, canApply: false });
        return;
      }
      const rule = currentRule();
      const localPrev = computeBatchRenamePreview(selectedPaths, rule);
      renderPreviewResult(localPrev);
      if (remote && root) {
        try {
          const srvPrev = await ToolsAPI.batchRenamePreview(root, selectedPaths, rule);
          renderPreviewResult(srvPrev);
        } catch (err) {
          statusLine.textContent = 'Error verificando en disco: ' + err.message;
          btnApply.disabled = true;
        }
      }
    }

    const scheduleRefresh = () => {
      clearTimeout(previewTimer);
      refreshPreview(false);
      previewTimer = setTimeout(() => refreshPreview(true), 260);
    };

    [prefixIn, suffixIn, findIn, replaceIn, numStart, numPad, numSep].forEach((inp) => inp.addEventListener('input', scheduleRefresh));
    [ciCheck, caseSel, lowerExtCheck, numEnable, numPos].forEach((inp) => inp.addEventListener('change', () => refreshPreview(true)));

    btnPreview.onclick = () => refreshPreview(true);
    btnApply.onclick = async () => {
      if (!root || selectedPaths.length === 0) return;
      btnApply.disabled = true;
      try {
        const res = await ToolsAPI.batchRenameApply(root, selectedPaths, currentRule());
        lastBatchId = res.batchId || '';
        btnUndo.disabled = !lastBatchId;
        selectedPaths = (res.items || []).map((it) => it.newRelPath);
        showToast('Renombrados ' + res.renamedCount + ' elemento(s).');
        if (ctx.refresh) ctx.refresh();
        if (typeof o.onDone === 'function') o.onDone(res);
        await refreshPreview(true);
      } catch (err) {
        if (err.payload && err.payload.conflicts) {
          renderPreviewResult({
            items: err.payload.items || [],
            conflicts: err.payload.conflicts || [],
            changeCount: 0,
            canApply: false
          });
        }
        showToast(err.message);
      }
    };

    btnUndo.onclick = async () => {
      if (!root || !lastBatchId) return;
      btnUndo.disabled = true;
      try {
        const res = await ToolsAPI.batchRenameUndo(root, lastBatchId);
        selectedPaths = (res.items || []).map((it) => it.newRelPath);
        lastBatchId = '';
        showToast('Deshecho: ' + res.revertedCount + ' elemento(s) restaurados.');
        if (ctx.refresh) ctx.refresh();
        await refreshPreview(true);
      } catch (err) {
        btnUndo.disabled = false;
        showToast(err.message);
      }
    };

    refreshPreview(true);
  }

  // ==========================================================================
  // 10. PANEL: BUSCADOR DE DUPLICADOS (solo lectura + Papelera Suiso)
  // ==========================================================================

  function renderDuplicatesPanel(host, opts) {
    const o = opts || {};
    const ctx = getActiveExplorerContext();
    const root = o.root || ctx.root;
    const relDir = o.dir != null ? o.dir : ctx.dir;

    host.textContent = '';
    host.appendChild(makeInfoNote(
      'Buscador de duplicados (solo lectura):',
      'Agrupa primero por tamaño exacto y luego por SHA-256 en streaming. Jamás borra nada automáticamente: podés enviar las copias elegidas a la Papelera recuperable de Suiso.'
    ));

    const bar = el('div', 'v-toolbar');
    const btnScan = el('button', 'pill-btn blue sm', '🔍 Escanear carpeta');
    btnScan.type = 'button';
    const btnTrashSel = el('button', 'pill-btn red sm', '🗑 Mover seleccionados a Papelera Suiso');
    btnTrashSel.type = 'button';
    btnTrashSel.disabled = true;
    bar.append(btnScan, btnTrashSel);

    const summary = el('div', 'muted-note');
    summary.style.marginBottom = '10px';
    const resultsBox = el('div');
    host.append(bar, summary, resultsBox);

    const checkedPaths = new Set();
    function syncTrashBtn() {
      btnTrashSel.disabled = checkedPaths.size === 0 || !root;
      btnTrashSel.textContent = checkedPaths.size > 0
        ? '🗑 Mover ' + checkedPaths.size + ' copia(s) a Papelera Suiso'
        : '🗑 Mover seleccionados a Papelera Suiso';
    }

    async function runScan() {
      if (!root) {
        summary.textContent = 'Abrí una carpeta primero para buscar duplicados.';
        return;
      }
      checkedPaths.clear();
      syncTrashBtn();
      btnScan.disabled = true;
      summary.textContent = 'Escaneando archivos (tamaño exacto + SHA-256 en streaming)…';
      resultsBox.textContent = '';
      try {
        const rep = await ToolsAPI.findDuplicates(root, { dir: relDir });
        summary.textContent =
          'Escaneados: ' + rep.scannedFiles + ' · Hasheados: ' + rep.hashedFiles +
          ' · Grupos duplicados: ' + rep.totalGroups +
          ' · Espacio recuperable: ' + fmtSize(rep.reclaimableBytes) +
          (rep.truncated ? ' (escaneo acotado por límite máximo de archivos)' : '') +
          ' · ' + rep.elapsedMs + ' ms.';

        if (!rep.groups || rep.groups.length === 0) {
          resultsBox.appendChild(makeInfoNote('¡Todo limpio!', 'No se encontraron archivos duplicados en esta carpeta.'));
          return;
        }

        rep.groups.forEach((grp) => {
          const card = el('div', 'v-subpanel');
          const head = el('div', 'v-toolbar');
          head.append(
            el('strong', '', grp.count + ' copias idénticas · ' + fmtSize(grp.size) + ' c/u'),
            el('span', 'muted-note', 'Ahorro potencial: ' + fmtSize(grp.wastedBytes) + ' · SHA-256: ' + grp.sha256.slice(0, 12) + '…')
          );
          card.appendChild(head);

          (grp.files || []).forEach((f, idx) => {
            const row = el('label', 'v-hist-row');
            row.style.cursor = 'pointer';
            const left = el('span');
            left.style.display = 'flex';
            left.style.alignItems = 'center';
            left.style.gap = '8px';
            const cb = el('input');
            cb.type = 'checkbox';
            cb.checked = false;
            cb.onchange = () => {
              if (cb.checked) checkedPaths.add(f.relPath);
              else checkedPaths.delete(f.relPath);
              syncTrashBtn();
            };
            const nameSpan = el('span', '', f.relPath);
            if (idx === 0) {
              const badge = el('span', 'filter-chip', 'Original sugerido');
              badge.style.minHeight = '22px';
              badge.style.padding = '2px 8px';
              left.append(cb, nameSpan, badge);
            } else {
              left.append(cb, nameSpan);
            }
            const right = el('span', 'muted-note', fmtSize(f.size));
            row.append(left, right);
            card.appendChild(row);
          });
          resultsBox.appendChild(card);
        });
      } catch (err) {
        summary.textContent = 'Error en escaneo: ' + err.message;
      } finally {
        btnScan.disabled = false;
      }
    }

    btnScan.onclick = runScan;
    btnTrashSel.onclick = async () => {
      const targets = Array.from(checkedPaths);
      if (targets.length === 0 || !root) return;
      btnTrashSel.disabled = true;
      let moved = 0;
      for (const rel of targets) {
        try {
          await ToolsAPI.trashPath(root, rel);
          moved++;
        } catch (err) {
          showToast('Error con ' + rel + ': ' + err.message);
        }
      }
      showToast('Enviados ' + moved + ' archivo(s) a la Papelera recuperable de Suiso.');
      if (ctx.refresh) ctx.refresh();
      await runScan();
    };

    if (root) runScan();
  }

  // ==========================================================================
  // 11. PANEL: CIFRADO / DESCIFRADO AES-256-GCM (.suisoenc)
  // ==========================================================================

  function renderEncryptorPanel(host, opts) {
    const o = opts || {};
    const ctx = getActiveExplorerContext();
    const root = o.root || ctx.root;
    let currentPayload = o.payload || null;
    if (!currentPayload && o.relPath && root) {
      currentPayload = { root, relPath: o.relPath, name: baseOfRel(o.relPath) };
    }

    host.textContent = '';
    host.appendChild(makeInfoNote(
      'Cifrado local AES-256-GCM (SUISOENC v1):',
      'Deriva la clave con PBKDF2-SHA256 (600.000 iteraciones), salt de 16 bytes e IV de 12 bytes aleatorios. Guarda siempre una copia nueva (.suisoenc o descifrada) y jamás sobrescribe el archivo original.'
    ));

    const panel = el('div', 'v-subpanel');
    const filePicker = el('input');
    filePicker.type = 'file';
    const fileLabel = el('div', 'muted-note');
    fileLabel.style.margin = '6px 0';
    const syncFileLabel = () => {
      fileLabel.textContent = currentPayload
        ? 'Archivo activo: ' + sanitizeFilename(currentPayload.name || baseOfRel(currentPayload.relPath || ''), 'archivo')
        : 'Elegí un archivo local o envialo desde cualquier visor con "Enviar a…".';
    };
    syncFileLabel();

    filePicker.onchange = () => {
      const f = filePicker.files && filePicker.files[0];
      if (!f) return;
      currentPayload = { blob: f, name: f.name, mime: f.type || 'application/octet-stream' };
      syncFileLabel();
    };

    const pwIn = el('input', 'aero-input sm');
    pwIn.type = 'password';
    pwIn.autocomplete = 'new-password';
    pwIn.placeholder = 'Contraseña fuerte';

    const pwConfirmIn = el('input', 'aero-input sm');
    pwConfirmIn.type = 'password';
    pwConfirmIn.autocomplete = 'new-password';
    pwConfirmIn.placeholder = 'Repetir contraseña (solo al cifrar)';

    const formGrid = el('div');
    formGrid.style.display = 'grid';
    formGrid.style.gridTemplateColumns = 'repeat(auto-fit, minmax(220px, 1fr))';
    formGrid.style.gap = '10px';
    formGrid.style.margin = '10px 0';
    formGrid.append(
      makeLabeledInput('Contraseña', pwIn),
      makeLabeledInput('Confirmar contraseña (al cifrar)', pwConfirmIn)
    );

    const bar = el('div', 'v-toolbar');
    const btnEnc = el('button', 'pill-btn blue sm', '🔒 Cifrar copia (.suisoenc)');
    btnEnc.type = 'button';
    const btnDec = el('button', 'pill-btn green sm', '🔓 Descifrar .suisoenc');
    btnDec.type = 'button';
    const btnSendOut = el('button', 'btn small', '➜ Enviar resultado a…');
    btnSendOut.type = 'button';
    btnSendOut.disabled = true;
    bar.append(btnEnc, btnDec, btnSendOut);

    const outMsg = el('div', 'muted-note');
    const sendHost = el('div');
    panel.append(filePicker, fileLabel, formGrid, bar, outMsg, sendHost);
    host.appendChild(panel);

    let lastOutputPayload = null;

    btnEnc.onclick = async () => {
      if (!currentPayload) { showToast('Elegí un archivo primero.'); return; }
      const pw = pwIn.value;
      if (pw.length < 6) { outMsg.textContent = 'Usá una contraseña de al menos 6 caracteres.'; return; }
      if (pw !== pwConfirmIn.value) { outMsg.textContent = 'Confirmá la contraseña en ambos campos antes de cifrar.'; return; }
      btnEnc.disabled = true;
      outMsg.textContent = 'Derivando clave PBKDF2-SHA256 (600.000 iteraciones) y cifrando…';
      try {
        const plainBytes = await SuisoSendTo.ensureBytes(currentPayload);
        const origName = sanitizeFilename(currentPayload.name || baseOfRel(currentPayload.relPath || ''), 'archivo.bin');
        const encrypted = await encryptBytes(plainBytes, pw, { filename: origName, mime: currentPayload.mime });
        const existingNames = ctx.entries.map((e) => e.relPath);
        const targetRel = buildEncryptedCopyName(currentPayload.relPath || joinRelPath(ctx.dir, origName), existingNames);

        lastOutputPayload = {
          bytes: encrypted,
          blob: new Blob([encrypted], { type: 'application/octet-stream' }),
          name: baseOfRel(targetRel),
          mime: 'application/octet-stream',
          root,
          relPath: targetRel
        };
        btnSendOut.disabled = false;

        if (root) {
          await ToolsAPI.saveBinaryCopy(root, targetRel, encrypted, 'archivo cifrado AES-256-GCM');
          outMsg.textContent = '✓ Copia cifrada guardada en: ' + targetRel + ' (' + fmtSize(encrypted.byteLength) + '). Original intacto.';
          showToast('Cifrado guardado: ' + baseOfRel(targetRel));
          if (ctx.refresh) ctx.refresh();
        } else {
          triggerDownloadBlob(lastOutputPayload.blob, lastOutputPayload.name);
          outMsg.textContent = '✓ Archivo cifrado descargado: ' + lastOutputPayload.name;
        }
      } catch (err) {
        outMsg.textContent = 'Error al cifrar: ' + err.message;
      } finally {
        btnEnc.disabled = false;
      }
    };

    btnDec.onclick = async () => {
      if (!currentPayload) { showToast('Elegí un archivo .suisoenc primero.'); return; }
      const pw = pwIn.value;
      if (!pw) { outMsg.textContent = 'Ingresá la contraseña para descifrar.'; return; }
      btnDec.disabled = true;
      outMsg.textContent = 'Verificando cabecera SUISOENC v1 y descifrando…';
      try {
        const encBytes = await SuisoSendTo.ensureBytes(currentPayload);
        const dec = await decryptBytes(encBytes, pw);
        const existingNames = ctx.entries.map((e) => e.relPath);
        const targetRel = buildDecryptedCopyName(dec.filename, currentPayload.relPath || joinRelPath(ctx.dir, 'archivo.suisoenc'), existingNames);

        lastOutputPayload = {
          bytes: dec.bytes,
          blob: new Blob([dec.bytes], { type: dec.mime }),
          name: baseOfRel(targetRel),
          mime: dec.mime,
          root,
          relPath: targetRel
        };
        btnSendOut.disabled = false;

        if (root) {
          await ToolsAPI.saveBinaryCopy(root, targetRel, dec.bytes, 'archivo descifrado desde .suisoenc');
          outMsg.textContent = '✓ Copia descifrada guardada en: ' + targetRel + ' (original ' + dec.filename + ' restaurado sin pisar nada).';
          showToast('Descifrado guardado: ' + baseOfRel(targetRel));
          if (ctx.refresh) ctx.refresh();
        } else {
          triggerDownloadBlob(lastOutputPayload.blob, lastOutputPayload.name);
          outMsg.textContent = '✓ Archivo descifrado descargado: ' + lastOutputPayload.name;
        }
      } catch (err) {
        outMsg.textContent = '⚠ ' + err.message;
      } finally {
        btnDec.disabled = false;
      }
    };

    btnSendOut.onclick = () => {
      if (lastOutputPayload) SuisoSendTo.openMenu(lastOutputPayload, sendHost);
    };
  }

  function triggerDownloadBlob(blob, filename) {
    if (typeof document === 'undefined' || typeof URL === 'undefined') return;
    const u = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = u;
    a.download = sanitizeFilename(filename, 'archivo.bin');
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    setTimeout(() => URL.revokeObjectURL(u), 5000);
  }

  // ==========================================================================
  // 12. PANEL: REDACTOR DE DATOS SENSIBLES ("Tapar datos") -> PNG SIN EXIF
  // ==========================================================================

  function renderRedactorPanel(host, opts) {
    const o = opts || {};
    const ctx = getActiveExplorerContext();
    const root = o.root || ctx.root;

    host.textContent = '';
    host.appendChild(makeInfoNote(
      'Tapar datos sensibles (PNG plano sin EXIF):',
      'Arrastrá rectángulos sobre patentes, documentos, rostros o teléfonos. Al exportar se aplana a un PNG nuevo con cero metadatos EXIF/GPS y tu foto original queda intacta.'
    ));

    const bar = el('div', 'v-toolbar');
    const filePicker = el('input');
    filePicker.type = 'file';
    filePicker.accept = 'image/*';
    const modeSel = el('select', 'aero-select sm');
    [['solid', 'Rectángulo negro sólido'], ['blur', 'Desenfoque mosaico irreversible']].forEach(([v, l]) => {
      const opt = el('option', '', l);
      opt.value = v;
      modeSel.appendChild(opt);
    });
    const btnUndoRect = el('button', 'btn small', '↶ Deshacer rectángulo');
    btnUndoRect.type = 'button';
    const btnClear = el('button', 'btn small', 'Limpiar');
    btnClear.type = 'button';
    const btnSave = el('button', 'pill-btn green sm', '💾 Guardar copia PNG sin EXIF');
    btnSave.type = 'button';
    btnSave.disabled = true;
    const btnSend = el('button', 'pill-btn blue sm', '➜ Enviar a…');
    btnSend.type = 'button';
    btnSend.disabled = true;
    bar.append(filePicker, modeSel, btnUndoRect, btnClear, btnSave, btnSend);

    const status = el('div', 'muted-note');
    status.style.marginBottom = '8px';
    const stage = el('div', 'v-subpanel');
    stage.style.textAlign = 'center';
    stage.style.overflow = 'auto';

    const canvas = el('canvas');
    canvas.style.maxWidth = '100%';
    canvas.style.maxHeight = '58vh';
    canvas.style.cursor = 'crosshair';
    canvas.style.touchAction = 'none';
    canvas.style.borderRadius = '8px';
    canvas.style.border = '1px solid #b8d1e3';
    stage.appendChild(canvas);

    const sendHost = el('div');
    host.append(bar, status, stage, sendHost);

    let loadedImg = null;
    let sourceName = 'imagen.png';
    let sourceRelPath = '';
    const rects = [];
    let drawing = null;

    function applyPixelate(ctx2d, x, y, w, h) {
      const sx = Math.max(0, Math.floor(x));
      const sy = Math.max(0, Math.floor(y));
      const sw = Math.min(ctx2d.canvas.width - sx, Math.ceil(w));
      const sh = Math.min(ctx2d.canvas.height - sy, Math.ceil(h));
      if (sw <= 0 || sh <= 0) return;
      const imgData = ctx2d.getImageData(sx, sy, sw, sh);
      const d = imgData.data;
      const block = Math.max(10, Math.round(Math.min(ctx2d.canvas.width, ctx2d.canvas.height) / 36));
      for (let by = 0; by < sh; by += block) {
        for (let bx = 0; bx < sw; bx += block) {
          let r = 0, g = 0, b = 0, a = 0, cnt = 0;
          const maxY = Math.min(sh, by + block);
          const maxX = Math.min(sw, bx + block);
          for (let py = by; py < maxY; py++) {
            for (let px = bx; px < maxX; px++) {
              const i = (py * sw + px) * 4;
              r += d[i]; g += d[i + 1]; b += d[i + 2]; a += d[i + 3];
              cnt++;
            }
          }
          if (cnt === 0) continue;
          r = Math.round(r / cnt); g = Math.round(g / cnt); b = Math.round(b / cnt); a = Math.round(a / cnt);
          for (let py = by; py < maxY; py++) {
            for (let px = bx; px < maxX; px++) {
              const i = (py * sw + px) * 4;
              d[i] = r; d[i + 1] = g; d[i + 2] = b; d[i + 3] = a;
            }
          }
        }
      }
      ctx2d.putImageData(imgData, sx, sy);
    }

    function redraw() {
      if (!loadedImg) return;
      const c2 = canvas.getContext('2d');
      c2.clearRect(0, 0, canvas.width, canvas.height);
      c2.drawImage(loadedImg, 0, 0, canvas.width, canvas.height);

      const all = drawing ? rects.concat([drawing]) : rects;
      all.forEach((rc) => {
        const x = Math.min(rc.x1, rc.x2);
        const y = Math.min(rc.y1, rc.y2);
        const w = Math.abs(rc.x2 - rc.x1);
        const h = Math.abs(rc.y2 - rc.y1);
        if (w < 2 || h < 2) return;
        if (rc.mode === 'blur') {
          applyPixelate(c2, x, y, w, h);
        } else {
          c2.fillStyle = '#000000';
          c2.fillRect(x, y, w, h);
        }
      });
      status.textContent = sourceName + ' (' + canvas.width + '×' + canvas.height + ' px) · ' + rects.length + ' zona(s) tapada(s).';
    }

    function pointerPos(ev) {
      const box = canvas.getBoundingClientRect();
      const scaleX = canvas.width / Math.max(1, box.width);
      const scaleY = canvas.height / Math.max(1, box.height);
      return {
        x: (ev.clientX - box.left) * scaleX,
        y: (ev.clientY - box.top) * scaleY
      };
    }

    canvas.addEventListener('pointerdown', (ev) => {
      if (!loadedImg) return;
      canvas.setPointerCapture(ev.pointerId);
      const pt = pointerPos(ev);
      drawing = { x1: pt.x, y1: pt.y, x2: pt.x, y2: pt.y, mode: modeSel.value };
      redraw();
    });
    canvas.addEventListener('pointermove', (ev) => {
      if (!drawing) return;
      const pt = pointerPos(ev);
      drawing.x2 = pt.x;
      drawing.y2 = pt.y;
      redraw();
    });
    const finishDraw = () => {
      if (!drawing) return;
      if (Math.abs(drawing.x2 - drawing.x1) >= 4 && Math.abs(drawing.y2 - drawing.y1) >= 4) {
        rects.push(drawing);
      }
      drawing = null;
      redraw();
    };
    canvas.addEventListener('pointerup', finishDraw);
    canvas.addEventListener('pointercancel', finishDraw);

    async function loadImageFromBlob(blob, name, relPath) {
      sourceName = sanitizeFilename(name, 'imagen.png');
      sourceRelPath = relPath || '';
      const url = URL.createObjectURL(blob);
      try {
        const img = await new Promise((resolve, reject) => {
          const im = new Image();
          im.onload = () => resolve(im);
          im.onerror = () => reject(new Error('No se pudo decodificar la imagen.'));
          im.src = url;
        });
        loadedImg = img;
        rects.length = 0;
        canvas.width = img.naturalWidth || img.width;
        canvas.height = img.naturalHeight || img.height;
        btnSave.disabled = false;
        btnSend.disabled = false;
        redraw();
      } finally {
        URL.revokeObjectURL(url);
      }
    }

    filePicker.onchange = () => {
      const f = filePicker.files && filePicker.files[0];
      if (f) loadImageFromBlob(f, f.name, '').catch((e) => showToast(e.message));
    };

    btnUndoRect.onclick = () => { rects.pop(); redraw(); };
    btnClear.onclick = () => { rects.length = 0; redraw(); };

    async function exportFlatPNG() {
      if (!loadedImg) throw new Error('Cargá una imagen primero.');
      redraw();
      const blob = await new Promise((resolve, reject) => {
        canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('Error exportando PNG.'))), 'image/png');
      });
      const bytes = new Uint8Array(await blob.arrayBuffer());
      const parts = splitStemExt(sourceName, false, false);
      const outName = parts.stem + '-tapado.png';
      return { blob, bytes, name: outName, mime: 'image/png' };
    }

    btnSave.onclick = async () => {
      btnSave.disabled = true;
      try {
        const exp = await exportFlatPNG();
        const dir = sourceRelPath ? dirOfRel(sourceRelPath) : ctx.dir;
        const targetRel = joinRelPath(dir, exp.name);
        if (root) {
          await ToolsAPI.saveBinaryCopy(root, targetRel, exp.bytes, 'imagen redactada sin EXIF');
          showToast('Guardada copia limpia sin EXIF: ' + targetRel);
          if (ctx.refresh) ctx.refresh();
        } else {
          triggerDownloadBlob(exp.blob, exp.name);
          showToast('Descargada copia PNG sin EXIF.');
        }
      } catch (err) {
        showToast(err.message);
      } finally {
        btnSave.disabled = false;
      }
    };

    btnSend.onclick = async () => {
      try {
        const exp = await exportFlatPNG();
        SuisoSendTo.openMenu(Object.assign(exp, { root, source: 'redactor' }), sendHost);
      } catch (err) {
        showToast(err.message);
      }
    };

    if (o.payload) {
      SuisoSendTo.ensureBlob(o.payload)
        .then((blob) => loadImageFromBlob(blob, o.payload.name || 'imagen.png', o.payload.relPath || ''))
        .catch((err) => { status.textContent = err.message; });
    } else {
      status.textContent = 'Elegí una foto o enviala desde el visor de imágenes para tapar datos sensibles.';
    }
  }

  // ==========================================================================
  // 13. PANEL: EDITOR DE SUBTÍTULOS (.srt / .vtt)
  // ==========================================================================

  function renderSubtitlePanel(host, opts) {
    const o = opts || {};
    const ctx = getActiveExplorerContext();
    const root = o.root || ctx.root;
    let relPath = (o.payload && o.payload.relPath) || o.relPath || '';
    let expectedVersion = o.expectedVersion || '';
    let state = { format: 'srt', cues: [] };

    host.textContent = '';
    host.appendChild(makeInfoNote(
      'Editor de subtítulos (.srt / .vtt):',
      'Editá cada bloque inline, desplazá todos los tiempos en milisegundos, validá solapamientos y guardá con respaldo automático en el historial de Suiso.'
    ));

    const bar = el('div', 'v-toolbar');
    const filePicker = el('input');
    filePicker.type = 'file';
    filePicker.accept = '.srt,.vtt,text/plain';
    const fmtSel = el('select', 'aero-select sm');
    [['srt', 'Formato SRT'], ['vtt', 'Formato WebVTT']].forEach(([v, l]) => {
      const opt = el('option', '', l);
      opt.value = v;
      fmtSel.appendChild(opt);
    });
    const shiftIn = el('input', 'aero-input sm');
    shiftIn.type = 'number';
    shiftIn.value = '500';
    shiftIn.style.width = '96px';
    shiftIn.title = 'Desplazamiento en milisegundos (+ o -)';
    const btnShift = el('button', 'btn small', '⏱ Desplazar ms');
    btnShift.type = 'button';
    const btnAddCue = el('button', 'btn small', '＋ Bloque');
    btnAddCue.type = 'button';
    const btnSave = el('button', 'pill-btn green sm', '💾 Guardar con respaldo');
    btnSave.type = 'button';
    const btnSend = el('button', 'btn small', '➜ Enviar a…');
    btnSend.type = 'button';
    bar.append(filePicker, fmtSel, shiftIn, btnShift, btnAddCue, btnSave, btnSend);

    const quickShift = el('div', 'v-toolbar');
    [-1000, -250, 250, 1000].forEach((ms) => {
      const b = el('button', 'btn small', (ms > 0 ? '+' : '') + ms + ' ms');
      b.type = 'button';
      b.onclick = () => {
        state.cues = shiftSubtitles(state.cues, ms);
        renderCues();
      };
      quickShift.appendChild(b);
    });

    const valBanner = el('div', 'muted-note');
    valBanner.style.marginBottom = '8px';
    const cuesHost = el('div', 'v-subpanel');
    cuesHost.style.maxHeight = '420px';
    cuesHost.style.overflow = 'auto';
    const sendHost = el('div');

    host.append(bar, quickShift, valBanner, cuesHost, sendHost);

    function updateValidation() {
      const v = validateSubtitles(state.cues);
      if (v.valid && v.warnings.length === 0) {
        valBanner.textContent = '✓ ' + state.cues.length + ' bloque(s) válidos (' + state.format.toUpperCase() + ').';
        valBanner.style.color = '#166534';
      } else if (!v.valid) {
        valBanner.textContent = '⚠ ' + v.errors.length + ' error(es): ' + v.errors[0].message;
        valBanner.style.color = '#b91c1c';
      } else {
        valBanner.textContent = 'ℹ ' + v.warnings.length + ' aviso(s): ' + v.warnings[0].message;
        valBanner.style.color = '#92400e';
      }
      return v;
    }

    function renderCues() {
      cuesHost.textContent = '';
      fmtSel.value = state.format;
      updateValidation();
      if (state.cues.length === 0) {
        cuesHost.appendChild(el('div', 'muted-note', 'Cargá un archivo .srt/.vtt o agregá un bloque nuevo.'));
        return;
      }
      state.cues.forEach((cue, idx) => {
        const row = el('div', 'v-hist-row');
        row.style.flexDirection = 'column';
        row.style.alignItems = 'stretch';

        const top = el('div', 'v-toolbar');
        top.style.marginBottom = '4px';
        const startIn = el('input', 'aero-input sm');
        startIn.value = formatTimestampMs(cue.startMs, state.format);
        startIn.style.width = '122px';
        startIn.onchange = () => {
          cue.startMs = parseTimestampMs(startIn.value);
          updateValidation();
        };
        const endIn = el('input', 'aero-input sm');
        endIn.value = formatTimestampMs(cue.endMs, state.format);
        endIn.style.width = '122px';
        endIn.onchange = () => {
          cue.endMs = parseTimestampMs(endIn.value);
          updateValidation();
        };
        const btnDel = el('button', 'btn small', '✕');
        btnDel.type = 'button';
        btnDel.title = 'Eliminar bloque';
        btnDel.onclick = () => {
          state.cues.splice(idx, 1);
          renderCues();
        };
        top.append(el('strong', '', '#' + (idx + 1)), startIn, el('span', '', '→'), endIn, btnDel);

        const ta = el('textarea', 'aero-input sm');
        ta.rows = 2;
        ta.value = cue.text;
        ta.oninput = () => {
          cue.text = ta.value;
          updateValidation();
        };
        row.append(top, ta);
        cuesHost.appendChild(row);
      });
    }

    fmtSel.onchange = () => {
      state.format = fmtSel.value;
      renderCues();
    };
    btnShift.onclick = () => {
      state.cues = shiftSubtitles(state.cues, Number(shiftIn.value) || 0);
      renderCues();
    };
    btnAddCue.onclick = () => {
      const lastEnd = state.cues.length ? (Number(state.cues[state.cues.length - 1].endMs) || 0) : 0;
      state.cues.push({ index: state.cues.length + 1, id: '', startMs: lastEnd + 200, endMs: lastEnd + 2500, settings: '', text: '' });
      renderCues();
    };

    filePicker.onchange = async () => {
      const f = filePicker.files && filePicker.files[0];
      if (!f) return;
      const hint = f.name.toLowerCase().endsWith('.vtt') ? 'vtt' : 'srt';
      state = parseSubtitles(await f.text(), hint);
      relPath = joinRelPath(ctx.dir, f.name);
      renderCues();
    };

    btnSave.onclick = async () => {
      const v = updateValidation();
      if (!v.valid) { showToast('Corregí los errores de tiempo antes de guardar.'); return; }
      const output = serializeSubtitles(state.cues, state.format);
      const targetRel = relPath || joinRelPath(ctx.dir, 'subtitulos.' + state.format);
      if (root) {
        try {
          const res = await ToolsAPI.saveTextWithBackup(root, targetRel, output, {
            expectedVersion,
            keepConflictCopy: true,
            note: 'edición de subtítulos (' + state.format + ')'
          });
          if (res && res.entry && res.entry.version) expectedVersion = res.entry.version;
          showToast('Subtítulos guardados con respaldo en historial: ' + targetRel);
          if (ctx.refresh) ctx.refresh();
        } catch (err) {
          showToast(err.message);
        }
      } else {
        triggerDownloadBlob(new Blob([output], { type: 'text/plain;charset=utf-8' }), baseOfRel(targetRel));
      }
    };

    btnSend.onclick = () => {
      const output = serializeSubtitles(state.cues, state.format);
      const name = baseOfRel(relPath) || ('subtitulos.' + state.format);
      SuisoSendTo.openMenu({ text: output, name, mime: 'text/plain;charset=utf-8', root, relPath }, sendHost);
    };

    if (o.payload) {
      SuisoSendTo.ensureText(o.payload)
        .then((txt) => {
          const hint = String(o.payload.name || relPath || '').toLowerCase().endsWith('.vtt') ? 'vtt' : 'srt';
          state = parseSubtitles(txt, hint);
          renderCues();
        })
        .catch((err) => { valBanner.textContent = err.message; });
    } else {
      renderCues();
    }
  }

  // ==========================================================================
  // 14. PANEL: GRABADOR PANTALLA / CÁMARA / MICRÓFONO (MediaRecorder -> .webm)
  // ==========================================================================

  function detectRecorderSupport() {
    const hasMediaRecorder = typeof global.MediaRecorder !== 'undefined';
    const nav = typeof navigator !== 'undefined' ? navigator : null;
    const md = nav && nav.mediaDevices;
    const hasCameraMic = !!(md && typeof md.getUserMedia === 'function');
    const hasScreen = !!(md && typeof md.getDisplayMedia === 'function');
    let preferredVideoMime = '';
    let preferredAudioMime = '';
    if (hasMediaRecorder && typeof global.MediaRecorder.isTypeSupported === 'function') {
      const vCandidates = ['video/webm;codecs=vp9,opus', 'video/webm;codecs=vp8,opus', 'video/webm'];
      preferredVideoMime = vCandidates.find((m) => global.MediaRecorder.isTypeSupported(m)) || '';
      const aCandidates = ['audio/webm;codecs=opus', 'audio/webm'];
      preferredAudioMime = aCandidates.find((m) => global.MediaRecorder.isTypeSupported(m)) || '';
    }
    return {
      supported: hasMediaRecorder && (hasCameraMic || hasScreen),
      hasMediaRecorder,
      hasCameraMic,
      hasScreen,
      preferredVideoMime,
      preferredAudioMime
    };
  }

  function renderRecorderPanel(host, opts) {
    const o = opts || {};
    const ctx = getActiveExplorerContext();
    const root = o.root || ctx.root;
    const sup = detectRecorderSupport();

    host.textContent = '';
    host.appendChild(makeInfoNote(
      'Grabador local (Pantalla / Cámara / Micrófono):',
      'Usa la API nativa MediaRecorder del navegador. Todo queda en tu dispositivo y se guarda como copia .webm en la carpeta activa.'
    ));

    if (!sup.supported) {
      host.appendChild(makeInfoNote(
        'No disponible en este navegador:',
        'Tu navegador o WebView actual no expone MediaRecorder/mediaDevices. Abrí Suiso en un escritorio moderno (Edge/Chrome/Firefox) para grabar pantalla, cámara o micrófono.'
      ));
      return () => {};
    }

    const bar = el('div', 'v-toolbar');
    const modeSel = el('select', 'aero-select sm');
    if (sup.hasScreen) {
      const op = el('option', '', '🖥 Pantalla (video + audio)');
      op.value = 'screen';
      modeSel.appendChild(op);
    }
    if (sup.hasCameraMic) {
      const opCam = el('option', '', '📷 Cámara + Micrófono');
      opCam.value = 'camera';
      const opMic = el('option', '', '🎙 Solo Micrófono');
      opMic.value = 'mic';
      modeSel.append(opCam, opMic);
    }

    const btnStart = el('button', 'pill-btn red sm', '● Iniciar grabación');
    btnStart.type = 'button';
    const btnStop = el('button', 'pill-btn silver sm', '■ Detener');
    btnStop.type = 'button';
    btnStop.disabled = true;
    const btnSave = el('button', 'pill-btn green sm', '💾 Guardar .webm en carpeta');
    btnSave.type = 'button';
    btnSave.disabled = true;
    const btnSend = el('button', 'btn small', '➜ Enviar a…');
    btnSend.type = 'button';
    btnSend.disabled = true;
    const timerBadge = el('span', 'filter-chip', '00:00');
    bar.append(modeSel, btnStart, btnStop, timerBadge, btnSave, btnSend);

    const previewBox = el('div', 'v-subpanel');
    const videoEl = el('video');
    videoEl.controls = true;
    videoEl.playsInline = true;
    videoEl.style.width = '100%';
    videoEl.style.maxHeight = '360px';
    videoEl.style.borderRadius = '8px';
    videoEl.style.background = '#0d1b2a';
    previewBox.appendChild(videoEl);

    const sendHost = el('div');
    host.append(bar, previewBox, sendHost);

    let stream = null;
    let recorder = null;
    let chunks = [];
    let recordedBlob = null;
    let recordedName = '';
    let previewUrl = '';
    let timerInt = null;
    let startedAt = 0;

    function stopTracks() {
      if (timerInt) { clearInterval(timerInt); timerInt = null; }
      if (stream) {
        stream.getTracks().forEach((tr) => { try { tr.stop(); } catch (_e) {} });
        stream = null;
      }
    }

    function cleanup() {
      if (recorder && recorder.state !== 'inactive') {
        try { recorder.stop(); } catch (_e) {}
      }
      stopTracks();
      if (previewUrl) {
        URL.revokeObjectURL(previewUrl);
        previewUrl = '';
      }
    }

    btnStart.onclick = async () => {
      cleanup();
      chunks = [];
      recordedBlob = null;
      btnSave.disabled = true;
      btnSend.disabled = true;
      const mode = modeSel.value;
      try {
        if (mode === 'screen') {
          stream = await navigator.mediaDevices.getDisplayMedia({ video: true, audio: true });
        } else if (mode === 'camera') {
          stream = await navigator.mediaDevices.getUserMedia({ video: true, audio: true });
        } else {
          stream = await navigator.mediaDevices.getUserMedia({ audio: true, video: false });
        }
        videoEl.srcObject = stream;
        videoEl.muted = true;
        videoEl.play().catch(() => {});

        const mime = mode === 'mic' ? sup.preferredAudioMime : sup.preferredVideoMime;
        recorder = mime ? new global.MediaRecorder(stream, { mimeType: mime }) : new global.MediaRecorder(stream);
        recorder.ondataavailable = (ev) => {
          if (ev.data && ev.data.size > 0) chunks.push(ev.data);
        };
        recorder.onstop = () => {
          stopTracks();
          const finalMime = mime || (mode === 'mic' ? 'audio/webm' : 'video/webm');
          recordedBlob = new Blob(chunks, { type: finalMime });
          const stamp = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 14);
          recordedName = 'grabacion-' + mode + '-' + stamp + '.webm';
          videoEl.srcObject = null;
          videoEl.muted = false;
          if (previewUrl) URL.revokeObjectURL(previewUrl);
          previewUrl = URL.createObjectURL(recordedBlob);
          videoEl.src = previewUrl;
          btnStart.disabled = false;
          btnStop.disabled = true;
          btnSave.disabled = false;
          btnSend.disabled = false;
          showToast('Grabación lista (' + fmtSize(recordedBlob.size) + ').');
        };

        // Si el usuario detiene desde la barra nativa de compartir pantalla.
        stream.getTracks().forEach((tr) => {
          tr.onended = () => {
            if (recorder && recorder.state !== 'inactive') recorder.stop();
          };
        });

        startedAt = Date.now();
        timerInt = setInterval(() => {
          const sec = Math.floor((Date.now() - startedAt) / 1000);
          timerBadge.textContent = String(Math.floor(sec / 60)).padStart(2, '0') + ':' + String(sec % 60).padStart(2, '0');
        }, 500);
        recorder.start(500);
        btnStart.disabled = true;
        btnStop.disabled = false;
      } catch (err) {
        stopTracks();
        showToast('No se pudo iniciar la grabación: ' + err.message);
      }
    };

    btnStop.onclick = () => {
      if (recorder && recorder.state !== 'inactive') recorder.stop();
    };

    btnSave.onclick = async () => {
      if (!recordedBlob) return;
      btnSave.disabled = true;
      try {
        const bytes = new Uint8Array(await recordedBlob.arrayBuffer());
        const targetRel = joinRelPath(ctx.dir, recordedName);
        if (root) {
          await ToolsAPI.saveBinaryCopy(root, targetRel, bytes, 'grabación local MediaRecorder');
          showToast('Grabación guardada en: ' + targetRel);
          if (ctx.refresh) ctx.refresh();
        } else {
          triggerDownloadBlob(recordedBlob, recordedName);
        }
      } catch (err) {
        showToast(err.message);
      } finally {
        btnSave.disabled = false;
      }
    };

    btnSend.onclick = () => {
      if (!recordedBlob) return;
      SuisoSendTo.openMenu({ blob: recordedBlob, name: recordedName, mime: recordedBlob.type, root }, sendHost);
    };

    return cleanup;
  }

  // ==========================================================================
  // 15. BARRA / CHIPS DE ETIQUETAS Y FAVORITOS
  // ==========================================================================

  function renderTagsBar(host, opts) {
    const o = opts || {};
    const ctx = getActiveExplorerContext();
    const root = o.root || ctx.root;
    const relPath = o.relPath != null ? o.relPath : (ctx.selected[0] || '');

    host.textContent = '';
    const box = el('div', 'v-subpanel');
    const chipsRow = el('div', 'filter-chips');
    const itemRow = el('div', 'v-toolbar');
    itemRow.style.marginTop = '8px';
    box.append(chipsRow, itemRow);
    host.appendChild(box);

    let activeFilter = { favoritesOnly: false, tag: '' };

    async function load() {
      if (!root) {
        chipsRow.textContent = '';
        chipsRow.appendChild(el('span', 'muted-note', 'Abrí una carpeta para gestionar etiquetas y favoritos (se guardan solo en explorer-meta/tags.json).'));
        return;
      }
      try {
        const data = await ToolsAPI.getTags(root, { relPath });
        chipsRow.textContent = '';

        const allChip = el('button', 'filter-chip' + (!activeFilter.favoritesOnly && !activeFilter.tag ? ' active' : ''), 'Todos');
        allChip.type = 'button';
        allChip.onclick = () => {
          activeFilter = { favoritesOnly: false, tag: '' };
          emitFilter(data);
          load();
        };
        chipsRow.appendChild(allChip);

        const favChip = el('button', 'filter-chip' + (activeFilter.favoritesOnly ? ' active' : ''), '★ Favoritos (' + (data.favoritesCount || 0) + ')');
        favChip.type = 'button';
        favChip.onclick = async () => {
          activeFilter = { favoritesOnly: !activeFilter.favoritesOnly, tag: '' };
          const filtered = await ToolsAPI.getTags(root, { favoritesOnly: activeFilter.favoritesOnly });
          emitFilter(filtered);
          load();
        };
        chipsRow.appendChild(favChip);

        (data.allTags || []).forEach((t) => {
          const isAct = activeFilter.tag.toLowerCase() === t.name.toLowerCase();
          const c = el('button', 'filter-chip' + (isAct ? ' active' : ''), '#' + t.name + ' (' + t.count + ')');
          c.type = 'button';
          c.onclick = async () => {
            activeFilter = { favoritesOnly: false, tag: isAct ? '' : t.name };
            const filtered = await ToolsAPI.getTags(root, { tag: activeFilter.tag });
            emitFilter(filtered);
            load();
          };
          chipsRow.appendChild(c);
        });

        itemRow.textContent = '';
        if (relPath) {
          const curItem = data.item || { tags: [], favorite: false };
          const btnStar = el('button', 'btn small', curItem.favorite ? '★ Quitar favorito' : '☆ Marcar favorito');
          btnStar.type = 'button';
          btnStar.onclick = async () => {
            await ToolsAPI.mutateTags({ root, relPath, action: 'toggle_favorite' });
            await load();
          };
          itemRow.appendChild(btnStar);

          (curItem.tags || []).forEach((tg) => {
            const chip = el('button', 'filter-chip', '#' + tg + ' ×');
            chip.type = 'button';
            chip.title = 'Quitar etiqueta ' + tg;
            chip.onclick = async () => {
              await ToolsAPI.mutateTags({ root, relPath, action: 'remove_tag', tag: tg });
              await load();
            };
            itemRow.appendChild(chip);
          });

          const addIn = el('input', 'aero-input sm');
          addIn.placeholder = 'Nueva etiqueta…';
          addIn.style.width = '140px';
          const btnAdd = el('button', 'btn small', '＋ Etiqueta');
          btnAdd.type = 'button';
          const doAdd = async () => {
            const val = addIn.value.trim();
            if (!val) return;
            try {
              await ToolsAPI.mutateTags({ root, relPath, action: 'add_tag', tag: val });
              addIn.value = '';
              await load();
            } catch (err) {
              showToast(err.message);
            }
          };
          btnAdd.onclick = doAdd;
          addIn.onkeydown = (ev) => { if (ev.key === 'Enter') doAdd(); };
          itemRow.append(addIn, btnAdd);
        }
      } catch (err) {
        chipsRow.textContent = 'Error cargando etiquetas: ' + err.message;
      }
    }

    function emitFilter(filteredData) {
      if (typeof o.onFilterChange === 'function') {
        o.onFilterChange(Object.assign({}, activeFilter, { items: (filteredData && filteredData.items) || [] }));
      }
    }

    load();
    return { reload: load };
  }

  // ==========================================================================
  // 16. PANEL: QUICK DEV TOOLS DRAWER (100% OFFLINE)
  // ==========================================================================

  function renderDevToolsPanel(host, opts) {
    const o = opts || {};
    const ctx = getActiveExplorerContext();
    const root = o.root || ctx.root;

    host.textContent = '';
    const tabsBar = el('div', 'filter-chips');
    const stage = el('div', 'v-subpanel');
    host.append(tabsBar, stage);

    const tabs = [
      ['regex', 'Regex'],
      ['jwt', 'JWT Offline'],
      ['base64', 'Base64'],
      ['uuid', 'UUID v4'],
      ['cron', 'Cron'],
      ['color', 'Color · WCAG · Favicon']
    ];
    let activeTab = o.tab || 'regex';

    function renderTabButtons() {
      tabsBar.textContent = '';
      tabs.forEach(([id, label]) => {
        const b = el('button', 'filter-chip' + (activeTab === id ? ' active' : ''), label);
        b.type = 'button';
        b.onclick = () => {
          activeTab = id;
          renderTabButtons();
          renderActiveTab();
        };
        tabsBar.appendChild(b);
      });
    }

    function renderActiveTab() {
      stage.textContent = '';
      if (activeTab === 'regex') renderDevRegex(stage);
      else if (activeTab === 'jwt') renderDevJWT(stage);
      else if (activeTab === 'base64') renderDevBase64(stage, o.payload);
      else if (activeTab === 'uuid') renderDevUUID(stage);
      else if (activeTab === 'cron') renderDevCron(stage);
      else renderDevColorFavicon(stage, root, ctx);
    }

    renderTabButtons();
    renderActiveTab();
  }

  function renderDevRegex(stage) {
    const row = el('div', 'v-toolbar');
    const patIn = el('input', 'aero-input sm');
    patIn.placeholder = 'Expresión regular (ej. \\b[A-Z0-9._%+-]+@[A-Z0-9.-]+\\b)';
    patIn.style.flex = '1';
    patIn.value = '\\b\\d{4}-\\d{2}-\\d{2}\\b';
    const flagsIn = el('input', 'aero-input sm');
    flagsIn.value = 'gi';
    flagsIn.style.width = '74px';
    row.append(patIn, flagsIn);

    const textIn = el('textarea', 'aero-input sm');
    textIn.rows = 4;
    textIn.style.width = '100%';
    textIn.value = 'Fechas: 2026-03-14 y 2026-12-19 en el registro local.';

    const summary = el('div', 'muted-note');
    summary.style.margin = '8px 0';
    const preview = el('pre', 'v-subpanel');
    preview.style.whiteSpace = 'pre-wrap';
    preview.style.wordBreak = 'break-word';

    stage.append(row, textIn, summary, preview);

    function update() {
      const res = runRegexTest(patIn.value, flagsIn.value, textIn.value);
      preview.textContent = '';
      if (!res.ok) {
        summary.textContent = '⚠ Error de regex: ' + res.error;
        summary.style.color = '#b91c1c';
        return;
      }
      summary.textContent = 'Coincidencias: ' + res.count + (res.truncated ? ' (mostrando primeras 2000)' : '');
      summary.style.color = '#173b59';

      // Resaltado seguro con DOM puro (<mark> creado con textContent, cero innerHTML).
      const txt = textIn.value;
      let cursor = 0;
      res.matches.forEach((m) => {
        if (m.index > cursor) {
          preview.appendChild(document.createTextNode(txt.slice(cursor, m.index)));
        }
        const mark = el('mark', '', m.match || '∅');
        mark.style.background = '#ffe58f';
        mark.style.borderRadius = '3px';
        mark.style.padding = '0 2px';
        preview.appendChild(mark);
        cursor = Math.max(cursor, m.end);
      });
      if (cursor < txt.length) {
        preview.appendChild(document.createTextNode(txt.slice(cursor)));
      }
    }
    patIn.oninput = update;
    flagsIn.oninput = update;
    textIn.oninput = update;
    update();
  }

  function renderDevJWT(stage) {
    stage.appendChild(makeInfoNote('JWT Offline:', 'Decodifica header y payload localmente sin enviar el token por red. No verifica firmas remotas.'));
    const ta = el('textarea', 'aero-input sm');
    ta.rows = 3;
    ta.style.width = '100%';
    ta.placeholder = 'eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...';
    const out = el('pre', 'v-subpanel');
    out.style.whiteSpace = 'pre-wrap';
    stage.append(ta, out);

    ta.oninput = () => {
      if (!ta.value.trim()) { out.textContent = ''; return; }
      try {
        const res = decodeJWT(ta.value);
        out.textContent = JSON.stringify(res, null, 2);
      } catch (err) {
        out.textContent = '⚠ ' + err.message;
      }
    };
  }

  function renderDevBase64(stage, initialPayload) {
    const plainIn = el('textarea', 'aero-input sm');
    plainIn.rows = 3;
    plainIn.style.width = '100%';
    plainIn.placeholder = 'Texto UTF-8…';
    const b64In = el('textarea', 'aero-input sm');
    b64In.rows = 3;
    b64In.style.width = '100%';
    b64In.placeholder = 'Base64…';

    const bar = el('div', 'v-toolbar');
    const btnEnc = el('button', 'btn small', 'Texto → Base64');
    btnEnc.type = 'button';
    const btnDec = el('button', 'btn small', 'Base64 → Texto');
    btnDec.type = 'button';
    const fileIn = el('input');
    fileIn.type = 'file';
    bar.append(btnEnc, btnDec, fileIn);
    stage.append(plainIn, bar, b64In);

    btnEnc.onclick = () => { b64In.value = encodeBase64UTF8(plainIn.value); };
    btnDec.onclick = () => {
      try { plainIn.value = decodeBase64UTF8(b64In.value); } catch (e) { showToast(e.message); }
    };
    fileIn.onchange = async () => {
      const f = fileIn.files && fileIn.files[0];
      if (!f) return;
      const bytes = new Uint8Array(await f.arrayBuffer());
      b64In.value = 'data:' + (f.type || 'application/octet-stream') + ';base64,' + bytesToBase64(bytes);
    };

    if (initialPayload) {
      SuisoSendTo.ensureBytes(initialPayload)
        .then((bytes) => {
          b64In.value = bytesToBase64(bytes);
        })
        .catch(() => {});
    }
  }

  function renderDevUUID(stage) {
    const bar = el('div', 'v-toolbar');
    const out = el('pre', 'v-subpanel');
    const gen = (n) => {
      const arr = [];
      for (let i = 0; i < n; i++) arr.push(generateUUIDv4());
      out.textContent = arr.join('\n');
    };
    [1, 5, 10].forEach((n) => {
      const b = el('button', 'btn small', 'Generar ' + n + ' UUID v4');
      b.type = 'button';
      b.onclick = () => gen(n);
      bar.appendChild(b);
    });
    const btnCopy = el('button', 'pill-btn blue sm', 'Copiar');
    btnCopy.type = 'button';
    btnCopy.onclick = () => {
      if (navigator.clipboard && out.textContent) {
        navigator.clipboard.writeText(out.textContent).then(() => showToast('UUID copiado.'));
      }
    };
    bar.appendChild(btnCopy);
    stage.append(bar, out);
    gen(1);
  }

  function renderDevCron(stage) {
    const inp = el('input', 'aero-input sm');
    inp.value = '0 9 * * 1-5';
    inp.style.width = '100%';
    const desc = el('div', 'info-note');
    const nextList = el('pre', 'v-subpanel');
    stage.append(makeLabeledInput('Expresión Cron (5 campos o @daily/@hourly)', inp), desc, nextList);

    function update() {
      const res = humanizeCron(inp.value);
      desc.textContent = '';
      if (!res.valid) {
        desc.append(el('b', '', '⚠ Inválida: '), el('span', '', res.error));
        nextList.textContent = '';
        return;
      }
      desc.append(el('b', '', 'Resumen: '), el('span', '', res.description + ' (' + res.normalized + ')'));
      const dates = nextCronDates(inp.value, 5);
      nextList.textContent = 'Próximas ejecuciones (UTC):\n' + dates.map((d) => '• ' + d.toISOString()).join('\n');
    }
    inp.oninput = update;
    update();
  }

  function renderDevColorFavicon(stage, root, ctx) {
    const bar = el('div', 'v-toolbar');
    const fgIn = el('input', 'aero-input sm');
    fgIn.type = 'color'; fgIn.value = '#ffffff';
    const bgIn = el('input', 'aero-input sm');
    bgIn.type = 'color'; bgIn.value = '#1679ca';
    const sizeSel = el('select', 'aero-select sm');
    [16, 32, 48, 64].forEach((sz) => {
      const opt = el('option', '', sz + '×' + sz + ' px');
      opt.value = String(sz);
      if (sz === 32) opt.selected = true;
      sizeSel.appendChild(opt);
    });
    const btnFav = el('button', 'pill-btn green sm', '🖼 Generar favicon.png');
    btnFav.type = 'button';
    bar.append(
      makeLabeledInput('Texto / Símbolo', fgIn),
      makeLabeledInput('Fondo', bgIn),
      makeLabeledInput('Tamaño Favicon', sizeSel),
      btnFav
    );

    const wcagBox = el('div', 'v-subpanel');
    const swatchesRow = el('div', 'v-toolbar');
    swatchesRow.style.marginTop = '8px';
    const favPreview = el('img');
    favPreview.alt = 'Vista previa favicon PNG';
    favPreview.style.width = '48px';
    favPreview.style.height = '48px';
    favPreview.style.borderRadius = '8px';
    favPreview.style.border = '1px solid #b8d1e3';
    stage.append(bar, wcagBox, swatchesRow, favPreview);

    let favUrl = '';
    function update() {
      const ev = evaluateWCAG(fgIn.value, bgIn.value);
      wcagBox.textContent = '';
      const sample = el('div', '', 'Texto de muestra — Contraste ' + ev.ratioText + ' (' + ev.grade + ')');
      sample.style.background = ev.bg;
      sample.style.color = ev.fg;
      sample.style.padding = '10px 12px';
      sample.style.borderRadius = '8px';
      sample.style.fontWeight = '700';
      sample.style.marginBottom = '8px';

      const badges = el('div', 'v-toolbar');
      [
        ['AA Normal (≥4.5)', ev.aaNormal],
        ['AA Grande (≥3.0)', ev.aaLarge],
        ['AAA Normal (≥7.0)', ev.aaaNormal],
        ['AAA Grande (≥4.5)', ev.aaaLarge]
      ].forEach(([lbl, pass]) => {
        const chip = el('span', 'filter-chip', (pass ? '✓ ' : '✕ ') + lbl);
        chip.style.color = pass ? '#166534' : '#991b1b';
        badges.appendChild(chip);
      });
      wcagBox.append(sample, badges);

      const pal = generateColorPalette(bgIn.value);
      swatchesRow.textContent = '';
      pal.swatches.forEach((sw) => {
        const chip = el('button', 'btn small', sw.label + ' ' + sw.hex);
        chip.type = 'button';
        chip.style.background = sw.hex;
        chip.style.color = contrastRatio('#ffffff', sw.hex) >= 4.5 ? '#ffffff' : '#173b59';
        chip.onclick = () => { bgIn.value = sw.hex; update(); };
        swatchesRow.appendChild(chip);
      });

      const pngBytes = generateFaviconPNGBytes({ size: Number(sizeSel.value) || 32, bgHex: bgIn.value, fgHex: fgIn.value });
      if (favUrl) URL.revokeObjectURL(favUrl);
      favUrl = URL.createObjectURL(new Blob([pngBytes], { type: 'image/png' }));
      favPreview.src = favUrl;
    }

    fgIn.oninput = update;
    bgIn.oninput = update;
    sizeSel.onchange = update;
    btnFav.onclick = async () => {
      const sz = Number(sizeSel.value) || 32;
      const pngBytes = generateFaviconPNGBytes({ size: sz, bgHex: bgIn.value, fgHex: fgIn.value });
      const fname = 'favicon-' + sz + 'x' + sz + '.png';
      if (root) {
        const rel = joinRelPath(ctx.dir, fname);
        await ToolsAPI.saveBinaryCopy(root, rel, pngBytes, 'favicon PNG generado localmente');
        showToast('Favicon guardado en: ' + rel);
        if (ctx.refresh) ctx.refresh();
      } else {
        triggerDownloadBlob(new Blob([pngBytes], { type: 'image/png' }), fname);
      }
    };
    update();
  }

  // ==========================================================================
  // 17. REGISTRO DE DESTINOS INTEGRADOS EN window.SuisoSendTo
  // ==========================================================================

  function registerDefaultSendToTargets() {
    SuisoSendTo.registerTarget({
      id: 'encrypt',
      label: 'Cifrar (.suisoenc)',
      icon: '🔒',
      description: 'Cifrar copia con AES-256-GCM sin tocar el original',
      accepts: () => true,
      handler: (payload) => openEncryptor({ payload, root: payload.root })
    });
    SuisoSendTo.registerTarget({
      id: 'decrypt',
      label: 'Descifrar .suisoenc',
      icon: '🔓',
      description: 'Restaurar archivo cifrado con SUISOENC v1',
      accepts: (p) => String(p.name || p.relPath || '').toLowerCase().endsWith('.suisoenc') || !p.mime || p.mime === 'application/octet-stream',
      handler: (payload) => openEncryptor({ payload, root: payload.root })
    });
    SuisoSendTo.registerTarget({
      id: 'redactor',
      label: 'Tapar datos (Redactor)',
      icon: '🖍️',
      description: 'Ocultar datos sensibles y exportar PNG plano sin EXIF',
      accepts: (p) => String(p.mime || '').startsWith('image/') || /\.(png|jpe?g|webp|gif|bmp)$/i.test(String(p.name || p.relPath || '')),
      handler: (payload) => openRedactor({ payload, root: payload.root })
    });
    SuisoSendTo.registerTarget({
      id: 'subtitles',
      label: 'Editor de subtítulos',
      icon: '💬',
      description: 'Editar bloques y sincronizar tiempos .srt / .vtt',
      accepts: (p) => /\.(srt|vtt)$/i.test(String(p.name || p.relPath || '')) || String(p.mime || '').startsWith('text/'),
      handler: (payload) => openSubtitleEditor({ payload, root: payload.root })
    });
    SuisoSendTo.registerTarget({
      id: 'save-copy',
      label: 'Guardar copia en carpeta',
      icon: '💾',
      description: 'Guarda una copia nueva en la carpeta activa sin sobrescribir',
      accepts: () => true,
      handler: async (payload) => {
        const ctx = getActiveExplorerContext();
        const targetRoot = payload.root || ctx.root;
        const bytes = await SuisoSendTo.ensureBytes(payload);
        const safeName = sanitizeFilename(payload.name || 'copia.bin', 'copia.bin');
        const parts = splitStemExt(safeName, false, false);
        const stamp = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 14);
        const copyName = parts.stem + '-copia-' + stamp + parts.ext;
        if (!targetRoot) {
          triggerDownloadBlob(new Blob([bytes], { type: payload.mime || 'application/octet-stream' }), copyName);
          return { downloaded: copyName };
        }
        const rel = joinRelPath(ctx.dir, copyName);
        const res = await ToolsAPI.saveBinaryCopy(targetRoot, rel, bytes, 'copia desde Enviar a');
        showToast('Copia guardada: ' + rel);
        if (ctx.refresh) ctx.refresh();
        return res;
      }
    });
    SuisoSendTo.registerTarget({
      id: 'base64',
      label: 'Base64 (Dev Tools)',
      icon: '🧰',
      description: 'Convertir contenido a Base64 offline',
      accepts: () => true,
      handler: (payload) => openDevTools({ tab: 'base64', payload, root: payload.root })
    });
    SuisoSendTo.registerTarget({
      id: 'pdf',
      label: 'Herramientas PDF',
      icon: '📕',
      description: 'Reenviar al flujo PDF local',
      accepts: (p) => String(p.mime || '') === 'application/pdf' || /\.pdf$/i.test(String(p.name || p.relPath || '')) || String(p.mime || '').startsWith('image/'),
      handler: (payload) => {
        SuisoSendTo.emit('pdf-requested', payload);
        if (typeof global.dispatchEvent === 'function' && typeof CustomEvent === 'function') {
          global.dispatchEvent(new CustomEvent('suiso:send-to:pdf', { detail: payload }));
        }
        return { forwarded: 'pdf', name: payload.name || '' };
      }
    });
    SuisoSendTo.registerTarget({
      id: 'share',
      label: 'Compartir en Sala / QR',
      icon: '🔗',
      description: 'Abrir panel de Salas y QR para compartir con confirmación',
      accepts: () => true,
      handler: (payload) => {
        SuisoSendTo.emit('share-requested', payload);
        if (global.FischglasExplorer && typeof global.FischglasExplorer.setMode === 'function') {
          global.FischglasExplorer.setMode('share');
        }
        return { forwarded: 'share', name: payload.name || '' };
      }
    });
  }

  registerDefaultSendToTargets();

  // ==========================================================================
  // 18. LANZADORES DE ALTO NIVEL (Hub + Modales individuales)
  // ==========================================================================

  function openBatchRename(opts) {
    return openOverlayModal('Renombrado masivo', (body) => renderBatchRenamePanel(body, opts));
  }
  function openDuplicates(opts) {
    return openOverlayModal('Buscador de duplicados', (body) => renderDuplicatesPanel(body, opts));
  }
  function openEncryptor(opts) {
    return openOverlayModal('Cifrado AES-256-GCM (.suisoenc)', (body) => renderEncryptorPanel(body, opts));
  }
  function openRedactor(opts) {
    return openOverlayModal('Tapar datos sensibles (PNG sin EXIF)', (body) => renderRedactorPanel(body, opts));
  }
  function openSubtitleEditor(opts) {
    return openOverlayModal('Editor de subtítulos (.srt / .vtt)', (body) => renderSubtitlePanel(body, opts));
  }
  function openRecorder(opts) {
    return openOverlayModal('Grabador local (.webm)', (body) => renderRecorderPanel(body, opts));
  }
  function openTagsManager(opts) {
    return openOverlayModal('Etiquetas y Favoritos', (body) => { renderTagsBar(body, opts); });
  }
  function openDevTools(opts) {
    return openOverlayModal('Quick Dev Tools (100% offline)', (body) => renderDevToolsPanel(body, opts));
  }

  function openHub(opts) {
    const o = opts || {};
    const sections = [
      ['batch', '✏ Renombrado masivo', renderBatchRenamePanel],
      ['dups', '🔍 Duplicados', renderDuplicatesPanel],
      ['crypto', '🔒 Cifrado .suisoenc', renderEncryptorPanel],
      ['redact', '🖍️ Tapar datos', renderRedactorPanel],
      ['subs', '💬 Subtítulos', renderSubtitlePanel],
      ['rec', '🎙 Grabador', renderRecorderPanel],
      ['tags', '★ Etiquetas', renderTagsBar],
      ['dev', '🧰 Dev Tools', renderDevToolsPanel]
    ];
    let active = o.section || 'batch';
    let currentCleanup = null;

    return openOverlayModal('Utilidades locales Suiso', (body) => {
      const nav = el('div', 'filter-chips');
      const host = el('div');
      body.append(nav, host);

      function show(id) {
        if (typeof currentCleanup === 'function') {
          try { currentCleanup(); } catch (_e) {}
          currentCleanup = null;
        }
        active = id;
        nav.textContent = '';
        sections.forEach(([sid, lbl]) => {
          const b = el('button', 'filter-chip' + (sid === active ? ' active' : ''), lbl);
          b.type = 'button';
          b.onclick = () => show(sid);
          nav.appendChild(b);
        });
        const found = sections.find((s) => s[0] === active) || sections[0];
        const maybeCleanup = found[2](host, o);
        if (typeof maybeCleanup === 'function') currentCleanup = maybeCleanup;
      }

      show(active);
      return () => {
        if (typeof currentCleanup === 'function') currentCleanup();
      };
    });
  }

  const SuisoToolsSuite = {
    version: 1,
    constants: {
      SUISOENC_MAGIC,
      SUISOENC_SALT_LEN,
      SUISOENC_IV_LEN,
      SUISOENC_HEADER_LEN,
      SUISOENC_PBKDF2_ITERATIONS
    },
    api: ToolsAPI,
    sendTo: SuisoSendTo,
    // Lanzadores UI
    openHub,
    openBatchRename,
    openDuplicates,
    openEncryptor,
    openRedactor,
    openSubtitleEditor,
    openRecorder,
    openTagsManager,
    openDevTools,
    // Renderizadores embebibles
    renderBatchRenamePanel,
    renderDuplicatesPanel,
    renderEncryptorPanel,
    renderRedactorPanel,
    renderSubtitlePanel,
    renderRecorderPanel,
    renderTagsBar,
    renderDevToolsPanel,
    detectRecorderSupport,
    // Lógica pura exportada
    computeBatchRenamePreview,
    applyBatchRenameRule,
    transformCase,
    validateBatchFileName,
    encryptBytes,
    decryptBytes,
    parseSuisoEncHeader,
    buildEncryptedCopyName,
    buildDecryptedCopyName,
    parseTimestampMs,
    formatTimestampMs,
    parseSubtitles,
    shiftSubtitles,
    validateSubtitles,
    serializeSubtitles,
    runRegexTest,
    decodeJWT,
    bytesToBase64,
    base64ToBytes,
    encodeBase64UTF8,
    decodeBase64UTF8,
    generateUUIDv4,
    humanizeCron,
    nextCronDates,
    parseHexColor,
    relativeLuminance,
    contrastRatio,
    evaluateWCAG,
    generateColorPalette,
    generateFaviconPNGBytes,
    sanitizeFilename,
    fmtSize
  };

  if (global) {
    global.SuisoSendTo = SuisoSendTo;
    global.SuisoToolsSuite = SuisoToolsSuite;
  }
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = {
      SuisoToolsSuite,
      SuisoSendTo
    };
  }
})(typeof window !== 'undefined' ? window : globalThis);
