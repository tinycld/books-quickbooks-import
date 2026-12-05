package qbo

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The inventory history (the full history design, section 6): the rows of the
// Inventory Valuation Detail become inventory adjustments at QuickBooks'
// quantity and cost. The adjustment posts Inventory Asset, so the journal
// entry of the same transaction posts its Inventory Asset lines to the
// inventory clearing account.

// maxStockQuantity is the Books bound of a line's quantity, in hundredths
// (../books/pb-migrations/2100000038_create_books_inventory.js).
const maxStockQuantity = 100_000_000

const (
	reasonNoChange       = "the row has no quantity and no cost"
	msgStockNoProduct    = "The row has no product."
	msgStockNoDate       = "The row has no date."
	msgStockDateF        = "The date %q is not a date in the format %s."
	msgStockQuantity     = "Qty is not a number."
	msgStockDecimals     = "Qty has more than 2 decimals."
	msgStockQuantityOver = "Qty is over 1,000,000."
	msgStockCost         = "Inventory cost is not an amount."
	msgStockSigns        = "Qty and Inventory cost have opposite signs."
	msgStockRowOrderF    = "The row is dated before row %d of the same item."
	msgStockNotAllDatesF = "%s is %s in this row, and the rows of the file give %s: export the Inventory Valuation Detail report with All Dates."
	msgStockSummaryF     = "%s is %s in this row, and the Inventory Valuation Summary less the later rows gives %s. Export the Inventory Valuation Summary as of the starting date, and the Inventory Valuation Detail with all dates."
	msgStockBelowZeroF   = "Qty on hand is %s after this row: Books does not take stock below 0."
	msgStockValueBelowF  = "Asset value is %s after this row: Books does not take a stock value below 0."
	msgStockValueNoQtyF  = "Qty on hand is 0 and Asset value is %s after this row."
	msgStockFreeDecrease = "The decrease has no Inventory cost and the item has a value: Books would cost it by its costing method."
	msgStockDayOrder     = "Two items give the transactions of this day in a different order."
	detailStockF         = "%s, quantity %s, cost %s."
	labelQuantityAfter   = "Qty on hand"
	labelValueAfter      = "Asset value"
	msgStockNotFirstF    = "The Inventory Valuation Detail does not start at the first transaction of %s: export it with all dates."
	msgStockAssetValue   = "Asset Value is not an amount."
	msgStockItemTwiceF   = "Two items of the Inventory Valuation Detail are the product %s: export the report again, or correct the item names."
)

// historyKey is the key of a transaction: the other three history reports do
// not hold QuickBooks' id, so their rows find a Journal transaction by its
// date, type, number and name.
func historyKey(day, typ, number, name string) string {
	return strings.Join([]string{day, Fold(typ), Fold(number), Fold(name)}, "\x00")
}

// stockRow is one row of the Inventory Valuation Detail.
type stockRow struct {
	row  Row
	name string
	// label is the Product/Service text; item is the Books product, or a
	// name for the rows of a product that was not found.
	label, item, product string
	day                  string
	// hundredths is the quantity change in hundredths of a unit; value is the
	// Inventory cost in cents.
	hundredths, value int64
	key               *stockKey
	// status is "" until the plan knows what it does with the row.
	status, reason string
	detail         string
	// problems are the problems of the cells, kept after the status of the
	// row is set.
	problems []string
	// unread is true when a quantity, a cost or a date of the row is not
	// read, or the Desktop report does not start at the item's first row: the
	// numbers of the row are not in the period sums as they should be.
	unread bool
	// valueUnread is true for a row of a Desktop sheet whose Asset Value is
	// not read: its change goes into the value of the next row.
	valueUnread bool
}

// desktopRowValues gives the rows of one item of a Desktop Valuation Detail,
// in file order, their values: the Asset Value of the row less the last
// Asset Value read above it: a Desktop report has no Inventory cost column.
// When the first row's On Hand is not its Qty, the report does
// not start at the item's first transaction, and no row of it can be costed.
func desktopRowValues(s sheet, rows []*stockRow) {
	if len(rows) == 0 {
		return
	}
	var last int64
	for _, st := range rows {
		after, ok := ParseCents(strings.TrimSpace(s.cell(st.row, "value_after")))
		if !ok {
			st.value = 0
			st.problems = append(st.problems, msgStockAssetValue)
			st.valueUnread = true
			continue
		}
		st.value, last = after-last, after
	}
	first := rows[0]
	onHand, problem := stockHundredths(s.cell(first.row, "quantity_after"))
	if problem == "" && onHand == first.hundredths {
		return
	}
	notFirst := fmt.Sprintf(msgStockNotFirstF, first.label)
	for _, st := range rows {
		st.problems = append(st.problems, notFirst)
		st.unread = true
	}
}

