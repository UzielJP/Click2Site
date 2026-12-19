'use strict';
(function () {
  var statusEl = document.getElementById('status');
  var canvas = document.getElementById('qtcanvas');
  var baseURL = new URL('./', location.href).href;
  var thrPort = null;
  var engineReady = false;
  var pendingQueue = [];
  var seq = 0;

  function setStatus(text) {
    if (statusEl) statusEl.textContent = String(text || '');
    postToParent({ type: 'suiso-office-progress', status: String(text || '') });
  }

  function postToParent(msg, transfer) {
    if (!window.parent || window.parent === window) return;
    try {
      window.parent.postMessage(msg, location.origin, transfer || []);
    } catch (e) {
      // ignore detached parent
    }
  }

  if (!window.crossOriginIsolated || typeof SharedArrayBuffer !== 'function') {
    setStatus('Se requiere aislamiento COOP/COEP (SharedArrayBuffer) para ejecutar Office WASM.');
    postToParent({
      type: 'suiso-office-error',
      id: null,
      error: 'Cross-Origin Isolation (COOP/COEP) / SharedArrayBuffer no disponible en este contexto.'
    });
    return;
  }

  function safeExt(filename) {
    var name = String(filename || '');
    var dot = name.lastIndexOf('.');
    if (dot < 0) return '.odt';
    var ext = name.slice(dot).toLowerCase().replace(/[^a-z0-9.]/g, '');
    return ext.length >= 2 && ext.length <= 8 ? ext : '.odt';
  }

  function unlinkQuiet(p) {
    try {
      if (window.FS && typeof window.FS.unlink === 'function') {
        window.FS.unlink(p);
      }
    } catch (_) {}
  }

  function dispatchConvert(job) {
    if (!thrPort || !window.FS) {
      postToParent({ type: 'suiso-office-error', id: job.id, error: 'Motor LibreOffice WASM no inicializado.' });
      return;
    }
    try {
      seq += 1;
      var ext = safeExt(job.name);
      var from = '/tmp/suiso_in_' + seq + ext;
      var to = '/tmp/suiso_out_' + seq + '.pdf';
      var bytes = job.buffer instanceof Uint8Array ? job.buffer : new Uint8Array(job.buffer || new ArrayBuffer(0));
      window.FS.writeFile(from, bytes);
      setStatus('Convirtiendo ' + (job.name || 'documento') + ' a PDF offline…');
      thrPort.postMessage({
        cmd: 'convert',
        id: job.id,
        name: String(job.name || 'documento'),
        ext: ext,
        from: from,
        to: to
      });
    } catch (err) {
      postToParent({
        type: 'suiso-office-error',
        id: job.id,
        error: String(err && err.message ? err.message : err)
      });
    }
  }

  function drainQueue() {
    while (engineReady && pendingQueue.length > 0) {
      dispatchConvert(pendingQueue.shift());
    }
  }

  window.addEventListener('message', function (ev) {
    if (ev.origin !== location.origin) return;
    var data = ev.data;
    if (!data || typeof data !== 'object') return;
    if (data.type === 'suiso-office-convert') {
      var job = { id: data.id || ('job-' + (++seq)), name: data.name || 'documento', buffer: data.buffer };
      if (engineReady) {
        dispatchConvert(job);
      } else {
        pendingQueue.push(job);
      }
    } else if (data.type === 'suiso-office-shutdown') {
      if (thrPort) {
        try { thrPort.postMessage({ cmd: 'close' }); } catch (_) {}
      }
    }
  });

  window.Module = {
    canvas: canvas,
    uno_scripts: [
      new URL('zeta.js', baseURL).href,
      new URL('office_thread.js', baseURL).href
    ],
    locateFile: function (p, prefix) {
      return (prefix || baseURL) + p;
    },
    mainScriptUrlOrBlob: new URL('soffice.js', baseURL).href,
    setStatus: function (text) {
      if (text) setStatus(text);
    },
    printErr: function (text) {
      if (text && /abort|exception|out of memory/i.test(String(text))) {
        setStatus('Aviso LibreOffice WASM: ' + String(text));
      }
    }
  };

  setStatus('Cargando binario LibreOffice WebAssembly offline…');
  var script = document.createElement('script');
  script.src = new URL('soffice.js', baseURL).href;
  script.onerror = function () {
    setStatus('Error cargando soffice.js.');
    postToParent({ type: 'suiso-office-error', id: null, error: 'No se pudo cargar soffice.js.' });
  };
  script.onload = function () {
    if (!window.Module || !window.Module.uno_main) {
      postToParent({ type: 'suiso-office-error', id: null, error: 'Module.uno_main no disponible tras cargar soffice.js.' });
      return;
    }
    window.Module.uno_main.then(function (port) {
      thrPort = port;
      thrPort.onmessage = function (e) {
        var msg = e && e.data ? e.data : {};
        if (msg.cmd === 'ready') {
          engineReady = true;
          setStatus('LibreOffice WebAssembly listo (100 % offline).');
          postToParent({ type: 'suiso-office-ready' });
          drainQueue();
        } else if (msg.cmd === 'converted') {
          try {
            var outBytes = window.FS.readFile(msg.to);
            unlinkQuiet(msg.from);
            unlinkQuiet(msg.to);
            var copy = new Uint8Array(outBytes.byteLength);
            copy.set(outBytes);
            setStatus('Conversión completa: ' + msg.name);
            postToParent({
              type: 'suiso-office-result',
              id: msg.id,
              name: msg.name,
              pdfBuffer: copy.buffer
            }, [copy.buffer]);
          } catch (readErr) {
            unlinkQuiet(msg.from);
            unlinkQuiet(msg.to);
            postToParent({
              type: 'suiso-office-error',
              id: msg.id,
              error: 'Error leyendo PDF generado: ' + String(readErr && readErr.message ? readErr.message : readErr)
            });
          }
        } else if (msg.cmd === 'error') {
          if (msg.from) unlinkQuiet(msg.from);
          if (msg.to) unlinkQuiet(msg.to);
          postToParent({
            type: 'suiso-office-error',
            id: msg.id || null,
            error: String(msg.error || 'Error interno de LibreOffice WASM')
          });
        }
      };
    }).catch(function (err) {
      postToParent({
        type: 'suiso-office-error',
        id: null,
        error: 'Error iniciando uno_main: ' + String(err && err.message ? err.message : err)
      });
    });
  };
  document.body.appendChild(script);
})();
