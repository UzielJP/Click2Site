#!/usr/bin/env node
'use strict';
// Copia (o verifica con --check) los módulos compartidos desde ui/app/frontend
// hacia mobile/www/shared para garantizar un único motor de visualización en PC y móvil.
const fs = require('fs');
const path = require('path');

const SHARED_FILES = ['explorer-core.js', 'file-adapter.js', 'file-adapter-contract.js', 'viewers.js', 'viewers-docs.js', 'icons.js'];
const checkOnly = process.argv.includes('--check');
const srcDir = path.resolve(__dirname, '../../ui/app/frontend');
const dstDir = path.resolve(__dirname, '../www/shared');

if (!checkOnly) {
  fs.mkdirSync(dstDir, { recursive: true });
}

const diffs = [];
for (const file of SHARED_FILES) {
  const src = path.join(srcDir, file);
  const dst = path.join(dstDir, file);
  if (!fs.existsSync(src)) {
    console.error('Falta fuente compartida:', src);
    process.exit(1);
  }
  if (checkOnly) {
    if (!fs.existsSync(dst)) {
      diffs.push(file + ' (falta en mobile/www/shared)');
      continue;
    }
    const a = fs.readFileSync(src, 'utf8').replace(/\r\n/g, '\n');
    const b = fs.readFileSync(dst, 'utf8').replace(/\r\n/g, '\n');
    if (a !== b) {
      diffs.push(file + ' (contenido desincronizado)');
    }
  } else {
    fs.copyFileSync(src, dst);
    console.log('Synced', file, '->', dst);
  }
}

if (checkOnly) {
  if (diffs.length > 0) {
    console.error('mobile/www/shared desincronizado con ui/app/frontend:');
    for (const d of diffs) console.error(' - ' + d);
    console.error('Ejecutá: node mobile/scripts/sync-shared-web.js');
    process.exit(1);
  }
  console.log('mobile/www/shared OK (' + SHARED_FILES.length + ' archivos sincronizados)');
}
