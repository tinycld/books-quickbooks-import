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

// The columns of the Books rows that the Review step reads for the plan's snapshot. A
// field that Books leaves empty may be absent from the row, so each optional field is
// optional here too.

/** One row of books_accounts. */
export interface BooksAccountRow {
    id: string
    number?: string
    full_name?: string
    type: string
    detail_type: string
    inactive?: boolean
    parent?: string
}

/** One row of books_customers. */
export interface BooksCustomerRow {
    id: string
    display_name: string
    inactive?: boolean
    parent?: string
}

/** One row of books_vendors. */
export interface BooksVendorRow {
    id: string
    display_name: string
    inactive?: boolean
}

/** One row of books_products: `opening_value` in integer cents. */
export interface BooksProductRow {
    id: string
    name: string
    type: string
    inactive?: boolean
    opening_quantity?: number | null
    opening_value?: number | null
    asset_account?: string
}

/** The one row of books_settings; `close_date` is YYYY-MM-DD or ''. */
export interface BooksSettingsRow {
    id: string
    close_date?: string
    costing_method?: string
    costing_locked?: boolean
    // 1 to 12; the Books default is 1.
    fiscal_year_start_month?: number
}

/** One row of books_journal_entries; `date` is YYYY-MM-DD. */
export interface BooksJournalEntryRow {
    id: string
    date: string
    status: string
    number?: string
    memo?: string
    origin: string
    /** The id of the entry this entry reverses, or absent. */
    reverses?: string
}

/**
 * One row of books_journal_lines, as the history lines read takes it: `debit` and
 * `credit` in integer cents, `settles` the id of the line it settles.
 */
export interface BooksHistoryLineRow {
    id: string
    entry: string
    position: number
    account: string
    customer?: string
    vendor?: string
    debit?: number
    credit?: number
    settles?: string
}

/**
 * What the history reads take from a row of books_journal_entries,
 * books_inventory_adjustments, books_invoices or books_bills: `status` is draft, posted
 * or void.
 */
export interface BooksHistoryRecordRow {
    id: string
    status: string
    number?: string
    memo?: string
}

/** One row of books_purchase_orders. */
export interface BooksPurchaseOrderRow {
    id: string
    vendor: string
    memo?: string
}
