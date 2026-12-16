package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/credential"
	"mygo-music/internal/listening"
	"mygo-music/internal/music"
)

type bookSource struct {
	*fakeSource
	result listening.Result
	chosen chan string
}

func (src *bookSource) Listening(_ context.Context, req listening.Request) listening.Result {
	r := src.result
	switch req["op"] {
	case "merge":
		r.File = listening.File{Device: r.Device, Books: map[string]listening.Mark{}}
	case "choose":
		src.chosen <- req["device"].(string)
		src.result.Conflicts = nil
		r.Conflicts = nil
	case "resume":
		r.Queue = []music.Track{{ShowID: "9001", ID: "9001-8002", Name: "第二章", StartAt: 63817}}
		r.Tone = "4"
	}
	return r
}

func newDAVBookApp() (*app, *bookSource) {
	a := newTestApp()
	src := &bookSource{fakeSource: newFakeSource(listening.Source), chosen: make(chan string, 1)}
	src.info.Name = "番茄小说"
	src.info.Settings = []music.Setting{{Key: "tone", Label: "音色"}}
	src.caps["listening"] = true
	src.result = listening.Result{User: "guest", Device: strings.Repeat("a", 32), Legacy: 7}
	a.libs = nil
	a.allLibs = nil
	a.library = addFake(a, src)
	return a, src
}

// 插件在运行中更新或移除时，旧会话和密码草稿都必须失效。
func TestListeningPluginReplaced(t *testing.T) {
	a, src := newDAVBookApp()
	a.books.session = listening.New(src, listening.Config{}, src.result)
	a.books.password = "draft"
	other, _ := newDAVBookApp()
	a.allLibs = other.allLibs
	a.enabledChanged()
	if a.books.session != nil || a.books.password != "" {
		t.Fatal("仍在使用旧插件")
	}
}

// 首次配置从音源卡片打开，关掉弹窗必须丢弃密码草稿。
func TestListeningSettings(t *testing.T) {
	a, _ := newDAVBookApp()
	ch := posts(a)
	tt := pluginsView(a, 720)
	settled(tt)
	clickShortcut(t, tt, Tf("Manage %s", a.library.name()))
	settled(tt)
	if err := tt.Click("Audiobook progress sync"); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool { return a.books.status.User != "" })
	settled(tt)
	if !a.books.open.Peek() || a.books.status.Legacy != 7 {
		t.Fatal("missing migration")
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "listening-settings.png", tt.Image())
	}
	a.books.password = "draft"
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.books.open.Peek() || a.books.password != "" {
		t.Fatal("kept credentials")
	}
}

// 系统恢复遇到离线分歧先停下，选中另一章后按远端的毫秒和音色重建队列。
func TestListeningConflict(t *testing.T) {
	testListeningConflict(t, false)
}

// 选定进度后断网时，旧队列不得覆盖刚刚写入插件的选择。
func TestListeningConflictOffline(t *testing.T) {
	testListeningConflict(t, true)
}

func testListeningConflict(t *testing.T, offline bool) {
	a, src := newDAVBookApp()
	ch := posts(a)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<multistatus xmlns="DAV:"/>`)
	}))
	defer server.Close()
	store, transport := credential.System, http.DefaultTransport
	defer func() { credential.System, http.DefaultTransport = store, transport }()
	credential.System = &memoryCredentialStore{values: map[string]string{}}
	http.DefaultTransport = server.Client().Transport
	c, err := (listening.Config{Server: server.URL, Username: "alice"}).Normalize()
	if err != nil || c.Store("test") != nil {
		t.Fatal("config")
	}
	src.result.Binding = c.Binding()
	src.result.Legacy = 0
	src.result.Conflicts = map[string][]listening.Mark{"9001": {
		{Chapter: "8002", Position: 63817, Device: strings.Repeat("b", 32), Updated: 1784196030000},
		{Chapter: "8001", Position: 23301, Device: src.result.Device, Updated: 1784196090000},
	}}
	a.books.session = listening.New(src, c, src.result)
	defer a.books.reset()
	a.pl.BeforeResume = a.resumeBook
	a.pl.Cue([]music.Track{{Source: src.info.ID, ShowID: "9001", ID: "9001-8001", Name: "第一章"}})
	a.library.shows["9001"] = &showData{show: &music.Show{Name: "测试有声书"}, episodes: []music.Track{
		{Source: src.info.ID, ShowID: "9001", ID: "9001-8001", Name: "第一章"},
		{Source: src.info.ID, ShowID: "9001", ID: "9001-8002", Name: "第二章"},
	}}
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	a.pl.TogglePlay()
	until(t, ch, func() bool { return a.books.open.Peek() || a.pl.Playing() })
	settled(tt)
	if a.pl.Playing() || !a.books.open.Peek() {
		t.Fatal("played through conflict")
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "listening-conflict.png", tt.Image())
	}
	if offline {
		server.Close()
	}
	if err := tt.Click("Use this position"); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool { return a.pl.Current().ID == "9001-8002" && !a.books.busy })
	if tr := a.pl.Current(); tr == nil || tr.ID != "9001-8002" || tr.StartAt != 63817 || src.Setting("tone:9001") != "4" || <-src.chosen != strings.Repeat("b", 32) {
		t.Fatalf("wrong resume %+v", tr)
	}
}
