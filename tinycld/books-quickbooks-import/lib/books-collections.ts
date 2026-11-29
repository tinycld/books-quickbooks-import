import type { Collection } from '@tanstack/db'
import { collectionByName } from '@tinycld/core/lib/pocketbase'
import type { BooksAccessRow } from '../types'

// The Books collections the import reads or writes. `useStore('books_…')` does not
// typecheck in an assembly without Books (CI checks the package that way), so each is
// found by name at run time: undefined when Books is not installed.
export type BooksCollectionName =
    | 'books_access'
    | 'books_accounts'
    | 'books_customers'
    | 'books_vendors'
    | 'books_products'
    | 'books_settings'
    | 'books_journal_entries'
    | 'books_journal_lines'
    | 'books_purchase_orders'
    | 'books_purchase_order_lines'

// A row the import does not read field by field: it has its id and nothing more.
interface BooksRecord {
    id: string
}

// The row type of each collection, from the local interfaces of types.ts.
interface BooksRows {
    books_access: BooksAccessRow
    books_accounts: BooksRecord
    books_customers: BooksRecord
    books_vendors: BooksRecord
    books_products: BooksRecord
    books_settings: BooksRecord
    books_journal_entries: BooksRecord
    books_journal_lines: BooksRecord
    books_purchase_orders: BooksRecord
    books_purchase_order_lines: BooksRecord
}

export type BooksCollection<N extends BooksCollectionName> = Collection<BooksRows[N], string>

// The one cast of a Books collection in the package: core types a collection found by
// name as the union of every registered collection, and the local row interface is what
// this package knows of the Books row.
export function booksCollection<N extends BooksCollectionName>(
    name: N
): BooksCollection<N> | undefined {
    return collectionByName(name) as unknown as BooksCollection<N> | undefined
}
