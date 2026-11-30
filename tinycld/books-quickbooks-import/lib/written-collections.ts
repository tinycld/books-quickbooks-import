// The Books collections a plan writes (cutover spec "Data"; full history spec 11). The
// server names the collection of each write; a name that is not here stops the run at
// its row (lib/apply-writes.ts). This module imports nothing, so a test can hold it to
// the server's golden plans.
export const WRITTEN_COLLECTIONS = [
    'books_accounts',
    'books_customers',
    'books_vendors',
    'books_products',
    'books_journal_entries',
    'books_journal_lines',
    'books_purchase_orders',
    'books_purchase_order_lines',
    'books_inventory_adjustments',
    'books_inventory_adjustment_lines',
    'books_invoices',
    'books_invoice_lines',
    'books_bills',
    'books_bill_lines',
] as const

export type WrittenCollectionName = (typeof WRITTEN_COLLECTIONS)[number]
