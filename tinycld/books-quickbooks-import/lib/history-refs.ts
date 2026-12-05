import {
    type HistoryEntryRef,
    type HistoryLineRef,
    MemoHistoryMarker,
    type Snapshot,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import type { BooksHistoryLineRow, BooksHistoryRecordRow } from '../types'

// "The memo holds `[QB `" (spec 11). PocketBase and the local store both read % as any
// text; the marker has no % and no _.
export const HISTORY_MEMO_PATTERN = `%${MemoHistoryMarker}%`

// The records of an earlier full history, by their key of the snapshot.
export type HistoryLists = Pick<
    Snapshot,
    | 'history_entries'
    | 'history_adjustments'
    | 'history_invoices'
    | 'history_bills'
    | 'history_lines'
    | 'history_reversed'
>

// A cutover reads none of them (spec 9: the reads are made only with the history on).
// New arrays on each call, so a consumer that changes one list cannot change another's.
export function noHistory(): HistoryLists {
    return {
        history_entries: [],
        history_adjustments: [],
        history_invoices: [],
        history_bills: [],
        history_lines: [],
        history_reversed: [],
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

// Books leaves an empty field out of a row; the server reads a text or a number.
export function historyLinesOf(rows: readonly BooksHistoryLineRow[] | undefined): HistoryLineRef[] {
    return (rows ?? []).map(row => ({
        id: row.id,
        entry: row.entry,
        position: row.position,
        account: row.account,
        customer: row.customer ?? '',
        vendor: row.vendor ?? '',
        debit: row.debit ?? 0,
        credit: row.credit ?? 0,
        settles: row.settles ?? '',
    }))
}

// Two reversals of one entry name it once; the planner reads a set.
export function historyReversedOf(rows: readonly { reverses?: string }[] | undefined): string[] {
    const ids = new Set<string>()
    for (const row of rows ?? []) {
        if (row.reverses) ids.add(row.reverses)
    }
    return [...ids]
}
