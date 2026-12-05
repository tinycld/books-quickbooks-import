---
title: Import from QuickBooks
summary: Move a company from QuickBooks Online into Books in one run - the chart of accounts, customers, vendors, products and services, inventory, opening balances and open purchase orders.
tags: [quickbooks, import, cutover, opening balances, chart of accounts, customers, vendors, products, inventory, purchase orders]
order: 1
---

To move a company from QuickBooks Online into Books, export its lists and reports from QuickBooks Online, then give the files to the import in Books. The import brings the lists, the inventory, the opening balances as of a starting date and the open purchase orders in one run.

Only a Books admin can import. To open the import, open Books and select **Import from QuickBooks** in the sidebar.

## Before you start

Choose the **starting date**: the last day that you keep in QuickBooks. The balances and the stock come in as of the end of that day. Run each report below to that day, as its section says.

Every file is optional. The import uses the files you give it. A row that needs a record of a file you did not give uses the record in Books, or it is an error that names what is missing.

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

This report exists only when inventory tracking is on (**Settings → Account and settings → Sales → Track inventory quantity on hand**). A company without inventory tracking skips this file.

### Opening balances

Run the **Trial Balance** report with **Report period** set to **Custom**, from the first day of the fiscal year to the starting date, and the **Accrual** method. Then export it to Excel or as CSV. With a shorter period, the income and expense rows hold only part of the year. The asset, liability and equity rows become one opening balance entry dated the starting date. The income and expense rows of this fiscal year become one journal entry with the memo "QuickBooks import: income and expenses through" and the date.

### Open purchase orders

Run the **Open Purchase Order Detail** report with a period that holds every open order (the default period, "This month to date", does not), then export it. Each QuickBooks order becomes one Books purchase order at its open quantity, with the memo "QuickBooks PO" and the order number.

This report exists only when purchase orders are on (**Settings → Account and settings → Expenses → Use purchase orders**). A company without purchase orders skips this file.

## Step 1: Files

1. Type the **Starting date**. When the date is empty, the Trial Balance file fills it with the date of the report.
2. Select **Choose files** and choose all your files at once. On the web you can also drop the files onto the upload area.
3. The import recognises each file by its column headings and shows it in the block of its kind, with its row count. A file that it does not recognise shows under **Not recognised**: use its **Use as** picker to give it a kind. A file over 10 MB, a file with more than 20 000 rows, a file that is not CSV, `.xlsx` or `.xls`, and a file that cannot be read are refused, with the reason. An `.xls` file with a password, or one from Excel 4.0 or older, is refused too: remove the password, or save the file as `.xlsx`, then add it again.
4. Select **Continue** (⌘↵).

## Step 2: Map columns

For each file, the import shows each field with the column it found for it. A field with a column has a check; a field without one shows **Not mapped**, or **Required** when the import needs it. A file whose required fields all have a column is folded with the line **All columns matched**.

Change a column with its picker. For a file with dates, check the **Date format**. Then select **Continue** (⌘↵).

## Step 3: Review

The import asks the server for the plan and shows one tab for each file, with its counts of Ready, Skipped and Error rows. Each row shows its row number in the file, its name, a detail and its status:

- **Ready**: the import writes the record.
- **Skipped**: the import leaves the row, with the reason. A row whose record exists in Books already is skipped.
- **Error**: the row is not imported, with the reason, for example "No account named Shipping income." The other rows of the file are imported.

Use the chips over the list to show All, Ready, Skipped or Error rows. The **Notes** above the tabs say what the run changes outside the rows and what it leaves out.

With a Trial Balance file, the switch **Bring this fiscal year's income and expenses** is on at first. Turn it off to leave the income and expense rows out.

To change a column, select **Back**. When the rows are right, select **Import N records** (⌘↵). When no row is Ready, the button is off, and the step says "Nothing to import: every row exists already or has an error."

## Step 4: Import

The import writes the Ready rows in this order: accounts, customers, vendors, products and services, opening balances, income and expenses, purchase orders. Each kind shows how many of its records are written. Keep the screen open until the import is finished.

When the import is finished, each kind shows how many records were imported and how many were skipped. Select **Open Books** to see them, or **Import more files** to start again with an empty Files step.

When Books refuses a record, the import stops and shows the row, its name, the reason and how many records were imported before it. Fix the file, select **Back to review**, select **Back** until you are on the Files step, add the fixed file (it replaces the old one), and import again. When the connection fails, the import stops at the row it was writing: select **Back to review** and import again.

## What is not imported

- Open balances of customers and vendors. Accounts receivable and Accounts payable come in as one total each, in the opening balance entry.
- Bundles. QuickBooks does not export the parts of a bundle, so a bundle row is skipped: create the bundle in Books.
- History before the starting date: invoices, bills, payments and other transactions. The opening balances hold their totals.
- Changes to records that exist. An account, customer, vendor or product that Books has already is never changed.
- Opening balances, when Books has an opening balance entry already. To replace it, use the Books Opening balances screen.
- Opening stock, when Books has an opening balance entry already: the items get no opening stock. The Inventory value rows of items that are not in Books yet are errors, and those items come in without stock. Import the inventory in the same run as the Trial Balance.

## Run the import again

You can run the import again with the same files: rows that exist are skipped, so a second run imports only what the first run did not. After a run that stopped, fix the file and import again; the records of the first run are not written twice.

## From the command line

To run the same import from a terminal or a script, see [the command line](help://books-quickbooks-import:command-line).
