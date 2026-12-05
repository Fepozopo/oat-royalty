# Oat Royalty

A double-click desktop app that updates a royalty workbook from a monthly Sage 100 report. It uses a Gio window and native file pickers; it does not start a terminal or a shell.

## Run it

1. Double-click **oat_royalty.app** on Apple silicon or the `.exe` for your Windows architecture.
2. Enter or browse for the UTF-8 artist text file (`.txt`), the previous royalty report (`.xlsx`), and the current Sage report (`.xlsx`) in any order. Canceling a picker leaves its field unchanged.
3. Click **Generate Report** once all three paths are filled in. The app shows the output path or an error in the same window. The report is saved beside the previous royalty report and named for the Sage report month, for example **September 2026 Royalty.xlsx**.

The app never modifies the inputs or replaces a file that already has the output name. Output publication requires a destination supporting hard links, such as local APFS or NTFS. If a network, removable, or synced folder cannot publish the file, try a local folder with a copy of the template.

## Workbook rules

- The roster contains one exact worksheet name per line. UTF-8 BOM, CRLF, and LF are accepted. Blank lines are ignored; duplicate names and missing sheets are errors.
- The custom Sage export uses `Sheet1!B1` for `Invoices Dated M/D/YYYY to M/D/YYYY`. The dates must cover one full calendar month. The original label is copied to `A3` on each listed sheet. The previous Sage export layout is no longer supported.
- After the first two rows, Sage detail uses column `B` for SKUs and column `D` for net sales, regardless of the shifted column headings. Artist headings, subtotals, the grand total, and the print footer are ignored. The report's royalty rate and amount are not used. Royalty template detail starts at row 5; rows without a SKU in `A` are unchanged.
- Sales match by SKU regardless of row order. The match is case-sensitive and trims whitespace. Plain text `42` and numeric `42` match, but text `042` is distinct. An unmatched SKU gets zero sales. Duplicate SKUs in Sage or anywhere across the listed royalty sheets stop the run so sales aren’t counted twice.
- Sage sales, the royalty rate (`D`), and the starting balance (`G`) must be finite numeric cells, not formulas, blanks, or numeric text. Negative Sage sales count as zero; negative royalty rates and starting balances still stop the run. A rate stored as `10` means 10%; Excel percentage formatting is not interpreted. Each row writes old `G` to `B`, sales to `C`, earned to `E` (`sales × (rate / 100)`), due to `F` (`max(0, earned − balance)`), and remaining balance to `G` (`max(0, balance − earned)`). Detail cells in `A:G` must not be merged.
- Each artist sheet gets a `TOTALS` row summing the detail values in `B`, `C`, `E`, `F`, and `G`; the rate in `D` stays blank. If a `TOTALS` label already exists in column `A` below the detail, that row is updated in place. Otherwise, leave `A:G` of the row immediately below the last SKU unmerged and empty so the app can add the totals without overwriting other data.
- Each roster sheet’s full artist name in `A2` must match exactly one name in `SUMMARY` column `A` starting at row 3. Capitalization and extra whitespace are ignored, so `MARK PARISI` matches `Mark Parisi`. Missing or duplicate matches stop the run. No extra mapping column is needed.
- `SUMMARY` shows each artist’s earned amount, reduction in advances (earned minus due), and amount paid (due) in `B:D`. Its `TOTALS` row sums those columns. Artist and Summary totals are stored as numbers, not formulas; editing detail amounts in Excel does not recalculate them.
- Calculations use `float64` without currency rounding. The workbook can display two decimals while keeping sub-cent amounts, subject to Excelize’s automatic output precision (up to 15 significant digits).

## Build and package

Install **Go 1.27.4 or later** and GNU Make. Run the [Makefile](Makefile) targets from the repository root in a POSIX shell (for example, MSYS2 on Windows). Builds go in `dist/`. On an Apple silicon Mac with the prerequisites below, `make` builds all three targets. Gio and Excelize are built into the app; users do not need to install them or Excel separately.

### macOS arm64

Build on an Apple silicon Mac with Xcode or its command-line tools installed. The bundle targets macOS 13 Ventura or later, per [Go 1.27’s minimum](https://go.dev/doc/go1.27#darwin).

- `make darwin-arm64` builds and ad-hoc signs `dist/oat_royalty.app`. Open the `.app` in Finder, not the binary inside it.
- `make package-darwin` also creates `dist/oat_royalty-darwin-arm64.zip`. The ad-hoc signature is for local use; for downloading on other machines, sign with a Developer ID and notarize before distribution.

### Windows arm64 and amd64

The standalone executables can be cross-built with no C compiler. Target Windows 11 for distribution; the [Go runtime also supports Windows 10](https://go.dev/wiki/MinimumRequirements#windows), but Windows versions have not been runtime-tested.

- `make windows-arm64` builds `dist/oat_royalty-arm64.exe`.
- `make windows-amd64` builds `dist/oat_royalty-amd64.exe`.
- `make windows` builds both.

Distribute the correct `.exe` as-is or in a ZIP. `-H=windowsgui` sets the PE GUI subsystem; during use, the executable calls Windows dialogs directly, not PowerShell or Command Prompt. Unsigned downloads may trigger Windows SmartScreen.

## Change the Sage format

[`internal/royalty/sage.go`](internal/royalty/sage.go) owns the exported sheet name, detail columns, period grammar, and conversion to `reportData` (a period plus a `map[string]float64` of sales). For a replacement Sage export, change that reader and its fixture tests. The royalty calculations in [`internal/royalty/royalty.go`](internal/royalty/royalty.go) use that map and don’t depend on Sage’s layout. Both workbooks are opened once; the processed copy is written once.

## Project layout

- [`cmd/oat-royalty`](cmd/oat-royalty) starts Gio and handles process exit.
- [`internal/desktop`](internal/desktop) owns the Gio window, form, native file pickers, and UI tests.
- [`internal/royalty`](internal/royalty) generates workbooks without depending on the desktop UI.

## Tests and limitations

- Run `go test ./...` on macOS with Cgo or on Windows. The UI test checks the Generate Report button without opening a window, and processing tests use generated workbooks. The processing tests can also run on a headless Go environment with `go test ./internal/royalty`.
- The historical August/September run with the previous Sage layout verified all 368 calculation rows, including three sales the legacy cursor skipped. File inspection verified cell styles, merged ranges, and print-setting package entries. Excelize does not guarantee identical round-tripping for every Excel feature.
- Windows builds can be cross-compiled, but have not been run on Windows. Microsoft Excel was unavailable for visual and print checks.
- On the historical workbook pair (15 artist sheets, 2,184 Sage SKU rows), median end-to-end processing time over five local runs was **0.24 s in Go vs. 18.59 s in Python** on an M4 Max. This excludes dialogs, build and interpreter startup, and fixture copying. It measures the complete processors on this sample, not the SKU lookup in isolation.

See [the legacy and sample audit](docs/legacy-behavior.md) for source findings and compatibility details.
