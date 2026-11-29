// The vocabulary of the import (Books design spec, "Packages").

/** Where the data comes from: QuickBooks Online exports, or a QuickBooks Desktop IIF file. */
export type ImportSource = 'quickbooks-online' | 'quickbooks-desktop'

/** Cutover brings the lists and the opening balances as of a date; full history brings every transaction. */
export type ImportMode = 'cutover' | 'full-history'
