import { and, eq, like, not } from '@tanstack/db'
import { useLiveQuery } from '@tanstack/react-db'
import {
    MemoIncomeExpensesPrefix,
    MemoOrderPrefix,
    type Snapshot,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import { log } from '@tinycld/core/lib/logger'
import { recoverLiveQueries } from '@tinycld/core/lib/recover-live-queries'
import { useMemo } from 'react'
import { booksCollection } from '../lib/books-collections'
import { openingDay } from '../lib/days'
import { openingLineSelect, openingLinesOf } from '../lib/opening-lines'
import { useImportStore } from '../stores/import-store'
import { useHistorySnapshot } from './useHistorySnapshot'

// The memos of the records an import made are server/api's, which the planner writes.
const PO_MEMO_PATTERN = `${MemoOrderPrefix}%`

const KEY = 'books-quickbooks-import.snapshot'

interface QueryState {
    isEnabled: boolean
    isReady: boolean
    isError: boolean
}

export interface BooksSnapshot {
    // Null until every read has loaded, and while the step is not Review or Import.
    snapshot: Snapshot | null
    isLoading: boolean
    isError: boolean
    retry: () => void
}

/**
 * The Books data the plan needs (spec "Data": the snapshot), read under the caller's
 * access. The reads run on the Review and Import steps only. They stay live through the
 * run: the post of an opening entry and of the income and expenses entry is an update of
 * a row this client inserted, and pbtsdb updates only a row its store holds, so these
 * reads hold both entries. With "Include history" on, the reads of an earlier full
 * history are made too (hooks/useHistorySnapshot.ts).
 */
export function useBooksSnapshot(): BooksSnapshot {
    const step = useImportStore(s => s.step)
    const date = useImportStore(s => s.date)
    const includeHistory = useImportStore(s => s.includeHistory)
    const historyStart = useImportStore(s => s.historyStart)
    const isActive = step === 'review' || step === 'import'
    const history = useHistorySnapshot(isActive && includeHistory)

    const accountsCollection = booksCollection('books_accounts')
    const customersCollection = booksCollection('books_customers')
    const vendorsCollection = booksCollection('books_vendors')
    const productsCollection = booksCollection('books_products')
    const settingsCollection = booksCollection('books_settings')
    const entriesCollection = booksCollection('books_journal_entries')
    const ordersCollection = booksCollection('books_purchase_orders')
    const linesCollection = booksCollection('books_journal_lines')

    // The lists have no `where`: the plan matches every row of a file by name.
    const accounts = useLiveQuery({
        query: q => {
            if (!isActive || !accountsCollection) return null
            return q.from({ account: accountsCollection }).select(({ account }) => ({
                id: account.id,
                number: account.number,
                full_name: account.full_name,
                type: account.type,
                detail_type: account.detail_type,
                inactive: account.inactive,
                parent: account.parent,
            }))
        },
        queryKey: [KEY, 'accounts', isActive],
    })
    const customers = useLiveQuery({
        query: q => {
            if (!isActive || !customersCollection) return null
            return q.from({ customer: customersCollection }).select(({ customer }) => ({
                id: customer.id,
                display_name: customer.display_name,
                inactive: customer.inactive,
                parent: customer.parent,
            }))
        },
        queryKey: [KEY, 'customers', isActive],
    })
    const vendors = useLiveQuery({
        query: q => {
            if (!isActive || !vendorsCollection) return null
            return q.from({ vendor: vendorsCollection }).select(({ vendor }) => ({
                id: vendor.id,
                display_name: vendor.display_name,
                inactive: vendor.inactive,
            }))
        },
        queryKey: [KEY, 'vendors', isActive],
    })
    const products = useLiveQuery({
        query: q => {
            if (!isActive || !productsCollection) return null
            return q.from({ product: productsCollection }).select(({ product }) => ({
                id: product.id,
                name: product.name,
                type: product.type,
                inactive: product.inactive,
                opening_quantity: product.opening_quantity,
                opening_value: product.opening_value,
                asset_account: product.asset_account,
            }))
        },
        queryKey: [KEY, 'products', isActive],
    })
    const settings = useLiveQuery({
        query: q => {
            if (!isActive || !settingsCollection) return null
            return q.from({ settings: settingsCollection }).select(({ settings }) => ({
                id: settings.id,
                close_date: settings.close_date,
                costing_method: settings.costing_method,
                costing_locked: settings.costing_locked,
                fiscal_year_start_month: settings.fiscal_year_start_month,
            }))
        },
        queryKey: [KEY, 'settings', isActive],
    })
    const opening = useLiveQuery({
        query: q => {
            if (!isActive || !entriesCollection) return null
            return q
                .from({ entry: entriesCollection })
                .where(({ entry }) =>
                    and(eq(entry.origin, 'opening_balance'), not(eq(entry.status, 'void')))
                )
                .select(({ entry }) => ({
                    id: entry.id,
                    date: entry.date,
                    status: entry.status,
                    memo: entry.memo,
                }))
        },
        queryKey: [KEY, 'opening', isActive],
    })
    // The lines of the opening entry: off until its id is known (a blank id matches the
    // lines whose entry is empty). `isEnabled` of an off query is false, so the snapshot
    // waits for these lines when an opening entry exists.
    const openingId = opening.data?.[0]?.id ?? ''
    const openingLines = useLiveQuery({
        query: q => {
            if (!isActive || !linesCollection || openingId === '') return null
            return q
                .from({ line: linesCollection })
                .where(({ line }) => eq(line.entry, openingId))
                .select(({ line }) => openingLineSelect(line))
        },
        queryKey: [KEY, 'opening-lines', isActive, openingId],
    })
    // The exact memo of this run's day: the Starting date, or the opening day of a history.
    // A day that is no day is '': no entry is this run's, as in the CLI's loadSnapshot. The
    // query is off then (a blank memo is no filter, and the bare prefix is a real memo), and
    // the snapshot holds no income entry without waiting for it.
    const incomeDay = includeHistory ? openingDay(historyStart) : date
    const hasIncomeDay = incomeDay !== ''
    const incomeMemo = `${MemoIncomeExpensesPrefix}${incomeDay}`
    const income = useLiveQuery({
        query: q => {
            if (!isActive || !entriesCollection || !hasIncomeDay) return null
            return q
                .from({ entry: entriesCollection })
                .where(({ entry }) =>
                    and(eq(entry.memo, incomeMemo), not(eq(entry.status, 'void')))
                )
                .select(({ entry }) => ({ id: entry.id, status: entry.status }))
        },
        queryKey: [KEY, 'income', isActive, incomeMemo],
    })
    const orders = useLiveQuery({
        query: q => {
            if (!isActive || !ordersCollection) return null
            return q
                .from({ order: ordersCollection })
                .where(({ order }) => like(order.memo, PO_MEMO_PATTERN))
                .select(({ order }) => ({ vendor: order.vendor, memo: order.memo }))
        },
        queryKey: [KEY, 'orders', isActive],
    })

    const reads: QueryState[] = [accounts, customers, vendors, products, settings, opening, orders]
    const isError =
        reads.some(read => read.isError) ||
        income.isError ||
        openingLines.isError ||
        history.isError
    const linesLoaded = openingId === '' || (openingLines.isEnabled && openingLines.isReady)
    const incomeLoaded = !hasIncomeDay || (income.isEnabled && income.isReady)
    const isLoaded =
        reads.every(read => read.isEnabled && read.isReady) && linesLoaded && incomeLoaded
    const historyLists = history.lists

    const snapshot = useMemo(() => {
        if (!isLoaded || !historyLists) return null
        const openingEntry = opening.data?.[0]
        const incomeEntry = hasIncomeDay ? income.data?.[0] : undefined
        const setting = settings.data?.[0]
        const built: Snapshot = {
            accounts: (accounts.data ?? []).map(row => ({
                id: row.id,
                number: row.number ?? '',
                full_name: row.full_name ?? '',
                type: row.type,
                detail_type: row.detail_type,
                inactive: row.inactive === true,
                parent: row.parent ?? '',
            })),
            customers: (customers.data ?? []).map(row => ({
                id: row.id,
                display_name: row.display_name,
                inactive: row.inactive === true,
                parent: row.parent ?? '',
            })),
            vendors: (vendors.data ?? []).map(row => ({
                id: row.id,
                display_name: row.display_name,
                inactive: row.inactive === true,
            })),
            products: (products.data ?? []).map(row => ({
                id: row.id,
                name: row.name,
                type: row.type,
                inactive: row.inactive === true,
                opening_quantity: row.opening_quantity ?? 0,
                opening_value: row.opening_value ?? 0,
                asset_account: row.asset_account ?? '',
            })),
            opening_balance_date: openingEntry?.date ?? '',
            opening_balance_id: openingEntry?.id ?? '',
            opening_balance_status: openingEntry?.status ?? '',
            opening_balance_memo: openingEntry?.memo ?? '',
            opening_balance_lines: openingLinesOf(openingLines.data),
            income_expenses_id: incomeEntry?.id ?? '',
            income_expenses_status: incomeEntry?.status ?? '',
            income_expenses_entry: incomeEntry !== undefined,
            close_date: setting?.close_date ?? '',
            costing_method: setting?.costing_method ?? '',
            costing_locked: setting?.costing_locked === true,
            // 0 reads as January on the server.
            fiscal_year_start_month: setting?.fiscal_year_start_month ?? 0,
            purchase_orders: (orders.data ?? []).map(row => ({
                vendor: row.vendor,
                memo: row.memo ?? '',
            })),
            ...historyLists,
        }
        return built
    }, [
        isLoaded,
        hasIncomeDay,
        historyLists,
        accounts.data,
        customers.data,
        vendors.data,
        products.data,
        settings.data,
        opening.data,
        openingLines.data,
        income.data,
        orders.data,
    ])

    const retry = () => {
        const sources = [
            accountsCollection,
            customersCollection,
            vendorsCollection,
            productsCollection,
            settingsCollection,
            entriesCollection,
            ordersCollection,
            linesCollection,
        ].filter(source => source !== undefined)
        void recoverLiveQueries({
            queries: [
                accounts.collection,
                customers.collection,
                vendors.collection,
                products.collection,
                settings.collection,
                opening.collection,
                openingLines.collection,
                income.collection,
                orders.collection,
                ...history.queries,
            ],
            sources: [...sources, ...history.sources],
            onError: err => log.error('books-quickbooks-import.snapshot', err),
        })
    }

    return { snapshot, isLoading: isActive && snapshot === null && !isError, isError, retry }
}
