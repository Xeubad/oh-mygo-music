package app

import (
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 插件卡打开该来源的诊断，复制时只输出安全字段，关闭后释放选中的来源。
func TestPluginSourceDiagnosticsCopyAndClose(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	src := &guardedSource{fakeSource: newFakeSource("example")}
	src.info.Name, src.info.Version = "Example Music", "1.2.3"
	src.perms.Process = []string{`C:\Users\user-sentinel\ffmpeg.exe`}
	src.perms.Network = []string{"https://api.example.test/?key=permission-sentinel"}
	src.search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
		return nil, &url.Error{Op: "Get", URL: "https://user@api.example.test/path-sentinel?key=query-sentinel", Err: errors.New("HTTP 403\nCookie: header-sentinel")}
	}
	lib := addFake(a, src)
	lib.account = &music.Account{ID: "account-id-sentinel", Name: "account-name-sentinel"}
	now := time.Unix(1700000000, 0)
	a.now = func() time.Time { return now }
	a.loadSearch(route{page: pageSearch, src: lib.id, kind: music.SearchTracks, query: "search-sentinel"}, true)
	runPost(t, ch)
	now = now.Add(2 * time.Minute)

	var copied string
	old := copyText
	copyText = func(text string) error { copied = text; return nil }
	defer func() { copyText = old }()
	a.route = route{page: pagePlugins, src: a.library.id}
	a.allLibs = []*library{lib}
	tt := ui.NewTester(a.view, 880, 580)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(T(label)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	settled(tt)
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "source-health-card.png", tt.Image())
	}
	click("Manage Example Music")
	click("Source diagnostics")
	if a.sourceDiagnosis != lib {
		t.Fatal("the card opened diagnostics for the wrong source")
	}
	settled(tt)
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "source-diagnostics.png", tt.Image())
	}
	click("Copy diagnostics")
	if !strings.Contains(copied, "api.example.test") || !strings.Contains(copied, "ffmpeg.exe") ||
		strings.Contains(copied, "HTTP 403") || strings.Contains(copied, "-sentinel") {
		t.Fatalf("unexpected clipboard contents: %q", copied)
	}
	click("Close")
	if a.sourceDiagnosis != nil {
		t.Fatal("closing the dialog left a source selected")
	}
}
