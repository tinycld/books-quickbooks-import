const manifest = {
    name: 'QuickBooks Import',
    slug: 'books-quickbooks-import',
    version: '0.0.1',
    description: 'Import QuickBooks data into Books.',
    // The import writes Books records, so Books must be installed. The package
    // reads and writes them through the PocketBase API only: it imports no
    // Books code (packages never import each other).
    dependencies: ['books'],
    peerVersions: { '@tinycld/core': '>=0.12.0 <0.13.0' },
}

export default manifest
