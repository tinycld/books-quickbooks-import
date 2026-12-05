import { HelpIcon } from '@tinycld/core/components/help/HelpIcon'
import { useBreakpoint, useWindowWidth } from '@tinycld/core/components/workspace/useBreakpoint'
import { Button, ButtonText } from '@tinycld/core/ui/button'
import type { ReactNode } from 'react'
import { ScrollView, Text, View } from 'react-native'
import type { ImportStep } from '../stores/import-store'
import { StepRow } from './StepRow'

export interface ImportLayout {
    // Below 768: the kind blocks are one column.
    isPhone: boolean
    // Below 640: a mapping row puts the field name above its picker.
    isStacked: boolean
}

export function useImportLayout(): ImportLayout {
    const isPhone = useBreakpoint() === 'mobile'
    const isStacked = useWindowWidth() < 640
    return { isPhone, isStacked }
}

interface ImportFrameProps {
    // The step row shows only to a Books admin, who has a step.
    step: ImportStep | null
    // False when the body is its own vertical list (the Review step's FlatList): a list
    // inside a scroll view of the same direction cannot window its rows.
    isScrolling: boolean
    children: ReactNode
}

function Steps({ step, isStacked }: { step: ImportStep | null; isStacked: boolean }) {
    if (!step) return null
    return <StepRow step={step} isStacked={isStacked} />
}

function FrameColumn({ step, children }: { step: ImportStep | null; children: ReactNode }) {
    const { isStacked } = useImportLayout()
    return (
        <>
            <View className="gap-1">
                <View className="flex-row items-center gap-2">
                    <Text className="text-2xl font-semibold text-foreground">
                        Import from QuickBooks
                    </Text>
                    <HelpIcon topic="books-quickbooks-import:import-from-quickbooks" />
                </View>
                <Text className="text-sm text-muted-foreground">
                    Move your lists, inventory and opening balances from QuickBooks Online or
                    QuickBooks Desktop into Books.
                </Text>
            </View>
            <Steps step={step} isStacked={isStacked} />
            {children}
        </>
    )
}

// The column of the import screen: title, step row and the body of the step.
export function ImportFrame({ step, isScrolling, children }: ImportFrameProps) {
    if (!isScrolling) {
        return (
            <View testID="qbo-import-screen" className="flex-1 items-center bg-background">
                <View
                    testID="qbo-import-column"
                    className="w-full flex-1 gap-4 p-5"
                    style={{ maxWidth: 960 }}
                >
                    <FrameColumn step={step}>{children}</FrameColumn>
                </View>
            </View>
        )
    }
    return (
        <ScrollView
            testID="qbo-import-screen"
            className="flex-1 bg-background"
            contentContainerClassName="items-center"
        >
            <View testID="qbo-import-column" className="w-full gap-4 p-5" style={{ maxWidth: 960 }}>
                <FrameColumn step={step}>{children}</FrameColumn>
            </View>
        </ScrollView>
    )
}

interface FrameMessageProps {
    text: string
    actionLabel?: string
    onAction?: () => void
}

function MessageAction({ label, onPress }: { label?: string; onPress?: () => void }) {
    if (!label || !onPress) return null
    return (
        <Button variant="outline" className="min-h-11" onPress={onPress}>
            <ButtonText>{label}</ButtonText>
        </Button>
    )
}

// A state of the screen that is one sentence, with an action when there is one.
export function FrameMessage({ text, actionLabel, onAction }: FrameMessageProps) {
    return (
        <View accessibilityRole="alert" className="items-center gap-3 p-8">
            <Text className="text-center text-base text-foreground">{text}</Text>
            <MessageAction label={actionLabel} onPress={onAction} />
        </View>
    )
}

export function FrameFooter({ hint, children }: { hint?: string; children: ReactNode }) {
    return (
        <View className="flex-row flex-wrap items-center justify-end gap-3">
            <FooterHint text={hint} />
            {children}
        </View>
    )
}

function FooterHint({ text }: { text?: string }) {
    if (!text) return null
    return <Text className="min-w-0 flex-1 text-sm text-muted-foreground">{text}</Text>
}
