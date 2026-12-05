import {
    KindAccounts,
    KindAccountsExport,
    KindAccountsName,
    KindBalances,
    KindBalancesExport,
    KindBalancesName,
    KindCustomers,
    KindCustomersExport,
    KindCustomersName,
    KindHistory,
    KindHistoryExport,
    KindHistoryName,
    KindIncomeExpenses,
    KindIncomeExpensesName,
    KindInventory,
    KindInventoryExport,
    KindInventoryHistory,
    KindInventoryHistoryExport,
    KindInventoryHistoryName,
    KindInventoryName,
    KindOpenInvoices,
    KindOpenInvoicesExport,
    KindOpenInvoicesName,
    KindProducts,
    KindProductsExport,
    KindProductsName,
    KindPurchaseOrders,
    KindPurchaseOrdersExport,
    KindPurchaseOrdersName,
    KindUnpaidBills,
    KindUnpaidBillsExport,
    KindUnpaidBillsName,
    KindVendors,
    KindVendorsExport,
    KindVendorsName,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import {
    Boxes,
    ClipboardList,
    FileText,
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

// The seven files of a cutover and the four of a full history, in the order of the
// specs' Terms tables. The ids, names and exports are server/api's, the `kind` values of
// the server's answers.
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

export interface KindDef {
    id: KindId
    name: string
    // The QuickBooks Online export the file comes from.
    exportName: string
    icon: LucideIcon
}

// The seven kinds of a cutover.
export const KINDS: readonly KindDef[] = [
    {
        id: KindAccounts,
        name: KindAccountsName,
        exportName: KindAccountsExport,
        icon: ListTree,
    },
    {
        id: KindCustomers,
        name: KindCustomersName,
        exportName: KindCustomersExport,
        icon: Users,
    },
    {
        id: KindVendors,
        name: KindVendorsName,
        exportName: KindVendorsExport,
        icon: Truck,
    },
    {
        id: KindProducts,
        name: KindProductsName,
        exportName: KindProductsExport,
        icon: Package,
    },
    {
        id: KindInventory,
        name: KindInventoryName,
        exportName: KindInventoryExport,
        icon: Boxes,
    },
    {
        id: KindBalances,
        name: KindBalancesName,
        exportName: KindBalancesExport,
        icon: Scale,
    },
    {
        id: KindPurchaseOrders,
        name: KindPurchaseOrdersName,
        exportName: KindPurchaseOrdersExport,
        icon: ClipboardList,
    },
]

// The four files of a full history (full history spec 2). Their blocks show with
// "Include history" on.
export const HISTORY_KINDS: readonly KindDef[] = [
    {
        id: KindHistory,
        name: KindHistoryName,
        exportName: KindHistoryExport,
        icon: ScrollText,
    },
    {
        id: KindInventoryHistory,
        name: KindInventoryHistoryName,
        exportName: KindInventoryHistoryExport,
        icon: PackageSearch,
    },
    {
        id: KindOpenInvoices,
        name: KindOpenInvoicesName,
        exportName: KindOpenInvoicesExport,
        icon: FileText,
    },
    {
        id: KindUnpaidBills,
        name: KindUnpaidBillsName,
        exportName: KindUnpaidBillsExport,
        icon: Receipt,
    },
]

export const ALL_KINDS: readonly KindDef[] = [...KINDS, ...HISTORY_KINDS]

// The blocks of the Files step: the seven kinds, then each history kind when "Include
// history" is on or the kind holds a file. A file is never hidden: with the choice off
// the plan still reads it, and each of its rows is Skipped.
export function shownKinds(includeHistory: boolean, withFile: readonly string[]): KindDef[] {
    const history = HISTORY_KINDS.filter(kind => includeHistory || withFile.includes(kind.id))
    return [...KINDS, ...history]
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
