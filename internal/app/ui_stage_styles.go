package app

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
)

// The stage sets its lyrics in one of the styles of Folia's visualizers
// (github.com/chthollyphile/folia-major). Flow is the classic style in
// ui_stage.go; the others are rendered by the embedded stage.
// 律动效果按表现方式分组，卡片面板按这个顺序分节展示。
var stageStyleGroups = []struct{ id, label string }{
	{"beat", N("Beat-driven")},
	{"scene", N("Scenes")},
	{"type", N("Typography")},
	{"minimal", N("Minimal")},
}

var stageStyles = []struct{ id, label, group string }{
	{"hanabi", N("Hanabi"), "beat"},
	{"mod:iron-time:iron-time", N("IronTime"), "beat"},
	{"mod:lizi-001-particles:stage", N("Particle Lyrics"), "beat"},
	{"mod:lizi-002-starfield:stage", N("Starfield Lyrics"), "beat"},
	{"mod:lizi-010-embers:stage", N("Embers"), "beat"},
	{"mod:lizi-099-bioluma:stage", N("Bioluminescence"), "beat"},
	{"mod:lizi-629-motionpath:stage", N("Motion Path"), "beat"},
	{"mod:sample-aurora-visualizer:aurora-text", N("Aurora"), "beat"},
	{"mod:stardrift:stardrift", N("Star Tide · Galaxy"), "beat"},
	{"mod:visualizer-jump:jump-course", N("Hop"), "beat"},
	{"mod:visualizer52hz:rings", N("52Hz"), "beat"},
	{"mod:wave-light:wave-light", N("Wave Light"), "beat"},
	{"mod:wenflash:wenflash", N("Wen Flash"), "beat"},
	{"cadenza", N("Mindscape"), "scene"},
	{"fume", N("Fume"), "scene"},
	{"monet", N("Monet"), "scene"},
	{"diorama", N("Diorama"), "scene"},
	{"lumiere", N("Lumiere"), "scene"},
	{"nebbia", N("Nebbia"), "scene"},
	{"metaphor", N("Metaphor"), "scene"},
	{"machi", N("Machi"), "scene"},
	{"mod:lizi-031-cube:stage", N("CSS Cube"), "scene"},
	{"mod:lizi-542-thunderhead:stage", N("Thunderhead"), "scene"},
	{"mod:lizi-552-rainpavilion:stage", N("Rainy Jiangnan"), "scene"},
	{"mod:lizi-559-highway:stage", N("Sunset Highway"), "scene"},
	{"mod:lizi-563-arcade:stage", N("Voxel Arcade"), "scene"},
	{"mod:lizi-582-tunnel:stage", N("Tunnel Lights"), "scene"},
	{"mod:lizi-604-noir:stage", N("Noir"), "scene"},
	{"mod:lizi-614-portal:stage", N("Non-Euclidean Portal"), "scene"},
	{"mod:lizi-617-underwater:stage", N("Underwater Classroom"), "scene"},
	{"mod:lizi-621-overpass:stage", N("Overpass"), "scene"},
	{"mod:lizi-631-startrack:stage", N("Star Trails"), "scene"},
	{"mod:miside-drop:miside-drop", N("MiSide Drop"), "scene"},
	{"mod:room:room", N("Room"), "scene"},
	{"mod:vinyl-disc:disc", N("Vinyl"), "scene"},
	{"partita", N("Steps"), "type"},
	{"cappella", N("Cappella"), "type"},
	{"sonnet", N("Sonnet"), "type"},
	{"tempera", N("Tempera"), "type"},
	{"tilt", N("Tilt"), "type"},
	{"mod:cinerama:cinerama-screen", N("Cinerama"), "type"},
	{"mod:letterpress:letterpress", N("Letterpress"), "type"},
	{"mod:lizi-067-etch:stage", N("Etch"), "type"},
	{"mod:lizi-083-frost:stage", N("Frost"), "type"},
	{"mod:lizi-510-blockwall:stage", N("Block Wall"), "type"},
	{"mod:lizi-561-popart:stage", N("Pop Art"), "type"},
	{"mod:lizi-628-paperflash:stage", N("Paper Flash"), "type"},
	{"mod:lizi-imessage-504:delivered", N("Delivered"), "type"},
	{"mod:sweet-lyrics:sweet-lyrics", N("Sweet Lyrics"), "type"},
	{"mod:zichao:zichao", N("Zichao"), "type"},
	{"", N("Flow"), "minimal"},
	{"still", N("Still"), "minimal"},
	{"claddagh", N("Claddagh"), "minimal"},
	{"pendolo", N("Pendolo"), "minimal"},
	{"mod:blank:blank", N("Blank"), "minimal"},
}

var stageIntensities = []struct{ id, label string }{
	{"gentle", N("Gentle")}, {"standard", N("Balanced")}, {"lively", N("Lively")},
}

