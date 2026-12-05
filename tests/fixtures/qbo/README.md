# QuickBooks Online exports, round 2

Real exports from the QuickBooks Online test drive company (US), made 2026-12-03 with the default settings of each export. They replace round 1; the round 1 Open Invoices and Unpaid Bills exports are kept as `../qbo-cases/case-old-open-invoices.csv` and `case-old-unpaid-bills.csv`.

Facts of the set:

- The Starting date of the set is 2026-12-02. Every "as of" title is "As of Dec 2, 2026"; Open Purchase Order Detail runs from January 1 to December 2, 2026.
- Journal, Transaction List and Inventory Valuation Detail are All Dates. The Journal runs from 06/25/2026 to 12/03/2026: its rows after the Starting date are Skipped.
- Accrual Trial Balance: TOTAL 41,387.60, A/R 5,281.52, A/P 1,602.67, Inventory Asset 596.25.
- A/R Aging Detail and A/P Aging Detail replace Open Invoices and Unpaid Bills. Their open balances add to 5,281.52 and 1,602.67, equal to the Trial Balance.
- Open Purchase Order Detail holds one order of 125.00.
- The company name in the title rows is "Mill Creek Pool and Patio Services".

Identifying text is replaced by fake values with the round 1 mapping (every name, memo and item also occurs in round 1). Headings, transaction types, Num values, `.xlsx` total formulas, title rows, row counts, amounts, dates, number formats and CSV quoting are as QuickBooks wrote them.

| File | Export |
|---|---|
| `testdrive-accounts.xlsx`, `.csv` | Chart of accounts → Run report (Account List) |
| `testdrive-customers.xls` | Customers → Export (QuickBooks gives only `.xls`) |
| `testdrive-vendors.xls` | Vendors → Export (only `.xls`) |
| `testdrive-products.csv` | Products and services → Export (only CSV) |
| `testdrive-inventory-valuation.xlsx`, `.csv` | Inventory Valuation Summary, as of 12/02/2026 |
| `testdrive-trial-balance.xlsx`, `.csv` | Trial Balance, accrual, as of 12/02/2026 |
| `testdrive-open-po.xlsx`, `.csv` | Open Purchase Order Detail, 01/01/2026 to 12/02/2026 |
| `testdrive-journal.xlsx`, `.csv` | Journal, All Dates (data starts 06/25/2026) |
| `testdrive-transaction-list.xlsx`, `.csv` | Transaction List by Date, All Dates (data starts 06/25/2026) |
| `testdrive-inventory-valuation-detail.xlsx`, `.csv` | Inventory Valuation Detail, All Dates |
| `testdrive-ar-aging-detail.xlsx`, `.csv` | A/R Aging Detail, as of 12/02/2026 |
| `testdrive-ap-aging-detail.xlsx`, `.csv` | A/P Aging Detail, as of 12/02/2026 |

Do not edit these files to make a test pass: they are the layouts the import must read. A case that no real file shows goes in `../qbo-cases/`.
