import { expect, type Locator, type Page, test } from '@playwright/test'
import {
    chooseFiles,
    continueToReview,
    expectFilesRead,
    expectNoSidewaysScroll,
    fillHistoryStart,
    openImport,
} from './qbo-helpers'

// The "Include history" choice of the Files step and what it changes on the screen. No
// test here stores a Books record: each one stops before the Import step. The one test
// that stores a full history is in qbo-cutover-import-run.spec.ts, because it must run
// before the cutover's opening balance entry is in Books.

// The comparison of the two choices (full history spec 10.1), word for word.
const OFF_TITLE = 'Off: start from the starting date'
const OFF_POINTS = [
    'Balances come from the Trial Balance, as of the starting date.',
    'Accounts receivable and Accounts payable come in as one total each. There are no open invoices or bills to collect or pay.',
    'Open purchase orders and stock on hand come in.',
    'Books has no transactions before the starting date. Reports for earlier periods are empty.',
    'You export fewer files.',
]
const ON_TITLE = 'On: bring the full history'
const ON_POINTS = [
    'Every QuickBooks transaction from the history start through the starting date comes in as a posted journal entry. Reports for that period match QuickBooks.',
    'Balances, stock and open amounts at the history start are worked out from the reports of the starting date.',
    "Stock comes in with its history, at QuickBooks' costs.",
    'Open invoices and unpaid bills come in as documents that you can collect and pay.',
    'You export four more reports: Journal, Inventory Valuation Detail, A/R Aging Detail, A/P Aging Detail.',
    'Books must have no opening balances yet.',
]
const CLOSING =
    'Choose Off for a clean start. Choose On to keep the full ledger and to continue to collect and pay.'

const HISTORY_KINDS = [
    { id: 'history', name: 'History', exportName: 'Journal report, All Dates' },
    {
        id: 'inventory-history',
        name: 'Inventory history',
        exportName: 'Inventory Valuation Detail report, All Dates',
    },
    {
        id: 'open-invoices',
        name: 'A/R Aging Detail',
        exportName: 'A/R Aging Detail report, as of the starting date',
    },
    {
        id: 'unpaid-bills',
        name: 'A/P Aging Detail',
        exportName: 'A/P Aging Detail report, as of the starting date',
    },
]

function kindBlock(page: Page, kind: string) {
    return page.getByTestId(`qbo-kind-${kind}`)
}

function reviewRows(page: Page) {
    return page.locator('[data-testid^="qbo-review-row-"]')
}

// Both columns and the closing sentence show, whatever the choice is.
async function expectComparison(page: Page) {
    const compare = page.getByTestId('qbo-history-compare')
    const off = page.getByTestId('qbo-history-off')
    const on = page.getByTestId('qbo-history-on')
    await expect(off.getByText(OFF_TITLE, { exact: true })).toBeVisible()
    for (const point of OFF_POINTS) await expect(off.getByText(point)).toBeVisible()
    await expect(on.getByText(ON_TITLE, { exact: true })).toBeVisible()
    for (const point of ON_POINTS) await expect(on.getByText(point)).toBeVisible()
    await expect(compare.getByText(CLOSING, { exact: true })).toBeVisible()
}

// The top and bottom of an element, read again until it is laid out.
async function edgesOf(locator: Locator) {
    const box = await locator.boundingBox()
    if (!box) return null
    return { top: box.y, bottom: box.y + box.height }
}

async function isAbove(upper: Locator, lower: Locator): Promise<boolean> {
    const [upperEdges, lowerEdges] = [await edgesOf(upper), await edgesOf(lower)]
    if (!upperEdges || !lowerEdges) return false
    return upperEdges.bottom <= lowerEdges.top
}

// The left edge of an element, read again until it is laid out.
async function leftOf(locator: Locator): Promise<number | null> {
    const box = await locator.boundingBox()
    return box ? box.x : null
}

async function topOf(locator: Locator): Promise<number | null> {
    const edges = await edgesOf(locator)
    return edges ? Math.round(edges.top) : null
}

async function isLeftOf(left: Locator, right: Locator): Promise<boolean> {
    const [leftX, rightX] = [await leftOf(left), await leftOf(right)]
    if (leftX === null || rightX === null) return false
    return leftX < rightX
}

