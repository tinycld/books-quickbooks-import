import { Switch } from '@tinycld/core/ui/switch'
import { Text, View } from 'react-native'

// What the run changes outside the rows and what it leaves out, one line each. The
// server writes the lines (the plan's `notes`).
export function ReviewNotes({ notes }: { notes: string[] }) {
    if (notes.length === 0) return null
    const lines = notes.map((note, index) => (
        <Text key={`${index}-${note}`} className="text-sm text-warning-soft-foreground">
            {`• ${note}`}
        </Text>
    ))
    return (
        <View testID="qbo-review-notes" className="gap-1 rounded-xl bg-warning-soft p-3">
            <Text className="text-sm font-semibold text-warning-soft-foreground">Notes</Text>
            {lines}
        </View>
    )
}

const INCOME_SWITCH_LABEL = "Bring this fiscal year's income and expenses"

interface IncomeSwitchProps {
    // The plan has income and expense rows (a trial balance with such accounts).
    isVisible: boolean
    isOn: boolean
    onChange: (on: boolean) => void
}

// A change asks for a new plan: the store's flag is in the plan request's key
// (hooks/useImportPlan.ts).
export function IncomeSwitch({ isVisible, isOn, onChange }: IncomeSwitchProps) {
    if (!isVisible) return null
    return (
        <View className="flex-row items-center gap-3" style={{ minHeight: 44 }}>
            <Switch
                testID="qbo-review-income-switch"
                value={isOn}
                onValueChange={onChange}
                accessibilityLabel={INCOME_SWITCH_LABEL}
            />
            <Text className="min-w-0 flex-1 text-sm text-foreground">{INCOME_SWITCH_LABEL}</Text>
        </View>
    )
}
