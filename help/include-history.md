---
title: "Include history: on or off"
summary: Choose between a clean start on the starting date and the full QuickBooks ledger before you import from QuickBooks Online.
tags: [quickbooks, import, history, full history, cutover, journal, open invoices, unpaid bills, clearing accounts]
order: 2
---

To choose how much of QuickBooks comes into Books, set **Include history** on the Files step of [Import from QuickBooks](help://books-quickbooks-import:import-from-quickbooks). It is off at first.

Choose Off for a clean start. Choose On to keep the full ledger and to continue to collect and pay.

## Off: start from the starting date

- Balances come from the Trial Balance, as of the starting date.
- Accounts receivable and Accounts payable come in as one total each. There are no open invoices or bills to collect or pay.
- Open purchase orders and stock on hand come in.
- Books has no transactions before the starting date. Reports for earlier periods are empty.
- You export fewer files.

## On: bring the full history

- Every QuickBooks transaction through the starting date comes in as a posted journal entry. The ledger and the reports for earlier periods match QuickBooks.
- Stock comes in with its history, at QuickBooks' costs.
- Open invoices and unpaid bills come in as documents that you can collect and pay.
- You export four more reports: Journal, Inventory Valuation Detail, Open Invoices, Unpaid Bills.
- Books must have no opening balances yet.

## More about On

- With On, the Trial Balance is a check only. The import writes no opening balances, because the history brings each balance. A difference between the history and the Trial Balance is an error of that account on the Review step.
- With On, the Journal report is required. The other three reports are optional. Without the Inventory Valuation Detail report, the Inventory items come in without stock. Without Open Invoices and Unpaid Bills, the open amounts stay in Accounts receivable and Accounts payable through the journal entries, and there are no documents.
- Invoices and bills that are closed in QuickBooks, payments, credit memos and vendor credits are journal entries, not documents. You cannot open, print or send them again from Books.
- A part-paid invoice or bill comes in as a document for its open balance only. The paid part is in its journal entry.
- The A/R Aging and A/P Aging reports and the Open items statement show each line of the history on Accounts receivable or Accounts payable as its own item. Thus a paid invoice and its payment both show, though together they come to 0. The balances and the totals are correct. To know what to collect and pay, use the imported open invoices and unpaid bills.
- Open purchase orders come in with both choices. Closed purchase orders do not come in.
- Only transactions dated on or before the starting date come in. A later transaction of a file is skipped.

## The clearing accounts

With On, the import makes three accounts: "QuickBooks inventory clearing", "QuickBooks open invoices clearing" and "QuickBooks unpaid bills clearing". It also makes the product "QuickBooks open balance", which is the one line of each imported invoice.

The journal entry of a transaction and the adjustment, invoice or bill of the same transaction each post one side to a clearing account. Thus Inventory Asset, Accounts receivable and Accounts payable get each amount one time.

The clearing accounts show in the chart of accounts and in the reports. Each has a balance of 0 when the files agree. A balance that is not 0 shows that a file does not agree with the Journal: look for rows with an error in the Inventory history, Open invoices or Unpaid bills tab of the Review step, correct the file and import again.

Do not delete them and do not post to them.
