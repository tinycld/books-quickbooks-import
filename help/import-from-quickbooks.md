---
title: Import from QuickBooks
summary: Move a company from QuickBooks Online or QuickBooks Desktop into Books in one run - the chart of accounts, customers, vendors, products and services, inventory, opening balances and open purchase orders, with or without the history before the starting date.
tags: [quickbooks, import, cutover, full history, history, journal, opening balances, chart of accounts, customers, vendors, products, inventory, purchase orders, open invoices, unpaid bills, "a/r aging detail", "a/p aging detail"]
order: 1
---

To move a company from QuickBooks Online or QuickBooks Desktop into Books, export its lists and reports from QuickBooks, then give the files to the import in Books. The import brings the lists, the inventory, the opening balances as of a starting date and the open purchase orders in one run. With **Include history** on, it brings every transaction from the history start through the starting date too.

Only a Books admin can import. To open the import, open Books and select **Import from QuickBooks** in the sidebar.

## Before you start

Choose the **starting date**: the last day that you keep in QuickBooks. The balances and the stock come in as of the end of that day. Run each report below to that day, as its section says.

Every file is optional. The import uses the files you give it. A row that needs a record of a file you did not give uses the record in Books, or it is an error that names what is missing.

## Include history: on or off

The Files step has the **Include history** switch. It is off at first.

- **Off** starts Books on the starting date. The balances come from the Trial Balance, and Books has no transactions before that date.
- **On** brings every QuickBooks transaction from the history start through the starting date as a posted journal entry, the stock with its history, and the open invoices and unpaid bills as documents. The balances, the stock and the open amounts at the history start are worked out from the reports of the starting date. It needs the Journal report and the **History start**, and Books must have no opening balances yet.

