package qbo

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The plan of customers and vendors. QuickBooks exports both lists only as
// .xls (read from checkpoint 7), so these files are CSV text with the real
// headings of those exports.

const testOpenBalanceNote = "Open balances of customers and vendors are not imported: Accounts receivable and Accounts payable come in as one total each."

var (
	testCustomerHeadings = []string{"Name", "Company name", "Street Address", "City", "State", "Country", "Zip", "Phone", "Email", "Customer type", "Attachments", "Open Balance"}
	testVendorHeadings   = []string{"Vendor", "Company name", "Street Address", "City", "State", "Country", "Zip", "Phone", "Email", "1099 Tracking", "Attachments", "Open Balance"}
)

// testParty is one row of a customers or vendors file; extra holds the cells
// of the extra headings.
type testParty struct {
	name, company, street, city, state, country, zip, phone, email string
	extra                                                          []string
}

// testPartiesFile builds a file of the kind; data row i is file row i+2.
func testPartiesFile(t *testing.T, kind string, extraHeadings []string, overrides map[string]int, rows ...testParty) File {
	t.Helper()
	headings := testCustomerHeadings
	if kind == "vendors" {
		headings = testVendorHeadings
	}
	all := [][]string{append(append([]string{}, headings...), extraHeadings...)}
	for _, p := range rows {
		cells := []string{p.name, p.company, p.street, p.city, p.state, p.country, p.zip, p.phone, p.email, "", "", "120.00"}
		cells = append(cells, p.extra...)
		for len(cells) < len(all[0]) {
			cells = append(cells, "")
		}
		all = append(all, cells)
	}
	return testFile(t, kind, kind+".csv", testCSV(t, all...), overrides)
}

func testCustomersFile(t *testing.T, rows ...testParty) File {
	t.Helper()
	return testPartiesFile(t, "customers", nil, nil, rows...)
}

func testCustomerPlan(t *testing.T, snapshot api.Snapshot, rows ...testParty) (api.PlanResponse, api.PlanKind) {
	t.Helper()
	resp := testPlan(t, snapshot, testCustomersFile(t, rows...))
	return resp, testKind(t, resp, "customers")
}

func TestPlanCustomers_Hierarchy(t *testing.T) {
	t.Run("matched without case", func(t *testing.T) {
		snap := api.Snapshot{Customers: []api.SnapshotCustomer{{ID: "snapacme0000001", DisplayName: "acme co"}}}
		resp, k := testCustomerPlan(t, snap, testParty{name: "Acme Co"})
		testStatus(t, k, 2, api.StatusSkipped, "already exists")
		if n := len(testWrites(resp, "customers")); n != 0 {
			t.Errorf("%d writes, want none", n)
		}
	})
	t.Run("sub-customer", func(t *testing.T) {
		resp, k := testCustomerPlan(t, api.Snapshot{},
			testParty{name: "QBO case Parent"},
			testParty{name: "QBO case Parent:QBO case Child"},
		)
		testStatus(t, k, 2, api.StatusReady, "")
		testStatus(t, k, 3, api.StatusReady, "")
		parent, _ := testWriteOf(t, resp, "customers", 2)
		child, b := testWriteOf(t, resp, "customers", 3)
		if b["parent"] != parent.ID || b["display_name"] != "QBO case Child" {
			t.Errorf("child body %v, want display_name QBO case Child under %s", b, parent.ID)
		}
		writes := testWrites(resp, "customers")
		if len(writes) != 2 || writes[0].ID != parent.ID || writes[1].ID != child.ID {
			t.Errorf("writes %+v, want the parent first, then the child", writes)
		}
	})
	t.Run("deeper name is flattened", func(t *testing.T) {
		resp, k := testCustomerPlan(t, api.Snapshot{},
			testParty{name: "QBO case A"},
			testParty{name: "QBO case A:B:C"},
		)
		testStatus(t, k, 3, api.StatusReady, "")
		if got := testRow(t, k, 3).Detail; !strings.Contains(got, "Flattened to one level") {
			t.Errorf("detail %q, want Flattened to one level", got)
		}
		top, _ := testWriteOf(t, resp, "customers", 2)
		if _, b := testWriteOf(t, resp, "customers", 3); b["parent"] != top.ID || b["display_name"] != "B:C" {
			t.Errorf("body %v, want display_name B:C under %s", b, top.ID)
		}
	})
	t.Run("parent in no file and not in Books", func(t *testing.T) {
		resp, k := testCustomerPlan(t, api.Snapshot{}, testParty{name: "QBO case Nobody:QBO case Kid"})
		testStatus(t, k, 2, api.StatusError, "No customer named QBO case Nobody.")
		if n := len(testWrites(resp, "customers")); n != 0 {
			t.Errorf("%d writes, want none", n)
		}
	})
}

