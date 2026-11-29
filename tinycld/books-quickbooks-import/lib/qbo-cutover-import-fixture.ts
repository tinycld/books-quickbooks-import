// Synthetic data of the QuickBooks Online cutover import: one small company
// ("Meridian Hardware and Garden Supply") as the `inspect` and `plan` routes
// answer it. A plain data module: no React, no PocketBase.
//
// The package has no collection, so the shapes mirror the spec's Data section
// (the route answers), not a record type. The checkpoint that adds `server/api`
// and the manifest's `payloads` field must replace the interfaces below with the
// generated types of `@tinycld/app-generated/books-quickbooks-import-api`, so
// tsc checks this file against the real payloads.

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

export interface KindField {
    id: string
    label: string
    required: boolean
}

export const KIND_FIELDS: Record<KindId, readonly KindField[]> = {
    accounts: [
        { id: 'name', label: 'Name', required: true },
        { id: 'type', label: 'Type', required: true },
        { id: 'detail_type', label: 'Detail type', required: false },
        { id: 'number', label: 'Number', required: false },
        { id: 'description', label: 'Description', required: false },
    ],
    customers: [
        { id: 'name', label: 'Name', required: true },
        { id: 'company', label: 'Company', required: false },
        { id: 'email', label: 'Email', required: false },
        { id: 'phone', label: 'Phone', required: false },
        { id: 'terms', label: 'Terms', required: false },
        { id: 'billing_address', label: 'Billing address', required: false },
    ],
    vendors: [
        { id: 'name', label: 'Name', required: true },
        { id: 'company', label: 'Company', required: false },
        { id: 'email', label: 'Email', required: false },
        { id: 'terms', label: 'Terms', required: false },
        { id: 'tax_id', label: 'Tax ID', required: false },
        { id: 'is_1099', label: 'Track payments for 1099', required: false },
        { id: 'account_number', label: 'Account number', required: false },
    ],
    products: [
        { id: 'name', label: 'Name', required: true },
        { id: 'type', label: 'Type', required: true },
        { id: 'sku', label: 'SKU', required: false },
        { id: 'sales_price', label: 'Sales price', required: false },
        { id: 'purchase_cost', label: 'Purchase cost', required: false },
        { id: 'income_account', label: 'Income account', required: false },
        { id: 'expense_account', label: 'Expense account', required: false },
        { id: 'inventory_account', label: 'Inventory asset account', required: false },
        { id: 'quantity', label: 'Quantity on hand', required: false },
    ],
    inventory: [
        { id: 'name', label: 'Item', required: true },
        { id: 'quantity', label: 'Quantity', required: true },
        { id: 'value', label: 'Asset value', required: true },
    ],
    balances: [
        { id: 'account', label: 'Account', required: true },
        { id: 'debit', label: 'Debit', required: true },
        { id: 'credit', label: 'Credit', required: true },
    ],
    'purchase-orders': [
        { id: 'number', label: 'Order number', required: true },
        { id: 'date', label: 'Date', required: true },
        { id: 'vendor', label: 'Vendor', required: true },
        { id: 'product', label: 'Product or service', required: true },
        { id: 'open_quantity', label: 'Open quantity', required: true },
        { id: 'rate', label: 'Rate', required: true },
    ],
}

export type DateFormat = 'M/D/YYYY' | 'D/M/YYYY' | 'YYYY-MM-DD'

export const DATE_FORMATS: readonly DateFormat[] = ['M/D/YYYY', 'D/M/YYYY', 'YYYY-MM-DD']

// What `inspect` answers for one file, plus what the screen knows of it.
export interface InspectedFile {
    name: string
    // null: the server did not recognise the file.
    kind: KindId | null
    headings: string[]
    // Field id → the heading the server suggests; null: no column.
    mapping: Record<string, string | null>
    // Set when the kind has a date column.
    dateFormat: DateFormat | null
    rowCount: number
    // YYYY-MM-DD, when the report names its as-of date.
    asOf: string | null
    // The file's problem, as the server words it.
    problem: string | null
    // The name of the file this one replaced in its kind block.
    replaced: string | null
}

export type RowStatus = 'ready' | 'skipped' | 'error'

