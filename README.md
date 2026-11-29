# books-quickbooks-import

QuickBooks Import brings data from QuickBooks into Books, the accounting
package of [tinycld](https://tinycld.org/). It is a package of its own: it
imports no Books code and reaches the books only through the server's record
API, so every Books rule checks an imported record as it checks a record
typed in the app.

This version is the scaffold: the package, its manifest and its command
group. It imports no data yet.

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

## Checks

From this directory:

```sh
pnpm exec tinycld-pkg check
```