// A sub-customer row that is above its parent row in the file is still
// written after its parent.
func TestPlanCustomers_ChildRowBeforeParentRow(t *testing.T) {
	resp, k := testCustomerPlan(t, api.Snapshot{},
		testParty{name: "QBO case Parent:QBO case Child"},
		testParty{name: "QBO case Parent"},
	)
	testStatus(t, k, 2, api.StatusReady, "")
	testStatus(t, k, 3, api.StatusReady, "")
	writes := testWrites(resp, "customers")
	if len(writes) != 2 {
		t.Fatalf("%d writes, want 2 (the parent and the child): %+v", len(writes), writes)
	}
	parent, _ := testWriteOf(t, resp, "customers", 3)
	child, b := testWriteOf(t, resp, "customers", 2)
	if writes[0].ID != parent.ID || writes[1].ID != child.ID {
		t.Errorf("writes %s, %s; want the parent %s first, then the child %s", writes[0].ID, writes[1].ID, parent.ID, child.ID)
	}
	if b["parent"] != parent.ID || b["display_name"] != "QBO case Child" {
		t.Errorf("child body %v, want display_name QBO case Child under %s", b, parent.ID)
	}
}

func TestPlanCustomers_MatchedByPath(t *testing.T) {
	snap := api.Snapshot{Customers: []api.SnapshotCustomer{
		{ID: "snaptop00000001", DisplayName: "QBO case Top"},
		{ID: "snapbranch00001", DisplayName: "QBO case Branch", Parent: "snaptop00000001"},
	}}
	resp, k := testCustomerPlan(t, snap,
		testParty{name: "QBO case Top:QBO case Branch"},
		testParty{name: "QBO case Branch"},
	)
	testStatus(t, k, 2, api.StatusSkipped, "already exists")
	testStatus(t, k, 3, api.StatusReady, "")
	if _, b := testWriteOf(t, resp, "customers", 3); b["parent"] != nil {
		t.Errorf("the top-level Branch has the parent %v, want none", b["parent"])
	}
}

func TestPlanCustomers_Body(t *testing.T) {
	resp, k := testCustomerPlan(t, api.Snapshot{},
		/* 2 */ testParty{name: "QBO case Full", company: "QBO case Full Ltd", street: "1 Main St", city: "Springfield", state: "OR", country: "USA", zip: "97477", phone: "555-0100", email: "full@example.com"},
		/* 3 */ testParty{name: "QBO case Part", street: "2 Side St", zip: "97478"},
		/* 4 */ testParty{name: "QBO case Bare"},
		/* 5 */ testParty{name: "QBO case Bad email", email: "not an address"},
		/* 6 */ testParty{name: "QBO case Long phone", phone: strings.Repeat("5", 41)},
		/* 7 */ testParty{name: strings.Repeat("C", 201)},
	)
	allowed := map[string]bool{"id": true, "display_name": true, "company": true, "email": true, "phone": true, "terms": true, "parent": true, "billing_address": true}
	for _, w := range testWrites(resp, "customers") {
		if w.Collection != "books_customers" || w.Op != api.OpCreate {
			t.Errorf("write %s: %s %s, want create books_customers", w.ID, w.Op, w.Collection)
		}
		for _, key := range testKeys(testBody(t, w)) {
			if !allowed[key] {
				t.Errorf("customer %s has the key %q", w.Name, key)
			}
		}
	}
	w, b := testWriteOf(t, resp, "customers", 2)
	want := map[string]any{
		"id": w.ID, "display_name": "QBO case Full", "company": "QBO case Full Ltd", "email": "full@example.com", "phone": "555-0100",
		"billing_address": map[string]any{"line1": "1 Main St", "line2": "", "city": "Springfield", "region": "OR", "postal_code": "97477", "country": "USA"},
	}
	if !reflect.DeepEqual(b, want) {
		t.Errorf("body %v,\nwant %v", b, want)
	}
	if _, b := testWriteOf(t, resp, "customers", 3); !reflect.DeepEqual(b["billing_address"], map[string]any{"line1": "2 Side St", "line2": "", "city": "", "region": "", "postal_code": "97478", "country": ""}) {
		t.Errorf("billing_address %v, want blank cells as \"\"", b["billing_address"])
	}
	if _, b := testWriteOf(t, resp, "customers", 4); b["billing_address"] != nil {
		t.Errorf("billing_address %v, want no key when the five cells are blank", b["billing_address"])
	}
	for row, detail := range map[int]string{5: "Email not imported: it is not an email address.", 6: "Phone not imported: it is over 40 characters."} {
		testStatus(t, k, row, api.StatusReady, "")
		if got := testRow(t, k, row).Detail; !strings.Contains(got, detail) {
			t.Errorf("row %d: detail %q, want %q", row, got, detail)
		}
	}
	if _, b := testWriteOf(t, resp, "customers", 5); b["email"] != nil {
		t.Errorf("email %v, want none", b["email"])
	}
	if _, b := testWriteOf(t, resp, "customers", 6); b["phone"] != nil {
		t.Errorf("phone %v, want none", b["phone"])
	}
	testStatus(t, k, 7, api.StatusError, "The name is over 200 characters.")
}

