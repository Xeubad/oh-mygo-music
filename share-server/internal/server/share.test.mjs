// Run offline with node --test share.test.mjs. Exercise the public page's real
// event handlers; media, timers and the nested WebView are the browser boundary.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const script = readFileSync(new URL('./web/share.js', import.meta.url), 'utf8');
const template = readFileSync(new URL('./page.go', import.meta.url), 'utf8');
const noop = () => {};

class Element extends EventTarget {
  dataset = {};
  style = { setProperty: noop };
  classList = { items: new Set(), add(k) { this.items.add(k); }, remove(k) { this.items.delete(k); }, toggle: noop };
  children = [];
  attributes = new Map();
  getAttribute(k) { return this.attributes.get(k); }
  setAttribute(k, v) { this.attributes.set(k, v); }
  toggleAttribute(k, on) { if (on) this.attributes.set(k, ''); else this.attributes.delete(k); }
  emit(type, props) { this.dispatchEvent(Object.assign(new Event(type, { cancelable: true }), props)); }
  appendChild(c) { this.children.push(c); }
  set innerHTML(_) { this.children = []; }
  closest(selector) { return selector === 'label' ? this : null; }
  getBoundingClientRect() { return { width: 800, height: 600 }; }
  showModal() { this.open = true; }
  close() { this.open = false; this.emit('close'); }
  focus() {}
}

function page(data = {}, storage = new Map()) {
  const els = new Map();
  const el = id => els.get(id);
  for (const [,tag,id,rest] of template.matchAll(/<(\w+)\s[^>]*?\bid="([\w-]+)"([^>]*)>/g)) {
    const node = new Element();
    if (rest.includes('data-src=')) node.dataset.src = rest.match(/data-src="([^"]+)/)[1];
    if (/\bhidden\s*$/.test(rest)) node.toggleAttribute('hidden', true);
    // SVGElement has no reflecting .hidden property, unlike HTMLElement.
    if (tag !== 'svg') node.hidden = node.attributes.has('hidden');
    els.set(id, node);
  }
  const audio = el('audio');
  audio.paused = true;
  audio.currentTime = 0;
  audio.setAttribute('src', '/s/one/audio');
  audio.play = async () => { audio.paused = false; audio.emit('play'); audio.emit('playing'); };
  audio.pause = () => { audio.paused = true; audio.emit('pause'); };
  const document = Object.assign(new Element(), { getElementById: el, createElement: () => new Element() });
  const iframe = el('stage-iframe');
  const scenes = [];
  const fetch = async () => new Response(null, { status: 204 });
  const doc = Object.assign(new Element(), { documentElement: new Element(), getElementById: () => null, querySelector: () => null });
  iframe.contentDocument = doc;
  iframe.contentWindow = Object.assign(new Element(), { fetch, ohStage: { hide: noop, update(scene) {
    if (scene) scenes.push(scene);
    return true;
  } } });
  const share = { id: 'one', title: 'Song', durationMs: 90000,
    lyrics: [{ atMs: 0, endMs: 7000, text: 'One', translation: '一' }], ...data };
  const motion = new Element();
  const window = Object.assign(new Element(), { __SHARE__: share, matchMedia: () => motion });
  const frames = new Map();
  const timers = new Map();
  let seq = 0;
  const spectrum = { reads: 0, energy: 0 };
  window.AudioContext = class {
    state = 'running';
    createMediaElementSource() { return { connect: noop }; }
    createAnalyser() { return { frequencyBinCount: 256, connect: noop,
      getByteFrequencyData(bins) { bins.fill(spectrum.energy); spectrum.reads++; } }; }
  };
  const bars = [];
  el('wave-canvas').getContext = el('fallback-canvas').getContext = () => new Proxy({}, { get: (_, k) => {
    if (k === 'measureText') return text => ({ width: text.length * 10 });
    if (k === 'roundRect') return (x, y, w, h) => bars.push(h);
    if (k === 'createLinearGradient' || k === 'createRadialGradient') return () => ({ addColorStop: noop });
    return noop;
  }});
  runInNewContext(script, { window, document, fetch, Response, navigator: {}, performance: { now: () => 0 }, URL,
    localStorage: { getItem: k => storage.get(k), setItem: (k,v) => storage.set(k,v), removeItem: k => storage.delete(k) },
    setInterval: noop, clearInterval: noop,
    setTimeout(fn) { timers.set(++seq, fn); return seq; }, clearTimeout(id) { timers.delete(id); },
    requestAnimationFrame: fn => { frames.set(++seq, fn); return seq; }, cancelAnimationFrame: id => frames.delete(id) });
  iframe.emit('load');
  const action = (action, value) => iframe.contentWindow.fetch('../action/share', { method: 'POST', body: JSON.stringify({ action, value }) });
  const change = (id, value) => { el(id).value = value; el(id).emit('change'); };
  const tick = ms => {
    for (const [id, fn] of [...frames]) { frames.delete(id); fn(ms); }
  };
  const expire = () => { for (const [id, fn] of [...timers]) { timers.delete(id); fn(); } };
  return { el, audio, iframe, action, change, document, spectrum, tick, bars, expire, scene: () => scenes.at(-1), motion, frames };
}

