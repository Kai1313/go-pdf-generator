# TASKS.md — Implementation Checklist

## Phase 1: Project Setup & Infrastructure
- [x] Initialize Go repository and folder structure (`/cmd/server`, `/internal/handler`, `/internal/renderer`, `/internal/middleware`, `/internal/model`).
- [x] Add configuration loader via environment variables (`PORT`, `API_KEY`, `MAX_CONCURRENT_JOBS`, `MAX_BODY_MB`, `LOG_LEVEL`, `TMP_DIR`).
- [x] Implement structured JSON logging (`log/slog`) with request ID, payload size, row count, and render duration.
- [x] Create `GET /health` endpoint.
- [x] Create multi-stage `Dockerfile` and `docker-compose.yml` for local testing and production deployment.

## Phase 2: HTTP Layer, Security & Streaming
- [x] Implement `X-API-Key` authentication middleware.
- [x] Implement Gzip decompression middleware (inspects `Content-Encoding: gzip`, wraps `r.Body` with `gzip.NewReader`, enforces max decompressed byte limit via `io.LimitReader`).
- [x] Implement concurrency limiter middleware using a semaphore channel (returns `503` if all worker slots are occupied).
- [x] Build streaming JSON parser using `json.NewDecoder` that supports template selection, direct O(1) streaming, and temp-file spooling when `data`/`model` precedes `template`/metadata.

## Phase 3: Templated PDF Renderer (`fpdf`)
- [x] Create compiled Go template registry (`internal/renderer`) supporting per-template font/layout config (core `Helvetica` CP1252 default, optional UTF-8 `.ttf` font path).
- [x] Implement `subsidiary_ledger_mu` template:
  - [x] Configure page setup (A4/A3 Landscape/Portrait, margins, `SplitLines`/`SplitText` wrapping).
  - [x] Implement Page-1 header (logo, title, `Period`, `Slip`), repeating 2-row `MU`/`IDR` table headers on page splits, and `Page X of {nb}` footer.
  - [x] Implement `(nm_acc, no_acc4)` grouping, `key == 0` initial balance logic, and per-account subtotals.
  - [x] Implement exact accumulation using `shopspring/decimal` and accounting `(amount)` formatting.
- [x] Switch routing to unified `POST /api/v1/reports` with `"template"` envelope, `"data"`/`"model"` alias, `"disposition"`, and `"output_filename"`.

## Phase 4: Documentation & API Contract
- [x] Add standalone `README.md` with setup, environment variables, template registry overview, and `curl` / gzip request examples.

## Phase 5: Testing, Benchmarking & Container Verification
- [x] Write unit tests verifying `decimal` math, group breaks, template registry, out-of-order JSON spooling, and CP1252 `SplitLines` wrapping.
- [x] Generate/run synthetic 50,000-row & 100,000-row benchmarks and verify render time (`< 15s` for 50k rows) + peak RAM using `pprof`.
- [x] Verify multi-stage `Dockerfile` build.

## Phase 6: Headless Multi-Report Starter Architecture
- [x] Rename Go module and project references to `github.com/Kai1313/go-pdf-generator`, and add `TEMPLATES_DIR` config (`./templates`).
- [x] Implement panic-recovery middleware returning `500` JSON with `slog` stack trace logging.
- [x] Extract shared PDF helpers into `internal/pdfkit` (page setup, wrapping, base64 logo decoding, header/footer, decimal/accounting/date formatting) and refactor `subsidiary_ledger_mu` to reuse them.
- [x] Extend template registry and HTTP layer for dual modes (`stream` `TemplateJob` and `document` `DocumentJob`), `GET /api/v1/templates`, and `POST /api/v1/reports/{template}` fallback.
- [x] Implement declarative JSON table template engine loaded & validated at startup from `TEMPLATES_DIR`.
- [x] Implement compiled `DocumentJob` starter template (`invoice`) for nested multi-section payloads.
- [x] Update `Dockerfile`, `docker-compose.yml`, `README.md`, and add `docs/ADDING_TEMPLATES.md`.
- [x] Add unit tests for panic recovery, template discovery, URL `{template}` fallback, declarative JSON table rendering, and `invoice` document rendering; run `go vet`, `go test`, and `go build`.

