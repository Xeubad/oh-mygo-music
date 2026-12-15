//go:build windows

package upload

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// debugHeadful 让真实投稿窗口显示出来：设 MYGO_UPLOAD_HEADFUL=1 时，
// 自动化走到哪一步都能直接看见，卡住时截图就是现场。
func debugHeadful() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MYGO_UPLOAD_HEADFUL"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// 清理用户明确授权删除的固定数量未提交视频；提示数量或按钮结构不符则不操作。
func TestBilibiliClearPendingQueue(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" || os.Getenv("MM_BILI_CLEAR_QUEUE") == "" {
		t.Skip("set MYGO_E2E=1 MM_BILI_CLEAR_QUEUE=1 MM_BILI_CLEAR_COUNT=N to clear the authorized pending queue")
	}
	count := os.Getenv("MM_BILI_CLEAR_COUNT")
	if count == "" {
		t.Fatal("MM_BILI_CLEAR_COUNT must match the exact count authorized by the user")
	}
	phrase := "本地浏览器存在" + count + "个未提交的视频"
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: !debugHeadful(), Width: 1180, Height: 900, UseContentSize: true, Page: mygo.PageOptions{BackgroundThrottling: mygo.ThrottlingOff}})
	defer w.Destroy()
	if err := w.Page().LoadURL(BilibiliUploadURL); err != nil {
		t.Fatal(err)
	}
	if err := waitBilibiliUploadPage(ctx, w); err != nil {
		t.Fatal(err)
	}
	if err := waitJS(ctx, w, fmt.Sprintf(`document.body.innerText.includes(%s)`, jsString(phrase)), 20*time.Second); err != nil {
		t.Fatalf("expected exactly the authorized pending queue count (%s)", phrase)
	}
	v, err := w.Page().Eval(fmt.Sprintf(`(() => {
		const phrase = %s;
		const prompt = [...document.querySelectorAll('.entrance-tip')].find(e => (e.innerText || '').includes(phrase));
		if (!prompt) return false;
		const group = prompt.querySelector('.tip-btn-group');
		const buttons = [...(group?.children || [])].filter(e => (e.innerText || '').trim() === '不用了' && e.offsetWidth > 0 && e.offsetHeight > 0);
		if (buttons.length !== 1) return false;
		const el = buttons[0], rect = el.getBoundingClientRect();
		const init = {bubbles:true, cancelable:true, view:window, button:0, buttons:1, clientX:rect.left + rect.width/2, clientY:rect.top + rect.height/2};
		el.dispatchEvent(new PointerEvent('pointerdown', {...init, pointerId:1, pointerType:'mouse'}));
		el.dispatchEvent(new MouseEvent('mousedown', init));
		el.dispatchEvent(new PointerEvent('pointerup', {...init, buttons:0, pointerId:1, pointerType:'mouse'}));
		el.dispatchEvent(new MouseEvent('mouseup', {...init, buttons:0}));
		el.dispatchEvent(new MouseEvent('click', {...init, buttons:0}));
		return true;
	})()`, jsString(phrase)))
	if err != nil || v != true {
		t.Fatalf("refused to clear queue: exact prompt or visible button mismatch: %v (%v)", v, err)
	}
	if err := waitJS(ctx, w, fmt.Sprintf(`![...document.querySelectorAll('.entrance-tip')].some(e => (e.innerText || '').includes(%s))`, jsString(phrase)), 20*time.Second); err != nil {
		t.Fatalf("pending queue prompt remains after clear: %v", err)
	}
	t.Logf("cleared the %s authorized pending video records; no new upload was started", count)
}

