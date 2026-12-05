package royalty

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

const (
	sageSheet        = "Sheet1"
	sagePeriodCell   = "B1"
	firstSageBodyRow = 3 // Only the title and column headings precede the grouped body.
	sageArtistSlot   = 0 // Column A, zero-based in the row returned by Excelize.
	sageSKUSlot      = 1 // Column B; the column headings omit the SKU field.
	sageQuantitySlot = 2 // Column C.
	sageSalesSlot    = 3 // Column D contains net sales, not the royalty amount in F.
)

var invoicePeriod = regexp.MustCompile(`^Invoices\s+Dated\s+([0-9]{1,2}/[0-9]{1,2}/[0-9]{4})\s+to\s+([0-9]{1,2}/[0-9]{1,2}/[0-9]{4})$`)

// reportData is the input to royalty calculation after stripping away the Sage workbook layout.
type reportData struct {
	sales map[string]float64
	label string
	month time.Time
}

// readSage parses the custom Sage export at path and returns its period and net sales by unique SKU.
// It excludes group headings, totals, and the footer. Negative sales count as zero.
func readSage(path string) (reportData, error) {
	// OpenFile reads the XLSX package once for both the date header and the detail rows.
	book, err := excelize.OpenFile(path)
	if err != nil {
		return reportData{}, fmt.Errorf("open workbook: %w", err)
	}
	defer book.Close() // Close releases Excelize's reader resources without writing to the report.
	// GetSheetList allows checking the literal export sheet name before reading its cells.
	if !slices.Contains(book.GetSheetList(), sageSheet) {
		return reportData{}, fmt.Errorf("worksheet %q not found", sageSheet)
	}
	kind, err := literalType(book, sageSheet, sagePeriodCell)
	if err != nil {
		return reportData{}, err
	}
	if kind != excelize.CellTypeSharedString && kind != excelize.CellTypeInlineString {
		return reportData{}, cellError(sageSheet, sagePeriodCell, "expected a text invoice period")
	}
	// GetCellValue reads the literal period text without applying display formatting.
	label, err := book.GetCellValue(sageSheet, sagePeriodCell, excelize.Options{RawCellValue: true})
	if err != nil {
		return reportData{}, cellError(sageSheet, sagePeriodCell, "read invoice period: %w", err)
	}
	month, err := parsePeriod(label)
	if err != nil {
		return reportData{}, cellError(sageSheet, sagePeriodCell, "%w", err)
	}
	sales := make(map[string]float64)
	err = visitRows(book, sageSheet, firstSageBodyRow, func(row int, raw []string) error {
		// Group headings, the grand total, and the print footer stop before column C.
		if len(raw) <= sageQuantitySlot {
			return nil
		}
		// Artist subtotals put amounts in B:C. Check the label so a detail row missing D:F still fails sales validation.
		if len(raw) <= sageSalesSlot && strings.HasSuffix(raw[sageArtistSlot], " Totals:") {
			return nil
		}
		suffix := strconv.Itoa(row)
		cell := "B" + suffix
		sku, err := readSKU(book, sageSheet, cell, raw[sageSKUSlot])
		if err != nil || sku == "" {
			return err
		}
		if _, exists := sales[sku]; exists {
			return cellError(sageSheet, cell, "duplicate report SKU %q", sku)
		}
		amount, err := readAmount(book, sageSheet, "D"+suffix, valueAt(raw, sageSalesSlot), clampNegative)
		if err != nil {
			return err
		}
		sales[sku] = amount
		return nil
	})
	if err != nil {
		return reportData{}, err
	}
	return reportData{sales: sales, label: label, month: month}, nil
}

// parsePeriod returns the first day of the full calendar month in a Sage or royalty invoice label.
func parsePeriod(label string) (time.Time, error) {
	match := invoicePeriod.FindStringSubmatch(strings.TrimSpace(label))
	if match == nil {
		return time.Time{}, fmt.Errorf("expected 'Invoices Dated M/D/YYYY to M/D/YYYY', got %q", label)
	}
	const dateLayout = "1/2/2006"
	start, startErr := time.Parse(dateLayout, match[1])
	end, endErr := time.Parse(dateLayout, match[2])
	if startErr != nil || endErr != nil || start.Year() < 1 || start.Day() != 1 || !end.Equal(start.AddDate(0, 1, -1)) {
		return time.Time{}, fmt.Errorf("invoice dates must cover one full calendar month, got %q", label)
	}
	return start, nil
}