export interface PlanRow {
    // The row number in the file (title rows and the header row count).
    row: number
    // Empty when the file's row has no name.
    name: string
    detail: string
    status: RowStatus
    // Empty for a Ready row.
    reason: string
}

export interface PlanKind {
    kind: KindId
    rows: PlanRow[]
}

export interface RecordWrite {
    collection: string
    // Made by the server, in PocketBase's 15-character form.
    id: string
    body: Record<string, unknown>
}

export interface WriteGroup {
    kind: KindId | 'income-expenses'
    writes: RecordWrite[]
}

export interface Plan {
    kinds: PlanKind[]
    notes: string[]
    incomeAndExpenses: boolean
    writes: WriteGroup[]
}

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
// money in integer cents, the opening entry written as a draft.
const SAMPLE_WRITES: WriteGroup[] = [
    {
        kind: 'accounts',
        writes: [
            {
                collection: 'books_accounts',
                id: 'qbacc0000000009',
                body: { name: 'Vehicles', number: '1500', type: 'fixed_asset', parent: '' },
            },
            {
                collection: 'books_accounts',
                id: 'qbacc0000000010',
                body: {
                    name: 'Accumulated Depreciation',
                    number: '',
                    type: 'fixed_asset',
                    parent: 'qbacc0000000009',
                },
            },
        ],
    },
    {
        kind: 'balances',
        writes: [
            {
                collection: 'books_journal_entries',
                id: 'qbent0000000001',
                body: {
                    date: STARTING_DATE,
                    status: 'draft',
                    origin: 'opening_balance',
                    doc_type: 'journal',
                },
            },
            {
                collection: 'books_journal_lines',
                id: 'qblin0000000001',
                body: { entry: 'qbent0000000001', account: 'qbacc0000000009', debit: 3850000 },
            },
        ],
    },
]

export const PLAN: Plan = {
    kinds: [
        { kind: 'accounts', rows: ACCOUNT_ROWS },
        { kind: 'customers', rows: CUSTOMER_ROWS },
        { kind: 'vendors', rows: VENDOR_ROWS },
        { kind: 'products', rows: PRODUCT_ROWS },
        { kind: 'balances', rows: BALANCE_ROWS },
        { kind: 'purchase-orders', rows: PURCHASE_ORDER_ROWS },
    ],
    notes: [
        'Importing inventory locks the costing method (FIFO).',
        'No Inventory Valuation Summary: opening values are quantity times purchase cost.',
        'Inventory Asset: the trial balance has 1,082.50; the items total 768.00; 314.50 stays on the account.',
        'Open balances of customers and vendors are not imported: Accounts receivable and Accounts payable come in as one total each.',
    ],
    incomeAndExpenses: true,
    writes: SAMPLE_WRITES,
}

function asSecondRun(row: PlanRow): PlanRow {
    if (row.status !== 'ready') return row
    return { ...row, status: 'skipped', reason: 'already exists' }
}

function balancesLeft(row: PlanRow): PlanRow {
    return { ...row, status: 'skipped', reason: 'Books has opening balances already' }
}

function secondRunKind({ kind, rows }: PlanKind): PlanKind {
    return { kind, rows: rows.map(kind === 'balances' ? balancesLeft : asSecondRun) }
}

// The same files a second time: nothing is Ready.
export const PLAN_SECOND_RUN: Plan = {
    kinds: PLAN.kinds.map(secondRunKind),
    notes: [
        'Opening balances exist in Books (as of 2026-10-31). The import leaves them.',
        'Open balances of customers and vendors are not imported: Accounts receivable and Accounts payable come in as one total each.',
    ],
    incomeAndExpenses: true,
    writes: [],
}

function rowCountOf(kind: KindId): number {
    return PLAN.kinds.find(k => k.kind === kind)?.rows.length ?? 0
}

