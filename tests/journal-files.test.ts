import { describe, expect, it } from 'vitest'
import { fileLabel } from '../tinycld/books-quickbooks-import/lib/journal-files'

describe('fileLabel', () => {
    it('labels a file by its kind, and by its name with more than one', () => {
        expect(fileLabel('history', 'a.csv', 1)).toBe('History')
        expect(fileLabel('history', 'a.csv', 2)).toBe('History (a.csv)')
    })
})
