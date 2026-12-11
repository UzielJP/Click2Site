(function () {
  'use strict';
  var utils = window.Prompt2siteUtils;
  var PAGE_SIZE = 100;
  var PALETTE = ['#2b8ced', '#4ac628', '#f5881f', '#1c6ac9', '#67a9f5', '#38a169', '#dd6b20', '#0284c7'];

  var datasets = [];
  var columns = [];
  var rawRows = [];
  var filteredIdx = [];
  var sortCol = -1;
  var sortAsc = true;
  var page = 0;

  var dsSelect = document.getElementById('dataset-select');
  var searchEl = document.getElementById('search-input');
  var filterColEl = document.getElementById('filter-col');
  var filterValEl = document.getElementById('filter-val');
  var exportBtn = document.getElementById('btn-export');
  var counterEl = document.getElementById('row-counter');
  var statsEl = document.getElementById('stats-grid');
  var chartTitleEl = document.getElementById('chart-title');
  var chartTypeEl = document.getElementById('chart-type');
  var chartXEl = document.getElementById('chart-x');
  var chartYEl = document.getElementById('chart-y');
  var chartBox = document.getElementById('chart-container');
  var headEl = document.getElementById('table-head');
  var bodyEl = document.getElementById('table-body');
  var pageInfoEl = document.getElementById('page-info');

  function fmtNum(n) {
    if (!isFinite(n)) return '—';
    return Math.abs(n - Math.round(n)) < 0.005
      ? Math.round(n).toLocaleString('es-AR')
      : Number(n.toFixed(2)).toLocaleString('es-AR');
  }

  function detectDelimiter(text, format) {
    if (format === 'tsv') return '\t';
    var firstLine = '';
    var inQ = false;
    for (var i = 0; i < Math.min(text.length, 4096); i++) {
      var ch = text[i];
      if (ch === '"') inQ = !inQ;
      else if ((ch === '\n' || ch === '\r') && !inQ) break;
      firstLine += ch;
    }
    var commas = (firstLine.match(/,/g) || []).length;
    var semis = (firstLine.match(/;/g) || []).length;
    var tabs = (firstLine.match(/\t/g) || []).length;
    if (tabs > commas && tabs > semis) return '\t';
    return semis > commas ? ';' : ',';
  }

  function parseDelimited(text, delim) {
    var rows = [];
    var row = [];
    var cell = '';
    var inQuotes = false;
    for (var i = 0; i < text.length; i++) {
      var ch = text[i];
      if (inQuotes) {
        if (ch === '"') {
          if (text[i + 1] === '"') { cell += '"'; i++; }
          else inQuotes = false;
        } else {
          cell += ch;
        }
      } else {
        if (ch === '"') {
          inQuotes = true;
        } else if (ch === delim) {
          row.push(cell);
          cell = '';
        } else if (ch === '\r') {
          if (text[i + 1] === '\n') i++;
          row.push(cell);
          rows.push(row);
          row = [];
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
    }
    if (cell.length > 0 || row.length > 0) {
      row.push(cell);
      rows.push(row);
    }
    if (rows.length === 0) return { cols: [], data: [] };
    var cols = rows[0].map(function (c, idx) { return c.trim() || ('Col ' + (idx + 1)); });
    var data = [];
    for (var r = 1; r < rows.length; r++) {
      if (rows[r].length === 1 && rows[r][0] === '') continue;
      data.push(rows[r]);
    }
    return { cols: cols, data: data };
  }

  function parseJSONObjects(text) {
    var parsed = JSON.parse(text);
    if (!Array.isArray(parsed) || parsed.length === 0) return { cols: [], data: [] };
    var colSet = {};
    var cols = [];
    for (var i = 0; i < Math.min(parsed.length, 500); i++) {
      var obj = parsed[i];
      if (obj && typeof obj === 'object') {
        Object.keys(obj).forEach(function (k) {
          if (!colSet[k]) { colSet[k] = true; cols.push(k); }
        });
      }
    }
    var data = parsed.map(function (obj) {
      return cols.map(function (c) {
        var v = obj && obj[c] !== undefined && obj[c] !== null ? obj[c] : '';
        return typeof v === 'object' ? JSON.stringify(v) : String(v);
      });
    });
    return { cols: cols, data: data };
  }

  function applyFilterAndSort() {
    var q = searchEl.value.trim().toLowerCase();
    var fCol = filterColEl.value === '' ? -1 : Number(filterColEl.value);
    var fVal = filterValEl.value.trim().toLowerCase();
    filterValEl.hidden = fCol < 0;

    var out = [];
    for (var i = 0; i < rawRows.length; i++) {
      var row = rawRows[i];
      if (fCol >= 0 && fVal !== '') {
        if (String(row[fCol] || '').toLowerCase().indexOf(fVal) < 0) continue;
      }
      if (q !== '') {
        var hit = false;
        for (var c = 0; c < columns.length; c++) {
          if (String(row[c] || '').toLowerCase().indexOf(q) >= 0) { hit = true; break; }
        }
        if (!hit) continue;
      }
      out.push(i);
    }
    if (sortCol >= 0) {
      out.sort(function (ia, ib) {
        var a = rawRows[ia][sortCol] || '';
        var b = rawRows[ib][sortCol] || '';
        var na = Number(a);
        var nb = Number(b);
        var cmp = (!isNaN(na) && !isNaN(nb) && a !== '' && b !== '')
          ? (na - nb)
          : String(a).localeCompare(String(b));
        return sortAsc ? cmp : -cmp;
      });
    }
    filteredIdx = out;
    page = 0;
    renderStats();
    renderChart();
    renderTablePage();
  }

  function renderStats() {
    statsEl.innerHTML = '';
    var targetCol = Number(chartYEl.value);
    if (isNaN(targetCol) || targetCol < 0 || targetCol >= columns.length) targetCol = 0;

    var count = 0, sum = 0, min = Infinity, max = -Infinity;
    for (var i = 0; i < filteredIdx.length; i++) {
      var raw = rawRows[filteredIdx[i]][targetCol];
      if (raw === '' || raw === undefined) continue;
      var num = Number(raw);
      if (!isNaN(num)) {
        count++;
        sum += num;
        if (num < min) min = num;
        if (num > max) max = num;
      }
    }

    var kpis = count > 0
      ? [
          { label: 'Promedio (' + columns[targetCol] + ')', value: fmtNum(sum / count) },
          { label: 'Máximo', value: fmtNum(max) },
          { label: 'Mínimo', value: fmtNum(min) },
          { label: 'Filas', value: filteredIdx.length.toLocaleString('es-AR') }
        ]
      : [
          { label: 'Columnas', value: String(columns.length) },
          { label: 'Filas visibles', value: filteredIdx.length.toLocaleString('es-AR') },
          { label: 'Total filas', value: rawRows.length.toLocaleString('es-AR') }
        ];

    kpis.forEach(function (k) {
      var card = document.createElement('div');
      card.className = 'stat-card';
      card.innerHTML = '<h3>' + utils.escapeHtml(k.label) + '</h3><div class="stat-value">' + utils.escapeHtml(k.value) + '</div>';
      statsEl.appendChild(card);
    });
  }

  function renderChart() {
    var xi = Number(chartXEl.value);
    var yi = Number(chartYEl.value);
    var type = chartTypeEl.value;
    if (chartTitleEl && columns[xi] && columns[yi]) {
      chartTitleEl.textContent = columns[yi] + ' por ' + columns[xi];
    }
    if (isNaN(xi) || isNaN(yi) || filteredIdx.length === 0) {
      chartBox.innerHTML = '<p class="muted">Sin datos numéricos para graficar.</p>';
      return;
    }
    var agg = {};
    var order = [];
    for (var i = 0; i < filteredIdx.length; i++) {
      var row = rawRows[filteredIdx[i]];
      var label = String(row[xi] || '(vacío)');
      var val = Number(row[yi]);
      if (isNaN(val)) continue;
      if (agg[label] === undefined) { agg[label] = 0; order.push(label); }
      agg[label] += val;
    }
    var points = order.slice(0, 10).map(function (k) { return { label: k, value: agg[k] }; });
    if (points.length === 0) {
      chartBox.innerHTML = '<p class="muted">La columna Y seleccionada no es numérica.</p>';
      return;
    }
    var W = 520, H = 260, pad = 28, bottomPad = 34;
    var maxV = Math.max.apply(null, points.map(function (p) { return Math.abs(p.value); })) || 1;
    var svg = '';

    if (type === 'pie') {
      var total = points.reduce(function (acc, p) { return acc + Math.max(0, p.value); }, 0) || 1;
      var cx = 125, cy = 125, r = 92, angle = 0;
      svg = '<svg viewBox="0 0 ' + W + ' ' + H + '">';
      points.forEach(function (p, idx) {
        var frac = Math.max(0, p.value) / total;
        var a2 = angle + frac * Math.PI * 2;
        var x1 = cx + r * Math.cos(angle), y1 = cy + r * Math.sin(angle);
        var x2 = cx + r * Math.cos(a2), y2 = cy + r * Math.sin(a2);
        var large = frac > 0.5 ? 1 : 0;
        var col = PALETTE[idx % PALETTE.length];
        svg += '<path d="M ' + cx + ' ' + cy + ' L ' + x1 + ' ' + y1 + ' A ' + r + ' ' + r + ' 0 ' + large + ' 1 ' + x2 + ' ' + y2 + ' Z" fill="' + col + '" stroke="#fff" stroke-width="1.5"><title>' + utils.escapeHtml(p.label + ': ' + fmtNum(p.value)) + '</title></path>';
        svg += '<rect x="242" y="' + (18 + idx * 21) + '" width="12" height="12" rx="3" fill="' + col + '"></rect>';
        svg += '<text x="260" y="' + (28 + idx * 21) + '" fill="currentColor" font-size="11">' + utils.escapeHtml(p.label.slice(0, 22) + ' (' + fmtNum(p.value) + ')') + '</text>';
        angle = a2;
      });
      svg += '</svg>';
    } else if (type === 'line') {
      var stepX = points.length > 1 ? (W - pad * 2) / (points.length - 1) : 0;
      var coords = points.map(function (p, idx) {
        var x = pad + idx * stepX;
        var y = H - bottomPad - (Math.max(0, p.value) / maxV) * (H - pad - bottomPad);
        return x.toFixed(1) + ',' + y.toFixed(1);
      }).join(' ');
      svg = '<svg viewBox="0 0 ' + W + ' ' + H + '">' +
        '<line x1="' + pad + '" y1="' + (H - bottomPad) + '" x2="' + (W - pad) + '" y2="' + (H - bottomPad) + '" stroke="#9eb5ce" stroke-width="1.5"/>' +
        '<polyline fill="none" stroke="#1b6ec2" stroke-width="3" points="' + coords + '"></polyline>';
      points.forEach(function (p, idx) {
        var x = pad + idx * stepX;
        var y = H - bottomPad - (Math.max(0, p.value) / maxV) * (H - pad - bottomPad);
        svg += '<circle cx="' + x + '" cy="' + y + '" r="4.5" fill="#46a4fa" stroke="#0f4c9c" stroke-width="1.5"><title>' + utils.escapeHtml(p.label + ': ' + fmtNum(p.value)) + '</title></circle>';
        svg += '<text x="' + x + '" y="' + (H - 12) + '" text-anchor="middle" fill="currentColor" font-size="11">' + utils.escapeHtml(p.label.slice(0, 9)) + '</text>';
      });
      svg += '</svg>';
    } else {
      var slotW = (W - pad * 2) / points.length;
      var barW = Math.max(18, Math.min(48, slotW - 12));
      svg = '<svg viewBox="0 0 ' + W + ' ' + H + '">' +
        '<defs><linearGradient id="aeroBarGrad" x1="0" y1="0" x2="0" y2="1">' +
          '<stop offset="0%" stop-color="#69bfff"/><stop offset="48%" stop-color="#2a87ec"/><stop offset="100%" stop-color="#1464c2"/>' +
        '</linearGradient></defs>' +
        '<line x1="' + pad + '" y1="' + (H - bottomPad) + '" x2="' + (W - pad) + '" y2="' + (H - bottomPad) + '" stroke="#9eb5ce" stroke-width="1.5"/>';
      points.forEach(function (p, idx) {
        var bh = Math.max(8, (Math.max(0, p.value) / maxV) * (H - pad - bottomPad));
        var x = pad + idx * slotW + (slotW - barW) / 2;
        var y = H - bottomPad - bh;
        svg += '<rect x="' + x.toFixed(1) + '" y="' + y.toFixed(1) + '" width="' + barW.toFixed(1) + '" height="' + bh.toFixed(1) + '" rx="5" fill="url(#aeroBarGrad)" stroke="#0f50a4" stroke-width="1"><title>' + utils.escapeHtml(p.label + ': ' + fmtNum(p.value)) + '</title></rect>';
        svg += '<text x="' + (x + barW / 2).toFixed(1) + '" y="' + (H - 12) + '" text-anchor="middle" fill="currentColor" font-size="11">' + utils.escapeHtml(p.label.slice(0, 8)) + '</text>';
      });
      svg += '</svg>';
    }
    chartBox.innerHTML = svg;
  }

  function renderTableHead() {
    var tr = document.createElement('tr');
    columns.forEach(function (col, idx) {
      var th = document.createElement('th');
      th.textContent = col + (sortCol === idx ? (sortAsc ? ' ▴' : ' ▾') : '');
      th.tabIndex = 0;
      th.addEventListener('click', function () {
        if (sortCol === idx) sortAsc = !sortAsc;
        else { sortCol = idx; sortAsc = true; }
        renderTableHead();
        applyFilterAndSort();
      });
      tr.appendChild(th);
    });
    headEl.innerHTML = '';
    headEl.appendChild(tr);
  }

  function renderTablePage() {
    var totalPages = Math.max(1, Math.ceil(filteredIdx.length / PAGE_SIZE));
    if (page >= totalPages) page = totalPages - 1;
    var start = page * PAGE_SIZE;
    var end = Math.min(filteredIdx.length, start + PAGE_SIZE);
    var frag = document.createDocumentFragment();
    for (var i = start; i < end; i++) {
      var tr = document.createElement('tr');
      var row = rawRows[filteredIdx[i]];
      for (var c = 0; c < columns.length; c++) {
        var td = document.createElement('td');
        td.textContent = row[c] !== undefined ? row[c] : '';
        tr.appendChild(td);
      }
      frag.appendChild(tr);
    }
    bodyEl.innerHTML = '';
    bodyEl.appendChild(frag);
    counterEl.textContent = filteredIdx.length > 0
      ? ('Mostrando ' + (start + 1) + '–' + end + ' de ' + filteredIdx.length.toLocaleString('es-AR'))
      : 'Sin resultados';
    pageInfoEl.textContent = 'Pág. ' + (page + 1) + '/' + totalPages;
  }

  function exportFilteredCSV() {
    if (columns.length === 0) return;
    function escCSV(v) {
      var s = String(v == null ? '' : v);
      return /[",\n\r]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
    }
    var lines = [columns.map(escCSV).join(',')];
    for (var i = 0; i < filteredIdx.length; i++) {
      var r = rawRows[filteredIdx[i]];
      lines.push(columns.map(function (_, c) { return escCSV(r[c]); }).join(','));
    }
    var blob = new Blob([lines.join('\r\n')], { type: 'text/csv;charset=utf-8' });
    var url = URL.createObjectURL(blob);
    var a = document.createElement('a');
    a.href = url;
    a.download = 'datos-filtrados.csv';
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  }

  async function loadDataset(idx) {
    var ds = datasets[idx];
    if (!ds) return;
    var res = await fetch(ds.entry);
    var text = await res.text();
    var fmt = (ds.extra && ds.extra.format) || 'csv';
    var parsed = fmt === 'json' ? parseJSONObjects(text) : parseDelimited(text, detectDelimiter(text, fmt));
    columns = parsed.cols;
    rawRows = parsed.data;
    sortCol = -1;

    filterColEl.innerHTML = '<option value="">Filtrar columna ▾</option>';
    chartXEl.innerHTML = '';
    chartYEl.innerHTML = '';
    var firstNumCol = -1;
    columns.forEach(function (c, i) {
      filterColEl.innerHTML += '<option value="' + i + '">' + utils.escapeHtml(c) + '</option>';
      chartXEl.innerHTML += '<option value="' + i + '">' + utils.escapeHtml(c) + '</option>';
      chartYEl.innerHTML += '<option value="' + i + '">' + utils.escapeHtml(c) + '</option>';
      if (firstNumCol < 0 && rawRows.length > 0 && rawRows[0][i] !== '' && !isNaN(Number(rawRows[0][i]))) {
        firstNumCol = i;
      }
    });
    if (firstNumCol >= 0) chartYEl.value = String(firstNumCol);
    else if (columns.length > 1) chartYEl.value = '1';

    renderTableHead();
    applyFilterAndSort();
  }

  dsSelect.addEventListener('change', function () { loadDataset(Number(dsSelect.value)); });
  searchEl.addEventListener('input', applyFilterAndSort);
  filterColEl.addEventListener('change', applyFilterAndSort);
  filterValEl.addEventListener('input', applyFilterAndSort);
  chartTypeEl.addEventListener('change', renderChart);
  chartXEl.addEventListener('change', renderChart);
  chartYEl.addEventListener('change', function () { renderStats(); renderChart(); });
  if (exportBtn) exportBtn.addEventListener('click', exportFilteredCSV);
  document.getElementById('prev-page').addEventListener('click', function () { if (page > 0) { page--; renderTablePage(); } });
  document.getElementById('next-page').addEventListener('click', function () {
    if ((page + 1) * PAGE_SIZE < filteredIdx.length) { page++; renderTablePage(); }
  });

  utils.loadContent().then(function (data) {
    datasets = data.items || [];
    dsSelect.innerHTML = '';
    datasets.forEach(function (d, i) {
      var opt = document.createElement('option');
      opt.value = String(i);
      opt.textContent = d.name;
      dsSelect.appendChild(opt);
    });
    dsSelect.hidden = datasets.length <= 1;
    if (datasets.length > 0) loadDataset(0);
  });
})();
