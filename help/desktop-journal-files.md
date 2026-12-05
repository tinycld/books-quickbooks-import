---
title: "QuickBooks Desktop: a long Journal in more than one file"
summary: Export a long QuickBooks Desktop Journal in ranges of dates, add every file to the History block, and confirm the times with no transactions.
tags: [quickbooks desktop, journal, history, import, "32,768 rows", cut report]
order: 3
---

To bring a long QuickBooks Desktop Journal into Books, export it in more than one file, one file for each range of dates, and add all the files to the **History** block of the Files step in [Import from QuickBooks](help://books-quickbooks-import:import-from-quickbooks).

## Why one file is not enough

QuickBooks Desktop cuts a CSV report export at 32,768 rows and gives no warning. A long Journal is cut in the middle of its transactions, and QuickBooks still says that the export is done.

You see it in the file: a complete report ends with a Total row, and a cut file has no Total row at its end. The import refuses a cut file with this text:

> QuickBooks Desktop cut this report at 32,768 rows. Export a shorter range of dates.

## Split the Journal by dates

1. In QuickBooks Desktop, open the **Journal** report.
2. Set **Dates: Custom**, then type the **From** and **To** dates of the first range. For example, make one file for each year.
3. Export the report as CSV (or Excel). Repeat for each range, until the ranges together cover the time from the history start through the starting date.
4. Keep each file at 20,000 rows or fewer. A file of the import with more rows is refused with the text "The file has more than 20,000 data rows." Use a shorter range for it.
5. The import reads at most 12 Journal files. When a company needs more files than that, use longer ranges.

## Add all the files

1. On the Files step, turn on **Include history** and choose **QuickBooks Desktop** as the Source.
2. Add all the Journal files to the **History** block. You can choose them together.
3. The block lists each file with its first and last transaction date and its count of rows, in the order of the dates. Select **Remove** to take a file out.

From the command line, give `files.history` a list of the paths: see [the command line](help://books-quickbooks-import:command-line).

## The ranges must not overlap

When the first day of a file is on or before the last day of the file before it, the import refuses the files. The text names both files and says that they both hold transactions of the first day of the later file. Then it says:

> Export the Journal in ranges of dates that do not overlap.

The import reads the dates of the transactions in each file, never the file names. To correct it, export the later range again so that it starts on the day after the earlier range ends.

## Times with no transactions

The import warns when the Journal has a time of more than 31 days with no transactions. It can be a time before the first transaction, a time between two files, or a time after the last transaction. The warning reads:

> `No transactions from <date> to <date>. If a Journal file is missing, add it. If the company had no transactions then, confirm.`

Each `<date>` is a day, written YYYY-MM-DD.

A warning is not an error: nothing is held back by the plan. When a Journal file is missing, add it. When the company had no transactions in that time, turn on the switch **The company had no transactions in these times.** on the Review step. **Import** stays off until you turn it on. A new plan, for example from another file or another date, turns the switch off.

From the command line, `cutover run` stops and prints each warning. When the company had no transactions in these times, run the same command again with `--confirm-journal-gaps`.

## Transactions with no number

To match each row of the A/R Aging Detail and the A/P Aging Detail to its transaction, give each invoice and bill a number (Num) in QuickBooks Desktop.

Only the Journal names a transaction by its id (Trans #). The other reports name a transaction by its type, date, name and number. When two or more transactions of the Journal have the same type, date, name and number (often no number), the import uses the one whose amount equals the open balance of the A/R or A/P Aging Detail row. When it cannot tell which one, the row is an error, and the plan shows one of these texts:

> `<n> transactions of the Journal are <type> <num> · <name> of <date> with the amount <open balance>, so the row cannot be matched to one. Give the transactions a number (Num) in QuickBooks, then export the Journal and the report again.`

> `No transaction <type> <num> · <name> of <date> in the Journal has the Accounts receivable amount <open balance>.` (or the Accounts payable amount, for a bill)

The second text is also shown for an invoice or a bill that is part paid, because its open balance is less than its amount. The transactions stay in the Journal entries of the import, and Books makes no invoice or bill for the row.

To correct it, give the transactions a number (Num) in QuickBooks, then export the Journal and the report again, and add the new files.

## Items that are inactive in QuickBooks

QuickBooks Desktop leaves an inactive item out of the Inventory Valuation Detail and the Inventory Valuation Summary. The Journal still holds the stock changes of the item. The import keeps those amounts on the inventory asset account with no quantity, and the review notes name each such item:

> `The Inventory Valuation Detail does not show the item <item> (it is inactive in QuickBooks). Its stock changes in the Journal, <amount> in all, stay on the inventory asset account with no quantity.`

To bring the quantities of the item, make it active in QuickBooks before you export the reports.

## More about the import

For the other files that a QuickBooks Desktop import takes, and the steps of the import, see [Import from QuickBooks](help://books-quickbooks-import:import-from-quickbooks).
