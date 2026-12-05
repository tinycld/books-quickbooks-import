import { describe, expect, it } from 'vitest'
import { isRealDay, openingDay } from '../tinycld/books-quickbooks-import/lib/days'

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

describe('openingDay', () => {
    it.each([
        ['2026-03-01', '2026-02-28'],
        ['2024-03-01', '2024-02-29'],
        ['2026-01-01', '2025-12-31'],
        ['2026-11-30', '2026-11-29'],
        ['', ''],
        ['2026-13-01', ''],
        ['03/01/2026', ''],
        ['1899-12-31', ''],
    ])('the day before %s is "%s"', (text, want) => {
        expect(openingDay(text)).toBe(want)
    })
})
