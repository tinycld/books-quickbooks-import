import {
    KindHistory,
    KindLists,
    SourceDesktop,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import { useThemeColor } from '@tinycld/core/lib/use-app-theme'
import { Text, View } from 'react-native'
import { listsCountsText, rowsText } from '../lib/file-lines'
import type { KindDef } from '../lib/kinds'
import { type ImportFile, useImportStore } from '../stores/import-store'
import { DesktopJournalNote } from './DesktopJournalNote'
import { FileLine, RemoveButton, SuccessCheck } from './FileParts'
import { JournalFileList } from './JournalFileList'

function KindIcon({ kind }: { kind: KindDef }) {
    const color = useThemeColor('muted-foreground')
    const Icon = kind.icon
    return (
        <View className="h-9 w-9 items-center justify-center rounded-lg bg-secondary">
            <Icon size={18} color={color} />
        </View>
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

// The one place that tells the History kind from the others: History lists each Journal
// file with its own Remove; every other kind has one file and one Remove at the block's end.
function BlockFiles({ kind, files }: { kind: KindDef; files: ImportFile[] }) {
    if (kind.id === KindHistory) {
        return (
            <View className="min-w-0 flex-1 gap-1">
                <KindHeader kind={kind} />
                <JournalFileList files={files} />
            </View>
        )
    }
    return (
        <>
            <View className="min-w-0 flex-1 gap-1">
                <KindHeader kind={kind} />
                <FileState file={files[0]} />
            </View>
            <BlockActions kind={kind} file={files[0]} />
        </>
    )
}

function KindHeader({ kind }: { kind: KindDef }) {
    const source = useImportStore(s => s.source)
    const showsJournalNote = kind.id === KindHistory && source === SourceDesktop
    return (
        <View>
            <Text className="text-sm font-semibold text-foreground">{kind.name}</Text>
            <Text className="text-xs text-muted-foreground" numberOfLines={2}>
                {kind.exportName}
            </Text>
            <DesktopJournalNote isVisible={showsJournalNote} />
        </View>
    )
}

// One kind of the cutover: its name, the export it comes from, and its files.
export function KindBlock({ kind, files }: { kind: KindDef; files: ImportFile[] }) {
    return (
        <View
            testID={`qbo-kind-${kind.id}`}
            className="flex-1 flex-row items-start gap-3 rounded-xl border border-border bg-surface p-3"
        >
            <KindIcon kind={kind} />
            <BlockFiles kind={kind} files={files} />
        </View>
    )
}
