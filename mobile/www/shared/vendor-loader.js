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

  async function loadPDFLib() {
    if (!global.PDFLib) {
      await loadScriptOnce('pdf-lib.min.js');
    }
    if (!global.PDFLib || !global.PDFLib.PDFDocument) {
      throw new Error('pdf-lib no se inicializó correctamente.');
    }
    return global.PDFLib;
  }

  async function loadJSZip() {
    if (!global.JSZip) {
      await loadScriptOnce('jszip.min.js');
    }
    if (!global.JSZip) {
      throw new Error('JSZip no se inicializó correctamente.');
    }
    return global.JSZip;
  }

  async function loadDocxPreview() {
    await loadJSZip();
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

  async function loadPptxViewJS() {
    await loadJSZip();
    if (!global.Chart) {
      await loadScriptOnce('chart.umd.min.js');
    }
    if (!global.PptxViewJS) {
      await loadScriptOnce('PptxViewJS.min.js');
    }
    if (!global.PptxViewJS || typeof global.PptxViewJS.PPTXViewer !== 'function') {
      throw new Error('PptxViewJS no se inicializó correctamente.');
    }
    return global.PptxViewJS;
  }

  async function loadEpubJS() {
    await loadJSZip();
    if (typeof global.ePub !== 'function') {
      await loadScriptOnce('epub.min.js');
    }
    if (typeof global.ePub !== 'function') {
      throw new Error('epub.js no se inicializó correctamente.');
    }
    return global.ePub;
  }

  let archivePromise = null;
  async function loadLibArchive() {
    if (archivePromise) return archivePromise;
    archivePromise = (async () => {
      const modUrl = vendorBase() + 'libarchive.js';
      const mod = await import(modUrl);
      if (!mod || !mod.Archive) {
        throw new Error('libarchive.js no expuso Archive.');
      }
      mod.Archive.init({ workerUrl: vendorBase() + 'worker-bundle.js' });
      return mod;
    })().catch((err) => {
      archivePromise = null;
      throw err;
    });
    return archivePromise;
  }

  let threePromise = null;
  async function loadThreeJS() {
    if (threePromise) return threePromise;
    threePromise = (async () => {
      if (!global.THREE) {
        await loadScriptOnce('three.min.js');
      }
      if (!global.THREE) {
        throw new Error('Three.js no se inicializó correctamente.');
      }
      await Promise.all([
        global.THREE.OrbitControls ? Promise.resolve() : loadScriptOnce('three-orbit-controls.js'),
        global.THREE.GLTFLoader ? Promise.resolve() : loadScriptOnce('three-gltf-loader.js'),
        global.THREE.STLLoader ? Promise.resolve() : loadScriptOnce('three-stl-loader.js'),
        global.THREE.OBJLoader ? Promise.resolve() : loadScriptOnce('three-obj-loader.js')
      ]);
      return global.THREE;
    })().catch((err) => {
      threePromise = null;
      throw err;
    });
    return threePromise;
  }

  async function loadHeic2Any() {
    if (typeof global.heic2any !== 'function') {
      await loadScriptOnce('heic2any.min.js');
    }
    if (typeof global.heic2any !== 'function') {
      throw new Error('heic2any no se inicializó correctamente.');
    }
    return global.heic2any;
  }

  async function loadUTIF() {
    if (!global.pako) {
      await loadScriptOnce('pako_inflate.min.js');
    }
    if (!global.UTIF) {
      await loadScriptOnce('utif.js');
    }
    if (!global.UTIF || typeof global.UTIF.decode !== 'function') {
      throw new Error('UTIF no se inicializó correctamente.');
    }
    return global.UTIF;
  }

  async function loadAgPsd() {
    if (!global.agPsd) {
      await loadScriptOnce('ag-psd.bundle.js');
    }
    if (!global.agPsd || typeof global.agPsd.readPsd !== 'function') {
      throw new Error('ag-psd no se inicializó correctamente.');
    }
    return global.agPsd;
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
    loadPDFLib,
    loadJSZip,
    loadDocxPreview,
    loadSheetJS,
    loadPptxViewJS,
    loadEpubJS,
    loadLibArchive,
    loadThreeJS,
    loadHeic2Any,
    loadUTIF,
    loadAgPsd,
    loadSQLJS
  };
})(window);
