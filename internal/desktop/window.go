// Package desktop provides the Gio window and native file pickers for monthly and quarterly royalty reports.
package desktop

import (
	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/Fepozopo/oat-royalty/internal/royalty"
)

// taskResult holds the selected input or generated workbook path, or the error that prevented it.
type taskResult struct {
	path string
	err  error
}

// Run opens the report chooser and handles the selected form's events until the window closes.
// Call Run in a goroutine while app.Main runs on the main thread. Run returns any window error.
func Run() error {
	// Set Gio's title and dimensions before the first event creates the native window.
	window := new(app.Window)
	window.Option(app.Title("Oat Royalty"), app.Size(680, 500), app.MinSize(480, 400))

	var ops op.Ops
	var view app.ViewEvent
	var pending <-chan taskResult
	var picking *fileField
	var monthlyButton, quarterlyButton widget.Clickable
	var mode reportMode
	var form *royaltyForm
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
			if form == nil {
				switch {
				case monthlyButton.Clicked(gtx):
					mode = monthly
				case quarterlyButton.Clicked(gtx):
					mode = quarterly
				default:
					layoutReportChooser(gtx, theme, &monthlyButton, &quarterlyButton)
					event.Frame(gtx.Ops)
					continue
				}
				form = newForm(mode)
			}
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
						if mode == quarterly {
							return royalty.GenerateQuarterly(inputs[0], inputs[1], inputs[2])
						}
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

// layoutReportChooser draws the two startup actions and returns the dimensions of the chooser.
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
