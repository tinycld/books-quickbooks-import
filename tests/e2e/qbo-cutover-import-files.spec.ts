import type { Locator, Page } from '@playwright/test'
import { expect, navigateToPackage, test } from '@tinycld/core/e2e-helpers'
import {
    chooseFiles,
    dropFiles,
    expectCurrentStep,
    IMPORT_PATH,
    isImportScreenAccessRead,
    openImport,
} from './qbo-helpers'

// The Files and Map columns steps. No test here stores a Books record: each one stops
// before the Import step, so it runs beside the one writing test of the feature
// (qbo-cutover-import-run.spec.ts) on the shared database.

const NO_FILE_HINT = 'Add at least one QuickBooks export to continue.'

function kindBlock(page: Page, kind: string) {
    return page.getByTestId(`qbo-kind-${kind}`)
}

// A file is in its block once the server has read it.
async function expectFileIn(page: Page, kind: string, name: string) {
    await expect(kindBlock(page, kind)).toContainText(name)
}

// The top and bottom of an element, read again until it is laid out.
async function edgesOf(locator: Locator) {
    const box = await locator.boundingBox()
    if (!box) return null
    return { top: box.y, bottom: box.y + box.height }
}

// The field name ends above the top of its picker.
async function labelIsAbovePicker(label: Locator, pick: Locator): Promise<boolean> {
    const [labelEdges, pickEdges] = [await edgesOf(label), await edgesOf(pick)]
    if (!labelEdges || !pickEdges) return false
    return labelEdges.bottom <= pickEdges.top
}

