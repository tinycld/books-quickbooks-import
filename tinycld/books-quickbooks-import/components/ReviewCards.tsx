import type { PlanRow } from '@tinycld/app-generated/books-quickbooks-import-api'
import { FlatList, type ListRenderItem, Text, View } from 'react-native'
import { rowKey, rowPlace, rowTestID } from '../lib/review-rows'
import {
    BOX_SIDES,
    BoxEnd,
    nameTone,
    type ReviewListProps,
    rowName,
    STATUS_TEXT,
    StatusBadge,
} from './ReviewTable'

function ReviewCard({ row }: { row: PlanRow }) {
    const hasReason = row.reason !== ''
    const second = hasReason ? row.reason : row.detail
    const tone = hasReason ? STATUS_TEXT[row.status] : 'text-muted-foreground'
    const place = rowPlace(row)
    const text = second === '' ? place : `${place} · ${second}`
    return (
        <View testID={rowTestID(row)} className={`gap-1 border-t px-4 py-2.5 ${BOX_SIDES}`}>
            <Text className={`text-sm font-medium ${nameTone(row)}`} numberOfLines={1}>
                {rowName(row)}
            </Text>
            <View className="flex-row items-start gap-2">
                <StatusBadge status={row.status} />
                <Text className={`min-w-0 flex-1 pt-0.5 text-xs ${tone}`} numberOfLines={2}>
                    {text}
                </Text>
            </View>
        </View>
    )
}

const renderCard: ListRenderItem<PlanRow> = ({ item }) => <ReviewCard row={item} />

// The rows below 768 px: the name on the first line, the status and the detail (or the
// reason) on the second.
export function ReviewCards({ rows, header, empty }: ReviewListProps) {
    return (
        <FlatList
            testID="qbo-review-cards"
            style={{ flex: 1 }}
            data={rows}
            keyExtractor={rowKey}
            renderItem={renderCard}
            ListHeaderComponent={header}
            ListEmptyComponent={empty}
            ListFooterComponent={BoxEnd}
        />
    )
}
