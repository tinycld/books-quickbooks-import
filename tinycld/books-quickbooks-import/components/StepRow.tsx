import { Text, View } from 'react-native'
import type { ImportStep } from '../stores/import-store'

// The four steps of a run, with the short label a narrow screen shows.
const STEPS: readonly { id: ImportStep; label: string; short: string }[] = [
    { id: 'files', label: 'Files', short: 'Files' },
    { id: 'map', label: 'Map columns', short: 'Map' },
    { id: 'review', label: 'Review', short: 'Review' },
    { id: 'import', label: 'Import', short: 'Import' },
]

function StepBadge({ position, isReached }: { position: number; isReached: boolean }) {
    const tone = isReached ? 'bg-primary' : 'bg-secondary'
    const text = isReached ? 'text-primary-foreground' : 'text-secondary-foreground'
    return (
        <View className={`h-6 w-6 items-center justify-center rounded-full ${tone}`}>
            <Text className={`text-xs font-semibold ${text}`}>{position}</Text>
        </View>
    )
}

// A step before the current one is read as done; the current one carries aria-current.
function spokenLabel(label: string, isDone: boolean, isCurrent: boolean): string {
    if (isDone) return `${label}, done`
    if (isCurrent) return `${label}, current step`
    return label
}

interface StepRowProps {
    step: ImportStep
    // Below 640 the second step shows its short label "Map".
    isStacked: boolean
}

// One horizontal numbered row, as Books' ImportSteps draws it.
export function StepRow({ step, isStacked }: StepRowProps) {
    const current = STEPS.findIndex(entry => entry.id === step) + 1
    const items = STEPS.map((entry, i) => {
        const position = i + 1
        const isCurrent = position === current
        const isDone = position < current
        const labelClass = isCurrent
            ? 'text-sm font-semibold text-foreground'
            : 'text-sm text-muted-foreground'
        const ariaCurrent = isCurrent ? 'step' : undefined
        const text = isStacked ? entry.short : entry.label
        return (
            <View
                key={entry.id}
                className="flex-row items-center gap-2"
                accessibilityLabel={spokenLabel(entry.label, isDone, isCurrent)}
                aria-current={ariaCurrent}
            >
                <StepBadge position={position} isReached={position <= current} />
                <Text className={labelClass}>{text}</Text>
            </View>
        )
    })
    return (
        <View testID="qbo-import-steps" className="flex-row flex-wrap items-center gap-4">
            {items}
        </View>
    )
}