// fail makes a row that is still open an Error. It answers whether the row
// changed.
func (st *stockRow) fail(reason string) bool {
	if st.status != "" {
		return false
	}
	st.status, st.reason = api.StatusError, reason
	return true
}

// stockPart is one adjustment of a key: at most maxAdjustmentLines rows.
type stockPart struct {
	rows []*stockRow
	// tail is the id of the memo tail: QuickBooks' id of the first
	// transaction of the key, then "/2", "/3" for the later parts.
	tail string
	// draft is the id of the draft an earlier run wrote.
	draft  string
	exists bool
}

// stockKey is the rows of one key: one transaction of QuickBooks, or the
// transactions that share a date, type, number and name.
type stockKey struct {
	key, day, title string
	rows            []*stockRow
	entries         []*historyEntry
	parts           []stockPart
	// order is a rank that orders the keys of one day.
	order int
	// outside is true for a key before the history start or after the
	// starting date.
	outside bool
	problem string
	// unshown is the lines of the key's transactions that stay on the
	// inventory asset account because their memo names an item that a Desktop
	// Detail does not show (spec 7.8).
	unshown []unshownLine
}

// unshownLine is a Journal line of an item that the Inventory Valuation
// Detail does not show: the item's name and the line's debit less its credit,
// in cents.
type unshownLine struct {
	item  string
	cents int64
}

func (k *stockKey) fail(reason string) {
	if k.problem == "" {
		k.problem = reason
	}
}

// historyStock is the Inventory Valuation Detail of a run.
type historyStock struct {
	rows []*stockRow
	// keys are in the order of their first rows; items holds the rows of each
	// item in file order, the items in the order of their first rows.
	keys  []*stockKey
	items [][]*stockRow
	// opening is the derived opening stock of each item that has stock rows,
	// by product id (planOpeningStock): also of a product in Books and of an
	// item whose opening fields were refused.
	opening map[string]openingStockOf
	// held is the items whose opening Books holds or gets (rule 14), and
	// unknown the reason of each item whose opening is not known. booksDiffers
	// holds the products in Books whose opening is not the derived one: such a
	// product also does not hold a derived opening of 0 and 0.
	held         map[string]bool
	unknown      map[string]string
	booksDiffers map[string]bool
}

// readHistoryStock reads the Inventory Valuation Detail: the rows, the rows
// of each item with their checks, and the keys with their order in a day. It
// answers nil without the file.
func readHistoryStock(r *run) *historyStock {
	h := readStockRows(r)
	h.check(r)
	return h
}

// readStockRows reads the rows of the Inventory Valuation Detail in the order
// of rule 1: the cells of every row; for a Desktop sheet the values of the
// rows of each item; then the status of each row. It answers nil without the
// file.
func readStockRows(r *run) *historyStock {
	s, ok := r.sheets[api.KindInventoryHistory]
	if !ok {
		return nil
	}
	h := &historyStock{opening: map[string]openingStockOf{}, held: map[string]bool{}, unknown: map[string]string{}, booksDiffers: map[string]bool{}}
	keys := map[string]*stockKey{}
	for _, row := range s.table.Rows {
		st := readStockRow(r, s, row)
		h.rows = append(h.rows, st)
		if st.day == "" {
			continue
		}
		typ, number := strings.TrimSpace(s.cell(row, "type")), strings.TrimSpace(s.cell(row, "number"))
		key := historyKey(st.day, typ, number, strings.TrimSpace(s.cell(row, "name")))
		k, known := keys[key]
		if !known {
			k = &stockKey{key: key, day: st.day, title: historyTitle(typ, number), outside: !r.inPeriod(st.day)}
			keys[key] = k
			h.keys = append(h.keys, k)
		}
		st.key = k
		k.rows = append(k.rows, st)
	}
	repeated := map[*stockRow]bool{}
	if s.table.Source == api.SourceDesktop {
		repeated = desktopGroupValues(s, h.rows)
	}
	items := map[string]int{}
	for _, st := range h.rows {
		if st.item == "" || repeated[st] {
			continue
		}
		i, known := items[st.item]
		if !known {
			i = len(h.items)
			items[st.item] = i
			h.items = append(h.items, nil)
		}
		h.items[i] = append(h.items[i], st)
	}
	for _, st := range h.rows {
		stockStatus(r, st)
	}
	return h
}