// 只读记录投稿页未提交队列数量，便于失败后判断是否需要用户再次授权清理。
func TestBilibiliPendingUploadQueueSnapshot(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" || os.Getenv("MM_BILI_QUEUE_SNAPSHOT") == "" {
		t.Skip("set MYGO_E2E=1 MM_BILI_QUEUE_SNAPSHOT=1 to inspect the pending upload queue")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: !debugHeadful(), Width: 1180, Height: 900, UseContentSize: true, Page: mygo.PageOptions{BackgroundThrottling: mygo.ThrottlingOff}})
	defer w.Destroy()
	if err := w.Page().LoadURL(BilibiliUploadURL); err != nil {
		t.Fatal(err)
	}
	if err := waitBilibiliUploadPage(ctx, w); err != nil {
		t.Fatal(err)
	}
	v, err := w.Page().Eval(`(() => { const text = document.body.innerText || ''; return text.match(/本地浏览器存在\s*\d+个未提交的视频/)?.[0] || 'no pending queue prompt'; })()`)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("read-only pending upload queue: %v", v)
	if detail, err := w.Page().Eval(`JSON.stringify([...document.querySelectorAll('.entrance-tip')].map(e => ({text:(e.innerText || '').slice(0,1000),html:e.outerHTML.slice(0,3000)})))`); err == nil {
		t.Logf("pending upload prompt details: %v", detail)
	}
}

// 真实保存草稿后重新打开管理页核验，防止把点过按钮或未保存提示误报成投稿成功。
// 双重开关避免日常测试上传文件；此用例绝不点击公开投稿。
func TestBilibiliDraft(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" || os.Getenv("MM_BILI_DRAFT") == "" {
		t.Skip("set MYGO_E2E=1 MM_BILI_DRAFT=1 to save a private test draft")
	}
	post := BilibiliPost{
		Video: `F:\tmp\mygo-upload\sample2-9x16.mp4`,
		Cover: `F:\tmp\mygo-upload\cover-test.png`,
		Title: "律动视频草稿验证-" + time.Now().Format("20060102-150405"),
		Tag:   "律动视频",
	}
	if path := os.Getenv("MM_BILI_SAMPLE"); path != "" {
		post.Video = path
	}
	if path := os.Getenv("MM_BILI_COVER_IMAGE"); path != "" {
		post.Cover = path
	}
	for _, path := range []string{post.Video, post.Cover} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{
		Hidden: !debugHeadful(), Width: 1180, Height: 900, UseContentSize: true,
		Page: mygo.PageOptions{BackgroundThrottling: mygo.ThrottlingOff},
	})
	defer w.Destroy()
	t.Logf("保存不公开的草稿：%s", post.Title)
	since := time.Now()
	if err := SubmitBilibiliDraft(ctx, w, post); err != nil {
		t.Fatalf("save draft: %v (%s)", err, bilibiliSnapshot(w))
	}
	if err := w.Page().LoadURL(BilibiliManageURL); err != nil {
		t.Fatal(err)
	}
	if err := waitBilibiliRecord(ctx, w, post, true, since); err != nil {
		t.Fatalf("draft not persisted: %v (%s)", err, bilibiliSnapshot(w))
	}
	t.Log("重新打开管理页后仍能找到本次草稿，未执行公开投稿")
}

