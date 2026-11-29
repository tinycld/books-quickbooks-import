import { LoadingState } from '@tinycld/core/components/LoadingState'
import { type ScopeOwner, useShortcutScope } from '@tinycld/core/lib/shortcuts'
import { View } from 'react-native'
import { FilesStep } from '../components/FilesStep'
import { FrameMessage, ImportFrame } from '../components/ImportFrame'
import { ImportStep as ImportStepBody } from '../components/ImportStep'
import { MapStep } from '../components/MapStep'
import { ReviewStep } from '../components/ReviewStep'
import { type ImportAccessStatus, useImportAccess } from '../hooks/useImportAccess'
import { type ImportPlan, useImportPlan } from '../hooks/useImportPlan'
import { type ImportStep, useImportStore } from '../stores/import-store'

interface StepBodyProps {
    step: ImportStep
    plan: ImportPlan
    scopeOwner: ScopeOwner
}

function StepBody({ step, plan, scopeOwner }: StepBodyProps) {
    switch (step) {
        case 'files':
            return <FilesStep scopeOwner={scopeOwner} />
        case 'map':
            return <MapStep scopeOwner={scopeOwner} />
        case 'review':
            return <ReviewStep plan={plan} scopeOwner={scopeOwner} />
        case 'import':
            return <ImportStepBody />
    }
}

interface BodyProps {
    status: ImportAccessStatus
    retry: () => void
    step: ImportStep
    plan: ImportPlan
    scopeOwner: ScopeOwner
}

function Body({ status, retry, step, plan, scopeOwner }: BodyProps) {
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
            return <StepBody step={step} plan={plan} scopeOwner={scopeOwner} />
    }
}

// The import from QuickBooks Online: a Books admin's run of Files, Map columns, Review
// and Import.
export default function QuickBooksImportScreen() {
    const scopeOwner = useShortcutScope('compose')
    const { status, retry } = useImportAccess()
    const step = useImportStore(s => s.step)
    // Called once here: its Books reads hold the posted entries through the Import step.
    const plan = useImportPlan()
    const frameStep = status === 'admin' ? step : null
    // The Review step's rows are a FlatList, which scrolls by itself.
    const isScrolling = frameStep !== 'review'
    return (
        <ImportFrame step={frameStep} isScrolling={isScrolling}>
            <Body status={status} retry={retry} step={step} plan={plan} scopeOwner={scopeOwner} />
        </ImportFrame>
    )
}
