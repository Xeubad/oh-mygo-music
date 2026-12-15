package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// 以前拖动只更新了下方字幕，预览还在用样式库的缩略图。校准只能影响歌词，不能改掉选帧时间。
func TestVideoPreviewSeekAndCover(t *testing.T) {
	a := newTestApp()
	tr := stageVideoTestTrack()
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(lyrics.Build("[00:00]开头\n[00:14]中间\n[00:22]结尾", ""))
	a.settings.LyricsOffsetMs = 4700
	a.settings.SongLyricsOffsets = map[string]int{a.lyricTimingKey(a.pl.Current()): 200}
	a.openStageVideoExport(tr)
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	p := a.videoPreview
	p.job.out, p.job.ready = make(chan stageWebUpdate, 1), true
	p.updateScene(a)
	if err := tt.Click(T("Video preview position")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case frame := <-p.job.out:
		lines, _ := frame.scene["lines"].([]stageWebLine)
		if len(lines) != 3 || lines[1].Text != "中间" || frame.clock.Media != 15 || frame.clock.Pos != 14.8 || frame.clock.Playing {
			t.Fatalf("预览时钟或作品歌词不符 %v, %v", frame.clock, lines)
		}
	default:
		t.Fatal("拖动后没有给舞台发新时间")
	}
	for _, label := range []string{T("Tall 9:16"), "720p", T("Use Frame as Cover")} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	}
	if a.videoPreview != p || p.position.Peek() != 15 || a.stageVideoDraft.work.Versions[1].CoverAt != 15*time.Second || a.pl.Position() != 0 {
		t.Fatal("切换画幅或选帧重置了时间，或拖动影响了原曲")
	}
	p.job.options.clipStart = 15 * time.Second
	if clock := p.job.frameClock(0); clock.Pos != 14.8 || clock.Media != 15 {
		t.Fatalf("成片与预览使用了不同的校准 %v", clock)
	}
}

func videoPreviewFixture(t *testing.T) (*app, *ui.Tester, chan func()) {
	t.Helper()
	a := newTestApp()
	without(a, "isLiked")
	ch := posts(a)
	tr := stageVideoTestTrack()
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	a.volume = 0
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	t.Cleanup(out.Close)
	path := filepath.Join(t.TempDir(), "preview.wav")
	if err := os.WriteFile(path, testWAV(8000, make([]int16, 2*8000*30)), 0600); err != nil {
		t.Fatal(err)
	}
	fake(a).stream = func(id, quality string) (*music.Stream, error) {
		return &music.Stream{URL: "file:///" + filepath.ToSlash(path), Type: "wav"}, nil
	}
	a.openStageVideoExport(tr)
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	t.Cleanup(func() {
		if p := a.videoPreview; p != nil {
			p.close(a)
		}
	})
	return a, tt, ch
}