// 封面图片就绪后，只有封面编辑器底栏的自绘「完成」按钮能提交封面。
func TestBilibiliCoverCompletion(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the hidden WebView test")
	}
	cover := filepath.Join(t.TempDir(), "cover.svg")
	if err := os.WriteFile(cover, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="9"><rect width="16" height="9" fill="blue"/></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 640, Height: 480})
	defer w.Destroy()
	w.Page().LoadHTML(`<div class="cover-slot">添加封面</div>
<body class="risk-captcha-adapt">
<button id="unrelated">完成</button>
<div class="cover-editor" hidden>
  <input type="file" accept="image/*" onchange="actions.push('unrelated')">
  <div class="cover-editor-panel-canvas-empty ratio_4_3"><input type="file" accept="image/*"></div>
  <div class="cover-editor-panel-canvas-empty ratio_16_9"><input type="file" accept="image/*"></div>
  <div class="cover-editor-button"><div class="button cancel">取消</div><div class="button submit">完成</div></div>
</div>
<script>
const slot = document.querySelector('.cover-slot');
const editor = document.querySelector('.cover-editor');
window.actions = [];
slot.onclick = () => { editor.hidden = false; };
document.querySelector('#unrelated').onclick = () => actions.push('unrelated');
for (const ratio of ['4_3', '16_9']) {
  const box = editor.querySelector('.ratio_' + ratio);
  box.querySelector('input').onchange = event => {
    const file = event.target.files[0];
    setTimeout(() => {
      actions.push(ratio + '/' + file.name);
      box.className = 'editor_' + ratio;
      box.innerHTML = '<canvas class="lower-canvas"></canvas>';
    }, 50);
  };
}
editor.querySelector('.cancel').onclick = () => {
  actions.push('cancel');
  editor.hidden = true;
};
editor.querySelector('.submit').onclick = () => {
  actions.push('cover');
  if (editor.querySelectorAll('canvas').length !== 2) return;
  slot.innerHTML = '<div class="cover-img" style="width:60px;height:45px;background-image:url(about:blank)"></div>';
  editor.hidden = true;
};
</script>`, "")
	if err := waitJS(ctx, w, `!!window.actions && !!document.querySelector('.cover-slot')`, 25*time.Second); err != nil {
		t.Fatal(err)
	}
	var fallback bool
	if err := setBilibiliCover(ctx, w, cover, func(step Step) error { fallback = step == DefaultCover; return nil }); err != nil {
		t.Fatal(err)
	}
	if fallback {
		t.Fatal("the double cover was discarded")
	}
	if v, err := w.Page().Eval(`JSON.stringify(actions)`); err != nil || v != `["4_3/cover.svg","16_9/cover.svg","cover"]` {
		t.Fatalf("cover completion actions = %v, %v", v, err)
	}
	if v, err := w.Page().Eval(`!!document.querySelector('.cover-editor')?.offsetHeight`); err != nil || v != false {
		t.Fatalf("cover editor still open after completion: %v, %v", v, err)
	}
	if _, err := w.Page().Eval(`document.body.insertAdjacentHTML('beforeend', '<section id="queue"><p>本地浏览器存在30个未提交的视频</p><button>继续编辑</button><button>不用了</button></section><div id="hidden-captcha" class="risk-captcha-adapt" style="display:none;width:100px;height:100px"></div>')`); err != nil {
		t.Fatal(err)
	}
	if err := waitBilibiliUploadQueue(ctx, w); err == nil {
		t.Fatal("pending local upload queue was not detected")
	}
	if _, err := w.Page().Eval(`document.querySelector('#queue').remove()`); err != nil {
		t.Fatal(err)
	}
	if err := waitBilibiliNotChallenged(ctx, w); err != nil {
		t.Fatalf("hidden verification element was treated as active: %v", err)
	}
	if _, err := w.Page().Eval(`document.querySelector('#hidden-captcha').style.display = 'block'`); err != nil {
		t.Fatal(err)
	}
	if err := waitBilibiliNotChallenged(ctx, w); err == nil {
		t.Fatal("visible verification element was not detected")
	}
}

// 只在内存里的测试页面提供平台地址，生产脚本始终检查真实来源。
func localCreatorPage(origin, script string) string {
	return "((location) => " + script + ")(new URL(" + jsString(origin) + "))"
}

