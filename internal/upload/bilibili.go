package upload

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	BilibiliUploadURL   = "https://member.bilibili.com/platform/upload/video/frame"
	BilibiliManageURL   = "https://member.bilibili.com/platform/upload-manager/article"
	bilibiliTitle       = `input[placeholder="请输入稿件标题"]`
	bilibiliTag         = `input[placeholder="按回车键Enter创建标签"]`
	bilibiliDescription = `textarea[maxlength="2000"], textarea[placeholder*="简介"], .video-desc [contenteditable=true], .desc-container [contenteditable=true], .ql-editor[contenteditable=true]`
)

// ErrBilibiliSignInRequired 表示投稿窗口没有可用的 B 站登录态。
var ErrBilibiliSignInRequired = errors.New("upload: bilibili is not signed in")

// BilibiliPost 是稿件表单需要填写的内容。
type BilibiliPost struct {
	Video string
	Title string
	Tag   string
	// Tags 是预设里拆好的多个标签，逐个填进标签框；Tag 仍优先使用。
	Tags []string
	// 显式填写的简介必须能回读，避免遗漏署名。
	Description string
	Cover       string
	Progress    Progress
}

// SubmitBilibiliDraft 上传视频并保存为草稿，不会公开投稿。
func SubmitBilibiliDraft(ctx context.Context, w *mygo.Window, post BilibiliPost) error {
	return submitBilibili(ctx, w, post, "存草稿", false)
}

// PublishBilibili 上传并公开投稿；调用方应先取得用户对公开发布的确认。
// 页面出现验证码或风控时停止，不自动重试。
func PublishBilibili(ctx context.Context, w *mygo.Window, post BilibiliPost) error {
	return submitBilibili(ctx, w, post, "立即投稿", true)
}

func submitBilibili(ctx context.Context, w *mygo.Window, post BilibiliPost, action string, published bool) error {
	if post.Video == "" || post.Title == "" {
		return errors.New("upload: bilibili requires a video path and title")
	}
	if err := post.Progress.advance(ctx, Checking); err != nil {
		return err
	}
	if err := w.Page().LoadURL(BilibiliUploadURL); err != nil {
		return fmt.Errorf("upload: bilibili open upload page: %w", err)
	}
	if err := waitBilibiliUploadPage(ctx, w); err != nil {
		return err
	}
	if err := waitBilibiliNotChallenged(ctx, w); err != nil {
		return err
	}

	if err := post.Progress.advance(ctx, Transferring); err != nil {
		return err
	}
	// 在拖放前最后检查一次，不能自动清理用户已有的未提交视频。
	if err := waitBilibiliUploadQueue(ctx, w); err != nil {
		return err
	}
	if err := dropFiles(ctx, w, ".bcc-upload-wrapper", []string{post.Video}); err != nil {
		return fmt.Errorf("upload: bilibili video: %w", err)
	}
	// 一次拖放已交给网页后不再重复，避免页面慢时发起重复上传。
	if err := waitJS(ctx, w, guardedPageJS(`!!field(`+jsString(bilibiliTitle)+`)`), 8*time.Minute); err != nil {
		return fmt.Errorf("upload: bilibili form did not open: %w", err)
	}
	if err := waitBilibiliNotChallenged(ctx, w); err != nil {
		return err
	}
	if err := post.Progress.advance(ctx, Editing); err != nil {
		return err
	}
	if err := fillPostField(ctx, w, bilibiliTitle, post.Title); err != nil {
		return fmt.Errorf("upload: bilibili title: %w", err)
	}
	if post.Tag != "" {
		post.Tags = append([]string{post.Tag}, post.Tags...)
	}
	for _, tag := range post.Tags {
		if tag == "" {
			continue
		}
		if err := fillPostField(ctx, w, bilibiliTag, tag); err != nil {
			return fmt.Errorf("upload: bilibili tag: %w", err)
		}
		if v, err := w.Page().EvalContext(ctx, guardedPageJS(fmt.Sprintf(`(() => {
			const el = field(%s);
			if (!el || el.value !== %s) return false;
			el.dispatchEvent(new KeyboardEvent('keydown', {key:'Enter', code:'Enter', bubbles:true}));
			el.dispatchEvent(new KeyboardEvent('keyup', {key:'Enter', code:'Enter', bubbles:true}));
			return true;
		})()`, jsString(bilibiliTag), jsString(tag)))); err != nil || v != true {
			return fmt.Errorf("upload: bilibili tag submit: %w", ErrForm)
		}
	}
	if err := selectBilibiliMusic(ctx, w); err != nil {
		return fmt.Errorf("upload: bilibili category: %w", err)
	}
	if post.Cover != "" {
		if err := post.Progress.advance(ctx, SettingCover); err != nil {
			return err
		}
		if err := setBilibiliCover(ctx, w, post.Cover, post.Progress); err != nil {
			return fmt.Errorf("upload: bilibili cover: %w", err)
		}
	}
	if err := waitBilibiliNotChallenged(ctx, w); err != nil {
		return err
	}
	// 封面等步骤会重渲染表单，提交前再确认标题，避免草稿落成视频文件名。
	if err := fillPostField(ctx, w, bilibiliTitle, post.Title); err != nil {
		return fmt.Errorf("upload: bilibili title before submit: %w", err)
	}
	if post.Description != "" {
		if err := fillPostField(ctx, w, bilibiliDescription, post.Description); err != nil {
			return fmt.Errorf("upload: bilibili description: %w", err)
		}
	}
	if err := post.Progress.advance(ctx, Waiting); err != nil {
		return err
	}
	if err := waitJS(ctx, w, bilibiliButtonJS(post, action, false), 10*time.Minute); err != nil {
		return err
	}
	return submitOnce(ctx, post.Progress, func() error {
		return clickSubmit(ctx, w, bilibiliButtonJS(post, action, true))
	}, func() error {
		if !published {
			// 草稿列表有时只显示不带扩展名的文件名，公开投稿只能按标题核验。
			return waitBilibiliRecord(ctx, w, []string{post.Title, strings.TrimSuffix(filepath.Base(post.Video), filepath.Ext(post.Video))}, "草稿")
		}
		return waitBilibiliRecord(ctx, w, []string{post.Title}, "已发布")
	})
}

