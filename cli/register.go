// Package cli contributes the `tinycld books-quickbooks-import` command group.
//
// The module imports no Books code: packages never import each other. An
// import command is an HTTP client of the PocketBase record API, so the Books
// collection rules and guards check a write from here exactly as a write from
// the app.
//
// The commands follow the conventions of the Books commands and are built for
// agents. `tinycld books-quickbooks-import schema` prints the contract: --json
// output, the exit codes of tinycld.org/cli/exitcode, and the schema of every
// command. A new command goes through newCommand, which gives it all of them.
package cli

import (
	"github.com/spf13/cobra"

	"tinycld.org/cli/client"
)

// groupName is the package slug: the shell lists each package under its own
// name.
const groupName = "books-quickbooks-import"

// Register adds the group to the shell. The commands that call the server
// take the client.
func Register(root *cobra.Command, c *client.Client) {
	group := newGroup(groupName, "Import QuickBooks data into Books")
	group.Aliases = []string{"qb-import"}
	group.AddCommand(newSourcesCmd())
	group.AddCommand(newInspectCmd(c))
	group.AddCommand(newCutoverCmd(c))
	group.AddCommand(newSchemaCmd(group))
	root.AddCommand(group)
}
