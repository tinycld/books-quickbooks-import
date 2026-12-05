package qbo

import (
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The sheets of an IIF lists file and the Desktop account types (spec 4.2).

type testDesktopType struct {
	code, extra, typ, detail string
}

// testDesktopTypes is the table of spec 4.2, with each EXTRA case.
var testDesktopTypes = []testDesktopType{
	{"BANK", "", "bank", "checking"},
	{"AR", "", "accounts_receivable", "accounts_receivable"},
	{"OCASSET", "INVENTORYASSET", "other_current_asset", "inventory"},
	{"OCASSET", "UNDEPOSIT", "other_current_asset", "undeposited_funds"},
	{"OCASSET", "", "other_current_asset", "other_current_asset"},
	{"FIXASSET", "", "fixed_asset", "other_fixed_asset"},
	{"OASSET", "", "other_asset", "other_long_term_asset"},
	{"AP", "", "accounts_payable", "accounts_payable"},
	{"CCARD", "", "credit_card", "credit_card"},
	{"OCLIAB", "SALESTAX", "other_current_liability", "sales_tax_payable"},
	{"OCLIAB", "", "other_current_liability", "other_current_liability"},
	{"LTLIAB", "", "long_term_liability", "other_long_term_liability"},
	{"EQUITY", "OPENBAL", "equity", "opening_balance_equity"},
	{"EQUITY", "RETEARNINGS", "equity", "retained_earnings"},
	{"EQUITY", "", "equity", "owners_equity"},
	{"INC", "", "income", "other_primary_income"},
	{"COGS", "COGS", "cost_of_goods_sold", "other_costs"},
	{"COGS", "", "cost_of_goods_sold", "other_costs"},
	{"EXP", "", "expense", "other_business_expenses"},
	{"EXINC", "", "other_income", "other_misc_income"},
	{"EXEXP", "", "other_expense", "other_misc_expense"},
}

func TestDesktopAccountType(t *testing.T) {
	types := mustAccountTypes()
	for _, c := range testDesktopTypes {
		typ, detail, known := desktopAccountType(c.code, c.extra)
		if !known || typ != c.typ || detail != c.detail {
			t.Errorf("%s+%s: %q, %q, %v; want %q, %q, true", c.code, c.extra, typ, detail, known, c.typ, c.detail)
		}
		found := false
		for _, dt := range types[c.typ].DetailTypes {
			found = found || dt.Key == c.detail
		}
		if !found {
			t.Errorf("account_types.json: %s has no detail type %s", c.typ, c.detail)
		}
	}
	// An EXTRA of another type does not change the detail type.
	if _, detail, _ := desktopAccountType("BANK", "UNDEPOSIT"); detail != "checking" {
		t.Errorf("BANK+UNDEPOSIT: detail %q, want checking", detail)
	}
	if typ, detail, known := desktopAccountType("NONPOSTING", "ESTIMATE"); !known || typ != "" || detail != "" {
		t.Errorf("NONPOSTING: %q, %q, %v; want \"\", \"\", true", typ, detail, known)
	}
	if _, _, known := desktopAccountType("XYZ", ""); known {
		t.Error("XYZ is known")
	}
}

const (
	testListsCase        = "case-lists-accounts.iif"
	testListsPartiesCase = "case-lists-parties.iif"
	testListsItemsCase   = "case-lists-items.iif"
)

func TestDesktopItemType(t *testing.T) {
	cases := []struct {
		code, typ, detail, skip string
	}{
		{"SERV", "service", "", ""},
		{"PART", "non_inventory", "", ""},
		{"OTHC", "service", detailOtherCharge, ""},
		{"INVENTORY", "inventory", "", ""},
		{"ASSEMBLY", "inventory", detailAssembly, ""},
		{"GRP", "", "", reasonBundle},
		{"DISC", "", "", "Books has no discount items."},
		{"PMT", "", "", "Books has no payment items."},
		{"SUBT", "", "", "Books has no subtotal items."},
		{"STAX", "", "", "Books has no sales tax items."},
		{"COMPTAX", "", "", "Books has no sales tax items."},
	}
	for _, c := range cases {
		typ, detail, skip, known := desktopItemType(c.code)
		if !known || typ != c.typ || detail != c.detail || skip != c.skip {
			t.Errorf("%s: %q, %q, %q, %v; want %q, %q, %q, true", c.code, typ, detail, skip, known, c.typ, c.detail, c.skip)
		}
	}
	if _, _, _, known := desktopItemType("ZZZ"); known {
		t.Error("ZZZ is known")
	}
}

func TestListSheets_Items(t *testing.T) {
	sheets := testListSheets(t, testListsItemsCase, fileBytes(t, testDesktopCasesDir, testListsItemsCase))
	items := sheets[api.KindProducts]
	byLine := map[int]Row{}
	for _, row := range items.table.Rows {
		byLine[row.Number] = row
	}
	cases := []struct {
		line int
		want map[string]string
	}{
		{10, map[string]string{"name": "Framing", "type": "SERV", "income_account": "Construction Income", "expense_account": "", "sales_price": "55.00"}},
		{11, map[string]string{"name": "Permit Fee", "type": "SERV", "income_account": "Job Costs:Materials - Job", "expense_account": ""}},
		{12, map[string]string{
			"name": "Cabinet Pulls", "type": "INVENTORY", "sku": "", "sales_price": "10.00", "purchase_cost": "4.25",
			"income_account": "Construction Income", "expense_account": "Cost of Goods Sold",
			"inventory_account": "*Inventory Asset", "quantity": "4",
		}},
	}
	for _, c := range cases {
		row, ok := byLine[c.line]
		if !ok {
			t.Errorf("no item at line %d", c.line)
			continue
		}
		for field, text := range c.want {
			if got := items.cell(row, field); got != text {
				t.Errorf("line %d: %s = %q, want %q", c.line, field, got, text)
			}
		}
	}
	for column, text := range map[string]string{"VALUE": "18.00", "PURCHASEDESC": "Pulls bought", "DESC": "Pulls"} {
		if got := items.listCell(byLine[12], column); got != text {
			t.Errorf("line 12: listCell %s = %q, want %q", column, got, text)
		}
	}
}

func TestDesktopAddress(t *testing.T) {
	cases := []struct {
		name                     string
		lines, names             []string
		street, city, state, zip string
	}{
		{"a name line, a street and a city line", []string{"Ann Lee", "12 Oak St", "Fairview City, DE 19458", "", ""}, []string{"Ann Lee"},
			"12 Oak St", "Fairview City", "DE", "19458"},
		{"a ZIP+4", []string{"12 Oak St", "Fairview City, DE 19458-1234", "", "", ""}, nil,
			"12 Oak St", "Fairview City", "DE", "19458-1234"},
		{"two street lines", []string{"12 Oak St", "Suite 4", "Fairview City, DE 19458", "", ""}, nil,
			"12 Oak St, Suite 4", "Fairview City", "DE", "19458"},
		{"no line of the form", []string{"12 Oak St", "Fairview City", "", "", ""}, nil,
			"12 Oak St, Fairview City", "", "", ""},
		{"the company in another case", []string{"LEE CO", "12 Oak St", "Fairview City, DE 19458", "", ""}, []string{"Ann Lee", "Lee Co"},
			"12 Oak St", "Fairview City", "DE", "19458"},
		{"all blank", []string{"", "", "", "", ""}, []string{"Ann Lee"}, "", "", "", ""},
		{"a line after the city line", []string{"Ann Lee", "12 Oak St", "Fairview City, DE 19458", "USA", ""}, []string{"Ann Lee"},
			"12 Oak St, USA", "Fairview City", "DE", "19458"},
		{"a second line equal to the name", []string{"12 Oak St", "Ann Lee", "Fairview City, DE 19458", "", ""}, []string{"Ann Lee"},
			"12 Oak St, Ann Lee", "Fairview City", "DE", "19458"},
		{"a blank name text", []string{"", "12 Oak St", "", "", ""}, []string{""}, "12 Oak St", "", "", ""},
		{"a blank first line, then the name", []string{"", "Ann Lee", "12 Oak St", "Fairview City, DE 19458", ""}, []string{"Ann Lee"},
			"12 Oak St", "Fairview City", "DE", "19458"},
	}
	for _, c := range cases {
		street, city, state, zip := desktopAddress(c.lines, c.names)
		if street != c.street || city != c.city || state != c.state || zip != c.zip {
			t.Errorf("%s: %q, %q, %q, %q; want %q, %q, %q, %q", c.name, street, city, state, zip, c.street, c.city, c.state, c.zip)
		}
	}
}

func TestListSheets_Parties(t *testing.T) {
	sheets := testListSheets(t, testListsPartiesCase, fileBytes(t, testDesktopCasesDir, testListsPartiesCase))
	customers, vendors := sheets[api.KindCustomers], sheets[api.KindVendors]
	if len(customers.table.Rows) != 4 || len(vendors.table.Rows) != 2 {
		t.Fatalf("%d customers, %d vendors; want 4, 2", len(customers.table.Rows), len(vendors.table.Rows))
	}
	check := func(label string, s sheet, row Row, want map[string]string) {
		t.Helper()
		for field, text := range want {
			if got := s.cell(row, field); got != text {
				t.Errorf("%s: %s = %q, want %q", label, field, got, text)
			}
		}
	}
	// PHONE1, PHONE2, CONT1, EMAIL and COMPANYNAME all differ: the sheet
	// reads PHONE1, EMAIL and COMPANYNAME only. BADDR1 is FIRSTNAME + LASTNAME.
	check("customer A", customers, customers.table.Rows[0], map[string]string{
		"name": "A", "company": "Lee Co", "email": "ann@example.com", "phone": "555-0101", "terms": "Net 30",
		"street": "12 Oak St", "city": "Fairview City", "state": "DE", "zip": "19458", "country": "",
	})
	check("customer A:Job 1", customers, customers.table.Rows[1], map[string]string{
		"name": "A:Job 1", "terms": "Upon completion of the project",
		"street": "5 Elm Rd", "city": "Town", "state": "OH", "zip": "44101-1234",
	})
	check("customer B", customers, customers.table.Rows[3], map[string]string{"street": "9 Pine Ave", "city": ""})
	check("vendor Acme", vendors, vendors.table.Rows[0], map[string]string{
		"name": "Acme Supply", "company": "Acme Inc", "email": "sales@acme.example.com", "phone": "555-0201",
		"account_number": "4471", "tax_id": "12-3456789", "is_1099": "yes",
		"street": "1 Main St", "city": "Town", "state": "TX", "zip": "75001", "country": "",
	})
	check("vendor Roe", vendors, vendors.table.Rows[1], map[string]string{
		"account_number": "", "tax_id": "", "is_1099": "", "street": "2 Side St",
	})
}

func testListSheets(t *testing.T, name string, data []byte) map[string]sheet {
	t.Helper()
	lists, err := readIIF(data)
	if err != nil {
		t.Fatalf("readIIF(%s): %v", name, err)
	}
	return listSheets(File{Kind: api.KindLists, Name: name, Data: data}, lists)
}

func TestListSheets(t *testing.T) {
	sheets := testListSheets(t, testListsCase, fileBytes(t, testDesktopCasesDir, testListsCase))
	if len(sheets) != 4 {
		t.Fatalf("%d sheets, want 4", len(sheets))
	}
	for _, id := range []string{api.KindAccounts, api.KindCustomers, api.KindVendors, api.KindProducts} {
		s, ok := sheets[id]
		if !ok {
			t.Errorf("no %s sheet", id)
			continue
		}
		kind, _ := KindByID(id)
		if s.kind.ID != id || s.file.Name != testListsCase || s.table.Source != api.SourceDesktop || s.lists == nil {
			t.Errorf("%s: kind %q, name %q, source %q, lists %v", id, s.kind.ID, s.file.Name, s.table.Source, s.lists != nil)
		}
		if len(s.table.Headings) != len(kind.Fields) {
			t.Errorf("%s: %d headings, want %d", id, len(s.table.Headings), len(kind.Fields))
		}
		for i, f := range kind.Fields {
			if i < len(s.table.Headings) && s.table.Headings[i] != f.ID {
				t.Errorf("%s: heading %d = %q, want %q", id, i, s.table.Headings[i], f.ID)
			}
			if s.file.Mapping[f.ID] != i {
				t.Errorf("%s: %s is mapped to %d, want %d", id, f.ID, s.file.Mapping[f.ID], i)
			}
		}
	}

	accounts := sheets[api.KindAccounts]
	if len(accounts.table.Rows) != 10 {
		t.Fatalf("accounts: %d rows, want 10", len(accounts.table.Rows))
	}
	first := accounts.table.Rows[0]
	if first.Number != 4 {
		t.Errorf("first account: Number = %d, want the IIF line 4", first.Number)
	}
	want := map[string]string{"name": "Checking", "type": "BANK", "detail_type": "", "number": "1010", "description": "Main account"}
	for field, text := range want {
		if got := accounts.cell(first, field); got != text {
			t.Errorf("Checking: %s = %q, want %q", field, got, text)
		}
	}
	undeposited := accounts.table.Rows[9]
	if got := accounts.cell(undeposited, "detail_type"); got != "UNDEPOSIT" {
		t.Errorf("Undeposited Funds: detail_type = %q, want the EXTRA UNDEPOSIT", got)
	}
	if got := accounts.listCell(first, "OBAMOUNT"); got != "1250.00" {
		t.Errorf("listCell OBAMOUNT = %q, want 1250.00", got)
	}
	for _, row := range accounts.table.Rows {
		wantHidden := row.Number == 6
		if accounts.hidden[row.Number] != wantHidden {
			t.Errorf("accounts line %d: hidden %v, want %v", row.Number, accounts.hidden[row.Number], wantHidden)
		}
	}
	vendors := sheets[api.KindVendors]
	vendor := vendors.table.Rows[0]
	if got := vendors.cell(vendor, "name"); got != "Acme Supply" || vendor.Number != 17 {
		t.Errorf("vendor: name %q at line %d, want Acme Supply at 17", got, vendor.Number)
	}
	if !vendors.hidden[17] {
		t.Error("vendor line 17 is hidden (HIDDEN = Y)")
	}
	if got := sheets[api.KindCustomers].hidden[15]; got {
		t.Error("customer line 15 is not hidden")
	}
	if got := sheets[api.KindProducts].cell(sheets[api.KindProducts].table.Rows[0], "name"); got != "Widget" {
		t.Errorf("item name = %q", got)
	}

	online := sheet{file: File{Name: "x.csv"}, table: Table{Rows: []Row{first}}}
	if got := online.listCell(first, "OBAMOUNT"); got != "" {
		t.Errorf("a sheet with no lists file answers %q", got)
	}

	only := testListSheets(t, "accounts-only.iif", []byte("!ACCNT\tNAME\tACCNTTYPE\nACCNT\tCash\tBANK\n!CUST\tNAME\n"))
	if len(only) != 1 {
		t.Errorf("%d sheets, want 1: a list with no rows gives no sheet", len(only))
	}
	if _, ok := only[api.KindCustomers]; ok {
		t.Error("a customers sheet for a list with no rows")
	}
}
