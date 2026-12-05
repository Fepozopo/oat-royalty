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
	monthsPerQuarter = 3
	quarterTableCols = "ABCDEFG"
	quarterGapRows   = 2
)

// quarterMonth holds an open input workbook, its invoice month, and its artist and style mappings.
type quarterMonth struct {
	book        *excelize.File
	period      time.Time
	artistSheet map[string]string
	styles      map[int]int
}

// GenerateQuarterly combines three monthly royalty workbooks from the same calendar quarter,
// in order, with SUMMARY before the artist tabs. It returns the absolute output path beside month1
// and never overwrites an existing file.
func GenerateQuarterly(month1, month2, month3 string) (string, error) {
	var months [monthsPerQuarter]quarterMonth
	artists := make(map[string]struct{})
	var start time.Time
	for i, path := range [monthsPerQuarter]string{month1, month2, month3} {
		if !strings.EqualFold(filepath.Ext(path), ".xlsx") {
			return "", fmt.Errorf("Month %d: expected an .xlsx workbook, got %q", i+1, path)
		}
		// OpenFile loads the input without modifying it. Close releases reader resources after copying.
		book, err := excelize.OpenFile(path)
		if err != nil {
			return "", fmt.Errorf("Month %d: open %q: %w", i+1, path, err)
		}
		defer book.Close()
		month, err := indexQuarterMonth(book)
		if err != nil {
			return "", fmt.Errorf("Month %d (%q): %w", i+1, path, err)
		}
		if i == 0 {
			start = month.period
			if (int(start.Month())-1)%monthsPerQuarter != 0 {
				return "", fmt.Errorf("Month 1 must start a calendar quarter (January, April, July, or October), got %s", start.Format("January 2006"))
			}
		}
		if want := start.AddDate(0, i, 0); !month.period.Equal(want) {
			return "", fmt.Errorf("Month %d must be %s, got %s", i+1, want.Format("January 2006"), month.period.Format("January 2006"))
		}
		months[i] = month
		for artist := range month.artistSheet {
			artists[artist] = struct{}{}
		}
	}

	quarter := fmt.Sprintf("Q%d %d", (int(start.Month())-1)/monthsPerQuarter+1, start.Year())
	outputPath, err := filepath.Abs(filepath.Join(filepath.Dir(month1), "Oatmeal "+quarter+" Royalty Report.xlsx"))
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
				return "", fmt.Errorf("Month %d, artist %q: %w", j+1, name, err)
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

// indexQuarterMonth maps uppercase artist names to input tabs and verifies that they share one invoice month.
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
			return quarterMonth{}, cellError(sheet, royaltyPeriodCell, "expected %s, got %s", month.period.Format("January 2006"), period.Format("January 2006"))
		}
		month.artistSheet[name] = sheet
	}
	if len(month.artistSheet) == 0 {
		return quarterMonth{}, fmt.Errorf("workbook has no artist worksheets")
	}
	return month, nil
}
