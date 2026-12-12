package upload

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	douyinUploadURL = "https://creator.douyin.com/creator-micro/content/upload"
	// 发布成功后抖音停在这里，作品按最新发布排在最前。
	DouyinManageURL = "https://creator.douyin.com/creator-micro/content/manage"
)

// ErrSignInRequired 表示页面停在登录卡片上，需要听众先扫码。
var ErrSignInRequired = errors.New("upload: douyin is not signed in")

// Post 是一次投稿要填的东西。标题为空就保留页面的默认值。
type Post struct {
	Title string
	// Description 是作品描述；标签按抖音的写法接在后面成为 #话题。
	Description string
	// Tags 是预设里拆好的标签，投稿时写成 #标签 拼进描述。
	Tags     []string
	Progress Progress
}

// PublishDouyin 在给定窗口里把视频发到抖音：塞文件、进编辑页、填标题、点发布。
// 窗口可以隐藏，全程不抢焦点；调用方负责在没登录时把窗口交给听众扫码。
func PublishDouyin(ctx context.Context, w *mygo.Window, video string, post Post) error {
	if err := post.Progress.advance(ctx, Checking); err != nil {
		return err
	}
	if err := w.Page().LoadURL(douyinUploadURL); err != nil {
		return err
	}
	if err := waitDouyinUploadPage(ctx, w); err != nil {
		return err
	}

	if err := post.Progress.advance(ctx, Transferring); err != nil {
		return err
	}
	if err := setFile(ctx, w, "input[type=file]", video); err != nil {
		return fmt.Errorf("upload: handing the video to douyin: %w", err)
	}

	// 编辑页出现才算真的收下了文件；之后页面还会上传一阵。
	if err := waitJS(ctx, w, guardedPageJS(`document.querySelector('input[placeholder^="填写作品标题"]') !== null`), 3*time.Minute); err != nil {
		return fmt.Errorf("upload: douyin editor: %w", err)
	}
	if err := post.Progress.advance(ctx, Editing); err != nil {
		return err
	}
	// 上传完会弹「视频预览功能」气泡，不关掉会挡住后面的点击。
	_, _ = w.Page().EvalContext(ctx, `(() => {
		const tip = [...document.querySelectorAll('button')].find(b => (b.innerText || '').trim() === '我知道了');
		if (tip) tip.click();
		return true;
	})()`)

	if post.Title != "" {
		// React 的受控输入只认原生 setter 再派发 input，直接改 value 不会同步。
		if v, err := w.Page().EvalContext(ctx, fmt.Sprintf(`(() => {
			const el = document.querySelector('input[placeholder^="填写作品标题"]');
			if (!el) return false;
			const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
			setter.call(el, %s);
			el.dispatchEvent(new Event('input', { bubbles: true }));
			return el.value === %s;
		})()`, jsString(post.Title), jsString(post.Title))); err != nil || v != true {
			return fmt.Errorf("upload: douyin title: %w", ErrForm)
		}
	}
	if text := douyinDescriptionText(post); text != "" {
		if err := setDouyinDescription(ctx, w, text); err != nil {
			return fmt.Errorf("upload: douyin description: %w: %w", ErrForm, err)
		}
	}
	if err := post.Progress.advance(ctx, Waiting); err != nil {
		return err
	}
	// 同一段校验在等待和点击时各执行一次，重复或禁用的发布按钮不能触发提交。
	button := func(click bool) string {
		return guardedPageJS(fmt.Sprintf(`(() => {
		if (location.origin !== 'https://creator.douyin.com') return false;
		const title = document.querySelector('input[placeholder^="填写作品标题"]');
		if (!title || (%[1]s && title.value !== %[1]s)) return false;
		const buttons = [...document.querySelectorAll('button')].filter(b => b.offsetHeight && b.innerText.trim() === '发布');
		if (buttons.length !== 1 || buttons[0].disabled || buttons[0].getAttribute('aria-disabled') === 'true') return false;
		if (%[2]t) buttons[0].click();
		return true;
	})()`, jsString(post.Title), click))
	}
	if err := waitJS(ctx, w, button(false), 10*time.Minute); err != nil {
		return fmt.Errorf("upload: douyin publish button: %w", err)
	}
	return submitOnce(ctx, post.Progress, func() error {
		v, err := w.Page().EvalContext(ctx, button(true))
		if err != nil {
			return err
		}
		if v != true {
			return ErrForm
		}
		return nil
	}, func() error {
		// 作品管理页也可能在后台传输，不能提前销毁窗口。
		return waitJS(ctx, w, guardedPageJS(fmt.Sprintf(`location.origin + location.pathname === %s &&
			!document.body.innerText.includes('作品上传中') &&
			(%s ? document.body.innerText.split('\n').some(s => s.trim() === %s) : document.body.innerText.includes('发布成功'))`,
			jsString(DouyinManageURL), jsString(post.Title), jsString(post.Title))), 15*time.Minute)
	})
}

// douyinDescriptionText 把描述和标签拼成抖音的写法：描述在前，标签是 #话题。
func douyinDescriptionText(post Post) string {
	text := strings.TrimSpace(post.Description)
	for _, tag := range post.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || strings.Contains(text, "#"+tag) {
			continue
		}
		text = strings.TrimSpace(text + " #" + tag)
	}
	return text
}

// setDouyinDescription 填作品描述。编辑器的初始文案是标题，先全选再输入替换。
func setDouyinDescription(ctx context.Context, w *mygo.Window, text string) error {
	v, err := w.Page().EvalContext(ctx, fmt.Sprintf(`(() => {
		const el = document.querySelector('div.zone-container.editor-kit-container.editor') ||
			[...document.querySelectorAll('div[contenteditable="true"]')].find(d => d.offsetHeight > 40);
		if (!el) return false;
		el.focus();
		const sel = window.getSelection();
		const range = document.createRange();
		range.selectNodeContents(el);
		sel.removeAllRanges();
		sel.addRange(range);
		if (!document.execCommand('insertText', false, %s)) {
			el.textContent = %s;
			el.dispatchEvent(new Event('input', { bubbles: true }));
		}
		return el.innerText.trim() === %s;
	})()`, jsString(text), jsString(text), jsString(text)))
	if err != nil {
		return err
	}
	if v != true {
		return errors.New("the description box was not found")
	}
	return nil
}

// DouyinSignedIn 和投稿共用登录判据，加载失败不能当作已退出登录。
func DouyinSignedIn(ctx context.Context, w *mygo.Window) (bool, error) {
	if err := w.Page().LoadURL(douyinUploadURL); err != nil {
		return false, err
	}
	err := waitDouyinUploadPage(ctx, w)
	if errors.Is(err, ErrSignInRequired) {
		return false, nil
	}
	return err == nil, err
}

func waitDouyinUploadPage(ctx context.Context, w *mygo.Window) error {
	return waitJS(ctx, w, guardedPageJS(`location.origin === 'https://creator.douyin.com' && !!document.querySelector('input[type=file]')`), 2*time.Minute)
}
