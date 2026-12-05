import { kindName } from './kinds'

// A kind with one file is named by the kind; with more than one, the file name tells them apart.
export function fileLabel(kind: string, name: string, sameKind: number): string {
    if (sameKind <= 1) return kindName(kind)
    return `${kindName(kind)} (${name})`
}

function firstDayOrder(a: string, b: string): number {
    if (a === b) return 0
    if (a === '') return 1
    if (b === '') return -1
    return a < b ? -1 : 1
}

// By the first day as text: a YYYY-MM-DD day sorts as text, and no Date means no time
// zone can move a day. A file with no day read goes last; equal days keep their order.
export function sortJournalFiles<T extends { inspect: { first_date: string } }>(
    files: readonly T[]
): T[] {
    return [...files].sort((a, b) => firstDayOrder(a.inspect.first_date, b.inspect.first_date))
}

// "2025-01-02 to 2025-12-30"; "No dates read" for a file with no day read.
export function journalRangeText(first: string, last: string): string {
    if (first === '') return 'No dates read'
    return `${first} to ${last}`
}
