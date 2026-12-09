package app

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
)

// 命令面板：⌘K 打开，输入命令或队列里的歌，↑↓ 选择、Enter 执行、Esc 关闭。
// 命令标题按当前语言显示，匹配同时认英文、中文和拼音（textMatches）。

type commandPaletteState struct {
	open      bool
	query     string
	at        int
	lastQuery string
	box       ui.Handle
	focus     bool
	matches   []paletteItem
}

// paletteItem 是命令面板的一行：显示的文字、右侧提示和执行动作。
type paletteItem struct {
	title string
	hint  string
	run   func()
}

const (
	paletteLimit     = 9 // 面板一次最多显示的行数
	paletteSongLimit = 6 // 队列歌最多占几行，命令优先
)

func (a *app) openCommandPalette() {
	st := &a.commandPalette
	if st.open {
		return
	}
	st.open, st.query, st.at, st.lastQuery = true, "", 0, ""
	st.focus = true
}

func (a *app) closeCommandPalette() {
	st := &a.commandPalette
	st.open, st.matches, st.focus = false, nil, false
}

// paletteCommands 是面板里的命令，随当前状态变化（没有歌就不列播控）。
func (a *app) paletteCommands() []paletteItem {
	var out []paletteItem
	if a.pl.Current() != nil {
		play := T("Play")
		if a.pl.Playing() {
			play = T("Pause")
		}
		out = append(out, paletteItem{play, "Space", a.pl.TogglePlay})
		out = append(out, paletteItem{T("Previous"), "", a.pl.Prev})
		out = append(out, paletteItem{T("Next"), "", a.pl.Next})
	}
	for _, n := range a.sidebarItems() {
		r := n.route
		out = append(out, paletteItem{title: n.label, run: func() { a.open(r) }})
	}
	out = append(out, paletteItem{T("Settings…"), paletteShortcut(","), a.openSettings})
	out = append(out, paletteItem{T("Search"), paletteShortcut("F"), func() { a.wantSearchFocus = true }})
	if src := a.playSource; src != nil && src.title != "" {
		source := *src
		out = append(out, paletteItem{Tf("Playing from %s", source.title), T("Locate"), func() {
			a.open(source.r)
			a.locate = &locateRequest{r: source.r, row: source.row}
		}})
	}
	if a.pl.Current() != nil {
		for _, t := range a.npTabs() {
			pane := t.pane
			out = append(out, paletteItem{title: t.label, hint: T("Now Playing"), run: func() {
				a.nowPlaying = true
				a.choosePane(pane)
			}})
		}
	}
	return out
}

// paletteShortcut 写面板里的快捷键提示，按平台换前缀。
func paletteShortcut(key string) string {
	if runtime.GOOS == "darwin" {
		return "⌘" + key
	}
	return "Ctrl+" + key
}

// paletteMatches 按输入过滤命令和队列歌；空输入列出全部命令。
func (a *app) paletteMatches(query string) []paletteItem {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(words) == 0 {
		commands := a.paletteCommands()
		return commands[:min(len(commands), paletteLimit)]
	}
	var out []paletteItem
	for _, cmd := range a.paletteCommands() {
		if paletteWordsMatch(words, cmd.title, cmd.hint) {
			out = append(out, cmd)
		}
	}
	out = append(out, a.paletteSongs(words)...)
	return out[:min(len(out), paletteLimit)]
}

