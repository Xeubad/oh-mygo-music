package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// 歌单内搜索对歌名、艺人、专辑都做拼音匹配，多词每段只需命中一个字段。
func TestTrackSearchMatchesPinyinFields(t *testing.T) {
	tr := song("1", "晴天", "周杰伦")
	tr.Album = music.Album{Name: "叶惠美"}
	match := func(query string) bool {
		return trackMatches(strings.Fields(strings.ToLower(query)), &tr)
	}
	for _, query := range []string{"晴天", "qingtian", "qt", "zjl", "zhoujielun", "yehuimei", "zjl qt", "zhoujielun 晴天"} {
		if !match(query) {
			t.Errorf("%q did not match", query)
		}
	}
	for _, query := range []string{"雨天", "yutian", "zjl 雨天", "syz"} {
		if match(query) {
			t.Errorf("%q matched", query)
		}
	}
}

// 歌单里输入关键词只留下匹配的歌，点歌播放的也是过滤后的列表。
func TestPlaylistSearchFiltersAndPlaysFiltered(t *testing.T) {
	a := editTestApp()
	a.playlists["10"].Tracks = []music.Track{
		song("1", "晴天", "周杰伦"),
		song("2", "雨天", "孙燕姿"),
		song("3", "晴天娃娃", "某人"),
	}
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click(T("Search Songs")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Type("qingtian")
	settled(tt)
	if !tt.HasText("晴天") || !tt.HasText("晴天娃娃") {
		t.Error("matching songs are not listed")
	}
	if tt.HasText("雨天") {
		t.Error("an unmatched song still shows")
	}
	if err := tt.Click("晴天"); err != nil {
		t.Fatal(err)
	}
	if q := a.pl.Queue(); len(q) != 2 || q[0].ID != "1" || q[1].ID != "3" {
		t.Fatalf("played %v, want the two matching songs", q)
	}
}

// Esc 清空搜索，列表恢复整张歌单。
func TestPlaylistSearchEscapeClears(t *testing.T) {
	a := editTestApp()
	a.playlists["10"].Tracks = []music.Track{
		song("1", "晴天", "周杰伦"),
		song("2", "雨天", "孙燕姿"),
	}
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click(T("Search Songs")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Type("雨天")
	settled(tt)
	if tt.HasText("晴天") {
		t.Fatal("the list was not filtered")
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if a.localSearch.query != "" {
		t.Errorf("query %q after Escape", a.localSearch.query)
	}
	if !tt.HasText("晴天") {
		t.Error("the whole playlist did not come back")
	}
}

// 同一歌单离开再回来保留搜索词，切到另一个歌单则清空。
func TestPlaylistSearchKeepsAndClearsByPage(t *testing.T) {
	a := editTestApp()
	a.playlists["10"].Tracks = []music.Track{
		song("1", "晴天", "周杰伦"),
		song("2", "雨天", "孙燕姿"),
	}
	a.playlists["11"] = &music.Playlist{ID: "11", Name: "睡前", Mine: true, Tracks: []music.Track{
		song("3", "夜曲", "周杰伦"),
	}}
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click(T("Search Songs")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Type("qingtian")
	settled(tt)

	a.open(route{page: pageHome, src: "fake"})
	settled(tt)
	a.open(route{page: pagePlaylist, src: "fake", id: "10"})
	settled(tt)
	if a.localSearch.query != "qingtian" {
		t.Fatalf("query %q after coming back", a.localSearch.query)
	}

	a.open(route{page: pagePlaylist, src: "fake", id: "11"})
	settled(tt)
	if a.localSearch.query != "" {
		t.Errorf("query %q after another playlist", a.localSearch.query)
	}
	if !tt.HasText("夜曲") {
		t.Error("the other playlist is still filtered")
	}
}

// 歌单只载入第一页时，搜不到可以先加下一页继续搜，到底后按钮收起。
func TestPlaylistSearchLoadsMorePages(t *testing.T) {
	a := editTestApp()
	pl := a.playlists["10"]
	pl.Name, pl.TrackCount = "大歌单", 4
	pl.Tracks = []music.Track{
		song("1", "晴天", "周杰伦"),
		song("2", "雨天", "孙燕姿"),
	}
	var offsets []int
	fake(a).playlistTracks = func(id string, offset int) (*music.Page, error) {
		offsets = append(offsets, offset)
		if offset == 2 {
			// 这一页也没有，More 说还能继续。
			return &music.Page{Tracks: []music.Track{song("3", "七里香", "周杰伦")}, More: true}, nil
		}
		return &music.Page{Tracks: []music.Track{song("4", "夜曲", "周杰伦")}}, nil
	}
	ch := posts(a)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click(T("Search Songs")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Type("yequ")
	settled(tt)
	if !tt.HasText(T("Search More")) {
		t.Fatal("no way to search the songs not loaded yet")
	}
	if err := tt.Click(T("Search More")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	until(t, ch, func() bool { return len(pl.Tracks) == 3 })
	settled(tt)
	if tt.HasText("夜曲") {
		t.Fatal("a song on the page not loaded showed")
	}
	if err := tt.Click(T("Search More")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	until(t, ch, func() bool { return len(pl.Tracks) == 4 })
	settled(tt)
	if !tt.HasText("夜曲") {
		t.Error("the song on the next page did not show")
	}
	if len(offsets) != 2 || offsets[0] != 2 || offsets[1] != 3 {
		t.Errorf("asked for offsets %v, want 2 then 3", offsets)
	}
	if tt.HasText(T("Search More")) {
		t.Error("the button stays after the last page")
	}
}

// 已经搜到歌时，也还能继续往后加载，把后面页里的匹配也找出来。
func TestPlaylistSearchCanGoOnWithResults(t *testing.T) {
	a := editTestApp()
	pl := a.playlists["10"]
	pl.TrackCount = 3
	pl.Tracks = []music.Track{song("1", "晴天", "周杰伦")}
	var offsets []int
	fake(a).playlistTracks = func(id string, offset int) (*music.Page, error) {
		offsets = append(offsets, offset)
		return &music.Page{Tracks: []music.Track{song("2", "晴天娃娃", "某人")}}, nil
	}
	ch := posts(a)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click(T("Search Songs")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Type("qingtian")
	settled(tt)
	if !tt.HasText("晴天") {
		t.Fatal("the matching song does not show")
	}
	if !tt.HasText(T("Search More")) {
		t.Fatal("no way to keep searching after a match")
	}
	if err := tt.Click(T("Search More")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	until(t, ch, func() bool { return len(pl.Tracks) == 2 })
	settled(tt)
	if !tt.HasText("晴天娃娃") {
		t.Error("a match on the next page did not show")
	}
	if len(offsets) != 1 || offsets[0] != 1 {
		t.Errorf("asked for offsets %v, want 1", offsets)
	}
	if tt.HasText(T("Search More")) {
		t.Error("the button stays after the last page")
	}
}

// 音源不支持歌单分页时，只说明还有歌没载入，不给点不动的按钮。
func TestPlaylistSearchMoreNeedsPagedSource(t *testing.T) {
	a := editTestApp()
	a.playlists["10"].TrackCount = 4
	a.playlists["10"].Tracks = []music.Track{song("1", "晴天", "周杰伦")}
	a.library.caps["playlistTracks"] = false
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click(T("Search Songs")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Type("yequ")
	settled(tt)
	if !tt.HasText(Tf("%d more songs are not loaded", 3)) {
		t.Error("it does not say only some songs are loaded")
	}
	if tt.HasText(T("Search More")) {
		t.Error("a button shows for a source that cannot load more")
	}
}

// 设置 MM_FRAMES 后保存歌单内搜索的过滤结果，供目视验收。
func TestPlaylistSearchFrame(t *testing.T) {
	dir := framesDir(t)
	language := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(language) })
	a := editTestApp()
	a.playlists["10"].TrackCount = 5 // 还有两首没载入，搜索无结果时才有继续按钮
	a.playlists["10"].Tracks = []music.Track{
		song("1", "晴天", "周杰伦"),
		song("2", "雨天", "孙燕姿"),
		song("3", "晴天娃娃", "某人"),
	}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetDark(false)
	settled(tt)
	if err := tt.Click(T("Search Songs")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Type("qingtian")
	settled(tt)
	saveFrame(t, dir, "playlist-search.png", tt.Image())
	tt.SetDark(true)
	settled(tt)
	saveFrame(t, dir, "playlist-search-dark.png", tt.Image())
	// 没搜到且歌单还有未载入的歌：底部给出继续搜索的按钮。
	tt.SetDark(false)
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	tt.Type("yequ")
	settled(tt)
	saveFrame(t, dir, "playlist-search-more.png", tt.Image())
	tt.SetDark(true)
	settled(tt)
	saveFrame(t, dir, "playlist-search-more-dark.png", tt.Image())
}

// 喜欢页搜索时把剩下的页也加载完，未加载页里的歌也能搜到。
func TestLikedSearchLoadsRemainingPages(t *testing.T) {
	a := newTestApp()
	lib := a.library
	var offsets []int
	fake(a).liked = func(offset int) (*music.Page, error) {
		offsets = append(offsets, offset)
		if offset == 0 {
			return &music.Page{Tracks: []music.Track{
				song("1", "晴天", "周杰伦"),
				song("2", "雨天", "孙燕姿"),
			}, More: true}, nil
		}
		return &music.Page{Tracks: []music.Track{song("3", "晴天娃娃", "某人")}}, nil
	}
	ch := posts(a)
	a.open(route{page: pageLiked, src: "fake"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	runPost(t, ch)
	settled(tt)
	if err := tt.Click(T("Search Songs")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Type("晴天娃娃")
	settled(tt)
	until(t, ch, func() bool { return len(lib.likedList) == 3 })
	settled(tt)
	if !tt.HasText("晴天娃娃") {
		t.Error("a song from the page not loaded yet did not match")
	}
	if len(offsets) < 2 || offsets[len(offsets)-1] != 2 {
		t.Errorf("asked for offsets %v, want the page after 0", offsets)
	}
}
