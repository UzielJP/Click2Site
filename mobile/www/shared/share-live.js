/* Suiso Etapa 2A — Paneles del dueño para Ventana Compartida en Vivo
 * (PEC-803 Láser, PEC-804 Control Remoto QR, PEC-806 Sala de Cine,
 * PEC-805 Buzón Aislado, Encuestas en Vivo, Relay Yjs) y Seguridad Nivel 4
 * (PEC-404 Multiusuario por sitio + TOTP 2FA + audit.jsonl).
 * Cero CDN, cero IA, cero telemetría, cero innerHTML sin sanear.
 */
(function (global) {
  'use strict';

  const HEX_COLOR_RE = /^#[0-9a-fA-F]{3,8}$/;
  const USERNAME_RE = /^[a-z0-9][a-z0-9._-]{1,63}$/;
  const VALID_ROLES = new Set(['viewer', 'editor', 'admin']);
  const REMOTE_ACTIONS = new Set(['prev', 'next', 'page', 'laser_toggle', 'laser_move', 'clear_laser', 'play_toggle']);

  function clampPercent(v) {
    const n = Number(v);
    if (!Number.isFinite(n)) return 0;
    if (n < 0) return 0;
    if (n > 100) return 100;
    return Math.round(n * 100) / 100;
  }

  function sanitizeHexColor(raw, fallback) {
    const fb = fallback || '#ef4444';
    const s = String(raw || '').trim();
    return HEX_COLOR_RE.test(s) ? s : fb;
  }

  function pruneExpiredStrokes(strokes, nowMs) {
    const now = Number.isFinite(nowMs) ? nowMs : Date.now();
    if (!Array.isArray(strokes)) return [];
    return strokes.filter((s) => {
      if (!s || !Array.isArray(s.points) || s.points.length < 2) return false;
      if (!s.expiresAt) return true;
      const exp = Date.parse(s.expiresAt);
      return Number.isFinite(exp) ? now <= exp : true;
    });
  }

  function computeWatchPartyLiveTime(state, nowMs) {
    if (!state || !state.active) return 0;
    const base = Math.max(0, Number(state.currentTime) || 0);
    const rate = Number(state.rate) > 0 ? Math.min(4, Math.max(0.25, Number(state.rate))) : 1;
    if (!state.playing || !state.updatedAtMs) return base;
    const now = Number.isFinite(nowMs) ? nowMs : Date.now();
    const elapsedSec = Math.max(0, (now - Number(state.updatedAtMs)) / 1000);
    return base + elapsedSec * rate;
  }

  function shouldCorrectDrift(mediaCurrentTime, state, nowMs, thresholdSec) {
    const thresh = Number(thresholdSec) > 0 ? Number(thresholdSec) : 1.5;
    const targetTime = computeWatchPartyLiveTime(state, nowMs);
    const cur = Math.max(0, Number(mediaCurrentTime) || 0);
    const drift = Math.abs(cur - targetTime);
    return {
      seek: !!(state && state.active && drift > thresh),
      targetTime,
      drift
    };
  }

  function formatPollResults(poll) {
    if (!poll || !Array.isArray(poll.options)) {
      return { totalVotes: 0, options: [] };
    }
    const totalVotes = Number(poll.totalVotes) || poll.options.reduce((acc, o) => acc + (Number(o.votes) || 0), 0);
    const options = poll.options.map((o, idx) => {
      const votes = Math.max(0, Number(o.votes) || 0);
      const percent = totalVotes > 0 ? Math.round((votes * 100) / totalVotes) : 0;
      return {
        index: typeof o.index === 'number' ? o.index : idx,
        label: String(o.label || ''),
        votes,
        percent
      };
    });
    return { totalVotes, options };
  }

  function buildRemoteCommandPayload(action, opts) {
    const act = String(action || '').trim().toLowerCase();
    if (!REMOTE_ACTIONS.has(act)) {
      throw new Error('Acción de control remoto inválida: ' + action);
    }
    const o = opts || {};
    const out = { action: act };
    if (act === 'page') {
      const p = Math.trunc(Number(o.page));
      if (!Number.isFinite(p) || p < 1 || p > 100000) {
        throw new Error('Número de página inválido (1..100000)');
      }
      out.page = p;
    } else if (act === 'laser_move') {
      out.x = clampPercent(o.x);
      out.y = clampPercent(o.y);
    } else if (act === 'laser_toggle' && typeof o.active === 'boolean') {
      out.active = o.active;
    }
    return out;
  }

  function validateUserForm(input) {
    const data = input || {};
    const username = String(data.username || '').trim().toLowerCase();
    const password = String(data.password || '');
    const role = String(data.role || 'viewer').trim().toLowerCase();
    const errors = [];
    if (!USERNAME_RE.test(username)) {
      errors.push('Usuario inválido (2..64 caracteres: minúsculas, números, ., _, -).');
    }
    if (password.length < 8) {
      errors.push('La contraseña debe tener al menos 8 caracteres.');
    }
    if (password.length > 256) {
      errors.push('La contraseña supera el máximo de 256 caracteres.');
    }
    if (!VALID_ROLES.has(role)) {
      errors.push('Rol inválido (viewer, editor o admin).');
    }
    return {
      ok: errors.length === 0,
      errors,
      normalized: { username, password, role, enableTotp: !!data.enableTotp }
    };
  }

  function svgToSafeDataURL(svgText) {
    const raw = String(svgText || '').trim();
    if (!raw.startsWith('<svg') || !raw.endsWith('</svg>')) return '';
    if (/<script\b/i.test(raw) || /\son[a-z]+\s*=/i.test(raw) || /javascript:/i.test(raw)) {
      return '';
    }
    return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(raw);
  }

  function uint8ToBase64(bytes) {
    if (typeof bytes === 'string') return bytes;
    const arr = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes || []);
    if (typeof Buffer !== 'undefined' && typeof Buffer.from === 'function') {
      return Buffer.from(arr).toString('base64');
    }
    let bin = '';
    for (let i = 0; i < arr.length; i++) bin += String.fromCharCode(arr[i]);
    return global.btoa(bin);
  }

  function qs(params) {
    const sp = new URLSearchParams();
    Object.keys(params || {}).forEach((k) => {
      const v = params[k];
      if (v !== undefined && v !== null && v !== '') sp.set(k, String(v));
    });
    return sp.toString();
  }

  function createOwnerClient(opts) {
    const o = opts || {};
    const fetchImpl = o.fetch || (typeof global.fetch === 'function' ? global.fetch.bind(global) : null);

    function resolveCfg() {
      const eng = o.engine || global.__FG_ENGINE__ || null;
      const baseURL = o.baseURL !== undefined ? o.baseURL : (eng && eng.baseURL ? eng.baseURL : '');
      const token = o.token !== undefined ? o.token : ((eng && eng.token) || global.__P2S_UI_TOKEN__ || '');
      const tokenHeader = o.tokenHeader || (eng && eng.tokenHeader) || (baseURL ? 'X-Suiso-Token' : 'X-UI-Token');
      return { baseURL: String(baseURL || '').replace(/\/+$/, ''), token, tokenHeader };
    }

    function buildURL(shareSubPath) {
      const cfg = resolveCfg();
      const sub = shareSubPath.startsWith('/') ? shareSubPath : ('/' + shareSubPath);
      if (cfg.baseURL) {
        return cfg.baseURL + '/share' + sub;
      }
      return '/api/share' + sub;
    }

    async function request(shareSubPath, reqOpts) {
      if (!fetchImpl) throw new Error('fetch no disponible');
      const cfg = resolveCfg();
      const ro = Object.assign({ method: 'GET', headers: {} }, reqOpts || {});
      const headers = Object.assign({}, ro.headers);
      if (cfg.token) headers[cfg.tokenHeader] = cfg.token;
      let body = ro.body;
      if (body && typeof body === 'object' && !(body instanceof Uint8Array)) {
        headers['Content-Type'] = 'application/json';
        body = JSON.stringify(body);
      }
      const res = await fetchImpl(buildURL(shareSubPath), { method: ro.method, headers, body });
      const ct = (res.headers && typeof res.headers.get === 'function' && res.headers.get('content-type')) || '';
      const payload = ct.includes('application/json') ? await res.json().catch(() => ({})) : await res.text();
      if (!res.ok) {
        const err = new Error((payload && payload.error) || (typeof payload === 'string' && payload) || ('HTTP ' + res.status));
        err.status = res.status;
        err.payload = payload;
        throw err;
      }
      return payload;
    }

    return {
      buildURL,
      getLiveState(roomId) {
        return request('/live/state?' + qs({ roomId }));
      },
      pollLive(roomId, since, timeoutMs) {
        return request('/live/poll?' + qs({ roomId, since: since || 0, timeoutMs }));
      },
      updateLaser(roomId, payload) {
        const p = payload || {};
        return request('/laser', {
          method: 'POST',
          body: Object.assign({}, p, {
            roomId,
            x: clampPercent(p.x),
            y: clampPercent(p.y),
            color: sanitizeHexColor(p.color, '#ef4444')
          })
        });
      },
      issueRemoteToken(roomId, baseUrl) {
        return request('/remote/token', { method: 'POST', body: { roomId, baseUrl: baseUrl || '' } });
      },
      revokeRemote(roomId) {
        return request('/remote/revoke', { method: 'POST', body: { roomId } });
      },
      getWatchParty(roomId) {
        return request('/watchparty?' + qs({ roomId }));
      },
      updateWatchParty(roomId, payload) {
        return request('/watchparty', { method: 'POST', body: Object.assign({ roomId }, payload || {}) });
      },
      listInbox(roomId) {
        return request('/inbox/list?' + qs({ roomId }));
      },
      approveInbox(roomId, itemId, optsArg) {
        const a = optsArg || {};
        return request('/inbox/approve', {
          method: 'POST',
          body: { roomId, itemId, destRelPath: a.destRelPath || '', overwrite: !!a.overwrite }
        });
      },
      rejectInbox(roomId, itemId) {
        return request('/inbox/reject', { method: 'POST', body: { roomId, itemId } });
      },
      listPolls(roomId) {
        return request('/polls?' + qs({ roomId }));
      },
      createPoll(roomId, question, options) {
        return request('/polls/create', { method: 'POST', body: { roomId, question, options } });
      },
      closePoll(roomId, pollId) {
        return request('/polls/close', { method: 'POST', body: { roomId, pollId } });
      },
      yjsPushUpdate(docId, bytesOrBase64, roomId) {
        return request('/yjs/update?' + qs({ doc: docId, roomId }), {
          method: 'POST',
          body: { data: uint8ToBase64(bytesOrBase64) }
        });
      },
      yjsPullUpdates(docId, since, optsArg) {
        const a = optsArg || {};
        return request('/yjs/updates?' + qs({ doc: docId, since: since || 0, roomId: a.roomId, timeoutMs: a.timeoutMs }));
      },
      listSiteUsers(site) {
        return request('/sites/users?' + qs({ site }));
      },
      addSiteUser(site, payload) {
        const v = validateUserForm(payload);
        if (!v.ok) return Promise.reject(new Error(v.errors.join(' ')));
        return request('/sites/users/add', { method: 'POST', body: Object.assign({ site }, v.normalized) });
      },
      setSiteUserRole(site, username, role) {
        return request('/sites/users/role', { method: 'POST', body: { site, username, role } });
      },
      revokeSiteUser(site, username, revoked) {
        return request('/sites/users/revoke', { method: 'POST', body: { site, username, revoked: !!revoked } });
      },
      deleteSiteUser(site, username) {
        return request('/sites/users/delete', { method: 'POST', body: { site, username } });
      },
      enableSiteUserTOTP(site, username) {
        return request('/sites/users/totp/enable', { method: 'POST', body: { site, username } });
      },
      disableSiteUserTOTP(site, username) {
        return request('/sites/users/totp/disable', { method: 'POST', body: { site, username } });
      },
      verifySiteUserTOTP(site, username, code, consume) {
        return request('/sites/users/totp/verify', { method: 'POST', body: { site, username, code, consume: !!consume } });
      },
      getSiteAudit(site, limit) {
        return request('/sites/users/audit?' + qs({ site, limit: limit || 100 }));
      }
    };
  }

  function el(doc, tag, cls, text) {
    const node = doc.createElement(tag);
    if (cls) node.className = cls;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function renderRemoteQRPanel(container, roomId, client, docArg) {
    const doc = docArg || global.document;
    container.textContent = '';
    const card = el(doc, 'section', 'v-subpanel suiso-live-card');
    card.appendChild(el(doc, 'h4', '', 'Control remoto desde teléfono (QR)'));
    card.appendChild(el(doc, 'p', 'muted-note', 'Genera un token acotado a esta sala para pasar diapositivas, páginas y mover el láser desde el celular.'));

    const actions = el(doc, 'div', 'v-toolbar');
    const btnGen = el(doc, 'button', 'pill-btn green sm', 'Generar QR remoto');
    btnGen.type = 'button';
    const btnRevoke = el(doc, 'button', 'pill-btn silver sm', 'Revocar control remoto');
    btnRevoke.type = 'button';
    actions.appendChild(btnGen);
    actions.appendChild(btnRevoke);

    const status = el(doc, 'div', 'muted-note', '');
    const qrBox = el(doc, 'div', 'suiso-qr-slot');

    btnGen.onclick = async () => {
      try {
        const link = await client.issueRemoteToken(roomId);
        qrBox.textContent = '';
        const urlCode = el(doc, 'code', '', link.url || '');
        qrBox.appendChild(urlCode);
        const safeSrc = svgToSafeDataURL(link.qrSvg);
        if (safeSrc) {
          const img = el(doc, 'img', 'ex-qr-img');
          img.src = safeSrc;
          img.alt = 'QR control remoto';
          qrBox.appendChild(img);
        }
        status.textContent = 'QR activo hasta ' + (link.expiresAt || 'el cierre de la sala');
      } catch (err) {
        status.textContent = err.message;
      }
    };

    btnRevoke.onclick = async () => {
      try {
        await client.revokeRemote(roomId);
        qrBox.textContent = '';
        status.textContent = 'Todos los controles remotos fueron revocados.';
      } catch (err) {
        status.textContent = err.message;
      }
    };

    card.appendChild(actions);
    card.appendChild(status);
    card.appendChild(qrBox);
    container.appendChild(card);
    return { card, btnGen, btnRevoke, status, qrBox };
  }

  function renderLaserCinemaPanel(container, roomId, client, docArg) {
    const doc = docArg || global.document;
    container.textContent = '';
    const card = el(doc, 'section', 'v-subpanel suiso-live-card');
    card.appendChild(el(doc, 'h4', '', 'Láser efímero y Sala de cine sincronizada'));

    const laserRow = el(doc, 'div', 'v-toolbar');
    const btnLaserOn = el(doc, 'button', 'pill-btn blue sm', 'Activar láser (centro)');
    btnLaserOn.type = 'button';
    const btnLaserClear = el(doc, 'button', 'pill-btn silver sm', 'Apagar y limpiar trazos');
    btnLaserClear.type = 'button';
    laserRow.appendChild(btnLaserOn);
    laserRow.appendChild(btnLaserClear);

    const wpTitle = el(doc, 'h5', '', 'Sala de cine (Watch Party)');
    const fileInput = el(doc, 'input', 'aero-input sm');
    fileInput.placeholder = 'Ruta relativa del video/audio (ej. charla.mp4)';
    const timeInput = el(doc, 'input', 'aero-input sm');
    timeInput.type = 'number';
    timeInput.value = '0';
    timeInput.min = '0';
    const rateInput = el(doc, 'input', 'aero-input sm');
    rateInput.type = 'number';
    rateInput.value = '1';
    rateInput.step = '0.25';

    const wpBtns = el(doc, 'div', 'v-toolbar');
    const btnPlay = el(doc, 'button', 'pill-btn green sm', '▶ Reproducir sincronizado');
    btnPlay.type = 'button';
    const btnPause = el(doc, 'button', 'pill-btn silver sm', '⏸ Pausar todos');
    btnPause.type = 'button';
    const btnStop = el(doc, 'button', 'pill-btn silver sm', '■ Cerrar cine');
    btnStop.type = 'button';
    wpBtns.appendChild(btnPlay);
    wpBtns.appendChild(btnPause);
    wpBtns.appendChild(btnStop);

    const status = el(doc, 'div', 'muted-note', '');

    btnLaserOn.onclick = async () => {
      try {
        await client.updateLaser(roomId, { x: 50, y: 50, active: true, color: '#ef4444' });
        status.textContent = 'Puntero láser activo (sin modificar archivos).';
      } catch (err) { status.textContent = err.message; }
    };
    btnLaserClear.onclick = async () => {
      try {
        await client.updateLaser(roomId, { x: 50, y: 50, active: false, clearStrokes: true });
        status.textContent = 'Láser y resaltados limpiados.';
      } catch (err) { status.textContent = err.message; }
    };
    btnPlay.onclick = async () => {
      try {
        const res = await client.updateWatchParty(roomId, {
          active: true,
          relPath: fileInput.value.trim(),
          playing: true,
          currentTime: Number(timeInput.value) || 0,
          rate: Number(rateInput.value) || 1
        });
        status.textContent = 'Sala de cine reproduciendo: ' + (res.watchParty && res.watchParty.relPath);
      } catch (err) { status.textContent = err.message; }
    };
    btnPause.onclick = async () => {
      try {
        await client.updateWatchParty(roomId, {
          active: true,
          relPath: fileInput.value.trim(),
          playing: false,
          currentTime: Number(timeInput.value) || 0,
          rate: Number(rateInput.value) || 1
        });
        status.textContent = 'Sala de cine en pausa.';
      } catch (err) { status.textContent = err.message; }
    };
    btnStop.onclick = async () => {
      try {
        await client.updateWatchParty(roomId, { active: false, relPath: '', playing: false, currentTime: 0, rate: 1 });
        status.textContent = 'Sala de cine detenida.';
      } catch (err) { status.textContent = err.message; }
    };

    card.appendChild(laserRow);
    card.appendChild(wpTitle);
    card.appendChild(fileInput);
    card.appendChild(timeInput);
    card.appendChild(rateInput);
    card.appendChild(wpBtns);
    card.appendChild(status);
    container.appendChild(card);
    return { card, fileInput, timeInput, rateInput, btnLaserOn, btnLaserClear, btnPlay, btnPause, btnStop, status };
  }

  async function renderInboxPanel(container, roomId, client, docArg) {
    const doc = docArg || global.document;
    container.textContent = '';
    const card = el(doc, 'section', 'v-subpanel suiso-live-card');
    card.appendChild(el(doc, 'h4', '', 'Buzón de entrega aislado (Aprobar / Rechazar)'));
    const status = el(doc, 'div', 'muted-note', 'Los envíos permanecen fuera de la carpeta compartida hasta tu aprobación explícita.');
    const listHost = el(doc, 'div', 'suiso-inbox-list');

    async function refresh() {
      listHost.textContent = '';
      try {
        const data = await client.listInbox(roomId);
        const items = data.items || [];
        if (items.length === 0) {
          listHost.appendChild(el(doc, 'p', 'muted-note', 'No hay archivos pendientes en el buzón.'));
          return;
        }
        items.forEach((item) => {
          const row = el(doc, 'div', 'suiso-inbox-row');
          const info = el(doc, 'div', '', item.relTarget + ' · ' + item.size + ' B · por ' + item.author + (item.note ? (' (' + item.note + ')') : ''));
          const btns = el(doc, 'div', 'v-toolbar');
          const btnApprove = el(doc, 'button', 'pill-btn green sm', 'Aprobar');
          btnApprove.type = 'button';
          const btnReject = el(doc, 'button', 'pill-btn silver sm', 'Rechazar');
          btnReject.type = 'button';

          btnApprove.onclick = async () => {
            try {
              await client.approveInbox(roomId, item.id, { overwrite: false });
              status.textContent = 'Aprobado y movido: ' + item.relTarget;
              await refresh();
            } catch (err) {
              if (err.status === 409) {
                status.textContent = 'Conflicto: ya existe ' + item.relTarget + '. Elegí sobrescribir o renombrar.';
              } else {
                status.textContent = err.message;
              }
            }
          };
          btnReject.onclick = async () => {
            try {
              await client.rejectInbox(roomId, item.id);
              status.textContent = 'Entrega rechazada y eliminada: ' + item.relTarget;
              await refresh();
            } catch (err) {
              status.textContent = err.message;
            }
          };

          btns.appendChild(btnApprove);
          btns.appendChild(btnReject);
          row.appendChild(info);
          row.appendChild(btns);
          listHost.appendChild(row);
        });
      } catch (err) {
        status.textContent = err.message;
      }
    }

    card.appendChild(status);
    card.appendChild(listHost);
    container.appendChild(card);
    await refresh();
    return { card, listHost, status, refresh };
  }

  async function renderPollsPanel(container, roomId, client, docArg) {
    const doc = docArg || global.document;
    container.textContent = '';
    const card = el(doc, 'section', 'v-subpanel suiso-live-card');
    card.appendChild(el(doc, 'h4', '', 'Encuestas en vivo'));

    const qInput = el(doc, 'input', 'aero-input sm');
    qInput.placeholder = 'Pregunta de la encuesta';
    const optsInput = el(doc, 'input', 'aero-input sm');
    optsInput.placeholder = 'Opciones separadas por coma (ej. Opción A, Opción B)';
    const btnCreate = el(doc, 'button', 'pill-btn green sm', 'Lanzar encuesta');
    btnCreate.type = 'button';
    const status = el(doc, 'div', 'muted-note', '');
    const listHost = el(doc, 'div', 'suiso-polls-list');

    async function refresh() {
      listHost.textContent = '';
      try {
        const data = await client.listPolls(roomId);
        const polls = data.polls || [];
        if (polls.length === 0) {
          listHost.appendChild(el(doc, 'p', 'muted-note', 'Todavía no creaste encuestas en esta sala.'));
          return;
        }
        polls.forEach((p) => {
          const box = el(doc, 'div', 'suiso-poll-item');
          const res = formatPollResults(p);
          box.appendChild(el(doc, 'strong', '', p.question + ' (' + res.totalVotes + ' votos)'));
          res.options.forEach((o) => {
            box.appendChild(el(doc, 'div', 'muted-note', o.label + ': ' + o.votes + ' (' + o.percent + '%)'));
          });
          if (!p.closed) {
            const btnClose = el(doc, 'button', 'pill-btn silver sm', 'Cerrar votación');
            btnClose.type = 'button';
            btnClose.onclick = async () => {
              await client.closePoll(roomId, p.id);
              status.textContent = 'Encuesta cerrada.';
              await refresh();
            };
            box.appendChild(btnClose);
          }
          listHost.appendChild(box);
        });
      } catch (err) {
        status.textContent = err.message;
      }
    }

    btnCreate.onclick = async () => {
      const options = String(optsInput.value || '').split(',').map((s) => s.trim()).filter(Boolean);
      try {
        await client.createPoll(roomId, qInput.value.trim(), options);
        qInput.value = '';
        optsInput.value = '';
        status.textContent = 'Encuesta publicada en vivo.';
        await refresh();
      } catch (err) {
        status.textContent = err.message;
      }
    };

    card.appendChild(qInput);
    card.appendChild(optsInput);
    card.appendChild(btnCreate);
    card.appendChild(status);
    card.appendChild(listHost);
    container.appendChild(card);
    await refresh();
    return { card, qInput, optsInput, btnCreate, listHost, status, refresh };
  }

  async function renderSiteUsersPanel(container, siteName, client, docArg) {
    const doc = docArg || global.document;
    container.textContent = '';
    const card = el(doc, 'section', 'v-subpanel suiso-live-card');
    card.appendChild(el(doc, 'h4', '', 'Seguridad Nivel 4 · Usuarios y TOTP 2FA (' + siteName + ')'));

    const uInput = el(doc, 'input', 'aero-input sm');
    uInput.placeholder = 'Usuario (ej. ana.perez)';
    const pInput = el(doc, 'input', 'aero-input sm');
    pInput.type = 'password';
    pInput.placeholder = 'Contraseña (mín. 8 caracteres, PBKDF2 600k)';
    const rSelect = el(doc, 'select', 'aero-select sm');
    ['viewer', 'editor', 'admin'].forEach((role) => {
      const opt = el(doc, 'option', '', role);
      opt.value = role;
      rSelect.appendChild(opt);
    });
    const totpCheck = el(doc, 'input');
    totpCheck.type = 'checkbox';
    const totpLbl = el(doc, 'label', '', 'Activar TOTP 2FA ');
    totpLbl.appendChild(totpCheck);

    const btnAdd = el(doc, 'button', 'pill-btn green sm', 'Crear usuario');
    btnAdd.type = 'button';
    const status = el(doc, 'div', 'muted-note', '');
    const enrollBox = el(doc, 'div', 'suiso-totp-enroll');
    const usersHost = el(doc, 'div', 'suiso-users-list');
    const auditHost = el(doc, 'div', 'suiso-audit-list');

    function showEnrollment(username, secret, uri, qrSvg) {
      enrollBox.textContent = '';
      if (!secret || !uri) return;
      enrollBox.appendChild(el(doc, 'strong', '', 'Configuración TOTP 2FA para ' + username + ' (se muestra una sola vez):'));
      enrollBox.appendChild(el(doc, 'code', '', secret));
      enrollBox.appendChild(el(doc, 'div', 'muted-note', uri));
      const safeSrc = svgToSafeDataURL(qrSvg);
      if (safeSrc) {
        const img = el(doc, 'img', 'ex-qr-img');
        img.src = safeSrc;
        img.alt = 'QR TOTP 2FA';
        enrollBox.appendChild(img);
      }
    }

    async function refresh() {
      usersHost.textContent = '';
      auditHost.textContent = '';
      if (!String(siteName || '').trim()) {
        usersHost.appendChild(el(doc, 'p', 'muted-note', 'Elegí un sitio publicado en «Mis sitios» para gestionar cuentas multiusuario y TOTP 2FA.'));
        return;
      }
      try {
        const data = await client.listSiteUsers(siteName);
        const users = data.users || [];
        if (users.length === 0) {
          usersHost.appendChild(el(doc, 'p', 'muted-note', 'Sin cuentas multiusuario todavía (el sitio usa su modo actual o contraseña única).'));
        } else {
          users.forEach((u) => {
            const row = el(doc, 'div', 'suiso-user-row');
            row.appendChild(el(doc, 'span', '', u.username + ' · ' + u.role + (u.totpEnabled ? ' · 2FA ON' : ' · 2FA OFF') + (u.revoked ? ' · REVOCADO' : '')));
            const btns = el(doc, 'div', 'v-toolbar');
            const btnRev = el(doc, 'button', 'pill-btn silver sm', u.revoked ? 'Reactivar' : 'Revocar');
            btnRev.type = 'button';
            btnRev.onclick = async () => {
              await client.revokeSiteUser(siteName, u.username, !u.revoked);
              status.textContent = u.revoked ? ('Reactivado: ' + u.username) : ('Revocado al instante: ' + u.username);
              await refresh();
            };
            const btnTotp = el(doc, 'button', 'pill-btn blue sm', u.totpEnabled ? 'Desactivar 2FA' : 'Activar 2FA');
            btnTotp.type = 'button';
            btnTotp.onclick = async () => {
              if (u.totpEnabled) {
                await client.disableSiteUserTOTP(siteName, u.username);
                enrollBox.textContent = '';
                status.textContent = '2FA desactivado para ' + u.username;
              } else {
                const res = await client.enableSiteUserTOTP(siteName, u.username);
                showEnrollment(u.username, res.totpSecret, res.otpauthUri, res.qrSvg);
                status.textContent = '2FA activado para ' + u.username;
              }
              await refresh();
            };
            btns.appendChild(btnRev);
            btns.appendChild(btnTotp);
            row.appendChild(btns);
            usersHost.appendChild(row);
          });
        }
        const audit = await client.getSiteAudit(siteName, 20);
        const events = audit.events || [];
        if (events.length > 0) {
          auditHost.appendChild(el(doc, 'h5', '', 'Registro de accesos local (audit.jsonl)'));
          events.forEach((ev) => {
            auditHost.appendChild(el(doc, 'div', 'muted-note', [ev.timestamp, ev.username || '-', ev.action, ev.outcome, ev.reason || ''].join(' · ')));
          });
        }
      } catch (err) {
        status.textContent = err.message;
      }
    }

    btnAdd.onclick = async () => {
      try {
        const res = await client.addSiteUser(siteName, {
          username: uInput.value,
          password: pInput.value,
          role: rSelect.value,
          enableTotp: !!totpCheck.checked
        });
        uInput.value = '';
        pInput.value = '';
        if (res.totpSecret) showEnrollment(res.user.username, res.totpSecret, res.otpauthUri, res.qrSvg);
        status.textContent = 'Usuario creado: ' + (res.user && res.user.username);
        await refresh();
      } catch (err) {
        status.textContent = err.message;
      }
    };

    card.appendChild(uInput);
    card.appendChild(pInput);
    card.appendChild(rSelect);
    card.appendChild(totpLbl);
    card.appendChild(btnAdd);
    card.appendChild(status);
    card.appendChild(enrollBox);
    card.appendChild(usersHost);
    card.appendChild(auditHost);
    container.appendChild(card);
    await refresh();
    return { card, uInput, pInput, rSelect, totpCheck, btnAdd, status, enrollBox, usersHost, auditHost, refresh };
  }

  async function renderOwnerDashboard(container, opts) {
    const o = opts || {};
    const doc = o.document || global.document;
    const client = o.client || createOwnerClient(o);
    container.textContent = '';

    const wrap = el(doc, 'div', 'suiso-share-live-dashboard');
    const tabs = el(doc, 'div', 'v-toolbar');
    const stage = el(doc, 'div', 'suiso-share-live-stage');

    const panels = [
      { id: 'remote', label: 'Control QR', render: () => renderRemoteQRPanel(stage, o.roomId || '', client, doc) },
      { id: 'laser-cinema', label: 'Láser y Cine', render: () => renderLaserCinemaPanel(stage, o.roomId || '', client, doc) },
      { id: 'inbox', label: 'Buzón', render: () => renderInboxPanel(stage, o.roomId || '', client, doc) },
      { id: 'polls', label: 'Encuestas', render: () => renderPollsPanel(stage, o.roomId || '', client, doc) }
    ];
    if (o.siteName || o.includeUsersTab) {
      panels.push({ id: 'users', label: 'Usuarios 2FA', render: () => renderSiteUsersPanel(stage, o.siteName || '', client, doc) });
    }

    panels.forEach((p) => {
      const btn = el(doc, 'button', 'pill-btn silver sm', p.label);
      btn.type = 'button';
      btn.onclick = () => p.render();
      tabs.appendChild(btn);
    });

    wrap.appendChild(tabs);
    wrap.appendChild(stage);
    container.appendChild(wrap);
    await panels[0].render();
    return { wrap, tabs, stage };
  }

  const api = {
    clampPercent,
    sanitizeHexColor,
    pruneExpiredStrokes,
    computeWatchPartyLiveTime,
    shouldCorrectDrift,
    formatPollResults,
    buildRemoteCommandPayload,
    validateUserForm,
    svgToSafeDataURL,
    createOwnerClient,
    renderRemoteQRPanel,
    renderLaserCinemaPanel,
    renderInboxPanel,
    renderPollsPanel,
    renderSiteUsersPanel,
    renderOwnerDashboard
  };

  global.SuisoShareLive = api;
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = api;
  }
})(typeof window !== 'undefined' ? window : globalThis);
