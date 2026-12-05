package royalty

import (
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// writeQuarterSummary appends SUMMARY with a block per artist and a grand total.
// The names and monthly amounts share the artist-tab order; every amount is written as a number, not a formula.
func writeQuarterSummary(book *excelize.File, quarter string, start time.Time, artists []string, dues [][monthsPerQuarter]float64) error {
	// NewSheet appends the summary after all artist worksheets.
	if _, err := book.NewSheet(summarySheet); err != nil {
		return err
	}
	for i, width := range [...]float64{22, 17, 18} {
		column := string('A' + rune(i))
		// Allow enough room to display labels and currency values without truncation.
		if err := book.SetColWidth(summarySheet, column, column, width); err != nil {
			return err
		}
	}
	// Register the money and emphasis styles once; display cents without rounding the stored amounts.
	currency := `"$"#,##0.00`
	moneyStyle, err := book.NewStyle(&excelize.Style{CustomNumFmt: &currency})
	if err != nil {
		return err
	}
	artistStyle, err := book.NewStyle(&excelize.Style{Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFC000"}}})
	if err != nil {
		return err
	}
	bold := &excelize.Font{Bold: true}
	titleStyle, err := book.NewStyle(&excelize.Style{Font: bold})
	if err != nil {
		return err
	}
	totalStyle, err := book.NewStyle(&excelize.Style{Font: bold, CustomNumFmt: &currency})
	if err != nil {
		return err
	}
	if err := book.SetColStyle(summarySheet, "C", moneyStyle); err != nil {
		return err
	}
	if err := book.SetCellStr(summarySheet, "A1", quarter+" Oatmeal Studios royalty payments due"); err != nil {
		return err
	}
	if err := book.SetCellStyle(summarySheet, "A1", "A1", titleStyle); err != nil {
		return err
	}

	var monthLabels [monthsPerQuarter]string
	for i := range monthLabels {
		monthLabels[i] = strings.ToUpper(start.AddDate(0, i, 0).Format("Jan"))
	}
	const firstArtistRow = 4
	row := firstArtistRow
	var grand float64
	for i, artist := range artists {
		nameCell := "A" + strconv.Itoa(row)
		if err := book.SetCellStr(summarySheet, nameCell, artist); err != nil {
			return err
		}
		if err := book.SetCellStyle(summarySheet, nameCell, nameCell, artistStyle); err != nil {
			return err
		}
		var total float64
		for j, label := range monthLabels {
			if err := book.SetCellStr(summarySheet, "B"+strconv.Itoa(row), label); err != nil {
				return err
			}
			if err := writeAmounts(book, summarySheet, row, "C", dues[i][j:j+1]); err != nil {
				return err
			}
			total += dues[i][j]
			row++
		}
		if err := writeQuarterTotal(book, row, "TTL DUE", total, totalStyle); err != nil {
			return err
		}
		grand += total
		row += 1 + quarterGapRows
	}
	return writeQuarterTotal(book, row, "GRAND TOTAL", grand, totalStyle)
}

// writeQuarterTotal writes and emphasizes a total label in B and its amount in C.
func writeQuarterTotal(book *excelize.File, row int, label string, amount float64, style int) error {
	suffix := strconv.Itoa(row)
	if err := book.SetCellStr(summarySheet, "B"+suffix, label); err != nil {
		return err
	}
	if err := writeAmounts(book, summarySheet, row, "C", []float64{amount}); err != nil {
		return err
	}
	return book.SetCellStyle(summarySheet, "B"+suffix, "C"+suffix, style)
}
