import { describe, expect, it } from 'vitest'
import {
    HISTORY_MEMO_PATTERN,
    historyRefsOf,
    NO_HISTORY,
} from '../tinycld/books-quickbooks-import/lib/history-refs'

describe('history refs', () => {
    // Spec 11: "memo holds `[QB `".
    it('matches a memo that holds the marker of the import', () => {
        expect(HISTORY_MEMO_PATTERN).toBe('%[QB %')
    })

    it('gives the four lists empty for a cutover', () => {
        expect(NO_HISTORY).toEqual({
            history_entries: [],
            history_adjustments: [],
            history_invoices: [],
            history_bills: [],
        })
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
})
