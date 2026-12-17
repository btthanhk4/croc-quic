'use strict';
// croc-quic live page: the Studio captures and encodes, the Player decodes and
// draws. The croc process on the other end of the WebSocket seals, signs and
// sends the frames; the page never sees a key.

const params = new URLSearchParams(location.search);
const TOKEN = params.get('token') || '';
const TRACK_AUDIO = 0, TRACK_HIGH = 1, TRACK_LOW = 2;
const REACTIONS = ['❤️', '🔥', '👏', '🎉'];
const $ = (id) => document.getElementById(id);
const pageOpenWall = Date.now();

let ws = null;
let role = null;

function setStatus(text) { $('status').textContent = text; }
function setBadge(state) {
  const b = $('badge');
  b.className = 'badge ' + (state === 'live' ? 'live' : state === 'paused' || state === 'reconnecting' ? 'paused' : 'off');
  b.textContent = state === 'live' ? '🔴 LIVE' : state === 'paused' ? 'TẠM DỪNG' : state === 'reconnecting' ? 'ĐANG NỐI LẠI' : 'OFFLINE';
}

function connect() {
  ws = new WebSocket(`ws://${location.host}/ws?token=${encodeURIComponent(TOKEN)}`);
  ws.binaryType = 'arraybuffer';
  ws.onopen = () => setStatus('Đã nối với croc');
  ws.onclose = () => { setStatus('Mất kết nối với croc (cửa sổ dòng lệnh đã đóng?)'); setBadge('off'); };
  ws.onmessage = (ev) => {
    if (typeof ev.data === 'string') {
      let m;
      try { m = JSON.parse(ev.data); } catch { return; }
      onMessage(m);
    } else if (role === 'viewer') {
      const dv = new DataView(ev.data);
      player.onFrame(dv.getUint8(0), (dv.getUint8(1) & 1) !== 0, dv.getUint32(2), new Uint8Array(ev.data, 6));
    }
  };
}

function sendJSON(m) { if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(m)); }

function sendFrame(track, key, ts, data) {
  if (!ws || ws.readyState !== WebSocket.OPEN) return false;
  // The page must not queue seconds of video behind a slow socket.
  if (!key && track !== TRACK_AUDIO && ws.bufferedAmount > 4e6) return false;
  const buf = new Uint8Array(6 + data.byteLength);
  buf[0] = track; buf[1] = key ? 1 : 0;
  new DataView(buf.buffer).setUint32(2, ts >>> 0);
  buf.set(data, 6);
  ws.send(buf);
  return true;
}

function onMessage(m) {
  switch (m.type) {
    case 'init':
      role = m.role;
      if (role === 'host') studio.init(m); else player.init(m);
      break;
    case 'stats': if (role === 'host') studio.stats(m); else player.stats(m); break;
    case 'chat': chat.show(m); break;
    case 'state': onState(m.state, m.reason); break;
    case 'force_keyframe': studio.forceKeyframe(); break;
    case 'abr_bitrate': studio.setBitrate(m.high_bps); break;
    case 'invite': studio.setInvite(m.invite_code); break;
    case 'error': setStatus('Lỗi: ' + m.reason); break;
  }
}

function onState(state, reason) {
  const text = {
    live: 'Đang phát', paused: 'Streamer mất kết nối, đang chờ…', reconnecting: 'Đang nối lại relay…',
    source_switched: 'Streamer vừa đổi nguồn', ended: 'Buổi live đã kết thúc', error: 'Lỗi',
  }[state] || state;
  setStatus(reason ? `${text}: ${reason}` : text);
  if (state !== 'source_switched') setBadge(state === 'ended' || state === 'error' ? 'off' : state);
  if (role === 'viewer') player.onState(state);
  if (role === 'host') studio.onState(state);
  sendJSON({ type: 'page_event', event: 'state', state, wall_ms: Date.now() });
}

// ---------------------------------------------------------------- chat
const chat = {
  bucket: 5, last: performance.now(),
  // At most 5 messages or reactions per second, as the relay enforces.
  allow() {
    const now = performance.now();
    this.bucket = Math.min(5, this.bucket + (now - this.last) / 200);
    this.last = now;
    if (this.bucket < 1) return false;
    this.bucket -= 1;
    return true;
  },
  setup(root) {
    const form = root.querySelector('.chatForm');
    const input = form.querySelector('input');
    form.addEventListener('submit', (ev) => {
      ev.preventDefault();
      const text = input.value.trim();
      if (!text || !this.allow()) return;
      sendJSON({ type: 'send_chat', text });
      input.value = '';
    });
    const bar = root.querySelector('.reactions');
    for (const emoji of REACTIONS) {
      const b = document.createElement('button');
      b.textContent = emoji;
      b.addEventListener('click', () => { if (this.allow()) sendJSON({ type: 'send_reaction', emoji }); });
      bar.appendChild(b);
    }
  },
  show(m) {
    if (m.kind === 'reaction') { this.fly(m.emoji); return; }
    const who = m.sender_id === 0 ? 'Streamer' : `#${m.sender_id} ${m.pub_short}`;
    for (const list of document.querySelectorAll('main:not([hidden]) .messages')) {
      const li = document.createElement('li');
      const span = document.createElement('span');
      span.className = 'who'; span.textContent = who;
      li.append(span, document.createTextNode(m.text));
      list.appendChild(li);
      while (list.children.length > 200) list.firstChild.remove();
      list.scrollTop = list.scrollHeight;
    }
  },
  fly(emoji) {
    const area = role === 'viewer' ? $('flying') : null;
    if (!area) { setStatus('Cảm xúc từ người xem: ' + emoji); return; }
    const el = document.createElement('div');
    el.className = 'fly'; el.textContent = emoji;
    el.style.left = (10 + Math.random() * 80) + '%';
    area.appendChild(el);
    setTimeout(() => el.remove(), 2500);
  },
};

function statsList(dl, rows) {
  dl.replaceChildren();
  for (const [k, v] of rows) {
    const dt = document.createElement('dt'); dt.textContent = k;
    const dd = document.createElement('dd'); dd.textContent = v;
    dl.append(dt, dd);
  }
}

