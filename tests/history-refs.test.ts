import { describe, expect, it } from 'vitest'
import {
    HISTORY_MEMO_PATTERN,
    historyLinesOf,
    historyRefsOf,
    historyReversedOf,
    noHistory,
} from '../tinycld/books-quickbooks-import/lib/history-refs'

describe('history refs', () => {
    // Spec 11: "memo holds `[QB `".
    it('matches a memo that holds the marker of the import', () => {
        expect(HISTORY_MEMO_PATTERN).toBe('%[QB %')
    })

    it('gives the four lists empty for a cutover', () => {
        expect(noHistory()).toEqual({
            history_entries: [],
            history_adjustments: [],
            history_invoices: [],
            history_bills: [],
            history_lines: [],
            history_reversed: [],
        })
    })

    it('gives each caller its own lists', () => {
        const first = noHistory()
        first.history_entries.push({ id: 'a', number: '', memo: '', status: 'draft' })
        expect(noHistory().history_entries).toEqual([])
    })

    // Books leaves an empty field out of a row; the server reads a text.
    it('fills the blank fields of a row', () => {
        const refs = historyRefsOf([
            { id: 'a', status: 'draft' },
            { id: 'b', status: 'posted', number: 'JE-7', memo: 'QuickBooks Check 75 [QB 131]' },
        ])
        expect(refs).toEqual([
            { id: 'a', number: '', memo: '', status: 'draft' },
            { id: 'b', number: 'JE-7', memo: 'QuickBooks Check 75 [QB 131]', status: 'posted' },
        ])
    })

    it('gives no refs before the rows are read', () => {
        expect(historyRefsOf(undefined)).toEqual([])
    })

    it('gives the lines and the reversed entries empty for a cutover', () => {
        const first = noHistory()
        const second = noHistory()
        expect(first.history_lines).toEqual([])
        expect(first.history_reversed).toEqual([])
        expect(second.history_lines).not.toBe(first.history_lines)
        expect(second.history_reversed).not.toBe(first.history_reversed)
    })

    it('gives no lines before the rows are read', () => {
        expect(historyLinesOf(undefined)).toEqual([])
    })

    it('maps a line with every field one to one', () => {
        const line = {
            id: 'linehist0000001',
            entry: 'entryhist000001',
            position: 1,
            account: 'acctar000000001',
            customer: 'custacme0000001',
            vendor: 'vendpaper000001',
            debit: 17500,
            credit: 25,
            settles: 'linehist0000009',
        }
        expect(historyLinesOf([line])).toEqual([line])
    })

    // Books leaves an empty field out of a row; the server reads a text or a number.
    it('fills the blank fields of a line', () => {
        const lines = historyLinesOf([
            { id: 'linehist0000002', entry: 'entryhist000002', position: 2, account: 'acctap' },
        ])
        expect(lines).toEqual([
            {
                id: 'linehist0000002',
                entry: 'entryhist000002',
                position: 2,
                account: 'acctap',
                customer: '',
                vendor: '',
                debit: 0,
                credit: 0,
                settles: '',
            },
        ])
    })

    it('gives each reversed entry one time', () => {
        expect(
            historyReversedOf([
                { reverses: 'a' },
                { reverses: 'a' },
                { reverses: '' },
                { reverses: 'b' },
            ])
        ).toEqual(['a', 'b'])
        expect(historyReversedOf(undefined)).toEqual([])
    })
})
