import type { PlanRow } from '@tinycld/app-generated/books-quickbooks-import-api'
import { describe, expect, it } from 'vitest'
import {
    reviewRows,
    rowKey,
    rowPlace,
    rowTestID,
} from '../tinycld/books-quickbooks-import/lib/review-rows'

function planRow(row: number, file?: string, name = 'n'): PlanRow {
    return { row, name, detail: '', status: 'ready', reason: '', file }
}

function keysAndIds(rows: PlanRow[]) {
    const items = reviewRows(rows)
    return {
        keys: items.map(item => item.key),
        ids: items.map(item => item.testID),
    }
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

    it('gives two row-0 rows of different parties two keys and two ids', () => {
        const { keys, ids } = keysAndIds([
            planRow(0, undefined, 'Open balance at history start · A'),
            planRow(0, undefined, 'Open balance at history start · B'),
        ])
        expect(new Set(keys).size).toBe(2)
        expect(new Set(ids).size).toBe(2)
        for (const id of ids) expect(id.startsWith('qbo-review-row-')).toBe(true)
    })

    it('gives every row of a kind its own key and id, also rows of the same name', () => {
        const rows = [
            planRow(0, undefined, 'Same'),
            planRow(0, undefined, 'Same'),
            planRow(0, undefined, 'Same'),
            planRow(0, 'a.csv'),
            planRow(0, 'a.csv'),
            planRow(5),
            planRow(5, 'a.csv'),
            planRow(5, 'b.csv'),
        ]
        const { keys, ids } = keysAndIds(rows)
        expect(new Set(keys).size).toBe(rows.length)
        expect(new Set(ids).size).toBe(rows.length)
    })

    it('keeps the first row of a key as it was and the file prefix of every id', () => {
        const { keys, ids } = keysAndIds([
            planRow(5),
            planRow(5, 'a.csv'),
            planRow(0, 'a.csv'),
            planRow(0, 'a.csv'),
        ])
        expect(keys.slice(0, 3)).toEqual(['5', 'a.csv:5', 'a.csv:0'])
        expect(ids.slice(0, 3)).toEqual([
            'qbo-review-row-5',
            'qbo-review-row-a.csv-5',
            'qbo-review-row-a.csv-0',
        ])
        expect(ids[3]?.startsWith('qbo-review-row-a.csv-')).toBe(true)
    })

    it('holds the row and its place text', () => {
        const row = planRow(7, 'a.csv')
        const [item] = reviewRows([row])
        expect(item?.row).toBe(row)
        expect(rowPlace(row)).toBe('Row 7 of a.csv')
    })
})
