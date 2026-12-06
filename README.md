# Oat Royalty

A desktop app that updates a royalty workbook from a monthly Sage 100 report or combines three monthly royalty workbooks into a quarterly report. It uses a Gio window and native file pickers.

## Run it

Double-click **oat_royalty.app** on Apple silicon or the `.exe` for your Windows architecture, then choose a report:

- **Generate monthly royalty:** Enter or browse for the UTF-8 artist text file (`.txt`), the previous royalty report (`.xlsx`), and the current Sage report (`.xlsx`). Click **Generate Report**. The report is saved beside the previous royalty report and named `YYYYMM-Royalty.xlsx` for the Sage report month, for example **202609-Royalty.xlsx**.
- **Generate quarterly:** Enter or browse for three monthly royalty workbooks (`.xlsx`) in any order, then click **Generate Quarterly**. Use one workbook per month of a complete calendar quarter, for example July, August, and September 2026. The app sorts by the invoice dates inside the workbooks, not their filenames. It saves the report beside the earliest month's workbook as `YYYYQn-Royalty.xlsx`, for example **2026Q3-Royalty.xlsx**.

Click **Back to reports** to return to the report chooser. Selecting a report again starts a fresh form and does not affect files already saved. Back is unavailable while a file picker is open or a report action is in progress.

Canceling a picker leaves its field unchanged. After a successful save, click **Open report** to open the workbook in your default spreadsheet app or **Show in folder** to select it in Finder or File Explorer. The output path stays visible if either action fails.

### App updates

At startup, the app checks [GitHub Releases](https://github.com/Fepozopo/oat-royalty/releases). A popup shows your installed version and the new version only when an update is available for your platform. Choose **Download and install** to update and restart, or **Not now** to dismiss the popup until the next launch. You can generate reports while the check runs or when offline.

The updater verifies the release asset's SHA-256 digest before replacing the `.app` or `.exe` in place. Keep the app in a writable folder on a local drive (swap-capable on macOS; use NTFS on Windows), and quit any other copies before updating. Gatekeeper may still block an ad-hoc-signed macOS bundle, and SmartScreen may warn about an unsigned Windows executable.

On Windows, the updater gives the app 5 seconds to close normally. If it is still running, the updater force quits it automatically and waits for it to exit before replacing the executable.

The app never modifies the inputs or replaces a file that already has the output name. Output publication requires a destination supporting hard links, such as local APFS or NTFS. If a network, removable, or synced folder cannot publish the file, try a local folder with a copy of the template.

## Quarterly workbook rules

- Each artist gets one uppercase tab containing the original monthly tables in order, with two blank rows between tables. If an artist has no tab for a month, that table is skipped and the quarterly summary reports `$0.00` for that month.
- The first tab, `SUMMARY`, lists each artist's monthly royalties due, their quarterly total, and the grand total. It uses the amount due in column `F` of each artist's `TOTALS` row. If that total is missing, it sums the existing column `F` amounts on the artist's SKU rows. The summary contains numbers, not formulas.

## Monthly workbook rules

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

### Publish a release manually

1. Set [`internal/update/VERSION`](internal/update/VERSION) to the release's `MAJOR.MINOR.PATCH` version, for example `0.1.0`. Commit it and tag that commit `v0.1.0`. The build embeds this version, and the macOS packaging target also writes it into the bundle metadata.
2. Build the tagged source on Apple silicon with `make package-darwin windows`. In GitHub repository settings, enable [immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases) before publishing.
3. Create a draft release for the tag and attach `oat_royalty-darwin-arm64.zip`, `oat_royalty-arm64.exe`, and `oat_royalty-amd64.exe` from `dist/` without renaming them. Publish it as the latest stable release. GitHub supplies each asset's SHA-256 digest; no separate checksum or release-signing key is needed.

## Change the Sage format

[`internal/royalty/sage.go`](internal/royalty/sage.go) owns the exported sheet name, detail columns, period grammar, and conversion to `reportData` (a period plus a `map[string]float64` of sales). For a replacement Sage export, change that reader and its fixture tests. The royalty calculations in [`internal/royalty/royalty.go`](internal/royalty/royalty.go) use that map and don’t depend on Sage’s layout. Both workbooks are opened once; the processed copy is written once.

## Project layout

- [`cmd/oat-royalty`](cmd/oat-royalty) starts Gio and handles process exit.
- [`internal/desktop`](internal/desktop) owns the Gio window, form, native file pickers, and UI tests.
- [`internal/update`](internal/update) owns the embedded version, GitHub release check, and platform installers.
- [`internal/royalty`](internal/royalty) generates workbooks without depending on the desktop UI.

Use `encoding/json/v2` for JSON encoding and decoding in Go, not the legacy `encoding/json` package.

## Tests and limitations

- Run `go test ./...` on macOS with Cgo or on Windows. The UI tests check the report forms' controls without opening a window, and processing tests use generated workbooks. The processing tests can also run on a headless Go environment with `go test ./internal/royalty`.
- Windows builds can be cross-compiled, but have not been run on Windows. Microsoft Excel was unavailable for visual and print checks.
