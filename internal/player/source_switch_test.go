package player

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"mygo-music/internal/music"
)

type switchTestSource struct{ recordingSource }

// 连续查不到状态时远端可能还在播放，候选必须等到远端确认停播才能接管。
func TestSwitchSourceWaitsForRemoteStop(t *testing.T) {
	for _, tt := range []struct {
		name        string
		alreadyStop bool
		pauseErr    error
		checkErr    error
		stillPlays  bool
		resume      bool
		timeout     bool
	}{
		{name: "confirmed"},
		{name: "already paused", alreadyStop: true},
		{name: "pause rejected", pauseErr: music.ErrUnavailable},
		{name: "pause acknowledged but status unknown", checkErr: music.ErrUnavailable},
		{name: "pause acknowledged but still playing", stillPlays: true},
		{name: "resume while pause is in flight", resume: true},
		{name: "timeout while pause is in flight", timeout: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				local, _, source := transitionPlayerFixture(t)
				r := newRemoteRig(t, 2)
				r.p.newOutput = local.newOutput
				r.p.Source = func(id string) music.Source {
					if id == "remote" {
						return r.src
					}
					return switchTestSource{recordingSource{source}}
				}
				playing := playingState("a", 10000)
				r.src.set(playing, nil)
				r.poll(remoteSettle + time.Millisecond)
				// 查询失败期间假远端仍保存正在播放 A 的状态。
				r.src.set(playing, music.ErrUnavailable)
				for range remoteFailures {
					r.poll(time.Second)
				}
				r.drain()
				fb, originalErr, pos := r.p.Feedback(), r.p.Err(), r.p.Position()
				stage := r.p.StagePlaybackID()
				ids := []uint64{r.p.QueueEntryID(0), r.p.QueueEntryID(1)}
				stopped := &music.RemoteState{TrackID: "a", Position: 10000}
				if tt.alreadyStop {
					r.src.set(stopped, nil)
				}
				pauseDone := make(chan struct{})
				r.src.pause = func() error {
					<-pauseDone
					if tt.pauseErr == nil {
						state := stopped
						if tt.stillPlays {
							state = playing
						}
						r.src.set(state, tt.checkErr)
					}
					return tt.pauseErr
				}
				var failure error
				if !r.p.SwitchSource(fb, music.Track{ID: "alternate", Source: "alt"}, func(err error) { failure = err }) {
					t.Fatal("未接受换源候选")
				}
				synctest.Wait()
				r.drain()
				synctest.Wait()
				select {
				case cmd := <-r.src.cmd:
					if tt.alreadyStop || cmd != "pause" {
						t.Errorf("换源时向旧来源发出了 %q", cmd)
					}
				default:
					if !tt.alreadyStop {
						t.Error("远端状态不明却没有尝试暂停")
					}
				}
				if !tt.alreadyStop && (r.p.Current().ID != "a" || r.p.out != nil || failure != nil) {
					t.Error("暂停还未返回就处理了候选交接")
				}
				if tt.resume {
					r.p.TogglePlay()
				}
				if tt.timeout {
					time.Sleep(46 * time.Second) // synctest 虚拟时钟，不等待真实时间。
					synctest.Wait()
					r.drain()
					if failure != ErrSourceSwitchRemoteNotStopped || r.p.sourceSwitch != nil || r.p.out != nil {
						t.Error("暂停阻塞超过预算时没有及时释放候选并报告失败")
					}
				}
				close(pauseDone)
				synctest.Wait()
				r.drain()
				q, _ := r.p.Session()
				if q.At != 0 || !slices.Equal(q.Order, []int{0, 1}) || q.Queue[1].ID != "b" ||
					r.p.QueueEntryID(0) != ids[0] || r.p.QueueEntryID(1) != ids[1] {
					t.Error("换源改变了队列身份、顺序或其他曲目")
				}
				if tt.resume {
					r.await("resume")
					if failure != nil || q.Queue[0].ID != "a" || r.p.Current().ID != "a" ||
						r.p.StagePlaybackID() != stage || !r.p.Playing() || r.p.Err() != "" || r.p.out != nil {
						t.Error("用户主动恢复后，迟到的停播确认接管了原曲")
					}
				} else if tt.pauseErr != nil || tt.checkErr != nil || tt.stillPlays || tt.timeout {
					if failure != ErrSourceSwitchRemoteNotStopped || q.Queue[0].ID != "a" || r.p.Current().ID != "a" || r.p.StagePlaybackID() != stage ||
						r.p.Feedback() != fb || r.p.Err() != originalErr || r.p.Position() != pos || r.p.Playing() || r.p.out != nil {
						t.Error("未确认远端停播时应报告失败，并完整保留原播放状态")
					}
				} else if failure != nil || q.Queue[0].ID != "alternate" || r.p.Current().Source != "alt" ||
					!r.p.Playing() || r.p.Position() != 0 {
					t.Error("远端停播后应在原队列位置从零播放候选")
				}
				r.p.stop()
				synctest.Wait()
				r.drain()
			})
		})
	}
}

