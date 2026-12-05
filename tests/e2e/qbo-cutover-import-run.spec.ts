import fs from 'node:fs'
import { expect, type Page, test } from '@playwright/test'
import { authStorageKey, login, navigateToPackage } from '@tinycld/core/e2e-helpers'
import {
    chooseFiles,
    continueToReview,
    csvCents,
    expectFilesRead,
    fillHistoryStart,
    fixturePath,
    openBooksReport,
    openImport,
    openImportScreen,
    pickReportParty,
    reportCsvRecords,
    toReview,
    voidOpeningBalanceEntry,
} from './qbo-helpers'

// The Import step. Two tests store records, and their order in this file is a rule.
// First "imports a full history, and a second run imports nothing" stores the hand-built
// set case-history-*.csv (every name starts with "QBO hist"). Its Trial Balance and its
// history start 2026-11-01, after the first day of the fiscal year, make it case b: it
// stores an income and expenses entry dated 2026-10-31 and no opening balance entry,
// because each balance sheet amount of its Trial Balance is the period's sum. The two
// tests after it,
// "a paid QuickBooks invoice ..." and "a paid QuickBooks bill ...", read what it stored
// in the Books reports, so they stay right after it. Then "a second import while the
// opening lines differ ..." stores case-guard-*.csv (every name starts with "QBO guard")
// with the history's own opening balance entry, and voids that entry through the Books
// screens at its end (a guard test that stops before its end leaves the entry, and the
// cutover test voids it before it starts). The guard test's run 1 needs an Opening Balance Equity account at
// plan time (plan_balances.go:183-191). The e2e seed's opening stock creates it (a
// seeded item with an opening quantity posts an opening adjustment, and Books makes
// the account then), so no test order gives it. Then "imports the
// QuickBooks files, and a second run imports nothing" stores the real QuickBooks files
// and a permanent opening balance entry. With an opening balance entry in Books every
// history transaction is an Error, so the full history and the guard test must be
// first; Playwright runs the tests of one file in their order. This spec runs only with this package's specs,
// never in one run with Books specs. The refusal tests use case-stop-accounts.csv and
// fake the batch answer, so its rows are never stored. The lost-answer-after-commit
// test stores the two rows of case-lost-accounts.csv; no other test uses that file.

const REAL_FILES = [
    'testdrive-accounts.csv',
    'testdrive-customers.xls',
    'testdrive-vendors.xls',
    'testdrive-products.csv',
    'testdrive-inventory-valuation.xlsx',
    'testdrive-trial-balance.csv',
    'testdrive-open-po.xlsx',
]

const OPEN_BALANCES_NOTE = 'Open balances of customers and vendors are not imported'

const KIND_IDS = [
    'accounts',
    'customers',
    'vendors',
    'products',
    'inventory',
    'balances',
    'purchase-orders',
]

// One line of a QuickBooks CSV export, with quoted cells that hold commas.
function csvCells(line: string): string[] {
    const cells: string[] = []
    let cell = ''
    let isQuoted = false
    for (const char of line) {
        if (char === '"') isQuoted = !isQuoted
        else if (char === ',' && !isQuoted) {
            cells.push(cell)
            cell = ''
        } else cell += char
    }
    cells.push(cell)
    return cells
}

// The data rows under the heading row that starts with "Account Name".
function dataRows(name: string): string[][] {
    const lines = fs.readFileSync(fixturePath(name), 'utf8').split(/\r?\n/).map(csvCells)
    const heading = lines.findIndex(cells => cells[0] === 'Account Name')
    return lines.slice(heading + 1).filter(cells => cells[0] !== '' && cells[0] !== 'TOTAL')
}

// The QuickBooks type of each account of testdrive-accounts.csv.
function accountTypes(): Map<string, string> {
    return new Map(dataRows('testdrive-accounts.csv').map(cells => [cells[0], cells[1]]))
}

const ASSET_LIABILITY_EQUITY = new Set([
    'Bank',
    'Accounts receivable (A/R)',
    'Other Current Assets',
    'Fixed Assets',
    'Other Assets',
    'Accounts payable (A/P)',
    'Credit Card',
    'Other Current Liabilities',
    'Long Term Liabilities',
    'Equity',
])

