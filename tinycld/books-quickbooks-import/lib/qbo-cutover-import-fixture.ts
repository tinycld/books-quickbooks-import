// Synthetic data of the QuickBooks Online cutover import: one small company
// ("Meridian Hardware and Garden Supply") as the `inspect` and `plan` routes
// answer it. A plain data module: no React, no PocketBase.
//
// The route answers are typed by the generated payload module of `server/api`,
// so tsc checks this file against the real payloads.

import {
    type FieldDef,
    type InspectResponse,
    type KindCount,
    type PlanKind,
    type PlanResponse,
    type PlanRow,
    ProblemTooBig,
    type WriteGroup,
} from '@tinycld/app-generated/books-quickbooks-import-api'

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
    source: string
}

export const KINDS: readonly KindDef[] = [
    { id: 'accounts', name: 'Chart of accounts', source: 'Account List report' },
    { id: 'customers', name: 'Customers', source: 'Customers list, Export to Excel' },
    { id: 'vendors', name: 'Vendors', source: 'Vendors list, Export to Excel' },
    {
        id: 'products',
        name: 'Products and services',
        source: 'Products and Services list, Export to Excel',
    },
    {
        id: 'inventory',
        name: 'Inventory value',
        source: 'Inventory Valuation Summary report, as of the starting date',
    },
    {
        id: 'balances',
        name: 'Opening balances',
        source: 'Trial Balance report, as of the starting date',
    },
    {
        id: 'purchase-orders',
        name: 'Open purchase orders',
        source: 'Open Purchase Order Detail report',
    },
]

// The kind id of an answer, or undefined for "" (a file of no kind).
export function kindIdOf(kind: string): KindId | undefined {
    return KINDS.find(def => def.id === kind)?.id
}

function field(id: string, label: string): FieldDef {
    return { id, label, required: false, is_date: false }
}

function required(id: string, label: string): FieldDef {
    return { id, label, required: true, is_date: false }
}

// The fields of each kind, as server/qbo/kinds.go answers them in `fields`.
export const KIND_FIELDS = {
    accounts: [
        required('name', 'Name'),
        required('type', 'Type'),
        field('detail_type', 'Detail type'),
        field('number', 'Number'),
        field('description', 'Description'),
    ],
    customers: [
        required('name', 'Name'),
        field('company', 'Company'),
        field('email', 'Email'),
        field('phone', 'Phone'),
        field('terms', 'Terms'),
        field('street', 'Street'),
        field('city', 'City'),
        field('state', 'State'),
        field('zip', 'ZIP'),
        field('country', 'Country'),
    ],
    vendors: [
        required('name', 'Name'),
        field('company', 'Company'),
        field('email', 'Email'),
        field('phone', 'Phone'),
        field('terms', 'Terms'),
        field('tax_id', 'Tax ID'),
        field('is_1099', '1099'),
        field('account_number', 'Account number'),
        field('street', 'Street'),
        field('city', 'City'),
        field('state', 'State'),
        field('zip', 'ZIP'),
        field('country', 'Country'),
    ],
    products: [
        required('name', 'Name'),
        required('type', 'Type'),
        field('sku', 'SKU'),
        field('sales_price', 'Sales price'),
        field('purchase_cost', 'Purchase cost'),
        field('income_account', 'Income account'),
        field('expense_account', 'Expense account'),
        field('inventory_account', 'Inventory asset account'),
        field('quantity', 'Quantity on hand'),
    ],
    inventory: [
        required('name', 'Item'),
        required('quantity', 'Quantity'),
        required('value', 'Asset value'),
    ],
    balances: [
        required('account', 'Account'),
        required('debit', 'Debit'),
        required('credit', 'Credit'),
    ],
    'purchase-orders': [
        required('number', 'Order number'),
        { id: 'date', label: 'Date', required: true, is_date: true },
        required('vendor', 'Vendor'),
        required('product', 'Product'),
        required('open_quantity', 'Open quantity'),
        field('rate', 'Rate'),
        field('quantity', 'Quantity'),
        field('total', 'Total amount'),
    ],
} satisfies Record<KindId, FieldDef[]>

export type DateFormat = 'M/D/YYYY' | 'D/M/YYYY' | 'YYYY-MM-DD'