type testVendor struct {
	testParty
	is1099, tax, account, terms string
}

// testVendorFile is a vendors file with the extra columns Tax ID, Account
// No. and Terms; the 1099 cell is in the export's own 1099 Tracking column.
// Data row i is file row i+2.
func testVendorFile(t *testing.T, overrides map[string]int, rows ...testVendor) File {
	t.Helper()
	all := [][]string{append(append([]string{}, testVendorHeadings...), "Tax ID", "Account No.", "Terms")}
	for _, v := range rows {
		all = append(all, []string{
			v.name, v.company, v.street, v.city, v.state, v.country, v.zip, v.phone, v.email,
			v.is1099, "", "120.00", v.tax, v.account, v.terms,
		})
	}
	return testFile(t, "vendors", "vendors.csv", testCSV(t, all...), overrides)
}

func TestPlanVendors_Body(t *testing.T) {
	resp := testPlan(t, api.Snapshot{}, testVendorFile(t, nil,
		/* 2 */ testVendor{testParty: testParty{name: "QBO case Supplier", company: "QBO case Supplier Inc", street: "9 Dock Rd", city: "Portland", state: "OR", country: "USA", zip: "97201", phone: "555-0199", email: "ap@example.com"},
			is1099: "Yes", tax: "12-3456789", account: "ACC-001", terms: "Net 30"},
		/* 3 */ testVendor{testParty: testParty{name: "QBO case Long account"}, account: strings.Repeat("9", 21)},
		/* 4 */ testVendor{testParty: testParty{name: "QBO case Odd account"}, account: "AC#1"},
	))
	k := testKind(t, resp, "vendors")
	allowed := map[string]bool{"id": true, "display_name": true, "company": true, "email": true, "phone": true, "terms": true, "address": true, "account_number": true, "track_1099": true, "tax_id_type": true, "tax_id": true}
	for _, w := range testWrites(resp, "vendors") {
		if w.Collection != "books_vendors" || w.Op != api.OpCreate {
			t.Errorf("write %s: %s %s, want create books_vendors", w.ID, w.Op, w.Collection)
		}
		b := testBody(t, w)
		if _, has := b["billing_address"]; has {
			t.Errorf("vendor %s has billing_address; a vendor's address key is address", w.Name)
		}
		for _, key := range testKeys(b) {
			if !allowed[key] {
				t.Errorf("vendor %s has the key %q", w.Name, key)
			}
		}
	}
	w, b := testWriteOf(t, resp, "vendors", 2)
	want := map[string]any{
		"id": w.ID, "display_name": "QBO case Supplier", "company": "QBO case Supplier Inc", "email": "ap@example.com", "phone": "555-0199",
		"terms": "net_30", "account_number": "ACC-001", "track_1099": true, "tax_id_type": "ein", "tax_id": "123456789",
		"address": map[string]any{"line1": "9 Dock Rd", "line2": "", "city": "Portland", "region": "OR", "postal_code": "97201", "country": "USA"},
	}
	if !reflect.DeepEqual(b, want) {
		t.Errorf("body %v,\nwant %v", b, want)
	}
	const accountDetail = "Account number not imported: Books takes letters, digits, dots and dashes, at most 20."
	for _, row := range []int{3, 4} {
		testStatus(t, k, row, api.StatusReady, "")
		if got := testRow(t, k, row).Detail; !strings.Contains(got, accountDetail) {
			t.Errorf("row %d: detail %q, want %q", row, got, accountDetail)
		}
		if _, b := testWriteOf(t, resp, "vendors", row); b["account_number"] != nil {
			t.Errorf("row %d: account_number %v, want none", row, b["account_number"])
		}
	}
}

