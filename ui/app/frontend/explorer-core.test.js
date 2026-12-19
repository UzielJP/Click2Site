'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const core = require('./explorer-core.js');

test('fmtSize formatea bytes en unidades legibles', () => {
  assert.equal(core.fmtSize(0), '0 B');
  assert.equal(core.fmtSize(512), '512 B');
  assert.equal(core.fmtSize(1536), '1.5 KB');
  assert.equal(core.fmtSize(2 * 1024 * 1024), '2.0 MB');
  assert.equal(core.fmtSize(3 * 1024 * 1024 * 1024), '3.00 GB');
});

test('normalizeRelPath bloquea traversal, absolutas, NUL y Windows', () => {
  assert.equal(core.normalizeRelPath('docs/manual.pdf'), 'docs/manual.pdf');
  assert.equal(core.normalizeRelPath('./a/b/c.txt'), 'a/b/c.txt');
  assert.equal(core.normalizeRelPath(''), '');
  for (const bad of ['../x', 'a/../../b', '/etc/passwd', '\\Windows\\win.ini', 'C:\\file.txt', 'a\0b.txt', 'nota.txt:stream']) {
    assert.throws(() => core.normalizeRelPath(bad), /ruta/);
  }
});

test('srtToVtt convierte marcas de tiempo SRT a WebVTT', () => {
  const vtt = core.srtToVtt('1\r\n00:00:01,500 --> 00:00:04,250\r\nHola mundo');
  assert.match(vtt, /^WEBVTT\n\n/);
  assert.match(vtt, /00:00:01\.500 --> 00:00:04\.250/);
  assert.match(vtt, /Hola mundo/);
});

test('parseM3U extrae pistas seguras e ignora traversal', () => {
  const m3u = [
    '#EXTM3U',
    '#EXTINF:180,Tema Uno',
    './tema1.mp3',
    '#EXTINF:200,Malicioso',
    '../../secreto.mp3',
    'sub/tema2.ogg'
  ].join('\n');
  const tracks = core.parseM3U(m3u, 'musica');
  assert.deepEqual(tracks, [
    { relPath: 'musica/tema1.mp3', title: 'Tema Uno' },
    { relPath: 'musica/sub/tema2.ogg', title: 'tema2.ogg' }
  ]);
});

test('parseCSV respeta comillas y separadores', () => {
  const rows = core.parseCSV('Nombre,Nota\n"Ana, María","Dijo ""hola"""\nLuis,10', ',');
  assert.deepEqual(rows, [
    ['Nombre', 'Nota'],
    ['Ana, María', 'Dijo "hola"'],
    ['Luis', '10']
  ]);
});

test('parseVCF, parseICS y parseGPXPoints extraen datos estructurados', () => {
  const cards = core.parseVCF('BEGIN:VCARD\nFN:Ada Lovelace\nORG:Analytical\nTEL:+54111234\nEMAIL:ada@example.test\nEND:VCARD');
  assert.equal(cards.length, 1);
  assert.equal(cards[0].fn, 'Ada Lovelace');
  assert.equal(cards[0].tel[0], '+54111234');

  const events = core.parseICS('BEGIN:VEVENT\nSUMMARY:Reunión\nDTSTART:20261220T100000Z\nLOCATION:Sala 1\nEND:VEVENT');
  assert.equal(events.length, 1);
  assert.equal(events[0].summary, 'Reunión');

  const pts = core.parseGPXPoints('<gpx><trk><trkseg><trkpt lat="-34.60" lon="-58.38"><ele>25</ele></trkpt><trkpt lat="-34.61" lon="-58.39"><ele>40</ele></trkpt></trkseg></trk></gpx>');
  assert.equal(pts.length, 2);
  assert.equal(pts[0].lat, -34.6);
  assert.equal(pts[0].ele, 25);
  const stats = core.computeGPXStats(pts);
  assert.equal(stats.count, 2);
  assert.ok(stats.distKm > 1.0 && stats.distKm < 2.0, 'distancia GPX inesperada: ' + stats.distKm);
  assert.equal(stats.minEle, 25);
  assert.equal(stats.maxEle, 40);
  assert.match(stats.polyline, /^\d+\.\d+,\d+\.\d+ \d+\.\d+,\d+\.\d+$/);
});

