import type { PlanKind, PlanResponse } from '@tinycld/app-generated/books-quickbooks-import-api'
import { LoadingState } from '@tinycld/core/components/LoadingState'
import { useWindowWidth } from '@tinycld/core/components/workspace/useBreakpoint'
import type { ScopeOwner } from '@tinycld/core/lib/shortcuts'
import { Button, ButtonText } from '@tinycld/core/ui/button'
import { ShortcutButton } from '@tinycld/core/ui/shortcut-button'
import { useState } from 'react'
import { Text, View } from 'react-native'
import { useGapsConfirm } from '../hooks/useGapsConfirm'
import type { ImportPlan } from '../hooks/useImportPlan'
import { useImportRun } from '../hooks/useImportRun'
import { reviewRows } from '../lib/review-rows'
import { useImportStore } from '../stores/import-store'
import { CONTINUE_SHORTCUT } from './FilesStep'
import { FrameFooter, FrameMessage } from './ImportFrame'
import { JournalGaps } from './JournalGaps'
import { ReviewCards } from './ReviewCards'
import { IncomeSwitch, ReviewNotes } from './ReviewNotes'
import { BOX_SIDES, ReviewTable, TableHead } from './ReviewTable'
import { FilterChips, ReviewTabs, type RowFilter } from './ReviewTabs'

const NOTHING_TO_IMPORT = 'Nothing to import: every row exists already or has an error.'

// The table needs 558 px of minimum columns plus the screen's padding; below the
// mobile breakpoint the rows are cards.
const TABLE_MIN_WIDTH = 768

function BackButton() {
    const setStep = useImportStore(s => s.setStep)
    const back = () => setStep('map')
    return (
        <Button testID="qbo-import-back" variant="outline" className="min-h-11" onPress={back}>
            <ButtonText>Back</ButtonText>
        </Button>
    )
}

function EmptyRows() {
    return (
        <Text
            className={`border-t px-4 py-6 text-center text-sm text-muted-foreground ${BOX_SIDES}`}
        >
            No rows with this status.
        </Text>
    )
}

interface ListHeaderProps {
    plan: PlanResponse
    selected: PlanKind
    onSelectKind: (kind: string) => void
    filter: RowFilter
    onFilter: (filter: RowFilter) => void
    isTable: boolean
}

function TableHeadOf({ isTable }: { isTable: boolean }) {
    if (!isTable) return null
    return <TableHead />
}

function ListHeader({ plan, selected, onSelectKind, filter, onFilter, isTable }: ListHeaderProps) {
    const incomeAndExpenses = useImportStore(s => s.incomeAndExpenses)
    const setIncomeAndExpenses = useImportStore(s => s.setIncomeAndExpenses)
    return (
        <View>
            <View className="gap-4 pb-4">
                <ReviewNotes notes={plan.notes} />
                <IncomeSwitch
                    isVisible={plan.has_income_expenses}
                    isOn={incomeAndExpenses}
                    onChange={setIncomeAndExpenses}
                />
            </View>
            <View className={`rounded-t-xl border-t ${BOX_SIDES}`}>
                <ReviewTabs kinds={plan.kinds} selected={selected.kind} onSelect={onSelectKind} />
                <FilterChips kind={selected} filter={filter} onSelect={onFilter} />
            </View>
            <TableHeadOf isTable={isTable} />
        </View>
    )
}

interface ReadyProps {
    plan: PlanResponse
    selectedKind: string
    onSelectKind: (kind: string) => void
    filter: RowFilter
    onFilter: (filter: RowFilter) => void
    scopeOwner: ScopeOwner
}

function ReviewReady({
    plan,
    selectedKind,
    onSelectKind,
    filter,
    onFilter,
    scopeOwner,
}: ReadyProps) {
    const { start } = useImportRun()
    const gaps = plan.journal_gaps ?? []
    const hasGaps = gaps.length > 0
    const { control, isConfirmed, hint: gapsHint, confirmAnd } = useGapsConfirm(gaps)
    const isTable = useWindowWidth() >= TABLE_MIN_WIDTH
    // A new plan can lack the kind of the tab chosen before; the first tab is then shown.
    const selected = plan.kinds.find(kind => kind.kind === selectedKind) ?? plan.kinds[0]
    const rows = selected
        ? reviewRows(selected.rows).filter(item => filter === 'all' || item.row.status === filter)
        : []
    const ready = plan.ready_total
    const hint = ready === 0 ? NOTHING_TO_IMPORT : gapsHint
    const canImport = ready > 0 && isConfirmed
    const onImport = confirmAnd(() => void start())
    const header = selected ? (
        <ListHeader
            plan={plan}
            selected={selected}
            onSelectKind={onSelectKind}
            filter={filter}
            onFilter={onFilter}
            isTable={isTable}
        />
    ) : (
        <ReviewNotes notes={plan.notes} />
    )
    const empty = <EmptyRows />
    const list = isTable ? (
        <ReviewTable rows={rows} header={header} empty={empty} />
    ) : (
        <ReviewCards rows={rows} header={header} empty={empty} />
    )
    return (
        <View className="flex-1 gap-4">
            {list}
            <JournalGaps gaps={gaps} control={control} isVisible={hasGaps} />
            <FrameFooter hint={hint}>
                <BackButton />
                <ShortcutButton
                    testID="qbo-import-run"
                    label={`Import ${ready} records`}
                    shortcut={CONTINUE_SHORTCUT}
                    scopeOwner={scopeOwner}
                    serverAction
                    className="min-h-11"
                    isDisabled={!canImport}
                    onPress={onImport}
                />
            </FrameFooter>
        </View>
    )
}

function ReviewError({ message, retry }: { message: string; retry: () => void }) {
    return (
        <View className="gap-4">
            <View testID="qbo-review-error">
                <FrameMessage text={message} actionLabel="Retry" onAction={retry} />
            </View>
            <FrameFooter>
                <BackButton />
            </FrameFooter>
        </View>
    )
}

interface ReviewStepProps {
    // The screen's one useImportPlan: its reads live through the Import step too.
    plan: ImportPlan
    scopeOwner: ScopeOwner
}

// The Review step: the server's plan of every row, by kind, before anything is stored.
// The tab and the filter live here, so a new plan (the switch, Retry) keeps them.
export function ReviewStep({ plan, scopeOwner }: ReviewStepProps) {
    const [selectedKind, setSelectedKind] = useState('')
    const [filter, setFilter] = useState<RowFilter>('all')
    if (plan.status === 'error') return <ReviewError message={plan.message} retry={plan.retry} />
    if (plan.status === 'loading' || !plan.plan) {
        return (
            <View style={{ height: 240 }}>
                <LoadingState message="Checking the files against Books…" />
            </View>
        )
    }
    return (
        <ReviewReady
            plan={plan.plan}
            selectedKind={selectedKind}
            onSelectKind={setSelectedKind}
            filter={filter}
            onFilter={setFilter}
            scopeOwner={scopeOwner}
        />
    )
}
