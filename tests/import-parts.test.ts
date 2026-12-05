import { describe, expect, it } from 'vitest'
import { partNames } from '../tinycld/books-quickbooks-import/lib/import-parts'

describe('partNames', () => {
    it('names one part for each file', () => {
        expect(partNames([{ kind: 'accounts' }])).toEqual(['file_accounts'])
        expect(partNames([{ kind: 'accounts' }, { kind: 'history' }])).toEqual([
            'file_accounts',
            'file_history',
        ])
        expect(partNames([{ kind: 'history' }, { kind: 'accounts' }, { kind: 'history' }])).toEqual(
            ['file_history_1', 'file_accounts', 'file_history_2']
        )
        expect(partNames([{ kind: 'lists' }])).toEqual(['file_lists'])
    })
})