func waitBilibiliUploadPage(ctx context.Context, w *mygo.Window) error {
	err := waitJS(ctx, w, guardedPageJS(`location.origin === 'https://member.bilibili.com' && !!document.querySelector('.bcc-upload-wrapper')`), 2*time.Minute)
	if errors.Is(err, ErrSignInRequired) {
		return ErrBilibiliSignInRequired
	}
	return err
}

// BilibiliSignedIn 只有在投稿页加载成功后才视为已登录。
func BilibiliSignedIn(ctx context.Context, w *mygo.Window) (bool, error) {
	if err := w.Page().LoadURL(BilibiliUploadURL); err != nil {
		return false, err
	}
	err := waitBilibiliUploadPage(ctx, w)
	if errors.Is(err, ErrBilibiliSignInRequired) {
		return false, nil
	}
	return err == nil, err
}

func dropFiles(ctx context.Context, w *mygo.Window, selector string, paths []string) error {
	if err := waitJS(ctx, w, fmt.Sprintf(`!!document.querySelector(%s)`, jsString(selector)), time.Minute); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	if err := w.DropFiles(selector, paths, func(err error) { done <- err }); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func selectBilibiliMusic(ctx context.Context, w *mygo.Window) error {
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		v, err := w.Page().EvalContext(ctx, `(() => {
			const host = document.querySelector('.video-human-type');
			if (!host) return 'missing';
			return host.querySelector('.select-controller')?.innerText.trim() === '音乐' ? 'selected' : 'open';
		})()`)
		if err != nil || v == "missing" {
			continue
		}
		if v == "open" {
			if err := clickBilibiliElement(ctx, w, `.video-human-type .select-controller`); err != nil {
				continue
			}
			if err := waitJS(ctx, w, `[...document.querySelectorAll('.drop-list-v2-item')].some(e => (e.innerText || '').trim() === '音乐')`, 5*time.Second); err != nil {
				continue
			}
			if v, err := w.Page().EvalContext(ctx, `(() => {
				const item = [...document.querySelectorAll('.drop-list-v2-item')].find(e => (e.innerText || '').trim() === '音乐');
				if (!item) return false;
				item.click();
				return true;
			})()`); err != nil || v != true {
				continue
			}
		}
		if err := waitJS(ctx, w, `document.querySelector('.video-human-type .select-controller')?.innerText.trim() === '音乐'`, 5*time.Second); err == nil {
			return nil
		}
	}
	return fmt.Errorf("music category was not selected: %w", ErrForm)
}