func (a *app) stageMotion(c *ui.Context) float32 {
	if c.Preferences().ReduceMotion {
		return 0
	}
	switch a.settings.StageIntensity {
	case "gentle":
		return 0.45
	case "lively":
		return 1.25
	default:
		return 1
	}
}

// 旧配置中的 classic、空值和下架的样式统一落到流光。
func stageStyleChoice(id string) struct{ id, label, group string } {
	for _, s := range stageStyles {
		if s.id == id {
			return s
		}
	}
	// 未知或已下架的样式回退到流光；分组后列表首项不再是它。
	for _, s := range stageStyles {
		if s.id == "" {
			return s
		}
	}
	return stageStyles[0]
}

func stageStyleID(id string) string {
	if id == "" {
		return "classic"
	}
	return id
}

func (a *app) stageStyleButton(c *ui.Context) {
	selected := stageStyleChoice(a.stageStyleFor(a.pl.Current()))
	b := a.npStageGlassControl(ui.ButtonBase(c.Key("stage-style")).Padding(6, 12).Gap(4).AlignItems(ui.Center).
		FocusRing(false).Label(T("Stage Style")).Tooltip(T("Stage Style")))
	fg := a.npStageControlText(b)
	b.Children(func() {
		ui.Text(c, T(selected.label)).FontSize(13).FontWeight(600).TextColor(b.AnimateColor("fg", fg, ui.Animation{Duration: 120 * time.Millisecond}))
		ui.Icon(c, iconDown).Size(12, 12).TextColor(b.AnimateColor("fg", fg, ui.Animation{Duration: 120 * time.Millisecond}))
	})
	if b.Clicked() {
		a.stagePanelOpen = true
	}
}

// sparkTime is how long a word's sparks fly.
const sparkTime = 0.6

// stageSparks throws sparks off e as a word lands, since seconds after it
// is sung, seed telling one word's from another's: short streaks of the
// accent, white-hot at first, fly out from its edge, slowing, shortening
// and fading; more and farther off a line's last word. They are drawn only
// while they fly, in frames the stage draws for the word anyway.
func stageSparks(e ui.Element, since float32, seed float64, last bool, accent ui.Color) {
	if since < 0 || since >= sparkTime {
		return
	}
	t := since / sparkTime
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		n, reach := 9, max(r.W, r.H)*0.75
		if last {
			n, reach = 16, reach*1.6
		}
		out := 1 - (1-t)*(1-t)*(1-t)
		fade := (1 - t) * (1 - t)
		color := accent.Mix(white, 0.6*(1-t))
		for i := range n {
			angle := 2 * math.Pi * (float64(i) + float64(lineRandom(seed, float64(i)))*0.7) / float64(n)
			dx, dy := float32(math.Cos(angle)), float32(math.Sin(angle))
			// From the word's edge, each at its own speed.
			edge := r.W/2*0.7*abs32(dx) + r.H/2*0.7*abs32(dy)
			head := edge + reach*(0.55+0.45*lineRandom(seed, float64(i)+50))*out
			tail := max(edge, head-reach*0.3*(1-t))
			p.Line(cx+dx*tail, cy+dy*tail, cx+dx*head, cy+dy*head, 0.8+1.6*(1-t), color.Alpha(0.9*fade))
		}
	})
}

func abs32(v float32) float32 { return max(v, -v) }

// stageUnits splits words into the units 云阶 and 倾诉 break a line
// between, as spans [from, to) of its words: a word of a language spaced
// into words, or a phrase of Chinese or Japanese up to its space or
// punctuation, cut in fours when long. Punctuation stays with the word
// before it, and a contraction is one word.
func stageUnits(words []lyrics.Word) [][2]int {
	var units [][2]int
	phrase := func(from, to int) {
		// A long run of characters, in pieces of about four.
		n := (to - from + 3) / 4
		if to-from <= 6 {
			n = 1
		}
		for k := range n {
			units = append(units, [2]int{from + (to-from)*k/n, from + (to-from)*(k+1)/n})
		}
	}
	from := 0
	for i, w := range words {
		if i == from && len(units) > 0 && strings.TrimFunc(w.Text, isMark) == "" {
			// Punctuation alone, after a break: onto the unit before.
			units[len(units)-1][1] = i + 1
			from = i + 1
			continue
		}
		// An apostrophe or hyphen joins the word to the next, as in It’s.
		last, _ := utf8.DecodeLastRuneInString(w.Text)
		if i+1 == len(words) || isMark(last) && !strings.ContainsRune("'’-", last) {
			phrase(from, i+1)
			from = i + 1
		}
	}
	return units
}

// isMark says r breaks a line: a space or punctuation.
func isMark(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) }

