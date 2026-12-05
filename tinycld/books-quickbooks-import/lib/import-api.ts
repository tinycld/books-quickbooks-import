import {
    InspectPath,
    type InspectResponse,
    PlanPath,
    type PlanRequest,
    type PlanResponse,
    type Snapshot,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import type { PickedFile } from '@tinycld/core/file-viewer/picked-file'
import { UploadError, uploadFormDataWithProgress } from '@tinycld/core/file-viewer/upload-file'
import { pb } from '@tinycld/core/lib/pocketbase'
import type { ImportFile } from '../stores/import-store'
import type { KindId } from './kinds'

// The text core's UploadError has when the answer held no message.
const STATUS_ONLY_FAILURE = /^Upload failed \(\d+\)$/

// The server's own message of a 4xx refusal, or null: a server fault, an answer with no
// message and a network failure have no text that helps the user.
export function refusalOf(error: unknown): string | null {
    const isRefusal =
        error instanceof UploadError &&
        error.status >= 400 &&
        error.status < 500 &&
        !STATUS_ONLY_FAILURE.test(error.message)
    return isRefusal ? error.message : null
}

// Sends one file to the inspect route. With `kind` the server reads the file as that
// kind (the "Use as" picker); without it the server recognises the kind from the
// headings. A refusal of the server rejects with core's UploadError (its status tells a
// 4xx refusal from a server fault); a network failure rejects with a TypeError.
export async function inspectFile(file: PickedFile, kind?: KindId): Promise<InspectResponse> {
    const formData = new FormData()
    formData.append('file', file.file, file.name)
    if (kind) formData.append('kind', kind)
    const answer = await uploadFormDataWithProgress({
        url: pb.buildURL(InspectPath),
        formData,
        authToken: pb.authStore.token ?? '',
    })
    return answer as InspectResponse
}

export interface PlanInput {
    // The Starting date, YYYY-MM-DD.
    date: string
    // The files to plan: each kind once, none with a problem.
    files: ImportFile[]
    incomeAndExpenses: boolean
    // The "Include history" choice (spec 3).
    includeHistory: boolean
    // The first day of the history, YYYY-MM-DD, from the Files step; the server refuses a
    // history plan without it, and reads it only with Include history on.
    historyStart: string
    snapshot: Snapshot
    // Aborts the request when the answer is no longer wanted.
    signal?: AbortSignal
}

// The name of the multipart part that holds the file of a kind.
function partOf(kind: KindId): string {
    return `file_${kind}`
}

// Sends the files, their mappings and the snapshot to the plan route. Rejects as
// inspectFile does: core's UploadError for an answer of the server, a TypeError for a
// network failure, an AbortError when `signal` aborts.
export async function requestPlan(input: PlanInput): Promise<PlanResponse> {
    const request: PlanRequest = {
        date: input.date,
        files: input.files.map(file => ({
            kind: file.kind,
            part: partOf(file.kind),
            mapping: file.mapping,
            date_format: file.dateFormat,
        })),
        income_and_expenses: input.incomeAndExpenses,
        history: input.includeHistory,
        history_start: input.historyStart,
        snapshot: input.snapshot,
    }
    const formData = new FormData()
    formData.append('request', JSON.stringify(request))
    for (const file of input.files) {
        formData.append(partOf(file.kind), file.picked.file, file.picked.name)
    }
    const answer = await uploadFormDataWithProgress({
        url: pb.buildURL(PlanPath),
        formData,
        authToken: pb.authStore.token ?? '',
        signal: input.signal,
    })
    return answer as PlanResponse
}
