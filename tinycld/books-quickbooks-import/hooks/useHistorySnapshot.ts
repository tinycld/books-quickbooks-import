import { and, eq, like, not } from '@tanstack/db'
import { useLiveQuery } from '@tanstack/react-db'
import { useMemo } from 'react'
import { booksCollection } from '../lib/books-collections'
import {
    HISTORY_MEMO_PATTERN,
    type HistoryLists,
    historyRefsOf,
    NO_HISTORY,
} from '../lib/history-refs'

const KEY = 'books-quickbooks-import.snapshot.history'

interface QueryState {
    isEnabled: boolean
    isReady: boolean
    isError: boolean
}

/**
 * The records an earlier full history made (spec 11): the manual journal entries, the
 * inventory adjustments, the invoices and the bills that are not void and whose memo
 * holds `[QB `. The reads run only while `isActive` (the Review and Import steps, with
 * "Include history" on). They stay live through the run: the post of a draft is an update
 * of a row this client inserted, and pbtsdb updates only a row its store holds, so these
 * reads hold each draft the run makes.
 *
 * `lists` is the four empty lists when not active, and null until every read has loaded.
 */
export function useHistorySnapshot(isActive: boolean) {
    const entriesCollection = booksCollection('books_journal_entries')
    const adjustmentsCollection = booksCollection('books_inventory_adjustments')
    const invoicesCollection = booksCollection('books_invoices')
    const billsCollection = booksCollection('books_bills')

    const entries = useLiveQuery({
        query: q => {
            if (!isActive || !entriesCollection) return null
            return q
                .from({ entry: entriesCollection })
                .where(({ entry }) =>
                    and(
                        eq(entry.origin, 'manual'),
                        not(eq(entry.status, 'void')),
                        like(entry.memo, HISTORY_MEMO_PATTERN)
                    )
                )
                .select(({ entry }) => ({
                    id: entry.id,
                    number: entry.number,
                    memo: entry.memo,
                    status: entry.status,
                }))
        },
        queryKey: [KEY, 'entries', isActive],
    })
    const adjustments = useLiveQuery({
        query: q => {
            if (!isActive || !adjustmentsCollection) return null
            return q
                .from({ adjustment: adjustmentsCollection })
                .where(({ adjustment }) =>
                    and(
                        not(eq(adjustment.status, 'void')),
                        like(adjustment.memo, HISTORY_MEMO_PATTERN)
                    )
                )
                .select(({ adjustment }) => ({
                    id: adjustment.id,
                    number: adjustment.number,
                    memo: adjustment.memo,
                    status: adjustment.status,
                }))
        },
        queryKey: [KEY, 'adjustments', isActive],
    })
    const invoices = useLiveQuery({
        query: q => {
            if (!isActive || !invoicesCollection) return null
            return q
                .from({ invoice: invoicesCollection })
                .where(({ invoice }) =>
                    and(not(eq(invoice.status, 'void')), like(invoice.memo, HISTORY_MEMO_PATTERN))
                )
                .select(({ invoice }) => ({
                    id: invoice.id,
                    number: invoice.number,
                    memo: invoice.memo,
                    status: invoice.status,
                }))
        },
        queryKey: [KEY, 'invoices', isActive],
    })
    const bills = useLiveQuery({
        query: q => {
            if (!isActive || !billsCollection) return null
            return q
                .from({ bill: billsCollection })
                .where(({ bill }) =>
                    and(not(eq(bill.status, 'void')), like(bill.memo, HISTORY_MEMO_PATTERN))
                )
                .select(({ bill }) => ({
                    id: bill.id,
                    number: bill.number,
                    memo: bill.memo,
                    status: bill.status,
                }))
        },
        queryKey: [KEY, 'bills', isActive],
    })

    const reads: QueryState[] = [entries, adjustments, invoices, bills]
    const isError = isActive && reads.some(read => read.isError)
    const isLoaded = reads.every(read => read.isEnabled && read.isReady)

    const lists = useMemo((): HistoryLists | null => {
        if (!isActive) return NO_HISTORY
        if (!isLoaded) return null
        return {
            history_entries: historyRefsOf(entries.data),
            history_adjustments: historyRefsOf(adjustments.data),
            history_invoices: historyRefsOf(invoices.data),
            history_bills: historyRefsOf(bills.data),
        }
    }, [isActive, isLoaded, entries.data, adjustments.data, invoices.data, bills.data])

    // What a Retry of the snapshot restarts. The journal entries are a source of
    // useBooksSnapshot already.
    const queries = [
        entries.collection,
        adjustments.collection,
        invoices.collection,
        bills.collection,
    ]
    const sources = [adjustmentsCollection, invoicesCollection, billsCollection].filter(
        source => source !== undefined
    )

    return { lists, isError, queries, sources }
}
