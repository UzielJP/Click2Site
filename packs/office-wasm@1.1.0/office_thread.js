'use strict';
(function () {
  var mod = globalThis.Module;
  if (!mod || !mod.zetajs) {
    throw new Error('zeta.js debe cargarse antes de office_thread.js');
  }

  function pickPdfFilter(ext) {
    switch (String(ext || '').toLowerCase()) {
      case '.ppt':
      case '.pptx':
      case '.pps':
      case '.ppsx':
      case '.odp':
      case '.otp':
        return 'impress_pdf_Export';
      case '.xls':
      case '.xlsx':
      case '.ods':
      case '.ots':
      case '.csv':
        return 'calc_pdf_Export';
      case '.pub':
      case '.odg':
      case '.otg':
      case '.vsd':
      case '.vsdx':
      case '.cdr':
        return 'draw_pdf_Export';
      default:
        return 'writer_pdf_Export';
    }
  }

  mod.zetajs.then(function (zetajs) {
    var css = zetajs.uno.com.sun.star;
    var context = zetajs.getUnoComponentContext();
    var desktop = css.frame.Desktop.create(context);
    var port = zetajs.mainPort;
    var xModel = null;

    function closeCurrent() {
      if (!xModel) return;
      try {
        var closable = xModel.queryInterface(zetajs.type.interface(css.util.XCloseable));
        if (closable) {
          closable.close(false);
        }
      } catch (_) {}
      xModel = null;
    }

    port.onmessage = function (e) {
      var msg = e && e.data ? e.data : {};
      if (msg.cmd === 'close') {
        closeCurrent();
        return;
      }
      if (msg.cmd !== 'convert') return;
      try {
        closeCurrent();
        var beanHidden = new css.beans.PropertyValue({ Name: 'Hidden', Value: true });
        var beanReadOnly = new css.beans.PropertyValue({ Name: 'ReadOnly', Value: true });
        var beanOverwrite = new css.beans.PropertyValue({ Name: 'Overwrite', Value: true });
        var filterName = pickPdfFilter(msg.ext);
        var beanFilter = new css.beans.PropertyValue({ Name: 'FilterName', Value: filterName });

        xModel = desktop.loadComponentFromURL('file://' + msg.from, '_blank', 0, [beanHidden, beanReadOnly]);
        if (!xModel) {
          throw new Error('LibreOffice no pudo abrir el formato ' + (msg.ext || '') + '.');
        }
        xModel.storeToURL('file://' + msg.to, [beanOverwrite, beanFilter]);
        closeCurrent();
        port.postMessage({
          cmd: 'converted',
          id: msg.id,
          name: msg.name,
          from: msg.from,
          to: msg.to
        });
      } catch (err) {
        closeCurrent();
        var detail = '';
        try {
          var exc = zetajs.catchUnoException(err);
          detail = exc && exc.Message ? String(exc.Message) : String(err);
        } catch (_) {
          detail = String(err && err.message ? err.message : err);
        }
        port.postMessage({
          cmd: 'error',
          id: msg.id,
          from: msg.from,
          to: msg.to,
          error: detail
        });
      }
    };

    port.postMessage({ cmd: 'ready' });
  });
})();
