'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const zlib = require('node:zlib');
const { SuisoToolsSuite: T, SuisoSendTo } = require('./tools-suite.js');

// ---- 1. Cifrado / Descifrado AES-256-GCM (PBKDF2-SHA256 600k + SUISOENC\x01) ----

test('AES-256-GCM encryptBytes/decryptBytes roundtrip con cabecera SUISOENC\\x01, salt/IV aleatorios y metadatos', async () => {
  assert.equal(T.constants.SUISOENC_PBKDF2_ITERATIONS, 600000);
  assert.equal(T.constants.SUISOENC_SALT_LEN, 16);
  assert.equal(T.constants.SUISOENC_IV_LEN, 12);
  assert.equal(T.constants.SUISOENC_HEADER_LEN, 37);

  const plain = new TextEncoder().encode('Contrato confidencial — áéíóú ñ € 🔒 12345');
  const enc1 = await T.encryptBytes(plain, 'clave-ultra-segura-2026', {
    filename: '../../carpeta/contrato final.pdf',
    mime: 'application/pdf'
  });
  const enc2 = await T.encryptBytes(plain, 'clave-ultra-segura-2026', {
    filename: 'contrato final.pdf',
    mime: 'application/pdf'
  });

  // Verificar cabecera mágica exacta SUISOENC\x01.
  const magicText = new TextDecoder('latin1').decode(enc1.slice(0, 9));
  assert.equal(magicText, 'SUISOENC\x01');

  // Dos cifrados con la misma clave y texto DEBEN usar salt e IV distintos (nunca determinista).
  const h1 = T.parseSuisoEncHeader(enc1);
  const h2 = T.parseSuisoEncHeader(enc2);
  assert.equal(h1.version, 1);
  assert.equal(h1.salt.length, 16);
  assert.equal(h1.iv.length, 12);
  assert.notDeepEqual(Array.from(h1.salt), Array.from(h2.salt));
  assert.notDeepEqual(Array.from(h1.iv), Array.from(h2.iv));

  // Roundtrip exacto y nombre original saneado (sin traversal).
  const dec = await T.decryptBytes(enc1, 'clave-ultra-segura-2026');
  assert.equal(dec.version, 1);
  assert.equal(dec.filename, 'contrato final.pdf');
  assert.equal(dec.mime, 'application/pdf');
  assert.deepEqual(Array.from(dec.bytes), Array.from(plain));

  // Contraseña incorrecta debe fallar.
  await assert.rejects(
    () => T.decryptBytes(enc1, 'otra-clave-incorrecta'),
    /Contraseña incorrecta|alterado/
  );

  // Alterar 1 byte del ciphertext debe fallar (integridad GCM).
  const tamperedCipher = enc1.slice();
  tamperedCipher[tamperedCipher.length - 1] ^= 0x01;
  await assert.rejects(
    () => T.decryptBytes(tamperedCipher, 'clave-ultra-segura-2026'),
    /Contraseña incorrecta|alterado/
  );

  // Alterar 1 byte del header (IV/AAD) debe fallar.
  const tamperedHeader = enc1.slice();
  tamperedHeader[30] ^= 0x80;
  await assert.rejects(
    () => T.decryptBytes(tamperedHeader, 'clave-ultra-segura-2026'),
    /Contraseña incorrecta|alterado/
  );

  // Nombres de copia nunca sobrescriben originales ni archivos existentes.
  assert.equal(T.buildEncryptedCopyName('docs/plan.pdf', []), 'docs/plan.pdf.suisoenc');
  assert.equal(
    T.buildEncryptedCopyName('docs/plan.pdf', ['docs/plan.pdf.suisoenc']),
    'docs/plan.pdf-copia-1.suisoenc'
  );
  assert.equal(
    T.buildDecryptedCopyName('plan.pdf', 'docs/plan.pdf.suisoenc', ['docs/plan.pdf']),
    'docs/plan-descifrado.pdf'
  );
  assert.equal(
    T.buildDecryptedCopyName('../../malicioso.txt', 'docs/a.suisoenc', []),
    'docs/malicioso.txt'
  );
});

// ---- 2. Editor de subtítulos (.srt / .vtt): parse, shift +/- ms, validate, serialize ----