// The SVG stayed on play while music played, and waiting disabled pause entirely.
test('play, buffering, pause and resume use a single icon without seeking', async () => {
  const { el, audio } = page();
  const icons = () => ['play-icon','pause-icon','loading-icon'].filter(id => !el(id).attributes.has('hidden'));
  const click = async () => { el('play-btn').emit('click'); await Promise.resolve(); };
  await click();
  assert.deepEqual(icons(), ['pause-icon']);
  audio.currentTime = 3.125;
  audio.emit('waiting');
  assert.equal(el('play-btn').disabled, false);
  await click();
  assert.equal(audio.paused, true);
  assert.deepEqual(icons(), ['play-icon']);
  await click();
  assert.equal(audio.paused, false);
  assert.equal(audio.currentTime, 3.125);
});

// The iframe used to toggle once in document capture and again in Folia's window listener.
test('Space in the stage belongs to Folia only', async () => {
  const { audio, iframe, action } = page();
  await audio.play();
  iframe.contentDocument.emit('keydown', { code: 'Space', key: ' ' });
  assert.equal(audio.paused, false);
  await action('toggle');
  assert.equal(audio.paused, true);
});

// A global storage key overwrote the sharer's language, and lost style/background and tuning.
test('a scene uses the link snapshot, overrides only this link and resets to the snapshot', async () => {
  const store = new Map();
  const data = { stageStyle: 'classic', stageBg: 'common', stageLanguage: 'translation', stageFontScale: 1.18,
    stageIntensity: 'lively', stageTuning: { wordSpacing: 0.8 }, stageBgTuning: { opacity: 0.6 } };
  const p = page(data, store);
  assert.equal(p.scene().lines[0].fullText, '一');
  assert.equal(p.scene().subtitle, false);
  assert.equal(p.scene().fontScale, 1.18);
  assert.equal(p.scene().theme.animationIntensity, 'chaotic');
  p.el('settings-btn').emit('click');
  p.el('style-gallery').children.find(c => c.children[0].value === 'fume').children[0].emit('change');
  p.change('pref-bg', 'sora');
  p.change('pref-language', 'original');
  assert.equal(p.scene().mode, 'fume');
  assert.equal(p.scene().bg, 'sora');
  assert.equal(p.scene().lines[0].fullText, 'One');
  assert.equal(p.scene().tuning, undefined);
  await p.action('tuning', { target: 'fume', value: { cameraSpeed: 1.4 } });
  const next = page(data, store);
  assert.equal(next.scene().mode, 'fume');
  assert.equal(next.scene().bg, 'sora');
  assert.equal(next.scene().tuning.cameraSpeed, 1.4);
  assert.equal(page({ ...data, id: 'two' }, store).scene().lines[0].fullText, '一');
  next.el('settings-reset').emit('click');
  assert.equal(next.scene().mode, 'classic');
  assert.equal(next.scene().tuning.wordSpacing, 0.8);
  assert.equal(next.scene().bgTuning.opacity, 0.6);
  assert.equal(page(data, store).scene().lines[0].fullText, '一');
});

