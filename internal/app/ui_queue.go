package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type queueViewState struct {
	list      *ui.ListElement[int, uint64]
	current   uint64
	following bool
}

func (a *app) queueDrawerButton() {
	c := ui.Current()
	p := a.pal
	color := p.muted
	if a.queueOpen.Peek() {
		color = p.accent
	}
	button := iconButton(iconQueue, 16, color, T("Queue")).Key("queue").Ref(&a.queueButton)
	button.OnClick(func() {
		a.queueOpen.Set(!a.queueOpen.Peek())
		if a.queueOpen.Peek() {
			a.queueDrawer.current = 0
		}
	})
	sz := c.Size().Get()
	_, height := sz.Width, sz.Height
	ui.PopoverBase(button, a.queueOpen, func(panel ui.Element) {
		sz := c.Size().Get()
		width, _ := sz.Width, sz.Height
		panel.Style(
			s.Margin(10, 0, 10, 0), s.Width(min(400, width-sidebarWidth-24)),
			s.Height(max(200, height-playerBarHeight-topBar()-32)),
			s.Radius(14), s.Background(p.sidebar), s.BorderWidth(1), s.BorderColor(p.hairline),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 28, Spread: -4, Color: s.RGBA(0, 0, 0, 0.18)}),
			s.TextColor(p.text), s.Padding(12), s.Gap(10))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(iconQueue).Style(s.Width(18), s.Height(18), s.TextColor(p.muted))
			ui.Text(T("Up Next")).Style(s.FontSize(16), s.FontWeight(650), s.Grow(1))
			ui.Textf("%d", len(a.pl.Queue())).Style(s.FontSize(12), s.TextColor(p.muted))
			close := iconButton(iconX, 16, p.muted, T("Close Queue")).Key("close-queue").AutoFocus()
			close.OnClick(func() {
				a.queueOpen.Set(false)
				a.queueButton.Focus()
			})
		})
		ui.Button(T("Locate Current Track")).Key("locate-current").Disabled(a.pl.Current() == nil).OnClick(func() {
			a.queueDrawer.current = 0
		})
		a.queueRows(&a.queueDrawer, p.text)
		panel.Key("queue-drawer")
	}, popoverPlace(ui.SideTop, s.End))
}

func (a *app) queueRows(state *queueViewState, ink s.Color) {
	pl := a.pl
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
					ui.Text(track.Name).Style(s.FontSize(13), s.FontWeight(550), s.SingleLine(true), s.TextColor(ink))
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
		if previous >= 0 && (previous < first || previous > last) {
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