export const DATE_FORMATS: readonly DateFormat[] = ['M/D/YYYY', 'D/M/YYYY', 'YYYY-MM-DD']

// A file the screen holds: the `inspect` answer, and the name of the file it
// replaced in its kind block (UI only, not in the answer).
export interface AddedFile {
    file: InspectResponse
    replaced: string | null
}

export type RowStatus = 'ready' | 'skipped' | 'error'

export const STARTING_DATE = '2026-10-31'

const ACCOUNT_ROWS: PlanRow[] = [
    {
        row: 5,
        name: 'Business Checking',
        detail: '1000 · Bank · Checking',
        status: 'skipped',
        reason: 'already exists',
    },
    {
        row: 6,
        name: 'Business Savings',
        detail: '1010 · Bank · Savings',
        status: 'skipped',
        reason: 'already exists',
    },
    {
        row: 7,
        name: 'Accounts Receivable (A/R)',
        detail: '1100 · Accounts receivable',
        status: 'skipped',
        reason: 'already exists',
    },
    {
        row: 8,
        name: 'Inventory Asset',
        detail: '1300 · Other current asset · Inventory',
        status: 'ready',
        reason: '',
    },
    {
        row: 9,
        name: 'Vehicles',
        detail: '1500 · Fixed asset · Vehicles',
        status: 'ready',
        reason: '',
    },
    {
        row: 10,
        name: 'Vehicles:Accumulated Depreciation',
        detail: 'Sub-account of Vehicles',
        status: 'ready',
        reason: '',
    },
    {
        row: 11,
        name: 'Loan Payable:Harbor Bank:Equipment:2024:Forklift:Unit 2',
        detail: 'Long-term liability · Notes payable',
        status: 'error',
        reason: 'The name is deeper than 5 levels.',
    },
    {
        row: 12,
        name: 'Sales of Product Income',
        detail: '4000 · Income · Sales of product income',
        status: 'ready',
        reason: '',
    },
    {
        row: 13,
        name: 'Shipping and Delivery Income',
        detail: 'Detail type "Shipping income (legacy)" became Other primary income',
        status: 'ready',
        reason: '',
    },
    {
        row: 14,
        name: 'Cost of Goods Sold',
        detail: '5000 · Cost of goods sold · Supplies and materials',
        status: 'ready',
        reason: '',
    },
    {
        row: 15,
        name: 'Garden Center Seasonal Displays and Fixtures Rental Expense',
        detail: '6410 · Expense · Equipment rental',
        status: 'ready',
        reason: '',
    },
    {
        row: 16,
        name: 'Payroll Clearing',
        detail: '2400',
        status: 'error',
        reason: 'Unknown type "Payroll liability (old)".',
    },
    {
        row: 17,
        name: 'Opening Balance Equity',
        detail: '3000 · Equity · Opening balance equity',
        status: 'skipped',
        reason: 'already exists',
    },
    {
        row: 18,
        name: "Owner's Draw",
        detail: "3100 · Equity · Owner's equity",
        status: 'ready',
        reason: '',
    },
]

const CUSTOMER_ROWS: PlanRow[] = [
    {
        row: 2,
        name: 'Abernathy Landscape & Design',
        detail: 'billing@abernathy.example · Net 30',
        status: 'ready',
        reason: '',
    },
    {
        row: 3,
        name: 'Abernathy Landscape & Design:Maple Street job',
        detail: 'Sub-customer of Abernathy Landscape & Design',
        status: 'ready',
        reason: '',
    },
    {
        row: 4,
        name: 'Bayside Dental Group',
        detail: 'Terms "2% 10 Net 30" left empty',
        status: 'ready',
        reason: '',
    },
    {
        row: 5,
        name: 'Cho & Partners LLP',
        detail: 'accounts@chopartners.example',
        status: 'skipped',
        reason: 'already exists',
    },
    {
        row: 6,
        name: '',
        detail: 'office@example.com',
        status: 'error',
        reason: 'Name is empty.',
    },
    {
        row: 7,
        name: 'Delgado Family Trust:Rentals:Unit 4',
        detail: 'Flattened to one level',
        status: 'ready',
        reason: '',
    },
    {
        row: 8,
        name: 'Northshore Community Garden Volunteers Association of Greater Meridian County',
        detail: 'treasurer@northshoregarden.example · Net 15',
        status: 'ready',
        reason: '',
    },
    {
        row: 9,
        name: 'Okafor Builders',
        detail: 'Net 30',
        status: 'skipped',
        reason: 'already exists',
    },
    {
        row: 10,
        name: 'Whitfield Nursery',
        detail: 'Due on receipt',
        status: 'ready',
        reason: '',
    },
]

