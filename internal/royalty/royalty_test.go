// Package royalty_test exercises royalty generation through the saved workbook and public API.
package royalty_test

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Fepozopo/oat-royalty/internal/royalty"
	"github.com/xuri/excelize/v2"
)

const invoiceLabel = "Invoices Dated  2/1/2024  to  2/29/2024"

// inputs holds paths to a generated roster, template, and Sage report in the test's temporary directory.
type inputs struct {
	roster, template, report string
}

// generate runs the public processor with the fixture's three input paths.
func (f inputs) generate() (string, error) { return royalty.Generate(f.roster, f.template, f.report) }

// output returns the expected path for the fixture's February 2024 royalty workbook.
func (f inputs) output() string {
	return filepath.Join(filepath.Dir(f.template), "202402-Royalty.xlsx")
}

// workbookTest builds anonymous XLSX fixtures with optional mutations before they are saved to disk.
func workbookTest(t *testing.T, roster string, customize func(template, report *excelize.File)) inputs {
	t.Helper()
	dir := t.TempDir()
	f := inputs{filepath.Join(dir, "artists.txt"), filepath.Join(dir, "input.xlsx"), filepath.Join(dir, "sage.xlsx")}
	if err := os.WriteFile(f.roster, []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	// NewFile creates an in-memory workbook without consulting Excel or the local date.
	template, report := excelize.NewFile(), excelize.NewFile()
	defer template.Close()
	defer report.Close()
	if _, err := template.NewSheet("Artist"); err != nil {
		t.Fatal(err)
	}
	if _, err := template.NewSheet("SUMMARY"); err != nil {
		t.Fatal(err)
	}
	setCell(t, template, "SUMMARY", "A3", "Artist Display Name")
	setCell(t, template, "SUMMARY", "A4", "TOTALS")
	setCell(t, template, "Artist", "A2", "ARTIST DISPLAY NAME")
	// MergeCell represents the artist title row used by the workbook layout; A2 remains its anchor.
	if err := template.MergeCell("Artist", "A2", "G2"); err != nil {
		t.Fatal(err)
	}
	setCell(t, template, "Artist", "A3", "previous period")
	setCell(t, template, "Artist", "A4", "leave this header")
	setCell(t, template, "Artist", "A5", 42)
	setCell(t, template, "Artist", "D5", 10)
	setCell(t, template, "Artist", "G5", 1.25)
	setCell(t, report, "Sheet1", "B1", invoiceLabel)
	// SetSheetRow writes the export's headings, which omit the SKU and don't align with B:F below.
	if err := report.SetSheetRow("Sheet1", "A2", &[]any{"Artist", "QuantityShipped", "Net Sales Amount", "Royalty Perc", "Royalty Amount"}); err != nil {
		t.Fatal(err)
	}
	setCell(t, report, "Sheet1", "A3", "Artist")
	setSageDetail(t, report, "4", " 42 ", 17.25)
	if customize != nil {
		customize(template, report)
	}
	// SaveAs writes the generated workbook at a private path for the processor to open.
	if err := template.SaveAs(f.template); err != nil {
		t.Fatal(err)
	}
	if err := report.SaveAs(f.report); err != nil {
		t.Fatal(err)
	}
	return f
}

// setCell assigns one fixture cell and reports setup failures with its address.
func setCell(t *testing.T, book *excelize.File, sheet, addr string, value any) {
	t.Helper()
	// SetCellValue preserves the supplied Go type in the workbook, including text with leading zeros.
	if err := book.SetCellValue(sheet, addr, value); err != nil {
		t.Fatalf("set fixture %s!%s: %v", sheet, addr, err)
	}
}

// setSageDetail writes a custom export detail row at row, with the given SKU and net sales.
func setSageDetail(t *testing.T, report *excelize.File, row string, sku any, sales float64) {
	t.Helper()
	// SetSheetRow fills A:F in order; quantity and Sage's royalty figures differ from net sales.
	if err := report.SetSheetRow("Sheet1", "A"+row, &[]any{"Artist", sku, 3, sales, 6, 1.5}); err != nil {
		t.Fatalf("set Sage detail row %s for SKU %v and sales %g: %v", row, sku, sales, err)
	}
}

// TestGenerate matches net sales by SKU and totals only detail rows, regardless of export order.
func TestGenerate(t *testing.T) {
	f := workbookTest(t, "\ufeffArtist\r\n\r\n \t\r\n", func(template, report *excelize.File) {
		// Give the earlier royalty row a later report match to catch any report cursor.
		setSageDetail(t, report, "4", "001", 20)
		setSageDetail(t, report, "5", " 42 ", 17.25)
		// A subtotal in B can look like a duplicate of a numeric SKU.
		setCell(t, report, "Sheet1", "A6", "Artist Totals:")
		setCell(t, report, "Sheet1", "B6", 42)
		setCell(t, report, "Sheet1", "C6", 2.235)
		setCell(t, report, "Sheet1", "A7", 42)
		setCell(t, report, "Sheet1", "B7", 2.235)
		setCell(t, report, "Sheet1", "A8", "Print Date:  3/1/2024")
		setCell(t, report, "Sheet1", "B8", "Page No: 1")
		setCell(t, template, "Artist", "C6", 999) // A blank SKU row must remain untouched.
		for _, row := range []struct {
			number  string
			sku     any
			balance float64
		}{
			{"7", "001", 5},
			{"8", 1, 0}, // Leading-zero text must not match the number 1.
			{"9", "Missing", 3},
		} {
			setCell(t, template, "Artist", "A"+row.number, row.sku)
			setCell(t, template, "Artist", "D"+row.number, 10)
			setCell(t, template, "Artist", "G"+row.number, row.balance)
		}
	})
	beforeTemplate, beforeReport := fileBytes(t, f.template), fileBytes(t, f.report)
	got, err := f.generate()
	if err != nil || got != f.output() {
		t.Fatalf("Generate with %q: path = %q, error = %v; want %q and no error", f.template, got, err, f.output())
	}
	// OpenFile reads the resulting XLSX independently of the in-memory workbook used to produce it.
	book, err := excelize.OpenFile(got)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for _, check := range []struct{ cell, value string }{
		{"A3", invoiceLabel},
		{"A4", "leave this header"},
		{"A7", "001"},
		{"C6", "999"},
		{"A10", "TOTALS"},
		{"D10", ""},
	} {
		// GetCellValue with raw values checks report text and numbers independently of display formatting.
		actual, err := book.GetCellValue("Artist", check.cell, excelize.Options{RawCellValue: true})
		if err != nil || actual != check.value {
			t.Errorf("Artist!%s = %q, %v; want %q", check.cell, actual, err, check.value)
		}
	}
	for _, check := range []struct {
		row    string
		values [5]float64
	}{
		{"5", [5]float64{1.25, 17.25, 1.725, .475, 0}},
		{"7", [5]float64{5, 20, 2, 0, 3}},
		{"8", [5]float64{0, 0, 0, 0, 0}},
		{"9", [5]float64{3, 0, 0, 0, 3}},
		{"10", [5]float64{9.25, 37.25, 3.725, .475, 6}},
	} {
		assertAmounts(t, book, "Artist", check.row, "BCEFG", check.values[:])
	}
	if !bytes.Equal(fileBytes(t, f.template), beforeTemplate) || !bytes.Equal(fileBytes(t, f.report), beforeReport) {
		t.Fatal("expected the template and Sage input bytes to remain unchanged")
	}
}

// assertAmounts checks the stored numeric literals at the given row and columns, before display formatting.
func assertAmounts(t *testing.T, book *excelize.File, sheet, row, columns string, want []float64) {
	t.Helper()
	for i, col := range columns {
		cell := string(col) + row
		// GetCellValue reads raw values, GetCellType distinguishes numeric text, and GetCellFormula checks the expression.
		text, valueErr := book.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
		kind, kindErr := book.GetCellType(sheet, cell)
		formula, formulaErr := book.GetCellFormula(sheet, cell)
		actual, parseErr := strconv.ParseFloat(text, 64)
		if err := errors.Join(valueErr, kindErr, formulaErr, parseErr); err != nil ||
			(kind != excelize.CellTypeNumber && kind != excelize.CellTypeUnset) || formula != "" || !(math.Abs(actual-want[i]) <= 1e-12) {
			t.Errorf("%s!%s = %q (type %v, formula %q, error %v); want literal number %g", sheet, cell, text, kind, formula, err, want[i])
		}
	}
}

// TestGenerateEmptyArtist verifies a zero footer immediately after the header when there are no SKUs.
func TestGenerateEmptyArtist(t *testing.T) {
	f := workbookTest(t, "Artist", func(template, _ *excelize.File) {
		for _, cell := range []string{"A5", "D5", "G5"} {
			setCell(t, template, "Artist", cell, nil)
		}
	})
	path, err := f.generate()
	if err != nil {
		t.Fatalf("Generate without artist detail: %v; want a workbook", err)
	}
	// OpenFile reads the first possible footer row from the saved output, not from the template.
	book, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	// GetCellValue reads the label identifying row 5 as a footer instead of detail.
	label, err := book.GetCellValue("Artist", "A5")
	if err != nil || label != "TOTALS" {
		t.Errorf("Artist!A5 with no detail = %q, %v; want TOTALS", label, err)
	}
	assertAmounts(t, book, "Artist", "5", "BCEFG", []float64{0, 0, 0, 0, 0})
}

// TestGenerateSummary verifies that artist titles match Summary rows regardless of case, whitespace, or roster order.
func TestGenerateSummary(t *testing.T) {
	f := workbookTest(t, "Artist\nOther", func(template, report *excelize.File) {
		if _, err := template.NewSheet("Other"); err != nil {
			t.Fatal(err)
		}
		setCell(t, template, "Other", "A2", "  OTHER\u00a0DISPLAY  NAME  ")
		setCell(t, template, "Other", "A5", "SKU2")
		setCell(t, template, "Other", "D5", 20)
		setCell(t, template, "Other", "G5", 10)
		setSageDetail(t, report, "5", "SKU2", 30)
		setCell(t, template, "SUMMARY", "A3", "Other Display Name")
		setCell(t, template, "SUMMARY", "A4", "Artist Display Name")
		setCell(t, template, "SUMMARY", "A5", "TOTALS")
		setCell(t, template, "SUMMARY", "F3", "Keep this note")
		for _, row := range []string{"3", "4", "5"} {
			for _, col := range "BCD" {
				// SetCellFormula puts a wrong legacy result in every totals cell to catch any read-back or unwritten cell.
				if err := template.SetCellFormula("SUMMARY", string(col)+row, "=100+50"); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
	path, err := f.generate()
	if err != nil {
		t.Fatalf("Generate with reversed Summary order: %v; want a workbook", err)
	}
	// OpenFile reloads the saved workbook without asking Excel to evaluate its formulas.
	book, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	assertAmounts(t, book, "SUMMARY", "3", "BCD", []float64{6, 6, 0})
	assertAmounts(t, book, "SUMMARY", "4", "BCD", []float64{1.725, 1.25, .475})
	assertAmounts(t, book, "SUMMARY", "5", "BCD", []float64{7.725, 7.25, .475})
	// GetCellValue reads the note preserved alongside the replaced numbers.
	if note, err := book.GetCellValue("SUMMARY", "F3"); err != nil || note != "Keep this note" {
		t.Errorf("SUMMARY!F3 = %q, %v; want %q", note, err, "Keep this note")
	}
}

// TestGenerateRollover verifies that the next month updates the same footer without counting it as detail.
func TestGenerateRollover(t *testing.T) {
	f := workbookTest(t, "Artist", func(template, _ *excelize.File) {
		// The blank row before the existing footer catches replacement at last SKU + 1 instead of in place.
		setCell(t, template, "Artist", "A7", "TOTALS")
		setCell(t, template, "Artist", "G7", 999)
	})
	previous, err := f.generate()
	if err != nil {
		t.Fatalf("Generate first month: %v; want a workbook", err)
	}
	// OpenFile reads the prior Sage fixture so SaveAs can write a distinct second-month input.
	report, err := excelize.OpenFile(f.report)
	if err != nil {
		t.Fatal(err)
	}
	defer report.Close()
	setCell(t, report, "Sheet1", "B1", "Invoices Dated 3/1/2024 to 3/31/2024")
	setCell(t, report, "Sheet1", "D4", 40)
	f.template, f.report = previous, filepath.Join(filepath.Dir(previous), "sage-march.xlsx")
	if err := report.SaveAs(f.report); err != nil {
		t.Fatal(err)
	}
	path, err := f.generate()
	if err != nil {
		t.Fatalf("Generate next month from %q: %v; want a workbook", previous, err)
	}
	// OpenFile reloads the March output to check the stored footer and summary.
	book, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	// GetRows enumerates the stored rows so an extra footer anywhere on the sheet is caught.
	rows, err := book.GetRows("Artist")
	if err != nil || len(rows) != 7 || len(rows[5]) != 0 || len(rows[6]) == 0 || rows[6][0] != "TOTALS" {
		t.Fatalf("Artist rows in March: %v, %v; want row 6 blank and a single footer at row 7", rows, err)
	}
	assertAmounts(t, book, "Artist", "7", "BCEFG", []float64{0, 40, 4, 4, 0})
	assertAmounts(t, book, "SUMMARY", "4", "BCD", []float64{4, 0, 4})
}

// TestGenerateNegativeSageSales checks that a negative report sale earns no royalty and leaves the balance intact.
func TestGenerateNegativeSageSales(t *testing.T) {
	const negativeSale = -2.50
	f := workbookTest(t, "Artist", func(_, report *excelize.File) {
		setCell(t, report, "Sheet1", "D4", negativeSale)
	})
	path, err := f.generate()
	if err != nil {
		t.Fatalf("Generate with Sage D4 = %g: %v; want a workbook", negativeSale, err)
	}
	// OpenFile reloads the saved workbook to verify the amounts the app actually wrote.
	book, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close() // Close releases the reader's resources without modifying the output.
	for _, check := range []struct{ cell, want string }{
		{"B5", "1.25"}, {"C5", "0"}, {"E5", "0"}, {"F5", "0"}, {"G5", "1.25"},
	} {
		// GetCellValue reads the stored amount rather than its formatted display value.
		got, err := book.GetCellValue("Artist", check.cell, excelize.Options{RawCellValue: true})
		if err != nil || got != check.want {
			t.Errorf("Artist!%s with Sage D4 = %g: got %q, %v; want %q", check.cell, negativeSale, got, err, check.want)
		}
	}
}

// TestGenerateInvalidInputs checks that validation rejects malformed workbooks instead of publishing a result.
func TestGenerateInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		name, roster, want string
		mutate             func(t *testing.T, template, report *excelize.File)
	}{
		{"no artists", "\r\n \n", "contains no artist names", nil},
		{"invalid roster UTF-8", "Artist\xff", "must be UTF-8", nil},
		{"duplicate artist", "Artist\nArtist", "line 2: duplicate artist", nil},
		{"missing artist sheet", "Not present", "worksheet \"Not present\" not found", nil},
		{"missing artist title", "Artist", `"Artist"!A2: expected the artist's full name`, func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "Artist", "A2", nil)
		}},
		{"duplicate artist title", "Artist\nOther", `"Other"!A2: duplicate artist name`, func(t *testing.T, a, _ *excelize.File) {
			// NewSheet creates a second roster sheet with the same full name despite different casing.
			if _, err := a.NewSheet("Other"); err != nil {
				t.Fatal(err)
			}
			setCell(t, a, "Other", "A2", "Artist Display Name")
		}},
		{"missing Summary artist", "Artist", `"Artist"!A2: artist name is missing from SUMMARY column A`, func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "SUMMARY", "A3", nil)
		}},
		{"unmatched Summary artist", "Artist", `"SUMMARY"!A3: artist name "Typo" does not match A2`, func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "SUMMARY", "A3", "Typo")
		}},
		{"duplicate Summary artist", "Artist", `"SUMMARY"!A4: duplicate artist name`, func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "SUMMARY", "A4", "ARTIST  DISPLAY NAME")
			setCell(t, a, "SUMMARY", "A5", "TOTALS")
		}},
		{"duplicate artist footer", "Artist", `"Artist"!A7: duplicate TOTALS row`, func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "Artist", "A6", "TOTALS")
			setCell(t, a, "Artist", "A7", "TOTALS")
		}},
		{"occupied artist footer slot", "Artist", `"Artist"!C6: cannot add TOTALS row over existing content`, func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "Artist", "C6", "Keep this note")
		}},
		{"missing report sheet", "Artist", "worksheet \"Sheet1\" not found", func(t *testing.T, _, r *excelize.File) {
			if err := r.SetSheetName("Sheet1", "Other"); err != nil {
				t.Fatal(err)
			}
		}},
		{"old Sage date location", "Artist", "\"Sheet1\"!B1: expected a text invoice period", func(t *testing.T, _, r *excelize.File) {
			setCell(t, r, "Sheet1", "B1", nil)
			setCell(t, r, "Sheet1", "B4", invoiceLabel)
		}},
		{"invalid report date", "Artist", "\"Sheet1\"!B1: invoice dates", func(t *testing.T, _, r *excelize.File) {
			setCell(t, r, "Sheet1", "B1", "Invoices Dated 2/1/2023 to 2/29/2023")
		}},
		{"partial report period", "Artist", "\"Sheet1\"!B1: invoice dates", func(t *testing.T, _, r *excelize.File) {
			setCell(t, r, "Sheet1", "B1", "Invoices Dated 2/2/2024 to 2/29/2024")
		}},
		{"cross-month report period", "Artist", "\"Sheet1\"!B1: invoice dates", func(t *testing.T, _, r *excelize.File) {
			setCell(t, r, "Sheet1", "B1", "Invoices Dated 2/1/2024 to 3/1/2024")
		}},
		{"duplicate report SKU", "Artist", "\"Sheet1\"!B5: duplicate report SKU", func(t *testing.T, _, r *excelize.File) {
			setSageDetail(t, r, "5", 42, 1)
		}},
		{"duplicate SKU on one artist sheet", "Artist", "\"Artist\"!A6: duplicate royalty SKU", func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "Artist", "A6", "42")
		}},
		{"duplicate SKU across artists", "Artist\nOther", "\"Other\"!A5: duplicate royalty SKU", func(t *testing.T, a, _ *excelize.File) {
			if _, err := a.NewSheet("Other"); err != nil {
				t.Fatal(err)
			}
			setCell(t, a, "Other", "A5", "42")
		}},
		{"merged detail cells", "Artist", "\"Artist\"!A5: royalty detail rows require unmerged cells", func(t *testing.T, a, _ *excelize.File) {
			if err := a.MergeCell("Artist", "B5", "C5"); err != nil {
				t.Fatal(err)
			}
		}},
		{"truncated detail row", "Artist", "\"Sheet1\"!D4: expected a finite number", func(t *testing.T, _, r *excelize.File) {
			for _, cell := range []string{"D4", "E4", "F4"} {
				setCell(t, r, "Sheet1", cell, nil)
			}
		}},
		{"negative sales stored as text", "Artist", "\"Sheet1\"!D4: expected a finite number", func(t *testing.T, _, r *excelize.File) {
			setCell(t, r, "Sheet1", "D4", "-2")
		}},
		{"blank balance", "Artist", "\"Artist\"!G5: expected a nonnegative number", func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "Artist", "G5", nil)
		}},
		{"negative balance", "Artist", "\"Artist\"!G5: expected a nonnegative number", func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "Artist", "G5", -1)
		}},
		{"rate stored as text", "Artist", "\"Artist\"!D5: expected a nonnegative number", func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "Artist", "D5", "10")
		}},
		{"negative rate", "Artist", "\"Artist\"!D5: expected a nonnegative number", func(t *testing.T, a, _ *excelize.File) {
			setCell(t, a, "Artist", "D5", -10)
		}},
		{"formula rate", "Artist", "\"Artist\"!D5: expected a literal value", func(t *testing.T, a, _ *excelize.File) {
			if err := a.SetCellFormula("Artist", "D5", "=5+5"); err != nil {
				t.Fatal(err)
			}
		}},
		{"formula SKU without cached result", "Artist", "\"Sheet1\"!B4: expected a literal value", func(t *testing.T, _, r *excelize.File) {
			setCell(t, r, "Sheet1", "B4", nil)
			// SetCellFormula supplies an expression without a cached value to exercise literal SKU validation.
			if err := r.SetCellFormula("Sheet1", "B4", "=40+2"); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := workbookTest(t, tc.roster, func(a, r *excelize.File) {
				if tc.mutate != nil {
					tc.mutate(t, a, r)
				}
			})
			path, err := f.generate()
			if path != "" || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Generate for %s = %q, %v; want no path and an error containing %q", tc.name, path, err, tc.want)
			}
			if _, err := os.Stat(f.output()); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("output %q after %s: stat error = %v; want not exist", f.output(), tc.name, err)
			}
		})
	}
}

// TestGenerateExistingOutput verifies that an existing result is reported and its bytes are left alone.
func TestGenerateExistingOutput(t *testing.T) {
	f := workbookTest(t, "Artist", nil)
	const existing = "already here"
	if err := os.WriteFile(f.output(), []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := f.generate()
	if path != "" || !errors.Is(err, os.ErrExist) {
		t.Errorf("Generate to existing %q = %q, %v; want empty path and ErrExist", f.output(), path, err)
	}
	if got := string(fileBytes(t, f.output())); got != existing {
		t.Errorf("existing output = %q; want %q", got, existing)
	}
	files, err := os.ReadDir(filepath.Dir(f.output()))
	if err != nil || len(files) != 4 {
		t.Errorf("fixture directory after collision contains %v, %v; want only three inputs and one output", files, err)
	}
}

// fileBytes reads an input or output for a byte-for-byte preservation check.
func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
