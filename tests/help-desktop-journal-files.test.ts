import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import manifest from '../manifest'

const root = path.resolve(import.meta.dirname, '..')
const topicPath = path.join(root, 'help', 'desktop-journal-files.md')
const text = fs.existsSync(topicPath) ? fs.readFileSync(topicPath, 'utf8') : ''
const [, frontmatter = '', body = ''] = text.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/) ?? []

// The body without bold marks, so a sentence reads as plain words.
const said = body.replaceAll('**', '')

// The texts of server/qbo (ProblemCutReport, msgJournalOverlapF, msgJournalGapF) and of
// the screen, word for word.
const CUT_REFUSAL =
    'QuickBooks Desktop cut this report at 32,768 rows. Export a shorter range of dates.'
const OVERLAP = 'Export the Journal in ranges of dates that do not overlap.'
const GAP_WARNING =
    'No transactions from <date> to <date>. If a Journal file is missing, add it. If the company had no transactions then, confirm.'
const CONFIRM_BOX = 'The company had no transactions in these times.'

describe('help/desktop-journal-files.md', () => {
    it('is declared by the manifest', () => {
        expect(manifest.help).toEqual({ directory: 'help' })
        expect(
            fs.existsSync(
                path.join(root, manifest.help?.directory ?? '', 'desktop-journal-files.md')
            )
        ).toBe(true)
    })

    it('has the title and a summary in its frontmatter', () => {
        expect(frontmatter).toMatch(
            /^title: "QuickBooks Desktop: a long Journal in more than one file"$/m
        )
        expect(frontmatter).toMatch(/^summary:\s*\S+/m)
        expect(frontmatter).toMatch(/^order: 3$/m)
        for (const tag of ['quickbooks desktop', 'journal', 'history', 'import']) {
            expect(frontmatter, tag).toMatch(new RegExp(`^tags:.*\\b${tag}\\b`, 'm'))
        }
    })

    it('starts with the task', () => {
        expect(body.trimStart()).toMatch(
            /^To bring a long QuickBooks Desktop Journal into Books, export it in more than one file/
        )
    })

    it('says the export is cut at 32,768 rows with no warning', () => {
        expect(said).toMatch(/cuts a CSV report export at 32,768 rows/)
        expect(said).toMatch(/no warning/)
    })

    it('says a cut file has no Total row and gives the refusal text', () => {
        expect(said).toMatch(/no Total row at its end/)
        expect(said).toContain(CUT_REFUSAL)
    })

    it('says how to split the Journal by dates and to add all the files', () => {
        expect(said).toMatch(/Dates: Custom/)
        expect(said).toMatch(/From and To/)
        expect(said).toMatch(/one file for each year/)
        expect(said).toMatch(/add all the files to the History block/i)
        expect(said).toMatch(/first and last transaction date/)
        expect(said).toMatch(/count of rows/)
    })

    it('says the ranges must not overlap', () => {
        expect(said).toContain(OVERLAP)
        expect(said).toMatch(/both hold transactions of/)
    })

    it('gives the warning text and the confirm box, and the command line flag', () => {
        expect(said).toMatch(/more than 31 days/)
        expect(said).toContain('No transactions from')
        expect(said).toContain(GAP_WARNING)
        expect(said).toContain(CONFIRM_BOX)
        expect(said).toMatch(/Review step/)
        expect(said).toContain('`--confirm-journal-gaps`')
    })

    it('says a file of the import holds at most 20,000 rows', () => {
        expect(said).toContain('The file has more than 20,000 data rows.')
    })

    it('links the import topic', () => {
        expect(body).toContain('(help://books-quickbooks-import:import-from-quickbooks)')
    })

    // A hostname typed in a help body is copied as it is and cannot connect.
    it('names no host', () => {
        expect(body).not.toBe('')
        expect(body).not.toMatch(/https?:\/\//)
        expect(body).not.toMatch(/\b[a-z0-9-]+\.(com|org|net|io|app|dev|local)\b/i)
    })
})
