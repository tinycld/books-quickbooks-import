import { Text, View } from 'react-native'
import { rowsText } from '../lib/file-lines'
import { journalRangeText, sortJournalFiles } from '../lib/journal-files'
import { type ImportFile, useImportStore } from '../stores/import-store'
import { FileLine, RemoveButton, SuccessCheck } from './FileParts'

function JournalFileRow({ file, index }: { file: ImportFile; index: number }) {
    const removeFile = useImportStore(s => s.removeFile)
    const { inspect } = file
    const line = `${journalRangeText(inspect.first_date, inspect.last_date)} · ${rowsText(inspect.row_count)}`
    const testID = `qbo-history-file-${index}`
    const onRemove = () => removeFile(file.key)
    return (
        <View testID={testID} className="flex-row items-center gap-1">
            <View className="min-w-0 flex-1 gap-0.5">
                <Text className="text-sm text-foreground" numberOfLines={1}>
                    {file.picked.name}
                </Text>
                <FileLine text={line} tone="text-muted-foreground" />
                <FileLine text={inspect.problem} tone="text-danger" />
            </View>
            <SuccessCheck isVisible={!inspect.problem} />
            <RemoveButton name={file.picked.name} testID={`${testID}-remove`} onPress={onRemove} />
        </View>
    )
}

// Each Journal file in the order of its dates; the store keeps the order of adding.
export function JournalFileList({ files }: { files: ImportFile[] }) {
    if (files.length === 0) return <Text className="text-sm text-muted-foreground">No file</Text>
    const rows = sortJournalFiles(files).map((file, index) => (
        <JournalFileRow key={file.key} file={file} index={index} />
    ))
    return <View className="gap-2">{rows}</View>
}
