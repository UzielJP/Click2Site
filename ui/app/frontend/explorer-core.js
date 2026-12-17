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
    const re = /<(?:trkpt|wpt|rtept)\b[^>]*\blat="([^"]+)"[^>]*\blon="([^"]+)"/gi;
    let m;
    while ((m = re.exec(String(xmlText || ''))) !== null) {
      const lat = Number(m[1]);
      const lon = Number(m[2]);
      if (Number.isFinite(lat) && Number.isFinite(lon)) {
        pts.push({ lat, lon });
      }
    }
    return pts;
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
    '.txt': 'text', '.log': 'text', '.js': 'text', '.ts': 'text', '.go': 'text', '.py': 'text', '.css': 'text', '.xml': 'text', '.yml': 'text', '.yaml': 'text', '.ini': 'text', '.sh': 'text', '.sql': 'text', '.c': 'text', '.h': 'text', '.rs': 'text', '.java': 'text', '.kt': 'text', '.m3u': 'text', '.m3u8': 'text', '.srt': 'text', '.vtt': 'text',
    '.md': 'markdown', '.markdown': 'markdown',
    '.json': 'json', '.jsonl': 'json',
    '.csv': 'csv', '.tsv': 'csv',
    '.pdf': 'pdf',
    '.mp3': 'audio', '.wav': 'audio', '.ogg': 'audio', '.oga': 'audio', '.m4a': 'audio', '.flac': 'audio', '.aac': 'audio', '.opus': 'audio',
    '.mp4': 'video', '.webm': 'video', '.ogv': 'video', '.mov': 'video', '.mkv': 'video',
    '.html': 'isolated-web', '.htm': 'isolated-web', '.svg': 'isolated-web',
    '.zip': 'archive', '.tar': 'archive', '.gz': 'archive', '.tgz': 'archive',
    '.apk': 'apk',
    '.epub': 'epub',
    '.cbz': 'cbz',
    '.xlsx': 'xlsx',
    '.docx': 'docx',
    '.pptx': 'pptx',
    '.vcf': 'contact-cal', '.ics': 'contact-cal',
    '.eml': 'eml',
    '.ttf': 'font', '.otf': 'font', '.woff': 'font', '.woff2': 'font',
    '.gpx': 'gpx'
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
    computeVisibleWindow,
    classifyViewerExtension,
    VIEWER_EXT_MAP
  };
});
