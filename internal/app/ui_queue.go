package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

type queueViewState struct {
	list      *ui.ListElement[int, uint64]
	current   uint64
	following bool
}

func (a *app) setNowPlayingDrawer(pane int) {
	if pane == paneQueue {
		a.queuePaneView.current = 0
	}
	a.npDrawer.Set(pane)
}

func (a *app) toggleNowPlayingDrawer(pane int) {
	if a.npDrawer.Peek() == pane {
		pane = 0
	}
	a.setNowPlayingDrawer(pane)
}

func (a *app) closeNowPlayingDrawer() bool {
	if a.npDrawer.Peek() == 0 {
		return false
	}
	a.setNowPlayingDrawer(0)
	return true
}

func (a *app) queueDrawerButton() {
	c := ui.Current()
	p := a.pal
	openPlaying := a.nowPlaying.Peek()
	button := iconButtonDyn(func() *ui.SVG { return iconQueue }, 16, func() s.Color {
		if a.queueOpen.Get() || a.npDrawer.Get() == paneQueue {
			return p.accent
		}
		return p.muted
	}, func() string { return T("Queue") }).Key("queue").Ref(&a.queueButton).Disabled(a.pl.Current() == nil)
	button.OnClick(func() {
		if a.nowPlaying.Peek() {
			if a.npPane.Peek() == paneWallGrid {
				a.toggleNowPlayingDrawer(paneQueue)
			} else {
				a.choosePane(paneQueue)
			}
			return
		}
		a.queueOpen.Set(!a.queueOpen.Peek())
		if a.queueOpen.Peek() {
			a.queueDrawer.current = 0
		}
	})
	if openPlaying {
		return
	}
	ui.PopoverBase(button, a.queueOpen, func(panel ui.Element) {
		size := c.Size()
		panel.Key("queue-drawer").Style(
			s.Margin(10, 0, 10, 0), s.Width(func() float32 { return min(380, size.Get().Width-32) }),
			s.Height(func() float32 { return max(200, size.Get().Height-playerBarHeight-topBar()-32) }),
			s.Radius(12), s.Background(p.sidebar), s.BorderWidth(1), s.BorderColor(p.hairline),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 28, Spread: -4, Color: s.RGBA(0, 0, 0, 0.18)}),
			s.TextColor(p.text), s.Padding(12), s.Gap(10))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("Up Next")).Style(s.FontSize(16), s.FontWeight(650), s.Grow(1))
			close := iconButton(iconX, 16, p.muted, T("Close Queue")).Key("close-queue").AutoFocus()
			close.OnClick(func() {
				a.queueOpen.Set(false)
				a.queueButton.Focus()
			})
		})
		ui.DynamicOn(a.ps.queueRev.Get, func(int) { a.queueDrawerContents(&a.queueDrawer, p.text, true) })
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: (playerBarHeight-32)/2 + 8})
}

func (a *app) nowPlayingDrawer(tr *music.Track, pane int, w float32) {
	comments := a.trackLib(tr).can("comments") && a.npPane.Peek() != paneWallGrid
	if pane == paneComments && !comments {
		pane = paneQueue
	}
	drawer := ui.Column().Key("np-drawer").Style(s.NoShrink(true), s.MinHeight(0), s.Overflow(s.Clip),
		s.Background(s.Hex("#1c1e22")), s.Padding(8, 14), s.Gap(8), s.TextColor(white))
	if a.npPane.Peek() == paneStage {
		drawer.Style(s.Position(s.Absolute), s.Top(a.stageControlTop()+npTabsHeight), s.Bottom(90), s.Right(0), s.Width(stageSideWidth(w)))
	} else {
		drawer.Style(s.Width(min(350, w*0.46)))
	}
	drawer.Children(func() {
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			for _, tab := range []npTab{{paneQueue, T("Up Next")}, {paneComments, T("Comments")}} {
				if tab.pane == paneComments && !comments {
					continue
				}
				color := white.Alpha(0.74)
				if tab.pane == pane {
					color = darkPalette.accent
				}
				pillButton(nil, tab.label, s.Transparent, color).Key(tab.pane).Label(tab.label).Style(s.Padding(0, 7), s.MinWidth(0), s.Shrink(1)).OnClick(func() { a.setNowPlayingDrawer(tab.pane) })
			}
			ui.Spacer()
			label := T("Close Queue")
			if pane == paneComments {
				label = T("Close Comments")
			}
			iconButton(iconX, 16, white.Alpha(0.74), label).Key("close-drawer").OnClick(func() {
				a.closeNowPlayingDrawer()
				a.queueButton.Focus()
			})
		})
		if pane == paneComments {
			a.commentsPane(tr)
			return
		}
		ui.DynamicOn(a.ps.queueRev.Get, func(int) { a.queueDrawerContents(&a.queuePaneView, white, a.npPane.Peek() != paneWallGrid) })
	})
}

