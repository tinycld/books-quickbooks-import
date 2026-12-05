import { useOrgHref } from '@tinycld/core/lib/org-routes'
import { Button, ButtonText } from '@tinycld/core/ui/button'
import { useRouter } from 'expo-router'
import { Text, View } from 'react-native'
import { useImportRun } from '../hooks/useImportRun'
import { type RunState, useImportStore } from '../stores/import-store'
import { FrameFooter } from './ImportFrame'
import { RunProgress, SuccessCheck } from './RunProgress'
import { StopCard } from './StopCard'

function RunTitle({ run }: { run: RunState }) {
    if (run.status === 'running') {
        return <Text className="text-base font-semibold text-foreground">Importing…</Text>
    }
    if (run.status !== 'done') return null
    return (
        <View className="flex-row items-center gap-2">
            <SuccessCheck isVisible size={18} />
            <Text className="text-base font-semibold text-foreground">The import is finished</Text>
        </View>
    )
}

function OpenBooksLink() {
    const router = useRouter()
    const orgHref = useOrgHref()
    const open = () => router.navigate(orgHref('/books'))
    return (
        <Button
            testID="qbo-open-books"
            variant="link"
            className="min-h-11"
            accessibilityRole="link"
            onPress={open}
        >
            <ButtonText>Open Books</ButtonText>
        </Button>
    )
}

// While the run writes there is no action: the screen offers no Back. A stopped or lost
// run goes back to a new plan of the same files; a finished one offers Books and a new
// import.
function RunActions({ run }: { run: RunState }) {
    const { backToReview, importMore } = useImportRun()
    if (run.status === 'running') return null
    if (run.status === 'done') {
        return (
            <FrameFooter>
                <OpenBooksLink />
                <Button testID="qbo-import-more" className="min-h-11" onPress={importMore}>
                    <ButtonText>Import more files</ButtonText>
                </Button>
            </FrameFooter>
        )
    }
    return (
        <FrameFooter>
            <Button testID="qbo-import-back-review" className="min-h-11" onPress={backToReview}>
                <ButtonText>Back to review</ButtonText>
            </Button>
        </FrameFooter>
    )
}

// The Import step: the progress of the run, then its result.
export function ImportStep() {
    const run = useImportStore(s => s.run)
    if (!run) return null
    return (
        <View className="gap-4">
            <RunTitle run={run} />
            <RunProgress run={run} />
            <StopCard run={run} />
            <RunActions run={run} />
        </View>
    )
}
