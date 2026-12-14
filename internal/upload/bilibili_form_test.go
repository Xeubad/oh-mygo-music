//go:build windows

package upload

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// B 站稿件表单里「添加封面」到底怎么才能点开：几种输入方式轮流试，看哪种弹出对话框。
// 只在 MM_BILI_COVER=1 时运行，会把样片传进 B 站账号（不点投稿就不公开）。
func TestBilibiliCover(t *testing.T) {
	if os.Getenv("MM_BILI_COVER") == "" {
		t.Skip("set MM_BILI_COVER=1 to probe the bilibili cover dialog")
	}
	sample := `F:\tmp\mygo-upload\sample2-9x16.mp4`
	if v := os.Getenv("MM_BILI_SAMPLE"); v != "" {
		sample = v
	}
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 1180, Height: 900, UseContentSize: true, Title: "bilibili cover", Page: mygo.PageOptions{BackgroundThrottling: mygo.ThrottlingOff}})
	defer w.Destroy()

	w.Page().LoadURL("https://member.bilibili.com/platform/upload/video/frame")
	if err := waitPage(w, `document.querySelector('.bcc-upload-wrapper') !== null`, time.Minute); err != nil {
		t.Fatalf("upload page: %v", err)
	}
	_, _ = w.Page().Eval(`(() => {
		const tip = [...document.querySelectorAll('button')].find(b => (b.innerText || '').trim() === '知道了');
		if (tip) tip.click();
		return true;
	})()`)

	opened := false
	for attempt := 0; attempt < 4 && !opened; attempt++ {
		time.Sleep(2 * time.Second)
		done := make(chan error, 1)
		if err := w.DropFiles(`.bcc-upload-wrapper`, []string{sample}, func(err error) { done <- err }); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatalf("drop: %v", err)
		}
		opened = waitPage(w, `document.querySelector('input[placeholder="请输入稿件标题"]') !== null`, 40*time.Second) == nil
	}
	if !opened {
		t.Fatal("form did not open")
	}
	time.Sleep(10 * time.Second)

	// 封面区当前状态，先记下来。
	if v, err := w.Page().Eval(`(() => {
		const el = document.querySelector('.cover-module');
		return el ? el.outerHTML.slice(0, 600) : 'missing';
	})()`); err == nil {
		t.Logf("cover module: %v", v)
	}

	report := func(stage string) {
		v, err := w.Page().Eval(`JSON.stringify({
			stage: '` + stage + `',
			overlays: [...document.querySelectorAll('body *')].filter(e => {
				const s = getComputedStyle(e);
				return (s.position === 'fixed' || s.position === 'absolute') && e.offsetHeight > 80 && e.offsetWidth > 200 && /dialog|modal|crop|drawer|upload-cover|cover-editor/i.test(String(e.className || ''));
			}).map(e => String(e.className || '').slice(0, 50)).slice(0, 8),
			inputs: [...document.querySelectorAll('input[type=file]')].map(i => i.accept.slice(0, 12)),
			bodyHas: (document.body.innerText || '').includes('上传封面')
		})`)
		if err != nil {
			t.Logf("%s: %v", stage, err)
			return
		}
		t.Logf("%v", v)
	}
	report("form")

	// 失败恢复后若仍有未提交内容，必须明确记录，避免无人知晓地累积队列。
	if v, err := w.Page().Eval(`(() => { const text = document.body.innerText || ''; return text.match(/本地浏览器存在\s*\d+个未提交的视频/)?.[0] || 'none'; })()`); err == nil {
		t.Logf("pending queue before probe upload: %v", v)
	}
	// 1) 真实鼠标点击（CDP）。
	done := make(chan error, 1)
	if err := w.ClickElement(`.cover-empty-pill`, func(err error) { done <- err }); err == nil {
		<-done
	}
	time.Sleep(3 * time.Second)
	report("cdp-click")

	// 2) 一串指针事件。
	_, _ = w.Page().Eval(`(() => {
		const el = document.querySelector('.cover-slot');
		if (!el) return 'missing';
		for (const kind of ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click']) {
			el.dispatchEvent(new MouseEvent(kind, {bubbles: true, cancelable: true, view: window}));
		}
		return true;
	})()`)
	time.Sleep(3 * time.Second)
	report("pointer-seq")

	// 4) 既然指针序列能开封面框，就把它走完：塞封面图、点完成、点存草稿。
	cover := `F:\tmp\mygo-upload\cover-test.png`
	if v := os.Getenv("MM_BILI_COVER_IMAGE"); v != "" {
		cover = v
	}
	if v, err := w.Page().Eval(`JSON.stringify([...document.querySelectorAll('.cover-phone-view-home-video-img img, .cover-phone-view-space-video-img img')].map(e=>({src:e.src,complete:e.complete,width:e.naturalWidth,height:e.naturalHeight})))`); err == nil {
		t.Logf("cover previews before injection: %v", v)
	}
	if _, err := w.Page().Eval(`window.__coverEvents=[]; document.addEventListener('input',e=>{if(e.target?.type==='file')window.__coverEvents.push({type:'input',accept:e.target.accept,files:e.target.files?.length})},true); document.addEventListener('change',e=>{if(e.target?.type==='file')window.__coverEvents.push({type:'change',accept:e.target.accept,files:e.target.files?.length})},true)`); err != nil {
		t.Fatal(err)
	}
	done = make(chan error, 1)
	if err := w.SetFileInputFiles(`input[type=file][accept*="image"]`, []string{cover}, func(err error) { done <- err }); err != nil {
		t.Fatalf("cover file: %v", err)
	}
	<-done
	time.Sleep(4 * time.Second)
	report("cover-image")

	// 只检查当前可见的封面编辑器，避免误点页面里隐藏的其他确认框。
	if v, err := w.Page().Eval(`JSON.stringify([...document.querySelectorAll('.cover-editor')].map(e => ({
		visible: !!e.offsetHeight,
		text: (e.innerText || '').slice(-1000),
		actions: [...e.querySelectorAll('button,[role=button],[class*=btn]')].map(b => ({text: (b.innerText || '').trim().slice(0,60), cls: String(b.className || '').slice(0,80), visible: !!b.offsetHeight}))
	})))`); err != nil {
		t.Fatal(err)
	} else {
		t.Logf("cover editor: %v", v)
	}
	if v, err := w.Page().Eval(`JSON.stringify([...document.querySelectorAll('.cover-editor *')].filter(e => e.offsetHeight && e.children.length === 0 && (e.innerText || '').trim() === '完成').map(e => ({html:e.outerHTML, parent:e.parentElement.outerHTML.slice(0,1500)})))`); err != nil {
		t.Fatal(err)
	} else {
		t.Logf("completion targets: %v", v)
	}
	if v, err := w.Page().Eval(`JSON.stringify({
		events:window.__coverEvents,
		media:[...document.querySelectorAll('.cover-editor img, .cover-editor canvas')].map(e=>({tag:e.tagName,cls:String(e.className),width:e.naturalWidth||e.width,height:e.naturalHeight||e.height,complete:e.complete,src:e.currentSrc?.startsWith('blob:') ? e.currentSrc : '',parent:String(e.parentElement?.className)})),
		inputs:[...document.querySelectorAll('input[type=file][accept*="image"]')].map(i=>({accept:i.accept,files:[...i.files].map(f=>({name:f.name,type:f.type,size:f.size}))})),
		crop:[...document.querySelectorAll('.cover-editor .crop-box-fixed')].map(e=>({html:e.outerHTML.slice(0,1200),images:[...e.querySelectorAll('img')].map(i=>({src:i.src.slice(0,100),complete:i.complete,width:i.naturalWidth,height:i.naturalHeight})),canvases:e.querySelectorAll('canvas').length,background:getComputedStyle(e).backgroundImage}))
	})`); err != nil {
		t.Fatal(err)
	} else {
		t.Logf("cover preview evidence: %v", v)
	}
}

