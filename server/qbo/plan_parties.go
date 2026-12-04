package qbo

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The Books rules of a customer and a vendor (the fields of
// ../books/pb-migrations/2100000003_create_books_customers.js and
// 2100000004_create_books_vendors.js, and ../books/server/address.go).
const (
	maxCompany       = 200
	maxPhone         = 40
	maxAccountNumLen = 20
	partyGroupSize   = 200
)

const (
	msgNoCustomerF    = "No customer named %s."
	detailFlattened   = "Flattened to one level."
	detailEmail       = "Email not imported: it is not an email address."
	detailPhone       = "Phone not imported: it is over 40 characters."
	detailCompany     = "Company cut to 200 characters."
	detailTermsF      = "Terms %s not imported: Books has no such terms."
	detailAccountNum  = "Account number not imported: Books takes letters, digits, dots and dashes, at most 20."
	detailTaxDigits   = "Tax ID not imported: it does not have 9 digits."
	detailTaxType     = "Tax ID not imported: it does not say EIN or SSN."
	addressFieldCount = 5
)

// termsOf is the Books terms of each QuickBooks terms text, after Fold.
var termsOf = map[string]string{
	"due on receipt": "due_on_receipt",
	"net 10":         "net_10",
	"net 15":         "net_15",
	"net 30":         "net_30",
	"net 60":         "net_60",
}

// The 1099 Tracking cells that mean a vendor is tracked, after Fold.
var tracked1099 = map[string]bool{"yes": true, "true": true, "1": true, "x": true}

var (
	einPattern = regexp.MustCompile(`^\d{2}-\d{7}$`)
	ssnPattern = regexp.MustCompile(`^\d{3}-\d{2}-\d{4}$`)
)

// partyRow is one row of a customers or vendors file.
type partyRow struct {
	row      Row
	fullName string
	display  string
	// parentName is the top-level customer of a sub-customer row.
	parentName string
	details    []string
	status     string
	reason     string
	fields     map[string]any
	// id is the record of a Ready row, or the Books record of a Skipped row.
	id       string
	parent   *partyRow
	parentID string
	emitted  bool
}

// partyFields reads the fields that customers and vendors share. addressKey
// is the record's address field.
func partyFields(s sheet, row Row, p *partyRow, addressKey string) {
	p.fields = map[string]any{"display_name": p.display}
	company, wasCut := cut(strings.TrimSpace(s.cell(row, "company")), maxCompany)
	if wasCut {
		p.details = append(p.details, detailCompany)
	}
	p.fields["company"] = company
	if email := strings.TrimSpace(s.cell(row, "email")); email != "" {
		if isEmail(email) {
			p.fields["email"] = email
		} else {
			p.details = append(p.details, detailEmail)
		}
	}
	if phone := strings.TrimSpace(s.cell(row, "phone")); phone != "" {
		if tooLong(phone, maxPhone) {
			p.details = append(p.details, detailPhone)
		} else {
			p.fields["phone"] = phone
		}
	}
	if terms := strings.TrimSpace(s.cell(row, "terms")); terms != "" {
		if key, ok := termsOf[Fold(terms)]; ok {
			p.fields["terms"] = key
		} else {
			p.details = append(p.details, fmt.Sprintf(detailTermsF, terms))
		}
	}
	if address, ok := addressOf(s, row); ok {
		p.fields[addressKey] = address
	}
}

// isEmail answers whether the text is a bare email address.
func isEmail(text string) bool {
	parsed, err := mail.ParseAddress(text)
	return err == nil && parsed.Name == "" && parsed.Address == text && strings.Contains(text[strings.LastIndex(text, "@")+1:], ".")
}

// addressOf is the Books address of the row: the six string keys that
// ../books/server/address.go accepts, or false when the five cells are blank.
func addressOf(s sheet, row Row) (map[string]string, bool) {
	cells := map[string]string{}
	blank := 0
	for _, f := range []string{"street", "city", "state", "zip", "country"} {
		cells[f] = strings.TrimSpace(s.cell(row, f))
		if cells[f] == "" {
			blank++
		}
	}
	if blank == addressFieldCount {
		return nil, false
	}
	return map[string]string{
		"line1": cells["street"], "line2": "", "city": cells["city"],
		"region": cells["state"], "postal_code": cells["zip"], "country": cells["country"],
	}, true
}

func planCustomers(r *run) {
	s, ok := r.sheets["customers"]
	if !ok {
		return
	}
	if !r.req.History {
		r.note(noteOpenBalances)
	}
	snapshot := r.req.Snapshot.Customers
	displayOf := map[string]string{}
	for _, c := range snapshot {
		displayOf[c.ID] = c.DisplayName
	}
	// A top-level customer is matched by its display name, a sub-customer
	// by its path "<parent display name>:<display name>".
	snapTop, snapPath := map[string]string{}, map[string]string{}
	for _, c := range snapshot {
		if c.Parent == "" {
			snapTop[r.foldName(c.DisplayName)] = c.ID
		} else {
			snapPath[r.foldName(displayOf[c.Parent]+":"+c.DisplayName)] = c.ID
		}
	}
	byKey := firstRows{}
	topRows := map[string]*partyRow{}
	var rows []*partyRow
	for _, row := range s.table.Rows {
		p := readCustomer(r, s, row, byKey, snapTop, snapPath)
		rows = append(rows, p)
		if p.parentName == "" && p.display != "" {
			if _, taken := topRows[r.foldName(p.display)]; !taken {
				topRows[r.foldName(p.display)] = p
			}
		}
	}
	// Top-level rows first: a sub-customer row may come before its parent.
	for _, p := range rows {
		if p.status == "" && p.parentName == "" {
			p.status = api.StatusReady
		}
	}
	for _, p := range rows {
		if p.status != "" {
			continue
		}
		parent, ok := topRows[r.foldName(p.parentName)]
		switch {
		case ok && parent.status == api.StatusReady:
			p.parent = parent
		case ok && parent.status == api.StatusSkipped:
			p.parentID = parent.id
		case !ok && snapTop[r.foldName(p.parentName)] != "":
			p.parentID = snapTop[r.foldName(p.parentName)]
		default:
			p.status, p.reason = api.StatusError, fmt.Sprintf(msgNoCustomerF, p.parentName)
			continue
		}
		p.status = api.StatusReady
	}
	var writes []pendingWrite
	for _, p := range rows {
		if p.status == api.StatusReady {
			emitParty(r, p, "customers", "books_customers", &writes)
		}
	}
	r.addGroups("customers", partyGroupSize, writes)
	for _, p := range rows {
		if p.status == api.StatusReady {
			r.addHidden(s, "customers", p.row.Number, p.id, p.parentRecord())
		}
	}
	for _, p := range rows {
		// Books refuses an active customer below an inactive parent.
		if p.status == api.StatusReady && !r.isHidden(p.id) {
			r.use(p.parentRecord())
		}
	}
	for _, p := range rows {
		// A row that is Ready or matched a Books customer is a customer a
		// history line or an open invoice can name.
		if p.id != "" {
			r.customers[r.foldName(p.fullName)] = p.id
		}
		if p.status == api.StatusReady {
			r.partyNames[p.id] = customerRecordName(r, p)
		}
		r.addRow("customers", rowOf(p.row, p.fullName, p.details, p.status, p.reason))
	}
}

// customerRecordName is the name of the customer record a Ready row creates:
// its display name, below its parent record's name for a sub-customer.
func customerRecordName(r *run, p *partyRow) string {
	switch {
	case p.parent != nil:
		return p.parent.display + ":" + p.display
	case p.parentID != "":
		return r.partyNames[p.parentID] + ":" + p.display
	}
	return p.display
}

// readCustomer applies the rules of one customer row that need no other row.
// A top-level row whose parent row is still open is left with no status.
func readCustomer(r *run, s sheet, row Row, byKey firstRows, snapTop, snapPath map[string]string) *partyRow {
	p := &partyRow{row: row, fullName: strings.TrimSpace(s.cell(row, "name"))}
	parts, problem := nameParts(p.fullName)
	if problem != "" {
		p.status, p.reason = api.StatusError, problem
		return p
	}
	p.fullName = strings.Join(parts, ":")
	p.display = parts[0]
	key := r.foldName(p.display)
	if len(parts) > 1 {
		p.parentName = parts[0]
		p.display = strings.Join(parts[1:], ":")
		key = r.foldName(p.parentName + ":" + p.display)
		if len(parts) > 2 {
			p.details = append(p.details, detailFlattened)
		}
	}
	if tooLong(p.display, maxNameLength) {
		p.status, p.reason = api.StatusError, msgNameTooLong
		return p
	}
	if first, twice := byKey.earlier(key, row.Number); twice {
		p.status, p.reason = api.StatusError, fmt.Sprintf(msgSameNameF, first)
		return p
	}
	matched := snapTop[key]
	if p.parentName != "" {
		matched = snapPath[key]
	}
	if matched != "" {
		p.status, p.reason, p.id = api.StatusSkipped, reasonExists, matched
		return p
	}
	partyFields(s, row, p, "billing_address")
	return p
}

func planVendors(r *run) {
	s, ok := r.sheets["vendors"]
	if !ok {
		return
	}
	if !r.req.History {
		r.note(noteOpenBalances)
	}
	byKey := firstRows{}
	var writes []pendingWrite
	var rows []*partyRow
	for _, row := range s.table.Rows {
		p := readVendor(r, s, row, byKey)
		rows = append(rows, p)
		if p.status == api.StatusReady {
			emitParty(r, p, "vendors", "books_vendors", &writes)
			r.vendors[r.foldName(p.display)] = p.id
			r.partyNames[p.id] = p.display
			r.addHidden(s, "vendors", p.row.Number, p.id, "")
		}
		if p.status == api.StatusSkipped {
			r.vendors[r.foldName(p.display)] = p.id
		}
		r.addRow("vendors", rowOf(p.row, p.fullName, p.details, p.status, p.reason))
	}
	r.addGroups("vendors", partyGroupSize, writes)
}

func readVendor(r *run, s sheet, row Row, byKey firstRows) *partyRow {
	p := &partyRow{row: row, fullName: strings.TrimSpace(s.cell(row, "name"))}
	p.display = p.fullName
	switch {
	case p.display == "":
		p.status, p.reason = api.StatusError, msgNoName
		return p
	case tooLong(p.display, maxNameLength):
		p.status, p.reason = api.StatusError, msgNameTooLong
		return p
	}
	if first, twice := byKey.earlier(r.foldName(p.display), row.Number); twice {
		p.status, p.reason = api.StatusError, fmt.Sprintf(msgSameNameF, first)
		return p
	}
	if id, ok := r.vendorByName(p.display); ok {
		p.status, p.reason, p.id = api.StatusSkipped, reasonExists, id
		return p
	}
	partyFields(s, row, p, "address")
	if s.mapped("account_number") {
		if number := strings.TrimSpace(s.cell(row, "account_number")); number != "" {
			if len(number) > maxAccountNumLen || !accountNumberPattern.MatchString(number) {
				p.details = append(p.details, detailAccountNum)
			} else {
				p.fields["account_number"] = number
			}
		}
	}
	if s.mapped("is_1099") {
		p.fields["track_1099"] = tracked1099[Fold(s.cell(row, "is_1099"))]
	}
	if s.mapped("tax_id") {
		if tax := strings.TrimSpace(s.cell(row, "tax_id")); tax != "" {
			taxType, digits, detail := taxIDOf(tax)
			if detail != "" {
				p.details = append(p.details, detail)
			} else {
				p.fields["tax_id_type"], p.fields["tax_id"] = taxType, digits
			}
		}
	}
	p.status = api.StatusReady
	return p
}

// taxIDOf reads a tax id: 9 digits, written 12-3456789 for an EIN or
// 123-45-6789 for an SSN. Books stores the digits and dashes them by type.
func taxIDOf(text string) (taxType, digits, detail string) {
	digits = strings.NewReplacer(" ", "", "-", "").Replace(text)
	if len(digits) != 9 || strings.Trim(digits, "0123456789") != "" {
		return "", "", detailTaxDigits
	}
	switch {
	case einPattern.MatchString(text):
		return "ein", digits, ""
	case ssnPattern.MatchString(text):
		return "ssn", digits, ""
	}
	return "", "", detailTaxType
}

// parentRecord is the id of the parent of a sub-customer, of the plan or of
// Books, or "".
func (p *partyRow) parentRecord() string {
	if p.parent != nil {
		return p.parent.id
	}
	return p.parentID
}

// emitParty adds the write of a Ready row after the write of its parent.
func emitParty(r *run, p *partyRow, kind, collection string, writes *[]pendingWrite) {
	if p.emitted {
		return
	}
	p.emitted = true
	if p.parent != nil {
		emitParty(r, p.parent, kind, collection, writes)
	}
	p.id = r.id()
	fields := map[string]any{"id": p.id, "parent": p.parentRecord()}
	for key, value := range p.fields {
		fields[key] = value
	}
	*writes = append(*writes, pendingWrite{
		write: api.RecordWrite{
			Op: api.OpCreate, Collection: collection, ID: p.id, Body: body(fields),
			Row: p.row.Number, Name: p.fullName, Kind: kind,
		},
		finishes: []string{kind},
	})
}
