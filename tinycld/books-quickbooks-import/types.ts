// The vocabulary of the import (Books design spec, "Packages").

/** Where the data comes from: QuickBooks Online exports, or a QuickBooks Desktop IIF file. */
export type ImportSource = 'quickbooks-online' | 'quickbooks-desktop'

/** Cutover brings the lists and the opening balances as of a date; full history brings every transaction. */
export type ImportMode = 'cutover' | 'full-history'

// The Books rows the import reads, as minimal local interfaces: the package imports no
// Books code, and Books may be absent from the assembly.

/** A Books access level (the `level` of the books_access view). */
export type BooksAccessLevel = 'none' | 'read_only' | 'bookkeeper' | 'admin'

/** One row of the books_access view: the caller's Books level. */
export interface BooksAccessRow {
    id: string
    user: string
    level: BooksAccessLevel
    is_admin: boolean
}
