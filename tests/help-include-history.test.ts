import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

const root = path.resolve(import.meta.dirname, '..')
const topicPath = path.join(root, 'help', 'include-history.md')
const text = fs.existsSync(topicPath) ? fs.readFileSync(topicPath, 'utf8') : ''
const [, frontmatter = '', body = ''] = text.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/) ?? []

// The body without bold marks, so a sentence reads as plain words.
const said = body.replaceAll('**', '')

// The comparison of the two choices (full history spec 10.1), word for word: the same
// text as the Files step.
const SCREEN_POINTS = [
    'Balances come from the Trial Balance, as of the starting date.',
    'Accounts receivable and Accounts payable come in as one total each. There are no open invoices or bills to collect or pay.',
    'Open purchase orders and stock on hand come in.',
    'Books has no transactions before the starting date. Reports for earlier periods are empty.',
    'You export fewer files.',
    'Every QuickBooks transaction through the starting date comes in as a posted journal entry. The ledger and the reports for earlier periods match QuickBooks.',
    "Stock comes in with its history, at QuickBooks' costs.",
    'Open invoices and unpaid bills come in as documents that you can collect and pay.',
    'You export four more reports: Journal, Inventory Valuation Detail, Open Invoices, Unpaid Bills.',
    'Books must have no opening balances yet.',
    'Choose Off for a clean start. Choose On to keep the full ledger and to continue to collect and pay.',
]

describe('help/include-history.md', () => {
    // The title has a colon, so it is quoted; the help hub strips the quotes.
    it('has the title of the screen help icon and a summary', () => {
        expect(frontmatter).toMatch(/^title: "Include history: on or off"$/m)
        expect(frontmatter).toMatch(/^summary:\s*\S+/m)
    })

    it('starts with the task', () => {
        expect(body.trimStart()).toMatch(/^To choose how much of QuickBooks comes into Books/)
    })

    it('holds every point of the comparison of the Files step', () => {
        for (const point of SCREEN_POINTS) expect(said, point).toContain(point)
        expect(said).toMatch(/^## Off: start from the starting date$/m)
        expect(said).toMatch(/^## On: bring the full history$/m)
    })

    it('says the Trial Balance is a check only and a difference is an error', () => {
        expect(said).toMatch(/Trial Balance is a check only/)
        expect(said).toMatch(/writes no opening balances/)
        expect(said).toMatch(/difference between the history and the Trial Balance is an error/i)
    })

    it('says which reports are required and what a missing one means', () => {
        expect(said).toContain('With On, the Journal report is required.')
        expect(said).toMatch(/other three reports are optional/)
        expect(said).toMatch(/without the Inventory Valuation Detail.*without stock/i)
        expect(said).toMatch(/without Open Invoices and Unpaid Bills.*no documents/is)
    })

    it('says what comes in as journal entries only', () => {
        expect(said).toMatch(/payments, credit memos and vendor credits are journal entries/)
        expect(said).toMatch(/cannot open, print or send them again from Books/)
        expect(said).toMatch(/part-paid invoice or bill.*open balance only/is)
        expect(said).toMatch(/Closed purchase orders do not come in/)
    })

    // A journal entry line on Accounts receivable or payable is its own open
    // item in Books, so a paid invoice and its payment never settle.
    it('says what the aging reports and statements show, and what to collect and pay', () => {
        const more = said.match(/^## More about On$([\s\S]*?)^## /m)?.[1] ?? ''
        expect(more).toMatch(/A\/R Aging.*A\/P Aging.*Open items statement/is)
        expect(more).toMatch(/paid invoice and its payment/i)
        expect(more).toMatch(/balances and the totals are correct/i)
        expect(more).toMatch(/open invoices and unpaid bills.*collect and pay/is)
    })

    it('names the clearing accounts and the product, and says to leave them', () => {
        for (const name of [
            'QuickBooks inventory clearing',
            'QuickBooks open invoices clearing',
            'QuickBooks unpaid bills clearing',
            'QuickBooks open balance',
        ]) {
            expect(said, name).toContain(name)
        }
        expect(said).toMatch(/balance of 0 when the files agree/)
        expect(said).toContain('Do not delete them and do not post to them.')
    })

    it('links the import topic', () => {
        expect(body).toContain('(help://books-quickbooks-import:import-from-quickbooks)')
    })

    // A hostname typed in a help body is copied as it is and cannot connect.
    it('names no host', () => {
        expect(body).not.toBe('')
        expect(body).not.toMatch(/https?:\/\//)
        expect(body).not.toMatch(/\b[a-z0-9-]+\.(com|org|net|io|app|dev|local)\b/i)
    })
})
