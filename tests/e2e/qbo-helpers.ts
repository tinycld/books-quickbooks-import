import fs from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, type Page } from '@playwright/test'
import { login, navigateToPackage } from '@tinycld/core/e2e-helpers'

// The QuickBooks Online exports (tests/fixtures/qbo) and the hand-built case files
// (tests/fixtures/qbo-cases).
export function fixturePath(name: string): string {
    return fileURLToPath(new URL(`../fixtures/qbo/${name}`, import.meta.url))
}

export function casePath(name: string): string {
    return fileURLToPath(new URL(`../fixtures/qbo-cases/${name}`, import.meta.url))
}

// A name is looked up in the real exports first, then in the case files.
function filePath(name: string): string {
    const real = fixturePath(name)
    return fs.existsSync(real) ? real : casePath(name)
}

const MIME_TYPES: Record<string, string> = {
    csv: 'text/csv',
    xlsx: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    xls: 'application/vnd.ms-excel',
    pdf: 'application/pdf',
}

function mimeTypeOf(name: string): string {
    const ext = name.split('.').pop()?.toLowerCase() ?? ''
    return MIME_TYPES[ext] ?? 'application/octet-stream'
}

// Signs in, opens Books, and opens the import from the Books sidebar link.
export async function openImport(page: Page): Promise<void> {
    await login(page)
    await navigateToPackage(page, 'books')
    const link = page.getByTestId('qbo-import-link').filter({ visible: true })
    await link.waitFor({ state: 'visible' })
    await link.click()
    await page.getByTestId('qbo-import-screen').waitFor({ state: 'visible' })
}

// Core's picker clicks a dynamic file input, so the chooser is caught around the press.
export async function chooseFiles(page: Page, names: string[]): Promise<void> {
    const [chooser] = await Promise.all([
        page.waitForEvent('filechooser'),
        page.getByTestId('qbo-import-choose').click(),
    ])
    await chooser.setFiles(names.map(filePath))
}

// A drop of the files on the upload area, as a browser delivers one from the desktop.
export async function dropFiles(page: Page, names: string[]): Promise<void> {
    const files = names.map(name => ({
        name,
        type: mimeTypeOf(name),
        base64: fs.readFileSync(filePath(name)).toString('base64'),
    }))
    const dataTransfer = await page.evaluateHandle(list => {
        const transfer = new DataTransfer()
        for (const file of list) {
            const bytes = Uint8Array.from(atob(file.base64), c => c.charCodeAt(0))
            transfer.items.add(new File([bytes], file.name, { type: file.type }))
        }
        return transfer
    }, files)
    await page.getByTestId('qbo-import-drop').dispatchEvent('drop', { dataTransfer })
    await dataTransfer.dispose()
}

// The import screen's address (orgHref('books-quickbooks-import')).
export const IMPORT_PATH = '/a/books-quickbooks-import'

// The import screen's own access read: useImportAccess's orderBy(user) + limit(1) sends
// sort=user and perPage=1. Both are matched, not perPage alone, so a later Books query
// with a limit of 1 on books_access does not also fall under a test's route on this read.
export function isImportScreenAccessRead(url: URL): boolean {
    return (
        url.pathname === '/api/collections/books_access/records' &&
        url.searchParams.get('perPage') === '1' &&
        url.searchParams.get('sort') === 'user'
    )
}

// Each file name shows in the screen once the server has read the file.
export async function expectFilesRead(page: Page, names: string[]): Promise<void> {
    const column = page.getByTestId('qbo-import-column')
    for (const name of names) {
        await expect(column).toContainText(name)
    }
}

// Continue from the Files step through Map columns, then waits for the Review step
// to show its plan, its notes or its error.
export async function continueToReview(page: Page): Promise<void> {
    await page.getByTestId('qbo-import-continue').click()
    await expectCurrentStep(page, 'Map columns')
    await page.getByTestId('qbo-import-continue').click()
    await expectCurrentStep(page, 'Review')
    await page
        .locator(
            '[data-testid="qbo-review-notes"], [data-testid^="qbo-review-tab-"], [data-testid="qbo-review-error"]'
        )
        .first()
        .waitFor({ state: 'visible' })
}

// Opens the import, adds the files, types the Starting date when one is given, and
// goes on to the Review step.
export async function toReview(page: Page, names: string[], date?: string): Promise<void> {
    await openImport(page)
    await chooseFiles(page, names)
    await expectFilesRead(page, names)
    if (date) await page.getByTestId('qbo-starting-date').fill(date)
    await continueToReview(page)
}

// How far the import screen's content reaches past its right edge, in pixels (0 = none).
// The whole step is inside the screen's ScrollView, and a vertical ScrollView hides
// sideways overflow from the document, so the document's scrollWidth cannot show it:
// measure the scroller's own overflow and the right edge of everything inside it.
async function sidewaysOverflow(page: Page): Promise<number> {
    return page.evaluate(() => {
        const screen = document.querySelector('[data-testid="qbo-import-screen"]')
        if (!screen) return Number.POSITIVE_INFINITY
        const reach = screen.getBoundingClientRect().right
        let overflow = Math.max(0, screen.scrollWidth - screen.clientWidth)
        for (const element of screen.querySelectorAll('*')) {
            const box = element.getBoundingClientRect()
            if (box.width > 0) overflow = Math.max(overflow, box.right - reach)
        }
        return Math.round(overflow)
    })
}

// Nothing on the import screen reaches past its right edge, so nothing scrolls sideways.
export async function expectNoSidewaysScroll(page: Page): Promise<void> {
    await expect.poll(() => sidewaysOverflow(page)).toBe(0)
}

// The step the step row marks as current.
export async function expectCurrentStep(page: Page, label: string): Promise<void> {
    const current = page.getByTestId('qbo-import-steps').locator('[aria-current="step"]')
    await expect(current).toHaveCount(1)
    await expect(current).toContainText(label)
}
