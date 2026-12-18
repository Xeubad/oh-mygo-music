package upload

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo"
)

// Step 只报告网页确实走到的步骤，网页没有提供字节进度时不估算百分比。
type Step string

const (
	Checking     Step = "checking"
	Transferring Step = "transferring"
	Editing      Step = "editing"
	SettingCover Step = "cover"
	DefaultCover Step = "default-cover"
	Waiting      Step = "waiting"
	Submitting   Step = "submitting"
	Verifying    Step = "verifying"
)

var (
	ErrWindowClosed  = errors.New("upload: creator window was closed")
	ErrPendingVideos = errors.New("upload: resolve pending videos in Creator Center")
	ErrVerification  = errors.New("upload: account verification required")
	ErrForm          = errors.New("upload: the editor did not accept the post")
	ErrNotClicked    = errors.New("upload: submission button not clicked")
	ErrRejected      = errors.New("upload: the platform rejected the video")
)

// FormError 只携带固定的字段类别，恢复任务时不保存网页内容或用户输入。
type FormError string

const (
	FormTitle             FormError = "title"
	FormDouyinTitleLimit  FormError = "douyin-title-too-long"
	FormDescriptionEditor FormError = "description-editor"
	FormDescriptionInput  FormError = "description-input"
	FormDescription       FormError = "description"
	FormTags              FormError = "tags"
	FormCover             FormError = "cover"
	FormCategory          FormError = "category"
	FormStatement         FormError = "statement"
)

func (e FormError) Error() string { return ErrForm.Error() + ": " + string(e) }
func (FormError) Unwrap() error   { return ErrForm }

// Progress 在提交前同步通知调用方，取消或无法保存提交记录时必须停止。
type Progress func(Step) error