test('parseMarkdownBlocks separa encabezados, listas, citas y bloques de código sin HTML crudo', () => {
  const blocks = core.parseMarkdownBlocks('# Título\n## Sub\n- Ítem 1\n> Cita\n```\nconst x = 1;\n```\nPárrafo final');
  assert.deepEqual(blocks.map((b) => b.type), ['h1', 'h2', 'li', 'quote', 'code', 'p']);
  assert.equal(blocks[0].text, 'Título');
  assert.equal(blocks[4].text, 'const x = 1;');
});

test('computeVisibleWindow calcula ventana virtualizada para 10.000 elementos', () => {
  const w = core.computeVisibleWindow(10000, 4800, 48, 480, 5);
  assert.equal(w.start, 95);
  assert.equal(w.end, 115);
  assert.equal(w.padTop, 95 * 48);
  assert.equal(w.totalHeight, 10000 * 48);
  assert.equal(w.padTop + (w.end - w.start) * 48 + w.padBottom, w.totalHeight);
});

test('classifyViewerExtension mapea los 20 formatos + unsupported (21 visores)', () => {
  const samples = {
    'foto.png': 'image', 'nota.txt': 'text', 'doc.md': 'markdown', 'cfg.json': 'json',
    'datos.csv': 'csv', 'manual.pdf': 'pdf', 'cancion.mp3': 'audio', 'clip.mp4': 'video',
    'index.html': 'isolated-web', 'pack.zip': 'archive', 'app.apk': 'apk', 'libro.epub': 'epub',
    'comic.cbz': 'cbz', 'hoja.xlsx': 'xlsx', 'carta.docx': 'docx', 'charla.pptx': 'pptx',
    'contacto.vcf': 'contact-cal', 'correo.eml': 'eml', 'fuente.ttf': 'font', 'ruta.gpx': 'gpx',
    'programa.exe': 'unsupported'
  };
  const seen = new Set();
  for (const [file, want] of Object.entries(samples)) {
    const got = core.classifyViewerExtension(file);
    assert.equal(got, want, file);
    seen.add(got);
  }
  assert.equal(seen.size, 21);

  // Formatos adicionales incorporados (CBR/CB7, RAR/7Z/XZ, HEIC/HEIF/TIFF/PSD, XLS/ODS, ODT/ODP, RTF, PUB/DOC/PPT, 3D, SQLite, Jupyter, Diff, código).
  const extra = {
    'tomo1.cbr': 'cbz',
    'tomo2.cb7': 'cbz',
    'archivo.rar': 'archive',
    'respaldo.7z': 'archive',
    'paquete.xz': 'archive',
    'foto-iphone.heic': 'image',
    'foto-hdr.heif': 'image',
    'escaner.tif': 'image',
    'impresion.tiff': 'image',
    'diseno.psd': 'image',
    'planilla.xls': 'xlsx',
    'calc.ods': 'xlsx',
    'escrito.odt': 'odt',
    'charla.odp': 'odp',
    'memo.rtf': 'rtf',
    'folleto.pub': 'legacy-office',
    'viejo.doc': 'legacy-office',
    'viejo.ppt': 'legacy-office',
    'pieza.glb': 'model3d',
    'impresion.stl': 'model3d',
    'datos.sqlite': 'sqlite',
    'analisis.ipynb': 'notebook',
    'cambio.diff': 'diff',
    'App.kt': 'text',
    'main.rs': 'text'
  };
  for (const [file, want] of Object.entries(extra)) {
    assert.equal(core.classifyViewerExtension(file), want, file);
  }
});
