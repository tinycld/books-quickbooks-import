import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

const root = path.resolve(import.meta.dirname, '..')
const topicPath = path.join(root, 'help', 'import-from-quickbooks.md')
const text = fs.existsSync(topicPath) ? fs.readFileSync(topicPath, 'utf8') : ''
const [, frontmatter = '', body = ''] = text.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/) ?? []

interface Section {
    heading: string
    level: number
    text: string
}

// The body split at each heading, with the text up to the next heading.
const sections: Section[] = body
    .split(/^(?=#{1,4} )/m)
    .filter(part => part.startsWith('#'))
    .map(part => {
        const [first, ...rest] = part.split('\n')
        return {
            heading: first.replace(/^#+\s*/, '').trim(),
            level: first.match(/^#+/)?.[0].length ?? 0,
            text: rest.join('\n'),
        }
    })

function sectionNamed(pattern: RegExp): Section | undefined {
    return sections.find(section => pattern.test(section.heading))
}

// The kinds of the spec's Terms table: the kind's name and its QuickBooks Online export.
const KIND_EXPORTS = [
    { kind: /chart of accounts/i, export: /Account List/ },
    { kind: /\bcustomers\b/i, export: /Customers/ },
    { kind: /\bvendors\b/i, export: /Vendors/ },
    { kind: /products and services/i, export: /Products (and|&) services/i },
    { kind: /inventory value/i, export: /Inventory Valuation Summary/ },
    { kind: /opening balances/i, export: /Trial Balance/ },
    { kind: /open purchase orders/i, export: /Open Purchase Order Detail/ },
    // The four kinds of a full history (full history spec 2).
    { kind: /^History$/, export: /Journal/ },
    { kind: /^Inventory history$/, export: /Inventory Valuation Detail/ },
    { kind: /^A\/R Aging Detail$/, export: /A\/R Aging Detail/ },
    { kind: /^A\/P Aging Detail$/, export: /A\/P Aging Detail/ },
]

// A heading that is the step name, alone or after "Step <n>" or "<n>.".
function stepHeading(name: string): RegExp {
    return new RegExp(`^(?:Step \\d+[:.]?\\s*|\\d+\\.\\s*)?${name}$`)
}

// `.xls` and not `.xlsx`.
const XLS = /\.xls(?!x)/

// The section text without bold marks, so a menu path reads as plain words.
function plainText(pattern: RegExp): string {
    return (sectionNamed(pattern)?.text ?? '').replaceAll('**', '')
}

// The text of a heading and of every deeper heading under it, up to the next
// heading of its own level, without bold marks.
function plainTree(pattern: RegExp): string {
    const start = sections.findIndex(section => pattern.test(section.heading))
    if (start < 0) return ''
    const parts = [sections[start].text]
    for (const section of sections.slice(start + 1)) {
        if (section.level <= sections[start].level) break
        parts.push(section.text)
    }
    return parts.join('\n').replaceAll('**', '')
}

// A QuickBooks menu path: the names with an arrow between them.
function menuPath(...names: string[]): RegExp {
    const escaped = names.map(name => name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
    return new RegExp(escaped.join('\\s*→\\s*'))
}

// The Desktop export of each kind, read from the constants of server/api/api.go
// (KindListsExport and Kind<Kind>DesktopExport), so the topic and the screen cannot differ.
const apiGo = fs.readFileSync(path.join(root, 'server', 'api', 'api.go'), 'utf8')
const DESKTOP_EXPORTS = new Map(
    [...apiGo.matchAll(/\b(KindListsExport|Kind\w+DesktopExport)\s*=\s*"([^"]*)"/g)].map(match => [
        match[1],
        match[2],
    ])
)

// The Desktop heading of each kind, in the order of the spec's table.
const DESKTOP_KINDS = [
    { heading: 'Lists', constant: 'KindListsExport' },
    { heading: 'Inventory value', constant: 'KindInventoryDesktopExport' },
    { heading: 'Opening balances', constant: 'KindBalancesDesktopExport' },
    { heading: 'Open purchase orders', constant: 'KindPurchaseOrdersDesktopExport' },
    { heading: 'History', constant: 'KindHistoryDesktopExport' },
    { heading: 'Inventory history', constant: 'KindInventoryHistoryDesktopExport' },
    { heading: 'A/R Aging Detail', constant: 'KindOpenInvoicesDesktopExport' },
    { heading: 'A/P Aging Detail', constant: 'KindUnpaidBillsDesktopExport' },
]

const DESKTOP_HEADING = 'Export the files from QuickBooks Desktop'
const JOURNAL_HEADING = 'QuickBooks Desktop: a long Journal in more than one file'

// The sections under the Desktop heading, up to the next heading of its own level.
const desktopSections: Section[] = (() => {
    const start = sections.findIndex(section => section.heading === DESKTOP_HEADING)
    if (start < 0) return []
    const out: Section[] = []
    for (const section of sections.slice(start + 1)) {
        if (section.level <= sections[start].level) break
        out.push(section)
    }
    return out
})()

function desktopText(heading: string): string {
    const found = desktopSections.find(section => section.heading === heading)
    return (found?.text ?? '').replaceAll('**', '')
}

describe('help/import-from-quickbooks.md', () => {
    it('reads the eight Desktop export names from server/api/api.go', () => {
        expect(DESKTOP_EXPORTS.size).toBe(8)
        for (const { constant } of DESKTOP_KINDS) expect(DESKTOP_EXPORTS.has(constant)).toBe(true)
    })

    it('names the QuickBooks Desktop export of each kind in its own section', () => {
        expect(desktopSections.map(section => section.heading)).toEqual(
            DESKTOP_KINDS.map(kind => kind.heading)
        )
        for (const { heading, constant } of DESKTOP_KINDS) {
            expect(desktopText(heading), heading).toContain(DESKTOP_EXPORTS.get(constant))
        }
        expect(desktopText('Lists')).toMatch(
            /chart of accounts, the customers, the vendors and the items/
        )
    })

    it('says accrual basis for the Trial Balance and all dates for the Inventory Valuation Detail', () => {
        expect(desktopText('Opening balances')).toMatch(/accrual basis/)
        expect(desktopText('Inventory history')).toMatch(/all dates/)
        expect(desktopText('Open purchase orders')).toMatch(/all dates/)
    })

    it('tells to set the report date of each aging report to the starting date', () => {
        for (const heading of ['A/R Aging Detail', 'A/P Aging Detail']) {
            expect(desktopText(heading), heading).toContain(
                'Set the report date to the starting date.'
            )
        }
    })

    it('gives the 32,768-row limit and links the Desktop Journal topic', () => {
        expect(plainTree(new RegExp(`^${DESKTOP_HEADING}$`))).toMatch(
            /QuickBooks Desktop cuts a CSV report export at 32,768 rows and gives no warning/
        )
        const journal = sectionNamed(new RegExp(`^${JOURNAL_HEADING}$`))
        expect(journal).toBeDefined()
        expect(journal?.text ?? '').toContain(
            '(help://books-quickbooks-import:desktop-journal-files)'
        )
    })

    it('brings a transaction from the history start through the starting date', () => {
        const history = plainText(/^History$/)
        expect(history).toMatch(
            /Each QuickBooks transaction dated from the history start through the starting date becomes one posted journal entry/
        )
        expect(history).toMatch(/An earlier or a later transaction is skipped/)
        expect(history).not.toMatch(/dated on or before the starting date/)
    })

    it('names the Source choice, the .iif file and the History start field', () => {
        const files = plainText(stepHeading('Files'))
        expect(files).toMatch(/Source/)
        expect(files).toMatch(/QuickBooks Desktop/)
        expect(files).toMatch(/`\.iif`/)
        expect(files).toMatch(/History start/)
        expect(files).toContain(
            'Transactions from this day through the starting date come in. Balances, stock and open amounts at this day are worked out from the reports.'
        )
    })

    it('names the warning box on the Review step', () => {
        expect(plainText(stepHeading('Review'))).toContain(
            'The company had no transactions in these times.'
        )
    })

    it('names QuickBooks Desktop in the summary', () => {
        expect(frontmatter).toMatch(/^summary:.*QuickBooks Desktop/m)
    })

    it('says the Customers and Vendors .xls files are read as QuickBooks gives them', () => {
        for (const kind of [/^Customers$/, /^Vendors$/]) {
            const said = plainText(kind)
            expect(said, String(kind)).toMatch(XLS)
            expect(said, String(kind)).not.toMatch(/does not read/i)
            expect(said, String(kind)).not.toMatch(/save it as/i)
        }
        expect(plainText(/^Export the files from QuickBooks Online$/)).toMatch(XLS)
        expect(plainText(stepHeading('Files'))).toMatch(XLS)
    })

    // omnidoc reads BIFF5/BIFF7 (Excel 5.0/95); only BIFF2-4 is refused.
    it('says an .xls file from Excel 4.0 or older is refused', () => {
        expect(body).toMatch(/Excel 4\.0 or older/)
        expect(body).not.toMatch(/Excel 97/)
    })

    it('runs the Trial Balance for a custom period from the start of the fiscal year, accrual', () => {
        const said = plainText(/^Opening balances$/)
        expect(said).toMatch(/Report period/)
        expect(said).toMatch(/Custom/)
        expect(said).toMatch(/first day of the fiscal year/i)
        expect(said).toMatch(/Accrual/)
        expect(said).not.toMatch(/as of the starting date/i)
    })

    it('gives the menu path to each list and says where the reports are', () => {
        expect(plainText(/^Chart of accounts$/)).toMatch(
            menuPath('Accounting', 'Chart of accounts')
        )
        const customers = plainText(/^Customers$/)
        expect(customers).toMatch(menuPath('Sales', 'Customers & leads'))
        expect(customers).toMatch(/Customer Hub/)
        expect(plainText(/^Vendors$/)).toMatch(menuPath('Expenses', 'Vendors'))
        expect(plainText(/^Products and services$/)).toMatch(
            menuPath('Sales', 'Products & services')
        )
        const exports = plainTree(/^Export the files from QuickBooks Online$/)
        expect(exports).toMatch(/search box/i)
        expect(exports).toMatch(/under Reports/)
    })

    it('names the setting each report needs, and says a company without it skips the file', () => {
        const inventory = plainText(/^Inventory value$/)
        expect(inventory).toMatch(
            menuPath(
                'Settings',
                'Account and settings',
                'Sales',
                'Track inventory quantity on hand'
            )
        )
        expect(inventory).toMatch(/skip/i)
        const orders = plainText(/^Open purchase orders$/)
        expect(orders).toMatch(
            menuPath('Settings', 'Account and settings', 'Expenses', 'Use purchase orders')
        )
        expect(orders).toMatch(/skip/i)
    })

    it('says items get no opening stock when Books has opening balances already', () => {
        const said = plainText(/^What is not imported$/)
        expect(said).toMatch(/no opening stock/i)
        expect(said).toMatch(/Inventory value rows/i)
        expect(said).toMatch(/Inventory value rows of items that are not in Books yet are errors/i)
        expect(said).toMatch(/same run as the Trial Balance/i)
    })

    it('has the section of the choice, with a link to its full text', () => {
        const said = plainText(/^Include history: on or off$/)
        const raw = sectionNamed(/^Include history: on or off$/)?.text ?? ''
        expect(raw).toMatch(/^- \*\*Off\*\* starts Books/m)
        expect(raw).toMatch(/^- \*\*On\*\* brings every/m)
        expect(said).toMatch(/Journal report/)
        expect(said).toMatch(/no opening balances yet/)
        expect(said).toContain('(help://books-quickbooks-import:include-history)')
    })

    it('says a payment line of the history settles the line it pays, with a link to the full text', () => {
        const history = plainText(/^History$/)
        expect(history).toMatch(/settles the invoice or bill line that it pays/)
        expect(history).toContain('(help://books-quickbooks-import:include-history)')
    })

    it('says how to run each history report, and that they need Include history', () => {
        for (const kind of [/^History$/, /^Inventory history$/]) {
            expect(plainText(kind), String(kind)).toMatch(/All Dates/)
        }
        for (const kind of [/^A\/R Aging Detail$/, /^A\/P Aging Detail$/]) {
            expect(plainText(kind), String(kind)).toContain(
                'Set the report date to the starting date.'
            )
        }
        for (const kind of [
            /^History$/,
            /^Inventory history$/,
            /^A\/R Aging Detail$/,
            /^A\/P Aging Detail$/,
        ]) {
            expect(plainText(kind), String(kind)).toMatch(/Include history/)
        }
        expect(plainText(/^History$/)).toMatch(/required/)
    })

    // planHistoryOpening writes the history's own opening balance entry, dated the opening
    // day: the Trial Balance less the period (deriveRow). judgeIncome checks the income and
    // expense rows in case a only; case b writes the income and expenses entry of the same
    // day; in case c the history brings them. foreignOpening refuses other opening balances.
    it('says what the Trial Balance and the Inventory value file do with the history on', () => {
        const balances = plainText(/^Opening balances$/)
        expect(balances).not.toMatch(/check only/)
        expect(balances).not.toMatch(/writes no opening balance/)
        expect(balances).toMatch(
            /With Include history on, the import writes an opening balance entry, dated the day before the history starts\./
        )
        // deriveRow subtracts openingLess (the party entries) and lineAmount the opening
        // stock (openingValues): the entry alone is not the Trial Balance less the history.
        expect(balances).not.toMatch(/Its balances are the Trial Balance less/)
        expect(balances).toContain(
            'The open balances of the customers and vendors and the opening stock of the items come in their own entries. Together with the opening balance entry, they are the Trial Balance less the transactions of the history.'
        )
        expect(balances).toMatch(
            /balances at the history start are worked out from the Trial Balance of the starting date, less the transactions of the period/
        )
        expect(balances).toMatch(/balance sheet accounts are not checked against the Journal/)
        expect(balances).toMatch(
            /income and expense accounts are checked only when the history starts on the first day of the fiscal year/
        )
        expect(balances).toMatch(
            /When the history starts later in the fiscal year, the income and expenses before the history start become one journal entry/
        )
        expect(balances).toMatch(
            /When the history starts before the fiscal year, the history brings the income and expenses/
        )
        expect(balances).toMatch(
            /opening balance entry that an earlier import with Include history on wrote .*does not count/
        )
        expect(balances).toContain(
            'Books has opening balances already. A history import needs a book with no opening balances.'
        )
        const value = plainText(/^Inventory value$/)
        expect(value).toMatch(
            /less the stock changes of the period in the Inventory Valuation Detail/
        )
        expect(value).toMatch(/stock changes of the period are not brought/)
        expect(value).toMatch(
            /opening stock of each Inventory item at the history start is the stock of this file less the stock changes of the period/
        )
        expect(value).toMatch(
            /Without this file, the opening stock is worked out from the Inventory Valuation Detail/
        )
        expect(value).not.toMatch(/no item gets opening stock/)
        expect(plainText(/^Inventory history$/)).toMatch(
            /stock changes of the period are not brought/
        )
    })

    it('says a new item with opening stock waits for the opening balance entry to be voided', () => {
        const said = plainText(/^What is not imported$/)
        expect(said).toMatch(/not created until you void that entry/)
    })

    it('names the switch on the Files step and the tabs of the history files', () => {
        expect(plainText(stepHeading('Files'))).toMatch(/Include history/)
        expect(plainText(stepHeading('Review'))).toMatch(/Include history/)
        expect(plainText(stepHeading('Import'))).toMatch(/clearing accounts/)
    })

    it('says what is not imported with the history on', () => {
        const said = plainText(/^What is not imported$/)
        expect(said).toMatch(/Include history off/)
        expect(said).toMatch(/Include history on/)
        expect(said).toMatch(/credit memos/)
        expect(said).toMatch(/Closed purchase orders/)
    })

    // With the history on, an entry from the Opening balances screen is a foreign entry
    // (foreignOpening, msgHistoryForeignOpening), and the own entry is voided, not replaced.
    it('sends to the Opening balances screen only with Include history off', () => {
        const said = plainText(/^What is not imported$/)
        expect(said).not.toContain('already. To replace it, use the Books Opening balances screen.')
        expect(said).toContain(
            'With Include history off, to replace it, use the Books Opening balances screen. With Include history on, the history needs a book with no opening balances other than its own opening balance entry: see [Include history: on or off](help://books-quickbooks-import:include-history).'
        )
    })

    // With the history on, has_income_expenses is set only in case b (deriveIncome,
    // earlyDocRows), so the Review step shows the switch only then (ReviewStep IncomeSwitch).
    it('says when the income switch shows with the history on', () => {
        expect(plainText(stepHeading('Review'))).toContain(
            'With Include history on, the switch shows only when the history starts later in the fiscal year: it then brings the income and expenses before the history start.'
        )
    })

    it('has the title and a summary in its frontmatter', () => {
        expect(frontmatter).toMatch(/^title: Import from QuickBooks$/m)
        expect(frontmatter).toMatch(/^summary:\s*\S+/m)
    })

    it('names the QuickBooks Online export of each kind in its own section', () => {
        for (const { kind, export: name } of KIND_EXPORTS) {
            const section = sectionNamed(kind)
            expect(section, String(kind)).toBeDefined()
            expect(section?.text ?? '', String(kind)).toMatch(name)
        }
    })

    it('has a heading for each of the four steps', () => {
        const headings = sections.map(section => section.heading)
        for (const step of ['Files', 'Map columns', 'Review', 'Import']) {
            expect(
                headings.some(heading => stepHeading(step).test(heading)),
                step
            ).toBe(true)
        }
    })

    it('says what is not imported', () => {
        const section = sectionNamed(/^What is not imported$/)
        expect(section).toBeDefined()
        const said = section?.text ?? ''
        expect(said).toMatch(/open balances/i)
        expect(said).toMatch(/customers/i)
        expect(said).toMatch(/vendors/i)
        expect(said).toMatch(/bundle/i)
        expect(said).toMatch(/before the starting date/i)
    })

    it('says how to run the import again', () => {
        const section = sectionNamed(/^Run the import again$/)
        expect(section).toBeDefined()
        expect(section?.text ?? '').toContain('rows that exist are skipped')
        expect(section?.text ?? '').toMatch(
            /an adjustment, an invoice or a bill as a draft, the draft is posted/
        )
        expect(section?.text ?? '').toMatch(
            /the row is an Error: void the entry \(or delete the draft\)/
        )
        expect(section?.text ?? '').not.toMatch(
            /an invoice or a bill that an earlier run made is skipped/
        )
    })

    it('links the command line topic', () => {
        expect(body).toContain('(help://books-quickbooks-import:command-line)')
    })

    // A hostname typed in a help body is copied as it is and cannot connect.
    it('names no host other than the reader server', () => {
        expect(body).not.toBe('')
        const withoutToken = body.replaceAll('{{server-host}}', '')
        expect(withoutToken).not.toMatch(/https?:\/\//)
        expect(withoutToken).not.toMatch(/\b[a-z0-9-]+\.(com|org|net|io|app|dev|local)\b/i)
    })
})
