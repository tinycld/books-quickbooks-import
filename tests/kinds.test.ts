import { describe, expect, it } from 'vitest'
import { KINDS, kindIdOf, kindName } from '../tinycld/books-quickbooks-import/lib/kinds'

describe('kinds', () => {
    // The order of the spec's Terms table, which the Files step shows.
    it('lists the seven kinds in the order of the Terms table', () => {
        expect(KINDS.map(kind => kind.id)).toEqual([
            'accounts',
            'customers',
            'vendors',
            'products',
            'inventory',
            'balances',
            'purchase-orders',
        ])
    })

    it('names a kind, and the income and expenses group', () => {
        expect(kindName('accounts')).toBe('Chart of accounts')
        expect(kindName('purchase-orders')).toBe('Open purchase orders')
        expect(kindName('income-expenses')).toBe('Income and expenses')
    })

    it('gives no kind id for a file of no kind', () => {
        expect(kindIdOf('')).toBeUndefined()
        expect(kindIdOf('income-expenses')).toBeUndefined()
        expect(kindIdOf('balances')).toBe('balances')
    })
})
