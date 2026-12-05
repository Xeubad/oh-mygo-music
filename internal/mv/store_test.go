package mv

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreBindingRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mv.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	binding := Binding{Source: "net", TrackID: "42", VideoID: "BV1", Title: "晴天"}
	if err := store.PutBinding(binding); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.CurrentBinding("net", "42")
	if !ok || got.VideoID != "BV1" || got.Title != "晴天" || got.MVSource != SourceBilibili {
		t.Fatalf("binding %+v ok=%v", got, ok)
	}
	if err := reopened.DeleteBinding("net", "42", SourceBilibili); err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.CurrentBinding("net", "42"); ok {
		t.Fatal("binding still there after delete")
	}
}

// 同一首歌可以在每个 MV 源各存一条，当前源跟着最近一次选择走，重启后仍生效。
func TestStoreKeepsOneBindingPerMVSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mv.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []Binding{
		{Source: "net", TrackID: "42", MVSource: SourceNetease, VideoID: "1001"},
		{Source: "net", TrackID: "42", MVSource: SourceBilibili, VideoID: "BV1"},
	} {
		if err := store.PutBinding(b); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reopened.Binding("net", "42", SourceNetease); !ok || got.VideoID != "1001" {
		t.Fatalf("netease binding %+v ok=%v", got, ok)
	}
	got, ok := reopened.CurrentBinding("net", "42")
	if !ok || got.MVSource != SourceBilibili || got.VideoID != "BV1" {
		t.Fatalf("current binding %+v ok=%v, want the last chosen Bilibili one", got, ok)
	}
	// 切回网易云那条，另一条仍然保留。
	if err := store.PutBinding(Binding{Source: "net", TrackID: "42", MVSource: SourceNetease, VideoID: "1001"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.CurrentBinding("net", "42"); got.MVSource != SourceNetease {
		t.Fatalf("current source = %q, want netease", got.MVSource)
	}
	if _, ok := store.Binding("net", "42", SourceBilibili); !ok {
		t.Fatal("switching source dropped the other binding")
	}
}

// 升级前的 mv.json 没有 mvSource，加载后按 B 站继续可用。
func TestStoreMigratesLegacyBinding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mv.json")
	legacy := `{"bindings":{"net\u000042":{"source":"net","trackId":"42","videoId":"BV1","title":"晴天"}},"resolved":{}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := store.CurrentBinding("net", "42")
	if !ok || got.VideoID != "BV1" || got.MVSource != SourceBilibili {
		t.Fatalf("legacy binding %+v ok=%v", got, ok)
	}
}

// ChangeOffset persists bounded per-track alignment values across restarts.
func TestStoreChangeOffset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mv.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutBinding(Binding{Source: "net", TrackID: "42", VideoID: "BV1"}); err != nil {
		t.Fatal(err)
	}
	if err := store.ChangeOffset("net", "42", SourceBilibili, 100); err != nil {
		t.Fatal(err)
	}
	if err := store.ChangeOffset("net", "42", SourceBilibili, 700000); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	binding, ok := reopened.CurrentBinding("net", "42")
	if !ok || binding.OffsetMs != 600000 {
		t.Fatalf("binding %+v, want offset 600000", binding)
	}
}

func TestStoreResolvedExpires(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "mv.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutResolved("BV1", Resolved{URL: "https://cdn/x", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Resolved("BV1"); !ok {
		t.Fatal("fresh stream missing")
	}
	if err := store.PutResolved("BV2", Resolved{URL: "https://cdn/y", ExpiresAt: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Resolved("BV2"); ok {
		t.Fatal("expired stream returned")
	}
}
