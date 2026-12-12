package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 设置页侧栏目录列出页内章节；点一节后滚到它，并把它标为当前章节。
func TestSettingsTableOfContentsJumps(t *testing.T) {
	a := newTestApp()
	a.settingsPage = "playback"
	tester := ui.NewTester(a.settingsView, 900, 700)
	settled(tester)
	if a.settingsTOCAt.Peek() != "" {
		t.Fatalf("页顶不该标出别的章节: %q", a.settingsTOCAt.Peek())
	}
	entry, ok := tester.AccessByRole(ui.RoleButton, "MV")
	if !ok {
		t.Fatal("页内目录没有 MV")
	}
	tester.ClickAt(ui.Point{X: entry.Bounds.X + entry.Bounds.W/2, Y: entry.Bounds.Y + entry.Bounds.H/2})
	settled(tester)
	settled(tester)
	if a.settingsTOCAt.Peek() != "MV" {
		t.Fatalf("点击目录没有滚到 MV: %q", a.settingsTOCAt.Peek())
	}
}

// 章节不多的页面不列目录：一屏就能看全，列出来只会挤占侧栏导航。
func TestSettingsTableOfContentsSkipsShortPages(t *testing.T) {
	a := newTestApp()
	a.settingsPage = "general"
	tester := ui.NewTester(a.settingsView, 900, 700)
	settled(tester)
	if _, ok := tester.AccessByRole(ui.RoleButton, "语言与外观"); ok {
		t.Fatal("三节页面不该显示侧栏目录")
	}
}
