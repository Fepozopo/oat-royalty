package royalty

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const quarterDueSlot = 5 // Column F in the copied royalty table.

// readQuarterTable returns A:G through the last populated row and the artist's amount due.
// A saved total takes precedence over a sum of the existing SKU amounts.
func readQuarterTable(book *excelize.File, sheet string) ([][]string, float64, error) {
	var rows [][]string
	footer := 0
	if err := visitRows(book, sheet, 1, func(row int, raw []string) error {
		raw = raw[:min(len(raw), len(quarterTableCols))]
		for len(raw) > 0 && raw[len(raw)-1] == "" {
			raw = raw[:len(raw)-1]
		}
		if len(raw) == 0 {
			return nil
		}
		// Keep internal blank rows, but don't append a print area's empty tail to the artist's table.
		for len(rows) < row {
			rows = append(rows, nil)
		}
		rows[row-1] = raw
		if row >= firstRoyaltyRow && strings.EqualFold(strings.TrimSpace(raw[0]), totalsLabel) {
			if footer != 0 {
				return cellError(sheet, "A"+strconv.Itoa(row), "duplicate %s row", totalsLabel)
			}
			footer = row
		}
		return nil
	}); err != nil {
		return nil, 0, err
	}
	if footer != 0 {
		if raw := valueAt(rows[footer-1], quarterDueSlot); raw != "" {
			due, err := quarterDueValue(book, sheet, footer, raw)
			return rows, due, err
		}
	}
	var due float64
	for i, row := range rows {
		if i+1 < firstRoyaltyRow || i+1 == footer || strings.TrimSpace(valueAt(row, royaltySKUSlot)) == "" {
			continue
		}
		amount, err := quarterDueValue(book, sheet, i+1, valueAt(row, quarterDueSlot))
		if err != nil {
			return nil, 0, err
		}
		due += amount
	}
	return rows, due, nil
}

// quarterDueValue reads the stored numeric value for a royalty due cell. A truly blank cell contributes zero.
func quarterDueValue(book *excelize.File, sheet string, row int, raw string) (float64, error) {
	cell := string(quarterTableCols[quarterDueSlot]) + strconv.Itoa(row)
	if raw == "" {
		// An uncached formula isn't the same as a blank cell: treating it as zero would understate the payment.
		formula, err := book.GetCellFormula(sheet, cell)
		if err != nil {
			return 0, cellError(sheet, cell, "read royalty due formula: %w", err)
		}
		if formula == "" {
			return 0, nil
		}
	} else {
		// GetCellType distinguishes a stored number (including a numeric formula cache) from numeric-looking text.
		kind, err := book.GetCellType(sheet, cell)
		if err != nil {
			return 0, cellError(sheet, cell, "read royalty due type: %w", err)
		}
		if kind == excelize.CellTypeNumber || kind == excelize.CellTypeUnset {
			if amount, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(amount) && !math.IsInf(amount, 0) {
				return amount, nil
			}
		}
	}
	return 0, cellError(sheet, cell, "expected a stored numeric royalty due amount")
}

// copyTable appends the artist's source rows at offset and expands widths to fit this month.
// It returns the number of rows copied and the amount due without recalculating the table.
func (m *quarterMonth) copyTable(dst *excelize.File, artist string, offset int, widths *[len(quarterTableCols)]float64) (int, float64, error) {
	sheet := m.artistSheet[artist]
	rows, due, err := readQuarterTable(m.book, sheet)
	if err != nil {
		return 0, 0, err
	}
	if offset+len(rows) > excelize.TotalRows {
		return 0, 0, fmt.Errorf("stacked tables exceed Excel's row limit")
	}
	for i, column := range quarterTableCols {
		// GetColWidth includes inherited defaults, which are needed when deciding the final sheet width.
		width, err := m.book.GetColWidth(sheet, string(column))
		if err != nil {
			return 0, 0, fmt.Errorf("read column %c width: %w", column, err)
		}
		widths[i] = max(widths[i], width)
	}
	for i, row := range rows {
		source, target := strconv.Itoa(i+1), strconv.Itoa(i+offset+1)
		// Carry heading and detail row heights so wrapped text can still fit after stacking.
		height, err := m.book.GetRowHeight(sheet, i+1)
		if err != nil {
			return 0, 0, fmt.Errorf("read row %s height: %w", source, err)
		}
		if err := dst.SetRowHeight(artist, i+offset+1, height); err != nil {
			return 0, 0, fmt.Errorf("set row %s height: %w", target, err)
		}
		for j, column := range quarterTableCols {
			if err := m.copyTableCell(dst, sheet, artist, string(column)+source, string(column)+target, valueAt(row, j)); err != nil {
				return 0, 0, err
			}
		}
	}
	return len(rows), due, copyQuarterMerges(m.book, dst, sheet, artist, offset, len(rows))
}

