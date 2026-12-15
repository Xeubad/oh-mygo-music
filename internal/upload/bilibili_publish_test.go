//go:build windows

package upload

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// 仅显式指定样片和公开发布开关时运行，避免误发本机的其他视频。
func TestBilibiliPublish(t *testing.T) {
	if os.Getenv("MYGO_E2E") != "1" || os.Getenv("MM_BILI_PUBLISH") != "1" {
		t.Skip("set MYGO_E2E=1 MM_BILI_PUBLISH=1 and MM_BILI_SAMPLE to publish")
	}
	sample := os.Getenv("MM_BILI_SAMPLE")
	if sample == "" {
		t.Fatal("set MM_BILI_SAMPLE to the authorized video")
	}
	title := os.Getenv("MM_BILI_TITLE")
	if title == "" {
		title = "律动视频投稿测试"
	}

	w := mygo.NewWindow(mygo.WindowOptions{
		Width: 1180, Height: 900, Hidden: true,
		Page: mygo.PageOptions{BackgroundThrottling: mygo.ThrottlingOff},
	})
	defer w.Destroy()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Minute)
	defer cancel()
	post := BilibiliPost{
		Video:       sample,
		Title:       title,
		Tags:        []string{"音乐"},
		Cover:       os.Getenv("MM_BILI_COVER_IMAGE"),
		Description: "自动化投稿链路测试，请忽略。",
	}
	if post.Cover == "" {
		t.Fatal("set MM_BILI_COVER_IMAGE to the authorized cover")
	}
	post.Progress = func(step Step) error {
		t.Logf("step: %s", step)
		return nil
	}
	if err := PublishBilibili(ctx, w, post); err != nil {
		t.Fatal(err)
	}
	t.Log("published")
}