## Subsidiary Ledger default variant
- [x] Implement `subsidiary_ledger` template (11 columns, EU format, skip zero rows, per-account running balance and subtotal) with tests.
- [x] App side: route default blade to this template (`ReportController@subsidiaryLedger`).

## GL(PPN) VS Transaction
- [x] Add compiled `gl_ppn_vs_transaction` template (5 columns, per-row diff, total of all diffs, empty message) with tests.
- [x] App side: route `generalLadger` PDF to this template; verify in browser.

## PAV Outstanding
- [x] Add compiled `pav_outstanding_detail` (14 cols) and `pav_outstanding_summary` (11 cols) templates with totals, wrapped text cells, empty message, and tests.
- [x] App side: route `pavOutstandingReport` PDF (detail + summary) to these templates.
- [x] Verify in browser against Excel totals.

## Sales Report
- [x] Add compiled `sales_report_detail` (26 cols, A3) and `sales_report_summary` (18 cols) templates with totals, wrapped cells, empty message, and tests.
- [x] App side: route `salesReportByDetail` / `salesReportBySummary` PDF to these templates.
- [x] Verify in browser against Excel (row count, Grandtotal sums).
- [x] Decide: `salesReportByDetail` calls summary when `reportType == 'salesdetail'` (see notes in plan).

## Slip Report
- [x] Add compiled `slip_report` template (13 cols, per-slip page group, running balance, Saldo Awal/Total/Saldo Akhir, optional signature block, empty message) with tests.
- [x] App side: route `slipReport` PDF (non-Trijaya) to this template.
- [x] Verify in browser against Excel (row count, Saldo Awal/Akhir, totals).

## Slip Cash Report
- [x] Add compiled `slip_cash_report` template (9 cols, per-date table, running balance, day subtotal, Saldo Awal/Mutasi/Saldo Akhir/Kontrol, empty message) with tests.
- [x] App side: route `slipCashReport` PDF to this template.
- [x] Verify in browser against Excel (row count, Saldo Awal/Akhir, totals).

## Slip Bank Report
- [x] Add compiled `slip_bank_report` template (9 cols, per-date table, running balance, day subtotal, Saldo Awal/Mutasi/Saldo Akhir/Kontrol, empty message) with tests.
- [x] App side: route `slipBankReport` PDF to this template.
- [x] Verify in browser against Excel (row count, Saldo Awal/Akhir, totals).

## Accounting Report: Trial Balance / Trial Profit and Loss
- [x] Add compiled `trial_balance_summary`, `trial_balance_detail`, `trial_profit_loss_summary`, `trial_profit_loss_detail` templates (shared `trial_report.go`: 3 compared months, header1/2/3 tree with totals, Total Profit for P&L, empty message) with tests.
- [x] Accept `balance` as a row-array key (alias of `data`/`model`) in the stream parser.
- [x] App side: route `reportAcc` PDF for `trialbalanceneraca` and `trialbalancelabarugi` (summary + detail) to these templates.
- [x] Verify in browser against Excel (row count, totals), zero-balance flag, empty data.

## Accounting Report: Profit and Loss
- [x] Add compiled `profit_loss_summary` and `profit_loss_detail` templates (`profit_loss_report.go`: margin vs PENJUALAN, header1/2/3 totals, TOTAL PROFIT hidden when coa5 is a specific warehouse, empty message) with tests.
- [x] Accept `profitloss` as a row-array key in the stream parser.
- [x] App side: route `reportAcc` PDF for `profitandloss` (summary + detail) to these templates.
- [x] Verify in browser against old blade and Excel (totals, margins), coa5 filter, zero-balance flag, yearlyflag, empty data.

