package server

import (
	_ "embed"
	"html/template"
)

//go:embed web/share.css
var sharePageCSS string

//go:embed web/share.js
var sharePageJS string

//go:embed web/home.css
var homePageCSS string

//go:embed web/home.js
var homePageJS string

type homePage struct {
	Nonce        string
	PublicOrigin string
	TTLLabel     string
	Style        template.CSS
	Script       template.JS
}

type sharePage struct {
	PublicShare
	Nonce     string
	HasCover  bool
	PageURL   string
	ShareJSON PublicShare
	Style     template.CSS
	Script    template.JS
}

var sharePageTemplate = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="robots" content="noindex,nofollow">
<meta name="description" content="{{.Title}}{{if .Artists}} - {{.Artists}}{{end}}">
<link rel="icon" href="data:image/svg+xml,%3csvg%20xmlns='http://www.w3.org/2000/svg'%20width='128'%20height='128'%20viewBox='0%200%20128%20128'%3e%3ccircle%20cx='64'%20cy='64'%20r='56'%20fill='none'%20stroke='%23fff'%20stroke-width='8'/%3e%3ccircle%20cx='64'%20cy='64'%20r='16'%20fill='%23fff'/%3e%3ccircle%20cx='64'%20cy='64'%20r='4'%20fill='%23000'/%3e%3c/svg%3e">
<meta property="og:type" content="website">
<meta property="og:site_name" content="Oh MyGo Share">
<meta property="og:title" content="{{.Title}}{{if .Artists}} - {{.Artists}}{{end}}">
<meta property="og:description" content="来自 MyGo Music by XEU 的聆听分享">
<meta property="og:url" content="{{.PageURL}}">
<meta name="twitter:card" content="summary">
<meta name="twitter:title" content="{{.Title}}{{if .Artists}} - {{.Artists}}{{end}}">
<meta name="twitter:description" content="来自 MyGo Music by XEU 的聆听分享">
{{if .HasCover}}<meta property="og:image" content="{{.PageURL}}/cover">
<meta name="twitter:image" content="{{.PageURL}}/cover">{{end}}
<title>{{.Title}}{{if .Artists}} · {{.Artists}}{{end}} · 试听</title>
<style nonce="{{.Nonce}}">{{.Style}}</style>
</head>
<body>
<div class="player-shell stage-mode" id="player-shell" data-theme="{{.Template}}">
  <div class="ambient" id="ambient"></div>

  <header class="stage-toolbar">
    <button type="button" class="toolbar-btn trigger" id="settings-btn" aria-label="舞台设置" aria-haspopup="dialog" aria-expanded="false">
      <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" aria-hidden="true">
        <path d="M3 7h6m5 0h7M3 17h10m5 0h3"></path>
        <circle cx="11.5" cy="7" r="2.5"></circle>
        <circle cx="15.5" cy="17" r="2.5"></circle>
      </svg>
      舞台设置
      <span class="current" id="current-style-label">流光</span>
    </button>

    <button type="button" class="toolbar-btn" id="lyrics-btn" aria-label="歌词与热评" aria-controls="lyrics-drawer" aria-expanded="false">
      <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" aria-hidden="true">
        <path d="M4 6h16M4 12h10M4 18h13"></path>
      </svg>
      歌词
    </button>

    <div class="stage-source">
      <span class="mode-badge">{{if eq .Mode "clip"}}歌词片段{{else}}整首分享{{end}}</span>
      <span class="expiry-hint" id="expiry-hint"></span>
    </div>

    <button type="button" class="fullscreen-button" id="fullscreen-btn" aria-label="全屏" title="全屏">
      <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path id="fullscreen-icon-path" d="M9 3H3v6m12-6h6v6M3 15v6h6m6 0h6v-6"></path>
      </svg>
    </button>
  </header>

  <main class="rhythm-stage" aria-label="律动">
    <div class="folia-stage" id="folia-stage">
      <div class="stage-placeholder" id="stage-placeholder" aria-hidden="true">
        {{if .HasCover}}<img src="/s/{{.ID}}/cover" alt="">{{end}}
        <div class="placeholder-copy">
          <strong>{{.Title}}</strong>
          {{if .Artists}}<span>{{.Artists}}</span>{{end}}
        </div>
      </div>
      <iframe
        class="stage-iframe"
        id="stage-iframe"
        data-src="/_stage/mygo/index.html#share"
        title="桌面律动舞台"
        sandbox="allow-scripts allow-same-origin"
        referrerpolicy="no-referrer"
        aria-label="律动歌词"
      ></iframe>
      <figure class="hot-comment" id="hot-comment" aria-label="间奏热评" hidden>
        <small>热门评论</small>
        <blockquote id="hot-comment-text"></blockquote>
        <figcaption id="hot-comment-meta"></figcaption>
      </figure>
    </div>

    <div class="stage-fallback" id="stage-fallback" hidden>
      <div class="stage-canvas-wrap" role="img" aria-label="律动歌词">
        <canvas id="fallback-canvas" aria-hidden="true"></canvas>
      </div>
      <div class="sr-only" id="fallback-sr" aria-live="polite"></div>
    </div>
    <div class="wave-stage" id="wave-stage" hidden>
      <canvas id="wave-canvas" aria-hidden="true"></canvas>
      {{if .HasCover}}<img src="/s/{{.ID}}/cover" alt="">{{end}}
      <div class="wave-caption"><strong>{{.Title}}</strong><span>{{.Artists}}</span></div>
    </div>
    <div class="fallback-note" id="stage-notice" role="status" hidden>
      <span>舞台加载失败，已切换到简化模式</span>
      <button type="button" id="stage-retry">重试</button>
    </div>
  </main>

  <section class="identity" aria-label="正在播放">
    <div class="cover-frame">
      {{if .HasCover}}
      <img src="/s/{{.ID}}/cover" alt="{{.Title}} 的封面">
      {{else}}
      <div class="cover-placeholder" aria-label="暂无封面">
        <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true">
          <ellipse cx="7" cy="17" rx="3" ry="2.5"></ellipse>
          <ellipse cx="18" cy="15" rx="3" ry="2.5"></ellipse>
          <path d="M10 17V5l11-2v12M10 8l11-2" stroke-linejoin="round"></path>
        </svg>
      </div>
      {{end}}
    </div>

    <div class="song-info">
      <h1 title="{{.Title}}">{{.Title}}</h1>
      <p class="artists" title="{{.Artists}}">{{if .Artists}}{{.Artists}}{{else}}未知艺术家{{end}}</p>
    </div>

    <div class="controls">
      <div class="timeline">
        <input id="timeline" aria-label="播放进度" type="range" min="0" max="{{.DurationMs}}" step="10" value="0">
        <div class="time-row">
          <span id="time-current">0:00</span>
          <span id="time-remaining">-0:00</span>
        </div>
      </div>

      <div class="transport">
        <button class="play-button" id="play-btn" type="button" aria-label="播放" aria-busy="false">
          <svg id="play-icon" viewBox="0 0 24 24" width="32" height="32" fill="currentColor" aria-hidden="true">
            <path d="M6.5 3.8c0-.8.9-1.3 1.6-.9l13 8.2a1 1 0 0 1 0 1.8l-13 8.2c-.7.4-1.6-.1-1.6-.9V3.8Z"></path>
          </svg>
          <svg id="pause-icon" viewBox="0 0 24 24" width="32" height="32" fill="currentColor" aria-hidden="true" hidden>
            <rect x="5" y="3" width="5" height="18" rx="1.5"></rect>
            <rect x="14" y="3" width="5" height="18" rx="1.5"></rect>
          </svg>
          <svg id="loading-icon" class="spin" viewBox="0 0 24 24" width="28" height="28" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true" hidden>
            <circle cx="12" cy="12" r="9" stroke-opacity="0.25"></circle>
            <path d="M21 12a9 9 0 0 0-9-9" stroke-linecap="round"></path>
          </svg>
          <span class="sr-only" id="play-sr">播放</span>
        </button>
      </div>

      <div class="volume-control">
        <button type="button" class="mute-btn" id="mute-btn" aria-label="静音">
          <svg id="vol-icon-on" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true">
            <path d="M11 5 6 9H3v6h3l5 4V5Z" stroke-linejoin="round"></path>
            <path d="M15 8a6 6 0 0 1 0 8m3-11a10 10 0 0 1 0 14" stroke-linecap="round"></path>
          </svg>
          <svg id="vol-icon-off" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true" hidden>
            <path d="M11 5 6 9H3v6h3l5 4V5Z" stroke-linejoin="round"></path>
            <path d="m16 9 5 6m0-6-5 6" stroke-linecap="round"></path>
          </svg>
        </button>
        <input id="volume" aria-label="音量" type="range" min="0" max="1" step="0.01" value="0.85">
      </div>

      <p class="error-msg" id="error-msg" role="alert" hidden></p>
    </div>
  </section>

  <audio id="audio" preload="metadata" src="/s/{{.ID}}/audio"></audio>