// scheduleSnapshots sends PNG snapshots at the seconds listed in ?snapshot=.
function scheduleSnapshots(canvasOf) {
  for (const at of (params.get('snapshot') || '').split(',').filter(Boolean)) {
    setTimeout(() => {
      try {
        sendJSON({ type: 'snapshot', name: `${role}-${at}s`, data_url: canvasOf().toDataURL('image/jpeg', 0.85) });
      } catch { /* nothing drawn yet */ }
    }, Number(at) * 1000);
  }
}

// ---------------------------------------------------------------- studio
const H264 = 'avc1.42E01F';
// Audio playout: margin after the slowest recent packet, and the excess
// buffer that makes the Player drop a packet to catch up.
const AUDIO_MARGIN = 0.02, AUDIO_SHRINK = 0.03, VIDEO_DECODE_MARGIN = 0.02;
// One black 1280x720 H.264 keyframe (Annex B, Constrained Baseline), encoded by
// Edge's WebCodecs encoder, for the decoder warm-up (Player.warmUp).
const WARMUP_KEYFRAME = 'AAAAAWdCAB+LZIFAFum4CGgIJoIhGSAAAAABaM48gAAAASWIgAFCH///D0UAA/5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTk5OTw==';
const LAYERS = {
  [TRACK_HIGH]: { width: 1280, height: 720, fps: 30, bitrate: 2_000_000 },
  [TRACK_LOW]: { width: 640, height: 360, fps: 24, bitrate: 300_000 },
};

