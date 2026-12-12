package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

const sidebarWidth = 232

func (a *app) view() {
	c := ui.Current()
	if a.stageWeb.open && (!a.nowPlaying.Get() || a.npPane.Get() != paneStage || a.pl.Current() == nil || a.pl.Current().ShowID != "" || c.WindowHidden().Get()) {
		a.leaveWebStage()
	}
	// Now Playing 关掉后，下一次打开的墙回到播放队列。
	if !a.nowPlaying.Get() {
		a.wallBrowse = nil
	}
	t := *c.Theme()
	a.pal = paletteFor(&t)
	p := a.pal
	useAccent(&t, p)
	t.Selection = p.accent.Alpha(0.3)
	c.SetTheme(&t)

	a.watchPlaybackClock()
	a.checkSleepTimer()
	ui.Dynamic(a.shortcuts)
	ui.Watch(a.nowPlaying.Get, func(open, _ bool) {
		if open {
			a.queueOpen.Set(false)
		}
	})

	// Back to the front, after the listener may have changed their
	// playlists elsewhere.
	active := c.WindowActive().Get()
	if active && a.wasBehind {
		a.freshen()
	}
	a.wasBehind = !active

	if c.Vibrancy().Get() {
		c.Root().Style(s.Background(s.Transparent))
	}
	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
	ui.Dynamic(func() { a.updateStageControls(root) })
	if !a.searchBox.Focused() && !ensureSignal(&a.commandPalette.open).Get() && !a.stagePanelOpen.Get() && (a.sharing == nil || !ensureSignal(&a.sharing.open).Get()) && !ensureSignal(&a.sleep.open).Get() && !ensureSignal(&a.recognition.open).Get() && a.playbackSwitch == nil && a.alternatives == nil && a.resourceComments == nil {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		ui.Shortcut(0, ui.KeySpace, a.pl.TogglePlay)
	}
	npOpen := ui.NewMemo(func() bool { return a.nowPlaying.Get() && (a.ps.track.Get() != nil || a.wallBrowse != nil) })
	npCovered := ui.NewMemo(func() bool { return npOpen.Get() && a.npAtRest(true) })
	root.Children(func() {
		ui.DynamicOn(func() bool { a.settingsRev.Get(); return a.settings.CoverBackdrop }, func(bool) {
			ui.Show(func() bool { return !npCovered.Get() }, func() {
				page := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
				if !c.Vibrancy().Get() && !a.settings.CoverBackdrop {
					page.Style(s.Background(p.bg))
					a.browseBackdrop = browseBackdropCache{}
				}
				page.Children(func() {
					if !c.Vibrancy().Get() && a.settings.CoverBackdrop {
						a.browseBackdropView()
					}
					// 与背景同为定位层，保证流式子内容绘制在封面氛围之上而非被定位背景覆盖。
					ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Stretch)).Children(func() {
						side := ui.Column().Style(s.Width(sidebarWidth), s.Padding(10, 4, 10, 10))
						side.Children(func() {
							card := ui.Column().Key("sidebar-glass").Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(18), s.Overflow(s.Clip))
							if !c.Vibrancy().Get() {
								g := shellGlass(p.dark, 0.40, 0.48)
								card.Material(glass.Glass{Style: glass.Regular, Clarity: 0.78, Tint: g.tint}).
									Style(s.BorderWidth(1), s.BorderColor(g.border), s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Spread: -8, Color: g.shade}))
							}
							card.Children(func() { ui.DynamicOn(a.pageRev.Get, func(int) { a.sidebar() }) })
						})
						// Keyed, so that a popover of the sidebar opening or closing
						// keeps what the page and its bars hold, their edges' fades.
						ui.Box().Key("main").Style(s.Grow(1)).Children(func() {
							// 切页只替换正文和导航，不中断播放条上的拖动。
							ui.DynamicOn(a.pageRev.Get, func(int) {
								a.content()
								a.pageTop()
							})
							ui.DynamicOn(a.ps.rev.Get, func(int) { a.playerBar() })
						})
					})
				})
			})
		})
		a.nowPlayingLayer(npOpen)
		ui.Watch(func() bool { a.npPane.Get(); return npOpen.Get() }, func(open, _ bool) { a.syncNPWindowButtons(open) })
		ui.Dynamic(func() { a.aiSuggestOverlay(npCovered.Get()) })
		ui.Dynamic(a.stageLoading)
	})
	a.backgroundTasksLayer()
	// 评论写入可能要求登录，登录框须能接收点击，取消后仍回到原草稿。
	a.resourceCommentsView()
	a.signInDialog(a.pal)
	a.installDialog(a.pal)
	a.playlistNameDialog()
	a.aiSuggestionDialog()
	a.aiRefineDialog()
	a.sourceDiagnosisView()
	a.mvDialogView()
	a.playbackSwitchView()
	a.alternativesView()
	a.mvLoginDialog()
	a.deletePlaylistDialog()
	a.stagePanel()
	// 导出、下载编码器和公开确认共用一个切换点，任务进度不能重置弹窗内的选择。
	ui.DynamicOn(a.exportRev.Get, func(int) {
		a.stageVideoDialog()
		a.stageVideoDownloadDialog()
		a.uploadAskDialog()
	})
	a.shareDialog()
	a.downloadPromptDialog()
	a.recognitionDialog()
	ui.Show(ensureSignal(&a.playlistPick.open), a.playlistPickView)
	a.roamConfigView()
	// 行封面飞向播放栏，画在页面之上、命令面板之下。
	a.coverFlightView()
	// 命令面板画在所有页面和弹窗之上。
	ui.Show(ensureSignal(&a.commandPalette.open), a.commandPaletteView)
	if a.wantSearchFocus {
		a.wantSearchFocus = false
		a.nowPlaying.Set(false)
		a.searchBox.Focus()
	}
	if a.aiToast != nil {
		c.AddToast(*a.aiToast)
		a.aiToast = nil
	}
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	a.askLikes()
	a.syncWindows()
}