The Files step shows the two choices side by side. For the full comparison, the rules of the history and the clearing accounts, see [Include history: on or off](help://books-quickbooks-import:include-history).

## Export the files from QuickBooks Online

Export one file for each kind of data. The import reads CSV files and Excel files (`.xlsx` and `.xls`), from the first sheet.

To find a report in QuickBooks Online, type its name in the search box at the top, or look for it under Reports.

### Chart of accounts

Go to **Accounting → Chart of accounts**, select **Run report** to open the Account List report, then select **Export** and **Export to Excel** or **Export as CSV**.

### Customers

Go to **Sales → Customers & leads** (in some layouts, **Customer Hub**) and select **Export table**. QuickBooks gives the Customers list as an old-format Excel file (`.xls`). The import reads the `.xls` file as QuickBooks gives it: add it as it is.

### Vendors

Go to **Expenses → Vendors** and select **Export table**. QuickBooks gives the Vendors list as an old-format Excel file (`.xls`). The import reads it as QuickBooks gives it, as for customers.

### Products and services

Go to **Sales → Products & services** and select **Export table**. QuickBooks gives a CSV file.

### Inventory value

Run the **Inventory Valuation Summary** report as of the starting date, then select **Export to Excel** or **Export as CSV**. The import takes the opening quantity and the opening value of each Inventory item from this file. Without it, an Inventory item gets the quantity on hand of the products file at its purchase cost.

With Include history on, the opening stock of each Inventory item at the history start is the stock of this file less the stock changes of the period in the Inventory Valuation Detail. Without the Detail, it is the stock of this file at the history start, and the stock changes of the period are not brought. The stock at the history start is worked out from this file, as of the starting date, less the period. Without this file, the opening stock is worked out from the Inventory Valuation Detail.

This report exists only when inventory tracking is on (**Settings → Account and settings → Sales → Track inventory quantity on hand**). A company without inventory tracking skips this file.

### Opening balances

Run the **Trial Balance** report with **Report period** set to **Custom**, from the first day of the fiscal year to the starting date, and the **Accrual** method. Then export it to Excel or as CSV. With a shorter period, the income and expense rows hold only part of the year. The asset, liability and equity rows become one opening balance entry dated the starting date. The income and expense rows of this fiscal year become one journal entry with the memo "QuickBooks import: income and expenses through" and the date.

With Include history on, the import writes an opening balance entry, dated the day before the history starts. The balances at the history start are worked out from the Trial Balance of the starting date, less the transactions of the period. The open balances of the customers and vendors and the opening stock of the items come in their own entries. Together with the opening balance entry, they are the Trial Balance less the transactions of the history. Thus the balance sheet accounts are not checked against the Journal. The income and expense accounts are checked only when the history starts on the first day of the fiscal year: a difference between the history and the Trial Balance is then an error of that account on the Review step. When the history starts later in the fiscal year, the income and expenses before the history start become one journal entry with the memo "QuickBooks import: income and expenses through" and the day before the history starts. When the history starts before the fiscal year, the history brings the income and expenses.

The opening balance entry that an earlier import with Include history on wrote for the same history does not count as opening balances: you can import again. Other opening balances, for example from the Opening balances screen or from an import with Include history off, are an error on the Review step: "Books has opening balances already. A history import needs a book with no opening balances." When the opening balances of the earlier import do not agree with the files, see [Include history: on or off](help://books-quickbooks-import:include-history).

### Open purchase orders

Run the **Open Purchase Order Detail** report with a period that holds every open order (the default period, "This month to date", does not), then export it. Each QuickBooks order becomes one Books purchase order at its open quantity, with the memo "QuickBooks PO" and the order number.

This report exists only when purchase orders are on (**Settings → Account and settings → Expenses → Use purchase orders**). A company without purchase orders skips this file.

### History

Only with **Include history** on. Run the **Journal** report with **Report period** set to **All Dates**, then export it. Each QuickBooks transaction dated from the history start through the starting date becomes one posted journal entry, with the QuickBooks type, number, name and memo. An earlier or a later transaction is skipped. With Include history on, this file is required.

A payment or credit line of the history settles the invoice or bill line that it pays, so a paid invoice or bill does not show as an open item in Books. For how the import pairs them, see [Include history: on or off](help://books-quickbooks-import:include-history).

### Inventory history

Only with **Include history** on. Run the **Inventory Valuation Detail** report with **Report period** set to **All Dates**, then export it. Each stock movement becomes an inventory adjustment at the quantity and the value of QuickBooks. Without this file, the stock changes of the period are not brought.

### A/R Aging Detail

Only with **Include history** on. Run the **A/R Aging Detail** report (**Reports → A/R Aging Detail**), then export it. Set the report date to the starting date. Each open invoice becomes a Books invoice for its open balance, which you can collect.

### A/P Aging Detail

Only with **Include history** on. Run the **A/P Aging Detail** report (**Reports → A/P Aging Detail**), then export it. Set the report date to the starting date. Each unpaid bill becomes a Books bill for its open balance, which you can pay.

## Export the files from QuickBooks Desktop

Export one file for each kind of data. QuickBooks Desktop gives the chart of accounts, the customers, the vendors and the items in one Lists file. It gives the other kinds as reports: run each report, then export it as CSV or Excel. The import reads `.csv`, `.xlsx` and `.xls` report files. Run each report as its section says.

QuickBooks Desktop cuts a CSV report export at 32,768 rows and gives no warning. The import refuses a cut file: see the section on a long Journal below.

### Lists

Export: File → Utilities → Export → Lists to IIF Files. In the dialog, select the Chart of Accounts, Customer List, Vendor List, Item List and Other Names List. QuickBooks writes one `.iif` file. The Lists file gives the chart of accounts, the customers, the vendors and the items.

### Inventory value

Reports → Inventory Valuation Summary report, as of the starting date. The import takes the opening quantity and the opening value of each Inventory item from this file.

### Opening balances

Reports → Trial Balance report, as of the starting date, accrual basis.

### Open purchase orders

Reports → Open Purchase Orders Detail report, all dates.

### History

Only with **Include history** on. Reports → Journal report, from the history start through the starting date, in one file or more. With Include history on, this file is required.

### Inventory history

Only with **Include history** on. Reports → Inventory Valuation Detail report, all dates.

### A/R Aging Detail

Only with **Include history** on. Reports → A/R Aging Detail report, as of the starting date. Set the report date to the starting date.

### A/P Aging Detail

Only with **Include history** on. Reports → A/P Aging Detail report, as of the starting date. Set the report date to the starting date.

## QuickBooks Desktop: a long Journal in more than one file

A long Journal is cut at 32,768 rows. Export it in ranges of dates, one file for each range, and add all the files to the History block. For the steps, the refusal text and the warning for a time with no transactions, see [QuickBooks Desktop: a long Journal in more than one file](help://books-quickbooks-import:desktop-journal-files).

## Step 1: Files

1. Choose the **Source**: QuickBooks Online or QuickBooks Desktop. It sets the blocks and the export name of each block. When you add a file of the other product, the choice changes to the product of the file. A QuickBooks Desktop file is the Lists file (`.iif`) and the report files.
2. Type the **Starting date**. When the date is empty, the Trial Balance file fills it with the date of the report.
3. To bring the history, turn on **Include history**. Four more blocks show: History, Inventory history, A/R Aging Detail and A/P Aging Detail, and the field **History start** shows under the switch. The line under the field says: Transactions from this day through the starting date come in. Balances, stock and open amounts at this day are worked out from the reports. The text under the switch compares the two choices; its help icon opens the full text.
4. Select **Choose files** and choose all your files at once. On the web you can also drop the files onto the upload area.
5. The import recognises each file by its column headings and shows it in the block of its kind, with its row count. A file that it does not recognise shows under **Not recognised**: use its **Use as** picker to give it a kind. A file over 10 MB, a file with more than 20 000 rows, a file that is not CSV, `.xlsx`, `.xls` or `.iif`, and a file that cannot be read are refused, with the reason. An `.xls` file with a password, or one from Excel 4.0 or older, is refused too: remove the password, or save the file as `.xlsx`, then add it again.
6. Select **Continue** (⌘↵).

## Step 2: Map columns

For each file, the import shows each field with the column it found for it. A field with a column has a check; a field without one shows **Not mapped**, or **Required** when the import needs it. A file whose required fields all have a column is folded with the line **All columns matched**.

Change a column with its picker. For a file with dates, check the **Date format**. Then select **Continue** (⌘↵).

## Step 3: Review

The import asks the server for the plan and shows one tab for each file, with its counts of Ready, Skipped and Error rows. Each row shows its row number in the file, its name, a detail and its status:

- **Ready**: the import writes the record.
- **Skipped**: the import leaves the row, with the reason. A row whose record exists in Books already is skipped.
- **Error**: the row is not imported, with the reason, for example "No account named Shipping income." The other rows of the file are imported.

With a Journal that has times of more than 31 days with no transactions, the step shows a warning for each time, above the Import action, and the box **The company had no transactions in these times.** The action stays off until you select the box. When a Journal file is missing, add it instead. For the texts, see [QuickBooks Desktop: a long Journal in more than one file](help://books-quickbooks-import:desktop-journal-files).

Use the chips over the list to show All, Ready, Skipped or Error rows. The **Notes** above the tabs say what the run changes outside the rows and what it leaves out.

With a Trial Balance file, the switch **Bring this fiscal year's income and expenses** is on at first. Turn it off to leave the income and expense rows out. With Include history on, the switch shows only when the history starts later in the fiscal year: it then brings the income and expenses before the history start.

With **Include history** on, the review has a tab for each history file too. One transaction of the Journal is one row. When there is no Journal file, the Notes say so, and nothing of the history is imported. With Include history off, each row of a history file is skipped.

To change a column, select **Back**. When the rows are right, select **Import N records** (⌘↵). When no row is Ready, the button is off, and the step says "Nothing to import: every row exists already or has an error."

## Step 4: Import

The import writes the Ready rows in this order: accounts, customers, vendors, products and services, opening balances, income and expenses, purchase orders. Each kind shows how many of its records are written. Keep the screen open until the import is finished.

With Include history on, the import writes the accounts, the customers, the vendors, the products and services and the clearing accounts first. Then it writes the journal entries, the inventory adjustments, the invoices and the bills, day by day.

When the import is finished, each kind shows how many records were imported and how many were skipped. Select **Open Books** to see them, or **Import more files** to start again with an empty Files step.

When Books refuses a record, the import stops and shows the row, its name, the reason and how many records were imported before it. Fix the file, select **Back to review**, select **Back** until you are on the Files step, add the fixed file (it replaces the old one), and import again. When the connection fails, the import stops at the row it was writing: select **Back to review** and import again.

## What is not imported

- Open balances of customers and vendors, with Include history off. Accounts receivable and Accounts payable come in as one total each, in the opening balance entry. With Include history on, the open invoices and the unpaid bills come in as documents.
- Bundles. QuickBooks does not export the parts of a bundle, so a bundle row is skipped: create the bundle in Books.
- History before the starting date, with Include history off: invoices, bills, payments and other transactions. The opening balances hold their totals.
- Documents of the history, with Include history on: closed invoices and bills, payments, credit memos, vendor credits and sales receipts come in as journal entries, not as documents. Closed purchase orders do not come in.
- Changes to records that exist. An account, customer, vendor or product that Books has already is never changed.
- Opening balances, when Books has an opening balance entry already. With Include history off, to replace it, use the Books Opening balances screen. With Include history on, the history needs a book with no opening balances other than its own opening balance entry: see [Include history: on or off](help://books-quickbooks-import:include-history).
- Opening stock, when Books has an opening balance entry already: the items get no opening stock. The Inventory value rows of items that are not in Books yet are errors, and those items come in without stock. Import the inventory in the same run as the Trial Balance. With Include history on, a new item that has opening stock is not created until you void that entry.

## Run the import again

You can run the import again with the same files: rows that exist are skipped, so a second run imports only what the first run did not. After a run that stopped, fix the file and import again; the records of the first run are not written twice. With Include history on, a journal entry, an adjustment, an invoice or a bill that an earlier run posted is skipped too. When an earlier run left a journal entry, an adjustment, an invoice or a bill as a draft, the draft is posted. When a journal entry of an earlier run must now carry an open invoice, an unpaid bill or a stock move that it did not carry, the row is an Error: void the entry (or delete the draft) in Books, then import again. A draft that carries an open invoice, an unpaid bill or a stock move that the file no longer has is an Error too: delete the draft in Books, then import again.

## From the command line

To run the same import from a terminal or a script, see [the command line](help://books-quickbooks-import:command-line).
