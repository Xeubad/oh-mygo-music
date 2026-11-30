package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// TestAISearchExpandsPlaylistsAndDedupes 检查 AI 搜索把歌单展开成曲目，
// 并按 (source, id) 去重：两个歌单里的同一首歌只出现一次。
func TestAISearchExpandsPlaylistsAndDedupes(t *testing.T) {
	a := newTestApp()
	a.id = "fake"
	a.settings.AIBaseURL = keywordServer(t, []string{"写代码", "专注"})
	a.settings.AIModel = "m"

	src := fake(a)
	src.search = func(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
		if kind != music.SearchPlaylists {
			return &music.SearchResult{}, nil
		}
		return &music.SearchResult{Playlists: []music.Playlist{
			{ID: "p1", Name: "写代码专用", Owner: "云音乐官方歌单", TrackCount: 20},
			{ID: "p2", Name: "随便听听", TrackCount: 5},
		}}, nil
	}
	src.playlist = func(id string) (*music.Playlist, error) {
		switch id {
		case "p1":
			return &music.Playlist{ID: id, Tracks: []music.Track{{ID: "t1", Name: "A"}, {ID: "t2", Name: "B"}}}, nil
		default:
			// 与 p1 重复的 t1，加一首新的 t3。
			return &music.Playlist{ID: id, Tracks: []music.Track{{ID: "t1", Name: "A"}, {ID: "t3", Name: "C"}}}, nil
		}
	}

	ch := posts(a)
	a.startAISearch("写代码的纯音乐")
	until(t, ch, func() bool { return a.aiSearch.stage == aiSearchDone })

	got := a.aiSearch.tracks
	if len(got) != 3 {
		t.Fatalf("tracks = %d, want 3 after dedupe: %+v", len(got), got)
	}
	names := []string{got[0].Name, got[1].Name, got[2].Name}
	want := []string{"A", "B", "C"}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("tracks[%d] = %q, want %q", i, names[i], want[i])
		}
	}
	for i := range got {
		if got[i].Source != "fake" {
			t.Errorf("track %d source = %q, want fake", i, got[i].Source)
		}
	}
}

// TestAISearchAsksOtherSourcesOnlyWhenShort 检查当前源曲目不够时才扩到其他源。
func TestAISearchAsksOtherSourcesOnlyWhenShort(t *testing.T) {
	a := newTestApp()
	a.id = "fake"
	a.settings.AIBaseURL = keywordServer(t, []string{"写代码"})
	a.settings.AIModel = "m"

	src := fake(a)
	src.search = func(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
		if kind != music.SearchPlaylists {
			return &music.SearchResult{}, nil
		}
		return &music.SearchResult{Playlists: []music.Playlist{{ID: "p1", Name: "写代码", TrackCount: 2}}}, nil
	}
	src.playlist = func(id string) (*music.Playlist, error) {
		return &music.Playlist{ID: id, Tracks: []music.Track{{ID: "a1", Name: "A1"}, {ID: "a2", Name: "A2"}}}, nil
	}

	second := addFake(a, newFakeSource("other"))
	second.src.(*fakeSource).search = func(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
		if kind != music.SearchPlaylists {
			return &music.SearchResult{}, nil
		}
		return &music.SearchResult{Playlists: []music.Playlist{{ID: "q1", Name: "写代码 too", TrackCount: 2}}}, nil
	}
	second.src.(*fakeSource).playlist = func(id string) (*music.Playlist, error) {
		return &music.Playlist{ID: id, Tracks: []music.Track{{ID: "b1", Name: "B1"}}}, nil
	}

	ch := posts(a)
	a.startAISearch("写代码的纯音乐")
	until(t, ch, func() bool { return a.aiSearch.stage == aiSearchDone })

	sources := map[string]bool{}
	for _, tr := range a.aiSearch.tracks {
		sources[tr.Source] = true
	}
	if !sources["fake"] || !sources["other"] {
		t.Fatalf("sources = %v, want both fake and other", sources)
	}
}

// keywordServer answers a completion with the terms as a JSON array.
func keywordServer(t *testing.T, terms []string) string {
	t.Helper()
	body, err := json.Marshal(terms)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		msg := map[string]any{"content": string(body)}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg}}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// 用同一描述检查阶段切换、深浅色和空结果，截图不依赖模型或音乐服务的响应速度。
