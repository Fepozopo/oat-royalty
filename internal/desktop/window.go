// Package desktop provides the Gio window and native file pickers for generating royalty reports.
package desktop

import (
	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/widget/material"
	"github.com/Fepozopo/oat-royalty/internal/royalty"
)

// taskResult holds the selected input or generated workbook path, or the error that prevented it.
type taskResult struct {
	path string
	err  error
}

// Run opens the royalty report window and handles its events until it closes.
// Call Run in a goroutine while app.Main runs on the main thread. Run returns any window error.
func Run() error {
	// Set Gio's title and dimensions before the first event creates the native window.
	window := new(app.Window)
	window.Option(app.Title("Oat Royalty"), app.Size(680, 500), app.MinSize(480, 400))

	var ops op.Ops
	var view app.ViewEvent
	var pending <-chan taskResult
	var picking *fileField
	form := newForm()
	// Gio gives each window its own theme and text shaper for laying out widgets.
	theme := material.NewTheme()

	for {
		switch event := window.Event().(type) {
		case app.DestroyEvent:
			return event.Err
		case app.ViewEvent:
			view = event
		case *app.ClosingEvent:
			if pending != nil {
				// Don't interrupt workbook publication or tear down the native picker's owner.
				event.Abort()
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, event)
			select {
			case result := <-pending:
				pending = nil
				if picking != nil {
					if result.err != nil {
						form.status = "Could not open the file picker (" + picking.label + "): " + result.err.Error()
					} else if result.path != "" {
						picking.path.SetText(result.path)
						form.status = ""
					}
					picking = nil
				} else if result.err != nil {
					form.status = "Report not generated: " + result.err.Error()
				} else {
					form.status = "Report saved to:\n" + result.path
				}
			default:
			}

			canBrowse := view != nil && view.Valid()
			var work func() (string, error)
			if pending == nil {
				form.readEdits(gtx)
				if picking = form.browseClick(gtx, canBrowse); picking != nil {
					owner, title, extension := view, picking.label, picking.extension
					work = func() (path string, err error) {
						// Native dialogs must run on the window thread; the Gio event loop keeps consuming events.
						window.Run(func() { path, err = selectFile(owner, title, extension) })
						return path, err
					}
				} else if inputs := form.inputs(); form.generate.Clicked(gtx) && inputs.ready() {
					form.status = "Generating report…"
					work = func() (string, error) {
						return royalty.Generate(inputs[artistFile], inputs[previousReport], inputs[sageReport])
					}
				}
			}

			form.layout(gtx, theme, pending != nil || work != nil, canBrowse)
			event.Frame(gtx.Ops)
			if work != nil {
				pending = startTask(window, work)
			}
		}
	}
}

// startTask runs a picker or workbook job off the form's event loop and returns its one-shot result.
func startTask(window *app.Window, work func() (string, error)) <-chan taskResult {
	result := make(chan taskResult, 1)
	go func() {
		path, err := work()
		result <- taskResult{path: path, err: err}
		// Request a Gio frame to display the result even if there is no user input.
		window.Invalidate()
	}()
	return result
}
