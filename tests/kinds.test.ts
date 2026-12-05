import {
    KindAccountsExport,
    KindHistoryExport,
    KindInventoryHistoryExport,
    KindListsExport,
    KindOpenInvoicesExport,
    KindUnpaidBillsExport,
    SourceDesktop,
    SourceOnline,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import { describe, expect, it } from 'vitest'
import {
    ALL_KINDS,
    HISTORY_KINDS,
    isSourceId,
    KINDS,
    kindIdOf,
    kindName,
    shownKinds,
    USE_AS_KINDS,
} from '../tinycld/books-quickbooks-import/lib/kinds'

const DESKTOP_IDS = ['lists', 'inventory', 'balances', 'purchase-orders']

// The brief asserts these four Desktop texts word for word, so they stay literal.
const DESKTOP_EXPORTS = [
    'File → Utilities → Export → Lists to IIF Files',
    'Inventory Valuation Summary report, as of the starting date',
    'Trial Balance report, as of the starting date, accrual basis',
    'Open Purchase Orders Detail report, all dates',
]

const CUTOVER_IDS = [
    'accounts',
    'customers',
    'vendors',
    'products',
    'inventory',
    'balances',
    'purchase-orders',
]

const HISTORY_IDS = ['history', 'inventory-history', 'open-invoices', 'unpaid-bills']

describe('kinds', () => {
    // The order of the spec's Terms table, which the Files step shows.
    it('lists the seven kinds in the order of the Terms table', () => {
        expect(KINDS.map(kind => kind.id)).toEqual(CUTOVER_IDS)
    })

    // Full history spec 2: the four kinds come after the seven, in this order.
    it('lists the four history kinds after the seven', () => {
        expect(HISTORY_KINDS.map(kind => kind.id)).toEqual(HISTORY_IDS)
        expect(ALL_KINDS.map(kind => kind.id)).toEqual([...CUTOVER_IDS, ...HISTORY_IDS, 'lists'])
    })

    it('names the QuickBooks Online export of each history kind', () => {
        expect(HISTORY_KINDS.map(kind => kind.exportName)).toEqual([
            KindHistoryExport,
            KindInventoryHistoryExport,
            KindOpenInvoicesExport,
            KindUnpaidBillsExport,
        ])
    })

    it('names a kind, and the income and expenses group', () => {
        expect(kindName('accounts')).toBe('Chart of accounts')
        expect(kindName('purchase-orders')).toBe('Open purchase orders')
        expect(kindName('income-expenses')).toBe('Income and expenses')
        expect(kindName('history')).toBe('History')
        expect(kindName('inventory-history')).toBe('Inventory history')
        expect(kindName('open-invoices')).toBe('A/R Aging Detail')
        expect(kindName('unpaid-bills')).toBe('A/P Aging Detail')
    })

    it('gives no kind id for a file of no kind', () => {
        expect(kindIdOf('')).toBeUndefined()
        expect(kindIdOf('income-expenses')).toBeUndefined()
        expect(kindIdOf('balances')).toBe('balances')
        expect(kindIdOf('history')).toBe('history')
        expect(kindIdOf('unpaid-bills')).toBe('unpaid-bills')
    })

    it('shows the history kinds when the choice is on', () => {
        expect(shownKinds(SourceOnline, false, []).map(kind => kind.id)).toEqual(CUTOVER_IDS)
        expect(shownKinds(SourceOnline, true, []).map(kind => kind.id)).toEqual([
            ...CUTOVER_IDS,
            ...HISTORY_IDS,
        ])
    })

    // A file must never be hidden: its rows are planned (Skipped) with the choice off.
    it('shows a history kind that holds a file when the choice is off', () => {
        const shown = shownKinds(SourceOnline, false, ['accounts', 'open-invoices'])
        expect(shown.map(kind => kind.id)).toEqual([...CUTOVER_IDS, 'open-invoices'])
    })

    it('ends the kinds with lists', () => {
        expect(ALL_KINDS.map(kind => kind.id).at(-1)).toBe('lists')
        expect(kindIdOf('lists')).toBe('lists')
        expect(kindName('lists')).toBe('Lists')
    })

    it('shows the four Desktop kinds with their Desktop exports', () => {
        const shown = shownKinds(SourceDesktop, false, [])
        expect(shown.map(kind => kind.id)).toEqual(DESKTOP_IDS)
        expect(shown.map(kind => kind.exportName)).toEqual(DESKTOP_EXPORTS)
    })

    it('shows the Desktop history kinds with their Desktop exports', () => {
        const shown = shownKinds(SourceDesktop, true, [])
        expect(shown.map(kind => kind.id)).toEqual([...DESKTOP_IDS, ...HISTORY_IDS])
        expect(shown.map(kind => kind.exportName)).toEqual([
            ...DESKTOP_EXPORTS,
            'Journal report, from the history start through the starting date, in one file or more',
            'Inventory Valuation Detail report, all dates',
            'A/R Aging Detail report, as of the starting date',
            'A/P Aging Detail report, as of the starting date',
        ])
    })

    // A file must never be hidden, also when the user turns the Source choice back.
    it('keeps a kind that holds a file in the other source', () => {
        const desktop = shownKinds(SourceDesktop, false, ['accounts', 'open-invoices'])
        expect(desktop.map(kind => kind.id)).toEqual([...DESKTOP_IDS, 'open-invoices', 'accounts'])
        expect(desktop.find(kind => kind.id === 'accounts')?.exportName).toBe(KindAccountsExport)

        const online = shownKinds(SourceOnline, false, ['lists'])
        expect(online.map(kind => kind.id)).toEqual([...CUTOVER_IDS, 'lists'])
        expect(online.at(-1)?.exportName).toBe(KindListsExport)
    })

    // An IIF file is always read as lists, so no CSV is "used as" lists.
    it('leaves lists out of Use as', () => {
        expect(USE_AS_KINDS.map(kind => kind.id)).toEqual(
            ALL_KINDS.map(kind => kind.id).filter(id => id !== 'lists')
        )
    })

    it('knows the two sources', () => {
        expect(isSourceId('quickbooks-online')).toBe(true)
        expect(isSourceId('quickbooks-desktop')).toBe(true)
        expect(isSourceId('')).toBe(false)
    })
})
