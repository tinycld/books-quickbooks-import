import { KindLists } from '@tinycld/app-generated/books-quickbooks-import-api'
import { useThemeColor } from '@tinycld/core/lib/use-app-theme'
import { Check, X } from 'lucide-react-native'
import { Pressable, Text, View } from 'react-native'
import { listsCountsText, rowsText } from '../lib/file-lines'
import type { KindDef } from '../lib/kinds'
import { type ImportFile, useImportStore } from '../stores/import-store'

function KindIcon({ kind }: { kind: KindDef }) {
    const color = useThemeColor('muted-foreground')
    const Icon = kind.icon
    return (
        <View className="h-9 w-9 items-center justify-center rounded-lg bg-secondary">
            <Icon size={18} color={color} />
        </View>
    )
}

export function RemoveButton({
    name,
    testID,
    onPress,
}: {
    name: string
    testID?: string
    onPress: () => void
}) {
    const color = useThemeColor('muted-foreground')
    return (
        <Pressable
            testID={testID}
            accessibilityRole="button"
            accessibilityLabel={`Remove ${name}`}
            onPress={onPress}
            className="items-center justify-center rounded-md"
            style={{ minHeight: 44, minWidth: 44 }}
        >
            <X size={16} color={color} />
        </Pressable>
    )
}

function FileLine({ text, tone, testID }: { text: string | null; tone: string; testID?: string }) {
    if (!text) return null
    return (
        <Text testID={testID} className={`text-xs ${tone}`}>
            {text}
        </Text>
    )
}

function FileName({ file }: { file: ImportFile }) {
    const { inspect } = file
    // A lists file holds four lists: its counts line says their rows, not the name line.
    if (inspect.problem || file.kind === KindLists) {
        return (
            <Text className="text-sm text-foreground" numberOfLines={1}>
                {file.picked.name}
            </Text>
        )
    }
    const rowCount = ` · ${rowsText(inspect.row_count)}`
    return (
        <View className="flex-row">
            <Text className="shrink text-sm text-foreground" numberOfLines={1}>
                {file.picked.name}
            </Text>
            <Text className="shrink-0 text-sm text-success" numberOfLines={1}>
                {rowCount}
            </Text>
        </View>
    )
}

// "No file", the file with its row count, or the file and its problem.
function FileState({ file }: { file?: ImportFile }) {
    if (!file) return <Text className="text-sm text-muted-foreground">No file</Text>
    const { inspect } = file
    const asOf = inspect.as_of && !inspect.problem ? `As of ${inspect.as_of}` : null
    const replaced = file.replaced ? `Replaced ${file.replaced}` : null
    const isListsCounts = file.kind === KindLists && !inspect.problem
    const listsCounts = isListsCounts ? listsCountsText(inspect.lists) : null
    return (
        <View className="gap-0.5">
            <FileName file={file} />
            <FileLine text={listsCounts} tone="text-success" testID="qbo-kind-lists-counts" />
            <FileLine text={inspect.problem} tone="text-danger" />
            <FileLine text={asOf} tone="text-muted-foreground" />
            <FileLine text={replaced} tone="text-muted-foreground" />
        </View>
    )
}

function SuccessCheck({ isVisible }: { isVisible: boolean }) {
    const color = useThemeColor('success')
    if (!isVisible) return null
    return <Check size={16} color={color} />
}

function BlockActions({ kind, file }: { kind: KindDef; file?: ImportFile }) {
    const removeFile = useImportStore(s => s.removeFile)
    if (!file) return null
    const onRemove = () => removeFile(file.key)
    return (
        <View className="flex-row items-center gap-1">
            <SuccessCheck isVisible={!file.inspect.problem} />
            <RemoveButton
                name={file.picked.name}
                testID={`qbo-kind-${kind.id}-remove`}
                onPress={onRemove}
            />
        </View>
    )
}

// One kind of the cutover: its name, the export it comes from, and its file.
export function KindBlock({ kind, file }: { kind: KindDef; file?: ImportFile }) {
    return (
        <View
            testID={`qbo-kind-${kind.id}`}
            className="flex-1 flex-row items-start gap-3 rounded-xl border border-border bg-surface p-3"
        >
            <KindIcon kind={kind} />
            <View className="min-w-0 flex-1 gap-1">
                <View>
                    <Text className="text-sm font-semibold text-foreground">{kind.name}</Text>
                    <Text className="text-xs text-muted-foreground" numberOfLines={2}>
                        {kind.exportName}
                    </Text>
                </View>
                <FileState file={file} />
            </View>
            <BlockActions kind={kind} file={file} />
        </View>
    )
}
