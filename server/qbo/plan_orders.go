package qbo

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// maxOrderLines is the Books bound of the lines of one purchase order
// (../books/server/purchase_orders.go:48).
const maxOrderLines = 250

const (
	memoOrderF          = api.MemoOrderPrefix + "%s"
	reasonFullyReceived = "fully received"
	msgNoOrderNumber    = "The row has no order number."
	msgNoVendor         = "The row has no vendor."
	msgNoProduct        = "The row has no product."
	msgNoVendorF        = "No vendor named %s."
	msgNoProductF       = "No product named %s."
	msgDateF            = "Date is not a day (%s)."
	msgOpenQuantity     = "Open quantity is not a number."
	msgRateAmount       = "Rate is not an amount."
	msgRateNegative     = "Rate is below zero."
	msgTotalAmount      = "Total amount is not an amount."
	msgOrderQuantity    = "Quantity is not a number."
	msgNoRate           = "No rate: map Rate, or Total amount and Quantity."
	msgOrderRowErrorF   = "Row %d of this order has an error."
	msgOrderLines       = "A purchase order holds at most 250 lines."
)

// orderRow is one row of the Open Purchase Order Detail file.
type orderRow struct {
	row                         Row
	number, vendorName, product string
	vendorID, productID, date   string
	quantity                    float64
	rate                        int64
	status, reason              string
}

// purchaseOrder is the rows of one QuickBooks order number of one vendor.
type purchaseOrder struct {
	number, vendorName string
	rows               []*orderRow
}

func planOrders(r *run) {
	s, ok := r.sheets["purchase-orders"]
	if !ok {
		return
	}
	var orders []*purchaseOrder
	byKey := map[string]*purchaseOrder{}
	var all []*orderRow
	for _, row := range s.table.Rows {
		o := &orderRow{
			row:        row,
			number:     strings.TrimSpace(s.cell(row, "number")),
			vendorName: strings.TrimSpace(s.cell(row, "vendor")),
			product:    strings.TrimSpace(s.cell(row, "product")),
		}
		all = append(all, o)
		readOrderRow(r, s, o)
		key := r.foldName(o.vendorName) + "\x00" + o.number
		order, seen := byKey[key]
		if !seen {
			order = &purchaseOrder{number: o.number, vendorName: o.vendorName}
			byKey[key] = order
			orders = append(orders, order)
		}
		order.rows = append(order.rows, o)
	}
	existing := map[string]bool{}
	for _, po := range r.req.Snapshot.PurchaseOrders {
		existing[po.Vendor+"\x00"+po.Memo] = true
	}
	for _, order := range orders {
		planOrder(r, order, existing)
	}
	for _, o := range all {
		r.addRow("purchase-orders", rowOf(o.row, o.number, orderDetail(o), o.status, o.reason))
	}
}

// readOrderRow applies the rules of one row, in order: the open quantity,
// the order number, the vendor, the product, the date and the rate.
func readOrderRow(r *run, s sheet, o *orderRow) {
	fail := func(reason string) { o.status, o.reason = api.StatusError, reason }
	open := strings.TrimSpace(s.cell(o.row, "open_quantity"))
	quantity := 0.0
	if open != "" {
		q, _, ok := ParseQuantity(open)
		if !ok {
			fail(msgOpenQuantity)
			return
		}
		quantity = q
	}
	if quantity <= 0 {
		o.status, o.reason = api.StatusSkipped, reasonFullyReceived
		return
	}
	o.quantity = quantity
	switch {
	case o.number == "":
		fail(msgNoOrderNumber)
		return
	case o.vendorName == "":
		fail(msgNoVendor)
		return
	case o.product == "":
		fail(msgNoProduct)
		return
	}
	vendorID, ok := r.vendorByName(o.vendorName)
	switch {
	case !ok:
		fail(fmt.Sprintf(msgNoVendorF, o.vendorName))
		return
	// Books refuses a purchase order of an inactive vendor
	// (../books/server/purchase_orders.go, msgVendorInactive).
	case r.inactiveVendors[vendorID]:
		fail(fmt.Sprintf(msgInactiveF, o.vendorName))
		return
	}
	o.vendorID = vendorID
	// A Desktop row's group path ends with the item itself: its parents are
	// the levels above it.
	var parents []string
	if n := len(o.row.Group); n > 0 {
		parents = o.row.Group[:n-1]
	}
	product, ok := r.findReportItem(o.product, parents)
	switch {
	case !ok:
		fail(fmt.Sprintf(msgNoProductF, o.product))
		return
	case product.inactive:
		fail(fmt.Sprintf(msgInactiveF, o.product))
		return
	}
	o.productID = product.id
	day, ok := ParseDay(s.cell(o.row, "date"), s.file.DateFormat)
	if !ok {
		fail(fmt.Sprintf(msgDateF, s.file.DateFormat))
		return
	}
	o.date = day
	rate, problem := orderRate(s, o.row)
	if problem != "" {
		fail(problem)
		return
	}
	o.rate = rate
	o.status = api.StatusReady
}