func TestAISearchFrame(t *testing.T) {
	dir := framesDir(t)
	lang := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(lang) })
	query := "music for coding at night"
	states := []struct {
		name string
		st   aiSearchState
	}{
		{"ai-search-thinking.png", aiSearchState{query: query, stage: aiSearchThinking}},
		{"ai-search-searching.png", aiSearchState{
			query:    query,
			stage:    aiSearchSearching,
			keywords: []string{"City Pop", "late night", "coding"},
			sources: []*aiSourceProgress{
				{id: "fake", phase: aiSourceDone},
				{id: "radio", phase: aiSourceSearching},
				{id: "other", phase: aiSourceExpanding, playlists: []music.Playlist{
					{ID: "p1", Name: "Late Night City Pop"},
					{ID: "p2", Name: "Coding Focus"},
				}},
			},
		}},
		{"ai-search-empty.png", aiSearchState{
			query: query, stage: aiSearchDone, keywords: []string{"City Pop", "coding"},
			sources: []*aiSourceProgress{{id: "fake", phase: aiSourceDone}, {id: "radio", phase: aiSourceDone}},
		}},
		{"ai-search-done.png", aiSearchState{
			query:    query,
			stage:    aiSearchDone,
			keywords: []string{"City Pop", "late night", "coding"},
			tracks: []music.Track{
				songAt("fake", "1", "Rainy Night Lady", "RA MU"),
				songAt("fake", "2", "Midnight Door", "Miki Matsubara"),
				songAt("other", "3", "Ride on Time", "Tatsuro Yamashita"),
			},
		}},
	}
	for _, s := range states {
		a := newTestApp()
		fake(a).info.Name = "Local Library"
		other := newFakeSource("other")
		other.info.Name = "Cloud Music"
		addFake(a, other)
		radio := newFakeSource("radio")
		radio.info.Name = "Open Radio"
		addFake(a, radio)
		st := s.st
		a.aiSearch = &st
		a.aiOn = true // 侧栏的 AI 图标点亮时一并看看
		a.settings.AIBaseURL, a.settings.AIModel = "https://example.com/v1", "m"
		a.query = query
		a.route = route{page: pageAISearch, src: "fake", query: query}
		tt := ui.NewTester(a.view, 1200, 800)
		tt.SetDark(false)
		saveFrame(t, dir, s.name, tt.Image())
		if st.stage == aiSearchSearching {
			tt.SetDark(true)
			saveFrame(t, dir, "ai-search-searching-dark.png", tt.Image())
		}
	}
}

// 侧栏的 AI 图标只切换模式：点它不发起搜索，回车才走 AI 找歌。
func TestAISearchFromSearchField(t *testing.T) {
	a := newTestApp()
	a.settings.AIBaseURL = keywordServer(t, []string{"focus"})
	a.settings.AIModel = "m"
	ch := posts(a)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("AI Search"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.aiOn || a.aiSearch != nil {
		t.Fatalf("clicking the icon searched: aiOn=%v", a.aiOn)
	}

	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	tt.Type("coding")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.aiSearch == nil || a.aiSearch.query != "coding" {
		t.Fatalf("search = %+v", a.aiSearch)
	}
	until(t, ch, func() bool { return a.aiSearch.stage == aiSearchDone })
	if len(a.aiSearch.keywords) != 1 || a.aiSearch.keywords[0] != "focus" {
		t.Fatalf("keywords = %v", a.aiSearch.keywords)
	}
}

// songAt is a song of a source's, with the source it came from.
func songAt(source, id, name string, artists ...string) music.Track {
	tr := song(id, name, artists...)
	tr.Source = source
	return tr
}

// AI 找歌的结果按来源分组，来源筛选只留下选中的那个源。
func TestAISearchFiltersBySource(t *testing.T) {
	a := newTestApp()
	addFake(a, newFakeSource("other"))
	a.aiSearch = &aiSearchState{
		query:  "coding",
		stage:  aiSearchDone,
		tracks: []music.Track{songAt("fake", "1", "Local Song"), songAt("other", "2", "Other Song")},
	}
	a.route = route{page: pageAISearch, src: "fake", query: "coding"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("other"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.aiSearch.filter != "other" {
		t.Fatalf("filter = %q", a.aiSearch.filter)
	}
	if err := tt.Click("All"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.aiSearch.filter != "" {
		t.Fatalf("filter after All = %q", a.aiSearch.filter)
	}
}

// AI 搜索会把每个来源的进度回报给页面，结束时都标成完成。
func TestAISearchReportsSourceProgress(t *testing.T) {
	a := newTestApp()
	a.settings.AIBaseURL = keywordServer(t, []string{"focus"})
	a.settings.AIModel = "m"
	src := fake(a)
	src.search = func(q string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
		if kind == music.SearchPlaylists {
			return &music.SearchResult{Playlists: []music.Playlist{{ID: "p1", Name: "Focus"}}}, nil
		}
		return &music.SearchResult{}, nil
	}
	src.playlist = func(id string) (*music.Playlist, error) {
		return &music.Playlist{Tracks: []music.Track{song("t1", "One")}}, nil
	}
	ch := posts(a)
	a.startAISearch("coding")
	until(t, ch, func() bool { return a.aiSearch.stage == aiSearchDone })
	if len(a.aiSearch.sources) != 1 {
		t.Fatalf("sources = %d", len(a.aiSearch.sources))
	}
	if s := a.aiSearch.sources[0]; s.phase != aiSourceDone || s.tracks != 1 || len(s.playlists) != 1 {
		t.Fatalf("progress = %+v", s)
	}
}
