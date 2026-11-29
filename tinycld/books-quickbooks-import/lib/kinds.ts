import { KindIncomeExpenses } from '@tinycld/app-generated/books-quickbooks-import-api'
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

// The seven files of a cutover, in the order of the spec's Terms table. The ids are the
// `kind` values of the server's answers (server/qbo).
export type KindId =
    | 'accounts'
    | 'customers'
    | 'vendors'
    | 'products'
    | 'inventory'
    | 'balances'
    | 'purchase-orders'

export interface KindDef {
    id: KindId
    name: string
    // The QuickBooks Online export the file comes from.
    exportName: string
    icon: LucideIcon
}

export const KINDS: readonly KindDef[] = [
    {
        id: 'accounts',
        name: 'Chart of accounts',
        exportName: 'Account List report',
        icon: ListTree,
    },
    {
        id: 'customers',
        name: 'Customers',
        exportName: 'Customers list, Export to Excel',
        icon: Users,
    },
    {
        id: 'vendors',
        name: 'Vendors',
        exportName: 'Vendors list, Export to Excel',
        icon: Truck,
    },
    {
        id: 'products',
        name: 'Products and services',
        exportName: 'Products and Services list, Export to Excel',
        icon: Package,
    },
    {
        id: 'inventory',
        name: 'Inventory value',
        exportName: 'Inventory Valuation Summary report, as of the starting date',
        icon: Boxes,
    },
    {
        id: 'balances',
        name: 'Opening balances',
        exportName: 'Trial Balance report, as of the starting date',
        icon: Scale,
    },
    {
        id: 'purchase-orders',
        name: 'Open purchase orders',
        exportName: 'Open Purchase Order Detail report',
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
    if (id === KindIncomeExpenses) return 'Income and expenses'
    return KINDS.find(def => def.id === id)?.name ?? id
}
