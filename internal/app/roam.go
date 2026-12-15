package app

import (
	"errors"
	"time"

	"mygo-music/internal/music"
)

const (
	roamSourceID = "mix"
)

// roamRadioName 是聚合漫游在播放器里的电台名；重启后靠它认出并重建续取。
func roamRadioName() string {
	return roamSourceID + "\x00recommend\x00" + T("Mixed Radio")
}

// roamLive 表示播放器当前挂着的就是聚合漫游。
func (a *app) roamLive() bool {
	return a.pl.Radio() == roamRadioName()
}

type roamFetch struct {
	libID  string
	tracks []music.Track
	err    error
}

// roamFetchAll 并发向每个来源要一批推荐；读站点 ID 在主线程完成，插件调用放到各自的 goroutine。
func (a *app) roamFetchAll(libs []*library) <-chan roamFetch {
	ch := make(chan roamFetch, len(libs))
	for _, lib := range libs {
		id := a.roam.picks[lib.id]
		lib := lib
		go func() {
			tracks, err := lib.src.StationNext(id)
			ch <- roamFetch{libID: lib.id, tracks: tracks, err: err}
		}()
	}
	return ch
}

// startRoam 并发取第一批推荐：哪个来源先回就用它起播，其余批次到了进缓冲。
// 各来源独立回包，单源失败只记错误，不挡住其他来源。
func (a *app) startRoam() {
	libs := a.roamSelected()
	if len(libs) == 0 {
		ensureSignal(&a.roam.config).Set(true)
		return
	}
	if a.roam.starting {
		return
	}
	a.roam.epoch++
	epoch := a.roam.epoch
	a.roam.starting, a.roam.started = true, false
	a.roam.buf = map[string][]music.Track{}
	a.roam.seen = map[string]bool{}
	a.roam.errs = map[string]string{}
	ch := a.roamFetchAll(libs)
	go func() {
		remaining := len(libs)
		timer := time.NewTimer(12 * time.Second)
		defer timer.Stop()
		for remaining > 0 {
			select {
			case f := <-ch:
				remaining--
				a.post(func() { a.roamArrived(epoch, f) })
			case <-timer.C:
				remaining = 0
			}
		}
		a.post(func() {
			if epoch != a.roam.epoch || a.roam.started {
				return
			}
			// 一路没有能播的歌：回到未开始，错误已留在各来源行上。
			a.roam.starting = false
			a.toast = T("No playable recommendations right now")
		})
	}()
}

// roamArrived 收下一个来源的批次：成功就进缓冲，还没起播的就地混排开播。
func (a *app) roamArrived(epoch uint64, f roamFetch) {
	if epoch != a.roam.epoch {
		return
	}
	a.roamTake(f)
	if !a.roam.started {
		a.playRoam()
	}
}

// roamTake 收下一个来源的批次，只入缓冲、不改变播放状态，续取和预取共用。
func (a *app) roamTake(f roamFetch) {
	if f.err != nil {
		a.roamErr(f.libID, f.err)
		return
	}
	tracks := playable(f.tracks)
	if len(tracks) == 0 {
		if a.roam.errs == nil {
			a.roam.errs = map[string]string{}
		}
		a.roam.errs[f.libID] = T("No playable recommendations right now")
		return
	}
	a.roamApply(f.libID, tracks)
}

// playRoam 用缓冲里的歌混排出首批并开播。
func (a *app) playRoam() {
	tracks := a.roamMix(a.roamSelected())
	if len(tracks) == 0 {
		return
	}
	a.roam.started, a.roam.starting = true, false
	name := roamRadioName()
	a.pl.PlayRadio(name, tracks, a.radioFeed(name))
}

// roamApply 把一个来源的批次放进缓冲，并补上来源 ID（播放和去重都靠它）。
func (a *app) roamApply(libID string, tracks []music.Track) {
	delete(a.roam.errs, libID)
	for i := range tracks {
		if tracks[i].Source == "" {
			tracks[i].Source = libID
		}
	}
	if a.roam.buf == nil {
		a.roam.buf = map[string][]music.Track{}
	}
	a.roam.buf[libID] = append(a.roam.buf[libID], tracks...)
}

// roamErr 记下单个来源的失败，不让整条漫游停下。
func (a *app) roamErr(libID string, err error) {
	msg := T("Recommendations are unavailable right now")
	if errors.Is(err, music.ErrSignIn) {
		msg = T("Sign in again to use this source")
	}
	if a.roam.errs == nil {
		a.roam.errs = map[string]string{}
	}
	a.roam.errs[libID] = msg
	if lib := a.libOf(libID); lib != nil {
		a.sourceResult(lib, "Radio", err)
	}
}

// roamMix 按固定来源顺序和权重交错取歌，跳过重复与队列里已有的同一录音。
// 重复不占配额：某个来源跳过一首，还会从它自己的缓冲里再补一首。
func (a *app) roamMix(libs []*library) []music.Track {
	return a.roamMixKnown(libs, a.pl.Queue())
}

