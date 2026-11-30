import type { Collection } from '@tanstack/db'
import { collectionByName } from '@tinycld/core/lib/pocketbase'
import type {
    BooksAccessRow,
    BooksAccountRow,
    BooksCustomerRow,
    BooksHistoryLineRow,
    BooksHistoryRecordRow,
    BooksJournalEntryRow,
    BooksProductRow,
    BooksPurchaseOrderRow,
    BooksSettingsRow,
    BooksVendorRow,
} from '../types'
import { WRITTEN_COLLECTIONS, type WrittenCollectionName } from './written-collections'

// The Books collections the import reads or writes. `useStore('books_…')` does not
// typecheck in an assembly without Books (CI checks the package that way), so each is
// found by name at run time: undefined when Books is not installed.
export type BooksCollectionName = 'books_access' | 'books_settings' | WrittenCollectionName

// A row the import does not read field by field: it has its id and nothing more.
interface BooksRecord {
    id: string
}

// The row type of each collection, from the local interfaces of types.ts.
interface BooksRows {
    books_access: BooksAccessRow
    books_accounts: BooksAccountRow
    books_customers: BooksCustomerRow
    books_vendors: BooksVendorRow
    books_products: BooksProductRow
    books_settings: BooksSettingsRow
    books_journal_entries: BooksJournalEntryRow
    books_journal_lines: BooksHistoryLineRow
    books_purchase_orders: BooksPurchaseOrderRow
    books_purchase_order_lines: BooksRecord
    books_inventory_adjustments: BooksHistoryRecordRow
    books_inventory_adjustment_lines: BooksRecord
    books_invoices: BooksHistoryRecordRow
    books_invoice_lines: BooksRecord
    books_bills: BooksHistoryRecordRow
    books_bill_lines: BooksRecord
}

export type BooksCollection<N extends BooksCollectionName> = Collection<BooksRows[N], string>

// A record body of the plan (`RecordWrite.body`, parsed): the server names the fields,
// so the package knows only the id.
export type RecordBody = { id: string } & Record<string, unknown>

// The collections a plan writes (lib/written-collections.ts).
const WRITTEN: readonly BooksCollectionName[] = WRITTEN_COLLECTIONS

// The one cast of a Books collection in the package: core types a collection found by
// name as the union of every registered collection, and the local row interface is what
// this package knows of the Books row.
function found<Row extends object>(name: string): Collection<Row, string> | undefined {
    return collectionByName(name) as unknown as Collection<Row, string> | undefined
}

export function booksCollection<N extends BooksCollectionName>(
    name: N
): BooksCollection<N> | undefined {
    return found<BooksRows[N]>(name)
}

// Reads the written collections of `names` again from the server: each live query's
// subset is fetched again, so rows the server stored without an answer to this client
// enter the store. A name that is not a written collection is passed over.
export async function reloadWrittenCollections(names: readonly string[]): Promise<void> {
    const stores = WRITTEN.filter(name => names.includes(name))
        .map(name => collectionByName(name))
        .filter(store => store !== undefined)
    await Promise.all(stores.map(store => store.reload()))
}

// The collection a write of the plan names, or undefined when it is not a collection the
// plan writes or Books is not installed.
export function booksWriteCollection(name: string): Collection<RecordBody, string> | undefined {
    if (!WRITTEN.some(entry => entry === name)) return undefined
    return found<RecordBody>(name)
}
