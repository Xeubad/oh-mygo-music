package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

type remoteSwitchFailure struct{ *remoteSleepSource }

func (s remoteSwitchFailure) RemotePlay([]string, int, int64) error { return music.ErrUnavailable }

// 远端开播请求报错并不保证设备已停止，暂停失败时界面须提示检查原播放器且保留队列。
func TestPlaybackSwitchReportsRemotePauseFailure(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	a.pl = player.New(a.post)
	a.pl.Changed = a.syncPlayer
	a.pl.Source = a.sourceByID
	remote := remoteSwitchFailure{&remoteSleepSource{fakeSource: newFakeSource("remote"), pauseErr: music.ErrUnavailable}}
	remote.info.Playback = music.PlaybackRemote
	addFake(a, remote)
	path, err := filepath.Abs("../player/testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	candidate := song("alternate", "Alternative")
	candidate.Source = "fake"
	fake(a).stream = func(string, string) (*music.Stream, error) {
		return &music.Stream{URL: "file:///" + filepath.ToSlash(path), Type: "mp3"}, nil
	}
	original := music.Track{ID: "original", Source: "remote", Name: "Original"}
	a.pl.PlayQueue([]music.Track{original}, 0)
	until(t, ch, func() bool { return a.pl.Err() != "" })
	fb, pos := a.pl.Feedback(), a.pl.Position()
	a.playbackSwitch = &playbackSwitchDialog{failure: fb, search: crossSearch{groups: []*crossGroup{{
		lib: a.library, epoch: a.library.pageEpoch, res: music.SearchResult{Tracks: []music.Track{candidate}},
	}}}}
	shownToast := ""
	tt := ui.NewTester(func() {
		c := ui.Current()
		a.pal = paletteFor(c.Theme())
		a.playbackSwitchView()
		if a.toast != "" && a.toast != shownToast {
			c.Toast(a.toast)
			shownToast = a.toast
		}
	}, 920, 480)
	tt.Frame()
	if err := tt.Click("Alternative · fake · 3:20"); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool { return a.toast != T("Switching source…") })
	if a.toast != T("Couldn't confirm the original source stopped. Pause it and try switching again.") ||
		a.pl.Current().ID != original.ID || a.pl.Position() != pos || a.pl.Feedback() != fb || a.pl.Queue()[0].ID != original.ID {
		t.Fatal("暂停失败未明确提示，或覆盖了原曲状态")
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond) // 等待现有 Toast 入场，截图检查完整提示是否可读。
	tt.Frame()
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "playback-switch-remote-pause-failure.png", tt.Image())
	}
}

// 搜索结果排入界面回调后切到同一来源的另一首失败曲，旧结果仍不能进入弹窗。
func TestPlaybackSwitchDiscardsSearchAfterJump(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	a.pl = player.New(a.post)
	a.pl.Changed = a.syncPlayer
	a.pl.Source = a.sourceByID
	first, next := song("a", "Track A"), song("b", "Track B")
	first.Source, next.Source = "fake", "fake"
	fake(a).stream = func(_, _ string) (*music.Stream, error) { return nil, music.ErrUnavailable }
	alternate := newFakeSource("Other source")
	alternate.search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
		return &music.SearchResult{Tracks: []music.Track{song("a-live", "Track A (Live)")}}, nil
	}
	addFake(a, alternate)
	a.pl.Restore(player.Session{Queue: []music.Track{first, next}, Order: []int{0, 1}})
	until(t, ch, func() bool {
		_, lyricsLoaded := a.pl.Lyrics()
		return lyricsLoaded && a.pl.Err() != ""
	})
	tt := ui.NewTester(func() {
		c := ui.Current()
		a.pal = paletteFor(c.Theme())
		a.playerBar()
		a.playbackSwitchView()
	}, 920, 480)
	tt.Frame()
	if err := tt.Click(T("Switch source")); err != nil {
		t.Fatal(err)
	}
	d := a.playbackSwitch
	if d == nil || len(d.search.groups) != 1 {
		t.Fatal("cross-source search did not start")
	}
	applySearch := wait(t, ch, "alternative search callback")
	a.pl.JumpQueued(a.pl.QueueEntryID(1))
	until(t, ch, func() bool { return a.pl.Err() != "" })
	applySearch() // 不先重绘，让旧弹窗仍存在，直接检验异步结果的目标校验。
	if a.pl.Current().ID != next.ID || len(d.search.groups[0].res.Tracks) != 0 {
		t.Fatal("切歌后仍处理了原曲的换源候选")
	}
	tt.Frame()
	if a.playbackSwitch != nil {
		t.Fatal("切歌没有关闭旧曲的换源弹窗")
	}
}

