// sheepdog /voice: the browser side of the audio pipe (plan §3.8, decisions
// D2 and D11). Microphone → capture worklet (16 kHz PCM16 frames) → /ws;
// /ws (24 kHz PCM16) → playback worklet (ring buffer) → speaker. No model
// logic lives here: the page only moves audio and a few control messages
// (dev/reference/ws-contract.md). Vanilla JS module, no build step.

import { AEC_HINT, aecStatus, aecWarn, isMobile } from './aec.js';
import { Handshake, clientReady } from './handshake.js';
import { visibilityMessage, cardsEnabled, cardBodyHTML, cardLabel } from './cards.js';
import { onThisComputer, parsePairing, isAppleMobile, pairHere, signIn, renewSession, classifyWsClose, keyStore, MSG, RELOAD } from './pairing.js';
import { createGate, keptLink } from './gate.js';
import { createWakeController, createPingTracker } from './wake.js';
import { createApprovals, newIdempotencyKey, openQuestions, pressCard, renderApprovalCardsHTML, pageTitle, withTicks } from './approvals.js';
import { createBuildReloader, takeReloadDraft } from './reload.js';
import { stepAgent, voiceKeyAction } from './shortcuts.js';
import { coalesce, joinLive, joinPage, keepEvents, micProblem, readActivity, stepOrder } from './model.js';
import { createUI, homeIcon, noVoice } from './ui.js';
import { createCallUI } from './callui.js';
import { FEATURE } from './call.js';
import { createFactory } from './factory.js';
import { createSettings } from './settings.js';
import { createChat } from './chat.js';
import { createFiles } from './files.js';
import { createSearch } from './search.js';
import { createSpaces } from './spaces.js';
import { createNotify } from './notify.js';
import { createMisread } from './misread.js';
import { createPlans } from './plans.js';
import { createAskFlow } from '../factory/asks.js';
import { applyUpdateBanner } from '/static/update-banner.js';

const $ = (id) => document.getElementById(id);

// ?dev=1 is the test page the scripts use, with the same call, answers and
// sign-in behind it; without it the page is the app (ui.js).
const DEV = new URLSearchParams(location.search).get('dev') === '1';
// A tab that was opened for the projects and came here: the next project would open in it and end the call.
if (window.name === 'projects') window.name = '';
let ui = null, plans = null;
let calls = null; // voice calls to an agent (callui.js); the test page has none
if (DEV) {
  const page = $('dev-page').content;
  document.body.prepend(page.querySelector('header'));
  $('app-main').replaceWith(page);
}

// The ping carries the playback counters, so it runs at the daemon's
// web.client.stats interval (5 s): at 15 s, three stats lines in a row
// repeated one sample and read as a frozen player (2026-09-24 18:21:30).
const PING_EVERY_MS = 5000;
const PONG_TIMEOUT_MS = 10000;
const RECONNECT_MIN_MS = 1000;
const RECONNECT_MAX_MS = 10000;
const MAX_WS_BUFFERED = 1 << 20; // drop mic frames if the socket backs up this far
const TRANSCRIPT_LINES = 8;
const ANSWER_MS = 8000; // a computer that takes longer does not answer
const LOOK_AFTER_MS = 3000, LOOK_FOR_MS = 5000; // is the computer still there, while a turn waits
const ACT_MS = 60_000; // an agent takes a prompt, stops or closes
const TURN_MS = 180_000; // a typed turn waits for the orchestrator
const LOOK_MS = 10_000; // how often to look whether the computer still answers
const DOUBLE_TAP_MS = 700;
const BUNDLED_FIXTURE = '/testdata/question.wav';

const state = {
  ctx: null,
  captureNode: null,
  playbackNode: null,
  micStream: null,
  micSource: null,
  fileBuffer: null,
  fileSource: null,
  fileName: '',
  source: 'mic',

  ws: null,
  wsState: 'idle', // idle | connecting | open | closed
  connectStartedAt: 0,
  userDisconnected: true,
  reconnectDelay: RECONNECT_MIN_MS,
  reconnectTimer: 0,
  reconnects: 0,
  pingTimer: 0,
  pongMs: null,
  // The /ws protocol handshake of the current connection (handshake.js).
  handshake: null,

  appState: null,
  seenAt: 0, // when appState was read
  lookedAt: 0, // when it was last asked for
  offline: false,
  items: [], // GET /api/conversation
  older: null, // where the page before them starts
  voiceEvents: [], // read so far, for activity
  activity: readActivity([]),
  hold: false, // the microphone is open only while the circle is held
  holdBy: '', // what holds it: 'pointer' or 'key'
  itemsRead: false,
  host: '',
  daemonId: '',
  eventsSource: null,
  eventsRetryTimer: 0,
  lastTypedAt: 0,

  muted: false,
  loud: 0, // how loud what plays is
  daemonMuted: false,
  voice: '…',
  voiceReason: '',
  voiceStalled: false,
  wasOpen: false, // this call was connected once
  paused: false, // why a call waits for Go on: 'hidden' (phone locked, other app) or 'mic'
  elsewhere: false, // another device took the call
  thinking: false, // the voice waits for the orchestrator
  asking: 0, // typed turns without an answer yet
  callNo: 0, // counts calls started and ended: what belongs to an older one stops
  calledAt: -DOUBLE_TAP_MS, // when the last one was started

  framesSent: 0,
  uplinkSeq: 0,
  bytesOut: 0,
  bytesIn: 0,
  framesDropped: 0,
  level: { peak: 0, rms: 0, muted: false, gated: false, gatedFrames: 0 },
  gate: { opts: {}, on: false, transitions: 0 }, // silence gate (dev/reference/ws-contract.md)
  playback: { speaking: false, state: 'idle', bufferedMs: 0, targetMs: 150, underruns: 0, drains: 0, dropped: 0, flushes: 0, playedMs: 0, rate: 1, stretchedMs: 0 },
  // The voice provider (status.provider), and what the playback policy was last set for.
  provider: '',
  playbackProvider: '',
  lastUnderruns: 0,
  flushSeq: 0,
  pendingFlushes: new Map(), // id → { kind, t0 }
  // aec: the microphone's echo cancellation as the browser reports it
  // ('true'/'false'/'unknown'), sent on the ping (dev/reference/ws-contract.md).
  aec: 'unknown',
  lastStopMs: null,
  lastFlushMs: null,

  transcript: [], // { dir, text, final, no, sent: into a call, failed: why it was not sent, turn: on its way, late: with no computer in reach }
  lineNo: 0,
  errorTimer: 0,
};

// ---------------------------------------------------------------- audio

function audioContextClass() {
  return window.AudioContext || window.webkitAudioContext;
}

// ensureAudio creates the AudioContext and both worklet nodes once. Call it
// from a user gesture the first time (autoplay policy: Chrome and Safari
// only start a context that was created or resumed inside a gesture).
function ensureAudio() {
  if (state.ctx) {
    // Never await resume(): outside a gesture Chrome leaves the promise
    // pending until one happens, and the caller would hang with it.
    if (state.ctx.state !== 'running') state.ctx.resume().catch(() => {});
    return state.audioReady;
  }
  state.audioReady = makeAudio().catch((err) => { state.ctx = null; throw err; });
  return state.audioReady;
}

async function makeAudio() {
  const AC = audioContextClass();
  if (!AC) throw new Error('Web Audio is not available in this browser');
  // Native device rate (48 kHz on most Macs, 44.1 kHz elsewhere): the
  // worklets resample. Forcing 16 kHz here is rejected by Safari.
  const ctx = new AC({ latencyHint: 'interactive' });
  state.ctx = ctx;
  ctx.resume().catch(() => {}); // synchronously inside the gesture (see above)
  if (!ctx.audioWorklet) throw new Error('AudioWorklet is not available (Safari 14.1+, Chrome 66+ required)');
  await ctx.audioWorklet.addModule('/voice/audio-capture.worklet.js');
  await ctx.audioWorklet.addModule('/voice/audio-playback.worklet.js');

  const playback = new AudioWorkletNode(ctx, 'sheepdog-playback', {
    numberOfInputs: 0, numberOfOutputs: 1, outputChannelCount: [1],
  });
  playback.port.onmessage = (e) => onPlaybackMessage(e.data);
  playback.connect(ctx.destination);
  if (ctx.createAnalyser) {
    state.meter = ctx.createAnalyser(); // for the ring of a call
    state.meter.fftSize = 1024;
    playback.connect(state.meter);
  }
  state.playbackNode = playback;
  state.playbackPolicySent = false;
  setPlaybackPolicy();

  const capture = new AudioWorkletNode(ctx, 'sheepdog-capture', {
    numberOfInputs: 1, numberOfOutputs: 1, outputChannelCount: [1],
    processorOptions: { muted: quiet(), gate: state.gate.opts },
  });
  capture.port.onmessage = (e) => onCaptureMessage(e.data);
  // A worklet is only rendered while it is connected to the destination;
  // its output is unused, so route it through a zero gain.
  const sink = ctx.createGain();
  sink.gain.value = 0;
  capture.connect(sink).connect(ctx.destination);
  state.captureNode = capture;

  ctx.onstatechange = () => render();
  console.log(`[voice] audio context ${ctx.sampleRate} Hz, base latency ${Math.round((ctx.baseLatency || 0) * 1000)} ms`);
  return ctx;
}

