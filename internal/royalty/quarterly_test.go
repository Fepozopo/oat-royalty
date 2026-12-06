package royalty_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Fepozopo/oat-royalty/internal/royalty"
	"github.com/xuri/excelize/v2"
)

const (
	julyPeriod      = "Invoices Dated  7/1/2026  to  7/31/2026"
	augustPeriod    = "Invoices Dated  8/1/2026  to  8/31/2026"
	septemberPeriod = "Invoices Dated  9/1/2026  to  9/30/2026"
)

// quarterFixtureArtist describes one monthly table and its optional saved amount due total.
type quarterFixtureArtist struct {
	name  string
	dues  []float64
	total *float64
}

// saveQuarterInput writes an input report with the given invoice label and artist tables.
func saveQuarterInput(t *testing.T, path, period string, artists ...quarterFixtureArtist) {
	t.Helper()
	// NewFile creates the workbook in memory; use the default sheet for the monthly summary.
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetSheetName("Sheet1", "Summary"); err != nil {
		t.Fatal(err)
	}
	setCell(t, book, "Summary", "D3", 999) // The quarterly total must come from the artist tabs.
	for _, artist := range artists {
		if _, err := book.NewSheet(artist.name); err != nil {
			t.Fatal(err)
		}
		setCell(t, book, artist.name, "A1", "ROYALTY REPORT FOR OATMEAL STUDIOS")
		setCell(t, book, artist.name, "A2", artist.name)
		setCell(t, book, artist.name, "A3", period)
		// MergeCell models the period heading, which should remain readable across the stacked table.
		if err := book.MergeCell(artist.name, "A3", "G3"); err != nil {
			t.Fatal(err)
		}
		setCell(t, book, artist.name, "A4", "SKU")
		setCell(t, book, artist.name, "F4", "Royalty Due")
		for i, amount := range artist.dues {
			row := strconv.Itoa(5 + i)
			setCell(t, book, artist.name, "A"+row, "00"+strconv.Itoa(i+1))
			setCell(t, book, artist.name, "F"+row, amount)
		}
		if artist.total != nil {
			row := strconv.Itoa(5 + len(artist.dues))
			setCell(t, book, artist.name, "A"+row, "TOTALS")
			setCell(t, book, artist.name, "F"+row, *artist.total)
		}
	}
	// SaveAs persists a completely independent input file for the generator to reopen.
	if err := book.SaveAs(path); err != nil {
		t.Fatal(err)
	}
}

