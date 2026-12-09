package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// settingsView lets tests exercise the settings content without the main shell.
func (a *app) settingsView(c *ui.Context) {
	t := *c.Theme()
	p := paletteFor(&t)
	useAccent(&t, p)
	c.SetTheme(&t)
	c.Root().Background(p.bg)
	if a.shortcutEdit.recording == "" {
		c.OnShortcut(ui.Cmd, ui.KeyF, func() { a.settingsSearchBox.Focus(c) })
	}
	a.settingsContent(c, p)
	a.signInDialog(c, p)
}

// Disabling the current source in settings leaves its management page open.
func TestSettingsRouteDisableCurrentSource(t *testing.T) {
	a := newTestApp()
	first := a.library
	next := addFake(a, newFakeSource("other"))
	a.settingsPage = "plugins"
	tt := ui.NewTester(a.view, 1100, 780)
	clickShortcut(t, tt, T("Settings"))
	clickSettingRole(t, tt, ui.RoleSwitch, Tf("Enable %s", first.name()))
	if a.library != next || a.route != (route{page: pageSettings, src: next.id}) {
		t.Fatalf("disabling the current source went to %+v", a.route)
	}
	tt.Key(0, ui.KeyBack)
	if a.route != (route{page: pageHome, src: next.id}) {
		t.Fatalf("back to the disabled source did not fall back to Home: %+v", a.route)
	}
}

// Settings opens inside the main shell and Back returns to the browsed page.
func TestSettingsRouteBackAndForward(t *testing.T) {
	a := newTestApp()
	original := a.route
	a.pl.Cue([]music.Track{song("1", "Test track")})
	tt := ui.NewTester(a.view, 880, 600)
	clickShortcut(t, tt, T("Settings"))
	tt.Frame()
	if _, found := tt.Find(T("Search Settings")); a.route == original || !found {
		t.Fatal("settings did not open in the main content")
	}
	settings := a.route
	clickShortcut(t, tt, T("Open Now Playing"))
	if !a.nowPlaying {
		t.Fatal("the player could not open Now Playing over settings")
	}
	tt.Key(0, ui.KeyBack)
	settled(tt)
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route != original {
		t.Fatalf("Back went to %+v, want %+v", a.route, original)
	}
	tt.Key(0, ui.KeyForward)
	tt.Frame()
	if a.route != settings {
		t.Fatalf("Forward went to %+v, want %+v", a.route, settings)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	if !tt.Focused(T("Search Settings")) {
		t.Fatal("Find did not focus settings search")
	}
	tt.Type("cover")
	tt.TypeKey(0, ui.KeySpace, " ")
	tt.Type("backdrop")
	if a.settingsQuery != "cover backdrop" {
		t.Fatalf("settings search lost input: %q", a.settingsQuery)
	}
	tt.Key(ui.Cmd, ui.KeyW)
	if a.route != original {
		t.Fatal("Close did not go back from settings")
	}
}

// The previous mode-dependent lock prevented editing saved cover settings while the cover was hidden.
func TestMainSettingsBackdropSlidersDragAndSave(t *testing.T) {
	for _, mode := range []struct {
		name       string
		cover, fog bool
	}{
		{name: "cover", cover: true},
		{name: "cover off"},
		{name: "fog", cover: true, fog: true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			a := newTestApp()
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			a.settings.CoverBackdrop, a.settings.Fog = mode.cover, mode.fog
			initial := a.settings.CoverBackdropStyle
			if err := a.settings.save(); err != nil {
				t.Fatal(err)
			}
			readStyle := func() coverBackdropStyle {
				t.Helper()
				data, err := os.ReadFile(a.settings.path)
				if err != nil {
					t.Fatal(err)
				}
				var persisted settings
				if err := json.Unmarshal(data, &persisted); err != nil {
					t.Fatal(err)
				}
				return persisted.CoverBackdropStyle
			}
			tt := ui.NewTester(a.view, 880, 600)
			tt.SetDark(true)
			tt.SetVibrancy(true)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			clickShortcut(t, tt, T("Settings"))
			for _, slider := range []struct {
				label string
				value *float64
			}{
				{T("Backdrop Blur"), &a.settings.CoverBackdropStyle.Blur},
				{T("Backdrop Shade"), &a.settings.CoverBackdropStyle.Shade},
			} {
				info, ok := tt.AccessByRole(ui.RoleSlider, slider.label)
				if !ok || info.Disabled {
					t.Fatalf("%s unavailable in %s mode", slider.label, mode.name)
				}
				r := info.Bounds
				y := r.Y + r.H/2
				diskBefore := readStyle()
				tt.Press(r.X+r.W*0.24, y)
				pressed := *slider.value
				tt.Move(r.X+r.W*0.76, y)
				if *slider.value <= pressed {
					t.Fatalf("%s did not follow the pointer after press: %g → %g", slider.label, pressed, *slider.value)
				}
				if readStyle() != diskBefore {
					t.Fatal("settings were written while the slider was held")
				}
				tt.Release(r.X+r.W*0.76, y)
				if got := readStyle(); got != a.settings.CoverBackdropStyle || got == initial {
					t.Fatalf("release did not persist the adjusted style: %+v", got)
				}
				beforeKey := *slider.value
				tt.Key(0, ui.KeyLeft)
				if *slider.value >= beforeKey || readStyle() != a.settings.CoverBackdropStyle {
					t.Fatalf("keyboard adjustment did not update and save %s", slider.label)
				}
			}
		})
	}
}

