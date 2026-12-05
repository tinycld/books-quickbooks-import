import { expect, type Locator, type Page, test } from '@playwright/test'
import {
    chooseFiles,
    chooseSource,
    expectFilesRead,
    expectNoSidewaysScroll,
    openImport,
    sourceRadio,
} from './qbo-helpers'

// The QuickBooks Desktop parts of the Files step. No test here stores a Books record:
// each one stops before the Review step.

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
