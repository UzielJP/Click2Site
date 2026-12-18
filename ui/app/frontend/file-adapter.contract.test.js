'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const http = require('node:http');
const { createMemoryFileAdapter, createHTTPFileAdapter } = require('./file-adapter-contract.js');

// Servidor HTTP local simulado en 127.0.0.1 que implementa el mismo protocolo
// que el proxy de PC (/api/explorer/* + /explorer-file) respaldado por el adaptador en memoria.
async function startFakePCServer(initialFiles) {
  const token = 'test-ui-token-123';
  const mem = createMemoryFileAdapter(initialFiles);

  const server = http.createServer(async (req, res) => {
    const u = new URL(req.url, 'http://127.0.0.1');
    const hdrTok = req.headers['x-ui-token'] || u.searchParams.get('t') || '';
    if (hdrTok !== token) {
      res.writeHead(401, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ error: 'no autorizado' }));
      return;
    }
    const readJSON = () => new Promise((resolve) => {
      let body = '';
      req.on('data', (c) => { body += c; });
      req.on('end', () => {
        try { resolve(JSON.parse(body || '{}')); } catch { resolve({}); }
      });
    });
    const send = (status, obj) => {
      res.writeHead(status, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify(obj));
    };

    try {
      if (req.method === 'GET' && u.pathname === '/api/explorer/list') {
        const out = await mem.list({
          dir: u.searchParams.get('dir') || '',
          offset: Number(u.searchParams.get('offset') || 0),
          limit: Number(u.searchParams.get('limit') || 200)
        });
        return send(200, out);
      }
      if (req.method === 'GET' && u.pathname === '/api/explorer/stat') {
        const out = await mem.read(u.searchParams.get('path') || '');
        return send(200, out.entry);
      }
      if (req.method === 'GET' && u.pathname === '/explorer-file') {
        const out = await mem.read(u.searchParams.get('path') || '');
        res.writeHead(200, { 'Content-Type': 'text/plain; charset=utf-8' });
        res.end(out.text);
        return;
      }
      if (req.method === 'POST' && u.pathname === '/api/explorer/save') {
        const b = await readJSON();
        const out = await mem.write(b.relPath, b.content, {
          expectedVersion: b.expectedVersion,
          keepConflictCopy: b.keepConflictCopy
        });
        return send(200, out);
      }
      if (req.method === 'POST' && u.pathname === '/api/explorer/rename') {
        const b = await readJSON();
        return send(200, await mem.rename(b.src, b.newName));
      }
      if (req.method === 'POST' && u.pathname === '/api/explorer/trash') {
        const b = await readJSON();
        return send(200, await mem.trash(b.relPath));
      }
      if (req.method === 'GET' && u.pathname === '/api/explorer/trash') {
        return send(200, await mem.listTrash());
      }
      if (req.method === 'POST' && u.pathname === '/api/explorer/trash/restore') {
        const b = await readJSON();
        return send(200, await mem.restoreTrash(b.id));
      }
      if (req.method === 'GET' && u.pathname === '/api/explorer/search') {
        return send(200, await mem.search({
          query: u.searchParams.get('q') || '',
          ext: u.searchParams.get('ext') || ''
        }));
      }
      if (req.method === 'POST' && u.pathname === '/api/explorer/standalone/open') {
        const b = await readJSON();
        return send(200, await mem.openStandalone({ uri: b.uri, name: b.name, content: b.content }));
      }
      send(404, { error: 'no encontrado' });
    } catch (err) {
      send(err.status || 400, { error: err.message });
    }
  });

  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const port = server.address().port;
  return {
    adapter: createHTTPFileAdapter({ baseURL: `http://127.0.0.1:${port}`, token, rootId: 'vault-01' }),
    close: () => new Promise((resolve) => server.close(resolve))
  };
}

