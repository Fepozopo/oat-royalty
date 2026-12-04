# Oat Royalty

A double-click desktop app that updates a royalty workbook from a monthly Sage 100 report. It uses native file pickers and alerts; it does not start a terminal or a shell.

## Run it

1. Double-click **Oat Royalty.app** on Apple silicon or the `.exe` for your Windows architecture.
2. Select the UTF-8 artist roster (`.txt`), the royalty template (`.xlsx`), and the Sage report (`.xlsx`), in that order.
3. On success, the app shows the full output path. The filename comes from the report month, for example **September 2026 Royalty.xlsx**. It is saved beside the template. Errors are shown in a native alert; canceling any picker ends the run without writing an output.

The app never modifies the inputs or replaces a file that already has the output name. Output publication requires a destination supporting hard links, such as local APFS or NTFS. If a network, removable, or synced folder cannot publish the file, try a local folder with a copy of the template.

## Workbook rules

- The roster contains one exact worksheet name per line. UTF-8 BOM, CRLF, and LF are accepted. Blank lines are ignored; duplicate names and missing sheets are errors.
- The current Sage export uses `Sheet1!B4` for `Invoices Dated M/D/YYYY to M/D/YYYY`. The dates must cover one full calendar month. The original label is copied to `A3` on each listed sheet.
- Sage detail starts after the first eight rows. A populated SKU in column `C` identifies a detail row, and column `F` holds its sales. Headers and subtotals without a SKU are ignored. Royalty detail starts at row 5; rows without a SKU in `A` are unchanged.
- Sales match by SKU regardless of row order. The match is case-sensitive and trims whitespace. Plain text `42` and numeric `42` match, but text `042` is distinct. An unmatched SKU gets zero sales. Duplicate SKUs in Sage or anywhere across the listed royalty sheets stop the run so sales aren’t counted twice.
- Sage sales, the royalty rate (`D`), and the starting balance (`G`) must be finite numeric cells, not formulas, blanks, or numeric text. Negative Sage sales count as zero; negative royalty rates and starting balances still stop the run. A rate stored as `10` means 10%; Excel percentage formatting is not interpreted. Each row writes old `G` to `B`, sales to `C`, earned to `E` (`sales × (rate / 100)`), due to `F` (`max(0, earned − balance)`), and remaining balance to `G` (`max(0, balance − earned)`). Detail cells in `A:G` must not be merged.
- Calculations use `float64` without currency rounding. The workbook can display two decimals while keeping sub-cent amounts, subject to Excelize’s automatic output precision (up to 15 significant digits).

## Build and package

Install **Go 1.27.4 or later** and GNU Make. Run the [Makefile](Makefile) targets from the repository root in a POSIX shell (for example, MSYS2 on Windows). Builds go in `dist/`. On an Apple silicon Mac with the prerequisites below, `make` builds all three architectures. Excelize is the only direct Go dependency; no Excel installation or third-party GUI or dialog library is required to run the app.

### macOS arm64

Build on an Apple silicon Mac with Xcode or its command-line tools installed. The bundle targets macOS 13 Ventura or later, per [Go 1.27’s minimum](https://go.dev/doc/go1.27#darwin).

- `make darwin-arm64` builds and ad-hoc signs `dist/Oat Royalty.app`. Open the `.app` in Finder, not the binary inside it.
- `make package-darwin` also creates `dist/Oat Royalty-darwin-arm64.zip`. The ad-hoc signature is for local use; for downloading on other machines, sign with a Developer ID and notarize before distribution.

### Windows arm64 and amd64

The standalone executables can be cross-built with no C compiler. Target Windows 11 for distribution; the [Go runtime also supports Windows 10](https://go.dev/wiki/MinimumRequirements#windows), but Windows versions have not been runtime-tested.

- `make windows-arm64` builds `dist/Oat Royalty-arm64.exe`.
- `make windows-amd64` builds `dist/Oat Royalty-amd64.exe`.
- `make windows` builds both.

Distribute the correct `.exe` as-is or in a ZIP. `-H=windowsgui` sets the PE GUI subsystem; during use, the executable calls Windows dialogs directly, not PowerShell or Command Prompt. Unsigned downloads may trigger Windows SmartScreen.

## Change the Sage format

[`internal/royalty/sage.go`](internal/royalty/sage.go) owns the exported sheet name, detail columns, period grammar, and conversion to `reportData` (a period plus a `map[string]float64` of sales). For a replacement Sage export, change that reader and its fixture tests. The royalty calculations in [`internal/royalty/royalty.go`](internal/royalty/royalty.go) use that map and don’t depend on Sage’s layout. [`cmd/oat-royalty`](cmd/oat-royalty) owns startup and the native UI. Both workbooks are opened once; the processed copy is written once.

## Tests and limitations

- Run `go test ./...` on macOS with Cgo or on Windows. The tests use generated workbooks and mock only the file pickers. The processing tests can also run on a headless Go environment with `go test ./internal/royalty`.
- The August/September sample run verified all 368 calculation rows, including three sales the legacy cursor skipped. It retained cell styles, merged ranges, print-setting package entries, and all 48 summary formulas in file inspection. Excelize does not guarantee identical round-tripping for every Excel feature. Excel is asked to recalculate on open: previews or readers that only show cached formula results may still display old summary totals.
- Launch Services opened the macOS app and its first AppKit picker with no terminal attached on macOS 27.2.1 arm64. Native selection and alert interactions were not driven because GUI automation permission was unavailable. The Windows binaries were checked for the correct architectures and GUI subsystem, but weren’t run on Windows. Microsoft Excel was unavailable for visual, print, and recalculation checks.
- On the supplied workbook pair (15 artist sheets, 2,184 Sage SKU rows), median end-to-end processing time over five local runs was **0.24 s in Go vs. 18.59 s in Python** on an M4 Max. This excludes dialogs, build and interpreter startup, and fixture copying. It measures the complete processors on this sample, not the SKU lookup in isolation.

See [the legacy and sample audit](docs/legacy-behavior.md) for source findings and compatibility details.