// desktopGroupValues gives the rows of each item group of a Desktop sheet
// their values, a group at a time: a difference never crosses two groups. When
// a later group finds a product that an earlier group found, its rows would
// count the stock of the product two times: each gets the problem first, and
// the rows are answered, so that they are not checked with the product's.
func desktopGroupValues(s sheet, rows []*stockRow) map[*stockRow]bool {
	var order []string
	groups := map[string][]*stockRow{}
	for _, st := range rows {
		if st.item == "" {
			continue
		}
		key := Fold(strings.Join(st.row.Group, ":"))
		if _, known := groups[key]; !known {
			order = append(order, key)
		}
		groups[key] = append(groups[key], st)
	}
	repeated := map[*stockRow]bool{}
	first := map[string]struct{ group, label string }{}
	for _, key := range order {
		group := groups[key]
		desktopRowValues(s, group)
		product := group[0].product
		if product == "" {
			continue
		}
		owner, known := first[product]
		if !known {
			first[product] = struct{ group, label string }{key, group[0].label}
			continue
		}
		if owner.group == key {
			continue
		}
		twice := fmt.Sprintf(msgStockItemTwiceF, owner.label)
		for _, st := range group {
			st.problems = append([]string{twice}, st.problems...)
			repeated[st] = true
		}
	}
	return repeated
}

// check checks the rows of each item against what Books takes, from the
// item's opening, then gives each key its place in its day. The rows of the
// period of an item whose opening is not known, or whose opening Books does
// not hold, are Errors first (rule 14): an adjustment on stock that Books does
// not hold gives a wrong quantity.
func (h *historyStock) check(r *run) {
	if h == nil {
		return
	}
	s := r.sheets[api.KindInventoryHistory]
	_, fromSummary := r.sheets[api.KindInventory]
	for _, rows := range h.items {
		id := rows[0].item
		open, known := h.opening[id]
		switch {
		case h.unknown[id] != "":
			failPeriodRows(r, rows, h.unknown[id])
		case known && !h.held[id] && (open != (openingStockOf{}) || h.booksDiffers[id]):
			failPeriodRows(r, rows, fmt.Sprintf(msgStockOpeningF, quantityText(open.hundredths), centsText(open.value)))
		}
		checkStockItem(s, rows, r.historyStart, open, known, fromSummary)
	}
	h.order()
}

// readStockRow reads the cells of one row into the row and its problems; it
// sets no status. A Desktop sheet has no value column: desktopRowValues gives
// the value later.
func readStockRow(r *run, s sheet, row Row) *stockRow {
	st := &stockRow{row: row, label: strings.TrimSpace(s.cell(row, "product"))}
	st.name = historyRowName(s, row)
	if st.label != "" {
		st.name += " · " + st.label
	}
	desktop := s.table.Source == api.SourceDesktop
	ref, found := stockItemOf(r, st.label, row, desktop)
	st.item = "\x00" + Fold(strings.Join(row.Group, ":")+":"+st.label)
	switch {
	case st.label == "":
		st.item = ""
		st.problems = append(st.problems, msgStockNoProduct)
	case !found || ref.typ != "inventory":
		st.problems = append(st.problems, fmt.Sprintf(msgNoInventoryItemF, st.label))
	case ref.inactive:
		st.item = ref.id
		st.problems = append(st.problems, fmt.Sprintf(msgInactiveF, st.label))
	default:
		st.item, st.product = ref.id, ref.id
	}
	if text := strings.TrimSpace(s.cell(row, "date")); text == "" {
		st.problems = append(st.problems, msgStockNoDate)
		st.unread = true
	} else if day, ok := ParseDay(text, s.file.DateFormat); ok {
		st.day = day
	} else {
		st.problems = append(st.problems, fmt.Sprintf(msgStockDateF, text, s.file.DateFormat))
		st.unread = true
	}
	hundredths, problem := stockHundredths(s.cell(row, "quantity"))
	switch {
	case problem != "":
		st.problems = append(st.problems, problem)
		st.unread = true
	default:
		st.hundredths = hundredths
	}
	if text := strings.TrimSpace(s.cell(row, "value")); text != "" && !desktop {
		value, ok := ParseCents(text)
		if !ok {
			st.problems = append(st.problems, msgStockCost)
			st.unread = true
		}
		st.value = value
	}
	return st
}

// stockItemOf finds the product of a row: for a Desktop sheet the item that
// the report text names under the row's parent groups (spec 5.1; the last
// group is the item itself), else the product of the label or of the group
// path.
func stockItemOf(r *run, label string, row Row, desktop bool) (productRef, bool) {
	if desktop {
		parents := row.Group
		if len(parents) > 0 {
			parents = parents[:len(parents)-1]
		}
		return r.findReportItem(label, parents)
	}
	ref, found := r.products[r.foldName(label)]
	if !found && len(row.Group) > 0 {
		ref, found = r.products[r.foldName(strings.Join(row.Group, ":"))]
	}
	return ref, found
}

