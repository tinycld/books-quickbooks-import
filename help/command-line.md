---
title: QuickBooks import from the command line
summary: Import QuickBooks Online exports into Books from a terminal or a script, with or without the full history, check a file before you import it, and read the description of each import command.
tags: [quickbooks, import, cli, command line, terminal, scripts, agents, json, cutover, full history, history]
order: 10
---

To import QuickBooks Online data from a terminal or a script, use the `books-quickbooks-import` commands of the `tinycld` tool. They take the same exported files as the screen "Import from QuickBooks", send them to the same server step, and write the same records: see [Import from QuickBooks](help://books-quickbooks-import:import-from-quickbooks) for the files to export.

## Before you start

Download the tool and sign in: see [Command line tool](help://core:command-line).

```
tinycld auth login {{server-host}}
```

The commands for the books themselves are in [Books from the command line](help://books:command-line).

## To list the import sources

1. Run the `sources` command:

    ```
    tinycld books-quickbooks-import sources
    ```

2. Read the table. Each row is one kind of QuickBooks data: its id, its name, the file formats and the import modes. This version imports QuickBooks Online CSV and Excel (`.xlsx` and `.xls`) files in the `cutover` and `full-history` modes. QuickBooks gives the Customers and Vendors lists as `.xls` files: give them to the import as they are.

You can type `qb-import` in place of `books-quickbooks-import`:

```
tinycld qb-import sources
```

## To check a file

1. Run the `inspect` command with the path of the file:

    ```
    tinycld books-quickbooks-import inspect trial-balance.csv
    ```

2. Read the result: the kind of the file, its row count, the as-of date of a report, its headings, and for each field the heading of the column that the import suggests, or "not mapped". The command writes nothing.

When the server cannot use the file, the command fails with the file name and the problem, for example "notes.txt: Not a CSV or Excel file.".

## To write the input document

The `cutover plan` and `cutover run` commands read their options from a JSON document:

```json
{
    "date": "2026-06-30",
    "files": {
        "accounts": "exports/accounts.csv",
        "customers": "exports/customers.xls",
        "vendors": "exports/vendors.xls",
        "products": "exports/products.csv",
        "inventory": "exports/inventory-valuation.xlsx",
        "balances": "exports/trial-balance.csv",
        "purchase-orders": "exports/open-purchase-orders.xlsx"
    },
    "mappings": {
        "accounts": { "name": "Account Name", "description": "Description" }
    },
    "date_format": { "purchase-orders": "M/D/YYYY" },
    "income_and_expenses": true
}
```

- `date` is the starting date, written YYYY-MM-DD.
- `files` holds the path of each file by its kind: `accounts`, `customers`, `vendors`, `products`, `inventory`, `balances` and `purchase-orders`, and for a full history also `history`, `inventory-history`, `open-invoices` and `unpaid-bills`. Give one file or more. A relative path is relative to the folder you run the command in.
- `mappings` is optional. For a kind, it gives the heading of the column of each field. A field that it does not name keeps the column that `inspect` suggests. The field ids are in the `fields` of `inspect --json`.
- `date_format` is optional: `M/D/YYYY`, `D/M/YYYY` or `YYYY-MM-DD` for the dates of a file. Without it, the import uses the format that `inspect` suggests.
- `income_and_expenses` is optional. When it is `false`, the income and expense rows of the trial balance are not imported. Without it, they are. With `history`, it counts only when the history starts later in the fiscal year: it then brings the income and expenses before the history start.
- `history` is optional. When it is `true`, the import brings the full history (the `full-history` mode), as **Include history** does on the screen: see [Include history: on or off](help://books-quickbooks-import:include-history). The `history` file (the Journal report) is then required. Without the key, or with `false`, the import is a cutover, and each row of a history file is skipped.

A kind, a field or a heading that does not exist stops the command before it asks for the plan or writes anything, and the message names it.

### A full history

To bring every transaction before the starting date, set `history` to `true` and give the Journal report. The other three history files are optional.

```json
{
    "date": "2026-06-30",
    "history": true,
    "files": {
        "accounts": "exports/accounts.csv",
        "customers": "exports/customers.xls",
        "vendors": "exports/vendors.xls",
        "products": "exports/products.csv",
        "history": "exports/journal.csv",
        "inventory-history": "exports/inventory-valuation-detail.csv",
        "open-invoices": "exports/open-invoices.csv",
        "unpaid-bills": "exports/unpaid-bills.csv"
    }
}
```

The four reports are Journal, Inventory Valuation Detail, A/R Aging Detail and A/P Aging Detail. For A/R Aging Detail and A/P Aging Detail: Set the report date to the starting date. Run the other two reports with All Dates. The commands are the same: `cutover plan` shows the plan, and `cutover run` imports.

- With `history`, the import writes an opening balance entry from the Trial Balance file (`balances`), dated the day before the history starts. The open balances of the customers and vendors and the opening stock of the items come in their own entries. Together with the opening balance entry, they are the Trial Balance less the transactions of the history. The income and expense accounts are checked only when the history starts on the first day of the fiscal year: a difference between the history and the Trial Balance is then an error of that account in the plan. When the history starts later in the fiscal year, the income and expenses before the history start become one journal entry of the same date. When the history starts before the fiscal year, the history brings the income and expenses.
- The opening balance entry that an earlier run with `history` wrote for the same history does not count as opening balances: you can run the command again. Other opening balances are an error in the plan: "Books has opening balances already. A history import needs a book with no opening balances."
- The opening stock of each Inventory item is the stock of the Inventory Valuation Summary (the `inventory` file) at the history start, less the stock changes of the period in the Inventory Valuation Detail (`inventory-history`). An `inventory` row is Ready, or Skipped as `already exists`, with that derivation in its detail. Without the Detail, the stock changes of the period are not brought. Without an `inventory` file, the opening stock is worked out from the Inventory Valuation Detail.
- Each open invoice and each unpaid bill becomes a Books document for its open balance. A part-paid invoice or bill comes in for its open balance only.

## To see the plan

1. Run `cutover plan` with the document:

    ```
    tinycld books-quickbooks-import cutover plan --input cutover.json
    ```

2. Read the plan: for each kind, the Ready, Skipped and Error counts; then every row with its status and its reason; then the notes. The command writes nothing.

## To import the files

1. Run `cutover run` with the same document and `--yes`:

    ```
    tinycld books-quickbooks-import cutover run --input cutover.json --yes
    ```

2. Read the result: for each kind, the rows imported and the rows skipped, then the collection and the id of each record that the run created.

Without `--yes`, the command writes nothing and names the flag. When no row is Ready, it says "Nothing to import: every row exists already or has an error." and writes nothing.

The run writes in the order of the screen, and each group of records is stored completely or not at all. When Books refuses a record, the run stops with the exit code of the refusal and a message that names the kind, the row and the name, the server's reason and the number of records imported before that row. When the connection fails and the tool cannot tell whether a group was stored, the run stops too. In both cases, the message ends with "Run the command again: rows that exist are skipped." Correct the cause and run the same command again.

## To use the commands from a script

1. Add `--json` to a command. The command then prints exactly one JSON document: its result, or an `error` document when it failed. The `message` of the `error` document of a stopped run is the same text that the terminal shows.

    ```
    tinycld books-quickbooks-import sources --json
    ```

2. To read what each command takes and prints, run the `schema` command. It prints the exit codes, the shape of the `error` document, and, for each command, its arguments, its flags, the JSON Schema of its input document and the JSON Schema of its result.

    ```
    tinycld books-quickbooks-import schema
    tinycld books-quickbooks-import schema cutover run
    ```

> **Tip:** A script can rely on the exit code. `0` means that the command did what you asked, `2` means that the call is wrong (for example a misspelled kind, or `cutover run` without `--yes`), `6` means that Books refused a record, and `7` means that the server did not answer.
