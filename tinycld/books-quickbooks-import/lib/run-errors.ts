import type { WriteGroup } from '@tinycld/app-generated/books-quickbooks-import-api'
import { BatchMutationError } from 'pbtsdb'
import { RunStop } from './apply-writes'

// The status and message of an answer of the server, as pocketbase's ClientResponseError
// holds them; status 0 is no answer at all.
function answerOf(error: unknown): { status: number; message: string } | null {
    if (typeof error !== 'object' || error === null || !('status' in error)) return null
    const status = error.status
    if (typeof status !== 'number') return null
    const response = 'response' in error ? error.response : undefined
    const bodyMessage =
        typeof response === 'object' && response !== null && 'message' in response
            ? response.message
            : undefined
    const ownMessage = error instanceof Error ? error.message : ''
    const message = typeof bodyMessage === 'string' && bodyMessage !== '' ? bodyMessage : ownMessage
    return { status, message }
}

// Status 0 is pocketbase's mark for a request with no answer (the network failed).
function isAnswer(status: number): boolean {
    return status >= 400
}

function errorText(error: unknown): string {
    return error instanceof Error ? error.message : String(error)
}

/**
 * Where a failed write group stopped the run. A batch refusal names the write the server
 * refused, with that write's message; another answer (a 4xx or a 5xx) names the group's
 * first write with the server's message, because the batch is one transaction and nothing
 * of it was stored. Only a failure with no answer is a lost answer at the group's first
 * write, because the run cannot tell whether the group was stored.
 */
export function toRunStop(error: unknown, group: WriteGroup): RunStop {
    if (error instanceof RunStop) return error
    const first = group.writes[0]
    const at = (index: number) => group.writes[index] ?? first
    if (error instanceof BatchMutationError) {
        const write = at(error.index)
        const message = error.response.message || error.message
        return new RunStop({ ...placeOf(write, group), message, isLost: false })
    }
    const answer = answerOf(error)
    if (answer && isAnswer(answer.status)) {
        return new RunStop({ ...placeOf(first, group), message: answer.message, isLost: false })
    }
    return new RunStop({ ...placeOf(first, group), message: errorText(error), isLost: true })
}

// The kind, row and name of a write, or of the group when it has no write.
function placeOf(write: WriteGroup['writes'][number] | undefined, group: WriteGroup) {
    if (!write) return { kind: group.kind, row: 0, name: '' }
    return { kind: write.kind, row: write.row, name: write.name }
}
