import { expect, type Locator, type Page, test } from '@playwright/test'
import {
    chooseFiles,
    chooseSource,
    expectCurrentStep,
    expectFilesRead,
    expectNoSidewaysScroll,
    filePath,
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
