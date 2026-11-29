import { eq } from '@tanstack/db'
import { log } from '@tinycld/core/lib/logger'
import { usePackages } from '@tinycld/core/lib/packages/use-packages'
import { recoverLiveQueries } from '@tinycld/core/lib/recover-live-queries'
import { useMyLiveQuery } from '@tinycld/core/lib/use-my-live-query'
import { booksCollection } from '../lib/books-collections'

export type ImportAccessStatus = 'loading' | 'error' | 'no-books' | 'no-access' | 'admin'

// What the import screen may show the caller: only a Books admin gets the import.
export function useImportAccess(): { status: ImportAccessStatus; retry: () => void } {
    const hasBooks = usePackages().some(entry => entry.slug === 'books')
    const accessCollection = booksCollection('books_access')
    // orderBy + limit makes this read its own request: a plain filter on `user` would be
    // served from the rows the Books sidebar loaded, and the import must gate on the
    // level the server gives now. A user has one books_access row, so limit 1 loses none.
    const { data, isReady, isError, isEnabled, collection } = useMyLiveQuery(
        (query, { userId }) => {
            if (!accessCollection) return null
            return query
                .from({ access: accessCollection })
                .where(({ access }) => eq(access.user, userId))
                .orderBy(({ access }) => access.user)
                .limit(1)
        },
        { queryKey: ['books-quickbooks-import.access', hasBooks] }
    )

    const retry = () => {
        const sources = accessCollection ? [accessCollection] : []
        void recoverLiveQueries({
            queries: [collection],
            sources,
            onError: err => log.error('books-quickbooks-import.access', err),
        })
    }

    const status = accessStatus({
        hasBooks: hasBooks && accessCollection !== undefined,
        isError,
        isLoading: !isEnabled || !isReady,
        level: data?.[0]?.level,
    })
    return { status, retry }
}

function accessStatus(read: {
    hasBooks: boolean
    isError: boolean
    isLoading: boolean
    level: string | undefined
}): ImportAccessStatus {
    if (!read.hasBooks) return 'no-books'
    if (read.isError) return 'error'
    if (read.isLoading) return 'loading'
    if (read.level === 'admin') return 'admin'
    return 'no-access'
}