func (a *app) shortcuts() {
	a.candidatesRev.Get()
	a.shareRev.Get()
	if ensureSignal(&a.commandPalette.open).Get() {
		ui.Shortcut(ui.Cmd, ui.KeyK, a.closeCommandPalette)
		ui.Shortcut(0, ui.KeyEscape, a.closeCommandPalette)
		return
	}
	ui.Shortcut(ui.Cmd, ui.KeyK, a.openCommandPalette)
	if a.nowPlaying.Get() && a.npPane.Get() == paneStage && a.pl.Current() != nil {
		ui.Shortcut(0, ui.KeyF11, a.toggleStageFullScreen)
	}
	if a.stagePanelOpen.Get() || (a.sharing != nil && ensureSignal(&a.sharing.open).Get()) || ensureSignal(&a.downloadPrompt.open).Get() || ensureSignal(&a.recognition.open).Get() || a.playbackSwitch != nil || a.alternatives != nil || a.resourceCommentsOpen.Get() {
		return
	}
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	ui.Shortcut(0, ui.KeyBack, a.back)
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		a.nowPlaying.Set(false)
		a.searchBox.Focus()
	})
	if a.nowPlaying.Get() {
		// 墙上的方向键走卡片，Enter 展开选中的卡；设置抽屉有自己的控件。
		if a.npPane.Get() == paneWall && !a.wallState.settingsOpen {
			ui.Shortcut(0, ui.KeyLeft, func() { a.wallStep(ui.KeyLeft) })
			ui.Shortcut(0, ui.KeyRight, func() { a.wallStep(ui.KeyRight) })
			ui.Shortcut(0, ui.KeyUp, func() { a.wallStep(ui.KeyUp) })
			ui.Shortcut(0, ui.KeyDown, func() { a.wallStep(ui.KeyDown) })
			ui.Shortcut(0, ui.KeyEnter, a.wallOpenFocused)
		}
		ui.Shortcut(0, ui.KeyEscape, func() {
			if a.npPane.Get() == paneStage {
				a.stageBack()
				return
			}
			// 设置和菜单在最上层，Esc 先关它们；设置走 220ms 滑出。
			if a.wallState.settingsOpen {
				a.wallCloseSettings()
				return
			}
			// 浏览墙的 Esc 先退出这次浏览，回到底下的页面。
			if a.npPane.Get() == paneWall && a.wallBrowse != nil {
				a.wallBrowse = nil
				a.nowPlaying.Set(false)
				a.wallReset()
				return
			}
			// 墙上开着预览卡：先回到当前歌的大卡并走展开动画；已经对着当前歌再按才退出。
			if a.npPane.Get() == paneWall && a.wallState.expanded {
				if a.wallState.expID != a.wallState.playingID {
					a.wallState.followNow = true
					bump(a.wallState.tick)
					return
				}
				a.nowPlaying.Set(false)
				return
			}
			// 观看模式先退回普通 MV 页，再按一次才关闭整页。
			if a.mv.watching && a.npPane.Get() == paneMV {
				a.mv.watching, a.mv.controls = false, false
				return
			}
			a.nowPlaying.Set(false)
		})
		// ⌘ and a number choose Now Playing's tab of that place.
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	}
}