function monoNow() {
  return Math.max(0, Math.round(performance.now()));
}

function rttNow() {
  return state.pongMs == null ? undefined : Math.max(0, Math.round(state.pongMs));
}

function onCaptureMessage(m) {
  if (m.type === 'level') {
    state.level = m;
    return;
  }
  if (m.type === 'silence') {
    // The gate flipped: tell the daemon before (on) / after (off) the
    // frames it affects, exactly like mute.
    state.gate.on = m.on;
    state.gate.transitions++;
    const msg = { type: 'silence', on: m.on, mono_ms: monoNow(), rtt_ms: rttNow() };
    if (m.on) {
      msg.seq = state.uplinkSeq;
      if (m.speechEndMs != null) {
        const hop = (state.ctx && typeof m.audioTime === 'number')
          ? Math.max(0, Math.round((state.ctx.currentTime - m.audioTime) * 1000))
          : 0;
        msg.speech_end_ms = m.speechEndMs + hop;
      }
    }
    send(msg);
    console.log(`[voice] silence gate ${m.on ? 'on' : 'off'} (peak ${Math.round(m.peak)} LSB, frames sent ${state.framesSent})`);
    return;
  }
  if (m.type !== 'frame') return;
  if (quiet()) return; // the worklet already stops; belt and braces
  if (calls && !calls.call.hears()) return; // nobody, or not yet known who, listens
  const ws = state.ws;
  if (!ws || ws.readyState !== WebSocket.OPEN) return;
  if (ws.bufferedAmount > MAX_WS_BUFFERED) {
    state.framesDropped++;
    return;
  }
  ws.send(m.data);
  state.uplinkSeq++;
  state.framesSent++;
  state.bytesOut += m.data.byteLength;
}

// meterPlayback reads how loud the page sounds now, for what it shows.
function meterPlayback() {
  if (!state.meter || !calls?.call.on()) return;
  const wave = state.wave ||= new Float32Array(state.meter.fftSize);
  state.meter.getFloatTimeDomainData(wave);
  state.loud = Math.sqrt(wave.reduce((sum, x) => sum + x * x, 0) / wave.length);
}

// chime is the short sound of a call: two notes up when it is through, two down
// when the front desk is back.
function chime(kind) {
  const ctx = state.ctx;
  if (!ctx?.createOscillator || ctx.state !== 'running' || state.userDisconnected) return;
  (kind === 'on' ? [587, 880] : [880, 587]).forEach((hz, i) => {
    const tone = ctx.createOscillator(), gain = ctx.createGain(), at = ctx.currentTime + 0.02 + i * 0.11;
    tone.frequency.value = hz;
    gain.gain.setValueAtTime(0, at);
    gain.gain.linearRampToValueAtTime(0.12, at + 0.015);
    gain.gain.exponentialRampToValueAtTime(0.0005, at + 0.2);
    tone.connect(gain).connect(ctx.destination);
    tone.start(at);
    tone.stop(at + 0.22);
  });
}

// setPlaybackPolicy tells the playback worklet which provider's jitter
// buffer policy to use (dev/reference/ws-contract.md "Playback jitter buffer").
// Remembered so a worklet created later (audio starts on a gesture) gets
// it too. In a voice call to an agent the buffer is the call's own.
function setPlaybackPolicy(provider = calls?.call.on() ? 'call' : state.provider) {
  if (!provider) return;
  if (provider === state.playbackProvider && state.playbackPolicySent) return;
  state.playbackProvider = provider;
  state.playbackPolicySent = false;
  if (!state.playbackNode) return;
  state.playbackNode.port.postMessage({ type: 'policy', provider });
  state.playbackPolicySent = true;
  console.log(`[voice] playback policy: ${provider}`);
}

function onPlaybackMessage(m) {
  if (m.type === 'playback') {
    // The daemon keeps "the voice is speaking" true until the reply has
    // actually played, and trims a cut-off reply to what was heard
    // (dev/reference/ws-contract.md "Playback reports").
    send({ type: 'playback', state: m.state, played_ms: m.playedMs });
    if (m.state !== 'started') console.log(`[voice] playback ${m.state} after ${m.playedMs} ms`);
    return;
  }
  if (m.type === 'stats') {
    state.playback = m;
    if (m.underruns !== state.lastUnderruns) {
      console.log(`[voice] playback underruns=${m.underruns} drains=${m.drains} buffered=${m.bufferedMs}ms`);
      state.lastUnderruns = m.underruns;
    }
    return;
  }
  if (m.type === 'flushed') {
    const p = state.pendingFlushes.get(m.id);
    if (!p) return;
    state.pendingFlushes.delete(m.id);
    const ms = performance.now() - p.t0;
    const lat = state.ctx ? Math.round(((state.ctx.baseLatency || 0) + (state.ctx.outputLatency || 0)) * 1000) : 0;
    if (p.kind === 'stop') {
      state.lastStopMs = ms;
      console.log(`[voice] stop: click → ring buffer empty ${ms.toFixed(1)} ms (+ ${lat} ms output latency to silence)`);
    } else {
      state.lastFlushMs = ms;
      console.log(`[voice] flush: receipt → ring buffer empty ${ms.toFixed(1)} ms (+ ${lat} ms output latency to silence)`);
    }
    render();
  }
}

// localFlush drops the playback buffer now and measures how long it took.
function localFlush(kind) {
  if (!state.playbackNode) return;
  const id = ++state.flushSeq;
  state.pendingFlushes.set(id, { kind, t0: performance.now() });
  state.playbackNode.port.postMessage({ type: 'flush', id });
}

function onAudio(buf) {
  state.bytesIn += buf.byteLength;
  if (state.playbackNode) state.playbackNode.port.postMessage({ type: 'audio', data: buf }, [buf]);
}

// ---------------------------------------------------------------- sources

// startSource opens the microphone. False when the call it was for has ended or
// was started again meanwhile: a late stream is stopped at once.
async function startSource() {
  const call = state.callNo;
  stopSource();
  const ctx = await ensureAudio();
  if (state.source === 'mic') {
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      throw Object.assign(new Error('getUserMedia is not available (open the page over http://localhost or https)'), { name: 'NoMediaDevices' });
    }
    const stream = await navigator.mediaDevices.getUserMedia({
      audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true },
    });
    if (call !== state.callNo) {
      for (const t of stream.getTracks()) t.stop();
      return false;
    }
    state.micStream = stream;
    state.micSource = ctx.createMediaStreamSource(stream);
    state.micSource.connect(state.captureNode);
    const track = stream.getAudioTracks()[0];
    console.log(`[voice] microphone: ${track ? track.label : '?'}`);
    // The system took the microphone (an incoming call, say).
    if (ui && track) track.addEventListener('ended', () => { if (state.micStream === stream) pauseCall('mic'); });
    checkEchoCancellation(track);
  } else if (state.fileBuffer) {
    playFile();
  }
  return call === state.callNo;
}

// checkEchoCancellation reads what the browser actually applied (a request
// for echoCancellation is only a hint) and shows a one-line warning when
// the model would hear its own voice: echo cancellation off, or not
// reported on a mobile browser.
function checkEchoCancellation(track) {
  let settings;
  try { settings = track && track.getSettings ? track.getSettings() : undefined; } catch (_) { settings = undefined; }
  state.aec = aecStatus(settings);
  const warn = aecWarn(state.aec, isMobile(navigator.userAgent, navigator.maxTouchPoints || 0));
  const el = $('aec-hint');
  el.textContent = AEC_HINT;
  el.classList.toggle('hidden', !warn);
  console.log(`[voice] echo cancellation: ${state.aec}${warn ? ' (warning shown)' : ''}`);
}

function stopSource() {
  if (state.micSource) {
    try { state.micSource.disconnect(); } catch (_) { /* already gone */ }
    state.micSource = null;
  }
  if (state.micStream) {
    for (const t of state.micStream.getTracks()) t.stop();
    state.micStream = null;
  }
  stopFile();
}

// playFile feeds the decoded file through the capture worklet at real-time
// pace, exactly like a microphone; when it ends the worklet sees silence.
function playFile() {
  stopFile();
  if (!state.fileBuffer || !state.ctx) return;
  const src = state.ctx.createBufferSource();
  src.buffer = state.fileBuffer;
  src.loop = $('file-loop').checked;
  src.connect(state.captureNode);
  src.onended = () => {
    if (state.fileSource === src) state.fileSource = null;
    render();
  };
  src.start();
  state.fileSource = src;
  render();
}

function stopFile() {
  if (!state.fileSource) return;
  try { state.fileSource.stop(); } catch (_) { /* not started */ }
  try { state.fileSource.disconnect(); } catch (_) { /* fine */ }
  state.fileSource = null;
}

async function loadFileBytes(bytes, name) {
  // Decode with a throwaway offline context so loading a file (possibly
  // outside a user gesture, e.g. ?src=file at page load) never creates the
  // real AudioContext; that stays a Connect-click job (autoplay policy).
  const decoder = new (window.OfflineAudioContext || window.webkitOfflineAudioContext)(1, 1, 48000);
  // Old Safari only offers the callback form of decodeAudioData.
  const buffer = await new Promise((resolve, reject) => {
    const p = decoder.decodeAudioData(bytes, resolve, reject);
    if (p && p.then) p.then(resolve, reject);
  });
  state.fileBuffer = buffer;
  state.fileName = name;
  console.log(`[voice] loaded ${name}: ${buffer.duration.toFixed(2)} s, ${buffer.sampleRate} Hz, ${buffer.numberOfChannels} ch`);
  render();
}