// The first trial balance row of an account of a type, from the files themselves.
function trialBalanceRow(isWanted: (type: string) => boolean): string {
    const types = accountTypes()
    const row = dataRows('testdrive-trial-balance.csv').find(cells =>
        isWanted(types.get(cells[0]) ?? '')
    )
    if (!row) throw new Error('no trial balance row of that type')
    return row[0]
}

// The review row (table row or card) whose name is this text.
function reviewRow(page: Page, name: string) {
    return page
        .locator('[data-testid^="qbo-review-row-"]')
        .filter({ has: page.getByText(name, { exact: true }) })
}

function reviewRows(page: Page) {
    return page.locator('[data-testid^="qbo-review-row-"]')
}

async function importCount(page: Page): Promise<number> {
    const button = page.getByTestId('qbo-import-run')
    await expect(button).toContainText(/Import \d+ records/)
    const text = (await button.textContent()) ?? ''
    return Number(text.match(/Import (\d+) records/)?.[1] ?? '0')
}

async function importedCount(page: Page, kind: string): Promise<number> {
    const line = page.getByTestId(`qbo-run-${kind}`)
    await expect(line).toContainText(/\d+ imported/)
    const text = (await line.textContent()) ?? ''
    return Number(text.match(/(\d+) imported/)?.[1] ?? '0')
}

// The PocketBase batch refusal of the second request of a batch.
const BATCH_REFUSAL = {
    status: 400,
    message: 'Batch transaction failed.',
    data: {
        requests: {
            '1': {
                code: 'batch_request_failed',
                response: { status: 400, message: 'The account name is not allowed.', data: {} },
            },
        },
    },
}

// The hand-built full history (tests/fixtures/qbo-cases; server/qbo's
// plan_history_case_test.go holds the same counts).
const HISTORY_FILES = [
    'case-history-accounts.csv',
    'case-history-customers.csv',
    'case-history-vendors.csv',
    'case-history-products.csv',
    'case-history-journal.csv',
    'case-history-inventory-detail.csv',
    'case-history-open-invoices.csv',
    'case-history-unpaid-bills.csv',
    'case-history-trial-balance.csv',
]

// The Ready rows of each kind on the first run (TestCaseHistory_TrialBalanceOfCaseB).
// The two Ready balances rows are QBO hist Sales and QBO hist Rent, the income and
// expenses before the history start; the four balance sheet rows are Skipped "no balance".
const HISTORY_READY: Record<string, number> = {
    accounts: 7,
    customers: 1,
    vendors: 1,
    products: 1,
    balances: 2,
    history: 8,
    'inventory-history': 1,
    'open-invoices': 1,
    'unpaid-bills': 1,
}

// The rows of each history tab that exist already on the second run. The history tab's
// row of 12/05/2026 is after the starting date, so it never exists.
const HISTORY_EXISTING: Record<string, number> = {
    history: 8,
    'inventory-history': 1,
    'open-invoices': 1,
    'unpaid-bills': 1,
}

// The balances rows of the income and expenses entry, Skipped on the second run.
const HISTORY_INCOME_ROWS = ['QBO hist Sales', 'QBO hist Rent']
const INCOME_EXISTS = 'the income and expenses entry exists already'

const HISTORY_KIND_IDS = ['history', 'inventory-history', 'open-invoices', 'unpaid-bills']

// The Files step with "Include history" on and the hand-built set, then the Review step.
async function historyToReview(page: Page): Promise<void> {
    const toggle = page.getByTestId('qbo-include-history')
    await expect(toggle).toHaveAttribute('aria-checked', 'false')
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
    await chooseFiles(page, HISTORY_FILES)
    await expectFilesRead(page, HISTORY_FILES)
    for (const kind of [...HISTORY_KIND_IDS, 'balances']) {
        await expect(page.getByTestId(`qbo-kind-${kind}`)).not.toContainText('No file')
    }
    await page.getByTestId('qbo-starting-date').fill('2026-11-29')
    // The case Journal runs from 2026-11-02 through 2026-11-11 in the period.
    await fillHistoryStart(page, '2026-11-01')
    await continueToReview(page)
}

