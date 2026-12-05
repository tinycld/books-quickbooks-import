import type { ScopeOwner } from '@tinycld/core/lib/shortcuts'
import { useController } from '@tinycld/core/ui/form'
import { DateField } from '@tinycld/core/ui/forms/fields/DateField'
import { ShortcutButton } from '@tinycld/core/ui/shortcut-button'
import { Text, View } from 'react-native'
import { type FilesControl, useFilesForm } from '../hooks/useFilesForm'
import { type KindDef, shownKinds } from '../lib/kinds'
import { type ImportFile, useImportStore } from '../stores/import-store'
import { HistoryChoice } from './HistoryChoice'
import { FrameFooter, useImportLayout } from './ImportFrame'
import { KindBlock } from './KindBlock'
import { RefusedList } from './RefusedList'
import { SourceChoice } from './SourceChoice'
import { UnrecognisedList } from './UnrecognisedList'
import { UploadArea } from './UploadArea'

export const CONTINUE_SHORTCUT = {
    keys: '$mod+Enter',
    scope: 'compose',
    allowInInputs: true,
} as const

interface StartingDateProps {
    control: FilesControl
    onStoreChange: (date: string) => void
    isStacked: boolean
}

// The field writes to the form and to the store, so the trial balance sees it.
function StartingDate({ control, onStoreChange, isStacked }: StartingDateProps) {
    const { field } = useController({ control, name: 'date' })
    const onChange = (value: string | null) => {
        const text = value ?? ''
        field.onChange(text)
        onStoreChange(text)
    }
    const value = field.value === '' ? null : field.value
    const rowClass = isStacked ? 'gap-1' : 'flex-row items-center gap-3'
    const fieldStyle = isStacked ? undefined : { width: 200 }
    return (
        <View className={rowClass}>
            <Text className="text-sm font-medium text-foreground">Starting date</Text>
            <View style={fieldStyle}>
                <DateField
                    testID="qbo-starting-date"
                    accessibilityLabel="Starting date"
                    value={value}
                    onChange={onChange}
                    onBlur={field.onBlur}
                    withTime={false}
                />
            </View>
            <Text className="min-w-0 shrink text-sm text-muted-foreground">
                The last day you kept in QuickBooks.
            </Text>
        </View>
    )
}

function inRows<T>(items: readonly T[], size: number): T[][] {
    const rows: T[][] = []
    for (let i = 0; i < items.length; i += size) rows.push(items.slice(i, i + size))
    return rows
}

function BlockSpacer({ isVisible }: { isVisible: boolean }) {
    if (!isVisible) return null
    // The same border and padding as a block: a flex item's share is what is left
    // after them, so a bare spacer would leave the last block wider than the others.
    return <View className="flex-1 border border-transparent p-3" />
}

function filesOf(files: ImportFile[], kind: KindDef) {
    return files.filter(file => file.kind === kind.id)
}

// The kinds of the source in its fixed order, then the history kinds and the kinds with a
// file that show (lib/kinds.ts shownKinds); 2 columns at 768 and wider.
function KindBlocks({ columns }: { columns: number }) {
    const files = useImportStore(s => s.files)
    const includeHistory = useImportStore(s => s.includeHistory)
    const source = useImportStore(s => s.source)
    const kinds = shownKinds(
        source,
        includeHistory,
        files.map(file => file.kind)
    )
    const rows = inRows(kinds, columns).map(row => {
        const blocks = row.map(kind => (
            <KindBlock key={kind.id} kind={kind} files={filesOf(files, kind)} />
        ))
        return (
            <View key={row[0].id} className="flex-row gap-3">
                {blocks}
                <BlockSpacer isVisible={row.length < columns} />
            </View>
        )
    })
    return <View className="gap-3">{rows}</View>
}

export function FilesStep({ scopeOwner }: { scopeOwner: ScopeOwner }) {
    const { isPhone, isStacked } = useImportLayout()
    const {
        control,
        setDate,
        setIncludeHistory,
        setHistoryStart,
        setSource,
        onContinue,
        canContinue,
        hint,
    } = useFilesForm()
    const columns = isPhone ? 1 : 2
    return (
        <View className="gap-4">
            <SourceChoice control={control} onStoreChange={setSource} />
            <StartingDate control={control} onStoreChange={setDate} isStacked={isStacked} />
            <HistoryChoice
                control={control}
                onStoreChange={setIncludeHistory}
                onHistoryStartChange={setHistoryStart}
                isStacked={isStacked}
            />
            <UploadArea />
            <RefusedList />
            <KindBlocks columns={columns} />
            <UnrecognisedList isStacked={isStacked} />
            <FrameFooter hint={hint}>
                <ShortcutButton
                    testID="qbo-import-continue"
                    label="Continue"
                    shortcut={CONTINUE_SHORTCUT}
                    scopeOwner={scopeOwner}
                    className="min-h-11"
                    isDisabled={!canContinue}
                    onPress={onContinue}
                />
            </FrameFooter>
        </View>
    )
}