// copyTableCell writes the stored value and maps its format into the destination workbook's style table.
func (m *quarterMonth) copyTableCell(dst *excelize.File, sheet, artist, source, target, raw string) error {
	if raw != "" {
		// Copy the value, not the expression: references in formulas would point to the wrong rows after stacking.
		kind, err := m.book.GetCellType(sheet, source)
		if err != nil {
			return cellError(sheet, source, "read value type: %w", err)
		}
		switch kind {
		case excelize.CellTypeUnset, excelize.CellTypeNumber:
			// SetCellDefault writes a raw numeric value without rounding it through display formatting.
			err = dst.SetCellDefault(artist, target, raw)
		case excelize.CellTypeBool:
			err = dst.SetCellBool(artist, target, raw == "1")
		default:
			// SetCellStr keeps string SKUs with leading zeros from turning into numbers.
			err = dst.SetCellStr(artist, target, raw)
		}
		if err != nil {
			return cellError(artist, target, "copy value: %w", err)
		}
	}
	// Style IDs are scoped to one XLSX. Import each style once per source, even on styled blank cells.
	id, err := m.book.GetCellStyle(sheet, source)
	if err != nil {
		return cellError(sheet, source, "read style ID: %w", err)
	}
	if id == 0 {
		return nil
	}
	styleID, ok := m.styles[id]
	if !ok {
		style, err := m.book.GetStyle(id)
		if err != nil {
			return cellError(sheet, source, "read style: %w", err)
		}
		styleID, err = dst.NewStyle(style)
		if err != nil {
			return cellError(artist, target, "import style: %w", err)
		}
		m.styles[id] = styleID
	}
	if err := dst.SetCellStyle(artist, target, target, styleID); err != nil {
		return cellError(artist, target, "apply copied style: %w", err)
	}
	return nil
}

// copyQuarterMerges translates merges within the copied table to their new positions.
func copyQuarterMerges(src, dst *excelize.File, sheet, artist string, offset, rows int) error {
	// GetMergeCells reads coordinates only; values were already copied from the anchors.
	merges, err := src.GetMergeCells(sheet, true)
	if err != nil {
		return fmt.Errorf("read merged ranges: %w", err)
	}
	for _, merge := range merges {
		first, last := merge.GetStartAxis(), merge.GetEndAxis()
		c1, r1, startErr := excelize.CellNameToCoordinates(first)
		c2, r2, endErr := excelize.CellNameToCoordinates(last)
		if startErr != nil || endErr != nil {
			return fmt.Errorf("invalid merged range %s:%s", first, last)
		}
		if c2 > len(quarterTableCols) || r2 > rows {
			continue
		}
		// Column indexes and shifted rows are known to be in bounds for the destination table.
		start := string(quarterTableCols[c1-1]) + strconv.Itoa(r1+offset)
		end := string(quarterTableCols[c2-1]) + strconv.Itoa(r2+offset)
		if err := dst.MergeCell(artist, start, end); err != nil {
			return fmt.Errorf("copy merged range %s:%s: %w", start, end, err)
		}
	}
	return nil
}