// 只有试听真正开始才让出原曲，暂停或离开后恢复它，用户在底栏的操作优先。
func TestVideoPreviewAudioHandoff(t *testing.T) {
	a, tt, ch := videoPreviewFixture(t)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(T(name)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	p := a.videoPreview
	click("Play preview")
	if !a.pl.Playing() {
		t.Fatal("音频还未准备好就暂停了原曲")
	}
	click("Video preview position")
	runPost(t, ch)
	tt.Frame()
	if p.audio == nil || !p.audio.Playing() || p.audio.Position() < 14*time.Second || a.pl.Playing() {
		t.Fatal("没有从准备过程中选择的位置试听，或两首歌同时播放")
	}
	path := p.job.audioPath
	click("Pause preview")
	if p.audio.Playing() || !a.pl.Playing() {
		t.Fatal("暂停试听没有交还播放权")
	}
	click("Play preview")
	a.pl.Seek(5 * time.Second)
	tt.Frame()
	if p.audio.Playing() || a.pl.Playing() {
		t.Fatal("用户手动定位后仍有声音")
	}
	click("Play preview")
	click("View Projects")
	settled(tt)
	if a.videoPreview != nil || a.pl.Playing() {
		t.Fatal("用户已暂停的原曲不应在退出时恢复")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("临时音频未清理 %v", err)
	}
}

// 在准备阶段取消、失败后重试，或换掉队列里的同一首歌，旧回调不能抢回原曲。
func TestVideoPreviewLateAudio(t *testing.T) {
	a, tt, ch := videoPreviewFixture(t)
	p := a.videoPreview
	play := func() {
		t.Helper()
		if err := tt.Click(T("Play preview")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	play()
	if err := tt.Click(T("Stop Preview")); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	tt.Frame()
	if !a.pl.Playing() || p.audio != nil || p.active() {
		t.Fatal("取消后仍开始了试听")
	}
	stream := fake(a).stream
	fake(a).stream = nil
	play()
	runPost(t, ch)
	tt.Frame()
	if !a.pl.Playing() || p.state.Peek() != previewFailed {
		t.Fatal("音源失败未保留原曲和重试机会")
	}
	fake(a).stream = stream
	play()
	a.pl.Cue([]music.Track{stageVideoTestTrack()})
	runPost(t, ch)
	tt.Frame()
	if !a.pl.Playing() || p.audio != nil || p.active() {
		t.Fatal("离开原队列项之后仍开始了试听")
	}
	play()
	runPost(t, ch)
	tt.Frame()
	if p.audio == nil || !p.audio.Playing() || a.pl.Playing() {
		t.Fatal("重试未启动试听")
	}
	if err := tt.Click(T("View Projects")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.videoPreview != nil || !a.pl.Playing() {
		t.Fatal("退出制作页没有恢复原曲")
	}
}

// 重开作品时底栏可能在播放别的歌，歌词重试应只访问作品的音源和歌曲。
func TestVideoPreviewLyricsRetry(t *testing.T) {
	a := newTestApp()
	without(a, "isLiked")
	ch := posts(a)
	tr := stageVideoTestTrack()
	a.pl.Cue([]music.Track{song("else", "其他歌曲")})
	a.pl.SetLyrics(lyrics.Build("[00:00]原曲", ""))
	fake(a).lyrics = func(id string) (*music.Lyrics, error) { return nil, music.ErrUnavailable }
	a.openStageVideoExport(tr)
	tt := ui.NewTester(a.view, 880, 580)
	runPost(t, ch)
	settled(tt)
	fake(a).lyrics = func(id string) (*music.Lyrics, error) {
		if id != tr.ID {
			return nil, music.ErrUnavailable
		}
		return &music.Lyrics{LRC: "[00:00]作品"}, nil
	}
	if err := tt.Click(T("Lyrics unavailable · Retry")); err != nil {
		t.Fatal(err)
	}
	runPost(t, ch)
	tt.Frame()
	lines, _ := a.pl.Lyrics()
	if a.videoPreview.line() != "作品" || len(lines) != 1 || lines[0].Text != "原曲" {
		t.Fatal("重试使用了错误的歌词，或改动了原曲")
	}
}

// 缺失的音源不能用底栏音源替代，即使它们有同编号的歌曲。
func TestVideoPreviewMissingSource(t *testing.T) {
	a := newTestApp()
	tr := stageVideoTestTrack()
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(lyrics.Build("[00:00]其他录音", ""))
	tr.Source = "removed"
	a.openStageVideoExport(tr)
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	if p := a.videoPreview; p.job.src != nil || len(p.lines) > 0 {
		t.Fatal("旧作品借用了另一音源的同号歌曲")
	}
	if err := tt.Click(T("Play preview")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.videoPreview.state.Peek() != previewFailed {
		t.Fatal("缺少音源时应原位提示试听失败")
	}
}

// 选段用整曲时间，空格控制正在编辑的预览，换画幅时继续使用同一个试听播放器。
func TestVideoPreviewClipLoop(t *testing.T) {
	a, tt, ch := videoPreviewFixture(t)
	p := a.videoPreview
	if err := tt.Click(T("Clip")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	r, ok := tt.Find(T("Clip Range:"))
	if !ok {
		t.Fatal("无法调整选段")
	}
	tt.Drag(ui.Point{X: r.X + 10, Y: r.Y + 10}, ui.Point{X: r.X + r.W*.25, Y: r.Y + 10})
	settled(tt)
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !p.active() || !a.pl.Playing() {
		t.Fatal("空格直接操作了底栏原曲")
	}
	runPost(t, ch)
	tt.Frame()
	if p.audio == nil || p.audio.Position() < 5*time.Second || !p.audio.Playing() || !p.loop {
		t.Fatal("试听没有从选段开始")
	}
	clip := p.audio
	// 在解码器停止的边界驱动一次时钟，避免等待真实音频设备播放完整个片段。
	clip.Pause()
	p.tick(a)
	if !clip.Playing() || p.position.Peek() != p.start.Seconds() || a.pl.Playing() {
		t.Fatal("片段结束没有回到选段开头")
	}
	if err := tt.Click(T("Tall 9:16")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.videoPreview != p || p.audio != clip || p.loop || p.start != 0 || !clip.Playing() {
		t.Fatal("切换到竖版整曲后试听没有同步切换")
	}
	clip.Pause()
	p.tick(a)
	if p.active() || p.position.Peek() != p.end.Seconds() || !a.pl.Playing() {
		t.Fatal("整曲结束后没有停在末尾并交还原曲")
	}
}