// open opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open. A page of another
// source makes that source the active one.
func (a *app) open(r route) {
	a.nowPlaying.Set(false)
	if r.src == "" {
		r.src = a.route.src
	}
	if r == a.route {
		return
	}
	a.history, a.forward = append(a.history, a.route), nil
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	if r.src == "" {
		r.src = a.route.src
	}
	a.installer.marked = "" // a plugin just installed is marked until the listener leaves
	lib := a.libOf(r.src)
	if lib == nil {
		// Its source went away since: the active one's Home instead.
		r = route{page: pageHome, src: a.library.id}
		lib = a.library
	}
	a.activate(lib)
	if r != a.route {
		// 离开就作废弹窗，快速返回同一页也不能恢复旧请求或旧点击。
		a.resourceComments = nil
		a.resourceCommentsOpen.Set(false)
		a.alternatives = nil
		bump(a.candidatesRev)
		a.exitTrackSelect()
	}
	if r.page == pagePlayStats && r != a.route {
		// 每次进统计页重新读一次记录，播放中新写的条目也能看到。
		a.statsPage.loaded = false
	}
	a.route = r
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
	bump(a.pageRev)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	lib := a.libOf(r.src)
	if lib == nil {
		return
	}
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.loadPlaylist(lib, r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(lib, r.id)
	case pageAlbum:
		a.loadAlbum(lib, r.id)
	case pageShow:
		a.loadShow(lib, r.id)
	case pageShows:
		a.loadSubscribed(lib)
	case pageSimilar:
		a.loadSimilar(lib, r.id)
	case pageStations:
		a.loadStations(lib)
	case pageLiked:
		if !lib.likedPaged.loaded {
			a.loadLikedPage(lib)
		} else {
			a.freshenLiked(lib)
		}
	case pageSavedAlbums:
		if !lib.savedAlbumsPaged.loaded {
			a.loadSavedAlbums(lib)
		}
	case pageBrowse:
		a.loadBrowse(lib, r.id, false)
	case pageSection:
		if r.id != "" {
			a.loadBrowse(lib, r.id, false)
		}
	case pagePlugins:
		if r.id == communityTab {
			a.loadCommunity()
		}
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying.Get() {
		a.nowPlaying.Set(false)
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.show(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route)
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying.Set(false)
	a.show(r)
}

func (a *app) sidebar() {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	c := ui.Current()
	top := float32(12)
	if c.TitleBar().Get().Left > 0 {
		top = max(12, topBar()-6)
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(top, 8, 12, 8), s.Gap(4)).DragWindow().Children(func() {
		a.sidebarBrand()
		a.sourceSwitcher()
		if a.can("search") {
			a.searchField()
		}
		a.recognitionEntry()

		ui.ScrollView().Key("nav").TrackScroll(a.navScroll).Style(s.Grow(1), s.Margin(0, -6), s.Padding(0, 6), s.Gap(4)).Children(func() {
			for _, n := range a.sidebarItems() {
				a.navItem(n.icon, n.label, n.route)
			}
			// 聚合漫游横跨所有来源，不随当前来源的导航变化；没有可漫游的来源时不出入口。
			// 图标用跨来源的地球，避免和单源「私人漫游」的声波图标重合。
			if len(a.roamSources()) > 0 {
				a.navItem(iconGlobe, T("Mixed Radio"), route{page: pageRoam})
			}
			if a.searched.query != "" && a.searched.src == a.id {
				a.navItem(iconSearch, T("Search Results"), a.searched)
			}
			a.navItem(iconDownload, T("Downloads"), route{page: pageDownloads})
			a.navItem(iconCharts, T("Listening Stats"), route{page: pagePlayStats})
			if a.can("playlists") {
				a.myPlaylists(T("My Playlists"), a.mine, true, &a.mineCollapsed)
				a.myPlaylists(T("Saved Playlists"), a.saved, false, &a.savedCollapsed)
			}
		})

		// The plugins others made are the app's, whichever source is active.
		a.navItem(iconPlug, T("Plugins"), route{page: pagePlugins})
		a.accountRow()
	})
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying.Get() && (r.page != pageBrowse || a.route.id == r.id)
	b := ui.ButtonBase().Key(label).Style(s.Height(34), s.Padding(0, 10, 0, 10), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Justify(s.Start)).FocusRing(false)
	// 侧栏项在指针下的频率很高，底色用常驻叠层 + 姿态淡入淡出，
	// 不使用 AnimateColor（它会每帧重建整份视图）。
	hot := ui.NewSignal(false)
	b.OnHover(hot.Set)
	color := p.text
	if selected {
		color = p.accent
	}
	b.Children(func() {
		fadeLayer(p.press, func() bool { return selected }, 8)
		fadeLayer(p.hover, func() bool { return !selected && hot.Get() }, 8)
		// 选中指示条同样靠淡入淡出，选中时展开到可见。
		marker := ui.Box().Key("nav-active").Style(s.Position(s.Absolute), s.Left(-1), s.Top(9), s.Width(3), s.Height(16), s.Radius(2), s.Background(p.accent))
		marker.Style(s.Opacity(func() float32 {
			if selected {
				return 1
			}
			return 0
		}), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 160 * time.Millisecond}}))
		ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(color))
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(color))
	})
	b.OnClick(func() {
		a.open(r)
	})
}

