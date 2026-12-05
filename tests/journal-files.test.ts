import { describe, expect, it } from 'vitest'
import {
    fileLabel,
    journalRangeText,
    sortJournalFiles,
} from '../tinycld/books-quickbooks-import/lib/journal-files'

describe('fileLabel', () => {
    it('labels a file by its kind, and by its name with more than one', () => {
        expect(fileLabel('history', 'a.csv', 1)).toBe('History')
        expect(fileLabel('history', 'a.csv', 2)).toBe('History (a.csv)')
    })
})

function journal(name: string, firstDate: string) {
    return { name, inspect: { first_date: firstDate } }
}

describe('sortJournalFiles', () => {
    it('sorts the Journal files by their first day, a file with no day last', () => {
        const files = [journal('a', '2026-01-01'), journal('b', ''), journal('c', '2025-01-01')]
        expect(sortJournalFiles(files).map(file => file.inspect.first_date)).toEqual([
            '2025-01-01',
            '2026-01-01',
            '',
        ])
        const same = [journal('x', '2025-01-01'), journal('y', '2025-01-01')]
        expect(sortJournalFiles(same).map(file => file.name)).toEqual(['x', 'y'])
        // The input keeps its order.
        expect(files.map(file => file.name)).toEqual(['a', 'b', 'c'])
    })
})

describe('journalRangeText', () => {
    it('says the range of a file', () => {
        expect(journalRangeText('2025-01-02', '2025-12-30')).toBe('2025-01-02 to 2025-12-30')
        expect(journalRangeText('', '')).toBe('No dates read')
    })
})
