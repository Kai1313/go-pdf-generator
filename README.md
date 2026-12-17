# go-pdf-generator — Native Go JSON-to-PDF Sidecar

Stateless Go microservice that accepts gzipped JSON, streams rows natively in Go (`go-pdf/fpdf` + `shopspring/decimal`), and returns a rendered PDF binary — **no headless Chromium, no HTML DOM**.

## Why Native Go Instead of HTML-to-PDF?

Browser-based PDF sidecars (Chromium / Gotenberg / wkhtmltopdf) excel at complex marketing layouts, but building a 50,000-row DOM tree consumes gigabytes of RAM and often times out on legacy apps. `go-pdf-generator` skips HTML and Chromium completely: it decodes JSON rows directly in Go and keeps memory bounded so legacy backends can offload large exports with minimal changes.

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8484` | HTTP listen port |
| `API_KEY` | `""` | Shared secret for `X-API-Key` (empty rejects `/api/v1/*` with `401`) |
| `MAX_CONCURRENT_JOBS` | `3` | Max concurrent PDF jobs (`503` when full) |
| `MAX_BODY_MB` | `50` | Max compressed/decompressed payload size in MiB (`413` on overflow) |
| `LOG_LEVEL` | `info` | `slog` level (`debug`, `info`, `warn`, `error`) |
| `TMP_DIR` | OS temp dir | Spool directory used when `data`/`model` precedes `template` or metadata |
| `TEMPLATES_DIR` | `./templates` | Directory of declarative `*.json` table templates loaded at startup |

## Endpoints

- `GET /health` → public liveness + active worker count
- `GET /api/v1/templates` → lists registered templates (`name`, `mode`, `source`)
- `POST /api/v1/reports` or `POST /api/v1/reports/{template}` → renders PDF (`{template}` acts as fallback when `"template"` is omitted in JSON)

## Built-in Templates

1. `subsidiary_ledger_mu` (`stream`, compiled): 16-column Subsidiary Ledger Report MU (`MU` & `IDR`, account grouping, `A4`/`A3`, base64 `logo`, `"data"` or `"model"`).
2. `subsidiary_ledger` (`stream`, compiled): plain 11-column Subsidiary Ledger (EU number format, no logo, per-account running balance and subtotal; zero debet/credit rows skipped).
3. `journal_memorial` (`stream`, compiled): 15-column Journal Memorial Report (`journal_id`-grouped running balance, `1.500.000,00` format, `d-m-Y` / `d/m/Y H:i:s` dates, `"data"` or `"model"`).
4. `gl_ppn_vs_transaction` (`stream`, compiled): GL(PPN) VS Transaction report. Row = `transaction_id`, `tanggal`, `ppn_jurnal`, `ppn_trans`; Diff = jurnal - trans; Total = sum of all diffs. Meta: `month`, `year`.
5. `pav_outstanding_detail` (`stream`, compiled): Outstanding PAV per journal line (14 cols). Row = `journal_id`, `journal_date`, `journal_type`, `from`, `journal_id_detail`, `journal_date_detail`, `no_transaction`, `nm_acc`, `debet`, `credit`, `currency_debet`, `currency_credit`, `transaction_id`, `shipping_id`, `notes`. Meta: `sDate`, `date`. Totals of the 4 amounts.
6. `pav_outstanding_summary` (`stream`, compiled): Outstanding PAV per PAV (11 cols). Row = `journal_id`, `journal_date`, `journal_type` (`BPPSupplier`/`BPPShipper`/`BPPOther` shown as `BPP ...`), `notes`, `from`, `no_acc5`, `journal_id_detail`, amounts. Meta: `sDate`, `date`.
7. `sales_report_detail` (`stream`, compiled): Sales Report By Detail, one row per invoice line (26 cols; use `"paper": "A3"`). Row = `shipping_id`, `invoice_id`, `date`, `shipping_type`, `nm_acc6`, `group_name`, `project_type`, `outlet_name`, `area_name`, `topInvoice`, `topCustomer`, `variety_name`, `inventory_name`, `power`, `qty`, `uom_id`, `Nominal`, `disc1`, `disc2`, `discNominal`, `sub_total`, `DiscountGlobal`, `dp_percentage`, `DP`, `Grandtotal`, `vat`, `grandtotalVAT`. Meta: `sDate`, `date`, `format_name` (Product ID pattern, e.g. `variety_name inventory_name power`). Totals only for Discount Nominal and Total: the invoice-level amounts repeat on every line, so summing them would double count.
8. `sales_report_summary` (`stream`, compiled): Sales Report By Summary, one row per invoice (18 cols). Same row keys as detail without the product/line columns. Meta: `sDate`, `date`. Totals for Discount Global, Downpayment, Grandtotal, VAT, Grandtotal(VAT).
9. `slip_report` (`stream`, compiled): Laporan Bank Kas Harian, one page group per `slip_id` (13 cols, running balance from the slip's first `balance`, Saldo Awal / Total / Saldo Akhir). Debet column shows `currency_credit` and Kredit shows `currency_debet` (same as the old blade). Meta: `sDate`, `date`, optional `default_print: "true"` with `nama[4]`, `jabatan[4]` for the signature block.
10. `slip_cash_report` (`stream`, compiled): Laporan Kas Harian, one table per `journal_date` (9 cols, running balance from first row `balance`, day subtotal, Saldo Awal / Mutasi / Saldo Akhir / Kontrol). Debet column shows `credit` and Kredit shows `debet`. Rows with `journal_date` 0 are skipped. Meta: `sDate`, `date`, `slip` (name).
11. `slip_bank_report` (`stream`, compiled): Laporan Bank Harian. Same layout, row keys and meta as `slip_cash_report`; own template.
12. `trial_balance_summary` / `trial_balance_detail` (`stream`, compiled): Trial Balance comparing 3 months (Perbandingan Neraca when `trijaya` is `"true"`). Row = `urut` (1 = selected month, 2 = month-1, 3 = month-2), `header1`, `header2`, `header3`, `nm_acc`, `debet`, `credit`, `initialValue`; value = debet + initialValue - credit. Summary lists `header3` lines (2 decimals, negatives in parentheses); detail lists accounts per `header3` with subtotals (whole numbers). Rows come under `"data"`, `"model"` or `"balance"`. Meta: `month`, `year`, `month1`, `year1`, `month2`, `year2`, `trijaya`.
13. `trial_profit_loss_summary` / `trial_profit_loss_detail` (`stream`, compiled): Trial Profit and Loss, same rows and meta as Trial Balance; value = credit - debet + initialValue. Adds a `Total Profit` line (credit - debet only, initial values ignored).
14. `profit_loss_summary` / `profit_loss_detail` (`stream`, compiled): Profit and Loss for one month (Laba Rugi when `trijaya` is `"true"`). Row = `header1`, `header2`, `header3`, `nm_acc`, `debet`, `credit`, `initialValue`; value = credit - debet + initialValue. Columns: label, amount, MARGIN (% of the `PENJUALAN` total). Summary merges rows by `header1/2/3`; detail lists each account. Amounts have 2 decimals; zero and negatives in parentheses. `TOTAL PROFIT` is shown only when `coa5` is empty or `"all"`. Rows come under `"profitloss"`. Meta: `month`, `year`, `trijaya`, `coa5`.
15. `balance_{summary,detail}_{vertical,horizontal}` and `initial_balance_{summary,detail}_{vertical,horizontal}` (`stream`, compiled): Balance (Neraca) and Initial Balance (Neraca Awal) for one month. The caller picks `vertical` or `horizontal` from the `format_neraca` field of the API response, because the old blades differ per layout. Row = `header1` (`AKTIVA` / `PASIVA`), `header2`, `header3`, `nm_acc`, `debet`, `credit`, `initialValue`; value = debet + initialValue - credit. Balance summary and balance detail (vertical) show AKTIVA and PASIVA side by side as header2 > header3 > account groups, with boxed `Total AKTIVA` / `Total PASIVA`. The horizontal balance summary uses the same logic. Detail horizontal (balance and initial balance share one renderer) and initial balance summary horizontal follow the old row-by-row blade logic in two columns. Initial balance summary and detail vertical are one column. Zero and sign rules (parentheses) follow each old blade; PASIVA is shown with the opposite sign in the two-column layouts. Font sizes follow the blades' CSS. Each column flows on its own across pages. Rows come under `"balance"`. Meta: `month`, `year`, `trijaya`, `company.company_name` (printed above the title in the horizontal layouts).
16. `annual_balance_summary` / `annual_balance_detail` (`stream`, compiled): Annual Balance, 12 month columns (Neraca Tahunan / Neraca Perbandingan Detail when `trijaya` is `"true"`). Row = `urut` (12 = January ... 1 = December), `header1`, `header3`, `nm_acc`, `Debet`, `Credit`, `initialValue`; value = Debet + initialValue - Credit, whole numbers. Summary lists `header3` lines; detail lists accounts per `header3` with subtotals. Rows come under `"balance"`. Meta: `year`, `trijaya`. Use A4 landscape.
17. `annual_profit_loss_summary` / `annual_profit_loss_detail` (`stream`, compiled): Annual Profit and Loss, up to 33 columns (amount + margin for each month, the year, budget and penyerapan). Row = `header1`, `header2`, `header3`, `nm_acc`, `ordering`, `header_order`, `AVG_BEFORE`, `B01`..`B12`, `total`, `value_target`. Margins are % of the `PENJUALAN` totals. Order follows `ordering` (or `header_order`). The AVERAGE columns show only when `coa5` is empty or `"all"`. Labels wrap; numbers shrink to fit. Rows come under `"balance"`. Meta: `year`, `coa5`. Use `"paper": "A1"`, landscape.
18. `biaya_tahunan` (`stream`, compiled): Report Biaya Tahunan, 15 columns (URAIAN, NO PERK, 12 months, TOTAL) with a Total row. Row = `nm_acc`, `no_acc4`, `jan`..`des` (`okt` = October). Rows come under `"rkp"`. Meta: `year`. Use A4 landscape.
19. `biaya_bulanan` (`stream`, compiled): Report Biaya Bulanan, 3 columns (URAIAN, NO. PERK, TOTAL). Row = `nm_acc`, `no_acc4`, `Total`; amounts that are not positive show in parentheses. Rows come under `"rkp"`. Meta: `month_name` (text; use this key because the API body already has a numeric `month`), `year`, `company.company_name`. Use A4 landscape.
20. `budgeting` (`stream`, compiled): Budgeting for one month: PENDAPATAN (`PENJUALAN` total) and six cost lines (RT, GAJI, HPP, SEWA, PENYUSUTAN, MARKETING) with amount, margin vs PENDAPATAN (0% when PENDAPATAN is zero) and normal margin. Rows come under `"profitloss"` (`header1`, `header3`, `nm_acc`, `debet`, `credit`, `initialValue`). Meta: `month`, `year`, and a top-level `assets` array (`depreciation_name`, `cost`, `bulan`, `tahun`) for SEWA.
21. `general_ledger` (`stream`, compiled): General Ledger, 6 columns (Account ID, Account Name, Initial Balance, Debet, Credit, End Balance) with a Total row; negatives in parentheses. Row = `no_transaction`, `nm_acc`, `InitialBalance`, `debet`, `credit`, under `"generalledger"`. Meta: `month_name`, `year`. Use A4 portrait.
22. `custom_profit_loss_summary` / `custom_profit_loss_detail` (`stream`, compiled): Profit and Loss Custom Range, one amount + margin column per month from `start_month`/`start_year` to `end_month`/`end_year` (top-level or `meta`, as the stored-procedure response sends them), plus average, pencapaian, budget and penyerapan. Row = one account group in one month: `bulan`, `tahun`, `header1`, `header2`, `header3`, `nm_acc` (detail), `ordering`, `header_order` (numbers or numeric strings), `AVG_BEFORE`, `Balance`, `value_target`; sent under the `profitAndLosses` key. Port of the old blade: headers follow adjacent rows (no regrouping), margins are % of the `PENJUALAN` totals with the blade's own formulas. Use `A3` up to 3 months, `A1` beyond. Missing or invalid range returns `400`.
23. `customer_top_up_summary` / `customer_top_up_detail` (`stream`, compiled): Customer Top Up, A4 landscape. Summary is a flat 9-column table with a Grand Total row. Detail groups by `type` then `customer_id` with a `Total` row per customer and a `Summary Total` per type; `cbd` rows (`tipetransaksi`) are listed but not summed, like the Excel export; `DP %` is filled only for Down Payment. Row = `type`, `tipetransaksi`, `id`, `customer_id`, `nm_acc6`, `date` (d/m/Y text), `tax_number`, `DPP`, `PPn`, `grandtotal`, `dp_percentage`, under `"customerTopUp"`. Meta: `startDate`, `endDate`, `payment` (label). Rows must arrive sorted by type, customer. Empty data prints `Data tidak ditemukan`.
24. `deposit_outstanding` (`stream`, compiled): Deposit Outstanding, A4 landscape, 9 columns with a GRAND TOTAL row. Row = `sales_order_id`, `sales_order_date`, `mod_id`, `mod_date`, `InvoiceID`, `invoice_date`, `Total`, `nm_acc6`, under `"customerTopUp"`. Top-level `cbd` (`cbd_date`, `grandtotal`, sorted ascending) and `endDate`. Each row takes the first cbd dated on or before its invoice date as Deposit; Sisa Top Up is a running balance. Empty data prints `Data tidak ditemukan`.
25. `dp_outstanding` (`stream`, compiled): Outstanding DP, A4 landscape, 11 columns with a Total row for Remain. Row = `sales_order_id`, `sales_order_date`, `nm_acc6`, `grand_total`, `dp_percentage`, `dp_value`, `total_cbd`, `total_use`, under `"outstandingDP"`. Remain = `total_cbd` - `total_use`; Status is `Done` when `dp_value` = `total_cbd`, else `Outstanding` (Excel logic; the old blade was broken). Empty data prints `There is no outstanding Down Payment.`
26. `cndn` (`stream`, compiled): CNDN, A4 landscape, 8 columns (Description and Notes both show `notes`, like the old blade) with a Total row. Row = `cndn_id`, `cndn_date`, `nm_acc6`, `notes`, `transaction_id`, `sub_total`, under `"cndn"`.
27. `tax_number` (`stream`, compiled): Tax Number, A4 landscape, 6 columns, left-aligned title and `Periode` line (meta `startDate`, `endDate`). Row = `transaction_id`, `tanggal_transaksi`, `tax_before`, `tax_after`, `tanggal_penggantian`, under `"taxNumber"`. An empty replacement date stays empty.
28. `shipment_outstanding` (`stream`, compiled): Shipment Outstanding, A4 landscape, 14 columns with Total for Grand Total and Payment. Row = `shipping_id`, `shipping_date`, `id`, `tgl`, `transaction_type`, `source_name`, `warehouse_name`, `nm_acc6`, `customer`, `grand_total`, `pay`, `balance`, `area_name`, under `"cndn"`.
29. `payment_pembayaran` / `payment_penjualan` / `payment_retur_penjualan` / `payment_uang_muka_dc` (`stream`, compiled): Payment Report, A4 landscape, columns and headers as the Excel export (no No column), left-aligned title and `Periode d-m-Y to d-m-Y` line (meta `sDate`, `eDate`). Rows under `"data"`, already without journaled transactions (the app filters, like the Excel). Fields: pembayaran `NoPembayaran`, `TglBayar`, `KdPelanggan`, `NmPelanggan`, `Keterangan`; penjualan `NoJual`, `KodeAreaDC`, `TglJual`, `TglJthTempo`, `KdPelanggan`, `NmPelanggan`, `StatusTrans`, `Keterangan`; retur `NoRetur`, `TglRetur`, `NoJual`, `KdPelanggan`, `NmPelanggan`, `Keterangan`; uang muka `NoTrans`, `Tanggal`, `KdPelanggan`, `NmPelanggan`, `KodeAkun`, `Status`, `Keterangan`.
30. `annual_cogs` (`stream`, compiled): COGS Margin Analysis Report, A4 landscape, `DESCRIPTION` + 12 month columns shown as `x.xx%`. Row = `Description`, `Jan`..`Dec`, under `"profitloss"`. Meta: `year`. Go adds the bold `TOTAL` row (sum per month), also when there are no rows.
30b. `annual_bs` (`stream`, compiled): BS Analysis Report, A4 landscape, `OUTLET NAME` + 12 month columns shown as `x.xx%`; Go adds the bold `TOTAL` row, also when there are no rows. Row = `Description`, `Jan`..`Dec`, under `"profitloss"`. Meta: `year`.
30c. `annual_bs_retur` (`stream`, compiled): BS Retur Analysis Report. Same layout, row keys and meta as `annual_bs`; only the title is `BS RETUR ANALYSIS REPORT`.
30d. `material_packaging` (`document`, compiled): Material and Packaging Analysis (impact of purchases on COGS). Portrait A4, 8 columns (`Impact On COGS` stays empty like the blade), bold `TOTAL` row summed in Go, and a right-aligned COGS table (previous / current / difference, `x.xx%`). Payload: `month`, `year`, `data: {details[], cogs{previous_cogs,current_cogs,difference}}`. `data` is an object, so this is a `document` template. Like the blade, the `Average Price` header labels use the current server year; the `COGS` labels use the report year.
30e. `omzet` (`stream`, compiled): Laporan Analisa Omzet, A4 landscape, `NO`, `NAMA OUTLET`, then per month (JANUARI..DESEMBER) and `TOTAL` two columns `TERHADAP <year-1>` / `TERHADAP TARGET`, shown as `x.xx%` (negative in parentheses, zero as `0%`). Row = `Description`, `JanPrev`/`JanTarget`..`DecPrev`/`DecTarget`, `TotalPrev`, `TotalTarget`, under `"profitloss"`. Meta: `year`. The row with `Description` `TOTAL CV COKRO BERSATU` is bold and spans `NO` and `NAMA OUTLET`; it is not numbered. Totals come from the API, not Go.
29b. `invoice` (`document`, compiled): structured multi-section invoice starter (`company`, `customer`, `items[]`, `tax_rate`).
31. Custom JSON templates (`stream`, JSON): drop `*.json` files into `TEMPLATES_DIR` (`./templates`) — no Go code required.

See [docs/ADDING_TEMPLATES.md](docs/ADDING_TEMPLATES.md) to add your own reports, and [docs/CALLING.md](docs/CALLING.md) for client integration examples (cURL, PHP/Laravel zero-`json_decode` passthrough, Node.js).

## Example Requests

### List Templates

```bash
curl -H "X-API-Key: dev-local-key" http://localhost:8484/api/v1/templates
```

### Render Invoice (URL Template Fallback)

```bash
curl -X POST http://localhost:8484/api/v1/reports/invoice \
  -H "X-API-Key: dev-local-key" \
  -H "Content-Type: application/json" \
  -d '{"invoice_no":"INV-001","issue_date":"2026-02-01","due_date":"2026-02-15","currency":"IDR","company":{"name":"PT Example","address":"Jakarta"},"customer":{"name":"PT Client","address":"Surabaya"},"items":[{"description":"Consulting","qty":"2","unit_price":"1500000"}],"tax_rate":"11"}' \
  -o invoice.pdf
```

## Run & Test

```bash
go test ./...
go test -bench=BenchmarkStreamAndRender -benchmem ./internal/renderer
docker compose up --build
```
