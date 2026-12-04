import { describe, expect, it } from 'vitest'
import { openingLinesOf } from '../tinycld/books-quickbooks-import/lib/opening-lines'

describe('opening lines', () => {
    it('turns the lines of the opening entry into the payload', () => {
        const rows = [
            { account: 'acctchecking001', debit: 70000, credit: 0 },
            { account: 'acctloan0000001', debit: 0, credit: 40000 },
            { account: 'accteq000000001', debit: 0, credit: 30000 },
        ]
        expect(openingLinesOf(rows)).toEqual([
            { account: 'acctchecking001', debit: 70000, credit: 0 },
            { account: 'acctloan0000001', debit: 0, credit: 40000 },
            { account: 'accteq000000001', debit: 0, credit: 30000 },
        ])
    })

    it('gives [] for no lines', () => {
        expect(openingLinesOf([])).toEqual([])
        expect(openingLinesOf(undefined)).toEqual([])
    })

    it('fills the blank side with 0 and sends whole cents, with no float drift', () => {
        const rows = [
            { account: 'acctchecking001', debit: (0.1 + 0.2) * 100 },
            { account: 'acctloan0000001', credit: 0.3 * 100 },
        ]
        expect(openingLinesOf(rows)).toEqual([
            { account: 'acctchecking001', debit: 30, credit: 0 },
            { account: 'acctloan0000001', debit: 0, credit: 30 },
        ])
    })
})