const studio = {
  base: null, // captureBaseMs on the performance.now() timeline
  stream: null, kind: null, stopSource: null, videoReader: null,
  encoders: {}, canvases: {}, forceKey: { 1: true, 2: true }, frameCount: 0, nextLowTs: 0,
  highBps: LAYERS[TRACK_HIGH].bitrate, simulcast: false, micOn: true,
  audioCtx: null, audioNode: null, audioSource: null, audioReader: null, audioEncoder: null, audioTs0: null, audioSamples: 0,
  sent: { video: 0, audio: 0, key: 0 }, started: false, ended: false, lastStats: null,
  // Beep onsets of the virtual camera measure how late audio is stamped.
  quietSince: null, stampErrors: [], audioPath: null,
  // How long after its timestamp each encoded chunk leaves the encoder.
  lags: { audio: [], video: [] },

  init(m) {
    $('studio').hidden = false;
    $('viewers').hidden = false;
    if (m.origin_wall_ms > 0 && this.base === null) {
      // The page reloaded during the broadcast: keep the stream's clock.
      this.base = performance.now() - (Date.now() - m.origin_wall_ms);
    }
    if (m.invite_code) this.setInvite(m.invite_code);
    if (m.live) setBadge('live');
    if (this.started) return;
    this.started = true;
    this.simulcast = params.get('simulcast') === '1' || !!m.simulcast;
    $('simulcast').checked = this.simulcast;
    chat.setup($('studio'));
    for (const b of document.querySelectorAll('[data-source]')) {
      b.addEventListener('click', () => this.switchSource(b.dataset.source).catch((e) => setStatus('Không mở được nguồn: ' + e.message)));
    }
    $('fileInput').addEventListener('change', (ev) => {
      const file = ev.target.files[0];
      if (file) this.switchSource('file', file).catch((e) => setStatus('Không mở được tệp: ' + e.message));
    });
    $('simulcast').addEventListener('change', (ev) => this.setSimulcast(ev.target.checked));
    $('mic').addEventListener('click', () => {
      this.micOn = !this.micOn;
      $('mic').textContent = this.micOn ? '🎙️ Tắt mic' : '🎙️ Bật mic';
    });
    $('endLive').addEventListener('click', () => { this.ended = true; sendJSON({ type: 'end_live' }); });
    $('rotate').addEventListener('click', () => sendJSON({ type: 'rotate_invite' }));
    $('copyInvite').addEventListener('click', () => {
      const code = $('invite').textContent;
      navigator.clipboard?.writeText(code).then(() => setStatus('Đã copy mã mời'), () => setStatus('Hãy chọn và copy mã bằng tay'));
    });
    const auto = params.get('autostart');
    if (auto) this.switchSource(auto).catch((e) => setStatus('Không mở được nguồn: ' + e.message));
    // Scheduled switches for tests: switch=webcam@20,canvas@40 (seconds).
    for (const item of (params.get('switch') || '').split(',').filter(Boolean)) {
      const [kind, at] = item.split('@');
      setTimeout(() => this.switchSource(kind).catch((e) => {
        setStatus('Không đổi được nguồn: ' + e.message);
        sendJSON({ type: 'page_event', event: 'switch_failed', source: kind, reason: e.message, wall_ms: Date.now() });
      }), Number(at) * 1000);
    }
    if (params.get('mute')) setTimeout(() => {
      this.micOn = false;
      $('mic').textContent = '🎙️ Bật mic';
      sendJSON({ type: 'page_event', event: 'mic_off', wall_ms: Date.now() });
    }, Number(params.get('mute')) * 1000);
    if (params.get('end')) setTimeout(() => { this.ended = true; sendJSON({ type: 'end_live' }); }, Number(params.get('end')) * 1000);
    scheduleSnapshots(() => {
      const v = $('preview');
      const c = document.createElement('canvas');
      c.width = v.videoWidth || 1280; c.height = v.videoHeight || 720;
      c.getContext('2d').drawImage(v, 0, 0, c.width, c.height);
      return c;
    });
    setInterval(() => this.report(), 1000);
  },

  setInvite(code) { $('invite').textContent = code; },
  onState(state) { if (state === 'ended') this.stop(); },

  ensureClock() {
    if (this.base !== null) return;
    this.base = performance.now();
    sendJSON({ type: 'origin', wall_ms: Date.now() });
  },
  now() { return Math.max(0, Math.round(performance.now() - this.base)); },

  async openSource(kind, file) {
    switch (kind) {
      case 'webcam': {
        // A camera track read at once may end right away (seen with
        // Chromium's fake capture device); give it a moment, and retry once.
        for (let attempt = 0; ; attempt++) {
          const stream = await navigator.mediaDevices.getUserMedia({
            video: { width: { ideal: 1280 }, height: { ideal: 720 }, frameRate: { ideal: 30 } },
            audio: { channelCount: 1, echoCancellation: true } });
          await new Promise((r) => setTimeout(r, 200));
          const live = stream.getVideoTracks().every((t) => t.readyState === 'live');
          if (live || attempt > 0) return { stream };
          for (const t of stream.getTracks()) t.stop();
        }
      }
      case 'screen':
        return { stream: await navigator.mediaDevices.getDisplayMedia({ video: { frameRate: 30 }, audio: true }) };
      case 'file': {
        const video = document.createElement('video');
        video.src = URL.createObjectURL(file); video.loop = true; video.muted = true; video.playsInline = true;
        await video.play();
        const stream = video.captureStream ? video.captureStream() : video.mozCaptureStream();
        return { stream, stop: () => { video.pause(); URL.revokeObjectURL(video.src); } };
      }
      case 'canvas': return virtualCamera(this);
      default: throw new Error('nguồn không hỗ trợ: ' + kind);
    }
  },

  // switchSource replaces the source while the broadcast goes on: same
  // stream clock, same encoders, a keyframe on every layer right away.
  async switchSource(kind, file, reopen = false) {
    if (!reopen) this.reopens = 0;
    const first = this.kind === null;
    const previous = this.kind;
    // Release the old source first: a camera may refuse to start while
    // another capture of the page still runs.
    this.stopCurrent();
    let next;
    try {
      next = await this.openSource(kind, file);
    } catch (e) {
      if (previous) this.switchSource(previous).catch(() => {});
      throw e;
    }
    this.ensureClock();
    this.kind = kind; this.stream = next.stream; this.stopSource = next.stop || null;
    for (const b of document.querySelectorAll('[data-source]')) b.classList.toggle('active', b.dataset.source === kind);
    $('preview').srcObject = this.stream;
    await this.ensureEncoders();
    this.forceKeyframe();
    const videoTrack = this.stream.getVideoTracks()[0];
    if (videoTrack) this.readVideo(videoTrack);
    this.attachAudio(this.stream.getAudioTracks()[0]);
    if (!first) sendJSON({ type: 'source_switched' });
    sendJSON({ type: 'page_event', event: 'source', source: kind, wall_ms: Date.now() });
    setStatus('Đang phát từ: ' + kind);
  },

  // problem reports the first failure of each kind to the status line and to
  // the metrics.
  problem(kind, e) {
    this.problems = this.problems || {};
    if (this.problems[kind]) return;
    this.problems[kind] = true;
    setStatus(`Lỗi (${kind}): ${e.message}`);
    sendJSON({ type: 'page_event', event: 'problem', kind, reason: String(e.message), source: this.kind, wall_ms: Date.now() });
  },

  stopCurrent() {
    if (this.videoReader) { this.videoReader.cancel().catch(() => {}); this.videoReader = null; }
    if (this.audioReader) { this.audioReader.cancel().catch(() => {}); this.audioReader = null; }
    if (this.stream) for (const t of this.stream.getTracks()) t.stop();
    if (this.stopSource) this.stopSource();
    this.stream = null; this.stopSource = null;
  },

  stop() {
    this.stopCurrent();
    for (const e of Object.values(this.encoders)) if (e.state !== 'closed') e.close();
    this.encoders = {};
    if (this.audioEncoder && this.audioEncoder.state !== 'closed') this.audioEncoder.close();
    this.audioEncoder = null;
  },

  async ensureEncoders() {
    if (!this.encoders[TRACK_HIGH]) this.encoders[TRACK_HIGH] = await this.makeEncoder(TRACK_HIGH);
    if (this.simulcast && !this.encoders[TRACK_LOW]) this.encoders[TRACK_LOW] = await this.makeEncoder(TRACK_LOW);
    if (!this.audioEncoder) await this.makeAudioEncoder();
  },

  encoderConfig(track) {
    const l = LAYERS[track];
    return {
      codec: H264, width: l.width, height: l.height, framerate: l.fps,
      bitrate: track === TRACK_HIGH ? this.highBps : l.bitrate,
      latencyMode: 'realtime', avc: { format: 'annexb' },
    };
  },

  async makeEncoder(track) {
    const config = this.encoderConfig(track);
    const support = await VideoEncoder.isConfigSupported(config);
    if (!support.supported) throw new Error('trình duyệt không mã hóa được H.264 ' + LAYERS[track].height + 'p');
    const encoder = new VideoEncoder({
      output: (chunk) => {
        const data = new Uint8Array(chunk.byteLength);
        chunk.copyTo(data);
        const key = chunk.type === 'key';
        if (track === TRACK_HIGH) this.lags.video.push(this.now() - chunk.timestamp / 1000);
        if (sendFrame(track, key, Math.round(chunk.timestamp / 1000), data)) {
          this.sent.video++;
          if (track === TRACK_LOW) this.sent.low = (this.sent.low || 0) + 1;
          if (key) this.sent.key++;
        }
      },
      error: (e) => { setStatus('Lỗi bộ mã hóa video: ' + e.message); delete this.encoders[track]; },
    });
    encoder.configure(config);
    const canvas = new OffscreenCanvas(LAYERS[track].width, LAYERS[track].height);
    this.canvases[track] = { canvas, ctx: canvas.getContext('2d', { alpha: false }) };
    this.forceKey[track] = true;
    return encoder;
  },

  async makeAudioEncoder() {
    const config = { codec: 'opus', sampleRate: 48000, numberOfChannels: 1, bitrate: 24000, opus: { frameDuration: 20000 } };
    this.audioConfig = config;
    if (!(await AudioEncoder.isConfigSupported(config)).supported) { setStatus('Trình duyệt không mã hóa được Opus: phát không tiếng'); return; }
    this.audioEncoder = new AudioEncoder({
      output: (chunk) => {
        const data = new Uint8Array(chunk.byteLength);
        chunk.copyTo(data);
        if (sendFrame(TRACK_AUDIO, false, Math.round(chunk.timestamp / 1000), data)) this.sent.audio++;
        this.lags.audio.push(this.now() - chunk.timestamp / 1000);
      },
      error: (e) => { setStatus('Lỗi bộ mã hóa âm thanh: ' + e.message); this.audioEncoder = null; },
    });
    this.audioEncoder.configure(config);
  },

  async setSimulcast(on) {
    this.simulcast = on;
    sendJSON({ type: 'set_simulcast', enabled: on });
    if (on) { await this.ensureEncoders(); this.forceKeyframe(); }
    else if (this.encoders[TRACK_LOW]) { this.encoders[TRACK_LOW].close(); delete this.encoders[TRACK_LOW]; }
  },

  forceKeyframe() { this.forceKey[TRACK_HIGH] = true; this.forceKey[TRACK_LOW] = true; },

  setBitrate(bps) {
    const enc = this.encoders[TRACK_HIGH];
    if (!enc || enc.state !== 'configured' || bps === this.highBps) return;
    this.highBps = bps;
    enc.configure(this.encoderConfig(TRACK_HIGH));
    this.forceKeyframe(); // both layers keep one group
    setStatus(`Uplink chậm: 720p đổi sang ${Math.round(bps / 1000)} kbit/s`);
  },

  async readVideo(track) {
    const processor = new MediaStreamTrackProcessor({ track });
    const reader = processor.readable.getReader();
    this.videoReader = reader;
    let first = true;
    setTimeout(() => {
      if (!first || this.videoReader !== reader) return;
      this.problem('no_video_frames', new Error(`track ${track.readyState} muted=${track.muted} enabled=${track.enabled}`));
      // A capture that ended before its first frame (a camera that failed
      // to start) is opened again, twice at most per switch.
      if (track.readyState === 'ended' && this.reopens < 2 && this.kind !== 'file') {
        this.reopens++;
        sendJSON({ type: 'page_event', event: 'reopen', source: this.kind, wall_ms: Date.now() });
        this.switchSource(this.kind, null, true).catch((e) => this.problem('reopen', e));
      }
    }, 3000);
    for (;;) {
      let result;
      try { result = await reader.read(); } catch (e) {
        if (this.videoReader === reader) this.problem('video_read', e);
        return;
      }
      if (result.done) {
        // A switch cancels the old reader; only an unexpected end is a problem.
        if (this.videoReader === reader) this.problem('video_track_ended', new Error(track.readyState));
        return;
      }
      const frame = result.value;
      if (this.videoReader !== reader || this.ended) { frame.close(); return; }
      if (first) {
        first = false;
        sendJSON({ type: 'page_event', event: 'first_source_frame', source: this.kind, wall_ms: Date.now(),
          width: frame.displayWidth, height: frame.displayHeight, format: frame.format });
      }
      try { this.encodeFrame(frame); } catch (e) { this.problem('video_encode', e); } finally { frame.close(); }
    }
  },

  encodeFrame(frame) {
    const high = this.encoders[TRACK_HIGH];
    if (!high || high.state !== 'configured') return;
    if (high.encodeQueueSize > 2 && !this.forceKey[TRACK_HIGH]) return; // the encoder cannot keep up
    const ts = this.now();
    const key = this.forceKey[TRACK_HIGH] || this.frameCount % 30 === 0;
    this.frameCount++;
    this.encodeLayer(TRACK_HIGH, frame, ts, key);
    const low = this.encoders[TRACK_LOW];
    if (this.simulcast && low && low.state === 'configured') {
      // 24 frames a second, on a schedule: 4 of 5 frames of a 30 fps
      // source. A keyframe is encoded on both layers with the same
      // timestamp, so both layers share its group.
      const lowKey = key || this.forceKey[TRACK_LOW];
      const step = 1000 / LAYERS[TRACK_LOW].fps;
      if (lowKey || ts >= this.nextLowTs) {
        this.nextLowTs = Math.max(this.nextLowTs + step, ts - step);
        this.encodeLayer(TRACK_LOW, frame, ts, lowKey);
      }
    }
  },

  encodeLayer(track, frame, ts, key) {
    const { canvas, ctx } = this.canvases[track];
    drawFit(ctx, frame, canvas.width, canvas.height, frame.displayWidth, frame.displayHeight);
    const scaled = new VideoFrame(canvas, { timestamp: ts * 1000 });
    try { this.encoders[track].encode(scaled, { keyFrame: key }); } finally { scaled.close(); }
    if (key) this.forceKey[track] = false;
  },

  // attachAudio reads the audio track with MediaStreamTrackProcessor, which
  // hands over each 10 ms block as it is captured. A track that is not at
  // 48 kHz goes through WebAudio instead, which resamples but adds delay.
  attachAudio(track) {
    if (this.audioSource) { this.audioSource.disconnect(); this.audioSource = null; }
    this.quietSince = null;
    if (!track) return;
    const rate = track.getSettings().sampleRate;
    if (!rate || rate === 48000) { this.audioPath = 'track-processor'; this.readAudio(track); return; }
    this.audioPath = 'webaudio';
    this.attachWebAudio(track);
  },

  async readAudio(track) {
    const reader = new MediaStreamTrackProcessor({ track }).readable.getReader();
    this.audioReader = reader;
    for (;;) {
      let result;
      try { result = await reader.read(); } catch { return; }
      if (result.done) return;
      const ad = result.value;
      if (this.audioReader !== reader) { ad.close(); return; }
      try {
        if (ad.sampleRate !== 48000) { this.audioPath = 'unsupported-rate-' + ad.sampleRate; continue; }
        const mono = new Float32Array(ad.numberOfFrames);
        ad.copyTo(mono, { planeIndex: 0, format: 'f32-planar' });
        this.encodeAudio(mono);
      } catch (e) { setStatus('Lỗi đọc âm thanh: ' + e.message); } finally { ad.close(); }
    }
  },

  attachWebAudio(track) {
    if (!this.audioCtx) {
      this.audioCtx = new AudioContext({ sampleRate: 48000 });
      // ScriptProcessorNode: 1024 mono samples (21 ms) per call.
      this.audioNode = this.audioCtx.createScriptProcessor(1024, 1, 1);
      this.audioNode.onaudioprocess = (ev) => { if (this.audioSource) this.encodeAudio(ev.inputBuffer.getChannelData(0)); };
      const silent = this.audioCtx.createGain();
      silent.gain.value = 0;
      this.audioNode.connect(silent).connect(this.audioCtx.destination);
    }
    this.audioCtx.resume().catch(() => {});
    this.audioSource = this.audioCtx.createMediaStreamSource(new MediaStream([track]));
    this.audioSource.connect(this.audioNode);
  },

  encodeAudio(samples) {
    if (!this.audioEncoder || this.audioEncoder.state !== 'configured' || !this.micOn || this.base === null) {
      this.audioTs0 = null;
      return;
    }
    // Count samples for a steady timeline; re-anchor when it drifts from the
    // clock by more than 40 ms (a stall, or the mic was off).
    const estimate = performance.now() - this.base - samples.length / 48;
    let ts = this.audioTs0 === null ? estimate : this.audioTs0 + this.audioSamples / 48;
    if (this.audioTs0 === null || Math.abs(ts - estimate) > 40) {
      // The Opus encoder stamps its output by counting samples, so after a
      // gap (a source switch, the mic off) it must restart from the new
      // input timestamp, or the audio falls behind the picture.
      if (this.audioEncoded) {
        this.audioEncoder.reset();
        this.audioEncoder.configure(this.audioConfig);
        this.audioRestarts = (this.audioRestarts || 0) + 1;
      }
      this.audioTs0 = estimate; this.audioSamples = 0; ts = estimate;
    }
    this.audioEncoded = true;
    this.audioSamples += samples.length;
    if (this.kind === 'canvas') this.measureBeep(samples, ts);
    const data = new AudioData({
      format: 'f32', sampleRate: 48000, numberOfFrames: samples.length, numberOfChannels: 1,
      timestamp: Math.max(0, Math.round(ts * 1000)), data: new Float32Array(samples),
    });
    try { this.audioEncoder.encode(data); } finally { data.close(); }
  },

  // measureBeep finds the onset of the virtual camera's beep, which starts at
  // every full second of the stream clock, and records how far from it the
  // audio was stamped.
  measureBeep(samples, ts) {
    for (let i = 0; i < samples.length; i++) {
      const loud = Math.abs(samples[i]) > 0.05;
      const t = ts + i / 48;
      if (!loud) { if (this.quietSince === null) this.quietSince = t; continue; }
      if (this.quietSince !== null && t - this.quietSince > 300) {
        let err = t % 1000;
        if (err > 500) err -= 1000;
        this.stampErrors.push(err);
        if (this.stampErrors.length > 20) this.stampErrors.shift();
      }
      this.quietSince = null;
    }
  },

  stats(m) {
    $('viewerCount').textContent = m.viewer_count;
    const tbody = $('viewerTable').querySelector('tbody');
    tbody.replaceChildren();
    for (const v of m.viewers || []) {
      const tr = document.createElement('tr');
      for (const text of [v.id, v.pub_short, v.layer === 1 ? '720p' : v.layer === 2 ? '360p' : '—']) {
        const td = document.createElement('td'); td.textContent = text; tr.appendChild(td);
      }
      const td = document.createElement('td');
      const kick = document.createElement('button');
      kick.textContent = 'Kick';
      kick.addEventListener('click', () => sendJSON({ type: 'kick_viewer', viewer_id: v.id }));
      td.appendChild(kick); tr.appendChild(td); tbody.appendChild(tr);
    }
    this.lastStats = m;
  },

  report() {
    const m = this.lastStats || {};
    statsList($('hostStats'), [
      ['Nguồn', this.kind || '—'], ['Khung đã gửi', this.sent.video], ['Keyframe', this.sent.key],
      ['Gói Opus', this.sent.audio], ['720p', Math.round(this.highBps / 1000) + ' kbit/s'],
      ['Simulcast', this.simulcast ? 'bật' : 'tắt'], ['RTT relay', (m.rtt_ms ?? '—') + ' ms'],
      ['Relay gửi ra', (m.server_out_kbps ?? 0) + ' kbit/s'], ['Người xem chậm', m.slow_viewers ?? 0],
    ]);
    if (this.kind) {
      sendJSON({ type: 'page_event', event: 'studio', wall_ms: Date.now(), sent_video: this.sent.video,
        sent_key: this.sent.key, sent_audio: this.sent.audio, sent_low: this.sent.low || 0, source: this.kind, high_bps: this.highBps,
        simulcast: this.simulcast, viewer_count: m.viewer_count ?? 0, audio_path: this.audioPath,
        audio_stamp_error_ms: this.stampErrors.length ? median(this.stampErrors) : null,
        audio_encoder_lag_ms: this.lags.audio.length ? median(this.lags.audio) : null,
        audio_encoder_restarts: this.audioRestarts || 0,
        video_encoder_lag_ms: this.lags.video.length ? median(this.lags.video) : null });
      this.lags = { audio: [], video: [] };
    }
  },
};

