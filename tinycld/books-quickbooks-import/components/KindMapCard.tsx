import { useThemeColor } from '@tinycld/core/lib/use-app-theme'
import { useController, useWatch } from '@tinycld/core/ui/form'
import { PickMenu } from '@tinycld/core/ui/pick-menu'
import { Check, ChevronDown, ChevronRight } from 'lucide-react-native'
import { Pressable, Text, View } from 'react-native'
import { DATE_FORMATS, type MapControl, missingRequired } from '../hooks/useMapForm'
import { ALL_KINDS, kindName } from '../lib/kinds'
import type { ImportFile } from '../stores/import-store'
import { MappingRow } from './MappingRow'

interface CardProps {
    file: ImportFile
    control: MapControl
    isOpen: boolean
    onToggle: () => void
    isStacked: boolean
}

function KindIcon({ file }: { file: ImportFile }) {
    const color = useThemeColor('muted-foreground')
    const Icon = ALL_KINDS.find(kind => kind.id === file.kind)?.icon
    if (!Icon) return null
    return (
        <View className="h-9 w-9 items-center justify-center rounded-lg bg-secondary">
            <Icon size={18} color={color} />
        </View>
    )
}

function MapSummary({ missing }: { missing: number }) {
    const color = useThemeColor('success')
    if (missing === 0) {
        return (
            <View className="flex-row items-center gap-1.5">
                <Text className="text-sm text-muted-foreground">All columns matched</Text>
                <Check size={16} color={color} />
            </View>
        )
    }
    const text = missing === 1 ? '1 field needs a column' : `${missing} fields need a column`
    return <Text className="text-sm text-danger">{text}</Text>
}

// The day order of the file's dates, for a kind with a date column.
function DateFormatRow({ file, control, isStacked }: Omit<CardProps, 'isOpen' | 'onToggle'>) {
    const { field } = useController({ control, name: `${file.kind}.dateFormat` })
    const value = typeof field.value === 'string' ? field.value : ''
    const items = DATE_FORMATS.map(format => ({
        id: format,
        label: format,
        isSelected: format === value,
        onSelect: () => field.onChange(format),
    }))
    const rowClass = isStacked
        ? 'border-t border-border gap-1 py-2'
        : 'border-t border-border flex-row items-center gap-3 py-1.5'
    const nameClass = isStacked ? '' : 'flex-1'
    const nameStyle = isStacked ? undefined : { minWidth: 140 }
    const pickStyle = isStacked ? { flex: 1, minWidth: 0 } : { minWidth: 180 }
    return (
        <View className={rowClass}>
            <View className={nameClass} style={nameStyle}>
                <Text className="text-sm font-medium text-foreground">Date format</Text>
            </View>
            <View className="flex-row items-center gap-3">
                <View style={pickStyle}>
                    <PickMenu
                        label={value}
                        purpose="Date format"
                        items={items}
                        size="touch"
                        testID={`qbo-map-${file.kind}-date-format`}
                    />
                </View>
                <View style={{ width: 24 }} />
            </View>
        </View>
    )
}

function DateFormat(props: Omit<CardProps, 'isOpen' | 'onToggle'>) {
    const hasDate = props.file.inspect.fields.some(field => field.is_date)
    if (!hasDate) return null
    return <DateFormatRow {...props} />
}

function MapBody({ file, control, isOpen, isStacked }: Omit<CardProps, 'onToggle'>) {
    if (!isOpen) return null
    const rows = file.inspect.fields.map(field => (
        <MappingRow
            key={field.id}
            kind={file.kind}
            field={field}
            headings={file.inspect.headings}
            control={control}
            isStacked={isStacked}
        />
    ))
    return (
        <View className="border-t border-border px-4 py-2">
            {rows}
            <DateFormat file={file} control={control} isStacked={isStacked} />
        </View>
    )
}

// One kind's mapping: folded to a summary line, or open to a row for each field.
export function KindMapCard({ file, control, isOpen, onToggle, isStacked }: CardProps) {
    const muted = useThemeColor('muted-foreground')
    const mapping = useWatch({ control, name: `${file.kind}.mapping` })
    const missing = missingRequired(file, mapping ?? {})
    const Chevron = isOpen ? ChevronDown : ChevronRight
    const name = kindName(file.kind)
    const headClass = isStacked
        ? 'min-w-0 flex-1 gap-1'
        : 'min-w-0 flex-1 flex-row items-center gap-3'
    return (
        <View
            testID={`qbo-map-${file.kind}`}
            className="rounded-xl border border-border bg-surface"
        >
            <Pressable
                accessibilityRole="button"
                aria-expanded={isOpen}
                onPress={onToggle}
                className="flex-row items-center gap-3 px-4 py-3"
                style={{ minHeight: 44 }}
            >
                <KindIcon file={file} />
                <View className={headClass}>
                    <View className="min-w-0 flex-1">
                        <Text className="text-sm font-semibold text-foreground">{name}</Text>
                        <Text className="text-xs text-muted-foreground" numberOfLines={1}>
                            {file.picked.name}
                        </Text>
                    </View>
                    <MapSummary missing={missing} />
                </View>
                <Chevron size={16} color={muted} />
            </Pressable>
            <MapBody file={file} control={control} isOpen={isOpen} isStacked={isStacked} />
        </View>
    )
}