## Accounting Report: Balance / Initial Balance
- [x] Add compiled templates `balance_{summary,detail}_{vertical,horizontal}` and `initial_balance_{summary,detail}_{vertical,horizontal}` (`balance_report.go`: AKTIVA | PASIVA columns or single column, header totals, boxed grand totals, empty message) with tests.
- [x] App side: route `reportAcc` PDF for `initialbalance` and `balance` (summary + detail) by `format_neraca`.
- [x] Verify in browser against Excel (totals), zero-balance flag, empty data. Horizontal detail and initial balance layouts only checked with synthetic data in tests, because the test DB returns vertical for them.

## Accounting Report: Annual Balance / Annual Profit and Loss
- [x] Add compiled `annual_balance_summary` / `annual_balance_detail` templates (`annual_balance_report.go`: 12 month columns, header1/header3 grid, urut 12 = January) with tests.
- [x] Add compiled `annual_profit_loss_summary` / `annual_profit_loss_detail` templates (`annual_profit_loss_report.go`: port of `buildAnnualProfitLossReportData`, margin columns, average columns hidden when coa5 is a specific warehouse, empty message) with tests.
- [x] Add `A1` paper size (needed by the 33-column annual P&L).
- [x] App side: route `reportAcc` PDF for `neracatahunan` and `labarugitahunan` (summary + detail) to these templates; removes the leftover `return view(...)` debug output.
- [x] Verify in browser against Excel (totals, margins), zero-balance flag, coa5 filter, empty data.

## Accounting Report: Biaya Tahunan / Biaya Bulanan / Budgeting
- [x] Add compiled `biaya_tahunan` (15 cols, 12 months + total, A4 landscape) and `biaya_bulanan` (3 cols, accounting-style total, month name via `month_name` meta) templates (`biaya_report.go`) with tests.
- [x] Add compiled `budgeting` template (`budgeting_report.go`: cost buckets vs PENJUALAN, rent assets from the top-level `assets` array, 0% margin when revenue is zero) with tests.
- [x] Accept `rkp` as a row-array key in the stream parser.
- [x] App side: route `reportAcc` PDF for `biayatahunan`, `biayabulanan` and `budgeting` to these templates.
- [x] Verify in browser against Excel (totals, row counts), empty data.

## Accounting Report: General Ledger
- [x] Add compiled `general_ledger` template (`general_ledger_report.go`: 6 cols, End Balance = initial + debet - credit, Total row, empty message; reuses `biayaTable`) with tests.
- [x] Accept `generalledger` as a row-array key in the stream parser.
- [x] App side: route `reportAcc` PDF for `generalledger` to this template (replaces Jasper; Excel path unchanged).
- [x] Verify in browser against Excel (row count, totals), zero-balance flag, empty data.

## Accounting Report: Profit and Loss Custom Range
- [x] Add compiled `custom_profit_loss_summary` / `custom_profit_loss_detail` templates (`custom_profit_loss_report.go`: month columns from `start_*`/`end_*`, pivot of one-row-per-month SP output, line-by-line port of the old blade incl. its adjacency headers and margin formulas, LR range total, empty message) with tests.
- [x] Accept `profitAndLosses` as a row-array key in the stream parser.
- [x] App side: route `reportProfitandLossCustom` PDF (summary + detail) to these templates; removes the old HTML blade views. Excel path unchanged.
- [x] Verify in browser against Excel (totals, margins), zero-value flag, ranges across years, empty data.

## Customer Top Up
- [x] Add compiled `customer_top_up_summary` / `customer_top_up_detail` templates (`customer_topup_report.go`: summary Grand Total; detail grouped by type and customer with Total / Summary Total, `cbd` rows not summed like Excel, empty message, left-aligned title and Periode layout like the old blade) with tests.
- [x] Accept `customerTopUp` as a row-array key in the stream parser.
- [x] App side: route `topUpReport` PDF (summary + detail) to these templates; removes the old HTML blade views. Excel path unchanged.
- [x] Verify in browser against Excel (row count, totals) with real data; test DB has no top-up rows.