// stockStatus sets the status of a row from its final value and its
// problems. A row after the starting date is Skipped, whatever its cells
// hold. A row before the history start is Skipped only when its cells hold no
// problem: its numbers feed the running sums of the item.
func stockStatus(r *run, st *stockRow) {
	if (st.hundredths > 0 && st.value < 0) || (st.hundredths < 0 && st.value > 0) {
		st.problems = append(st.problems, msgStockSigns)
	}
	switch {
	case st.day != "" && st.day > r.req.Date:
		st.status, st.reason = api.StatusSkipped, reasonAfterStart
	case len(st.problems) > 0:
		st.fail(st.problems[0])
	case st.day != "" && st.day < r.historyStart:
		st.status, st.reason = api.StatusSkipped, reasonBeforeStart
	case st.hundredths == 0 && st.value == 0:
		st.status, st.reason = api.StatusSkipped, reasonNoChange
	default:
		st.detail = fmt.Sprintf(detailStockF, st.day, quantityText(st.hundredths), centsText(st.value))
	}
}

// stockHundredths reads a quantity text as hundredths of a unit. The second
// answer is the reason when the text is not a number with at most 2 decimals,
// else "".
func stockHundredths(text string) (int64, string) {
	quantity, decimals, ok := ParseQuantity(text)
	switch {
	case !ok:
		return 0, msgStockQuantity
	case decimals > maxQuantityDecimals:
		return 0, msgStockDecimals
	}
	// The bound is tested on the float: a huge float converted to int64 wraps.
	if math.Abs(quantity)*100 > maxStockQuantity {
		return 0, msgStockQuantityOver
	}
	return int64(math.Round(quantity * 100)), ""
}

// quantityText is a quantity in hundredths as text: 250 is "2.5".
func quantityText(hundredths int64) string {
	return strconv.FormatFloat(float64(hundredths)/100, 'f', -1, 64)
}

// checkStockItem checks the rows of one item, in file order, against what
// Books takes: the rows are in date order; the quantity on hand and the asset
// value that the rows add up to are those of the file (else the report is not
// All Dates); the stock never goes below 0; and a decrease without a cost
// leaves no value for Books to cost by its method. It stops at the first row
// with an Error: spread makes each later row of the item an Error.
//
// The sums start from 0. With hasOpening, at the item's first row dated on or
// after start they are set to the opening before the row is added: a row of
// the period is then checked against the opening and the period rows up to
// it. fromSummary says that the opening came from the Inventory Valuation
// Summary, which picks the text of a difference.
func checkStockItem(s sheet, rows []*stockRow, start string, opening openingStockOf, hasOpening, fromSummary bool) {
	var quantity, value int64
	var above *stockRow
	opened := false
	for _, st := range rows {
		if st.status == api.StatusError {
			return
		}
		if above != nil && st.day < above.day {
			st.fail(fmt.Sprintf(msgStockRowOrderF, above.row.Number))
			return
		}
		above = st
		if hasOpening && !opened && st.day >= start {
			quantity, value, opened = opening.hundredths, opening.value, true
		}
		differs := msgStockNotAllDatesF
		if opened && fromSummary {
			differs = msgStockSummaryF
		}
		before := value
		quantity, value = quantity+st.hundredths, value+st.value
		after, hasAfter := stockAfter(s, st.row, "quantity_after", quantity, true)
		valueAfter, hasValueAfter := stockAfter(s, st.row, "value_after", value, false)
		switch {
		case hasAfter:
			st.fail(fmt.Sprintf(differs, labelQuantityAfter, after, quantityText(quantity)))
		case hasValueAfter:
			st.fail(fmt.Sprintf(differs, labelValueAfter, valueAfter, centsText(value)))
		case quantity < 0:
			st.fail(fmt.Sprintf(msgStockBelowZeroF, quantityText(quantity)))
		case value < 0:
			st.fail(fmt.Sprintf(msgStockValueBelowF, centsText(value)))
		case quantity == 0 && value != 0:
			st.fail(fmt.Sprintf(msgStockValueNoQtyF, centsText(value)))
		case st.hundredths < 0 && st.value == 0 && before != 0:
			st.fail(msgStockFreeDecrease)
		}
		if st.status == api.StatusError {
			return
		}
	}
}

// stockAfter answers the text of the row's cell of the field when it is
// mapped, not blank, and not the running sum want.
func stockAfter(s sheet, row Row, field string, want int64, isQuantity bool) (string, bool) {
	text := strings.TrimSpace(s.cell(row, field))
	if text == "" {
		return "", false
	}
	if isQuantity {
		hundredths, problem := stockHundredths(text)
		return text, problem != "" || hundredths != want
	}
	value, ok := ParseCents(text)
	return text, !ok || value != want
}