export const FILES: InspectedFile[] = [
    {
        name: 'Meridian Hardware_Account List.xlsx',
        kind: 'accounts',
        headings: ['Account', 'Type', 'Detail Type', '#', 'Description', 'Balance'],
        mapping: {
            name: 'Account',
            type: 'Type',
            detail_type: 'Detail Type',
            number: '#',
            description: 'Description',
        },
        dateFormat: null,
        rowCount: rowCountOf('accounts'),
        asOf: null,
        problem: null,
        replaced: null,
    },
    {
        name: 'customers.xlsx',
        kind: 'customers',
        headings: ['Customer', 'Company', 'Email', 'Phone', 'Billing Address', 'Open Balance'],
        mapping: {
            name: 'Customer',
            company: 'Company',
            email: 'Email',
            phone: 'Phone',
            terms: null,
            billing_address: 'Billing Address',
        },
        dateFormat: null,
        rowCount: rowCountOf('customers'),
        asOf: null,
        problem: null,
        replaced: 'Customers (old export).csv',
    },
    {
        name: 'vendors.csv',
        kind: 'vendors',
        headings: ['Vendor', 'Company', 'Email', 'Terms', 'Tax ID', 'Track 1099', 'Account No.'],
        mapping: {
            name: 'Vendor',
            company: 'Company',
            email: 'Email',
            terms: 'Terms',
            tax_id: 'Tax ID',
            is_1099: 'Track 1099',
            account_number: 'Account No.',
        },
        dateFormat: null,
        rowCount: rowCountOf('vendors'),
        asOf: null,
        problem: null,
        replaced: null,
    },
    {
        name: 'ProductsServicesList_Meridian_Hardware_and_Garden_Supply_10-31-2026.xlsx',
        kind: 'products',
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
            name: 'Product/Service Name',
            type: null,
            sku: 'SKU',
            sales_price: 'Sales Price / Rate',
            purchase_cost: 'Purchase Cost',
            income_account: 'Income Account',
            expense_account: 'Expense Account',
            inventory_account: 'Inventory Asset Account',
            quantity: 'Quantity On Hand',
        },
        dateFormat: null,
        rowCount: rowCountOf('products'),
        asOf: null,
        problem: null,
        replaced: null,
    },
    {
        name: 'InventoryValuationSummary.xlsx',
        kind: 'inventory',
        headings: ['', 'SKU', 'Qty', 'Asset Value', 'Calc. Avg'],
        mapping: { name: '', quantity: 'Qty', value: 'Asset Value' },
        dateFormat: null,
        rowCount: 0,
        asOf: '2026-10-31',
        problem: 'The file has no data rows under its headings.',
        replaced: null,
    },
    {
        name: 'TrialBalance.xlsx',
        kind: 'balances',
        headings: ['', 'Debit', 'Credit'],
        mapping: { account: '', debit: 'Debit', credit: 'Credit' },
        dateFormat: null,
        rowCount: rowCountOf('balances'),
        asOf: '2026-10-31',
        problem: null,
        replaced: null,
    },
    {
        name: 'OpenPurchaseOrderDetail.csv',
        kind: 'purchase-orders',
        headings: ['Date', 'Num', 'Vendor', 'Product/Service', 'Qty', 'Backordered Qty', 'Rate'],
        mapping: {
            number: 'Num',
            date: 'Date',
            vendor: 'Vendor',
            product: 'Product/Service',
            open_quantity: 'Backordered Qty',
            rate: 'Rate',
        },
        dateFormat: 'M/D/YYYY',
        rowCount: rowCountOf('purchase-orders'),
        asOf: null,
        problem: null,
        replaced: null,
    },
]

export const EMPTY_FILES: InspectedFile[] = []

// Files the server did not recognise: the user sets the kind with "Use as".
export const UNRECOGNISED_FILES: InspectedFile[] = [
    {
        name: 'Sales by Customer Summary.xlsx',
        kind: null,
        headings: ['', 'Total'],
        mapping: {},
        dateFormat: null,
        rowCount: 41,
        asOf: null,
        problem: 'No headings of a QuickBooks export the import knows.',
        replaced: null,
    },
]

export interface RefusedFile {
    name: string
    reason: string
}

// Files that were not added at all; the other files stay.
export const REFUSED_FILES: RefusedFile[] = [
    { name: 'Journal.xls', reason: 'Not a CSV or Excel (.xlsx) file.' },
    {
        name: 'TransactionDetailByAccount_2019-2026.csv',
        reason: 'The file is over 10 MB.',
    },
    { name: 'GeneralLedger.csv', reason: 'The file has more than 20 000 data rows.' },
]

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