// 同名旧稿、相邻稿件的时间以及仍在传输的作品都不能当作本次提交的回执。
func TestSubmissionReceipt(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the local WebView test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 640, Height: 480, Page: mygo.PageOptions{Untrusted: true}})
	defer w.Destroy()
	w.Page().LoadHTML(`<body><script>Date.now = () => new Date(2025, 2, 4, 18, 5).getTime(); window.ready = true;</script>`, "")
	if err := waitJS(ctx, w, `window.ready === true`, 25*time.Second); err != nil {
		t.Fatal(err)
	}
	since := time.Date(2025, 3, 4, 18, 2, 51, 0, time.Local)
	const old = "2025年03月04日 18:02:50"
	const fresh = "2025年03月04日 18:02:53"
	const menu = "Live\n编辑作品\n设置权限\n作品置顶\n分享\n删除作品\n"
	for _, tc := range []struct {
		name, page, body string
		draft, want      bool
	}{
		{"old draft", BilibiliManageURL, "草稿 2\nsample\n" + old + "\nAnother\n" + fresh, true, false},
		{"new draft", BilibiliManageURL, "草稿 2\nsample\n" + fresh + "\nsample\n" + old, true, true},
		{"draft only", BilibiliManageURL, "已发布 1\n草稿 1\nLive\n" + fresh, false, false},
		{"old published", BilibiliManageURL, "Live\n已发布\n" + old + "\nAnother\n已发布\n" + fresh, false, false},
		{"in review", BilibiliManageURL, "Live\n审核中\n" + fresh, false, true},
		{"wrong page", BilibiliUploadURL, "Live\n已发布\n" + fresh, false, false},
		{"douyin old", DouyinManageURL, menu + "2025年03月04日 18:01", false, false},
		{"douyin uploading", DouyinManageURL, "作品上传中，请勿关闭页面\n" + menu + fresh, false, false},
		{"douyin complete", DouyinManageURL, menu + "2025年03月04日 18:02", false, true},
	} {
		titles, url := []string{"Live"}, BilibiliManageURL
		if tc.draft {
			titles = append(titles, "sample")
		}
		if tc.page == DouyinManageURL {
			url = DouyinManageURL
		}
		script := localCreatorPage(tc.page, recordJS(url, titles, tc.draft, since))
		got, err := w.Page().EvalContext(ctx, "document.body.innerText = "+jsString(tc.body)+"; return "+script)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %v, %v, want %v", tc.name, got, err, tc.want)
		}
	}

	// 平台成功提示只是离开原页的信号，重新打开管理页后仍须匹配同一张卡片。
	const bili = `<div class="article-card"><div class="meta-title"><a class="name">Live</a></div><div class="pubdate is-success"><span class="date">` + fresh + `</span></div></div>`
	const douyin = `<article class="creator-work-card-abc"><button class="creator-work-card__title-def">Live</button><div class="creator-work-card__publish-ghi">2025年03月04日 18:02</div></article>`
	// 抖音把标题、简介和话题合在一个按钮里，管理页会折叠原稿中的空白。
	post := Post{Title: "Live", Description: "Artist  - Live\n\nCredits", Tags: []string{"Music", "现场"}}
	combined := strings.Replace(douyin, ">Live<", ">Live Artist - Live Credits #Music #现场<", 1)
	for _, tc := range []struct {
		name, page, body string
		ready, matched   bool
	}{
		{"bili success page", BilibiliUploadURL, "稿件投递成功", true, false},
		{"bili card", BilibiliManageURL, bili, true, true},
		{"bili rejected", BilibiliManageURL, strings.Replace(bili, "is-success", "is-error", 1), false, false},
		{"bili adjacent", BilibiliManageURL, strings.Replace(bili, fresh, old, 1) + strings.Replace(bili, "Live", "Other", 1), false, false},
		{"douyin stale list", DouyinManageURL, "<div>发布成功</div>" + strings.Replace(douyin, "18:02", "18:01", 1), true, false},
		{"douyin background transfer", DouyinManageURL, "<div>发布成功</div><div>作品上传中</div>" + douyin, false, false},
		{"douyin card", DouyinManageURL, douyin, true, true},
		{"douyin full caption", DouyinManageURL, combined, true, true},
		{"douyin other description", DouyinManageURL, strings.Replace(combined, "Credits", "Other", 1), false, false},
		{"douyin missing topic", DouyinManageURL, strings.Replace(combined, " #现场", "", 1), false, false},
		{"douyin longer title", DouyinManageURL, strings.Replace(combined, ">Live ", ">Live Mix ", 1), false, false},
		{"douyin adjacent", DouyinManageURL, strings.Replace(combined, "18:02", "18:01", 1) + strings.Replace(combined, "Credits", "Other", 1), false, false},
		{"douyin full caption uploading", DouyinManageURL, "<div>作品上传中</div>" + combined, false, false},
		{"douyin caption without card", DouyinManageURL, "Live Artist - Live Credits #Music #现场<br>编辑作品<br>2025年03月04日 18:02", true, true},
	} {
		url, titles := BilibiliManageURL, []string{post.Title}
		if tc.page == DouyinManageURL {
			url, titles = DouyinManageURL, douyinRecordTitles(post)
		}
		record := recordJS(url, titles, false, since)
		for script, want := range map[string]bool{publicationReadyJS(url, record): tc.ready, record: tc.matched} {
			got, err := w.Page().EvalContext(ctx, "document.body.innerHTML = "+jsString(tc.body)+"; return "+localCreatorPage(tc.page, script))
			if err != nil || got != want {
				t.Errorf("%s: got %v, %v, want %v", tc.name, got, err, want)
			}
		}
	}
}

