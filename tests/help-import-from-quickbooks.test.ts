import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

const root = path.resolve(import.meta.dirname, '..')
const topicPath = path.join(root, 'help', 'import-from-quickbooks.md')
const text = fs.existsSync(topicPath) ? fs.readFileSync(topicPath, 'utf8') : ''
const [, frontmatter = '', body = ''] = text.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/) ?? []

interface Section {
    heading: string
    text: string
}

// The body split at each heading, with the text up to the next heading.
const sections: Section[] = body
    .split(/^(?=#{1,4} )/m)
    .filter(part => part.startsWith('#'))
    .map(part => {
        const [first, ...rest] = part.split('\n')
        return { heading: first.replace(/^#+\s*/, '').trim(), text: rest.join('\n') }
    })

function sectionNamed(pattern: RegExp): Section | undefined {
    return sections.find(section => pattern.test(section.heading))
}

// The kinds of the spec's Terms table: the kind's name and its QuickBooks Online export.
const KIND_EXPORTS = [
    { kind: /chart of accounts/i, export: /Account List/ },
    { kind: /\bcustomers\b/i, export: /Customers/ },
    { kind: /\bvendors\b/i, export: /Vendors/ },
    { kind: /products and services/i, export: /Products (and|&) services/i },
    { kind: /inventory value/i, export: /Inventory Valuation Summary/ },
    { kind: /opening balances/i, export: /Trial Balance/ },
    { kind: /open purchase orders/i, export: /Open Purchase Order Detail/ },
]

// A heading that is the step name, alone or after "Step <n>" or "<n>.".
function stepHeading(name: string): RegExp {
    return new RegExp(`^(?:Step \\d+[:.]?\\s*|\\d+\\.\\s*)?${name}$`)
}

describe('help/import-from-quickbooks.md', () => {
    it('has the title and a summary in its frontmatter', () => {
        expect(frontmatter).toMatch(/^title: Import from QuickBooks$/m)
        expect(frontmatter).toMatch(/^summary:\s*\S+/m)
    })

    it('names the QuickBooks Online export of each kind in its own section', () => {
        for (const { kind, export: name } of KIND_EXPORTS) {
            const section = sectionNamed(kind)
            expect(section, String(kind)).toBeDefined()
            expect(section?.text ?? '', String(kind)).toMatch(name)
        }
    })

    it('has a heading for each of the four steps', () => {
        const headings = sections.map(section => section.heading)
        for (const step of ['Files', 'Map columns', 'Review', 'Import']) {
            expect(
                headings.some(heading => stepHeading(step).test(heading)),
                step
            ).toBe(true)
        }
    })

    it('says what is not imported', () => {
        const section = sectionNamed(/^What is not imported$/)
        expect(section).toBeDefined()
        const said = section?.text ?? ''
        expect(said).toMatch(/open balances/i)
        expect(said).toMatch(/customers/i)
        expect(said).toMatch(/vendors/i)
        expect(said).toMatch(/bundle/i)
        expect(said).toMatch(/before the starting date/i)
    })

    it('says how to run the import again', () => {
        const section = sectionNamed(/^Run the import again$/)
        expect(section).toBeDefined()
        expect(section?.text ?? '').toContain('rows that exist are skipped')
    })

    it('links the command line topic', () => {
        expect(body).toContain('(help://books-quickbooks-import:command-line)')
    })

    // A hostname typed in a help body is copied as it is and cannot connect.
    it('names no host other than the reader server', () => {
        expect(body).not.toBe('')
        const withoutToken = body.replaceAll('{{server-host}}', '')
        expect(withoutToken).not.toMatch(/https?:\/\//)
        expect(withoutToken).not.toMatch(/\b[a-z0-9-]+\.(com|org|net|io|app|dev|local)\b/i)
    })
})