test.describe('qbo-full-history: the choice', () => {
    test('the Files step compares the two choices, and the switch shows the four history kinds', async ({
        page,
    }) => {
        await openImport(page)
        const toggle = page.getByTestId('qbo-include-history')
        await expect(toggle).toHaveAttribute('aria-checked', 'false')
        await expectComparison(page)
        // At desktop width the two columns sit side by side.
        const off = page.getByTestId('qbo-history-off')
        const on = page.getByTestId('qbo-history-on')
        await expect.poll(() => topOf(off)).not.toBeNull()
        await expect.poll(async () => (await topOf(off)) === (await topOf(on))).toBe(true)
        await expect.poll(() => isLeftOf(off, on)).toBe(true)
        for (const kind of HISTORY_KINDS) await expect(kindBlock(page, kind.id)).toHaveCount(0)

        await toggle.click()
        await expect(toggle).toHaveAttribute('aria-checked', 'true')
        for (const kind of HISTORY_KINDS) {
            const block = kindBlock(page, kind.id)
            await expect(block).toContainText(kind.name)
            await expect(block).toContainText(kind.exportName)
            await expect(block).toContainText('No file')
        }
        await expect(kindBlock(page, 'accounts')).toBeVisible()
        // Both columns stay: the comparison is not only the current choice.
        await expectComparison(page)

        // The help icon opens the full text.
        await page
            .getByTestId('qbo-history-help')
            .getByRole('button', { name: 'Open help' })
            .click()
        await expect(page.getByText('Include history: on or off', { exact: true })).toBeVisible()
        await expect(page.getByText('With On, the Journal report is required.')).toBeVisible()
        await page.keyboard.press('Escape')
        await expect(page.getByText('Include history: on or off', { exact: true })).toBeHidden()

        await toggle.click()
        await expect(toggle).toHaveAttribute('aria-checked', 'false')
        for (const kind of HISTORY_KINDS) await expect(kindBlock(page, kind.id)).toHaveCount(0)
    })

    test('on a phone the comparison stacks and nothing scrolls sideways', async ({ page }) => {
        await openImport(page)
        await page.setViewportSize({ width: 390, height: 844 })
        await expectComparison(page)
        const off = page.getByTestId('qbo-history-off')
        const on = page.getByTestId('qbo-history-on')
        await expect.poll(() => isAbove(off, on)).toBe(true)
        await expectNoSidewaysScroll(page)

        await page.getByTestId('qbo-include-history').click()
        await expect(kindBlock(page, 'history')).toContainText('No file')
        await expect(kindBlock(page, 'unpaid-bills')).toContainText('No file')
        // One block in a row on a phone.
        await expect
            .poll(() => isAbove(kindBlock(page, 'history'), kindBlock(page, 'inventory-history')))
            .toBe(true)
        await expectComparison(page)
        await expectNoSidewaysScroll(page)
    })

    test('a history file with the choice off shows in its block and its rows are skipped', async ({
        page,
    }) => {
        await openImport(page)
        await expect(page.getByTestId('qbo-include-history')).toHaveAttribute(
            'aria-checked',
            'false'
        )
        await chooseFiles(page, ['testdrive-journal.csv'])
        await expectFilesRead(page, ['testdrive-journal.csv'])
        // The file is not hidden: its block shows though the choice is off.
        await expect(kindBlock(page, 'history')).toContainText('testdrive-journal.csv')
        await expect(kindBlock(page, 'inventory-history')).toHaveCount(0)

        await page.getByTestId('qbo-starting-date').fill('2026-12-02')
        await continueToReview(page)
        const tab = page.getByTestId('qbo-review-tab-history')
        await expect(tab).toContainText('History')
        await expect(tab).toContainText('0 ready')
        await expect(tab).toContainText('0 error')
        await expect(reviewRows(page).first()).toContainText('Skipped')
        await expect(reviewRows(page).first()).toContainText('Include history is off')
        await expect(page.getByTestId('qbo-import-run')).toBeDisabled()
    })

    test('Include history without a Journal file says so in the notes', async ({ page }) => {
        await openImport(page)
        await page.getByTestId('qbo-include-history').click()
        await chooseFiles(page, ['testdrive-accounts.csv'])
        await expectFilesRead(page, ['testdrive-accounts.csv'])
        await page.getByTestId('qbo-starting-date').fill('2026-12-02')
        await fillHistoryStart(page, '2026-11-01')
        await continueToReview(page)

        await expect(page.getByTestId('qbo-review-notes')).toContainText(
            'Include history is on and there is no Journal file. Add the Journal report (All Dates), or turn Include history off.'
        )
        // The file that is there is still planned.
        await expect(page.getByTestId('qbo-review-tab-accounts')).toBeVisible()
        await expect(page.locator('[data-testid^="qbo-review-tab-"]')).toHaveCount(1)
    })

    test('on a phone the history rows are cards', async ({ page }) => {
        await openImport(page)
        await page.getByTestId('qbo-include-history').click()
        const files = [
            'testdrive-accounts.csv',
            'testdrive-journal.csv',
            'testdrive-ar-aging-detail.csv',
            'testdrive-ap-aging-detail.csv',
        ]
        await chooseFiles(page, files)
        await expectFilesRead(page, files)
        // Every transaction of the Journal file is after this day, so each of its rows is
        // Skipped with one reason, whatever Books holds. The date is deliberately early, not
        // the file's as-of day: the aging rows then become row Errors, which this test does not assert.
        await page.getByTestId('qbo-starting-date').fill('2001-01-01')
        await fillHistoryStart(page, '2001-01-01')
        await continueToReview(page)
        const historyTab = page.getByTestId('qbo-review-tab-history')
        await expect(historyTab).toBeVisible()
        await page.setViewportSize({ width: 390, height: 844 })

        // Every tab shows whole: the tabs wrap, and the strip does not scroll sideways.
        await expect(historyTab).toBeInViewport({ ratio: 1 })
        await expect(page.getByTestId('qbo-review-tab-accounts')).toBeInViewport({ ratio: 1 })
        await expect(historyTab).toContainText('0 ready')
        await historyTab.click()
        await expect(page.getByTestId('qbo-review-cards')).toBeVisible()
        await expect(page.getByTestId('qbo-review-table')).toHaveCount(0)

        await page.getByTestId('qbo-review-filter-skipped').click()
        const card = reviewRows(page).first()
        await expect(card).toContainText('Skipped')
        await expect(card).toContainText('after the starting date')
        await expect(card).toContainText('Row')
        await expectNoSidewaysScroll(page)
    })
})
