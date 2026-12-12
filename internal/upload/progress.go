package upload

import (
	"context"
	"errors"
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
		if (!document.body) return false;
		if (location.hostname === 'passport.bilibili.com' || [...document.querySelectorAll('input[placeholder="请输入手机号"]')].some(visible)) return 'login';
		if ([...document.querySelectorAll('body [class*=captcha], body iframe[src*=captcha]')].some(visible)) return 'verification';
		if ([...document.querySelectorAll('[role=alert], .upload-error, .bcc-message')].some(el => visible(el) && /上传失败|投稿失败|发布失败/.test(el.innerText))) return 'rejected';
		return (` + expr + `);
	})()`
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
			switch v {
			case true:
				return nil
			case "verification":
				return ErrVerification
			case "rejected":
				return ErrRejected
			case "pending":
				return ErrPendingVideos
			case "login":
				return ErrSignInRequired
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
