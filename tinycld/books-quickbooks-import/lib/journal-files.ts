import { kindName } from './kinds'

// A kind with one file is named by the kind; with more than one, the file name tells them apart.
export function fileLabel(kind: string, name: string, sameKind: number): string {
    if (sameKind <= 1) return kindName(kind)
    return `${kindName(kind)} (${name})`
}
