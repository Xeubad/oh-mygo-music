//go:build windows

package upload

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// 公开发布测试要指定样片，避免误发其他文件。
func TestDouyinPublish(t *testing.T) {
	if os.Getenv("MYGO_E2E") != "1" || os.Getenv("MM_DOUYIN_PUBLISH") != "1" {
		t.Skip("set MYGO_E2E=1 MM_DOUYIN_PUBLISH=1 and MM_DOUYIN_SAMPLE to publish")
	}
	sample := os.Getenv("MM_DOUYIN_SAMPLE")
	if sample == "" {
		t.Fatal("set MM_DOUYIN_SAMPLE to the authorized video")
	}
	title := os.Getenv("MM_DOUYIN_TITLE")
	if title == "" {
		title = "律动视频发布测试"
	}

	w := mygo.NewWindow(mygo.WindowOptions{
		Width: 1180, Height: 900, Hidden: true,
		Page: mygo.PageOptions{BackgroundThrottling: mygo.ThrottlingOff},
	})
	defer w.Destroy()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Minute)
	defer cancel()
	post := Post{Title: title, Progress: func(step Step) error {
		t.Logf("step: %s", step)
		return nil
	}}
	if err := PublishDouyin(ctx, w, sample, post); err != nil {
		t.Fatal(err)
	}
	t.Log("published")
}
