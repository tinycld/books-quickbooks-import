import { HelpIcon } from '@tinycld/core/components/help/HelpIcon'
import { useController } from '@tinycld/core/ui/form'
import { Switch } from '@tinycld/core/ui/switch'
import { Text, View } from 'react-native'
import type { FilesControl } from '../hooks/useFilesForm'
import {
    HISTORY_CLOSING,
    HISTORY_OFF,
    HISTORY_ON,
    type HistoryColumn,
} from '../lib/history-compare'
import { HistoryStartField } from './HistoryStartField'

const LABEL = 'Include history'
// The full text of the comparison (help/include-history.md).
const HELP_TOPIC = 'books-quickbooks-import:include-history'

interface CompareColumnProps {
    column: HistoryColumn
    testID: string
    isStacked: boolean
}

function CompareColumn({ column, testID, isStacked }: CompareColumnProps) {
    // Side by side the two columns share the width; stacked, each is as tall as its text.
    const columnClass = isStacked ? 'gap-1' : 'min-w-0 flex-1 gap-1'
    const points = column.points.map(point => (
        <Text key={point} className="text-sm text-muted-foreground">
            {`• ${point}`}
        </Text>
    ))
    return (
        <View testID={testID} className={columnClass}>
            <Text className="text-sm font-semibold text-foreground">{column.title}</Text>
            {points}
        </View>
    )
}

// Both columns show at all times, so the user can compare before the choice is made.
function HistoryCompare({ isStacked }: { isStacked: boolean }) {
    const columnsClass = isStacked ? 'gap-3' : 'flex-row gap-4'
    return (
        <View testID="qbo-history-compare" className="gap-3">
            <View className={columnsClass}>
                <CompareColumn
                    column={HISTORY_OFF}
                    testID="qbo-history-off"
                    isStacked={isStacked}
                />
                <CompareColumn column={HISTORY_ON} testID="qbo-history-on" isStacked={isStacked} />
            </View>
            <Text className="text-sm text-foreground">{HISTORY_CLOSING}</Text>
        </View>
    )
}

interface HistoryChoiceProps {
    control: FilesControl
    onStoreChange: (on: boolean) => void
    onHistoryStartChange: (day: string) => void
    isStacked: boolean
}

// The "Include history" switch, the History start under it while it is on (spec 9.5), and
// the comparison of its two choices. The switch writes to the form and to the store, so
// the blocks of the history kinds follow it at once.
export function HistoryChoice({
    control,
    onStoreChange,
    onHistoryStartChange,
    isStacked,
}: HistoryChoiceProps) {
    const { field } = useController({ control, name: 'includeHistory' })
    const onChange = (on: boolean) => {
        field.onChange(on)
        onStoreChange(on)
    }
    return (
        <View className="gap-3 rounded-xl border border-border bg-surface p-3">
            <View className="flex-row items-center gap-3" style={{ minHeight: 44 }}>
                <Switch
                    testID="qbo-include-history"
                    value={field.value}
                    onValueChange={onChange}
                    accessibilityLabel={LABEL}
                />
                <Text className="min-w-0 flex-1 text-sm font-medium text-foreground">{LABEL}</Text>
                <View testID="qbo-history-help">
                    <HelpIcon topic={HELP_TOPIC} />
                </View>
            </View>
            <HistoryStartField
                control={control}
                onStoreChange={onHistoryStartChange}
                isStacked={isStacked}
                isVisible={field.value}
            />
            <HistoryCompare isStacked={isStacked} />
        </View>
    )
}
