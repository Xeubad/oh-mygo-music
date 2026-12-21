package app

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 随机搭配在首次查看时会分配样式。分享未播放的歌曲不应留下分配记录。
func (a *app) sharePlayerLook(tr *music.Track) stageLook {
	if !a.settings.StageRandom {
		return a.stageLookFor(tr)
	}
	song := a.stageSong(tr)
	player := app{settings: a.settings}
	player.settings.StageAssignments = map[string]string{song.key: a.settings.StageAssignments[song.key]}
	player.stagePalette.picks = a.stagePalette.picks
	return player.storedStageLook(song, a.songStagePalette(song))
}

func (a *app) shareStageEditor(d *shareDraft, disabled bool) {
	current := func() shareStageLook {
		if d.stage != nil {
			return *d.stage
		}
		return a.shareStageFor(&d.track)
	}
	name := T("Follow Player")
	if d.stage != nil {
		name = T(stageStyleChoice(d.stage.Style).label)
	}
	a.shareMenu(T("Design Stage"), name, disabled, func(m *ui.Menu) {
		look := current()
		apply := func() {
			d.stage = &look
			d.onlineRevision++
			a.requestShareRender()
		}
		m.Item(T("Change Cover…")).Disabled(d.coverLoading).OnClick(func() { a.changeShareCover(d) })
		m.Separator()
		m.Submenu(T("Stage Style"), func(styles *ui.Menu) {
			for _, group := range stageStyleGroups {
				styles.Submenu(T(group.label), func(items *ui.Menu) {
					for _, opt := range stageStyles {
						if opt.group != group.id {
							continue
						}
						items.Item(T(opt.label)).Radio(look.Style == opt.id).OnClick(func() {
							if look.Style == opt.id {
								return
							}
							look.Style = opt.id
							look.Tuning = a.stageTuning(a.sharePlayerLook(&d.track), stageStyleID(opt.id))
							apply()
						})
					}
				})
			}
		}).Trailing(name)
		m.Submenu(T("Stage background"), func(items *ui.Menu) {
			for _, opt := range stageBackgrounds {
				if opt.id == "url" {
					continue
				}
				items.Item(T(opt.label)).Radio(look.Bg == opt.id).OnClick(func() {
					if look.Bg == opt.id {
						return
					}
					look.Bg = opt.id
					look.BgTuning = a.stageTuning(a.sharePlayerLook(&d.track), "bg:"+opt.id)
					apply()
				})
			}
		}).Trailing(stageBackgroundLabel(look.Bg))
		shareStageTuningMenu(m, &look, apply)
		choice := func(title string, field *string, options []struct{ id, label string }) {
			var selected string
			m.Submenu(T(title), func(items *ui.Menu) {
				for _, opt := range options {
					if *field == opt.id {
						selected = T(opt.label)
					}
					items.Item(T(opt.label)).Radio(*field == opt.id).OnClick(func() {
						if *field == opt.id {
							return
						}
						*field = opt.id
						apply()
					})
				}
			}).Trailing(selected)
		}
		choice(N("Appearance"), &look.Appearance, []struct{ id, label string }{{"dark", N("Dark")}, {"light", N("Light")}})
		choice(N("Motion Intensity"), &look.Intensity, stageIntensities)
		m.Submenu(T("Lyric size"), func(items *ui.Menu) {
			for _, opt := range []struct {
				label string
				scale float32
			}{{N("Small"), .84}, {N("Medium"), 1}, {N("Large"), 1.18}} {
				items.Item(T(opt.label)).Radio(look.FontScale == opt.scale).OnClick(func() {
					if look.FontScale == opt.scale {
						return
					}
					look.FontScale = opt.scale
					apply()
				})
			}
		}).Trailing(fmt.Sprintf("%.0f%%", 100*look.FontScale))
		choice(N("Stage Language"), &look.Language, stageLanguages)
		m.Separator()
		m.Item(T("Auto wave when no lyrics")).Checked(!look.DisableNoLyricsWave).OnClick(func() {
			look.DisableNoLyricsWave = !look.DisableNoLyricsWave
			apply()
		})
		if !look.DisableNoLyricsWave {
			choice(N("Instrumental Wave"), &look.WaveStyle, stageWaveStyles)
		}
		m.Separator()
		m.Item(T("Restore Player Settings")).OnClick(func() {
			d.stage = nil
			d.onlineRevision++
			a.requestShareRender()
		})
	}).Style(style.MaxWidth(124))
}

// 与播放器的快捷调参使用同一组字段。只替换本次编辑的键，保留其他细调。
func shareStageTuningMenu(m *ui.Menu, look *shareStageLook, apply func()) {
	read := func(raw json.RawMessage) map[string]json.RawMessage {
		var values map[string]json.RawMessage
		if json.Unmarshal(raw, &values) != nil || values == nil {
			return make(map[string]json.RawMessage)
		}
		return values
	}
	set := func(raw *json.RawMessage, key, value string) {
		values := read(*raw)
		values[key] = json.RawMessage(value)
		if next, err := json.Marshal(values); err == nil && !bytes.Equal(*raw, next) {
			*raw = next
			apply()
		}
	}
	switch look.Style {
	case "fume":
		caption, next := N("Camera: Smooth"), `"stepped"`
		if string(read(look.Tuning)["cameraTrackingMode"]) == `"stepped"` {
			caption, next = N("Camera: Stepped"), `"smooth"`
		}
		m.Item(T(caption)).OnClick(func() { set(&look.Tuning, "cameraTrackingMode", next) })
	case "partita":
		caption, next := N("Guide lines: On"), "false"
		if string(read(look.Tuning)["showGuideLines"]) == "false" {
			caption, next = N("Guide lines: Off"), "true"
		}
		m.Item(T(caption)).OnClick(func() { set(&look.Tuning, "showGuideLines", next) })
	}
	if look.Bg == "common" {
		m.Submenu(T("Cover opacity"), func(items *ui.Menu) {
			opacity := .75
			_ = json.Unmarshal(read(look.BgTuning)["opacity"], &opacity)
			for _, amount := range []float64{0, .25, .5, .75, 1} {
				items.Item(fmt.Sprintf("%.0f%%", amount*100)).Radio(amount == opacity).OnClick(func() {
					set(&look.BgTuning, "opacity", fmt.Sprint(amount))
				})
			}
		})
	}
}
