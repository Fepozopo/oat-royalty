package desktop

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// TestGenerateReportButton checks that monthly reports require two files, quarterly reports
// require three, and generation is disabled during work.
func TestGenerateReportButton(t *testing.T) {
	for _, tc := range []struct {
		name     string
		paths    []string
		mode     reportMode
		busy     bool
		disabled bool
	}{
		{name: "empty form", disabled: true},
		{name: "missing previous report", paths: []string{"", "current.xlsx"}, disabled: true},
		{name: "blank Sage report", paths: []string{"previous.xlsx", " "}, disabled: true},
		{name: "both monthly paths present", paths: []string{"previous.xlsx", "current.xlsx"}},
		{name: "work in progress", paths: []string{"previous.xlsx", "current.xlsx"}, busy: true, disabled: true},
		{name: "missing quarter month", mode: quarterly, paths: []string{"july.xlsx", "", "september.xlsx"}, disabled: true},
		{name: "all quarter months present", mode: quarterly, paths: []string{"july.xlsx", "august.xlsx", "september.xlsx"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := newForm(tc.mode)
			for i, path := range tc.paths {
				form.fields[i].path.SetText(path)
			}
			action := "Generate Report"
			if tc.mode == quarterly {
				action = "Generate Quarterly"
			}
			assertReportButton(t, form, tc.busy, action, true, !tc.disabled)
		})
	}
}

// TestBackToReportsButton verifies navigation is visible on both forms and interactive only when idle.
func TestBackToReportsButton(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode reportMode
		busy bool
	}{
		{name: "monthly idle"},
		{name: "monthly busy", busy: true},
		{name: "quarterly idle", mode: quarterly},
		{name: "quarterly busy", mode: quarterly, busy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertReportButton(t, newForm(tc.mode), tc.busy, "Back to reports", true, !tc.busy)
		})
	}
}

// TestSavedReportButtons checks that successful saves expose both actions and that busy forms disable them.
func TestSavedReportButtons(t *testing.T) {
	const path = "/reports/2026Q3-Royalty.xlsx"
	for _, tc := range []struct {
		name, path, status            string
		busy, wantVisible, wantActive bool
	}{
		{name: "no report"},
		{name: "generation failed", status: "Report not generated: output already exists"},
		{name: "report saved", path: path, wantVisible: true, wantActive: true},
		{name: "opening report", path: path, busy: true, wantVisible: true},
		{name: "open failed", path: path, status: "Could not open the report: no default app", wantVisible: true, wantActive: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := newForm(quarterly)
			form.savedPath, form.status = tc.path, tc.status
			for _, action := range []string{"Open report", "Show in folder"} {
				assertReportButton(t, form, tc.busy, action, tc.wantVisible, tc.wantActive)
			}
		})
	}
}

// assertReportButton checks whether the named button is visible and interactive as expected.
// busy renders the form as if work or an update prompt were blocking input.
func assertReportButton(t *testing.T, form *royaltyForm, busy bool, name string, wantVisible, wantActive bool) {
	t.Helper()
	var ops op.Ops
	var router input.Router
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Source:      router.Source(),
		Constraints: layout.Exact(image.Pt(680, 500)),
	}
	logo, err := loadPortalLogo()
	if err != nil {
		t.Fatal(err)
	}
	theme := newPortalTheme()
	layoutPortalWindow(gtx, theme, logo, func(gtx layout.Context) layout.Dimensions {
		return form.layout(gtx, theme, busy, true)
	})
	// Gio keeps the visible label in the semantic tree but omits the interactive button when disabled.
	router.Frame(&ops)
	nodes := router.AppendSemantics(nil)
	visible, active := false, false
	for _, label := range nodes {
		if label.Desc.Label != name {
			continue
		}
		visible = true
		for _, parent := range nodes {
			if parent.ID == label.ParentID {
				active = parent.Desc.Class == semantic.Button && parent.Desc.Gestures&input.ClickGesture != 0 && !parent.Desc.Disabled
				break
			}
		}
		break
	}
	if visible != wantVisible || active != wantActive {
		t.Errorf("for paths %q, saved path %q, and busy=%t, %q visible=%t, active=%t; want visible=%t, active=%t",
			form.inputs(), form.savedPath, busy, name, visible, active, wantVisible, wantActive)
	}
}