// The hand-built set of the guard (tests/fixtures/qbo-cases/case-guard-*.csv). Sums,
// measured with LC_ALL=C awk over the data rows, in cents:
// - case-guard-trial-balance.csv: debits 70000, credits 70000 (Checking 70000 Dr, Loan
//   40000 Cr, Owner Equity 30000 Cr).
// - case-guard-journal.csv: debits 40000, credits 40000; Checking nets 0 (the owner's
//   deposit of 200.00 on 11/02, the loan payment of 200.00 on 11/10).
// - case-guard-journal-added.csv: debits 50000, credits 50000; Checking nets 10000 (the
//   same two, and a deposit of 100.00 to Checking from Sales on 11/05).
// So run 1 opens Checking at 700.00 debit, and run 2's files give 600.00: the guard.
const GUARD_TB_CHECKING_CENTS = 70000
const GUARD_TB_DEBIT_CENTS = 70000
const GUARD_TB_CREDIT_CENTS = 70000
const GUARD_JOURNAL_DEBIT_CENTS = 40000
const GUARD_JOURNAL_CREDIT_CENTS = 40000
const GUARD_JOURNAL_CHECKING_NET_CENTS = 0
const GUARD_ADDED_DEBIT_CENTS = 50000
const GUARD_ADDED_CREDIT_CENTS = 50000
const GUARD_ADDED_CHECKING_NET_CENTS = 10000
const GUARD_FILES = [
    'case-guard-accounts.csv',
    'case-guard-trial-balance.csv',
    'case-guard-journal.csv',
]
const GUARD_FILES_ADDED = [
    'case-guard-accounts.csv',
    'case-guard-trial-balance.csv',
    'case-guard-journal-added.csv',
]
const GUARD_BALANCE_ROWS = ['QBO guard Checking', 'QBO guard Loan', 'QBO guard Owner Equity']
// The opening line the planner writes: the Trial Balance less the Journal's net.
const GUARD_CHECKING_OPENING = `opening balance ${(
    (GUARD_TB_CHECKING_CENTS - GUARD_JOURNAL_CHECKING_NET_CENTS) / 100
).toFixed(2)} debit.`
// A tab's text is "<Name>N ready · N skipped · N error": match the whole number.
function tabCount(count: number, word: 'ready' | 'error'): RegExp {
    return new RegExp(`(?<!\\d)${count} ${word}\\b`)
}
const GUARD_DEPOSIT = 'Deposit 9311'
const GUARD_PAYMENT = 'Check 9312'
const GUARD_ADDED = 'Deposit 9313'
const GUARD_KIND_IDS = ['accounts', 'balances', 'history']
const OPENING_LINES_DIFFER =
    'The opening balances in Books do not agree with the files. Void the opening balance entry in Books, then import again.'

// The Files step with "Include history" on, the guard files and the Starting date, then
// the Review step.
async function guardToReview(page: Page, names: string[]): Promise<void> {
    const toggle = page.getByTestId('qbo-include-history')
    await expect(toggle).toHaveAttribute('aria-checked', 'false')
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
    await chooseFiles(page, names)
    await expectFilesRead(page, names)
    await expect(page.getByTestId('qbo-kind-history')).not.toContainText('No file')
    await page.getByTestId('qbo-starting-date').fill('2026-11-29')
    // The guard Journals run from 2026-11-02 through 2026-11-10.
    await fillHistoryStart(page, '2026-11-01')
    await continueToReview(page)
}

// A read-only count of Books journal entries (CLAUDE.md allows a REST read for an
// assertion, never a write).
async function entryCount(page: Page, filter: string): Promise<number> {
    const key = await authStorageKey(page)
    const token = await page.evaluate(
        k => (JSON.parse(localStorage.getItem(k) ?? '{}') as { token?: string }).token ?? '',
        key
    )
    const response = await page.request.get('/api/collections/books_journal_entries/records', {
        params: { filter, perPage: '1' },
        headers: { Authorization: token },
    })
    expect(response.ok(), `read books_journal_entries where ${filter}`).toBe(true)
    return ((await response.json()) as { totalItems: number }).totalItems
}

