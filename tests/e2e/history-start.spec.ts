import { expect, type Locator, type Page, test } from '@playwright/test'
import {
    chooseFiles,
    continueToReview,
    expectFilesRead,
    expectNoSidewaysScroll,
    fillHistoryStart,
    openImport,
} from './qbo-helpers'

// The History start field of the Files step (spec 9.5, 10.1.1). No test here stores a
// Books record: each one stops before the Import step. case-stop-accounts.csv is only
// planned here, never imported.

const HISTORY_START_LINE =
    'Transactions from this day through the starting date come in. Balances, stock and open amounts at this day are worked out from the reports.'
const HINT = 'Enter the history start.'
const AFTER_TEXT = 'The history start 2026-12-01 is after the starting date 2026-11-29.'
const STOP_FILE = 'case-stop-accounts.csv'

// The hand-built full history (tests/fixtures/qbo-cases), with no Trial Balance file.
const HISTORY_FILES = [
    'case-history-accounts.csv',
    'case-history-customers.csv',
    'case-history-vendors.csv',
    'case-history-products.csv',
    'case-history-journal.csv',
    'case-history-inventory-detail.csv',
    'case-history-open-invoices.csv',
    'case-history-unpaid-bills.csv',
]

// The transactions of case-history-journal.csv before 2026-11-05: 9001 (11/02), 9002
// (11/03) and 9003 (11/04), by the names the plan gives them (type and number, then the
// name of the party when the transaction has one).
const BEFORE_START_NAMES = ['Deposit', 'Inventory Adjust START', 'Invoice 9101 · QBO hist Customer']
const NO_TRIAL_BALANCE_NOTE =
    'No Trial Balance: Books gets no balances at the history start. Add the Trial Balance report as of 2026-11-29.'

function continueButton(page: Page) {
    return page.getByTestId('qbo-import-continue')
}

function footerText(page: Page, text: string) {
    return page.getByTestId('qbo-import-screen').getByText(text, { exact: true })
}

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

async function turnHistory(page: Page, on: boolean): Promise<void> {
    const toggle = page.getByTestId('qbo-include-history')
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', String(on))
}

// With the switch on: no start, then a start after the Starting date, then the Starting
// date itself, each with its own state of Continue.
async function expectStartRules(page: Page): Promise<void> {
    await expect(continueButton(page)).toBeDisabled()
    await expect(footerText(page, HINT)).toBeVisible()
    await fillHistoryStart(page, '2026-12-01')
    await expect(continueButton(page)).toBeDisabled()
    await expect(footerText(page, AFTER_TEXT)).toBeVisible()
    // On the day of the Starting date is allowed.
    await fillHistoryStart(page, '2026-11-29')
    await expect(continueButton(page)).toBeEnabled()
    await expect(footerText(page, AFTER_TEXT)).toHaveCount(0)
}

test.describe('history-start: the field', () => {
    test('the History start field shows under the switch and holds Continue', async ({ page }) => {
        await openImport(page)
        const field = page.getByTestId('qbo-history-start')
        await expect(field).toHaveCount(0)

        await chooseFiles(page, [STOP_FILE])
        await expectFilesRead(page, [STOP_FILE])
        await page.getByTestId('qbo-starting-date').fill('2026-11-29')
        await expect(continueButton(page)).toBeEnabled()

        await turnHistory(page, true)
        await expect(field).toBeVisible()
        const row = page.getByTestId('qbo-history-start-field')
        await expect(row.getByText(HISTORY_START_LINE, { exact: true })).toBeVisible()
        // Under the switch and above the comparison.
        await expect.poll(() => isAbove(page.getByTestId('qbo-include-history'), field)).toBe(true)
        await expect.poll(() => isAbove(row, page.getByTestId('qbo-history-compare'))).toBe(true)

        await expectStartRules(page)

        await turnHistory(page, false)
        await expect(field).toHaveCount(0)
        await expect(continueButton(page)).toBeEnabled()
    })

    test('on a phone the History start field stacks', async ({ page }) => {
        await openImport(page)
        await page.setViewportSize({ width: 390, height: 844 })
        await turnHistory(page, true)

        const row = page.getByTestId('qbo-history-start-field')
        const field = page.getByTestId('qbo-history-start')
        const line = row.getByText(HISTORY_START_LINE, { exact: true })
        await expect
            .poll(() => isAbove(row.getByText('History start', { exact: true }), field))
            .toBe(true)
        await row.scrollIntoViewIfNeeded()
        await expect(field).toBeInViewport({ ratio: 1 })
        await expect(line).toBeInViewport({ ratio: 1 })

        await chooseFiles(page, [STOP_FILE])
        await expectFilesRead(page, [STOP_FILE])
        await page.getByTestId('qbo-starting-date').fill('2026-11-29')
        await expectStartRules(page)
        await expectNoSidewaysScroll(page)
    })

    test('an Online history plans from the history start', async ({ page }) => {
        await openImport(page)
        await turnHistory(page, true)
        await chooseFiles(page, HISTORY_FILES)
        await expectFilesRead(page, HISTORY_FILES)
        await page.getByTestId('qbo-starting-date').fill('2026-11-29')
        await fillHistoryStart(page, '2026-11-05')
        await continueToReview(page)

        await page.getByTestId('qbo-review-tab-history').click()
        // The history tab's list is the table (wide) or the cards (phone); the count reads
        // this list only, so it does not depend on which rows the Review step mounts elsewhere.
        const list = page.locator(
            '[data-testid="qbo-review-table"], [data-testid="qbo-review-cards"]'
        )
        const before = list
            .locator('[data-testid^="qbo-review-row-"]')
            .filter({ hasText: 'before the history start' })
        await expect(before).toHaveCount(BEFORE_START_NAMES.length)
        for (const name of BEFORE_START_NAMES) {
            await expect(
                before.filter({ has: page.getByText(name, { exact: true }) }),
                name
            ).toHaveCount(1)
        }
        await expect(page.getByTestId('qbo-review-notes')).toContainText(NO_TRIAL_BALANCE_NOTE)
    })
})
