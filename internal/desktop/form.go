package desktop

import (
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const (
	artistFile = iota
	previousReport
	sageReport
	inputCount
)

const (
	formHeadingRow = 0
	formFirstField = 1
	formActionRow  = formFirstField + inputCount
	formStatusRow  = formActionRow + 1
)

// reportMode identifies which report the user selected on the home screen.
type reportMode int

const (
	monthly reportMode = iota
	quarterly
)

// inputPaths holds an immutable snapshot of the form's paths in workbook processor order.
type inputPaths [inputCount]string

// ready reports whether every required path has been entered. The processor verifies the files.
func (paths inputPaths) ready() bool {
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			return false
		}
	}
	return true
}

// fileField holds one labeled path editor and its extension-filtered Browse button.
type fileField struct {
	label, extension string
	path             widget.Editor
	browse           widget.Clickable
}

// layout draws the field and returns its dimensions. canBrowse indicates whether the native window can own a picker.
func (f *fileField) layout(gtx layout.Context, theme *material.Theme, canBrowse bool) layout.Dimensions {
	return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(material.Subtitle2(theme, f.label).Layout),
			layout.Rigid(layout.Spacer{Height: 4}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						border := widget.Border{Color: color.NRGBA{R: 114, G: 114, B: 114, A: 255}, CornerRadius: 4, Width: 1}
						editor := material.Editor(theme, &f.path, "."+f.extension+" file path")
						return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(10).Layout(gtx, editor.Layout)
						})
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !canBrowse {
							gtx = gtx.Disabled()
						}
						return material.Button(theme, &f.browse, "Browse…").Layout(gtx)
					}),
				)
			}),
		)
	})
}

// royaltyForm holds the report screen's controls, input fields, and saved result.
type royaltyForm struct {
	fields       [inputCount]fileField
	back         widget.Clickable
	generate     widget.Clickable
	open, reveal widget.Clickable
	list         layout.List
	heading      string
	instructions string
	action       string
	savedPath    string
	status       string
	statusText   widget.Selectable
}

// newForm returns an empty form with the file fields and any instructions for the chosen report mode.
func newForm(mode reportMode) *royaltyForm {
	f := &royaltyForm{list: layout.List{Axis: layout.Vertical}}
	if mode == quarterly {
		f.heading, f.action = "Generate a quarterly royalty report", "Generate Quarterly"
		f.instructions = "Choose three monthly workbooks from the same calendar quarter, in any order."
		f.fields = [inputCount]fileField{
			{label: "Workbook 1", extension: "xlsx"},
			{label: "Workbook 2", extension: "xlsx"},
			{label: "Workbook 3", extension: "xlsx"},
		}
	} else {
		f.heading, f.action = "Generate a royalty report", "Generate Report"
		f.fields = [inputCount]fileField{
			artistFile:     {label: "Artist text file", extension: "txt"},
			previousReport: {label: "Previous royalty report", extension: "xlsx"},
			sageReport:     {label: "Current Sage report", extension: "xlsx"},
		}
	}
	for i := range f.fields {
		f.fields[i].path.SingleLine = true
	}
	return f
}

// readEdits applies pending Gio editor events and clears the result when an input changes.
func (f *royaltyForm) readEdits(gtx layout.Context) {
	for i := range f.fields {
		for {
			event, ok := f.fields[i].path.Update(gtx)
			if !ok {
				break
			}
			if _, changed := event.(widget.ChangeEvent); changed {
				f.status, f.savedPath = "", ""
			}
		}
	}
}

// inputs returns the visible paths without altering whitespace in filenames.
func (f *royaltyForm) inputs() (paths inputPaths) {
	for i := range f.fields {
		paths[i] = f.fields[i].path.Text()
	}
	return paths
}

// browseClick returns the field whose Browse button was pressed, or nil if no picker should open.
func (f *royaltyForm) browseClick(gtx layout.Context, canBrowse bool) *fileField {
	if canBrowse {
		for i := range f.fields {
			if f.fields[i].browse.Clicked(gtx) {
				return &f.fields[i]
			}
		}
	}
	return nil
}

// layout draws the Back button above the scrollable form and returns the screen dimensions.
// busy disables navigation and editing; canBrowse allows native file pickers when idle.
func (f *royaltyForm) layout(gtx layout.Context, theme *material.Theme, busy, canBrowse bool) layout.Dimensions {
	// Fill the full viewport so Gio's default surface color doesn't compete with the theme's text colors.
	paint.Fill(gtx.Ops, theme.Bg)
	return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// Keep navigation visible even when the fields or report status are scrolled.
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if busy {
					gtx = gtx.Disabled()
				}
				return layout.Inset{Bottom: 12}.Layout(gtx, material.Button(theme, &f.back, "Back to reports").Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return f.layoutFields(gtx, theme, busy, canBrowse)
			}),
		)
	})
}

// layoutFields draws the scrollable form and report result, returning their dimensions.
// busy disables editing and actions, and canBrowse enables native file pickers when idle.
func (f *royaltyForm) layoutFields(gtx layout.Context, theme *material.Theme, busy, canBrowse bool) layout.Dimensions {
	return f.list.Layout(gtx, formStatusRow+1, func(gtx layout.Context, row int) layout.Dimensions {
		switch row {
		case formHeadingRow:
			return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				title := material.H5(theme, f.heading)
				if f.instructions == "" {
					return title.Layout(gtx)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(title.Layout),
					layout.Rigid(layout.Spacer{Height: 4}.Layout),
					layout.Rigid(material.Body2(theme, f.instructions).Layout),
				)
			})
		case formActionRow:
			if busy || !f.inputs().ready() {
				gtx = gtx.Disabled()
			}
			return layout.W.Layout(gtx, material.Button(theme, &f.generate, f.action).Layout)
		case formStatusRow:
			return f.layoutStatus(gtx, theme, busy)
		default:
			if busy {
				gtx = gtx.Disabled()
			}
			return f.fields[row-formFirstField].layout(gtx, theme, canBrowse)
		}
	})
}

// layoutStatus shows the selectable status and, after a save, the output path and actions.
// It returns their dimensions and disables the actions while busy.
func (f *royaltyForm) layoutStatus(gtx layout.Context, theme *material.Theme, busy bool) layout.Dimensions {
	text := f.status
	if f.savedPath != "" {
		text = "Report saved to:\n" + f.savedPath
		if f.status != "" {
			text += "\n\n" + f.status
		}
	}
	if text == "" {
		return layout.Dimensions{}
	}
	label := material.Body2(theme, text)
	label.State = &f.statusText // Let users copy the output path or error without changing it.
	return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if f.savedPath == "" {
			return label.Layout(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(label.Layout),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if busy {
					gtx = gtx.Disabled()
				}
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(material.Button(theme, &f.open, "Open report").Layout),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(material.Button(theme, &f.reveal, "Show in folder").Layout),
				)
			}),
		)
	})
}
