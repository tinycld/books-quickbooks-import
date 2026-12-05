import type { PlanRow } from '@tinycld/app-generated/books-quickbooks-import-api'
import { describe, expect, it } from 'vitest'
import { rowKey, rowPlace, rowTestID } from '../tinycld/books-quickbooks-import/lib/review-rows'

function planRow(row: number, file?: string): PlanRow {
    return { row, name: 'n', detail: '', status: 'ready', reason: '', file }
}

describe('review rows', () => {
    it('keys a row by its file and its number', () => {
        const alone = planRow(5)
        expect(rowKey(alone)).toBe('5')
        expect(rowTestID(alone)).toBe('qbo-review-row-5')
        expect(rowPlace(alone)).toBe('Row 5')

        const ofFile = planRow(5, 'a.csv')
        expect(rowKey(ofFile)).toBe('a.csv:5')
        expect(rowTestID(ofFile)).toBe('qbo-review-row-a.csv-5')
        expect(rowPlace(ofFile)).toBe('Row 5 of a.csv')

        const emptyFile = planRow(5, '')
        expect(rowKey(emptyFile)).toBe('5')
        expect(rowTestID(emptyFile)).toBe('qbo-review-row-5')
        expect(rowPlace(emptyFile)).toBe('Row 5')

        const keys = new Set([rowKey(planRow(5, 'a.csv')), rowKey(planRow(5, 'b.csv'))])
        expect(keys.size).toBe(2)
    })
})
