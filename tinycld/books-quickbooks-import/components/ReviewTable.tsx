import {
    type PlanRow,
    StatusError,
    StatusReady,
    StatusSkipped,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import type { ReactElement } from 'react'
import { FlatList, type ListRenderItem, Text, View } from 'react-native'
import { type ReviewRow, reviewRowKey } from '../lib/review-rows'

// Keyed by the status text of a plan row.
const STATUS_WORD: Record<string, string> = {
    [StatusReady]: 'Ready',
    [StatusSkipped]: 'Skipped',
    [StatusError]: 'Error',
}

const STATUS_BORDER: Record<string, string> = {
    [StatusReady]: 'border-success',
    [StatusSkipped]: 'border-border',
    [StatusError]: 'border-danger',
}

export const STATUS_TEXT: Record<string, string> = {
    [StatusReady]: 'text-success',
    [StatusSkipped]: 'text-muted-foreground',
    [StatusError]: 'text-danger',
}

export function StatusBadge({ status }: { status: string }) {
    return (
        <View
            className={`shrink-0 self-start rounded-full border px-2 py-0.5 ${STATUS_BORDER[status]}`}
        >
            <Text className={`text-xs ${STATUS_TEXT[status]}`}>{STATUS_WORD[status]}</Text>
        </View>
    )
}

export function rowName(row: PlanRow): string {
    return row.name === '' ? '(no name)' : row.name
}

export function nameTone(row: PlanRow): string {
    return row.name === '' ? 'text-muted-foreground' : 'text-foreground'
}

// The sides of the bordered box that holds the tabs, the chips and the rows; the box
// is cut into the list's header, items and footer.
export const BOX_SIDES = 'border-x border-border bg-surface'

// The bottom edge of the box, the list's footer.
export function BoxEnd() {
    return <View className={`h-2 rounded-b-xl border-b ${BOX_SIDES}`} />
}

// One set of column styles for the header and the rows. With the 32 px of row
// padding the minimums add to 558 px, under the 768 px where the table starts.
const ROW_COL = { width: 56 }
const NAME_COL = { flex: 3, minWidth: 160 }
const DETAIL_COL = { flex: 3, minWidth: 140 }
const STATUS_COL = { flex: 2, minWidth: 170 }

function ReasonText({ row }: { row: PlanRow }) {
    if (row.reason === '') return null
    return <Text className={`text-xs ${STATUS_TEXT[row.status]}`}>{row.reason}</Text>
}

function HeadCell({ label, style }: { label: string; style: object }) {
    return (
        <Text className="pr-3 text-xs font-semibold text-muted-foreground" style={style}>
            {label}
        </Text>
    )
}

// The column headings, the last part of the list's header.
export function TableHead() {
    return (
        <View className={`flex-row px-4 py-2 ${BOX_SIDES}`}>
            <HeadCell label="Row" style={ROW_COL} />
            <HeadCell label="Name" style={NAME_COL} />
            <HeadCell label="Detail" style={DETAIL_COL} />
            <HeadCell label="Status" style={STATUS_COL} />
        </View>
    )
}

// The file of a row whose kind has more than one file, under its name.
function RowFile({ file }: { file: string | undefined }) {
    if (!file) return null
    return (
        <Text className="text-xs text-muted-foreground" numberOfLines={1}>
            {file}
        </Text>
    )
}

function TableRow({ row, testID }: { row: PlanRow; testID: string }) {
    return (
        <View testID={testID} className={`flex-row items-start border-t px-4 py-2.5 ${BOX_SIDES}`}>
            <Text className="pr-3 text-sm text-muted-foreground" style={ROW_COL}>
                {row.row}
            </Text>
            <View className="pr-3" style={NAME_COL}>
                <Text className={`text-sm ${nameTone(row)}`} numberOfLines={2}>
                    {rowName(row)}
                </Text>
                <RowFile file={row.file} />
            </View>
            <Text
                className="pr-3 text-sm text-muted-foreground"
                style={DETAIL_COL}
                numberOfLines={2}
            >
                {row.detail}
            </Text>
            <View className="gap-1" style={STATUS_COL}>
                <StatusBadge status={row.status} />
                <ReasonText row={row} />
            </View>
        </View>
    )
}

const renderTableRow: ListRenderItem<ReviewRow> = ({ item }) => (
    <TableRow row={item.row} testID={item.testID} />
)

export interface ReviewListProps {
    rows: ReviewRow[]
    // The notes, the switch, the tabs and the chips scroll with the rows.
    header: ReactElement
    // Shown when the filter leaves no row.
    empty: ReactElement
}

// The rows at 768 px and wider: Row, Name, Detail and Status columns that flex above
// their minimums, so the table never scrolls sideways.
export function ReviewTable({ rows, header, empty }: ReviewListProps) {
    return (
        <FlatList
            testID="qbo-review-table"
            style={{ flex: 1 }}
            data={rows}
            keyExtractor={reviewRowKey}
            renderItem={renderTableRow}
            ListHeaderComponent={header}
            ListEmptyComponent={empty}
            ListFooterComponent={BoxEnd}
        />
    )
}