// 跨平台合唱名单顺序和分隔符可以不同，但不能只靠歌名匹配另一组艺人。
func TestPlaybackSwitchArtistCredits(t *testing.T) {
	a := newTestApp()
	d := playbackSwitchDialog{title: "夜空", artist: "甲, 乙"}
	g := &crossGroup{lib: a.library}
	g.res.Tracks = []music.Track{song("same", "夜空", "乙 / 甲"), song("other", "夜空", "甲", "丙")}
	for i := range g.res.Tracks {
		g.res.Tracks[i].Source = g.lib.id
	}
	if got := d.candidates(g); len(got) != 1 || got[0].ID != "same" {
		t.Fatalf("wrong candidates for reordered artist credits: %+v", got)
	}
}

// 底栏换源不能把原始搜索结果中的无关曲目、重复项和空分组直接列出来。
func TestPlaybackSwitchFiltersSearchResults(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	a.pl = player.New(a.post)
	a.pl.Changed = a.syncPlayer
	a.pl.Source = a.sourceByID
	original := song("original", "Northern Lights", "Polar Lights")
	original.Source = "fake"
	fake(a).stream = func(_, _ string) (*music.Stream, error) { return nil, music.ErrUnavailable }
	alternate := newFakeSource("Other source")
	alternate.search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
		exact := song("exact", original.Name, "Polar Lights")
		duplicate, blocked := exact, exact
		duplicate.Album.Name = "Duplicate"
		blocked.ID, blocked.Album.Name, blocked.Unavailable = "blocked", "Blocked", true
		return &music.SearchResult{Tracks: []music.Track{
			song("noise", "Unrelated", "Polar Lights"),
			song("cover", original.Name, "Someone Else"),
			song("unknown", original.Name),
			song("suffix", "Northern Lights (Part Two)", "Polar Lights"),
			song("live", "Northern Lights (Live)", "Polar Lights"),
			exact, duplicate, blocked,
		}}, nil
	}
	empty := newFakeSource("Empty source")
	empty.search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
		return &music.SearchResult{Tracks: []music.Track{song("noise", "Noise")}}, nil
	}
	addFake(a, alternate)
	addFake(a, empty)
	a.pl.Restore(player.Session{Queue: []music.Track{original}, Order: []int{0}})
	until(t, ch, func() bool { return a.pl.Err() != "" })
	tt := ui.NewTester(func() {
		a.pal = paletteFor(ui.Current().Theme())
		a.playerBar()
		a.playbackSwitchView()
	}, 920, 480)
	tt.Frame()
	if err := tt.Click(T("Switch source")); err != nil {
		t.Fatal(err)
	}
	groups := a.playbackSwitch.search.groups
	if len(groups) != 2 {
		t.Fatalf("expected two search groups, got %d", len(groups))
	}
	until(t, ch, func() bool { return !groups[0].page.loading && !groups[1].page.loading })
	tt.Frame()
	for _, label := range []string{
		"Unrelated · Other source · Polar Lights · 3:20",
		"Northern Lights · Other source · Someone Else · 3:20",
		"Northern Lights · Other source · 3:20",
		"Northern Lights (Part Two) · Other source · Polar Lights · 3:20",
		"Northern Lights · Other source · Polar Lights · Duplicate · 3:20",
		"Northern Lights · Other source · Polar Lights · Blocked · 3:20",
		"Empty source",
	} {
		if _, ok := tt.Find(label); ok {
			t.Errorf("unexpected switch result: %s", label)
		}
	}
	if _, ok := tt.Find("Northern Lights · Polar Lights"); !ok {
		t.Error("missing current track context")
	}
	exact, ok := tt.Find("Northern Lights · Other source · Polar Lights · 3:20")
	live, liveOK := tt.Find("Northern Lights (Live) · Other source · Polar Lights · 3:20")
	if !ok || !liveOK || exact.Y >= live.Y {
		t.Errorf("expected exact match before live: %v, %v", exact, live)
	}
}

