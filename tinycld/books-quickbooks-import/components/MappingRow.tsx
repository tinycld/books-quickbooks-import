import type { FieldDef } from '@tinycld/app-generated/books-quickbooks-import-api'
import { useThemeColor } from '@tinycld/core/lib/use-app-theme'
import { useController } from '@tinycld/core/ui/form'
import { PickMenu } from '@tinycld/core/ui/pick-menu'
import { Check } from 'lucide-react-native'
import { Text, View } from 'react-native'
import type { MapControl } from '../hooks/useMapForm'
import type { KindId } from '../lib/kinds'

const NOT_MAPPED = 'Not mapped'

// A blank heading is named by its position, 1-based.
export function headingLabel(headings: string[], column: number): string {
    if (column < 0) return NOT_MAPPED
    const heading = headings[column] ?? ''
    if (heading !== '') return heading
    return `Column ${column + 1}`
}

function RequiredTag({ isVisible, isMissing }: { isVisible: boolean; isMissing: boolean }) {
    if (!isVisible) return null
    const tone = isMissing ? 'text-danger' : 'text-muted-foreground'
    return <Text className={`text-xs ${tone}`}>Required</Text>
}

// The check says the field has a column; without one the slot says "Not mapped".
function CheckSlot({ isMapped }: { isMapped: boolean }) {
    const color = useThemeColor('success')
    if (!isMapped) return <Text className="text-xs text-muted-foreground">{NOT_MAPPED}</Text>
    return (
        <View className="items-center" style={{ width: 24 }} accessibilityLabel="Mapped">
            <Check size={16} color={color} />
        </View>
    )
}

interface MappingRowProps {
    kind: KindId
    field: FieldDef
    headings: string[]
    control: MapControl
    // Below 640 the field name sits above its picker.
    isStacked: boolean
}

export function MappingRow({ kind, field, headings, control, isStacked }: MappingRowProps) {
    const { field: input } = useController({ control, name: `${kind}.mapping.${field.id}` })
    const selected = typeof input.value === 'number' ? input.value : -1
    const isMapped = selected >= 0
    const none = {
        id: 'none',
        label: NOT_MAPPED,
        isSelected: !isMapped,
        onSelect: () => input.onChange(-1),
    }
    // Headings can repeat, so the column position is the identity of an item.
    const columns = headings.map((_, index) => ({
        id: String(index),
        label: headingLabel(headings, index),
        isSelected: index === selected,
        onSelect: () => input.onChange(index),
    }))
    const items = [none, ...columns]
    const rowClass = isStacked ? 'gap-1 py-2' : 'flex-row items-center gap-3 py-1.5'
    const nameClass = isStacked
        ? 'flex-row items-center gap-2'
        : 'flex-1 flex-row items-center gap-2'
    const nameStyle = isStacked ? undefined : { minWidth: 140 }
    const pickStyle = isStacked ? { flex: 1, minWidth: 0 } : { minWidth: 180 }
    return (
        <View testID={`qbo-map-${kind}-${field.id}`} className={rowClass}>
            <View className={nameClass} style={nameStyle}>
                <Text className="text-sm font-medium text-foreground">{field.label}</Text>
                <RequiredTag isVisible={field.required} isMissing={!isMapped} />
            </View>
            <View className="flex-row items-center gap-3">
                <View style={pickStyle}>
                    <PickMenu
                        label={headingLabel(headings, selected)}
                        purpose={`Column for ${field.label}`}
                        items={items}
                        size="touch"
                        testID={`qbo-map-${kind}-${field.id}-pick`}
                    />
                </View>
                <CheckSlot isMapped={isMapped} />
            </View>
        </View>
    )
}
