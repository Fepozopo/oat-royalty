// Package royalty generates a monthly royalty workbook without modifying its inputs.
package royalty

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const (
	royaltyPeriodCell  = "A3"
	royaltyPeriodRow   = 3
	firstRoyaltyRow    = 5
	royaltySKUSlot     = 0 // Column A, zero-based in the row returned by Excelize.
	royaltyRateSlot    = 3 // Column D.
	royaltyBalanceSlot = 6 // Column G.
)

// Generate reads a UTF-8 artist roster, a royalty template, and a Sage report.
// It returns the absolute path of the completed workbook and never replaces an existing file.
func Generate(rosterPath, templatePath, sagePath string) (string, error) {
	for _, path := range []string{templatePath, sagePath} {
		if !strings.EqualFold(filepath.Ext(path), ".xlsx") {
			return "", fmt.Errorf("expected an .xlsx workbook, got %q", path)
		}
	}
	artists, err := readArtists(rosterPath)
	if err != nil {
		return "", err
	}
	report, err := readSage(sagePath)
	if err != nil {
		return "", fmt.Errorf("Sage report: %w", err)
	}
	outputPath, err := filepath.Abs(filepath.Join(filepath.Dir(templatePath), report.month.Format("January 2006")+" Royalty.xlsx"))
	if err != nil {
		return "", fmt.Errorf("resolve output path: %w", err)
	}
	// OpenFile loads the original package so Excelize can retain its styles and other worksheet contents.
	book, err := excelize.OpenFile(templatePath)
	if err != nil {
		return "", fmt.Errorf("open royalty template: %w", err)
	}
	defer book.Close() // Close releases Excelize's reader resources and temporary files, not the workbook on disk.
	if err := applyReport(book, artists, report); err != nil {
		return "", fmt.Errorf("royalty template: %w", err)
	}
	// SetCalcProps tells Excel to refresh dependent summary formulas when it opens the result.
	fullCalc := true
	if err := book.SetCalcProps(&excelize.CalcPropsOptions{FullCalcOnLoad: &fullCalc}); err != nil {
		return "", fmt.Errorf("request recalculation: %w", err)
	}
	if err := publish(outputPath, func(w io.Writer) error {
		// Write serializes the edited XLSX to the temporary writer instead of saving over the template.
		return book.Write(w)
	}); err != nil {
		return "", err
	}
	return outputPath, nil
}

// readArtists returns the unique worksheet names in the UTF-8 roster, ignoring blank lines.
func readArtists(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read artist roster: %w", err)
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("artist roster %q must be UTF-8", path)
	}
	var artists []string
	seen := make(map[string]int)
	for i, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		name := strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(name) == "" {
			continue
		}
		if first, exists := seen[name]; exists {
			return nil, fmt.Errorf("artist roster line %d: duplicate artist %q (first listed on line %d)", i+1, name, first)
		}
		seen[name] = i + 1
		artists = append(artists, name)
	}
	if len(artists) == 0 {
		return nil, fmt.Errorf("artist roster %q contains no artist names", path)
	}
	return artists, nil
}

// applyReport updates the listed artist sheets in book from report, rejecting duplicate SKUs
// and negative template rates or starting balances.
func applyReport(book *excelize.File, artists []string, report reportData) error {
	// GetSheetList returns the workbook's sheet names; require exact names even if Excelize's lookup is case-insensitive.
	sheets := book.GetSheetList()
	seen := make(map[string]string)
	for _, sheet := range artists {
		if !slices.Contains(sheets, sheet) {
			return fmt.Errorf("artist worksheet %q not found", sheet)
		}
		mergedRows, err := royaltyMerges(book, sheet)
		if err != nil {
			return err
		}
		err = visitRows(book, sheet, firstRoyaltyRow, func(row int, raw []string) error {
			suffix := strconv.Itoa(row)
			cell := "A" + suffix
			sku, err := readSKU(book, sheet, cell, raw[royaltySKUSlot])
			if err != nil || sku == "" {
				return err
			}
			for _, span := range mergedRows {
				if span.first <= row && row <= span.last {
					return cellError(sheet, cell, "royalty detail rows require unmerged cells in A:G")
				}
			}
			if first, exists := seen[sku]; exists {
				return cellError(sheet, cell, "duplicate royalty SKU %q (first listed at %s)", sku, first)
			}
			seen[sku] = fmt.Sprintf("%q!%s", sheet, cell)
			balance, err := readAmount(book, sheet, "G"+suffix, valueAt(raw, royaltyBalanceSlot), rejectNegative)
			if err != nil {
				return err
			}
			rate, err := readAmount(book, sheet, "D"+suffix, valueAt(raw, royaltyRateSlot), rejectNegative)
			if err != nil {
				return err
			}
			sales := report.sales[sku] // Go returns zero for an absent SKU.
			earned := sales * (rate / 100)
			if math.IsInf(earned, 0) {
				return cellError(sheet, "E"+suffix, "earned amount exceeds numeric range")
			}
			for i, value := range [5]float64{balance, sales, earned, max(0, earned-balance), max(0, balance-earned)} {
				address := string("BCEFG"[i]) + suffix
				// SetCellFloat keeps the style and writes a numeric literal at Excelize's automatic precision.
				if err := book.SetCellFloat(sheet, address, value, -1, 64); err != nil {
					return cellError(sheet, address, "write amount: %w", err)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		// SetCellStr writes the exact Sage period label and keeps the template's styling and merge.
		if err := book.SetCellStr(sheet, royaltyPeriodCell, report.label); err != nil {
			return cellError(sheet, royaltyPeriodCell, "write report period: %w", err)
		}
	}
	return nil
}

// rowSpan is an inclusive range of worksheet rows touched by a merged area.
type rowSpan struct{ first, last int }

// royaltyMerges identifies rows where merges in A:G would redirect a royalty write to another cell.
// A3 may be a merge anchor but must not be covered by a merge anchored on an earlier row.
func royaltyMerges(book *excelize.File, sheet string) ([]rowSpan, error) {
	// GetMergeCells returns only range references when requested; there is no need to inspect their values.
	merges, err := book.GetMergeCells(sheet, true)
	if err != nil {
		return nil, fmt.Errorf("read merged cells on worksheet %q: %w", sheet, err)
	}
	var body []rowSpan
	for _, merge := range merges {
		// CellNameToCoordinates converts the range endpoints to one-based columns and rows for overlap checks.
		col, first, startErr := excelize.CellNameToCoordinates(merge.GetStartAxis())
		_, last, endErr := excelize.CellNameToCoordinates(merge.GetEndAxis())
		if startErr != nil || endErr != nil {
			return nil, fmt.Errorf("worksheet %q has invalid merged range %s:%s", sheet, merge.GetStartAxis(), merge.GetEndAxis())
		}
		if col == 1 && first < royaltyPeriodRow && last >= royaltyPeriodRow {
			return nil, cellError(sheet, royaltyPeriodCell, "period cell must not be covered by another cell's merge")
		}
		if col <= royaltyBalanceSlot+1 && last >= firstRoyaltyRow {
			body = append(body, rowSpan{first, last})
		}
	}
	return body, nil
}
