import type { InspectResponse } from '@tinycld/app-generated/books-quickbooks-import-api'
import type { PickedFile } from '@tinycld/core/file-viewer/picked-file'
import { beforeEach, describe, expect, it } from 'vitest'
import {
    type NewImportFile,
    useImportStore,
} from '../tinycld/books-quickbooks-import/stores/import-store'

function pickedOf(name: string): PickedFile {
    return { name, type: 'text/csv', size: 10, file: new File(['x'], name) }
}

function inspectOf(name: string, kind: string, rows: number): InspectResponse {
    return {
        name,
        source: 'quickbooks-online',
        kind,
        fields: [],
        headings: [],
        mapping: {},
        date_format: '',
        row_count: rows,
        as_of: '',
        lists: [],
        first_date: '',
        last_date: '',
        problem: '',
        refused: false,
    }
}

function fileOf(name: string, kind: NewImportFile['kind'], rows = 1): NewImportFile {
    return {
        kind,
        picked: pickedOf(name),
        inspect: inspectOf(name, kind, rows),
        mapping: {},
        dateFormat: '',
    }
}

const state = () => useImportStore.getState()

describe('import store files', () => {
    beforeEach(() => state().reset())

    it('a second file of a kind takes the place of the first', () => {
        state().putFile(fileOf('a.csv', 'accounts'))
        state().putFile(fileOf('b.csv', 'accounts'))
        expect(state().files).toHaveLength(1)
        expect(state().files[0].key).toBe('accounts')
        expect(state().files[0].replaced).toBe('a.csv')
    })

    it('each Journal file of a new name is added with its own key', () => {
        state().putFile(fileOf('j1.csv', 'history'))
        state().putFile(fileOf('j2.csv', 'history'))
        expect(state().files.map(f => f.key)).toEqual(['history-1', 'history-2'])
        expect(state().files.map(f => f.replaced)).toEqual([null, null])
    })

    it("a Journal file of the same name takes that file's place", () => {
        state().putFile(fileOf('j1.csv', 'history', 1))
        state().putFile(fileOf('j2.csv', 'history', 2))
        state().putFile(fileOf('j1.csv', 'history', 9))
        expect(state().files).toHaveLength(2)
        const first = state().files.find(f => f.picked.name === 'j1.csv')
        expect(first?.key).toBe('history-1')
        expect(first?.inspect.row_count).toBe(9)
        expect(first?.replaced).toBeNull()
    })

    it('a removed key is not given again', () => {
        state().putFile(fileOf('j1.csv', 'history'))
        state().putFile(fileOf('j2.csv', 'history'))
        state().removeFile('history-1')
        state().putFile(fileOf('j3.csv', 'history'))
        expect(state().files.map(f => f.key)).toEqual(['history-2', 'history-3'])
    })

    it('setMapping changes the file of its key only', () => {
        state().putFile(fileOf('j1.csv', 'history'))
        state().putFile(fileOf('j2.csv', 'history'))
        state().setMapping('history-2', { date: 0 }, 'M/D/YYYY')
        const [one, two] = state().files
        expect(one.mapping).toEqual({})
        expect(one.dateFormat).toBe('')
        expect(two.mapping).toEqual({ date: 0 })
        expect(two.dateFormat).toBe('M/D/YYYY')
    })

    it('reset starts the keys again', () => {
        state().putFile(fileOf('j1.csv', 'history'))
        state().putFile(fileOf('j2.csv', 'history'))
        state().reset()
        state().putFile(fileOf('j9.csv', 'history'))
        expect(state().files.map(f => f.key)).toEqual(['history-1'])
    })

    it('a placed file leaves the lists of refused and unrecognised files', () => {
        state().addRefused({ name: 'j1.csv', reason: 'no' })
        state().addUnrecognised({ picked: pickedOf('j1.csv'), inspect: inspectOf('j1.csv', '', 1) })
        state().putFile(fileOf('j1.csv', 'history'))
        expect(state().refused).toEqual([])
        expect(state().unrecognised).toEqual([])
    })

    it('a placed file of another kind leaves the lists of its own name only', () => {
        state().addRefused({ name: 'a.csv', reason: 'no' })
        state().addRefused({ name: 'other.csv', reason: 'no' })
        state().addUnrecognised({ picked: pickedOf('b.csv'), inspect: inspectOf('b.csv', '', 1) })
        state().addUnrecognised({
            picked: pickedOf('another.csv'),
            inspect: inspectOf('another.csv', '', 1),
        })
        state().putFile(fileOf('a.csv', 'accounts'))
        state().putFile(fileOf('b.csv', 'balances'))
        expect(state().files.map(f => f.key)).toEqual(['accounts', 'balances'])
        expect(state().refused.map(item => item.name)).toEqual(['other.csv'])
        expect(state().unrecognised.map(item => item.picked.name)).toEqual(['another.csv'])
    })
})
