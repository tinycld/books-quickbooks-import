import { SourceDesktop, SourceOnline } from '@tinycld/app-generated/books-quickbooks-import-api'
import { ButtonGroup } from '@tinycld/core/ui/form'
import type { FilesControl } from '../hooks/useFilesForm'
import { isSourceId, type SourceId } from '../lib/kinds'

const SOURCE_OPTIONS = [
    { label: 'QuickBooks Online', value: SourceOnline },
    { label: 'QuickBooks Desktop', value: SourceDesktop },
]

interface SourceChoiceProps {
    control: FilesControl
    onStoreChange: (source: SourceId) => void
}

// The QuickBooks product the files come from. The choice writes to the form and to the
// store, so the blocks and their exports follow it at once.
export function SourceChoice({ control, onStoreChange }: SourceChoiceProps) {
    const onValueChange = (value: string) => {
        if (isSourceId(value)) onStoreChange(value)
    }
    return (
        <ButtonGroup
            name="source"
            control={control}
            label="Source"
            horizontal
            size="lg"
            options={SOURCE_OPTIONS}
            onValueChange={onValueChange}
            wrapperProps={{ testID: 'qbo-source-choice' }}
        />
    )
}