async function loadBundledFixture(quiet) {
  const resp = await fetch(BUNDLED_FIXTURE, { cache: 'no-cache' });
  if (!resp.ok) {
    if (!quiet) showError(`${BUNDLED_FIXTURE} → ${resp.status}: start the daemon with --dev (or set web.dev) to serve the fixtures, or pick a .wav file.`);
    return false;
  }
  await loadFileBytes(await resp.arrayBuffer(), 'question.wav');
  return true;
}

// ---------------------------------------------------------------- websocket

function wsURL() {
  const proto = location.protocol === 'https:' ? 'wss://' : 'ws://';
  return proto + location.host + '/ws';
}

function openWS() {
  clearTimeout(state.reconnectTimer);
  state.reconnectTimer = 0;
  const ws = new WebSocket(wsURL());
  ws.binaryType = 'arraybuffer';
  state.ws = ws;
  state.voice = '…'; // until the daemon says it is open
  state.wsState = 'connecting';
  state.connectStartedAt = performance.now();
  let opened = false;
  render();
  ws.onopen = () => {
    if (state.ws !== ws) return;
    opened = true;
    state.wsState = 'open';
    state.wasOpen = true;
    state.reconnectDelay = RECONNECT_MIN_MS;
    // client-ready goes first, before anything else on the connection
    // (dev/reference/ws-contract.md "Protocol version and handshake"); nothing
    // waits for bot-ready.
    state.handshake = new Handshake();
    state.cardsOn = false;
    state.uplinkSeq = 0;
    state.pongMs = null;
    send({ ...clientReady(calls ? [FEATURE] : []), mono_ms: monoNow() });
    // Reconnecting clients start unmuted and ungated on the daemon (contract).
    if (quiet()) send({ type: 'mute', on: true });
    if (state.gate.on) send({ type: 'silence', on: true, seq: state.uplinkSeq, mono_ms: monoNow() });
    startPing();
    render();
  };
  ws.onmessage = (e) => {
    if (state.ws !== ws) return;
    if (e.data instanceof ArrayBuffer) {
      onAudio(e.data);
      return;
    }
    let m;
    try { m = JSON.parse(e.data); } catch (_) { return; }
    onControl(m);
  };
  ws.onclose = (e) => {
    if (state.ws !== ws) return;
    state.ws = null;
    state.wsState = 'closed';
    letGo();
    callLost();
    stopPing();
    wakeController.reset();
    console.log(`[voice] ws closed code=${e.code} reason=${JSON.stringify(e.reason)}`);
    const next = classifyWsClose({
      code: e.code,
      reason: e.reason,
      opened,
      handshakeState: state.handshake && state.handshake.state,
      userDisconnected: state.userDisconnected,
    });
    if (next.action === 'stop') {
      // A protocol mismatch does not fix itself: no reconnect loop.
      return;
    }
    if (next.action === 'revoked') {
      (async () => {
        let id = state.daemonId;
        if (!id) {
          const h = await fetch('/api/hello', { cache: 'no-store' }).then((r) => r.json()).catch(() => ({}));
          id = (h.computer && h.computer.id) || '';
        }
        if (id) await authDeps().forget(id);
      })().catch(() => {});
      lockOutToAuthGate(next.gate);
      render();
      return;
    }
    if (next.action === 'replaced') {
      // Another client (a second tab, the phone) took the session over.
      // Reconnecting would take it back, and that client would do the
      // same, in a loop (dev/reference/timelines.md C14): stop, as the iOS app
      // does, and let the user press Connect to take it back.
      disconnect();
      state.elsewhere = true;
      const moved = calls?.call.replaced();
      if (moved?.ended) calls.happened(moved);
      if (ui) refreshAppState();
      else showError('Another client took over the voice session. Press Connect to take it back.');
      return;
    }
    if (next.action === 'resign_reconnect') {
      // An upgrade refused before onopen (401 after restart) or a 4004 close
      // (session_expired) renews the session cookie before backing off.
      reSignIn().finally(() => {
        if (!state.userDisconnected && !state.ws && !state.reconnectTimer) scheduleReconnect();
      });
      render();
      return;
    }
    if (next.action === 'reconnect') {
      scheduleReconnect();
    }
    render();
  };
  ws.onerror = () => { /* onclose follows */ };
}

function scheduleReconnect() {
  const delay = state.reconnectDelay;
  state.reconnectDelay = Math.min(state.reconnectDelay * 2, RECONNECT_MAX_MS);
  console.log(`[voice] reconnecting in ${delay} ms`);
  state.reconnectTimer = setTimeout(() => {
    state.reconnectTimer = 0;
    if (state.userDisconnected) return;
    state.reconnects++;
    openWS();
  }, delay);
}

function dropAndReconnect(sock) {
  clearTimeout(state.reconnectTimer);
  state.reconnectTimer = 0;
  stopPing();
  if (state.ws === sock) state.ws = null;
  letGo();
  callLost();
  try { sock.close(4000, 'wake timeout'); } catch (_) { /* ignore */ }
  if (state.userDisconnected) return;
  console.log('[voice] wake probe timed out; reconnecting immediately');
  state.reconnectDelay = RECONNECT_MIN_MS;
  state.reconnects++;
  openWS();
}

function reconnectNow() {
  if (state.userDisconnected) return;
  clearTimeout(state.reconnectTimer);
  state.reconnectTimer = 0;
  state.reconnectDelay = RECONNECT_MIN_MS;
  state.reconnects++;
  openWS();
}

function send(m) {
  const ws = state.ws;
  if (!ws || ws.readyState !== WebSocket.OPEN) return false;
  ws.send(JSON.stringify(m));
  return true;
}

const pingTracker = createPingTracker();

function sendPingPacket() {
  // The ping carries the gate counters and the jitter buffer's playback
  // stats so web.client.stats can report them (dev/reference/ws-contract.md).
  const ok = send({
    type: 'ping',
    mono_ms: monoNow(),
    rtt_ms: rttNow(),
    gated_frames: state.level.gatedFrames || 0,
    peak: Math.round((state.level.peak || 0) * 0x7fff),
    underruns: state.playback.underruns || 0,
    drains: state.playback.drains || 0,
    buffer_ms: state.playback.bufferedMs || 0,
    rate: state.playback.rate || 1,
    stretched_ms: state.playback.stretchedMs || 0,
    // A context that is not running plays nothing and its worklet stops
    // reporting: the counters above are then its last values.
    audio_state: state.ctx ? state.ctx.state : undefined,
    aec: state.aec,
  });
  if (ok) {
    pingTracker.sent();
  }
  return ok;
}

function startPing() {
  stopPing();
  state.pingTimer = setInterval(() => {
    if (pingTracker.outstanding()) {
      // Wait for the pong rather than send another ping (which would
      // restart the clock): the ping runs more often than the timeout.
      if (pingTracker.oldestAge() >= PONG_TIMEOUT_MS) {
        console.log('[voice] pong timeout; closing socket');
        if (state.ws) state.ws.close(4000, 'pong timeout');
      }
      return;
    }
    sendPingPacket();
  }, PING_EVERY_MS);
}

function stopPing() {
  clearInterval(state.pingTimer);
  state.pingTimer = 0;
  pingTracker.reset();
}

const wakeController = createWakeController({
  getState: () => ({
    hidden: document.hidden,
    userDisconnected: state.userDisconnected,
    wsState: state.wsState,
    ws: state.ws,
    connectStartedAt: state.connectStartedAt,
    hasReconnectTimer: Boolean(state.reconnectTimer),
  }),
  sendPing: sendPingPacket,
  dropAndReconnect,
  reconnectNow,
  onWake: () => { refreshAppState(); },
});

function onControl(m) {
  if (state.handshake) {
    const r = state.handshake.onMessage(m);
    if (r.close) {
      console.log(`[voice] protocol: ${state.handshake.state}`);
      const handshake = state.handshake;
      disconnect();
      state.handshake = handshake;
      showError(r.message);
      render();
      return;
    }
    if (r.consumed) {
      if (state.handshake.state === 'ready') {
        if (state.handshake.daemonVersion) buildReloader.noteVersion(state.handshake.daemonVersion);
        if (cardsEnabled(state.handshake.features)) {
          // Each connection starts "not visible" on the daemon: say so now.
          state.cardsOn = true;
          send(visibilityMessage(document.hidden));
        }
        calls?.call.ready(state.handshake.features.includes(FEATURE));
        calls?.happened({});
      }
      render();
      return;
    }
  }
  switch (m.type) {
    case 'status':
      state.voice = m.voice;
      state.voiceReason = m.reason || '';
      state.voiceStalled = !!m.stalled;
      state.daemonMuted = !!m.muted;
      if (m.provider) state.provider = m.provider;
      setPlaybackPolicy();
      if (m.voice === 'closed' && m.reason === 'setup_needed') showError(noVoice(state, true));
      else if (m.voice === 'closed' && m.reason && m.reason !== 'voice_off' && (DEV || !['replaced', 'shutdown'].includes(m.reason))) showError(`voice session closed: ${m.reason}`);
      break;
    case 'flush':
      // Everything received before this is stale: drop it now, measure it.
      localFlush('flush');
      closeTranscript('out');
      break;
    case 'transcript':
      addTranscript(m.dir, m.text, !!m.final);
      break;
    case 'call':
      if (m.call) calls?.happened(calls.call.message(m.call));
      break;
    case 'card':
      if (m.card && !state.transcript.some((t) => t.card && t.card.card_id === m.card.card_id)) {
        closeTranscript('in');
        closeTranscript('out');
        state.transcript.push({ dir: 'card', text: cardLabel(m.card), final: true, card: m.card });
        trimTranscript();
        openCard(m.card);
      }
      break;
    case 'error':
      if (m.problem) showAccountProblem(m);
      else if (DEV || state.voice !== 'closed') showError(m.message || 'error'); // closed: its reason is on the screen
      break;
    case 'pong': {
      const pong = pingTracker.onPong();
      if (pong.rttMs !== null) state.pongMs = pong.rttMs;
      if (pong.drained) wakeController.onPong();
      break;
    }
    default:
      break;
  }
  render();
}

