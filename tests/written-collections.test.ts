import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import { WRITTEN_COLLECTIONS } from '../tinycld/books-quickbooks-import/lib/written-collections'

// The plans the server's tests keep as goldens: the cutover of the real files, and the
// full history of the real files.
const goldenDir = path.resolve(import.meta.dirname, '..', 'server', 'qbo', 'testdata', 'golden')

interface GoldenPlan {
    writes: { writes: { collection: string }[] }[]
}

function collectionsOf(name: string): string[] {
    const plan: GoldenPlan = JSON.parse(fs.readFileSync(path.join(goldenDir, name), 'utf8'))
    const names = plan.writes.flatMap(group => group.writes.map(write => write.collection))
    return [...new Set(names)].sort()
}

const known: readonly string[] = WRITTEN_COLLECTIONS

describe('the collections a plan writes', () => {
    // A write to a collection the client does not know stops the run at its row.
    it('holds every collection of the cutover plan and of the full history plan', () => {
        for (const golden of ['cutover.plan.json', 'full-history.plan.json']) {
            for (const collection of collectionsOf(golden)) {
                expect(known, `${golden}: ${collection}`).toContain(collection)
            }
        }
    })

    it('holds the records and the lines of the history documents', () => {
        const written = collectionsOf('full-history.plan.json')
        for (const collection of [
            'books_journal_entries',
            'books_journal_lines',
            'books_inventory_adjustments',
            'books_inventory_adjustment_lines',
            'books_invoices',
            'books_invoice_lines',
            'books_bills',
            'books_bill_lines',
        ]) {
            expect(written, collection).toContain(collection)
            expect(known, collection).toContain(collection)
        }
    })
})