// 远程恢复后，旧候选的迟到结果不能再交接，也不能报告已失效请求的失败。
func TestSwitchSourceRejectsRemoteRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		local, _, source := transitionPlayerFixture(t)
		source.gateID, source.gate = "alternate", make(chan struct{})
		r := newRemoteRig(t, 1)
		r.p.newOutput = local.newOutput
		r.p.Source = func(id string) music.Source {
			if id == "remote" {
				return r.src
			}
			return switchTestSource{recordingSource{source}}
		}
		r.src.set(nil, music.ErrUnavailable)
		for range remoteFailures {
			r.poll(time.Second)
		}
		r.drain()
		fb := r.p.Feedback()
		if !r.p.CanSwitchSource(fb) {
			t.Fatal("远程播放失败没有提供换源入口")
		}
		if !r.p.SwitchSource(fb, music.Track{ID: "alternate", Source: "alt"}, func(error) { t.Error("恢复后仍报告旧候选失败") }) {
			t.Fatal("候选被拒绝")
		}
		synctest.Wait()
		r.p.TogglePlay()
		r.await("resume")
		r.src.set(playingState("a", 10000), nil)
		r.poll(remoteSettle + time.Millisecond)
		r.drain()
		if !r.p.Playing() || r.p.CanSwitchSource(fb) {
			t.Error("远程恢复后旧失败仍可换源")
		}
		stage, entry := r.p.StagePlaybackID(), r.p.QueueEntryID(0)
		close(source.gate)
		synctest.Wait()
		r.drain()
		q, _ := r.p.Session()
		if r.p.Current().Source != "remote" || r.p.Current().ID != "a" || !r.p.Playing() ||
			r.p.StagePlaybackID() != stage || r.p.QueueEntryID(0) != entry || q.Queue[0].Source != "remote" {
			t.Error("旧候选替换了已经恢复的远程播放")
		}
		r.p.stop()
		synctest.Wait()
		r.drain()
	})
}

// B 的预加载失败只能留给原曲尾处理，不能用 B 的失败提示替换仍是当前项的 A。
func TestSwitchSourceRejectsNextTrackFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, posted, source := transitionPlayerFixture(t)
		source.fail = "b"
		p.Source = func(string) music.Source { return switchTestSource{recordingSource{source}} }
		p.PlayQueue([]music.Track{{ID: "a", Source: "test"}, {ID: "b", Source: "test"}}, 0)
		for step := 0; step < 20 && (p.transitionNext == nil || p.transitionNext.blocked == nil); step++ {
			advanceTransitionPlayer(p, posted, 480)
		}
		if p.transitionNext == nil || p.transitionNext.blocked == nil || p.Current().ID != "a" || !p.Playing() || p.Err() != "" {
			t.Fatal("要先看到 B 预加载失败，同时 A 仍在播放且没有失败提示")
		}
		stage := p.StagePlaybackID()
		ids := []uint64{p.QueueEntryID(0), p.QueueEntryID(1)}
		candidate := music.Track{ID: "b-live", Source: "alt"}
		if p.SwitchSource(p.Feedback(), candidate, func(error) {}) {
			t.Error("A 播放中不应接受 B 的候选")
		}
		for step := 0; step < 450 && p.Err() == ""; step++ {
			advanceTransitionPlayer(p, posted, 480)
		}
		if p.Feedback().Failure == "" || p.Playing() {
			t.Fatal("曲尾应沿用下一首失败提示并停止")
		}
		if p.SwitchSource(p.Feedback(), candidate, func(error) { t.Error("错误目标不应请求候选流") }) {
			t.Error("B 的失败提示允许换源替换 A")
		}
		for range 5 {
			synctest.Wait()
			pumpTransitionPosts(posted)
		}
		q, _ := p.Session()
		if p.Current().ID != "a" || p.Current().PlaybackID != "recording:a" || p.StagePlaybackID() != stage ||
			q.At != 0 || q.Order[q.At] != 0 || q.Queue[0].ID != "a" || q.Queue[1].ID != "b" ||
			p.QueueEntryID(0) != ids[0] || p.QueueEntryID(1) != ids[1] {
			t.Fatalf("下一首失败改写了当前曲或队列: current=%+v queue=%+v", p.Current(), q)
		}
		// 失败的是下一首：点重试必须指向 B，不能重播已经播完的 A。
		p.RetryCurrent(p.Feedback().Attempt)
		if p.Current().ID != "b" || p.QueueEntryID(p.order[p.at]) != ids[1] {
			t.Fatal("重试未指向原失败位置")
		}
		p.stop()
		time.Sleep(200 * time.Millisecond)
		pumpTransitionPosts(posted)
	})
}

