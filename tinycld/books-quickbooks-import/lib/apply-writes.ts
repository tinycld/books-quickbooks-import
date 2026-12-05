import {
    OpCreate,
    OpUpdate,
    type RecordWrite,
    type WriteGroup,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import { atomic } from '@tinycld/core/lib/mutations'
import { booksWriteCollection, type RecordBody } from './books-collections'

// Where a run stopped: the write's kind, its row in the file and its name, the server's
// message, and whether the answer was lost (no answer came) rather than a refusal.
export class RunStop {
    readonly kind: string
    readonly row: number
    readonly name: string
    readonly message: string
    readonly isLost: boolean

    constructor(input: {
        kind: string
        row: number
        name: string
        message: string
        isLost: boolean
    }) {
        this.kind = input.kind
        this.row = input.row
        this.name = input.name
        this.message = input.message
        this.isLost = input.isLost
    }
}

// A write this client cannot make stops the run at its row, as a refusal does.
function refused(write: RecordWrite, message: string): RunStop {
    return new RunStop({
        kind: write.kind,
        row: write.row,
        name: write.name,
        message,
        isLost: false,
    })
}

// The body is the JSON object of the record as text (the payload generator has no `any`).
function bodyOf(write: RecordWrite): Record<string, unknown> {
    let body: unknown
    try {
        body = JSON.parse(write.body)
    } catch {
        throw refused(write, 'The plan holds a record that is not JSON.')
    }
    if (typeof body !== 'object' || body === null || Array.isArray(body)) {
        throw refused(write, 'The plan holds a record that is not an object.')
    }
    return body as Record<string, unknown>
}

// Each write is checked, parsed and its collection found before the transaction starts,
// so a bad write stops the group before any mutation is made.
function prepared(write: RecordWrite) {
    if (write.op !== OpCreate && write.op !== OpUpdate) {
        throw refused(write, `The plan holds a write of an unknown kind: ${write.op}.`)
    }
    const collection = booksWriteCollection(write.collection)
    if (!collection) throw refused(write, `Books has no collection ${write.collection}.`)
    // pbtsdb updates a row of its store only; the snapshot reads hold the entries, the
    // adjustments, the invoices and the bills the run posts (hooks/useBooksSnapshot.ts,
    // hooks/useHistorySnapshot.ts).
    if (write.op === OpUpdate && !collection.has(write.id)) {
        throw refused(write, 'The record to update is not loaded. Import again.')
    }
    return { write, collection, body: bodyOf(write) }
}

const NOT_OPTIMISTIC = { optimistic: false }

/**
 * Writes one group of the plan as one transaction: all of its writes are stored, or
 * none. The create group and the update group of an entry are two calls, because an
 * insert and an update of one row in one transaction become one insert. A write that
 * cannot be made here rejects with a RunStop; the server's refusal and a lost answer
 * reject as pbtsdb and pocketbase give them (lib/run-errors.ts reads them).
 */
export async function applyGroup(group: WriteGroup): Promise<void> {
    if (group.writes.length === 0) return
    const writes = group.writes.map(prepared)
    // Not optimistic: a plan body holds only the fields the import sets (an account with
    // no number has no `number`), and the Books screens that read these collections
    // expect every field the server fills. The rows enter the store as the server
    // returns them, when the batch lands.
    await atomic(() => {
        for (const { write, collection, body } of writes) {
            if (write.op === OpCreate) {
                const row: RecordBody = { ...body, id: write.id }
                collection.insert(row, NOT_OPTIMISTIC)
                continue
            }
            collection.update(write.id, NOT_OPTIMISTIC, draft => {
                Object.assign(draft, body)
            })
        }
    })
}
