package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 只有该包装实现热搜，基础 fakeSource 仍能验证来源不支持时的空搜索框。
type hotSearchSource struct{ *fakeSource }

func (s *hotSearchSource) HotSearches() ([]string, error) {
	return s.hotSearches()
}

// 搜索框空着时列出热搜词，点一条就直接搜索它。
func TestHotSearchSearches(t *testing.T) {
	asked := make(chan struct{}, 1)
	a := newTestApp()
	ch := posts(a)
	s := fake(a)
	s.hotSearches = func() ([]string, error) {
		asked <- struct{}{}
		return []string{"晴天", "夜曲"}, nil
	}
	a.library.src = &hotSearchSource{s}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	wait(t, asked, "hot searches")
	runPost(t, ch)
	tt.Frame()
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		saveFrame(t, dir, "hot-search.png", tt.Image())
	}
	if err := tt.Click("晴天"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageSearch || a.route.query != "晴天" {
		t.Fatalf("opened %+v", a.route)
	}
}

// 来源没有热搜时，空搜索框不下拉空面板，也没有热搜字样。
func TestHotSearchUnsupported(t *testing.T) {
	a := newTestApp()
	without(a, "hotSearches")
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("热搜"); ok {
		t.Fatal("unsupported source showed hot searches")
	}
	if _, ok := tt.Find("Hot Searches"); ok {
		t.Fatal("unsupported source showed hot searches")
	}
}

var _ music.HotSearcher = (*hotSearchSource)(nil)