const VENDOR_ROWS: PlanRow[] = [
    {
        row: 2,
        name: 'Evergreen Wholesale Growers',
        detail: 'orders@evergreenwholesale.example · Net 30',
        status: 'ready',
        reason: '',
    },
    {
        row: 3,
        name: 'Harbor Freight & Supply',
        detail: '1099 · Tax ID ends 4471',
        status: 'ready',
        reason: '',
    },
    {
        row: 4,
        name: 'Lakeshore Power & Light',
        detail: 'Account number 44-10927-3',
        status: 'ready',
        reason: '',
    },
    {
        row: 5,
        name: 'Meridian County Tax Collector',
        detail: '',
        status: 'skipped',
        reason: 'already exists',
    },
    {
        row: 6,
        name: 'Pinecrest Tool Distributors',
        detail: 'Terms "Net 45" left empty',
        status: 'ready',
        reason: '',
    },
    { row: 7, name: 'Ruiz Trucking', detail: '1099', status: 'ready', reason: '' },
    { row: 8, name: 'Stone & Soil Co.', detail: 'Net 10', status: 'ready', reason: '' },
]

const PRODUCT_ROWS: PlanRow[] = [
    {
        row: 2,
        name: 'Garden design consultation',
        detail: 'Service · Income account Services',
        status: 'ready',
        reason: '',
    },
    {
        row: 3,
        name: 'Delivery',
        detail: 'Service',
        status: 'error',
        reason: 'No account named Shipping income.',
    },
    {
        row: 4,
        name: 'Cedar mulch, 2 cu ft bag',
        detail: 'Inventory · 140 on hand · opening value 462.00',
        status: 'ready',
        reason: '',
    },
    {
        row: 5,
        name: 'Terracotta pot, 12 in',
        detail: 'Inventory · 36 on hand · opening value 306.00',
        status: 'ready',
        reason: '',
    },
    {
        row: 6,
        name: 'Garden hose, 50 ft',
        detail: 'Inventory · No opening stock: the quantity is below zero (-4)',
        status: 'ready',
        reason: '',
    },
    {
        row: 7,
        name: 'Grass seed, bulk',
        detail: 'Inventory · No opening stock: the quantity 12.375 has more than 2 decimals',
        status: 'ready',
        reason: '',
    },
    {
        row: 8,
        name: 'Spring planter bundle',
        detail: 'Bundle',
        status: 'skipped',
        reason: 'QuickBooks does not export the parts of a bundle. Create the bundle in Books.',
    },
    {
        row: 9,
        name: 'Hand trowel',
        detail: 'Non-inventory · Category "Tools" dropped from the name',
        status: 'ready',
        reason: '',
    },
    {
        row: 10,
        name: 'Fertilizer:All-purpose mix',
        detail: 'Inventory · Full name kept: another row is also named All-purpose mix',
        status: 'ready',
        reason: '',
    },
    {
        row: 11,
        name: 'Soil:All-purpose mix',
        detail: 'Inventory · Full name kept: another row is also named All-purpose mix',
        status: 'ready',
        reason: '',
    },
    {
        row: 12,
        name: 'Gift card',
        detail: 'Non-inventory',
        status: 'skipped',
        reason: 'already exists',
    },
]

