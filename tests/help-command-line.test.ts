import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import manifest from '../manifest'

const root = path.resolve(import.meta.dirname, '..')
const topicPath = path.join(root, 'help', 'command-line.md')
const text = fs.existsSync(topicPath) ? fs.readFileSync(topicPath, 'utf8') : ''
const [, frontmatter = '', body = ''] = text.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/) ?? []

// The first block of text that is not a heading.
const firstParagraph =
    body
        .split(/\n\s*\n/)
        .map(block => block.trim())
        .find(block => block !== '' && !block.startsWith('#')) ?? ''

// The command lines of the fenced blocks.
const commandLines = [...body.matchAll(/^\s*(tinycld .+)$/gm)].map(match => match[1])

// The command words that cli/register.go adds to the group.
const registerGo = fs.readFileSync(path.join(root, 'cli', 'register.go'), 'utf8')
const groupName = registerGo.match(/const groupName = "([^"]+)"/)?.[1] ?? ''
const alias = registerGo.match(/group\.Aliases = \[\]string\{"([^"]+)"\}/)?.[1] ?? ''
const commandWords = [...registerGo.matchAll(/group\.AddCommand\(new(\w+)Cmd\(/g)].map(match =>
    match[1].toLowerCase()
)

// The sub-commands that cli/cutover.go adds to `cutover` (newPlanCmd or newCutoverPlanCmd).
const cutoverGoPath = path.join(root, 'cli', 'cutover.go')
const cutoverGo = fs.existsSync(cutoverGoPath) ? fs.readFileSync(cutoverGoPath, 'utf8') : ''
const cutoverWords = [...cutoverGo.matchAll(/cutover\.AddCommand\(new(\w+)Cmd\(/g)].map(match =>
    match[1].toLowerCase().replace(/^cutover/, '')
)

// Every command line of the group, from the two files.
const groupCommands = [
    ...commandWords.filter(word => word !== 'cutover'),
    ...cutoverWords.map(word => `cutover ${word}`),
]

// A command line that runs the command, with or without arguments after it.
function showsCommand(command: string): boolean {
    const line = `tinycld ${groupName} ${command}`
    return commandLines.some(shown => shown === line || shown.startsWith(`${line} `))
}

const KIND_IDS = [
    'accounts',
    'customers',
    'vendors',
    'products',
    'inventory',
    'balances',
    'purchase-orders',
    'history',
    'inventory-history',
    'open-invoices',
    'unpaid-bills',
]

// The JSON of the fenced ```json blocks, which may be indented under a list item.
const jsonExamples = [...body.matchAll(/^[ \t]*```json[ \t]*\n([\s\S]*?)^[ \t]*```/gm)].map(
    match => match[1]
)

// The Go sources of the mode and of the input key, which the topic must name.
function cliSource(name: string): string {
    const file = path.join(root, 'cli', name)
    return fs.existsSync(file) ? fs.readFileSync(file, 'utf8') : ''
}

describe('help/command-line.md', () => {
    it('is declared by the manifest', () => {
        expect(manifest.help).toEqual({ directory: 'help' })
    })

    it('has a title and a summary in its frontmatter', () => {
        expect(frontmatter).toMatch(/^title:\s*\S+/m)
        expect(frontmatter).toMatch(/^summary:\s*\S+/m)
    })

    it('starts with the task', () => {
        expect(firstParagraph).toMatch(
            /^To import QuickBooks Online or QuickBooks Desktop data from a terminal/
        )
    })

    it('reads the group, its alias and its commands from cli/register.go and cli/cutover.go', () => {
        expect(groupName).toBe(manifest.slug)
        expect(alias).toBe('qb-import')
        expect([...commandWords].sort()).toEqual(['cutover', 'inspect', 'schema', 'sources'])
        expect([...cutoverWords].sort()).toEqual(['plan', 'run'])
    })

    it('shows every command of the group', () => {
        for (const command of ['sources', 'inspect', 'cutover plan', 'cutover run', 'schema']) {
            expect(groupCommands, command).toContain(command)
            expect(showsCommand(command), `tinycld ${groupName} ${command}`).toBe(true)
        }
    })

    it('shows only commands that exist', () => {
        const known = new Set(commandWords)
        const knownCutover = new Set(cutoverWords)
        const groupLines = commandLines.filter(
            line => line.startsWith(`tinycld ${groupName} `) || line.startsWith(`tinycld ${alias} `)
        )
        expect(groupLines.length).toBeGreaterThan(0)
        for (const line of groupLines) {
            const words = line.split(' ')
            expect(known.has(words[2]), line).toBe(true)
            if (words[2] === 'cutover') expect(knownCutover.has(words[3]), line).toBe(true)
        }
    })

    it('names inspect, cutover plan and cutover run', () => {
        for (const command of ['inspect', 'cutover plan', 'cutover run']) {
            expect(body).toContain(command)
        }
    })

    it('shows an example input document of the cutover commands', () => {
        const documents = jsonExamples.map(example => JSON.parse(example))
        const input = documents.find(doc => 'date' in doc && 'files' in doc)
        expect(input, 'a ```json block with date and files').toBeDefined()
        expect(input.date).toMatch(/^\d{4}-\d{2}-\d{2}$/)
        expect(Object.keys(input.files).length).toBeGreaterThan(0)
        for (const kind of Object.keys(input.files)) {
            expect(KIND_IDS, kind).toContain(kind)
        }
    })

    it('names the full-history mode that sources lists', () => {
        expect(cliSource('sources.go')).toContain('"full-history"')
        expect(body).toContain('`full-history`')
        expect(body).toMatch(/in the `cutover` and `full-history` modes/)
    })

    it('shows an input document of a full history', () => {
        expect(cliSource('cutover_input.go')).toContain('json:"history,omitempty"')
        const documents = jsonExamples.map(example => JSON.parse(example))
        const input = documents.find(doc => doc.history === true)
        expect(input, 'a ```json block with "history": true').toBeDefined()
        // The Journal file is required with the history on.
        expect(Object.keys(input.files)).toContain('history')
        for (const kind of Object.keys(input.files)) {
            expect(KIND_IDS, kind).toContain(kind)
        }
        expect(input.history_start).toMatch(/^\d{4}-\d{2}-\d{2}$/)
        expect(input.history_start <= input.date).toBe(true)
    })

    it('lists both sources', () => {
        const apiGo = fs.readFileSync(path.join(root, 'server', 'api', 'api.go'), 'utf8')
        expect(apiGo).toContain('"quickbooks-online"')
        expect(apiGo).toContain('"quickbooks-desktop"')
        expect(body).toContain('`quickbooks-online`')
        expect(body).toContain('`quickbooks-desktop`')
        expect(body).toMatch(/QuickBooks Desktop/)
        expect(frontmatter).toMatch(/^summary:.*QuickBooks Desktop/m)
    })

    it('names the source and the counts of the lists that inspect prints', () => {
        const inspectGo = cliSource('inspect.go')
        for (const line of ['Source:', 'Lists:', 'First date:', 'Last date:']) {
            expect(inspectGo, line).toContain(line)
            expect(body, line).toContain(line)
        }
    })

    it('shows history_start, files.lists and a list of Journal files in an input document', () => {
        expect(cliSource('cutover_input.go')).toContain('json:"history_start,omitempty"')
        const documents = jsonExamples.map(example => JSON.parse(example))
        const input = documents.find(doc => doc.files && typeof doc.files.lists === 'string')
        expect(input, 'a ```json block with files.lists').toBeDefined()
        expect(input.history).toBe(true)
        expect(input.history_start).toMatch(/^\d{4}-\d{2}-\d{2}$/)
        expect(input.history_start <= input.date).toBe(true)
        expect(Array.isArray(input.files.history)).toBe(true)
        expect(input.files.history).toHaveLength(2)
        expect(body).toMatch(/^- `history_start` is/m)
        expect(body).toMatch(/`files\.history` is one file or a list of files/)
    })

    it('names --confirm-journal-gaps and when it is needed', () => {
        expect(cliSource('cutover.go')).toContain('"confirm-journal-gaps"')
        expect(body).toContain('`--confirm-journal-gaps`')
        expect(body).toContain(
            'The Journal has times with no transactions. Run again with --confirm-journal-gaps if the company had no transactions then.'
        )
        expect(body).toContain('(help://books-quickbooks-import:desktop-journal-files)')
    })

    it('says the opening balances and the opening stock are worked out', () => {
        expect(body).not.toMatch(/is a check only/)
        expect(body).not.toMatch(/stock comes from the Inventory Valuation Detail report/)
        expect(body).toMatch(
            /opening balances at the history start are worked out from the Trial Balance of the starting date, less the transactions of the period/
        )
        expect(body).toMatch(
            /opening stock at the history start is worked out from the Inventory Valuation Summary of the starting date, less the period/
        )
        expect(body).toMatch(
            /from the history start through the starting date, with `history_start`/
        )
        expect(body).toMatch(/A Desktop Journal runs from the history start/)
    })

    it('names the key and the four kinds of a full history', () => {
        expect(body).toMatch(/^- `history` is optional/m)
        for (const kind of ['history', 'inventory-history', 'open-invoices', 'unpaid-bills']) {
            expect(body, kind).toContain(`\`${kind}\``)
        }
        expect(body).toContain('(help://books-quickbooks-import:include-history)')
        // The four reports and the rules of a full history, in user terms (spec 10).
        for (const report of [
            'Journal',
            'Inventory Valuation Detail',
            'A/R Aging Detail',
            'A/P Aging Detail',
        ]) {
            expect(body, report).toContain(report)
        }
        expect(body).toContain(
            'For A/R Aging Detail and A/P Aging Detail: Set the report date to the starting date.'
        )
        // planHistoryOpening writes the history's own opening balance entry (see the
        // import-from-quickbooks pins); the topic must not say it writes none.
        expect(body).not.toMatch(/check only/)
        expect(body).not.toMatch(/writes no opening balance/)
        expect(body).toMatch(
            /With `history`, the import writes an opening balance entry from the Trial Balance file \(`balances`\), dated the day before the history starts\./
        )
        expect(body).not.toMatch(/Its balances are the Trial Balance less/)
        expect(body).toContain(
            'The open balances of the customers and vendors and the opening stock of the items come in their own entries. Together with the opening balance entry, they are the Trial Balance less the transactions of the history.'
        )
        // With history, the switch counts only in case b (incomeInRun).
        expect(body).toContain(
            'With `history`, it counts only when the history starts later in the fiscal year: it then brings the income and expenses before the history start.'
        )
        expect(body).toMatch(
            /income and expense accounts are checked only when the history starts on the first day of the fiscal year/
        )
        expect(body).toMatch(
            /When the history starts later in the fiscal year, the income and expenses before the history start become one journal entry/
        )
        expect(body).toMatch(
            /opening balance entry that an earlier run with `history` wrote .*does not count/
        )
        expect(body).toContain(
            'Books has opening balances already. A history import needs a book with no opening balances.'
        )
        expect(body).not.toMatch(/Each row of an `inventory` file is skipped/)
        expect(body).toMatch(
            /opening stock of each Inventory item is the stock of the Inventory Valuation Summary \(the `inventory` file\) at the history start, less the stock changes of the period in the Inventory Valuation Detail/
        )
        expect(body).toMatch(/`inventory` row is Ready, or Skipped as `already exists`/)
        expect(body).toMatch(
            /Without an `inventory` file, the opening stock is worked out from the Inventory Valuation Detail/
        )
        expect(body).not.toMatch(/no item gets opening stock/)
        expect(body).toMatch(/document for its open balance/)
        expect(body).toMatch(/part-paid invoice or bill comes in for its open balance only/)
    })

    it('shows the alias and --json', () => {
        expect(commandLines).toContain(`tinycld ${alias} sources`)
        expect(commandLines).toContain(`tinycld ${groupName} sources --json`)
    })

    // A hostname typed in a help body is copied as it is and cannot connect.
    it('signs in to the server of the reader', () => {
        expect(commandLines).toContain('tinycld auth login {{server-host}}')
    })

    it('links the core and the Books command line topics', () => {
        expect(body).toContain('(help://core:command-line)')
        expect(body).toContain('(help://books:command-line)')
    })

    // The commands import: the topic must not say that nothing is imported.
    it('no longer says that this version imports no data', () => {
        expect(body).not.toMatch(/imports no data yet/)
    })
})