test('Subtítulos SRT y VTT: parse, desplazamiento +/- ms, validación y serialización', () => {
  const srtSample = [
    '1',
    '00:00:01,500 --> 00:00:04,000',
    'Hola mundo',
    'Segunda línea',
    '',
    '2',
    '00:00:05,250 --> 00:00:08,750',
    'Adiós'
  ].join('\r\n');

  const parsed = T.parseSubtitles(srtSample, 'srt');
  assert.equal(parsed.format, 'srt');
  assert.equal(parsed.cues.length, 2);
  assert.equal(parsed.cues[0].startMs, 1500);
  assert.equal(parsed.cues[0].endMs, 4000);
  assert.equal(parsed.cues[0].text, 'Hola mundo\nSegunda línea');

  // Desplazamiento positivo (+1250 ms)
  const shiftedPlus = T.shiftSubtitles(parsed.cues, 1250);
  assert.equal(shiftedPlus[0].startMs, 2750);
  assert.equal(shiftedPlus[0].endMs, 5250);
  assert.equal(shiftedPlus[1].startMs, 6500);
  assert.equal(shiftedPlus[1].endMs, 10000);
  assert.equal(T.validateSubtitles(shiftedPlus).valid, true);

  // Desplazamiento negativo con límite en 0 ms
  const shiftedMinus = T.shiftSubtitles(parsed.cues, -2000);
  assert.equal(shiftedMinus[0].startMs, 0);
  assert.equal(shiftedMinus[0].endMs, 2000);
  assert.equal(shiftedMinus[1].startMs, 3250);

  // Serialización a WebVTT y re-parseo
  const vttOut = T.serializeSubtitles(shiftedPlus, 'vtt');
  assert.match(vttOut, /^WEBVTT\n\n/);
  assert.match(vttOut, /00:00:02\.750 --> 00:00:05\.250/);
  const reparsedVtt = T.parseSubtitles(vttOut);
  assert.equal(reparsedVtt.format, 'vtt');
  assert.equal(reparsedVtt.cues.length, 2);
  assert.equal(reparsedVtt.cues[1].text, 'Adiós');

  // Validación detecta tiempos invertidos y solapamientos
  const badCues = [
    { startMs: 5000, endMs: 4000, text: 'Invertido' },
    { startMs: 3000, endMs: 6000, text: '' }
  ];
  const val = T.validateSubtitles(badCues);
  assert.equal(val.valid, false);
  assert.equal(val.errors.length, 1);
  assert.ok(val.warnings.length >= 2);
});

// ---- 3. Batch Rename (lógica JS espejo de Go) ----

test('computeBatchRenamePreview aplica reglas y detecta conflictos locales y de disco', () => {
  const prev = T.computeBatchRenamePreview(
    ['IMG_Foto Uno.JPG', 'img_foto Dos.jpg'],
    {
      find: 'img_',
      replace: 'album-',
      caseInsensitive: true,
      caseTransform: 'kebab',
      prefix: '2026_',
      suffix: '_ok',
      lowerExt: true,
      numbering: { enabled: true, start: 1, step: 1, padding: 3, position: 'suffix', separator: '-' }
    },
    []
  );
  assert.equal(prev.canApply, true);
  assert.equal(prev.changeCount, 2);
  assert.equal(prev.conflicts.length, 0);
  assert.equal(prev.items[0].newName, '2026_album-foto-uno_ok-001.jpg');
  assert.equal(prev.items[1].newName, '2026_album-foto-dos_ok-002.jpg');

  // Colisión dentro del mismo lote
  const dup = T.computeBatchRenamePreview(['a.txt', 'b.txt'], { find: 'a', replace: 'b' }, []);
  assert.equal(dup.canApply, false);
  assert.equal(dup.conflicts.length, 2);

  // Colisión contra archivo ya existente en disco
  const onDisk = T.computeBatchRenamePreview(['a.txt'], { find: 'a', replace: 'ocupado' }, ['ocupado.txt']);
  assert.equal(onDisk.canApply, false);
  assert.equal(onDisk.conflicts.length, 1);

  // Nombre prohibido / traversal en prefijo
  const badName = T.computeBatchRenamePreview(['a.txt'], { prefix: '../' }, []);
  assert.equal(badName.canApply, false);
  assert.equal(badName.conflicts.length, 1);
});

