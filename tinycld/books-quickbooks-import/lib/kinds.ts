import {
    KindAccounts,
    KindAccountsExport,
    KindAccountsName,
    KindBalances,
    KindBalancesDesktopExport,
    KindBalancesExport,
    KindBalancesName,
    KindCustomers,
    KindCustomersExport,
    KindCustomersName,
    KindHistory,
    KindHistoryDesktopExport,
    KindHistoryExport,
    KindHistoryName,
    KindIncomeExpenses,
    KindIncomeExpensesName,
    KindInventory,
    KindInventoryDesktopExport,
    KindInventoryExport,
    KindInventoryHistory,
    KindInventoryHistoryDesktopExport,
    KindInventoryHistoryExport,
    KindInventoryHistoryName,
    KindInventoryName,
    KindLists,
    KindListsExport,
    KindListsName,
    KindOpenInvoices,
    KindOpenInvoicesDesktopExport,
    KindOpenInvoicesExport,
    KindOpenInvoicesName,
    KindProducts,
    KindProductsExport,
    KindProductsName,
    KindPurchaseOrders,
    KindPurchaseOrdersDesktopExport,
    KindPurchaseOrdersExport,
    KindPurchaseOrdersName,
    KindUnpaidBills,
    KindUnpaidBillsDesktopExport,
    KindUnpaidBillsExport,
    KindUnpaidBillsName,
    KindVendors,
    KindVendorsExport,
    KindVendorsName,
    SourceDesktop,
    SourceOnline,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import {
    Boxes,
    ClipboardList,
    FileText,
    ListChecks,
    ListTree,
    type LucideIcon,
    Package,
    PackageSearch,
    Receipt,
    Scale,
    ScrollText,
    Truck,
    Users,
} from 'lucide-react-native'

// The QuickBooks product the user exports from: it picks the blocks of the Files step and
// the export each block names.
export type SourceId = typeof SourceOnline | typeof SourceDesktop

// The server's `source` of an answer is text; "" (a file of no kind) is no source.
export function isSourceId(text: string): text is SourceId {
    return text === SourceOnline || text === SourceDesktop
}

// The seven files of a cutover, the four of a full history and the Desktop lists file, in
// the order of the specs' Terms tables. The ids, names and exports are server/api's, the
// `kind` values of the server's answers.
export type KindId =
    | typeof KindAccounts
    | typeof KindCustomers
    | typeof KindVendors
    | typeof KindProducts
    | typeof KindInventory
    | typeof KindBalances
    | typeof KindPurchaseOrders
    | typeof KindHistory
    | typeof KindInventoryHistory
    | typeof KindOpenInvoices
    | typeof KindUnpaidBills
    | typeof KindLists

export interface KindDef {
    id: KindId
    name: string
    // The QuickBooks Online export the file comes from.
    exportName: string
    // The QuickBooks Desktop export, or '' for a kind that Desktop does not export.
    desktopExportName: string
    icon: LucideIcon
}

// The four lists of a cutover. Desktop exports them in one IIF file, the lists kind.
const LIST_KINDS: readonly KindDef[] = [
    {
        id: KindAccounts,
        name: KindAccountsName,
        exportName: KindAccountsExport,
        desktopExportName: '',
        icon: ListTree,
    },
    {
        id: KindCustomers,
        name: KindCustomersName,
        exportName: KindCustomersExport,
        desktopExportName: '',
        icon: Users,
    },
    {
        id: KindVendors,
        name: KindVendorsName,
        exportName: KindVendorsExport,
        desktopExportName: '',
        icon: Truck,
    },
    {
        id: KindProducts,
        name: KindProductsName,
        exportName: KindProductsExport,
        desktopExportName: '',
        icon: Package,
    },
]

// The three reports of a cutover that both products export.
const REPORT_KINDS: readonly KindDef[] = [
    {
        id: KindInventory,
        name: KindInventoryName,
        exportName: KindInventoryExport,
        desktopExportName: KindInventoryDesktopExport,
        icon: Boxes,
    },
    {
        id: KindBalances,
        name: KindBalancesName,
        exportName: KindBalancesExport,
        desktopExportName: KindBalancesDesktopExport,
        icon: Scale,
    },
    {
        id: KindPurchaseOrders,
        name: KindPurchaseOrdersName,
        exportName: KindPurchaseOrdersExport,
        desktopExportName: KindPurchaseOrdersDesktopExport,
        icon: ClipboardList,
    },
]

// The seven kinds of an Online cutover.
export const KINDS: readonly KindDef[] = [...LIST_KINDS, ...REPORT_KINDS]

export const LISTS_KIND: KindDef = {
    id: KindLists,
    name: KindListsName,
    exportName: KindListsExport,
    desktopExportName: KindListsExport,
    icon: ListChecks,
}

// The four kinds of a Desktop cutover (spec 2).
export const DESKTOP_KINDS: readonly KindDef[] = [LISTS_KIND, ...REPORT_KINDS]

// The four files of a full history (full history spec 2). Their blocks show with
// "Include history" on.
export const HISTORY_KINDS: readonly KindDef[] = [
    {
        id: KindHistory,
        name: KindHistoryName,
        exportName: KindHistoryExport,
        desktopExportName: KindHistoryDesktopExport,
        icon: ScrollText,
    },
    {
        id: KindInventoryHistory,
        name: KindInventoryHistoryName,
        exportName: KindInventoryHistoryExport,
        desktopExportName: KindInventoryHistoryDesktopExport,
        icon: PackageSearch,
    },
    {
        id: KindOpenInvoices,
        name: KindOpenInvoicesName,
        exportName: KindOpenInvoicesExport,
        desktopExportName: KindOpenInvoicesDesktopExport,
        icon: FileText,
    },
    {
        id: KindUnpaidBills,
        name: KindUnpaidBillsName,
        exportName: KindUnpaidBillsExport,
        desktopExportName: KindUnpaidBillsDesktopExport,
        icon: Receipt,
    },
]

export const ALL_KINDS: readonly KindDef[] = [...KINDS, ...HISTORY_KINDS, LISTS_KIND]

// The kinds of the "Use as" picker: an IIF file is always read as lists, so no other file
// is used as lists.
export const USE_AS_KINDS: readonly KindDef[] = ALL_KINDS.filter(kind => kind.id !== KindLists)

// Each source's blocks in their fixed order (spec 9.1), and the cutover kinds of each.
const SOURCE_ORDER: Record<SourceId, readonly KindDef[]> = {
    [SourceOnline]: [...KINDS, ...HISTORY_KINDS, LISTS_KIND],
    [SourceDesktop]: [...DESKTOP_KINDS, ...HISTORY_KINDS, ...LIST_KINDS],
}

const SOURCE_CUTOVER: Record<SourceId, readonly KindDef[]> = {
    [SourceOnline]: KINDS,
    [SourceDesktop]: DESKTOP_KINDS,
}

function withSourceExport(source: SourceId, kind: KindDef): KindDef {
    if (source !== SourceDesktop || kind.desktopExportName === '') return kind
    return { ...kind, exportName: kind.desktopExportName }
}

// The blocks of the Files step: the cutover kinds of the source, each history kind when
// "Include history" is on, and any kind that holds a file. A file is never hidden: with
// the choice off, or of the other source, the plan still reads it.
export function shownKinds(
    source: SourceId,
    includeHistory: boolean,
    withFile: readonly string[]
): KindDef[] {
    const cutover = SOURCE_CUTOVER[source]
    const isShown = (kind: KindDef) =>
        cutover.includes(kind) ||
        (includeHistory && HISTORY_KINDS.includes(kind)) ||
        withFile.includes(kind.id)
    return SOURCE_ORDER[source].filter(isShown).map(kind => withSourceExport(source, kind))
}

// The kind of a server answer, or undefined for "" (a file of no kind) and any other text.
export function kindIdOf(kind: string): KindId | undefined {
    return ALL_KINDS.find(def => def.id === kind)?.id
}

// The name of a kind on the screen. The income and expenses entry is a write group of
// the plan, not a file kind, so it has a name but no block. An unknown id shows as is.
export function kindName(id: string): string {
    if (id === KindIncomeExpenses) return KindIncomeExpensesName
    return ALL_KINDS.find(def => def.id === id)?.name ?? id
}