// A failed stage still advertised every style, so changing selections did nothing.
test('a failed Folia bridge offers retry instead of inert options and leaves playback running', async () => {
  const { el, audio, action } = page();
  await audio.play();
  await action('error', 'module failed');
  assert.equal(el('stage-fallback').hidden, false);
  assert.equal(el('style-gallery').hidden, true);
  assert.equal(el('pref-bg').closest('label').hidden, true);
  const frame = el('stage-iframe');
  const before = frame.src;
  el('stage-retry').emit('click');
  assert.notEqual(frame.src, before, 'retry must reload the document even with a hash');
  frame.emit('load');
  assert.equal(el('folia-stage').hidden, false);
  assert.equal(el('style-gallery').hidden, false);
  assert.equal(audio.paused, false);
});

// Without lyrics the stage used to render only a no-lyrics message, even during playback.
test('instrumentals select a wave except for blank and explicit opt-out', () => {
  const p = page({ lyrics: [], stageWaveStyle: 'prism' });
  assert.equal(p.el('wave-stage').hidden, false);
  assert.equal(p.el('pref-wave').value, 'prism');
  p.change('pref-wave', 'halo');
  assert.equal(p.el('wave-stage').dataset.wave, 'halo');
  for (const opts of [{ stageStyle: 'mod:blank:blank' }, { stageDisableNoLyricsWave: true }]) {
    assert.equal(page({ lyrics: [], ...opts }).el('wave-stage').hidden, true);
  }
});

// Simulated FFT data must alter the geometry, and pausing or hiding must stop frame work.
test('live wave uses media levels and never keeps an idle animation loop', () => {
  const p = page({ lyrics: [], stageWaveStyle: 'prism' });
  assert.equal(p.frames.size, 0);
  p.el('play-btn').emit('click');
  p.tick(16);
  const quiet = Math.max(...p.bars);
  p.spectrum.energy = 200;
  p.tick(32);
  assert.ok(p.spectrum.reads > 0 && Math.max(...p.bars) > quiet);
  p.document.hidden = true;
  p.document.emit('visibilitychange');
  assert.equal(p.frames.size, 0);
  p.document.hidden = false;
  p.document.emit('visibilitychange');
  assert.equal(p.frames.size, 1);
  p.motion.matches = true;
  p.motion.emit('change');
  assert.equal(p.frames.size, 0);
  p.motion.matches = false;
  p.motion.emit('change');
  p.audio.pause();
  assert.equal(p.frames.size, 0);
});

// Styles with their own full-screen scene must not advertise the shared backdrop.
test('hide settings the selected renderer cannot apply', () => {
  const p = page({ stageStyle: 'still' });
  assert.equal(p.el('pref-bg').closest('label').hidden, true);
  assert.equal(p.el('stage-tune').hidden, true);
  p.el('settings-btn').emit('click');
  p.el('style-gallery').children.find(c => c.children[0].value === 'classic').children[0].emit('change');
  assert.equal(p.el('pref-bg').closest('label').hidden, false);
  p.el('stage-tune').emit('click');
  assert.equal(p.scene().settings, true);
  p.action('settings-close');
  assert.equal(p.scene().settings, false);
});

// Folia may emit presented before a deferred renderer mounts; do not falsely report the new style.
test('an acknowledged scene with no active renderer falls back, while a mounted scene stays', async () => {
  const bad = page({ stageStyle: 'monet' });
  await bad.action('presented', 'monet');
  assert.equal(bad.el('stage-placeholder').classList.items.has('hidden'), false);
  bad.expire();
  assert.equal(bad.el('stage-fallback').hidden, false);
  const good = page({ stageStyle: 'monet' });
  good.iframe.contentDocument.querySelector = s => s.includes('data-visualizer-style="monet"') ? {} : null;
  await good.action('presented', 'monet');
  assert.equal(good.el('stage-placeholder').classList.items.has('hidden'), true);
  good.expire();
  assert.equal(good.el('stage-fallback').hidden, true);
});