const LIVE_OPENING_ENTRIES = 'origin = "opening_balance" && status != "void"'
// historyMemoStarter (server/qbo/plan_history.go): every entry of a history import.
const LIVE_IMPORT_ENTRIES = 'memo ~ "QuickBooks%" && status != "void"'
// The one posted income and expenses entry of the full history (memoIncomeF, day before
// the history start 2026-11-01).
const HISTORY_INCOME_ENTRY =
    'memo = "QuickBooks import: income and expenses through 2026-10-31" && status = "posted"'

test.describe('qbo-full-history: run', () => {
    test('imports a full history, and a second run imports nothing', async ({ page }) => {
        await openImport(page)
        await historyToReview(page)

        // Every tab of the nine files shows whole, with its counts.
        for (const [kind, ready] of Object.entries(HISTORY_READY)) {
            const tab = page.getByTestId(`qbo-review-tab-${kind}`)
            await expect(tab).toBeInViewport({ ratio: 1 })
            await expect(tab, kind).toContainText(tabCount(ready, 'ready'))
            await expect(tab, kind).toContainText(tabCount(0, 'error'))
        }
        await expect(page.getByTestId('qbo-review-tab-balances')).toContainText('4 skipped')
        await expect(page.getByTestId('qbo-review-income-switch')).toBeVisible()
        // The case Journal has no time without transactions to warn of.
        await expect(page.getByTestId('qbo-journal-gaps')).toHaveCount(0)
        // The transaction of 12/05/2026 is after the starting date.
        const historyTab = page.getByTestId('qbo-review-tab-history')
        await expect(historyTab).toContainText('1 skipped')
        await historyTab.click()
        await expect(reviewRows(page)).toHaveCount(9)
        await expect(reviewRows(page).filter({ hasText: 'after the starting date' })).toHaveCount(1)

        expect(await importCount(page)).toBeGreaterThan(0)
        await page.getByTestId('qbo-import-run').click()

        await expect(page.getByText('The import is finished', { exact: true })).toBeVisible()
        expect(await importedCount(page, 'history')).toBe(8)
        await expect(page.getByTestId('qbo-run-history')).toContainText('8 imported, 1 skipped')
        for (const kind of ['inventory-history', 'open-invoices', 'unpaid-bills']) {
            expect(await importedCount(page, kind), kind).toBe(1)
        }
        expect(await importedCount(page, 'accounts')).toBe(7)
        // Case b: the income and expenses before the history start, one entry. The run line
        // counts the trial balance rows the entry holds (the group's Done is its Ready
        // rows, plan_balances.go postGroup), not the entries.
        expect(await importedCount(page, 'income-expenses')).toBe(HISTORY_INCOME_ROWS.length)
        expect(await entryCount(page, HISTORY_INCOME_ENTRY)).toBe(1)

        // "Import more files" starts again with the choice off and both columns shown.
        await page.getByTestId('qbo-import-more').click()
        await expect(page.getByTestId('qbo-include-history')).toHaveAttribute(
            'aria-checked',
            'false'
        )
        await expect(page.getByTestId('qbo-history-off')).toBeVisible()
        await expect(page.getByTestId('qbo-history-on')).toBeVisible()
        for (const kind of HISTORY_KIND_IDS) {
            await expect(page.getByTestId(`qbo-kind-${kind}`)).toHaveCount(0)
        }

        // The second run: each record exists and is posted, so no row is Ready. A draft
        // that the first run did not post would be Ready here.
        await historyToReview(page)
        await expect(page.getByTestId('qbo-import-run')).toBeDisabled()
        await expect(
            page.getByText('Nothing to import: every row exists already or has an error.', {
                exact: true,
            })
        ).toBeVisible()
        for (const kind of Object.keys(HISTORY_READY)) {
            const tab = page.getByTestId(`qbo-review-tab-${kind}`)
            await expect(tab, kind).toContainText(tabCount(0, 'ready'))
            await expect(tab, kind).toContainText(tabCount(0, 'error'))
        }
        await expect(page.getByTestId('qbo-journal-gaps')).toHaveCount(0)
        for (const [kind, existing] of Object.entries(HISTORY_EXISTING)) {
            await page.getByTestId(`qbo-review-tab-${kind}`).click()
            const exist = reviewRows(page).filter({ hasText: 'already exists' })
            await expect(exist, kind).toHaveCount(existing)
            await expect(exist.filter({ hasText: 'Skipped' }), kind).toHaveCount(existing)
        }
        // The income and expenses entry of the first run is in Books.
        await page.getByTestId('qbo-review-tab-balances').click()
        for (const name of HISTORY_INCOME_ROWS) {
            const row = reviewRow(page, name)
            await expect(row, name).toContainText('Skipped')
            await expect(row, name).toContainText(INCOME_EXISTS)
        }
    })

    test('a paid QuickBooks invoice and its payment are not open items in Books', async ({
        page,
    }) => {
        await login(page)
        await navigateToPackage(page, 'books')
        // The label of a Books invoice item is "Invoice <number>" (invoices have no prefix in
        // a new book, 2100000001_create_books_settings.js); a detail row reads
        // "<date> · Invoice <n>" and does not match.
        for (const title of ['A/R Aging', 'Statement: Open Items']) {
            await openBooksReport(page, title)
            await pickReportParty(page, 'customers', 'QBO hist Customer')
            await expectOnlyTheBooksDocument(
                page,
                title,
                'QBO hist Customer',
                /^Invoice \S+$/,
                12000
            )
        }
    })

    test('a paid QuickBooks bill and its payment are not open items in Books', async ({ page }) => {
        await login(page)
        await navigateToPackage(page, 'books')
        // The label of a Books bill item in A/P Aging is "<kind label> <item_number>"
        // (agingItemGroup, report_spec_helpers.go:384-387; the kind label of 'bill' is "Bill",
        // report_sources.go:454; the number is be.number, payable_items.go:68).
        await openBooksReport(page, 'A/P Aging')
        await pickReportParty(page, 'vendors', 'QBO hist Vendor')
        await expectOnlyTheBooksDocument(page, 'A/P Aging', 'QBO hist Vendor', /^Bill \S+$/, 8000)
    })

    // Desktop size only: the guard is a server rule, and the phone Review draws the same
    // rows as cards with the code the other review specs run.
    test('a second import while the opening lines differ holds back the new transactions and writes nothing', async ({
        page,
    }) => {
        // Each file balances; the added row moves only Checking, by its own 100.00.
        expect(GUARD_TB_DEBIT_CENTS).toBe(GUARD_TB_CREDIT_CENTS)
        expect(GUARD_JOURNAL_DEBIT_CENTS).toBe(GUARD_JOURNAL_CREDIT_CENTS)
        expect(GUARD_ADDED_DEBIT_CENTS).toBe(GUARD_ADDED_CREDIT_CENTS)
        expect(GUARD_ADDED_DEBIT_CENTS - GUARD_JOURNAL_DEBIT_CENTS).toBe(
            GUARD_ADDED_CHECKING_NET_CENTS - GUARD_JOURNAL_CHECKING_NET_CENTS
        )

        // Run 1 writes the history's own opening balance entry and the two transactions.
        // The opening entry needs the Opening Balance Equity account, which the e2e
        // seed's opening stock already created; the guard accounts file has none.
        await openImport(page)
        await guardToReview(page, GUARD_FILES)
        await expect(page.getByTestId('qbo-review-tab-accounts')).toContainText(
            tabCount(4, 'ready')
        )
        await expect(page.getByTestId('qbo-review-tab-history')).toContainText(tabCount(2, 'ready'))
        for (const kind of GUARD_KIND_IDS) {
            await expect(page.getByTestId(`qbo-review-tab-${kind}`), kind).toContainText(
                tabCount(0, 'error')
            )
        }
        await page.getByTestId('qbo-review-tab-balances').click()
        for (const name of GUARD_BALANCE_ROWS) {
            await expect(reviewRow(page, name), name).toContainText('Ready')
        }
        await expect(reviewRow(page, 'QBO guard Checking')).toContainText(GUARD_CHECKING_OPENING)
        await page.getByTestId('qbo-import-run').click()
        await expect(page.getByText('The import is finished', { exact: true })).toBeVisible()
        expect(await importedCount(page, 'history')).toBe(2)

        const openingCount = await entryCount(page, LIVE_OPENING_ENTRIES)
        expect(openingCount).toBe(1)
        const importCount1 = await entryCount(page, LIVE_IMPORT_ENTRIES)

        // Run 2: the Journal adds a transaction in the period, so the opening lines the
        // files give differ from the entry in Books.
        await page.getByTestId('qbo-import-more').click()
        await guardToReview(page, GUARD_FILES_ADDED)
        for (const kind of GUARD_KIND_IDS) {
            await expect(page.getByTestId(`qbo-review-tab-${kind}`), kind).toContainText(
                tabCount(0, 'ready')
            )
        }
        await expect(page.getByTestId('qbo-import-run')).toBeDisabled()

        await page.getByTestId('qbo-review-tab-balances').click()
        await expect(reviewRows(page)).toHaveCount(GUARD_BALANCE_ROWS.length)
        for (const name of GUARD_BALANCE_ROWS) {
            const row = reviewRow(page, name)
            await expect(row, name).toContainText('Error')
            await expect(row, name).toContainText(OPENING_LINES_DIFFER)
        }

        await page.getByTestId('qbo-review-tab-history').click()
        const added = reviewRow(page, GUARD_ADDED)
        await expect(added).toContainText('Error')
        await expect(added).toContainText(OPENING_LINES_DIFFER)
        for (const name of [GUARD_DEPOSIT, GUARD_PAYMENT]) {
            const row = reviewRow(page, name)
            await expect(row, name).toContainText('Skipped')
            await expect(row, name).toContainText('already exists')
        }

        // Books is unchanged.
        expect(await entryCount(page, LIVE_OPENING_ENTRIES)).toBe(openingCount)
        expect(await entryCount(page, LIVE_IMPORT_ENTRIES)).toBe(importCount1)

        // The later cutover test needs no opening balance entry in Books.
        await voidOpeningBalanceEntry(page)
        expect(await entryCount(page, LIVE_OPENING_ENTRIES)).toBe(0)
    })
})

