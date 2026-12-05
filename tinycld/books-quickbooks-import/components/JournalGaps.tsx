import type { JournalGap } from '@tinycld/app-generated/books-quickbooks-import-api'
import { Toggle } from '@tinycld/core/ui/form'
import { Text, View } from 'react-native'
import { GAPS_CONFIRM_LABEL, type GapsControl } from '../hooks/useGapsConfirm'

interface JournalGapsProps {
    gaps: readonly JournalGap[]
    control: GapsControl
    isVisible: boolean
}

// Core's Toggle row is as high as its switch (28 px); the wrapper holds the row to a
// 44 px touch height. The footer says the hint, so the Toggle draws no error of its own.
const CONFIRM_WRAPPER = {
    testID: 'qbo-journal-gaps-confirm-row',
    className: 'justify-center gap-1.5',
    style: { minHeight: 44 },
}

// The times with no transaction in the Journal files, one line each, and the switch that
// confirms them. They sit above the Import action, outside the rows, so they stay in view.
export function JournalGaps({ gaps, control, isVisible }: JournalGapsProps) {
    if (!isVisible) return null
    const lines = gaps.map((gap, index) => (
        <Text
            key={`${gap.from}-${gap.to}`}
            testID={`qbo-journal-gap-${index}`}
            className="text-sm text-warning-soft-foreground"
        >
            {gap.text}
        </Text>
    ))
    return (
        <View testID="qbo-journal-gaps" className="gap-2 rounded-xl bg-warning-soft p-3">
            {lines}
            <Toggle
                name="confirmed"
                control={control}
                label={GAPS_CONFIRM_LABEL}
                testID="qbo-journal-gaps-confirm"
                hideError
                wrapperProps={CONFIRM_WRAPPER}
            />
        </View>
    )
}
