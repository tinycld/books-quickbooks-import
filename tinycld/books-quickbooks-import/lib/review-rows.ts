import type { PlanRow } from '@tinycld/app-generated/books-quickbooks-import-api'

// The plan names a row's file only when its kind has more than one file (two Journal
// files), and those files can share row numbers; an absent or empty file is one file.
function fileOf(row: PlanRow): string {
    return row.file ?? ''
}

export function rowKey(row: PlanRow): string {
    const file = fileOf(row)
    return file === '' ? String(row.row) : `${file}:${row.row}`
}

// Every id keeps the prefix `qbo-review-row-` that the specs read.
export function rowTestID(row: PlanRow): string {
    const file = fileOf(row)
    return file === '' ? `qbo-review-row-${row.row}` : `qbo-review-row-${file}-${row.row}`
}

export interface ReviewRow {
    row: PlanRow
    key: string
    testID: string
}

// The plan adds rows that come from no line of a file (the open balance of each party at
// the history start, the clearing rows) with row 0, and two of them can have the same
// name. The list needs a key and an id that no other row of the kind has, so a repeat
// gets `#<n>`: a base key or id ends in digits after `:` or `-`, so `#<n>` never makes
// another row's base. Built over all rows of the kind, so a filter keeps each row's key.
export function reviewRows(rows: readonly PlanRow[]): ReviewRow[] {
    const seen = new Map<string, number>()
    return rows.map(row => {
        const key = rowKey(row)
        const count = (seen.get(key) ?? 0) + 1
        seen.set(key, count)
        const suffix = count === 1 ? '' : `#${count}`
        return { row, key: `${key}${suffix}`, testID: `${rowTestID(row)}${suffix}` }
    })
}

export function reviewRowKey(item: ReviewRow): string {
    return item.key
}

export function rowPlace(row: PlanRow): string {
    const file = fileOf(row)
    return file === '' ? `Row ${row.row}` : `Row ${row.row} of ${file}`
}
