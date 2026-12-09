package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/recognition"
)

// The entry sits under the search field, where a listener looks for things
// to play, and only on the systems that have a recorder. It opens the panel;
// it does not start listening by itself.
func (a *app) recognitionEntry(c *ui.Context) {
	if !recognitionAvailable() {
		return
	}
	p := a.pal
	b := ui.ButtonBase(c.Key("recognize-song")).Height(32).Radius(9).PaddingX(10).Gap(8).
		AlignItems(ui.Center).FocusRing(false).Margin(0, 0, 14, 0).
		Label(T("Listen for a song")).Tooltip(T("Recognize the song that's playing"))
	if a.recognition.open {
		b.Background(p.accent.Alpha(0.14)).Border(1, p.accent.Alpha(0.5))
	} else {
		b.Background(p.hover).Border(1, p.hairline)
	}
	b.Children(func() {
		color := p.muted
		if a.recognition.open {
			color = p.accent
		}
		ui.Icon(c, iconMic).Size(15, 15).TextColor(color)
		ui.Text(c, T("Listen for a song")).FontSize(12.5).TextColor(p.text).SingleLine().Shrink(1).MinWidth(0)
	})
	if b.Clicked() {
		a.startRecognition()
	}
}

// recognitionDialog is the panel over the app: what the round is doing, what
// it found, or why it could not. Closing it by Esc, its backdrop or its
// button stops the round, so no recorder outlives the panel.
func (a *app) recognitionDialog(c *ui.Context) {
	wasOpen := a.recognition.open
	d := &a.recognition
	p := a.pal
	ui.DialogBase(c.Key("recognition"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(440).Padding(20).Radius(18).Gap(12).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		panel.Children(func() {
			ui.Column(c).Gap(10).Children(func() { a.recognitionBody(c, d) })
		})
	})
	if wasOpen && !a.recognition.open {
		a.stopRecognition()
	}
}

// recognitionBody is what the panel shows for the round's phase.
func (a *app) recognitionBody(c *ui.Context, d *recognitionState) {
	p := a.pal
	title := T("Listen for a song")
	switch d.phase {
	case recListening:
		title = T("Listening…")
	case recMatching:
		title = T("Recognizing…")
	case recDone:
		if !d.noMatch {
			title = T("Which song is this?")
		}
	case recFailed:
		title = T("Couldn't recognize the song")
	}
	ui.Text(c, title).FontSize(17).FontWeight(700)
	switch d.phase {
	case recListening:
		a.recognitionSourcePicker(c, d)
		ui.Text(c, a.recognitionListeningText(d)).
			FontSize(12.5).TextColor(p.muted)
		ui.Progress(c, float64(d.progress))
		ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
			if pillButton(c.Key("recognition-cancel"), nil, T("Cancel"), p.hover.Over(p.bg), p.text).Clicked() {
				a.stopRecognition()
			}
		})
	case recMatching:
		ui.Text(c, T("The fingerprint is computed on this computer. Only the fingerprint is sent, with no audio and no account.")).
			FontSize(12.5).TextColor(p.muted)
		ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
			if pillButton(c.Key("recognition-cancel"), nil, T("Cancel"), p.hover.Over(p.bg), p.text).Clicked() {
				a.stopRecognition()
			}
		})
	case recDone:
		if d.noMatch {
			ui.Text(c, T("Nothing was recognized. Try again with the music closer, or a quieter room.")).
				FontSize(12.5).TextColor(p.muted)
		} else {
			ui.Text(c, T("Found on NetEase Cloud Music. Choose a version to search for in your own sources.")).
				FontSize(12.5).TextColor(p.muted)
			for _, cand := range d.candidates {
				a.recognitionCandidateRow(c, cand)
			}
		}
		a.recognitionFooter(c, d)
	case recFailed:
		// 失败后仍可换一路来源重试；切换会停掉旧采集并重开。
		a.recognitionSourcePicker(c, d)
		ui.Text(c, a.recognitionFailureText(d)).FontSize(12.5).TextColor(p.muted)
		a.recognitionFooter(c, d)
	}
}

// recognitionListeningText says which source the round is hearing. 系统声音
// 明说是输出混音，不暗示按进程隔离。
func (a *app) recognitionListeningText(d *recognitionState) string {
	switch d.active {
	case recSourceApp:
		return T("Listening to what's playing in this app for about 3 seconds. The audio is used here and not saved.")
	case recSourceSystem:
		return T("Listening to this computer's output mix for about 3 seconds. The audio is used here and not saved.")
	default:
		return T("Hold the music near this computer for about 3 seconds. The recording is used here and not saved.")
	}
}