// The open report holds the party's rows (so "no history item" means something), the one
// open item is the document that Books holds, and no item is a history journal entry.
async function expectOnlyTheBooksDocument(
    page: Page,
    title: string,
    party: string,
    itemLabel: RegExp,
    openCents: number
): Promise<void> {
    const records = await reportCsvRecords(page)
    const total = records[0].indexOf('Total')
    if (total < 0) throw new Error(`${title}: no Total column in ${records[0].join(' | ')}`)
    const recordsWith = (isWanted: (cell: string) => boolean) =>
        records.filter(record => record.some(cell => isWanted(cell.trim())))

    const partyRecords = recordsWith(cell => cell === party)
    expect(partyRecords.length, `${title}: records of ${party}`).toBeGreaterThanOrEqual(1)
    for (const record of partyRecords) {
        expect(csvCents(record[total]), `${title}: Total of ${party}`).toBe(openCents)
    }

    const itemRecords = recordsWith(cell => itemLabel.test(cell))
    expect(itemRecords.length, `${title}: open item records`).toBe(1)
    expect(csvCents(itemRecords[0][total]), `${title}: Total of the open item`).toBe(openCents)

    const historyItems = recordsWith(cell => cell.includes('Journal entry'))
    expect(historyItems, `${title}: history items`).toHaveLength(0)
}

