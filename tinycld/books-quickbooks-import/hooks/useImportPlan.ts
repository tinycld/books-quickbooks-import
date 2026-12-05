import { useQuery } from '@tanstack/react-query'
import type { PlanResponse } from '@tinycld/app-generated/books-quickbooks-import-api'
import { log } from '@tinycld/core/lib/logger'
import { refusalOf, requestPlan } from '../lib/import-api'
import { useImportStore } from '../stores/import-store'
import { useBooksSnapshot } from './useBooksSnapshot'
import { reloadLostCollections } from './useImportRun'

export const PLAN_FAILED_TEXT = 'The plan could not be loaded. Try again.'
export const SNAPSHOT_FAILED_TEXT = 'Books data could not be loaded.'

export type PlanStatus = 'loading' | 'error' | 'ready'

export interface ImportPlan {
    plan: PlanResponse | null
    status: PlanStatus
    // The text of the error state; '' in the other states.
    message: string
    retry: () => void
}

// A 4xx refusal shows the server's own message; a server fault or a network failure shows
// that the plan could not be loaded.
function planFailureText(error: unknown): string {
    return refusalOf(error) ?? PLAN_FAILED_TEXT
}

/**
 * The plan of the Review step. Call it once, in the screen, so that its reads live
 * through the Review and Import steps.
 *
 * The request runs each time the Review step is entered (from Map columns, or Back to
 * review after a run), when the switch changes and on Retry: the request is enabled on
 * the Review step only, once the snapshot has loaded, while no run writes and after the
 * read again of a lost group's collections (a failed read is the error state), and every
 * answer is stale at once, so each entry asks again with a new snapshot. The answer goes
 * to the store (`plan`), where the Import step reads it.
 */
export function useImportPlan(): ImportPlan {
    const step = useImportStore(s => s.step)
    const date = useImportStore(s => s.date)
    const files = useImportStore(s => s.files)
    const incomeAndExpenses = useImportStore(s => s.incomeAndExpenses)
    const includeHistory = useImportStore(s => s.includeHistory)
    const historyStart = useImportStore(s => s.historyStart)
    const isRunning = useImportStore(s => s.isRunning)
    const plan = useImportStore(s => s.plan)
    // After a lost answer, the plan waits for the lost group's collections to be read again
    // (hooks/useImportRun.ts reloadLostCollections).
    const reload = useImportStore(s => s.reload)
    const books = useBooksSnapshot()
    const snapshot = books.snapshot

    const query = useQuery({
        queryKey: ['books-quickbooks-import.plan', incomeAndExpenses, includeHistory, historyStart],
        queryFn: async ({ signal }) => {
            if (!snapshot) throw new Error('The snapshot is not loaded.')
            useImportStore.getState().setPlan(null)
            // A file with a problem is shown on the Files step but is not planned.
            const usable = files.filter(file => !file.inspect.problem)
            try {
                const answer = await requestPlan({
                    date,
                    files: usable,
                    incomeAndExpenses,
                    includeHistory,
                    historyStart,
                    snapshot,
                    signal,
                })
                // An answer of a request that a newer one replaced is not shown.
                if (!signal.aborted) useImportStore.getState().setPlan(answer)
                return answer
            } catch (error) {
                if (refusalOf(error) === null && !signal.aborted) {
                    log.warn('books-quickbooks-import.plan', 'plan failed', { error })
                }
                throw error
            }
        },
        enabled: step === 'review' && snapshot !== null && !isRunning && reload === 'idle',
        retry: false,
        staleTime: 0,
        gcTime: 0,
        refetchOnMount: 'always',
        refetchOnWindowFocus: false,
        refetchOnReconnect: false,
        // Offline is a failure to show now, not a request to hold.
        networkMode: 'always',
    })

    const retry = () => {
        if (reload === 'failed') {
            void reloadLostCollections()
            return
        }
        if (books.isError) {
            books.retry()
            return
        }
        void query.refetch()
    }

    const isSnapshotError = books.isError || reload === 'failed'
    if (isSnapshotError)
        return { plan: null, status: 'error', message: SNAPSHOT_FAILED_TEXT, retry }
    if (books.isLoading || reload === 'reloading' || query.isFetching) {
        return { plan: null, status: 'loading', message: '', retry }
    }
    if (query.isError) {
        return { plan: null, status: 'error', message: planFailureText(query.error), retry }
    }
    if (!plan) return { plan: null, status: 'loading', message: '', retry }
    return { plan, status: 'ready', message: '', retry }
}
