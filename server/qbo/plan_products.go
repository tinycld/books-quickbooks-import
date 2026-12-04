package qbo

import (
	"fmt"
	"math/big"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// productGroupSize bounds a products transaction: each insert of an item
// with opening stock posts the stock in Books.
const productGroupSize = 50

// maxQuantityDecimals is the Books bound of a quantity's decimals.
const maxQuantityDecimals = 2

// The Books bounds of books_products fields
// (../books/pb-migrations/2100000005_*.js vendor_part_no, renamed by
// 2100000047; 2100000038_create_books_inventory.js opening_quantity and
// opening_value).
const (
	maxSKULength       = 100
	maxOpeningQuantity = 1_000_000
	maxOpeningValue    = 9007199254740991
)

const (
	reasonBundle        = "QuickBooks does not export the parts of a bundle. Create the bundle in Books."
	msgIncomeRequired   = "A product needs an income account."
	msgNotIncomeF       = "%s is not an income account."
	msgNotTypeF         = "%s is not a%s %s account."
	msgLedgerExpenseF   = "%s cannot be the expense account of a product: it is Accounts receivable or Accounts payable."
	msgPriceAmount      = "Sales price is not an amount."
	msgPriceNegative    = "Sales price is below zero."
	msgCostAmount       = "Purchase cost is not an amount."
	msgCostNegative     = "Purchase cost is below zero."
	msgQuantityNumber   = "Quantity on hand is not a number."
	msgInvQuantity      = "Quantity is not a number."
	msgInvValue         = "Asset value is not an amount."
	msgNoInventoryItemF = "No Inventory item named %s."
	detailCostDropped   = "Purchase cost not imported: the row has no expense account."
	detailBelowZero     = "No opening stock: the quantity is below zero."
	detailDecimals      = "No opening stock: the quantity has more than 2 decimals."
	detailValueNegative = "No opening stock: the value is below zero."
	detailNoAsset       = "No opening stock: map the inventory asset account."
	detailInvRowErrorF  = "No opening stock: row %d of the Inventory value file has an error."
	detailQuantityOver  = "No opening stock: the quantity is over 1,000,000."
	detailValueOver     = "No opening stock: the value is over the Books limit."
	detailListsValueF   = "No opening stock: the VALUE of the item in the lists file is not an amount: %q."
	detailInvFileErrors = "No opening stock: the inventory file has errors."
	detailClosedF       = "No opening stock: the books are closed through %s."
	// msgOpeningStockRefused is the reason of each Inventory value row of an
	// item not in Books and the detail of each Ready Inventory item when Books
	// has an opening balance entry.
	msgOpeningStockRefused = "Books has opening balances already. Import inventory in the same run as the trial balance."
)

var detailSKUTooLong = fmt.Sprintf("SKU not imported: it is over %d characters.", maxSKULength)

// productTypeOf is the Books type of each QuickBooks item type, after Fold;
// "" marks a bundle.
var productTypeOf = map[string]string{
	"service":       "service",
	"non-inventory": "non_inventory",
	"noninventory":  "non_inventory",
	"non inventory": "non_inventory",
	"inventory":     "inventory",
	"bundle":        "",
	"group":         "",
}

// costingLabel is the label of each Books costing method; Books starts a
// book on FIFO.
var costingLabel = map[string]string{"": "FIFO", "fifo": "FIFO", "average": "Average cost"}

// productRow is one row of the products file.
type productRow struct {
	row      Row
	fullName string
	name     string
	typ      string
	details  []string
	status   string
	reason   string
	fields   map[string]any
	id       string
	// cost is the purchase cost in cents, -1 for none; opening stock without
	// an Inventory value file is the quantity times it.
	cost int64
	// quantity and decimals are the quantity on hand of an Inventory item.
	quantity float64
	decimals int
	// inventory is the Inventory value row of an Inventory item.
	inventory *inventoryRow
	// firstInventoryRow is the number of the first Inventory value row of
	// the item, also one with an Error, or 0.
	firstInventoryRow int
	// defaultCostAccount marks a Desktop Inventory item whose cost account
	// rule 4.6.3 left out: Books gives it its default one, and it keeps its
	// purchase cost.
	defaultCostAccount bool
}

// inventoryRow is one row of the Inventory value file.
type inventoryRow struct {
	row      Row
	name     string
	status   string
	reason   string
	quantity float64
	decimals int
	value    int64
	product  *productRow
	// detail is the detail of the row in the review.
	detail string
	// unread is true when the quantity or the value of the row is not read:
	// the item has no Summary.
	unread bool
}

// planProducts plans the products file and the Inventory value file in two
// phases. The first gives each Ready row its id and files the refs and the
// texts of the products: a row of the Inventory history finds its product
// there, and that file is read between the phases. The second applies the
// stock rules and writes the products.
func planProducts(r *run) {
	products, hasProducts := r.sheets["products"]
	inventory, hasInventory := r.sheets["inventory"]
	invRows := readInventoryRows(r, inventory, hasInventory)
	var rows []*productRow
	if hasProducts {
		rows = readProducts(r, products)
	}
	fileProducts(r, products, rows)
	if _, hasJournal := r.sheets[api.KindHistory]; r.req.History && hasJournal {
		r.stock = readStockRows(r)
	}
	if !hasProducts && !hasInventory {
		if r.req.History {
			// The opening of each item is still derived, and the rows are
			// checked there.
			planOpeningStock(r, nil, nil)
		}
		return
	}
	writeProducts(r, products, inventory, rows, invRows)
}

// fileProducts gives each Ready products row its id and files the texts a
// Desktop report names an item by (spec 5.1), the hidden record, and the ref
// of each product by name, in row order.
func fileProducts(r *run, products sheet, rows []*productRow) {
	for _, p := range rows {
		if p.status == api.StatusReady {
			p.id = r.id()
			p.fields["id"] = p.id
			r.addHidden(products, "products", p.row.Number, p.id, "")
		}
		r.addListItem(products, p)
	}
	for _, p := range rows {
		if p.status == api.StatusReady {
			r.products[r.foldName(p.name)] = productRef{id: p.id, typ: p.typ}
		}
	}
	for _, p := range rows {
		// A Books product that a name already finds keeps its ref, with its
		// inactive flag.
		if _, known := r.products[r.foldName(p.name)]; p.status == api.StatusSkipped && p.id != "" && !known {
			r.products[r.foldName(p.name)] = productRef{id: p.id, typ: p.typ}
		}
	}
}

// writeProducts links the Inventory value rows to their items, applies the
// stock rule, and writes the Ready products and the rows of both files.
func writeProducts(r *run, products, inventory sheet, rows []*productRow, invRows []*inventoryRow) {
	_, hasInventory := r.sheets["inventory"]
	linkInventory(r, inventory, rows, invRows)
	noStock, stocked, stockNote := "", false, ""
	if r.req.History {
		noStock, stocked = planOpeningStock(r, rows, invRows)
	} else {
		noStock = inventoryDateRule(r, inventory, hasInventory, invRows)
	}

	var writes []pendingWrite
	for _, p := range rows {
		if p.status != api.StatusReady {
			continue
		}
		if p.typ == "inventory" && noStock != "" {
			// The opening-entry refusal names every Inventory item; a date
			// rule names only an item that has stock to refuse.
			if noStock == msgOpeningStockRefused || r.req.History || hasInventory || p.quantity != 0 {
				p.details = append(p.details, noStock)
			}
		} else if p.typ == "inventory" && !r.req.History {
			// With Include history on, planOpeningStock set the opening
			// fields already.
			if hasStock, note := openingStock(r, products, p, hasInventory); hasStock {
				stocked = true
				if note != "" {
					stockNote = note
				}
			}
		}
		// Books refuses a new product with an inactive account, also when the
		// product is inactive itself; an item with opening stock posts it.
		for _, field := range []string{"income_account", "expense_account", "asset_account"} {
			if id, ok := p.fields[field].(string); ok {
				r.use(id)
			}
		}
		finishes := []string{"products"}
		if p.inventory != nil && p.inventory.status == "" {
			p.inventory.status = api.StatusReady
			finishes = append(finishes, "inventory")
		}
		writes = append(writes, pendingWrite{
			write: api.RecordWrite{
				Op: api.OpCreate, Collection: "books_products", ID: p.id, Body: body(p.fields),
				Row: p.row.Number, Name: p.fullName, Kind: "products",
			},
			finishes: finishes,
		})
	}
	r.addGroups("products", productGroupSize, writes)
	if stockNote != "" {
		r.note(stockNote)
	}
	if stocked && !r.req.Snapshot.CostingLocked {
		r.note(fmt.Sprintf(noteCostingLockF, costingLabel[r.req.Snapshot.CostingMethod]))
	}
	for _, p := range rows {
		r.addRow("products", rowOf(p.row, p.fullName, p.details, p.status, p.reason))
	}
	for _, inv := range invRows {
		finishInventoryRow(r, inv)
		var details []string
		if inv.detail != "" {
			details = []string{inv.detail}
		}
		r.addRow("inventory", rowOf(inv.row, inv.name, details, inv.status, inv.reason))
	}
}

// inventoryDateRule applies the date rules of the starting date to the
// opening stock: when the Inventory value file is not as of the starting
// date, or the books are closed through it, every Inventory value row is an
// Error with that reason. Else, when Books has an opening balance entry, an
// Inventory value row of a product in Books is Skipped as existing and every
// other row is an Error with msgOpeningStockRefused. It answers the detail of
// an Inventory item that then gets no opening stock, or "" when the stock may
// be imported.
func inventoryDateRule(r *run, s sheet, hasInventory bool, invRows []*inventoryRow) string {
	asOf := ""
	if hasInventory {
		asOf = s.table.AsOf
	}
	problem := r.dateProblem(asOf)
	if problem == "" {
		if !r.booksHasOpeningEntry() {
			if hasInventory && s.table.Source == api.SourceDesktop {
				// Spec 5.4.3: the Desktop Summary has no as-of title.
				r.note(fmt.Sprintf(noteDesktopNoDayF, r.req.Date))
			}
			return ""
		}
		// Books posts opening stock against Opening Balance Equity
		// (../books/server/stock_posting.go), and the opening entry in Books
		// holds the inventory amount already.
		problem = msgOpeningStockRefused
	}
	for _, inv := range invRows {
		// A product in Books gets no stock from this run, so its row would
		// not count the inventory twice.
		if problem == msgOpeningStockRefused && inventoryInBooks(r, inv) {
			inv.status, inv.reason = api.StatusSkipped, reasonExists
			continue
		}
		inv.status, inv.reason = api.StatusError, problem
	}
	switch {
	case problem == msgOpeningStockRefused:
		return msgOpeningStockRefused
	case r.closedProblem() != "":
		return fmt.Sprintf(detailClosedF, r.req.Snapshot.CloseDate)
	}
	return detailInvFileErrors
}

// readProducts applies the rules of each products row that need no other
// file row: the name, a repeated name, a Books product that matches, the
// type, the amounts and the accounts.
func readProducts(r *run, s sheet) []*productRow {
	var rows []*productRow
	leafCount := map[string]int{}
	for _, row := range s.table.Rows {
		p := &productRow{row: row, fullName: strings.TrimSpace(s.cell(row, "name")), cost: -1}
		p.name = p.fullName
		if i := strings.LastIndex(p.fullName, ":"); i >= 0 {
			p.name = strings.TrimSpace(p.fullName[i+1:])
		}
		leafCount[r.foldName(p.name)]++
		rows = append(rows, p)
	}
	byName := firstRows{}
	for _, p := range rows {
		// Two rows whose names without the category would be the same keep
		// their full names.
		if leafCount[r.foldName(p.name)] > 1 {
			p.name = p.fullName
		}
		readProduct(r, s, p, byName)
	}
	return rows
}

func readProduct(r *run, s sheet, p *productRow, byName firstRows) {
	fail := func(reason string) { p.status, p.reason = api.StatusError, reason }
	row := p.row
	switch {
	case p.name == "":
		fail(msgNoName)
		return
	case tooLong(p.name, maxNameLength):
		fail(msgNameTooLong)
		return
	}
	if first, twice := byName.earlier(r.foldName(p.name), row.Number); twice {
		fail(fmt.Sprintf(msgSameNameF, first))
		return
	}
	typeCell := strings.TrimSpace(s.cell(row, "type"))
	typ, detail, skip, known := itemType(s, typeCell)
	p.typ = typ
	for _, name := range []string{p.name, p.fullName} {
		if id, typ, ok := r.productByName(name); ok {
			p.status, p.reason, p.id, p.typ = api.StatusSkipped, reasonExists, id, typ
			return
		}
	}
	switch {
	case typeCell == "":
		fail(msgNoTypeCell)
		return
	case !known:
		fail(fmt.Sprintf(msgUnknownType, typeCell))
		return
	case skip != "":
		p.status, p.reason = api.StatusSkipped, skip
		return
	}
	p.fields = map[string]any{"type": typ, "name": p.name}
	if detail != "" {
		p.details = append(p.details, detail)
	}
	if sku := strings.TrimSpace(s.cell(row, "sku")); tooLong(sku, maxSKULength) {
		p.details = append(p.details, detailSKUTooLong)
	} else {
		p.fields["vendor_part_no"] = sku
	}
	if price, problem := amountCell(s.cell(row, "sales_price"), msgPriceAmount, msgPriceNegative); problem != "" {
		fail(problem)
		return
	} else if price >= 0 {
		p.fields["price"] = price
	}
	cost, problem := amountCell(s.cell(row, "purchase_cost"), msgCostAmount, msgCostNegative)
	if problem != "" {
		fail(problem)
		return
	}
	p.cost = cost
	if text := s.cell(row, "quantity"); typ == "inventory" && strings.TrimSpace(text) != "" {
		quantity, decimals, ok := ParseQuantity(text)
		if !ok {
			fail(msgQuantityNumber)
			return
		}
		p.quantity, p.decimals = quantity, decimals
	}
	if problem := productAccounts(r, s, p); problem != "" {
		fail(problem)
		return
	}
	switch {
	case p.fields["expense_account"] != nil, p.defaultCostAccount:
		p.fields["purchases"] = true
		if cost >= 0 {
			p.fields["cost"] = cost
		}
	case cost >= 0:
		p.details = append(p.details, detailCostDropped)
	}
	p.status = api.StatusReady
}

// amountCell reads an amount cell as cents, -1 for a blank cell. It answers
// the reason of an Error for a cell that is not an amount or is below zero.
func amountCell(text, notAmount, negative string) (int64, string) {
	if strings.TrimSpace(text) == "" {
		return -1, ""
	}
	cents, ok := ParseCents(text)
	switch {
	case !ok:
		return 0, notAmount
	case cents < 0:
		return 0, negative
	}
	return cents, ""
}

// productAccounts matches the account cells of a row to accounts of the plan
// or of Books and applies the Books rules of ../books/server/products.go and
// product_stock.go. A blank expense or inventory asset cell sends no key:
// Books gives an Inventory item its default account.
func productAccounts(r *run, s sheet, p *productRow) string {
	income, expense := productAccountCells(r, s, p.row)
	if income == "" {
		return msgIncomeRequired
	}
	account, problem := usableAccount(r, income)
	if problem != "" {
		return problem
	}
	if account.typ != "income" && account.typ != "other_income" {
		return fmt.Sprintf(msgNotIncomeF, income)
	}
	p.fields["income_account"] = account.id

	if expense != "" {
		account, problem := usableAccount(r, expense)
		switch {
		case problem != "":
			return problem
		case account.typ == "accounts_receivable" || account.typ == "accounts_payable":
			return fmt.Sprintf(msgLedgerExpenseF, expense)
		case s.lists != nil && p.typ == "inventory" && account.typ != "cost_of_goods_sold":
			// Rule 4.6.3: a Desktop Inventory item may cost to an Expense
			// account, which Books refuses; Books gives it its default one.
			// An AR or AP cost account stays the cutover's Error above.
			p.defaultCostAccount = true
			p.details = append(p.details, fmt.Sprintf(detailCostAccountF, expense))
		case p.typ == "inventory" && account.typ != "cost_of_goods_sold":
			return notTypeMessage(expense, "cost_of_goods_sold")
		}
		if !p.defaultCostAccount {
			p.fields["expense_account"] = account.id
		}
	}
	if p.typ != "inventory" {
		return ""
	}
	if asset := strings.TrimSpace(s.cell(p.row, "inventory_account")); asset != "" {
		account, problem := usableAccount(r, asset)
		switch {
		case problem != "":
			return problem
		case account.typ != "other_current_asset":
			return notTypeMessage(asset, "other_current_asset")
		}
		p.fields["asset_account"] = account.id
	}
	return ""
}

// productAccountCells answers the income and expense account cells of a row.
// For a row of a lists file (spec 4.6), an item with no COGSACCNT whose ACCNT
// account is not of type income or other income has ACCNT as its expense
// account and no income account; an ACCNT that finds no account stays the
// income account, so the row gets the not-found Error.
func productAccountCells(r *run, s sheet, row Row) (income, expense string) {
	income = strings.TrimSpace(s.cell(row, "income_account"))
	expense = strings.TrimSpace(s.cell(row, "expense_account"))
	if s.lists == nil || expense != "" || income == "" {
		return income, expense
	}
	if account, ok := r.findAccount(income); ok && account.typ != "income" && account.typ != "other_income" {
		return "", income
	}
	return income, expense
}

// itemType answers the Books product type of a type cell, the row's detail,
// and the reason of a Skipped row: by spec 4.6 for a lists file, else by
// productTypeOf, where a bundle is Skipped.
func itemType(s sheet, typeCell string) (typ, detail, skip string, known bool) {
	if s.lists != nil {
		return desktopItemType(typeCell)
	}
	typ, known = productTypeOf[Fold(typeCell)]
	if known && typ == "" {
		skip = reasonBundle
	}
	return typ, "", skip, known
}

// notTypeMessage is "<account> is not a <Type label> account.", with "an"
// before a vowel.
func notTypeMessage(account, typeKey string) string {
	label := typeLabel(typeKey)
	article := ""
	if strings.ContainsRune("AEIOUaeiou", rune(label[0])) {
		article = "n"
	}
	return fmt.Sprintf(msgNotTypeF, account, article, label)
}

func usableAccount(r *run, name string) (accountRef, string) {
	account, ok := r.findAccount(name)
	switch {
	case !ok:
		return accountRef{}, fmt.Sprintf(msgNoAccountF, name)
	case account.inactive:
		return accountRef{}, fmt.Sprintf(msgInactiveF, name)
	}
	return account, ""
}

// readInventoryRows reads the quantity and the value of each row of the
// Inventory value file.
func readInventoryRows(r *run, s sheet, present bool) []*inventoryRow {
	if !present {
		return nil
	}
	var rows []*inventoryRow
	byName := firstRows{}
	for _, row := range s.table.Rows {
		inv := &inventoryRow{row: row, name: strings.TrimSpace(s.cell(row, "name"))}
		rows = append(rows, inv)
		fail := func(reason string) { inv.status, inv.reason = api.StatusError, reason }
		if inv.name == "" {
			fail(msgNoName)
			continue
		}
		// A Desktop row names its item with the group path above it: two
		// sub-items of one name are under two groups.
		key := r.foldName(inv.name)
		if s.table.Source == api.SourceDesktop {
			key = r.foldName(strings.Join(append(append([]string{}, row.Group...), inv.name), ":"))
		}
		if first, twice := byName.earlier(key, row.Number); twice {
			fail(fmt.Sprintf(msgSameNameF, first))
			continue
		}
		quantity, decimals, ok := ParseQuantity(s.cell(row, "quantity"))
		if !ok {
			fail(msgInvQuantity)
			inv.unread = true
			continue
		}
		value, ok := ParseCents(s.cell(row, "value"))
		if !ok {
			fail(msgInvValue)
			inv.unread = true
			continue
		}
		inv.quantity, inv.decimals, inv.value = quantity, decimals, value
	}
	return rows
}

// linkInventory gives each Inventory item its row of the Inventory value
// file: for a Desktop file the item that the row's text names (spec 5.1),
// else by name, with or without its category. A later row of the same item
// is an Error that names the first.
func linkInventory(r *run, s sheet, products []*productRow, invRows []*inventoryRow) {
	itemOf := inventoryItems(r, products)
	if s.table.Source == api.SourceDesktop {
		itemOf = desktopInventoryItems(r, products)
	}
	for _, inv := range invRows {
		if inv.name == "" {
			continue
		}
		p, ok := itemOf(inv)
		if !ok {
			continue
		}
		inv.product = p
		if p.firstInventoryRow != 0 {
			if inv.status == "" {
				inv.status, inv.reason = api.StatusError, fmt.Sprintf(msgSameNameF, p.firstInventoryRow)
			}
			continue
		}
		p.firstInventoryRow = inv.row.Number
		if inv.status == "" {
			p.inventory = inv
		} else {
			p.details = append(p.details, fmt.Sprintf(detailInvRowErrorF, inv.row.Number))
		}
	}
}

// inventoryItems finds the Inventory item of a row by its name, with or
// without its category.
func inventoryItems(r *run, products []*productRow) func(inv *inventoryRow) (*productRow, bool) {
	items := map[string]*productRow{}
	for _, p := range products {
		if p.typ != "inventory" {
			continue
		}
		for _, name := range []string{p.name, p.fullName} {
			if _, taken := items[r.foldName(name)]; !taken && name != "" {
				items[r.foldName(name)] = p
			}
		}
	}
	return func(inv *inventoryRow) (*productRow, bool) {
		p, ok := items[r.foldName(inv.name)]
		if !ok {
			p, ok = items[leafOf(r.foldName(inv.name))]
		}
		return p, ok
	}
}

// desktopInventoryItems finds the Inventory item of a Desktop row: the
// products row of the item that findReportItem answers for the row's text
// and its group path.
func desktopInventoryItems(r *run, products []*productRow) func(inv *inventoryRow) (*productRow, bool) {
	byID := map[string]*productRow{}
	for _, p := range products {
		if p.typ == "inventory" && p.id != "" {
			byID[p.id] = p
		}
	}
	return func(inv *inventoryRow) (*productRow, bool) {
		ref, ok := r.findReportItem(inv.name, inv.row.Group)
		if !ok {
			return nil, false
		}
		p, ok := byID[ref.id]
		return p, ok
	}
}

// openingStock sets the opening fields of a Ready Inventory item: from its
// row of the Inventory value file; else, with no such file, the QNTY at the
// VALUE of a lists row (spec 4.6.5) or the quantity on hand at the purchase
// cost. It answers whether the item has opening stock, and the note of where
// the stock came from ("" for the Inventory value file).
func openingStock(r *run, s sheet, p *productRow, hasInventoryFile bool) (bool, string) {
	quantity, decimals, value := p.quantity, p.decimals, int64(0)
	note, valueOK, valueText := "", true, ""
	switch {
	case p.inventory != nil:
		quantity, decimals, value = p.inventory.quantity, p.inventory.decimals, p.inventory.value
	case hasInventoryFile:
		return false, ""
	case s.lists != nil:
		valueText = strings.TrimSpace(s.listCell(p.row, "VALUE"))
		value, valueOK = ParseCents(valueText)
		note = fmt.Sprintf(noteListsStockF, s.lists.ExportDay)
	default:
		note = noteNoValuation
	}
	// A refused quantity comes before a VALUE that is not an amount.
	if quantity != 0 && quantityRefusal(quantity, decimals) == "" {
		if !valueOK {
			p.details = append(p.details, fmt.Sprintf(detailListsValueF, valueText))
			return false, ""
		}
		if note == noteNoValuation {
			value = quantityValue(quantity, max(p.cost, 0))
		}
	}
	if !setOpeningStock(r, p, quantity, decimals, value, r.req.Date) {
		return false, ""
	}
	return true, note
}

// quantityRefusal answers the detail of an opening quantity that Books does
// not take, or "".
func quantityRefusal(quantity float64, decimals int) string {
	switch {
	case quantity < 0:
		return detailBelowZero
	case quantity > maxOpeningQuantity:
		return detailQuantityOver
	case decimals > maxQuantityDecimals:
		return detailDecimals
	}
	return ""
}

// setOpeningStock sets the opening fields of a Ready Inventory item, dated
// day, when Books takes the quantity and the value; else it adds the detail
// of the refusal. A quantity of 0 gives no stock and no detail. It answers
// whether the item has opening stock.
func setOpeningStock(r *run, p *productRow, quantity float64, decimals int, value int64, day string) bool {
	if quantity == 0 {
		return false
	}
	refusal := quantityRefusal(quantity, decimals)
	switch {
	case refusal != "":
	case value < 0:
		refusal = detailValueNegative
	case value > maxOpeningValue:
		refusal = detailValueOver
	}
	if refusal != "" {
		p.details = append(p.details, refusal)
		return false
	}
	assetID, ok := p.fields["asset_account"].(string)
	if !ok {
		assetID, ok = r.inventoryAssetAccount()
	}
	if !ok {
		p.details = append(p.details, detailNoAsset)
		return false
	}
	p.fields["opening_quantity"] = quantity
	p.fields["opening_value"] = value
	p.fields["opening_date"] = day
	r.openingValues[assetID] += value
	// Books posts the opening stock to the asset account against the first
	// ACTIVE Opening Balance Equity account, and makes a second one when it
	// finds none (../books/server/stock_posting.go:66,
	// document_posting.go:163-192): the plan's must stay active.
	r.use(p.id)
	r.use(assetID)
	if obe, problem := r.openingBalanceEquity(); problem == "" {
		r.use(obe.id)
	}
	return true
}

// quantityValue is quantity × cost cents, rounded half away from zero to a
// cent. The quantity is above zero with at most 2 decimals; the product
// works on hundredths of a unit, so it does no float arithmetic on money.
// A product over the Books bound answers maxOpeningValue + 1, so an int64
// never overflows.
func quantityValue(quantity float64, cost int64) int64 {
	hundredths := big.NewInt(int64(quantity*100 + 0.5))
	cents := hundredths.Mul(hundredths, big.NewInt(cost))
	cents.Add(cents, big.NewInt(50)).Quo(cents, big.NewInt(100))
	if cents.Cmp(big.NewInt(maxOpeningValue)) > 0 {
		return maxOpeningValue + 1
	}
	return cents.Int64()
}

// inventoryAssetAccount answers the one account of the plan or of Books with
// the detail type inventory.
func (r *run) inventoryAssetAccount() (string, bool) {
	ids := map[string]bool{}
	for _, a := range r.accounts {
		if a.detail == "inventory" {
			ids[a.id] = true
		}
	}
	if len(ids) != 1 {
		return "", false
	}
	for id := range ids {
		return id, true
	}
	return "", false
}

// finishInventoryRow sets the status of an Inventory value row that its
// product did not make Ready: Skipped when the item is in Books, else an
// Error that names it.
func finishInventoryRow(r *run, inv *inventoryRow) {
	if inv.status != "" {
		return
	}
	if inventoryInBooks(r, inv) {
		inv.status, inv.reason = api.StatusSkipped, reasonExists
		return
	}
	inv.status, inv.reason = api.StatusError, fmt.Sprintf(msgNoInventoryItemF, inv.name)
}

// inventoryInBooks answers whether the item of an Inventory value row is in
// Books: its products row is Skipped as existing, or, with no products row,
// Books has an Inventory product that the row names.
func inventoryInBooks(r *run, inv *inventoryRow) bool {
	if p := inv.product; p != nil {
		return p.status == api.StatusSkipped && p.reason == reasonExists
	}
	ref, ok := r.findReportItem(inv.name, inv.row.Group)
	return ok && ref.typ == "inventory"
}
