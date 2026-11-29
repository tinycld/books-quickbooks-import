import { Text, View } from 'react-native'
import { useImportStore } from '../stores/import-store'

// The files that were not added, each with the reason; the other files stay.
export function RefusedList() {
    const refused = useImportStore(s => s.refused)
    if (refused.length === 0) return null
    const rows = refused.map(entry => (
        <Text key={entry.name} className="text-sm text-danger-soft-foreground">
            {`${entry.name}: ${entry.reason}`}
        </Text>
    ))
    return (
        <View
            testID="qbo-not-added"
            accessibilityRole="alert"
            className="gap-1 rounded-lg border border-danger-soft-foreground bg-danger-soft p-3"
        >
            <Text className="text-sm font-semibold text-danger-soft-foreground">Not added</Text>
            {rows}
        </View>
    )
}
