import type { WriteGroup } from '@tinycld/app-generated/books-quickbooks-import-api'
import { UploadError } from '@tinycld/core/file-viewer/upload-file'
import { BatchMutationError } from 'pbtsdb'
import { describe, expect, it } from 'vitest'
import { refusalOf } from '../tinycld/books-quickbooks-import/lib/import-api'
import { toRunStop } from '../tinycld/books-quickbooks-import/lib/run-errors'

const GROUP: WriteGroup = {
    kind: 'accounts',
    done: [{ kind: 'accounts', rows: 2 }],
    writes: [
        {
            op: 'create',
            collection: 'books_accounts',
            id: 'aaaaaaaaaaaaaa1',
            body: '{}',
            row: 5,
            name: 'QBO case stop A',
            kind: 'accounts',
        },
        {
            op: 'create',
            collection: 'books_accounts',
            id: 'aaaaaaaaaaaaaa2',
            body: '{}',
            row: 6,
            name: 'QBO case stop B',
            kind: 'accounts',
        },
    ],
}

// The error pocketbase's SDK throws for an answer of the server: its status and body.
function responseError(status: number, message: string) {
    return Object.assign(new Error(message), { status, response: { status, message, data: {} } })
}

describe('toRunStop', () => {
    it('names the write the batch refused, with the message of its answer', () => {
        const error = new BatchMutationError({
            index: 1,
            collection: 'books_accounts',
            recordId: 'aaaaaaaaaaaaaa2',
            response: { status: 400, message: 'The account name is not allowed.', data: {} },
            cause: new Error('Batch transaction failed.'),
        })
        expect(toRunStop(error, GROUP)).toEqual({
            kind: 'accounts',
            row: 6,
            name: 'QBO case stop B',
            message: 'The account name is not allowed.',
            isLost: false,
        })
    })

    it('names the first write of the group for a refusal of no one write', () => {
        const stop = toRunStop(responseError(403, 'Only a Books admin can do that.'), GROUP)
        expect(stop).toEqual({
            kind: 'accounts',
            row: 5,
            name: 'QBO case stop A',
            message: 'Only a Books admin can do that.',
            isLost: false,
        })
    })

    it('is a lost answer when no answer came', () => {
        const stop = toRunStop(responseError(0, 'Failed to fetch'), GROUP)
        expect(stop.isLost).toBe(true)
        expect(stop.row).toBe(5)
        expect(stop.kind).toBe('accounts')
        expect(toRunStop(new TypeError('Failed to fetch'), GROUP).isLost).toBe(true)
    })

    // A 5xx is an answer: the batch is one transaction, so nothing was stored.
    it('names the first write of the group for a server fault, with its message', () => {
        const stop = toRunStop(responseError(500, 'Something went wrong.'), GROUP)
        expect(stop).toEqual({
            kind: 'accounts',
            row: 5,
            name: 'QBO case stop A',
            message: 'Something went wrong.',
            isLost: false,
        })
    })
})

describe('refusalOf', () => {
    it('gives the server message of a 4xx refusal', () => {
        expect(refusalOf(new UploadError('The plan service is busy.', 400))).toBe(
            'The plan service is busy.'
        )
    })

    it('gives null for a server fault, a bare status and a network failure', () => {
        expect(refusalOf(new UploadError('Something went wrong.', 500))).toBeNull()
        expect(refusalOf(new UploadError('Upload failed (413)', 413))).toBeNull()
        expect(refusalOf(new TypeError('Failed to fetch'))).toBeNull()
    })
})
