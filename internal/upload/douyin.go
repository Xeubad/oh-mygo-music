package upload

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo"
)

const (
	DouyinTitleLimit  = 30
	douyinUploadURL   = "https://creator.douyin.com/creator-micro/content/upload"
	douyinTitle       = `input[placeholder^="填写作品标题"]`
	douyinDescription = `div.zone-container.editor-kit-container.editor`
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
	Tags []string
	// Cover 是封面的图片文件；抖音没有封面会拒绝发布。
	Cover    string
	Progress Progress
}

// 抖音输入框按 JavaScript 的 string.length 截断，一个补充平面字符占两个 UTF-16 单元。
func DouyinTitleLength(title string) int {
	return len(utf16.Encode([]rune(title)))
}

// PublishDouyin 在给定窗口里把视频发到抖音：塞文件、进编辑页、填标题、点发布。
// 窗口可以隐藏，全程不抢焦点；调用方负责在没登录时把窗口交给听众扫码。
func PublishDouyin(ctx context.Context, w *mygo.Window, video string, post Post) error {
	if DouyinTitleLength(post.Title) > DouyinTitleLimit {
		return FormDouyinTitleLimit
	}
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
	if err := handoffFile(ctx, w, w.SetFileInputFiles, "input[type=file]", video); err != nil {
		return fmt.Errorf("upload: handing the video to douyin: %w", err)
	}

	// 编辑页出现才算真的收下了文件；之后页面还会上传一阵。
	if err := waitJS(ctx, w, guardedPageJS(`!!field(`+jsString(douyinTitle)+`)`), 3*time.Minute); err != nil {
		return fmt.Errorf("upload: douyin editor: %w", err)
	}
	if err := post.Progress.advance(ctx, Editing); err != nil {
		return err
	}

	if post.Title != "" {
		if err := fillPostField(ctx, w, douyinTitle, post.Title); err != nil {
			return fmt.Errorf("upload: douyin title: %w", err)
		}
	}
	if text := douyinDescriptionText(post); text != "" {
		if err := fillPostField(ctx, w, douyinDescription, text); err != nil {
			return fmt.Errorf("upload: douyin description: %w", err)
		}
	}
	if err := post.Progress.advance(ctx, Waiting); err != nil {
		return err
	}
	if err := waitJS(ctx, w, douyinButtonJS(post, false), 10*time.Minute); err != nil {
		return fmt.Errorf("upload: douyin publish button: %w", err)
	}
	// 预览提示在上传后才出现，只关闭这条提示，之后还要重新核对表单。
	_, _ = w.Page().EvalContext(ctx, guardedPageJS(`(() => {
		if (location.origin !== 'https://creator.douyin.com') return false;
		const tips = [...document.querySelectorAll('button')].filter(b => visible(b) && b.innerText.trim() === '我知道了' &&
			b.parentElement?.parentElement?.innerText.includes('视频预览功能'));
		if (tips.length === 1) tips[0].click();
		return true;
	})()`))
	if err := setDouyinCover(ctx, w, post, post.Progress); err != nil {
		return err
	}
	since := time.Now()
	return submitOnce(ctx, post.Progress, func() error {
		return clickSubmit(ctx, w, douyinButtonJS(post, true))
	}, func() error {
		return waitPublished(ctx, w, DouyinManageURL, douyinRecordTitles(post), since, 15*time.Minute)
	})
}

// douyinCoverDialogJS 判断封面弹窗在不在：open 为真等它出现，为假等它关上。
func douyinCoverDialogJS(open bool) string {
	if open {
		return guardedPageJS(`!!document.querySelector('.dy-creator-content-modal-content')`)
	}
	return guardedPageJS(`!document.querySelector('.dy-creator-content-modal-content')`)
}

// douyinCoverDoneJS 点封面弹窗里那个真的“完成”。弹窗里有两步，每步都靠它收下这张图。
const douyinCoverDoneJS = `(() => {
	const modal = document.querySelector('.dy-creator-content-modal-content');
	if (!modal) return false;
	const button = [...modal.querySelectorAll('button, .semi-button')].find(b => visible(b) && (b.innerText || '').trim() === '完成');
	if (!button) return false;
	button.click();
	return true;
})()`

// douyinCoverSlotsFilledJS 核对两个槽位都不再露出“选择封面”：抖音没封面就不让发布。
const douyinCoverSlotsFilledJS = `(() => {
	const slots = [...document.querySelectorAll('.coverControl-CjlzqC .cover-Jg3T4p')];
	return slots.length >= 2 && slots.every(slot => !(slot.innerText || '').includes('选择封面'));
})()`