func (p Progress) advance(ctx context.Context, step Step) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p != nil {
		if err := p(step); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// 轮询只能读页面。即使点击成功后页面立刻跳转、Eval 返回错误，也不能再点一次。
func submitOnce(ctx context.Context, progress Progress, click, verify func() error) error {
	if err := progress.advance(ctx, Submitting); err != nil {
		return err
	}
	if err := click(); err != nil {
		return err
	}
	if err := progress.advance(ctx, Verifying); err != nil {
		return err
	}
	return verify()
}

// 文件框和拖放只等浏览器接收文件。网页传输另计，关窗或丢失回调时不能占住整条队列。
func handoffFile(ctx context.Context, w *mygo.Window, send func(string, []string, func(error)) error, selector, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	closed := make(chan struct{})
	off := w.OnClosed(func() { close(closed) })
	defer off()
	if w.IsDestroyed() {
		return ErrWindowClosed
	}
	// 超时或取消后仍可能收到一次回调，不能阻塞浏览器的主线程。
	done := make(chan error, 1)
	err := send(selector, []string{path}, func(err error) { done <- err })
	if err == nil {
		select {
		case err = <-done:
		case <-closed:
			return ErrWindowClosed
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(30 * time.Second):
			return context.DeadlineExceeded
		}
	}
	if w.IsDestroyed() {
		return ErrWindowClosed
	}
	return err
}

// 遇到可见的登录或验证弹层立即交还给用户，不把 body 上的风控样式算成弹层。
func guardedPageJS(expr string) string {
	return `(() => {
		const visible = el => {
			if (!el.offsetWidth || !el.offsetHeight) return false;
			for (let node = el; node; node = node.parentElement) {
				const style = getComputedStyle(node);
				if (style.visibility === 'hidden' || style.display === 'none' || Number(style.opacity) === 0) return false;
			}
			return true;
		};
		const field = selector => {
			const matches = [...document.querySelectorAll(selector)].filter(visible);
			return matches.length === 1 ? matches[0] : null;
		};
		const setInput = (el, text) => {
			const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
			Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, text);
			el.dispatchEvent(new Event('input', {bubbles:true}));
		};
		const editorKit = el => el.matches('.editor-kit-container[data-zone-container]');
		const checkDescription = (selector, text) => {
			if (!text) return true;
			const el = field(selector);
			if (!el || !(el.isContentEditable || el instanceof HTMLTextAreaElement)) return 'description-editor';
			const expected = text.replace(/\r\n?/g, '\n').trim();
			if (!el.isContentEditable) return el.value.trim() === expected || 'description';
			// innerText 保留段落边界，但会多算空行、合并空格。再用原始文本核对行内空格和署名。
			const lines = s => s.trim().replace(/[ \u00a0]+/g, ' ').replace(/\n+/g, '\n');
			if (editorKit(el)) {
				// 抖音每行末尾有一个零宽换行标记。按实际行核对，保留空行和行内空格。
				const rows = [...el.querySelectorAll(':scope > .ace-line')];
				const raw = rows.map(row => row.textContent.replace(/\u200b$/, '')).join('\n');
				return raw === expected && lines(el.innerText.replace(/\u200b/g, '')) === lines(expected) || 'description';
			}
			const body = s => s.trim().replace(/\u00a0/g, ' ').replace(/[\r\n]/g, '');
			if (lines(el.innerText) !== lines(expected)) return 'description';
			return body(el.textContent) === body(expected) || 'description';
		};
		if (!document.body) return false;
		if (location.hostname === 'passport.bilibili.com' || [...document.querySelectorAll('input[placeholder="请输入手机号"]')].some(visible)) return 'login';
		if ([...document.querySelectorAll('body [class*=captcha], body iframe[src*=captcha]')].some(visible)) return 'verification';
		if ([...document.querySelectorAll('[role=alert], .upload-error, .bcc-message')].some(el => visible(el) && /上传失败|投稿失败|发布失败/.test(el.innerText))) return 'rejected';
		return (` + expr + `);
	})()`
}

// 页面只用明确的返回值报告阻断原因。跨页跳转造成的脚本错误不能证明没有提交。
func pageProblem(v any) error {
	switch v {
	case "verification":
		return ErrVerification
	case "rejected":
		return ErrRejected
	case "pending":
		return ErrPendingVideos
	case "login":
		return ErrSignInRequired
	case "form":
		return ErrForm
	}
	// 只识别脚本约定的字段，未知返回值不能解锁重投。
	code, _ := v.(string)
	switch field := FormError(code); field {
	case FormTitle, FormDescriptionEditor, FormDescriptionInput, FormDescription, FormTags, FormCover, FormCategory, FormStatement:
		return field
	}
	return nil
}

// 投稿页的受控输入必须触发原生 input；隐藏或重复的编辑器不能作为填写目标。
func fillPostField(ctx context.Context, w *mygo.Window, selector, value string) error {
	script := guardedPageJS(fmt.Sprintf(`(() => {
		const selector = %s, el = field(selector);
		if (!el || !(el.isContentEditable || el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement)) return 'missing';
		const text = %s.replace(/\r\n?/g, '\n');
		if (el.isContentEditable) {
			el.focus();
			if (editorKit(el)) {
				// insertText 只在页面上暂时分行。先同步选区，再让编辑器自己接收整段纯文本。
				if (document.activeElement !== el || !document.execCommand('selectAll')) return 'description-input';
				document.dispatchEvent(new Event('selectionchange'));
				const data = new DataTransfer();
				data.setData('text/plain', text);
				const paste = new ClipboardEvent('paste', {bubbles:true, cancelable:true, clipboardData:data});
				return el.dispatchEvent(paste) ? 'description-input' : 'pasted';
			}
			window.getSelection().selectAllChildren(el);
			if (!document.execCommand('insertText', false, text)) return 'description-input';
			return checkDescription(selector, text);
		}
		setInput(el, text);
		// B 站标题只触发 input 时会保留原文件名，需在焦点内提交 change。
		if (%t) {
			el.focus();
			el.dispatchEvent(new Event('change', {bubbles:true}));
			el.blur();
		}
		return el.value === text;
	})()`, jsString(selector), jsString(value), selector == bilibiliTitle))
	v, err := w.Page().EvalContext(ctx, script)
	if err != nil || v == true {
		return err
	}
	if v == "pasted" {
		// 编辑器异步重绘，等待时只读，不重复粘贴或覆盖后续改动。
		check := fmt.Sprintf(`(() => {
			const result = checkDescription(%s, %s);
			return result === 'description' ? false : result;
		})()`, jsString(selector), jsString(value))
		err := waitJS(ctx, w, guardedPageJS(check), 3*time.Second)
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			return FormDescription
		}
		return err
	}
	if err := pageProblem(v); err != nil {
		return err
	}
	switch selector {
	case bilibiliTitle, douyinTitle:
		return FormTitle
	case bilibiliDescription, douyinDescription:
		if v == "missing" {
			return FormDescriptionEditor
		}
		return FormDescription
	}
	return ErrForm
}

// 页面重绘可能替换表单。只有脚本明确表示未点击时，才允许用户直接重试。
func clickSubmit(ctx context.Context, w *mygo.Window, script string) error {
	v, err := w.Page().EvalContext(ctx, script)
	if err != nil || v == true {
		return err
	}
	if problem := pageProblem(v); problem != nil {
		return errors.Join(ErrNotClicked, problem)
	}
	if v == false {
		return errors.Join(ErrNotClicked, ErrForm)
	}
	return errors.New("upload: no submission result")
}