const BALANCE_ROWS: PlanRow[] = [
    { row: 6, name: 'Business Checking', detail: 'Debit 24,310.55', status: 'ready', reason: '' },
    { row: 7, name: 'Business Savings', detail: 'Debit 12,000.00', status: 'ready', reason: '' },
    {
        row: 8,
        name: 'Accounts Receivable (A/R)',
        detail: 'Debit 8,420.00 · One total, no customer',
        status: 'ready',
        reason: '',
    },
    {
        row: 9,
        name: 'Inventory Asset',
        detail: 'Debit 1,082.50 less 768.00 of opening stock: 314.50',
        status: 'ready',
        reason: '',
    },
    { row: 10, name: 'Vehicles', detail: 'Debit 38,500.00', status: 'ready', reason: '' },
    {
        row: 11,
        name: 'Vehicles:Accumulated Depreciation',
        detail: 'Credit 9,625.00',
        status: 'ready',
        reason: '',
    },
    {
        row: 12,
        name: 'Accounts Payable (A/P)',
        detail: 'Credit 5,104.20 · One total, no vendor',
        status: 'ready',
        reason: '',
    },
    {
        row: 13,
        name: 'Opening Balance Equity',
        detail: 'Credit 41,000.00 · Added to the balancing line',
        status: 'ready',
        reason: '',
    },
    { row: 14, name: "Owner's Draw", detail: 'Debit 6,000.00', status: 'ready', reason: '' },
    {
        row: 15,
        name: 'Sales of Product Income',
        detail: 'Credit 96,480.10 · Income and expenses entry',
        status: 'ready',
        reason: '',
    },
    {
        row: 16,
        name: 'Cost of Goods Sold',
        detail: 'Debit 51,220.75 · Income and expenses entry',
        status: 'ready',
        reason: '',
    },
    {
        row: 17,
        name: 'Payroll Clearing',
        detail: 'Credit 1,250.00',
        status: 'error',
        reason: 'No account named Payroll Clearing.',
    },
]

const PURCHASE_ORDER_ROWS: PlanRow[] = [
    {
        row: 5,
        name: 'PO 1043 · Evergreen Wholesale Growers',
        detail: 'Cedar mulch, 2 cu ft bag · 80 at 2.10',
        status: 'ready',
        reason: '',
    },
    {
        row: 6,
        name: 'PO 1043 · Evergreen Wholesale Growers',
        detail: 'Terracotta pot, 12 in · 0 at 6.40',
        status: 'skipped',
        reason: 'fully received',
    },
    {
        row: 7,
        name: 'PO 1047 · Pinecrest Tool Distributors',
        detail: 'Hand trowel · 24 at 4.75',
        status: 'ready',
        reason: '',
    },
    {
        row: 8,
        name: 'PO 1051 · Stone & Soil Co.',
        detail: 'Delivery · 1 at 85.00',
        status: 'error',
        reason: 'No product named Delivery.',
    },
    {
        row: 9,
        name: 'PO 1051 · Stone & Soil Co.',
        detail: 'Soil:All-purpose mix · 40 at 3.15',
        status: 'error',
        reason: 'Another row of order 1051 has an error.',
    },
    {
        row: 10,
        name: 'PO 1038 · Harbor Freight & Supply',
        detail: 'Garden hose, 50 ft · 12 at 11.20',
        status: 'skipped',
        reason: 'already exists',
    },
]

// A sample of the plan's `writes`: parents before children, relations as ids,
// money in integer cents, the opening entry written as a draft. A body is the
// JSON text of the record (plan note 5).
const SAMPLE_WRITES: WriteGroup[] = [
    {
        kind: 'accounts',
        done: [{ kind: 'accounts', rows: 2 }],
        writes: [
            {
                op: 'create',
                collection: 'books_accounts',
                id: 'qbacc0000000009',
                body: JSON.stringify({
                    name: 'Vehicles',
                    number: '1500',
                    type: 'fixed_asset',
                    parent: '',
                }),
                row: 9,
                name: 'Vehicles',
                kind: 'accounts',
            },
            {
                op: 'create',
                collection: 'books_accounts',
                id: 'qbacc0000000010',
                body: JSON.stringify({
                    name: 'Accumulated Depreciation',
                    number: '',
                    type: 'fixed_asset',
                    parent: 'qbacc0000000009',
                }),
                row: 10,
                name: 'Vehicles:Accumulated Depreciation',
                kind: 'accounts',
            },
        ],
    },
    {
        kind: 'products',
        done: [{ kind: 'products', rows: 1 }],
        writes: [
            {
                op: 'create',
                collection: 'books_products',
                id: 'qbprd0000000009',
                body: JSON.stringify({
                    name: 'Hand trowel',
                    type: 'non_inventory',
                    vendor_part_no: 'HT-12',
                }),
                row: 9,
                name: 'Hand trowel',
                kind: 'products',
            },
        ],
    },
    {
        kind: 'balances',
        done: [{ kind: 'balances', rows: 1 }],
        writes: [
            {
                op: 'create',
                collection: 'books_journal_entries',
                id: 'qbent0000000001',
                body: JSON.stringify({
                    date: STARTING_DATE,
                    status: 'draft',
                    origin: 'opening_balance',
                    doc_type: 'journal',
                }),
                row: 0,
                name: '',
                kind: 'balances',
            },
            {
                op: 'create',
                collection: 'books_journal_lines',
                id: 'qblin0000000001',
                body: JSON.stringify({
                    entry: 'qbent0000000001',
                    account: 'qbacc0000000009',
                    debit: 3850000,
                }),
                row: 10,
                name: 'Vehicles',
                kind: 'balances',
            },
        ],
    },
]

