import { useThemeColor } from '@tinycld/core/lib/use-app-theme'
import { Check, X } from 'lucide-react-native'
import { Pressable, Text } from 'react-native'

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

export function FileLine({
    text,
    tone,
    testID,
}: {
    text: string | null
    tone: string
    testID?: string
}) {
    if (!text) return null
    return (
        <Text testID={testID} className={`text-xs ${tone}`}>
            {text}
        </Text>
    )
}

export function SuccessCheck({ isVisible }: { isVisible: boolean }) {
    const color = useThemeColor('success')
    if (!isVisible) return null
    return <Check size={16} color={color} />
}
