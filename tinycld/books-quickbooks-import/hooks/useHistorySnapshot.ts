import { and, eq, type InitialQueryBuilder, like, not, or } from '@tanstack/db'
import { useLiveQuery } from '@tanstack/react-db'
import { useMemo } from 'react'
import { booksCollection } from '../lib/books-collections'
import {
    HISTORY_MEMO_PATTERN,
    type HistoryLists,
    historyLinesOf,
    historyRefsOf,
    historyReversedOf,
    noHistory,
} from '../lib/history-refs'

const KEY = 'books-quickbooks-import.snapshot.history'

interface QueryState {
    isEnabled: boolean
    isReady: boolean
    isError: boolean
}

type HistoryCollection =
    | NonNullable<ReturnType<typeof booksCollection<'books_inventory_adjustments'>>>
    | NonNullable<ReturnType<typeof booksCollection<'books_invoices'>>>
    | NonNullable<ReturnType<typeof booksCollection<'books_bills'>>>

type EntriesCollection = NonNullable<ReturnType<typeof booksCollection<'books_journal_entries'>>>

// The history entries (spec 11): manual, not void, memo holds the marker. The entries
// read and the subquery of the lines and reversed reads.
function historyEntriesQuery(q: InitialQueryBuilder, entriesCollection: EntriesCollection) {
    return q
        .from({ entry: entriesCollection })
        .where(({ entry }) =>
            and(
                eq(entry.origin, 'manual'),
                not(eq(entry.status, 'void')),
                like(entry.memo, HISTORY_MEMO_PATTERN)
            )
        )
}

// The read of one document collection: not void, memo holds the marker.
function useHistoryRead(
    collection: HistoryCollection | undefined,
    name: string,
    isActive: boolean
) {
    return useLiveQuery({
        query: q => {
            if (!isActive || !collection) return null
            return q
                .from({ doc: collection })
                .where(({ doc }) =>
                    and(not(eq(doc.status, 'void')), like(doc.memo, HISTORY_MEMO_PATTERN))
                )
                .select(({ doc }) => ({
                    id: doc.id,
                    number: doc.number,
                    memo: doc.memo,
                    status: doc.status,
                }))
        },
        queryKey: [KEY, name, isActive],
    })
}

/**
 * The records an earlier full history made (spec 11): the manual journal entries, the
 * inventory adjustments, the invoices and the bills that are not void and whose memo
 * holds `[QB `, with the party lines of those entries and the ids of those entries that
 * a posted entry reverses (spec 13.4). The reads run only while `isActive` (the Review
 * and Import steps, with "Include history" on). They stay live through the run: the
 * post of a draft is an update of a row this client inserted, and pbtsdb updates only a
 * row its store holds, so these reads hold each draft the run makes.
 *
 * `lists` is the six empty lists when not active, and null until every read has loaded.
 */
export function useHistorySnapshot(isActive: boolean) {
    const entriesCollection = booksCollection('books_journal_entries')
    const adjustmentsCollection = booksCollection('books_inventory_adjustments')
    const invoicesCollection = booksCollection('books_invoices')
    const billsCollection = booksCollection('books_bills')
    const linesCollection = booksCollection('books_journal_lines')

    const entries = useLiveQuery({
        query: q => {
            if (!isActive || !entriesCollection) return null
            return historyEntriesQuery(q, entriesCollection).select(({ entry }) => ({
                id: entry.id,
                number: entry.number,
                memo: entry.memo,
                status: entry.status,
            }))
        },
        queryKey: [KEY, 'entries', isActive],
    })
    // The lines with a party of the history entries (spec 13.4): the import puts a
    // party only on A/R and A/P lines, and a line that settles needs one.
    const lines = useLiveQuery({
        query: q => {
            if (!isActive || !linesCollection || !entriesCollection) return null
            return q
                .from({ line: linesCollection })
                .innerJoin(
                    { entry: historyEntriesQuery(q, entriesCollection) },
                    ({ line, entry }) => eq(line.entry, entry.id)
                )
                .where(({ line }) => or(not(eq(line.customer, '')), not(eq(line.vendor, ''))))
                .select(({ line }) => ({
                    id: line.id,
                    entry: line.entry,
                    position: line.position,
                    account: line.account,
                    customer: line.customer,
                    vendor: line.vendor,
                    debit: line.debit,
                    credit: line.credit,
                    settles: line.settles,
                }))
        },
        queryKey: [KEY, 'lines', isActive],
    })
    // The history entries that a posted entry reverses: Books counts the reversal in
    // the open amount of the item, so the plan must not pair their lines (spec 13.3.2).
    // The outer alias is not `entry`: TanStack DB refuses a subquery whose collection
    // alias is also a collection alias of its parent query.
    const reversed = useLiveQuery({
        query: q => {
            if (!isActive || !entriesCollection) return null
            return q
                .from({ reversal: entriesCollection })
                .innerJoin(
                    { history: historyEntriesQuery(q, entriesCollection) },
                    ({ reversal, history }) => eq(reversal.reverses, history.id)
                )
                .where(({ reversal }) =>
                    and(eq(reversal.status, 'posted'), not(eq(reversal.reverses, '')))
                )
                .select(({ reversal }) => ({ reverses: reversal.reverses }))
        },
        queryKey: [KEY, 'reversed', isActive],
    })
    const adjustments = useHistoryRead(adjustmentsCollection, 'adjustments', isActive)
    const invoices = useHistoryRead(invoicesCollection, 'invoices', isActive)
    const bills = useHistoryRead(billsCollection, 'bills', isActive)

    const reads: QueryState[] = [entries, lines, reversed, adjustments, invoices, bills]
    const isError = isActive && reads.some(read => read.isError)
    const isLoaded = reads.every(read => read.isEnabled && read.isReady)

    const lists = useMemo((): HistoryLists | null => {
        if (!isActive) return noHistory()
        if (!isLoaded) return null
        return {
            history_entries: historyRefsOf(entries.data),
            history_adjustments: historyRefsOf(adjustments.data),
            history_invoices: historyRefsOf(invoices.data),
            history_bills: historyRefsOf(bills.data),
            history_lines: historyLinesOf(lines.data),
            history_reversed: historyReversedOf(reversed.data),
        }
    }, [
        isActive,
        isLoaded,
        entries.data,
        adjustments.data,
        invoices.data,
        bills.data,
        lines.data,
        reversed.data,
    ])

    // What a Retry of the snapshot restarts. The journal entries are a source of
    // useBooksSnapshot already.
    const queries = [
        entries.collection,
        lines.collection,
        reversed.collection,
        adjustments.collection,
        invoices.collection,
        bills.collection,
    ]
    const sources = [
        linesCollection,
        adjustmentsCollection,
        invoicesCollection,
        billsCollection,
    ].filter(source => source !== undefined)

    return { lists, isError, queries, sources }
}
