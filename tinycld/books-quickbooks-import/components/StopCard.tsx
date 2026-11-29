import { Text, View } from 'react-native'
import { kindName } from '../lib/kinds'
import type { RunState, RunStopState } from '../stores/import-store'

const FIX_AND_AGAIN = 'Fix the file, then import again: rows that exist are skipped.'

function StopLines({ stop, isLost }: { stop: RunStopState; isLost: boolean }) {
    const kind = kindName(stop.kind)
    if (isLost) {
        return (
            <Text className="text-sm text-foreground">
                {`The connection failed at ${kind} row ${stop.row}. Import again: rows that exist are skipped.`}
            </Text>
        )
    }
    return (
        <>
            <Text className="text-sm text-foreground">
                {`${kind} row ${stop.row} (${stop.name}): ${stop.message}`}
            </Text>
            <Text className="text-xs text-muted-foreground">
                {`${stop.importedBefore} records were imported before this row.`}
            </Text>
            <Text className="text-xs text-muted-foreground">{FIX_AND_AGAIN}</Text>
        </>
    )
}

// Where a stopped run stopped: a refused write names its row and the server's message;
// a lost answer says to import again, because the run cannot tell what was stored.
export function StopCard({ run }: { run: RunState }) {
    if (!run.stop) return null
    return (
        <View
            testID="qbo-run-stopped"
            accessibilityRole="alert"
            className="gap-1 rounded-xl border border-danger bg-surface p-3"
        >
            <Text className="text-sm font-semibold text-danger">The import stopped</Text>
            <StopLines stop={run.stop} isLost={run.status === 'lost'} />
        </View>
    )
}
