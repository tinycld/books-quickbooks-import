---
title: "Include history: on or off"
summary: Choose between a clean start on the starting date and the full QuickBooks ledger from the history start before you import from QuickBooks Online or QuickBooks Desktop.
tags: [quickbooks, import, history, full history, cutover, journal, open invoices, unpaid bills, "a/r aging detail", "a/p aging detail", clearing accounts]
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

- Every QuickBooks transaction from the history start through the starting date comes in as a posted journal entry. Reports for that period match QuickBooks.
- Balances, stock and open amounts at the history start are worked out from the reports of the starting date.
- Stock comes in with its history, at QuickBooks' costs.
- Open invoices and unpaid bills come in as documents that you can collect and pay.
- You export four more reports: Journal, Inventory Valuation Detail, A/R Aging Detail, A/P Aging Detail.
- Books must have no opening balances yet.

## More about On

- With On, you give two dates: the starting date and the **History start**. The history start is the first day that the history brings, on or before the starting date. The opening day is the day before the history start: the opening balances, the opening stock and the open balances of the customers and vendors are dated that day.
- With On, the import writes an opening balance entry, dated the day before the history starts. The open balances of the customers and vendors and the opening stock of the items come in their own entries. Together with the opening balance entry, they are the Trial Balance less the transactions of the history. Thus the balance sheet accounts are not checked against the Journal. The income and expense accounts are checked only when the history starts on the first day of the fiscal year: a difference between the history and the Trial Balance is then an error of that account on the Review step.
- The opening balance entry that an earlier import with On wrote for the same history does not count as opening balances: you can import again. Other opening balances, for example from the Opening balances screen or from an import with Off, are an error on the Review step: "Books has opening balances already. A history import needs a book with no opening balances."
- Each customer and each vendor gets one "Open balance at history start" entry: its open amount in the A/R Aging Detail or A/P Aging Detail less the lines of the period. The payments of the period settle it first.
- An invoice or bill that is still open and is dated before the history start comes in as an invoice or bill with its own date. It is part of that open balance entry.
- With On, the Journal report is required. The other three reports are optional. Without the Inventory Valuation Detail report, the stock of the starting date comes in at the history start and the stock changes of the period are not brought. Without A/R Aging Detail and A/P Aging Detail, each side is one total at the history start and the payments of the period stay open: the open amounts stay in Accounts receivable and Accounts payable through the journal entries, and there are no documents.
- Invoices and bills that are closed in QuickBooks, payments, credit memos and vendor credits are journal entries, not documents. You cannot open, print or send them again from Books.
- A part-paid invoice or bill comes in as a document for its open balance only. The paid part is in its journal entry.
- A payment or credit of the history settles the invoice or bill that it pays: its line on Accounts receivable or Accounts payable names the line of the invoice or bill. Thus a paid invoice or bill and its payment do not show in the A/R Aging and A/P Aging reports and in the Open items statement. These show only what is still open.
- The import pairs the lines of each customer and of each vendor. A payment or credit first takes the oldest invoice or bill with the same open amount. When there is none, it takes the oldest invoices or bills first. A payment that pays more than one invoice comes in as one line for each invoice.
- The Journal report does not say which invoice a payment paid. Thus the pairs can differ from QuickBooks when QuickBooks applied a payment to another invoice of the same customer. The open amounts of each customer and vendor and every total are the same as in QuickBooks.
- A payment or credit that pays nothing in the files stays an open item, for example a payment that is not applied in QuickBooks.
- When a transaction has an error on the Review step, each transaction that pays or credits it has the error "This transaction pays or credits …, which has an error." Correct the first error and import again: both then come in together.
- In Books, you cannot void a journal entry of the history while a line of another entry settles one of its lines. Books names the entry to void first.
- Open purchase orders come in with both choices. Closed purchase orders do not come in.
- Only transactions dated from the history start through the starting date come in. An earlier or a later transaction of a file is skipped.

## When Books has opening balances that differ from the files

To import again with On after an earlier import, void the opening balance entry of the history in Books when the Review step shows this error on the balance rows and on the new transactions:

The opening balances in Books do not agree with the files. Void the opening balance entry in Books, then import again.

