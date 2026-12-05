package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// The sidebar's On Repeat opens what the source plays most; browsing it leaves
// the queue alone, and its Play button queues the whole list from the first.
func TestOnRepeatPlaysTheList(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	fake(a).info.Navigation = []music.NavItem{{Builtin: "home"}, {Builtin: "frequent"}}
	fake(a).frequent = func() ([]music.Track, error) {
		return []music.Track{song("1", "一"), song("2", "二"), song("3", "三")}, nil
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click(T("On Repeat")); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageFrequent {
		t.Fatalf("opened %+v", a.route)
	}
	runPost(t, ch)
	tt.Frame()
	if a.pl.Current() != nil {
		t.Fatalf("browsing queued %+v", a.pl.Current())
	}

	if err := tt.Click(T("Play")); err != nil {
		t.Fatal(err)
	}
	queue, cur := a.pl.Queue(), a.pl.Current()
	if cur == nil || cur.ID != "1" || len(queue) != 3 {
		t.Fatalf("playing %+v of %d", cur, len(queue))
	}
}

// With MM_FRAMES set, saves On Repeat with songs on it, as it reads in Chinese.
func TestOnRepeatFrame(t *testing.T) {
	dir := framesDir(t)
	lang := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(lang)
	a := newTestApp()
	fake(a).info.Navigation = []music.NavItem{{Builtin: "home"}, {Builtin: "frequent"}}
	a.frequent = []music.Track{
		song("1", "夜航", "乐队"),
		song("2", "滨海大道", "乐队"),
		song("3", "雾中风景", "乐队"),
	}
	a.frequentPaged.loaded = true
	a.route = route{page: pageFrequent, src: "fake"}
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	saveFrame(t, dir, "on-repeat.png", tt.Image())
}
