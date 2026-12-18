(function () {
  'use strict';

  var SHOWCASE_STYLES = [
    {
      id: 'monet',
      label: '莫奈 · Monet',
      lyric: '光影落在琴键与水面之间',
      trans: 'Light drifts across the keys and water',
      preview: '/_stage-previews/monet.jpg'
    },
    {
      id: 'hanabi',
      label: '花火 · Hanabi',
      lyric: '每一拍鼓点都点亮夜空',
      trans: 'Every beat sparks across the night sky',
      preview: '/_stage-previews/hanabi.jpg'
    },
    {
      id: 'mod:vinyl-disc:disc',
      label: '黑胶唱片 · Vinyl',
      lyric: '唱针落下时，时间慢了下来',
      trans: 'When the needle drops, time slows down',
      preview: '/_stage-previews/mod-vinyl-disc-disc.jpg'
    },
    {
      id: 'fume',
      label: '浮名 · Fume',
      lyric: '字句像纸页上的墨迹缓缓游移',
      trans: 'Words drift softly across textured paper',
      preview: '/_stage-previews/fume.jpg'
    },
    {
      id: 'mod:lizi-552-rainpavilion:stage',
      label: '烟雨江南 · Rain',
      lyric: '细雨打湿檐角，旋律在雾里回响',
      trans: 'Rain echoes softly beneath misty eaves',
      preview: '/_stage-previews/mod-lizi-552-rainpavilion-stage.jpg'
    },
    {
      id: 'mod:cinerama:cinerama-screen',
      label: '巨幕 · Cinerama',
      lyric: '银幕亮起，整首歌变成一场电影',
      trans: 'The screen lights up into a quiet film',
      preview: '/_stage-previews/mod-cinerama-cinerama-screen.jpg'
    },
    {
      id: 'cadenza',
      label: '心象 · Mindscape',
      lyric: '星光与余温围成流动的云群',
      trans: 'A quiet constellation of floating lyrics',
      preview: '/_stage-previews/cadenza.jpg'
    },
    {
      id: 'classic',
      label: '流光 · Flow',
      lyric: '经典流光，最安静也最耐看',
      trans: 'Luminous words flowing at their own pace',
      preview: '/_stage-previews/classic.jpg'
    }
  ];

  var screenImg = document.getElementById('showcase-img');
  var styleTag = document.getElementById('showcase-style-tag');
  var lyricEl = document.getElementById('showcase-lyric');
  var transEl = document.getElementById('showcase-trans');
  var stripEl = document.getElementById('style-strip');
  var spinBtn = document.getElementById('spin-toggle');
  var discEl = document.getElementById('mini-vinyl');
  var jumpForm = document.getElementById('jump-form');
  var jumpInput = document.getElementById('jump-input');
  var jumpHint = document.getElementById('jump-hint');
  var originCode = document.getElementById('origin-code');
  var copyOriginBtn = document.getElementById('copy-origin');

  var activeIdx = 0;
  var playing = true;
  var autoTimer = null;

  function renderShowcase(idx) {
    activeIdx = idx;
    var item = SHOWCASE_STYLES[idx];
    if (screenImg) screenImg.src = item.preview;
    if (styleTag) styleTag.textContent = item.label;
    if (lyricEl) lyricEl.textContent = item.lyric;
    if (transEl) transEl.textContent = item.trans;
    if (stripEl) {
      var chips = stripEl.querySelectorAll('.style-chip');
      chips.forEach(function (chip, i) {
        chip.classList.toggle('active', i === idx);
        chip.setAttribute('aria-pressed', String(i === idx));
      });
    }
  }

  function startAutoCycle() {
    stopAutoCycle();
    if (!playing) return;
    autoTimer = setInterval(function () {
      renderShowcase((activeIdx + 1) % SHOWCASE_STYLES.length);
    }, 4500);
  }

  function stopAutoCycle() {
    if (autoTimer) {
      clearInterval(autoTimer);
      autoTimer = null;
    }
  }

  if (stripEl) {
    SHOWCASE_STYLES.forEach(function (item, idx) {
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'style-chip' + (idx === 0 ? ' active' : '');
      btn.setAttribute('aria-pressed', String(idx === 0));

      var img = document.createElement('img');
      img.src = item.preview;
      img.alt = '';
      img.loading = 'lazy';

      var span = document.createElement('span');
      span.textContent = item.label.split(' · ')[0];

      btn.appendChild(img);
      btn.appendChild(span);
      btn.addEventListener('click', function () {
        renderShowcase(idx);
        startAutoCycle();
      });
      stripEl.appendChild(btn);
    });
    renderShowcase(0);
    startAutoCycle();
  }

  if (spinBtn && discEl) {
    spinBtn.addEventListener('click', function () {
      playing = !playing;
      discEl.classList.toggle('paused', !playing);
      spinBtn.textContent = playing ? '暂停轮播' : '继续轮播';
      if (playing) startAutoCycle();
      else stopAutoCycle();
    });
  }

  function extractShareID(raw) {
    var val = String(raw || '').trim();
    if (!val) return '';
    if (val.indexOf('http://') === 0 || val.indexOf('https://') === 0) {
      try {
        var u = new URL(val);
        val = u.pathname;
      } catch (_) {
        return '';
      }
    }
    var match = val.match(/(?:^|\/)s\/([A-Za-z0-9_-]{16,64})(?:\/|$)/);
    if (match) return match[1];
    if (/^[A-Za-z0-9_-]{16,64}$/.test(val)) return val;
    return '';
  }

  if (jumpForm && jumpInput && jumpHint) {
    jumpForm.addEventListener('submit', function (e) {
      e.preventDefault();
      var id = extractShareID(jumpInput.value);
      if (!id) {
        jumpHint.textContent = '请输入有效的分享链接（如 .../s/xxxx）或 16~64 位分享 ID。';
        jumpHint.classList.add('error');
        jumpInput.focus();
        return;
      }
      jumpHint.textContent = '正在前往试听舞台…';
      jumpHint.classList.remove('error');
      window.location.assign('/s/' + encodeURIComponent(id));
    });
  }

  if (originCode) {
    originCode.textContent = window.location.origin;
  }

  if (copyOriginBtn) {
    copyOriginBtn.addEventListener('click', function () {
      var text = window.location.origin;
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(function () {
          copyOriginBtn.textContent = '已复制地址';
          setTimeout(function () { copyOriginBtn.textContent = '复制服务地址'; }, 1800);
        }).catch(function () {});
      }
    });
  }
})();
