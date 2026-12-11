/* Utilidades compartidas para los templates de prompt2site */
(function (global) {
  'use strict';

  function escapeHtml(str) {
    if (str === null || str === undefined) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  // sanitizeUrl bloquea esquemas peligrosos (javascript:, vbscript:, data:text/html,
  // incluso con espacios, mayúsculas o entidades HTML) en enlaces e imágenes (PL-1).
  function sanitizeUrl(rawUrl, isImage) {
    if (!rawUrl) return '#';
    var decoded = String(rawUrl)
      .replace(/&#x([0-9a-f]+);?/gi, function (_, hex) { return String.fromCharCode(parseInt(hex, 16)); })
      .replace(/&#(\d+);?/g, function (_, dec) { return String.fromCharCode(parseInt(dec, 10)); })
      .replace(/[\u0000-\u0020]+/g, '')
      .trim();
    var lower = decoded.toLowerCase();
    if (lower.indexOf('javascript:') === 0 || lower.indexOf('vbscript:') === 0) {
      return '#';
    }
    if (lower.indexOf('data:') === 0) {
      if (isImage && /^data:image\/(?:png|jpeg|jpg|gif|webp|avif);base64,/i.test(lower)) {
        return String(rawUrl).trim();
      }
      return '#';
    }
    if (/^[a-z][a-z0-9+.-]*:/i.test(lower)) {
      if (lower.indexOf('http://') === 0 || lower.indexOf('https://') === 0 || lower.indexOf('mailto:') === 0) {
        return String(rawUrl).trim();
      }
      return '#';
    }
    return String(rawUrl).trim();
  }

  function formatBytes(bytes) {
    var b = Number(bytes);
    if (!b || b <= 0) return '';
    var units = ['B', 'KB', 'MB', 'GB', 'TB'];
    var i = 0;
    while (b >= 1024 && i < units.length - 1) {
      b /= 1024;
      i++;
    }
    return (i === 0 ? b : b.toFixed(1)) + ' ' + units[i];
  }

  function applyTheme(theme) {
    var root = document.documentElement;
    if (theme === 'dark' || theme === 'light') {
      root.setAttribute('data-theme', theme);
    } else {
      root.removeAttribute('data-theme');
    }
    var btn = document.getElementById('theme-toggle');
    if (btn) {
      var isDark = root.getAttribute('data-theme') === 'dark' ||
        (!root.getAttribute('data-theme') && window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
      btn.textContent = isDark ? '☀️ Claro' : '🌙 Oscuro';
      btn.setAttribute('aria-label', isDark ? 'Cambiar a modo claro' : 'Cambiar a modo oscuro');
    }
  }

  function initTheme(defaultTheme) {
    var saved = null;
    try {
      saved = localStorage.getItem('prompt2site-theme');
    } catch (_) {}
    var initial = saved || defaultTheme || 'auto';
    applyTheme(initial);

    var btn = document.getElementById('theme-toggle');
    if (btn && !btn.dataset.p2sThemeBound) {
      btn.dataset.p2sThemeBound = '1';
      btn.addEventListener('click', function () {
        var root = document.documentElement;
        var current = root.getAttribute('data-theme');
        var isDark = current === 'dark' ||
          (!current && window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
        var next = isDark ? 'light' : 'dark';
        try {
          localStorage.setItem('prompt2site-theme', next);
        } catch (_) {}
        applyTheme(next);
      });
    }
  }

  async function loadContent() {
    var res = await fetch('./content.json', { cache: 'no-cache' });
    if (!res.ok) {
      throw new Error('No se pudo cargar content.json (HTTP ' + res.status + ')');
    }
    var data = await res.json();
    if (data.title) {
      document.title = data.title;
      var titleEl = document.getElementById('site-title');
      if (titleEl) titleEl.textContent = data.title;
    }
    var descEl = document.getElementById('site-description');
    if (descEl) {
      descEl.textContent = data.description || '';
      descEl.style.display = data.description ? '' : 'none';
    }
    initTheme(data.theme || 'auto');
    return data;
  }

  function splitTableRow(line) {
    var s = line.trim();
    if (s.charAt(0) === '|') s = s.slice(1);
    if (s.charAt(s.length - 1) === '|') s = s.slice(0, -1);
    return s.split('|').map(function (c) { return c.trim(); });
  }

  function isTableSeparator(line) {
    var trimmed = line.trim();
    if (trimmed.indexOf('|') < 0 && trimmed.indexOf('-') < 0) return false;
    var cells = splitTableRow(trimmed);
    if (cells.length === 0) return false;
    for (var i = 0; i < cells.length; i++) {
      if (!/^:?-{3,}:?$/.test(cells[i])) return false;
    }
    return true;
  }

  // Parser de Markdown a HTML seguro (sin dependencias externas, con tablas GFM
  // y bloqueo estricto de URLs javascript:).
  function parseMarkdown(md) {
    if (!md) return '';
    var lines = String(md).replace(/\r\n/g, '\n').split('\n');
    var html = [];
    var inCode = false;
    var codeBuf = [];
    var listType = null;

    function closeList() {
      if (listType) {
        html.push('</' + listType + '>');
        listType = null;
      }
    }

    function inlineFormat(text) {
      var s = escapeHtml(text);
      // Imágenes ![alt](src)
      s = s.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, function (_, alt, url) {
        var safe = escapeHtml(sanitizeUrl(url, true));
        return '<img src="' + safe + '" alt="' + alt + '" loading="lazy">';
      });
      // Enlaces [texto](url)
      s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, function (_, label, url) {
        var safe = escapeHtml(sanitizeUrl(url, false));
        if (safe === '#') {
          return '<span class="blocked-link">' + label + '</span>';
        }
        return '<a href="' + safe + '" target="_blank" rel="noopener noreferrer">' + label + '</a>';
      });
      // Código inline `code`
      s = s.replace(/`([^`]+)`/g, '<code>$1</code>');
      // Negrita **texto**
      s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
      // Cursiva *texto*
      s = s.replace(/\*([^*]+)\*/g, '<em>$1</em>');
      return s;
    }

    for (var i = 0; i < lines.length; i++) {
      var line = lines[i];
      if (line.trim().indexOf('```') === 0) {
        closeList();
        if (!inCode) {
          inCode = true;
          codeBuf = [];
        } else {
          html.push('<pre><code>' + escapeHtml(codeBuf.join('\n')) + '</code></pre>');
          inCode = false;
        }
        continue;
      }
      if (inCode) {
        codeBuf.push(line);
        continue;
      }

      var trimmed = line.trim();
      if (!trimmed) {
        closeList();
        continue;
      }

      // Tablas GFM: fila de encabezado + separador | --- | --- |
      if (trimmed.indexOf('|') >= 0 && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
        closeList();
        var headers = splitTableRow(trimmed);
        var aligns = splitTableRow(lines[i + 1]).map(function (sep) {
          var left = sep.charAt(0) === ':';
          var right = sep.charAt(sep.length - 1) === ':';
          if (left && right) return 'center';
          if (right) return 'right';
          return '';
        });
        html.push('<div class="table-wrap"><table><thead><tr>');
        for (var h = 0; h < headers.length; h++) {
          var aAttr = aligns[h] ? ' style="text-align:' + aligns[h] + '"' : '';
          html.push('<th' + aAttr + '>' + inlineFormat(headers[h]) + '</th>');
        }
        html.push('</tr></thead><tbody>');
        i += 2;
        while (i < lines.length && lines[i].trim() !== '' && lines[i].indexOf('|') >= 0) {
          var cols = splitTableRow(lines[i]);
          html.push('<tr>');
          for (var c = 0; c < headers.length; c++) {
            var caAttr = aligns[c] ? ' style="text-align:' + aligns[c] + '"' : '';
            html.push('<td' + caAttr + '>' + inlineFormat(cols[c] || '') + '</td>');
          }
          html.push('</tr>');
          i++;
        }
        html.push('</tbody></table></div>');
        i--; // compensar incremento del for
        continue;
      }

      var hMatch = trimmed.match(/^(#{1,6})\s+(.*)$/);
      if (hMatch) {
        closeList();
        var level = hMatch[1].length;
        html.push('<h' + level + '>' + inlineFormat(hMatch[2]) + '</h' + level + '>');
        continue;
      }

      if (/^---+$/.test(trimmed) || /^\*\*\*+$/.test(trimmed)) {
        closeList();
        html.push('<hr>');
        continue;
      }

      var ulMatch = trimmed.match(/^[-*+]\s+(.*)$/);
      if (ulMatch) {
        if (listType !== 'ul') {
          closeList();
          listType = 'ul';
          html.push('<ul>');
        }
        html.push('<li>' + inlineFormat(ulMatch[1]) + '</li>');
        continue;
      }

      var olMatch = trimmed.match(/^\d+\.\s+(.*)$/);
      if (olMatch) {
        if (listType !== 'ol') {
          closeList();
          listType = 'ol';
          html.push('<ol>');
        }
        html.push('<li>' + inlineFormat(olMatch[1]) + '</li>');
        continue;
      }

      var bqMatch = trimmed.match(/^>\s?(.*)$/);
      if (bqMatch) {
        closeList();
        html.push('<blockquote>' + inlineFormat(bqMatch[1]) + '</blockquote>');
        continue;
      }

      closeList();
      html.push('<p>' + inlineFormat(trimmed) + '</p>');
    }

    closeList();
    if (inCode) {
      html.push('<pre><code>' + escapeHtml(codeBuf.join('\n')) + '</code></pre>');
    }
    return html.join('\n');
  }

  var api = {
    escapeHtml: escapeHtml,
    sanitizeUrl: sanitizeUrl,
    formatBytes: formatBytes,
    initTheme: initTheme,
    applyTheme: applyTheme,
    loadContent: loadContent,
    parseMarkdown: parseMarkdown,
    renderMarkdown: parseMarkdown
  };

  global.Prompt2siteUtils = api;
  global.P2S = api;
})(typeof window !== 'undefined' ? window : globalThis);