function median(values) {
  const v = [...values].sort((a, b) => a - b);
  return Math.round(v[v.length >> 1] * 10) / 10;
}

// drawFit letterboxes a source of w×h into a canvas of W×H.
function drawFit(ctx, source, W, H, w, h) {
  const scale = Math.min(W / w, H / h);
  const dw = Math.round(w * scale), dh = Math.round(h * scale);
  if (dw !== W || dh !== H) { ctx.fillStyle = '#000'; ctx.fillRect(0, 0, W, H); }
  ctx.drawImage(source, (W - dw) >> 1, (H - dh) >> 1, dw, dh);
}

// virtualCamera draws a test picture with the stream clock and beeps for
// 100 ms at every full second, so that delay and lip sync show on the Player.
function virtualCamera(s) {
  const canvas = document.createElement('canvas');
  canvas.width = 1280; canvas.height = 720;
  const ctx = canvas.getContext('2d');
  let n = 0;
  const clock = () => (s.base === null ? 0 : performance.now() - s.base);
  const draw = () => {
    const t = clock();
    ctx.fillStyle = `hsl(${(t / 40) % 360}, 45%, 22%)`;
    ctx.fillRect(0, 0, 1280, 720);
    ctx.fillStyle = '#fff';
    ctx.fillRect((t / 4) % 1280, 600, 40, 80);
    if (t % 1000 < 100) {
      ctx.fillStyle = '#e5484d'; ctx.beginPath(); ctx.arc(1180, 100, 50, 0, 7); ctx.fill(); ctx.fillStyle = '#fff';
    }
    ctx.font = 'bold 120px system-ui, sans-serif';
    ctx.fillText(`${Math.round(t)} ms`, 80, 330);
    ctx.font = '36px system-ui, sans-serif';
    ctx.fillText(`croc-quic cam ảo · khung ${n++} · ${new Date().toISOString().slice(11, 23)}`, 80, 420);
  };
  draw();
  const timer = setInterval(draw, 1000 / 30);
  const stream = canvas.captureStream(30);
  const ac = new AudioContext({ sampleRate: 48000 });
  const osc = ac.createOscillator();
  osc.frequency.value = 1000;
  const gain = ac.createGain();
  gain.gain.value = 0;
  const dest = ac.createMediaStreamDestination();
  osc.connect(gain).connect(dest);
  osc.start();
  const beeper = setInterval(() => { gain.gain.value = clock() % 1000 < 100 ? 0.3 : 0; }, 5);
  ac.resume().catch(() => {});
  stream.addTrack(dest.stream.getAudioTracks()[0]);
  return { stream, stop: () => { clearInterval(timer); clearInterval(beeper); osc.stop(); ac.close(); } };
}

