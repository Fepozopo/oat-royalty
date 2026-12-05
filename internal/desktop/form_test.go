package desktop

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// TestGenerateReportButton verifies the monthly and quarterly actions require all three files and are disabled during work.
func TestGenerateReportButton(t *testing.T) {
	for _, tc := range []struct {
		name     string
		paths    [3]string
		mode     reportMode
		busy     bool
		disabled bool
	}{
		{name: "empty form", disabled: true},
		{name: "missing artist roster", paths: [3]string{"", "previous.xlsx", "current.xlsx"}, disabled: true},
		{name: "missing previous report", paths: [3]string{"artists.txt", "", "current.xlsx"}, disabled: true},
		{name: "blank Sage report", paths: [3]string{"artists.txt", "previous.xlsx", " "}, disabled: true},
		{name: "all paths present", paths: [3]string{"artists.txt", "previous.xlsx", "current.xlsx"}},
		{name: "work in progress", paths: [3]string{"artists.txt", "previous.xlsx", "current.xlsx"}, busy: true, disabled: true},
		{name: "missing quarter month", mode: quarterly, paths: [3]string{"july.xlsx", "", "september.xlsx"}, disabled: true},
		{name: "all quarter months present", mode: quarterly, paths: [3]string{"july.xlsx", "august.xlsx", "september.xlsx"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := newForm(tc.mode)
			for i, path := range tc.paths {
				form.fields[i].path.SetText(path)
			}
			var ops op.Ops
			var router input.Router
			gtx := layout.Context{
				Ops:         &ops,
				Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Source:      router.Source(),
				Constraints: layout.Exact(image.Pt(680, 500)),
			}
			form.layout(gtx, material.NewTheme(), tc.busy, true)
			// Gio keeps the visible label in the semantic tree but omits the interactive button when disabled.
			router.Frame(&ops)
			nodes := router.AppendSemantics(nil)
			action := "Generate Report"
			if tc.mode == quarterly {
				action = "Generate Quarterly"
			}
			for _, label := range nodes {
				if label.Desc.Label != action {
					continue
				}
				active := false
				for _, parent := range nodes {
					if parent.ID == label.ParentID {
						active = parent.Desc.Class == semantic.Button && parent.Desc.Gestures&input.ClickGesture != 0 && !parent.Desc.Disabled
						break
					}
				}
				if want := !tc.disabled; active != want {
					t.Errorf("for paths %q and busy=%t, %q active=%t; want %t", tc.paths, tc.busy, action, active, want)
				}
				return
			}
			t.Fatalf("for paths %q and busy=%t, %q is missing; want a visible button", tc.paths, tc.busy, action)
		})
	}
}
