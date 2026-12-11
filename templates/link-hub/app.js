(function () {
  'use strict';
  var utils = window.Prompt2siteUtils;
  var avatarEl = document.getElementById('avatar');
  var titleEl = document.getElementById('site-title');
  var bioEl = document.getElementById('site-description');
  var listEl = document.getElementById('links-list');
  var vcardBtn = document.getElementById('btn-vcard');

  var ICONS = {
    mail: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6h16a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2zm0 2 8 5 8-5"/></svg>',
    web: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm0 2c1.7 0 3.2 3.1 3.5 7h-7C8.8 7.1 10.3 4 12 4zm-3.5 9h7c-.3 3.9-1.8 7-3.5 7s-3.2-3.1-3.5-7z"/></svg>',
    code: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8.7 16.3 4.4 12l4.3-4.3 1.4 1.4L7.2 12l2.9 2.9-1.4 1.4zm6.6 0-1.4-1.4 2.9-2.9-2.9-2.9 1.4-1.4L19.6 12l-4.3 4.3z"/></svg>',
    link: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M10.6 13.4a1 1 0 0 1 0-1.4l3-3a3 3 0 1 1 4.2 4.2l-2 2a3 3 0 0 1-4.2 0 1 1 0 1 1 1.4-1.4 1 1 0 0 0 1.4 0l2-2a1 1 0 0 0-1.4-1.4l-3 3a1 1 0 0 1-1.4 0z"/></svg>'
  };

  // PL-8: solo admite https:, http: y mailto:.
  function allowedHref(raw) {
    if (!raw || typeof raw !== 'string') return '';
    var s = raw.trim();
    var lower = s.toLowerCase();
    if (lower.indexOf('https://') === 0 || lower.indexOf('http://') === 0 || lower.indexOf('mailto:') === 0) {
      return s;
    }
    return '';
  }

  function iconFor(link) {
    var key = (link.icon || '').toLowerCase();
    if (ICONS[key]) return ICONS[key];
    if (String(link.url || '').toLowerCase().indexOf('mailto:') === 0) return ICONS.mail;
    if (/github|gitlab|codeberg/i.test(link.url || '')) return ICONS.code;
    return ICONS.link;
  }

  function escapeVCard(v) {
    return String(v).replace(/\\/g, '\\\\').replace(/\r?\n/g, '\\n').replace(/;/g, '\\;').replace(/,/g, '\\,');
  }

  // Genera .vcf en el navegador únicamente con los campos explícitos del archivo.
  function buildVCard(profile) {
    var lines = ['BEGIN:VCARD', 'VERSION:3.0'];
    if (profile.name) lines.push('FN:' + escapeVCard(profile.name));
    if (profile.org) lines.push('ORG:' + escapeVCard(profile.org));
    if (profile.email) lines.push('EMAIL:' + escapeVCard(profile.email));
    if (profile.phone) lines.push('TEL:' + escapeVCard(profile.phone));
    if (profile.website && allowedHref(profile.website)) lines.push('URL:' + escapeVCard(profile.website));
    lines.push('END:VCARD');
    return lines.length > 3 ? lines.join('\r\n') + '\r\n' : '';
  }

  utils.loadContent().then(async function (data) {
    var items = data.items || [];
    var linksItem = items.find(function (it) { return it.extra && it.extra.role === 'links'; }) ||
      items.find(function (it) { return /links\.json$/i.test(it.entry || ''); });
    if (!linksItem) return;

    if (linksItem.thumb) {
      avatarEl.src = linksItem.thumb;
      avatarEl.hidden = false;
      var fb = document.getElementById('avatar-fallback');
      if (fb) fb.hidden = true;
    }

    var res = await fetch(linksItem.entry);
    var profile = await res.json();
    if (profile.name) {
      titleEl.textContent = profile.name;
      document.title = profile.name;
    }
    if (profile.bio) {
      bioEl.textContent = profile.bio;
      bioEl.style.display = '';
    }
    if (profile.avatar && typeof profile.avatar === 'string' && !/^[a-z]+:/i.test(profile.avatar)) {
      avatarEl.src = 'assets/' + profile.avatar.replace(/^\.?\//, '');
      avatarEl.hidden = false;
      var fb2 = document.getElementById('avatar-fallback');
      if (fb2) fb2.hidden = true;
    }

    var links = Array.isArray(profile.links) ? profile.links : [];
    listEl.innerHTML = '';
    links.forEach(function (lk) {
      var href = allowedHref(lk.url);
      if (!href) return;
      var a = document.createElement('a');
      a.className = 'link-btn';
      a.href = href;
      if (href.toLowerCase().indexOf('mailto:') !== 0) {
        a.target = '_blank';
        a.rel = 'noopener noreferrer';
      }
      a.innerHTML = iconFor(lk) + '<span>' + utils.escapeHtml(lk.title || href) + '</span>';
      listEl.appendChild(a);
    });

    var vcf = buildVCard(profile);
    if (vcf) {
      vcardBtn.hidden = false;
      vcardBtn.addEventListener('click', function () {
        var blob = new Blob([vcf], { type: 'text/vcard;charset=utf-8' });
        var url = URL.createObjectURL(blob);
        var a = document.createElement('a');
        a.href = url;
        a.download = (profile.name ? profile.name.toLowerCase().replace(/[^a-z0-9]+/g, '-') : 'contacto') + '.vcf';
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
      });
    }
  });
})();
