package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 内置品牌 Logo 覆盖网易云、汽水、哔哩哔哩常见插件 ID 与名称，避免回退为单字方块。
func TestSourceMarkForBuiltInPlatforms(t *testing.T) {
	cases := []struct {
		id   string
		name string
		want string
	}{
		{"netease", "NetEase", "netease"},
		{"custom-source", "网易云音乐", "netease"},
		{"qishui-app-login", "汽水音乐", "qishui"},
		{"soda", "Soda Music", "qishui"},
		{"bilibili", "Bilibili", "bilibili"},
		{"bili-source", "哔哩哔哩", "bilibili"},
	}
	for _, tc := range cases {
		src := newFakeSource(tc.id)
		src.info.Name = tc.name
		lib := &library{id: tc.id, src: src}
		got := sourceMarkFor(lib)
		if got == nil || got != sourceMarks[tc.want] {
			t.Errorf("sourceMarkFor(%q, %q) = %v, want %q bitmap", tc.id, tc.name, got, tc.want)
		}
	}
}

// macOS 下隐藏侧栏的制作律动视频页必须让返回按钮避开系统红绿灯区域。
func TestPageTopAvoidsMacOSTrafficLightsOnVideoWorkspace(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageVideoEditor, id: "missing"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetTitleBar(ui.TitleBar{Height: buttonsHeight, Left: 78})
	tt.Frame()
	back, ok := tt.Find(T("Back"))
	if !ok {
		t.Fatal("Back button not found on video editor page")
	}
	if back.X < 90 {
		t.Fatalf("Back button X=%v overlaps macOS traffic lights (Left=78)", back.X)
	}
}

// 删除视频作品时清理私有封面并默认保留导出成品，勾选时一并删除，进行中作品禁止删除。
func TestDeleteVideoWork(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp()
	a.videoWorkPath = filepath.Join(dir, "video-works.json")
	tr := song("v1", "Demo Song")
	tr.Duration = 60_000
	w := a.newVideoWork(a.stageVideoDraftFor(tr, false))
	mp4 := filepath.Join(dir, "exported.mp4")
	if err := os.WriteFile(mp4, []byte("mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	cover := a.videoCoverPath(w, false)
	if err := os.MkdirAll(filepath.Dir(cover), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cover, []byte("jpg"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.Versions[0].State = videoReady
	w.Versions[0].Output = mp4
	w.Versions[0].Size = 3

	// 进行中作品禁止删除。
	w.Versions[1].State = videoRunning
	if a.deleteVideoWork(w, false) {
		t.Fatal("deleted a busy video work")
	}
	w.Versions[1].State = videoDraft

	// 默认保留用户已导出的 mp4，清理私有封面缓存。
	if !a.deleteVideoWork(w, false) {
		t.Fatal("expected deleteVideoWork to succeed")
	}
	if len(a.videoWorks) != 0 {
		t.Fatal("video work still listed after deletion")
	}
	if _, err := os.Stat(cover); !os.IsNotExist(err) {
		t.Fatal("private cover cache was not removed")
	}
	if _, err := os.Stat(mp4); err != nil {
		t.Fatalf("exported mp4 should be preserved by default: %v", err)
	}

	// 勾选删除文件时应一并删除 mp4。
	w2 := a.newVideoWork(a.stageVideoDraftFor(tr, false))
	w2.Versions[0].State = videoReady
	w2.Versions[0].Output = mp4
	w2.Versions[0].Size = 3
	if !a.deleteVideoWork(w2, true) {
		t.Fatal("expected deleteVideoWork(removeFiles=true) to succeed")
	}
	if _, err := os.Stat(mp4); !os.IsNotExist(err) {
		t.Fatal("exported mp4 was not removed when removeFiles=true")
	}
}

// 舞台消息单槽合并信箱保留歌词与最新样式/时钟，且快速切换后首帧 presented 不被旧样式名丢弃。
func TestStageWebConflatesUpdatesAndAcceptsPresentedAfterStyleSwitch(t *testing.T) {
	a := newTestApp()
	tr := song("s1", "Track")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	s := &a.stageWeb
	s.open, s.ready, s.view = true, true, &mygo.WebView{}
	s.track, s.epoch = a.pl.Current(), 3
	s.last.style = "hanabi"
	s.outNotify = make(chan struct{}, 1)

	a.enqueueStageWebUpdate(stageWebUpdate{
		scene: map[string]any{"mode": "fume", "lines": []string{"L1"}},
		clock: stageWebClock{Epoch: 3, Pos: 1},
	})
	a.enqueueStageWebUpdate(stageWebUpdate{
		scene: map[string]any{"mode": "hanabi"},
		clock: stageWebClock{Epoch: 3, Pos: 2},
	})
	got, ok := a.popStageWebUpdate()
	if !ok {
		t.Fatal("expected merged stage update")
	}
	if got.scene["mode"] != "hanabi" || got.scene["lines"] == nil || got.clock.Pos != 2 {
		t.Fatalf("unexpected merged update: %+v", got)
	}

	// 连续切换样式时，前序样式的首帧回调仍应解除加载遮罩。
	a.stageWebAction("presented", 3, []byte(`"fume"`))
	if !s.presented {
		t.Fatal("presented callback from previous style left loading overlay stuck")
	}
}