// paletteWordsMatch 要求每个词都出现在标题或提示里，可以是拼音。
func paletteWordsMatch(words []string, fields ...string) bool {
	for _, word := range words {
		matched := false
		for _, field := range fields {
			if textMatches(word, field) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// paletteSongs 是队列里匹配的歌，点了就跳到那一项播放。
func (a *app) paletteSongs(words []string) []paletteItem {
	queue := a.pl.Queue()
	order, _ := a.pl.PlayOrder()
	var out []paletteItem
	for _, qidx := range order {
		if qidx < 0 || qidx >= len(queue) {
			continue
		}
		tr := &queue[qidx]
		if !trackMatches(words, tr) {
			continue
		}
		entry := a.pl.QueueEntryID(qidx)
		out = append(out, paletteItem{title: tr.Name, hint: tr.ArtistNames(), run: func() {
			a.pl.JumpQueued(entry)
		}})
		if len(out) >= paletteSongLimit {
			break
		}
	}
	return out
}

// runCommandAt 执行当前选中的行；先关面板，命令自己打开页面或窗口。
func (a *app) runCommandAt(i int) {
	st := &a.commandPalette
	if i < 0 || i >= len(st.matches) {
		return
	}
	run := st.matches[i].run
	a.closeCommandPalette()
	if run != nil {
		run()
	}
}

// commandPaletteView 把面板画在所有页面之上。
func (a *app) commandPaletteView(c *ui.Context) {
	st := &a.commandPalette
	if !st.open {
		return
	}
	p := a.pal
	w, h := c.Size()
	if st.query != st.lastQuery {
		st.at, st.lastQuery = 0, st.query
	}
	st.matches = a.paletteMatches(st.query)
	if st.at >= len(st.matches) {
		st.at = max(0, len(st.matches)-1)
	}
	// 遮罩吃掉指针，点空白处关闭面板。
	ui.Box(c.Key("command-overlay")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.RGBA(0, 0, 0, 0.45)).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				a.closeCommandPalette()
			}
			return true
		})
	panelW := min(float32(560), w-80)
	panel := ui.Column(c.Key("command-panel")).Absolute().Top(min(float32(96), h*0.14)).
		Left((w-panelW)/2).Width(panelW).Radius(14).
		Background(p.bg).Border(1, p.hairline).Shadow(0, 18, 48, -8, ui.RGBA(0, 0, 0, 0.45)).
		Clip().HandleInput(func(ui.InputEvent) bool { return true })
	panel.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind != ui.InputKeyDown {
			return
		}
		switch ev.Key {
		case ui.KeyUp:
			st.at = max(0, st.at-1)
		case ui.KeyDown:
			st.at = min(max(0, len(st.matches)-1), st.at+1)
		case ui.KeyEnter:
			if !ev.Repeat {
				a.runCommandAt(st.at)
			}
		case ui.KeyEscape:
			a.closeCommandPalette()
		}
	})
	panel.Children(func() {
		ui.Row(c).Height(52).Padding(0, 16).AlignItems(ui.Center).Background(p.hover).Children(func() {
			ui.Icon(c, iconSearch).Size(16, 16).TextColor(p.muted)
			ui.TextInputBase(c.Key("command-query"), &st.query).Bind(&st.box).Grow(1).MinWidth(0).
				FontSize(16).PaddingStart(10).Placeholder(T("Type a command or song")).Label(T("Search"))
			if st.focus {
				st.box.Focus(c)
				st.focus = false
			}
		})
		ui.Box(c).Height(1).Margin(0, 4).Background(p.hairline)
		if len(st.matches) == 0 {
			ui.Row(c).Height(64).Padding(0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, T("Nothing found")).FontSize(13).TextColor(p.muted)
			})
		}
		for i, item := range st.matches {
			index := i
			row := ui.ButtonBase(c.Key("command-"+item.title)).Row().Gap(10).Height(38).Padding(0, 16).
				AlignItems(ui.Center).FocusRing(false).Label(item.title)
			switch {
			case i == st.at:
				row.Background(p.accent.Alpha(0.14))
			case row.Hovered():
				row.Background(p.hover)
			}
			row.Children(func() {
				ui.Text(c, item.title).FontSize(13.5).FontWeight(600).TextColor(p.text).SingleLine().Grow(1)
				if item.hint != "" {
					ui.Text(c, item.hint).FontSize(11.5).FontWeight(500).TextColor(p.muted).SingleLine()
				}
			})
			if row.Clicked() {
				a.runCommandAt(index)
			}
		}
		ui.Box(c).Height(1).Margin(0, 4).Background(p.hairline)
		ui.Row(c).Height(32).Padding(0, 16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("↑↓ to choose · ↵ to run · Esc to close")).FontSize(11.5).TextColor(p.muted)
		})
	})
}
