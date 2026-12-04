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
    'You export four more reports: Journal, Inventory Valuation Detail, A/R Aging Detail, A/P Aging Detail.',
    'Books must have no opening balances yet.',
    'Choose Off for a clean start. Choose On to keep the full ledger and to continue to collect and pay.',
]

// The same words in include-history, import-from-quickbooks and command-line.
const OPENING_PARTS =
    'The open balances of the customers and vendors and the opening stock of the items come in their own entries. Together with the opening balance entry, they are the Trial Balance less the transactions of the history.'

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

    // planHistoryOpening writes the history's own opening balance entry, dated the opening
    // day: the Trial Balance less the period (deriveRow); only case a of the fiscal cases
    // checks the income and expense rows (judgeIncome).
    it('says the opening balances are the Trial Balance less the history, and what is checked', () => {
        expect(said).not.toMatch(/Trial Balance is a check only/)
        expect(said).not.toMatch(/writes no opening balances/)
        expect(said).toMatch(
            /writes an opening balance entry, dated the day before the history starts/
        )
        // deriveRow subtracts openingLess (the party entries) and lineAmount the opening
        // stock (openingValues): the entry alone is not the Trial Balance less the history.
        expect(said).not.toMatch(/Its balances are the Trial Balance less/)
        expect(said).toContain(OPENING_PARTS)
        expect(said).toMatch(/balance sheet accounts are not checked against the Journal/)
        expect(said).toMatch(
            /income and expense accounts are checked only when the history starts on the first day of the fiscal year/
        )
        expect(said).toMatch(/difference between the history and the Trial Balance is .*an error/i)
    })

    // foreignOpening: an opening balance entry that is not the history's own refuses the
    // history (msgHistoryForeignOpening); the own entry of an earlier run does not.
    it('says which opening balances refuse a history import', () => {
        expect(said).toMatch(
            /opening balance entry that an earlier import with On wrote .*does not count/
        )
        expect(said).toMatch(/Opening balances screen.*import with Off/)
        expect(said).toContain(
            'Books has opening balances already. A history import needs a book with no opening balances.'
        )
    })

    it('says which reports are required and what a missing one means', () => {
        expect(said).toContain('With On, the Journal report is required.')
        expect(said).toMatch(/other three reports are optional/)
        expect(said).toMatch(
            /without the Inventory Valuation Detail.*stock changes of the period are not brought/i
        )
        expect(said).toMatch(/without A\/R Aging Detail and A\/P Aging Detail.*no documents/is)
    })

    it('says what comes in as journal entries only', () => {
        expect(said).toMatch(/payments, credit memos and vendor credits are journal entries/)
        expect(said).toMatch(/cannot open, print or send them again from Books/)
        expect(said).toMatch(/part-paid invoice or bill.*open balance only/is)
        expect(said).toMatch(/Closed purchase orders do not come in/)
    })

    describe('"More about On"', () => {
        const more = said.match(/^## More about On$([\s\S]*?)^## /m)?.[1] ?? ''

        it('no longer says that a paid invoice and its payment both show', () => {
            expect(more).not.toBe('')
            expect(more).not.toMatch(/its own item/)
            expect(more).not.toMatch(/both show/)
            expect(more).not.toMatch(/balances and the totals are correct/)
        })

        it('says a payment settles the invoice or bill it pays, and what the aging reports and the statement show', () => {
            expect(more).toMatch(/settles the invoice or bill that it pays/)
            expect(more).toMatch(/A\/R Aging.*A\/P Aging.*Open items statement/is)
            expect(more).toContain('These show only what is still open.')
        })

        it('says how the import pairs the lines', () => {
            expect(more).toMatch(/each customer and of each vendor/)
            expect(more).toMatch(/same open amount[\s\S]*oldest invoices or bills first/)
            expect(more).toContain('one line for each invoice')
        })

        it('says the pairs can differ from QuickBooks and the totals do not', () => {
            expect(more).toMatch(/pairs can differ from QuickBooks/)
            expect(more).toMatch(/every total are the same as in QuickBooks/)
        })

        it('says what stays open, what an error does, and the void rule', () => {
            expect(more).toMatch(/stays an open item/)
            expect(more).toContain('This transaction pays or credits …, which has an error.')
            expect(more).toMatch(/cannot void a journal entry of the history/)
        })
    })

    it('explains the error of opening balances that differ and how to go on', () => {
        const section =
            said.match(
                /^## When Books has opening balances that differ from the files$([\s\S]*?)^## /m
            )?.[1] ?? ''
        expect(section).not.toBe('')
        expect(section).toContain(
            'The opening balances in Books do not agree with the files. Void the opening balance entry in Books, then import again.'
        )
        expect(section).toMatch(/void it/)
        expect(section).toMatch(/can show another error of the opening balances/)
        // settleHistory holds no party entry (`!e.party`).
        expect(section).not.toMatch(/each new transaction of the period/)
        expect(section).toMatch(/each transaction of the history that Books does not hold yet/)
        expect(section).toMatch(
            /"QuickBooks open balance at history start" entries of the customers and vendors are not held/
        )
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