// ---------------------------------------------------------------- transcript

// trimTranscript drops the oldest lines, never one that was not sent.
function trimTranscript() {
  while (state.transcript.length > TRANSCRIPT_LINES) {
    const i = state.transcript.findIndex((l) => !l.failed);
    if (i < 0) return;
    state.transcript.splice(i, 1);
  }
}

function addTranscript(dir, text = '', final) { // the daemon leaves out empty text
  const last = state.transcript[state.transcript.length - 1];
  // A typed utterance is echoed locally; --voice=off sends it back as an
  // `in` transcript, so skip that duplicate.
  if (dir === 'in' && final && last && last.dir === 'in' && last.local && last.text === text) {
    last.local = false;
    return;
  }
  // Output fragments may never carry final (contract): the other
  // direction starting is the boundary, and so is a flush.
  closeTranscript(dir === 'in' ? 'out' : 'in');
  // An empty final closes an open line; with none open there is nothing to show.
  if (text === '' && final && !(last && last.dir === dir && !last.final)) return;
  if (last && last.dir === dir && !last.final) {
    last.text += text;
    last.final = final;
  } else {
    state.transcript.push({ dir, text, final });
  }
  trimTranscript();
}

function closeTranscript(dir) {
  const last = state.transcript[state.transcript.length - 1];
  if (last && last.dir === dir) last.final = true;
}

// ---------------------------------------------------------------- actions

async function connect() {
  const call = ++state.callNo;
  state.calledAt = performance.now();
  state.userDisconnected = state.wasOpen = state.paused = state.elsewhere = false;
  hideError();
  render();
  try {
    if (!(await startSource())) return;
  } catch (err) {
    if (call !== state.callNo) return;
    const mic = ui && micProblem(err);
    if (mic) showError(mic.text, 120000, mic.title, connect);
    else showError(`audio: ${err.message || err}`);
    state.userDisconnected = true;
    render();
    return;
  }
  if (state.hold) setMuted(true);
  keepScreenOn();
  openWS();
}

// pauseCall ends the audio when a phone stops giving it: locked, or another
// app in front. The strip says so and offers Go on; the daemon keeps the session.
function pauseCall(why = 'hidden') {
  if (why === 'mic') calls.back(); // the agent would wait for words that cannot come
  disconnect();
  state.paused = why;
  render();
}

let screenLock = null;
async function keepScreenOn() {
  try {
    await screenLock?.release();
    screenLock = null;
    if (ui && !state.userDisconnected && !document.hidden) screenLock = await navigator.wakeLock.request('screen');
  } catch (_) { /* not offered here: the phone locks as usual, and the call pauses */ }
}

function disconnect() {
  state.callNo++;
  state.userDisconnected = true;
  state.thinking = false;
  keepScreenOn();
  clearTimeout(state.reconnectTimer);
  state.reconnectTimer = 0;
  stopPing();
  wakeController.reset();
  if (state.ws) {
    const ws = state.ws;
    state.ws = null;
    ws.close(1000, 'user disconnect');
    callLost();
  }
  state.wsState = 'idle';
  stopSource();
  localFlush('stop');
  if (state.ctx && state.ctx.state === 'running') state.ctx.suspend().catch(() => {});
  state.voice = '…';
  render();
  buildReloader.check();
}

function setMuted(on) {
  if (state.muted === on) return;
  state.muted = on;
  applyMute();
  render();
}

// toggleMute is the person's button, key or headset. While another agent's
// question pauses a call, it changes nothing: afterwards the call is as before.
const toggleMute = () => { if (!calls?.call.paused()) setMuted(!state.muted); };

// quiet: no sound goes out, by the person's mute or by the pause of a call.
const quiet = () => state.muted || Boolean(calls?.call.paused());
let wasQuiet = false;
function applyMute() {
  const on = quiet();
  if (wasQuiet === on) return;
  wasQuiet = on;
  const port = state.captureNode && state.captureNode.port;
  if (on) {
    // Stop the source first so no frame can follow the mute message.
    if (port) port.postMessage({ type: 'mute', on: true });
    send({ type: 'mute', on: true });
  } else {
    // Tell the daemon first so it does not drop the first frames.
    send({ type: 'mute', on: false });
    if (port) port.postMessage({ type: 'mute', on: false });
  }
  navigator.mediaSession?.setMicrophoneActive?.(!on)?.catch?.(() => {});
  console.log(`[voice] mute ${on ? 'on' : 'off'} (frames sent so far: ${state.framesSent})`);
}

// stop is the "stop" button: silence now, and ask the daemon to cancel
// (it answers with flush, which we measure separately).
function stop() {
  localFlush('stop');
  closeTranscript('out');
  send({ type: 'cancel' });
  render();
}

// resetConversation is the "New conversation" button: it resets the
// orchestrator's transcript window and the voice session's memory
// (dev/reference/roles.md) through POST /api/conversation/reset {via:
// "voice_page"}; a confirm() guards it since it clears the shown
// conversation (the agents, promises, notes and pending prompts are
// unaffected).
async function resetConversation() {
  if (!confirm('Start a new conversation? This clears the conversation so far; the agents, promises, notes and pending prompts are kept.')) return;
  const btn = $('btn-new-conversation');
  const result = $('new-conversation-result') || {}; // the app shows a row in the conversation
  btn.disabled = true;
  result.textContent = '…';
  try {
    const r = await authedFetch('/api/conversation/reset', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ via: 'voice_page' }) });
    const data = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(data.error || `${r.status}`);
    result.textContent = `reset ${data.reset_id} at ${data.at}`;
  } catch (err) {
    if (ui) showError(`No new conversation: ${err.message}`);
    result.textContent = `error: ${err.message}`;
  } finally {
    btn.disabled = false;
  }
}

function sendText() {
  const input = $('text-input');
  const text = input.value.trim();
  if (!text) return;
  if (ui?.agent.id()) return ui.agent.tell(text);
  input.value = '';
  state.lastTypedAt = 0;
  if (!say(text)) input.value = text;
}

// say sends words as if typed: from the field, or a suggested reply.
// act does one thing to an agent: the daemon's answer, or { error } in words.
// With no answer at all it is `lost`: the same key can be sent again.
async function act(path, body, key = newIdempotencyKey(), method = 'POST', ms = ACT_MS) {
  try {
    const r = await authedFetch(path, { method, headers: { 'Content-Type': 'application/json', 'Idempotency-Key': key }, body: JSON.stringify(body) }, ms);
    const m = await r.json().catch(() => ({}));
    return r.ok ? m : { pane_id: m.pane_id, reason: m.reason, error: m.error || `Sheepdog answered with an error (${r.status}).` };
  } catch (_) {
    return { error: 'Sheepdog does not answer.', lost: true };
  }
}

function note(text) {
  showError(text, 4000);
  $('error').classList.add('fine');
}

function say(text) {
  // Only a voice that is on hears typed words; else the orchestrator reads them.
  const inCall = (DEV || state.voice === 'connected') && send({ type: 'text', text });
  if (!inCall && DEV) {
    showError('not connected');
    return false;
  }
  // The voice session does not transcribe typed input; show it ourselves.
  closeTranscript('out');
  const line = { dir: 'in', text, final: true, local: true, no: ++state.lineNo, sent: inCall };
  state.transcript.push(line);
  trimTranscript();
  if (ui) ui.go('chat');
  if (!inCall) askTyped(line);
  return true;
}

// askTyped is typing without the voice: the orchestrator answers in words. The
// answer comes with the conversation; words that did not go out stay there,
// with the reason and Try again.
async function askTyped(line) {
  line.failed = '';
  line.key ||= newIdempotencyKey(); // the same one again when no answer came
  if (!line.turn) state.asking++;
  const turn = line.turn = {}; // Try again starts another; the first may still be answered
  const look = setTimeout(() => fetchSoon('/api/hello', {}, LOOK_FOR_MS).catch(() => {
    if (line.turn !== turn) return;
    state.offline = true;
    render();
    ui.tell('Not sent yet. Sheepdog does not answer.');
  }), LOOK_AFTER_MS);
  render();
  try {
    const r = await authedFetch('/api/turn', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Idempotency-Key': line.key },
      body: JSON.stringify({ text: line.text }),
    }, TURN_MS);
    if (line.turn !== turn && !r.ok) return;
    // 409: a spoken turn took these words and answers them.
    if (!r.ok && r.status !== 409) {
      line.key = '';
      line.failed = (await r.json().catch(() => ({}))).error || `Sheepdog refused (${r.status}).`;
    } else await loadConversation();
  } catch (_) {
    if (line.turn === turn) line.failed = 'Sheepdog does not answer.';
  } finally {
    clearTimeout(look);
    if (line.turn === turn) {
      line.turn = null;
      if (line.failed) settleTyped();
      if (line.failed) ui.tell('Not sent. ' + line.failed);
      state.asking--;
    }
    render();
  }
}

