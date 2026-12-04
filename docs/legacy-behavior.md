# Legacy royalty workflow audit

Reviewed the [Python source at `1eb868c`](https://github.com/Fepozopo/biely_shoaf_royalties/tree/1eb868cfbca9a7d2caf1546060f321129be780ed). The tracked files at that revision contain no sample workbooks or artist roster. The README identifies Sage 100 as the report source. The workbook operations use `openpyxl==3.1.5`.

## Inputs and written cells

| Input | Observed behavior |
| --- | --- |
| Artist roster (`.txt`) | Reads UTF-8, uses `splitlines()`, and sorts the list. Each line is used as an exact worksheet name. There is no trimming, BOM removal, blank-line filtering, or deduplication. |
| Royalty template (`.xlsx`) | Uses the named artist sheets. Writes `A3` and processes rows 5 through the last used row, inclusive. A row is skipped only if `A` is `None` (not because it trims to empty). There is no explicit footer boundary. |
| Sage report (`.xlsx`) | Uses the exact sheet name `Sheet1`. Copies the value of `B4` to each named sheet's `A3`, not its formatting. Searches column `C` for SKUs and takes sales from `F` on the matched row. The search can start as early as row 1; it does not explicitly skip headers. |

For each processed royalty row:

| Column | Role |
| --- | --- |
| `A` | SKU; unchanged |
| `B` | Previous balance, obtained with `float(G)` |
| `C` | Matched report sales, or numeric `0` if unmatched |
| `D` | Rate; unchanged. A stored value of `10` means 10%; a stored value of `0.10` is divided by 100 too, even if Excel displays it as `10%`. |
| `E` | Earned: `C * (D / 100)` |
| `F` | Due: `max(0, E - B)` |
| `G` | New balance: `max(0, B - E)` |

The code writes literal calculated values, not formulas, and does not explicitly round. Numeric text can work for `G` through `float`, but text in matched sales or rate cells fails arithmetic. Blank matched sales is not treated as an unmatched SKU. The code opens workbooks without `data_only=True`: formulas in sales, rate, or balance fail arithmetic; a formula in `B4` is copied as an expression and can refer to different cells in the destination workbook. Duplicate artist names repeat all passes. In the calculation pass, the second occurrence uses the first occurrence's newly written `G`, potentially increasing the amount due.

## Ordering and duplicate SKUs

Each artist starts with a report cursor at row 1. The legacy code visits royalty rows in worksheet order. It skips empty report SKU cells and compares the other SKU values after applying Python `str(value).strip()` on both sides. Matching is case-sensitive. Text `001` is not the same as the number `1`; displayed number formatting does not enter the comparison.

For each royalty SKU, the legacy code takes the **first** matching report row at or after the cursor, then moves the cursor to the row after that match. Earlier report rows are unavailable for that artist, including rows skipped when matching a different SKU. A miss writes zero and leaves the cursor unchanged. The next artist can use those same report rows again.

Example: report rows `B:20, A:100, B:30, A:50` and royalty rows `A, B, A, A` give `100, 30, 50, 0`. A different artist with `A, A, B` gets `100, 50, 0`. A sum by SKU, a last-value map, or an independent queue for each SKU would not preserve this behavior. If confirmed as intentional, a report index mapping each SKU to its sorted report row positions and sales can find the first eligible occurrence without rescanning the report, while keeping a single cursor per artist.

## Output and failure modes

The legacy program creates `<previous month name> <year> Royalty.xlsx` in the royalty template's directory. It uses the previous calendar month relative to the machine's local date, not `Sheet1!B4`. The month name comes from the Python process's date locale.

It saves a copy before validating or processing sheets. An existing destination is overwritten without confirmation; if the destination is the same file as an input, the code does not protect it. Updates are saved separately for each artist and each of three passes, so failure can leave an incomplete result. For `N` entries, a successful run loads the royalty workbook `1 + 3N` times and the report `2N` times, and saves `1 + 3N` times. These are source-derived operation counts, not benchmark results. Canceling the first picker attempts to open an empty filename before checking for cancellation; canceling the second still opens the third.

## Verification so far

Generated `.xlsx` fixtures run through the pinned Python dependency verified row-5 and report-row-1 boundaries, blank SKU row skipping, ordered duplicate matching, non-advancing misses, reset between artists, text SKUs with leading zeros, calculations, duplicate artist balance rollover, failure on matched blank sales and formula inputs, and overwrite behavior. A date fixture verified that the copied cell reads back as the same calendar date when the report uses the 1904 date system and the template uses the 1900 date system. A mocked first picker verified the cancellation error; no native dialog was tested.

## Excelize compatibility to check with production-like inputs

- [Excelize cell values](https://xuri.me/excelize/en/cell.html) are returned as strings and are formatted by default. Matching and arithmetic must distinguish raw values from display strings, and value types from formulas. Excel dates may require conversion between the source and destination workbook date systems. The destination style and the data type of `B4` matter.
- Excelize's [formula evaluator](https://xuri.me/excelize/en/cell.html#Calculate%20cell%20value) is not an Excel replacement; for example, it does not support iterative calculation or some array and table formulas. Cached results may be stale or absent. A formula result policy must be agreed before using either.
- Saving [rewrites parts of the XLSX package](https://github.com/qax-os/excelize/blob/master/file.go), so a cell-level update does not imply byte-for-byte preservation. Verify untouched formulas, styles, merged ranges, and any workbook features that matter (for example, tables, charts, pivots, external links, or protection) against representative workbooks with the selected Excelize release. None of these features has been confirmed in the actual inputs.

## Representative workbook review

The local, ignored `sample_files/` directory contains a CRLF UTF-8 roster, an August template, a September Sage report, and the September reference output. The original Python functions, run on a temporary copy of the August template, reproduced all 15 `A3` labels and every `B`, `C`, `E`, `F`, and `G` value for the 368 artist rows in the reference workbook exactly.

- `Sheet1!B4` in the Sage report is plain text: `Invoices Dated  9/1/2026  to  9/30/2026`. The corresponding `A3` cells contain that exact text. All 2,184 nonblank `C` cells are text SKUs with numeric, nonnegative sales in `F`. The report has headers, subtotals, and a footer, but none has a nonblank `C` cell. The numeric and text royalty SKUs have no duplicates across the 15 artist tabs; the report has no duplicates either.
- A lookup by SKU alone, independent of row order, agrees with 365 of 368 sample sales values. It finds three nonzero sales that the cursor skipped solely because those matches were earlier in the report. Another 113 rows have no report SKU and remain zero. There are no sample duplicates to establish how duplicate sales or repeated royalty SKUs should work.
- The sample has integer percentage-point rates (not Excel percentage cells), and matched sales, rates, and starting balances are numeric, not formulas. The September reference keeps sub-cent amounts in the underlying values, although the currency style displays two decimals. The unlisted summary sheet contains 48 formulas, 30 with references to other sheets. Both royalty samples contain cached results for those formulas.
- An isolated Excelize v2.11.1 probe changed one `A3` and one `C5` in a temporary copy. Inspection with openpyxl found only those two cell value changes, no differences in checked cell styles or merged ranges, and the same sheet order. All ZIP member paths, printer-setting links, and summary formulas survived this probe. The 48 summary cells still had cached values; a recalculation-on-open flag does not itself update them. This was a file-level inspection, not a test opening, printing, or recalculating in Microsoft Excel.

## Rebuild decisions and validation

The Go app targets macOS arm64 and Windows arm64/amd64. The user confirmed one full calendar month per Sage report, output naming from that period, refusal to overwrite, order-independent SKU matching with duplicate rejection, and validation rather than guessing when required values are missing, negative, nonnumeric, or formulas. The current app makes one exception: finite negative Sage sales count as zero. The approved lookup now includes the three order-only misses from the September reference. Independent comparison with the Sage report and August balances verified all 368 generated rows: compared to the old output, three `C` and `E` values, one `F` value, and two `G` values changed as expected. Unlisted and untouched cell values and styles, merged ranges, sheet order/state, and the template's package paths were checked. The 48 summary formulas were preserved, and the output requests recalculation when opened in Excel; actual Excel recalculation and printing were not tested.

Five local trials on the same supplied input pair measured a median of 238 ms for Go versus 18,595 ms for the Python workflow on an Apple M4 Max. Both measurements include opening, processing, and saving the workbooks, excluding dialog time, process startup, and setting up disposable input copies. This is a result for the supplied workbook pair, not a general speedup guarantee.

See [the README](../README.md) for the workflow, new rules, supported architecture builds, and desktop verification limits.
