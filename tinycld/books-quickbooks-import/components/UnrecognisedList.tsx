import { useWritesAvailable } from '@tinycld/core/lib/use-writes-available'
import { PickMenu } from '@tinycld/core/ui/pick-menu'
import { Text, View } from 'react-native'
import { useImportFiles } from '../hooks/useImportFiles'
import { USE_AS_KINDS } from '../lib/kinds'
import { type UnrecognisedFile, useImportStore } from '../stores/import-store'
import { RemoveButton } from './FileParts'

interface RowProps {
    entry: UnrecognisedFile
    isStacked: boolean
}

// "Use as" sends the file to the server again as the kind the user picks.
function UnrecognisedRow({ entry, isStacked }: RowProps) {
    const { assignKind, isAdding } = useImportFiles()
    const writes = useWritesAvailable()
    const takeUnrecognised = useImportStore(s => s.takeUnrecognised)
    const name = entry.picked.name
    const items = USE_AS_KINDS.map(kind => ({
        id: kind.id,
        label: kind.name,
        onSelect: () => void assignKind(name, kind.id),
    }))
    const onRemove = () => takeUnrecognised(name)
    const rowClass = isStacked ? 'gap-2' : 'flex-row items-center gap-3'
    return (
        <View className={rowClass}>
            <View className="min-w-0 flex-1">
                <Text className="text-sm font-medium text-foreground" numberOfLines={1}>
                    {name}
                </Text>
                <Text className="text-xs text-muted-foreground">{entry.inspect.problem}</Text>
            </View>
            <View className="flex-row items-center gap-1">
                <PickMenu
                    label="Use as…"
                    purpose={`Kind of ${name}`}
                    items={items}
                    size="touch"
                    testID="qbo-use-as"
                    isDisabled={isAdding || !writes.available}
                />
                <RemoveButton name={name} onPress={onRemove} />
            </View>
        </View>
    )
}

// The files the server read but could not give a kind, under the kind blocks.
export function UnrecognisedList({ isStacked }: { isStacked: boolean }) {
    const unrecognised = useImportStore(s => s.unrecognised)
    if (unrecognised.length === 0) return null
    const rows = unrecognised.map(entry => (
        <UnrecognisedRow key={entry.picked.name} entry={entry} isStacked={isStacked} />
    ))
    return (
        <View
            testID="qbo-not-recognised"
            className="gap-2 rounded-xl border border-border bg-surface p-3"
        >
            <Text className="text-sm font-semibold text-foreground">Not recognised</Text>
            {rows}
        </View>
    )
}
