(function () {
  const titleEl = document.getElementById('site-title');
  const descEl = document.getElementById('site-description');
  const filterEl = document.getElementById('file-filter');
  const treeEl = document.getElementById('file-tree');
  const pathEl = document.getElementById('current-path');
  const langEl = document.getElementById('current-lang');
  const copyBtn = document.getElementById('copy-code');
  const codeViewEl = document.getElementById('code-view');
  const previewToggleBtn = document.getElementById('preview-toggle');
  const previewPane = document.getElementById('preview-pane');
  const previewFrame = document.getElementById('preview-frame');
  const refreshPreviewBtn = document.getElementById('refresh-preview');

  const KEYWORDS = {
    javascript: /\b(async|await|break|case|catch|class|const|continue|default|delete|do|else|export|extends|false|finally|for|from|function|if|import|in|instanceof|let|new|null|of|return|static|super|switch|this|throw|true|try|typeof|undefined|var|void|while|yield)\b/g,
    typescript: /\b(any|as|async|await|boolean|break|case|catch|class|const|continue|default|else|enum|export|extends|false|finally|for|from|function|if|implements|import|in|interface|let|namespace|new|null|number|private|protected|public|readonly|return|string|super|switch|this|throw|true|try|type|typeof|undefined|unknown|var|void|while)\b/g,
    go: /\b(break|case|chan|const|continue|default|defer|else|fallthrough|for|func|go|goto|if|import|interface|map|nil|package|range|return|select|struct|switch|true|false|type|var)\b/g,
    python: /\b(and|as|assert|async|await|break|class|continue|def|del|elif|else|except|False|finally|for|from|global|if|import|in|is|lambda|None|nonlocal|not|or|pass|raise|return|True|try|while|with|yield)\b/g,
    rust: /\b(as|async|await|break|const|continue|crate|else|enum|extern|false|fn|for|if|impl|in|let|loop|match|mod|move|mut|pub|ref|return|self|Self|static|struct|super|trait|true|type|unsafe|use|where|while)\b/g,
    sql: /\b(SELECT|FROM|WHERE|JOIN|LEFT|RIGHT|INNER|OUTER|ON|GROUP|BY|ORDER|LIMIT|INSERT|INTO|VALUES|UPDATE|SET|DELETE|CREATE|TABLE|ALTER|DROP|AS|AND|OR|NOT|NULL|PRIMARY|KEY|FOREIGN|INDEX|DISTINCT|UNION)\b/gi,
    bash: /\b(if|then|else|elif|fi|for|in|do|done|while|case|esac|function|local|export|return|exit|echo|set)\b/g,
    c: /\b(auto|break|case|char|const|continue|default|do|double|else|enum|extern|float|for|goto|if|int|long|register|return|short|signed|sizeof|static|struct|switch|typedef|union|unsigned|void|volatile|while)\b/g,
    cpp: /\b(auto|bool|break|case|catch|char|class|const|constexpr|continue|default|delete|do|double|else|enum|explicit|false|float|for|if|inline|int|long|namespace|new|nullptr|operator|private|protected|public|return|short|sizeof|static|struct|switch|template|this|throw|true|try|typedef|typename|using|virtual|void|while)\b/g,
    java: /\b(abstract|boolean|break|byte|case|catch|char|class|continue|default|do|double|else|enum|extends|false|final|finally|float|for|if|implements|import|instanceof|int|interface|long|new|null|package|private|protected|public|return|short|static|super|switch|this|throw|throws|true|try|void|while)\b/g,
    css: /\b(display|position|color|background|margin|padding|border|flex|grid|font|width|height|max-width|min-height|gap|align-items|justify-content|overflow|cursor|transition|transform|z-index|media|keyframes|import)\b/g
  };

  let allFiles = [];
  let currentFile = null;
  let currentText = '';
  const textCache = new Map();

  function highlightLine(raw, lang) {
    const esc = window.P2S.escapeHtml(raw);
    if (lang === 'html' || lang === 'xml') {
      return esc
        .replace(/(&lt;!--[\s\S]*?--&gt;)/g, '<span class="tok-com">$1</span>')
        .replace(/(&lt;\/?[a-zA-Z0-9:-]+)/g, '<span class="tok-tag">$1</span>');
    }
    if (lang === 'json') {
      return esc
        .replace(/(&quot;[^&]*?&quot;)(\s*:)/g, '<span class="tok-tag">$1</span>$2')
        .replace(/:\s*(&quot;[^&]*?&quot;)/g, ': <span class="tok-str">$1</span>')
        .replace(/\b(true|false|null)\b/g, '<span class="tok-kw">$1</span>')
        .replace(/\b(-?\d+(?:\.\d+)?)\b/g, '<span class="tok-num">$1</span>');
    }
    const placeholders = [];
    const encodeIdx = (n) => {
      let out = '';
      let v = n;
      do {
        out = String.fromCharCode(65 + (v % 26)) + out;
        v = Math.floor(v / 26) - 1;
      } while (v >= 0);
      return out;
    };
    const decodeIdx = (s) => {
      let n = 0;
      for (let i = 0; i < s.length; i++) n = n * 26 + (s.charCodeAt(i) - 64);
      return n - 1;
    };
    const stash = (cls, match) => {
      const idx = placeholders.length;
      placeholders.push('<span class="' + cls + '">' + match + '</span>');
      return '\u0001' + encodeIdx(idx) + '\u0002';
    };
    let s = esc;
    // Comentarios de línea.
    if (lang === 'python' || lang === 'bash' || lang === 'yaml' || lang === 'toml') {
      s = s.replace(/(#.*)$/, (m) => stash('tok-com', m));
    } else if (lang === 'sql') {
      s = s.replace(/(--.*)$/, (m) => stash('tok-com', m));
    } else {
      s = s.replace(/(\/\/.*)$/, (m) => stash('tok-com', m));
    }
    // Cadenas.
    s = s.replace(/(&quot;(?:\\.|[^&]|&(?!quot;))*?&quot;|&#39;(?:\\.|[^&]|&(?!#39;))*?&#39;|`[^`]*?`)/g, (m) => stash('tok-str', m));
    // Números (no toca placeholders alfabéticos).
    s = s.replace(/\b(\d+(?:\.\d+)?)\b/g, '<span class="tok-num">$1</span>');
    // Palabras clave del lenguaje.
    const kwRe = KEYWORDS[lang];
    if (kwRe) {
      s = s.replace(kwRe, '<span class="tok-kw">$1</span>');
    }
    return s.replace(/\u0001([A-Z]+)\u0002/g, (_, key) => placeholders[decodeIdx(key)]);
  }

  function renderCode(text, lang) {
    const lines = text.replace(/\r\n/g, '\n').split('\n');
    const html = lines.map((line, i) =>
      '<div class="code-line"><span class="ln">' + (i + 1) + '</span><span>' + (highlightLine(line, lang) || ' ') + '</span></div>'
    ).join('');
    codeViewEl.innerHTML = '<code>' + html + '</code>';
  }

  async function fetchFileText(item) {
    if (textCache.has(item.entry)) return textCache.get(item.entry);
    const resp = await fetch(item.entry);
    if (!resp.ok) throw new Error('HTTP ' + resp.status);
    const txt = await resp.text();
    textCache.set(item.entry, txt);
    return txt;
  }

  async function selectFile(item) {
    currentFile = item;
    const rel = (item.extra && item.extra.path) || item.name || item.entry;
    const lang = (item.extra && item.extra.language) || 'text';
    pathEl.textContent = rel;
    langEl.textContent = lang;
    treeEl.querySelectorAll('.tree-file').forEach((b) => {
      b.classList.toggle('active', b.dataset.entry === item.entry);
    });
    try {
      currentText = await fetchFileText(item);
      renderCode(currentText, lang);
    } catch (err) {
      currentText = '';
      codeViewEl.innerHTML = '<code>No se pudo leer el archivo: ' + window.P2S.escapeHtml(err.message) + '</code>';
    }
  }

  function renderTree(query) {
    const q = (query || '').trim().toLowerCase();
    treeEl.innerHTML = '';
    const groups = new Map();
    allFiles.forEach((it) => {
      const rel = (it.extra && it.extra.path) || it.name || it.entry;
      if (q && !rel.toLowerCase().includes(q)) return;
      const slash = rel.lastIndexOf('/');
      const dir = slash >= 0 ? rel.slice(0, slash) : '.';
      if (!groups.has(dir)) groups.set(dir, []);
      groups.get(dir).push({ item: it, base: slash >= 0 ? rel.slice(slash + 1) : rel });
    });
    Array.from(groups.keys()).sort().forEach((dir) => {
      if (dir !== '.') {
        const dEl = document.createElement('div');
        dEl.className = 'tree-dir';
        dEl.textContent = '▾ ' + dir;
        treeEl.appendChild(dEl);
      } else {
        const dEl = document.createElement('div');
        dEl.className = 'tree-dir';
        dEl.textContent = '▾ ' + (titleEl.textContent || 'archivos');
        treeEl.appendChild(dEl);
      }
      groups.get(dir).forEach(({ item, base }) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'tree-file' + (currentFile && currentFile.entry === item.entry ? ' active' : '');
        btn.dataset.entry = item.entry;
        btn.textContent = base;
        btn.title = (item.extra && item.extra.path) || base;
        btn.addEventListener('click', () => selectFile(item));
        treeEl.appendChild(btn);
      });
    });
  }

  async function renderWebPreview() {
    const htmlItems = allFiles.filter((f) => ((f.extra && f.extra.language) || '') === 'html');
    const cssItems = allFiles.filter((f) => ((f.extra && f.extra.language) || '') === 'css');
    const jsItems = allFiles.filter((f) => ((f.extra && f.extra.language) || '') === 'javascript');

    let baseHtml = '<!doctype html><html><head><meta charset="utf-8"></head><body><div id="app"></div></body></html>';
    if (htmlItems.length > 0) {
      const preferred = htmlItems.find((f) => /index\.html?$/i.test(f.entry)) || htmlItems[0];
      baseHtml = await fetchFileText(preferred);
    }
    const styles = (await Promise.all(cssItems.map(fetchFileText))).join('\n');
    const scripts = (await Promise.all(jsItems.map(fetchFileText))).join('\n');

    let doc = baseHtml;
    if (styles) {
      const styleTag = '<style>\n' + styles + '\n</style>';
      doc = doc.includes('</head>') ? doc.replace('</head>', styleTag + '</head>') : styleTag + doc;
    }
    if (scripts) {
      const scriptTag = '<script>\n' + scripts.replace(/<\/script>/gi, '<\\/script>') + '\n</script>';
      doc = doc.includes('</body>') ? doc.replace('</body>', scriptTag + '</body>') : doc + scriptTag;
    }
    // Garantizar aislamiento del iframe sin acceso al origen principal.
    previewFrame.setAttribute('sandbox', 'allow-scripts');
    previewFrame.srcdoc = doc;
  }

  copyBtn.addEventListener('click', () => {
    if (!currentText) return;
    navigator.clipboard.writeText(currentText).then(() => {
      copyBtn.textContent = 'Copiado';
      setTimeout(() => { copyBtn.textContent = 'Copiar código'; }, 1400);
    });
  });

  filterEl.addEventListener('input', () => renderTree(filterEl.value));
  previewToggleBtn.addEventListener('click', () => {
    const show = previewPane.classList.toggle('hidden');
    if (!show) renderWebPreview();
  });
  refreshPreviewBtn.addEventListener('click', renderWebPreview);

  window.P2S.initTheme();
  window.P2S.loadContent().then((content) => {
    titleEl.textContent = content.title || 'Visor de código';
    descEl.textContent = content.description || '';
    document.title = titleEl.textContent;
    allFiles = content.items || [];
    const hasWebPreview = allFiles.some((f) => {
      const l = (f.extra && f.extra.language) || '';
      return l === 'html' || l === 'css' || l === 'javascript';
    });
    if (hasWebPreview) {
      previewToggleBtn.classList.remove('hidden');
      previewPane.classList.remove('hidden');
      renderWebPreview();
    }
    renderTree('');
    if (allFiles.length > 0) selectFile(allFiles[0]);
  });
})();
