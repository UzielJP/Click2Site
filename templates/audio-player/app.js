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
    var barW = w / count;
    var playedColor = getComputedStyle(document.documentElement).getPropertyValue('--accent').trim() || '#2563eb';
    var idleColor = getComputedStyle(document.documentElement).getPropertyValue('--border').trim() || '#cbd5e1';
    for (var i = 0; i < count; i++) {
      var amp = Math.max(0.06, peaks[i]);
      var bh = amp * (h - 12);
      ctx2d.fillStyle = (i / count) <= progress ? playedColor : idleColor;
      ctx2d.fillRect(i * barW + 1, (h - bh) / 2, Math.max(1, barW - 2), bh);
    }
  }

  function placeholderPeaks() {
    var arr = [];
    for (var i = 0; i < 80; i++) arr.push(0.2);
    return arr;
  }

  // Calcula la forma de onda con Web Audio API solo para la pista elegida.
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
      var bars = 80;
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
      // Si el navegador no puede decodificar el formato con Web Audio, se mantiene la barra simple.
    }
  }

  function selectTrack(idx, autoplay) {
    if (idx < 0 || idx >= tracks.length) return;
    currentIndex = idx;
    var t = tracks[idx];
    titleEl.textContent = t.name;
    audio.src = t.entry;

    var ext = (t.extra && t.extra.extension) ? String(t.extra.extension).toLowerCase() : '';
    var mime = mimeByExt[ext] || '';
    if (mime && audio.canPlayType && audio.canPlayType(mime) === '') {
      warnEl.textContent = 'Aviso: tu navegador indica que podría no reproducir el formato ' + ext + '. Podés descargarlo si está habilitado.';
      warnEl.hidden = false;
    } else {
      warnEl.hidden = true;
    }

    var rows = playlistEl.querySelectorAll('.track-row');
    rows.forEach(function (r, i) { r.classList.toggle('active', i === idx); });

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
      var sizeText = t.extra && t.extra.size ? utils.formatBytes(t.extra.size) : '';
      li.innerHTML =
        '<button type="button" class="track-btn">' +
          '<span class="track-num">' + (i + 1) + '</span>' +
          '<span>' + utils.escapeHtml(t.name) + '</span>' +
        '</button>' +
        '<span class="track-size">' + utils.escapeHtml(sizeText) + '</span>' +
        (allowDl ? '<a class="dl-link" href="' + utils.escapeHtml(t.entry) + '" download>Descargar</a>' : '');
      li.querySelector('.track-btn').addEventListener('click', function () {
        selectTrack(i, true);
      });
      playlistEl.appendChild(li);
    });
    if (anyDownload && tracks.length > 1) {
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

  audio.addEventListener('play', function () { playBtn.textContent = '⏸ Pausar'; });
  audio.addEventListener('pause', function () { playBtn.textContent = '▶ Reproducir'; });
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
    var entry = tracks[currentIndex] && tracks[currentIndex].entry;
    drawBars((entry && waveCache[entry]) || placeholderPeaks(), p);
  });
  seekBar.addEventListener('input', function () {
    if (audio.duration) {
      audio.currentTime = (Number(seekBar.value) / Number(seekBar.max || 1000)) * audio.duration;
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

  utils.loadContent().then(function (data) {
    tracks = data.items || [];
    var cover = tracks.find(function (t) { return t.thumb; });
    if (cover) {
      document.getElementById('cover-img').src = cover.thumb;
      document.getElementById('cover-box').hidden = false;
      document.querySelector('.now-playing').classList.add('has-cover');
    }
    renderPlaylist();
    if (tracks.length > 0) selectTrack(0, false);
  }).catch(function (err) {
    warnEl.textContent = err.message;
    warnEl.hidden = false;
  });
})();