This check runs only when the balance rows have no other error, so the error "The opening balances in Books do not agree with the files. Void the opening balance entry in Books, then import again." shows only then. While a balance row has another error, for example one from a report that does not agree or from an invoice or bill before the fiscal year, the check does not run. After you correct the other errors, the next import can show this error: one more import can be necessary.

The error means that the opening balances that Books holds are not the ones that the files give now, for example because you changed a report or the Trial Balance after the first import. The import then holds back the opening balances and each transaction of the history that Books does not hold yet, so that nothing is counted two times. Transactions that Books holds already stay as they are. The "QuickBooks open balance at history start" entries of the customers and vendors are not held: they are not transactions of the history.

To go on:

1. In Books, open the opening balance entry of the history and void it.
2. Import again with the same files.

The next run writes a new opening balance entry from the files and brings the held transactions. It can show another error of the opening balances, for example a line limit or a missing Opening Balance Equity account. Correct that error and import again.

## The clearing accounts

With On, the import makes three accounts: "QuickBooks inventory clearing", "QuickBooks open invoices clearing" and "QuickBooks unpaid bills clearing". It also makes the product "QuickBooks open balance", which is the one line of each imported invoice.

The journal entry of a transaction and the adjustment, invoice or bill of the same transaction each post one side to a clearing account. Thus Inventory Asset, Accounts receivable and Accounts payable get each amount one time.

The clearing accounts show in the chart of accounts and in the reports. Each has a balance of 0 when the files agree. A balance that is not 0 shows that a file does not agree with the Journal: look for rows with an error in the Inventory history, A/R Aging Detail or A/P Aging Detail tab of the Review step, correct the file and import again.

The amount of an invoice or bill that is still open and is dated before the history start moves, in the open balance entry of its customer or vendor, from the Accounts receivable or Accounts payable line to a clearing account: "QuickBooks open invoices clearing" for an invoice, "QuickBooks unpaid bills clearing" for a bill. When the history start is after the first day of the fiscal year and such an invoice or bill is dated before the fiscal year, the income and expenses entry holds its amount on the clearing account, so the fiscal year agrees with QuickBooks.

Do not delete them and do not post to them.

## Retained earnings when the history starts after the first day of the fiscal year

When the history start is after the first day of the fiscal year, and the files hold an invoice or bill dated before the fiscal year that is still open, the Retained earnings line of the opening balance entry is the amount in the Trial Balance, less the income of the invoices and bills dated before the fiscal year. Those documents post their income on the clearing accounts in Books, so Books would count it two times. With the less, total equity and the fiscal year agree with QuickBooks.

On the Review step, the Retained earnings row of the balances shows the sentence "Less an amount, …": the income of the invoices and bills dated before …, which the import brings. The date there is the first day of the fiscal year.

Only in this case does the line take this less. When the history starts on the first day of the fiscal year, or before it, such invoices and bills do not change the line.

## When an invoice or bill from before the fiscal year has an error

While an invoice or bill that is dated before the fiscal year, or whose date is not read, has an error in the A/R Aging Detail or A/P Aging Detail file, the opening balance entry and the income and expenses entry are not written. Thus no entry holds an amount that the correction of the document would change.

An exception: when the only error of the invoice or bill is that its transaction has an error in the Inventory history file (Row … of the Inventory history file has an error.), the two entries are written when nothing else holds them. The row keeps its error until you correct the Inventory history file, because the Trial Balance already holds the item's stock.

The Review step shows this error on the balance rows:

An invoice or bill dated before … has an error, so the opening balance entry is not written. Correct the rows of the A/R Aging Detail and A/P Aging Detail files that have errors, then import again.

When the history start is after the first day of the fiscal year and the income and expenses switch is on, the rows of the income and expenses entry show this error. They exist only when Books has no opening balances that are not the history's own and no posted income and expenses entry of this import:

An invoice or bill dated before … has an error, so the income and expenses entry is not written. Correct the rows of the A/R Aging Detail and A/P Aging Detail files that have errors, then import again.

The date in both texts is the first day of the fiscal year. To go on:

1. Find the rows with an error in the A/R Aging Detail and A/P Aging Detail tabs of the Review step.
2. Correct those rows of the A/R Aging Detail and A/P Aging Detail files, then import again.

The next run writes both entries.
