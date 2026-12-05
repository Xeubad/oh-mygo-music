package app

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

func openStatsFixture(t *testing.T, pageID, data string) (*app, *ui.Tester, *music.Browse) {
	t.Helper()
	a := newTestApp()
	without(a, "isLiked")
	ch := posts(a)
	fake(a).browse = func(id string) (*music.Browse, error) {
		var page music.Browse
		err := json.Unmarshal([]byte(data), &page)
		return &page, err
	}
	a.open(route{page: pageBrowse, id: pageID})
	runPost(t, ch)
	page := a.browses[pageID].page
	if page == nil {
		t.Fatal("音源返回的区块未加载")
	}
	tt := ui.NewTester(a.view, 1120, 760)
	settled(tt)
	return a, tt, page
}

// 数字卡在宽窗口并排、窄窗口换行，条形标签和值分别位于同一行的两端。
func TestBrowseStatsAndBars(t *testing.T) {
	language := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(language) })
	_, tt, page := openStatsFixture(t, "listen", `{
		"title":"听歌足迹", "subtitle":"最近 7 天", "sections":[
			{"title":"收听概览", "empty":"empty-stats", "stats":[
				{"label":"收听时长", "value":"18 小时 06 分", "hint":"较上周多 2 小时"},
				{"label":"听过的歌曲", "value":"128 首"},
				{"label":"遇见的歌手", "value":"32 位"},
				{"label":"听歌天数", "value":"6 / 7 天"}]},
			{"title":"常听时段", "empty":"empty-bars", "bars":[
				{"label":"清晨", "value":2.5, "text":"2 小时 30 分"},
				{"label":"午后", "value":5.6, "text":"5 小时 36 分"},
				{"label":"夜晚", "value":10, "text":"10 小时"},
				{"label":"凌晨", "value":0, "text":"尚未收听"}]}
		]}`)
	stats, bars := page.Sections[0].Stats, page.Sections[1].Bars
	if len(stats) != 4 || len(bars) != 4 {
		t.Fatal("统计区块未完整解码")
	}
	for _, sec := range page.Sections {
		if _, ok := tt.Find(sec.Empty); ok {
			t.Fatal("已有统计数据的区块仍显示了空状态")
		}
	}
	first, ok1 := tt.Find(stats[0].Value)
	last, ok2 := tt.Find(stats[3].Value)
	hint, ok3 := tt.Find(stats[0].Hint)
	label, ok4 := tt.Find(bars[0].Label)
	text, ok5 := tt.Find(bars[0].Text)
	// 同一行的两个字号按基线对齐，不同平台的字体会让 Y 有几个像素以内的浮点差异。
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || math.Abs(float64(first.Y-last.Y)) > 1 || last.X <= first.X || hint.Y <= first.Y || label.Y <= hint.Y || math.Abs(float64(label.Y-text.Y)) > 1 || text.X <= label.X {
		t.Fatalf("宽窗口数字卡 %v / %v，备注 %v，条形标签与值 %v / %v", first, last, hint, label, text)
	}
	if dir := os.Getenv("MM_FRAMES"); dir != "" {
		saveFrame(t, dir, "listen.png", tt.Image())
	}
	tt.SetSize(680, 760)
	settled(tt)
	first, ok1 = tt.Find(stats[0].Value)
	last, ok2 = tt.Find(stats[3].Value)
	if !ok1 || !ok2 || last.Y <= first.Y {
		t.Fatalf("窄窗口数字卡未换行：%v / %v", first, last)
	}
}

// 即使所有条形都为零，每行的标签和音源格式化文本也应保留。
func TestBrowseAllZeroBars(t *testing.T) {
	_, tt, page := openStatsFixture(t, "listen", `{"sections":[{"bars":[
		{"label":"上午", "value":0, "text":"0 分钟"}, {"label":"下午", "value":0, "text":"未记录"}]}]}`)
	bars := page.Sections[0].Bars
	if len(bars) != 2 {
		t.Fatal("全零区块被丢弃")
	}
	var previous ui.Rect
	for _, bar := range bars {
		label, ok1 := tt.Find(bar.Label)
		text, ok2 := tt.Find(bar.Text)
		if !ok1 || !ok2 || label.Y <= previous.Y || text.X <= label.X {
			t.Fatalf("全零条形布局：标签 %v，文本 %v", label, text)
		}
		previous = label
	}
}

// 插件给已知分区追加新内容时应退回通用页，不能在报告里悄悄丢掉它。
func TestListenReportKeepsUnknownContent(t *testing.T) {
	page := &music.Browse{Sections: []music.Section{
		{Title: "总收听", Kind: "listen.total", Stats: []music.Stat{{Label: "累计", Value: "0 秒"}}},
		{Title: "年度足迹", Kind: "listen.years", Bars: []music.Bar{{Label: "2025"}}, Tracks: []music.Track{song("extra", "年度代表作")}},
	}}
	if _, ok := listenSectionsOf(page); ok {
		t.Fatal("不支持年度区块附带曲目的报告接管了页面")
	}
	if rows := browseLayout(page, "listen", 2, 2); !slices.Contains(rows, browseRow{kind: rowTrack, section: 1}) {
		t.Fatal("回退浏览页没有保留年度曲目")
	}
}

// 没有统计字段的旧浏览页仍可从第二首点播，并保留区块原有的队列顺序。
func TestBrowseTracksWithoutStats(t *testing.T) {
	a, tt, page := openStatsFixture(t, "songs", `{"sections":[{"tracks":[
		{"id":"one", "name":"曲目甲"}, {"id":"two", "name":"曲目乙"}]}]}`)
	tracks := page.Sections[0].Tracks
	if err := tt.Click(tracks[1].Name); err != nil {
		t.Fatal(err)
	}
	q, cur := a.pl.Queue(), a.pl.Current()
	if len(q) != 2 || q[0].ID != tracks[0].ID || q[1].ID != tracks[1].ID || cur == nil || cur.ID != tracks[1].ID {
		t.Fatalf("点播旧页面后队列为 %+v，当前曲目为 %+v", q, cur)
	}
}
