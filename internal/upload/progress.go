package upload

import (
	"context"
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
		const matchesDescription = (selector, text) => {
			if (!text) return true;
			const el = field(selector);
			return !!el && (el.value ?? el.innerText).trim() === text.replace(/\r\n/g, '\n').trim();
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
	return nil
}

// 投稿页的受控输入必须触发原生 input；隐藏或重复的编辑器不能作为填写目标。
func fillPostField(ctx context.Context, w *mygo.Window, selector, value string) error {
	script := guardedPageJS(fmt.Sprintf(`(() => {
		const el = field(%s);
		if (!el) return 'form';
		const text = %s.replace(/\r\n/g, '\n');
		if (el.isContentEditable) {
			el.focus();
			window.getSelection().selectAllChildren(el);
			if (!document.execCommand('insertText', false, text)) return 'form';
			return el.innerText.trim() === text.trim();
		}
		const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
		Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, text);
		el.dispatchEvent(new Event('input', {bubbles:true}));
		return el.value === text;
	})()`, jsString(selector), jsString(value)))
	v, err := w.Page().EvalContext(ctx, script)
	if err != nil || v == true {
		return err
	}
	if err := pageProblem(v); err != nil {
		return err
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