// 投稿成功后 B 站会停在投递页，抖音则可能仍显示上传前的列表。
// 只有平台明确报成功或已看到本次作品时才能离开原页，否则会打断后台上传。
func publicationReadyJS(manageURL, record string) string {
	return guardedPageJS(`(() => {
		const url = location.origin + location.pathname;
		const lines = document.body.innerText.split('\n').map(s => s.trim());
		const manage = ` + jsString(manageURL) + `;
		if (manage === ` + jsString(DouyinManageURL) + `) {
			if (url !== manage || lines.some(s => s.includes('作品上传中'))) return false;
			if (lines.includes('发布成功')) return true;
		} else if (url === ` + jsString(BilibiliUploadURL) + ` && lines.includes('稿件投递成功')) {
			return true;
		}
		return ` + record + `;
	})()`)
}

func waitPublished(ctx context.Context, w *mygo.Window, manageURL string, titles []string, since time.Time, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	record := recordJS(manageURL, titles, false, since)
	if err := waitJS(ctx, w, publicationReadyJS(manageURL, record), timeout); err != nil || len(titles) == 0 || titles[0] == "" {
		return err
	}
	// 管理页可能晚几秒才收录，只重读列表，绝不重试提交。
	// 抖音在作品传完前一直显示「作品上传中」，那段时间列表里查不到；三轮就放弃
	// 会让已经投上去的作品停在待核对（实测发布后 61 秒就报超时），所以等满预算。
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if w.IsDestroyed() {
			return ErrWindowClosed
		}
		if err := w.Page().LoadURL(manageURL); err != nil {
			return err
		}
		err := waitJS(ctx, w, record, 20*time.Second)
		if err == nil {
			return nil
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
	}
}

// 管理页可能已经有同名作品。只认同一条记录里不早于这次提交的时间；
// 抖音只展示到分钟，B 站草稿有秒。无法核对时保留待核对状态。
func recordJS(manageURL string, titles []string, draft bool, since time.Time) string {
	names, _ := json.Marshal(titles)
	return guardedPageJS(fmt.Sprintf(`(() => {
		if (location.origin + location.pathname !== %s) return false;
		const lines = document.body.innerText.split('\n').map(s => s.trim()).filter(Boolean);
		const titles = %s, draft = %t, since = %d;
		const recent = line => {
			const m = /^(\d{4})[年-](\d{1,2})[月-](\d{1,2})日?\s+(\d{1,2}):(\d{2})(?::(\d{2}))?$/.exec(line);
			if (!m) return false;
			const stamp = new Date(+m[1], m[2]-1, +m[3], +m[4], +m[5], +(m[6] || 0)).getTime();
			return stamp <= Date.now() && stamp + (m[6] ? 1000 : 60000) > since;
		};
		if (location.origin === 'https://creator.douyin.com') {
			if (lines.some(s => s.includes('作品上传中'))) return false;
			if (!titles[0]) return lines.includes('发布成功');
			const matchesTitle = text => titles.includes(text) || (text && titles.includes(text.replace(/\s+/g, ' ')));
			const cards = [...document.querySelectorAll('article[class*="creator-work-card"]')];
			if (cards.length) return cards.some(card => visible(card) &&
				matchesTitle(card.querySelector('[class*="creator-work-card__title"]')?.innerText.trim()) &&
				recent(card.querySelector('[class*="creator-work-card__publish"]')?.innerText.trim()));
			return lines.some((s, i) => {
				if (!matchesTitle(s) || lines[i+1] !== '编辑作品') return false;
				let j = i+2;
				while (['设置权限','作品置顶','取消置顶','分享','删除作品'].includes(lines[j])) j++;
				return recent(lines[j]);
			});
		}
		// B 站正式稿用卡片状态样式表示审核结果，标题旁往往只有日期，没有「已发布」文字。
		const cards = [...document.querySelectorAll('.article-card')];
		if (!draft && cards.length) return cards.some(card => {
			const name = card.querySelector('.meta-title a.name');
			const date = card.querySelector('.pubdate .date');
			return visible(card) && name && date && titles.includes(name.innerText.trim()) &&
				!card.querySelector('.pubdate.is-error') && !/^(未通过|已退回|审核失败|投稿失败)/m.test(card.innerText) &&
				recent(date.innerText.trim());
		});
		const status = line => line === '已发布' || line === '审核中';
		if (draft && !lines.some(s => /^草稿(?:\s+\d+)?$/.test(s))) return false;
		return lines.some((s, i) => {
			if (!titles.includes(s)) return false;
			if (draft) return recent(lines[i+1]);
			return (status(lines[i+1]) && recent(lines[i+2])) ||
				(recent(lines[i+1]) && (status(lines[i-1]) || status(lines[i+2])));
		});
	})()`, jsString(manageURL), names, draft, since.UnixMilli()))
}

// waitJS 给单次脚本执行也传入截止时间，页面卡住时取消仍能打断等待。
func waitJS(ctx context.Context, w *mygo.Window, expr string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for ctx.Err() == nil {
		if w.IsDestroyed() {
			return ErrWindowClosed
		}
		if v, err := w.Page().EvalContext(ctx, expr); err == nil {
			if v == true {
				return nil
			}
			if err := pageProblem(v); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return ctx.Err()
}
