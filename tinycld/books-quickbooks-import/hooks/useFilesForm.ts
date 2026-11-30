import { useForm, z, zodResolver } from '@tinycld/core/ui/form'
import { isRealDay } from '../lib/days'
import { useImportStore } from '../stores/import-store'

export const NO_FILE_HINT = 'Add at least one QuickBooks export to continue.'
export const DATE_HINT = 'Enter the starting date.'

// fileCount is not an input: it counts the kinds with a usable file, so the rule "at
// least one file" is a rule of the form like the Starting date. It is the first key, so
// its issue comes first and the footer names a missing file before the date.
const filesSchema = z.object({
    fileCount: z.number().min(1, NO_FILE_HINT),
    date: z.string().refine(isRealDay, DATE_HINT),
    includeHistory: z.boolean(),
})

type FilesValues = z.infer<typeof filesSchema>

// The footer says the first rule the current values break, from the schema itself.
function footerHint(values: FilesValues): string | undefined {
    const result = filesSchema.safeParse(values)
    if (result.success) return undefined
    return result.error.issues[0]?.message
}

// The form of the Files step. The Starting date and the "Include history" choice live in
// the import store (the trial balance can fill the date while the step is open, and the
// blocks of the history kinds follow the choice); the form reads them through `values`
// and writes each change back to the store.
export function useFilesForm() {
    const date = useImportStore(s => s.date)
    const includeHistory = useImportStore(s => s.includeHistory)
    // A file with a problem is shown but not imported, so it does not count.
    const fileCount = useImportStore(s => s.files.filter(file => !file.inspect.problem).length)
    // A file in flight can still land in a kind, and the Map step takes its columns
    // once when it opens, so Continue waits until the server has answered.
    const isReading = useImportStore(s => s.reading !== null)
    const setDate = useImportStore(s => s.setDate)
    const setIncludeHistory = useImportStore(s => s.setIncludeHistory)
    const setStep = useImportStore(s => s.setStep)

    const form = useForm<FilesValues>({
        resolver: zodResolver(filesSchema),
        mode: 'onChange',
        values: { date, fileCount, includeHistory },
    })

    const submit = form.handleSubmit(values => {
        if (useImportStore.getState().reading !== null) return
        setDate(values.date)
        setIncludeHistory(values.includeHistory)
        setStep('map')
    })
    const onContinue = () => void submit()

    const isValid = form.formState.isValid
    const canContinue = isValid && !isReading
    const hint = footerHint({ date, fileCount, includeHistory })
    return { control: form.control, setDate, setIncludeHistory, onContinue, canContinue, hint }
}

export type FilesControl = ReturnType<typeof useFilesForm>['control']
