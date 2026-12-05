// Package desktop provides the Gio window and native file pickers for monthly and quarterly royalty reports.
package desktop

import (
	"context"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/Fepozopo/oat-royalty/internal/royalty"
	"github.com/Fepozopo/oat-royalty/internal/update"
)

// taskResult holds a background task's value and any error that prevented completion.
type taskResult[T any] struct {
	value T
	err   error
}

// Run handles report generation and saved-report actions, prompts for an installable update,
// and returns any window error. Call it in a goroutine while app.Main runs on the main thread.
func Run() error {
	// Set Gio's title and dimensions before the first event creates the native window.
	window := new(app.Window)
	window.Option(app.Title("Oat Royalty"), app.Size(960, 800), app.MinSize(480, 400))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	updates := updatePrompt{
		checking: startTask(window, func() (update.Release, error) { return update.Check(ctx) }),
	}
	// Keep the download and verification off Gio's event loop so the modal can show progress.
	startInstall := func(release update.Release) <-chan taskResult[struct{}] {
		return startTask(window, func() (struct{}, error) { return struct{}{}, update.Install(ctx, release) })
	}

	var ops op.Ops
	var view app.ViewEvent
	var pending <-chan taskResult[string]
	var picking *fileField
	var launchErrorPrefix string // Nonempty while a saved-report action is pending.
	var monthlyButton, quarterlyButton widget.Clickable
	var mode reportMode
	var form *royaltyForm
	var restarting bool
	// Gio gives each window its own theme and text shaper for laying out widgets.
	theme := material.NewTheme()

	for {
		switch event := window.Event().(type) {
		case app.DestroyEvent:
			return event.Err
		case app.ViewEvent:
			view = event
		case *app.ClosingEvent:
			if pending != nil || updates.installing != nil {
				// Let pending work finish before the window or app it depends on closes.
				event.Abort()
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, event)
			if restarting {
				event.Frame(gtx.Ops)
				continue
			}
			select {
			case result := <-pending:
				pending = nil
				switch {
				case picking != nil:
					if result.err != nil {
						form.status = "Could not open the file picker (" + picking.label + "): " + result.err.Error()
					} else if result.value != "" {
						picking.path.SetText(result.value)
						form.status, form.savedPath = "", ""
					}
					picking = nil
				case launchErrorPrefix != "":
					if result.err != nil {
						// The file was saved; leave the path and both actions available for retry.
						form.status = launchErrorPrefix + result.err.Error()
					}
					launchErrorPrefix = ""
				case result.err != nil:
					form.status = "Report not generated: " + result.err.Error()
				default:
					form.status, form.savedPath = "", result.value
					// Bring the result into view on windows too short to show the entire form.
					form.list.ScrollTo(formStatusRow)
				}
			default:
			}

			// Defer the offer until report work or a native file picker has finished.
			if pending == nil && updates.poll(gtx, startInstall) {
				restarting = true
				event.Frame(gtx.Ops)
				// Keep consuming Gio events: AppKit waits for the app to handle ClosingEvent.
				go window.Perform(system.ActionClose)
				continue
			}

			canBrowse := view != nil && view.Valid()
			var work func() (string, error)
			switch {
			case pending != nil || updates.release != nil:
				// Keep the current screen in place while work is pending or the modal is open.
			case form == nil:
				switch {
				case monthlyButton.Clicked(gtx):
					mode = monthly
					form = newForm(mode)
				case quarterlyButton.Clicked(gtx):
					mode = quarterly
					form = newForm(mode)
				}
			case form.back.Clicked(gtx):
				form = nil
			default:
				form.readEdits(gtx)
				path := form.savedPath
				open := path != "" && form.open.Clicked(gtx)
				reveal := path != "" && !open && form.reveal.Clicked(gtx)
				if open || reveal {
					form.status = ""
					launchErrorPrefix = "Could not open the report: "
					if reveal {
						launchErrorPrefix = "Could not show the report in its folder: "
					}
					work = func() (string, error) { return "", showSavedReport(path, reveal) }
				} else if picking = form.browseClick(gtx, canBrowse); picking != nil {
					owner, title, extension := view, picking.label, picking.extension
					work = func() (path string, err error) {
						// Native dialogs must run on the window thread; the Gio event loop keeps consuming events.
						window.Run(func() { path, err = selectFile(owner, title, extension) })
						return path, err
					}
				} else if inputs := form.inputs(); form.generate.Clicked(gtx) && inputs.ready() {
					form.status, form.savedPath = "Generating report…", ""
					work = func() (string, error) {
						if mode == quarterly {
							return royalty.GenerateQuarterly(inputs[0], inputs[1], inputs[2])
						}
						return royalty.Generate(inputs[artistFile], inputs[previousReport], inputs[sageReport])
					}
				}
			}

			updates.layout(gtx, theme, func(gtx layout.Context) layout.Dimensions {
				if form == nil {
					return layoutReportChooser(gtx, theme, &monthlyButton, &quarterlyButton)
				}
				return form.layout(gtx, theme, pending != nil || work != nil || updates.release != nil, canBrowse)
			})
			event.Frame(gtx.Ops)
			if work != nil {
				pending = startTask(window, work)
			}
		}
	}
}

// layoutReportChooser draws the monthly and quarterly buttons and returns the chooser's dimensions.
func layoutReportChooser(gtx layout.Context, theme *material.Theme, monthlyButton, quarterlyButton *widget.Clickable) layout.Dimensions {
	// Match the forms' themed viewport so switching screens doesn't change the window background.
	paint.Fill(gtx.Ops, theme.Bg)
	return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(material.H5(theme, "Choose a royalty report").Layout),
			layout.Rigid(layout.Spacer{Height: 16}.Layout),
			layout.Rigid(material.Button(theme, monthlyButton, "Generate monthly royalty").Layout),
			layout.Rigid(layout.Spacer{Height: 12}.Layout),
			layout.Rigid(material.Button(theme, quarterlyButton, "Generate quarterly").Layout),
		)
	})
}

// startTask runs work off the window's event loop and returns its one-shot result.
func startTask[T any](window *app.Window, work func() (T, error)) <-chan taskResult[T] {
	result := make(chan taskResult[T], 1)
	go func() {
		value, err := work()
		result <- taskResult[T]{value: value, err: err}
		// Request a Gio frame to display the result even if there is no user input.
		window.Invalidate()
	}()
	return result
}
