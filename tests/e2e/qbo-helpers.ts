import fs from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, type Locator, type Page } from '@playwright/test'
import {
    chooseParamOption,
    downloadReport,
    hubRow,
    login,
    navigateToPackage,
} from '@tinycld/core/e2e-helpers'

// The QuickBooks Online exports (tests/fixtures/qbo) and the hand-built case files
// (tests/fixtures/qbo-cases).
export function fixturePath(name: string): string {
    return fileURLToPath(new URL(`../fixtures/qbo/${name}`, import.meta.url))
}

export function casePath(name: string): string {
    return fileURLToPath(new URL(`../fixtures/qbo-cases/${name}`, import.meta.url))
}

// The fixture folders a name is looked up in, in this order: the QuickBooks Online exports
// and their case files, then the QuickBooks Desktop ones.
const FIXTURE_FOLDERS = ['qbo', 'qbo-cases', 'qbd', 'qbd-cases']

function fixtureIn(folder: string, name: string): string {
    return fileURLToPath(new URL(`../fixtures/${folder}/${name}`, import.meta.url))
}

// A name that is in no folder gives the path of the last one, so the chooser names it.
export function filePath(name: string): string {
    const paths = FIXTURE_FOLDERS.map(folder => fixtureIn(folder, name))
    return paths.find(path => fs.existsSync(path)) ?? paths[paths.length - 1]
}

export type SourceName = 'QuickBooks Online' | 'QuickBooks Desktop'

// One option of the Source choice, by its name.
export function sourceRadio(page: Page, name: SourceName): Locator {
    return page.getByTestId('qbo-source-choice').getByRole('radio', { name, exact: true })
}

export async function chooseSource(page: Page, name: SourceName): Promise<void> {
    const radio = sourceRadio(page, name)
    await radio.click()
    await expect(radio).toHaveAttribute('aria-checked', 'true')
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
    await openImportScreen(page)
}

