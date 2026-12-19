/* Capa de archivos unificada (FileAdapter — PC y Android sobre motor Go).
 * En PC habla con el proxy local de ui/app (/api/explorer/* y /api/share/* con X-UI-Token).
 * En Android habla con el mismo motor Go local en 127.0.0.1:<puerto> configurado vía
 * window.__FG_ENGINE__ ({ baseURL, token, apiPrefix, sharePrefix, tokenHeader, platform }).
 * Así PC y Android comparten el mismo adaptador HTTP y los mismos 21 visores sin duplicar SAF.
 */
(function (global) {
  'use strict';

  function engineCfg() {
    return global.__FG_ENGINE__ || null;
  }

  function getUIToken() {
    const cfg = engineCfg();
    return (cfg && cfg.token) || global.__P2S_UI_TOKEN__ || '';
  }

  function resolvePath(path) {
    const cfg = engineCfg();
    if (!cfg || !cfg.baseURL) return path;
    const base = String(cfg.baseURL).replace(/\/+$/, '');
    if (path.startsWith('/api/explorer/')) {
      return base + '/explorer/' + path.slice('/api/explorer/'.length);
    }
    if (path.startsWith('/api/share/')) {
      return base + '/share/' + path.slice('/api/share/'.length);
    }
    if (path.startsWith('/explorer-file?')) {
      return base + '/explorer/file?' + path.slice('/explorer-file?'.length);
    }
    if (path.startsWith('/explorer-cbz-page?')) {
      return base + '/explorer/ebook/cbz/page?' + path.slice('/explorer-cbz-page?'.length);
    }
    if (path.startsWith('/explorer-office-pdf?')) {
      return base + '/explorer/docs/office-pdf?' + path.slice('/explorer-office-pdf?'.length);
    }
    if (path.startsWith('/qr-image?')) {
      return base + '/qr?' + path.slice('/qr-image?'.length);
    }
    return base + path;
  }

  function refreshAndroidEngine(forceRestart) {
    const nb = global.FischglasNative;
    if (!nb) return false;
    try {
      const fn = forceRestart && typeof nb.ensureEngine === 'function'
        ? nb.ensureEngine.bind(nb)
        : (typeof nb.getEngineConfig === 'function' ? nb.getEngineConfig.bind(nb) : (typeof nb.ensureEngine === 'function' ? nb.ensureEngine.bind(nb) : null));
      if (!fn) return false;
      const raw = fn();
      if (!raw) return false;
      const parsed = JSON.parse(raw);
      if (parsed && parsed.baseURL && parsed.token) {
        global.__FG_ENGINE__ = Object.assign({}, global.__FG_ENGINE__ || {}, parsed);
        return true;
      }
    } catch (_) {}
    return false;
  }

  async function apiFetch(url, opts) {
    if (global.FischglasNative && (!engineCfg() || !engineCfg().baseURL)) {
      refreshAndroidEngine(true);
    }
    const baseOpts = opts || {};
    const canRetry = !baseOpts.method || baseOpts.method.toUpperCase() === 'GET' || baseOpts.method.toUpperCase() === 'HEAD';
    const maxAttempts = global.FischglasNative ? 3 : (canRetry ? 2 : 1);

    let res;
    for (let attempt = 0; attempt < maxAttempts; attempt++) {
      const cfg = engineCfg();
      const tokenHeader = (cfg && cfg.tokenHeader) || 'X-UI-Token';
      const o = Object.assign({ headers: {} }, baseOpts);
      o.headers = Object.assign({ [tokenHeader]: getUIToken() }, baseOpts.headers || {});
      if (o.body && typeof o.body === 'object' && !(o.body instanceof FormData) && !(o.body instanceof Blob)) {
        o.headers['Content-Type'] = 'application/json';
        o.body = JSON.stringify(o.body);
      }
      const target = resolvePath(url);
      try {
        res = await fetch(target, o);
      } catch (_netErr) {
        if (attempt + 1 < maxAttempts) {
          if (global.FischglasNative) {
            refreshAndroidEngine(true);
          }
          await new Promise((r) => setTimeout(r, 400));
          continue;
        }
        throw new Error('No pudimos conectar con el motor local en 127.0.0.1. Revisá que Suisō siga abierto.');
      }
      // Si el motor Go en Android se reinició con un token nuevo, refrescar y reintentar una vez.
      if (res.status === 401 && global.FischglasNative && attempt + 1 < maxAttempts) {
        if (refreshAndroidEngine(true)) {
          continue;
        }
      }
      break;
    }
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

  function qs(params) {
    const sp = new URLSearchParams();
    Object.keys(params || {}).forEach((k) => {
      const v = params[k];
      if (v !== undefined && v !== null && v !== '') sp.set(k, String(v));
    });
    return sp.toString();
  }

  const DesktopHTTPAdapter = {
    platform: 'desktop',

    pickFolder() {
      return apiFetch('/api/folder/pick', { method: 'POST', body: {} });
    },

    list(root, opts) {
      const o = opts || {};
      return apiFetch('/api/explorer/list?' + qs({
        root,
        dir: o.dir || '',
        sort: o.sortBy || 'name',
        desc: o.desc ? '1' : '',
        offset: o.offset || 0,
        limit: o.limit || 200
      }));
    },

    search(root, opts) {
      const o = opts || {};
      return apiFetch('/api/explorer/search?' + qs({
        root,
        q: o.query || '',
        ext: o.ext || '',
        category: o.category || '',
        dir: o.dir || '',
        sort: o.sortBy || 'name',
        desc: o.desc ? '1' : '',
        offset: o.offset || 0,
        limit: o.limit || 200
      }));
    },

    stat(root, relPath) {
      return apiFetch('/api/explorer/stat?' + qs({ root, path: relPath }));
    },

    fileURL(root, relPath, download, thumb) {
      const cfg = engineCfg();
      const params = {
        root,
        path: relPath,
        download: download ? '1' : '',
        thumb: thumb ? '1' : ''
      };
      if (cfg && cfg.baseURL) {
        // En Android, WebViewClient inyecta el token en cabecera sin exponerlo en la URL.
        return resolvePath('/explorer-file?' + qs(params));
      }
      params.t = getUIToken();
      return '/explorer-file?' + qs(params);
    },

    thumbURL(root, relPath) {
      return this.fileURL(root, relPath, false, true);
    },

    async readText(root, relPath) {
      const cfg = engineCfg();
      const headers = cfg && cfg.token ? { [cfg.tokenHeader || 'X-Click2Site-Token']: cfg.token } : undefined;
      const res = await fetch(this.fileURL(root, relPath, false), headers ? { headers } : undefined);
      if (!res.ok) throw new Error('No se pudo leer el archivo (HTTP ' + res.status + ')');
      return res.text();
    },

    saveText(root, relPath, content, opts) {
      const o = opts || {};
      return apiFetch('/api/explorer/save', {
        method: 'POST',
        body: {
          root,
          relPath,
          content,
          expectedVersion: o.expectedVersion || '',
          keepConflictCopy: !!o.keepConflictCopy,
          note: o.note || 'edición desde explorador'
        }
      });
    },

    saveBinary(root, relPath, dataBase64, opts) {
      const o = opts || {};
      return apiFetch('/api/explorer/save-binary', {
        method: 'POST',
        body: {
          root,
          relPath,
          dataBase64,
          expectedVersion: o.expectedVersion || '',
          note: o.note || 'guardado binario'
        }
      });
    },

    mkdir(root, relPath) {
      return apiFetch('/api/explorer/mkdir', { method: 'POST', body: { root, relPath } });
    },

    copy(root, src, dst, overwrite) {
      return apiFetch('/api/explorer/copy', { method: 'POST', body: { root, src, dst, overwrite: !!overwrite } });
    },

    move(root, src, dst, overwrite) {
      return apiFetch('/api/explorer/move', { method: 'POST', body: { root, src, dst, overwrite: !!overwrite } });
    },

    rename(root, src, newName, overwrite) {
      return apiFetch('/api/explorer/rename', { method: 'POST', body: { root, src, newName, overwrite: !!overwrite } });
    },

    trash(root, relPath) {
      return apiFetch('/api/explorer/trash', { method: 'POST', body: { root, relPath } });
    },

    listTrash(root) {
      return apiFetch('/api/explorer/trash?' + qs({ root }));
    },

    restoreTrash(root, id, overwrite) {
      return apiFetch('/api/explorer/trash/restore', { method: 'POST', body: { root, id, overwrite: !!overwrite } });
    },

    purgeTrash(root, id) {
      return apiFetch('/api/explorer/trash/purge', { method: 'POST', body: { root, id } });
    },

    history(root, relPath) {
      return apiFetch('/api/explorer/history?' + qs({ root, path: relPath || '' }));
    },

    restoreHistory(root, relPath, versionId) {
      return apiFetch('/api/explorer/history/restore', { method: 'POST', body: { root, relPath, versionId } });
    },

    archiveList(root, relPath) {
      return apiFetch('/api/explorer/archive/list?' + qs({ root, path: relPath }));
    },

    archiveExtract(root, zipPath, destDir, overwrite) {
      return apiFetch('/api/explorer/archive/extract', { method: 'POST', body: { root, zipPath, destDir, overwrite: !!overwrite } });
    },

    archiveCreate(root, paths, destZip, overwrite) {
      return apiFetch('/api/explorer/archive/create', { method: 'POST', body: { root, paths, destZip, overwrite: !!overwrite } });
    },

    readXLSX(root, relPath) {
      return apiFetch('/api/explorer/ooxml/xlsx?' + qs({ root, path: relPath }));
    },

    editXLSX(root, relPath, edits, expectedVersion) {
      return apiFetch('/api/explorer/ooxml/xlsx/edit', { method: 'POST', body: { root, relPath, edits, expectedVersion } });
    },

    readDOCX(root, relPath) {
      return apiFetch('/api/explorer/ooxml/docx?' + qs({ root, path: relPath }));
    },

    editDOCX(root, relPath, edits, expectedVersion) {
      return apiFetch('/api/explorer/ooxml/docx/edit', { method: 'POST', body: { root, relPath, edits, expectedVersion } });
    },

    readPPTX(root, relPath) {
      return apiFetch('/api/explorer/ooxml/pptx?' + qs({ root, path: relPath }));
    },

    editPPTX(root, relPath, edits, expectedVersion) {
      return apiFetch('/api/explorer/ooxml/pptx/edit', { method: 'POST', body: { root, relPath, edits, expectedVersion } });
    },

    hashFile(root, relPath) {
      return apiFetch('/api/explorer/tools/hash?' + qs({ root, path: relPath }));
    },

    splitFile(root, relPath, partSize, destDir) {
      return apiFetch('/api/explorer/tools/split', { method: 'POST', body: { root, relPath, partSize, destDir: destDir || '' } });
    },

    joinFiles(root, parts, destPath, expectedSha256, overwrite) {
      return apiFetch('/api/explorer/tools/join', { method: 'POST', body: { root, parts, destPath, expectedSha256: expectedSha256 || '', overwrite: !!overwrite } });
    },

    parseEML(root, relPath) {
      return apiFetch('/api/explorer/tools/eml?' + qs({ root, path: relPath }));
    },

    saveEMLAttachment(root, relPath, index, destDir) {
      return apiFetch('/api/explorer/tools/eml/save-attachment', { method: 'POST', body: { root, relPath, index, destDir: destDir || '' } });
    },

    imageMeta(root, relPath) {
      return apiFetch('/api/explorer/tools/image-meta?' + qs({ root, path: relPath }));
    },

    stripMeta(root, relPath, destPath) {
      return apiFetch('/api/explorer/tools/strip-meta', { method: 'POST', body: { root, relPath, destPath: destPath || '' } });
    },

    diffTexts(payload) {
      return apiFetch('/api/explorer/tools/diff', { method: 'POST', body: payload });
    },

    shareScan(root) {
      return apiFetch('/api/share/scan', { method: 'POST', body: { root } });
    },

    shareCreate(opts) {
      return apiFetch('/api/share/create', { method: 'POST', body: opts });
    },

    shareList() {
      return apiFetch('/api/share/list');
    },

    sharePresenter(payload) {
      return apiFetch('/api/share/presenter', { method: 'POST', body: payload });
    },

    shareKick(roomId, guestId) {
      return apiFetch('/api/share/kick', { method: 'POST', body: { roomId, guestId } });
    },

    shareClose(roomId) {
      return apiFetch('/api/share/close', { method: 'POST', body: { roomId } });
    },

    shareCloseAll() {
      return apiFetch('/api/share/close-all', { method: 'POST', body: {} });
    },

    shareTunnelStart(roomId, mode, confirmFlag) {
      return apiFetch('/api/share/tunnel/start', { method: 'POST', body: { roomId, mode: mode || 'quick', confirm: !!confirmFlag } });
    },

    shareTunnelStop(roomId) {
      return apiFetch('/api/share/tunnel/stop', { method: 'POST', body: { roomId } });
    },

    pdfInspect(root, relPath) {
      return apiFetch('/api/explorer/pdf/inspect?' + qs({ root, path: relPath }));
    },

    pdfRotate(root, relPath, degrees, pages, destPath) {
      return apiFetch('/api/explorer/pdf/rotate', { method: 'POST', body: { root, relPath, degrees, pages: pages || [], destPath: destPath || '' } });
    },

    pdfSplit(root, relPath, pages, destPath) {
      return apiFetch('/api/explorer/pdf/split', { method: 'POST', body: { root, relPath, pages, destPath: destPath || '' } });
    },

    pdfMerge(root, paths, destPath) {
      return apiFetch('/api/explorer/pdf/merge', { method: 'POST', body: { root, paths, destPath: destPath || '' } });
    },

    audioMeta(root, relPath) {
      return apiFetch('/api/explorer/audio/meta?' + qs({ root, path: relPath }));
    },

    readEPUB(root, relPath) {
      return apiFetch('/api/explorer/ebook/epub?' + qs({ root, path: relPath }));
    },

    readODT(root, relPath) {
      return apiFetch('/api/explorer/docs/odt?' + qs({ root, path: relPath }));
    },

    readODP(root, relPath) {
      return apiFetch('/api/explorer/docs/odp?' + qs({ root, path: relPath }));
    },

    readRTF(root, relPath) {
      return apiFetch('/api/explorer/docs/rtf?' + qs({ root, path: relPath }));
    },

    readLegacyDoc(root, relPath) {
      return apiFetch('/api/explorer/docs/legacy?' + qs({ root, path: relPath }));
    },

    officeCapabilities() {
      const cfg = engineCfg();
      if (cfg && cfg.platform === 'android') {
        return Promise.resolve({ available: false, platform: 'android', formats: [] });
      }
      if (!DesktopHTTPAdapter._officeCapsPromise) {
        DesktopHTTPAdapter._officeCapsPromise = apiFetch('/api/explorer/docs/office-capabilities').catch(() => ({
          available: false,
          formats: []
        }));
      }
      return DesktopHTTPAdapter._officeCapsPromise;
    },

    officePdfURL(root, relPath) {
      const cfg = engineCfg();
      if (cfg && cfg.baseURL) {
        return resolvePath('/explorer-office-pdf?' + qs({ root, path: relPath }));
      }
      return '/explorer-office-pdf?' + qs({ root, path: relPath, t: getUIToken() });
    },

    async fetchOfficePdfBuffer(root, relPath) {
      const cfg = engineCfg();
      const tokenHeader = (cfg && cfg.tokenHeader) || 'X-UI-Token';
      const target = resolvePath('/api/explorer/docs/office-pdf?' + qs({ root, path: relPath }));
      const res = await fetch(target, {
        headers: { [tokenHeader]: getUIToken() },
        cache: 'no-store'
      });
      if (!res.ok) {
        const ct = res.headers.get('content-type') || '';
        const payload = ct.includes('application/json') ? await res.json().catch(() => ({})) : {};
        const err = new Error((payload && payload.error) || ('HTTP ' + res.status));
        err.status = res.status;
        err.code = payload && payload.code;
        throw err;
      }
      return res.arrayBuffer();
    },

    listCBZ(root, relPath) {
      return apiFetch('/api/explorer/ebook/cbz?' + qs({ root, path: relPath }));
    },

    cbzPageURL(root, relPath, pageIdx) {
      const cfg = engineCfg();
      if (cfg && cfg.baseURL) {
        return resolvePath('/explorer-cbz-page?' + qs({ root, path: relPath, page: pageIdx }));
      }
      return '/explorer-cbz-page?' + qs({ root, path: relPath, page: pageIdx, t: getUIToken() });
    },

    builderList(root) {
      return apiFetch('/api/explorer/builder/list?' + qs({ root }));
    },

    builderSave(root, template, exportRelPath) {
      return apiFetch('/api/explorer/builder/save', { method: 'POST', body: { root, template, exportRelPath: exportRelPath || '' } });
    },

    builderExportHTML(root, template, destRelHtml) {
      return apiFetch('/api/explorer/builder/export-html', { method: 'POST', body: { root, template, destRelHtml: destRelHtml || '' } });
    },

    qrURL(text, format) {
      const cfg = engineCfg();
      if (cfg && cfg.baseURL) {
        return resolvePath('/qr-image?' + qs({ text, format: format || 'svg' }));
      }
      return '/qr-image?' + qs({ text, format: format || 'svg', t: getUIToken() });
    },

    packsList() {
      return apiFetch('/api/explorer/packs');
    },

    packFileURL(packId, relPath) {
      const cfg = engineCfg();
      if (cfg && cfg.baseURL) {
        return resolvePath('/api/explorer/packs/file?' + qs({ id: packId, path: relPath }));
      }
      return '/api/explorer/packs/file?' + qs({ id: packId, path: relPath });
    },

    openStandalone(resourceRef) {
      return apiFetch('/api/standalone/open', {
        method: 'POST',
        body: {
          path: (resourceRef && (resourceRef.path || resourceRef.uri)) || '',
          name: (resourceRef && resourceRef.name) || ''
        }
      });
    }
  };

  if (!global.FischglasAdapter) {
    global.FischglasAdapter = DesktopHTTPAdapter;
  }
  global.DesktopHTTPAdapter = DesktopHTTPAdapter;
})(window);
