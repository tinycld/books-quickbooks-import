import { describe, expect, it } from 'vitest'
import { isRealDay } from '../tinycld/books-quickbooks-import/lib/days'

describe('isRealDay', () => {
    it.each(['2026-11-29', '1900-01-01', '2024-02-29', '2026-12-31'])('takes %s', text => {
        expect(isRealDay(text)).toBe(true)
    })

    it.each([
        ['an empty text', ''],
        ['a day of no month', '2026-02-30'],
        ['February 29 of a common year', '2026-02-29'],
        ['month 13', '2026-13-01'],
        ['day 0', '2026-11-00'],
        ['a year before 1900', '1899-12-31'],
        ['another layout', '11/29/2026'],
        ['a day with a time', '2026-11-29 10:00'],
    ])('refuses %s', (_label, text) => {
        expect(isRealDay(text)).toBe(false)
    })
})
