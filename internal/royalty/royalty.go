// Package royalty generates monthly and quarterly royalty workbooks without modifying their inputs.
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
	royaltyAmountCols  = "BCEFG"
	totalsLabel        = "TOTALS"
)

const (
	startingBalance = iota
	netSales
	amountEarned
	amountDue
	remainingBalance
)

// royaltyAmounts holds one SKU's amounts or their sums, in royaltyAmountCols order.
type royaltyAmounts [len(royaltyAmountCols)]float64

// Generate reads a UTF-8 artist roster, a royalty template, and a Sage report and writes
// the detail and totals as numbers. It returns the absolute path to YYYYMM-Royalty.xlsx
// beside the template, named for the Sage report month, without replacing an existing file.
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
	outputPath, err := filepath.Abs(filepath.Join(filepath.Dir(templatePath), report.month.Format("200601")+"-Royalty.xlsx"))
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

// applyReport writes detail and totals to the listed artist sheets in book from report,
// then writes the same artist totals to SUMMARY. Invalid detail or layout produces an error.
func applyReport(book *excelize.File, artists []string, report reportData) error {
	// GetSheetList returns the workbook's sheet names; require exact names even if Excelize's lookup is case-insensitive.
	sheets := book.GetSheetList()
	seen := make(map[string]string)
	totalsByArtist := make(map[string]royaltyAmounts, len(artists))
	for _, sheet := range artists {
		if sheet == summarySheet {
			return fmt.Errorf("summary worksheet %q cannot be listed as an artist", sheet)
		}
		if !slices.Contains(sheets, sheet) {
			return fmt.Errorf("artist worksheet %q not found", sheet)
		}
		mergedRows, err := royaltyMerges(book, sheet)
		if err != nil {
			return err
		}
		var totals royaltyAmounts
		lastDetail, footer := firstRoyaltyRow-1, 0
		err = visitRows(book, sheet, firstRoyaltyRow, func(row int, raw []string) error {
			suffix := strconv.Itoa(row)
			cell := "A" + suffix
			sku, err := readSKU(book, sheet, cell, raw[royaltySKUSlot])
			if err != nil || sku == "" {
				return err
			}
			// A reserved label keeps a previous month's footer out of SKU and balance processing.
			if sku == totalsLabel {
				if footer != 0 {
					return cellError(sheet, cell, "duplicate %s row", totalsLabel)
				}
				footer = row
				return nil
			}
			if footer != 0 {
				return cellError(sheet, cell, "royalty detail cannot follow the %s row", totalsLabel)
			}
			if rowInSpans(row, mergedRows) {
				return cellError(sheet, cell, "royalty detail rows require unmerged cells in A:G")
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
			amounts := royaltyAmounts{
				startingBalance:  balance,
				netSales:         sales,
				amountEarned:     earned,
				amountDue:        max(0, earned-balance),
				remainingBalance: max(0, balance-earned),
			}
			// Advances belong to individual SKUs; summing due and balance after this split preserves that rule.
			for i, amount := range amounts {
				totals[i] += amount
			}
			lastDetail = row
			return writeAmounts(book, sheet, row, royaltyAmountCols, amounts[:])
		})
		if err != nil {
			return err
		}
		if err := writeArtistTotals(book, sheet, lastDetail, footer, totals, mergedRows); err != nil {
			return err
		}
		totalsByArtist[sheet] = totals
		// SetCellStr writes the exact Sage period label and keeps the template's styling and merge.
		if err := book.SetCellStr(sheet, royaltyPeriodCell, report.label); err != nil {
			return cellError(sheet, royaltyPeriodCell, "write report period: %w", err)
		}
	}
	if !slices.Contains(sheets, summarySheet) {
		return fmt.Errorf("summary worksheet %q not found", summarySheet)
	}
	return applySummary(book, artists, totalsByArtist)
}

// writeArtistTotals updates footer, or creates it immediately below lastDetail when footer is zero.
// It refuses to overwrite a populated or merged slot and writes the calculated totals as numbers.
func writeArtistTotals(book *excelize.File, sheet string, lastDetail, footer int, totals royaltyAmounts, merges []rowSpan) error {
	newFooter := footer == 0
	if newFooter {
		footer = lastDetail + 1
	}
	suffix := strconv.Itoa(footer)
	if rowInSpans(footer, merges) {
		return cellError(sheet, "A"+suffix, "%s row requires unmerged cells in A:G", totalsLabel)
	}
	if newFooter {
		for _, col := range "ABCDEFG" {
			cell := string(col) + suffix
			// GetCellValue reads the stored value; literalType also catches formulas with empty caches.
			value, err := book.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
			if err != nil {
				return cellError(sheet, cell, "read totals slot: %w", err)
			}
			if value != "" {
				return cellError(sheet, cell, "cannot add %s row over existing content; leave A:G blank below the last SKU", totalsLabel)
			}
			if _, err := literalType(book, sheet, cell); err != nil {
				return err
			}
		}
		if lastDetail >= firstRoyaltyRow {
			for _, col := range royaltyAmountCols {
				cell := string(col) + suffix
				// GetCellStyle and SetCellStyle carry the preceding detail row's amount format into the new footer.
				style, err := book.GetCellStyle(sheet, string(col)+strconv.Itoa(lastDetail))
				if err != nil {
					return cellError(sheet, cell, "read preceding amount style: %w", err)
				}
				if err := book.SetCellStyle(sheet, cell, cell, style); err != nil {
					return cellError(sheet, cell, "format total: %w", err)
				}
			}
		}
	} else {
		// SetCellValue with nil clears the existing rate cell, including any old formula, without removing its style.
		if err := book.SetCellValue(sheet, "D"+suffix, nil); err != nil {
			return cellError(sheet, "D"+suffix, "clear total rate: %w", err)
		}
	}
	// SetCellStr writes the reserved footer label as text, not a formula.
	if err := book.SetCellStr(sheet, "A"+suffix, totalsLabel); err != nil {
		return cellError(sheet, "A"+suffix, "write totals label: %w", err)
	}
	return writeAmounts(book, sheet, footer, royaltyAmountCols, totals[:])
}

// writeAmounts writes the values to corresponding columns of row without changing cell styles.
// It rejects overflow rather than letting Excelize turn a non-finite total into text.
func writeAmounts(book *excelize.File, sheet string, row int, columns string, amounts []float64) error {
	suffix := strconv.Itoa(row)
	for i, amount := range amounts {
		cell := string(columns[i]) + suffix
		if math.IsInf(amount, 0) || math.IsNaN(amount) {
			return cellError(sheet, cell, "amount exceeds numeric range")
		}
		// SetCellFloat writes a numeric literal at Excelize's automatic precision and removes old formulas.
		if err := book.SetCellFloat(sheet, cell, amount, -1, 64); err != nil {
			return cellError(sheet, cell, "write amount: %w", err)
		}
	}
	return nil
}

// rowSpan is an inclusive range of worksheet rows touched by a merged area.
type rowSpan struct{ first, last int }

// rowInSpans reports whether the given row belongs to any of the merged row spans.
func rowInSpans(row int, spans []rowSpan) bool {
	for _, span := range spans {
		if span.first <= row && row <= span.last {
			return true
		}
	}
	return false
}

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
