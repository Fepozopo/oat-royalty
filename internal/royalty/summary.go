package royalty

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const (
	summarySheet      = "SUMMARY"
	firstSummaryRow   = 3
	summaryAmountCols = "BCD"
	artistNameCell    = "A2"
)

// applySummary writes earned, advance reduction, and paid totals to SUMMARY. It matches
// each summary row to the artist worksheet with the same full name in A2, then writes
// the grand total. Missing or duplicate matches return an error.
func applySummary(book *excelize.File, artists []string, totalsByArtist map[string]royaltyAmounts) error {
	sheetByName := make(map[string]string, len(artists))
	for _, sheet := range artists {
		// GetCellValue reads the title at the anchor of the artist sheet's name row, even when it is merged.
		label, err := book.GetCellValue(sheet, artistNameCell, excelize.Options{RawCellValue: true})
		if err != nil {
			return cellError(sheet, artistNameCell, "read artist name: %w", err)
		}
		kind, err := literalType(book, sheet, artistNameCell)
		if err != nil {
			return err
		}
		name := artistNameKey(label)
		if name == "" || (kind != excelize.CellTypeSharedString && kind != excelize.CellTypeInlineString) {
			return cellError(sheet, artistNameCell, "expected the artist's full name as text")
		}
		if first, ok := sheetByName[name]; ok {
			return cellError(sheet, artistNameCell, "duplicate artist name %q (also found on %q!%s)", label, first, artistNameCell)
		}
		sheetByName[name] = sheet
	}
	seen := make(map[string]int, len(artists))
	var grand [len(summaryAmountCols)]float64
	var footer int
	err := visitRows(book, summarySheet, firstSummaryRow, func(row int, raw []string) error {
		label := strings.TrimSpace(raw[0])
		if label == "" {
			return nil // Blank rows and notes outside the table aren't part of the rollup.
		}
		cell := "A" + strconv.Itoa(row)
		if label == totalsLabel {
			if footer != 0 {
				return cellError(summarySheet, cell, "duplicate %s row", totalsLabel)
			}
			footer = row
			return nil
		}
		if footer != 0 {
			return cellError(summarySheet, cell, "artist rows must precede the %s row", totalsLabel)
		}
		if _, err := literalType(book, summarySheet, cell); err != nil {
			return err
		}
		sheet, ok := sheetByName[artistNameKey(label)]
		if !ok {
			return cellError(summarySheet, cell, "artist name %q does not match %s on an artist worksheet", label, artistNameCell)
		}
		if first, ok := seen[sheet]; ok {
			return cellError(summarySheet, cell, "duplicate artist name %q (first listed at A%d)", label, first)
		}
		seen[sheet] = row
		totals := totalsByArtist[sheet]
		earned, paid := totals[amountEarned], totals[amountDue]
		values := [len(summaryAmountCols)]float64{earned, earned - paid, paid}
		for i, amount := range values {
			grand[i] += amount
		}
		return writeAmounts(book, summarySheet, row, summaryAmountCols, values[:])
	})
	if err != nil {
		return err
	}
	for _, artist := range artists {
		if _, ok := seen[artist]; !ok {
			return cellError(artist, artistNameCell, "artist name is missing from %s column A", summarySheet)
		}
	}
	if footer == 0 {
		return fmt.Errorf("%s column A is missing the %s row", summarySheet, totalsLabel)
	}
	return writeAmounts(book, summarySheet, footer, summaryAmountCols, grand[:])
}

// artistNameKey returns a case- and whitespace-insensitive key without changing the displayed name.
func artistNameKey(name string) string {
	return strings.ToUpper(strings.Join(strings.Fields(name), " "))
}
