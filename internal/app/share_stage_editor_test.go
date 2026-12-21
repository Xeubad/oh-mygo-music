package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 分享流光时曾用对外的空 ID 查找参数，漏掉播放器按 classic 保存的调节。
func TestShareStageClassicTuning(t *testing.T) {
	a := newTestApp()
	a.settings.StageStyle = "classic"
	a.settings.StageBackground = "url"
	a.settings.StageTunings = map[string]json.RawMessage{
		"classic": json.RawMessage(`{"blur":0.3}`),
		"bg:url":  json.RawMessage(`{"url":"https://private.example"}`),
	}
	look := a.shareStageFor(&music.Track{ID: "classic", Source: "fake"})
	if look.Style != "" || string(look.Tuning) != `{"blur":0.3}` || look.Bg != "latent" || len(look.BgTuning) != 0 {
		t.Fatalf("unexpected public stage snapshot: %+v", look)
	}
}

// 分享尚未播放的曲目也不能触发全局随机样式分配。
func TestShareStageDoesNotAssignRandomStyle(t *testing.T) {
	a := newTestApp()
	a.settings.StageRandom = true
	a.settings.StageFavorites = map[string]bool{"partita": true}
	look := a.shareStageFor(&music.Track{ID: "not-played", Source: "fake"})
	if look.Style != "partita" || len(a.settings.StageAssignments) != 0 {
		t.Fatalf("style %q changed player assignments: %v", look.Style, a.settings.StageAssignments)
	}
}

func shareDesignTester(a *app) *ui.Tester {
	a.sharing = &shareDraft{open: ui.NewSignal(true), track: song("draft", "Night"), loading: true}
	tt := ui.NewTester(func() {
		a.pal = paletteFor(ui.Current().Theme())
		a.shareDialog()
	}, 1200, 850)
	tt.Frame()
	return tt
}

func chooseShareDesign(t *testing.T, tt *ui.Tester, labels ...string) {
	t.Helper()
	for _, label := range append([]string{"Design Stage"}, labels...) {
		if err := tt.Click(T(label)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
}

// 更换样式和调参只更新这份分享，恢复时应重新读取播放器配置。
func TestShareStageEditIsLocal(t *testing.T) {
	a := newTestApp()
	a.settings.StageStyle = "classic"
	a.settings.StageWaveStyle = "prism"
	a.settings.StageDisableNoLyricsWave = true
	a.settings.StageIntensity, a.settings.StageLanguage = "lively", "translation"
	a.settings.StageFontScale, a.settings.StageBeatMode = .84, "cached"
	a.settings.StageTunings = map[string]json.RawMessage{"fume": json.RawMessage(`{"cameraSpeed":1.2}`)}
	tt := shareDesignTester(a)
	d := a.sharing
	chooseShareDesign(t, tt, "Stage Style", "Scenes", "Fume")
	if d.stage == nil || d.stage.Style != "fume" || d.stage.Intensity != "lively" || d.stage.Language != "translation" || d.stage.FontScale != .84 || d.stage.BeatMode != "cached" || d.stage.WaveStyle != "prism" || !d.stage.DisableNoLyricsWave {
		t.Fatalf("wrong draft settings: %+v", d.stage)
	}
	chooseShareDesign(t, tt, "Camera: Smooth")
	chooseShareDesign(t, tt, "Auto wave when no lyrics")
	chooseShareDesign(t, tt, "Instrumental Wave", "Sonic Halo")
	if d.stage.DisableNoLyricsWave || d.stage.WaveStyle != "halo" || d.onlineRevision != 4 || d.renderSerial != 4 || string(d.stage.Tuning) != `{"cameraSpeed":1.2,"cameraTrackingMode":"stepped"}` {
		t.Fatalf("draft did not apply edits: %+v, revision %d, render %d", d.stage, d.onlineRevision, d.renderSerial)
	}
	if a.settings.StageStyle != "classic" || string(a.settings.StageTunings["fume"]) != `{"cameraSpeed":1.2}` || !a.settings.StageDisableNoLyricsWave || a.settings.StageWaveStyle != "prism" {
		t.Fatal("sharing changed the player")
	}
	a.settings.StageStyle = "partita"
	chooseShareDesign(t, tt, "Restore Player Settings")
	metadata, err := a.onlineShareMetadata(d)
	if err != nil || d.stage != nil || metadata.StageStyle != "partita" || metadata.StageWaveStyle != "prism" || !metadata.StageDisableNoLyricsWave || d.onlineRevision != 5 {
		t.Fatalf("restore did not use the current player: %+v", d.stage)
	}
}

// 更换封面后再次选择损坏或超限的图片，应保留上次成功的草稿和原曲封面。
func TestShareStageChangeCover(t *testing.T) {
	a := newTestApp()
	posted := posts(a)
	tt := shareDesignTester(a)
	d := a.sharing
	d.track.Album.ImageURL = "https://example.org/original"
	path := filepath.Join(t.TempDir(), "cover.png")
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 24, 32))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	old := pickShareCover
	defer func() { pickShareCover = old }()
	pickShareCover = func(mygo.OpenDialogOptions) ([]string, error) { return []string{path}, nil }
	chooseShareDesign(t, tt, "Change Cover…")
	runPost(t, posted)
	tt.Frame()
	if !d.coverChanged || d.cover == nil || d.cover.Bounds().Size() != image.Pt(24, 32) || d.track.Album.ImageURL != "https://example.org/original" || d.onlineRevision != 1 {
		t.Fatal("selected image not applied to the draft alone")
	}
	cover := d.cover
	// 先在有效的 PNG 后补大文件，确认体积限制生效，而不是把解码失败当成超限。
	for _, size := range []int64{11 << 20, 1} {
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
		d.status = ""
		chooseShareDesign(t, tt, "Change Cover…")
		runPost(t, posted)
		tt.Frame()
		if d.status == "" || d.cover != cover || d.onlineRevision != 1 || d.coverLoading {
			t.Fatalf("invalid cover (%d bytes) changed draft or failed silently", size)
		}
	}
}

// 分享背景的细调不能覆盖已有的额外参数或播放器中的原始设置。
func TestShareStageEditBackground(t *testing.T) {
	a := newTestApp()
	a.settings.StageBackground = "url"
	a.settings.StageTunings = map[string]json.RawMessage{"bg:common": json.RawMessage(`{"disableVignette":true}`)}
	tt := shareDesignTester(a)
	chooseShareDesign(t, tt, "Stage background", "Common")
	chooseShareDesign(t, tt, "Cover opacity", "25%")
	d := a.sharing
	if d.stage.Bg != "common" || string(d.stage.BgTuning) != `{"disableVignette":true,"opacity":0.25}` || a.settings.StageBackground != "url" || string(a.settings.StageTunings["bg:common"]) != `{"disableVignette":true}` {
		t.Fatalf("unexpected edited background: %q %s", d.stage.Bg, d.stage.BgTuning)
	}
}

// 展开分享舞台菜单，目视检查嵌套选项与分享面板的相对位置。
func TestShareStageMenuFrame(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip("set MM_FRAMES for visual acceptance")
	}
	a := newTestApp()
	a.settings.StageStyle = "partita"
	a.settings.StageBackground = "common"
	tt := shareDesignTester(a)
	chooseShareDesign(t, tt, "Stage Style", "Scenes")
	settled(tt)
	saveFrame(t, dir, "share-stage-menu.png", tt.Image())
}