// ---- 4. Cron Expression Humanizer & Next Dates ----

test('humanizeCron y nextCronDates interpretan expresiones estándar, alias y validan errores', () => {
  const every5 = T.humanizeCron('*/5 * * * *');
  assert.equal(every5.valid, true);
  assert.match(every5.description, /Cada 5 minutos/i);

  const weekdays = T.humanizeCron('0 9 * * 1-5');
  assert.equal(weekdays.valid, true);
  assert.match(weekdays.description, /09:00/);
  assert.match(weekdays.description, /lunes a viernes/i);

  const alias = T.humanizeCron('@daily');
  assert.equal(alias.valid, true);
  assert.equal(alias.normalized, '0 0 * * *');
  assert.match(alias.description, /00:00/);

  const bad = T.humanizeCron('99 * * * *');
  assert.equal(bad.valid, false);

  const ref = new Date('2026-06-01T08:50:00Z'); // lunes
  const next3 = T.nextCronDates('0 9 * * 1-5', 3, ref);
  assert.equal(next3.length, 3);
  assert.equal(next3[0].toISOString(), '2026-06-01T09:00:00.000Z');
  assert.equal(next3[1].toISOString(), '2026-06-02T09:00:00.000Z');
  assert.equal(next3[2].toISOString(), '2026-06-03T09:00:00.000Z');
});

// ---- 5. Offline JWT Decoder ----

