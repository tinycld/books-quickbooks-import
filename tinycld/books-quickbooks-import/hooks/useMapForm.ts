import {
    FormatDMY,
    FormatISO,
    FormatMDY,
    KindLists,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import { type FieldErrors, useForm, z, zodResolver } from '@tinycld/core/ui/form'
import { useMemo, useState } from 'react'
import { fileLabel } from '../lib/journal-files'
import { type ImportFile, useImportStore } from '../stores/import-store'

// The day orders the server reads (server/api DateFormats).
export const DATE_FORMATS = [FormatMDY, FormatDMY, FormatISO] as const

export interface KindMapping {
    // Field id → column index (0-based), -1 for no column.
    mapping: Record<string, number>
    dateFormat: string
}

// Keyed by file key (the kind id, or `history-<n>`); only usable files are in it.
export type MapValues = Record<string, KindMapping>

const kindMappingSchema = z.object({
    mapping: z.record(z.string(), z.number().int()),
    dateFormat: z.string(),
})

// A file with a problem is shown on the Files step but is not mapped or imported. A lists
// file is imported but has no card: its layout is fixed, so it has no fields to map.
function usableFiles(files: ImportFile[]): ImportFile[] {
    return files.filter(file => !file.inspect.problem && file.kind !== KindLists)
}

// Every field of the kind has a value: the server's column, or -1.
function mappingOf(file: ImportFile): Record<string, number> {
    const entries = file.inspect.fields.map(field => [field.id, file.mapping[field.id] ?? -1])
    return Object.fromEntries(entries)
}

function defaultsOf(files: ImportFile[]): MapValues {
    const entries = files.map(file => [
        file.key,
        { mapping: mappingOf(file), dateFormat: file.dateFormat },
    ])
    return Object.fromEntries(entries)
}

function isDateFormat(value: string | undefined): boolean {
    return DATE_FORMATS.some(format => format === value)
}

// Each required field of each file needs a column, and a kind with a date field needs
// one of the three date formats; the message names the file and field.
function schemaOf(files: ImportFile[]): z.ZodType<MapValues, MapValues> {
    const filesOfKind = new Map<ImportFile['kind'], number>()
    for (const file of files) {
        filesOfKind.set(file.kind, (filesOfKind.get(file.kind) ?? 0) + 1)
    }
    return z.record(z.string(), kindMappingSchema).superRefine((values, ctx) => {
        for (const file of files) {
            const label = fileLabel(file.kind, file.picked.name, filesOfKind.get(file.kind) ?? 1)
            const hasDate = file.inspect.fields.some(field => field.is_date)
            if (hasDate && !isDateFormat(values[file.key]?.dateFormat)) {
                ctx.addIssue({
                    code: 'custom',
                    path: [file.key, 'dateFormat'],
                    message: `${label}: Date format needs a value.`,
                })
            }
            const mapping = values[file.key]?.mapping ?? {}
            for (const field of file.inspect.fields) {
                if (!field.required || (mapping[field.id] ?? -1) >= 0) continue
                ctx.addIssue({
                    code: 'custom',
                    path: [file.key, 'mapping', field.id],
                    message: `${label}: ${field.label} needs a column.`,
                })
            }
        }
    })
}

export function missingRequired(file: ImportFile, mapping: Record<string, number>): number {
    return file.inspect.fields.filter(field => field.required && (mapping[field.id] ?? -1) < 0)
        .length
}

// The form of the Map columns step: one mapping and date format for each usable file.
export function useMapForm() {
    const allFiles = useImportStore(s => s.files)
    const setMapping = useImportStore(s => s.setMapping)
    const setStep = useImportStore(s => s.setStep)
    const files = useMemo(() => usableFiles(allFiles), [allFiles])
    const schema = useMemo(() => schemaOf(files), [files])

    const form = useForm<MapValues>({
        resolver: zodResolver(schema),
        defaultValues: defaultsOf(files),
    })

    // A file with a required field without a column starts open; the others start folded.
    const [openKeys, setOpenKeys] = useState<ReadonlySet<string>>(
        () =>
            new Set(
                files
                    .filter(file => missingRequired(file, mappingOf(file)) > 0)
                    .map(file => file.key)
            )
    )
    const toggle = (key: string) =>
        setOpenKeys(prev => {
            const next = new Set(prev)
            if (next.has(key)) next.delete(key)
            else next.add(key)
            return next
        })

    const keep = (values: MapValues) => {
        for (const file of files) {
            const entry = values[file.key]
            if (entry) setMapping(file.key, entry.mapping, entry.dateFormat)
        }
    }

    // A submit with errors opens every card that has one, so the user sees the row.
    const openWithErrors = (errors: FieldErrors<MapValues>) =>
        setOpenKeys(prev => new Set([...prev, ...Object.keys(errors)]))

    const submit = form.handleSubmit(values => {
        keep(values)
        setStep('review')
    }, openWithErrors)
    const onContinue = () => void submit()

    // Back keeps the files and the columns picked so far.
    const onBack = () => {
        keep(form.getValues())
        setStep('files')
    }

    return {
        control: form.control,
        errors: form.formState.errors,
        isSubmitted: form.formState.isSubmitted,
        files,
        openKeys,
        toggle,
        onContinue,
        onBack,
    }
}

export type MapControl = ReturnType<typeof useMapForm>['control']