// 回归：选择封面在视频传完前就出现，预览就绪后还得防止页面重绘把描述重置为标题。
func TestDouyinFormRedraw(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the local WebView test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 640, Height: 480, Page: mygo.PageOptions{Untrusted: true}})
	defer w.Destroy()
	w.Page().LoadHTML(`<input placeholder="填写作品标题" value="Live">
<div>选择封面</div><div id="stage"><div class="uploading-container-demo">文件解析中，请稍等...</div></div>
<div hidden class="preview-button-demo">重新上传</div>
<div hidden><div class="zone-container editor-kit-container editor" contenteditable="true"></div></div>
<div id="desc" class="zone-container editor-kit-container editor" contenteditable="true"></div>
<button onclick="window.clicks++">发布</button><script>window.clicks = 0;</script>`, "")
	if err := waitJS(ctx, w, `window.clicks === 0`, 25*time.Second); err != nil {
		t.Fatal(err)
	}
	post := Post{Title: "Live", Description: "Artist\n重新上传", Tags: []string{"Music"}}
	script := func(click bool) string { return localCreatorPage(douyinUploadURL, douyinButtonJS(post, click)) }
	if err := fillPostField(ctx, w, douyinDescription, douyinDescriptionText(post)); err != nil {
		t.Fatal(err)
	}
	if err := clickSubmit(ctx, w, script(true)); !errors.Is(err, ErrNotClicked) {
		t.Fatalf("published before the editor was ready: %v", err)
	}
	setStage := func(html string) {
		t.Helper()
		if _, err := w.Page().EvalContext(ctx, `document.querySelector('#stage').innerHTML = `+jsString(html)); err != nil {
			t.Fatal(err)
		}
	}
	// 重绘时旧的预览操作可能还在，传输或处理中都不能提前放行。
	const preview = `<div class="preview-button-demo"><button>重新上传</button></div>`
	for _, stage := range []string{
		`<div class="uploading-container-demo">已上传：1MB/168MB</div>`,
		`<div class="uploading-container-demo">取消上传</div>` + preview,
		`<div class="encoding-demo">处理中</div>` + preview,
		``, // 只剩选择封面、隐藏的按钮和简介里的同名文字。
	} {
		setStage(stage)
		if ready, err := w.Page().EvalContext(ctx, script(false)); err != nil || ready != false {
			t.Fatalf("ready before video preview: %v, %v (%s)", ready, err, stage)
		}
	}
	setStage(`<div class="progress-sub-demo">上传失败，重新上传</div>`)
	if err := clickSubmit(ctx, w, script(true)); !errors.Is(err, ErrNotClicked) || !errors.Is(err, ErrRejected) {
		t.Fatalf("failed transfer: %v", err)
	}
	setStage(preview)
	if err := waitJS(ctx, w, script(false), 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Page().EvalContext(ctx, `document.querySelector('#desc').innerText = 'Live'`); err != nil {
		t.Fatal(err)
	}
	if err := clickSubmit(ctx, w, script(true)); !errors.Is(err, ErrNotClicked) || !errors.Is(err, FormDescription) {
		t.Fatalf("missing description: %v", err)
	}
	if n, err := w.Page().EvalContext(ctx, `window.clicks`); err != nil || n != float64(0) {
		t.Fatalf("published after a redraw: %v, %v", n, err)
	}
	if err := fillPostField(ctx, w, douyinDescription, douyinDescriptionText(post)); err != nil {
		t.Fatal(err)
	}
	setStage(`<span class="source-change-text-demo">更换视频</span>`)
	if err := clickSubmit(ctx, w, script(true)); err != nil {
		t.Fatal(err)
	}
	if n, err := w.Page().EvalContext(ctx, `window.clicks`); err != nil || n != float64(1) {
		t.Fatalf("wanted one click with video and description ready: %v, %v", n, err)
	}
}