func setBilibiliCover(ctx context.Context, w *mygo.Window, cover string, progress Progress) error {
	if _, err := w.Page().EvalContext(ctx, `window.__mygoCoverBefore = document.querySelector('.cover-slot img')?.src || ''`); err != nil {
		return err
	}
	if err := clickBilibiliElement(ctx, w, `.cover-slot`); err != nil {
		return err
	}
	if err := waitJS(ctx, w, `document.querySelector('.cover-editor')?.offsetHeight > 0`, 10*time.Second); err != nil {
		return err
	}
	// 预览原本已有视频截图，只能以文件注入后预览变化作为就绪信号。
	if _, err := w.Page().EvalContext(ctx, `window.__mygoPreviewBefore = document.querySelector('.cover-phone-view-home-video-img img')?.src || ''`); err != nil {
		return err
	}
	if err := setFile(ctx, w, `input[type=file][accept*="image"]`, cover); err != nil {
		return err
	}
	if err := waitJS(ctx, w, `(() => { const img = document.querySelector('.cover-phone-view-home-video-img img'); return !!img && img.src !== window.__mygoPreviewBefore && img.complete && img.naturalWidth > 0; })()`, 20*time.Second); err != nil {
		return fmt.Errorf("home cover preview did not load: %w", err)
	}
	// 「完成」是编辑器底栏的自绘控件，同一编辑器里还有用于其他操作的确认框。
	if err := clickBilibiliElement(ctx, w, `.cover-editor .cover-editor-button .button.submit`); err != nil {
		return fmt.Errorf("apply cover: %w", err)
	}
	if err := waitJS(ctx, w, `!document.querySelector('.cover-editor')?.offsetHeight && (() => {
		const img = document.querySelector('.cover-slot img');
		return !!img && img.src !== window.__mygoCoverBefore && img.complete && img.naturalWidth > 0;
	})()`, 10*time.Second); err != nil {
		// B 站还要求 16:9「个人空间」封面，网页自动化拿不到该槽位；取消本次封面，改用平台默认封面继续存草稿。
		// 这是已知限制，不当成功处理，也不阻塞草稿。
		if ok, closeErr := w.Page().EvalContext(ctx, `(() => {
			const buttons = [...document.querySelectorAll('.cover-editor .cover-editor-button .button')];
			const cancel = buttons.find(e => e.offsetHeight && (e.innerText || '').trim() === '取消');
			if (!cancel) return false;
			const rect = cancel.getBoundingClientRect();
			const init = {bubbles:true, cancelable:true, view:window, button:0, buttons:1, clientX:rect.left + rect.width/2, clientY:rect.top + rect.height/2};
			cancel.dispatchEvent(new PointerEvent('pointerdown', {...init, pointerId:1, pointerType:'mouse'}));
			cancel.dispatchEvent(new MouseEvent('mousedown', init));
			cancel.dispatchEvent(new PointerEvent('pointerup', {...init, buttons:0, pointerId:1, pointerType:'mouse'}));
			cancel.dispatchEvent(new MouseEvent('mouseup', {...init, buttons:0}));
			cancel.dispatchEvent(new MouseEvent('click', {...init, buttons:0}));
			return true;
		})()`); closeErr != nil || ok != true {
			return fmt.Errorf("cover editor did not close and could not be cancelled: %w", err)
		}
		if err := waitJS(ctx, w, `!document.querySelector('.cover-editor')?.offsetHeight`, 10*time.Second); err != nil {
			return fmt.Errorf("cover editor stayed open after cancel: %w", err)
		}
		return progress.advance(ctx, DefaultCover)
	}
	return nil
}

