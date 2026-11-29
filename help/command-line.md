---
title: QuickBooks import from the command line
summary: See which QuickBooks data the tinycld tool imports into Books, and read the description of each import command, from a terminal or a script.
tags: [quickbooks, import, cli, command line, terminal, scripts, agents, json]
order: 10
---

To see which QuickBooks data you can import into Books from a terminal or a script, use the `books-quickbooks-import` commands of the `tinycld` tool.

> **Note:** This version lists the import sources and describes the commands. It imports no data yet, so the list of sources is empty.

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

2. Read the table. Each row is one kind of QuickBooks data: its id, its name, the file formats and the import modes.

You can type `qb-import` in place of `books-quickbooks-import`:

```
tinycld qb-import sources
```

## To use the commands from a script

1. Add `--json` to a command. The command then prints exactly one JSON document: its result, or an `error` document when it failed.

    ```
    tinycld books-quickbooks-import sources --json
    ```

2. To read what each command takes and prints, run the `schema` command. It prints the exit codes, the shape of the `error` document, and, for each command, its arguments, its flags and the JSON Schema of its result.

    ```
    tinycld books-quickbooks-import schema
    tinycld books-quickbooks-import schema sources
    ```

> **Tip:** A script can rely on the exit code. `0` means that the command did what you asked, and `2` means that the call is wrong, for example a misspelled command word.
