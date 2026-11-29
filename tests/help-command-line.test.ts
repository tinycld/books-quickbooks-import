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

describe('help/command-line.md', () => {
    it('is declared by the manifest', () => {
        expect(manifest.help).toEqual({ directory: 'help' })
    })

    it('has a title and a summary in its frontmatter', () => {
        expect(frontmatter).toMatch(/^title:\s*\S+/m)
        expect(frontmatter).toMatch(/^summary:\s*\S+/m)
    })

    it('starts with the task', () => {
        expect(firstParagraph).toMatch(/^To see which QuickBooks data you can import/)
    })

    it('reads the group, its alias and two commands from cli/register.go', () => {
        expect(groupName).toBe(manifest.slug)
        expect(alias).toBe('qb-import')
        expect(commandWords).toEqual(['sources', 'schema'])
    })

    it('shows every command of the group', () => {
        for (const word of commandWords) {
            expect(commandLines).toContain(`tinycld ${groupName} ${word}`)
        }
    })

    it('shows only commands that exist', () => {
        const known = new Set(commandWords)
        const groupLines = commandLines.filter(
            line => line.startsWith(`tinycld ${groupName} `) || line.startsWith(`tinycld ${alias} `)
        )
        expect(groupLines.length).toBeGreaterThan(0)
        for (const line of groupLines) {
            expect(known.has(line.split(' ')[2]), line).toBe(true)
        }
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

    // Until an import exists, the topic must not promise one.
    it('says that this version imports no data', () => {
        expect(body).toMatch(/imports no data yet/)
    })
})