// 站点的标签组件用 keyCode 判定回车；旧实现只发 key:'Enter'，标签会被静默丢掉，
// 直到公开投稿前的核对才发现已选区里没有它。
func TestBilibiliTagNeedsKeyCode(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the local WebView test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 640, Height: 480, Page: mygo.PageOptions{Untrusted: true}})
	defer w.Destroy()
	w.Page().LoadHTML(`<body>
<div>基本设置</div>
<div>标签</div><div id="selected"></div><div>还可以添加7个标签</div>
<input id="tag" placeholder="按回车键Enter创建标签">
<script>
	const input = document.getElementById('tag');
	input.addEventListener('keydown', event => {
		if (window.swallow || event.keyCode !== 13) return;
		const tag = input.value.trim();
		if (!tag) return;
		const chip = document.createElement('div');
		chip.textContent = tag;
		document.getElementById('selected').appendChild(chip);
		input.value = '';
	});
	window.ready = true;
</script></body>`, "")
	if err := waitJS(ctx, w, `window.ready === true`, 25*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := addBilibiliTag(ctx, w, "音乐"); err != nil {
		t.Fatal(err)
	}
	if v, err := w.Page().Eval(`document.getElementById('selected').innerText.trim()`); err != nil || v != "音乐" {
		t.Fatalf("selected tags = %v, %v", v, err)
	}
	// 组件吞掉回车时应当报错，不能因为发过事件就当成已添加。
	if _, err := w.Page().Eval(`window.swallow = true`); err != nil {
		t.Fatal(err)
	}
	if err := addBilibiliTag(ctx, w, "歌词视频"); !errors.Is(err, FormTags) {
		t.Fatalf("expected a tag error after swallowed input, got %v", err)
	}
}

