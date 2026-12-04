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

A warning is not an error: nothing is held back by the plan. When a Journal file is missing, add it. When the company had no transactions in that time, select the box **The company had no transactions in these times.** on the Review step. **Import** stays off until you select it. A new plan, for example from another file or another date, clears the box.

From the command line, `cutover run` stops and prints each warning. When the company had no transactions in these times, run the same command again with `--confirm-journal-gaps`.

## More about the import

For the other files that a QuickBooks Desktop import takes, and the steps of the import, see [Import from QuickBooks](help://books-quickbooks-import:import-from-quickbooks).
