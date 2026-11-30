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
    KindIncomeExpenses,
    KindIncomeExpensesName,
    KindInventory,
    KindInventoryExport,
    KindInventoryName,
    KindProducts,
    KindProductsExport,
    KindProductsName,
    KindPurchaseOrders,
    KindPurchaseOrdersExport,
    KindPurchaseOrdersName,
    KindVendors,
    KindVendorsExport,
    KindVendorsName,
} from '@tinycld/app-generated/books-quickbooks-import-api'
import {
    Boxes,
    ClipboardList,
    ListTree,
    type LucideIcon,
    Package,
    Scale,
    Truck,
    Users,
} from 'lucide-react-native'

// The seven files of a cutover, in the order of the spec's Terms table. The ids, names
// and exports are server/api's, the `kind` values of the server's answers.
export type KindId =
    | typeof KindAccounts
    | typeof KindCustomers
    | typeof KindVendors
    | typeof KindProducts
    | typeof KindInventory
    | typeof KindBalances
    | typeof KindPurchaseOrders

export interface KindDef {
    id: KindId
    name: string
    // The QuickBooks Online export the file comes from.
    exportName: string
    icon: LucideIcon
}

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

// The kind of a server answer, or undefined for "" (a file of no kind) and any other text.
export function kindIdOf(kind: string): KindId | undefined {
    return KINDS.find(def => def.id === kind)?.id
}

// The name of a kind on the screen. The income and expenses entry is a write group of
// the plan, not a file kind, so it has a name but no block. An unknown id shows as is.
export function kindName(id: string): string {
    if (id === KindIncomeExpenses) return KindIncomeExpensesName
    return KINDS.find(def => def.id === id)?.name ?? id
}