func TestPlanParties_Terms(t *testing.T) {
	cases := []struct{ cell, terms, detail string }{
		{"Due on receipt", "due_on_receipt", ""},
		{"Net 10", "net_10", ""},
		{"NET 15", "net_15", ""},
		{"net 30", "net_30", ""},
		{"Net 60", "net_60", ""},
		{"Net 45", "", "Terms Net 45 not imported: Books has no such terms."},
		{"", "", ""},
	}
	for _, kind := range []string{"customers", "vendors"} {
		t.Run(kind, func(t *testing.T) {
			var rows []testParty
			for i, c := range cases {
				extra := []string{c.cell}
				if kind == "vendors" {
					extra = []string{"", "", c.cell}
				}
				rows = append(rows, testParty{name: fmt.Sprintf("QBO case Terms %d", i), extra: extra})
			}
			extraHeadings := []string{"Terms"}
			if kind == "vendors" {
				extraHeadings = []string{"Tax ID", "Account No.", "Terms"}
			}
			resp := testPlan(t, api.Snapshot{}, testPartiesFile(t, kind, extraHeadings, nil, rows...))
			k := testKind(t, resp, kind)
			for i, c := range cases {
				row := i + 2
				got := testRow(t, k, row)
				if got.Status != api.StatusReady || got.Detail != c.detail {
					t.Errorf("terms %q: status %q, detail %q; want ready, %q", c.cell, got.Status, got.Detail, c.detail)
				}
				_, b := testWriteOf(t, resp, kind, row)
				terms, has := b["terms"]
				if c.terms == "" && has {
					t.Errorf("terms %q: terms %v, want no key", c.cell, terms)
				}
				if c.terms != "" && terms != c.terms {
					t.Errorf("terms %q: terms %v, want %s", c.cell, terms, c.terms)
				}
			}
		})
	}
}

