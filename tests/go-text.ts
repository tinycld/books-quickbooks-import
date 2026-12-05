import fs from 'node:fs'
import path from 'node:path'

const root = path.resolve(import.meta.dirname, '..')

// The value of a Go string constant (`name = "..."`) of a file under the package root, so a
// help topic tests against the text the code shows and the two cannot differ. A value with
// an escape is refused: every text read here is plain.
export function goConstText(file: string, name: string): string {
    const source = fs.readFileSync(path.join(root, file), 'utf8')
    const match = source.match(new RegExp(`\\b${name}\\s*=\\s*"([^"]*)"`))
    if (!match) throw new Error(`${file} has no string constant ${name}`)
    if (match[1].includes('\\')) throw new Error(`${file}: ${name} has an escape`)
    return match[1]
}

// The value of a Go integer constant (`name = 12`).
export function goIntConst(file: string, name: string): number {
    const source = fs.readFileSync(path.join(root, file), 'utf8')
    const match = source.match(new RegExp(`\\b${name}\\s*=\\s*(\\d+)`))
    if (!match) throw new Error(`${file} has no integer constant ${name}`)
    return Number(match[1])
}

// The text of the CLI line that refuses a plan with times that have no transactions
// (`lines := []string{"..."` in cli/cutover.go).
export function cliGapRefusal(): string {
    const source = fs.readFileSync(path.join(root, 'cli', 'cutover.go'), 'utf8')
    const match = source.match(/lines := \[\]string\{"([^"]*--confirm-journal-gaps[^"]*)"/)
    if (!match) throw new Error('cli/cutover.go has no journal gap refusal line')
    return match[1]
}