function countOf(rows: PlanRow[], status: RowStatus): number {
    return rows.filter(row => row.status === status).length
}

function planKind(kind: string, rows: PlanRow[]): PlanKind {
    return {
        kind,
        ready: countOf(rows, 'ready'),
        skipped: countOf(rows, 'skipped'),
        errors: countOf(rows, 'error'),
        rows,
    }
}

function readyCounts(kinds: PlanKind[]): KindCount[] {
    return kinds.map(kind => ({ kind: kind.kind, rows: kind.ready }))
}

function readyTotalOf(kinds: PlanKind[]): number {
    return kinds.reduce((sum, kind) => sum + kind.ready, 0)
}

const PLAN_KINDS: PlanKind[] = [
    planKind('accounts', ACCOUNT_ROWS),
    planKind('customers', CUSTOMER_ROWS),
    planKind('vendors', VENDOR_ROWS),
    planKind('products', PRODUCT_ROWS),
    planKind('balances', BALANCE_ROWS),
    planKind('purchase-orders', PURCHASE_ORDER_ROWS),
]

export const PLAN = {
    kinds: PLAN_KINDS,
    notes: [
        'Importing inventory locks the costing method (FIFO).',
        'No Inventory Valuation Summary: opening values are quantity times purchase cost.',
        'Inventory Asset: the trial balance has 1,082.50; the items total 768.00; 314.50 stays on the account.',
        'Open balances of customers and vendors are not imported: Accounts receivable and Accounts payable come in as one total each.',
    ],
    has_income_expenses: true,
    ready_total: readyTotalOf(PLAN_KINDS),
    run_totals: readyCounts(PLAN_KINDS),
    writes: SAMPLE_WRITES,
} satisfies PlanResponse

function asSecondRun(row: PlanRow): PlanRow {
    if (row.status !== 'ready') return row
    return { ...row, status: 'skipped', reason: 'already exists' }
}

function balancesLeft(row: PlanRow): PlanRow {
    return { ...row, status: 'skipped', reason: 'Books has opening balances already' }
}

function secondRunKind({ kind, rows }: PlanKind): PlanKind {
    return planKind(kind, rows.map(kind === 'balances' ? balancesLeft : asSecondRun))
}

const SECOND_RUN_KINDS = PLAN_KINDS.map(secondRunKind)

// The same files a second time: nothing is Ready.
export const PLAN_SECOND_RUN = {
    kinds: SECOND_RUN_KINDS,
    notes: [
        'Opening balances exist in Books (as of 2026-10-31). The import leaves them.',
        'Open balances of customers and vendors are not imported: Accounts receivable and Accounts payable come in as one total each.',
    ],
    has_income_expenses: true,
    ready_total: readyTotalOf(SECOND_RUN_KINDS),
    run_totals: readyCounts(SECOND_RUN_KINDS),
    writes: [],
} satisfies PlanResponse

function rowCountOf(kind: KindId): number {
    return PLAN_KINDS.find(k => k.kind === kind)?.rows.length ?? 0
}

