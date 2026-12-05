import {
    KindAccounts,
    type KindCount,
    KindCustomers,
    KindProducts,
    KindVendors,
} from '@tinycld/app-generated/books-quickbooks-import-api'

// A count with its digits grouped by commas ("1,033"). Not toLocaleString: a Hermes build
// may lack full Intl, and the text must not change with the device's locale.
export function groupDigits(count: number): string {
    const digits = String(Math.trunc(Math.abs(count)))
    const sign = count < 0 ? '-' : ''
    const groups: string[] = []
    for (let end = digits.length; end > 0; end -= 3) {
        groups.unshift(digits.slice(Math.max(0, end - 3), end))
    }
    return sign + groups.join(',')
}

function countText(count: number, one: string, many: string): string {
    return `${groupDigits(count)} ${count === 1 ? one : many}`
}

// "1 row", "4,012 rows".
export function rowsText(count: number): string {
    return countText(count, 'row', 'rows')
}

// The four lists of a lists file in a fixed order, whatever the order of the server's.
const LIST_WORDS = [
    { kind: KindAccounts, one: 'account', many: 'accounts' },
    { kind: KindCustomers, one: 'customer', many: 'customers' },
    { kind: KindVendors, one: 'vendor', many: 'vendors' },
    { kind: KindProducts, one: 'item', many: 'items' },
]

// "237 accounts, 884 customers, 1,033 vendors, 161 items"; a list the file does not hold
// counts 0.
export function listsCountsText(lists: readonly KindCount[]): string {
    const parts = LIST_WORDS.map(words => {
        const rows = lists.find(list => list.kind === words.kind)?.rows ?? 0
        return countText(rows, words.one, words.many)
    })
    return parts.join(', ')
}
