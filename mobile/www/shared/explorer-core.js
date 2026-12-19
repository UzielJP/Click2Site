/* Lógica pura libre de DOM para el Explorador y los 21 Visores de Fischglas.
 * Compatible tanto con <script> en navegador/WebView (window.FischglasCore)
 * como con Node.js (module.exports) para ejecutarse con `node --test` sin jsdom.
 */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
  if (root) {
    root.FischglasCore = api;
  }
})(typeof globalThis !== 'undefined' ? globalThis : (typeof window !== 'undefined' ? window : this), function () {
  'use strict';

  function fmtSize(bytes) {
    const n = Number(bytes || 0);
    if (!Number.isFinite(n) || n <= 0) return '0 B';
    if (n < 1024) return n + ' B';
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB';
    if (n < 1024 * 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + ' MB';
    return (n / (1024 * 1024 * 1024)).toFixed(2) + ' GB';
  }

  function iconFor(entry) {
    if (!entry) return '📄';
    if (entry.isDir) return '📁';
    switch (entry.category) {
      case 'image': return '🖼️';
      case 'pdf': return '📕';
      case 'audio': return '🎵';
      case 'video': return '🎬';
      case 'archive': return '🗜️';
      case 'apk': return '📦';
      case 'ebook': return '📚';
      case 'spreadsheet': return '📊';
      case 'document': return '📝';
      case 'presentation': return '📽️';
      case 'email': return '✉️';
      case 'contact': return '👤';
      case 'calendar': return '📅';
      case 'font': return '🔤';
      case 'map': return '🗺️';
      case 'web': return '🌐';
      case 'markdown': return '🗒️';
      case 'data': return '🧾';
      default: return '📄';
    }
  }

  function escapeHTML(str) {
    return String(str == null ? '' : str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function normalizeRelPath(raw) {
    const s = String(raw || '').trim();
    if (!s || s === '.') return '';
    if (s.includes('\0') || s.startsWith('/') || s.startsWith('\\') || /^[a-zA-Z]:/.test(s)) {
      throw new Error('ruta relativa inválida');
    }
    const parts = s.replace(/\\/g, '/').split('/').filter((p) => p && p !== '.');
    if (parts.some((p) => p === '..' || p.includes(':'))) {
      throw new Error('ruta fuera de la carpeta abierta');
    }
    return parts.join('/');
  }

  // Convierte subtítulos SubRip (.srt) a WebVTT (.vtt) para <track>.
  function srtToVtt(srtText) {
    const normalized = String(srtText || '').replace(/\r\n/g, '\n').replace(/\r/g, '\n').trim();
    if (!normalized) return 'WEBVTT\n\n';
    if (normalized.startsWith('WEBVTT')) return normalized + '\n';
    const body = normalized.replace(/(\d{2}:\d{2}:\d{2}),(\d{3})/g, '$1.$2');
    return 'WEBVTT\n\n' + body + '\n';
  }

  // Parsea listas de reproducción .m3u / .m3u8 devolviendo rutas relativas seguras.
  function parseM3U(text, baseDir) {
    const dir = String(baseDir || '').replace(/^\/+|\/+$/g, '');
    const out = [];
    const lines = String(text || '').replace(/\r\n/g, '\n').split('\n');
    let pendingTitle = '';
    for (const rawLine of lines) {
      const line = rawLine.trim();
      if (!line) continue;
      if (line.startsWith('#EXTINF:')) {
        const comma = line.indexOf(',');
        pendingTitle = comma >= 0 ? line.slice(comma + 1).trim() : '';
        continue;
      }
      if (line.startsWith('#')) continue;
      const joined = dir ? (dir + '/' + line.replace(/^\.\//, '')) : line.replace(/^\.\//, '');
      try {
        const relPath = normalizeRelPath(joined);
        if (relPath) {
          out.push({ relPath, title: pendingTitle || relPath.split('/').pop() });
        }
      } catch {
        // Ignorar entradas inseguras (p. ej. .. o URLs externas).
      }
      pendingTitle = '';
    }
    return out;
  }

  // Parser CSV/TSV determinista compatible con comillas escapadas "".
  function parseCSV(text, delimiter) {
    const sep = delimiter || ',';
    const rows = [];
    let row = [];
    let cell = '';
    let inQuotes = false;
    const src = String(text || '').replace(/\r\n/g, '\n').replace(/\r/g, '\n');
    for (let i = 0; i < src.length; i++) {
      const ch = src[i];
      if (inQuotes) {
        if (ch === '"' && src[i + 1] === '"') {
          cell += '"';
          i++;
        } else if (ch === '"') {
          inQuotes = false;
        } else {
          cell += ch;
        }
      } else if (ch === '"') {
        inQuotes = true;
      } else if (ch === sep) {
        row.push(cell);
        cell = '';
      } else if (ch === '\n') {
        row.push(cell);
        rows.push(row);
        row = [];
        cell = '';
      } else {
        cell += ch;
      }
    }
    if (cell.length > 0 || row.length > 0) {
      row.push(cell);
      rows.push(row);
    }
    return rows;
  }

  function parseVCF(text) {
    const cards = [];
    const blocks = String(text || '').split(/BEGIN:VCARD/i).slice(1);
    for (const block of blocks) {
      const card = { fn: '', tel: [], email: [], org: '' };
      const lines = block.replace(/\r\n/g, '\n').split('\n');
      for (const line of lines) {
        const idx = line.indexOf(':');
        if (idx < 0) continue;
        const key = line.slice(0, idx).toUpperCase();
        const val = line.slice(idx + 1).trim();
        if (!val) continue;
        if (key === 'FN' || key.startsWith('FN;')) card.fn = val;
        else if (key === 'ORG' || key.startsWith('ORG;')) card.org = val;
        else if (key === 'TEL' || key.startsWith('TEL;')) card.tel.push(val);
        else if (key === 'EMAIL' || key.startsWith('EMAIL;')) card.email.push(val);
      }
      if (card.fn || card.tel.length || card.email.length || card.org) {
        cards.push(card);
      }
    }
    return cards;
  }

  function parseICS(text) {
    const events = [];
    const blocks = String(text || '').split(/BEGIN:VEVENT/i).slice(1);
    for (const block of blocks) {
      const ev = { summary: '', dtstart: '', dtend: '', location: '' };
      const lines = block.replace(/\r\n/g, '\n').split('\n');
      for (const line of lines) {
        const idx = line.indexOf(':');
        if (idx < 0) continue;
        const key = line.slice(0, idx).toUpperCase();
        const val = line.slice(idx + 1).trim();
        if (key === 'SUMMARY' || key.startsWith('SUMMARY;')) ev.summary = val;
        else if (key === 'DTSTART' || key.startsWith('DTSTART;')) ev.dtstart = val;
        else if (key === 'DTEND' || key.startsWith('DTEND;')) ev.dtend = val;
        else if (key === 'LOCATION' || key.startsWith('LOCATION;')) ev.location = val;
      }
      if (ev.summary || ev.dtstart) events.push(ev);
    }
    return events;
  }

  function parseGPXPoints(xmlText) {
    const pts = [];
    const re = /<(?:trkpt|wpt|rtept)\b([^>]*)>([\s\S]*?)<\/(?:trkpt|wpt|rtept)>|<(?:trkpt|wpt|rtept)\b([^>]*)\/>/gi;
    let m;
    while ((m = re.exec(String(xmlText || ''))) !== null) {
      const attrs = m[1] || m[3] || '';
      const inner = m[2] || '';
      const latM = /\blat="([^"]+)"/i.exec(attrs);
      const lonM = /\blon="([^"]+)"/i.exec(attrs);
      if (!latM || !lonM) continue;
      const lat = Number(latM[1]);
      const lon = Number(lonM[1]);
      if (!Number.isFinite(lat) || !Number.isFinite(lon)) continue;
      const eleM = /<ele>([^<]+)<\/ele>/i.exec(inner);
      const ele = eleM ? Number(eleM[1]) : 0;
      pts.push({ lat, lon, ele: Number.isFinite(ele) ? ele : 0 });
    }
    return pts;
  }

  function computeGPXStats(pts) {
    if (!Array.isArray(pts) || !pts.length) {
      return { count: 0, distKm: 0, minEle: 0, maxEle: 0, polyline: '' };
    }
    let distKm = 0;
    let minEle = Number(pts[0].ele || 0), maxEle = minEle;
    let minLat = pts[0].lat, maxLat = pts[0].lat, minLon = pts[0].lon, maxLon = pts[0].lon;
    const toRad = (d) => (d * Math.PI) / 180;
    for (let i = 0; i < pts.length; i++) {
      const p = pts[i];
      const ele = Number(p.ele || 0);
      minLat = Math.min(minLat, p.lat); maxLat = Math.max(maxLat, p.lat);
      minLon = Math.min(minLon, p.lon); maxLon = Math.max(maxLon, p.lon);
      minEle = Math.min(minEle, ele); maxEle = Math.max(maxEle, ele);
      if (i > 0) {
        const q = pts[i - 1];
        const dLat = toRad(p.lat - q.lat), dLon = toRad(p.lon - q.lon);
        const a = Math.sin(dLat / 2) ** 2 + Math.cos(toRad(q.lat)) * Math.cos(toRad(p.lat)) * Math.sin(dLon / 2) ** 2;
        distKm += 6371 * 2 * Math.atan2(Math.sqrt(a), Math.sqrt(1 - a));
      }
    }
    const dLonSpan = Math.max(0.0001, maxLon - minLon);
    const dLatSpan = Math.max(0.0001, maxLat - minLat);
    const polyline = pts.map((p) => {
      const x = 20 + ((p.lon - minLon) / dLonSpan) * 560;
      const y = 240 - ((p.lat - minLat) / dLatSpan) * 220;
      return x.toFixed(1) + ',' + y.toFixed(1);
    }).join(' ');
    return { count: pts.length, distKm, minEle, maxEle, polyline };
  }

  function parseMarkdownBlocks(raw) {
    const lines = String(raw || '').replace(/\r\n/g, '\n').split('\n');
    const blocks = [];
    let inCode = false;
    let codeBuf = [];
    for (const line of lines) {
      if (line.trim().startsWith('```')) {
        if (inCode) {
          blocks.push({ type: 'code', text: codeBuf.join('\n') });
          codeBuf = [];
          inCode = false;
        } else {
          inCode = true;
        }
        continue;
      }
      if (inCode) { codeBuf.push(line); continue; }
      if (/^###\s+/.test(line)) blocks.push({ type: 'h3', text: line.replace(/^###\s+/, '') });
      else if (/^##\s+/.test(line)) blocks.push({ type: 'h2', text: line.replace(/^##\s+/, '') });
      else if (/^#\s+/.test(line)) blocks.push({ type: 'h1', text: line.replace(/^#\s+/, '') });
      else if (/^[-*]\s+/.test(line)) blocks.push({ type: 'li', text: line.replace(/^[-*]\s+/, '') });
      else if (/^>\s+/.test(line)) blocks.push({ type: 'quote', text: line.replace(/^>\s+/, '') });
      else if (line.trim() === '') blocks.push({ type: 'spacer', text: '' });
      else blocks.push({ type: 'p', text: line });
    }
    if (inCode && codeBuf.length) blocks.push({ type: 'code', text: codeBuf.join('\n') });
    return blocks;
  }

  // Cálculo de ventana visible para listas virtualizadas (1.000+ archivos sin saturar DOM).
  function computeVisibleWindow(total, scrollTop, rowHeight, viewportHeight, overscan) {
    const count = Math.max(0, Math.floor(Number(total) || 0));
    const rh = Math.max(1, Number(rowHeight) || 48);
    const vh = Math.max(rh, Number(viewportHeight) || 480);
    const over = Math.max(0, Math.floor(Number(overscan) || 6));
    const st = Math.max(0, Number(scrollTop) || 0);
    if (count === 0) {
      return { start: 0, end: 0, padTop: 0, padBottom: 0, totalHeight: 0 };
    }
    const first = Math.floor(st / rh);
    const visible = Math.ceil(vh / rh);
    const start = Math.max(0, first - over);
    const end = Math.min(count, first + visible + over);
    return {
      start,
      end,
      padTop: start * rh,
      padBottom: Math.max(0, (count - end) * rh),
      totalHeight: count * rh
    };
  }

  const VIEWER_EXT_MAP = {
    '.png': 'image', '.jpg': 'image', '.jpeg': 'image', '.webp': 'image', '.gif': 'image', '.bmp': 'image', '.ico': 'image', '.avif': 'image',
    '.heic': 'image', '.heif': 'image', '.tif': 'image', '.tiff': 'image', '.psd': 'image',
    '.txt': 'text', '.log': 'text', '.js': 'text', '.mjs': 'text', '.cjs': 'text', '.ts': 'text', '.tsx': 'text', '.jsx': 'text',
    '.go': 'text', '.py': 'text', '.css': 'text', '.scss': 'text', '.less': 'text', '.xml': 'text', '.yml': 'text', '.yaml': 'text',
    '.ini': 'text', '.cfg': 'text', '.conf': 'text', '.toml': 'text', '.env': 'text', '.sh': 'text', '.ps1': 'text', '.bat': 'text', '.cmd': 'text',
    '.sql': 'text', '.c': 'text', '.h': 'text', '.cpp': 'text', '.hpp': 'text', '.cc': 'text', '.cs': 'text', '.rs': 'text',
    '.java': 'text', '.kt': 'text', '.kts': 'text', '.rb': 'text', '.php': 'text', '.swift': 'text', '.dart': 'text', '.lua': 'text',
    '.vue': 'text', '.svelte': 'text', '.gradle': 'text', '.properties': 'text', '.graphql': 'text', '.proto': 'text',
    '.m3u': 'text', '.m3u8': 'text', '.srt': 'text', '.vtt': 'text',
    '.diff': 'diff', '.patch': 'diff',
    '.ipynb': 'notebook',
    '.md': 'markdown', '.markdown': 'markdown',
    '.json': 'json', '.jsonl': 'json',
    '.csv': 'csv', '.tsv': 'csv',
    '.pdf': 'pdf',
    '.mp3': 'audio', '.wav': 'audio', '.ogg': 'audio', '.oga': 'audio', '.m4a': 'audio', '.flac': 'audio', '.aac': 'audio', '.opus': 'audio',
    '.mp4': 'video', '.webm': 'video', '.ogv': 'video', '.mov': 'video', '.mkv': 'video',
    '.html': 'isolated-web', '.htm': 'isolated-web', '.svg': 'isolated-web',
    '.zip': 'archive', '.tar': 'archive', '.gz': 'archive', '.tgz': 'archive', '.rar': 'archive', '.7z': 'archive', '.xz': 'archive',
    '.apk': 'apk',
    '.epub': 'epub',
    '.cbz': 'cbz', '.cbr': 'cbz', '.cb7': 'cbz',
    '.xlsx': 'xlsx', '.xls': 'xlsx', '.ods': 'xlsx', '.xlsm': 'xlsx', '.xlsb': 'xlsx', '.fods': 'xlsx',
    '.docx': 'docx',
    '.pptx': 'pptx',
    '.odt': 'odt',
    '.odp': 'odp',
    '.rtf': 'rtf',
    '.pub': 'legacy-office', '.doc': 'legacy-office', '.ppt': 'legacy-office',
    '.glb': 'model3d', '.gltf': 'model3d', '.stl': 'model3d', '.obj': 'model3d',
    '.sqlite': 'sqlite', '.sqlite3': 'sqlite', '.db': 'sqlite',
    '.vcf': 'contact-cal', '.ics': 'contact-cal',
    '.eml': 'eml',
    '.ttf': 'font', '.otf': 'font', '.woff': 'font', '.woff2': 'font',
    '.gpx': 'gpx',
    '.mmd': 'diagram', '.mermaid': 'diagram', '.excalidraw': 'diagram'
  };

  function classifyViewerExtension(name) {
    const s = String(name || '');
    const dot = s.lastIndexOf('.');
    if (dot < 0) return 'unsupported';
    const ext = s.slice(dot).toLowerCase();
    return VIEWER_EXT_MAP[ext] || 'unsupported';
  }

  return {
    fmtSize,
    iconFor,
    escapeHTML,
    normalizeRelPath,
    srtToVtt,
    parseM3U,
    parseCSV,
    parseVCF,
    parseICS,
    parseGPXPoints,
    computeGPXStats,
    parseMarkdownBlocks,
    computeVisibleWindow,
    classifyViewerExtension,
    VIEWER_EXT_MAP
  };
});
