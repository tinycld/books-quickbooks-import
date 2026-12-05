import { expect, type Locator, type Page, test } from '@playwright/test'
import {
    chooseFiles,
    chooseSource,
    continueToReview,
    expectCurrentStep,
    expectFilesRead,
    expectNoSidewaysScroll,
    filePath,
    fillHistoryStart,
    openImport,
    sourceRadio,
} from './qbo-helpers'

// The QuickBooks Desktop parts of the import screen. No test here stores a Books record:
// each one stops at the Review step at the latest. One e2e database holds one opening
// balance entry, which the Online cutover run stores and asserts.

const DESKTOP_BLOCKS = [
    { id: 'lists', exportName: 'File → Utilities → Export → Lists to IIF Files' },
    {
        id: 'inventory',
        exportName: 'Inventory Valuation Summary report, as of the starting date',
    },
    {
        id: 'balances',
        exportName: 'Trial Balance report, as of the starting date, accrual basis',
    },
    { id: 'purchase-orders', exportName: 'Open Purchase Orders Detail report, all dates' },
]

const DESKTOP_HISTORY_KINDS = [
    {
        id: 'history',
        exportName:
            'Journal report, from the history start through the starting date, in one file or more',
    },
    { id: 'inventory-history', exportName: 'Inventory Valuation Detail report, all dates' },
    { id: 'open-invoices', exportName: 'A/R Aging Detail report, as of the starting date' },
    { id: 'unpaid-bills', exportName: 'A/P Aging Detail report, as of the starting date' },
]

// The four lists that Desktop exports in one IIF file, so they have no block of their own.
const ONLINE_LIST_KINDS = ['accounts', 'customers', 'vendors', 'products']

function kindBlock(page: Page, kind: string) {
    return page.getByTestId(`qbo-kind-${kind}`)
}

async function heightOf(locator: Locator): Promise<number | null> {
    const box = await locator.boundingBox()
    return box ? box.height : null
}

async function isAbove(upper: Locator, lower: Locator): Promise<boolean> {
    const [upperBox, lowerBox] = [await upper.boundingBox(), await lower.boundingBox()]
    if (!upperBox || !lowerBox) return false
    return upperBox.y + upperBox.height <= lowerBox.y
}

test.describe('desktop-import: the Source choice', () => {
    test('the Source choice sets the blocks and their exports', async ({ page }) => {
        await openImport(page)
        await expect(sourceRadio(page, 'QuickBooks Online')).toHaveAttribute('aria-checked', 'true')
        await expect(kindBlock(page, 'accounts')).toBeVisible()
        await expect(kindBlock(page, 'lists')).toHaveCount(0)

        await chooseSource(page, 'QuickBooks Desktop')
        for (const kind of DESKTOP_BLOCKS) {
            const block = kindBlock(page, kind.id)
            await expect(block).toBeVisible()
            await expect(block).toContainText(kind.exportName)
        }
        for (const id of ONLINE_LIST_KINDS) await expect(kindBlock(page, id)).toHaveCount(0)

        const toggle = page.getByTestId('qbo-include-history')
        await toggle.click()
        await expect(toggle).toHaveAttribute('aria-checked', 'true')
        for (const kind of DESKTOP_HISTORY_KINDS) {
            await expect(kindBlock(page, kind.id)).toContainText(kind.exportName)
        }

        await chooseSource(page, 'QuickBooks Online')
        await expect(kindBlock(page, 'history')).toContainText('Journal report, All Dates')
    })

    test('a file of the other product turns the Source choice', async ({ page }) => {
        await openImport(page)
        await expect(sourceRadio(page, 'QuickBooks Online')).toHaveAttribute('aria-checked', 'true')

        await chooseFiles(page, ['desktop-lists.iif'])
        await expectFilesRead(page, ['desktop-lists.iif'])
        await expect(sourceRadio(page, 'QuickBooks Desktop')).toHaveAttribute(
            'aria-checked',
            'true'
        )
        await expect(kindBlock(page, 'lists')).toContainText('desktop-lists.iif')

        await chooseFiles(page, ['testdrive-accounts.csv'])
        await expectFilesRead(page, ['testdrive-accounts.csv'])
        await expect(sourceRadio(page, 'QuickBooks Online')).toHaveAttribute('aria-checked', 'true')
        await expect(kindBlock(page, 'accounts')).toContainText('testdrive-accounts.csv')
        // The lists block holds a file, so it stays in the Online blocks.
        await expect(kindBlock(page, 'lists')).toContainText('desktop-lists.iif')
    })

    test('on a phone the Source choice fits', async ({ page }) => {
        await openImport(page)
        await page.setViewportSize({ width: 390, height: 844 })
        for (const name of ['QuickBooks Online', 'QuickBooks Desktop'] as const) {
            const radio = sourceRadio(page, name)
            await expect(radio).toBeInViewport({ ratio: 1 })
            await expect.poll(() => heightOf(radio)).toBeGreaterThanOrEqual(44)
        }
        await expectNoSidewaysScroll(page)

        await chooseSource(page, 'QuickBooks Desktop')
        // One block in a row on a phone.
        await expect
            .poll(() => isAbove(kindBlock(page, 'lists'), kindBlock(page, 'inventory')))
            .toBe(true)
    })
})