test('decodeJWT decodifica header/payload UTF-8 offline y detecta expiración sin llamadas externas', () => {
  const b64u = (obj) => T.encodeBase64UTF8(JSON.stringify(obj)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  const tok = b64u({ alg: 'HS256', typ: 'JWT' }) + '.' + b64u({ sub: 'u-42', name: 'Sofía Ñandú', iat: 1700000000, exp: 1700003600 }) + '.firma_falsa';

  const active = T.decodeJWT(tok, 1700001000);
  assert.equal(active.header.alg, 'HS256');
  assert.equal(active.payload.name, 'Sofía Ñandú');
  assert.equal(active.verified, false);
  assert.equal(active.expired, false);
  assert.equal(active.hasSignature, true);

  const expired = T.decodeJWT(tok, 1700005000);
  assert.equal(expired.expired, true);

  assert.throws(() => T.decodeJWT('no-es-jwt'), /inválido/i);
});

// ---- 6. Base64 UTF-8, Regex Tester, UUID v4 ----

test('Base64 UTF-8, Regex Tester y UUID v4 funcionan 100% offline', () => {
  const text = '¡Hola Suiso 2007! 🌊🐟 áéíóúñ';
  const b64 = T.encodeBase64UTF8(text);
  assert.equal(T.decodeBase64UTF8(b64), text);
  assert.throws(() => T.base64ToBytes('***invalido***'), /inválida/i);

  const rx = T.runRegexTest('(?<year>\\d{4})-(\\d{2})', 'g', 'A: 2025-01 y B: 2026-12');
  assert.equal(rx.ok, true);
  assert.equal(rx.count, 2);
  assert.equal(rx.matches[1].match, '2026-12');
  assert.equal(rx.matches[1].namedGroups.year, '2026');

  // Regex con coincidencias de longitud cero no debe colgarse en bucle infinito
  const zeroLen = T.runRegexTest('a*', 'g', 'bbb');
  assert.equal(zeroLen.ok, true);
  assert.equal(zeroLen.count, 4);

  const badRx = T.runRegexTest('[unclosed', 'g', 'abc');
  assert.equal(badRx.ok, false);

  const ids = new Set();
  for (let i = 0; i < 20; i++) {
    const id = T.generateUUIDv4();
    assert.match(id, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    ids.add(id);
  }
  assert.equal(ids.size, 20);
});

// ---- 7. WCAG AA/AAA Contrast, Color Palette y Favicon PNG válido ----

test('WCAG contrast checker, paleta de colores y generador PNG Favicon (sin EXIF)', () => {
  const bw = T.evaluateWCAG('#000000', '#ffffff');
  assert.equal(bw.ratio, 21);
  assert.equal(bw.aaNormal, true);
  assert.equal(bw.aaaNormal, true);
  assert.equal(bw.grade, 'AAA');

  const low = T.evaluateWCAG('#cccccc', '#ffffff');
  assert.equal(low.aaNormal, false);
  assert.equal(low.aaLarge, false);
  assert.equal(low.grade, 'Insuficiente');

  const aero = T.evaluateWCAG('#ffffff', '#1679ca');
  assert.equal(aero.aaNormal, true);
  assert.ok(aero.ratio >= 4.5 && aero.ratio < 7.0);

  const pal = T.generateColorPalette('#1679ca');
  assert.equal(pal.base, '#1679ca');
  assert.equal(pal.swatches.length, 6);

  // Generar favicon 32x32 PNG y validar firma, dimensiones IHDR, compresión zlib IDAT y ausencia de EXIF/tEXt
  const png = T.generateFaviconPNGBytes({ size: 32, bgHex: '#1679ca', fgHex: '#ffffff' });
  assert.deepEqual(Array.from(png.slice(0, 8)), [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
  const dv = new DataView(png.buffer, png.byteOffset, png.byteLength);
  const ihdrType = new TextDecoder('ascii').decode(png.slice(12, 16));
  assert.equal(ihdrType, 'IHDR');
  assert.equal(dv.getUint32(16, false), 32);
  assert.equal(dv.getUint32(20, false), 32);

  // Extraer chunk IDAT y descomprimir con node:zlib para comprobar validez RFC 1950 real
  let offset = 8;
  let idatPayload = null;
  const chunkTypes = [];
  while (offset + 12 <= png.length) {
    const len = dv.getUint32(offset, false);
    const type = new TextDecoder('ascii').decode(png.slice(offset + 4, offset + 8));
    chunkTypes.push(type);
    if (type === 'IDAT') idatPayload = png.slice(offset + 8, offset + 8 + len);
    offset += 12 + len;
  }
  assert.deepEqual(chunkTypes, ['IHDR', 'IDAT', 'IEND']); // Cero eXIf / tEXt / iTXt
  const inflated = zlib.inflateSync(idatPayload);
  assert.equal(inflated.length, 32 * (1 + 32 * 4));
});

// ---- 8. Bus "Enviar a..." (PEC-801 — window.SuisoSendTo) ----

test('SuisoSendTo filtra destinos por tipo y enruta payloads sin descargar/subir', async () => {
  const imgTargets = SuisoSendTo.listTargets({ name: 'foto.png', mime: 'image/png' }).map((x) => x.id);
  assert.ok(imgTargets.includes('redactor'));
  assert.ok(imgTargets.includes('encrypt'));
  assert.ok(imgTargets.includes('pdf'));
  assert.ok(imgTargets.includes('save-copy'));
  assert.ok(imgTargets.includes('share'));

  const srtTargets = SuisoSendTo.listTargets({ name: 'peli.srt', mime: 'text/plain' }).map((x) => x.id);
  assert.ok(srtTargets.includes('subtitles'));
  assert.ok(!srtTargets.includes('redactor'));

  // Registrar un destino custom temporal y verificar pipeline + evento 'sent'
  let seenEvent = null;
  const unsub = SuisoSendTo.on('sent', (ev) => { seenEvent = ev; });
  SuisoSendTo.registerTarget({
    id: 'test-pipe',
    label: 'Destino de prueba',
    accepts: (p) => p.mime === 'text/plain',
    handler: async (payload) => {
      const txt = await SuisoSendTo.ensureText(payload);
      return txt.toUpperCase();
    }
  });
  try {
    const out = await SuisoSendTo.send('test-pipe', { text: 'hola bus', name: 'nota.txt', mime: 'text/plain' });
    assert.equal(out, 'HOLA BUS');
    assert.ok(seenEvent && seenEvent.targetId === 'test-pipe' && seenEvent.result === 'HOLA BUS');
  } finally {
    unsub();
    SuisoSendTo.unregisterTarget('test-pipe');
  }

  // Fallback limpio de MediaRecorder en entorno sin navegador
  const sup = T.detectRecorderSupport();
  assert.equal(sup.supported, false);
});