// order gives each key its place among the adjustments of its day. Books
// applies the stock moves of one day in the order they are posted (measured:
// plan3-measure-order.log), so the adjustments of a day follow the order of
// the rows of each item. Two keys that two items give in a different order
// have no such place: both are Errors.
func (h *historyStock) order() {
	before := map[*stockKey][]*stockKey{}
	for _, rows := range h.items {
		for i := 1; i < len(rows); i++ {
			a, b := rows[i-1].key, rows[i].key
			if a != nil && b != nil && a != b && a.day == b.day {
				before[b] = append(before[b], a)
			}
		}
	}
	const visiting, done = 1, 2
	state := map[*stockKey]int{}
	placed := 0
	// stack is the keys of the visit in progress: a key that comes back to
	// one of them closes a circle, and no key of the circle has a place.
	var stack []*stockKey
	var visit func(k *stockKey)
	visit = func(k *stockKey) {
		state[k] = visiting
		stack = append(stack, k)
		for _, earlier := range before[k] {
			switch state[earlier] {
			case 0:
				visit(earlier)
			case visiting:
				for i := len(stack) - 1; i >= 0; i-- {
					stack[i].fail(msgStockDayOrder)
					if stack[i] == earlier {
						break
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[k] = done
		k.order = placed
		placed++
	}
	for _, k := range h.keys {
		if state[k] == 0 {
			visit(k)
		}
	}
}

// maxAdjustmentLines is the Books bound of the lines of one inventory
// adjustment (../books/server/inventory_adjustment_guards.go).
const maxAdjustmentLines = 500

// postedAdjustmentBody posts a draft adjustment. An adjustment has no
// revision (measured: plan2-measure-post.log, line 17).
const postedAdjustmentBody = `{"status":"posted"}`

const (
	msgStockEarlierF      = "Row %d of the same item has an error."
	msgStockKeyRowF       = "Row %d of the same transaction has an error."
	msgStockNoBlockF      = "The Journal has no transaction %s on %s."
	msgStockBlockF        = "The transaction %s has an error in the Journal: %s"
	msgStockSumsF         = "The Journal gives %s on the inventory asset accounts for this transaction, and the Inventory Valuation Detail gives %s."
	noteInactiveItemF     = "The Inventory Valuation Detail does not show the item %s (it is inactive in QuickBooks). Its stock changes in the Journal, %s in all, stay on the inventory asset account with no quantity."
	msgEntryStockF        = "Row %d of the Inventory history file has an error."
	msgEntryStockKeyF     = "The Inventory history file has an error for this transaction: %s"
	labelInventoryHistory = "Inventory history"
	// noteClearingBalanceF takes the file name and the clearing account name; the
	// A/R Aging Detail and A/P Aging Detail files use it too.
	noteClearingBalanceF      = "The %s file has rows with an Error. Until they come in, the account %s can have a balance that is not 0."
	detailStockEarlierRun     = "Written by an earlier run: the adjustment is posted now."
	detailInventoryAsset      = "inventory"
	adjustmentsCollection     = "books_inventory_adjustments"
	adjustmentLinesCollection = "books_inventory_adjustment_lines"
)

// historyByKey is the transactions of the Journal by key, in file order,
// without those outside the period.
func historyByKey(r *run) map[string][]*historyEntry {
	byKey := map[string][]*historyEntry{}
	for _, e := range r.history {
		b := e.Block
		if !r.inPeriod(b.Day) {
			continue
		}
		key := historyKey(b.Day, b.Type, b.Number, b.Name)
		byKey[key] = append(byKey[key], e)
	}
	return byKey
}

// historyRefs is the records of an earlier run by the id of their memo tail.
func historyRefs(refs []api.HistoryEntryRef) map[string]api.HistoryEntryRef {
	stored := map[string]api.HistoryEntryRef{}
	for _, ref := range refs {
		if id, _, _, ok := historyTail(ref.Memo); ok {
			// The snapshot has no order: a posted record wins over a draft of
			// the same id, or the plan would post a second copy.
			if prev, taken := stored[id]; !taken || (prev.Status == "draft" && ref.Status != "draft") {
				stored[id] = ref
			}
		}
	}
	return stored
}

// docMemo is the memo of an adjustment, an invoice or a bill of the history:
// "QuickBooks <type> <num> [QB <id>]".
func docMemo(title, tailID string) string {
	tail := historyTailText(tailID)
	text, _ := cut(strings.TrimSpace(historyMemoStarter+" "+title), maxMemoLength-len([]rune(tail))-1)
	return strings.TrimSpace(text) + " " + tail
}

// failPending makes an entry that the plan would write an Error. An entry
// that Books holds, or that the plan skips, stays as it is. It answers
// whether the entry changed.
func (e *historyEntry) failPending(reason string) bool {
	if e.status != "" {
		return false
	}
	e.status, e.reason = api.StatusError, reason
	return true
}

// matchHistoryStock matches the rows of each key of the Inventory Valuation
// Detail that planProducts read (r.stock) to the Journal transactions of the
// key. In a matched transaction the lines on an inventory asset account go to
// the inventory clearing account. It runs before settleHistory, which reads
// the stock flag of an entry. It answers nil without the file.
func matchHistoryStock(r *run) *historyStock {
	h := r.stock
	if h == nil {
		return nil
	}
	byKey := historyByKey(r)
	var shown map[string]bool
	if r.source == api.SourceDesktop {
		shown = h.shownItems(r)
	}
	for _, k := range h.keys {
		if !k.outside {
			k.entries = byKey[k.key]
			matchStockKey(r, k, shown)
		}
	}
	return h
}

// shownItems is the Inventory items of the lists file that the Inventory
// Valuation Detail shows, by foldName of their names: those whose last level,
// alone or with a description, is the text of a row (spec 5.1).
func (h *historyStock) shownItems(r *run) map[string]bool {
	labels := map[string]bool{}
	for _, st := range h.rows {
		if st.label != "" {
			labels[r.foldName(st.label)] = true
		}
	}
	shown := map[string]bool{}
	if r.lists == nil {
		return shown
	}
	items := r.lists.Lists[iifItems]
	if items == nil {
		return shown
	}
	for _, row := range items.Rows {
		name := items.cell(row, "NAME")
		levels := strings.Split(name, ":")
		leaf := strings.TrimSpace(levels[len(levels)-1])
		texts := []string{leaf}
		for _, column := range itemDescriptions {
			if desc := items.cell(row, column); desc != "" {
				texts = append(texts, leaf+" ("+desc+")")
			}
		}
		for _, text := range texts {
			if labels[r.foldName(text)] {
				shown[r.foldName(name)] = true
			}
		}
	}
	return shown
}

// journalItemTails are the texts that QuickBooks writes after an item's name
// in the memo of an Inventory Adjust line.
var journalItemTails = []string{" Inventory Adjustment", " Opening balance"}

// journalItemOf answers the name of the Inventory item of the lists file that
// a Journal line's memo names, when shown (the items that the Inventory
// Valuation Detail shows, by foldName) does not hold it (spec 7.8). Less a
// last journalItemTails text, the memo is an item's name (its full name or its
// last level), else its purchase description, else its description. The first
// of these steps that finds an item decides: one item is the answer, two or
// more name none.
func (r *run) journalItemOf(memo string, shown map[string]bool) (string, bool) {
	key := r.foldName(memo)
	for _, tail := range journalItemTails {
		if cut, ok := strings.CutSuffix(key, " "+r.foldName(tail)); ok {
			key = cut
			break
		}
	}
	if key == "" {
		return "", false
	}
	items := r.inventoryListItems()
	for step := range journalItemSteps {
		var found []string
		for _, item := range items {
			if !shown[item.key] && slices.Contains(item.texts[step], key) {
				found = append(found, item.name)
			}
		}
		switch len(found) {
		case 0:
			continue
		case 1:
			return found[0], true
		}
		return "", false
	}
	return "", false
}

// The steps of journalItemOf, the indexes of listItem.texts.
const (
	journalItemByName = iota
	journalItemByPurchaseDesc
	journalItemByDesc
	journalItemSteps
)

// listItem is an Inventory item of the lists file: its name, the name by
// foldName, and the texts by foldName that a memo names it by at each step of
// journalItemOf.
type listItem struct {
	name, key string
	texts     [journalItemSteps][]string
}

// inventoryListItems is the Inventory items of the lists file, read once.
func (r *run) inventoryListItems() []listItem {
	if r.listItems != nil || r.lists == nil {
		return r.listItems
	}
	r.listItems = []listItem{}
	items := r.lists.Lists[iifItems]
	if items == nil {
		return r.listItems
	}
	for _, row := range items.Rows {
		if !strings.EqualFold(items.cell(row, "INVITEMTYPE"), "INVENTORY") {
			continue
		}
		name := items.cell(row, "NAME")
		levels := strings.Split(name, ":")
		item := listItem{name: name, key: r.foldName(name)}
		item.texts[journalItemByName] = []string{item.key, r.foldName(levels[len(levels)-1])}
		item.texts[journalItemByPurchaseDesc] = []string{r.foldName(items.cell(row, "PURCHASEDESC"))}
		item.texts[journalItemByDesc] = []string{r.foldName(items.cell(row, "DESC"))}
		r.listItems = append(r.listItems, item)
	}
	return r.listItems
}

// matchStockKey matches the rows of a key to its Journal transactions: the
// lines of the transactions on inventory asset accounts must add up to the
// Inventory cost of the rows. Then those lines go to the clearing account. In
// a Desktop run (shown is not nil) a line whose memo names an item that the
// Detail does not show (journalItemOf) is not in the sum and stays on its
// account.
func matchStockKey(r *run, k *stockKey, shown map[string]bool) {
	var unshown []unshownLine
	isUnshown := func(line historyEntryLine) (string, bool) {
		if shown == nil {
			return "", false
		}
		return r.journalItemOf(line.Description, shown)
	}
	var cost, asset int64
	open := 0
	for _, st := range k.rows {
		if st.status == api.StatusError {
			return
		}
		cost += st.value
		if st.status == "" {
			open++
		}
	}
	for _, e := range k.entries {
		if e.status == api.StatusError {
			return
		}
		for _, line := range e.Lines {
			if line.account.detail != detailInventoryAsset {
				continue
			}
			if item, ok := isUnshown(line); ok {
				unshown = append(unshown, unshownLine{item: item, cents: line.Debit - line.Credit})
				continue
			}
			asset += line.Debit - line.Credit
		}
	}
	switch {
	case k.problem != "":
		return
	case len(k.entries) == 0:
		// Rows that the plan skips need no transaction.
		if open > 0 {
			k.fail(fmt.Sprintf(msgStockNoBlockF, k.title, k.day))
		}
		return
	case asset != cost:
		k.fail(fmt.Sprintf(msgStockSumsF, centsText(asset), centsText(cost)))
		return
	case open == 0:
		k.unshown = unshown
		return
	}
	clearing, problem := r.clearingAccount(clearingStock)
	if problem != "" {
		k.fail(problem)
		return
	}
	k.unshown = unshown
	for _, e := range k.entries {
		for i := range e.Out {
			if e.Out[i].account.detail != detailInventoryAsset {
				continue
			}
			if _, ok := isUnshown(e.Out[i]); !ok {
				e.Out[i].account = clearing
				e.stock = true
			}
		}
	}
}

// settle cuts the open rows of each key into adjustments and applies the
// rules that need the Books records: an adjustment that an earlier run wrote,
// and the close date. It runs after settleHistory.
func (h *historyStock) settle(r *run) {
	if h == nil {
		return
	}
	stored := historyRefs(r.req.Snapshot.HistoryAdjustments)
	closeDate := r.req.Snapshot.CloseDate
	for _, k := range h.keys {
		if k.outside || k.problem != "" || len(k.entries) == 0 {
			continue
		}
		var open []*stockRow
		for _, st := range k.rows {
			if st.status == "" {
				open = append(open, st)
			}
		}
		for start := 0; start < len(open); start += maxAdjustmentLines {
			part := stockPart{rows: open[start:min(start+maxAdjustmentLines, len(open))], tail: k.entries[0].Block.ID}
			if n := len(k.parts) + 1; n > 1 {
				part.tail = fmt.Sprintf("%s/%d", part.tail, n)
			}
			ref, known := stored[part.tail]
			switch {
			case known && ref.Status != "draft":
				part.exists = true
				for _, st := range part.rows {
					st.status, st.reason = api.StatusSkipped, reasonExists
				}
			// Reachable: the Journal transaction of a closed key may exist posted
			// (Skipped before settleHistory reads the close date); see
			// TestPlanHistoryStock_TheCloseDate.
			case closeDate != "" && k.day <= closeDate:
				k.fail(fmt.Sprintf(msgClosedF, closeDate))
			case known:
				part.draft = ref.ID
			}
			k.parts = append(k.parts, part)
		}
	}
}

// spread carries an Error on: from a row to its key, between a key and its
// Journal transactions, and from a row to each later row of the same item
// (Books would cost those from other stock). It answers whether a row or an
// entry changed; the driver calls it until nothing changes.
func (h *historyStock) spread() bool {
	if h == nil {
		return false
	}
	changed := false
	for _, k := range h.keys {
		if k.outside {
			continue
		}
		for _, st := range k.rows {
			if k.problem == "" && st.status == api.StatusError {
				k.problem = fmt.Sprintf(msgStockKeyRowF, st.row.Number)
			}
		}
		for _, e := range k.entries {
			if k.problem == "" && e.status == api.StatusError {
				k.problem = fmt.Sprintf(msgStockBlockF, e.name(), e.reason)
			}
		}
		if k.problem == "" {
			continue
		}
		for _, st := range k.rows {
			changed = st.fail(k.problem) || changed
		}
		// The entry names the first row with the Error. A key whose rows the
		// plan all skips has none: the entry gets the problem of the key.
		reason := fmt.Sprintf(msgEntryStockKeyF, k.problem)
		for i := len(k.rows) - 1; i >= 0; i-- {
			if k.rows[i].status == api.StatusError {
				reason = fmt.Sprintf(msgEntryStockF, k.rows[i].row.Number)
			}
		}
		for _, e := range k.entries {
			changed = e.failPending(reason) || changed
		}
	}
	for _, rows := range h.items {
		failed := 0
		for _, st := range rows {
			switch {
			case failed != 0:
				changed = st.fail(fmt.Sprintf(msgStockEarlierF, failed)) || changed
			case st.status == api.StatusError:
				failed = st.row.Number
			}
		}
	}
	return changed
}

// finish adds the adjustments to the documents of the run and adds the row of
// each row of the file. It runs after the last spread.
func (h *historyStock) finish(r *run) {
	if h == nil {
		return
	}
	var unshown []string
	sums := map[string]int64{}
	for _, k := range h.keys {
		if k.outside || k.problem != "" {
			continue
		}
		for _, line := range k.unshown {
			if _, known := sums[line.item]; !known {
				unshown = append(unshown, line.item)
			}
			sums[line.item] += line.cents
		}
		for i, part := range k.parts {
			if part.exists {
				continue
			}
			for _, st := range part.rows {
				st.status = api.StatusReady
				if part.draft != "" {
					st.detail += " " + detailStockEarlierRun
				}
			}
			r.docs = append(r.docs, r.adjustmentDoc(k, i))
		}
	}
	// Only a key that is matched in the end leaves its lines on the account:
	// the lines of a key with an Error are not written.
	for _, item := range unshown {
		r.note(fmt.Sprintf(noteInactiveItemF, item, centsText(sums[item])))
	}
	failed := false
	for _, st := range h.rows {
		failed = failed || st.status == api.StatusError
		r.addRow(api.KindInventoryHistory, api.PlanRow{Row: st.row.Number, Name: st.name, Detail: st.detail, Status: st.status, Reason: st.reason})
	}
	if failed {
		r.note(fmt.Sprintf(noteClearingBalanceF, labelInventoryHistory, api.ClearingInventoryName))
	}
}

// adjustmentDoc is one inventory adjustment of a key: a draft with its
// lines, then the post. The adjustment posts each item's inventory asset
// account against the clearing account, at QuickBooks' cost (value_given).
func (r *run) adjustmentDoc(k *stockKey, index int) plannedDoc {
	part := k.parts[index]
	first := part.rows[0]
	name := k.title
	clearing, problem := r.clearingAccount(clearingStock)
	if problem != "" {
		// matchStockKey fails the key on this problem and finish skips a failed key.
		panic("qbo: adjustmentDoc of a key with a clearing account problem: " + problem)
	}
	r.useAccount(clearing.id)
	doc := plannedDoc{
		day: k.day, rank: docRankAdjustment, order: k.order*api.MaxDataRows + index, kind: api.KindInventoryHistory,
		done: []api.KindCount{{Kind: api.KindInventoryHistory, Rows: len(part.rows)}},
	}
	id := part.draft
	if id == "" {
		id = r.id()
		doc.creates = append(doc.creates, api.RecordWrite{
			Op: api.OpCreate, Collection: adjustmentsCollection, ID: id,
			Body: body(map[string]any{
				"id": id, "date": k.day, "status": "draft", "kind": "manual", "account": clearing.id,
				"memo": docMemo(k.title, part.tail),
			}),
			Row: first.row.Number, Name: name, Kind: api.KindInventoryHistory,
		})
		for i, st := range part.rows {
			lineID := r.id()
			doc.creates = append(doc.creates, api.RecordWrite{
				Op: api.OpCreate, Collection: adjustmentLinesCollection, ID: lineID,
				Body: body(map[string]any{
					"id": lineID, "adjustment": id, "product": st.product, "quantity": float64(st.hundredths) / 100,
					"value": st.value, "value_given": true, "position": i + 1,
				}),
				Row: st.row.Number, Name: st.name, Kind: api.KindInventoryHistory,
			})
		}
	}
	doc.post = api.RecordWrite{
		Op: api.OpUpdate, Collection: adjustmentsCollection, ID: id, Body: postedAdjustmentBody,
		Row: first.row.Number, Name: name, Kind: api.KindInventoryHistory,
	}
	return doc
}