test.describe('qbo-cutover-import: files and columns', () => {
    test('an admin adds the QuickBooks files and they are recognised', async ({ page }) => {
        await openImport(page)
        const continueButton = page.getByTestId('qbo-import-continue')
        await expect(continueButton).toBeDisabled()
        await expect(page.getByText(NO_FILE_HINT, { exact: true })).toBeVisible()

        await chooseFiles(page, [
            'testdrive-accounts.csv',
            'testdrive-products.csv',
            'testdrive-trial-balance.xlsx',
        ])
        await expectFileIn(page, 'accounts', 'testdrive-accounts.csv')
        await expect(kindBlock(page, 'accounts')).toContainText(/\d+ rows/)
        await expectFileIn(page, 'products', 'testdrive-products.csv')
        await expectFileIn(page, 'balances', 'testdrive-trial-balance.xlsx')
        await expect(kindBlock(page, 'customers')).toContainText('No file')

        // Filled from the trial balance's "As of Nov 29, 2026".
        await expect(page.getByTestId('qbo-starting-date')).toHaveValue('2026-11-29')
        await expect(page.getByText(NO_FILE_HINT, { exact: true })).toHaveCount(0)
        await expect(continueButton).toBeEnabled()

        await page.getByTestId('qbo-kind-products-remove').click()
        await expect(kindBlock(page, 'products')).toContainText('No file')
        await expect(kindBlock(page, 'products')).not.toContainText('testdrive-products.csv')
    })

    test('a second file of a kind replaces the first, and a strange file stays out', async ({
        page,
    }) => {
        await openImport(page)
        await chooseFiles(page, ['testdrive-accounts.csv'])
        await expectFileIn(page, 'accounts', 'testdrive-accounts.csv')

        await dropFiles(page, ['testdrive-accounts.xlsx', 'not-quickbooks.csv', 'notes.pdf'])
        const accounts = kindBlock(page, 'accounts')
        await expect(accounts).toContainText('testdrive-accounts.xlsx')
        await expect(accounts).toContainText('Replaced testdrive-accounts.csv')

        const unrecognised = page.getByTestId('qbo-not-recognised')
        await expect(unrecognised).toContainText('not-quickbooks.csv')
        await expect(unrecognised).toContainText('No QuickBooks export has these column headings.')
        const refused = page.getByTestId('qbo-not-added')
        await expect(refused).toContainText('notes.pdf')
        await expect(refused).toContainText('Not a CSV or Excel file.')

        await unrecognised.getByTestId('qbo-use-as').click()
        await page.getByTestId('qbo-use-as-vendors').click()
        await expectFileIn(page, 'vendors', 'not-quickbooks.csv')
        await expect(page.getByTestId('qbo-not-recognised')).toHaveCount(0)
    })

    test('a missing required column stops Continue until it is picked', async ({ page }) => {
        await openImport(page)
        await page.getByTestId('qbo-starting-date').fill('2026-11-29')
        await chooseFiles(page, ['case-accounts-no-type.csv', 'testdrive-open-po.xlsx'])
        await expectFileIn(page, 'accounts', 'case-accounts-no-type.csv')
        await expectFileIn(page, 'purchase-orders', 'testdrive-open-po.xlsx')
        // The open purchase orders export has one data row.
        await expect(kindBlock(page, 'purchase-orders')).toContainText('1 row')
        await expect(kindBlock(page, 'purchase-orders')).not.toContainText('1 rows')
        await expect(page.getByTestId('qbo-import-continue')).toBeEnabled()

        // The Continue shortcut, not a press of the button.
        await page.keyboard.press('ControlOrMeta+Enter')
        const steps = page.getByTestId('qbo-import-steps')
        await expect(steps.getByLabel('Files, done', { exact: true })).toBeVisible()
        await expectCurrentStep(page, 'Map columns')

        const typeRow = page.getByTestId('qbo-map-accounts-type')
        await expect(typeRow).toBeVisible()
        await expect(typeRow).toContainText('Required')
        await expect(typeRow.getByLabel('Mapped', { exact: true })).toHaveCount(0)
        // "Not mapped" shows in the check slot, beside the picker's own "Not mapped".
        await expect(
            page.getByTestId('qbo-map-accounts-type-pick').getByText('Not mapped', { exact: true })
        ).toHaveCount(1)
        await expect(typeRow.getByText('Not mapped', { exact: true })).toHaveCount(2)

        const orders = page.getByTestId('qbo-map-purchase-orders')
        await expect(orders).toContainText('All columns matched')
        await expect(page.getByTestId('qbo-map-purchase-orders-number')).toHaveCount(0)
        await orders.getByText('Open purchase orders', { exact: true }).click()
        await expect(page.getByTestId('qbo-map-purchase-orders-date-format')).toHaveText('M/D/YYYY')

        await page.getByTestId('qbo-import-continue').click()
        await expect(page.getByTestId('qbo-map-errors')).toContainText(
            'Chart of accounts: Type needs a column.'
        )
        await expectCurrentStep(page, 'Map columns')
        await expect(page.getByTestId('qbo-map-accounts')).toBeVisible()

        // Column 1 of the file is "Detail type".
        await page.getByTestId('qbo-map-accounts-type-pick').click()
        await page.getByTestId('qbo-map-accounts-type-pick-1').click()
        await expect(page.getByTestId('qbo-map-accounts-type-pick')).toContainText('Detail type')
        await expect(typeRow.getByLabel('Mapped', { exact: true })).toBeVisible()

        await page.getByTestId('qbo-import-continue').click()
        await expectCurrentStep(page, 'Review')
    })

    test('Continue waits while a file is still being read', async ({ page }) => {
        await openImport(page)
        await page.getByTestId('qbo-starting-date').fill('2026-11-29')
        await chooseFiles(page, ['testdrive-accounts.csv'])
        await expectFileIn(page, 'accounts', 'testdrive-accounts.csv')
        const continueButton = page.getByTestId('qbo-import-continue')
        await expect(continueButton).toBeEnabled()

        // The server's answer for the second file is held until the test lets it go.
        let release = () => {}
        const held = new Promise<void>(resolve => {
            release = resolve
        })
        let markSent = () => {}
        const sent = new Promise<void>(resolve => {
            markSent = resolve
        })
        await page.route('**/api/books-quickbooks-import/inspect*', async route => {
            markSent()
            await held
            await route.fallback()
        })
        await chooseFiles(page, ['testdrive-products.csv'])
        await sent

        await expect(continueButton).toBeDisabled()
        await page.keyboard.press('ControlOrMeta+Enter')
        await expectCurrentStep(page, 'Files')
        await expect(page.getByTestId('qbo-map-accounts')).toHaveCount(0)

        release()
        await expectFileIn(page, 'products', 'testdrive-products.csv')
        await expect(continueButton).toBeEnabled()
    })

    test('a kind with a date field set by Use as gets a date format', async ({ page }) => {
        await openImport(page)
        await page.getByTestId('qbo-starting-date').fill('2026-11-29')
        await chooseFiles(page, ['not-quickbooks.csv'])
        const unrecognised = page.getByTestId('qbo-not-recognised')
        await expect(unrecognised).toContainText('not-quickbooks.csv')

        await unrecognised.getByTestId('qbo-use-as').click()
        await page.getByTestId('qbo-use-as-purchase-orders').click()
        await expectFileIn(page, 'purchase-orders', 'not-quickbooks.csv')
        await page.getByTestId('qbo-import-continue').click()
        await expectCurrentStep(page, 'Map columns')

        // The file has no date heading, so the card opens with its required fields
        // unmatched, and the format is the server's default.
        await expect(page.getByTestId('qbo-map-purchase-orders-date')).toBeVisible()
        await expect(page.getByTestId('qbo-map-purchase-orders-date-format')).toHaveText('M/D/YYYY')
    })

    test('a file that could not be sent leaves the Not added list once it is added', async ({
        page,
    }) => {
        await openImport(page)
        // The first send of the file fails on the server; the second goes through.
        let isFirstSend = true
        await page.route('**/api/books-quickbooks-import/inspect*', route => {
            if (!isFirstSend) return route.fallback()
            isFirstSend = false
            return route.fulfill({
                status: 500,
                contentType: 'application/json',
                body: JSON.stringify({ status: 500, message: 'Server fault.', data: {} }),
            })
        })
        await chooseFiles(page, ['testdrive-accounts.csv'])
        const refused = page.getByTestId('qbo-not-added')
        await expect(refused).toContainText('testdrive-accounts.csv')
        await expect(refused).toContainText('The file could not be sent. Try again.')
        await expect(kindBlock(page, 'accounts')).toContainText('No file')

        await chooseFiles(page, ['testdrive-accounts.csv'])
        await expectFileIn(page, 'accounts', 'testdrive-accounts.csv')
        await expect(page.getByTestId('qbo-not-added')).toHaveCount(0)
    })

    // A new member of the org is a Books bookkeeper (books_access: a member has full core
    // access and no books_admins row), so every read of the level gives the one real
    // answer, in whatever order the reads land.
    test('a user who is not a Books admin cannot import', async ({ freshMember }) => {
        const member = freshMember.page
        await navigateToPackage(member, 'books')
        // The New section shows only once the level has loaded and is a writer's.
        await expect(
            member.getByTestId('books-sidebar-new-toggle').filter({ visible: true })
        ).toBeVisible()
        await expect(member.getByTestId('qbo-import-link')).toHaveCount(0)

        // With no link, the member's way to the import is its address (a bookmark, or a
        // link an admin sent). A new tab's first load of it tears down no running app.
        const tab = await member.context().newPage()
        await tab.goto(IMPORT_PATH)
        await expect(
            tab.getByText('Only a Books admin can import from QuickBooks.', { exact: true })
        ).toBeVisible()
        await expect(tab.getByTestId('qbo-import-drop')).toHaveCount(0)
        await expect(tab.getByTestId('qbo-import-choose')).toHaveCount(0)
        // Checked again once the import tab has answered, so a link query slower than the
        // New section cannot make the first check pass early.
        await expect(member.getByTestId('qbo-import-link')).toHaveCount(0)
    })

    test('a failed access read shows Retry and then the import', async ({ page }) => {
        // pbtsdb reports only a 4xx as an error; a network failure retries for ever.
        // Only the screen's own read fails, so the sidebar shows the link.
        let isFailing = true
        await page.route(isImportScreenAccessRead, route => {
            if (!isFailing) return route.fallback()
            return route.fulfill({
                status: 400,
                contentType: 'application/json',
                body: JSON.stringify({ status: 400, message: 'Bad request.', data: {} }),
            })
        })
        await openImport(page)
        await expect(
            page.getByText('Books access could not be loaded.', { exact: true })
        ).toBeVisible()
        const retry = page.getByRole('button', { name: 'Retry', exact: true })
        await expect(retry).toBeVisible()
        await expect(page.getByTestId('qbo-import-drop')).toHaveCount(0)

        isFailing = false
        await retry.click()
        const drop = page.getByTestId('qbo-import-drop')
        await expect(drop).toBeVisible()
        // The file types come from AcceptedExtensions; `.xls` must stand alone, not inside `.xlsx`.
        await expect(drop).toContainText('.csv')
        await expect(drop).toContainText('.xlsx')
        await expect(drop).toContainText(/\.xls(?!x)/)
        await expect(drop).toContainText('Add them all at once: the import tells them apart.')
    })

    test('on a phone each mapping row stacks', async ({ page }) => {
        await openImport(page)
        await page.setViewportSize({ width: 390, height: 844 })
        await chooseFiles(page, ['testdrive-products.csv'])
        await expectFileIn(page, 'products', 'testdrive-products.csv')
        await page.getByTestId('qbo-starting-date').fill('2026-11-29')
        await page.getByTestId('qbo-import-continue').click()

        const card = page.getByTestId('qbo-map-products')
        await card.getByText('Products and services', { exact: true }).click()
        const row = page.getByTestId('qbo-map-products-name')
        const label = row.getByText('Name', { exact: true })
        const pick = page.getByTestId('qbo-map-products-name-pick')
        await expect(pick).toBeVisible()
        await expect.poll(() => labelIsAbovePicker(label, pick)).toBe(true)
        await expect
            .poll(() =>
                page.evaluate(
                    () =>
                        document.documentElement.scrollWidth <= document.documentElement.clientWidth
                )
            )
            .toBe(true)

        const steps = page.getByTestId('qbo-import-steps')
        await expect(steps.getByText('Map', { exact: true })).toBeVisible()
        await expect(steps.getByText('Map columns', { exact: true })).toHaveCount(0)
    })
})
