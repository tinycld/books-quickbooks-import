import type { PlanResponse, WriteGroup } from '@tinycld/app-generated/books-quickbooks-import-api'
import { log } from '@tinycld/core/lib/logger'
import { useConnectivityStore } from '@tinycld/core/lib/stores/connectivity-store'
import { writesAvailability } from '@tinycld/core/lib/writes-available'
import { applyGroup } from '../lib/apply-writes'
import { reloadWrittenCollections } from '../lib/books-collections'
import { toRunStop } from '../lib/run-errors'
import { type RunState, useImportStore } from '../stores/import-store'

export interface ImportRun {
    start: () => Promise<void>
    backToReview: () => void
    importMore: () => void
}

// The skipped rows of each kind, from the plan's counts.
function skippedOf(plan: PlanResponse): Record<string, number> {
    return Object.fromEntries(plan.kinds.map(kind => [kind.kind, kind.skipped]))
}

function sumOf(counts: Record<string, number>): number {
    return Object.values(counts).reduce((sum, count) => sum + count, 0)
}

function collectionsOf(group: WriteGroup): string[] {
    return [...new Set(group.writes.map(write => write.collection))]
}

/**
 * Reads the collections of a lost write group again from the server, before the next plan
 * is asked (the plan waits while `reload` is not 'idle'). A failed read stays 'failed', so
 * the Review step shows the error with Retry, which calls this again.
 */
export async function reloadLostCollections(): Promise<void> {
    const store = useImportStore.getState()
    const names = store.lostCollections
    if (names.length === 0) {
        store.setReload('idle')
        return
    }
    store.setReload('reloading')
    try {
        await reloadWrittenCollections(names)
    } catch (error) {
        log.error('books-quickbooks-import.reload', error, { collections: names })
        useImportStore.getState().setReload('failed')
        return
    }
    const after = useImportStore.getState()
    after.setLostCollections([])
    after.setReload('idle')
}

// Writes the plan's groups in the plan's order (the server orders them by kind), one
// transaction each, and keeps the progress in the store.
async function writePlan(plan: PlanResponse) {
    const store = useImportStore.getState()
    const done: Record<string, number> = {}
    const run: RunState = {
        status: 'running',
        done: {},
        totals: plan.run_totals,
        kinds: plan.kinds.map(kind => kind.kind),
        skipped: skippedOf(plan),
        stop: null,
    }
    store.setRun(run)
    for (const group of plan.writes) {
        try {
            await applyGroup(group)
        } catch (error) {
            const stop = toRunStop(error, group)
            log.warn('books-quickbooks-import.run', 'the run stopped', {
                kind: stop.kind,
                row: stop.row,
                isLost: stop.isLost,
                error,
            })
            // The writes are not optimistic, so rows the server stored without an answer
            // are not in the store; the next plan reads these collections again first.
            if (stop.isLost) store.setLostCollections(collectionsOf(group))
            store.setRun({
                ...run,
                status: stop.isLost ? 'lost' : 'stopped',
                done: { ...done },
                stop: {
                    kind: stop.kind,
                    row: stop.row,
                    name: stop.name,
                    message: stop.message,
                    importedBefore: sumOf(done),
                },
            })
            return
        }
        for (const count of group.done) done[count.kind] = (done[count.kind] ?? 0) + count.rows
        store.setRun({ ...run, done: { ...done } })
    }
    store.setRun({ ...run, status: 'done', done: { ...done } })
}

/**
 * The run of the Import step. `start` holds the screen on the Import step through every
 * write (the `isRunning` flag is set before the first write, so an optimistic row cannot
 * move the screen), and does nothing without a plan of Ready rows, while a run writes, or
 * while writes cannot reach the server. `backToReview` returns to a new plan of the same
 * files and mapping; `importMore` returns to an empty Files step.
 */
export function useImportRun(): ImportRun {
    const start = async () => {
        const store = useImportStore.getState()
        const plan = store.plan
        if (!plan || plan.ready_total === 0 || store.isRunning) return
        if (!writesAvailability(useConnectivityStore.getState()).available) return
        store.setRunning(true)
        store.setStep('import')
        try {
            await writePlan(plan)
        } finally {
            useImportStore.getState().setRunning(false)
        }
    }

    // The Review step asks for a new plan, with a new snapshot, each time it is entered
    // (hooks/useImportPlan.ts); the plan of before is no longer true. After a lost answer
    // the collections of the lost group are read again first.
    const backToReview = () => {
        const store = useImportStore.getState()
        if (store.isRunning) return
        const mustReload = store.lostCollections.length > 0
        if (mustReload) store.setReload('reloading')
        store.setRun(null)
        store.setPlan(null)
        store.setStep('review')
        if (mustReload) void reloadLostCollections()
    }

    const importMore = () => {
        const store = useImportStore.getState()
        if (store.isRunning) return
        store.reset()
    }

    return { start, backToReview, importMore }
}