// TestGenerateQuarterly checks that unordered inputs produce a chronological workbook named for the quarter beside the earliest month.
// It verifies tab order, stacking, absent months, value-only totals, and unmodified input and output files.
func TestGenerateQuarterly(t *testing.T) {
	dir, julyDir := t.TempDir(), t.TempDir()
	paths := [3]string{filepath.Join(julyDir, "z.xlsx"), filepath.Join(dir, "a.xlsx"), filepath.Join(dir, "b.xlsx")}
	saved := 9.125 // Deliberately different from the detail sum to catch a recalculated footer.
	saveQuarterInput(t, paths[0], julyPeriod, quarterFixtureArtist{"Backland", []float64{2.5, 1.25}, &saved})
	saveQuarterInput(t, paths[1], augustPeriod, quarterFixtureArtist{"BACKLAND", []float64{3.125, 2.375}, nil})
	saveQuarterInput(t, paths[2], septemberPeriod,
		quarterFixtureArtist{"backland", []float64{4.75}, nil}, quarterFixtureArtist{"Solo", []float64{1.5}, nil})
	var before [3][]byte
	for i, path := range paths {
		before[i] = fileBytes(t, path)
	}
	selected := [3]string{paths[2], paths[0], paths[1]}
	wantPath := filepath.Join(julyDir, "2026Q3-Royalty.xlsx")
	path, err := royalty.GenerateQuarterly(selected[0], selected[1], selected[2])
	if err != nil || path != wantPath {
		t.Fatalf("GenerateQuarterly(%q) = %q, %v; want %q, nil", selected, path, err, wantPath)
	}
	// OpenFile reads the published workbook, including the physical tab order.
	book, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if got, want := book.GetSheetList(), []string{"SUMMARY", "BACKLAND", "SOLO"}; !slices.Equal(got, want) {
		t.Errorf("quarterly tabs for %q = %q; want %q", paths, got, want)
	}
	for _, check := range []struct{ sheet, cell, want string }{
		{"BACKLAND", "B3", julyPeriod}, // A merged heading displays the period across the row.
		{"BACKLAND", "A5", "001"},
		{"BACKLAND", "A7", "TOTALS"},
		{"BACKLAND", "A8", ""}, {"BACKLAND", "F9", ""},
		{"BACKLAND", "B12", augustPeriod},
		{"BACKLAND", "A16", ""}, {"BACKLAND", "F17", ""},
		{"BACKLAND", "B20", septemberPeriod},
		{"SOLO", "B3", septemberPeriod}, // No placeholder tables before the first month with data.
		{"SUMMARY", "A1", "Q3 2026 Oatmeal Studios royalty payments due"},
		{"SUMMARY", "A4", "BACKLAND"}, {"SUMMARY", "B4", "JUL"}, {"SUMMARY", "B5", "AUG"},
		{"SUMMARY", "B7", "TTL DUE"}, {"SUMMARY", "A10", "SOLO"}, {"SUMMARY", "B16", "GRAND TOTAL"},
	} {
		// Read the displayed value to check that the shifted headings still span their original columns.
		if got, err := book.GetCellValue(check.sheet, check.cell); err != nil || got != check.want {
			t.Errorf("%s!%s = %q, %v; want %q", check.sheet, check.cell, got, err, check.want)
		}
	}
	assertAmounts(t, book, "BACKLAND", "7", "F", []float64{9.125})
	assertAmounts(t, book, "BACKLAND", "15", "F", []float64{2.375})
	for _, check := range []struct {
		row  string
		want float64
	}{
		{"4", 9.125}, {"5", 5.5}, {"6", 4.75}, {"7", 19.375},
		{"10", 0}, {"11", 0}, {"12", 1.5}, {"13", 1.5}, {"16", 20.875},
	} {
		assertAmounts(t, book, "SUMMARY", check.row, "C", []float64{check.want})
	}
	for i, path := range paths {
		if !bytes.Equal(fileBytes(t, path), before[i]) {
			t.Errorf("quarterly generation changed Month %d input %q; want unchanged bytes", i+1, path)
		}
	}
	published := fileBytes(t, path)
	if got, err := royalty.GenerateQuarterly(paths[0], paths[1], paths[2]); got != "" || !errors.Is(err, os.ErrExist) {
		t.Errorf("GenerateQuarterly(%q) over an existing report = %q, %v; want empty path and os.ErrExist", paths, got, err)
	}
	if !bytes.Equal(fileBytes(t, path), published) {
		t.Errorf("existing output %q changed; want unchanged bytes", path)
	}
}

// TestGenerateQuarterlyRejectsInvalidMonths checks that only a complete calendar quarter can be published.
func TestGenerateQuarterlyRejectsInvalidMonths(t *testing.T) {
	dir := t.TempDir()
	july := filepath.Join(dir, "july.xlsx")
	august := filepath.Join(dir, "august.xlsx")
	anotherAugust := filepath.Join(dir, "another-august.xlsx")
	september := filepath.Join(dir, "september.xlsx")
	october := filepath.Join(dir, "october.xlsx")
	otherYear := filepath.Join(dir, "other-year.xlsx")
	artist := quarterFixtureArtist{name: "Artist", dues: []float64{1}}
	saveQuarterInput(t, july, julyPeriod, artist)
	saveQuarterInput(t, august, augustPeriod, artist)
	saveQuarterInput(t, anotherAugust, augustPeriod, artist)
	saveQuarterInput(t, september, septemberPeriod, artist)
	saveQuarterInput(t, october, "Invoices Dated 10/1/2026 to 10/31/2026", artist)
	saveQuarterInput(t, otherYear, "Invoices Dated 9/1/2027 to 9/30/2027", artist)
	for _, test := range []struct {
		name         string
		paths        [3]string
		wantExpected string
		wantActual   string
	}{
		{"crosses a quarter boundary", [3]string{october, august, september}, "July 2026", "August 2026"},
		{"duplicate month in distinct files", [3]string{anotherAugust, july, august}, "September 2026", "August 2026"},
		{"different year", [3]string{otherYear, august, july}, "September 2026", "September 2027"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path, err := royalty.GenerateQuarterly(test.paths[0], test.paths[1], test.paths[2])
			if path != "" || err == nil || !strings.Contains(err.Error(), "expected "+test.wantExpected) || !strings.Contains(err.Error(), "contains "+test.wantActual) {
				t.Errorf("GenerateQuarterly(%q) = %q, %v; want no path and a diagnostic expecting %s but finding %s",
					test.paths, path, err, test.wantExpected, test.wantActual)
			}
		})
	}
	files, err := filepath.Glob(filepath.Join(dir, "Oatmeal*.xlsx"))
	if err != nil || len(files) != 0 {
		t.Errorf("reports after invalid inputs = %q, %v; want no published reports", files, err)
	}
}