func TestPlanVendors_MatchAnd1099AndTaxID(t *testing.T) {
	t.Run("matched without case", func(t *testing.T) {
		snap := api.Snapshot{Vendors: []api.SnapshotVendor{{ID: "snapvendor00001", DisplayName: "qbo case supplier"}}}
		resp := testPlan(t, snap, testVendorFile(t, nil, testVendor{testParty: testParty{name: "QBO case Supplier"}}))
		testStatus(t, testKind(t, resp, "vendors"), 2, api.StatusSkipped, "already exists")
	})
	t.Run("mapped columns", func(t *testing.T) {
		rows := []testVendor{
			/* 2 */ {testParty: testParty{name: "QBO case V yes"}, is1099: "Yes"},
			/* 3 */ {testParty: testParty{name: "QBO case V true"}, is1099: "true"},
			/* 4 */ {testParty: testParty{name: "QBO case V one"}, is1099: "1"},
			/* 5 */ {testParty: testParty{name: "QBO case V x"}, is1099: "x"},
			/* 6 */ {testParty: testParty{name: "QBO case V ssn"}, tax: "123-45-6789"},
			/* 7 */ {testParty: testParty{name: "QBO case V plain"}, tax: "123456789"},
			/* 8 */ {testParty: testParty{name: "QBO case V short"}, tax: "12-34567"},
			/* 9 */ {testParty: testParty{name: "QBO case V no"}, is1099: "No", account: "A-1"},
		}
		resp := testPlan(t, api.Snapshot{}, testVendorFile(t, nil, rows...))
		k := testKind(t, resp, "vendors")
		for row := 2; row <= 5; row++ {
			if _, b := testWriteOf(t, resp, "vendors", row); b["track_1099"] != true {
				t.Errorf("row %d (%s): track_1099 %v, want true", row, rows[row-2].is1099, b["track_1099"])
			}
		}
		if _, b := testWriteOf(t, resp, "vendors", 6); b["tax_id"] != "123456789" || b["tax_id_type"] != "ssn" {
			t.Errorf("123-45-6789: tax_id %v, tax_id_type %v; want 123456789, ssn", b["tax_id"], b["tax_id_type"])
		}
		for row, detail := range map[int]string{7: "Tax ID not imported: it does not say EIN or SSN.", 8: "Tax ID not imported: it does not have 9 digits."} {
			got := testRow(t, k, row)
			if got.Status != api.StatusReady || !strings.Contains(got.Detail, detail) {
				t.Errorf("row %d: status %q, detail %q; want ready, %q", row, got.Status, got.Detail, detail)
			}
			_, b := testWriteOf(t, resp, "vendors", row)
			if b["tax_id"] != nil || b["tax_id_type"] != nil {
				t.Errorf("row %d: tax_id %v, tax_id_type %v; want none", row, b["tax_id"], b["tax_id_type"])
			}
		}
		if _, b := testWriteOf(t, resp, "vendors", 9); (b["track_1099"] != nil && b["track_1099"] != false) || b["account_number"] != "A-1" {
			t.Errorf("row 9: track_1099 %v, account_number %v; want not tracked, A-1", b["track_1099"], b["account_number"])
		}
	})
	t.Run("columns not mapped", func(t *testing.T) {
		resp := testPlan(t, api.Snapshot{}, testVendorFile(t,
			map[string]int{"is_1099": -1, "tax_id": -1, "account_number": -1},
			testVendor{testParty: testParty{name: "QBO case Unmapped"}, is1099: "Yes", tax: "12-3456789", account: "ACC-002"},
		))
		_, b := testWriteOf(t, resp, "vendors", 2)
		for _, key := range []string{"track_1099", "tax_id", "tax_id_type", "account_number"} {
			if _, has := b[key]; has {
				t.Errorf("the body has %s with its column not mapped: %v", key, b)
			}
		}
	})
}

func TestPlanParties_OpenBalanceNote(t *testing.T) {
	customers := func(t *testing.T) File { return testCustomersFile(t, testParty{name: "QBO case Buyer"}) }
	vendors := func(t *testing.T) File {
		return testVendorFile(t, nil, testVendor{testParty: testParty{name: "QBO case Seller"}})
	}
	accounts := func(t *testing.T) File {
		return testAccountsFile(t, []string{"QBO case Cash", "Bank", "Checking", "", ""})
	}
	cases := []struct {
		what  string
		files func(t *testing.T) []File
		want  int
	}{
		{"customers", func(t *testing.T) []File { return []File{customers(t)} }, 1},
		{"vendors", func(t *testing.T) []File { return []File{vendors(t)} }, 1},
		{"both", func(t *testing.T) []File { return []File{customers(t), vendors(t)} }, 1},
		{"neither", func(t *testing.T) []File { return []File{accounts(t)} }, 0},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			resp := testPlan(t, api.Snapshot{}, c.files(t)...)
			if n := testHasNote(resp, testOpenBalanceNote); n != c.want {
				t.Errorf("the open balance note is there %d times, want %d; notes %q", n, c.want, resp.Notes)
			}
			for _, g := range resp.Writes {
				for _, w := range g.Writes {
					for _, key := range testKeys(testBody(t, w)) {
						if strings.Contains(key, "balance") {
							t.Errorf("%s %s has the key %q", w.Kind, w.Name, key)
						}
					}
				}
			}
		})
	}
}

func TestPlanVendors_Groups(t *testing.T) {
	var rows []testVendor
	for i := 0; i < 450; i++ {
		rows = append(rows, testVendor{testParty: testParty{name: fmt.Sprintf("QBO case Vendor %03d", i)}})
	}
	resp := testPlan(t, api.Snapshot{}, testVendorFile(t, nil, rows...))
	var sizes []int
	for _, g := range resp.Writes {
		if g.Kind == "vendors" {
			sizes = append(sizes, len(g.Writes))
		}
	}
	if !reflect.DeepEqual(sizes, []int{200, 200, 50}) {
		t.Errorf("vendor groups of %v writes, want [200 200 50]", sizes)
	}
}
