import { LoadingState } from '@tinycld/core/components/LoadingState'
import { type ScopeOwner, useShortcutScope } from '@tinycld/core/lib/shortcuts'
import { View } from 'react-native'
import { FilesStep } from '../components/FilesStep'
import { FrameMessage, ImportFrame } from '../components/ImportFrame'
import { MapStep } from '../components/MapStep'
import { type ImportAccessStatus, useImportAccess } from '../hooks/useImportAccess'
import { type ImportStep, useImportStore } from '../stores/import-store'

function StepBody({ step, scopeOwner }: { step: ImportStep; scopeOwner: ScopeOwner }) {
    if (step === 'files') return <FilesStep scopeOwner={scopeOwner} />
    if (step === 'map') return <MapStep scopeOwner={scopeOwner} />
    // The Review and Import bodies come with checkpoint 5; the frame shows the step row.
    return null
}

interface BodyProps {
    status: ImportAccessStatus
    retry: () => void
    step: ImportStep
    scopeOwner: ScopeOwner
}

function Body({ status, retry, step, scopeOwner }: BodyProps) {
    switch (status) {
        case 'loading':
            return (
                <View style={{ height: 240 }}>
                    <LoadingState />
                </View>
            )
        case 'error':
            return (
                <FrameMessage
                    text="Books access could not be loaded."
                    actionLabel="Retry"
                    onAction={retry}
                />
            )
        case 'no-books':
            return <FrameMessage text="Install Books to import from QuickBooks." />
        case 'no-access':
            return <FrameMessage text="Only a Books admin can import from QuickBooks." />
        case 'admin':
            return <StepBody step={step} scopeOwner={scopeOwner} />
    }
}

// The import from QuickBooks Online: a Books admin's run of Files, Map columns, Review
// and Import.
export default function QuickBooksImportScreen() {
    const scopeOwner = useShortcutScope('compose')
    const { status, retry } = useImportAccess()
    const step = useImportStore(s => s.step)
    const frameStep = status === 'admin' ? step : null
    return (
        <ImportFrame step={frameStep}>
            <Body status={status} retry={retry} step={step} scopeOwner={scopeOwner} />
        </ImportFrame>
    )
}