// roamMixKnown 和 roamMix 一样混排，但只避开 known 里的录音。
// 刷新时传当前歌和播放历史，旧待播项马上要被替换，不该占掉新一批的名额。
func (a *app) roamMixKnown(libs []*library, known []music.Track) []music.Track {
	s := &a.roam
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	batch := a.settings.roamBatchOf()
	var out []music.Track
	for len(out) < batch {
		progressed := false
		for _, lib := range libs {
			quota := min(max(s.weights[lib.id], 1), 3)
			taken := 0
			for taken < quota && len(s.buf[lib.id]) > 0 {
				tr := s.buf[lib.id][0]
				s.buf[lib.id] = s.buf[lib.id][1:]
				key := tr.Source + "\x00" + tr.ID
				if tr.Unavailable || s.seen[key] || knownHasRecording(known, tr) {
					continue
				}
				s.seen[key] = true
				out = append(out, tr)
				known = append(known, tr)
				taken++
			}
			if taken > 0 {
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return out
}

// knownHasRecording 判断队列或本批里是否已有同一录音，用于跨平台去重。
func knownHasRecording(known []music.Track, tr music.Track) bool {
	for _, k := range known {
		if k.Source == tr.Source && k.ID == tr.ID {
			continue
		}
		if sameRecording(k, tr) {
			return true
		}
	}
	return false
}

// roamCollect 并发取一批，全部回来或超时后把结果交给 then（主线程）。
func (a *app) roamCollect(libs []*library, then func([]roamFetch)) {
	ch := a.roamFetchAll(libs)
	go func() {
		var results []roamFetch
		timer := time.NewTimer(12 * time.Second)
		defer timer.Stop()
	loop:
		for len(results) < len(libs) {
			select {
			case f := <-ch:
				results = append(results, f)
			case <-timer.C:
				break loop
			}
		}
		a.post(func() { then(results) })
	}()
}

// roamFeed 是播放器的续取入口：补齐缓冲里不够的来源，再混一批交回去。
func (a *app) roamFeed(got func([]music.Track)) {
	if !a.roamLive() {
		got(nil)
		return
	}
	// 恢复会话时列表页可能还没打开过，这里从设置里读回来源选择。
	a.ensureRoam()
	libs := a.roamSelected()
	if len(libs) == 0 {
		got(nil)
		return
	}
	epoch := a.roam.epoch
	var missing []*library
	for _, lib := range libs {
		if len(a.roam.buf[lib.id]) < 2 {
			missing = append(missing, lib)
		}
	}
	if len(missing) == 0 {
		got(a.roamMix(libs))
		return
	}
	a.roamCollect(missing, func(results []roamFetch) {
		if epoch != a.roam.epoch || !a.roamLive() {
			got(nil)
			return
		}
		// 已经在漫游，这里只补歌，不重新起播；恢复会话后的续取也走这条路。
		a.roam.started = true
		for _, f := range results {
			a.roamTake(f)
		}
		got(a.roamMix(libs))
	})
}

// roamPrefetch 换一批/重试时先把新歌取进缓冲，不打断当前歌曲。
func (a *app) roamPrefetch() {
	if !a.roamLive() {
		return
	}
	libs := a.roamSelected()
	epoch := a.roam.epoch
	a.roamCollect(libs, func(results []roamFetch) {
		if epoch != a.roam.epoch || !a.roamLive() {
			return
		}
		for _, f := range results {
			a.roamTake(f)
		}
	})
}

// refreshRoam 重新取一批推荐，回来时只替换尚未播放的漫游推荐：
// 当前歌、播放历史和手动插队都保留；一首都没取到就维持原队。
func (a *app) refreshRoam() {
	if !a.roamLive() {
		return
	}
	a.ensureRoam()
	libs := a.roamSelected()
	if len(libs) == 0 {
		return
	}
	// 新一轮先作废旧的回包，避免上一批迟到的结果又接进队列。
	a.roam.epoch++
	epoch := a.roam.epoch
	a.roam.buf = map[string][]music.Track{}
	a.roam.errs = map[string]string{}
	// 只避开当前歌与播放历史；旧的待播推荐马上就要被替换，不占新一批名额。
	order, at := a.pl.PlayOrder()
	queue := a.pl.Queue()
	keep := make([]music.Track, 0, at+1)
	for k := 0; k <= at && k < len(order); k++ {
		keep = append(keep, queue[order[k]])
	}
	a.roamCollect(libs, func(results []roamFetch) {
		if epoch != a.roam.epoch || !a.roamLive() {
			return
		}
		for _, f := range results {
			a.roamTake(f)
		}
		tracks := a.roamMixKnown(libs, keep)
		if len(tracks) == 0 {
			a.toast = T("No playable recommendations right now")
			return
		}
		a.pl.ReplaceRadioPending(tracks)
		a.toast = Tf("%d songs refreshed", len(tracks))
	})
}

// retryRoam 先清错误；没在漫游就重新开始，在漫游就补一批。
func (a *app) retryRoam() {
	a.roam.errs = map[string]string{}
	if a.roamLive() {
		a.roamPrefetch()
		return
	}
	a.startRoam()
}
