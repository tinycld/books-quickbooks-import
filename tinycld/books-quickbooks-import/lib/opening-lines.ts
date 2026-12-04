import type { OpeningLine } from '@tinycld/app-generated/books-quickbooks-import-api'

// The row as useBooksSnapshot's lines query selects it: Books leaves an empty
// number field out of a row.
export interface OpeningLineRow {
    account: string
    debit?: number
    credit?: number
}

// Cents are whole numbers; the rounding keeps a drifted float (30.000000000000004)
// from reaching the server, which reads an integer.
function wholeCents(value: number | undefined): number {
    return Math.round(value ?? 0)
}

export function openingLinesOf(rows: readonly OpeningLineRow[] | undefined): OpeningLine[] {
    return (rows ?? []).map(row => ({
        account: row.account,
        debit: wholeCents(row.debit),
        credit: wholeCents(row.credit),
    }))
}
