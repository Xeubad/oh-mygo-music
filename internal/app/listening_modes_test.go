package app

import (
	"errors"
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 翻常用、键盘翻探索、缩放窗口和接收续批后，两组卡片仍各自对齐，末排可完整点击。
func TestListeningExploreReflowAndContinuation(t *testing.T) {
	a, tt, ch := openListeningFixture(t, 1200, 800)
	visible := func(label string, w, h int) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok || r.X < sidebarWidth || r.X+r.W > float32(w) || r.Y < 0 || r.Y+r.H > float32(h-playerBarHeight) {
			t.Fatalf("%s 不在底栏上方的可点击区域：%+v", label, r)
		}
		return r
	}
	clickListening(t, tt, "常用模式 · Next page")
	visible("场景 09", 1200, 800)
	visible("胡彦斌", 1200, 800)
	tt.Key(0, ui.KeyRight)
	settled(tt)
	visible("场景 09", 1200, 800)
	visible("薛之谦", 1200, 800)
	tt.SetSize(1600, 1200)
	settled(tt)
	upper := visible("胡彦斌", 1600, 1200)
	lower := visible("梁博", 1600, 1200)
	if lower.Y < upper.Y+upper.H {
		t.Fatal("调高窗口后没有排出第二行")
	}
	clickListening(t, tt, "Next page")
	runPost(t, ch)
	settled(tt)
	visible("发现 16", 1600, 1200)
	visible("深夜写作", 1600, 1200)
	clickListening(t, tt, "Next page")
	visible("续批 03", 1600, 1200)
	if a.radioStarting != "" || a.pl.Radio() != "" {
		t.Fatal("翻页或缩放启动了播放")
	}
	// 切回小窗口，续批所在页必须落在新列边界，不能半张卡停在左侧。
	tt.SetSize(1200, 800)
	settled(tt)
	visible("续批 01", 1200, 800)
}

func modeCards(label string, first, n int) []music.Station {
	cards := make([]music.Station, n)
	for i := range cards {
		id := fmt.Sprintf("%s %02d", label, i+first)
		cards[i] = music.Station{ID: id, Name: id}
	}
	return cards
}

func listeningApp() *app {
	a := newTestApp()
	without(a, "isLiked", "signIn")
	a.id = "qishui-app-login"
	a.route.src = a.id
	fake(a).info.ID = a.id
	fake(a).info.Name = "汽水音乐"
	fake(a).info.Navigation = []music.NavItem{{Title: "听歌模式", Page: "listening-modes", Icon: "radio"}}
	return a
}

// 从侧栏进入，目录加载失败仍可翻预览；重试后第九张可播放，查看全部仍打开插件给的页。
func TestListeningCommonCatalog(t *testing.T) {
	a := listeningApp()
	ch := posts(a)
	full := modeCards("模式", 1, 13)
	attempts := 0
	fake(a).browse = func(id string) (*music.Browse, error) {
		switch id {
		case "listening-modes":
			return &music.Browse{Sections: []music.Section{{Title: "常用模式", OneRow: true, Stations: full[:8], MorePage: "fixture-catalog"}}}, nil
		case "fixture-catalog":
			attempts++
			if attempts == 1 {
				return nil, errors.New("offline")
			}
			return &music.Browse{Sections: []music.Section{{Stations: full}}}, nil
		}
		return nil, fmt.Errorf("unexpected browse %q", id)
	}
	played := make(chan string, 1)
	fake(a).stationNext = func(id string) ([]music.Track, error) { played <- id; return nil, music.ErrUnsupported }
	tt := ui.NewTester(a.view, 1200, 800)
	click := func(label string) { t.Helper(); clickListening(t, tt, label) }
	settled(tt)
	click("听歌模式")
	runPost(t, ch)
	settled(tt)
	runPost(t, ch)
	settled(tt)
	click("常用模式 · Next page")
	if _, ok := tt.Find("模式 06"); !ok {
		t.Fatal("目录失败时不能翻预览")
	}
	click("Retry")
	runPost(t, ch)
	settled(tt)
	click("模式 09")
	if id := wait(t, played, "选择的模式"); id != "模式 09" {
		t.Fatal(id)
	}
	click("常用模式 · Previous page")
	click("See All")
	if a.route.id != "fixture-catalog" || attempts != 2 {
		t.Fatalf("查看全部未复用目录：%q, %d 次请求", a.route.id, attempts)
	}
}