// This test needs no opening balance entry in Books. The guard test voids its own entry at
// its end, but a guard test that fails before that step leaves the entry, and its run can
// write the entry after the test has failed (the run goes on until the page closes). So
// an entry that is in Books is voided here, through the Books screens.
async function voidLeftOpeningEntry(page: Page): Promise<void> {
    const leftover = await entryCount(page, LIVE_OPENING_ENTRIES)
    if (leftover === 0) return
    test.info().annotations.push({
        type: 'leftover-opening-entry',
        description: `${leftover} live opening balance entries were in Books at the start of this test; voiding them`,
    })
    await voidOpeningBalanceEntry(page)
    expect(await entryCount(page, LIVE_OPENING_ENTRIES)).toBe(0)
}

test.describe('qbo-cutover-import: run', () => {
    test('imports the QuickBooks files, and a second run imports nothing', async ({ page }) => {
        const incomeName = trialBalanceRow(type => type === 'Income')
        const assetName = trialBalanceRow(type => ASSET_LIABILITY_EQUITY.has(type))

        await login(page)
        await voidLeftOpeningEntry(page)

        // The date comes from the trial balance.
        await openImportScreen(page)
        await chooseFiles(page, REAL_FILES)
        // The two .xls lists are read into their kinds, not refused.
        await expect(page.getByTestId('qbo-kind-customers')).toContainText(
            'testdrive-customers.xls'
        )
        await expect(page.getByTestId('qbo-kind-vendors')).toContainText('testdrive-vendors.xls')
        await expectFilesRead(page, REAL_FILES)
        await continueToReview(page)

        // Every tab of the seven files shows whole, with no sideways scroll of the tab strip.
        for (const kind of KIND_IDS) {
            await expect(page.getByTestId(`qbo-review-tab-${kind}`)).toBeInViewport({ ratio: 1 })
        }
        await expect(page.getByTestId('qbo-review-notes')).toContainText(OPEN_BALANCES_NOTE)

        // The vendor of the open order comes from the vendors file of the same run.
        await page.getByTestId('qbo-review-tab-purchase-orders').click()
        await expect(reviewRows(page)).toHaveCount(1)
        await expect(reviewRows(page)).toContainText('Ready')

        await page.getByTestId('qbo-review-tab-balances').click()
        const income = reviewRow(page, incomeName)
        await expect(income).toContainText('Ready')
        const incomeSwitch = page.getByTestId('qbo-review-income-switch')
        await incomeSwitch.click()
        await expect(income).toContainText('Skipped')
        await expect(income).toContainText('income and expenses are not brought')
        await incomeSwitch.click()
        await expect(income).toContainText('Ready')
        await expect(income).not.toContainText('income and expenses are not brought')

        const total = await importCount(page)
        expect(total).toBeGreaterThan(0)

        // The first batch is held, so the test sees the run while it is running.
        let release = () => {}
        const held = new Promise<void>(resolve => {
            release = resolve
        })
        let markSent = () => {}
        const sent = new Promise<void>(resolve => {
            markSent = resolve
        })
        let isFirstBatch = true
        await page.route('**/api/batch', async route => {
            if (!isFirstBatch) return route.fallback()
            isFirstBatch = false
            markSent()
            await held
            return route.fallback()
        })
        await page.getByTestId('qbo-import-run').click()
        await sent
        await expect(page.getByTestId('qbo-run-progress')).toBeVisible()
        await expect(page.getByTestId('qbo-run-accounts')).toContainText(/0 of [1-9]\d*/)
        await expect(page.getByTestId('qbo-import-back')).toHaveCount(0)
        await expect(
            page.getByTestId('qbo-import-column').getByRole('button', { name: 'Back', exact: true })
        ).toHaveCount(0)
        const lineIds = await page
            .getByTestId('qbo-run-progress')
            .locator('[data-testid^="qbo-run-"]')
            .evaluateAll(lines => lines.map(line => line.getAttribute('data-testid') ?? ''))
        expect(lineIds.length).toBeGreaterThan(1)
        release()

        // The run writes one kind after the other: each step finishes in turn.
        for (const lineId of lineIds) {
            await expect(page.getByTestId(lineId)).toContainText(/(\d+) of \1$|imported/)
        }
        await expect(page.getByText('The import is finished', { exact: true })).toBeVisible()
        for (const kind of ['accounts', 'customers', 'vendors', 'purchase-orders']) {
            expect(await importedCount(page, kind), kind).toBeGreaterThan(0)
        }
        await expect(page.getByTestId('qbo-open-books')).toBeVisible()

        await page.getByTestId('qbo-import-more').click()
        for (const kind of KIND_IDS) {
            await expect(page.getByTestId(`qbo-kind-${kind}`)).toContainText('No file')
        }
        await expect(page.getByTestId('qbo-starting-date')).toHaveValue('')

        await chooseFiles(page, REAL_FILES)
        await expectFilesRead(page, REAL_FILES)
        await expect(page.getByTestId('qbo-starting-date')).toHaveValue('2026-12-02')
        await continueToReview(page)

        await expect(page.getByTestId('qbo-import-run')).toBeDisabled()
        await expect(
            page.getByText('Nothing to import: every row exists already or has an error.', {
                exact: true,
            })
        ).toBeVisible()
        for (const kind of ['accounts', 'customers', 'vendors', 'purchase-orders']) {
            await expect(page.getByTestId(`qbo-review-tab-${kind}`)).toContainText('0 ready')
        }
        await page.getByTestId('qbo-review-tab-purchase-orders').click()
        await expect(reviewRows(page)).toHaveCount(1)
        await expect(reviewRows(page)).toContainText('Skipped')
        await expect(reviewRows(page)).toContainText('already exists')
        await page.getByTestId('qbo-review-tab-balances').click()
        const asset = reviewRow(page, assetName)
        await expect(asset).toContainText('Skipped')
        await expect(asset).toContainText('Books has opening balances already')
        await expect(page.getByTestId('qbo-review-notes')).toContainText(
            'Opening balances exist in Books (as of 2026-12-02). The import leaves them.'
        )
    })

    test('a refused write stops the run and names the row', async ({ page }) => {
        await toReview(page, ['case-stop-accounts.csv'], '2026-11-29')
        await expect(page.getByTestId('qbo-review-tab-accounts')).toContainText('3 ready')
        await page.route('**/api/batch', route =>
            route.fulfill({
                status: 400,
                contentType: 'application/json',
                body: JSON.stringify(BATCH_REFUSAL),
            })
        )
        await page.getByTestId('qbo-import-run').click()

        // The second Ready row of the file: QBO case stop B, on line 6.
        const stopped = page.getByTestId('qbo-run-stopped')
        await expect(stopped).toContainText(
            'Chart of accounts row 6 (QBO case stop B): The account name is not allowed.'
        )
        await expect(stopped).toContainText('0 records were imported before this row.')
        await expect(stopped).toContainText(
            'Fix the file, then import again: rows that exist are skipped.'
        )

        await page.getByTestId('qbo-import-back-review').click()
        // Nothing was stored, so every row is Ready again.
        await expect(page.getByTestId('qbo-review-tab-accounts')).toContainText('3 ready')
    })

    test('a lost answer stops the run and says to import again', async ({ page }) => {
        await toReview(page, ['case-stop-accounts.csv'], '2026-11-29')
        await expect(page.getByTestId('qbo-review-tab-accounts')).toContainText('3 ready')
        await page.route('**/api/batch', route => route.abort('connectionfailed'))
        await page.getByTestId('qbo-import-run').click()

        // The first write of the group: QBO case stop A, on line 5.
        const stopped = page.getByTestId('qbo-run-stopped')
        await expect(stopped).toContainText(
            'The connection failed at Chart of accounts row 5. Import again: rows that exist are skipped.'
        )
        await expect(page.getByTestId('qbo-import-back-review')).toBeVisible()
        await expect(page.getByTestId('qbo-import-more')).toHaveCount(0)
    })

    test('after a lost answer that the server stored, the review skips the stored rows', async ({
        page,
    }) => {
        // No realtime, so the stored rows can reach the screen only by a read.
        await page.route('**/api/realtime*', route => route.abort())
        await toReview(page, ['case-lost-accounts.csv'], '2026-11-29')
        await expect(page.getByTestId('qbo-review-tab-accounts')).toContainText('2 ready')
        // The server commits the batch, then its answer is lost.
        await page.route('**/api/batch', async route => {
            await route.fetch()
            await route.abort('connectionfailed')
        })
        await page.getByTestId('qbo-import-run').click()

        const stopped = page.getByTestId('qbo-run-stopped')
        await expect(stopped).toContainText(
            'The connection failed at Chart of accounts row 5. Import again: rows that exist are skipped.'
        )

        await page.getByTestId('qbo-import-back-review').click()
        const accountsTab = page.getByTestId('qbo-review-tab-accounts')
        await expect(accountsTab).toContainText('0 ready')
        await expect(accountsTab).toContainText('2 skipped')
        await expect(reviewRow(page, 'QBO case lost A')).toContainText('Skipped')
        await expect(reviewRow(page, 'QBO case lost B')).toContainText('Skipped')
    })
})
