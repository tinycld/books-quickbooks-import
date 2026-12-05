import { describe, expect, it } from 'vitest'
import {
    groupDigits,
    listsCountsText,
    rowsText,
} from '../tinycld/books-quickbooks-import/lib/file-lines'

describe('file lines', () => {
    it('groups the digits of a count', () => {
        expect(groupDigits(0)).toBe('0')
        expect(groupDigits(999)).toBe('999')
        expect(groupDigits(1000)).toBe('1,000')
        expect(groupDigits(1033)).toBe('1,033')
        expect(groupDigits(1234567)).toBe('1,234,567')
    })

    it('says the rows of a file', () => {
        expect(rowsText(1)).toBe('1 row')
        expect(rowsText(0)).toBe('0 rows')
        expect(rowsText(4012)).toBe('4,012 rows')
    })

    it('says the counts of the four lists', () => {
        const accounts = { kind: 'accounts', rows: 237 }
        const customers = { kind: 'customers', rows: 884 }
        const vendors = { kind: 'vendors', rows: 1033 }
        const products = { kind: 'products', rows: 161 }
        // Spec 9.2, word for word.
        const text = '237 accounts, 884 customers, 1,033 vendors, 161 items'
        expect(listsCountsText([accounts, customers, vendors, products])).toBe(text)
        expect(listsCountsText([products, customers, accounts, vendors])).toBe(text)
        expect(listsCountsText([{ kind: 'accounts', rows: 1 }])).toBe(
            '1 account, 0 customers, 0 vendors, 0 items'
        )
    })
})
