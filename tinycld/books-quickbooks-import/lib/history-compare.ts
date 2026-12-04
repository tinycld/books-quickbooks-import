// The comparison of the two choices of "Include history" on the Files step (full history
// spec 10.1, the On column as changed by the Desktop spec 10.6), word for word. The full
// text is the help topic help/include-history.md.

export interface HistoryColumn {
    title: string
    points: readonly string[]
}

export const HISTORY_OFF: HistoryColumn = {
    title: 'Off: start from the starting date',
    points: [
        'Balances come from the Trial Balance, as of the starting date.',
        'Accounts receivable and Accounts payable come in as one total each. There are no open invoices or bills to collect or pay.',
        'Open purchase orders and stock on hand come in.',
        'Books has no transactions before the starting date. Reports for earlier periods are empty.',
        'You export fewer files.',
    ],
}

export const HISTORY_ON: HistoryColumn = {
    title: 'On: bring the full history',
    points: [
        'Every QuickBooks transaction from the history start through the starting date comes in as a posted journal entry. Reports for that period match QuickBooks.',
        'Balances, stock and open amounts at the history start are worked out from the reports of the starting date.',
        "Stock comes in with its history, at QuickBooks' costs.",
        'Open invoices and unpaid bills come in as documents that you can collect and pay.',
        'You export four more reports: Journal, Inventory Valuation Detail, A/R Aging Detail, A/P Aging Detail.',
        'Books must have no opening balances yet.',
    ],
}

export const HISTORY_CLOSING =
    'Choose Off for a clean start. Choose On to keep the full ledger and to continue to collect and pay.'