// Compare Home, Plugins and Settings over the same backdrop in light and dark themes.
func TestTranslucentPagesFrames(t *testing.T) {
	dir := framesDir(t)
	for _, scenario := range []struct {
		name     string
		dark     bool
		backdrop bool
	}{
		{name: "plain-light"},
		{name: "plain-dark", dark: true},
		{name: "cover-light", backdrop: true},
		{name: "cover-dark", dark: true, backdrop: true},
	} {
		a := newTestApp()
		a.settings.CoverBackdrop = scenario.backdrop
		tracks := framesTracks(a)
		a.home = &music.Browse{Sections: []music.Section{{Title: "Recently Played", Tracks: tracks}}}
		a.pl.Cue(tracks[:1])
		tt := ui.NewTester(a.view, 1180, 780)
		tt.SetDark(scenario.dark)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		for _, target := range []struct {
			name string
			page pageKind
		}{{"home", pageHome}, {"plugins", pagePlugins}, {"settings", pageSettings}} {
			a.open(route{page: target.page})
			settled(tt)
			name := fmt.Sprintf("panels-%s-%s.png", scenario.name, target.name)
			saveFrame(t, dir, name, tt.Image())
		}
	}
}

// Plugins and Settings keep keyboard navigation but hide the redundant floating button.
func TestManagedPagesHideFloatingNavigation(t *testing.T) {
	for _, page := range []pageKind{pagePlugins, pageSettings} {
		t.Run(fmt.Sprint(page), func(t *testing.T) {
			a := newTestApp()
			a.route = route{page: page, src: a.library.id}
			a.history = []route{{page: pageHome, src: a.library.id}}
			tt := ui.NewTester(a.view, 1180, 780)
			tt.Frame()
			if _, found := tt.Find(T("Back")); found {
				t.Fatal("managed page shows the redundant floating Back button")
			}
			tt.Key(0, ui.KeyBack)
			tt.Frame()
			if a.route.page != pageHome {
				t.Fatalf("keyboard Back was removed with the button: route=%+v", a.route)
			}
		})
	}
}

