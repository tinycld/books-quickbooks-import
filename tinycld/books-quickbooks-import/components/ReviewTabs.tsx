import {
    type PlanKind,
    StatusError,
    StatusReady,
    StatusSkipped,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import { Pressable, Text, View } from 'react-native'
import { kindName } from '../lib/kinds'

export type RowFilter = 'all' | typeof StatusReady | typeof StatusSkipped | typeof StatusError

function TabCounts({ kind }: { kind: PlanKind }) {
    const errorTone = kind.errors > 0 ? 'text-danger' : 'text-muted-foreground'
    return (
        <Text className="text-xs text-muted-foreground">
            {`${kind.ready} ready · ${kind.skipped} skipped · `}
            <Text className={errorTone}>{`${kind.errors} error`}</Text>
        </Text>
    )
}

interface KindTabProps {
    kind: PlanKind
    isSelected: boolean
    onSelect: (kind: string) => void
}

function KindTab({ kind, isSelected, onSelect }: KindTabProps) {
    const name = kindName(kind.kind)
    const edge = isSelected ? 'border-primary' : 'border-transparent'
    const label = isSelected
        ? 'text-sm font-semibold text-foreground'
        : 'text-sm font-medium text-muted-foreground'
    const spoken = `${name}: ${kind.ready} ready, ${kind.skipped} skipped, ${kind.errors} error`
    const select = () => onSelect(kind.kind)
    return (
        <Pressable
            testID={`qbo-review-tab-${kind.kind}`}
            accessibilityRole="tab"
            accessibilityLabel={spoken}
            aria-selected={isSelected}
            accessibilityState={{ selected: isSelected }}
            onPress={select}
            className={`-mb-px justify-end gap-0.5 border-b-2 px-1 pb-2 ${edge}`}
            style={{ minHeight: 44 }}
        >
            <Text className={label}>{name}</Text>
            <TabCounts kind={kind} />
        </Pressable>
    )
}

interface ReviewTabsProps {
    kinds: PlanKind[]
    selected: string
    onSelect: (kind: string) => void
}

// One tab for each kind with a file, with the kind's counts under its name. The tabs wrap
// to more lines on a narrow screen, so every tab is in view and nothing scrolls sideways.
export function ReviewTabs({ kinds, selected, onSelect }: ReviewTabsProps) {
    const tabs = kinds.map(kind => (
        <KindTab
            key={kind.kind}
            kind={kind}
            isSelected={kind.kind === selected}
            onSelect={onSelect}
        />
    ))
    return (
        <View
            accessibilityRole="tablist"
            className="flex-row flex-wrap gap-x-5 gap-y-1 border-b border-border px-4 pt-2"
        >
            {tabs}
        </View>
    )
}

interface FilterChipProps {
    id: RowFilter
    label: string
    isOn: boolean
    onSelect: (id: RowFilter) => void
}

function FilterChip({ id, label, isOn, onSelect }: FilterChipProps) {
    const box = isOn ? 'border-primary bg-primary' : 'border-border bg-background'
    const text = isOn ? 'text-primary-foreground' : 'text-foreground'
    const select = () => onSelect(id)
    return (
        <Pressable
            testID={`qbo-review-filter-${id}`}
            accessibilityRole="button"
            aria-pressed={isOn}
            accessibilityState={{ checked: isOn }}
            onPress={select}
            className={`items-center justify-center rounded-full border px-4 ${box}`}
            style={{ minHeight: 44 }}
        >
            <Text className={`text-sm ${text}`}>{label}</Text>
        </Pressable>
    )
}

interface FilterChipsProps {
    kind: PlanKind
    filter: RowFilter
    onSelect: (id: RowFilter) => void
}

// All, Ready, Skipped and Error, with the count of each in the selected tab.
export function FilterChips({ kind, filter, onSelect }: FilterChipsProps) {
    const chips: { id: RowFilter; label: string }[] = [
        { id: 'all', label: `All ${kind.rows.length}` },
        { id: StatusReady, label: `Ready ${kind.ready}` },
        { id: StatusSkipped, label: `Skipped ${kind.skipped}` },
        { id: StatusError, label: `Error ${kind.errors}` },
    ]
    const items = chips.map(chip => (
        <FilterChip
            key={chip.id}
            id={chip.id}
            label={chip.label}
            isOn={chip.id === filter}
            onSelect={onSelect}
        />
    ))
    return <View className="flex-row flex-wrap gap-2 px-4 py-3">{items}</View>
}