// 抖音的 Editor Kit 会把普通 insertText 的多行合成一行。等编辑器重绘，再核对空行、署名和话题。
func TestDouyinDescriptionRedraw(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the local WebView test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 640, Height: 480, Page: mygo.PageOptions{Untrusted: true}})
	defer w.Destroy()
	w.Page().LoadHTML(`<input placeholder="填写作品标题" value="Live"><div class="preview-button-demo">重新上传</div>
<div id="desc" class="zone-container editor-kit-container editor" data-zone-container="*" contenteditable="true" style="white-space:pre-wrap"></div>
<button onclick="window.clicks++">发布</button><script>
	const editor = document.querySelector('#desc');
	function render(value) {
		editor.replaceChildren(...value.split('\n').map(text => {
			const row = document.createElement('div'), end = document.createElement('span');
			row.className = 'ace-line';
			end.dataset.enter = 'true';
			end.textContent = '\u200b';
			row.append(text, end);
			return row;
		}));
	}
	render('旧标题');
	// 选区和内容分别更新，直接插文本只会保存合并后的可见文字。
	let selected = false;
	document.addEventListener('selectionchange', () => { selected = !getSelection().isCollapsed; });
	editor.oninput = () => setTimeout(() => render(editor.textContent), 0);
	editor.onpaste = event => {
		event.preventDefault();
		const text = event.clipboardData.getData('text/plain') + (selected ? '' : '旧标题');
		setTimeout(() => render(text), 0);
	};
	window.clicks = 0;
</script>`, "")
	if err := waitJS(ctx, w, `window.clicks === 0`, 25*time.Second); err != nil {
		t.Fatal(err)
	}
	post := Post{Title: "Live", Description: "Artist  - Live\n\nCredits\nhttps://example.org/source", Tags: []string{"音乐", "音乐可视化"}}
	text := douyinDescriptionText(post)
	if err := fillPostField(ctx, w, douyinDescription, text); err != nil {
		t.Fatal(err)
	}
	script := func(click bool) string { return localCreatorPage(douyinUploadURL, douyinButtonJS(post, click)) }
	if err := waitJS(ctx, w, script(false), 2*time.Second); err != nil {
		t.Fatalf("description after redraw: %v", err)
	}
	for _, missing := range []string{"\n", " ", "Credits", "/source", " #音乐可视化"} {
		if _, err := w.Page().EvalContext(ctx, `render(`+jsString(strings.Replace(text, missing, "", 1))+`)`); err != nil {
			t.Fatal(err)
		}
		if err := clickSubmit(ctx, w, script(true)); !errors.Is(err, ErrNotClicked) || !errors.Is(err, FormDescription) {
			t.Fatalf("lost %q: %v", missing, err)
		}
	}
	if v, err := w.Page().EvalContext(ctx, `window.clicks`); err != nil || v != float64(0) {
		t.Fatalf("clicked after a change: %v, %v", v, err)
	}
	// 编辑器没接收粘贴时不能回退到会丢换行的输入方式。
	if _, err := w.Page().EvalContext(ctx, `editor.onpaste = null`); err != nil {
		t.Fatal(err)
	}
	if err := fillPostField(ctx, w, douyinDescription, text); !errors.Is(err, FormDescriptionInput) {
		t.Fatalf("unhandled paste: %v", err)
	}
}

