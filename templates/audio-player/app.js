(function () {
  'use strict';
  var utils = window.Prompt2siteUtils;
  var audio = document.getElementById('audio-el');
  var playlistEl = document.getElementById('playlist');
  var titleEl = document.getElementById('current-title');
  var warnEl = document.getElementById('format-warning');
  var playBtn = document.getElementById('btn-play');
  var prevBtn = document.getElementById('btn-prev');
  var nextBtn = document.getElementById('btn-next');
  var shareBtn = document.getElementById('btn-share');
  var seekBar = document.getElementById('seek-bar');
  var curTimeEl = document.getElementById('time-current');
  var totTimeEl = document.getElementById('time-total');
  var canvas = document.getElementById('waveform');
  var ctx2d = canvas.getContext('2d');
  var albumDlBtn = document.getElementById('download-album');

  var tracks = [];
  var currentIndex = -1;
  var waveCache = {};
  var audioCtx = null;

  var mimeByExt = {
    '.mp3': 'audio/mpeg',
    '.wav': 'audio/wav',
    '.ogg': 'audio/ogg',
    '.opus': 'audio/ogg; codecs=opus',
    '.flac': 'audio/flac',
    '.m4a': 'audio/mp4',
    '.aac': 'audio/aac'
  };

  function fmtTime(sec) {
    if (!isFinite(sec) || sec < 0) return '0:00';
    var m = Math.floor(sec / 60);
    var s = Math.floor(sec % 60);
    return m + ':' + (s < 10 ? '0' : '') + s;
  }

  function drawBars(peaks, progress) {
    var w = canvas.width;
    var h = canvas.height;
    ctx2d.clearRect(0, 0, w, h);
    var count = peaks.length;
    var gap = 4;
    var barW = Math.max(4, Math.floor((w - gap * (count + 1)) / count));
    var totalW = count * (barW + gap) - gap;
    var offsetX = Math.max(0, Math.floor((w - totalW) / 2));

    for (var i = 0; i < count; i++) {
      var amp = Math.max(0.14, Math.min(1, peaks[i]));
      var bh = Math.round(amp * (h - 10));
      var x = offsetX + i * (barW + gap);
      var y = h - bh - 4;
      var active = (i / count) <= progress || progress === 0;
      var grad = ctx2d.createLinearGradient(0, y, 0, h - 4);
      if (active) {
        grad.addColorStop(0, '#c8ff5c');
        grad.addColorStop(0.45, '#6ce22e');
        grad.addColorStop(1, '#2a8f14');
      } else {
        grad.addColorStop(0, '#3a6e22');
        grad.addColorStop(1, '#183a0e');
      }
      ctx2d.fillStyle = grad;
      ctx2d.beginPath();
      if (ctx2d.roundRect) {
        ctx2d.roundRect(x, y, barW, bh, 2);
      } else {
        ctx2d.rect(x, y, barW, bh);
      }
      ctx2d.fill();
    }
  }

  function placeholderPeaks() {
    var sample = [0.28, 0.56, 0.82, 0.44, 0.94, 0.62, 0.42, 0.98, 0.72, 0.48, 0.36, 0.88, 0.58, 0.78, 0.66, 0.92, 0.54, 0.84, 0.46, 0.68];
    return sample;
  }

  async function loadWaveformForTrack(entry) {
    if (waveCache[entry]) {
      drawBars(waveCache[entry], audio.duration ? audio.currentTime / audio.duration : 0);
      return;
    }
    drawBars(placeholderPeaks(), 0);
    var AudioCtx = window.AudioContext || window.webkitAudioContext;
    if (!AudioCtx) return;
    try {
      if (!audioCtx) audioCtx = new AudioCtx();
      var res = await fetch(entry);
      if (!res.ok) return;
      var buf = await res.arrayBuffer();
      var decoded = await audioCtx.decodeAudioData(buf);
      var ch = decoded.getChannelData(0);
      var bars = 24;
      var step = Math.max(1, Math.floor(ch.length / bars));
      var peaks = [];
      for (var i = 0; i < bars; i++) {
        var max = 0;
        var start = i * step;
        var end = Math.min(ch.length, start + step);
        for (var j = start; j < end; j++) {
          var v = Math.abs(ch[j]);
          if (v > max) max = v;
        }
        peaks.push(max);
      }
      waveCache[entry] = peaks;
      if (tracks[currentIndex] && tracks[currentIndex].entry === entry) {
        drawBars(peaks, audio.duration ? audio.currentTime / audio.duration : 0);
      }
    } catch (_) {
      // Mantiene el ecualizador visual base si el formato no se decodifica con Web Audio.
    }
  }

  function updateProgressUI(p) {
    var pct = Math.max(0, Math.min(100, p * 100));
    seekBar.style.setProperty('--progress', pct.toFixed(2) + '%');
  }

  function selectTrack(idx, autoplay) {
    if (idx < 0 || idx >= tracks.length) return;
    currentIndex = idx;
    var t = tracks[idx];
    titleEl.textContent = t.name;
    audio.src = t.entry;
    updateProgressUI(0);
    curTimeEl.textContent = '0:00';
    totTimeEl.textContent = '0:00';

    var ext = (t.extra && t.extra.extension) ? String(t.extra.extension).toLowerCase() : '';
    var mime = mimeByExt[ext] || '';
    if (mime && audio.canPlayType && audio.canPlayType(mime) === '') {
      warnEl.textContent = 'Aviso: tu navegador indica que podría no reproducir el formato ' + ext + '. Podés descargarlo si está habilitado.';
      warnEl.hidden = false;
    } else {
      warnEl.hidden = true;
    }

    var rows = playlistEl.querySelectorAll('.track-row');
    rows.forEach(function (r, i) {
      var isAct = i === idx;
      r.classList.toggle('active', isAct);
      var num = r.querySelector('.track-num');
      if (num) num.textContent = isAct ? '▶' : String(i + 1);
    });

    loadWaveformForTrack(t.entry);
    if (autoplay) {
      audio.play().catch(function () {});
    }
  }

  function renderPlaylist() {
    playlistEl.innerHTML = '';
    var anyDownload = false;
    tracks.forEach(function (t, i) {
      var allowDl = !(t.extra && t.extra.allowDownload === false);
      if (allowDl) anyDownload = true;
      var li = document.createElement('li');
      li.className = 'track-row';
      var metaParts = [];
      if (t.extra && t.extra.size) metaParts.push(utils.formatBytes(t.extra.size));
      if (t.extra && t.extra.modTime) metaParts.push(String(t.extra.modTime).slice(0, 10));
      var sizeText = metaParts.join(' · ');
      li.innerHTML =
        '<button type="button" class="track-btn">' +
          '<span class="track-num">' + (i + 1) + '</span>' +
          '<span class="track-name">' + utils.escapeHtml(t.name) + '</span>' +
        '</button>' +
        '<span class="track-size">' + utils.escapeHtml(sizeText) + '</span>' +
        (allowDl ? '<a class="dl-link" href="' + utils.escapeHtml(t.entry) + '" download>Descargar</a>' : '');
      li.querySelector('.track-btn').addEventListener('click', function () {
        selectTrack(i, true);
      });
      playlistEl.appendChild(li);
    });
    if (anyDownload && tracks.length >= 1) {
      albumDlBtn.hidden = false;
      albumDlBtn.onclick = function () {
        tracks.forEach(function (t, idx) {
          if (t.extra && t.extra.allowDownload === false) return;
          setTimeout(function () {
            var a = document.createElement('a');
            a.href = t.entry;
            a.download = t.name;
            document.body.appendChild(a);
            a.click();
            document.body.removeChild(a);
          }, idx * 250);
        });
      };
    }
  }

  if (shareBtn) {
    shareBtn.addEventListener('click', function () {
      var url = window.location.href;
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(url).then(function () {
          shareBtn.textContent = 'Enlace copiado';
          setTimeout(function () { shareBtn.textContent = 'Compartir'; }, 1800);
        }).catch(function () {});
      }
    });
  }

  playBtn.addEventListener('click', function () {
    if (currentIndex < 0 && tracks.length > 0) {
      selectTrack(0, true);
      return;
    }
    if (audio.paused) audio.play().catch(function () {});
    else audio.pause();
  });
  prevBtn.addEventListener('click', function () {
    if (tracks.length === 0) return;
    selectTrack((currentIndex - 1 + tracks.length) % tracks.length, true);
  });
  nextBtn.addEventListener('click', function () {
    if (tracks.length === 0) return;
    selectTrack((currentIndex + 1) % tracks.length, true);
  });

  audio.addEventListener('play', function () { playBtn.textContent = '⏸'; });
  audio.addEventListener('pause', function () { playBtn.textContent = '▶'; });
  audio.addEventListener('ended', function () {
    if (currentIndex + 1 < tracks.length) selectTrack(currentIndex + 1, true);
  });
  audio.addEventListener('error', function () {
    warnEl.textContent = 'No se pudo reproducir esta pista en el navegador (formato no soportado o archivo dañado).';
    warnEl.hidden = false;
  });
  audio.addEventListener('timeupdate', function () {
    curTimeEl.textContent = fmtTime(audio.currentTime);
    totTimeEl.textContent = fmtTime(audio.duration);
    var p = audio.duration ? audio.currentTime / audio.duration : 0;
    seekBar.value = String(Math.round(p * 1000));
    seekBar.max = '1000';
    updateProgressUI(p);
    var entry = tracks[currentIndex] && tracks[currentIndex].entry;
    drawBars((entry && waveCache[entry]) || placeholderPeaks(), p);
  });
  seekBar.addEventListener('input', function () {
    if (audio.duration) {
      var p = Number(seekBar.value) / Number(seekBar.max || 1000);
      audio.currentTime = p * audio.duration;
      updateProgressUI(p);
    }
  });
  canvas.addEventListener('click', function (ev) {
    if (!audio.duration) return;
    var rect = canvas.getBoundingClientRect();
    var p = Math.max(0, Math.min(1, (ev.clientX - rect.left) / rect.width));
    audio.currentTime = p * audio.duration;
  });

  document.addEventListener('keydown', function (ev) {
    if (ev.target && /INPUT|TEXTAREA|SELECT/.test(ev.target.tagName)) return;
    if (ev.code === 'Space') {
      ev.preventDefault();
      playBtn.click();
    } else if (ev.key === 'ArrowRight') {
      if (audio.duration) audio.currentTime = Math.min(audio.duration, audio.currentTime + 5);
    } else if (ev.key === 'ArrowLeft') {
      if (audio.duration) audio.currentTime = Math.max(0, audio.currentTime - 5);
    }
  });

  drawBars(placeholderPeaks(), 0);

  utils.loadContent().then(function (data) {
    tracks = data.items || [];
    var fbText = document.getElementById('cover-fallback-text');
    if (fbText && data.title) fbText.textContent = data.title;
    var cover = tracks.find(function (t) { return t.thumb; });
    if (cover) {
      var img = document.getElementById('cover-img');
      img.src = cover.thumb;
      img.hidden = false;
      document.getElementById('cover-fallback').hidden = true;
    }
    var sub = document.getElementById('site-description');
    if (sub && !data.description) {
      sub.textContent = tracks.length + (tracks.length === 1 ? ' pista' : ' pistas');
      sub.style.display = '';
    }
    renderPlaylist();
    if (tracks.length > 0) selectTrack(0, false);
  }).catch(function (err) {
    warnEl.textContent = err.message;
    warnEl.hidden = false;
  });
})();
