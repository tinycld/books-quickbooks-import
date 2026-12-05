import { useController } from '@tinycld/core/ui/form'
import { DateField } from '@tinycld/core/ui/forms/fields/DateField'
import { Text, View } from 'react-native'
import type { FilesControl } from '../hooks/useFilesForm'

const LABEL = 'History start'
// Spec 9.5, word for word.
const LINE =
    'Transactions from this day through the starting date come in. Balances, stock and open amounts at this day are worked out from the reports.'

interface HistoryStartFieldProps {
    control: FilesControl
    onStoreChange: (day: string) => void
    isStacked: boolean
    isVisible: boolean
}

// The first day of the history. The field writes to the form and to the store, as the
// Starting date does, so the plan request sends it.
export function HistoryStartField({
    control,
    onStoreChange,
    isStacked,
    isVisible,
}: HistoryStartFieldProps) {
    const { field } = useController({ control, name: 'historyStart' })
    if (!isVisible) return null
    const onChange = (value: string | null) => {
        const text = value ?? ''
        field.onChange(text)
        onStoreChange(text)
    }
    const value = field.value === '' ? null : field.value
    const rowClass = isStacked ? 'gap-1' : 'flex-row items-center gap-3'
    const fieldStyle = isStacked ? undefined : { width: 200 }
    return (
        <View testID="qbo-history-start-field" className={rowClass}>
            <Text className="text-sm font-medium text-foreground">{LABEL}</Text>
            <View style={fieldStyle}>
                <DateField
                    testID="qbo-history-start"
                    accessibilityLabel={LABEL}
                    value={value}
                    onChange={onChange}
                    onBlur={field.onBlur}
                    withTime={false}
                />
            </View>
            <Text className="min-w-0 shrink text-sm text-muted-foreground">{LINE}</Text>
        </View>
    )
}
