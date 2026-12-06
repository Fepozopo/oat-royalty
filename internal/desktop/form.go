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
	previousReport = iota
	sageReport
)

const (
	formHeadingRow    = 0
	formFirstField    = 1
	workbookExtension = "xlsx"
)

// reportMode identifies which report the user selected on the home screen.
type reportMode int

const (
	monthly reportMode = iota
	quarterly
)

// fileField holds one labeled workbook path editor and its Browse button.
type fileField struct {
	label  string
	path   widget.Editor
	browse widget.Clickable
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
						// Gio displays the workbook hint only while the editor is empty.
						editor := material.Editor(theme, &f.path, "."+workbookExtension+" file path")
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
	fields       []fileField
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
		f.fields = []fileField{{label: "Workbook 1"}, {label: "Workbook 2"}, {label: "Workbook 3"}}
	} else {
		f.heading, f.action = "Generate a royalty report", "Generate Report"
		f.fields = []fileField{
			previousReport: {label: "Previous royalty report"},
			sageReport:     {label: "Current Sage report"},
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

// ready reports whether every required workbook path has been entered. The processor verifies the files.
func (f *royaltyForm) ready() bool {
	for i := range f.fields {
		if strings.TrimSpace(f.fields[i].path.Text()) == "" {
			return false
		}
	}
	return true
}

// inputs returns a snapshot of the workbook paths in processor order, preserving whitespace in filenames.
func (f *royaltyForm) inputs() []string {
	paths := make([]string, len(f.fields))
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

// statusRow returns the scrollable row index immediately after the generate button.
func (f *royaltyForm) statusRow() int {
	return formFirstField + len(f.fields) + 1
}

// layoutFields draws the scrollable form and report result, returning their dimensions.
// busy disables editing and actions, and canBrowse enables native file pickers when idle.
func (f *royaltyForm) layoutFields(gtx layout.Context, theme *material.Theme, busy, canBrowse bool) layout.Dimensions {
	statusRow := f.statusRow()
	actionRow := statusRow - 1
	return f.list.Layout(gtx, statusRow+1, func(gtx layout.Context, row int) layout.Dimensions {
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
		case actionRow:
			if busy || !f.ready() {
				gtx = gtx.Disabled()
			}
			return layout.W.Layout(gtx, material.Button(theme, &f.generate, f.action).Layout)
		case statusRow:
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
