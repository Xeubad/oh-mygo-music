package app

import (
	"strings"

	"mygo-music/internal/music"
)

// 旧音源只给本地化标题，不提供 Section.Kind 和 Stat.Kind；这里把标题映射回稳定标识，
// 避免未升级的音源让听歌报告消失。新音源给了 kind 时以 kind 为准。
// 本文件的中文字符串是音源数据契约，因此豁免 i18n 的中文扫描。

func listenSectionKind(sec *music.Section) string {
	if sec.Kind != "" {
		return sec.Kind
	}
	switch sec.Title {
	case "总收听":
		return "listen.total"
	case "本周分布":
		return "listen.week"
	case "本月分布":
		return "listen.month"
	case "年度足迹":
		return "listen.years"
	case "今日收听":
		return "listen.today"
	case "本月排行":
		return "listen.rank"
	case "最近报告":
		return "listen.recap"
	}
	if strings.HasPrefix(sec.Title, "最近报告 · ") {
		return "listen.recap"
	}
	return ""
}

// isFavoriteStat 判断旧音源周报里的统计项是否属于歌曲、歌手、风格这些偏好数据。
func isFavoriteStat(label string) bool {
	return strings.Contains(label, "歌曲") || strings.Contains(label, "歌手") || strings.Contains(label, "风格") || strings.Contains(label, "最爱")
}

// statKind 把统计项归到偏好卡片的图标类型；新音源直接给 kind，旧音源按标签回退。
func statKind(stat *music.Stat) string {
	if stat.Kind != "" {
		return stat.Kind
	}
	switch {
	case strings.Contains(stat.Label, "歌手"):
		return "artist"
	case strings.Contains(stat.Label, "歌曲"):
		return "song"
	case strings.Contains(stat.Label, "风格"):
		return "style"
	}
	return ""
}