func setFile(ctx context.Context, w *mygo.Window, selector, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	if err := w.SetFileInputFiles(selector, []string{path}, func(err error) { done <- err }); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func clickBilibiliElement(ctx context.Context, w *mygo.Window, selector string) error {
	v, err := w.Page().EvalContext(ctx, fmt.Sprintf(`(() => {
		const el = document.querySelector(%s);
		if (!el || !el.offsetHeight) return false;
		const rect = el.getBoundingClientRect();
		const init = {bubbles:true, cancelable:true, view:window, button:0, buttons:1, clientX:rect.left + rect.width / 2, clientY:rect.top + rect.height / 2};
		el.dispatchEvent(new PointerEvent('pointerdown', {...init, pointerId:1, pointerType:'mouse'}));
		el.dispatchEvent(new MouseEvent('mousedown', init));
		el.dispatchEvent(new PointerEvent('pointerup', {...init, buttons:0, pointerId:1, pointerType:'mouse'}));
		el.dispatchEvent(new MouseEvent('mouseup', {...init, buttons:0}));
		el.dispatchEvent(new MouseEvent('click', {...init, buttons:0}));
		return true;
	})()`, jsString(selector)))
	if err != nil {
		return err
	}
	if v != true {
		return fmt.Errorf("element %q is not visible", selector)
	}
	return nil
}

// 等待和点击使用相同的匹配条件，自绘按钮从唯一可见的文字节点冒泡。
func bilibiliButtonJS(post BilibiliPost, action string, click bool) string {
	tags, _ := json.Marshal(post.Tags)
	return guardedPageJS(fmt.Sprintf(`(() => {
		if (location.origin !== 'https://member.bilibili.com') return false;
		const body = document.body.innerText;
		if (/本地浏览器存在\s*\d+\s*个未提交的视频/.test(body)) return 'pending';
		const lines = body.split('\n').map(s => s.trim());
		// 只看视频区的独立状态行，页面提示本身也会提到“上传完成”。
		const settings = lines.indexOf('基本设置');
		if (settings < 0) return 'form';
		const upload = lines.slice(0, settings);
		if (!upload.includes('上传完成') || upload.some(s => /^(正在上传|上传中)/.test(s))) return false;
		const matches = [...document.body.querySelectorAll('*')].filter(e => !e.children.length && e.innerText?.trim() === %s && visible(e));
		if (matches.length !== 1) return false;
		const el = matches[0];
		if (el.closest('[disabled],[aria-disabled=true],.disabled')) return false;
		if (field(%s)?.value !== %s || !matchesDescription(%s, %s)) return 'form';
		if (field('.video-human-type .select-controller')?.innerText.trim() !== '音乐') return 'form';
		// 推荐区也会展示同名标签，只有已选区的标签能证明回车生效。
		const start = lines.indexOf('标签', settings);
		const end = lines.findIndex((s, i) => i > start && /^(还可以添加|推荐标签|参与话题|简介$)/.test(s));
		const selected = start >= 0 && end > start ? lines.slice(start + 1, end) : [];
		if ((%s || []).some(tag => tag && !selected.includes(tag))) return 'form';
		if (!%t) return true;
		const rect = el.getBoundingClientRect();
		const init = {bubbles:true, cancelable:true, view:window, button:0, buttons:1, clientX:rect.left + rect.width / 2, clientY:rect.top + rect.height / 2};
		el.dispatchEvent(new PointerEvent('pointerdown', {...init, pointerId:1, pointerType:'mouse'}));
		el.dispatchEvent(new MouseEvent('mousedown', init));
		el.dispatchEvent(new PointerEvent('pointerup', {...init, buttons:0, pointerId:1, pointerType:'mouse'}));
		el.dispatchEvent(new MouseEvent('mouseup', {...init, buttons:0}));
		el.dispatchEvent(new MouseEvent('click', {...init, buttons:0}));
		return true;
	})()`, jsString(action), jsString(bilibiliTitle), jsString(post.Title), jsString(bilibiliDescription), jsString(post.Description), tags, click))
}

func waitBilibiliUploadQueue(ctx context.Context, w *mygo.Window) error {
	v, err := w.Page().EvalContext(ctx, `(() => {
		const text = document.body.innerText || '';
		return text.includes('本地浏览器存在') && text.includes('个未提交的视频');
	})()`)
	if err != nil {
		return fmt.Errorf("upload: inspect bilibili pending uploads: %w", err)
	}
	if v == true {
		return ErrPendingVideos
	}
	return nil
}

func waitBilibiliNotChallenged(ctx context.Context, w *mygo.Window) error {
	return waitJS(ctx, w, guardedPageJS("true"), 4*time.Second)
}

func waitBilibiliRecord(ctx context.Context, w *mygo.Window, ids []string, state string) error {
	patterns := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			patterns = append(patterns, jsString(id))
		}
	}
	return waitJS(ctx, w, guardedPageJS(fmt.Sprintf(`(() => {
		if (location.origin + location.pathname !== %s) return false;
		const lines = document.body.innerText.split('\n').map(s => s.trim());
		return lines.some(s => s === %s || s.startsWith(%s + ' ')) && lines.some(s => [%s].includes(s));
	})()`, jsString(BilibiliManageURL), jsString(state), jsString(state), strings.Join(patterns, ","))), 3*time.Minute)
}

func bilibiliSnapshot(w *mygo.Window) string {
	v, err := w.Page().Eval(`JSON.stringify({href:location.href,body:(document.body.innerText||'').slice(-500)})`)
	if err != nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
