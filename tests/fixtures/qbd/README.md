# QuickBooks Desktop fixtures

These are anonymized exports of QuickBooks Desktop: one IIF list file and eleven CSV reports. The text reads like the books of a fictional painting and remodeling contractor in Delaware. Names, addresses, accounts, items and memos are fake. Amounts, dates and the structure of each file are the same as in the export.

- Never edit these files. A hand-built case goes to `tests/fixtures/qbd-cases/`.
- The files are Windows-1252 text with CRLF line ends. The byte 0xB7 is the separator "·" in names such as "1003 · 1200 Accounts Receivable".
- The import start date for these files is 2026-11-30. The balance reports are as of 11/30/2026.
- `desktop-trial-balance.csv` is on accrual basis. `desktop-trial-balance-cash.csv` is on cash basis.

Files:
- `desktop-lists.iif`: the lists (accounts, customers, vendors, items, and the rest).
- `desktop-trial-balance.csv`: Trial Balance as of 11/30/2026, accrual basis (A/R 76,454.80).
- `desktop-trial-balance-cash.csv`: Trial Balance as of 11/30/2026, cash basis.
- `desktop-journal-2025.csv`: Journal, 01/01/2025 to 12/31/2025.
- `desktop-journal-2026.csv`: Journal, 01/01/2026 to 11/30/2026. The two Journal files do not overlap.
- `desktop-inventory-valuation.csv`: Inventory Valuation Summary.
- `desktop-inventory-valuation-detail.csv`: Inventory Valuation Detail.
- `desktop-open-po.csv`: Open Purchase Orders.
- `desktop-open-invoices.csv`: Open Invoices as of 11/30/2026.
- `desktop-unpaid-bills.csv`: Unpaid Bills.
- `desktop-ar-aging-detail.csv`: A/R Aging Detail.
- `desktop-ap-aging-detail.csv`: A/P Aging Detail.