// clearSearch empties the field and forgets the search last shown, which
// the sidebar goes back to; on its page, it goes Home.
func (a *app) clearSearch() {
	a.searched, a.query = route{}, ""
	a.dismissSuggestions()
	if a.route.page == pageSearch && !a.nowPlaying.Get() {
		a.open(route{page: pageHome})
	}
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets() (top, bottom float32) {
	top = topBar()
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar() float32 {
	c := ui.Current()
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Get().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark() {
	b := ui.Box().Key("start-mark").Style(s.Height(0)).Bounds()
	if b.W > 0 {
		top, _ := a.insets()
		a.underTop = b.Y < top+pageGap-0.5
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark() {
	c := ui.Current()
	b := ui.Box().Key("end-mark").Style(s.Height(0)).Bounds()
	if b.W > 0 {
		sz := c.Size().Get()
		_, h := sz.Width, sz.Height
		_, bottom := a.insets()
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar or the pointer is over it, and none at rest, as
// AppKit shows its edges.

// shellGlass 为悬浮玻璃侧栏、顶部导航胶囊与底部播放胶囊提供一致的浅/深色调色参数。
func shellGlass(dark bool, lightAlpha, darkAlpha float32) (res struct{ tint, border, shade s.Color }) {
	if dark {
		res.tint = s.RGBA(26, 26, 32, darkAlpha)
		res.border = s.RGBA(255, 255, 255, 0.13)
		res.shade = s.RGBA(0, 0, 0, 0.36)
		return res
	}
	res.tint = s.RGBA(255, 255, 255, lightAlpha)
	res.border = s.RGBA(255, 255, 255, 0.68)
	res.shade = s.RGBA(0, 0, 0, 0.12)
	return res
}

// pageTop is the strip over the top of a page, frosting what scrolls under
// it as macOS 26's scroll edge does, with a floating glass capsule for back/forward.
func (a *app) pageTop() {
	top, _ := a.insets()
	// 顶部条只负责拖动窗口，不画材质——浅色主题下的实心白条会盖住封面氛围。
	ui.Box().Key("top-edge").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow()
	if len(a.history) > 0 || len(a.forward) > 0 {
		g := shellGlass(a.pal.dark, 0.50, 0.54)
		pill := ui.Row().Key("nav-pill").Style(s.Position(s.Absolute), s.Top(10), s.Left(16), s.Height(34), s.Padding(0, 6, 0, 6), s.Gap(2), s.Radius(999), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(g.border), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: -4, Color: g.shade})).Material(glass.Glass{Style: glass.Regular, Clarity: 0.74, Tint: g.tint})

		pill.Children(func() {
			back := iconButton(iconBack, 17, a.pal.text.Alpha(0.75), T("Back")).Key("back").Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				back.Style(ui.LiveOpacity(0.35))
			}
			back.OnClick(func() {
				a.back()
			})
			if len(a.forward) > 0 {
				iconButton(iconForward, 17, a.pal.text.Alpha(0.75), T("Forward")).Key("forward").OnClick(func() {
					a.goForward()
				})
			}
		})
	}
}

func (a *app) content() {
	// 切页动作可能发生在列表头构建中，等下一次构建再交换页面状态。
	a.restorePagePosition()
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	switch a.route.page {
	case pageHome:
		a.homePage()
	case pagePlaylist:
		a.playlistPage()
	case pageSearch:
		a.searchPage()
	case pageStations:
		a.stationsPage()
	case pageRoam:
		a.roamPage()
	case pageArtist:
		a.artistPage()
	case pageAlbum:
		a.albumPage()
	case pageShow:
		a.showPage()
	case pageShows:
		a.showsPage()
	case pageSimilar:
		a.similarPage()
	case pageLiked:
		a.likedPage()
	case pageSavedAlbums:
		a.savedAlbumsPage()
	case pageBrowse:
		a.browsePage()
	case pageSection:
		a.sectionPage()
	case pageDownloads:
		a.downloadPage()
	case pagePlugins:
		a.pluginsPage()
	case pagePlayStats:
		a.playStatsPage()
	case pageStatsRecap:
		a.statsRecapPage()
	}
	// 从队列的「播放自」回来：列表已经建好，滚到当前歌。
	if loc := a.locate; loc != nil && loc.r == a.route {
		a.locate = nil
		if a.trackList != nil {
			a.trackList.ScrollTo(loc.row+1, s.Start)
		}
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load. Where the source wants the
// listener to sign in or set it up, it offers that.
func (a *app) centered(err string, retry func()) {
	top, bottom := a.insets()
	ui.Column().Style(s.Grow(1), s.Padding(top, 0, bottom, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Text(err).Style(s.TextColor(a.pal.muted), s.FontSize(13), s.TextAlign(s.Center), s.MaxWidth(520))
		ui.Row().Style(s.Gap(10)).Children(func() {
			a.remedy()
			if retry != nil {
				ui.Button(T("Retry")).Key("retry").OnClick(func() {
					retry()
				})
			}
		})
	})
}

// remedy is a button that takes the listener where the source's error can be
// fixed, if it said one.
func (a *app) remedy() {
	lib := a.library
	switch {
	case lib.needsSignIn && lib.signedOut():
		ui.PrimaryButton(T("Sign In")).Key("sign-in").OnClick(func() {
			a.promptSignIn(lib)
		})
	case lib.needsSetup:
		ui.PrimaryButton(T("Open Plugins")).Key("setup").OnClick(func() {
			a.openPlugins()
		})
	}
}

// Loading what the pages show.

// homeFresh is how long what Home shows stays good. A plugin's picks may change
// by the hour; the app may stay open overnight.
const homeFresh = time.Hour

// loadHome loads what the Home of a source shows: its own page if it makes one
// up, else what it played lately, the playlists being the sidebar's.
func (a *app) loadHome(lib *library) {
	lib.homeLoading, lib.homeErr = true, ""
	at := time.Now()
	epoch := lib.pageEpoch
	go func() {
		var home *music.Browse
		var recent []music.Track
		var homeErr, recentErr error
		if lib.can("home") {
			home, homeErr = lib.src.Home()
		}
		if home == nil || len(home.Sections) == 0 {
			home = nil
			if lib.can("recent") {
				recent, recentErr = lib.src.Recent()
			}
		}
		a.post(func() {
			if !a.libraryCurrent(lib, epoch) {
				return
			}
			defer bump(a.pageRev)
			lib.homeLoading = false
			// 临时失败不能抹掉可操作缓存；成功的空结果仍然可以清空旧内容。
			if homeErr == nil && recentErr == nil || home != nil || len(recent) > 0 {
				lib.home, lib.recent = home, recent
			}
			lib.homeAt = at
			switch {
			case homeErr != nil:
				lib.homeErr = a.problem(lib, homeErr, T("Couldn't load this page"), "Home")
			case recentErr != nil:
				lib.homeErr = a.problem(lib, recentErr, T("Couldn't load this page"), "Home")
			default:
				if lib.can("home") || lib.can("recent") {
					a.sourceResult(lib, "Home", nil)
				}
			}
		})
	}()
}

// freshenHome loads the home page again a while after it last did.
func (a *app) freshenHome() {
	lib := a.library
	if !lib.homeLoading && !lib.homeAt.IsZero() && time.Since(lib.homeAt) > homeFresh {
		a.loadHome(lib)
	}
}

// listsFresh is how long the listener's playlists and liked songs, as last
// loaded, are taken to be what the source has. They change elsewhere too, in
// its own apps and on its website: opened again after it, or as the window
// comes back to the front, they are asked for anew.
const listsFresh = 30 * time.Second

// loadPlaylist loads a playlist's page, and plays it once it has, if thenPlay.
// Loaded a while ago, it shows as it was while it's asked for anew.
func (a *app) loadPlaylist(lib *library, id string, thenPlay bool) {
	if pl := lib.playlists[id]; pl != nil {
		if thenPlay {
			a.playQueueFromRoute(route{page: pagePlaylist, src: lib.id, id: id}, pl.Name, pl.Tracks, firstPlayable(pl.Tracks))
		}
		if !lib.freshPl[id] && time.Since(lib.plAt[id]) > listsFresh {
			a.freshenPlaylist(lib, id)
		}
		return
	}
	if lib.loadingPl[id] {
		return
	}
	lib.loadingPl[id] = true
	delete(lib.plErr, id)
	at := time.Now()
	epoch := lib.pageEpoch
	go func() {
		pl, err := answered(lib.src.Playlist(id))
		a.post(func() {
			// 账号或来源换代后，旧响应不能改写新缓存，也不能触发旧账号的登录提示。
			if !a.libraryCurrent(lib, epoch) {
				return
			}
			defer bump(a.pageRev)
			delete(lib.loadingPl, id)
			if err != nil {
				lib.plErr[id] = a.problem(lib, err, T("Couldn't load this playlist"), "Playlist")
				return
			}
			a.sourceResult(lib, "Playlist", err)
			lib.playlists[id], lib.plAt[id] = pl, at
			if thenPlay {
				a.playQueueFromRoute(route{page: pagePlaylist, src: lib.id, id: id}, pl.Name, pl.Tracks, firstPlayable(pl.Tracks))
			}
		})
	}()
}

// freshenPlaylist asks for a loaded playlist anew, which shows as it was until
// the answer takes its place. Failing, it stays as it was.
func (a *app) freshenPlaylist(lib *library, id string) {
	was := lib.playlists[id]
	before := *was
	lib.freshPl[id] = true
	at := time.Now()
	epoch := lib.pageEpoch
	go func() {
		pl, err := answered(lib.src.Playlist(id))
		a.post(func() {
			if !a.libraryCurrent(lib, epoch) {
				return
			}
			delete(lib.freshPl, id)
			a.sourceResult(lib, "Playlist", err)
			// Changed in the app meanwhile, its songs or name, or forgotten:
			// what's there is newer than what was asked for.
			if err != nil || lib.playlists[id] != was || !sameList(was.Tracks, before.Tracks) ||
				was.Name != before.Name || was.Saved != before.Saved {
				return
			}
			lib.playlists[id], lib.plAt[id] = pl, at
			bump(a.pageRev)
		})
	}()
}

// sameList reports whether x and y are one list, not two alike: the app's
// changes to a playlist's songs make a new one.
func sameList(x, y []music.Track) bool {
	return len(x) == len(y) && (len(x) == 0 || &x[0] == &y[0])
}

// freshen asks anew for what the listener keeps of the active source, as
// the window comes back to the front: their playlists, and the page showing
// if it's one of them.
func (a *app) freshen() {
	lib := a.library
	if lib == nil || !lib.started {
		return
	}
	if time.Since(lib.mineAt) > listsFresh {
		a.loadMine(lib)
	}
	if r := a.route; r.src == lib.id && (r.page == pagePlaylist || r.page == pageLiked) {
		a.load(r)
	}
}

func firstPlayable(tracks []music.Track) int {
	for i := range tracks {
		if !tracks[i].Unavailable {
			return i
		}
	}
	return 0
}

// sidebarItem is an entry of the sidebar.
type sidebarItem struct {
	icon  *ui.SVG
	label string
	route route
}

// builtinPages are the app's pages a source's sidebar can have, each with what
// it needs the source to do, and how it's called and looks by default.
var builtinPages = map[string]struct {
	page  pageKind
	needs string
	label string
	icon  func() *ui.SVG
}{
	"home":        {pageHome, "", "Home", func() *ui.SVG { return iconHome }},
	"liked":       {pageLiked, "liked", "Liked Songs", func() *ui.SVG { return iconHeart }},
	"savedAlbums": {pageSavedAlbums, "savedAlbums", "Saved Albums", func() *ui.SVG { return iconAlbum }},
	"stations":    {pageStations, "stations", "Radio", func() *ui.SVG { return iconRadio }},
	"shows":       {pageShows, "shows", "Podcasts", func() *ui.SVG { return iconPodcast }},
}

// sidebarItems is what the source's Navigation says the sidebar has, or else an
// entry for each of the app's pages it can do.
func (a *app) sidebarItems() []sidebarItem {
	var items []sidebarItem
	nav := a.src.Info().Navigation
	if len(nav) == 0 {
		for _, name := range []string{"home", "liked", "savedAlbums", "stations", "shows"} {
			nav = append(nav, music.NavItem{Builtin: name})
		}
	}
	for _, n := range nav {
		if n.Builtin == "" {
			if a.can("browse") {
				items = append(items, sidebarItem{navIcon(n.Icon), n.Title, route{page: pageBrowse, id: n.Page}})
			}
			continue
		}
		b, ok := builtinPages[n.Builtin]
		if !ok || b.needs != "" && !a.can(b.needs) {
			continue
		}
		item := sidebarItem{b.icon(), n.Title, route{page: b.page}}
		if item.label == "" {
			item.label = T(b.label)
		}
		if n.Icon != "" {
			item.icon = navIcon(n.Icon)
		}
		items = append(items, item)
	}
	return items
}

// builtinTitle is what the source calls one of the app's pages, or else what the
// app does.
func (a *app) builtinTitle(name string) string {
	for _, n := range a.src.Info().Navigation {
		if n.Builtin == name && n.Title != "" {
			return n.Title
		}
	}
	return T(builtinPages[name].label)
}

// sourceSwitcher chooses the active source, once there is another. It takes no
// room of its own: beside the window buttons where they sit over the sidebar, in
// the strip they leave empty, and elsewhere just a line of text atop it. It
// drops down a list of the sources, in the colors of the account menu, with a
// check by the active one.
func (a *app) sourceSwitcher() {
	c := ui.Current()
	if len(a.libs) < 2 {
		return
	}
	p := a.pal
	const height = 24
	chosen := ui.NewSignal(a.library.id)
	sel := ui.SelectBase(chosen)
	b := sel.Trigger.Key("source").Style(s.Height(height), s.PaddingX(7), s.Gap(4), s.Radius(7), s.Align(s.Center)).
		FocusRing(false).Label(T("Plugin"))
	if left := c.TitleBar().Get().Left; left > 0 {
		// 外层已有 10px 边距，窗口按钮旁的来源选择器也扣除这段外边距。
		b.Style(s.Position(s.Absolute), s.Top(max(4, (topBar()-height)/2-10)), s.Left(max(4, left+2)), s.MaxWidth(sidebarWidth-left-26))
	} else {
		b.Style(s.AlignSelf(s.Start), s.Margin(0, 0, 4, -7), s.MaxWidth(sidebarWidth-32))
	}
	hot := ui.NewSignal(false)
	b.OnHover(hot.Set)
	b.Style(s.Background(func() s.Color {
		if hot.Get() || sel.Open() {
			return p.hover
		}
		return s.Transparent
	}))
	b.Children(func() {
		ui.Text(a.name()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(func() s.Color {
			if hot.Get() || sel.Open() {
				return p.text
			}
			return p.muted
		}), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		ui.Icon(iconUpDown).Style(s.Width(11), s.Height(11), s.TextColor(p.faint))
	})
	pop := popoverColors(p.dark)
	sel.Popup(func(panel ui.Element) {
		panel.Style(s.Margin(6, 0, 0, 0), s.Padding(5), s.Gap(1), s.MinWidth(180), s.MaxWidth(sidebarWidth+60),
			s.Radius(12), s.Background(pop.fill), s.BorderWidth(0.5), s.BorderColor(pop.edge),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: s.RGBA(0, 0, 0, 0.2)}))
		for _, lib := range a.libs {
			name := lib.name()
			item := sel.Item(lib.id).Label(name).Style(s.Height(30), s.PaddingX(8), s.Gap(8), s.Radius(7), s.Align(s.Center),
				s.Hover(s.Background(p.press)), s.FocusVisible(s.Background(p.press)))
			item.Children(func() {
				ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.text), s.NoShrink(true), s.Opacity(func() float32 {
					if chosen.Get() == lib.id {
						return 1
					}
					return 0
				}))
				ui.Text(name).Style(s.FontSize(13), s.TextColor(p.text), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			})
		}
	})
	b.OnChange(func() { a.switchSource(chosen.Peek()) })
}
