# books-quickbooks-import

QuickBooks Import brings data from QuickBooks into Books, the accounting
package of [tinycld](https://tinycld.org/). It is a package of its own: it
imports no Books code and reaches the books only through the server's record
API, so every Books rule checks an imported record as it checks a record
typed in the app.

This version is the scaffold: the package, its manifest and its command
group. It imports no data yet.

In the app, a Books admin imports a QuickBooks Online cutover from the screen
"Import from QuickBooks" (the link is in the Books sidebar): the lists, the
inventory, the opening balances as of a starting date and the open purchase
orders. The server reads the exported files and plans the run
(`POST /api/books-quickbooks-import/plan`); the app writes the plan's records
through the record API, one transaction for each group, and a second run with
the same files skips every row that exists. The help topic
`help/import-from-quickbooks.md` tells the user how.

## Development

The package is one member of a tinycld workspace, next to `tinycld` and
`books`. Clone it into the workspace root, register it, then install at the
root.

```sh
git clone git@github.com:tinycld/books-quickbooks-import.git

# At the WORKSPACE ROOT. The generator adds the new member to the root files;
# the install then links it. Never install inside a member.
(cd tinycld && pnpm run packages:generate)
pnpm install
```

## Command line

`cli/` is a Go module of its own. The manifest's `cli` field makes the app
shell's generator link it into the `tinycld` tool, where it adds the
`books-quickbooks-import` command group (short name `qb-import`). The module
imports nothing from Books: a command is a client of the server's record API.

A command that does work is built with `newCommand` (`cli/command.go`). That
gives it `--json` output, the JSON error document, the exit codes of the
`tinycld` tool and an entry in `tinycld books-quickbooks-import schema`. A
command that takes its options as a JSON document reads it with `bindInput`
and `readInput` (`cli/input.go`). A command that adds an import also adds its
source to `sources` (`cli/sources.go`). The help topic `help/command-line.md`
names every command; `tests/help-command-line.test.ts` holds the two
together.

## Checks

From this directory:

```sh
pnpm exec tinycld-pkg check
(cd cli && go mod download && test -z "$(gofmt -l .)" && go vet ./... && go test ./...)
```