function runFileAdapterContractSuite(label, factory) {
  test(`FileAdapter contract [${label}]: list, read, write, rename, trash, search y openStandalone`, async () => {
    const { adapter, close } = await factory({
      'hola.txt': 'version 1',
      'docs/guia.md': '# Guía',
      'docs/manual.pdf': '%PDF-1.4'
    });
    try {
      // 1. list raíz y subcarpeta (sin rutas absolutas)
      const rootList = await adapter.list({ dir: '' });
      assert.equal(rootList.total, 2);
      assert.equal(rootList.entries[0].isDir, true);
      assert.equal(rootList.entries[0].name, 'docs');

      const subList = await adapter.list({ dir: 'docs' });
      assert.equal(subList.total, 2);

      // 2. read + write con respaldo + detección de conflicto conservando copia
      const r1 = await adapter.read('hola.txt');
      assert.equal(r1.text, 'version 1');
      const w1 = await adapter.write('hola.txt', 'version 2', { expectedVersion: r1.entry.version });
      assert.ok(w1.backupVersionId);
      assert.equal((await adapter.read('hola.txt')).text, 'version 2');

      const wConf = await adapter.write('hola.txt', 'choque', { expectedVersion: r1.entry.version, keepConflictCopy: true });
      assert.equal(wConf.conflict, true);
      assert.ok(wConf.conflictCopyPath);

      // 3. rename + rechazo de ruta hostil
      await adapter.rename('hola.txt', 'saludo.txt');
      assert.equal((await adapter.read('saludo.txt')).text, 'version 2');
      await assert.rejects(() => adapter.read('../secreto.txt'));
      await assert.rejects(() => adapter.read('/etc/passwd'));

      // 4. trash + listTrash + restoreTrash
      const tr = await adapter.trash('saludo.txt');
      assert.ok(tr.id);
      const bin = await adapter.listTrash();
      assert.equal(bin.items.length, 1);
      await adapter.restoreTrash(tr.id);
      assert.equal((await adapter.read('saludo.txt')).text, 'version 2');

      // 5. search por nombre y extensión
      const found = await adapter.search({ ext: '.pdf' });
      assert.equal(found.total, 1);
      assert.equal(found.entries[0].relPath, 'docs/manual.pdf');

      // 6. openStandalone ("Abrir con" en solo lectura, raíz bloqueada)
      const solo = await adapter.openStandalone({
        uri: 'content://com.android.providers.downloads/document/42',
        name: 'recibo.txt',
        content: 'comprobante'
      });
      assert.equal(solo.readOnly, true);
      assert.equal(solo.rootLocked, true);
      assert.equal(solo.entry.name, 'recibo.txt');
      assert.equal(solo.text, 'comprobante');
    } finally {
      if (close) await close();
    }
  });
}

runFileAdapterContractSuite('memory', async (files) => ({ adapter: createMemoryFileAdapter(files) }));
runFileAdapterContractSuite('http-pc-and-android', startFakePCServer);

test('Rendimiento Paso 7: paginación y virtualización en carpeta de 1.500 fotos mantiene <= 30 filas activas', async () => {
  const core = require('./explorer-core.js');
  const bulk = {};
  for (let i = 0; i < 1500; i++) {
    bulk[`camara/IMG_${String(i).padStart(4, '0')}.jpg`] = 'jpg';
  }
  const { adapter, close } = await startFakePCServer(bulk);
  try {
    const p1 = await adapter.list({ dir: 'camara', offset: 0, limit: 200 });
    assert.equal(p1.total, 1500);
    assert.equal(p1.entries.length, 200);
    assert.equal(p1.hasMore, true);

    const p2 = await adapter.list({ dir: 'camara', offset: 200, limit: 200 });
    assert.equal(p2.entries.length, 200);
    assert.equal(p2.entries[0].name, 'IMG_0200.jpg');

    const win = core.computeVisibleWindow(1500, 56 * 500, 56, 640, 8);
    assert.ok((win.end - win.start) <= 30, 'la ventana virtualizada excede el presupuesto de 30 filas DOM: ' + (win.end - win.start));
  } finally {
    await close();
  }
});