</div>

<dialog class="settings-dialog" id="settings-dialog" aria-label="舞台设置" closedby="any">
  <div class="panel">
    <div class="panel-head">
      <h2>舞台设置</h2>
      <div class="head-actions">
        <button type="button" class="head-btn muted" id="settings-reset">恢复分享者设置</button>
        <button type="button" class="head-btn done" id="settings-done">完成</button>
      </div>
    </div>
    <div class="panel-body">
      <p class="stage-hint" id="stage-hint" role="status"></p>
      <div class="preferences">
        <label>
          无歌词声波
          <select id="pref-wave" aria-label="无歌词声波">
            <option value="aurora">极光声浪</option>
            <option value="halo">星环脉冲</option>
            <option value="prism">霓虹镜柱</option>
            <option value="off">关闭</option>
          </select>
        </label>
        <label>
          歌词语言
          <select id="pref-language" aria-label="歌词语言">
            <option value="bilingual">双语</option>
            <option value="original">原文</option>
            <option value="translation">译文</option>
          </select>
        </label>
        <label>
          动效强度
          <select id="pref-intensity" aria-label="动效强度">
            <option value="gentle">舒缓</option>
            <option value="standard">标准</option>
            <option value="lively">活跃</option>
          </select>
        </label>
        <label>
          舞台背景
          <select id="pref-bg" aria-label="舞台背景">
            <option value="latent">隐现 · Latent</option>
            <option value="common">通用 · Common</option>
            <option value="monet">莫奈 · Monet</option>
            <option value="nomand">漫游 · Nomand</option>
            <option value="sora">空 · Sora</option>
          </select>
        </label>
        <label>
          字号大小
          <select id="pref-font-scale" aria-label="字号大小">
            <option value="0.84">小</option>
            <option value="1">标准</option>
            <option value="1.18">大</option>
          </select>
        </label>
        <label>
          明暗外观
          <select id="pref-appearance" aria-label="明暗外观">
            <option value="auto">跟随分享</option>
            <option value="dark">深色</option>
            <option value="light">浅色</option>
          </select>
        </label>
      </div>

      <div class="switches">
        <button type="button" class="toggle" id="toggle-comments" aria-pressed="true" hidden>
          间奏热评
          <span class="toggle-track" aria-hidden="true"></span>
        </button>
        <button type="button" class="head-btn tune-btn" id="stage-tune" hidden>样式与背景细调 ›</button>
      </div>

      <fieldset class="gallery-section" id="style-section">
        <div class="gallery-header">
          <legend>歌词样式</legend>
          <input type="search" class="style-search" id="style-search" placeholder="搜索样式…" aria-label="搜索歌词样式">
        </div>
        <div class="group-tabs" id="group-tabs" role="tablist" aria-label="样式分类"></div>
        <div class="gallery" id="style-gallery"></div>
      </fieldset>
    </div>
  </div>