// 标签框重绘曾清掉两次脚本调用之间的输入，已选标签也不能因重填而重复。
func TestBilibiliTagsDuringRedraw(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the local WebView test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 640, Height: 480, Page: mygo.PageOptions{Untrusted: true}})
	defer w.Destroy()
	w.Page().LoadHTML(`<body>
<div>基本设置</div><div>标签</div><div id="selected"><div>音乐</div></div>
<input placeholder="按回车键Enter创建标签"><div>还可以添加9个标签</div>
<div>推荐标签：</div><div>歌词视频</div><input hidden placeholder="按回车键Enter创建标签">
<script>
	const input = document.querySelector('input');
	input.oninput = () => queueMicrotask(() => { input.value = ''; });
	input.onkeydown = event => {
		if (event.keyCode !== 13 || !input.value) return;
		const chip = document.createElement('div');
		chip.textContent = input.value;
		document.getElementById('selected').appendChild(chip);
		input.value = '';
	};
	window.ready = true;
</script></body>`, "")
	if err := waitJS(ctx, w, `window.ready === true`, 15*time.Second); err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"音乐", "歌词视频", "律动视频", "音乐可视化"} {
		if err := addBilibiliTag(ctx, w, tag); err != nil {
			t.Fatalf("add %q: %v", tag, err)
		}
	}
	if v, err := w.Page().Eval(`document.getElementById('selected').innerText`); err != nil || v != "音乐\n歌词视频\n律动视频\n音乐可视化" {
		t.Fatalf("selected tags = %v, %v", v, err)
	}
}

// 创作声明是公开投稿的必填项，自绘下拉必须先点开再选；选项不在时不能当成已选。
func TestBilibiliStatementIsSelected(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the local WebView test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 640, Height: 480, Page: mygo.PageOptions{Untrusted: true}})
	defer w.Destroy()
	w.Page().LoadHTML(`<body>
<div class="statement-main"><div class="bcc-select">
<input type="text" readonly class="bcc-select-input-inner" placeholder="请选择符合您视频内容的创作声明">
<div class="bcc-select-list-wrap" style="display:none"><ul>
<li class="bcc-option"><span>内容无需标注</span></li>
<li class="bcc-option"><span>含AI生成内容</span></li>
</ul></div></div></div>
<script>
	const select = document.querySelector('.bcc-select');
	const list = document.querySelector('.bcc-select-list-wrap');
	const input = document.querySelector('.bcc-select-input-inner');
	select.addEventListener('click', () => { list.style.display = 'block'; });
	for (const option of document.querySelectorAll('.bcc-option')) {
		option.addEventListener('click', () => { input.value = option.innerText.trim(); list.style.display = 'none'; });
	}
	window.ready = true;
</script></body>`, "")
	if err := waitJS(ctx, w, `window.ready === true`, 25*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := selectBilibiliStatement(ctx, w); err != nil {
		t.Fatal(err)
	}
	if v, err := w.Page().Eval(`document.querySelector('.bcc-select-input-inner').value`); err != nil || v != "内容无需标注" {
		t.Fatalf("statement = %v, %v", v, err)
	}
	// 选项没了应当报错，不能因为输入框里有值就认为选好了。
	if _, err := w.Page().Eval(`(() => {
		document.querySelector('.bcc-select-input-inner').value = '';
		document.querySelectorAll('.bcc-option').forEach(e => e.remove());
		return true;
	})()`); err != nil {
		t.Fatal(err)
	}
	if err := selectBilibiliStatement(ctx, w); !errors.Is(err, FormStatement) {
		t.Fatalf("expected a declaration error after missing option, got %v", err)
	}
}
