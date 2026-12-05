import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import {
    HISTORY_CLOSING,
    HISTORY_OFF,
    HISTORY_ON,
} from '~/tinycld/books-quickbooks-import/lib/history-compare'
import { goConstText } from './go-text'

const root = path.resolve(import.meta.dirname, '..')
const topicPath = path.join(root, 'help', 'include-history.md')
const text = fs.existsSync(topicPath) ? fs.readFileSync(topicPath, 'utf8') : ''
const [, frontmatter = '', body = ''] = text.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/) ?? []

// The body without bold marks, so a sentence reads as plain words.
const said = body.replaceAll('**', '')

// The comparison of the two choices (full history spec 10.1 and 10.6) is the text of the
// Files step itself, so the screen and the topic cannot differ.
const SCREEN_POINTS = [...HISTORY_OFF.points, ...HISTORY_ON.points, HISTORY_CLOSING]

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
        expect(said).toMatch(new RegExp(`^## ${HISTORY_OFF.title}$`, 'm'))
        expect(said).toMatch(new RegExp(`^## ${HISTORY_ON.title}$`, 'm'))
    })

    it('has the two-date points of the On column, in this order', () => {
        expect(HISTORY_ON.points[0]).toBe(
            'Every QuickBooks transaction from the history start through the starting date comes in as a posted journal entry. Reports for that period match QuickBooks.'
        )
        expect(HISTORY_ON.points[1]).toBe(
            'Balances, stock and open amounts at the history start are worked out from the reports of the starting date.'
        )
        expect(HISTORY_ON.points).toContain('Books must have no opening balances yet.')
    })

    it('names the history start and the opening day', () => {
        expect(said).toMatch(/history start is the first day that the history brings/)
        expect(said).toMatch(/opening day is the day before the history start/)
        expect(said).toMatch(/History start/)
    })

    it('says balance sheet accounts are not checked against the Journal', () => {
        expect(said).toMatch(/balance sheet accounts are not checked against the Journal/)
    })

    it('says each customer and vendor gets one open balance at the history start', () => {
        expect(said).toMatch(
            /Each customer and each vendor gets one "Open balance at history start" entry/
        )
        expect(said).toMatch(/payments of the period settle it first/)
        expect(said).toMatch(
            /invoice or bill that is still open and is dated before the history start comes in as an invoice or bill with its own date/
        )
    })

    it('says an open invoice or bill from before the history start moves to its clearing account', () => {
        expect(said).toMatch(
            /amount of an invoice or bill that is still open and is dated before the history start moves, in the open balance entry of its customer or vendor, from the Accounts receivable or Accounts payable line to a clearing account: "QuickBooks open invoices clearing" for an invoice, "QuickBooks unpaid bills clearing" for a bill/
        )
    })

    it('says an invoice from before the fiscal year is in the income and expenses entry on the clearing account', () => {
        expect(said).toMatch(
            /history start is after the first day of the fiscal year and such an invoice or bill is dated before the fiscal year, the income and expenses entry holds its amount on the clearing account, so the fiscal year agrees with QuickBooks/
        )
    })

    // Rulings 91 and 95: only case b takes the early documents off Retained earnings.
    it('says what the Retained earnings line is in case b, as the balances row shows it', () => {
        const detail = goConstText(
            'server/qbo/plan_history_start.go',
            'detailRetainedEarlyF'
        ).replace('%s', 'an amount')
        const shown = detail.replace('%s', '…').replace(/^Less an amount, /, '')
        expect(shown).toBe(
            'the income of the invoices and bills dated before …, which the import brings.'
        )
        expect(said).toContain(
            'the Retained earnings line of the opening balance entry is the amount in the Trial Balance, less the income of the invoices and bills dated before the fiscal year'
        )
        expect(said).toContain(shown)
        expect(said).toMatch(/total equity and the fiscal year agree with QuickBooks/)
        expect(said).toMatch(/Only in this case/)
    })

    // Rulings 61, 94 and 96: the texts are the Go constants, word for word.
    it('quotes the two hold texts of an early invoice or bill with an error, and says what to do', () => {
        const opening = goConstText('server/qbo/plan_history_start.go', 'msgEarlyDocsOpeningHeldF')
        const income = goConstText('server/qbo/plan_history_start.go', 'msgEarlyDocsHeldF')
        expect(said).toContain(opening.replace('%s', '…'))
        expect(said).toContain(income.replace('%s', '…'))
        expect(said).toMatch(
            /opening balance entry and the income and expenses entry are not written/
        )
        expect(said).toMatch(
            /Correct those rows of the A\/R Aging Detail and A\/P Aging Detail files, then import again/
        )
    })

    // Ruling 102: the guard is off while the balances rows have another Error.
    it('says the check of the opening balances runs only when the balance rows have no other error', () => {
        const section =
            said.match(
                /^## When Books has opening balances that differ from the files$([\s\S]*?)^## /m
            )?.[1] ?? ''
        const guardText = goConstText('server/qbo/messages.go', 'msgOpeningLinesDiffer')
        const paragraph = section.split('\n\n').find(p => p.includes('This check runs only')) ?? ''
        expect(paragraph).toContain(guardText)
        expect(section).toContain(guardText)
        expect(section).toMatch(/check runs only when the balance rows have no other error/)
        expect(section).toMatch(
            /After you correct the other errors, the next import can show this error[\s\S]*one more import/
        )
    })

    // incomeInRun: the income rows exist only with the switch on, and with no foreign
    // opening and no posted income and expenses entry of this import.
    it('says the income and expenses hold needs the switch, no foreign opening and no posted entry', () => {
        const paragraph =
            said
                .split('\n\n')
                .find(p => p.includes('rows of the income and expenses entry show')) ?? ''
        expect(paragraph).toMatch(/income and expenses switch is on/)
        expect(paragraph).toMatch(/no opening balances that are not the history's own/)
        expect(paragraph).toMatch(/no posted income and expenses entry of this import/)
    })

    // earlyDocsFailed: a row whose date is not read is held too.
    it('says the hold also fires for an invoice or bill whose date is not read', () => {
        const section =
            said.match(
                /^## When an invoice or bill from before the fiscal year has an error$([\s\S]*)/m
            )?.[1] ?? ''
        expect(section).toMatch(/or whose date is not read/)
    })

    // Ruling D (2026-12-04): a stock follow-on Error of an early document (stockFollow)
    // does not hold the entries.
    it('says that a stock error of an early invoice or bill does not hold the entries', () => {
        const section =
            said.match(
                /^## When an invoice or bill from before the fiscal year has an error$([\s\S]*?)(?:^## |$(?![\s\S]))/m
            )?.[1] ?? ''
        const stock = goConstText('server/qbo/plan_history_stock.go', 'msgEntryStockF').replace(
            '%d',
            '…'
        )
        expect(section).toContain(
            `An exception: when the only error of the invoice or bill is that its transaction has an error in the Inventory history file (${stock}), the two entries are written when nothing else holds them. The row keeps its error until you correct the Inventory history file, because the Trial Balance already holds the item's stock.`
        )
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
        expect(said).not.toMatch(/without stock/)
        expect(said).toMatch(
            /Without the Inventory Valuation Detail report, the stock of the starting date comes in at the history start and the stock changes of the period are not brought/
        )
        expect(said).toMatch(
            /Without A\/R Aging Detail and A\/P Aging Detail, each side is one total at the history start and the payments of the period stay open/
        )
        expect(said).toMatch(/without A\/R Aging Detail and A\/P Aging Detail.*no documents/is)
    })

    it('says only transactions from the history start through the starting date come in', () => {
        expect(said).toMatch(
            /Only transactions dated from the history start through the starting date come in/
        )
        expect(said).not.toMatch(/Only transactions dated on or before the starting date come in/)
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