</dialog>

<aside class="lyrics-drawer" id="lyrics-drawer" aria-label="歌词与热评" hidden>
  <div class="drawer-head">
    <h2>歌词与热评</h2>
    <button type="button" class="head-btn done" id="drawer-close">关闭</button>
  </div>
  <div class="drawer-body" id="drawer-body">
    <ol class="drawer-lyrics" id="drawer-lyrics"></ol>
    <section class="drawer-comments" id="drawer-comments" hidden>
      <h3>热门评论</h3>
      <ul></ul>
    </section>
  </div>
</aside>

<script nonce="{{.Nonce}}">window.__SHARE__={{.ShareJSON}};</script>
<script nonce="{{.Nonce}}">{{.Script}}</script>
</body>
</html>
`))

type unavailablePage struct {
	Nonce   string
	Title   string
	Heading string
	Message string
}

var shareUnavailableTemplate = template.Must(template.New("unavailable").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex,nofollow">
<title>{{.Title}} · Oh MyGo Share</title>
<style nonce="{{.Nonce}}">
:root{color-scheme:dark}
*{box-sizing:border-box}
html,body{margin:0;min-height:100%}
body{
  display:flex;align-items:center;justify-content:center;padding:32px;
  background:radial-gradient(900px 540px at 20% 0%,#1f2638 0%,#101116 60%,#0a0b0e 100%);
  color:#f4f3f0;
  font-family:"PingFang SC","Hiragino Sans GB","Microsoft YaHei UI",system-ui,-apple-system,sans-serif;
}
main{max-width:34rem;width:100%}
.eyebrow{margin:0;color:#e98ab8;font-size:12px;letter-spacing:.14em;text-transform:uppercase;font-weight:600}
h1{margin:10px 0 12px;font-size:clamp(30px,5.6vw,54px);line-height:1.15;letter-spacing:-.03em}
p{margin:0;color:#b5b3bd;font-size:15px;line-height:1.65}
.home-link{display:inline-flex;align-items:center;gap:6px;margin-top:24px;padding:9px 16px;border-radius:10px;border:1px solid rgba(255,255,255,.14);color:#f4f3f0;text-decoration:none;font-size:13px;background:rgba(255,255,255,.04)}
.home-link:hover{background:rgba(255,255,255,.1)}
</style>
</head>
<body>
<main>
  <p class="eyebrow">Oh MyGo Share</p>
  <h1>{{.Heading}}</h1>
  <p>{{.Message}}</p>
  <a class="home-link" href="/">返回首页</a>
</main>
</body>
</html>
`))

