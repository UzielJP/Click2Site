/* Cargador perezoso (lazy-loader) 100 % offline para librerías JS/WASM vendoreadas.
 * Cero CDN: solo carga cada librería desde /vendor/ (PC) o /shared/vendor/ (Android)
 * cuando el usuario abre un archivo del formato correspondiente.
 */
(function (global) {
  'use strict';

  const inflight = Object.create(null);

  function vendorBase() {
    if (typeof global.__FG_VENDOR_BASE__ === 'string' && global.__FG_VENDOR_BASE__) {
      return global.__FG_VENDOR_BASE__.replace(/\/+$/, '') + '/';
    }
    if (global.__FG_ENGINE__ && global.__FG_ENGINE__.platform === 'android') {
      return '/shared/vendor/';
    }
    return '/vendor/';
  }

  function loadScriptOnce(fileName) {
    const src = vendorBase() + fileName;
    if (inflight[src]) return inflight[src];
    inflight[src] = new Promise((resolve, reject) => {
      const s = document.createElement('script');
      s.src = src;
      s.async = true;
      s.onload = () => resolve();
      s.onerror = () => {
        delete inflight[src];
        reject(new Error('No se pudo cargar el módulo local ' + fileName));
      };
      document.head.appendChild(s);
    });
    return inflight[src];
  }

  async function loadPDFJS() {
    if (!global.pdfjsLib) {
      await loadScriptOnce('pdf.min.js');
    }
    const lib = global.pdfjsLib;
    if (!lib) throw new Error('PDF.js no se inicializó correctamente.');
    if (lib.GlobalWorkerOptions) {
      lib.GlobalWorkerOptions.workerSrc = vendorBase() + 'pdf.worker.min.js';
    }
    return lib;
  }

  async function loadDocxPreview() {
    if (!global.JSZip) {
      await loadScriptOnce('jszip.min.js');
    }
    if (!global.docx) {
      await loadScriptOnce('docx-preview.min.js');
    }
    if (!global.docx || typeof global.docx.renderAsync !== 'function') {
      throw new Error('docx-preview no se inicializó correctamente.');
    }
    return global.docx;
  }

  async function loadSheetJS() {
    if (!global.XLSX) {
      await loadScriptOnce('xlsx.full.min.js');
    }
    if (!global.XLSX || typeof global.XLSX.read !== 'function') {
      throw new Error('SheetJS no se inicializó correctamente.');
    }
    return global.XLSX;
  }

  let sqlPromise = null;
  async function loadSQLJS() {
    if (sqlPromise) return sqlPromise;
    sqlPromise = (async () => {
      if (typeof global.initSqlJs !== 'function') {
        await loadScriptOnce('sql-wasm.js');
      }
      if (typeof global.initSqlJs !== 'function') {
        throw new Error('sql.js no se inicializó correctamente.');
      }
      const wasmURL = vendorBase() + 'sql-wasm.wasm';
      return global.initSqlJs({ locateFile: () => wasmURL });
    })().catch((err) => {
      sqlPromise = null;
      throw err;
    });
    return sqlPromise;
  }

  global.SuisoVendor = {
    vendorBase,
    loadPDFJS,
    loadDocxPreview,
    loadSheetJS,
    loadSQLJS
  };
})(window);
