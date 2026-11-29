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

interface OpenOptions {
    // Runs after the Books sidebar shows the link and before the press on it: a
    // test that fakes the screen's own read installs the fake here, so the sidebar's
    // read is the real one.
    beforeOpen?: () => Promise<void>
}

// Signs in, opens Books, and opens the import from the Books sidebar link.
export async function openImport(page: Page, options: OpenOptions = {}): Promise<void> {
    await login(page)
    await navigateToPackage(page, 'books')
    const link = page.getByTestId('qbo-import-link').filter({ visible: true })
    await link.waitFor({ state: 'visible' })
    await options.beforeOpen?.()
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

export type BooksAccessLevel = 'none' | 'read_only' | 'bookkeeper' | 'admin'

// Gives the signed-in user this Books access level by rewriting the books_access
// read's answer; it fakes a read only, never a write (as Books' fakeReadOnlyAccess,
// books/tests/e2e/banking-helpers.ts). Realtime is cut too: an access event would
// undo the fake. A later call takes over from an earlier one: Playwright runs the
// handler added last first.
export async function setBooksAccessLevel(page: Page, level: BooksAccessLevel): Promise<void> {
    await page.route('**/api/realtime*', route => route.abort())
    await page.route('**/api/collections/books_access/records*', async route => {
        const response = await route.fetch()
        const body = await response.json()
        const items = (body.items ?? []).map((item: Record<string, unknown>) => ({
            ...item,
            level,
            can_read: level !== 'none',
            can_write: level === 'bookkeeper' || level === 'admin',
            is_admin: level === 'admin',
        }))
        await route.fulfill({ response, json: { ...body, items } })
    })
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

// The step the step row marks as current.
export async function expectCurrentStep(page: Page, label: string): Promise<void> {
    const current = page.getByTestId('qbo-import-steps').locator('[aria-current="step"]')
    await expect(current).toHaveCount(1)
    await expect(current).toContainText(label)
}
