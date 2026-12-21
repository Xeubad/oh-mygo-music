(function () {
  'use strict';

  var share = window.__SHARE__;
  if (!share || !share.id) return;

  var STORAGE_KEY = 'oh-mygo-share:stage:v3:' + share.id;
  var BLANK = 'mod:blank:blank';
  var waveLabels = { aurora: '极光声浪', halo: '星环脉冲', prism: '霓虹镜柱' };
  var hasLyrics = Array.isArray(share.lyrics) && share.lyrics.some(function (l) { return l.text.trim(); });
  var hasTranslation = hasLyrics && share.lyrics.some(function (l) { return l.translation && l.translation.trim(); });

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

  var STYLE_MAP = Object.create(null);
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
  var prefWave = document.getElementById('pref-wave');
  var waveStage = document.getElementById('wave-stage');
  var waveCanvas = document.getElementById('wave-canvas');
  var tuneBtn = document.getElementById('stage-tune');
  var stageNotice = document.getElementById('stage-notice');
  var stageHint = document.getElementById('stage-hint');
  var stageRetry = document.getElementById('stage-retry');
  var styleSection = document.getElementById('style-section');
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
    tuningOpen: false,
    tunings: Object.create(null),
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

  // Only persist overrides. A new snapshot at the same URL should still
  // supply every choice the listener didn't change, including fine tuning.
  var defaults = {
    style: defaultStyle, bg: defaultBg, appearance: 'auto',
    language: share.stageLanguage || 'bilingual', intensity: share.stageIntensity || 'standard',
    fontScale: share.stageFontScale || 1, hotComments: true,
    wave: share.stageDisableNoLyricsWave ? 'off' : share.stageWaveStyle || 'aurora'
  };

  function loadStoredPrefs() {
    Object.assign(state, defaults);
    try {
      var raw = JSON.parse(localStorage.getItem(STORAGE_KEY) || '{}');
      if (!raw || typeof raw !== 'object') return;
      if (STYLE_MAP[raw.style]) state.style = raw.style;
      if (raw.bg && normalizeBgId(raw.bg) === raw.bg) state.bg = raw.bg;
      if (['bilingual', 'original', 'translation'].includes(raw.language)) state.language = raw.language;
      if (['gentle', 'standard', 'lively'].includes(raw.intensity)) state.intensity = raw.intensity;
      if (['auto', 'dark', 'light'].includes(raw.appearance)) state.appearance = raw.appearance;
      if (['aurora', 'halo', 'prism', 'off'].includes(raw.wave)) state.wave = raw.wave;
      if (typeof raw.fontScale === 'number' && raw.fontScale >= 0.5 && raw.fontScale <= 2) state.fontScale = raw.fontScale;
      if (typeof raw.hotComments === 'boolean') state.hotComments = raw.hotComments;
      if (typeof raw.volume === 'number' && raw.volume >= 0 && raw.volume <= 1) state.volume = raw.volume;
      if (raw.tunings && typeof raw.tunings === 'object') Object.assign(state.tunings, raw.tunings);
    } catch (_) { /* Private browsing can disable storage. */ }
  }

  function savePrefs() {
    var overrides = { volume: state.volume, tunings: state.tunings };
    Object.keys(defaults).forEach(function (key) {
      if (state[key] !== defaults[key]) overrides[key] = state[key];
    });
    try { localStorage.setItem(STORAGE_KEY, JSON.stringify(overrides)); }
    catch (_) { stageHint.textContent = '浏览器未能保存设置，本次播放仍然有效。'; }
  }

  function waveActive() {
    return !hasLyrics && state.style !== BLANK && state.wave !== 'off';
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
    if (!waveActive() && state.style.startsWith('mod:')) return false;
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
        theme.wordColors = st.wordColors.filter(function (w) { return w && typeof w.color === 'string'; }).map(function (w) {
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

  var cachedLyrics, cachedLanguage;
  function prepareNormalizedLyrics() {
    if (!hasLyrics) return [];
    if (cachedLyrics && cachedLanguage === state.language) return cachedLyrics;
    cachedLanguage = state.language;
    cachedLyrics = share.lyrics.map(function (line) {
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
    return cachedLyrics;
  }

  function findInterludeComment(lines, posMs) {
    if (!hasLyrics || state.style === BLANK || state.tuningOpen || state.settingsOpen || !state.hotComments || !Array.isArray(share.hotComments) || !share.hotComments.length) {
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
    if (!window.AudioContext && !window.webkitAudioContext) return false;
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
        // Audible output does not depend on the optional spectrum branch.
        mediaSource.connect(audioCtx.destination);
        mediaSource.connect(analyser);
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

  // Mirror ui_stage_wave.go: 24 live bands, cosine interpolation and separate
  // attack/release, peak hold and bass transients. Never synthesize a beat.
  var waveFrame = 0;
  var wave = {
    bands: new Float32Array(24), peaks: new Float32Array(48), pulses: new Float32Array(4),
    phase: 0, last: 0, bassAvg: 0, bass: 0, colors: null
  };

  function waveSample(t) {
    var pos = Math.min(23, Math.max(0, t * 23));
    var i = Math.floor(pos);
    var mix = (1 - Math.cos((pos - i) * Math.PI)) / 2;
    return wave.bands[i] * (1 - mix) + wave.bands[Math.min(23, i + 1)] * mix;
  }

  function stepWave(now, motion) {
    var dt = wave.last ? Math.max(0, Math.min(0.05, (now - wave.last) / 1000)) : 0.016;
    wave.last = now;
    var levels = sampleLevels();
    var bass = 0;
    for (var i = 0; i < 24; i++) {
      var delta = (levels ? levels[i] : 0) - wave.bands[i];
      wave.bands[i] += delta * Math.min(1, dt * (delta > 0 ? 18 : 6));
      if (i < 5) bass += wave.bands[i] / 5;
    }
    wave.bass = bass;
    wave.phase += dt * (1.4 + bass * 2.2) * motion;
    if (bass > wave.bassAvg + 0.12 && bass > 0.28) {
      var free = wave.pulses.indexOf(0);
      if (free >= 0) wave.pulses[free] = 0.001;
    }
    for (var j = 0; j < wave.pulses.length; j++) {
      if (wave.pulses[j] > 0) wave.pulses[j] += dt * 0.75;
      if (wave.pulses[j] >= 1) wave.pulses[j] = 0;
    }
    wave.bassAvg += (bass - wave.bassAvg) * Math.min(1, 3.5 * dt);
    for (var k = 0; k < 48; k++) {
      wave.peaks[k] = Math.max(waveSample(Math.abs(k - 23.5) / 24), wave.peaks[k] - dt * 0.42);
    }
  }

  function waveGlow(ctx, x, y, radius, opacity) {
    var gradient = ctx.createRadialGradient(x, y, 0, x, y, radius);
    gradient.addColorStop(0, toHex(wave.colors.accent));
    gradient.addColorStop(1, 'transparent');
    ctx.globalAlpha = opacity;
    ctx.fillStyle = gradient;
    ctx.fillRect(x - radius, y - radius, 2 * radius, 2 * radius);
  }

  function drawAurora(ctx, w, h, motion) {
    var amp = Math.max(42, Math.min(180, h * 0.24)) * motion;
    var c = wave.colors;
    var layers = [
      [c.cool, 0, 0.35, 0.85, 2.2, 1.15, 16, 2],
      [c.accent, 0.15, 0.6, 1.15, 2.9, 1, 0, 2.6],
      [c.warm, 0.35, 0.85, 1.45, 3.6, 0.85, -14, 2],
      [mixRgb([255, 255, 255], c.cool, 0.35), 0.6, 1, 1.8, 4.4, 0.72, 6, 1.5]
    ];
    layers.forEach(function (layer, index) {
      var [color, start, end, speed, freq, gain, offset, stroke] = layer;
      var cy = h / 2 + offset;
      ctx.beginPath();
      ctx.moveTo(0, cy);
      var px = 0, py = cy;
      for (var i = 1; i <= 64; i++) {
        var u = i / 64;
        var energy = waveSample(start + (end - start) * u);
        var angle = u * Math.PI * 2;
        var a = Math.sin(angle * freq + wave.phase * speed + index * 1.2);
        var b = Math.sin(angle * (freq + 1.3) - wave.phase * speed * 0.7);
        var dy = (0.65 * a + 0.35 * b) * amp * gain * (0.12 + 1.15 * energy) * Math.pow(Math.sin(u * Math.PI), 1.35);
        ctx.quadraticCurveTo(px, py, (px + w * u) / 2, (py + cy + dy) / 2);
        px = w * u;
        py = cy + dy;
      }
      ctx.lineTo(w, cy);
      ctx.strokeStyle = ctx.fillStyle = toHex(color);
      ctx.globalAlpha = 0.14;
      ctx.fill();
      ctx.lineWidth = stroke + 2.4;
      ctx.globalAlpha = 0.22;
      ctx.stroke();
      ctx.lineWidth = stroke;
      ctx.globalAlpha = 0.85;
      ctx.stroke();
    });
    if (wave.bass > 0.05) waveGlow(ctx, w / 2, h / 2, 90 + 180 * wave.bass, 0.28 * wave.bass);
  }

  function drawHalo(ctx, w, h, motion) {
    var size = Math.min(w, h);
    var base = Math.min(220, Math.max(120, size * 0.28)) / 2 + 18;
    var ray = Math.max(36, Math.min(140, size * 0.19)) * motion;
    ctx.translate(w / 2, h / 2);
    waveGlow(ctx, 0, 0, base + 60, 0.34 + 0.32 * wave.bass);
    ctx.strokeStyle = toHex(wave.colors.accent);
    wave.pulses.forEach(function (age) {
      if (!age) return;
      ctx.beginPath();
      ctx.arc(0, 0, base + age * ray * 1.7, 0, 2 * Math.PI);
      ctx.globalAlpha = (1 - age) ** 2 * 0.55;
      ctx.lineWidth = 1.5 + 1.5 * (1 - age);
      ctx.stroke();
    });
    ctx.lineWidth = 2.8;
    for (var i = 0; i < 64; i++) {
      var mirror = 1 - Math.abs(i / 32 - 1);
      var energy = waveSample(mirror);
      var angle = i / 32 * Math.PI - Math.PI / 2 + wave.phase * 0.08;
      var inner = base + 4 * wave.bass * motion, outer = inner + 6 + ray * energy;
      ctx.beginPath();
      ctx.moveTo(Math.cos(angle) * inner, Math.sin(angle) * inner);
      ctx.lineTo(Math.cos(angle) * outer, Math.sin(angle) * outer);
      ctx.strokeStyle = toHex(mixRgb(wave.colors.cool, wave.colors.warm, mirror));
      ctx.globalAlpha = 0.35 + 0.62 * Math.min(1, energy * 1.25);
      ctx.stroke();
    }
  }

  function drawPrism(ctx, w, h, motion) {
    var cy = h * 0.6, width = Math.min(w * 0.78, 920), left = (w - width) / 2;
    var slot = width / 48, bar = Math.max(2.5, slot * 0.62);
    var height = Math.max(60, Math.min(220, h * 0.32)) * motion;
    var top = toHex(mixRgb(wave.colors.warm, [255, 255, 255], 0.25));
    ctx.fillStyle = '#ffffff2e';
    ctx.fillRect(left - 16, cy, width + 32, 1);
    for (var i = 0; i < 48; i++) {
      var d = Math.abs(i - 23.5) / 24;
      var barH = Math.max(3, waveSample(d) * height);
      var x = left + i * slot + (slot - bar) / 2;
      var bottom = toHex(mixRgb(wave.colors.cool, wave.colors.accent, d));
      var main = ctx.createLinearGradient(0, cy, 0, cy - barH);
      main.addColorStop(0, bottom);
      main.addColorStop(1, top);
      ctx.fillStyle = main;
      ctx.beginPath();
      ctx.roundRect(x, cy - barH, bar, barH, bar * 0.45);
      ctx.fill();
      var reflection = ctx.createLinearGradient(0, cy + 3, 0, cy + 3 + barH * 0.34);
      reflection.addColorStop(0, bottom + '4d');
      reflection.addColorStop(1, bottom + '00');
      ctx.fillStyle = reflection;
      ctx.fillRect(x, cy + 3, bar, barH * 0.34);
      ctx.fillStyle = '#ffffffe6';
      ctx.beginPath();
      ctx.arc(x + bar / 2, cy - Math.max(4, wave.peaks[i] * height) - 6, 1.75, 0, Math.PI * 2);
      ctx.fill();
    }
  }

  function waveLive() {
    return state.playing && !state.loadingAudio && !document.hidden && !reducedMotionQuery.matches;
  }

  function paintWave(now) {
    waveFrame = 0;
    if (waveStage.hidden || document.hidden) return;
    var ctx = waveCanvas.getContext('2d');
    if (!ctx) return;
    var motion = state.intensity === 'gentle' ? 0.45 : state.intensity === 'lively' ? 1.25 : 1;
    if (waveLive()) stepWave(now, motion);
    else wave.last = 0;
    var w = wave.width, h = wave.height;
    ctx.save();
    ctx.scale(wave.dpr, wave.dpr);
    ctx.clearRect(0, 0, w, h);
    if (state.wave === 'halo') drawHalo(ctx, w, h, motion);
    else if (state.wave === 'prism') drawPrism(ctx, w, h, motion);
    else drawAurora(ctx, w, h, motion);
    ctx.restore();
    if (waveLive()) waveFrame = requestAnimationFrame(paintWave);
  }

  function showWave(changed) {
    if (waveStage.hidden) {
      stopStage();
      state.stageFailed = false;
      stageFallbackEl.hidden = stageNotice.hidden = true;
      waveStage.hidden = false;
      changed = true;
    }
    if (changed) {
      var theme = buildStageTheme();
      var accent = parseHex(theme.accentColor) || [100, 190, 255];
      wave.colors = { accent: accent, cool: mixRgb(accent, [90, 190, 255], 0.42), warm: mixRgb(accent, [255, 110, 195], 0.36) };
      waveStage.dataset.wave = state.wave;
      waveStage.style.backgroundColor = theme.backgroundColor;
      waveStage.style.color = theme.primaryColor;
      var rect = waveCanvas.getBoundingClientRect();
      wave.width = rect.width;
      wave.height = rect.height;
      wave.dpr = Math.min(2, window.devicePixelRatio || 1);
      waveCanvas.width = Math.round(rect.width * wave.dpr);
      waveCanvas.height = Math.round(rect.height * wave.dpr);
    }
    if (!waveLive() || changed) {
      cancelAnimationFrame(waveFrame);
      waveFrame = 0;
    }
    if (!waveFrame && (changed || waveLive())) paintWave(performance.now());
  }

  // Stage iframe communication
  var reducedMotionQuery = window.matchMedia('(prefers-reduced-motion: reduce)');
  var STAGE_EPOCH = 1;
  var presentationTimer, presentationObserver, stageDeadline, stagePoll, lastMode;
  var stageLoading = false;
  var stageInstance = 0;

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
      subtitle: state.language === 'bilingual',
      settings: state.tuningOpen,
      settingsAccent: theme.accentColor,
      // No private analysis key or model endpoint is exposed on the public page.
      beatMode: share.stageBeatMode || '', modelsReady: false,
      controls: !state.chromeHidden,
      fontScale: state.fontScale,
      loading: false,
      awaitingFirstFrame: !state.stagePresented
    };
    scene.tuning = state.tunings[state.style] || (state.style === defaultStyle ? share.stageTuning : undefined);
    scene.bgTuning = state.tunings['bg:' + state.bg] || (state.bg === defaultBg ? share.stageBgTuning : undefined);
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
      playing: state.playing && !state.loadingAudio && !document.hidden
    };
    if (levels) clock.levels = levels;
    return clock;
  }

  function syncStage(sceneChanged) {
    if (waveActive()) {
      showWave(sceneChanged);
      return;
    }
    if (!waveStage.hidden) {
      waveStage.hidden = true;
      cancelAnimationFrame(waveFrame);
      waveFrame = 0;
    }
    var theme = buildStageTheme();
    foliaStageEl.style.backgroundColor = theme.backgroundColor;
    placeholderEl.style.color = theme.primaryColor;
    updateHotCommentOverlay(theme);
    if (state.stageFailed) {
      renderFallback();
      return;
    }
    if (!state.stageReady) {
      if (!stageLoading) initStageIframe();
      return;
    }
    try {
      var win = stageIframe.contentWindow;
      var doc = stageIframe.contentDocument;
      if (!doc || doc.documentElement.dataset.stageError || !win || !win.ohStage) return activateFallback();
      if (sceneChanged && lastMode !== state.style) {
        lastMode = state.style;
        state.stagePresented = false;
        state.stageLinesDirty = true;
        watchPresentation(doc);
      }
      var scene = sceneChanged ? buildStageScene(state.stageLinesDirty) : null;
      if (win.ohStage.update(scene, buildClock()) === false) return activateFallback();
      if (sceneChanged) state.stageLinesDirty = false;
    } catch (_) { activateFallback(); }
  }

  // Folia can acknowledge a scene before React finishes its deferred switch.
  // Never replace the loading screen with a timer pretending a frame arrived.
  function clearPresentationWatch() {
    clearTimeout(presentationTimer);
    if (presentationObserver) presentationObserver.disconnect();
    presentationObserver = null;
  }

  function watchPresentation(doc) {
    clearPresentationWatch();
    if (document.hidden) return;
    var stage = doc.getElementById('stage');
    if (stage) {
      presentationObserver = new MutationObserver(confirmPresentation);
      presentationObserver.observe(stage, { childList: true, subtree: true });
    }
    presentationTimer = setTimeout(function () {
      if (!document.hidden && !confirmPresentation()) activateFallback();
    }, 12000);
  }

  function confirmPresentation() {
    if (document.hidden || !state.stageReady || waveActive()) return false;
    var doc = stageIframe.contentDocument;
    var active = doc && doc.querySelector('[data-visualizer-style="' + state.style + '"]:not([inert])');
    if (!active) return false;
    clearPresentationWatch();
    state.stagePresented = true;
    placeholderEl.classList.add('hidden');
    syncSettingsUI();
    return true;
  }

  function updateHotCommentOverlay(theme) {
    var lines = prepareNormalizedLyrics();
    var comment = state.stagePresented && !state.stageFailed ? findInterludeComment(lines, state.currentTimeMs) : null;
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
        if (value === state.style) confirmPresentation();
        break;
      case 'tuning':
        if (value && (value.target === state.style || value.target === 'bg:' + state.bg) &&
            value.value && typeof value.value === 'object') {
          state.tunings[value.target] = value.value;
          savePrefs();
          if (value.target === 'nebbia') prepareTuningTabs();
        }
        break;
      case 'settings-close':
        closeTuning();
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
        if (state.tuningOpen) closeTuning();
        else if (document.fullscreenElement) toggleFullscreen();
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
        if (url === '../action/share' && init && init.method === 'POST') {
          try {
            var body = init && typeof init.body === 'string' ? JSON.parse(init.body) : {};
            if (doc === stageIframe.contentDocument && !state.stageFailed && !waveActive()) handleStageAction(body.action, body.value);
          } catch (_) {}
          return Promise.resolve(new Response(null, { status: 204 }));
        }
        return origFetch(input, init);
      };
    }
    if (doc && !doc.__shareEventsAttached) {
      doc.__shareEventsAttached = true;
      // Folia's uploads live in an origin-wide IndexedDB, unlike scene.tuning.
      // Do not let files picked on one song become assets for other shares.
      if (doc.head) {
        var css = doc.createElement('style');
        css.textContent = '.options .st-row:has(input[type=file]), .options [data-settings-anchor="vis-tempera-image"] {display:none!important}';
        doc.head.appendChild(css);
      }
      ['pointermove', 'pointerdown', 'pointerup'].forEach(function (ev) {
        doc.addEventListener(ev, function () { wakeControls(); }, { passive: true, capture: true });
      });
      // Folia already owns Space, Escape and F11 on its window.
      doc.addEventListener('keydown', function (e) {
        if (e.code === 'Space' || e.key === 'Escape' || e.key === 'F11') return;
        if (!state.tuningOpen) onGlobalKeyDown(e);
      });
    }
  }

  function stopStage() {
    clearTimeout(stageDeadline);
    clearTimeout(stagePoll);
    clearPresentationWatch();
    try { if (state.stageReady) stageIframe.contentWindow.ohStage.hide(); } catch (_) {}
    stageLoading = state.stageReady = state.stagePresented = state.tuningOpen = false;
    lastMode = '';
    foliaStageEl.hidden = true;
  }

  function initStageIframe() {
    stageLoading = true;
    state.stageFailed = false;
    stageNotice.hidden = stageFallbackEl.hidden = true;
    foliaStageEl.hidden = false;
    placeholderEl.classList.remove('hidden');
    // A new query, rather than the same hash, requests a fresh document.
    var src = stageIframe.dataset.src;
    stageInstance++;
    stageIframe.src = stageInstance === 1 ? src : src.replace('#share', '?instance=' + stageInstance + '#share');
    stageDeadline = setTimeout(activateFallback, 45000);
    syncSettingsUI();
  }

  function waitForStage() {
    if (!stageLoading || waveActive()) return;
    try {
      var win = stageIframe.contentWindow;
      var doc = stageIframe.contentDocument;
      if (!doc || doc.documentElement.dataset.stageError) return activateFallback();
      if (doc.URL && doc.URL !== 'about:blank' && !doc.getElementById('stage')) return activateFallback();
      if (!win || !win.ohStage) {
        clearTimeout(stagePoll);
        stagePoll = setTimeout(waitForStage, 100);
        return;
      }
      clearTimeout(stageDeadline);
      stageLoading = false;
      patchIframeWindow(win, doc);
      state.stageReady = true;
      state.stageLinesDirty = true;
      syncStage(true);
      syncSettingsUI();
    } catch (_) { activateFallback(); }
  }

  // Canvas2D is a simplified lyrics view, not a second implementation of Folia.
  var fallbackCtx = null;
  function activateFallback() {
    if (state.stageFailed || waveActive()) return;
    state.stageFailed = true;
    stopStage();
    stageNotice.hidden = stageFallbackEl.hidden = false;
    fallbackCtx = fallbackCanvas.getContext('2d');
    syncSettingsUI();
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

    if (state.style === BLANK) { fallbackSrEl.textContent = ''; return; }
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
        wrapFillText(ctx, cur.translation, w / 2, h * 0.57, w * 0.84, 24);
      }
      if (next) {
        ctx.fillStyle = theme.secondaryColor;
        ctx.globalAlpha = 0.52;
        ctx.font = '400 14px sans-serif';
        ctx.fillText(next.text, w / 2, h * 0.64, w * 0.84);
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
    if (!document.hidden) drawFallbackFrame();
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
    // SVGElement.hidden is an expando, not the HTML attribute used by [hidden].
    shell.classList.toggle('playing', state.playing && !state.loadingAudio);
    var canPause = !audio.paused && !audio.ended;
    var starting = state.loadingAudio && !canPause;
    playIconEl.toggleAttribute('hidden', starting || canPause);
    pauseIconEl.toggleAttribute('hidden', !canPause);
    loadingIconEl.toggleAttribute('hidden', !starting);
    playBtn.disabled = starting || state.unavailable;
    playBtn.setAttribute('aria-busy', String(state.loadingAudio));
    var label = canPause ? '暂停' : starting ? '加载中' : '播放';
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
    volIconOn.toggleAttribute('hidden', eff <= 0);
    volIconOff.toggleAttribute('hidden', eff > 0);
    muteBtn.setAttribute('aria-label', eff <= 0 ? '取消静音' : '静音');
  }

  async function togglePlay() {
    if (state.unavailable) return;
    wakeControls();
    if (!audio.paused && !audio.ended) {
      audio.pause();
      return;
    }
    if (state.loadingAudio) return;
    setError('');
    state.loadingAudio = true;
    updateTransportUI();
    try {
      if (!audio.getAttribute('src')) {
        audio.src = audioPath;
      }
      void prepareAnalyser();
      await audio.play();
    } catch (err) {
      state.loadingAudio = false;
      updateTransportUI();
      if (err && err.name === 'AbortError') return;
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
        savePrefs();
        syncStage(true);
        syncSettingsUI();
        renderStyleGallery();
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

  // These entries explicitly disable the host background in the pinned
  // registry or in their mod's hostLayers. Nebbia enables it via "behind".
  function hasBackdrop() {
    if (state.style === 'nebbia') {
      var tuning = state.tunings.nebbia || (defaultStyle === 'nebbia' && share.stageTuning);
      return tuning && tuning.behind === 'backdrop';
    }
    return !['still', 'metaphor', 'machi', 'mod:lizi-559-highway:stage', 'mod:lizi-563-arcade:stage',
      'mod:lizi-imessage-504:delivered', 'mod:room:room', 'mod:wave-light:wave-light'].includes(state.style);
  }

  // Folium mod settings persist origin-wide, not through the scene bridge.
  // Only expose tabs whose changes are isolated by link via tuning actions.
  function hasStyleTuning() {
    return state.style !== 'still' && !state.style.startsWith('mod:');
  }

  function prepareTuningTabs() {
    var doc = stageIframe.contentDocument;
    if (!state.tuningOpen || !doc) return;
    var nav = doc.querySelector('.options nav');
    if (!nav) return;
    var style = nav.children[0], background = nav.children[1];
    style.hidden = !hasStyleTuning();
    background.hidden = !hasBackdrop();
    if (style.hidden && style.getAttribute('aria-pressed') === 'true') background.click();
    else if (background.hidden && background.getAttribute('aria-pressed') === 'true') style.click();
  }

  function syncSettingsUI() {
    var wave = waveActive();
    var blank = state.style === BLANK;
    var simple = state.stageFailed && !wave;
    var ready = !wave && state.stageReady;
    currentStyleEl.textContent = wave ? waveLabels[state.wave] : simple ? '简化模式' :
      state.stagePresented ? STYLE_MAP[state.style].label : '正在加载…';
    stageHint.textContent = simple ? '简化模式 · 完整舞台加载失败，可关闭设置后重试。' :
      !ready && !wave ? '正在加载桌面舞台，可先播放音乐。' :
      '调整只保存在此浏览器，仅对当前分享生效。';
    prefWave.closest('label').hidden = hasLyrics || blank;
    prefWave.value = state.wave;
    prefLanguage.closest('label').hidden = blank || !hasTranslation;
    prefLanguage.value = state.language;
    prefIntensity.closest('label').hidden = simple || reducedMotionQuery.matches;
    prefIntensity.value = state.intensity;
    prefBg.closest('label').hidden = !ready || !hasBackdrop();
    prefBg.value = state.bg;
    prefFontScale.closest('label').hidden = blank || !hasLyrics;
    prefFontScale.value = String(state.fontScale);
    prefAppearance.closest('label').hidden = state.style.startsWith('mod:') && !wave;
    prefAppearance.value = state.appearance;
    toggleCommentsBtn.hidden = blank || !hasLyrics || !Array.isArray(share.hotComments) || !share.hotComments.length;
    toggleCommentsBtn.setAttribute('aria-pressed', String(state.hotComments));
    styleSection.hidden = styleGalleryEl.hidden = !ready;
    tuneBtn.hidden = !ready || (!hasStyleTuning() && !hasBackdrop());
    tuneBtn.textContent = !hasStyleTuning() ? '背景细调 ›' : hasBackdrop() ? '样式与背景细调 ›' : '样式细调 ›';
  }

  function closeTuning() {
    state.tuningOpen = false;
    syncStage(true);
    settingsBtn.focus();
  }

  function openSettings() {
    state.tuningOpen = false;
    state.settingsOpen = true;
    syncStage(true);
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
    if (e.isComposing || e.defaultPrevented || (e.repeat && e.code === 'Space')) return;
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
  if (![0.84, 1, 1.18].includes(defaults.fontScale)) {
    prefFontScale.appendChild(new Option(Math.round(defaults.fontScale * 100) + '%', String(defaults.fontScale)));
  }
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
  stageIframe.addEventListener('load', waitForStage);
  stageIframe.addEventListener('error', activateFallback);
  stageRetry.addEventListener('click', initStageIframe);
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
  reducedMotionQuery.addEventListener('change', function () { syncSettingsUI(); syncStage(true); });
  document.addEventListener('visibilitychange', function () {
    if (document.hidden) {
      stopStageClockPump();
      clearPresentationWatch();
    } else {
      if (state.playing && !state.loadingAudio) startStageClockPump();
      if (state.stageReady && !state.stagePresented && !confirmPresentation()) {
        watchPresentation(stageIframe.contentDocument);
      }
    }
    if (!state.isScrubbing) state.currentTimeMs = audio.currentTime * 1000;
    syncStage(true);
  });
  window.addEventListener('resize', function () {
    if (waveActive() || state.stageFailed) syncStage(true);
  });

  playBtn.addEventListener('click', togglePlay);
  fullscreenBtn.addEventListener('click', toggleFullscreen);
  settingsBtn.addEventListener('click', openSettings);
  settingsDoneBtn.addEventListener('click', closeSettings);
  settingsResetBtn.addEventListener('click', function () {
    Object.assign(state, defaults);
    state.tunings = Object.create(null);
    state.stageLinesDirty = true;
    state.group = 'all';
    styleSearchEl.value = state.search = '';
    savePrefs();
    renderGroupTabs();
    renderStyleGallery();
    syncStage(true);
    syncSettingsUI();
  });
  tuneBtn.addEventListener('click', function () {
    state.tuningOpen = true;
    closeSettings();
    syncStage(true);
    requestAnimationFrame(prepareTuningTabs);
    stageIframe.focus();
  });
  prefWave.addEventListener('change', function () {
    state.wave = prefWave.value;
    savePrefs();
    syncStage(true);
    syncSettingsUI();
  });

  settingsDialog.addEventListener('close', function () {
    state.settingsOpen = false;
    settingsBtn.setAttribute('aria-expanded', 'false');
    syncStage(true);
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
    savePrefs();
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

  audio.addEventListener('play', updateTransportUI);
  audio.addEventListener('playing', function () {
    if (audio.paused) return;
    state.loadingAudio = false;
    state.playing = true;
    setError('');
    updateTransportUI();
    updateMediaSessionState();
    startStageClockPump();
    syncStage(false);
    wakeControls();
  });
  audio.addEventListener('waiting', function () {
    if (state.playing) {
      state.loadingAudio = true;
      stopStageClockPump();
      updateTransportUI();
      syncStage(false);
    }
  });
  audio.addEventListener('canplay', function () {
    if (state.loadingAudio) {
      state.loadingAudio = false;
      updateTransportUI();
    }
  });
  audio.addEventListener('pause', function () {
    if (!audio.paused) return;
    if (!state.isScrubbing) state.currentTimeMs = audio.currentTime * 1000;
    updateTimeUI();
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
    syncStage(false);
    updateTransportUI();
    checkAvailabilityOnError();
  });
})();