// wordsLength is how many characters words have, not counting spaces.
func wordsLength(words []lyrics.Word) int {
	n := 0
	for _, w := range words {
		n += utf8.RuneCountInString(strings.TrimSpace(w.Text))
	}
	return n
}

// partitaRow is a row of a line on 云阶: its words, [from, to), and where
// it sits, its guide on its left or right.
type partitaRow struct {
	from, to    int
	x, y, scale float32
	left        bool
}

// partitaRows breaks l into rows as 云阶 does, unevenly, as a hand would:
// as many as the units of its words, up to as many as fit in h.
func partitaRows(l *lyrics.Line, h float32) []partitaRow {
	units := stageUnits(l.Words)
	if len(units) == 0 {
		return nil
	}
	seed, k := float64(l.At/time.Millisecond)/1000, 0.0
	random := func() float32 { k++; return lineRandom(seed, k) }
	count := min(len(units), max(1, int(h*0.65/100)))
	rows := make([]partitaRow, 0, count)
	left, unit := len(units), 0
	for i := range count {
		n := left
		if i < count-1 {
			avg := float32(left) / float32(count-i)
			n = min(int(math.Ceil(float64(avg*1.5))), max(1, int(math.Round(float64(avg+(random()-0.5)*avg)))))
		}
		n = max(1, min(n, left-(count-i-1)))
		stagger := 20 + random()*80
		r := partitaRow{
			from:  units[unit][0],
			to:    units[unit+n-1][1],
			x:     stagger,
			y:     (float32(i) - float32(count-1)/2) * 2.5,
			scale: 0.8 + random()*0.9,
			left:  i%2 == 0,
		}
		if r.left {
			r.x = -stagger
		}
		rows = append(rows, r)
		unit += n
		left -= n
	}
	return rows
}

// partitaLine shows l on 云阶 as it is at pos: its rows stacked in the
// middle, each sliding in from the side of its guide as its first word is
// due, the words in it springing in as classic's do. The whole line is at
// opacity fade, swelling a little as it goes.
func (a *app) partitaLine(c *ui.Context, l *lyrics.Line, pos time.Duration, f, w, h, fade float32, accent ui.Color) {
	const lookahead = 80 * time.Millisecond
	motion := a.stageMotion(c)
	layout := a.lineLayout(c, l, f, w, h)
	rows, f := layout.rows, layout.size
	grow := 1 + 0.05*(1-fade)*motion
	ui.Column(c.Key(l)).Absolute().Top(0).Left(0).Right(0).Bottom(60).Center().
		Opacity(fade).Scale(grow, grow).PassThrough().Children(func() {
		for ri, row := range rows {
			words := l.Words[row.from:row.to]
			since := float32((pos - (words[0].Start - lookahead)).Seconds())
			end := float32((pos - max(words[len(words)-1].End, words[len(words)-1].Start+150*time.Millisecond)).Seconds())
			side := float32(40)
			if row.left {
				side = -40
			}
			x, scale, opacity := row.x+side, float32(0.85), float32(0)
			if since > 0 {
				e := springStep(since)
				x, scale, opacity = lerp(row.x+side, row.x, e), lerp(0.85, 1, e), clamp01(since/0.1)
			}
			if motion == 0 || !l.WordsSource {
				opacity = 1
				x, scale = row.x, 1
			}
			// The guide, a corner under the row's end, drawn in as it
			// comes, lit while it is sung.
			guide, color, alpha := easeOutCubic(since/0.4), white, float32(0.14)
			switch {
			case end > 0:
				alpha = 0.22
			case since > 0:
				color, alpha = accent, 1
			}

			shapes := layout.shapes[row.from:row.to]

			pad := f * (row.scale*1.4 - 1) / 2
			ui.Row(c.Key(ri)).AlignItems(ui.Center).Padding(3, 8).Margin(max(0, pad), 0, max(0, pad)+10, 0).
				Translate(x*motion, row.y*motion).Scale(1+(scale-1)*motion, 1+(scale-1)*motion).Opacity(opacity).
				Draw(func(p *ui.Painter, r ui.Rect) {
					if guide <= 0 {
						return
					}
					c := color.Alpha(alpha * guide)
					bottom := r.Y + r.H
					if row.left {
						p.Line(r.X-8, bottom+16, r.X-8, bottom+16-32*guide, 1, c)
						p.Line(r.X-16, bottom+8, r.X-16+(r.W+36)*guide, bottom+8, 1, c)
					} else {
						p.Line(r.X+r.W+8, bottom+16, r.X+r.W+8, bottom+16-32*guide, 1, c)
						p.Line(r.X+r.W+16, bottom+8, r.X+r.W+16-(r.W+36)*guide, bottom+8, 1, c)
					}
				}).
				Children(func() {
					for i, w := range words {
						a.stageWord(c.Key(i), w, shapes[i], pos, f, accent, !l.WordsSource)
					}
				})
		}
	})
}
