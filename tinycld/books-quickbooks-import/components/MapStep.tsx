import type { ScopeOwner } from '@tinycld/core/lib/shortcuts'
import { Button, ButtonText } from '@tinycld/core/ui/button'
import { FormErrorSummary } from '@tinycld/core/ui/form'
import { ShortcutButton } from '@tinycld/core/ui/shortcut-button'
import { Text, View } from 'react-native'
import { useMapForm } from '../hooks/useMapForm'
import { CONTINUE_SHORTCUT } from './FilesStep'
import { FrameFooter, useImportLayout } from './ImportFrame'
import { KindMapCard } from './KindMapCard'

// The columns of each file that has no problem, one card for each kind.
export function MapStep({ scopeOwner }: { scopeOwner: ScopeOwner }) {
    const { isStacked } = useImportLayout()
    const { control, errors, isSubmitted, files, openKinds, toggle, onContinue, onBack } =
        useMapForm()
    const cards = files.map(file => (
        <KindMapCard
            key={file.kind}
            file={file}
            control={control}
            isOpen={openKinds.has(file.kind)}
            onToggle={() => toggle(file.kind)}
            isStacked={isStacked}
        />
    ))
    return (
        <View className="gap-4">
            <Text className="text-sm text-muted-foreground">
                The import matched the columns of each file by their headings. Open a file to change
                a column.
            </Text>
            <View className="gap-3">{cards}</View>
            <FormErrorSummary
                testID="qbo-map-errors"
                errors={errors}
                isEnabled={isSubmitted}
                showFieldNames={false}
            />
            <FrameFooter>
                <Button
                    testID="qbo-import-back"
                    variant="outline"
                    className="min-h-11"
                    onPress={onBack}
                >
                    <ButtonText>Back</ButtonText>
                </Button>
                <ShortcutButton
                    testID="qbo-import-continue"
                    label="Continue"
                    shortcut={CONTINUE_SHORTCUT}
                    scopeOwner={scopeOwner}
                    className="min-h-11"
                    onPress={onContinue}
                />
            </FrameFooter>
        </View>
    )
}
