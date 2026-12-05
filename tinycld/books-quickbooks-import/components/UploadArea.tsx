import { AcceptedExtensions } from '@tinycld/app-generated/books-quickbooks-import-api'
import { DropZone } from '@tinycld/core/components/DropZone'
import { useThemeColor } from '@tinycld/core/lib/use-app-theme'
import { useWritesAvailable } from '@tinycld/core/lib/use-writes-available'
import { ButtonText, ServerActionButton } from '@tinycld/core/ui/button'
import { Upload } from 'lucide-react-native'
import { Platform, Text, View } from 'react-native'
import { useImportFiles } from '../hooks/useImportFiles'

const IS_WEB = Platform.OS === 'web'

// The file types are the server's accept list, so the line cannot name a type it refuses.
const FILE_TYPES = `CSV, Excel or IIF (${AcceptedExtensions.split(',').join(', ')}). Add them all at once: the import tells them apart.`

// A drop is web only; native has Choose files.
const PROMPT = IS_WEB
    ? 'Drop your QuickBooks exports here, or choose them'
    : 'Choose your QuickBooks exports'

function Reading({ name }: { name: string | null }) {
    if (!name) return null
    return (
        <Text className="text-center text-sm text-foreground" accessibilityLiveRegion="polite">
            {`Reading ${name}…`}
        </Text>
    )
}

// The drop target and Choose files. While the server reads a file, both wait.
export function UploadArea() {
    const muted = useThemeColor('muted-foreground')
    const { choose, drop, isAdding, reading } = useImportFiles()
    // Each file goes to the server to be read, so a drop waits for it as Choose files does.
    const writes = useWritesAvailable()
    const canDrop = IS_WEB && !isAdding && writes.available
    return (
        <DropZone
            testID="qbo-import-drop"
            isEnabled={canDrop}
            label="Drop the files to add them"
            onDrop={drop}
        >
            <View className="items-center gap-2 rounded-xl border border-dashed border-border p-5">
                <Upload size={24} color={muted} />
                <Text className="text-center text-base font-medium text-foreground">{PROMPT}</Text>
                <Text className="text-center text-sm text-muted-foreground">{FILE_TYPES}</Text>
                <Reading name={reading} />
                <ServerActionButton
                    testID="qbo-import-choose"
                    className="min-h-11"
                    variant="outline"
                    isDisabled={isAdding}
                    onPress={choose}
                >
                    <ButtonText>Choose files</ButtonText>
                </ServerActionButton>
            </View>
        </DropZone>
    )
}
