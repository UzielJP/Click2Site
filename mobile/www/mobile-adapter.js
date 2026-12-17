/* Adaptador móvil de archivos para Android (Capacitor H6) e iPhone (Files H8-03).
 * Implementa el mismo contrato FileAdapter que PC (DesktopHTTPAdapter), con
 * respaldo automático a File System Access API / selector de carpeta en navegador.
 */
(function (global) {
  'use strict';

  const memoryFiles = new Map(); // respaldo para archivos elegidos por input/picker
  const navStack = [];

  function detectPlatform() {
    if (global.Capacitor && typeof global.Capacitor.getPlatform === 'function') {
      return global.Capacitor.getPlatform(); // 'android' | 'ios' | 'web'
    }
    return 'web';
  }

  function classifyExt(name) {
    const m = /\.[^/.]+$/.exec(name || '');
    const ext = m ? m[0].toLowerCase() : '';
    if (['.png', '.jpg', '.jpeg', '.webp', '.gif', '.bmp'].includes(ext)) return { ext, category: 'image', viewerId: 'image', viewable: true, editable: true };
    if (ext === '.pdf') return { ext, category: 'pdf', viewerId: 'pdf', viewable: true, editable: false };
    if (['.md', '.markdown'].includes(ext)) return { ext, category: 'markdown', viewerId: 'markdown', viewable: true, editable: true };
    if (ext === '.json') return { ext, category: 'data', viewerId: 'json', viewable: true, editable: true };
    if (['.csv', '.tsv'].includes(ext)) return { ext, category: 'data', viewerId: 'csv', viewable: true, editable: true };
    if (['.txt', '.log', '.js', '.go', '.py', '.css', '.xml', '.yml'].includes(ext)) return { ext, category: 'text', viewerId: 'text', viewable: true, editable: true };
    if (['.mp3', '.wav', '.ogg', '.m4a', '.flac'].includes(ext)) return { ext, category: 'audio', viewerId: 'audio', viewable: true, editable: false };
    if (['.mp4', '.webm', '.mov'].includes(ext)) return { ext, category: 'video', viewerId: 'video', viewable: true, editable: false };
    if (['.html', '.htm', '.svg'].includes(ext)) return { ext, category: 'web', viewerId: 'isolated-web', viewable: true, editable: false, isolated: true };
    return { ext, category: 'binary', viewerId: 'unsupported', viewable: false, editable: false };
  }

  function capPlugin(name) {
    return (global.Capacitor && global.Capacitor.Plugins && global.Capacitor.Plugins[name]) || null;
  }

  const MobileFileAdapter = {
    platform: detectPlatform(),

    // H6-02: explicar por qué se pide acceso antes de solicitar permisos nativos.
    async requestStorageAccess(explainFn) {
      const fs = capPlugin('Filesystem');
      if (!fs) return { granted: true, mode: 'browser-picker' };
      const ok = typeof explainFn === 'function'
        ? await explainFn('Click2Site necesita permiso de almacenamiento para mostrar y abrir tus archivos sin subirlos a internet.')
        : true;
      if (!ok) return { granted: false, reason: 'cancelado por el usuario' };
      const perm = await fs.requestPermissions();
      return { granted: perm.publicStorage === 'granted', raw: perm };
    },

    // Carga archivos desde <input type="file" webkitdirectory> (funciona en web, Android WebView e iOS).
    ingestFileList(fileList) {
      memoryFiles.clear();
      const arr = Array.from(fileList || []);
      arr.forEach((f) => {
        const rel = (f.webkitRelativePath || f.name).replace(/^\/+/, '');
        memoryFiles.set(rel, f);
      });
      return { count: memoryFiles.size };
    },

    async list(root, opts) {
      const o = opts || {};
      const dir = (o.dir || '').replace(/^\/+|\/+$/g, '');
      const fs = capPlugin('Filesystem');

      // Camino nativo Capacitor (Android Documents/ExternalStorage · iOS Documents sandbox)
      if (fs && root && !memoryFiles.size) {
        const directory = this.platform === 'ios' ? 'DOCUMENTS' : 'EXTERNAL_STORAGE';
        const fullPath = dir ? (root + '/' + dir) : root;
        const res = await fs.readdir({ path: fullPath, directory });
        const entries = (res.files || []).map((f) => {
          const relPath = dir ? (dir + '/' + f.name) : f.name;
          const isDir = f.type === 'directory';
          const cls = isDir ? { ext: '', category: 'dir', viewerId: 'folder', viewable: true, editable: false } : classifyExt(f.name);
          return Object.assign({
            name: f.name,
            relPath,
            isDir,
            size: f.size || 0,
            modTime: f.mtime ? new Date(f.mtime).toISOString() : ''
          }, cls);
        });
        return { rootName: root, relDir: dir, entries, total: entries.length, hasMore: false };
      }

      // Camino selector local / iOS DocumentPicker / pruebas en navegador
      const seenDirs = new Set();
      const entries = [];
      const prefix = dir ? dir + '/' : '';
      memoryFiles.forEach((file, rel) => {
        if (prefix && !rel.startsWith(prefix)) return;
        const rest = prefix ? rel.slice(prefix.length) : rel;
        const slash = rest.indexOf('/');
        if (slash >= 0) {
          const sub = rest.slice(0, slash);
          const subRel = prefix + sub;
          if (!seenDirs.has(subRel)) {
            seenDirs.add(subRel);
            entries.push({ name: sub, relPath: subRel, isDir: true, size: 0, category: 'dir', viewerId: 'folder', viewable: true });
          }
        } else {
          const cls = classifyExt(rest);
          entries.push(Object.assign({
            name: rest,
            relPath: rel,
            isDir: false,
            size: file.size || 0,
            modTime: file.lastModified ? new Date(file.lastModified).toISOString() : ''
          }, cls));
        }
      });
      entries.sort((a, b) => (a.isDir !== b.isDir ? (a.isDir ? -1 : 1) : a.name.localeCompare(b.name)));
      return { rootName: root || 'Carpeta local', relDir: dir, entries, total: entries.length, hasMore: false };
    },

    async search(root, opts) {
      const q = ((opts && opts.query) || '').toLowerCase();
      const ext = ((opts && opts.ext) || '').toLowerCase();
      const entries = [];
      memoryFiles.forEach((file, rel) => {
        const name = rel.split('/').pop();
        const cls = classifyExt(name);
        if (ext && cls.ext !== (ext.startsWith('.') ? ext : '.' + ext)) return;
        if (q && !rel.toLowerCase().includes(q)) return;
        entries.push(Object.assign({ name, relPath: rel, isDir: false, size: file.size || 0 }, cls));
      });
      return { entries, total: entries.length, hasMore: false };
    },

    fileURL(root, relPath) {
      const f = memoryFiles.get(relPath);
      if (f) return URL.createObjectURL(f);
      return '';
    },

    async readText(root, relPath) {
      const f = memoryFiles.get(relPath);
      if (f) return f.text();
      const fs = capPlugin('Filesystem');
      if (fs) {
        const directory = this.platform === 'ios' ? 'DOCUMENTS' : 'EXTERNAL_STORAGE';
        const res = await fs.readFile({ path: (root ? root + '/' : '') + relPath, directory, encoding: 'utf8' });
        return res.data || '';
      }
      throw new Error('Archivo no disponible localmente');
    },

    async saveText(root, relPath, content) {
      const fs = capPlugin('Filesystem');
      if (fs) {
        const directory = this.platform === 'ios' ? 'DOCUMENTS' : 'EXTERNAL_STORAGE';
        await fs.writeFile({ path: (root ? root + '/' : '') + relPath, directory, data: content, encoding: 'utf8' });
        return { entry: { relPath, size: content.length } };
      }
      const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
      memoryFiles.set(relPath, new File([blob], relPath.split('/').pop(), { lastModified: Date.now() }));
      return { entry: { relPath, size: content.length } };
    },

    // H6-05: vincular botón Atrás físico de Android a la pila de navegación.
    bindHardwareBack(onBack) {
      const app = capPlugin('App');
      if (app && typeof app.addListener === 'function') {
        app.addListener('backButton', ({ canGoBack }) => {
          if (typeof onBack === 'function' && onBack()) return;
          if (!canGoBack && typeof app.minimizeApp === 'function') app.minimizeApp();
        });
      }
    },

    // H6-03 / H6-04: escuchar archivos recibidos por "Abrir con" o "Compartir hacia la app".
    bindIncomingIntents(onIncomingFile) {
      const app = capPlugin('App');
      if (app && typeof app.addListener === 'function') {
        app.addListener('appUrlOpen', (ev) => {
          if (ev && ev.url && typeof onIncomingFile === 'function') onIncomingFile({ uri: ev.url, source: 'open-with' });
        });
      }
    },

    // H9-03: controles de notificación con pantalla apagada mediante MediaSession API.
    updateMediaSession(track, handlers) {
      if (!('mediaSession' in navigator) || !track) return;
      try {
        navigator.mediaSession.metadata = new MediaMetadata({ title: track.name, artist: 'Click2Site' });
        if (handlers && handlers.onPrev) navigator.mediaSession.setActionHandler('previoustrack', handlers.onPrev);
        if (handlers && handlers.onNext) navigator.mediaSession.setActionHandler('nexttrack', handlers.onNext);
      } catch {}
    },

    navStack
  };

  global.FischglasAdapter = MobileFileAdapter;
  global.MobileFileAdapter = MobileFileAdapter;
})(window);