// Opens Books and the import from the Books sidebar link, when the user is signed in.
export async function openImportScreen(page: Page): Promise<void> {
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

// Types the History start, which shows under the "Include history" switch while it is on.
export async function fillHistoryStart(page: Page, day: string): Promise<void> {
    const field = page.getByTestId('qbo-history-start')
    await field.fill(day)
    await expect(field).toHaveValue(day)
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

// A Books report from its hub row, at desktop width, from any screen: after a report the
// page is core's reports screen, so Books is opened first. This package's specs never
// import a Books test file, so the sidebar steps are written here from the Books test ids.
export async function openBooksReport(page: Page, title: string): Promise<void> {
    await navigateToPackage(page, 'books')
    const toggle = page.getByTestId('books-sidebar-reports-toggle').filter({ visible: true })
    await expect(toggle).toHaveAttribute('aria-label', /^(Expand|Collapse) Reports$/)
    // The fold state hydrates a tick after the first render, so the press and its check
    // are one retried block.
    await expect(async () => {
        if ((await toggle.getAttribute('aria-label')) === 'Expand Reports') await toggle.click()
        await expect(toggle).toHaveAttribute('aria-label', 'Collapse Reports')
    }).toPass()
    await page.getByTestId('books-sidebar-reports-all').filter({ visible: true }).click()
    await expect(page).toHaveURL(/\/a\/reports\?package=books/)
    await page.getByTestId('reports-hub').waitFor()
    // "Statement: Open Items" and a longer title would both hold the text: the exact one.
    await hubRow(page, title)
        .filter({ has: page.getByText(title, { exact: true }) })
        .click()
    await expect(page.getByTestId('report-screen')).toBeVisible()
    await expect(
        page.getByTestId('report-table').or(page.getByTestId('report-empty'))
    ).toBeVisible()
}

// Voids the posted opening balance entry through the Books screens, at desktop width:
// Chart of Accounts, its Opening balances link, "View journal entry", then the steps of
// the desktop branch of Books' voidPostedEntry (books/tests/e2e/books-report-helpers.ts),
// written here from the Books test ids because this package's specs never import a Books
// test file.
export async function voidOpeningBalanceEntry(page: Page): Promise<void> {
    await navigateToPackage(page, 'books')
    await page.getByTestId('books-nav-accounts').filter({ visible: true }).click()
    await page.getByTestId('account-opening-balances-link').filter({ visible: true }).click()
    await expect(page.getByTestId('opening-balances-screen')).toBeVisible()
    await page.getByTestId('opening-view-entry').click()
    await expect(page.getByTestId('entry-badge')).toHaveText('Posted')
    await page
        .getByTestId('entry-actions')
        .getByRole('button', { name: 'Void', exact: true })
        .click()
    const dialog = page.getByTestId('void-dialog')
    await expect(dialog).toBeVisible()
    await page.getByTestId('void-confirm').click()
    await expect(dialog).toHaveCount(0)
    await expect(page.getByTestId('entry-badge')).toHaveText('Void')
    await expect(page.getByTestId('entry-link-reversed-by')).toBeVisible()
}

// The cents of a money cell ("1,000.00", "-250.00", "(250.00)"); a blank cell is 0.
export function csvCents(text: string | undefined): number {
    const value = (text ?? '').trim()
    if (value === '') return 0
    const isParenthesised = value.startsWith('(') && value.endsWith(')')
    const hasStrayParenthesis = !isParenthesised && /^\(|\)$/.test(value)
    const isNegative = /^[-−]/.test(value) || isParenthesised
    const digits = value.replace(/[^0-9.]/g, '')
    if (hasStrayParenthesis || !/^\d+(\.\d{1,2})?$/.test(digits))
        throw new Error(`not an amount: "${text}"`)
    const [whole, fraction = ''] = digits.split('.')
    const amount = Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
    return isNegative ? -amount : amount
}

// Narrows the open report to one customer or vendor: an unset param has no chip, so the
// pick starts from Add filter. Waits until the URL holds the pick.
export async function pickReportParty(
    page: Page,
    paramId: 'customers' | 'vendors',
    name: string
): Promise<void> {
    await chooseParamOption(page, paramId, { from: 'add-filter', search: name, labels: [name] })
    await expect.poll(() => new URL(page.url()).searchParams.get(`p-${paramId}`)).not.toBeNull()
}

// The records of an RFC 4180 text with CRLF line ends: a quoted field can hold a comma, a
// doubled quote and a line break.
function parseCsv(text: string): string[][] {
    const records: string[][] = []
    let record: string[] = []
    let field = ''
    let isQuoted = false
    for (let i = 0; i < text.length; i++) {
        const char = text[i]
        if (isQuoted) {
            if (char === '"' && text[i + 1] === '"') {
                field += '"'
                i++
            } else if (char === '"') isQuoted = false
            else field += char
        } else if (char === '"') isQuoted = true
        else if (char === ',') {
            record.push(field)
            field = ''
        } else if (char === '\r' && text[i + 1] === '\n') {
            record.push(field)
            records.push(record)
            record = []
            field = ''
            i++
        } else field += char
    }
    if (field !== '' || record.length > 0) {
        record.push(field)
        records.push(record)
    }
    return records
}

// The open report as CSV: record 0 is the heading line, then one record per row, every
// group open.
export async function reportCsvRecords(page: Page): Promise<string[][]> {
    const download = await downloadReport(page, 'csv')
    const bytes = fs.readFileSync(await download.path())
    expect([...bytes.subarray(0, 3)], 'the CSV starts with the byte order mark').toEqual([
        0xef, 0xbb, 0xbf,
    ])
    return parseCsv(bytes.subarray(3).toString('utf8'))
}

// The step the step row marks as current.
export async function expectCurrentStep(page: Page, label: string): Promise<void> {
    const current = page.getByTestId('qbo-import-steps').locator('[aria-current="step"]')
    await expect(current).toHaveCount(1)
    await expect(current).toContainText(label)
}
