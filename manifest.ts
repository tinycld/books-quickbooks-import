const manifest = {
    name: 'QuickBooks Import',
    slug: 'books-quickbooks-import',
    version: '0.0.1',
    description: 'Import QuickBooks data into Books.',
    // The import writes Books records, so Books must be installed. The package
    // reads and writes them through the PocketBase API only: it imports no
    // Books code (packages never import each other).
    dependencies: ['books'],
    // No `nav` and no `sidebar`: the import has no rail entry, and its route
    // renders in the app shell with no package sidebar.
    routes: { directory: 'screens' },
    // The way into the import: a link in the Books sidebar, after its navigation.
    // The link component shows itself to a Books admin only.
    sidebarContributions: [
        {
            target: 'books',
            slot: 'sidebar.after-navigation',
            component: 'sidebar-contributions/import-link',
        },
    ],
    help: { directory: 'help' },
    // The `tinycld books-quickbooks-import` commands (cli/). The generator links
    // the module into the CLI shell.
    cli: { package: 'cli', module: 'tinycld.org/packages/books-quickbooks-import/cli' },
    // The inspect and plan routes. They read no stored data.
    server: { package: 'server', module: 'tinycld.org/packages/books-quickbooks-import' },
    // The request and response structs of the routes (server/api); the
    // generator emits their TypeScript types for the app.
    payloads: { package: 'server/api' },
    peerVersions: { '@tinycld/core': '>=0.12.0 <0.13.0' },
}

export default manifest
