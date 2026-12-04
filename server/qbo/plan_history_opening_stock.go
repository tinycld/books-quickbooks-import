package qbo

import (
	"fmt"
	"math"
	"slices"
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

// planOpeningStock is the stock rule of planProducts with Include history on.
// With the Journal, the Inventory value file and the Inventory history file,
// and no date rule or opening balance entry that refuses the stock, each
// Ready Inventory item gets the opening stock of its Summary less the period
// on the opening day. Every other run keeps historyStockRule. It answers the
// detail of every Inventory item when no item gets stock for a reason of the
// whole run, else "", and whether an item got opening fields. It checks the
// rows of the Inventory history last.
func planOpeningStock(r *run, products []*productRow, invRows []*inventoryRow) (noStock string, stocked bool) {
	defer r.stock.check(r)
	summary, hasSummary := r.sheets["inventory"]
	if r.stock == nil || !hasSummary {
		return historyStockRule(r, products, invRows), false
	}
	items := deriveOpenings(r, products, invRows)
	if r.dateProblem(summary.table.AsOf) != "" || r.booksHasOpeningEntry() {
		return historyStockRule(r, products, invRows), false
	}
	for _, o := range items {
		if o.unknown != "" {
			unknownOpening(r, o)
			continue
		}
		// A Summary quantity of more than 2 decimals has no derivation in
		// hundredths: the item gets detailDecimals below.
		if o.decimals <= maxQuantityDecimals && (o.hasPeriod || o.opening() != (openingStockOf{})) {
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
	return "", stocked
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
		if inv.product != nil || inv.status != "" {
			continue
		}
		if ref, ok := r.findReportItem(inv.name, inv.row.Group); ok && ref.typ == "inventory" {
			item(ref.id, inv.name).setSummary(inv)
		}
	}
	desktop := r.sheets[api.KindInventoryHistory].table.Source == api.SourceDesktop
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
			if o.unknown == "" && stockRowUnknown(r, desktop, st) {
				o.unknown = fmt.Sprintf(msgStockUnknownF, st.row.Number)
			}
		}
		if o.unknown == "" && o.decimals <= maxQuantityDecimals {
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

// unknownStockProblems are the cell problems of a stock row whose numbers are
// not in the period sums as they should be: a quantity, a cost or a date that
// is not read, or a Desktop report that does not start at the first row.
var unknownStockProblems = []string{msgStockQuantity, msgStockDecimals, msgStockQuantityOver, msgStockCost, msgStockNoDate}

// unknownStockPrefixes are the texts before the first verb of the formatted
// problems of unknownStockProblems.
var unknownStockPrefixes = []string{formatPrefix(msgStockDateF), formatPrefix(msgStockNotFirstF)}

func formatPrefix(format string) string {
	before, _, _ := strings.Cut(format, "%")
	return before
}

// stockRowUnknown answers whether a row makes the opening of its item not
// known (rule 7): a row of the period or with no date that is read, with a
// problem of unknownStockProblems; or a row of a Desktop sheet with an Asset
// Value that is not read, on or before the Starting date: its change goes into
// the value of the next row.
func stockRowUnknown(r *run, desktop bool, st *stockRow) bool {
	for _, problem := range st.problems {
		if desktop && problem == msgStockAssetValue && (st.day == "" || st.day <= r.req.Date) {
			return true
		}
		if st.day != "" && !r.inPeriod(st.day) {
			continue
		}
		if slices.Contains(unknownStockProblems, problem) {
			return true
		}
		for _, prefix := range unknownStockPrefixes {
			if strings.HasPrefix(problem, prefix) {
				return true
			}
		}
	}
	return false
}

// unknownOpening applies rule 7 to an item whose opening is not known: a new
// item is an Error and is not created, and each of its rows of the period
// without an Error of its own gets the same Error; no opening balance entry
// is written. A product in Books keeps its row.
func unknownOpening(r *run, o *itemOpening) {
	if r.balancesProblem == "" {
		r.balancesProblem = o.name + ": " + o.unknown
	}
	p := o.product
	if p == nil || p.status != api.StatusReady {
		return
	}
	p.status, p.reason = api.StatusError, o.unknown
	r.unfileProduct(p)
	for _, st := range o.rows {
		if r.inPeriod(st.day) {
			st.fail(o.unknown)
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
