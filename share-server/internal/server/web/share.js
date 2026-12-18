(function () {
  'use strict';

  var share = window.__SHARE__;
  if (!share || !share.id) return;

  var STORAGE_KEY = 'oh-mygo-share:stage:v2';

  var STYLE_GROUPS = [
    { id: 'all', label: '全部' },
    { id: 'beat', label: '跟拍律动' },
    { id: 'scene', label: '场景叙事' },
    { id: 'type', label: '排版字体' },
    { id: 'minimal', label: '极简' }
  ];

  // Exact catalog from internal/app/ui_stage_styles.go & internal/i18n/zh_cn.go
  var STAGE_STYLES = [
    { id: 'classic', label: '流光', sub: 'Flow', group: 'minimal', preview: 'classic.jpg' },
    { id: 'monet', label: '莫奈', sub: 'Monet', group: 'scene', preview: 'monet.jpg' },
    { id: 'hanabi', label: '花火', sub: 'Hanabi', group: 'beat', preview: 'hanabi.jpg' },
    { id: 'fume', label: '浮名', sub: 'Fume', group: 'scene', preview: 'fume.jpg' },
    { id: 'cadenza', label: '心象', sub: 'Mindscape', group: 'scene', preview: 'cadenza.jpg' },
    { id: 'partita', label: '云阶', sub: 'Steps', group: 'type', preview: 'partita.jpg' },
    { id: 'tilt', label: '倾斜', sub: 'Tilt', group: 'type', preview: 'tilt.jpg' },
    { id: 'still', label: '静止', sub: 'Still', group: 'minimal', preview: 'still.jpg' },
    { id: 'cappella', label: '群唱', sub: 'Cappella', group: 'type', preview: 'cappella.jpg' },
    { id: 'claddagh', label: '回环', sub: 'Claddagh', group: 'minimal', preview: 'claddagh.jpg' },
    { id: 'pendolo', label: '时计', sub: 'Pendolo', group: 'minimal', preview: 'pendolo.jpg' },
    { id: 'diorama', label: '镜台', sub: 'Diorama', group: 'scene', preview: 'diorama.jpg' },
    { id: 'sonnet', label: '商籁', sub: 'Sonnet', group: 'type', preview: 'sonnet.jpg' },
    { id: 'tempera', label: '凝彩', sub: 'Tempera', group: 'type', preview: 'tempera.jpg' },
    { id: 'lumiere', label: '绘光', sub: 'Lumiere', group: 'scene', preview: 'lumiere.jpg' },
    { id: 'nebbia', label: '雾笺', sub: 'Nebbia', group: 'scene', preview: 'nebbia.jpg' },
    { id: 'metaphor', label: '隐喻', sub: 'Metaphor', group: 'scene', preview: 'metaphor.jpg' },
    { id: 'machi', label: '町景', sub: 'Machi', group: 'scene', preview: 'machi.jpg' },
    { id: 'mod:iron-time:iron-time', label: '铁时', sub: 'IronTime', group: 'beat', preview: 'mod-iron-time-iron-time.jpg' },
    { id: 'mod:lizi-001-particles:stage', label: '粒子歌词', sub: 'Particles', group: 'beat', preview: 'mod-lizi-001-particles-stage.jpg' },
    { id: 'mod:lizi-002-starfield:stage', label: '星际歌词', sub: 'Starfield', group: 'beat', preview: 'mod-lizi-002-starfield-stage.jpg' },
    { id: 'mod:lizi-010-embers:stage', label: '余烬', sub: 'Embers', group: 'beat', preview: 'mod-lizi-010-embers-stage.jpg' },
    { id: 'mod:lizi-099-bioluma:stage', label: '生物荧光', sub: 'Bioluma', group: 'beat', preview: 'mod-lizi-099-bioluma-stage.jpg' },
    { id: 'mod:lizi-629-motionpath:stage', label: '运动路径', sub: 'Motion Path', group: 'beat', preview: 'mod-lizi-629-motionpath-stage.jpg' },
    { id: 'mod:sample-aurora-visualizer:aurora-text', label: '虹光', sub: 'Aurora', group: 'beat', preview: 'mod-sample-aurora-visualizer-aurora-text.jpg' },
    { id: 'mod:stardrift:stardrift', label: '星潮·银河', sub: 'Stardrift', group: 'beat', preview: 'mod-stardrift-stardrift.jpg' },
    { id: 'mod:visualizer-jump:jump-course', label: '跳一跳', sub: 'Hop', group: 'beat', preview: 'mod-visualizer-jump-jump-course.jpg' },
    { id: 'mod:visualizer52hz:rings', label: '52Hz', sub: '52Hz', group: 'beat', preview: 'mod-visualizer52hz-rings.jpg' },
    { id: 'mod:wave-light:wave-light', label: '动感波光', sub: 'Wave Light', group: 'beat', preview: 'mod-wave-light-wave-light.jpg' },
    { id: 'mod:wenflash:wenflash', label: '文闪', sub: 'Wenflash', group: 'beat', preview: 'mod-wenflash-wenflash.jpg' },
    { id: 'mod:lizi-031-cube:stage', label: 'CSS 立方体', sub: 'CSS Cube', group: 'scene', preview: 'mod-lizi-031-cube-stage.jpg' },
    { id: 'mod:lizi-542-thunderhead:stage', label: '雷暴云砧', sub: 'Thunderhead', group: 'scene', preview: 'mod-lizi-542-thunderhead-stage.jpg' },
    { id: 'mod:lizi-552-rainpavilion:stage', label: '烟雨江南', sub: 'Rain Pavilion', group: 'scene', preview: 'mod-lizi-552-rainpavilion-stage.jpg' },
    { id: 'mod:lizi-559-highway:stage', label: '落日公路', sub: 'Highway', group: 'scene', preview: 'mod-lizi-559-highway-stage.jpg' },
    { id: 'mod:lizi-563-arcade:stage', label: '体素街机', sub: 'Voxel Arcade', group: 'scene', preview: 'mod-lizi-563-arcade-stage.jpg' },
    { id: 'mod:lizi-582-tunnel:stage', label: '隧道远光', sub: 'Tunnel', group: 'scene', preview: 'mod-lizi-582-tunnel-stage.jpg' },
    { id: 'mod:lizi-604-noir:stage', label: '黑色电影', sub: 'Noir', group: 'scene', preview: 'mod-lizi-604-noir-stage.jpg' },
    { id: 'mod:lizi-614-portal:stage', label: '非欧传送门', sub: 'Portal', group: 'scene', preview: 'mod-lizi-614-portal-stage.jpg' },
    { id: 'mod:lizi-617-underwater:stage', label: '水底教室', sub: 'Underwater', group: 'scene', preview: 'mod-lizi-617-underwater-stage.jpg' },
    { id: 'mod:lizi-621-overpass:stage', label: '末日高架', sub: 'Overpass', group: 'scene', preview: 'mod-lizi-621-overpass-stage.jpg' },
    { id: 'mod:lizi-631-startrack:stage', label: '星轨跟拍', sub: 'Startrack', group: 'scene', preview: 'mod-lizi-631-startrack-stage.jpg' },
    { id: 'mod:miside-drop:miside-drop', label: 'MiSide 掉落', sub: 'MiSide Drop', group: 'scene', preview: 'mod-miside-drop-miside-drop.jpg' },
    { id: 'mod:room:room', label: '房间', sub: 'Room', group: 'scene', preview: 'mod-room-room.jpg' },
    { id: 'mod:vinyl-disc:disc', label: '黑胶唱片', sub: 'Vinyl', group: 'scene', preview: 'mod-vinyl-disc-disc.jpg' },
    { id: 'mod:cinerama:cinerama-screen', label: '巨幕', sub: 'Cinerama', group: 'type', preview: 'mod-cinerama-cinerama-screen.jpg' },
    { id: 'mod:letterpress:letterpress', label: '活字印刷', sub: 'Letterpress', group: 'type', preview: 'mod-letterpress-letterpress.jpg' },
    { id: 'mod:lizi-067-etch:stage', label: '电蚀刻痕', sub: 'Etch', group: 'type', preview: 'mod-lizi-067-etch-stage.jpg' },
    { id: 'mod:lizi-083-frost:stage', label: '霜花结晶', sub: 'Frost', group: 'type', preview: 'mod-lizi-083-frost-stage.jpg' },
    { id: 'mod:lizi-510-blockwall:stage', label: '积木字墙', sub: 'Block Wall', group: 'type', preview: 'mod-lizi-510-blockwall-stage.jpg' },
    { id: 'mod:lizi-561-popart:stage', label: '波普网点', sub: 'Pop Art', group: 'type', preview: 'mod-lizi-561-popart-stage.jpg' },
    { id: 'mod:lizi-628-paperflash:stage', label: '纸页快闪', sub: 'Paper Flash', group: 'type', preview: 'mod-lizi-628-paperflash-stage.jpg' },
    { id: 'mod:lizi-imessage-504:delivered', label: '已发送', sub: 'Delivered', group: 'type', preview: 'mod-lizi-imessage-504-delivered.jpg' },
    { id: 'mod:sweet-lyrics:sweet-lyrics', label: '甜甜歌词', sub: 'Sweet Lyrics', group: 'type', preview: 'mod-sweet-lyrics-sweet-lyrics.jpg' },
    { id: 'mod:zichao:zichao', label: '字潮', sub: 'Zichao', group: 'type', preview: 'mod-zichao-zichao.jpg' },
    { id: 'mod:blank:blank', label: '空白', sub: 'Blank', group: 'minimal', preview: 'mod-blank-blank.jpg' }
  ];

  var STAGE_BACKGROUNDS = [
    { id: 'latent', label: '隐现 · Latent' },
    { id: 'common', label: '通用 · Common' },
    { id: 'monet', label: '莫奈 · Monet' },
    { id: 'nomand', label: '漫游 · Nomand' },
    { id: 'sora', label: '空 · Sora' }
  ];

  var STYLE_MAP = {};
  STAGE_STYLES.forEach(function (s) {
    STYLE_MAP[s.id] = s;
  });

  function normalizeStyleId(raw) {
    if (!raw || raw === 'classic') return 'classic';
    return STYLE_MAP[raw] ? raw : 'classic';
  }

  function normalizeBgId(raw) {
    if (!raw || raw === 'url') return 'latent';
    for (var i = 0; i < STAGE_BACKGROUNDS.length; i++) {
      if (STAGE_BACKGROUNDS[i].id === raw) return raw;
    }
    return 'latent';
  }

  // DOM references
  var shell = document.getElementById('player-shell');
  var ambientEl = document.getElementById('ambient');
  var foliaStageEl = document.getElementById('folia-stage');
  var placeholderEl = document.getElementById('stage-placeholder');
  var stageIframe = document.getElementById('stage-iframe');
  var hotCommentEl = document.getElementById('hot-comment');
  var hotCommentTextEl = document.getElementById('hot-comment-text');
  var hotCommentMetaEl = document.getElementById('hot-comment-meta');
  var stageFallbackEl = document.getElementById('stage-fallback');
  var fallbackCanvas = document.getElementById('fallback-canvas');
  var fallbackSrEl = document.getElementById('fallback-sr');
  var audio = document.getElementById('audio');
  var timelineEl = document.getElementById('timeline');
  var timeCurrentEl = document.getElementById('time-current');
  var timeRemainingEl = document.getElementById('time-remaining');
  var playBtn = document.getElementById('play-btn');
  var playIconEl = document.getElementById('play-icon');
  var pauseIconEl = document.getElementById('pause-icon');
  var loadingIconEl = document.getElementById('loading-icon');
  var playSrEl = document.getElementById('play-sr');
  var muteBtn = document.getElementById('mute-btn');
  var volIconOn = document.getElementById('vol-icon-on');
  var volIconOff = document.getElementById('vol-icon-off');
  var volumeEl = document.getElementById('volume');
  var errorMsgEl = document.getElementById('error-msg');
  var settingsBtn = document.getElementById('settings-btn');
  var currentStyleEl = document.getElementById('current-style-label');
  var lyricsBtn = document.getElementById('lyrics-btn');
  var fullscreenBtn = document.getElementById('fullscreen-btn');
  var fullscreenIconPath = document.getElementById('fullscreen-icon-path');
  var expiryHintEl = document.getElementById('expiry-hint');

  // Settings dialog elements
  var settingsDialog = document.getElementById('settings-dialog');
  var settingsResetBtn = document.getElementById('settings-reset');
  var settingsDoneBtn = document.getElementById('settings-done');
  var prefLanguage = document.getElementById('pref-language');
  var prefIntensity = document.getElementById('pref-intensity');
  var prefBg = document.getElementById('pref-bg');
  var prefFontScale = document.getElementById('pref-font-scale');
  var prefAppearance = document.getElementById('pref-appearance');
  var toggleCommentsBtn = document.getElementById('toggle-comments');
  var toggleSparksBtn = document.getElementById('toggle-sparks');
  var styleSearchEl = document.getElementById('style-search');
  var groupTabsEl = document.getElementById('group-tabs');
  var styleGalleryEl = document.getElementById('style-gallery');

  // Lyrics drawer elements
  var lyricsDrawer = document.getElementById('lyrics-drawer');
  var drawerCloseBtn = document.getElementById('drawer-close');
  var drawerBodyEl = document.getElementById('drawer-body');
  var drawerLyricsEl = document.getElementById('drawer-lyrics');
  var drawerCommentsEl = document.getElementById('drawer-comments');

  var coverPath = share.hasCover ? '/s/' + share.id + '/cover' : '';
  var audioPath = '/s/' + share.id + '/audio';
  var defaultStyle = normalizeStyleId(share.stageStyle);
  var defaultBg = normalizeBgId(share.stageBg);
  var defaultAppearance = share.stageAppearance === 'light' ? 'light' : 'dark';

  // State
  var state = {
    playing: false,
    loadingAudio: false,
    unavailable: false,
    durationMs: Math.max(0, Number(share.durationMs) || 0),
    currentTimeMs: 0,
    pendingSeekMs: null,
    isScrubbing: false,
    volume: 0.85,
    muted: false,
    chromeHidden: false,
    hideTimer: null,
    style: defaultStyle,
    bg: defaultBg,
    appearance: 'auto', // 'auto' | 'dark' | 'light'
    language: 'bilingual', // 'bilingual' | 'original' | 'translation'
    intensity: 'standard', // 'gentle' | 'standard' | 'lively'
    fontScale: 1,
    hotComments: true,
    sparks: false,
    group: 'all',
    search: '',
    settingsOpen: false,
    drawerOpen: false,
    stageReady: false,
    stagePresented: false,
    stageFailed: false,
    sampledTint: null,
    lastActiveLine: -1,
    stageLinesDirty: true
  };

  function loadStoredPrefs() {
    try {
      var raw = JSON.parse(localStorage.getItem(STORAGE_KEY) || '{}');
      if (raw && typeof raw === 'object') {
        if (['bilingual', 'original', 'translation'].indexOf(raw.language) >= 0) state.language = raw.language;
        if (['gentle', 'standard', 'lively'].indexOf(raw.intensity) >= 0) state.intensity = raw.intensity;
        if ([0.84, 1, 1.18].indexOf(Number(raw.fontScale)) >= 0) state.fontScale = Number(raw.fontScale);
        if (['auto', 'dark', 'light'].indexOf(raw.appearance) >= 0) state.appearance = raw.appearance;
        if (typeof raw.hotComments === 'boolean') state.hotComments = raw.hotComments;
        if (typeof raw.sparks === 'boolean') state.sparks = raw.sparks;
        if (typeof raw.volume === 'number' && raw.volume >= 0 && raw.volume <= 1) state.volume = raw.volume;
      }
    } catch (_) {}
  }

  function savePrefs() {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify({
        language: state.language,
        intensity: state.intensity,
        fontScale: state.fontScale,
        appearance: state.appearance,
        hotComments: state.hotComments,
        sparks: state.sparks,
        volume: state.volume
      }));
    } catch (_) {}
  }

  // Color & Contrast helpers (mirrors internal/app/stage_palette.go)
  function parseHex(hex) {
    if (typeof hex !== 'string' || !/^#[0-9a-fA-F]{6}$/.test(hex)) return null;
    return [
      parseInt(hex.slice(1, 3), 16),
      parseInt(hex.slice(3, 5), 16),
      parseInt(hex.slice(5, 7), 16)
    ];
  }

  function toHex(rgb) {
    return '#' + rgb.map(function (c) {
      return Math.max(0, Math.min(255, Math.round(c))).toString(16).padStart(2, '0');
    }).join('');
  }

  function mixRgb(a, b, t) {
    return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t];
  }

  function luminance(rgb) {
    var sum = 0;
    var weights = [0.2126, 0.7152, 0.0722];
    for (var i = 0; i < 3; i++) {
      var v = rgb[i] / 255;
      sum += (v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)) * weights[i];
    }
    return sum;
  }

  function readableOn(bgRgb, fgRgb) {
    var l = luminance(bgRgb);
    var end = l > 0.179 ? [0, 0, 0] : [255, 255, 255];
    var fg = fgRgb.slice();
    for (var i = 0; i < 32; i++) {
      var f = luminance(fg);
      if ((Math.max(l, f) + 0.05) / (Math.min(l, f) + 0.05) >= 4.5) return fg;
      var next = mixRgb(fg, end, 0.16);
      if (Math.round(next[0]) === Math.round(fg[0]) && Math.round(next[1]) === Math.round(fg[1]) && Math.round(next[2]) === Math.round(fg[2])) {
        return end;
      }
      fg = next;
    }
    return end;
  }

  function effectiveLight() {
    if (state.style.indexOf('mod:') === 0) return false;
    var pref = state.appearance === 'auto' ? defaultAppearance : state.appearance;
    return pref === 'light';
  }

  function buildStageTheme() {
    var isLight = effectiveLight();
    var intensity = state.intensity === 'gentle' ? 'calm' : state.intensity === 'lively' ? 'chaotic' : 'normal';
    var st = share.stageTheme;
    var modeKey = isLight ? 'light' : 'dark';
    var rawPalette = st && st[modeKey];

    if (rawPalette && rawPalette.background && rawPalette.primary && rawPalette.accent) {
      var bgRgb = parseHex(rawPalette.background) || [11, 11, 13];
      var priRgb = readableOn(bgRgb, parseHex(rawPalette.primary) || [240, 241, 239]);
      var secRgb = readableOn(bgRgb, parseHex(rawPalette.secondary || rawPalette.primary) || [198, 206, 218]);
      var accRgb = readableOn(bgRgb, parseHex(rawPalette.accent) || [122, 162, 255]);
      var theme = {
        name: 'Oh MyGo',
        fontStyle: 'serif',
        animationIntensity: intensity,
        backgroundColor: rawPalette.background,
        primaryColor: toHex(priRgb),
        secondaryColor: toHex(secRgb),
        accentColor: toHex(accRgb)
      };
      if (Array.isArray(st.wordColors)) {
        theme.wordColors = st.wordColors.map(function (w) {
          var wc = parseHex(w.color);
          return Object.assign({}, w, { color: wc ? toHex(readableOn(bgRgb, wc)) : w.color });
        });
      }
      if (st.lyricsIcons) theme.lyricsIcons = st.lyricsIcons;
      return theme;
    }

    var tint = (state.sampledTint && parseHex(state.sampledTint)) || [99, 119, 162];
    var p = isLight
      ? {
          backgroundColor: toHex(mixRgb(tint, [255, 255, 255], 0.89)),
          primary: [25, 36, 50],
          secondary: [67, 84, 105],
          accent: tint
        }
      : {
          backgroundColor: toHex(mixRgb(tint, [8, 12, 22], 0.86)),
          primary: [240, 241, 239],
          secondary: [198, 206, 218],
          accent: mixRgb(tint, [255, 223, 152], 0.55)
        };
    var fallbackBg = parseHex(p.backgroundColor) || [16, 20, 29];
    return {
      name: 'Oh MyGo',
      fontStyle: 'serif',
      animationIntensity: intensity,
      backgroundColor: p.backgroundColor,
      primaryColor: toHex(readableOn(fallbackBg, p.primary)),
      secondaryColor: toHex(readableOn(fallbackBg, p.secondary)),
      accentColor: toHex(readableOn(fallbackBg, p.accent))
    };
  }

  function sampleCoverTint() {
    if (!coverPath || share.stageTheme) return;
    var img = new Image();
    img.onload = function () {
      try {
        var canvas = document.createElement('canvas');
        canvas.width = 12;
        canvas.height = 12;
        var ctx = canvas.getContext('2d');
        if (!ctx) return;
        ctx.drawImage(img, 0, 0, 12, 12);
        var data = ctx.getImageData(0, 0, 12, 12).data;
        var sum = [0, 0, 0];
        for (var i = 0; i < data.length; i += 4) {
          sum[0] += data[i] / 144;
          sum[1] += data[i + 1] / 144;
          sum[2] += data[i + 2] / 144;
        }
        state.sampledTint = toHex(sum);
        syncStage(true);
      } catch (_) {}
    };
    img.src = coverPath;
  }

  // Lyric preparation & word timing fallback
  function estimateWords(text, startMs, endMs) {
    var tokens = [];
    var buf = '';
    function flush() {
      if (buf) {
        tokens.push(buf);
        buf = '';
      }
    }
    for (var i = 0; i < text.length; i++) {
      var ch = text[i];
      if (/\s/.test(ch)) {
        if (buf) {
          buf += ' ';
          flush();
        }
      } else if (/[\u4e00-\u9fff\u3040-\u30ff\uac00-\ud7af]/.test(ch)) {
        flush();
        tokens.push(ch);
      } else {
        buf += ch;
      }
    }
    flush();
    if (!tokens.length) return [];
    var totalLen = 0;
    tokens.forEach(function (t) {
      totalLen += t.trim().length || 1;
    });
    totalLen = Math.max(1, totalLen);
    var span = Math.max(0, endMs - startMs) * 0.85;
    var acc = 0;
    return tokens.map(function (t) {
      var s = startMs + Math.round((span * acc) / totalLen);
      acc += t.trim().length || 1;
      return {
        text: t,
        startMs: s,
        endMs: startMs + Math.round((span * acc) / totalLen)
      };
    });
  }

  function prepareNormalizedLyrics() {
    var list = Array.isArray(share.lyrics) ? share.lyrics : [];
    return list.map(function (line) {
      var useTrans = state.language === 'translation' && line.translation && line.translation.trim();
      var text = useTrans ? line.translation.trim() : (line.text || '');
      var endMs = line.stageEndMs && line.stageEndMs > line.atMs ? line.stageEndMs : line.endMs;
      var hasSourceWords = !useTrans && Array.isArray(line.words) && line.words.length > 0;
      var words = hasSourceWords ? line.words : estimateWords(text, line.atMs, endMs);
      return {
        atMs: line.atMs,
        endMs: endMs,
        text: text,
        translation: state.language === 'bilingual' ? (line.translation || '') : '',
        sourceWordTiming: hasSourceWords,
        words: words
      };
    }).sort(function (a, b) { return a.atMs - b.atMs; });
  }

  function findInterludeComment(lines, posMs) {
    if (!state.hotComments || !Array.isArray(share.hotComments) || !share.hotComments.length) {
      return null;
    }
    var idx = -1;
    for (var i = 0; i < lines.length && lines[i].atMs <= posMs; i++) {
      idx = i;
    }
    var cur = lines[idx] || null;
    var next = lines[idx + 1] || null;
    var inGap = !cur || (posMs > cur.endMs + 1000 && ((next ? next.atMs : state.durationMs) - cur.endMs) > 4000);
    if (!inGap) return null;
    var fromMs = cur ? cur.endMs : 0;
    var toMs = next ? next.atMs : state.durationMs;
    if (toMs - fromMs < 8000 || posMs < fromMs + 1200 || posMs >= toMs - 1000) return null;
    var usable = toMs - fromMs - 2200;
    var slots = Math.max(1, Math.round(usable / 10000));
    var slot = Math.min(slots - 1, Math.floor((posMs - fromMs - 1200) / (usable / slots)));
    var pick = (Math.max(0, idx + 1) + slot) % share.hotComments.length;
    return share.hotComments[pick] || null;
  }

  // Web Audio 24-band spectrum analyzer
  var analyser = null;
  var audioCtx = null;
  var mediaSource = null;
  var freqBins = null;

  async function prepareAnalyser() {
    if (typeof AudioContext === 'undefined' && typeof window.webkitAudioContext === 'undefined') return false;
    try {
      var Ctor = window.AudioContext || window.webkitAudioContext;
      if (!audioCtx) audioCtx = new Ctor();
      if (audioCtx.state !== 'running') await audioCtx.resume();
      if (audioCtx.state === 'running' && !mediaSource) {
        analyser = audioCtx.createAnalyser();
        analyser.fftSize = 512;
        analyser.smoothingTimeConstant = 0.72;
        freqBins = new Uint8Array(analyser.frequencyBinCount);
        mediaSource = audioCtx.createMediaElementSource(audio);
        mediaSource.connect(analyser);
        analyser.connect(audioCtx.destination);
      }
      return audioCtx.state === 'running';
    } catch (_) {
      return false;
    }
  }

  function sampleLevels() {
    if (!analyser || !freqBins || !audioCtx || audioCtx.state !== 'running' || !state.playing) return null;
    analyser.getByteFrequencyData(freqBins);
    var out = new Array(24);
    for (var b = 0; b < 24; b++) {
      var lo = Math.floor(Math.pow(b / 24, 2) * 0.85 * freqBins.length);
      var hi = Math.max(lo + 1, Math.floor(Math.pow((b + 1) / 24, 2) * 0.85 * freqBins.length));
      var peak = 0;
      for (var i = lo; i < Math.min(hi, freqBins.length); i++) {
        if (freqBins[i] > peak) peak = freqBins[i];
      }
      out[b] = peak / 255;
    }
    return out;
  }

  // Stage iframe communication
  var reducedMotionQuery = window.matchMedia('(prefers-reduced-motion: reduce)');
  var STAGE_EPOCH = 1;
  var safetyPresentTimer = null;

  function buildStageScene(includeLines) {
    var theme = buildStageTheme();
    var lines = prepareNormalizedLyrics();
    var scene = {
      epoch: STAGE_EPOCH,
      seed: share.id,
      mode: state.style,
      bg: state.bg,
      url: '',
      lang: 'zh-CN',
      cover: coverPath,
      title: share.title || '',
      artist: share.artists || '',
      album: '',
      duration: state.durationMs / 1000,
      reduced: reducedMotionQuery.matches,
      theme: theme,
      light: effectiveLight(),
      subtitle: state.language !== 'original',
      controls: !state.chromeHidden,
      fontScale: state.fontScale,
      loading: false,
      awaitingFirstFrame: !state.stagePresented
    };
    if (share.stageTuning && state.style === defaultStyle) {
      scene.tuning = share.stageTuning;
    }
    if (share.stageBgTuning && state.bg === defaultBg) {
      scene.bgTuning = share.stageBgTuning;
    }
    if (includeLines) {
      scene.lines = lines.map(function (l) {
        var obj = {
          fullText: l.text,
          startTime: l.atMs / 1000,
          endTime: l.endMs / 1000,
          sourceWordTiming: l.sourceWordTiming,
          words: l.words.map(function (w) {
            return { text: w.text, startTime: w.startMs / 1000, endTime: w.endMs / 1000 };
          })
        };
        if (l.translation) obj.translation = l.translation;
        return obj;
      });
    }
    return scene;
  }

  function buildClock() {
    var sec = state.currentTimeMs / 1000;
    var levels = state.playing && !reducedMotionQuery.matches ? sampleLevels() : null;
    var clock = {
      epoch: STAGE_EPOCH,
      pos: sec,
      media: sec,
      rate: 1,
      playing: state.playing
    };
    if (levels) clock.levels = levels;
    return clock;
  }

  function syncStage(sceneChanged) {
    var theme = buildStageTheme();
    foliaStageEl.style.backgroundColor = theme.backgroundColor;
    placeholderEl.style.color = theme.primaryColor;
    updateHotCommentOverlay(theme);

    if (state.stageFailed) {
      renderFallback();
      return;
    }
    if (!state.stageReady) return;

    try {
      var win = stageIframe.contentWindow;
      var doc = stageIframe.contentDocument;
      if (doc && doc.documentElement && doc.documentElement.dataset.stageError) {
        activateFallback();
        return;
      }
      if (!win || !win.ohStage) return;
      var scene = sceneChanged ? buildStageScene(state.stageLinesDirty) : null;
      if (sceneChanged) state.stageLinesDirty = false;
      win.ohStage.update(scene, buildClock());
    } catch (_) {
      activateFallback();
    }
  }

  function updateHotCommentOverlay(theme) {
    var lines = prepareNormalizedLyrics();
    var comment = !state.stageFailed ? findInterludeComment(lines, state.currentTimeMs) : null;
    if (comment) {
      hotCommentEl.hidden = false;
      hotCommentEl.style.color = theme.primaryColor;
      hotCommentEl.style.setProperty('--secondary', theme.secondaryColor);
      hotCommentTextEl.textContent = comment.text;
      var parts = [];
      if (comment.author) parts.push(comment.author);
      if (comment.likes > 0) parts.push(comment.likes.toLocaleString() + ' 人喜欢');
      hotCommentMetaEl.textContent = parts.join(' · ');
      stageIframe.classList.add('covered');
    } else {
      hotCommentEl.hidden = true;
      stageIframe.classList.remove('covered');
    }
  }

  function handleStageAction(action, value) {
    switch (action) {
      case 'presented':
        state.stagePresented = true;
        placeholderEl.classList.add('hidden');
        if (safetyPresentTimer) {
          clearTimeout(safetyPresentTimer);
          safetyPresentTimer = null;
        }
        break;
      case 'seek':
        if (typeof value === 'number' && Number.isFinite(value)) {
          seekToMs(value * 1000);
        }
        break;
      case 'toggle':
        togglePlay();
        break;
      case 'pointer':
        wakeControls();
        break;
      case 'fullscreen':
        toggleFullscreen();
        break;
      case 'back':
        if (document.fullscreenElement) toggleFullscreen();
        break;
      case 'error':
        activateFallback();
        break;
    }
  }

  function patchIframeWindow(win, doc) {
    if (!win.__shareBridgeAttached) {
      win.__shareBridgeAttached = true;
      var origFetch = win.fetch.bind(win);
      win.fetch = function (input, init) {
        var url = typeof input === 'string' ? input : (input && input.url) || '';
        if (url.indexOf('/action/') !== -1) {
          try {
            var body = init && typeof init.body === 'string' ? JSON.parse(init.body) : {};
            handleStageAction(body.action, body.value);
          } catch (_) {}
          return Promise.resolve(new Response(null, { status: 204 }));
        }
        return origFetch(input, init);
      };
    }
    if (doc && !doc.__shareEventsAttached) {
      doc.__shareEventsAttached = true;
      ['pointermove', 'pointerdown', 'pointerup'].forEach(function (ev) {
        doc.addEventListener(ev, function () { wakeControls(); }, { passive: true, capture: true });
      });
      doc.addEventListener('keydown', onGlobalKeyDown, { capture: true });
    }
  }

  function initStageIframe() {
    var pollCount = 0;
    function waitForStage() {
      if (state.stageFailed || !stageIframe.isConnected) return;
      try {
        var win = stageIframe.contentWindow;
        var doc = stageIframe.contentDocument;
        if (doc && doc.documentElement && doc.documentElement.dataset.stageError) {
          activateFallback();
          return;
        }
        if (win && win.ohStage) {
          patchIframeWindow(win, doc);
          state.stageReady = true;
          state.stageLinesDirty = true;
          syncStage(true);
          safetyPresentTimer = setTimeout(function () {
            if (!state.stagePresented) {
              state.stagePresented = true;
              placeholderEl.classList.add('hidden');
            }
          }, 1600);
          return;
        }
        if (pollCount++ >= 200) {
          activateFallback();
          return;
        }
        setTimeout(waitForStage, 75);
      } catch (_) {
        activateFallback();
      }
    }
    stageIframe.addEventListener('load', waitForStage);
    stageIframe.addEventListener('error', activateFallback);
    if (stageIframe.contentDocument && stageIframe.contentDocument.readyState === 'complete') {
      waitForStage();
    }
  }

  // Built-in Canvas2D fallback renderer (used only if iframe/WebGL fails)
  var fallbackRaf = 0;
  var fallbackCtx = null;

  function activateFallback() {
    if (state.stageFailed) return;
    state.stageFailed = true;
    state.stageReady = false;
    foliaStageEl.hidden = true;
    stageFallbackEl.hidden = false;
    placeholderEl.classList.add('hidden');
    toggleSparksBtn.hidden = false;
    fallbackCtx = fallbackCanvas.getContext('2d');
    renderFallback();
  }

  function drawFallbackFrame() {
    if (!state.stageFailed || !fallbackCtx) return;
    var rect = fallbackCanvas.getBoundingClientRect();
    var dpr = Math.min(2, window.devicePixelRatio || 1);
    var w = Math.max(1, Math.round(rect.width));
    var h = Math.max(1, Math.round(rect.height));
    if (fallbackCanvas.width !== w * dpr || fallbackCanvas.height !== h * dpr) {
      fallbackCanvas.width = w * dpr;
      fallbackCanvas.height = h * dpr;
    }
    var ctx = fallbackCtx;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    var theme = buildStageTheme();
    ctx.fillStyle = theme.backgroundColor;
    ctx.fillRect(0, 0, w, h);

    var lines = prepareNormalizedLyrics();
    var pos = state.currentTimeMs;
    var idx = -1;
    for (var i = 0; i < lines.length && lines[i].atMs <= pos; i++) idx = i;
    var cur = lines[idx] || null;
    var next = lines[idx + 1] || null;
    var comment = findInterludeComment(lines, pos);

    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';

    if (comment) {
      ctx.fillStyle = theme.secondaryColor;
      ctx.font = '700 13px sans-serif';
      ctx.fillText('热门评论', w / 2, h * 0.28);
      ctx.fillStyle = theme.primaryColor;
      var cFont = Math.min(30, Math.max(18, w * 0.03));
      ctx.font = '600 ' + cFont + 'px serif';
      wrapFillText(ctx, comment.text, w / 2, h * 0.45, Math.min(720, w * 0.8), cFont * 1.55);
      ctx.fillStyle = theme.secondaryColor;
      ctx.font = '400 13px sans-serif';
      ctx.fillText((comment.author || '匿名') + (comment.likes ? ' · ' + comment.likes.toLocaleString() + ' 人喜欢' : ''), w / 2, h * 0.72);
    } else if (cur) {
      var fontSize = Math.min(54, Math.max(26, w * 0.042)) * state.fontScale;
      ctx.font = '700 ' + fontSize + 'px "Folia Noto Serif SC", serif';
      ctx.fillStyle = theme.primaryColor;
      wrapFillText(ctx, cur.text, w / 2, h * 0.44, w * 0.82, fontSize * 1.4);
      if (cur.translation) {
        ctx.fillStyle = theme.secondaryColor;
        ctx.font = '500 ' + (w < 600 ? 14 : 18) + 'px sans-serif';
        wrapFillText(ctx, cur.translation, w / 2, h - 132, w * 0.84, 24);
      }
      if (next) {
        ctx.fillStyle = theme.secondaryColor;
        ctx.globalAlpha = 0.52;
        ctx.font = '400 14px sans-serif';
        ctx.fillText(next.text, w / 2, h - 98, w * 0.84);
        ctx.globalAlpha = 1;
      }
      fallbackSrEl.textContent = cur.text + (cur.translation ? ' ' + cur.translation : '');
    } else {
      ctx.fillStyle = theme.primaryColor;
      ctx.font = '600 26px serif';
      ctx.fillText(share.title, w / 2, h * 0.45, w * 0.84);
      ctx.fillStyle = theme.secondaryColor;
      ctx.font = '400 15px sans-serif';
      ctx.fillText(share.artists || (lines.length ? '♪' : '纯音乐 · 暂无歌词'), w / 2, h * 0.53, w * 0.84);
    }
  }

  function wrapFillText(ctx, text, x, y, maxWidth, lineHeight) {
    var chars = Array.from(String(text || ''));
    var lines = [];
    var current = '';
    for (var i = 0; i < chars.length; i++) {
      var test = current + chars[i];
      if (current && ctx.measureText(test).width > maxWidth) {
        lines.push(current);
        current = chars[i];
      } else {
        current = test;
      }
    }
    if (current) lines.push(current);
    var startY = y - ((lines.length - 1) * lineHeight) / 2;
    for (var j = 0; j < lines.length; j++) {
      ctx.fillText(lines[j], x, startY + j * lineHeight);
    }
  }

  function renderFallback() {
    cancelAnimationFrame(fallbackRaf);
    drawFallbackFrame();
    if (state.stageFailed && state.playing && !document.hidden) {
      fallbackRaf = requestAnimationFrame(renderFallback);
    }
  }

  // Controls visibility & auto-hide
  function setChromeHidden(hidden) {
    if (state.chromeHidden === hidden) return;
    state.chromeHidden = hidden;
    shell.classList.toggle('controls-hidden', hidden);
    syncStage(true);
  }

  function wakeControls() {
    if (state.hideTimer) {
      clearTimeout(state.hideTimer);
      state.hideTimer = null;
    }
    setChromeHidden(false);
    if (state.playing && !state.settingsOpen && !state.drawerOpen && !state.unavailable) {
      state.hideTimer = setTimeout(function () {
        var active = document.activeElement;
        if (active && (active.closest('.stage-toolbar') || active.closest('.identity'))) return;
        setChromeHidden(true);
      }, 3000);
    }
  }

  // Audio playback
  function formatTime(ms) {
    var sec = Math.max(0, Math.floor(ms / 1000));
    return Math.floor(sec / 60) + ':' + String(sec % 60).padStart(2, '0');
  }

  function setError(msg) {
    if (!msg) {
      errorMsgEl.hidden = true;
      errorMsgEl.textContent = '';
    } else {
      errorMsgEl.hidden = false;
      errorMsgEl.textContent = msg;
      wakeControls();
    }
  }

  function updateTransportUI() {
    playIconEl.hidden = state.loadingAudio || state.playing;
    pauseIconEl.hidden = state.loadingAudio || !state.playing;
    loadingIconEl.hidden = !state.loadingAudio;
    playBtn.disabled = state.loadingAudio || state.unavailable;
    playBtn.setAttribute('aria-busy', String(state.loadingAudio));
    var label = state.loadingAudio ? '加载中' : state.playing ? '暂停' : '播放';
    playBtn.setAttribute('aria-label', label);
    playSrEl.textContent = label;
  }

  function updateTimeUI() {
    var dur = Math.max(0, state.durationMs);
    var pos = Math.max(0, Math.min(state.currentTimeMs, dur || state.currentTimeMs));
    timelineEl.max = String(dur || 100);
    if (!state.isScrubbing) {
      timelineEl.value = String(pos);
    }
    var ratio = dur > 0 ? Math.min(100, (pos / dur) * 100) : 0;
    timelineEl.style.setProperty('--fill', ratio.toFixed(2) + '%');
    timeCurrentEl.textContent = formatTime(pos);
    timeRemainingEl.textContent = '-' + formatTime(Math.max(0, dur - pos));
    updateDrawerActiveLine();
  }

  function updateVolumeUI() {
    var eff = state.muted ? 0 : state.volume;
    audio.volume = eff;
    volumeEl.value = String(eff);
    volumeEl.style.setProperty('--fill', Math.round(eff * 100) + '%');
    volIconOn.hidden = eff <= 0;
    volIconOff.hidden = eff > 0;
    muteBtn.setAttribute('aria-label', eff <= 0 ? '取消静音' : '静音');
  }

  async function togglePlay() {
    if (state.unavailable || state.loadingAudio) return;
    wakeControls();
    if (state.playing) {
      audio.pause();
      return;
    }
    setError('');
    state.loadingAudio = true;
    updateTransportUI();
    try {
      if (!audio.getAttribute('src')) {
        audio.src = audioPath;
      }
      await prepareAnalyser();
      await audio.play();
    } catch (err) {
      state.loadingAudio = false;
      updateTransportUI();
      if (err && err.name === 'NotAllowedError') {
        setError('浏览器阻止了自动播放，请再次点击播放。');
      } else {
        checkAvailabilityOnError();
      }
    }
  }

  function checkAvailabilityOnError() {
    fetch('/api/public/' + encodeURIComponent(share.id), { cache: 'no-store' })
      .then(function (res) {
        if (res.status === 404 || res.status === 410) {
          state.unavailable = true;
          setError('此分享已过期或被撤销，无法继续播放。');
          updateTransportUI();
        } else {
          setError('音频加载失败，请检查网络后重试。');
        }
      })
      .catch(function () {
        setError('无法连接分享服务，请检查网络后重试。');
      });
  }

  function seekToMs(targetMs) {
    var dur = Math.max(0, state.durationMs);
    var clamped = Math.max(0, dur > 0 ? Math.min(targetMs, dur) : targetMs);
    state.currentTimeMs = clamped;
    if (!audio.getAttribute('src')) {
      audio.src = audioPath;
    }
    if (audio.readyState >= 1) {
      state.pendingSeekMs = null;
      audio.currentTime = clamped / 1000;
    } else {
      state.pendingSeekMs = clamped;
    }
    updateTimeUI();
    syncStage(false);
  }

  var stageBeatTimer = null;
  function startStageClockPump() {
    stopStageClockPump();
    stageBeatTimer = setInterval(function () {
      if (!state.playing || document.hidden) return;
      if (!state.isScrubbing && Number.isFinite(audio.currentTime)) {
        state.currentTimeMs = audio.currentTime * 1000;
        updateTimeUI();
      }
      syncStage(false);
    }, 50);
  }

  function stopStageClockPump() {
    if (stageBeatTimer) {
      clearInterval(stageBeatTimer);
      stageBeatTimer = null;
    }
  }

  // Fullscreen
  function toggleFullscreen() {
    if (!document.fullscreenEnabled) return;
    if (document.fullscreenElement === shell) {
      document.exitFullscreen().catch(function () {});
    } else {
      shell.requestFullscreen().catch(function () {});
    }
  }

  function updateFullscreenIcon() {
    var isFs = document.fullscreenElement === shell;
    fullscreenBtn.setAttribute('aria-label', isFs ? '退出全屏' : '全屏');
    fullscreenBtn.title = isFs ? '退出全屏' : '全屏';
    fullscreenIconPath.setAttribute(
      'd',
      isFs
        ? 'M3 9h6V3m6 0v6h6M3 15h6v6m6 0v-6h6'
        : 'M9 3H3v6m12-6h6v6M3 15v6h6m6 0h6v-6'
    );
  }

  // Settings Dialog
  function renderGroupTabs() {
    groupTabsEl.innerHTML = '';
    STYLE_GROUPS.forEach(function (g) {
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'group-tab' + (state.group === g.id ? ' active' : '');
      btn.textContent = g.label;
      btn.addEventListener('click', function () {
        state.group = g.id;
        renderGroupTabs();
        renderStyleGallery();
      });
      groupTabsEl.appendChild(btn);
    });
  }

  function renderStyleGallery() {
    styleGalleryEl.innerHTML = '';
    var q = state.search.trim().toLowerCase();
    var filtered = STAGE_STYLES.filter(function (s) {
      if (state.group !== 'all' && s.group !== state.group) return false;
      if (!q) return true;
      return (
        s.label.toLowerCase().indexOf(q) !== -1 ||
        s.sub.toLowerCase().indexOf(q) !== -1 ||
        s.id.toLowerCase().indexOf(q) !== -1
      );
    });
    if (!filtered.length) {
      var empty = document.createElement('div');
      empty.className = 'gallery-empty';
      empty.textContent = '没有匹配的样式';
      styleGalleryEl.appendChild(empty);
      return;
    }
    filtered.forEach(function (s) {
      var label = document.createElement('label');
      var chosen = state.style === s.id;
      label.className = 'choice' + (chosen ? ' chosen' : '');

      var input = document.createElement('input');
      input.type = 'radio';
      input.name = 'stage-style';
      input.value = s.id;
      input.checked = chosen;
      input.setAttribute('aria-label', s.label + ' · ' + s.sub);
      input.addEventListener('change', function () {
        state.style = s.id;
        currentStyleEl.textContent = s.label;
        renderStyleGallery();
        syncStage(true);
      });

      var preview = document.createElement('span');
      preview.className = 'preview';
      var img = document.createElement('img');
      img.width = 240;
      img.height = 135;
      img.loading = 'lazy';
      img.decoding = 'async';
      img.alt = '';
      img.src = '/_stage-previews/' + s.preview;
      preview.appendChild(img);

      var check = document.createElement('span');
      check.className = 'check';
      check.setAttribute('aria-hidden', 'true');
      check.textContent = '✓';
      preview.appendChild(check);

      var caption = document.createElement('span');
      caption.className = 'caption';
      var b = document.createElement('b');
      b.textContent = s.label;
      var small = document.createElement('small');
      small.lang = 'en';
      small.textContent = s.sub;
      caption.appendChild(b);
      caption.appendChild(small);

      label.appendChild(input);
      label.appendChild(preview);
      label.appendChild(caption);
      styleGalleryEl.appendChild(label);
    });
  }

  function syncSettingsUI() {
    var activeStyle = STYLE_MAP[state.style] || STYLE_STYLES[0];
    currentStyleEl.textContent = activeStyle.label;
    prefLanguage.value = state.language;
    prefIntensity.value = state.intensity;
    prefBg.value = state.bg;
    prefFontScale.value = String(state.fontScale);
    prefAppearance.value = state.appearance;
    toggleCommentsBtn.hidden = !(Array.isArray(share.hotComments) && share.hotComments.length > 0);
    toggleCommentsBtn.setAttribute('aria-pressed', String(state.hotComments));
    toggleSparksBtn.hidden = !state.stageFailed;
    toggleSparksBtn.setAttribute('aria-pressed', String(state.sparks));
  }

  function openSettings() {
    state.settingsOpen = true;
    settingsBtn.setAttribute('aria-expanded', 'true');
    syncSettingsUI();
    renderGroupTabs();
    renderStyleGallery();
    wakeControls();
    if (!settingsDialog.open) settingsDialog.showModal();
  }

  function closeSettings() {
    if (settingsDialog.open) settingsDialog.close();
  }

  // Lyrics & Hot Comments Drawer
  var drawerItems = [];

  function buildDrawerContent() {
    drawerLyricsEl.innerHTML = '';
    drawerItems = [];
    var list = Array.isArray(share.lyrics) ? share.lyrics : [];
    if (!list.length) {
      var empty = document.createElement('li');
      empty.className = 'drawer-empty';
      empty.textContent = '纯音乐 · 暂无歌词';
      drawerLyricsEl.appendChild(empty);
    } else {
      list.forEach(function (line, i) {
        var li = document.createElement('li');
        li.dataset.index = String(i);
        var timeEl = document.createElement('span');
        timeEl.className = 'l-time';
        timeEl.textContent = formatTime(line.atMs);
        var textEl = document.createElement('span');
        textEl.className = 'l-text';
        textEl.textContent = line.text;
        li.appendChild(timeEl);
        li.appendChild(textEl);
        if (line.translation) {
          var transEl = document.createElement('span');
          transEl.className = 'l-trans';
          transEl.textContent = line.translation;
          li.appendChild(transEl);
        }
        li.addEventListener('click', function () {
          seekToMs(line.atMs);
          if (!state.playing) togglePlay();
        });
        drawerLyricsEl.appendChild(li);
        drawerItems.push({ el: li, atMs: line.atMs, endMs: line.endMs });
      });
    }

    if (Array.isArray(share.hotComments) && share.hotComments.length) {
      drawerCommentsEl.hidden = false;
      var ul = drawerCommentsEl.querySelector('ul');
      ul.innerHTML = '';
      share.hotComments.forEach(function (c) {
        var li = document.createElement('li');
        var p = document.createElement('p');
        p.textContent = c.text;
        var span = document.createElement('span');
        span.textContent = (c.author || '匿名') + (c.likes > 0 ? ' · ' + c.likes.toLocaleString() + ' 人喜欢' : '');
        li.appendChild(p);
        li.appendChild(span);
        ul.appendChild(li);
      });
    }
  }

  function updateDrawerActiveLine() {
    if (!drawerItems.length) return;
    var pos = state.currentTimeMs;
    var found = -1;
    for (var i = 0; i < drawerItems.length; i++) {
      if (drawerItems[i].atMs <= pos) found = i;
      if (drawerItems[i].atMs <= pos && pos < drawerItems[i].endMs) {
        found = i;
        break;
      }
    }
    if (found === state.lastActiveLine) return;
    if (state.lastActiveLine >= 0 && drawerItems[state.lastActiveLine]) {
      drawerItems[state.lastActiveLine].el.classList.remove('active');
    }
    state.lastActiveLine = found;
    if (found >= 0 && drawerItems[found]) {
      var activeEl = drawerItems[found].el;
      activeEl.classList.add('active');
      if (state.drawerOpen) {
        var box = activeEl.getBoundingClientRect();
        var view = drawerBodyEl.getBoundingClientRect();
        if (box.top < view.top + 36 || box.bottom > view.bottom - 36) {
          activeEl.scrollIntoView({ block: 'center', behavior: 'smooth' });
        }
      }
    }
  }

  function setDrawerOpen(open) {
    state.drawerOpen = open;
    lyricsBtn.setAttribute('aria-expanded', String(open));
    if (open) {
      lyricsDrawer.hidden = false;
      requestAnimationFrame(function () {
        lyricsDrawer.classList.add('open');
        state.lastActiveLine = -1;
        updateDrawerActiveLine();
      });
      wakeControls();
    } else {
      lyricsDrawer.classList.remove('open');
      setTimeout(function () {
        if (!state.drawerOpen) lyricsDrawer.hidden = true;
      }, 220);
      wakeControls();
    }
  }

  // Media Session API
  function setupMediaSession() {
    if (!('mediaSession' in navigator)) return;
    try {
      navigator.mediaSession.metadata = new MediaMetadata({
        title: share.title || '',
        artist: share.artists || '',
        artwork: coverPath ? [{ src: coverPath, type: 'image/png' }] : []
      });
      navigator.mediaSession.setActionHandler('play', function () { if (!state.playing) togglePlay(); });
      navigator.mediaSession.setActionHandler('pause', function () { if (state.playing) togglePlay(); });
      navigator.mediaSession.setActionHandler('seekbackward', function (d) { seekToMs(state.currentTimeMs - ((d && d.seekOffset) || 5) * 1000); });
      navigator.mediaSession.setActionHandler('seekforward', function (d) { seekToMs(state.currentTimeMs + ((d && d.seekOffset) || 5) * 1000); });
      navigator.mediaSession.setActionHandler('seekto', function (d) { if (d && Number.isFinite(d.seekTime)) seekToMs(d.seekTime * 1000); });
    } catch (_) {}
  }

  function updateMediaSessionState() {
    if (!('mediaSession' in navigator)) return;
    try {
      navigator.mediaSession.playbackState = state.playing ? 'playing' : 'paused';
      if (navigator.mediaSession.setPositionState && state.durationMs > 0) {
        navigator.mediaSession.setPositionState({
          duration: state.durationMs / 1000,
          playbackRate: 1,
          position: Math.min(state.durationMs / 1000, state.currentTimeMs / 1000)
        });
      }
    } catch (_) {}
  }

  // Keyboard shortcuts
  function onGlobalKeyDown(e) {
    if (e.isComposing) return;
    var target = e.target;
    if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT')) {
      if (e.key === 'Escape' && state.settingsOpen) closeSettings();
      return;
    }
    wakeControls();
    if (e.code === 'Space') {
      if (target && target.closest && target.closest('button, a')) return;
      e.preventDefault();
      togglePlay();
    } else if (e.key === 'Escape') {
      if (state.drawerOpen) setDrawerOpen(false);
      else if (document.fullscreenElement) toggleFullscreen();
    } else if (e.key === 'ArrowLeft') {
      e.preventDefault();
      seekToMs(state.currentTimeMs - 5000);
    } else if (e.key === 'ArrowRight') {
      e.preventDefault();
      seekToMs(state.currentTimeMs + 5000);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      state.muted = false;
      state.volume = Math.min(1, state.volume + 0.05);
      updateVolumeUI();
      savePrefs();
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      state.muted = false;
      state.volume = Math.max(0, state.volume - 0.05);
      updateVolumeUI();
      savePrefs();
    } else if (e.key === 'm' || e.key === 'M') {
      state.muted = !state.muted;
      updateVolumeUI();
    } else if (e.key === 'f' || e.key === 'F') {
      toggleFullscreen();
    } else if (e.key === 'l' || e.key === 'L') {
      setDrawerOpen(!state.drawerOpen);
    }
  }

  // Initialize UI & events
  loadStoredPrefs();
  if (coverPath) {
    ambientEl.style.backgroundImage = 'url("' + coverPath + '")';
  }
  if (share.expiresAt && expiryHintEl) {
    var exp = new Date(share.expiresAt);
    if (!isNaN(exp.getTime())) {
      expiryHintEl.textContent = '有效至 ' + (exp.getMonth() + 1) + '/' + exp.getDate() + ' ' +
        String(exp.getHours()).padStart(2, '0') + ':' + String(exp.getMinutes()).padStart(2, '0');
    }
  }
  if (!document.fullscreenEnabled) {
    fullscreenBtn.hidden = true;
  }

  syncSettingsUI();
  updateVolumeUI();
  updateTimeUI();
  updateTransportUI();
  buildDrawerContent();
  setupMediaSession();
  sampleCoverTint();
  initStageIframe();
  syncStage(true);
  wakeControls();

  // Notify server of open & verify share is still live
  fetch('/api/public/' + encodeURIComponent(share.id) + '/open', { method: 'POST' })
    .then(function (res) {
      if (res.status === 410 || res.status === 404) {
        state.unavailable = true;
        setError('此分享已过期或被撤销。');
        updateTransportUI();
      }
    })
    .catch(function () {});

  // Event listeners
  ['pointermove', 'pointerdown', 'pointerup'].forEach(function (ev) {
    shell.addEventListener(ev, wakeControls, { passive: true });
  });
  shell.addEventListener('focusin', wakeControls);
  document.addEventListener('keydown', onGlobalKeyDown);
  document.addEventListener('fullscreenchange', updateFullscreenIcon);
  reducedMotionQuery.addEventListener('change', function () { syncStage(true); });

  playBtn.addEventListener('click', togglePlay);
  fullscreenBtn.addEventListener('click', toggleFullscreen);
  settingsBtn.addEventListener('click', openSettings);
  settingsDoneBtn.addEventListener('click', closeSettings);
  settingsResetBtn.addEventListener('click', function () {
    state.style = defaultStyle;
    state.bg = defaultBg;
    state.appearance = 'auto';
    state.language = 'bilingual';
    state.intensity = 'standard';
    state.fontScale = 1;
    state.hotComments = true;
    state.sparks = false;
    state.stageLinesDirty = true;
    savePrefs();
    syncSettingsUI();
    renderStyleGallery();
    syncStage(true);
  });

  settingsDialog.addEventListener('close', function () {
    state.settingsOpen = false;
    settingsBtn.setAttribute('aria-expanded', 'false');
    wakeControls();
  });
  settingsDialog.addEventListener('pointerup', function (e) {
    if (e.target === settingsDialog) closeSettings();
  });

  prefLanguage.addEventListener('change', function () {
    state.language = prefLanguage.value;
    state.stageLinesDirty = true;
    savePrefs();
    syncStage(true);
  });
  prefIntensity.addEventListener('change', function () {
    state.intensity = prefIntensity.value;
    savePrefs();
    syncStage(true);
  });
  prefBg.addEventListener('change', function () {
    state.bg = prefBg.value;
    syncStage(true);
  });
  prefFontScale.addEventListener('change', function () {
    state.fontScale = Number(prefFontScale.value) || 1;
    savePrefs();
    syncStage(true);
  });
  prefAppearance.addEventListener('change', function () {
    state.appearance = prefAppearance.value;
    savePrefs();
    syncStage(true);
  });
  toggleCommentsBtn.addEventListener('click', function () {
    state.hotComments = !state.hotComments;
    toggleCommentsBtn.setAttribute('aria-pressed', String(state.hotComments));
    savePrefs();
    syncStage(true);
  });
  toggleSparksBtn.addEventListener('click', function () {
    state.sparks = !state.sparks;
    toggleSparksBtn.setAttribute('aria-pressed', String(state.sparks));
    savePrefs();
    syncStage(false);
  });
  styleSearchEl.addEventListener('input', function () {
    state.search = styleSearchEl.value;
    renderStyleGallery();
  });

  lyricsBtn.addEventListener('click', function () { setDrawerOpen(!state.drawerOpen); });
  drawerCloseBtn.addEventListener('click', function () { setDrawerOpen(false); });

  timelineEl.addEventListener('pointerdown', function () { state.isScrubbing = true; });
  timelineEl.addEventListener('input', function () {
    state.isScrubbing = true;
    state.currentTimeMs = timelineEl.valueAsNumber || 0;
    updateTimeUI();
    syncStage(false);
  });
  timelineEl.addEventListener('change', function () {
    state.isScrubbing = false;
    seekToMs(timelineEl.valueAsNumber || 0);
  });
  window.addEventListener('pointerup', function () {
    if (state.isScrubbing) state.isScrubbing = false;
  });

  muteBtn.addEventListener('click', function () {
    state.muted = !state.muted;
    updateVolumeUI();
  });
  volumeEl.addEventListener('input', function () {
    state.muted = false;
    state.volume = volumeEl.valueAsNumber;
    updateVolumeUI();
    savePrefs();
  });

  audio.addEventListener('playing', function () {
    state.loadingAudio = false;
    state.playing = true;
    setError('');
    updateTransportUI();
    updateMediaSessionState();
    startStageClockPump();
    syncStage(false);
    wakeControls();
    if (state.stageFailed) renderFallback();
  });
  audio.addEventListener('waiting', function () {
    if (state.playing) {
      state.loadingAudio = true;
      updateTransportUI();
    }
  });
  audio.addEventListener('canplay', function () {
    if (state.loadingAudio) {
      state.loadingAudio = false;
      updateTransportUI();
    }
  });
  audio.addEventListener('pause', function () {
    state.loadingAudio = false;
    state.playing = false;
    updateTransportUI();
    updateMediaSessionState();
    stopStageClockPump();
    syncStage(false);
    wakeControls();
  });
  audio.addEventListener('ended', function () {
    state.loadingAudio = false;
    state.playing = false;
    stopStageClockPump();
    updateTransportUI();
    updateMediaSessionState();
    syncStage(false);
    wakeControls();
  });
  audio.addEventListener('loadedmetadata', function () {
    if (Number.isFinite(audio.duration) && audio.duration > 0) {
      state.durationMs = Math.round(audio.duration * 1000);
      syncStage(true);
    }
    if (state.pendingSeekMs !== null) {
      var target = state.pendingSeekMs;
      state.pendingSeekMs = null;
      audio.currentTime = target / 1000;
    }
    updateTimeUI();
    updateMediaSessionState();
  });
  audio.addEventListener('timeupdate', function () {
    if (!state.isScrubbing && Number.isFinite(audio.currentTime)) {
      state.currentTimeMs = audio.currentTime * 1000;
      updateTimeUI();
      if (!state.playing) syncStage(false);
    }
  });
  audio.addEventListener('error', function () {
    state.loadingAudio = false;
    state.playing = false;
    stopStageClockPump();
    updateTransportUI();
    checkAvailabilityOnError();
  });
})();