// 投稿前要区分无法唯一定位的简介框、拒绝输入和内容被改写，不能向两个编辑器试填。
func TestBilibiliDescriptionEditor(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the local WebView test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 640, Height: 480, Page: mygo.PageOptions{Untrusted: true}})
	defer w.Destroy()
	w.Page().LoadHTML(`<textarea maxlength="2000" oninput="this.value='truncated'"></textarea>
<div class="ql-editor" contenteditable="true">Unchanged</div>
<script>document.execCommand = () => false; window.ready = true;</script>`, "")
	if err := waitJS(ctx, w, `window.ready === true`, 25*time.Second); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		change string
		want   FormError
	}{
		{`true`, FormDescriptionEditor},
		{`document.querySelector('textarea').hidden = true`, FormDescriptionInput},
		{`document.querySelector('textarea').hidden = false; document.querySelector('.ql-editor').hidden = true`, FormDescription},
	} {
		if _, err := w.Page().EvalContext(ctx, tc.change); err != nil {
			t.Fatal(err)
		}
		if err := fillPostField(ctx, w, bilibiliDescription, "Music\n\nCredits"); !errors.Is(err, tc.want) || !errors.Is(err, ErrForm) {
			t.Fatalf("expected %v, got %v", tc.want, err)
		}
	}
}