// recognitionSourcePicker is the three sources a round can listen to. Picking
// one stops the current capture and starts the same round from that source;
// an explicit source is never swapped for another behind the listener's back.
func (a *app) recognitionSourcePicker(c *ui.Context, d *recognitionState) {
	p := a.pal
	sources := []struct {
		key, label, tooltip string
		src                 recSource
	}{
		{"recognition-source-app", T("This app"), T("Read the song this app is playing, without pausing it."), recSourceApp},
		{"recognition-source-system", T("System audio"), T("Record this computer's output mix. Other sounds and this app's own playback can be included; pause what you don't want to recognize."), recSourceSystem},
		{"recognition-source-ambient", T("Ambient"), T("Record the room with the microphone, for another device's sound."), recSourceAmbient},
	}
	ui.Row(c).Gap(6).Children(func() {
		for _, s := range sources {
			selected := d.active == s.src
			bg, fg := p.hover, p.text
			if selected {
				bg, fg = p.accent.Alpha(0.16), p.accent
			}
			b := ui.ButtonBase(c.Key(s.key)).Height(30).Radius(8).PaddingX(12).AlignItems(ui.Center).
				FocusRing(false).Label(s.label).Tooltip(s.tooltip).Background(bg)
			if b.Hovered() && !selected {
				b.Background(p.hover.Over(p.bg))
			}
			b.Children(func() {
				ui.Text(c, s.label).FontSize(12).FontWeight(600).TextColor(fg).SingleLine()
			})
			if b.Clicked() {
				a.switchRecognitionSource(s.src)
			}
		}
	})
}

// recognitionCandidateRow is one song the service named, as its own entry:
// the ID is the service's, and pressing it searches the listener's sources
// for a version they can play.
func (a *app) recognitionCandidateRow(c *ui.Context, cand recognition.Candidate) {
	p := a.pal
	key := "recognition-candidate:" + cand.ID
	row := ui.ButtonBase(c.Key(key)).Padding(10).Radius(10).AlignItems(ui.Center).FocusRing(false).
		Label(cand.Name).Background(p.hover)
	row.Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, cand.Name).FontSize(14).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
			if artists := strings.Join(cand.Artists, "、"); artists != "" {
				ui.Text(c, artists).FontSize(12).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
			}
			if cand.Album != "" {
				ui.Text(c, cand.Album).FontSize(11).TextColor(p.faint).SingleLine().Shrink(1).MinWidth(0)
			}
		})
		ui.Text(c, T("Search")).FontSize(12).TextColor(p.accent)
	})
	if row.Clicked() {
		a.searchRecognitionCandidate(cand)
	}
}

// recognitionFooter is the buttons of a finished round: search again, or
// close. Nothing is played or queued from here.
func (a *app) recognitionFooter(c *ui.Context, d *recognitionState) {
	p := a.pal
	ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
		if pillButton(c.Key("recognition-retry"), nil, T("Try Again"), p.hover.Over(p.bg), p.text).Clicked() {
			a.restartRecognition()
		}
		if pillButton(c.Key("recognition-close"), nil, T("Close"), p.accent, p.onAccent).Clicked() {
			a.stopRecognition()
		}
	})
}

// restartRecognition closes the finished round and begins another from the
// same choice, explicit or implicit.
func (a *app) restartRecognition() {
	a.beginRecognition(a.recognition.source)
}

// recognitionFailureText says what went wrong, in words a listener can act
// on: a device problem, system audio, silence, audio a fingerprint cannot
// use, a timeout, or the service itself. 内录时的设备与格式问题不是麦克风
// 能解决的。
func (a *app) recognitionFailureText(d *recognitionState) string {
	switch d.failure {
	case recHost:
		return T("The song recognition component isn't available on this computer.")
	case recSystem:
		return T("System audio isn't available. Check the computer's output device, then try again.")
	case recSilence:
		if d.active == recSourceSystem {
			return T("Nothing was heard from the computer's output. Play some sound, then try again.")
		}
		return T("Nothing was heard. Check that the sound is playing and the volume is up, then try again.")
	case recDevice:
		if d.internal {
			return T("This app's audio could not be read. Start a song, or choose another source.")
		}
		return T("No microphone is available, or the system did not allow it. Check the microphone and its permission, then try again.")
	case recFormat:
		if d.internal {
			return T("This song is too short to recognize. Try another song.")
		}
		return T("The microphone's audio could not be used. Try another input device.")
	case recTimeout:
		return T("Recognizing took too long. Try again.")
	default:
		return T("The song recognition service is unavailable right now. Try again later.")
	}
}