// Mappings are field id → column index (0-based), -1 for no column. Typed by
// annotation, not `satisfies`: the inferred union of the mapping literals
// (each missing key `?: undefined`) is not a Record<string, number>.
export const FILES: InspectResponse[] = [
    {
        name: 'Meridian Hardware_Account List.xlsx',
        source: 'quickbooks-online',
        kind: 'accounts',
        fields: KIND_FIELDS.accounts,
        headings: ['Account', 'Type', 'Detail Type', 'Account #', 'Description', 'Balance'],
        mapping: { name: 0, type: 1, detail_type: 2, number: 3, description: 4 },
        date_format: '',
        row_count: rowCountOf('accounts'),
        as_of: '',
        lists: [],
        first_date: '',
        last_date: '',
        problem: '',
        refused: false,
    },
    {
        name: 'customers.xlsx',
        source: 'quickbooks-online',
        kind: 'customers',
        fields: KIND_FIELDS.customers,
        headings: [
            'Customer',
            'Company',
            'Email',
            'Phone',
            'Street Address',
            'City',
            'State',
            'Zip',
            'Country',
            'Open Balance',
        ],
        mapping: {
            name: 0,
            company: 1,
            email: 2,
            phone: 3,
            terms: -1,
            street: 4,
            city: 5,
            state: 6,
            zip: 7,
            country: 8,
        },
        date_format: '',
        row_count: rowCountOf('customers'),
        as_of: '',
        lists: [],
        first_date: '',
        last_date: '',
        problem: '',
        refused: false,
    },
    {
        name: 'vendors.csv',
        source: 'quickbooks-online',
        kind: 'vendors',
        fields: KIND_FIELDS.vendors,
        headings: [
            'Vendor',
            'Company',
            'Email',
            'Phone',
            'Terms',
            'Tax ID',
            'Track 1099',
            'Account No.',
        ],
        mapping: {
            name: 0,
            company: 1,
            email: 2,
            phone: 3,
            terms: 4,
            tax_id: 5,
            is_1099: 6,
            account_number: 7,
            street: -1,
            city: -1,
            state: -1,
            zip: -1,
            country: -1,
        },
        date_format: '',
        row_count: rowCountOf('vendors'),
        as_of: '',
        lists: [],
        first_date: '',
        last_date: '',
        problem: '',
        refused: false,
    },
    {
        name: 'ProductsServicesList_Meridian_Hardware_and_Garden_Supply_10-31-2026.xlsx',
        source: 'quickbooks-online',
        kind: 'products',
        fields: KIND_FIELDS.products,
        headings: [
            'Product/Service Name',
            'Item kind',
            'SKU',
            'Sales Price / Rate',
            'Purchase Cost',
            'Income Account',
            'Expense Account',
            'Inventory Asset Account',
            'Quantity On Hand',
        ],
        mapping: {
            name: 0,
            type: -1,
            sku: 2,
            sales_price: 3,
            purchase_cost: 4,
            income_account: 5,
            expense_account: 6,
            inventory_account: 7,
            quantity: 8,
        },
        date_format: '',
        row_count: rowCountOf('products'),
        as_of: '',
        lists: [],
        first_date: '',
        last_date: '',
        problem: '',
        refused: false,
    },
    {
        name: 'InventoryValuationSummary.xlsx',
        source: 'quickbooks-online',
        kind: 'inventory',
        fields: KIND_FIELDS.inventory,
        headings: ['', 'SKU', 'Qty', 'Asset Value', 'Calc. Avg'],
        mapping: { name: 0, quantity: 2, value: 3 },
        date_format: '',
        row_count: 0,
        as_of: '2026-10-31',
        lists: [],
        first_date: '',
        last_date: '',
        problem: 'The file has no data rows.',
        refused: false,
    },
    {
        name: 'TrialBalance.xlsx',
        source: 'quickbooks-online',
        kind: 'balances',
        fields: KIND_FIELDS.balances,
        headings: ['Account Name', 'Debit', 'Credit'],
        mapping: { account: 0, debit: 1, credit: 2 },
        date_format: '',
        row_count: rowCountOf('balances'),
        as_of: '2026-10-31',
        lists: [],
        first_date: '',
        last_date: '',
        problem: '',
        refused: false,
    },
    {
        name: 'OpenPurchaseOrderDetail.csv',
        source: 'quickbooks-online',
        kind: 'purchase-orders',
        fields: KIND_FIELDS['purchase-orders'],
        headings: [
            'Date',
            'Num',
            'Vendor',
            'Product/Service',
            'Qty',
            'Backordered quantity',
            'Rate',
            'Total amount',
        ],
        mapping: {
            number: 1,
            date: 0,
            vendor: 2,
            product: 3,
            open_quantity: 5,
            rate: 6,
            quantity: 4,
            total: 7,
        },
        date_format: 'M/D/YYYY',
        row_count: rowCountOf('purchase-orders'),
        as_of: '',
        lists: [],
        first_date: '',
        last_date: '',
        problem: '',
        refused: false,
    },
]