// settleTyped looks for typed lines in the history. One that is there did
// arrive, also when its reply was lost.
function settleTyped() {
  joinLive(state.items, state.transcript).arrived.forEach((item, i) => {
    const line = state.transcript[i];
    const why = line.key ? '' : ' ' + line.failed;
    const failed = line.failed;
    line.sent = false;
    line.failed = '';
    if (failed && !state.items.some((it) => it.kind === 'dog' && it.id > item.id)) showError('Sheepdog has your words, but no answer came yet.' + why);
  });
}

// A page that locked its phone in a call comes back into it.
function backToCall() {
  if (state.paused === 'hidden' && calls?.live()) connect();
}

// callLost: what was typed into a call that is gone, and is not in the
// history, may never have arrived. The next read of the history can clear it.
function callLost() {
  if (!ui) return;
  calls.call.lost();
  settleTyped();
  const lost = state.transcript.filter((l) => l.sent);
  if (!lost.length) return;
  for (const l of lost) Object.assign(l, { sent: false, failed: 'The call ended before they arrived.' });
  ui.tell('Not sent. ' + lost[0].failed);
  loadConversation();
}

function retryTyped(no) {
  const line = state.transcript.find((l) => l.no === no);
  if (!line?.failed && !line?.turn) return;
  askTyped(line);
  refreshAppState();
}

function showError(msg, ms = 12000, title = '', again = null) {
  const el = $('error');
  el.textContent = msg;
  if (title) el.prepend(Object.assign(document.createElement('b'), { textContent: title }));
  if (again) {
    const b = Object.assign(document.createElement('button'), { className: 'pill2 quiet', textContent: 'Try again' });
    b.addEventListener('click', again);
    el.append(b);
  }
  el.classList.toggle('calm', Boolean(again));
  el.classList.remove('hidden', 'fine');
  clearTimeout(state.errorTimer);
  state.errorTimer = setTimeout(hideError, ms);
  console.warn(`[voice] ${msg}`);
}

// showAccountProblem shows an account problem (dev/reference/ws-contract.md
// "Account problems") with its fix, longer than a passing error. When it
// is the voice's own provider, the voice cannot say it, so the browser
// says it once per problem.
function showAccountProblem(m) {
  const fix = m.fix ? ` Fix: ${m.fix}.` : '';
  showError(`${m.message}${fix}`, 60000);
  const key = `${m.role}/${m.provider}/${m.problem}`;
  state.accountSpoken = state.accountSpoken || new Set();
  if (m.role !== 'voice' || state.accountSpoken.has(key)) return;
  state.accountSpoken.add(key);
  try {
    if (window.speechSynthesis) window.speechSynthesis.speak(new SpeechSynthesisUtterance(m.message));
  } catch (e) {
    console.warn('[voice] speech synthesis failed', e);
  }
}

function hideError() {
  $('error').classList.add('hidden');
}

// ---------------------------------------------------------------- render