// The counts of desktop-lists.iif (server/api TestInspect_Lists), spec 9.2 word for word.
const LISTS_COUNTS = '237 accounts, 884 customers, 1,033 vendors, 161 items'

// The constraints line of the upload area, word for word.
const UPLOAD_LINE =
    'CSV, Excel or IIF (.csv, .xlsx, .xls, .iif). Add them all at once: the import tells them apart.'

// The four files of a Desktop cutover (server/qbo plan_desktop_cutover_test.go).
const DESKTOP_CUTOVER_FILES = [
    'desktop-lists.iif',
    'desktop-trial-balance.csv',
    'desktop-inventory-valuation.csv',
    'desktop-open-po.csv',
]

// The as-of day of desktop-trial-balance.csv (its inspect golden).
const DESKTOP_TRIAL_BALANCE_DAY = '2026-11-30'

// The rows of each list in the plan of the four files (desktop-cutover.plan.json). The
// count of rows does not hang on what Books holds; the statuses do.
const DESKTOP_LIST_ROWS = [
    { kind: 'accounts', rows: 237 },
    { kind: 'customers', rows: 884 },
    { kind: 'vendors', rows: 1033 },
    { kind: 'products', rows: 161 },
]

// The tabs of the Review step of a Desktop cutover.
const DESKTOP_REVIEW_TABS = [
    'accounts',
    'customers',
    'vendors',
    'products',
    'inventory',
    'balances',
    'purchase-orders',
]

// The rows of a Review tab: ready + skipped + error of its counts line.
async function tabRows(page: Page, kind: string): Promise<number> {
    const text = await page.getByTestId(`qbo-review-tab-${kind}`).innerText()
    const match = /(\d+) ready · (\d+) skipped · (\d+) error/.exec(text)
    if (!match) throw new Error(`no counts in the ${kind} tab: "${text}"`)
    return Number(match[1]) + Number(match[2]) + Number(match[3])
}

