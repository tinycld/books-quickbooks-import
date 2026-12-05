# QuickBooks Online exports

Real exports from the QuickBooks Online test drive company (US), made 2026-11-29 with the default settings of each export. The starting date of the set is 2026-11-29.

Identifying text is replaced by fake values, with one mapping for all files: the company name, customer and vendor names, addresses, phones (`555-01xx`), emails (`example.com`), product names and descriptions, business-specific account names, and free-text memos and line descriptions (each replaced by a text of the same kind). Headings, transaction types, Num values, `.xlsx` total formulas, title rows, row counts, amounts, dates, number formats and CSV quoting are as QuickBooks wrote them. The `.xls` files were changed in place with strings of the same length, so every BIFF record and container sector is as QuickBooks wrote it.

| File | Export |
|---|---|
| `testdrive-accounts.xlsx`, `.csv` | Chart of accounts → Run report (Account List) |
| `testdrive-customers.xls` | Customers → Export (QuickBooks gives only `.xls`) |
| `testdrive-vendors.xls` | Vendors → Export (only `.xls`) |
| `testdrive-products.csv` | Products and services → Export (only CSV) |
| `testdrive-inventory-valuation.xlsx` | Inventory Valuation Summary, as of 11/29/2026 |
| `testdrive-trial-balance.xlsx`, `.csv` | Trial Balance, accrual, 01/01/2026 to 11/29/2026 |
| `testdrive-open-po.xlsx` | Open Purchase Order Detail, 01/01/2026 to 11/29/2026 |
| `testdrive-journal.xlsx`, `.csv` | Journal, All Dates (data starts 06/20/2026) |
| `testdrive-transaction-list.xlsx`, `.csv` | Transaction List by Date, All Dates (data starts 06/20/2026) |
| `testdrive-inventory-valuation-detail.xlsx`, `.csv` | Inventory Valuation Detail, All Dates (data starts 06/20/2026) |
| `testdrive-open-invoices.xlsx`, `.csv` | Reports → Open Invoices, as of 11/29/2026, grouped by customer and sub-customer |
| `testdrive-unpaid-bills.xlsx`, `.csv` | Reports → Unpaid Bills, All Dates, grouped by vendor |

Do not edit these files to make a test pass: they are the layouts the import must read. A case that no real file shows goes in `../qbo-cases/`.
