import {
    FormatDMY,
    FormatISO,
    FormatMDY,
    KindLists,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import { type FieldErrors, useForm, z, zodResolver } from '@tinycld/core/ui/form'
import { useMemo, useState } from 'react'
import { type KindId, kindName } from '../lib/kinds'
import { type ImportFile, useImportStore } from '../stores/import-store'

// The day orders the server reads (server/api DateFormats).
export const DATE_FORMATS = [FormatMDY, FormatDMY, FormatISO] as const

export interface KindMapping {
    // Field id → column index (0-based), -1 for no column.
    mapping: Record<string, number>
    dateFormat: string
}

// Keyed by kind id; only the kinds that have a usable file are in it.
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
        file.kind,
        { mapping: mappingOf(file), dateFormat: file.dateFormat },
    ])
    return Object.fromEntries(entries)
}

function isDateFormat(value: string | undefined): boolean {
    return DATE_FORMATS.some(format => format === value)
}

// Each required field of each file needs a column, and a kind with a date field needs
// one of the three date formats; the message names the kind and field.
function schemaOf(files: ImportFile[]): z.ZodType<MapValues, MapValues> {
    return z.record(z.string(), kindMappingSchema).superRefine((values, ctx) => {
        for (const file of files) {
            const hasDate = file.inspect.fields.some(field => field.is_date)
            if (hasDate && !isDateFormat(values[file.kind]?.dateFormat)) {
                ctx.addIssue({
                    code: 'custom',
                    path: [file.kind, 'dateFormat'],
                    message: `${kindName(file.kind)}: Date format needs a value.`,
                })
            }
            const mapping = values[file.kind]?.mapping ?? {}
            for (const field of file.inspect.fields) {
                if (!field.required || (mapping[field.id] ?? -1) >= 0) continue
                ctx.addIssue({
                    code: 'custom',
                    path: [file.kind, 'mapping', field.id],
                    message: `${kindName(file.kind)}: ${field.label} needs a column.`,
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

    // A kind with a required field without a column starts open; the others start folded.
    const [openKinds, setOpenKinds] = useState<ReadonlySet<string>>(
        () =>
            new Set(
                files
                    .filter(file => missingRequired(file, mappingOf(file)) > 0)
                    .map(file => file.kind)
            )
    )
    const toggle = (kind: KindId) =>
        setOpenKinds(prev => {
            const next = new Set(prev)
            if (next.has(kind)) next.delete(kind)
            else next.add(kind)
            return next
        })

    const keep = (values: MapValues) => {
        for (const file of files) {
            const entry = values[file.kind]
            if (entry) setMapping(file.kind, entry.mapping, entry.dateFormat)
        }
    }

    // A submit with errors opens every card that has one, so the user sees the row.
    const openWithErrors = (errors: FieldErrors<MapValues>) =>
        setOpenKinds(prev => new Set([...prev, ...Object.keys(errors)]))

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
        openKinds,
        toggle,
        onContinue,
        onBack,
    }
}

export type MapControl = ReturnType<typeof useMapForm>['control']
