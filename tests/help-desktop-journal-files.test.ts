import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import manifest from '../manifest'
import { goConstText, goIntConst } from './go-text'

const root = path.resolve(import.meta.dirname, '..')
const topicPath = path.join(root, 'help', 'desktop-journal-files.md')
const text = fs.existsSync(topicPath) ? fs.readFileSync(topicPath, 'utf8') : ''
const [, frontmatter = '', body = ''] = text.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/) ?? []

// The body without bold marks, so a sentence reads as plain words.
const said = body.replaceAll('**', '')

// The texts of server/qbo, read from the Go source so the topic cannot differ from them.
const CUT_REFUSAL = goConstText('server/qbo/messages.go', 'ProblemCutReport')
const TOO_MANY_ROWS = goConstText('server/qbo/messages.go', 'ProblemTooManyRows')
const OVERLAP = goConstText('server/qbo/history_files.go', 'msgJournalOverlapF').split(
    ' of %s. '
)[1]
const GAP_WARNING = goConstText('server/qbo/history_files.go', 'msgJournalGapF').replaceAll(
    '%s',
    '<date>'
)
const MAX_JOURNAL_FILES = goIntConst('server/api/api.go', 'MaxJournalFiles')
const KEY_MANY = goConstText('server/qbo/plan_history_open.go', 'msgOpenKeyManyF')
// The words of the Error between its count and the transaction: "transactions of the Journal are".
const KEY_MANY_WORDS = KEY_MANY.slice(
    KEY_MANY.indexOf('%d ') + 3,
    KEY_MANY.indexOf('%', KEY_MANY.indexOf('%d ') + 3)
).trim()
const KEY_MANY_CORRECTION =
    'Give the transactions a number (Num) in QuickBooks, then export the Journal and the report again.'
// The no-fit Error with the help's placeholder words in place of each %s, in order.
const KEY_NONE_WORDS = ['<type> <num> · <name>', '<date>', 'Accounts receivable', '<open balance>']
const KEY_NONE = goConstText('server/qbo/plan_history_open.go', 'msgOpenKeyNoneF')
const KEY_NONE_FILLED = fillInOrder(KEY_NONE, KEY_NONE_WORDS)
const KEY_NONE_PAYABLE_NOTE = '(or the Accounts payable amount, for a bill)'

// Fills each %s of a Go text with the next word; leaves the words list as it is.
function fillInOrder(template: string, words: string[]) {
    let next = 0
    return template.replace(/%s/g, () => words[next++] ?? '%s')
}
const INACTIVE_NOTE = goConstText('server/qbo/plan_history_stock.go', 'noteInactiveItemF')
// The note's words after its first %s, up to the next %.
const INACTIVE_NOTE_WORDS = INACTIVE_NOTE.slice(
    INACTIVE_NOTE.indexOf('%s') + 2,
    INACTIVE_NOTE.indexOf('%', INACTIVE_NOTE.indexOf('%s') + 2)
)
// The note with the help's placeholder words in place of each %s, in order.
const INACTIVE_NOTE_FILLED = fillInOrder(INACTIVE_NOTE, ['<item>', '<amount>'])

// The section of the heading, up to the next section.
function section(heading: string) {
    return said.split(`## ${heading}\n`)[1]?.split('\n## ')[0] ?? ''
}
// The section on transactions with no number, up to the next section.
const noNumber = section('Transactions with no number')
const inactive = section('Items that are inactive in QuickBooks')
// The screen's text.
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

    it('says a file of the import holds at most 20,000 rows, and gives the refusal text', () => {
        expect(TOO_MANY_ROWS).toBe('The file has more than 20,000 data rows.')
        expect(said).toContain(TOO_MANY_ROWS)
        expect(said).toMatch(/Keep each file at 20,000 rows or fewer/)
        expect(said).not.toMatch(/below 20,000 rows/)
    })

    it('says the import reads at most the most Journal files that the server takes', () => {
        expect(said).toContain(`at most ${MAX_JOURNAL_FILES} Journal files`)
        expect(said).toMatch(/longer ranges/)
    })

    it('the section on transactions with no number quotes the texts', () => {
        expect(body).toContain('## Transactions with no number')
        expect(body.indexOf('## Transactions with no number')).toBeLessThan(
            body.indexOf('## More about the import')
        )
        expect(KEY_MANY_WORDS).toBe('transactions of the Journal are')
        expect(KEY_MANY).toContain(KEY_MANY_CORRECTION)
        expect(noNumber).toMatch(/whose amount equals the open balance/)
        expect(noNumber).toContain(KEY_MANY_WORDS)
        expect(noNumber).toContain(KEY_MANY_CORRECTION)
    })

    it('the section on transactions with no number quotes the no-fit text of the Go source', () => {
        expect(KEY_NONE.match(/%s/g)).toHaveLength(KEY_NONE_WORDS.length)
        expect(KEY_NONE_FILLED).not.toContain('%s')
        expect(noNumber).toContain(KEY_NONE_FILLED)
        expect(noNumber).toContain(KEY_NONE_PAYABLE_NOTE)
    })

    it('the section on inactive items quotes the note', () => {
        expect(body.indexOf('## Transactions with no number')).toBeLessThan(
            body.indexOf('## Items that are inactive in QuickBooks')
        )
        expect(body.indexOf('## Items that are inactive in QuickBooks')).toBeLessThan(
            body.indexOf('## More about the import')
        )
        expect(INACTIVE_NOTE_WORDS).toBe(
            ' (it is inactive in QuickBooks). Its stock changes in the Journal, '
        )
        expect(inactive).toContain(INACTIVE_NOTE_WORDS)
        expect(inactive).toContain('stay on the inventory asset account')
        expect(INACTIVE_NOTE_FILLED).not.toContain('%s')
        expect(inactive).toContain(INACTIVE_NOTE_FILLED)
        expect(inactive).toMatch(/make it active in QuickBooks before you export/)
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
