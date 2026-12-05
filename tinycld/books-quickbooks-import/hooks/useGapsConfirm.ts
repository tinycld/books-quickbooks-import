import type { JournalGap } from '@tinycld/app-generated/books-quickbooks-import-api'
import { useForm, z, zodResolver } from '@tinycld/core/ui/form'

export const GAPS_HINT = 'Confirm the times with no transactions, or add the missing Journal file.'
export const GAPS_CONFIRM_LABEL = 'The company had no transactions in these times.'

function gapsSchema(gaps: readonly JournalGap[]) {
    return z.object({ confirmed: z.boolean() }).superRefine((values, ctx) => {
        if (gaps.length === 0 || values.confirmed) return
        ctx.addIssue({ code: 'custom', message: GAPS_HINT, path: ['confirmed'] })
    })
}

type GapsValues = z.infer<ReturnType<typeof gapsSchema>>

// The confirm switch of the plan's Journal warnings. The server holds nothing back for a
// warning (spec 3.5.9), so the rule lives here and gates the Import button. The form
// lives as long as one plan: a new plan unmounts the Review rows and so turns the switch off.
export function useGapsConfirm(gaps: readonly JournalGap[]) {
    const schema = gapsSchema(gaps)
    const form = useForm<GapsValues>({
        resolver: zodResolver(schema),
        mode: 'onChange',
        defaultValues: { confirmed: false },
    })
    const confirmed = form.watch('confirmed')
    const result = schema.safeParse({ confirmed })
    const hint = result.success ? undefined : result.error.issues[0]?.message
    // The rule runs again on the press, also for the keyboard shortcut.
    const confirmAnd = (action: () => void) => () => void form.handleSubmit(action)()
    // Read on every render so the form keeps its isValid subscription. isValid stays
    // false until the resolver has run once; with no warnings there is nothing to
    // confirm, so Import must not wait for it.
    const { isValid } = form.formState
    const isConfirmed = gaps.length === 0 || isValid
    return {
        control: form.control,
        isConfirmed,
        hint,
        confirmAnd,
    }
}

export type GapsControl = ReturnType<typeof useGapsConfirm>['control']