test.describe('desktop-import: the Lists file', () => {
    test('the Lists block names the file and the counts of its lists', async ({ page }) => {
        await openImport(page)
        const [chooser] = await Promise.all([
            page.waitForEvent('filechooser'),
            page.getByTestId('qbo-import-choose').click(),
        ])
        // Spec 9.3, web: the file input offers IIF files.
        await expect
            .poll(async () => (await chooser.element().getAttribute('accept')) ?? '')
            .toContain('.iif')
        await expect(page.getByTestId('qbo-import-drop')).toContainText(UPLOAD_LINE)

        await chooser.setFiles(filePath('desktop-lists.iif'))
        await expectFilesRead(page, ['desktop-lists.iif'])
        await expect(kindBlock(page, 'lists')).toContainText('desktop-lists.iif')
        await expect(page.getByTestId('qbo-kind-lists-counts')).toHaveText(LISTS_COUNTS)
    })

    test('a Desktop cutover plans the lists under their four kinds', async ({ page }) => {
        await openImport(page)
        await chooseFiles(page, DESKTOP_CUTOVER_FILES)
        await expectFilesRead(page, DESKTOP_CUTOVER_FILES)
        await expect(page.getByTestId('qbo-starting-date')).toHaveValue(DESKTOP_TRIAL_BALANCE_DAY)

        await page.getByTestId('qbo-import-continue').click()
        await expectCurrentStep(page, 'Map columns')
        await expect(page.getByTestId('qbo-map-balances')).toBeVisible()
        await expect(page.getByTestId('qbo-map-lists')).toHaveCount(0)

        await page.getByTestId('qbo-import-continue').click()
        await expectCurrentStep(page, 'Review')
        for (const kind of DESKTOP_REVIEW_TABS) {
            await expect(page.getByTestId(`qbo-review-tab-${kind}`)).toBeVisible()
        }
        await expect(page.getByTestId('qbo-review-tab-lists')).toHaveCount(0)
        for (const list of DESKTOP_LIST_ROWS) {
            await expect.poll(() => tabRows(page, list.kind)).toBe(list.rows)
        }
    })

    test('on a phone the Lists block shows its counts', async ({ page }) => {
        await openImport(page)
        await chooseFiles(page, ['desktop-lists.iif'])
        await expectFilesRead(page, ['desktop-lists.iif'])
        await page.setViewportSize({ width: 390, height: 844 })
        const counts = page.getByTestId('qbo-kind-lists-counts')
        await counts.scrollIntoViewIfNeeded()
        await expect(counts).toBeInViewport({ ratio: 1 })
        await expect(counts).toHaveText(LISTS_COUNTS)
        await expectNoSidewaysScroll(page)
    })
})

// The two halves of qbd-cases/case-journal.csv, with the days and the rows that the inspect
// reads (server/qbo TestInspect_JournalDates).
const JOURNAL_PART_1 = {
    name: 'case-journal-part-1.csv',
    first: '2026-03-05',
    line: '2026-03-05 to 2026-03-10 · 5 rows',
}
const JOURNAL_PART_2 = {
    name: 'case-journal-part-2.csv',
    last: '2026-03-20',
    line: '2026-03-12 to 2026-03-20 · 6 rows',
}

// Spec 9.8 word for word.
const DESKTOP_JOURNAL_NOTE =
    'QuickBooks Desktop cuts a report export at 32,768 rows and gives no warning. For a long Journal, export one file for each year and add all the files.'

const DESKTOP_JOURNAL_TOPIC = 'QuickBooks Desktop: a long Journal in more than one file'

async function desktopWithHistory(page: Page): Promise<void> {
    await openImport(page)
    await chooseSource(page, 'QuickBooks Desktop')
    const toggle = page.getByTestId('qbo-include-history')
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
}

// Part 2 first, so the order of adding is not the order of the dates.
async function addJournalHalves(page: Page): Promise<void> {
    await chooseFiles(page, [JOURNAL_PART_2.name])
    await expectFilesRead(page, [JOURNAL_PART_2.name])
    await chooseFiles(page, [JOURNAL_PART_1.name])
    await expectFilesRead(page, [JOURNAL_PART_1.name])
}

function historyFile(page: Page, index: number) {
    return page.getByTestId(`qbo-history-file-${index}`)
}

// The Review rows of one file of a kind with more than one file.
function rowsOfFile(page: Page, name: string) {
    return page.locator(`[data-testid^="qbo-review-row-${name}-"]`)
}

