import {
    type InspectResponse,
    type KindCount,
    KindHistory,
    type PlanResponse,
    SourceOnline,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import type { PickedFile } from '@tinycld/core/file-viewer/picked-file'
import { create } from '@tinycld/core/lib/store'
import type { KindId, SourceId } from '../lib/kinds'

export type ImportStep = 'files' | 'map' | 'review' | 'import'

// One file of a kind, with the server's answer and the mapping the user keeps.
export interface ImportFile {
    // The kind id, or `history-<n>` for a Journal file. It holds no `.`: it is a form path.
    key: string
    kind: KindId
    picked: PickedFile
    inspect: InspectResponse
    // Field id → column index (0-based), -1 for no column.
    mapping: Record<string, number>
    dateFormat: string
    // The name of the file this one took the place of, or null.
    replaced: string | null
}

export type NewImportFile = Omit<ImportFile, 'key' | 'replaced'>

// A file the server read but could not give a kind; the "Use as" picker gives it one.
export interface UnrecognisedFile {
    picked: PickedFile
    inspect: InspectResponse
}

// A file that was not added, with the reason.
export interface RefusedFile {
    name: string
    reason: string
}

// Where a stopped run stopped, and how many records it stored before that row.
export interface RunStopState {
    kind: string
    row: number
    name: string
    message: string
    importedBefore: number
}

// The progress of the Import step. `done` and `skipped` are keyed by kind id; `totals` are
// the plan's run_totals, in the order of the writes; `kinds` are the plan's kinds, in the
// plan's order.
export type RunState = {
    status: 'running' | 'stopped' | 'lost' | 'done'
    done: Record<string, number>
    totals: KindCount[]
    kinds: string[]
    skipped: Record<string, number>
    stop: RunStopState | null
}

interface ImportData {
    step: ImportStep
    // The QuickBooks product of the Source choice: it picks the blocks of the Files step.
    source: SourceId
    // The Starting date as YYYY-MM-DD, or '' before it is set.
    date: string
    files: ImportFile[]
    // The number of the next Journal file key; a removed key is not given again.
    nextJournal: number
    unrecognised: UnrecognisedFile[]
    refused: RefusedFile[]
    incomeAndExpenses: boolean
    // The "Include history" choice of the Files step: the plan request's `history`.
    includeHistory: boolean
    // The first day of the history as YYYY-MM-DD, or '' until the Files step sets it.
    historyStart: string
    // True while the Import step writes; the run holds its screen through each write.
    isRunning: boolean
    // The name of the file the server reads now, or null when no file is in flight.
    reading: string | null
    // The server's plan of the Review step, or null before it answers.
    plan: PlanResponse | null
    // The run of the Import step, or null before it starts.
    run: RunState | null
    // The collections of a write group whose answer was lost: the server may have stored
    // the group, so the next plan waits until they are read again from the server.
    lostCollections: string[]
    // The read of `lostCollections` before the next plan.
    reload: 'idle' | 'reloading' | 'failed'
}

interface ImportState extends ImportData {
    setStep: (step: ImportStep) => void
    setSource: (source: SourceId) => void
    setDate: (date: string) => void
    putFile: (file: NewImportFile) => void
    removeFile: (key: string) => void
    addUnrecognised: (entry: UnrecognisedFile) => void
    takeUnrecognised: (name: string) => void
    addRefused: (entry: RefusedFile) => void
    setMapping: (key: string, mapping: Record<string, number>, dateFormat: string) => void
    setIncomeAndExpenses: (on: boolean) => void
    setIncludeHistory: (on: boolean) => void
    setHistoryStart: (day: string) => void
    setRunning: (on: boolean) => void
    setReading: (name: string | null) => void
    setPlan: (plan: PlanResponse | null) => void
    setRun: (run: RunState | null) => void
    setLostCollections: (names: string[]) => void
    setReload: (reload: ImportData['reload']) => void
    reset: () => void
}

const INITIAL: ImportData = {
    step: 'files',
    source: SourceOnline,
    date: '',
    files: [],
    nextJournal: 1,
    unrecognised: [],
    refused: [],
    incomeAndExpenses: true,
    includeHistory: false,
    historyStart: '',
    isRunning: false,
    reading: null,
    plan: null,
    run: null,
    lostCollections: [],
    reload: 'idle',
}

// The state of one run of the import. Not persisted: the picked files cannot be kept
// across a reload, so a run without them would be no run at all.
export const useImportStore = create<ImportState>()(set => ({
    ...INITIAL,
    setStep: step => set({ step }),
    setSource: source => set({ source }),
    setDate: date => set({ date }),
    // A file of a kind that has one takes its place; the block then names the old file.
    // A Journal file of a name in the store takes that file's place and key; another name
    // is added with the next key. A file is in one place only, so an earlier refused or
    // unrecognised entry of the same name goes: its reason is no longer true.
    putFile: file =>
        set(state => {
            const name = file.picked.name
            const lists = {
                unrecognised: state.unrecognised.filter(item => item.picked.name !== name),
                refused: state.refused.filter(item => item.name !== name),
            }
            if (file.kind === KindHistory) {
                const same = state.files.find(
                    entry => entry.kind === KindHistory && entry.picked.name === name
                )
                if (same) {
                    const files = state.files.map(entry =>
                        entry === same ? { ...file, key: same.key, replaced: null } : entry
                    )
                    return { files, ...lists }
                }
                const key = `history-${state.nextJournal}`
                return {
                    files: [...state.files, { ...file, key, replaced: null }],
                    nextJournal: state.nextJournal + 1,
                    ...lists,
                }
            }
            const old = state.files.find(entry => entry.kind === file.kind)
            const replaced = old ? old.picked.name : null
            const others = state.files.filter(entry => entry.kind !== file.kind)
            return {
                files: [...others, { ...file, key: file.kind, replaced }],
                ...lists,
            }
        }),
    removeFile: key => set(state => ({ files: state.files.filter(entry => entry.key !== key) })),
    // A file of the same name takes the place of the earlier entry in either list.
    addUnrecognised: entry =>
        set(state => ({
            unrecognised: [
                ...state.unrecognised.filter(item => item.picked.name !== entry.picked.name),
                entry,
            ],
            refused: state.refused.filter(item => item.name !== entry.picked.name),
        })),
    takeUnrecognised: name =>
        set(state => ({
            unrecognised: state.unrecognised.filter(item => item.picked.name !== name),
        })),
    addRefused: entry =>
        set(state => ({
            refused: [...state.refused.filter(item => item.name !== entry.name), entry],
            unrecognised: state.unrecognised.filter(item => item.picked.name !== entry.name),
        })),
    setMapping: (key, mapping, dateFormat) =>
        set(state => ({
            files: state.files.map(entry =>
                entry.key === key ? { ...entry, mapping, dateFormat } : entry
            ),
        })),
    setIncomeAndExpenses: on => set({ incomeAndExpenses: on }),
    setIncludeHistory: on => set({ includeHistory: on }),
    setHistoryStart: day => set({ historyStart: day }),
    setRunning: on => set({ isRunning: on }),
    setReading: name => set({ reading: name }),
    setPlan: plan => set({ plan }),
    setRun: run => set({ run }),
    setLostCollections: names => set({ lostCollections: names }),
    setReload: reload => set({ reload }),
    reset: () => set(INITIAL),
}))
