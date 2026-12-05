import { HelpIcon } from '@tinycld/core/components/help/HelpIcon'
import { Text, View } from 'react-native'

const HELP_TOPIC = 'books-quickbooks-import:desktop-journal-files'

// Spec 9.8: Desktop cuts a long export with no warning, so the block says so up front.
export function DesktopJournalNote({ isVisible }: { isVisible: boolean }) {
    if (!isVisible) return null
    return (
        <View testID="qbo-desktop-journal-note" className="flex-row items-center gap-1">
            <Text className="min-w-0 shrink text-xs text-muted-foreground">
                QuickBooks Desktop cuts a report export at 32,768 rows and gives no warning. For a
                long Journal, export one file for each year and add all the files.
            </Text>
            <View testID="qbo-desktop-journal-help">
                <HelpIcon topic={HELP_TOPIC} />
            </View>
        </View>
    )
}
