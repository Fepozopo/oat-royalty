package royalty

import (
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

const (
	monthsPerQuarter   = 3
	quarterTableCols   = "ABCDEFG"
	quarterGapRows     = 2
	invoiceMonthLayout = "January 2006"
)

// quarterMonth holds an open input workbook, its path and invoice month, and its artist and style mappings.
type quarterMonth struct {
	book        *excelize.File
	period      time.Time
	path        string
	artistSheet map[string]string
	styles      map[int]int
}

// GenerateQuarterly accepts workbook paths in any order and requires one invoice month per workbook
// from a single calendar quarter. It stacks artist tables chronologically and returns the absolute
// path to YYYYQn-Royalty.xlsx beside the earliest month's workbook, where n is 1 through 4.
// It never overwrites an existing file.
func GenerateQuarterly(path1, path2, path3 string) (string, error) {
	var months [monthsPerQuarter]quarterMonth
	for i, path := range [monthsPerQuarter]string{path1, path2, path3} {
		if !strings.EqualFold(filepath.Ext(path), ".xlsx") {
			return "", fmt.Errorf("Workbook %d: expected an .xlsx workbook, got %q", i+1, path)
		}
		// OpenFile loads the input without modifying it. Close releases reader resources after copying.
		book, err := excelize.OpenFile(path)
		if err != nil {
			return "", fmt.Errorf("Workbook %d: open %q: %w", i+1, path, err)
		}
		defer book.Close()
		month, err := indexQuarterMonth(book)
		if err != nil {
			return "", fmt.Errorf("Workbook %d (%q): %w", i+1, path, err)
		}
		month.path = path
		months[i] = month
	}

	// Use invoice dates for both report order and destination so selection order cannot affect either.
	slices.SortFunc(months[:], func(a, b quarterMonth) int { return a.period.Compare(b.period) })
	first := months[0].period
	monthIndex := int(first.Month()) - 1
	start := first.AddDate(0, -(monthIndex % monthsPerQuarter), 0)
	quarterNumber := monthIndex/monthsPerQuarter + 1
	quarter := fmt.Sprintf("Q%d %d", quarterNumber, start.Year())
	artists := make(map[string]struct{})
	for i := range months {
		month := &months[i]
		if want := start.AddDate(0, i, 0); !month.period.Equal(want) {
			return "", fmt.Errorf("select one workbook for each month of %s: expected %s, but %q contains %s",
				quarter, want.Format(invoiceMonthLayout), month.path, month.period.Format(invoiceMonthLayout))
		}
		for artist := range month.artistSheet {
			artists[artist] = struct{}{}
		}
	}

	outputName := fmt.Sprintf("%04dQ%d-Royalty.xlsx", start.Year(), quarterNumber)
	outputPath, err := filepath.Abs(filepath.Join(filepath.Dir(months[0].path), outputName))
	if err != nil {
		return "", fmt.Errorf("resolve output path: %w", err)
	}
	// Start a fresh workbook so the quarterly output doesn't inherit monthly formulas or unrelated summary notes.
	output := excelize.NewFile()
	defer output.Close()
	// Reserve the first tab for SUMMARY; NewSheet appends artist tabs after it.
	if err := output.SetSheetName(output.GetSheetName(0), summarySheet); err != nil {
		return "", fmt.Errorf("create quarterly summary worksheet: %w", err)
	}
	names := slices.Sorted(maps.Keys(artists))
	dues := make([][monthsPerQuarter]float64, len(names))
	for i, name := range names {
		if _, err := output.NewSheet(name); err != nil {
			return "", fmt.Errorf("create artist worksheet %q: %w", name, err)
		}
		var widths [len(quarterTableCols)]float64
		offset := 0
		for j := range months {
			month := &months[j]
			if month.artistSheet[name] == "" {
				continue // Missing months contribute zero and do not take any space on the artist sheet.
			}
			var rows int
			rows, dues[i][j], err = month.copyTable(output, name, offset, &widths)
			if err != nil {
				return "", fmt.Errorf("%s (%q), artist %q: %w", month.period.Format(invoiceMonthLayout), month.path, name, err)
			}
			offset += rows + quarterGapRows
		}
		for i, column := range quarterTableCols {
			// Width applies to the whole column, so use the widest setting across the stacked tables.
			if err := output.SetColWidth(name, string(column), string(column), widths[i]); err != nil {
				return "", fmt.Errorf("set column %c width on %q: %w", column, name, err)
			}
		}
	}
	if err := writeQuarterSummary(output, quarter, start, names, dues); err != nil {
		return "", fmt.Errorf("write quarterly summary: %w", err)
	}
	// Write serializes the complete workbook to publish's temporary writer, not to any input path.
	if err := publish(outputPath, func(w io.Writer) error { return output.Write(w) }); err != nil {
		return "", err
	}
	return outputPath, nil
}

// indexQuarterMonth returns the workbook's artist-tab mappings and shared invoice month, or an error for invalid tabs.
func indexQuarterMonth(book *excelize.File) (quarterMonth, error) {
	month := quarterMonth{book: book, artistSheet: make(map[string]string), styles: make(map[int]int)}
	// GetSheetList enumerates tabs in the source workbook; the monthly SUMMARY is not an artist table.
	for _, sheet := range book.GetSheetList() {
		name := strings.ToUpper(sheet)
		if name == summarySheet {
			continue
		}
		// GetCellValue reads the invoice label at the anchor of the period row, even when it is merged.
		label, err := book.GetCellValue(sheet, royaltyPeriodCell, excelize.Options{RawCellValue: true})
		if err != nil {
			return quarterMonth{}, cellError(sheet, royaltyPeriodCell, "read invoice period: %w", err)
		}
		period, err := parsePeriod(label)
		if err != nil {
			return quarterMonth{}, cellError(sheet, royaltyPeriodCell, "%w", err)
		}
		if existing, ok := month.artistSheet[name]; ok {
			return quarterMonth{}, fmt.Errorf("artist worksheets %q and %q both map to %q", existing, sheet, name)
		}
		if len(month.artistSheet) == 0 {
			month.period = period
		} else if !month.period.Equal(period) {
			return quarterMonth{}, cellError(sheet, royaltyPeriodCell, "expected %s, got %s", month.period.Format(invoiceMonthLayout), period.Format(invoiceMonthLayout))
		}
		month.artistSheet[name] = sheet
	}
	if len(month.artistSheet) == 0 {
		return quarterMonth{}, fmt.Errorf("workbook has no artist worksheets")
	}
	return month, nil
}
