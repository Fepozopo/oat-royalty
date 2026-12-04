package royalty

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// visitRows passes each populated physical row from first onward to visit with its one-based index.
func visitRows(book *excelize.File, sheet string, first int, visit func(int, []string) error) (err error) {
	// Rows streams the sheet, and Columns reads stored cells without filling merged ranges from their anchors.
	rows, err := book.Rows(sheet)
	if err != nil {
		return fmt.Errorf("read worksheet %q: %w", sheet, err)
	}
	defer func() {
		// Close releases any spool file used by the iterator and reports deferred read errors.
		if closeErr := rows.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("read worksheet %q: %w", sheet, closeErr))
		}
	}()
	for n := 1; rows.Next(); n++ {
		cols, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return fmt.Errorf("read worksheet %q row %d: %w", sheet, n, err)
		}
		if n >= first && len(cols) != 0 {
			if err := visit(n, cols); err != nil {
				return err
			}
		}
	}
	return nil
}

// valueAt returns the stored value at a zero-based column, or an empty string for an absent cell.
func valueAt(row []string, column int) string {
	if column >= len(row) {
		return ""
	}
	return row[column]
}

// literalType returns the stored Excel cell type, rejecting formulas rather than trusting their cached results.
func literalType(book *excelize.File, sheet, cell string) (excelize.CellType, error) {
	// GetCellFormula checks the expression separately because a formula's saved result can have a numeric type.
	formula, err := book.GetCellFormula(sheet, cell)
	if err != nil {
		return 0, cellError(sheet, cell, "read formula: %w", err)
	}
	if formula != "" {
		return 0, cellError(sheet, cell, "expected a literal value, not a formula")
	}
	// GetCellType identifies text, number, and other values independently of an Excel number format.
	kind, err := book.GetCellType(sheet, cell)
	if err != nil {
		return 0, cellError(sheet, cell, "read cell type: %w", err)
	}
	if kind == excelize.CellTypeFormula {
		return 0, cellError(sheet, cell, "expected a literal value, not a formula")
	}
	return kind, nil
}

// readSKU converts a text or numeric literal into a case-sensitive lookup key; blank means no detail row.
func readSKU(book *excelize.File, sheet, cell, raw string) (string, error) {
	kind, err := literalType(book, sheet, cell)
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", nil
	}
	switch kind {
	case excelize.CellTypeSharedString, excelize.CellTypeInlineString:
		return key, nil
	case excelize.CellTypeNumber, excelize.CellTypeUnset:
		// Normalize Excel's numeric serialization, but leave literal text (including leading zeros) alone.
		n, err := strconv.ParseFloat(key, 64)
		if err == nil && !math.IsInf(n, 0) && !math.IsNaN(n) {
			return strconv.FormatFloat(n, 'f', -1, 64), nil
		}
	}
	return "", cellError(sheet, cell, "expected a text or numeric SKU")
}

const (
	rejectNegative = false
	clampNegative  = true
)

// readAmount reads a finite numeric literal from the given cell's raw value.
// If clamp is true, it returns zero for negative amounts; otherwise it rejects them.
func readAmount(book *excelize.File, sheet, cell, raw string, clamp bool) (float64, error) {
	kind, err := literalType(book, sheet, cell)
	if err != nil {
		return 0, err
	}
	if kind == excelize.CellTypeNumber || kind == excelize.CellTypeUnset {
		n, err := strconv.ParseFloat(raw, 64)
		if err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			if clamp {
				return max(0, n), nil
			}
			if n >= 0 {
				return n, nil
			}
		}
	}
	if clamp {
		return 0, cellError(sheet, cell, "expected a finite number")
	}
	return 0, cellError(sheet, cell, "expected a nonnegative number")
}

// cellError adds the worksheet and cell coordinates to an Excel input or update error.
func cellError(sheet, cell, format string, args ...any) error {
	return fmt.Errorf("%q!%s: %w", sheet, cell, fmt.Errorf(format, args...))
}
