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

export function rowPlace(row: PlanRow): string {
    const file = fileOf(row)
    return file === '' ? `Row ${row.row}` : `Row ${row.row} of ${file}`
}