// 原失败提示对应的候选即使在切歌后才返回，也不能覆盖新当前曲。
func TestSwitchSourceDoesNotOverrideNextTrack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, posted, source := transitionPlayerFixture(t)
		source.fail = "original"
		source.gateID, source.gate = "alternate", make(chan struct{})
		p.Source = func(string) music.Source { return switchTestSource{recordingSource{source}} }
		p.Restore(Session{Queue: []music.Track{{ID: "original", Source: "test"}, {ID: "next", Source: "test"}}, Order: []int{0, 1}})
		synctest.Wait()
		pumpTransitionPosts(posted)
		if p.Err() == "" {
			t.Fatal("原曲没有产生失败提示")
		}
		nextID := p.QueueEntryID(1)
		if !p.SwitchSource(p.Feedback(), music.Track{ID: "alternate", Source: "alt"}, func(error) { t.Error("被切歌取消的候选报告了失败") }) {
			t.Fatal("候选被拒绝")
		}
		synctest.Wait()
		p.JumpQueued(nextID)
		synctest.Wait()
		pumpTransitionPosts(posted)
		if !p.Playing() || p.Current().ID != "next" || p.Current().PlaybackID != "recording:next" {
			t.Fatal("切歌后没有开始播放下一队列项")
		}
		stage := p.StagePlaybackID()
		close(source.gate)
		synctest.Wait()
		pumpTransitionPosts(posted)
		q, _ := p.Session()
		if !p.Playing() || p.Current().ID != "next" || p.Current().PlaybackID != "recording:next" ||
			p.Err() != "" || p.StagePlaybackID() != stage || q.At != 1 || q.Queue[0].ID != "original" || q.Queue[1].ID != "next" || p.QueueEntryID(1) != nextID {
			t.Fatalf("旧候选覆盖了切歌后的当前曲或队列: current=%+v queue=%+v", p.Current(), q)
		}
		p.stop()
		time.Sleep(200 * time.Millisecond)
		pumpTransitionPosts(posted)
	})
}

// 原来源重试开始后，先前已选的候选即使可播也不能再接管。
func TestSwitchSourceDoesNotOverrideRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, posted, source := transitionPlayerFixture(t)
		source.fail = "original"
		source.gateID, source.gate = "alternate", make(chan struct{})
		p.Source = func(string) music.Source { return switchTestSource{recordingSource{source}} }
		p.Restore(Session{Queue: []music.Track{{ID: "original", Source: "test"}}, Order: []int{0}, Position: 2000})
		synctest.Wait()
		pumpTransitionPosts(posted)
		fb := p.Feedback()
		if !p.SwitchSource(fb, music.Track{ID: "alternate", Source: "alt"}, func(error) { t.Error("canceled candidate reported a failure") }) {
			t.Fatal("candidate rejected")
		}
		synctest.Wait()
		p.RetryCurrent(fb.Attempt)
		close(source.gate)
		synctest.Wait()
		pumpTransitionPosts(posted)
		if p.Current().ID != "original" || p.Position() != 2*time.Second || p.Err() == "" {
			t.Fatal("candidate overrode the original retry")
		}
	})
}

func (switchTestSource) Can(name string) bool { return name == "stream" }

// 手动换源成功后从零开播，只替换当前队列项，保留顺序和每个位置的身份。
func TestSwitchSourceStartsFromBeginning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, posted, source := transitionPlayerFixture(t)
		source.fail = "original"
		p.Source = func(string) music.Source { return switchTestSource{recordingSource{source}} }
		p.Restore(Session{
			Queue: []music.Track{{ID: "next", Source: "test"}, {ID: "original", Source: "test"}},
			Order: []int{1, 0}, Position: 2000, Shuffle: true, Repeat: RepeatOne,
		})
		synctest.Wait()
		pumpTransitionPosts(posted)
		if p.Err() == "" || p.Position() != 2*time.Second {
			t.Fatal("did not start from a failed restore at a nonzero position")
		}
		ids := []uint64{p.QueueEntryID(0), p.QueueEntryID(1)}
		stage := p.stagePlaybackID
		if !p.SwitchSource(p.Feedback(), music.Track{ID: "live", Source: "alt"}, func(error) { t.Error("candidate failed") }) {
			t.Fatal("candidate rejected")
		}
		synctest.Wait()
		pumpTransitionPosts(posted)
		if !p.Ready() || !p.Playing() || p.Position() != 0 || p.Err() != "" {
			t.Fatalf("did not start at zero: ready=%v playing=%v position=%v error=%q", p.Ready(), p.Playing(), p.Position(), p.Err())
		}
		if tr := p.Current(); tr.ID != "live" || tr.Source != "alt" || tr.PlaybackID != "recording:live" || p.stagePlaybackID == stage {
			t.Fatalf("playback identity did not switch: %+v", tr)
		}
		session, _ := p.Session()
		if len(session.Queue) != 2 || session.Queue[0].ID != "next" || session.Queue[1].PlaybackID != "recording:live" ||
			!slices.Equal(session.Order, []int{1, 0}) || session.At != 0 || !session.Shuffle || session.Repeat != RepeatOne ||
			p.QueueEntryID(0) != ids[0] || p.QueueEntryID(1) != ids[1] {
			t.Fatalf("queue was rebuilt or changed order: %+v", session)
		}
		p.stop()
		time.Sleep(200 * time.Millisecond)
		pumpTransitionPosts(posted)
	})
}
