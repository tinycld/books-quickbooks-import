import { KindHistory } from '@tinycld/app-generated/books-quickbooks-import-api'

// The multipart name of each file of a plan request, index for index. The server reads a
// part by the name the request gives it; only the history files can be more than one, and
// they are numbered from 1 in the order of the request.
export function partNames(files: readonly { kind: string }[]): string[] {
    const historyCount = files.filter(file => file.kind === KindHistory).length
    let nextHistory = 0
    return files.map(file => {
        if (file.kind !== KindHistory || historyCount < 2) return `file_${file.kind}`
        nextHistory += 1
        return `file_history_${nextHistory}`
    })
}
