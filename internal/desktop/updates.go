package desktop

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/Fepozopo/oat-royalty/internal/update"
)

// updatePrompt tracks the startup check and the modal for an installable release.
type updatePrompt struct {
	checking         <-chan taskResult[update.Release]
	installing       <-chan taskResult[struct{}]
	release          *update.Release // Nil when there is no update to present or the user dismissed it.
	status           string
	dismiss, install widget.Clickable
}

// poll handles update results and modal actions. It calls startInstall with the
// offered release only on approval, and returns true when the app must restart.
func (p *updatePrompt) poll(gtx layout.Context, startInstall func(update.Release) <-chan taskResult[struct{}]) bool {
	select {
	case result := <-p.checking:
		p.checking = nil
		if result.err == nil && result.value.CanInstall() {
			p.release = &result.value
			// Give keyboard focus to the non-installing choice when the popup opens.
			gtx.Execute(key.FocusCmd{Tag: &p.dismiss})
		}
	case result := <-p.installing:
		p.installing = nil
		if result.err == nil {
			return true
		}
		p.status = "Update failed: " + result.err.Error()
	default:
	}
	if p.release != nil && p.installing == nil {
		switch {
		case p.dismiss.Clicked(gtx):
			p.release = nil
		case p.install.Clicked(gtx):
			p.status = "Downloading and verifying update…"
			p.installing = startInstall(*p.release)
		}
	}
	return false
}

// layout draws the current screen and, when a release is offered, places a
// centered modal above it. It returns the dimensions of the window content.
func (p *updatePrompt) layout(gtx layout.Context, theme *material.Theme, screen layout.Widget) layout.Dimensions {
	if p.release == nil {
		return screen(gtx)
	}
	screen(gtx.Disabled())
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, color.NRGBA{A: 128})
	// A Gio input region over the backdrop keeps pointer hits from reaching the report controls.
	event.Op(gtx.Ops, p)
	return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(400))
			// Gio measures the dialog content before drawing its rounded surface behind it.
			return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Min
				paint.FillShape(gtx.Ops, theme.Bg, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Op(gtx.Ops))
				return layout.Dimensions{Size: size}
			}, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(24).Layout(gtx, p.content(theme))
			})
		})
	})
}

// content returns the dialog's message and actions styled with theme.
func (p *updatePrompt) content(theme *material.Theme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(material.H6(theme, "Update available").Layout),
			layout.Rigid(layout.Spacer{Height: 12}.Layout),
			layout.Rigid(material.Body1(theme, "Oat Royalty "+p.release.Version+" is available. You’re running "+update.Version()+". The app will restart after installing.").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.status == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 12}.Layout(gtx, material.Body2(theme, p.status).Layout)
			}),
			layout.Rigid(layout.Spacer{Height: 20}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if p.installing != nil {
					gtx = gtx.Disabled()
				}
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(material.Button(theme, &p.dismiss, "Not now").Layout),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(material.Button(theme, &p.install, "Download and install").Layout),
				)
			}),
		)
	}
}
