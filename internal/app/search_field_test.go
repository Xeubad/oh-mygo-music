package app

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 配好 AI 之后，搜索框回车仍只做普通搜索：不打开别的页面，也不向模型发请求。
func TestSearchFieldSearchesWithoutAI(t *testing.T) {
	a := newTestApp()
	var modelHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		modelHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	a.settings.AIEnabled = true
	a.settings.AIBaseURL, a.settings.AIModel = srv.URL, "m"

	asked := make(chan string, 1)
	fake(a).search = func(q string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
		asked <- q
		return &music.SearchResult{}, nil
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	tt.Type("coding")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if a.route.page != pageSearch || a.route.query != "coding" {
		t.Fatalf("route = %+v, want the search page", a.route)
	}
	if got := wait(t, asked, "the source's search"); got != "coding" {
		t.Fatalf("searched %q", got)
	}
	if n := modelHits.Load(); n != 0 {
		t.Fatalf("the model was asked %d times", n)
	}
}