// setDouyinCover 给竖、横两个封面槽位各传一张图：槽位打开第一步是竖封面 3:4，第二步是横封面 4:3，
// 每步都先上传再点完成。抖音没有封面会拒绝发布，所以这里设不上就当场报错，不白等一次投稿。
func setDouyinCover(ctx context.Context, w *mygo.Window, post Post, progress Progress) error {
	if post.Cover == "" {
		return nil
	}
	if err := progress(SettingCover); err != nil {
		return err
	}
	// 依次设置竖封面和横封面：两个槽位共用同一个弹窗组件，第几步看槽位。
	for i := 0; i < 2; i++ {
		if _, err := w.Page().EvalContext(ctx, guardedPageJS(fmt.Sprintf(`(() => {
			const slot = document.querySelectorAll('.coverControl-CjlzqC .cover-Jg3T4p')[%d];
			if (slot) slot.click();
			return !!slot;
		})()`, i))); err != nil {
			return err
		}
		if err := waitJS(ctx, w, douyinCoverDialogJS(true), 30*time.Second); err != nil {
			return fmt.Errorf("upload: douyin cover dialog: %w", err)
		}
		if err := handoffFile(ctx, w, w.SetFileInputFiles, ".dy-creator-content-modal-content input[type=file]", post.Cover); err != nil {
			return fmt.Errorf("upload: douyin cover image: %w", err)
		}
		// 上传后抖音要解析一次图片，完成才会把这一张记进槽位。
		time.Sleep(4 * time.Second)
		if _, err := w.Page().EvalContext(ctx, guardedPageJS(douyinCoverDoneJS)); err != nil {
			return err
		}
		if err := waitJS(ctx, w, douyinCoverDialogJS(false), 30*time.Second); err != nil {
			return fmt.Errorf("upload: douyin cover dialog stayed open: %w", err)
		}
	}
	if err := waitJS(ctx, w, douyinCoverSlotsFilledJS, 20*time.Second); err != nil {
		return fmt.Errorf("upload: douyin cover was not applied: %w", err)
	}
	return nil
}

// douyinDescriptionText 把描述和标签拼成抖音的写法：描述在前，标签是 #话题。
func douyinDescriptionText(post Post) string {
	text := strings.TrimSpace(post.Description)
	for _, tag := range post.Tags {
		tag = strings.TrimSpace(tag)
		// 已有 #音乐可视化 时仍要保留独立的 #音乐。
		if tag == "" || slices.Contains(strings.Fields(text), "#"+tag) {
			continue
		}
		text = strings.TrimSpace(text + " #" + tag)
	}
	return text
}

// 创作中心可能只显示标题，也可能把标题、简介和话题合为一行。只核对完整文案，避免前缀相同的作品串稿。
func douyinRecordTitles(post Post) []string {
	titles := []string{post.Title}
	if text := douyinDescriptionText(post); post.Title != "" && text != "" {
		titles = append(titles, strings.Join(strings.Fields(post.Title+" "+text), " "))
	}
	return titles
}

// 等待和点击时都检查标题及带话题的完整描述，避免重绘后提交默认值。
func douyinButtonJS(post Post, click bool) string {
	return guardedPageJS(fmt.Sprintf(`(() => {
		if (location.origin !== 'https://creator.douyin.com') return false;
		const shown = selector => [...document.querySelectorAll(selector)].filter(visible);
		if (shown('[class*="progress-sub"]').some(el => el.innerText.includes('上传失败'))) return 'rejected';
		// 「选择封面」在传输前就有。预览区拿到视频 ID 后才显示重新上传或更换视频。
		if (shown('[class*="uploading-container"], [class^="encoding-"]').length) return false;
		const actions = shown('[class*="preview-button"], [class*="source-change-text"]');
		if (!actions.some(el => /^(重新上传|更换视频)$/.test(el.innerText.trim()))) return false;
		const buttons = shown('button').filter(b => b.innerText.trim() === '发布');
		if (buttons.length !== 1 || buttons[0].disabled || buttons[0].getAttribute('aria-disabled') === 'true') return false;
		const title = field(%s), expected = %s;
		if (!title || (expected && title.value !== expected)) return 'title';
		const description = checkDescription(%s, %s);
		if (description !== true) return description;
		if (%t) buttons[0].click();
		return true;
	})()`, jsString(douyinTitle), jsString(post.Title), jsString(douyinDescription), jsString(douyinDescriptionText(post)), click))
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
