import type { KindCount } from '@tinycld/app-generated/books-quickbooks-import-api'
import { useThemeColor } from '@tinycld/core/lib/use-app-theme'
import { Check } from 'lucide-react-native'
import { Text, View } from 'react-native'
import { kindName } from '../lib/kinds'
import type { RunState } from '../stores/import-store'

export function SuccessCheck({ isVisible, size = 16 }: { isVisible: boolean; size?: number }) {
    const color = useThemeColor('success')
    if (!isVisible) return null
    return <Check size={size} color={color} />
}

function ProgressBar({
    done,
    total,
    isVisible,
}: {
    done: number
    total: number
    isVisible: boolean
}) {
    if (!isVisible) return null
    const percent = Math.round((done / total) * 100)
    return (
        <View className="h-1.5 overflow-hidden rounded-full bg-secondary" style={{ width: 96 }}>
            <View className="h-full bg-primary" style={{ width: `${percent}%` }} />
        </View>
    )
}

function countText(done: number, total: number, skipped: number, isDone: boolean): string {
    if (isDone) return `${done} imported, ${skipped} skipped`
    return `${done} of ${total}`
}

function countTone(done: number, isComplete: boolean): string {
    if (isComplete) return 'text-success'
    return done === 0 ? 'text-muted-foreground' : 'text-foreground'
}

function ProgressLine({ total, run }: { total: KindCount; run: RunState }) {
    const done = run.done[total.kind] ?? 0
    const skipped = run.skipped[total.kind] ?? 0
    const isDone = run.status === 'done'
    // A kind with no write (every row skipped) has nothing to complete.
    const isComplete = total.rows > 0 && done === total.rows
    const isPartial = done > 0 && !isComplete
    const name = kindName(total.kind)
    const count = countText(done, total.rows, skipped, isDone)
    return (
        <View
            testID={`qbo-run-${total.kind}`}
            accessibilityLabel={`${name}: ${count}`}
            className="flex-row items-center gap-3"
            style={{ minHeight: 32 }}
        >
            <Text className="min-w-0 flex-1 text-sm text-foreground" numberOfLines={1}>
                {name}
            </Text>
            <ProgressBar
                done={done}
                total={total.rows}
                isVisible={isPartial && run.status === 'running'}
            />
            <Text className={`text-sm ${countTone(done, isComplete)}`}>{count}</Text>
            <View style={{ width: 16 }}>
                <SuccessCheck isVisible={isComplete} />
            </View>
        </View>
    )
}

// A finished run has a line for each kind of the plan, in the plan's order, so a kind
// with no write still shows its skipped rows; then each written kind that is not a kind
// of the plan (the income and expenses entry).
function finishedLines(run: RunState): KindCount[] {
    const rowsOf = (kind: string) => run.totals.find(total => total.kind === kind)?.rows ?? 0
    const planned = run.kinds.map(kind => ({ kind, rows: rowsOf(kind) }))
    const extra = run.totals.filter(total => !run.kinds.includes(total.kind))
    return [...planned, ...extra]
}

// While the run writes: one line for each kind it writes, in the order of the writes.
export function RunProgress({ run }: { run: RunState }) {
    const totals = run.status === 'done' ? finishedLines(run) : run.totals
    const lines = totals.map(total => <ProgressLine key={total.kind} total={total} run={run} />)
    return (
        <View
            testID="qbo-run-progress"
            className="gap-1 rounded-xl border border-border bg-surface p-4"
        >
            {lines}
        </View>
    )
}
