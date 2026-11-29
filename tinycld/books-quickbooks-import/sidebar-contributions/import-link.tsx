import { eq } from '@tanstack/db'
import { SidebarItem } from '@tinycld/core/components/sidebar-primitives'
import { activeSlugFromPathname, useOrgHref } from '@tinycld/core/lib/org-routes'
import { useMyLiveQuery } from '@tinycld/core/lib/use-my-live-query'
import { useUrl } from '@tinycld/core/lib/use-url'
import { router } from 'expo-router'
import { FileUp } from 'lucide-react-native'
import { booksCollection } from '../lib/books-collections'

const SLUG = 'books-quickbooks-import'

// The way into the import, in the Books sidebar after its navigation. Only a Books admin
// may import, so the link shows only when the caller's books_access row says admin; it
// shows nothing while the read loads or when it fails, as no link is the safe default.
export default function ImportLink() {
    const accessCollection = booksCollection('books_access')
    const orgHref = useOrgHref()
    const { pathname } = useUrl()
    const { data } = useMyLiveQuery(
        (query, { userId }) => {
            if (!accessCollection) return null
            return query
                .from({ access: accessCollection })
                .where(({ access }) => eq(access.user, userId))
        },
        { queryKey: ['books-quickbooks-import.link-access'] }
    )

    const isAdmin = data?.[0]?.level === 'admin'
    if (!isAdmin) return null

    const isActive = activeSlugFromPathname(pathname) === SLUG
    const open = () => router.navigate(orgHref(SLUG))

    return (
        <SidebarItem
            label="Import from QuickBooks"
            icon={FileUp}
            isActive={isActive}
            closesDrawer
            onPress={open}
            testID="qbo-import-link"
        />
    )
}
