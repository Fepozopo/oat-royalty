package desktop

import (
	"context"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/Fepozopo/oat-royalty/internal/update"
)

// updatePanel holds the startup check and the user-approved installation's UI state.
type updatePanel struct {
	checking   <-chan taskResult[update.Release]
	installing <-chan taskResult[struct{}]
	release    update.Release
	status     string
	install    widget.Clickable
}

// poll handles completed update tasks and starts installation only after the user clicks Install.
// It reports whether the window must close to finish installation.
func (p *updatePanel) poll(ctx context.Context, gtx layout.Context, window *app.Window) bool {
	select {
	case result := <-p.checking:
		p.checking = nil
		p.release = result.value
		switch {
		case result.err != nil:
			p.status = "Update unavailable: " + result.err.Error()
		case p.release.Version == "":
			p.status = "No stable release published yet."
		default:
			p.status = ""
		}
	case result := <-p.installing:
		p.installing = nil
		if result.err == nil {
			return true
		}
		p.status = "Update failed: " + result.err.Error()
	default:
	}
	if p.installing == nil && p.release.CanInstall() && p.install.Clicked(gtx) {
		p.status = "Downloading and verifying update…"
		release := p.release
		p.installing = startTask(window, func() (struct{}, error) {
			return struct{}{}, update.Install(ctx, release)
		})
	}
	return false
}

// layout draws the installed and latest version plus an opt-in install button when an update is available.
func (p *updatePanel) layout(gtx layout.Context, theme *material.Theme) layout.Dimensions {
	latest := p.release.Version
	if latest == "" {
		latest = "—"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(material.Body2(theme, "Installed: "+update.Version()+"   Latest: "+latest).Layout),
		layout.Rigid(material.Body2(theme, p.status).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !p.release.CanInstall() {
				return layout.Dimensions{}
			}
			if p.installing != nil {
				gtx = gtx.Disabled()
			}
			return layout.Inset{Top: 8}.Layout(gtx, material.Button(theme, &p.install, "Install update and restart").Layout)
		}),
	)
}