// orderRate is the rate of a row in cents: the Rate column, else Total
// amount ÷ Quantity rounded half away from zero to a cent.
func orderRate(s sheet, row Row) (int64, string) {
	if text := strings.TrimSpace(s.cell(row, "rate")); text != "" {
		rate, ok := ParseCents(text)
		switch {
		case !ok:
			return 0, msgRateAmount
		case rate < 0:
			return 0, msgRateNegative
		}
		return rate, ""
	}
	totalText, quantityText := strings.TrimSpace(s.cell(row, "total")), strings.TrimSpace(s.cell(row, "quantity"))
	if totalText == "" || quantityText == "" {
		return 0, msgNoRate
	}
	total, ok := ParseCents(totalText)
	if !ok {
		return 0, msgTotalAmount
	}
	quantity, ok := decimalRat(quantityText)
	if !ok {
		return 0, msgOrderQuantity
	}
	if quantity.Sign() == 0 {
		return 0, msgNoRate
	}
	rate := roundRat(new(big.Rat).Quo(big.NewRat(total, 1), quantity))
	if rate < 0 {
		return 0, msgRateNegative
	}
	return rate, ""
}

// decimalRat reads a number exactly, as a fraction.
func decimalRat(text string) (*big.Rat, bool) {
	s, negative := unsigned(text)
	whole, fraction, ok := splitDecimal(s)
	if !ok {
		return nil, false
	}
	value, ok := new(big.Rat).SetString(whole + "." + fraction + "0")
	if !ok {
		return nil, false
	}
	if negative {
		value.Neg(value)
	}
	return value, true
}

// roundRat rounds a fraction half away from zero to a whole number.
func roundRat(value *big.Rat) int64 {
	num := new(big.Int).Abs(value.Num())
	den := value.Denom()
	// (2|n| + d) / 2d is |n|/d rounded half up.
	twice := new(big.Int).Mul(num, big.NewInt(2))
	twice.Add(twice, den)
	rounded := twice.Quo(twice, new(big.Int).Mul(den, big.NewInt(2)))
	if value.Sign() < 0 {
		rounded.Neg(rounded)
	}
	return rounded.Int64()
}

// planOrder applies the rules of a whole order and writes it: an order that
// Books has from an earlier import is Skipped; a row with an Error stops the
// order; an order of more than 250 lines is refused.
func planOrder(r *run, order *purchaseOrder, existing map[string]bool) {
	memo := fmt.Sprintf(memoOrderF, order.number)
	if vendorID, ok := r.vendorByName(order.vendorName); ok && existing[vendorID+"\x00"+memo] {
		for _, o := range order.rows {
			o.status, o.reason = api.StatusSkipped, reasonExists
		}
		return
	}
	var lines []*orderRow
	firstError := 0
	for _, o := range order.rows {
		switch o.status {
		case api.StatusSkipped:
		case api.StatusError:
			if firstError == 0 {
				firstError = o.row.Number
			}
		default:
			lines = append(lines, o)
		}
	}
	switch {
	case firstError != 0:
		for _, o := range lines {
			o.status, o.reason = api.StatusError, fmt.Sprintf(msgOrderRowErrorF, firstError)
		}
		return
	case len(lines) > maxOrderLines:
		for _, o := range lines {
			o.status, o.reason = api.StatusError, msgOrderLines
		}
		return
	case len(lines) == 0:
		return
	}
	orderID := r.id()
	first := lines[0]
	group := api.WriteGroup{
		Kind: "purchase-orders",
		Done: []api.KindCount{{Kind: "purchase-orders", Rows: len(lines)}},
		Writes: []api.RecordWrite{{
			Op: api.OpCreate, Collection: "books_purchase_orders", ID: orderID,
			Body: body(map[string]any{
				"id": orderID, "vendor": first.vendorID, "date": first.date, "status": "open", "memo": memo,
			}),
			Row: first.row.Number, Name: memo, Kind: "purchase-orders",
		}},
	}
	// Books computes a line's amount and refuses one that the client sends
	// (../books/server/sales_documents.go:1101-1104).
	for i, o := range lines {
		id := r.id()
		group.Writes = append(group.Writes, api.RecordWrite{
			Op: api.OpCreate, Collection: "books_purchase_order_lines", ID: id,
			Body: body(map[string]any{
				"id": id, "purchase_order": orderID, "kind": "item", "product": o.productID, "description": "",
				"quantity": o.quantity, "rate": o.rate, "position": i + 1,
			}),
			Row: o.row.Number, Name: memo, Kind: "purchase-orders",
		})
		// Books refuses a purchase order of an inactive vendor or product
		// (../books/server/sales_documents.go:261,829-854).
		r.use(o.vendorID)
		r.use(o.productID)
	}
	r.addGroup(group)
}

// orderDetail is the detail of a Ready row: "QBO case Vendor A, QBO case
// Service, 3 at 12.50".
func orderDetail(o *orderRow) []string {
	if o.status != api.StatusReady {
		return nil
	}
	quantity := strconv.FormatFloat(o.quantity, 'f', -1, 64)
	return []string{fmt.Sprintf("%s, %s, %s at %s", o.vendorName, o.product, quantity, centsText(o.rate))}
}
