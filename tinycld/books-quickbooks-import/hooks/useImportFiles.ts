import {
    AcceptedExtensions,
    type InspectResponse,
    MaxFileBytes,
    ProblemTooBig,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import { type PickedFile, uploadFileToPickedFile } from '@tinycld/core/file-viewer/picked-file'
import { usePickFiles } from '@tinycld/core/file-viewer/use-pick-files'
import { log } from '@tinycld/core/lib/logger'
import { Platform } from 'react-native'
import { inspectFile, refusalOf } from '../lib/import-api'
import { isSourceId, type KindId, kindIdOf } from '../lib/kinds'
import { useImportStore } from '../stores/import-store'

export const SEND_FAILED_TEXT = 'The file could not be sent. Try again.'
export const PICK_FAILED_TEXT = 'The file picker could not open. Try again.'
// The name of the refused entry of a picker that failed: no file was chosen.
export const PICK_FAILED_NAME = 'Choose files'

// The MIME type of each extension the server may accept. The accept list itself is the
// server's (AcceptedExtensions); a native picker filters by MIME type only. IIF has no
// registered MIME type, so .iif takes application/octet-stream and the native picker offers
// the file (iOS reads it as public.data); the server reads every file by its content and
// refuses any other.
const EXTENSION_MIME_TYPES: Record<string, string> = {
    '.csv': 'text/csv',
    '.xlsx': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    '.xls': 'application/vnd.ms-excel',
    '.iif': 'application/octet-stream',
}

const ACCEPTED = AcceptedExtensions.split(',')

// The web file input takes the extensions as they are: a browser maps .csv to a MIME
// type by the operating system, and Windows calls a CSV file application/vnd.ms-excel.
const PICKER_TYPES =
    Platform.OS === 'web'
        ? ACCEPTED
        : ACCEPTED.map(ext => EXTENSION_MIME_TYPES[ext]).filter(type => type !== undefined)

// A 4xx refusal shows the server's own message; a server fault or a network failure shows
// that the file could not be sent, because its text does not help the user.
function failureText(error: unknown): string {
    const refusal = refusalOf(error)
    if (refusal !== null) return refusal
    log.warn('books-quickbooks-import.inspect', 'inspect failed', { error })
    return SEND_FAILED_TEXT
}

// The files of the Files step: Choose files, the web drop and "Use as". Each file goes to
// the inspect route in turn, and its answer lands in the import store.
export function useImportFiles() {
    const { pickFiles } = usePickFiles()
    const reading = useImportStore(s => s.reading)
    const isAdding = reading !== null

    const place = (picked: PickedFile, answer: InspectResponse, kind: KindId | undefined) => {
        const store = useImportStore.getState()
        if (answer.refused) {
            store.addRefused({ name: picked.name, reason: answer.problem })
            return
        }
        if (!kind) {
            store.addUnrecognised({ picked, inspect: answer })
            return
        }
        store.putFile({
            kind,
            picked,
            inspect: answer,
            mapping: answer.mapping ?? {},
            dateFormat: answer.date_format,
            replaced: null,
        })
        // A file of the other product turns the Source choice, so its block and exports show.
        if (isSourceId(answer.source) && answer.source !== store.source) {
            store.setSource(answer.source)
        }
        // The trial balance names its as-of day; it fills an empty Starting date only.
        if (kind === 'balances' && store.date === '' && answer.as_of !== '') {
            store.setDate(answer.as_of)
        }
    }

    const addOne = async (picked: PickedFile) => {
        const store = useImportStore.getState()
        if (picked.size > MaxFileBytes) {
            store.addRefused({ name: picked.name, reason: ProblemTooBig })
            return
        }
        store.setReading(picked.name)
        try {
            const answer = await inspectFile(picked)
            place(picked, answer, kindIdOf(answer.kind))
        } catch (error) {
            store.addRefused({ name: picked.name, reason: failureText(error) })
        }
    }

    // In order, one at a time: a later file of a kind replaces an earlier one, as the
    // user chose them.
    const addFiles = async (picked: PickedFile[]) => {
        try {
            for (const file of picked) await addOne(file)
        } finally {
            useImportStore.getState().setReading(null)
        }
    }

    // "Use as": the server reads the file again as the kind the user picked. A failure
    // takes the file out of the list and names the reason, so the user can add it again.
    // Not named `useAs`: biome takes a `use…` call in a press handler for a hook.
    const assignKind = async (name: string, kind: KindId) => {
        const store = useImportStore.getState()
        const entry = store.unrecognised.find(item => item.picked.name === name)
        if (!entry || isAdding) return
        store.setReading(name)
        try {
            const answer = await inspectFile(entry.picked, kind)
            store.takeUnrecognised(name)
            place(entry.picked, answer, kind)
        } catch (error) {
            store.takeUnrecognised(name)
            store.addRefused({ name, reason: failureText(error) })
        } finally {
            useImportStore.getState().setReading(null)
        }
    }

    // The picker opens inside the press that asked for it: a browser opens a file input
    // only from a user gesture.
    const choose = () => {
        if (isAdding) return
        pickFiles({ sources: ['documents'], multiple: true, mimeTypes: PICKER_TYPES }).then(
            picked => void addFiles(picked),
            error => {
                log.error('books-quickbooks-import.pick', error)
                useImportStore
                    .getState()
                    .addRefused({ name: PICK_FAILED_NAME, reason: PICK_FAILED_TEXT })
            }
        )
    }

    // A drop while a file is in flight is ignored, as Choose files is disabled then.
    const drop = (dropped: File[]) => {
        if (isAdding) return
        void addFiles(dropped.map(uploadFileToPickedFile))
    }

    return { addFiles, assignKind, choose, drop, isAdding, reading }
}