func (a *app) queueDrawerContents(state *queueViewState, ink s.Color, wall bool) {
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
		label := T("Locate Current Track")
		pillButton(iconTarget, label, ink.Alpha(0.08), ink).Label(label).Key("locate-current").Style(s.Padding(0, 6)).Disabled(a.pl.Current() == nil).OnClick(func() {
			state.current = 0
			bump(a.ps.queueRev)
		})
		if tr := a.pl.Current(); wall && tr != nil && tr.ShowID == "" {
			label := T("Open Cover Wall")
			pillButton(iconWall, label, s.Transparent, ink.Alpha(0.85)).Key("open-cover-wall").Label(label).Style(s.Padding(0, 6)).OnClick(a.openQueueWall)
		}
	})
	a.queueRows(state, ink)
}

func (a *app) queueRows(state *queueViewState, ink s.Color) {
	pl := a.pl
	p := a.pal
	if state == &a.queuePaneView {
		p = darkPalette
	}
	order, at := pl.PlayOrder()
	if len(order) == 0 {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
			ui.Icon(iconQueue).Style(s.Width(30), s.Height(30), s.TextColor(ink.Alpha(0.35)))
			ui.Text(T("The queue is empty")).Style(s.FontSize(13), s.TextColor(ink.Alpha(0.6)))
		})
		return
	}
	list := ui.List(order, pl.QueueEntryID, func(index int, item ui.ListRow) {
		rowIndex := item.Index()
		entryID := pl.QueueEntryID(index)
		track := pl.Queue()[index]
		row := ui.Row().Key(entryID).Style(s.Height(58), s.Padding(0, 8, 0, 8), s.Gap(6), s.Radius(9), s.Align(s.Center)).
			ContextMenu(a.songItems(&track, ""))
		if rowIndex == at {
			row.Style(s.Background(ink.Alpha(0.09)))
		} else {
			row.Style(s.Hover(s.Background(ink.Alpha(0.05))))
		}
		row.Children(func() {
			play := ui.ButtonBase().Key("play").Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.Justify(s.Start)).Label(track.Name).Disabled(track.Unavailable)
			play.Children(func() {
				a.cover(track.Album.ImageURL, 96, 38, 6)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					playbackTitleRow(track.Name, 13, 1, ink, p)
					ui.Text(track.ArtistNames()).Style(s.FontSize(11.5), s.SingleLine(true), s.TextColor(ink.Alpha(0.55)))
				})
				ui.Text(clock(track.Length())).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(ink.Alpha(0.45)))
			})
			play.OnClick(func() { pl.JumpQueued(entryID) })
			iconButton(iconX, 14, ink.Alpha(0.5), Tf("Remove from Queue: %s", track.Name)).Key("remove").
				OnClick(func() { pl.RemoveQueued(entryID) })
		})
	})
	list.Key("queue").
		Style(s.Grow(1), s.MinHeight(0), s.Padding(4, 0, 12, 0), s.Gap(2))
	current := uint64(0)
	if at >= 0 && at < len(order) {
		current = pl.QueueEntryID(order[at])
	}
	if state.current == 0 {
		state.following = true
		list.ScrollTo(max(at, 0), s.Start)
	} else {
		first, last := 0, -1
		if state.list != nil {
			first, last = state.list.Visible()
		}
		previous := at
		if current != state.current {
			previous = -1
			for row, index := range order {
				if pl.QueueEntryID(index) == state.current {
					previous = row
					break
				}
			}
		}
		if previous >= 0 && (previous < first || previous >= last) {
			// 用户已离开当前项时停止跟随，不能因自然切歌抢回浏览位置。
			state.following = false
		}
		if current != state.current && state.following && at >= 0 {
			list.Reveal(at, 0, 1)
		}
	}
	state.current = current
	// 用户滚动或按下列表后停止跟随。
	list.OnScroll(func(ui.ScrollEvent) bool {
		state.following = false
		return false
	}).OnPointer(func(ui.PointerEvent) { state.following = false })
	state.list = list
}
