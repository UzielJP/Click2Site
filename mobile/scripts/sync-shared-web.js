#!/usr/bin/env node
'use strict';
// Copia los módulos de visores compartidos desde ui/app/frontend a mobile/www
// para garantizar un único motor de visualización en PC, Android e iPhone.
const fs = require('fs');
const path = require('path');

const srcDir = path.resolve(__dirname, '../../ui/app/frontend');
const dstDir = path.resolve(__dirname, '../www/shared');
fs.mkdirSync(dstDir, { recursive: true });

for (const file of ['viewers.js', 'icons.js']) {
  const src = path.join(srcDir, file);
  const dst = path.join(dstDir, file);
  fs.copyFileSync(src, dst);
  console.log('Synced', file, '->', dst);
}