test.describe('desktop-import: the Journal files', () => {
    test('two Journal files show in the History block with their dates and row counts', async ({
        page,
    }) => {
        await desktopWithHistory(page)
        await addJournalHalves(page)
        await expect(historyFile(page, 0)).toContainText(JOURNAL_PART_1.name)
        await expect(historyFile(page, 0)).toContainText(JOURNAL_PART_1.line)
        await expect(historyFile(page, 1)).toContainText(JOURNAL_PART_2.name)
        await expect(historyFile(page, 1)).toContainText(JOURNAL_PART_2.line)

        await fillHistoryStart(page, JOURNAL_PART_1.first)
        await page.getByTestId('qbo-starting-date').fill(JOURNAL_PART_2.last)
        await page.getByTestId('qbo-import-continue').click()
        await expectCurrentStep(page, 'Map columns')
        // The keys are given in the order of adding.
        await expect(page.getByTestId('qbo-map-history-1')).toContainText(JOURNAL_PART_2.name)
        await expect(page.getByTestId('qbo-map-history-2')).toContainText(JOURNAL_PART_1.name)

        await page.getByTestId('qbo-import-back').click()
        await expectCurrentStep(page, 'Files')
        await page.getByTestId('qbo-history-file-0-remove').click()
        await expect(historyFile(page, 0)).toContainText(JOURNAL_PART_2.name)
        await expect(historyFile(page, 1)).toHaveCount(0)
    })

    test('on a phone the Journal files of the History block fit', async ({ page }) => {
        await desktopWithHistory(page)
        await addJournalHalves(page)
        await page.setViewportSize({ width: 390, height: 844 })
        for (const index of [0, 1]) {
            const row = historyFile(page, index)
            await row.scrollIntoViewIfNeeded()
            await expect(row).toBeInViewport()
            const remove = page.getByTestId(`qbo-history-file-${index}-remove`)
            await expect.poll(() => heightOf(remove)).toBeGreaterThanOrEqual(44)
        }
        await expectNoSidewaysScroll(page)
    })

    test('the Desktop Journal note shows in the History block with Source Desktop', async ({
        page,
    }) => {
        await desktopWithHistory(page)
        const note = kindBlock(page, 'history').getByTestId('qbo-desktop-journal-note')
        await expect(note).toContainText(DESKTOP_JOURNAL_NOTE)

        await note
            .getByTestId('qbo-desktop-journal-help')
            .getByRole('button', { name: 'Open help' })
            .click()
        await expect(page.getByText(DESKTOP_JOURNAL_TOPIC, { exact: true })).toBeVisible()
        await page.keyboard.press('Escape')
        await expect(page.getByText(DESKTOP_JOURNAL_TOPIC, { exact: true })).toBeHidden()

        await chooseSource(page, 'QuickBooks Online')
        await expect(kindBlock(page, 'history')).toBeVisible()
        await expect(page.getByTestId('qbo-desktop-journal-note')).toHaveCount(0)
    })

    test('each history row names its file', async ({ page }) => {
        await desktopWithHistory(page)
        await addJournalHalves(page)
        await fillHistoryStart(page, JOURNAL_PART_1.first)
        await page.getByTestId('qbo-starting-date').fill(JOURNAL_PART_2.last)
        await continueToReview(page)
        await page.getByTestId('qbo-review-tab-history').click()

        // Statuses are not asserted: with no lists file the transactions are Errors.
        for (const name of [JOURNAL_PART_1.name, JOURNAL_PART_2.name]) {
            const rows = rowsOfFile(page, name)
            await expect.poll(() => rows.count()).toBeGreaterThanOrEqual(1)
            await expect(rows.first()).toContainText(name)
        }

        await page.setViewportSize({ width: 390, height: 844 })
        await expect(page.getByTestId('qbo-review-cards')).toBeVisible()
        await expect(rowsOfFile(page, JOURNAL_PART_1.name).first()).toContainText(
            /Row \d+ of case-journal-part-1\.csv/
        )
    })

    test('on a phone the Desktop Journal note shows', async ({ page }) => {
        await openImport(page)
        await page.setViewportSize({ width: 390, height: 844 })
        await chooseSource(page, 'QuickBooks Desktop')
        const toggle = page.getByTestId('qbo-include-history')
        await toggle.click()
        await expect(toggle).toHaveAttribute('aria-checked', 'true')
        const note = page.getByTestId('qbo-desktop-journal-note')
        await note.scrollIntoViewIfNeeded()
        await expect(note).toBeInViewport({ ratio: 1 })
        await expect(note.getByText(DESKTOP_JOURNAL_NOTE, { exact: true })).toBeVisible()
        await expectNoSidewaysScroll(page)
    })
})