// The files of the Files step: the customers file replaced an older export.
export const ADDED_FILES: AddedFile[] = FILES.map(file => ({
    file,
    replaced: file.kind === 'customers' ? 'Customers (old export).csv' : null,
}))

export const EMPTY_FILES: AddedFile[] = []

// Files the server did not recognise: the user sets the kind with "Use as".
export const UNRECOGNISED_FILES = [
    {
        name: 'Sales by Customer Summary.xlsx',
        source: '',
        kind: '',
        fields: [],
        headings: [],
        mapping: {},
        date_format: '',
        row_count: 0,
        as_of: '',
        lists: [],
        first_date: '',
        last_date: '',
        problem: 'No QuickBooks export has these column headings.',
        refused: false,
    },
] satisfies InspectResponse[]

function refusedFile(name: string, problem: string): InspectResponse {
    return {
        name,
        source: '',
        kind: '',
        fields: [],
        headings: [],
        mapping: {},
        date_format: '',
        row_count: 0,
        as_of: '',
        lists: [],
        first_date: '',
        last_date: '',
        problem,
        refused: true,
    }
}

// Files that were not added at all; the other files stay.
export const REFUSED_FILES = [
    refusedFile('Journal.pdf', 'Not a CSV or Excel file.'),
    refusedFile('TransactionDetailByAccount_2019-2026.csv', ProblemTooBig),
    refusedFile('GeneralLedger.csv', 'The file has more than 20,000 data rows.'),
] satisfies InspectResponse[]

// The kinds open in the Map columns step: Products and services has a required
// field without a column; the user opened Open purchase orders by hand.
export const MAP_OPEN_KINDS: readonly KindId[] = ['products', 'purchase-orders']

export const MAP_ERROR = 'Products and services: Type needs a column.'

export const PLAN_ERROR =
    'TrialBalance.xlsx could not be read: the first sheet has no cells. Export the report again.'

export type RunKindId = KindId | 'income-expenses'

export interface RunLine {
    kind: RunKindId
    label: string
    done: number
    total: number
    // A finished run only.
    skipped: number
}

export interface RunStop {
    // The whole first line, as the screen shows it.
    message: string
    importedBefore: number
    hint: string
}

export interface RunState {
    status: 'running' | 'stopped' | 'lost' | 'done'
    lines: RunLine[]
    stop: RunStop | null
}

function runLines(done: number[]): RunLine[] {
    const lines: Omit<RunLine, 'done'>[] = [
        { kind: 'accounts', label: 'Chart of accounts', total: 8, skipped: 4 },
        { kind: 'customers', label: 'Customers', total: 6, skipped: 2 },
        { kind: 'vendors', label: 'Vendors', total: 6, skipped: 1 },
        { kind: 'products', label: 'Products and services', total: 8, skipped: 2 },
        { kind: 'balances', label: 'Opening balances', total: 9, skipped: 0 },
        { kind: 'income-expenses', label: 'Income and expenses', total: 2, skipped: 0 },
        { kind: 'purchase-orders', label: 'Open purchase orders', total: 2, skipped: 2 },
    ]
    return lines.map((line, i) => ({ ...line, done: done[i] ?? 0 }))
}

export const RUN_RUNNING: RunState = {
    status: 'running',
    lines: runLines([8, 6, 2, 0, 0, 0, 0]),
    stop: null,
}

export const RUN_STOPPED: RunState = {
    status: 'stopped',
    lines: runLines([8, 6, 1, 0, 0, 0, 0]),
    stop: {
        message: 'Vendors row 3 (Harbor Freight & Supply): The tax ID must have 9 digits.',
        importedBefore: 15,
        hint: 'Fix the file, then import again: rows that exist are skipped.',
    },
}

export const RUN_LOST: RunState = {
    status: 'lost',
    lines: runLines([8, 6, 6, 2, 0, 0, 0]),
    stop: {
        message:
            'The connection failed at Products and services row 5. Import again: rows that exist are skipped.',
        importedBefore: 22,
        hint: '',
    },
}

export const RUN_DONE: RunState = {
    status: 'done',
    lines: runLines([8, 6, 6, 8, 9, 2, 2]),
    stop: null,
}