function fmtBytes(n) {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KiB`;
  return `${(n / 1024 / 1024).toFixed(2)} MiB`;
}

function setDot(id, cls, text) {
  $(id + '-dot').className = `dot ${cls}`;
  $(id + '-text').textContent = text;
}

function render() {
  if (ui) return ui.paint();
  if (!DEV) return; // the app is not up yet
  const connected = !state.userDisconnected;
  const open = state.wsState === 'open';
  setDot('ws', open ? 'open' : state.wsState === 'connecting' ? 'connecting' : state.wsState === 'closed' ? 'closed' : 'idle',
    `ws: ${state.wsState}${state.wsState === 'closed' && connected ? ' (reconnecting)' : ''}`);
  const v = connected ? state.voice : '…';
  setDot('voice', v === '…' ? 'idle' : state.voiceStalled ? 'stalled' : v === 'open' && state.playback.speaking ? 'open speaking' : v, `voice: ${v}${state.voiceReason && v === 'closed' ? ` (${state.voiceReason})` : ''}${state.daemonMuted && open ? ' · muted' : ''}${state.voiceStalled && open ? ' · stalled (no reply)' : ''}`);

  const btnConnect = $('btn-connect');
  btnConnect.textContent = connected ? 'Disconnect' : 'Connect';
  btnConnect.classList.toggle('primary', !connected);
  $('btn-mute').disabled = !connected;
  $('btn-mute').textContent = state.muted ? 'Unmute' : 'Mute';
  $('btn-mute').classList.toggle('active', state.muted);
  $('btn-stop').disabled = !open;
  $('btn-text').disabled = !open;
  $('mute-flag').classList.toggle('hidden', !state.muted);
  $('speaking-flag').classList.toggle('hidden', !state.playback.speaking);

  const meter = document.querySelector('.meter');
  meter.classList.toggle('muted', state.muted);
  const lv = state.muted ? { peak: 0, rms: 0 } : state.level;
  $('level-bar').style.width = `${Math.min(100, Math.round(lv.rms * 300))}%`;
  $('level-peak').style.left = `${Math.min(100, Math.round(lv.peak * 100))}%`;
  $('meter-text').textContent = state.muted ? 'muted' : lv.peak > 0 ? `peak ${(20 * Math.log10(lv.peak)).toFixed(0)} dBFS` : '';

  $('file-controls').classList.toggle('hidden', state.source !== 'file');
  $('file-play').disabled = !state.fileBuffer;
  $('file-play').textContent = state.fileSource ? 'restart file' : 'play into mic';
  $('file-text').textContent = state.fileBuffer
    ? `${state.fileName} (${state.fileBuffer.duration.toFixed(1)} s)${state.fileSource ? ' · playing' : ''}`
    : 'no file loaded';

  const ctx = state.ctx;
  $('st-ctx').textContent = ctx ? `${ctx.state}, ${ctx.sampleRate} Hz, out latency ${Math.round(((ctx.baseLatency || 0) + (ctx.outputLatency || 0)) * 1000)} ms` : '–';
  $('st-frames').textContent = `${state.framesSent}${state.framesDropped ? ` (dropped ${state.framesDropped})` : ''}`;
  const g = state.gate;
  $('st-gate').textContent = g.opts === false ? 'off (?gate=off)'
    : `${state.level.gated && !state.muted ? 'silent (gated)' : 'open'} · ${state.level.gatedFrames || 0} frames gated · ${g.transitions} transitions`;
  $('st-bytes-out').textContent = fmtBytes(state.bytesOut);
  $('st-bytes-in').textContent = fmtBytes(state.bytesIn);
  const p = state.playback;
  $('st-play').textContent = `${p.state}, buffered ${p.bufferedMs} ms, played ${(p.playedMs / 1000).toFixed(1)} s, flushes ${p.flushes}${p.dropped ? `, dropped ${p.dropped}` : ''}`;
  $('st-underruns').textContent = `${p.underruns} (drains ${p.drains}, target ${p.targetMs != null ? p.targetMs : 150} ms) · rate ${(p.rate || 1).toFixed(2)}× · stretched ${((p.stretchedMs || 0) / 1000).toFixed(1)} s`;
  $('st-stop').textContent = state.lastStopMs == null ? '–' : `click → buffer empty ${state.lastStopMs.toFixed(1)} ms`;
  $('st-flush').textContent = state.lastFlushMs == null ? '–' : `flush → buffer empty ${state.lastFlushMs.toFixed(1)} ms`;
  $('st-reconnects').textContent = String(state.reconnects);
  $('st-ping').textContent = state.pongMs == null ? '–' : `${state.pongMs.toFixed(0)} ms rtt`;
  $('st-protocol').textContent = state.handshake ? state.handshake.describe() : '–';

  renderTranscript();
}

function renderTranscript() {
  const box = $('transcript');
  const key = JSON.stringify(state.transcript);
  if (box.dataset.key === key) return;
  box.dataset.key = key;
  box.textContent = '';
  if (state.transcript.length === 0) {
    const p = document.createElement('p');
    p.className = 'muted';
    p.textContent = 'Nothing yet.';
    box.appendChild(p);
    return;
  }
  for (const t of state.transcript) {
    if (t.card) {
      const line = document.createElement('div');
      line.className = 'line card-row';
      const dir = document.createElement('span');
      dir.className = 'dir';
      dir.textContent = 'card';
      const open = document.createElement('button');
      open.className = 'card-open';
      open.textContent = t.text;
      open.setAttribute('aria-label', `Open card: ${t.text}`);
      open.addEventListener('click', () => openCard(t.card));
      line.append(dir, open);
      box.appendChild(line);
      continue;
    }
    const line = document.createElement('div');
    line.className = `line ${t.dir}${t.final ? '' : ' partial'}`;
    const dir = document.createElement('span');
    dir.className = 'dir';
    dir.textContent = t.dir === 'in' ? 'you' : 'voice';
    const text = document.createElement('span');
    text.className = 'text';
    text.textContent = t.text + (t.final ? '' : ' …');
    line.append(dir, text);
    box.appendChild(line);
  }
  box.scrollTop = box.scrollHeight;
}

// ---------------------------------------------------------------- cards

function openCard(card) {
  letGo();
  const dlg = $('card-dialog');
  $('card-title').textContent = card.title || 'Card';
  const who = card.spoken || card.agent || '';
  $('card-meta').textContent = who;
  $('card-body').innerHTML = cardBodyHTML(card); // cards.js escapes everything
  if (typeof dlg.showModal === 'function') {
    if (!dlg.open) dlg.showModal();
  } else {
    dlg.setAttribute('open', '');
  }
}

document.addEventListener('visibilitychange', () => {
  if (ui && document.hidden && !state.userDisconnected && isMobile(navigator.userAgent, navigator.maxTouchPoints || 0)) return pauseCall();
  if (state.cardsOn) send(visibilityMessage(document.hidden));
});

// ---------------------------------------------------------------- auth

function authDeps() {
  return {
    fetch: (u, o) => fetchSoon(u, o),
    subtle: crypto.subtle,
    ua: navigator.userAgent,
    touch: navigator.maxTouchPoints,
    now: Date.now,
    ...keyStore(indexedDB),
  };
}

const { show: showAuthGate, choose } = createGate({ $, daemonId: () => state.daemonId, authDeps });

function lockOutToAuthGate(gate) {
  disconnect();
  // Nothing of the agents stays in sight.
  for (const id of ['call-sheet', 'card-dialog', 'mark-dialog', 'misread-dialog', 'plan-dialog', 'factory-ask', 'space-ask', 'chat-picture', 'shortcuts-dialog']) $(id).close?.();
  document.title = pageTitle(0, DEV ? undefined : 'Sheepdog');
  clearTimeout(state.eventsRetryTimer);
  state.eventsRetryTimer = 0;
  if (state.eventsSource) {
    state.eventsSource.close();
    state.eventsSource = null;
  }
  showAuthGate(gate.title, gate.text, gate !== RELOAD);
}

let signInPromise = null;

// reSignIn renews an expired or post-restart sheepdog_session cookie using the
// paired key in IndexedDB, deduplicating concurrent 401 callers.
function reSignIn() {
  if (signInPromise) return signInPromise;
  signInPromise = (async () => {
    try {
      const r = await renewSession(state.daemonId, authDeps());
      if (r.daemonId) state.daemonId = r.daemonId;
      if (r.gate) lockOutToAuthGate(r.gate);
      return r.ok;
    } finally {
      signInPromise = null;
    }
  })();
  return signInPromise;
}

// fetchSoon gives up on a computer that does not answer.
const fetchSoon = (url, init = {}, ms = ANSWER_MS) => fetch(url, { ...init, signal: init.signal || AbortSignal.timeout?.(ms) });

async function authedFetch(url, init, ms) {
  const res = await fetchSoon(url, init, ms);
  if (res.status !== 401) return res;
  if (!(await reSignIn())) return res;
  return fetchSoon(url, init, ms);
}

const lockedOut = () => $('app-main').classList.contains('hidden');

// authGate makes sure this browser may use the daemon before anything
// else runs (dev/design/0008-security.md "Browser or Android phone"). On
// this computer (loopback) nothing is needed. A pairing link (the QR's
// fragment) enrolls a WebCrypto key with its one-time code; on an iPhone
// or iPad the page first asks: this browser, or the app. Otherwise a 401 signs a
// challenge with the saved key for a session cookie, and with no key
// asks the user to scan the pairing code. Returns false while the gate is
// up.
async function authGate() {
  const deps = authDeps();
  const gate = showAuthGate;
  const asks = isAppleMobile(navigator.userAgent, navigator.maxTouchPoints) && !navigator.standalone;
  const hash = location.hash.startsWith('#pair=') || !asks ? location.hash : keptLink();
  const pairing = parsePairing(hash);
  if (pairing) {
    history.replaceState(null, '', location.pathname + location.search);
    if (asks) return choose(pairing, hash);
    return pairHere(pairing, deps, gate, $);
  }
  let res;
  try {
    res = await fetchSoon('/api/state', { cache: 'no-store' });
  } catch (_) {
    return true; // offline: let the rest of the page surface the error
  }
  if (res.status !== 401) {
    const data = await res.json().catch(() => null);
    if (data) applyStateSnapshot(data);
    return true;
  }
  const hello = await fetchSoon('/api/hello').then((r) => r.json()).catch(() => ({}));
  const id = hello.computer && hello.computer.id;
  if (id) {
    state.daemonId = id;
    const s = await signIn(id, deps).catch(() => ({ ok: false }));
    if (s.ok) return true;
    if (s.reason === 'no_store') return gate(RELOAD.title, RELOAD.text);
    if (s.reason === 'device_revoked' || s.reason === 'unknown_device') return gate('Scan the pairing code again', MSG.revoked, true);
  }
  return gate('Pair this browser', MSG.pair, true);
}

// ---------------------------------------------------------------- approvals, state & reload

const renewed = () => renewSession(state.daemonId, authDeps()).then((s) => s.ok, () => false);
const approvals = createApprovals({
  postAnswer: async (id, option, idempotencyKey) => {
    const r = await authedFetch('/api/pending/answer', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Idempotency-Key': idempotencyKey,
      },
      body: JSON.stringify({ id, [typeof option === 'string' ? 'text' : Array.isArray(option) ? 'options' : 'option']: option }),
    }, 3 * ANSWER_MS); // it types into the agent's terminal
    const body = await r.json().catch(() => ({}));
    return { status: r.status, body };
  },
  signIn: renewed,
  canSay: () => { const v = state.appState?.voice; return Boolean(v) && v.mode !== 'off' && !v.setup_needed && openQuestions(state.appState).length === 1; },
  refresh: () => refreshAppState(),
  left: (q, text) => ui?.fill(q.pane_id, text),
  onChange: () => {
    renderApprovals();
    buildReloader.check();
  },
});

const asked = () => ['call-sheet', 'card-dialog', 'mark-dialog', 'misread-dialog', 'agent-ask', 'plan-dialog', 'factory-ask', 'space-ask', 'chat-picture', 'comment-ask', 'comments-dialog'].some((id) => $(id)?.open);
const buildReloader = createBuildReloader({
  getIdleState: () => ({
    userDisconnected: state.userDisconnected,
    // Nor while words are on their way, or wait for Try again.
    approvalsBusy: approvals.busy() || Boolean(calls?.call.end) || state.asking > 0 || ui?.agent.busy() || ui?.drafts() || openQuestions(state.appState).some((q) => approvals.written(q.id).trim()) || state.transcript.some((l) => l.failed),
    sinceTypedMs: state.lastTypedAt ? Date.now() - state.lastTypedAt : Infinity,
    dialogOpen: asked() || Boolean($('shortcuts-dialog')?.open),
  }),
  getDraft: () => ($('text-input') ? $('text-input').value : ''),
  storage: typeof sessionStorage !== 'undefined' ? sessionStorage : null,
  reload: () => location.reload(),
  onPendingChange: () => renderReloadBanner(),
});

function renderReloadBanner() {
  const pending = buildReloader.pending();
  const banner = $('reload-banner');
  if (!banner) return;
  if (!pending) {
    banner.classList.add('hidden');
    return;
  }
  $('reload-text').textContent = `sheepdog restarted onto ${pending}; this page will reload when ${DEV ? 'you disconnect' : 'the call ends'}.`;
  banner.classList.remove('hidden');
}

function renderApprovals() {
  const box = $('approvals');
  if (!box) return;
  const cards = approvals.cards(state.appState);
  const waiting = openQuestions(state.appState).length;
  document.title = pageTitle(waiting, DEV ? undefined : 'Sheepdog');
  if (!DEV) return render();
  const html = renderApprovalCardsHTML(cards, approvals.busy());
  if (box.dataset.key !== html) {
    box.dataset.key = html;
    box.innerHTML = html; // approvals.js escapes all fields
  }
  box.classList.toggle('hidden', cards.length === 0);
}

function applyStateSnapshot(data) {
  if (!data || typeof data !== 'object') return;
  state.appState = data = withTicks(data);
  applyUpdateBanner(document, data.update);
  if (data.version) buildReloader.noteVersion(data.version);
  renderApprovals();
}

const rest = (ms) => () => new Promise((resolve) => { setTimeout(resolve, ms); });

const refreshAppState = coalesce(async () => {
  state.lookedAt = Date.now();
  try {
    const r = await authedFetch('/api/state', { cache: 'no-store' });
    if (!r.ok) return;
    const data = await r.json().catch(() => null);
    if (state.offline && ui) openEventsStream(); // the old one may be dead
    state.offline = false;
    state.seenAt = Date.now();
    if (data) applyStateSnapshot(data);
  } catch (_) {
    state.offline = true; // the next look, wake or event stream tries again
    render();
  }
}, rest(1000)); // a busy agent changes many times a second

const read = (url) => authedFetch(url, { cache: 'no-store' }).then((r) => (r.ok ? r.json() : null));

const loadConversation = coalesce(async () => {
  try {
    const [page, replies, pushes] = await Promise.all(['/api/conversation?limit=60', '/api/events?type=voice.tool_result&n=50', '/api/events?type=voice.push_&n=200'].map(read));
    if (!page) return;
    Object.assign(state, joinPage(state, page));
    state.voiceEvents = keepEvents(state.voiceEvents, [...(replies || []), ...(pushes || [])]);
    state.activity = readActivity(state.voiceEvents);
    state.itemsRead = true;
    settleTyped();
    render();
  } catch (_) { /* as above */ }
}, rest(250));

async function loadOlder(show) {
  const from = state.older;
  const page = await read(`/api/conversation?limit=60&before=${from}`).catch(() => null);
  if (!page) return showError('The earlier messages did not come. Press Show earlier again.');
  if (state.older !== from) return; // the newest page stands alone again
  state.items = [...page.items.filter((it) => it.id < state.items[0].id), ...state.items];
  state.older = page.next_before;
  show();
}

// What the app reads again after an event of the daemon.
const CHANGES_STATE = /^(pending|daemon|agent|herdr|factory)\.|^web\.client\.(?!stats)/;
const CHANGES_CONVERSATION = /^(pending|daemon|conversation|card)\.|^web\.utterance|^voice\.(?!transcript)/;

const notify = createNotify({ state, refresh: refreshAppState, go: (...a) => ui.go(...a) });

function onDaemonEvent(e) {
  if (DEV) return refreshAppState();
  const event = JSON.parse(e.data), { type, payload } = event;
  if (type === 'voice.tool_call' && payload?.name === 'to_supervisor') state.thinking = !state.userDisconnected;
  if (type === 'voice.tool_result') state.thinking = false;
  if (CHANGES_STATE.test(type)) refreshAppState();
  if (type === 'web.plan') plans.load();
  notify.hear(event);
  if (CHANGES_CONVERSATION.test(type)) loadConversation();
}

function openEventsStream() {
  clearTimeout(state.eventsRetryTimer);
  state.eventsRetryTimer = 0;
  if (state.eventsSource) {
    state.eventsSource.close();
    state.eventsSource = null;
  }
  if (typeof EventSource === 'undefined') return;
  const es = new EventSource('/events?kinds=pending,daemon' + (DEV ? '' : ',agent,herdr,factory,voice,web,card,conversation,push'));
  state.eventsSource = es;
  es.addEventListener('open', () => { refreshAppState(); if (ui) loadConversation(); plans?.load(); });
  es.addEventListener('log', onDaemonEvent);
  es.onerror = () => {
    if (state.eventsSource !== es) return;
    if (ui) refreshAppState(); // says so when the computer does not answer
    if (es.readyState === EventSource.CLOSED) {
      // EventSource gives up permanently on HTTP 401 (e.g. daemon restart
      // cleared session cookies): renew the session and reopen the stream.
      es.close();
      state.eventsSource = null;
      reSignIn().finally(() => {
        if (lockedOut()) return;
        state.eventsRetryTimer = setTimeout(openEventsStream, 2000);
      });
    }
  };
}

// ---------------------------------------------------------------- wiring

// gateOptions reads the silence gate knobs from the URL: ?gate=off disables
// it, ?gate_floor=LSB, ?gate_hold=ms and ?gate_preroll=ms override the
// defaults (8 LSB, 300 ms, 100 ms; see SilenceGate in audio-util.js).
function gateOptions(params) {
  if (params.get('gate') === 'off') return false;
  const o = {};
  const num = (key, field) => {
    const v = Number(params.get(key));
    if (params.has(key) && Number.isFinite(v) && v >= 0) o[field] = v;
  };
  num('gate_floor', 'floor');
  num('gate_hold', 'holdMs');
  num('gate_preroll', 'prerollMs');
  return o;
}

function resumeIfSuspended() {
  const ctx = state.ctx;
  if (ctx && !state.userDisconnected && ctx.state !== 'running' && ctx.state !== 'closed') {
    ctx.resume().catch(() => {});
  }
}

// startApp puts the app on the page (ui.js) and wires what only it has.
function startApp() {
  $('settings-link').hidden = $('debug-link').hidden;
  $('btn-end').addEventListener('click', disconnect);
  $('call-act').addEventListener('click', connect);
  // Another button comes where Go on was: a second tap must not end the call.
  $('call').addEventListener('click', (e) => { if (e.timeStamp - state.calledAt < DOUBLE_TAP_MS) e.stopPropagation(); }, true);
  $('btn-try').addEventListener('click', () => { refreshAppState(); openEventsStream(); });
  fetch('/api/hello').then((r) => r.json()).then((h) => { state.host = h.computer?.name || ''; state.features = h.features; render(); }).catch(() => {});
  const tell = (text) => ui.tell(text), changed = () => render();
  const factory = createFactory({ state, read, authedFetch, authDeps, tell, fail: showError, changed });
  const settings = createSettings({ state, authedFetch, tell, refresh: () => refreshAppState(), held: () => ui?.held(), notify, agree: (done) => calls.askAgreement(done) });
  const spaces = createSpaces({ state, read, act, authedFetch, go: (to) => ui.go(to, { focus: true }), note, fail: showError, tell, refresh: () => refreshAppState(), changed });
  const files = createFiles({ state, authedFetch, tell, changed, send: (text) => ui.agent.tell(text) });
  const chat = createChat({ state, authedFetch, tell, changed });
  const search = createSearch({ state, authedFetch, changed });
  const misread = createMisread({ $, read });
  calls = createCallUI({ state, act, authedFetch, connect, audio: () => ensureAudio().catch(() => {}), sound: chime, flush: () => localFlush('stop'), toggleMute, tell, showError, note, go: (...a) => ui.go(...a), refresh: () => refreshAppState(), noVoice: () => noVoice(state), repaint: render,
    mute: () => { applyMute(); setPlaybackPolicy(); },
    hold: (on) => { if (state.hold) setMuted(!on); }, // in a call there is no circle to hold
    elsewhere: async () => state.userDisconnected && Boolean((await read('/api/state').catch(() => null))?.voice?.client_connected),
    newAgent: (like) => spaces.press('agent', performance.now(), { like }) });
  ui = createUI({ calls, state, approvals, openCard, misread: (pane) => { letGo(); misread.open(pane); }, say, loadOlder, retry: retryTyped, plans: () => plans, read, act, note, showError, factory, settings, files, chat, spaces, search, refresh: refreshAppState });
  plans = createPlans({
    $, fetch: authedFetch, local: onThisComputer(location.href), state, changed, tell: ui.tell, tooSoon: ui.tooSoon, showError, closed: () => buildReloader.check(),
    signIn: renewed, pair: (code) => createAskFlow(authDeps()).pairWithCode(code),
  });
  loadConversation();
  wireHold();
  wireMark();
  for (const [action, fn] of [['togglemicrophone', toggleMute], ['hangup', () => (calls.live() ? calls.back() : disconnect())]]) { // the headset's button
    try { navigator.mediaSession.setActionHandler(action, fn); } catch (_) { /* not in this browser */ }
  }
}

// letGo closes the microphone of hold to talk. Whatever takes the circle away
// from the finger or the key comes here, so it never stays open unnoticed.
function letGo() {
  state.holdBy = '';
  if (state.hold && !calls.live()) setMuted(true);
}

// wireHold is hold to talk: a mute that ends while the circle is held. The
// daemon answers a mute like the end of a sentence (ws-contract.md).
function wireHold() {
  const show = () => $('btn-hold').setAttribute('aria-pressed', String(state.hold));
  try { state.hold = localStorage.getItem('sheepdog.hold') === '1'; } catch (_) { /* no storage: off */ }
  show();
  $('btn-hold').addEventListener('click', () => {
    state.hold = !state.hold;
    state.holdBy = '';
    try { localStorage.setItem('sheepdog.hold', state.hold ? '1' : ''); } catch (_) { /* for this visit only */ }
    if (!calls.live()) setMuted(state.hold);
    show();
    render();
  });
  const orb = $('btn-stop');
  let down = false; // a finger or the mouse is on the circle
  let up = -DOUBLE_TAP_MS; // when it last left
  const talk = (by) => {
    state.holdBy = by;
    if (state.playback.speaking) stop();
    setMuted(false);
    render();
  };
  const when = (type, fn) => orb.addEventListener(type, (e) => { if (state.hold && (!e.key || /^( |Enter)$/.test(e.key))) fn(e); });
  when('pointerdown', (e) => {
    if (e.button || (e.pointerType === 'mouse' && !e.pressure)) return; // a screen reader's press has no pressure: its click counts
    orb.setPointerCapture(e.pointerId);
    down = true;
    talk('pointer');
  });
  for (const type of ['pointerup', 'pointercancel']) {
    document.addEventListener(type, (e) => {
      if (!down) return;
      down = false;
      up = e.timeStamp;
      letGo();
    });
  }
  // A press that nobody can hold (screen reader, voice control) is only a click.
  when('click', (e) => { if (e.timeStamp - up > DOUBLE_TAP_MS) (state.muted ? talk('') : letGo()); });
  when('contextmenu', (e) => e.preventDefault());
  when('keydown', (e) => { e.preventDefault(); if (!e.repeat) talk('key'); });
  when('keyup', (e) => e.preventDefault()); // no click after it
  when('blur', () => { if (state.holdBy === 'key') letGo(); });
  document.addEventListener('keyup', (e) => { if (state.holdBy === 'key' && /^( |Enter)$/.test(e.key)) letGo(); });
  window.addEventListener('blur', letGo);
  document.addEventListener('visibilitychange', () => { if (document.hidden) letGo(); });
}

// wireMark is "Mark this moment": it saves the last 30 s for `sheepdog feedback`.
function wireMark() {
  const dialog = $('mark-dialog');
  let at = '';
  $('btn-mark').addEventListener('click', () => {
    at = new Date().toISOString();
    dialog.returnValue = $('mark-note').value = '';
    dialog.showModal();
  });
  // Enter would press the first button, Paused.
  $('mark-note').addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' || e.isComposing) return;
    e.preventDefault();
    if ($('mark-note').value.trim()) dialog.close('other');
  });
  dialog.addEventListener('close', async () => {
    buildReloader.check();
    if (!dialog.returnValue) return;
    const r = await authedFetch('/api/feedback', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ tag: dialog.returnValue, note: $('mark-note').value, client_ts: at }) }).catch(() => null);
    if (r?.ok) note('Noted.');
    else showError('Not noted: Sheepdog does not answer.', 4000);
  });
}

// wireTestSource is the test page's file in place of the microphone.
function wireTestSource() {
  $('source').addEventListener('change', async (e) => {
    state.source = e.target.value;
    if (!state.userDisconnected) {
      try { await startSource(); } catch (err) { showError(`audio: ${err.message || err}`); }
    }
    render();
  });
  $('file-input').addEventListener('change', async (e) => {
    const f = e.target.files && e.target.files[0];
    if (!f) return;
    try {
      await loadFileBytes(await f.arrayBuffer(), f.name);
      if (!state.userDisconnected) playFile();
    } catch (err) {
      showError(`decode ${f.name}: ${err.message || err}`);
    }
  });
  $('file-bundled').addEventListener('click', async () => {
    try {
      if (await loadBundledFixture(false) && !state.userDisconnected) playFile();
    } catch (err) {
      showError(`fetch ${BUNDLED_FIXTURE}: ${err.message || err}`);
    }
  });
  $('file-play').addEventListener('click', async () => {
    try {
      await ensureAudio();
      playFile();
    } catch (err) {
      showError(`audio: ${err.message || err}`);
    }
  });
  $('file-loop').addEventListener('change', (e) => {
    if (state.fileSource) state.fileSource.loop = e.target.checked;
  });
}

async function init() {
  $('debug-link').hidden = !onThisComputer(location.href);
  if (navigator.maxTouchPoints > 1) homeIcon();
  // A new pairing link opened in this same tab changes only the part after #.
  window.addEventListener('hashchange', () => { if (parsePairing(location.hash)) location.reload(); });
  if (!(await authGate())) return; // pairing or the pair prompt is up
  const params = new URLSearchParams(location.search);
  state.gate.opts = gateOptions(params);
  if (DEV && params.get('src') === 'file') {
    state.source = 'file';
    $('source').value = 'file';
    loadBundledFixture(true).catch(() => {});
  }

  if (DEV) wireTestSource();
  else startApp();
  const restoredDraft = takeReloadDraft(typeof sessionStorage !== 'undefined' ? sessionStorage : null);
  if (restoredDraft) $('text-input').value = restoredDraft; // after startApp: it is for the page that is open

  $('btn-connect').addEventListener('click', () => {
    if (!state.userDisconnected) return disconnect();
    const why = DEV ? '' : noVoice(state);
    return why ? showError(why) : connect();
  });
  $('btn-mute').addEventListener('click', toggleMute);
  $('btn-stop').addEventListener('click', () => { if (!state.hold) stop(); });
  $('btn-new-conversation').addEventListener('click', resetConversation);
  $('btn-reload-now').addEventListener('click', () => buildReloader.reloadNow());
  $('card-dialog').addEventListener('close', () => buildReloader.check());
  $('approvals').addEventListener('click', (e) => {
    const btn = e.target && e.target.closest && e.target.closest('button[data-pending-id]');
    if (!btn || btn.disabled || ui?.tooSoon(e)) return;
    pressCard(approvals, state.appState, btn.dataset);
  });
  $('approvals').addEventListener('input', (e) => {
    const q = openQuestions(state.appState).find((x) => x.id === e.target.dataset?.words);
    if (q) approvals.write(q, e.target.value);
    state.lastTypedAt = Date.now();
  });
  $('btn-text').addEventListener('click', sendText);
  $('text-input').addEventListener('input', () => { state.lastTypedAt = Date.now(); });
  $('text-input').addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && !e.isComposing) { // Enter also picks a word of an input method
      e.preventDefault();
      sendText();
    }
  });

  const shortcutsDialog = $('shortcuts-dialog');
  if (shortcutsDialog) shortcutsDialog.addEventListener('close', () => buildReloader.check());
  const openShortcuts = () => {
    if (!shortcutsDialog) return;
    if (typeof shortcutsDialog.showModal === 'function') {
      if (!shortcutsDialog.open) shortcutsDialog.showModal();
    } else {
      shortcutsDialog.setAttribute('open', '');
    }
  };
  const closeShortcuts = () => {
    if (!shortcutsDialog) return;
    if (typeof shortcutsDialog.close === 'function') {
      if (shortcutsDialog.open) shortcutsDialog.close();
    } else {
      shortcutsDialog.removeAttribute('open');
    }
    buildReloader.check();
  };
  if ($('btn-shortcuts')) {
    $('btn-shortcuts').addEventListener('click', () => (shortcutsDialog && shortcutsDialog.open ? closeShortcuts() : openShortcuts()));
  }

  document.addEventListener('keydown', (e) => {
    if (e.key === ' ' && /^(BUTTON|A|SUMMARY)$/.test(e.target?.tagName)) return; // Space presses it
    const inField = Boolean(e.target && (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA' || e.target.tagName === 'SELECT'));
    const action = voiceKeyAction(e, {
      inField,
      cardOpen: asked(),
      shortcutsOpen: Boolean(shortcutsDialog && shortcutsDialog.open),
      authOpen: Boolean($('auth-gate') && !$('auth-gate').classList.contains('hidden')),
      canStop: state.wsState === 'open' && !calls?.live(),
      callLarge: calls?.size() === 'large',
      canMute: !state.userDisconnected,
      // Not on the Terminal tab: a "t" meant for the terminal must not open the microphone.
      canTalk: state.userDisconnected && !($('app-main')?.dataset.v === 'agent' && !$('agent-keys').hidden),
      // Only from the list beside the page, or from a heading: elsewhere arrows scroll.
      canStep: Boolean(window.matchMedia?.('(min-width: 720px)').matches)
        && !$('find')?.value && Boolean(e.target?.closest?.('#rest, #now-title, #chat-title, #agent-title, #factory-title')),
      cards: ui ? (ui.tooSoon(e) ? [] : ui.cards()) : approvals.cards(state.appState),
    });
    if (!action) return;
    if (action.preventDefault) e.preventDefault();
    if (action.type === 'answer-approval') {
      approvals.answer(action.question, action.option);
    } else if (action.type === 'open-shortcuts') {
      e.preventDefault();
      openShortcuts();
    } else if (action.type === 'close-shortcuts') {
      e.preventDefault();
      closeShortcuts();
    } else if (action.type === 'stop') {
      stop();
    } else if (action.type === 'call-small') {
      calls.shrink();
    } else if (action.type === 'toggle-mute') {
      toggleMute();
    } else if (action.type === 'type') {
      $('text-input').focus();
    } else if (action.type === 'talk') {
      const talk = $('btn-connect'); // hidden where the button would not start a call
      if (!talk.hidden && !talk.disabled) talk.click();
    } else if (action.type === 'step-agent') {
      stepAgent($('rest'), stepOrder(state.appState, openQuestions(state.appState)), action.by, ui?.agent.id(), (pane) => ui.go('agent/' + encodeURIComponent(pane), { focus: true }));
    }
  });

  // Tab hidden / phone locked: keep the socket; when visible again or back
  // online, resume a suspended AudioContext and run the 1.5 s wake probe.
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') {
      resumeIfSuspended();
      wakeController.wake();
      keepScreenOn();
      backToCall();
      if (ui) openEventsStream(); // a phone drops it while locked
    }
  });
  window.addEventListener('pageshow', () => {
    resumeIfSuspended();
    wakeController.wake();
  });
  window.addEventListener('online', () => {
    wakeController.wake();
  });
  window.addEventListener('pagehide', () => { /* nothing: the daemon keeps the session (D2) */ });
  document.addEventListener('pointerdown', resumeIfSuspended, { capture: true });

  refreshAppState();
  openEventsStream();

  setInterval(() => {
    meterPlayback();
    if (ui) ui.tick();
    else render();
    approvals.prune(state.appState);
    buildReloader.check();
    if (ui && !document.hidden && !lockedOut() && Date.now() - state.lookedAt > LOOK_MS) refreshAppState();
  }, 100);
  render();

  // Debug handle (console only): inspect state, inject 24 kHz PCM16 into
  // the playback path without a model, or flush it.
  window.sheepdogVoice = { state, injectAudio: onAudio, flush: () => localFlush('stop') };
}

init();
