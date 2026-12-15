package app

import (
	"embed"
	"image/jpeg"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// 用 TestFoliaEmbeddedFrames 的自写歌词样例截取静帧，打开面板时不用并行启动各个渲染器。
//
//go:embed stagepreviews/*.jpg stagepreviews/motion/*.jpg
var stagePreviewFiles embed.FS

const (
	stagePreviewDelay = 280 * time.Millisecond
	stagePreviewFPS   = 12
	stagePreviewTileW = 160
	stagePreviewTileH = 90
)

type stagePreviewMotion struct {
	candidate string
	from      time.Time
	strip     *ui.Bitmap
	src       ui.Rect
}

// 播放原舞台样例的帧图，只解码当前候选；整个面板最多保留一张动态预览。
func (m *stagePreviewMotion) frame(candidate string) time.Duration {
	c := ui.Current()
	if candidate != m.candidate {
		*m = stagePreviewMotion{candidate: candidate, from: c.Now().Add(stagePreviewDelay)}
	}
	if candidate == "" {
		return 0
	}
	if remain := m.from.Sub(c.Now()); remain > 0 {
		return remain
	}
	if m.strip == nil {
		// 模组样式的 ID 带冒号，和静帧一样换成短横线再找文件。
		file, err := stagePreviewFiles.Open("stagepreviews/motion/" + strings.ReplaceAll(candidate, ":", "-") + ".jpg")
		if err != nil {
			return 0
		}
		img, err := jpeg.Decode(file)
		file.Close()
		if err != nil || img.Bounds().Dx() != stagePreviewTileW || img.Bounds().Dy() == 0 || img.Bounds().Dy()%stagePreviewTileH != 0 {
			return 0
		}
		m.strip = ui.NewBitmap(img)
	}
	_, h := m.strip.Size()
	frameStep := time.Second / stagePreviewFPS
	frame := min(int(c.Now().Sub(m.from)/frameStep), h/stagePreviewTileH-1)
	m.src = ui.Rect{Y: float32(frame * stagePreviewTileH), W: stagePreviewTileW, H: stagePreviewTileH}
	if frame < h/stagePreviewTileH-1 {
		return m.from.Add(time.Duration(frame+1) * frameStep).Sub(c.Now())
	}
	return 0
}

// 候选变化会重置停留时间；隐藏、减少动态效果或卸载时释放旧帧与预约。
func watchStagePreview(m *stagePreviewMotion, keyboard *ui.Signal[bool], hovered, focused *ui.Signal[string]) *ui.Signal[stagePreviewMotion] {
	c := ui.Current()
	frame := ui.NewSignal(stagePreviewMotion{})
	watchTimer(func() string {
		if c.Preferences().ReduceMotion || c.WindowHidden().Get() {
			return ""
		}
		if keyboard.Get() {
			return focused.Get()
		}
		return hovered.Get()
	}, func(candidate string) time.Duration {
		wait := m.frame(candidate)
		frame.Set(*m)
		return wait
	})
	ui.OnCleanup(func() { *m = stagePreviewMotion{} })
	return frame
}
