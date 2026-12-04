package app

import (
	"sort"
	"strings"

	"mygo-music/internal/music"
)

// sameRecording 判断两首是不是同一段录音：标题相同、全部歌手相同、时长相差不超过 5 秒。
// 拿不准就返回 false，宁可重复也不误删；Live、伴奏等版本保留独立身份。
func sameRecording(a, b music.Track) bool {
	if a.Name == "" || b.Name == "" || a.Duration <= 0 || b.Duration <= 0 {
		return false
	}
	if performanceVariant(a.Name) || performanceVariant(b.Name) {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(a.Name), strings.TrimSpace(b.Name)) {
		return false
	}
	if !sameArtists(a.Artists, b.Artists) {
		return false
	}
	d := a.Duration - b.Duration
	if d < 0 {
		d = -d
	}
	return d <= 5000
}

// performanceVariant 是标题里表明“另一版”的词，这类版本不能按同录音合并。
// 中文词用转义写：它们是歌曲标题里的数据，不是界面文案，而代码里默认不留中文字面量。
func performanceVariant(name string) bool {
	n := strings.ToLower(name)
	for _, word := range []string{"live", "\u73b0\u573a", "\u6f14\u5531\u4f1a", "acoustic", "\u4e0d\u63d2\u7535", "\u4f34\u594f", "instrumental", "remix", "\u6df7\u97f3"} {
		if strings.Contains(n, word) {
			return true
		}
	}
	return false
}

// sameArtists 比较歌手集合，顺序和“/”“、”“&”等写法不同不影响判断。
func sameArtists(a, b []music.Artist) bool {
	x, y := artistSet(a), artistSet(b)
	if len(x) == 0 || len(y) == 0 || len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

func artistSet(artists []music.Artist) []string {
	seen := map[string]bool{}
	var out []string
	for _, artist := range artists {
		for _, name := range strings.FieldsFunc(artist.Name, func(r rune) bool {
			return r == '/' || r == '、' || r == '&' || r == ',' || r == '，' || r == ';' || r == '；'
		}) {
			name = strings.ToLower(strings.TrimSpace(name))
			if name != "" && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}
