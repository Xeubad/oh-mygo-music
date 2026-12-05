package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mygo-music/internal/mv"
)

const mvManifest = `{"id": "mvtest", "name": "MV Test", "main": "index.js", "permissions": {}}`

const mvExports = `
export function mvSearch({ query }) {
  return [{ id: "42", title: query, uploader: "Singer", duration: 61000, thumbnail: "https://example.com/c.jpg" }];
}
export function mvResolve({ id }) {
  return { url: "https://cdn.example.com/" + id + ".mp4", expiresAt: "2030-01-01T00:00:00Z" };
}
export function mvPageURL({ id }) {
  return "https://example.com/mv/" + id;
}
`

// 插件的答案要原样映射成 MV 候选与可播放流，时长按毫秒换算。
func TestMVSourceMapsPluginAnswers(t *testing.T) {
	p := load(t, mvManifest, mvExports)
	s := NewMVSource(p)
	if s.ID() != "mvtest" || s.Label() != "MV Test" {
		t.Fatalf("source %q %q", s.ID(), s.Label())
	}
	ctx := context.Background()
	found, err := s.Search(ctx, "晴天")
	if err != nil || len(found) != 1 {
		t.Fatalf("search %+v, %v", found, err)
	}
	if got := found[0]; got.Source != "mvtest" || got.VideoID != "42" || got.Duration != time.Minute+time.Second || got.Uploader != "Singer" {
		t.Fatalf("candidate %+v", got)
	}
	resolved, err := s.Resolve(ctx, "42")
	if err != nil || resolved.URL != "https://cdn.example.com/42.mp4" {
		t.Fatalf("resolve %+v, %v", resolved, err)
	}
	if s.PageURL("42") != "https://example.com/mv/42" {
		t.Fatalf("page url %q", s.PageURL("42"))
	}
}

// 登录失效不能靠换源修好，必须变成 mv.ErrUnauthorized。
func TestMVSourceMapsSignInError(t *testing.T) {
	p := load(t, mvManifest, `
export function mvSearch() { const e = new Error("no"); e.code = "signIn"; throw e; }
export function mvResolve() { throw new Error("no"); }
`)
	_, err := NewMVSource(p).Search(context.Background(), "x")
	if !errors.Is(err, mv.ErrUnauthorized) {
		t.Fatalf("error %v, want ErrUnauthorized", err)
	}
}

// 没导出 mvPageURL 时返回空地址，界面不会打开一个坏链接。
func TestMVSourcePageURLWithoutExport(t *testing.T) {
	p := load(t, mvManifest, `
export function mvSearch() { return []; }
export function mvResolve() { return {}; }
`)
	if got := NewMVSource(p).PageURL("1"); got != "" {
		t.Fatalf("page url %q, want empty", got)
	}
}

// plugin.json 的 mvSource 让独立 MV 插件沿用音乐源的 ID，绑定和设置都不用改。
func TestMVSourceUsesDeclaredID(t *testing.T) {
	p := load(t, `{"id": "netease-mv", "name": "MV", "main": "index.js", "mvSource": "netease"}`, `
export function mvSearch() { return []; }
export function mvResolve() { return {}; }
`)
	if got := NewMVSource(p).ID(); got != mv.SourceNetease {
		t.Fatalf("id %q, want netease", got)
	}
}

// 联网验收：真实 weapi 加密、搜索与取流，需要能访问 music.163.com。
//
//	MV_LIVE=1 go test ./internal/plugin -run TestLiveNeteaseMVPlugin -v
func TestLiveNeteaseMVPlugin(t *testing.T) {
	if os.Getenv("MV_LIVE") != "1" {
		t.Skip("set MV_LIVE=1 to run the live netease MV plugin")
	}
	p, err := Load(filepath.Join("..", "..", "examples", "netease-mv"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	source := NewMVSource(p)
	found, err := source.Search(ctx, "晴天")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 {
		t.Fatal("no candidates")
	}
	t.Logf("first candidate: %s %s %s (%s)", found[0].VideoID, found[0].Title, found[0].Duration, found[0].Uploader)

	resolved, err := source.Resolve(ctx, found[0].VideoID)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.URL == "" {
		t.Fatal("empty stream url")
	}
	t.Logf("resolved: %s expires=%s", resolved.URL, resolved.ExpiresAt.Format(time.RFC3339))
}
