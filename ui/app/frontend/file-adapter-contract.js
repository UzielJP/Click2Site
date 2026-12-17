/* Contrato único FileAdapter (Paso 4) — sin rutas absolutas de PC en la interfaz.
 * Diseñado para ejecutarse igual sobre el adaptador HTTP de PC (y de Android si
 * Paso 6 confirma motor Go en 127.0.0.1) y sobre el adaptador en memoria en tests.
 *
 * Métodos del contrato:
 * - list(opts)                -> { entries, total, hasMore }
 * - read(relPath)             -> { entry, text }
 * - write(relPath, text, opts)-> { entry, backupVersionId, conflict }
 * - rename(srcRel, newName)   -> { ok: true }
 * - trash(relPath)            -> { id, originalRelPath }
 * - listTrash()               -> { items }
 * - restoreTrash(id)          -> { id, originalRelPath }
 * - search(opts)              -> { entries, total, hasMore }
 * - openStandalone(resource)  -> { sessionId, entry, readOnly: true, rootLocked: true, text }
 */
(function (root, factory) {
  const core = (typeof module === 'object' && module.exports)
    ? require('./explorer-core.js')
    : (root && root.FischglasCore);
  const api = factory(core);
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
  if (root) {
    root.FischglasFileAdapterContract = api;
  }
})(typeof globalThis !== 'undefined' ? globalThis : (typeof window !== 'undefined' ? window : this), function (core) {
  'use strict';

  function normRel(p) {
    if (core && typeof core.normalizeRelPath === 'function') {
      return core.normalizeRelPath(p);
    }
    const s = String(p || '').trim();
    if (!s || s === '.') return '';
    if (s.includes('\0') || s.startsWith('/') || s.startsWith('\\') || /^[a-zA-Z]:/.test(s)) {
      throw new Error('ruta fuera de la carpeta abierta');
    }
    const parts = s.replace(/\\/g, '/').split('/').filter((x) => x && x !== '.');
    if (parts.some((x) => x === '..')) throw new Error('ruta fuera de la carpeta abierta');
    return parts.join('/');
  }

  function qs(params) {
    const sp = new URLSearchParams();
    Object.keys(params || {}).forEach((k) => {
      const v = params[k];
      if (v !== undefined && v !== null && v !== '') sp.set(k, String(v));
    });
    return sp.toString();
  }

  function makeEntry(relPath, content, version) {
    const name = relPath.split('/').pop();
    const dot = name.lastIndexOf('.');
    const ext = dot >= 0 ? name.slice(dot).toLowerCase() : '';
    const viewerId = core ? core.classifyViewerExtension(name) : 'unsupported';
    const bufLen = typeof Buffer !== 'undefined' ? Buffer.byteLength(content, 'utf8') : content.length;
    return {
      name,
      relPath,
      isDir: false,
      size: bufLen,
      ext,
      viewerId,
      viewable: viewerId !== 'unsupported',
      editable: ['text', 'markdown', 'json', 'csv'].includes(viewerId),
      version: String(version || 1)
    };
  }

  // Adaptador en memoria (para pruebas de contrato sin sistema de archivos ni red).
  function createMemoryFileAdapter(initialFiles) {
    const files = new Map(); // relPath -> { content, version }
    const trashBin = new Map(); // id -> { id, originalRelPath, content, version }
    const standalone = new Map(); // sessionId -> { entry, content }
    let seq = 1;

    Object.entries(initialFiles || {}).forEach(([k, v]) => {
      const rel = normRel(k);
      if (rel) files.set(rel, { content: String(v), version: seq++ });
    });

    return {
      kind: 'memory',

      async list(opts) {
        const o = opts || {};
        const dir = normRel(o.dir || '');
        const prefix = dir ? dir + '/' : '';
        const seenDirs = new Set();
        const all = [];
        for (const [rel, rec] of files.entries()) {
          if (prefix && !rel.startsWith(prefix)) continue;
          const rest = prefix ? rel.slice(prefix.length) : rel;
          const slash = rest.indexOf('/');
          if (slash >= 0) {
            const sub = rest.slice(0, slash);
            const subRel = prefix + sub;
            if (!seenDirs.has(subRel)) {
              seenDirs.add(subRel);
              all.push({ name: sub, relPath: subRel, isDir: true, size: 0, ext: '', viewerId: 'folder', viewable: true });
            }
          } else {
            all.push(makeEntry(rel, rec.content, rec.version));
          }
        }
        all.sort((a, b) => (a.isDir !== b.isDir ? (a.isDir ? -1 : 1) : a.name.localeCompare(b.name)));
        const offset = Math.max(0, Number(o.offset) || 0);
        const limit = Math.max(1, Number(o.limit) || 200);
        const slice = all.slice(offset, offset + limit);
        return { entries: slice, total: all.length, hasMore: offset + slice.length < all.length };
      },

      async read(relPath) {
        const rel = normRel(relPath);
        const rec = files.get(rel);
        if (!rec) {
          const err = new Error('archivo no encontrado');
          err.status = 404;
          throw err;
        }
        return { entry: makeEntry(rel, rec.content, rec.version), text: rec.content };
      },

      async write(relPath, content, opts) {
        const o = opts || {};
        const rel = normRel(relPath);
        if (!rel) throw new Error('ruta vacía');
        const prev = files.get(rel);
        if (prev && o.expectedVersion && String(prev.version) !== String(o.expectedVersion)) {
          if (o.keepConflictCopy) {
            const copyRel = rel + '.conflicto-' + (seq++);
            const v = seq++;
            files.set(copyRel, { content: String(content), version: v });
            return { entry: makeEntry(copyRel, String(content), v), conflict: true, conflictCopyPath: copyRel };
          }
          const err = new Error('conflicto de versión');
          err.status = 409;
          throw err;
        }
        const backupVersionId = prev ? 'v-' + prev.version : '';
        const nextVer = seq++;
        files.set(rel, { content: String(content), version: nextVer });
        return { entry: makeEntry(rel, String(content), nextVer), backupVersionId, conflict: false };
      },

      async rename(srcRel, newName) {
        const src = normRel(srcRel);
        const name = String(newName || '').trim();
        if (!name || name.includes('/') || name.includes('\\') || name === '..') {
          throw new Error('nombre inválido');
        }
        const rec = files.get(src);
        if (!rec) {
          const err = new Error('archivo no encontrado');
          err.status = 404;
          throw err;
        }
        const slash = src.lastIndexOf('/');
        const dst = slash >= 0 ? src.slice(0, slash + 1) + name : name;
        if (files.has(dst)) {
          const err = new Error('conflicto en destino');
          err.status = 409;
          throw err;
        }
        files.delete(src);
        files.set(dst, rec);
        return { ok: true, relPath: dst };
      },

      async trash(relPath) {
        const rel = normRel(relPath);
        const rec = files.get(rel);
        if (!rec) {
          const err = new Error('archivo no encontrado');
          err.status = 404;
          throw err;
        }
        const id = 'tr-' + (seq++);
        trashBin.set(id, { id, originalRelPath: rel, content: rec.content, version: rec.version });
        files.delete(rel);
        return { id, originalRelPath: rel };
      },

      async listTrash() {
        return { items: Array.from(trashBin.values()).map((it) => ({ id: it.id, originalRelPath: it.originalRelPath })) };
      },

      async restoreTrash(id) {
        const item = trashBin.get(id);
        if (!item) {
          const err = new Error('elemento no encontrado en papelera');
          err.status = 404;
          throw err;
        }
        if (files.has(item.originalRelPath)) {
          const err = new Error('conflicto al restaurar');
          err.status = 409;
          throw err;
        }
        files.set(item.originalRelPath, { content: item.content, version: item.version });
        trashBin.delete(id);
        return { id: item.id, originalRelPath: item.originalRelPath };
      },

      async search(opts) {
        const o = opts || {};
        const q = String(o.query || '').toLowerCase();
        const ext = String(o.ext || '').toLowerCase();
        const wantExt = ext ? (ext.startsWith('.') ? ext : '.' + ext) : '';
        const matches = [];
        for (const [rel, rec] of files.entries()) {
          const entry = makeEntry(rel, rec.content, rec.version);
          if (wantExt && entry.ext !== wantExt) continue;
          if (q && !rel.toLowerCase().includes(q)) continue;
          matches.push(entry);
        }
        matches.sort((a, b) => a.relPath.localeCompare(b.relPath));
        return { entries: matches, total: matches.length, hasMore: false };
      },

      // Abrir recurso suelto (Abrir con / content://) en modo solo lectura sin exponer el resto del disco.
      async openStandalone(resourceRef) {
        if (!resourceRef || !resourceRef.name) {
          throw new Error('recurso suelto inválido');
        }
        const safeName = normRel(resourceRef.name).split('/').pop();
        const content = String(resourceRef.content || '');
        const sessionId = 'solo-' + (seq++);
        const entry = makeEntry(safeName, content, 1);
        standalone.set(sessionId, { entry, content });
        return { sessionId, entry, readOnly: true, rootLocked: true, text: content };
      }
    };
  }

  // Adaptador HTTP único (PC y Android Plan A) contra el servidor local en 127.0.0.1 con token.
  // La interfaz pública NO expone rutas absolutas de PC: el identificador de raíz (rootId)
  // queda encapsulado en la instancia del adaptador.
  function createHTTPFileAdapter(config) {
    const cfg = config || {};
    const baseURL = String(cfg.baseURL || '').replace(/\/+$/, '');
    const token = String(cfg.token || '');
    const rootId = String(cfg.rootId || '');
    const fetchFn = cfg.fetchImpl || (typeof fetch === 'function' ? fetch : null);
    if (!fetchFn) throw new Error('fetch no disponible');

    async function call(pathAndQuery, opts) {
      const o = Object.assign({ headers: {} }, opts || {});
      o.headers = Object.assign({ 'X-UI-Token': token }, o.headers || {});
      if (o.body && typeof o.body === 'object') {
        o.headers['Content-Type'] = 'application/json';
        o.body = JSON.stringify(o.body);
      }
      const res = await fetchFn(baseURL + pathAndQuery, o);
      const ct = (res.headers && res.headers.get('content-type')) || '';
      const payload = ct.includes('application/json') ? await res.json().catch(() => ({})) : await res.text();
      if (!res.ok) {
        const err = new Error((payload && payload.error) || (typeof payload === 'string' && payload) || ('HTTP ' + res.status));
        err.status = res.status;
        err.payload = payload;
        throw err;
      }
      return payload;
    }

    return {
      kind: 'http',

      list(opts) {
        const o = opts || {};
        const dir = normRel(o.dir || '');
        return call('/api/explorer/list?' + qs({
          root: rootId,
          dir,
          sort: o.sortBy || 'name',
          desc: o.desc ? '1' : '',
          offset: o.offset || 0,
          limit: o.limit || 200
        }));
      },

      async read(relPath) {
        const rel = normRel(relPath);
        const entry = await call('/api/explorer/stat?' + qs({ root: rootId, path: rel }));
        const res = await fetchFn(baseURL + '/explorer-file?' + qs({ root: rootId, path: rel, t: token }));
        if (!res.ok) {
          const err = new Error('error leyendo archivo');
          err.status = res.status;
          throw err;
        }
        const text = await res.text();
        return { entry, text };
      },

      write(relPath, content, opts) {
        const o = opts || {};
        const rel = normRel(relPath);
        return call('/api/explorer/save', {
          method: 'POST',
          body: {
            root: rootId,
            relPath: rel,
            content: String(content),
            expectedVersion: o.expectedVersion || '',
            keepConflictCopy: !!o.keepConflictCopy,
            note: o.note || 'edición'
          }
        });
      },

      rename(srcRel, newName) {
        const src = normRel(srcRel);
        return call('/api/explorer/rename', {
          method: 'POST',
          body: { root: rootId, src, newName: String(newName || '').trim() }
        });
      },

      trash(relPath) {
        const rel = normRel(relPath);
        return call('/api/explorer/trash', {
          method: 'POST',
          body: { root: rootId, relPath: rel }
        });
      },

      listTrash() {
        return call('/api/explorer/trash?' + qs({ root: rootId }));
      },

      restoreTrash(id) {
        return call('/api/explorer/trash/restore', {
          method: 'POST',
          body: { root: rootId, id }
        });
      },

      search(opts) {
        const o = opts || {};
        return call('/api/explorer/search?' + qs({
          root: rootId,
          q: o.query || '',
          ext: o.ext || '',
          category: o.category || '',
          offset: o.offset || 0,
          limit: o.limit || 200
        }));
      },

      openStandalone(resourceRef) {
        if (!resourceRef || (!resourceRef.uri && !resourceRef.name)) {
          return Promise.reject(new Error('recurso suelto inválido'));
        }
        return call('/api/explorer/standalone/open', {
          method: 'POST',
          body: {
            uri: resourceRef.uri || '',
            name: resourceRef.name || '',
            content: resourceRef.content || ''
          }
        });
      }
    };
  }

  return { createMemoryFileAdapter, createHTTPFileAdapter };
});