var homePageTemplate = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="robots" content="noindex,nofollow">
<meta name="description" content="MyGo Music by XEU 自建音乐分享节点：桌面同款律动舞台，打开链接即可试听。">
<link rel="icon" href="data:image/svg+xml,%3csvg%20xmlns='http://www.w3.org/2000/svg'%20width='128'%20height='128'%20viewBox='0%200%20128%20128'%3e%3ccircle%20cx='64'%20cy='64'%20r='56'%20fill='none'%20stroke='%23fff'%20stroke-width='8'/%3e%3ccircle%20cx='64'%20cy='64'%20r='16'%20fill='%23fff'/%3e%3ccircle%20cx='64'%20cy='64'%20r='4'%20fill='%23000'/%3e%3c/svg%3e">
<title>Oh MyGo Share · 私人音乐分享节点</title>
<style nonce="{{.Nonce}}">{{.Style}}</style>
</head>
<body>
<div class="backdrop" aria-hidden="true">
  <div class="grooves"></div>
</div>

<div class="page">
  <header class="topbar">
    <div class="brand">
      <div class="brand-mark" aria-hidden="true"></div>
      <div class="brand-copy">
        <strong>Oh MyGo Share</strong>
        <span>MyGo Music by XEU · 私人试听节点</span>
      </div>
    </div>
    <div class="status-pill">
      <span class="status-dot" aria-hidden="true"></span>
      <span>服务在线 · 55 种律动舞台 · 默认有效 {{.TTLLabel}}</span>
    </div>
  </header>

  <main>
    <section class="hero">
      <div>
        <p class="eyebrow">持链接私密访问 · 桌面同款舞台</p>
        <h1>把此刻的歌，<br><em>递给想听的人。</em></h1>
        <p class="lede">
          这是为 <strong>MyGo Music by XEU</strong> 打造的独立自建分享服务。每条分享链接都附带桌面端同款律动歌词舞台、逐字同步高亮与间奏热评——访客无需安装应用，也无需登录任何音源账号，打开链接即刻聆听。
        </p>

        <form class="jump-form" id="jump-form" novalidate>
          <div class="jump-input-wrap">
            <input
              type="text"
              class="jump-input"
              id="jump-input"
              placeholder="粘贴分享链接或分享 ID 直达试听（例如 /s/…）"
              aria-label="分享链接或分享 ID"
              autocomplete="off"
              spellcheck="false"
            >
          </div>
          <button type="submit" class="jump-btn">进入试听</button>
        </form>
        <p class="jump-hint" id="jump-hint">本节点不公开列出他人分享，仅支持凭链接或 ID 访问。</p>

        <div class="actions">
          <a class="btn-link" href="https://github.com/Xeubad/oh-mygo-music/releases/latest" target="_blank" rel="noreferrer">
            <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path>
              <polyline points="7 10 12 15 17 10"></polyline>
              <line x1="12" y1="15" x2="12" y2="3"></line>
            </svg>
            下载桌面端
          </a>
          <a class="btn-link" href="https://github.com/Xeubad/oh-mygo-music" target="_blank" rel="noreferrer">
            <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M9 19c-5 1.5-5-2.5-7-3m14 6v-3.87a3.37 3.37 0 0 0-.94-2.61c3.14-.35 6.44-1.54 6.44-7A5.44 5.44 0 0 0 20 4.77 5.07 5.07 0 0 0 19.91 1S18.73.65 16 2.48a13.38 13.38 0 0 0-7 0C6.27.65 5.09 1 5.09 1A5.07 5.07 0 0 0 5 4.77a5.44 5.44 0 0 0-1.5 3.78c0 5.42 3.3 6.61 6.44 7A3.37 3.37 0 0 0 9 18.13V22"></path>
            </svg>
            查看项目仓库
          </a>
        </div>
      </div>

      <aside class="showcase" aria-label="律动舞台样式预览">
        <div class="stage-screen">
          <img id="showcase-img" src="/_stage-previews/monet.jpg" alt="舞台样式预览">
          <div class="screen-overlay">
            <div class="screen-top">
              <span class="style-tag" id="showcase-style-tag">莫奈 · Monet</span>
              <button type="button" class="spin-toggle" id="spin-toggle">暂停轮播</button>
            </div>
            <div class="screen-lyric">
              <p id="showcase-lyric">光影落在琴键与水面之间</p>
              <span id="showcase-trans">Light drifts across the keys and water</span>
            </div>
            <div class="screen-bottom">
              <div class="mini-vinyl" id="mini-vinyl" aria-hidden="true"></div>
              <div class="screen-meta">
                <strong>MyGo Music 舞台引擎</strong>
                <small>24 频段实时频谱 · 55 种视觉主题</small>
              </div>
            </div>
          </div>
        </div>
        <div class="style-strip" id="style-strip" aria-label="切换预览样式"></div>
      </aside>
    </section>

    <section class="features" aria-label="服务特性">
      <article class="card">
        <div class="card-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
            <path d="M9 18V5l12-2v13"></path>
            <circle cx="6" cy="18" r="3"></circle>
            <circle cx="18" cy="16" r="3"></circle>
          </svg>
        </div>
        <h2>桌面同款律动舞台</h2>
        <p>完整内嵌播放器 WebGL / Canvas 舞台引擎，随作品复现配色、背景、字词时间与实时音频律动。</p>
      </article>

      <article class="card">
        <div class="card-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="6" cy="6" r="3"></circle>
            <circle cx="6" cy="18" r="3"></circle>
            <line x1="20" y1="4" x2="8.12" y2="15.88"></line>
            <line x1="14.47" y1="14.48" x2="20" y2="20"></line>
            <line x1="8.12" y1="8.12" x2="12" y2="12"></line>
          </svg>
        </div>
        <h2>整曲与歌词片段裁切</h2>
        <p>支持服务端直链代下或客户端安全上传，按选定歌词范围精准裁切转码并重新对齐逐字时间。</p>
      </article>

      <article class="card">
        <div class="card-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <rect x="3" y="11" width="18" height="11" rx="2" ry="2"></rect>
            <path d="M7 11V7a5 5 0 0 1 10 0v4"></path>
          </svg>
        </div>
        <h2>隐私隔离与随时撤销</h2>
        <p>公开页面不泄露音源账号与原始地址；桌面端可随时撤销已发出的分享，到期后自动清理媒体文件。</p>
      </article>
    </section>

    <div class="connect-note">
      <span>站长接入：在桌面端「设置 → 分享」填写服务地址 <code id="origin-code">{{.PublicOrigin}}</code> 与部署时配置的 <code>SHARE_TOKEN</code>。</span>
      <button type="button" class="copy-origin" id="copy-origin">复制服务地址</button>
    </div>
  </main>

  <footer class="foot">
    <span>Oh MyGo Share · Self-Hosted Listening Node</span>
    <span>仅供个人试听分享 · 请勿公开传播未授权内容</span>
  </footer>
</div>

<script nonce="{{.Nonce}}">{{.Script}}</script>
</body>
</html>
`))