// 失败后选中的其他版本应按其来源请求播放，选择前须说明从头播放。
func TestPlaybackSwitchSelectsCandidate(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	a.pl = player.New(a.post)
	a.pl.Changed = a.syncPlayer
	a.pl.Source = a.sourceByID
	original := song("original", "Northern Lights", "Polar Lights")
	original.Source = "fake"
	fake(a).stream = func(_, _ string) (*music.Stream, error) { return nil, music.ErrUnavailable }
	candidate := song("live", "Northern Lights (Live)", "Polar Lights")
	candidate.Album.Name = "Live in Oslo"
	candidate.Duration = 215000
	alternate := newFakeSource("Other source")
	queries := make(chan string, 1)
	alternate.search = func(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
		if kind != music.SearchTracks || offset != 0 {
			t.Errorf("candidate lookup used kind %v, offset %d", kind, offset)
		}
		queries <- query
		return &music.SearchResult{Tracks: []music.Track{candidate}}, nil
	}
	requested := make(chan string, 1)
	alternate.stream = func(id, _ string) (*music.Stream, error) {
		requested <- id
		return nil, music.ErrUnavailable
	}
	// 两个平台的第一条候选连歌曲编号都相同，点击仍须落在所选平台。
	other := newFakeSource("Another source")
	other.search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
		return &music.SearchResult{Tracks: []music.Track{candidate}}, nil
	}
	addFake(a, other)
	addFake(a, alternate)
	a.pl.Restore(player.Session{Queue: []music.Track{original}, Order: []int{0}, Position: 42000})
	until(t, ch, func() bool { return a.pl.Err() != "" })
	tt := ui.NewTester(func() {
		c := ui.Current()
		a.pal = paletteFor(c.Theme())
		a.playerBar()
		a.playbackSwitchView()
	}, 920, 480)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	tt.Frame()
	click(T("Switch source"))
	if got := wait(t, queries, "alternative search"); got != "Northern Lights Polar Lights" {
		t.Fatalf("searched for %q", got)
	}
	const option = "Northern Lights (Live) · Other source · Polar Lights · Live in Oslo · 3:35"
	until(t, ch, func() bool {
		tt.Frame()
		_, ready := tt.Find(option)
		_, otherReady := tt.Find("Northern Lights (Live) · Another source · Polar Lights · Live in Oslo · 3:35")
		return ready && otherReady
	})
	if _, ok := tt.Find(T("The selected version will play from the beginning.")); !ok {
		t.Fatal("selection did not disclose that playback restarts")
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "playback-switch.png", tt.Image())
	}
	click(option)
	if got := wait(t, requested, "chosen stream"); got != candidate.ID {
		t.Fatalf("requested %q, want %q", got, candidate.ID)
	}
	until(t, ch, func() bool { return a.toast == T("Couldn't play the selected source.") })
	if a.pl.Current().ID != original.ID || a.pl.Position() != 42*time.Second {
		t.Fatal("a failed candidate changed the original playback")
	}
}
