package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The reporting switch turns off every source at once.
func TestPlayReportSwitchOff(t *testing.T) {
	a := newTestApp()
	fake(a).caps["played"] = true
	a.setupPlayReport()
	a.settingsPage = "playreport"
	tt := ui.NewTester(a.settingsView, 780, 700)
	settled(tt)
	clickSettingRole(t, tt, ui.RoleSwitch, T("Report Plays to the Source"))
	settled(tt)
	if !a.settings.PlayReportOff {
		t.Fatal("reporting stayed on")
	}
	if a.pl.Record("fake") {
		t.Error("a source is still reported with reporting off")
	}
	// 关掉总开关后，单个源的开关不再受理点击。
	clickSettingRole(t, tt, ui.RoleSwitch, "fake")
	settled(tt)
	if len(a.settings.PlayReportOffSources) != 0 {
		t.Errorf("a source switch still worked: %v", a.settings.PlayReportOffSources)
	}
}

// With MM_FRAMES set, saves the settings of playback reporting.
func TestPlayReportSettingsFrame(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip("set MM_FRAMES for visual acceptance")
	}
	a := newTestApp()
	fake(a).caps["played"] = true
	a.settingsPage = "playreport"
	tt := ui.NewTester(a.settingsView, 780, 700)
	settled(tt)
	saveFrame(t, dir, "play-report.png", tt.Image())
}
