package app

import (
	"slices"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// setupPlayReport 把一次播放的结束交给音源回传平台（听歌打卡）。
// 总开关和按源关闭都在这里判一次，player 只负责计时和结算。
func (a *app) setupPlayReport() {
	a.pl.Record = func(source string) bool {
		if a.settings.PlayReportOff {
			return false
		}
		return !slices.Contains(a.settings.PlayReportOffSources, source)
	}
	a.pl.Reported = func(end player.PlayEnd) {
		reporter, ok := a.sourceByID(end.Track.Source).(music.PlayReporter)
		if !ok {
			return
		}
		// 插件要等网络，不能挡播放器所在的主线程。
		go reporter.Stopped(end.Track, end.Heard, end.Duration, end.Position, end.Finished)
	}
}

// canReportPlay 报告是否有源会上报播放；都没有时设置页不显示这一节。
// 直接问插件是否导出函数，不经过只缓存了常用能力的 caps。
func (a *app) canReportPlay() bool {
	for _, lib := range a.libs {
		if lib.src.Can("played") || lib.src.Can("stopped") {
			return true
		}
	}
	return false
}
