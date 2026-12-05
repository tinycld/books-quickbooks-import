import type { Ref, ResultTypeFromSelect } from '@tanstack/db'
import type { OpeningLine } from '@tinycld/app-generated/books-quickbooks-import-api'
import type { BooksHistoryLineRow } from '../types'

// The one projection of a journal line that the lines query selects. The row type of
// `openingLinesOf` is what a query selecting it yields, so a column dropped here
// fails the typecheck there.
export function openingLineSelect(line: Ref<BooksHistoryLineRow, false, true>) {
    return { account: line.account, debit: line.debit, credit: line.credit }
}

type OpeningLineRow = ResultTypeFromSelect<ReturnType<typeof openingLineSelect>>

// Books leaves an empty number field out of a row, so a line's blank side is 0. The
// lines store integer cents (`onlyInt`), which go to the server as they are.
export function openingLinesOf(rows: readonly OpeningLineRow[] | undefined): OpeningLine[] {
    return (rows ?? []).map(row => ({
        account: row.account,
        debit: row.debit ?? 0,
        credit: row.credit ?? 0,
    }))
}
