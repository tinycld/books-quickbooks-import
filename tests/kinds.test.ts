import { describe, expect, it } from 'vitest'
import {
    ALL_KINDS,
    HISTORY_KINDS,
    KINDS,
    kindIdOf,
    kindName,
    shownKinds,
} from '../tinycld/books-quickbooks-import/lib/kinds'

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
        expect(ALL_KINDS.map(kind => kind.id)).toEqual([...CUTOVER_IDS, ...HISTORY_IDS])
    })

    it('names the QuickBooks Online export of each history kind', () => {
        expect(HISTORY_KINDS.map(kind => kind.exportName)).toEqual([
            'Journal report, All Dates',
            'Inventory Valuation Detail report, All Dates',
            'A/R Aging Detail report, as of the starting date',
            'A/P Aging Detail report, as of the starting date',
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
        expect(shownKinds(false, []).map(kind => kind.id)).toEqual(CUTOVER_IDS)
        expect(shownKinds(true, []).map(kind => kind.id)).toEqual([...CUTOVER_IDS, ...HISTORY_IDS])
    })

    // A file must never be hidden: its rows are planned (Skipped) with the choice off.
    it('shows a history kind that holds a file when the choice is off', () => {
        const shown = shownKinds(false, ['accounts', 'open-invoices'])
        expect(shown.map(kind => kind.id)).toEqual([...CUTOVER_IDS, 'open-invoices'])
    })
})