## Deposit Outstanding
- [x] Add compiled `deposit_outstanding` template (`deposit_outstanding_report.go`: 9 cols, opening top up line, running Sisa Top Up, Deposit from cbd list, GRAND TOTAL, empty message) with tests. Follows the Excel logic; the old blade could not render rows (undefined `$sheet`, broken markup).
- [x] App side: route `topUpOutstandingReport` PDF to this template; removes the old blade.
- [x] Verify in browser against Excel with real data (test DB has no cbd/top-up rows).

## DP Outstanding / CNDN / Tax Number / Shipment Outstanding
- [x] Add compiled `dp_outstanding`, `cndn`, `tax_number`, `shipment_outstanding` templates (`list_reports.go`: one shared flat-table job with per-report spec; `drawSpanRow` for merged Total cells; `numCols` for mixed text/number columns) with tests.
- [x] Accept `outstandingDP`, `cndn`, `taxNumber` as row-array keys in the stream parser.
- [x] App side: route `dpOutstandingReport`, `cndnReport`, `taxNumberReport`, `shipmentOutstandingReport` PDF to these templates; removes the old blades. Excel path unchanged.
- [x] Verify in browser against Excel with real data.

## Payment Report
- [x] Add compiled `payment_pembayaran`, `payment_penjualan`, `payment_retur_penjualan`, `payment_uang_muka_dc` templates (`payment_report.go`: one job with a per-variant spec, columns as the Excel, no No column, empty message is header only) with tests.
- [x] App side: `paymentReport` PDF (`filetype=pdf`) filters journaled rows in PHP like the Excel, then sends `data` to these templates. Excel path unchanged. The old code had no PDF path, so the Excel export was the reference.
- [x] Verify in browser against Excel with real data.

## Analyzer Report: Annual COGS
- [x] Add compiled `annual_cogs` template (`annual_cogs_report.go`: 12 month % columns, TOTAL row summed in Go, header only plus TOTAL when empty) with tests.
- [x] App side: route `reportAnalyzer` PDF for `annualcogs` to this template. The old path returned an HTML view; the Excel path is unchanged.
- [x] Verify in browser against the old view.

## Analyzer Report: Annual BS
- [x] Add compiled `annual_bs` template (`annual_bs_report.go`, own job: title `BS ANALYSIS REPORT`, first column `OUTLET NAME`, 12 month % columns, TOTAL row summed in Go) with test.
- [x] App side: route `reportAnalyzer` PDF for `annualbs` to this template. The old path returned an HTML view; the Excel path is unchanged.
- [x] Verify in browser against the old view.

## Analyzer Report: Annual BS Retur
- [x] Add compiled `annual_bs_retur` template (own job `annual_bs_retur_report.go`, title `BS RETUR ANALYSIS REPORT`, file `annual-bs-retur.pdf`) with test.
- [x] App side: route `reportAnalyzer` PDF for `annualbsretur` to this template. The old path returned an HTML view; the Excel path is unchanged.
- [x] Verify in browser against the old view.

## Analyzer Report: Material and Packaging Analysis
- [x] Add compiled `material_packaging` document template (`material_packaging_report.go`: payload `data` is an object with `details[]` and `cogs`, so it is a `document` job; 8-column table, `TOTAL` summed in Go, COGS table, blade label quirks kept) with tests.
- [x] App side: route `reportAnalyzer` PDF for `materialPackaging` to this template. The old path returned an HTML view; the Excel path is unchanged.
- [x] Verify in browser against the old view.

## Analyzer Report: Laporan Analisa Omzet
- [x] Add compiled `omzet` template (`omzet_report.go`: own job, `NO` + `NAMA OUTLET` + 12 months and `TOTAL` with `TERHADAP <year-1>` / `TERHADAP TARGET` columns, `x.xx%` with negatives in parentheses, `TOTAL CV COKRO BERSATU` row bold and not numbered, header only when empty) with tests.
- [x] App side: route `reportAnalyzer` PDF for `omzet` to this template. The old path used the `omzet` blade (kept, with `formatOmzetPct`); the Excel path is unchanged.
- [x] Verify in browser against the old view.
