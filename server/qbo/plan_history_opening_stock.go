package qbo

import (
	"fmt"
	"math"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The opening stock at the history start (spec 10.5): the Inventory Valuation
// Summary less the stock changes of the period.

const (
	detailOpeningStockF = "On hand %s and value %s, less the period's %s and %s: opening stock %s at %s."
	noteNoDetailF       = "No Inventory Valuation Detail: the stock of %s comes in at the history start, and the stock changes of the period are not brought."
	msgStockUnknownF    = "The opening stock of this item is not known: row %d of the Inventory history file has an error. Correct the row, then import again."
	// msgInvRowErrorF is the reason of an item whose Inventory value row has
	// an Error of its own: it has no Summary.
	msgInvRowErrorF        = "Row %d of the Inventory value file has an error."
	detailOpeningValueOnly = "No opening stock: the quantity is 0 and the value is not."
	msgNewItemAfterOpening = "This item has opening stock, and Books has opening balances already: void the opening balance entry in Books, then import again."
)

// openingStockOf is an opening stock: the quantity in hundredths of a unit
// and the value in cents.
type openingStockOf struct {
	hundredths, value int64
}

// itemOpening is the derivation of the opening stock of one item: its
// Summary less the sums of its stock rows of the period.
type itemOpening struct {
	id, name string
	product  *productRow
	inv      *inventoryRow
	rows     []*stockRow
	summary  openingStockOf
	// decimals is the number of decimals of the Summary quantity.
	decimals int
	period   openingStockOf
	// hasPeriod is true when the item has a stock row of the period.
	hasPeriod bool
	// unknown is the reason when the opening is not known, else "".
	unknown string
}

func (o *itemOpening) opening() openingStockOf {
	return openingStockOf{hundredths: o.summary.hundredths - o.period.hundredths, value: o.summary.value - o.period.value}
}

// detail is detailOpeningStockF of the item.
func (o *itemOpening) detail() string {
	open := o.opening()
	return fmt.Sprintf(detailOpeningStockF,
		quantityText(o.summary.hundredths), centsText(o.summary.value),
		quantityText(o.period.hundredths), centsText(o.period.value),
		quantityText(open.hundredths), centsText(open.value))
}

// planOpeningStock is the stock rule of planProducts with Include history on
// (spec 10.5). Without the Journal, with a date rule that refuses the stock,
// or with an opening balance entry in Books, no item gets opening stock.
// Else, with the Inventory value file, each Ready Inventory item gets the
// opening stock of its Summary less the period on the opening day; without
// the Inventory history file the period is not known, and the Summary is the
// opening. It answers the detail of every Inventory item when no item gets
// stock for a reason of the whole run, else "", and whether an item got
// opening fields. It checks the rows of the Inventory history last.
func planOpeningStock(r *run, products []*productRow, invRows []*inventoryRow) (noStock string, stocked bool) {
	defer r.stock.check(r)
	if _, hasJournal := r.sheets[api.KindHistory]; !hasJournal {
		// No history comes in, so the rows have the Error of the Trial
		// Balance rows: the one Error note of the missing Journal holds.
		for _, inv := range invRows {
			inv.status, inv.reason = api.StatusError, msgNoJournal
		}
		return detailNoJournalStock, false
	}
	summary, hasSummary := r.sheets[api.KindInventory]
	asOf := ""
	var items []*itemOpening
	if hasSummary {
		asOf = summary.table.AsOf
		items = deriveOpenings(r, products, invRows)
	}
	if problem := r.dateProblem(asOf); problem != "" {
		for _, inv := range invRows {
			inv.status, inv.reason = api.StatusError, problem
		}
		if r.closedProblem() != "" {
			return fmt.Sprintf(detailClosedF, r.req.Snapshot.CloseDate), false
		}
		return detailInvFileErrors, false
	}
	if r.booksHasOpeningEntry() {
		refuseOpeningStock(r, items, invRows)
		return msgOpeningStockRefused, false
	}
	if !hasSummary {
		// Task 20 brings the opening stock of the Inventory history alone.
		return "", false
	}
	if r.stock == nil && summary.table.Source == api.SourceDesktop {
		// Spec 5.4.3: without the Detail the Desktop Summary, which names no
		// day, is taken as of the Starting date.
		r.note(fmt.Sprintf(noteDesktopNoDayF, r.req.Date))
	}
	for _, o := range items {
		if o.unknown != "" {
			unknownOpening(r, o)
			continue
		}
		// Without the Inventory history there is no period to show.
		if r.stock != nil && (o.hasPeriod || o.opening() != (openingStockOf{})) {
			switch {
			case o.inv != nil:
				o.inv.detail = o.detail()
			case o.product != nil:
				o.product.details = append(o.product.details, o.detail())
			}
		}
		p := o.product
		if p == nil || p.status != api.StatusReady {
			continue
		}
		open := o.opening()
		switch {
		case o.decimals > maxQuantityDecimals:
			p.details = append(p.details, detailDecimals)
		case open.hundredths == 0 && open.value != 0:
			p.details = append(p.details, detailOpeningValueOnly)
		case setOpeningStock(r, p, float64(open.hundredths)/100, maxQuantityDecimals, open.value, r.openingDay):
			stocked = true
		}
	}
	if r.stock == nil && stocked {
		r.note(fmt.Sprintf(noteNoDetailF, r.req.Date))
	}
	return "", stocked
}

// refuseOpeningStock applies the opening balance entry in Books (cutover rule
// 104, spec 10.5.6): Books posted the opening stock of its products against
// Opening Balance Equity, and the entry holds the inventory amount already.
// An Inventory value row of a product in Books is Skipped as existing, so the
// inventory does not count twice, and every other row is an Error. A new item
// whose opening is not 0 and 0, or not known, is not created: created without
// it, it would stay without it.
func refuseOpeningStock(r *run, items []*itemOpening, invRows []*inventoryRow) {
	for _, inv := range invRows {
		if inventoryInBooks(r, inv) {
			inv.status, inv.reason = api.StatusSkipped, reasonExists
			continue
		}
		inv.status, inv.reason = api.StatusError, msgOpeningStockRefused
	}
	for _, o := range items {
		switch {
		case o.unknown != "":
			refuseNewItem(r, o, o.unknown)
		case o.opening() != (openingStockOf{}):
			refuseNewItem(r, o, msgNewItemAfterOpening)
		}
	}
}

// deriveOpenings computes the opening of each Inventory item of the products
// rows, of the Inventory value rows of products in Books, and of the items of
// the Inventory history (rules 4 to 7 and 12), and keeps the known ones of the
// items with stock rows in r.stock.opening. It answers the items in the order
// of the products rows, then of the Inventory value rows, then of the history.
func deriveOpenings(r *run, products []*productRow, invRows []*inventoryRow) []*itemOpening {
	var order []*itemOpening
	byID := map[string]*itemOpening{}
	item := func(id, name string) *itemOpening {
		o, ok := byID[id]
		if !ok {
			o = &itemOpening{id: id, name: name}
			byID[id] = o
			order = append(order, o)
		}
		return o
	}
	for _, p := range products {
		ready := p.status == api.StatusReady
		exists := p.status == api.StatusSkipped && p.reason == reasonExists
		if p.typ != "inventory" || p.id == "" || !ready && !exists {
			continue
		}
		o := item(p.id, p.fullName)
		o.product = p
		switch {
		case p.inventory != nil:
			o.setSummary(p.inventory)
		case p.firstInventoryRow != 0:
			o.unknown = fmt.Sprintf(msgInvRowErrorF, p.firstInventoryRow)
		}
	}
	for _, inv := range invRows {
		// A later row of the same name is not the item's Summary, and a row
		// with no name names no item.
		if inv.product != nil || inv.status != "" && !inv.unread {
			continue
		}
		ref, ok := r.findReportItem(inv.name, inv.row.Group)
		switch {
		case !ok || ref.typ != "inventory":
		case inv.unread:
			item(ref.id, inv.name).unknown = fmt.Sprintf(msgInvRowErrorF, inv.row.Number)
		default:
			item(ref.id, inv.name).setSummary(inv)
		}
	}
	if r.stock == nil {
		return order
	}
	for _, rows := range r.stock.items {
		id := rows[0].item
		if strings.HasPrefix(id, "\x00") {
			continue
		}
		o := item(id, rows[0].label)
		o.rows = rows
		for _, st := range rows {
			if r.inPeriod(st.day) {
				o.hasPeriod = true
				o.period.hundredths += st.hundredths
				o.period.value += st.value
			}
			if o.unknown == "" && stockRowUnknown(r, st) {
				o.unknown = fmt.Sprintf(msgStockUnknownF, st.row.Number)
			}
		}
		// A Summary quantity of more than 2 decimals is kept rounded to
		// hundredths: the item gets no fields, and a later rule that needs
		// the opening finds it.
		if o.unknown == "" {
			r.stock.opening[id] = o.opening()
		}
	}
	return order
}

// setSummary takes the quantity and the value of the item's Inventory value
// row.
func (o *itemOpening) setSummary(inv *inventoryRow) {
	o.inv = inv
	o.decimals = inv.decimals
	o.summary = openingStockOf{hundredths: int64(math.Round(inv.quantity * 100)), value: inv.value}
}

// stockRowUnknown answers whether a row makes the opening of its item not
// known (rule 7): a row of the period or with no date that is read, whose
// numbers are not read; or a row of a Desktop sheet with an Asset Value that
// is not read, on or before the Starting date: its change goes into the value
// of the next row.
func stockRowUnknown(r *run, st *stockRow) bool {
	if st.valueUnread && (st.day == "" || st.day <= r.req.Date) {
		return true
	}
	return st.unread && (st.day == "" || r.inPeriod(st.day))
}

// unknownOpening applies rule 7 to an item whose opening is not known: a new
// item is an Error and is not created, and each of its rows of the period
// without an Error of its own gets the same Error; no opening balance entry
// is written. A product in Books keeps its row.
func unknownOpening(r *run, o *itemOpening) {
	if r.balancesProblem == "" {
		r.balancesProblem = o.name + ": " + o.unknown
	}
	refuseNewItem(r, o, o.unknown)
}

// refuseNewItem makes the products row of a new item the Error reason and
// takes the product out, and gives each row of the item in the period that
// has no Error of its own the same Error: no adjustment names a product that
// no write creates. A product in Books keeps its row.
func refuseNewItem(r *run, o *itemOpening, reason string) {
	p := o.product
	if p == nil || p.status != api.StatusReady {
		return
	}
	p.status, p.reason = api.StatusError, reason
	r.unfileProduct(p)
	for _, st := range o.rows {
		if r.inPeriod(st.day) {
			st.fail(reason)
		}
	}
}

// unfileProduct takes out what fileProducts filed of a product that is not
// created after all: its ref, its item texts, its hidden record and its id.
// A row of another kind that names it then gets its not-found Error.
func (r *run) unfileProduct(p *productRow) {
	for key, ref := range r.products {
		if ref.id == p.id {
			delete(r.products, key)
		}
	}
	for _, texts := range r.itemTexts {
		for key, refs := range texts {
			kept := refs[:0:0]
			for _, ref := range refs {
				if ref.id != p.id {
					kept = append(kept, ref)
				}
			}
			if len(kept) == 0 {
				delete(texts, key)
			} else {
				texts[key] = kept
			}
		}
	}
	delete(r.hidden, p.id)
	delete(p.fields, "id")
	p.id = ""
}
