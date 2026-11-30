import {
    type HistoryEntryRef,
    MemoHistoryMarker,
    type Snapshot,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import type { BooksHistoryRecordRow } from '../types'

// "The memo holds `[QB `" (spec 11). PocketBase and the local store both read % as any
// text; the marker has no % and no _.
export const HISTORY_MEMO_PATTERN = `%${MemoHistoryMarker}%`

// The records of an earlier full history, by their key of the snapshot.
export type HistoryLists = Pick<
    Snapshot,
    'history_entries' | 'history_adjustments' | 'history_invoices' | 'history_bills'
>

// A cutover reads none of them (spec 9: the reads are made only with the history on).
// New arrays on each call, so a consumer that changes one list cannot change another's.
export function noHistory(): HistoryLists {
    return {
        history_entries: [],
        history_adjustments: [],
        history_invoices: [],
        history_bills: [],
    }
}

// Books leaves an empty field out of a row; the server reads a text.
export function historyRefsOf(
    rows: readonly BooksHistoryRecordRow[] | undefined
): HistoryEntryRef[] {
    return (rows ?? []).map(row => ({
        id: row.id,
        number: row.number ?? '',
        memo: row.memo ?? '',
        status: row.status,
    }))
}