// testdrive-journal.csv runs from 2026-06-25 to 2026-12-03 (part 1b Task 8d), so a
// history start of 2026-01-01 leaves one time with no transactions before it. No test
// stores the rows of case-stop-accounts.csv, so they are Ready and Import has records.
const GAP_FILES = ['case-stop-accounts.csv', 'testdrive-journal.csv']
const GAP_TEXT =
    'No transactions from 2026-01-01 to 2026-06-24. If a Journal file is missing, add it. If the company had no transactions then, confirm.'
const GAPS_HINT = 'Confirm the times with no transactions, or add the missing Journal file.'

async function addGapFiles(page: Page): Promise<void> {
    const toggle = page.getByTestId('qbo-include-history')
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
    await chooseFiles(page, GAP_FILES)
    await expectFilesRead(page, GAP_FILES)
    await page.getByTestId('qbo-starting-date').fill('2026-12-02')
    await fillHistoryStart(page, '2026-01-01')
}

function footerText(page: Page, text: string) {
    return page.getByTestId('qbo-import-screen').getByText(text, { exact: true })
}

// Import is held while the switch is off, and a press on the switch frees it.
async function expectGapGate(page: Page): Promise<void> {
    const confirm = page.getByTestId('qbo-journal-gaps-confirm')
    const importButton = page.getByTestId('qbo-import-run')
    await expect(confirm).not.toBeChecked()
    await expect(importButton).toBeDisabled()
    await expect(footerText(page, GAPS_HINT)).toBeVisible()
    await confirm.click()
    await expect(confirm).toBeChecked()
    await expect(importButton).toBeEnabled()
}

test.describe('desktop-import: the Journal warnings', () => {
    test('a Journal warning holds Import until the switch is on', async ({ page }) => {
        await openImport(page)
        await addGapFiles(page)
        await continueToReview(page)
        await expect(page.getByTestId('qbo-journal-gap-0')).toHaveText(GAP_TEXT)
        await expect(page.getByTestId('qbo-journal-gap-1')).toHaveCount(0)
        await expectGapGate(page)

        // A new plan turns the switch off.
        await page.getByTestId('qbo-import-back').click()
        await expectCurrentStep(page, 'Map columns')
        await page.getByTestId('qbo-import-continue').click()
        await expectCurrentStep(page, 'Review')
        await expect(page.getByTestId('qbo-journal-gaps-confirm')).not.toBeChecked()
        await expect(page.getByTestId('qbo-import-run')).toBeDisabled()
    })

    test('on a phone the Journal warning and its switch fit', async ({ page }) => {
        await openImport(page)
        await addGapFiles(page)
        await page.setViewportSize({ width: 390, height: 844 })
        // On a phone the step row says "Map", not "Map columns".
        await page.getByTestId('qbo-import-continue').click()
        await expectCurrentStep(page, 'Map')
        await page.getByTestId('qbo-import-continue').click()
        await expectCurrentStep(page, 'Review')

        const gap = page.getByTestId('qbo-journal-gap-0')
        await gap.scrollIntoViewIfNeeded()
        await expect(gap).toBeVisible()
        await expect(gap).toHaveText(GAP_TEXT)
        const confirm = page.getByTestId('qbo-journal-gaps-confirm')
        await confirm.scrollIntoViewIfNeeded()
        await expect(confirm).toBeVisible()
        const confirmRow = page.getByTestId('qbo-journal-gaps-confirm-row')
        await expect.poll(() => heightOf(confirmRow)).toBeGreaterThanOrEqual(44)
        await expectGapGate(page)
        await expectNoSidewaysScroll(page)
    })
})
