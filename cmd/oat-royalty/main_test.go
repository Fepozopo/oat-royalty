package main

import (
	"slices"
	"testing"
)

// TestRunPickerSequence verifies the order of the dialogs and that canceling any step never starts processing.
func TestRunPickerSequence(t *testing.T) {
	wantInputs := []string{"artists.txt", "template.xlsx", "sage.xlsx"}
	wantTitles := []string{"Select the artists text file", "Select the royalty workbook", "Select the Sage report workbook"}
	for _, tc := range []struct {
		name     string
		accepted int
	}{
		{"cancel roster", 0},
		{"cancel template", 1},
		{"cancel report", 2},
		{"select all inputs", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var titles, extensions, generated []string
			path, err := run(func(title, extension string) (string, error) {
				i := len(titles)
				titles = append(titles, title)
				extensions = append(extensions, extension)
				if i >= tc.accepted {
					return "", nil
				}
				return wantInputs[i], nil
			}, func(roster, template, report string) (string, error) {
				generated = []string{roster, template, report}
				return "February 2024 Royalty.xlsx", nil
			})
			wantDialogCount := min(tc.accepted+1, len(wantTitles))
			wantExtensions := []string{"txt", "xlsx", "xlsx"}[:wantDialogCount]
			if !slices.Equal(titles, wantTitles[:wantDialogCount]) || !slices.Equal(extensions, wantExtensions) {
				t.Errorf("dialog titles and extensions = %q %q; want %q %q", titles, extensions, wantTitles[:wantDialogCount], wantExtensions)
			}
			var wantGenerated []string
			var wantPath string
			if tc.accepted == len(wantInputs) {
				wantGenerated, wantPath = wantInputs, "February 2024 Royalty.xlsx"
			}
			if !slices.Equal(generated, wantGenerated) || path != wantPath || err != nil {
				t.Errorf("processing called with %q and run returned %q, %v; want inputs %q, path %q, and no error", generated, path, err, wantGenerated, wantPath)
			}
		})
	}
}
