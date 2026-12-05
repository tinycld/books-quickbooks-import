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

    it('fills the blank side Books leaves out of a row with 0', () => {
        const rows = [
            { account: 'acctchecking001', debit: 10 },
            { account: 'acctloan0000001', credit: 20 },
        ]
        expect(openingLinesOf(rows)).toEqual([
            { account: 'acctchecking001', debit: 10, credit: 0 },
            { account: 'acctloan0000001', debit: 0, credit: 20 },
        ])
    })
})
