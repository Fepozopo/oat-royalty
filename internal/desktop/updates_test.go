package desktop

import (
	"errors"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/Fepozopo/oat-royalty/internal/update"
)

// TestUpdatePrompt verifies which actions users can take with or without an update modal.
func TestUpdatePrompt(t *testing.T) {
	const offeredVersion = "123.45.67"
	for _, tc := range []struct {
		name        string
		check       taskResult[update.Release]
		offer       bool
		click       string
		wantInstall bool
		wantVisible bool
	}{
		{name: "no release"},
		{name: "release is not installable", check: taskResult[update.Release]{value: update.Release{Version: offeredVersion}}},
		{name: "check failed", check: taskResult[update.Release]{err: errors.New("offline")}},
		{name: "offer without approval", offer: true, wantVisible: true},
		{name: "not now", offer: true, click: "Not now"},
		{name: "download and install", offer: true, click: "Download and install", wantInstall: true, wantVisible: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var prompt updatePrompt
			if tc.offer {
				// Begin at the visible offer; release tests cover whether GitHub metadata is installable.
				prompt.release = &update.Release{Version: offeredVersion}
			} else {
				checked := make(chan taskResult[update.Release], 1)
				checked <- tc.check
				prompt.checking = checked
			}
			var ops op.Ops
			var router input.Router
			gtx := layout.Context{
				Ops:         &ops,
				Source:      router.Source(),
				Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Exact(image.Pt(480, 400)),
			}
			var installs []string
			logo, err := loadPortalLogo()
			if err != nil {
				t.Fatal(err)
			}
			theme := newPortalTheme()
			var monthly, quarterly widget.Clickable
			// Run one UI frame and read rendered labels and bounds via Gio's accessibility tree.
			frame := func() []input.SemanticNode {
				ops.Reset()
				if prompt.poll(gtx, func(r update.Release) <-chan taskResult[struct{}] {
					installs = append(installs, r.Version)
					return make(chan taskResult[struct{}], 1)
				}) {
					t.Fatal("requested restart before installation completed; want no restart")
				}
				prompt.layout(gtx, theme, func(gtx layout.Context) layout.Dimensions {
					return layoutPortalWindow(gtx, theme, logo, func(gtx layout.Context) layout.Dimensions {
						return layoutReportChooser(gtx, theme, &monthly, &quarterly)
					})
				})
				router.Frame(&ops)
				return router.AppendSemantics(nil)
			}
			nodes := frame()
			if tc.click != "" {
				i := slices.IndexFunc(nodes, func(node input.SemanticNode) bool { return node.Desc.Label == tc.click })
				if i < 0 {
					t.Fatalf("no visible %q action to click", tc.click)
				}
				parentID := nodes[i].ParentID
				i = slices.IndexFunc(nodes, func(node input.SemanticNode) bool { return node.ID == parentID })
				if i < 0 {
					t.Fatalf("visible action %q has no button bounds", tc.click)
				}
				bounds := nodes[i].Desc.Bounds
				center := bounds.Min.Add(bounds.Max).Div(2)
				// Route a mouse click at the visible action to exercise input through the backdrop.
				position := f32.Pt(float32(center.X), float32(center.Y))
				router.Queue(
					pointer.Event{Kind: pointer.Press, Position: position, Buttons: pointer.ButtonPrimary},
					pointer.Event{Kind: pointer.Release, Position: position},
				)
				nodes = frame()
			}
			var wantInstalls []string
			if tc.wantInstall {
				wantInstalls = []string{offeredVersion}
			}
			if !slices.Equal(installs, wantInstalls) {
				t.Errorf("installation requests for versions %q; want %q", installs, wantInstalls)
			}
			var labels []string
			for _, node := range nodes {
				labels = append(labels, node.Desc.Label)
			}
			for _, text := range []string{"Generate monthly royalty", "Generate quarterly"} {
				i := slices.IndexFunc(nodes, func(node input.SemanticNode) bool { return node.Desc.Label == text })
				if i < 0 {
					t.Errorf("report choice %q is missing", text)
					continue
				}
				parentID := nodes[i].ParentID
				active := slices.ContainsFunc(nodes, func(node input.SemanticNode) bool {
					return node.ID == parentID && node.Desc.Class == semantic.Button && node.Desc.Gestures&input.ClickGesture != 0 && !node.Desc.Disabled
				})
				if want := !tc.wantVisible; active != want {
					t.Errorf("report choice %q active = %t; want %t", text, active, want)
				}
			}
			for _, text := range []string{"Update available", "Not now", "Download and install"} {
				if visible := slices.Contains(labels, text); visible != tc.wantVisible {
					t.Errorf("labels %q: %q visible = %t; want %t", labels, text, visible, tc.wantVisible)
				}
			}
			if showsVersion := slices.ContainsFunc(labels, func(label string) bool { return strings.Contains(label, offeredVersion) }); showsVersion != tc.wantVisible {
				t.Errorf("labels %q: version %q visible = %t; want %t", labels, offeredVersion, showsVersion, tc.wantVisible)
			}
			if busy := slices.Contains(labels, "Downloading and verifying update…"); busy != tc.wantInstall {
				t.Errorf("labels %q: download status visible = %t; want %t", labels, busy, tc.wantInstall)
			}
		})
	}
}