// The account menu replaces the separate settings entry only while signed in.
func TestSettingsRouteFromAccountMenu(t *testing.T) {
	a := newTestApp()
	a.accountAsked = false
	tt := ui.NewTester(a.view, 1000, 720)
	clickShortcut(t, tt, T("Settings"))
	tt.Key(0, ui.KeyBack)
	a.accountAsked = true
	a.account = &music.Account{ID: "listener", Name: "Test Listener"}
	tt.Frame()
	if _, found := tt.Find(T("Settings")); found {
		t.Fatal("confirmed account still has a separate Settings entry")
	}
	clickShortcut(t, tt, a.account.Name)
	clickShortcut(t, tt, T("Settings…"))
	if a.route.page != pageSettings || a.accountOpen {
		t.Fatal("account menu did not open settings and dismiss itself")
	}
	clickShortcut(t, tt, a.account.Name)
	clickShortcut(t, tt, T("Sign Out"))
	tt.Key(0, ui.KeyBack)
	clickShortcut(t, tt, T("Settings"))
	if a.account != nil || a.route.page != pageSettings {
		t.Fatal("the standalone settings entry did not return after sign-out")
	}
}

// Leaving settings for another source ends recording and Back restores settings without restarting it.
func TestSettingsRouteSwitchSourceCancelsRecording(t *testing.T) {
	a := newTestApp()
	first := a.library
	other := addFake(a, newFakeSource("other"))
	registrar := newFakeShortcutRegistrar()
	cfg := completeShortcuts(nil)
	cfg.Enabled = true
	a.globalShortcuts = newShortcutManager(cfg, registrar, a.globalShortcutAction)
	a.globalShortcuts.retry()
	a.settingsPage = "shortcuts"
	tt := ui.NewTester(a.view, 1000, 720)
	clickShortcut(t, tt, T("Settings"))
	clickShortcut(t, tt, Tf("Change %s shortcut", T("Play / Pause")))
	if a.shortcutEdit.recording != shortcutPlay || !a.globalShortcuts.paused {
		t.Fatal("recording did not start")
	}
	tt.Key(0, ui.KeyEscape)
	if a.shortcutEdit.recording != "" || a.globalShortcuts.paused || a.route.page != pageSettings {
		t.Fatal("Escape did not cancel recording in settings")
	}
	clickShortcut(t, tt, Tf("Change %s shortcut", T("Play / Pause")))
	clickShortcut(t, tt, T("Plugin"))
	clickShortcut(t, tt, other.name())
	if a.library != other || a.route.page != pageHome || a.shortcutEdit.recording != "" || a.globalShortcuts.paused {
		t.Fatal("switching sources did not leave settings and restore shortcuts")
	}
	tt.Key(0, ui.KeyBack)
	if a.library != first || a.route.page != pageSettings || a.settingsPage != "shortcuts" || a.shortcutEdit.recording != "" {
		t.Fatal("Back did not restore the original settings route without recording")
	}
}

// An aggregate sign-in uses the main modal; cancelling restores navigation and retry still signs in to the chosen platform.
func TestSettingsRouteAggregateSignIn(t *testing.T) {
	a, src, _, post := platformSettings(t)
	original := a.route
	a.settingsPage = "plugins"
	tt := ui.NewTester(a.view, 1200, 1000)
	clickShortcut(t, tt, T("Settings"))
	label := T("Sign In") + " " + aggregatePlatformName("qs")
	clickShortcut(t, tt, label)
	settled(tt)
	if !a.signIn.open || a.signIn.platform != "qs" {
		t.Fatal("the settings click did not open the platform sign-in")
	}
	clickShortcut(t, tt, T("Cancel"))
	settled(tt)
	tt.Key(0, ui.KeyBack)
	if a.signIn.open || a.route != original {
		t.Fatal("closing the modal did not restore navigation")
	}
	tt.Key(0, ui.KeyForward)
	settled(tt)
	clickShortcut(t, tt, label)
	settled(tt)
	clickShortcut(t, tt, T("Sign In"))
	e := a.aggregateEdits[a.library]
	until(t, post, func() bool { return !a.signIn.waiting && !e.accounts["qs"].busy && !a.library.accountBusy })
	if a.signIn.open || a.route.page != pageSettings || e.accounts["qs"].account == nil || len(src.in) != 1 || src.in[0] != "qs" {
		t.Fatal("platform sign-in did not complete in settings")
	}
}