// 真实页面的「存草稿」是自绘按钮。只填可见的编辑器，重绘丢掉预设时不得点击。
func TestBilibiliSaveDraftButton(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the local WebView test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 640, Height: 480, Page: mygo.PageOptions{Untrusted: true}})
	defer w.Destroy()
	w.Page().LoadHTML(`<body>
<div id="state">上传中...</div><div>基本设置</div>
<div hidden><input placeholder="请输入稿件标题"><div class="ql-editor" contenteditable="true"></div></div>
<div class="video-title-content"><input id="title" placeholder="请输入稿件标题" value="export"><span id="count">6/80</span></div>
<div class="statement-main"><input class="bcc-select-input-inner" value="内容无需标注"></div>
<div class="cover-slot"><img class="add-icon"></div>
<button onclick="window.published++">立即投稿</button>
<div class="video-human-type"><div class="select-controller">音乐</div></div>
<div>标签</div><div id="selected">律动视频</div><div>还可以添加6个标签</div><div>推荐标签：</div><div>律动视频</div>
<div>简介</div><textarea maxlength="2000"></textarea>
<div>不需等待上传完成哦</div><div class="btn"><span>存草稿</span></div>
<script>
window.clicks = window.published = 0;
document.querySelector('.btn').onclick = () => window.clicks++;
const title = document.querySelector('#title');
// 无焦点的隐藏窗口可能不派发 blur，平台用 change 落盘并刷新计数。
title.onchange = () => {
  if (document.activeElement === title) document.querySelector('#count').innerText = title.value.length + '/80';
};
</script>`, "")
	if err := waitJS(ctx, w, `window.clicks === 0`, 25*time.Second); err != nil {
		t.Fatal(err)
	}
	post := BilibiliPost{Title: "Title", Description: "Artist\r\nCredits", Tags: []string{"律动视频"}}
	script := func(click bool) string {
		return localCreatorPage(BilibiliUploadURL, bilibiliButtonJS(post, "存草稿", click))
	}
	if err := fillPostField(ctx, w, bilibiliTitle, post.Title); err != nil {
		t.Fatal(err)
	}
	if err := fillPostField(ctx, w, bilibiliDescription, post.Description); err != nil {
		t.Fatal(err)
	}
	if v, err := w.Page().EvalContext(ctx, script(false)); err != nil || v != false {
		t.Fatalf("accepted an unfinished upload: %v, %v", v, err)
	}
	if _, err := w.Page().EvalContext(ctx, `document.querySelector('#state').innerText = '上传完成'`); err != nil {
		t.Fatal(err)
	}
	if err := waitJS(ctx, w, script(false), 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := clickSubmit(ctx, w, script(true)); err != nil {
		t.Fatal(err)
	}
	// 富文本把空行表示为独立段落，innerText 会多算换行。填入和提交前都要核对实际正文。
	post.Description = "Artist  (Song)\r\n\r\n舞台制作\r\n\r\nCredits A\r\nCredits B"
	const rich = `document.querySelector('textarea').outerHTML = '<div id="desc" class="ql-editor" contenteditable="true"><p><br></p></div>'`
	if _, err := w.Page().EvalContext(ctx, rich); err != nil {
		t.Fatal(err)
	}
	if err := fillPostField(ctx, w, bilibiliDescription, post.Description); err != nil {
		t.Fatal(err)
	}
	if err := waitJS(ctx, w, script(false), 2*time.Second); err != nil {
		t.Fatal(err)
	}
	for _, changed := range []string{
		"Artist  (Song)\n\n舞台制作\n\nCredits A",
		"Artist  (Song)\n\n舞台制作\n\nCredits A Credits B",
		"Artist (Song)\n\n舞台制作\n\nCredits A\nCredits B",
	} {
		if _, err := w.Page().EvalContext(ctx, `document.querySelector('#desc').innerText = `+jsString(changed)); err != nil {
			t.Fatal(err)
		}
		if err := clickSubmit(ctx, w, script(true)); !errors.Is(err, ErrNotClicked) || !errors.Is(err, FormDescription) {
			t.Fatalf("changed credits accepted: %v", err)
		}
	}
	if err := fillPostField(ctx, w, bilibiliDescription, post.Description); err != nil {
		t.Fatal(err)
	}
	// 只有加号图标的空封面能存草稿，不能公开。完成后还要防止声明或标题计数被重绘重置。
	publish := localCreatorPage(BilibiliUploadURL, bilibiliButtonJS(post, "立即投稿", true))
	for _, tc := range []struct {
		change string
		want   FormError
	}{
		{"", FormCover},
		{`document.querySelector('.add-icon').outerHTML = '<div class="cover-img" style="height:40px;background-image:url(about:blank)"></div>'; document.querySelector('.bcc-select-input-inner').value = ''`, FormStatement},
		{`document.querySelector('.bcc-select-input-inner').value = '内容无需标注'; document.querySelector('#count').innerText = '6/80'`, FormTitle},
	} {
		if _, err := w.Page().EvalContext(ctx, tc.change+"; true"); err != nil {
			t.Fatal(err)
		}
		if err := clickSubmit(ctx, w, publish); !errors.Is(err, ErrNotClicked) || !errors.Is(err, tc.want) {
			t.Fatalf("wanted %v before clicking, got %v", tc.want, err)
		}
	}
	if err := fillPostField(ctx, w, bilibiliTitle, post.Title); err != nil {
		t.Fatal(err)
	}
	if err := clickSubmit(ctx, w, publish); err != nil {
		t.Fatal(err)
	}
	if n, err := w.Page().EvalContext(ctx, `window.published`); err != nil || n != float64(1) {
		t.Fatalf("publish clicks = %v, %v", n, err)
	}
	for _, tc := range []struct {
		change string
		want   error
	}{
		{`document.querySelector('#title').value = 'file'`, FormTitle},
		{`document.querySelector('#title').value = 'Title'; document.querySelector('#selected').remove()`, FormTags},
		{`document.querySelector('.btn').setAttribute('aria-disabled', 'true')`, ErrForm},
	} {
		if _, err := w.Page().EvalContext(ctx, tc.change); err != nil {
			t.Fatal(err)
		}
		if err := clickSubmit(ctx, w, script(true)); !errors.Is(err, ErrNotClicked) || !errors.Is(err, tc.want) {
			t.Fatalf("wanted %v before clicking, got %v", tc.want, err)
		}
	}
	if n, err := w.Page().EvalContext(ctx, `window.clicks`); err != nil || n != float64(1) {
		t.Fatalf("save draft clicks = %v, %v", n, err)
	}
}