// ---------------------------------------------------------------- player
const player = {
  ready: false, joined: false, originMs: 0, ctx2d: null,
  decoder: null, track: 0, needKey: true, queue: [], decodeErrors: 0, maxQueue: 8,
  // LocalSteadyClock: offset = EMA of (arrival − TsOffsetMs), dev = EMA of |error|.
  offset: null, dev: 5,
  // AudioClock: a packet of TsOffsetMs ts plays at context time ts/1000 + audioOffset.
  audioCtx: null, audioDecoder: null, unmuted: false, audioOffset: null, lastAudio: -1e9, audioPackets: 0,
  mode: 'local',
  m: { drawn: 0, within: 0, lateSkip: 0, deltas: [], drawnTotal: 0, withinTotal: 0, lateSkipTotal: 0,
       firstPerf: null, firstWall: null, lastTs: null, lastDrawWall: 0 },
  lastStats: {}, arrival: { audio: [], video: [] }, audioOut: [], arrivedAt: new Map(),

  init(m) {
    $('player').hidden = false;
    if (m.joined) {
      this.joined = true;
      this.originMs = m.stream_origin_ms || 0;
      $('overlay').textContent = this.m.firstPerf === null ? 'Đang chờ hình…' : '';
      setStatus(`Đã vào phòng: người xem #${m.viewer_id} · khóa streamer khớp mã mời`);
      setBadge('live');
    }
    if (this.ready) return;
    this.ready = true;
    chat.setup($('player'));
    this.ctx2d = $('canvas').getContext('2d', { alpha: false });
    this.makeDecoder();
    $('unmute').addEventListener('click', () => this.unmute());
    $('layer').addEventListener('change', (ev) => sendJSON({ type: 'set_layer', layer: Number(ev.target.value) }));
    $('fullscreen').addEventListener('click', () => $('screen').requestFullscreen?.());
    if (params.get('unmute') === '1') this.unmute();
    if (params.get('layer')) sendJSON({ type: 'set_layer', layer: Number(params.get('layer')) });
    if (!m.joined) this.warmUp();
    setInterval(() => this.render(), 4);
    setInterval(() => this.report(), 1000);
    scheduleSnapshots(() => $('canvas'));
  },

  // warmUp runs one keyframe through the decoder while croc joins the room:
  // the first decode starts the platform decoder, which can take more than
  // half a second, and that should not delay the first picture. The keyframe
  // is WARMUP_KEYFRAME, so no video encoder has to start first (that took
  // about a second more); a page whose decoder rejects it encodes one.
  async warmUp() {
    const t0 = performance.now();
    let ok = false, method = 'embedded';
    try {
      const data = Uint8Array.from(atob(WARMUP_KEYFRAME), (c) => c.charCodeAt(0));
      this.warming = true;
      this.decoder.decode(new EncodedVideoChunk({ type: 'key', timestamp: 0, data }));
      await this.decoder.flush();
      ok = true;
    } catch {
      await new Promise((r) => setTimeout(r, 0)); // the decoder is being replaced
      method = 'encoder';
      ok = await this.warmUpWithEncoder();
    }
    this.warming = false;
    this.needKey = true;
    sendJSON({ type: 'player_ready', warmup_ms: Math.round(performance.now() - t0), warmed: ok, warmup_method: method });
  },

  async warmUpWithEncoder() {
    let ok = false;
    try {
      let chunk = null;
      const enc = new VideoEncoder({ output: (c) => { chunk = new Uint8Array(c.byteLength); c.copyTo(chunk); }, error: () => {} });
      enc.configure({ codec: H264, width: 1280, height: 720, bitrate: 1_000_000, framerate: 30, latencyMode: 'realtime', avc: { format: 'annexb' } });
      const canvas = new OffscreenCanvas(1280, 720);
      canvas.getContext('2d').fillRect(0, 0, 1280, 720);
      const frame = new VideoFrame(canvas, { timestamp: 0 });
      enc.encode(frame, { keyFrame: true });
      frame.close();
      await enc.flush();
      enc.close();
      if (chunk) {
        this.warming = true;
        this.decoder.decode(new EncodedVideoChunk({ type: 'key', timestamp: 0, data: chunk }));
        await this.decoder.flush();
        ok = true;
      }
    } catch { /* no encoder here: the first frame pays for the start-up */ }
    return ok;
  },

  makeDecoder() {
    if (this.decoder && this.decoder.state !== 'closed') this.decoder.close();
    this.decoder = new VideoDecoder({
      output: (frame) => this.onDecoded(frame),
      error: () => { this.decodeErrors++; setTimeout(() => this.makeDecoder(), 0); },
    });
    this.decoder.configure({ codec: H264, optimizeForLatency: true });
    this.needKey = true;
  },

  onFrame(track, key, ts, data) {
    if (track === TRACK_AUDIO) { this.onAudio(ts, data); return; }
    if (this.originMs) this.arrival.video.push(Date.now() - (this.originMs + ts));
    if (this.audioCtx && this.unmuted) {
      // The audio clock must wait for the picture too: keep when video
      // frames arrive, on the audio context's clock (see playAudio).
      const vt = this.videoTransits || (this.videoTransits = []);
      vt.push(this.audioCtx.currentTime - ts / 1000);
      if (vt.length > 60) vt.shift();
    }
    if (!this.firstChunk) {
      this.firstChunk = true;
      sendJSON({ type: 'page_event', event: 'first_chunk', wall_ms: Date.now(), key, ts_ms: ts });
    }
    if (track !== this.track) {
      if (!key) return;
      this.track = track; // the relay changed the layer at this keyframe
      this.makeDecoder();
    }
    if (this.needKey) {
      if (!key) return;
      this.needKey = false;
    }
    if (this.decoder.state !== 'configured') return;
    try {
      this.decoder.decode(new EncodedVideoChunk({ type: key ? 'key' : 'delta', timestamp: ts * 1000, data }));
    } catch { this.decodeErrors++; this.makeDecoder(); }
  },

  onDecoded(frame) {
    if (this.warming) { frame.close(); return; }
    const ts = frame.timestamp / 1000;
    if (!this.firstDecoded) {
      this.firstDecoded = true;
      sendJSON({ type: 'page_event', event: 'first_decoded', wall_ms: Date.now(), ts_ms: ts });
    }
    const obs = performance.now() - ts;
    if (this.offset === null) this.offset = obs;
    else {
      const err = obs - this.offset;
      this.offset += 0.05 * err;
      this.dev += 0.05 * (Math.abs(err) - this.dev);
    }
    this.queue.push(frame);
    while (this.queue.length > this.maxQueue) { this.queue.shift().close(); this.m.lateSkip++; }
  },

  // clock returns the master clock in stream milliseconds: the audio being
  // heard while sound is on and arriving, else a steady local clock.
  clock() {
    const now = performance.now();
    const local = this.offset === null ? null : now - this.offset - Math.min(1.5 * this.dev, 20);
    if (this.unmuted && this.audioCtx && this.audioOffset !== null && now - this.lastAudio <= 200) {
      this.mode = 'audio';
      const audible = this.audioCtx.currentTime - (this.audioCtx.outputLatency || this.audioCtx.baseLatency || 0);
      const audio = (audible - this.audioOffset) * 1000;
      if (local !== null) this.avGap = audio - local;
      return audio;
    }
    this.mode = 'local';
    // Hold frames back by about the arrival jitter, at most 20 ms.
    return local;
  },

  // render applies the drawing rule to delta = frame time − master clock:
  // above +30 ms wait, from −80 to +30 ms draw now, below −80 ms skip the
  // frame when a newer one is waiting (else draw it rather than freeze).
  render() {
    while (this.queue.length) {
      const master = this.clock();
      if (master === null) return;
      const frame = this.queue[0];
      const delta = frame.timestamp / 1000 - master;
      if (delta > 30) return;
      this.queue.shift();
      if (delta < -80 && this.queue.length > 0) { frame.close(); this.m.lateSkip++; continue; }
      this.draw(frame, delta);
    }
  },

  draw(frame, delta) {
    const c = $('canvas');
    if (c.width !== frame.displayWidth || c.height !== frame.displayHeight) {
      c.width = frame.displayWidth; c.height = frame.displayHeight;
    }
    this.ctx2d.drawImage(frame, 0, 0, c.width, c.height);
    const ts = frame.timestamp / 1000;
    frame.close();
    const m = this.m;
    if (m.firstPerf === null) {
      m.firstPerf = performance.now(); m.firstWall = Date.now();
      $('overlay').textContent = '';
      sendJSON({ type: 'page_event', event: 'first_frame', wall_ms: m.firstWall, perf_ms: Math.round(m.firstPerf), ts_ms: ts });
    }
    m.drawn++; m.drawnTotal++; m.lastTs = ts; m.lastDrawWall = Date.now();
    if (Math.abs(delta) <= 30) { m.within++; m.withinTotal++; }
    m.deltas.push(delta);
  },

  onAudio(ts, data) {
    this.lastAudio = performance.now();
    if (this.originMs) this.arrival.audio.push(Date.now() - (this.originMs + ts));
    this.audioPackets++;
    const previous = this.lastAudioTs;
    this.lastAudioTs = ts;
    if (!this.unmuted || !this.audioDecoder || this.audioDecoder.state !== 'configured') return;
    // The Opus decoder stamps its output by counting samples: after a gap in
    // the stream (the streamer switched sources) it must restart, or the
    // audio clock would run behind the picture by the length of the gap.
    if (previous !== undefined && Math.abs(ts - previous - 20) > 60) {
      this.audioDecoder.reset();
      this.audioDecoder.configure({ codec: 'opus', sampleRate: 48000, numberOfChannels: 1 });
      this.decoderRestarts = (this.decoderRestarts || 0) + 1;
    }
    // Remember when the packet arrived: the decoder may hand out its first
    // packets late, and the playout must follow arrivals, not decoding.
    this.arrivedAt.set(ts, this.audioCtx.currentTime);
    if (this.arrivedAt.size > 200) this.arrivedAt.delete(this.arrivedAt.keys().next().value);
    try { this.audioDecoder.decode(new EncodedAudioChunk({ type: 'key', timestamp: ts * 1000, data })); } catch { /* skip */ }
  },

  async unmute() {
    if (this.unmuted) return;
    try {
      this.audioCtx = this.audioCtx || new AudioContext({ sampleRate: 48000, latencyHint: 'interactive' });
      await this.audioCtx.resume();
    } catch (e) { setStatus('Trình duyệt chặn âm thanh: ' + e.message); return; }
    if (this.audioCtx.state !== 'running') { $('unmute').textContent = '🔇 Bấm để bật âm thanh'; return; }
    this.audioDecoder = new AudioDecoder({
      output: (ad) => this.playAudio(ad),
      error: (e) => setStatus('Lỗi giải mã âm thanh: ' + e.message),
    });
    this.audioDecoder.configure({ codec: 'opus', sampleRate: 48000, numberOfChannels: 1 });
    this.unmuted = true;
    $('unmute').textContent = '🔊 Đang bật âm thanh';
  },

  playAudio(ad) {
    const ctx = this.audioCtx;
    const ts = ad.timestamp / 1e6;
    if (this.lastAudioTs !== undefined) this.audioOut.push(ts * 1000 - this.lastAudioTs);
    const buffer = ctx.createBuffer(1, ad.numberOfFrames, ad.sampleRate);
    ad.copyTo(buffer.getChannelData(0), { planeIndex: 0, format: 'f32-planar' });
    ad.close();
    // Play AUDIO_MARGIN after the slowest packet of the last two seconds
    // (100 packets of 20 ms, and 60 video frames), so the buffer follows the
    // jitter of the path instead of a fixed 60 ms. A packet that would play late moves the
    // anchor later at once; a buffer longer than needed shrinks by dropping
    // one 20 ms packet at most every half second.
    const arrived = this.arrivedAt.get(Math.round(ts * 1000));
    this.arrivedAt.delete(Math.round(ts * 1000));
    const transits = this.transits || (this.transits = []);
    transits.push((arrived ?? ctx.currentTime) - ts);
    if (transits.length > 100) transits.shift();
    // The picture of a moment must be decoded before its sound is heard, or
    // the Player drops it as late: video frames, keyframes most, arrive later
    // than the audio of the same moment.
    const vt = this.videoTransits || [];
    const video = vt.length ? Math.max(...vt) + VIDEO_DECODE_MARGIN : -Infinity;
    const want = Math.max(Math.max(...transits), video) + AUDIO_MARGIN;
    if (this.audioOffset === null || ts + this.audioOffset < ctx.currentTime + 0.005 || want - this.audioOffset > 0.08) {
      this.audioOffset = Math.max(want, ctx.currentTime + 0.01 - ts);
      this.reanchors = (this.reanchors || 0) + 1;
    } else if (this.audioOffset - want > AUDIO_SHRINK && performance.now() - (this.lastShrink || 0) > 500) {
      this.audioOffset -= buffer.duration;
      this.lastShrink = performance.now();
      this.shrinks = (this.shrinks || 0) + 1;
      return; // this packet is dropped; the next one plays where it would have
    }
    const source = ctx.createBufferSource();
    source.buffer = buffer;
    source.connect(ctx.destination);
    source.start(ts + this.audioOffset);
  },

  onState(state) {
    if (state === 'ended') $('overlay').textContent = 'Buổi live đã kết thúc';
    if (state === 'error') $('overlay').textContent = 'Không vào được phòng';
    if (state === 'paused') $('overlay').textContent = 'Streamer mất kết nối, đang chờ…';
    if (state === 'live') $('overlay').textContent = this.m.firstPerf === null ? 'Đang chờ hình…' : '';
  },

  stats(m) { this.lastStats = m; },

  report() {
    const m = this.m, s = this.lastStats;
    const abs = m.deltas.map(Math.abs).sort((a, b) => a - b);
    const pct = (p) => (abs.length ? Math.round(abs[Math.min(abs.length - 1, Math.floor(p * abs.length))]) : null);
    const latency = m.lastTs !== null && this.originMs ? m.lastDrawWall - (this.originMs + m.lastTs) : null;
    m.lateSkipTotal += m.lateSkip;
    statsList($('playerStats'), [
      ['FPS', m.drawn], ['RTT', (s.rtt_ms ?? '—') + ' ms'], ['Jitter window', (s.jitter_ms ?? '—') + ' ms'],
      ['Tầng', this.track === 1 ? '720p' : this.track === 2 ? '360p' : '—'],
      ['Đồng hồ', this.mode === 'audio' ? 'AudioClock' : 'LocalSteadyClock'],
      ['E2EE', s.e2ee_ok || this.joined ? 'Đã xác thực S_Pub' : '—'],
      ['|delta| ≤ 30 ms', m.drawnTotal ? (100 * m.withinTotal / m.drawnTotal).toFixed(1) + '%' : '—'],
      ['Trễ đầu-cuối', latency === null ? '—' : latency + ' ms'],
      ['Khung bỏ vì trễ', m.lateSkipTotal], ['Lỗi giải mã', this.decodeErrors],
    ]);
    sendJSON({
      type: 'player_metrics', wall_ms: Date.now(), perf_ms: Math.round(performance.now()),
      page_open_wall_ms: pageOpenWall, clock_mode: this.mode, layer: this.track,
      frames_drawn: m.drawn, within30: m.within, late_skipped: m.lateSkip,
      frames_drawn_total: m.drawnTotal, within30_total: m.withinTotal, late_skipped_total: m.lateSkipTotal,
      abs_delta_p50_ms: pct(0.5), abs_delta_p95_ms: pct(0.95), abs_delta_max_ms: abs.length ? Math.round(abs[abs.length - 1]) : null,
      first_frame_perf_ms: m.firstPerf === null ? null : Math.round(m.firstPerf),
      first_frame_wall_ms: m.firstWall, latency_ms: latency, decode_errors: this.decodeErrors,
      audio_packets: this.audioPackets, unmuted: this.unmuted, offset_dev_ms: Math.round(this.dev * 10) / 10,
      audio_minus_local_ms: this.avGap === undefined ? null : Math.round(this.avGap),
      audio_arrival_lag_ms: this.arrival.audio.length ? median(this.arrival.audio) : null,
      video_arrival_lag_ms: this.arrival.video.length ? median(this.arrival.video) : null,
      audio_decoded_ts_minus_sent_ms: this.audioOut.length ? median(this.audioOut) : null,
      audio_reanchors: this.reanchors || 0,
      audio_shrinks: this.shrinks || 0,
      audio_decoder_restarts: this.decoderRestarts || 0,
      ctx_minus_perf_ms: this.audioCtx ? Math.round(this.audioCtx.currentTime * 1000 - performance.now()) : null,
      ctx_state: this.audioCtx ? this.audioCtx.state : null,
      output_latency_ms: this.audioCtx ? Math.round(1000 * (this.audioCtx.outputLatency || this.audioCtx.baseLatency || 0)) : null,
      go_fps: s.fps ?? null, go_skipped: s.skipped ?? null,
    });
    m.drawn = 0; m.within = 0; m.lateSkip = 0; m.deltas = [];
    this.arrival = { audio: [], video: [] };
    this.audioOut = [];
  },
};

connect();
