import { expect, type Page, test } from '@playwright/test'
import { expectCurrentStep, toReview } from './qbo-helpers'

// The Review step. Every test here uses the hand-built case files and stops before
// the Import step, so no Books record is stored and nothing depends on whether the
// one writing test of the feature (qbo-cutover-import-run.spec.ts) has run.

// The review row (table row or card) whose name is this text.
function reviewRow(page: Page, name: string) {
    return page
        .locator('[data-testid^="qbo-review-row-"]')
        .filter({ has: page.getByText(name, { exact: true }) })
}

function reviewRows(page: Page) {
    return page.locator('[data-testid^="qbo-review-row-"]')
}

test.describe('qbo-cutover-import: review', () => {
    test('the review shows every row with its status and the filter narrows it', async ({
        page,
    }) => {
        await toReview(page, ['case-accounts.csv', 'case-products.csv'], '2026-11-29')

        const accountsTab = page.getByTestId('qbo-review-tab-accounts')
        await expect(accountsTab).toBeVisible()
        await expect(page.getByTestId('qbo-review-tab-products')).toBeVisible()
        await expect(page.locator('[data-testid^="qbo-review-tab-"]')).toHaveCount(2)
        // The eight rows of case-accounts.csv: QBO case Odd and QBO case Deep:… are errors.
        await expect(accountsTab).toContainText('6 ready')
        await expect(accountsTab).toContainText('0 skipped')
        await expect(accountsTab).toContainText('2 error')

        await page.getByTestId('qbo-review-filter-skipped').click()
        await expect(page.getByText('No rows with this status.', { exact: true })).toBeVisible()
        await expect(reviewRows(page)).toHaveCount(0)
        await page.getByTestId('qbo-review-filter-all').click()

        const odd = reviewRow(page, 'QBO case Odd')
        await expect(odd).toContainText('Error')
        await expect(odd).toContainText('QuickBooks type Mystery is not known.')
        const fees = reviewRow(page, 'QBO case Fees')
        await expect(fees).toContainText('Ready')
        await expect(fees).toContainText('Detail type Zebra is not in Books')

        await page.getByTestId('qbo-review-filter-error').click()
        await expect(reviewRows(page)).toHaveCount(2)
        await expect(reviewRow(page, 'QBO case Odd')).toHaveCount(1)
        await expect(reviewRow(page, 'QBO case Cash')).toHaveCount(0)

        await page.getByTestId('qbo-review-tab-products').click()
        // The filter is chosen again on the new tab: All shows every product row.
        await page.getByTestId('qbo-review-filter-all').click()
        const kit = reviewRow(page, 'QBO case Kit')
        await expect(kit).toContainText('Skipped')
        await expect(kit).toContainText(
            'QuickBooks does not export the parts of a bundle. Create the bundle in Books.'
        )
        const widget = reviewRow(page, 'QBO case Widget')
        await expect(widget).toContainText('Error')
        await expect(widget).toContainText('No account named QBO case Stock.')

        // No customers file, so no line about their open balances.
        await expect(
            page.getByText(/Open balances of customers and vendors/, { exact: false })
        ).toHaveCount(0)
        // 6 accounts + QBO case Service + QBO case Loose.
        await expect(page.getByTestId('qbo-import-run')).toContainText('Import 8 records')

        await page.getByTestId('qbo-import-back').click()
        await expectCurrentStep(page, 'Map columns')
        await expect(page.getByTestId('qbo-map-accounts')).toContainText('All columns matched')
        await expect(page.getByTestId('qbo-map-products')).toBeVisible()
    })

    test('a failed plan request shows the server message and Retry', async ({ page }) => {
        // The first plan request is held until the test lets it go, then refused.
        let release = () => {}
        const held = new Promise<void>(resolve => {
            release = resolve
        })
        let markSent = () => {}
        const sent = new Promise<void>(resolve => {
            markSent = resolve
        })
        let isFirst = true
        await page.route('**/api/books-quickbooks-import/plan', async route => {
            if (!isFirst) return route.fallback()
            isFirst = false
            markSent()
            await held
            return route.fulfill({
                status: 400,
                contentType: 'application/json',
                body: JSON.stringify({ message: 'The plan service is busy.' }),
            })
        })

        const reached = toReview(page, ['case-accounts.csv'], '2026-11-29')
        await sent
        const column = page.getByTestId('qbo-import-column')
        await expect(column.getByRole('progressbar')).toBeVisible()
        await expect(page.getByTestId('qbo-review-error')).toHaveCount(0)
        await expect(page.getByTestId('qbo-review-tab-accounts')).toHaveCount(0)
        release()
        await reached

        const error = page.getByTestId('qbo-review-error')
        await expect(error).toContainText('The plan service is busy.')
        const retry = error.getByRole('button', { name: 'Retry', exact: true })
        await expect(retry).toBeVisible()

        // The files and the mapping were kept: Retry sends no file to be read again.
        let inspectCalls = 0
        page.on('request', request => {
            if (request.url().includes('/api/books-quickbooks-import/inspect')) inspectCalls += 1
        })
        await retry.click()
        await expect(page.getByTestId('qbo-review-tab-accounts')).toBeVisible()
        await expect(page.getByTestId('qbo-review-error')).toHaveCount(0)
        await expectCurrentStep(page, 'Review')
        expect(inspectCalls).toBe(0)
    })

    test('on a phone the review rows are cards', async ({ page }) => {
        await toReview(page, ['case-accounts.csv', 'case-products.csv'], '2026-11-29')
        await expect(page.getByTestId('qbo-review-tab-accounts')).toBeVisible()
        await page.setViewportSize({ width: 390, height: 844 })

        // Every tab shows whole, with no sideways scroll of the tab strip.
        await expect(page.getByTestId('qbo-review-tab-accounts')).toBeInViewport({ ratio: 1 })
        await expect(page.getByTestId('qbo-review-tab-products')).toBeInViewport({ ratio: 1 })

        await expect(page.getByTestId('qbo-review-cards')).toBeVisible()
        await expect(page.getByTestId('qbo-review-table')).toHaveCount(0)
        const odd = reviewRow(page, 'QBO case Odd')
        await expect(odd).toContainText('QBO case Odd')
        await expect(odd).toContainText('Error')
        await expect(odd).toContainText('Row')

        await page.getByTestId('qbo-review-filter-ready').click()
        await expect(reviewRow(page, 'QBO case Odd')).toHaveCount(0)
        await expect(reviewRow(page, 'QBO case Fees')).toHaveCount(1)
        await expect
            .poll(() =>
                page.evaluate(
                    () =>
                        document.documentElement.scrollWidth <= document.documentElement.clientWidth
                )
            )
            .toBe(true)
    })
})
