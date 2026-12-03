package app

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/local"
)

type sourceDiagnosticStep struct {
	label  string
	detail string
	failed bool
}

var diagnosticVersion = regexp.MustCompile(`^[vV]?[0-9]{1,9}(?:\.[0-9]{1,9}){0,3}$`)
var diagnosticProgram = regexp.MustCompile(`^(?:\*|[\pL\pN_][\pL\pN_. -]{0,79})$`)

func (a *app) sourceHealthSummary(c *ui.Context, lib *library, p palette) {
	if failure := lib.health.failure; !failure.at.IsZero() {
		ui.Text(c, sourceFailureSummary(failure, a.currentTime())).FontSize(11.5).TextColor(p.accent).SingleLine().MinWidth(0)
	}
}

func (a *app) sourceDiagnosisButton(c *ui.Context, lib *library, p palette) {
	label := T("Source diagnostics")
	if iconButton(c.Key("diagnosis"), iconFlask, 16, p.muted, label).Tooltip(label).Clicked() {
		a.sourceDiagnosis = lib
	}
}

func (a *app) sourceDiagnosticSteps(lib *library) []sourceDiagnosticStep {
	info := lib.src.Info()
	from, origin := pluginFrom(lib)
	switch {
	case lib.id == local.ID:
		from = T("Built-in")
	case from == "":
		from = T("From this computer")
	case origin != "":
		from = sourceDiagnosticHost(origin)
		if from == "" {
			from = T("From this computer")
		}
	}
	version := T("Version not reported")
	if diagnosticVersion.MatchString(info.Version) {
		version = info.Version
	}
	enabled := a.pluginEnabled(lib)
	status := T("Disabled")
	if enabled {
		status = T("Enabled")
	}
	steps := []sourceDiagnosticStep{
		{T("Installed"), version + " · " + from, false},
		{T("Enabled"), status, !enabled},
	}
	if lib.can("account") || lib.can("signIn") {
		status = T("Account status not checked")
		failed := lib.needsSignIn || lib.signedOut()
		if failed {
			status = T("Sign in required")
		} else if lib.account != nil {
			status = T("Signed in")
		} else if lib.accountAsked {
			status, failed = T("Sign in required"), true
		}
		steps = append(steps, sourceDiagnosticStep{T("Account"), status, failed})
	}
	status = T("No program permission required")
	pending := false
	if g, ok := lib.src.(guarded); ok {
		perms := g.Permissions()
		if len(perms.Process) > 0 {
			pending = !g.Granted()
			status = T("Programs allowed")
			if pending {
				status = T("Program permission needed")
			}
			for _, program := range perms.Process {
				// 仅列程序名，避免把本机目录和用户名带入剪贴板。
				if strings.Contains(program, "://") {
					continue
				}
				name := path.Base(strings.ReplaceAll(program, `\`, "/"))
				if diagnosticProgram.MatchString(name) {
					status += " · " + name
				}
			}
		}
	}
	capabilities := append([]string{sourcePlaybackModeText(lib, info)}, sourceCapabilityLabels(lib)...)
	if lib.needsSetup {
		capabilities = append(capabilities, T("Setup required"))
	}
	now := a.currentTime()
	last := sourceRequestText(lib.health.last, now)
	failed := lib.health.last.category != ""
	// 最近请求可能是无关的成功操作，仍保留尚未恢复的失败供排查。
	if f := lib.health.failure; !f.at.IsZero() && f != lib.health.last {
		last += "\n" + T("Unresolved failure") + " · " + sourceRequestText(f, now)
		failed = true
	}
	return append(steps,
		sourceDiagnosticStep{T("Permissions"), status, pending},
		sourceDiagnosticStep{T("Source capabilities"), strings.Join(capabilities, " · "), lib.needsSetup},
		sourceDiagnosticStep{T("Latest request"), last, failed},
	)
}

func (a *app) sourceDiagnostics(lib *library) string {
	var b strings.Builder
	for _, step := range a.sourceDiagnosticSteps(lib) {
		fmt.Fprintf(&b, "%s: %s\n", step.label, step.detail)
	}
	if !lib.health.last.at.IsZero() {
		fmt.Fprintf(&b, "%s: %s\n", T("Request time"), lib.health.last.at.Format(timeFormatDiagnostic))
	}
	if f := lib.health.failure; !f.at.IsZero() && f != lib.health.last {
		fmt.Fprintf(&b, "%s: %s\n", T("Failure time"), f.at.Format(timeFormatDiagnostic))
	}
	return b.String()
}

const timeFormatDiagnostic = "2006-01-02 15:04:05 -0700"

func (a *app) sourceDiagnosisView(c *ui.Context) {
	lib := a.sourceDiagnosis
	open := lib != nil
	p := a.pal
	ui.DialogBase(c.Key("source-diagnosis"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		w, h := c.Size()
		panel.Width(min(560, w-24)).Height(min(460, h-24)).Padding(20).Radius(18).Gap(12).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Label(T("Source diagnostics")).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		panel.Children(func() {
			if lib == nil {
				return
			}
			ui.Text(c, T("Source diagnostics")+" · "+lib.name()).FontSize(17).FontWeight(700).SingleLine()
			ui.Scroll(c.Key("steps")).Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).Gap(14).Children(func() {
					for i, step := range a.sourceDiagnosticSteps(lib) {
						color := p.muted
						if step.failed {
							color = p.accent
						}
						ui.Column(c.Key(i)).Gap(4).Children(func() {
							ui.Text(c, step.label).FontSize(12.5).FontWeight(600).TextColor(color)
							ui.Text(c, step.detail).FontSize(12).TextColor(color).LineHeight(1.4)
						})
					}
				})
			})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if pillButton(c.Key("copy"), nil, T("Copy diagnostics"), p.hover.Over(p.bg), p.text).Clicked() {
					if err := copyText(a.sourceDiagnostics(lib)); err != nil {
						a.toast = T("Could not copy diagnostics")
					} else {
						a.toast = T("Copied diagnostics")
					}
				}
				if pillButton(c.Key("close"), nil, T("Close"), p.hover.Over(p.bg), p.text).Clicked() {
					open = false
				}
			})
		})
	})
	if !open {
		a.sourceDiagnosis = nil
	}
}
