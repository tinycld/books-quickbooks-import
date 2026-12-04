package qbo

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The Desktop names in the reports: the accounts and the items a report text
// names (spec 3.2.8, 5.1 and 5.2).

func TestFoldDesktop(t *testing.T) {
	if a, b := foldDesktop(`4" Sander Blades`), foldDesktop("4' sander  blades"); a != b {
		t.Errorf("foldDesktop: %q and %q, want one text", a, b)
	}
	for _, text := range []string{"  Job Costs:Materials - Job ", "*Inventory Asset", ""} {
		if got, want := foldDesktop(text), Fold(text); got != want {
			t.Errorf("foldDesktop(%q) = %q, want Fold's %q", text, got, want)
		}
	}
}

func TestDesktopAccountName(t *testing.T) {
	cases := []struct{ text, number, name, leaf string }{
		{"1013 · Bank Accounts 1000:1014 · 1100 - 1ST FED CHECKING (delete", "1014",
			"Bank Accounts 1000:1100 - 1ST FED CHECKING (delete", "1100 - 1ST FED CHECKING (delete"},
		{"*Inventory Asset", "", "*Inventory Asset", "*Inventory Asset"},
		{"1033 · Cash advance", "1033", "Cash advance", "Cash advance"},
		{"Parent:1040 · Child", "1040", "Parent:Child", "Child"},
	}
	for _, c := range cases {
		number, name, leaf := desktopAccountName(c.text)
		if number != c.number || name != c.name || leaf != c.leaf {
			t.Errorf("desktopAccountName(%q) = %q, %q, %q; want %q, %q, %q", c.text, number, name, leaf, c.number, c.name, c.leaf)
		}
	}
}

// testFindAccounts is a lists file of accounts for TestFindReportAccount: a
// non-posting account and an Error row, each with a number.
const testFindAccounts = "!ACCNT\tNAME\tACCNTTYPE\tACCNUM\n" +
	"ACCNT\tRepayment:Cash advance\tOCLIAB\t1033\n" +
	"ACCNT\tFees:Other\tEXP\t\n" +
	"ACCNT\tCosts:Other\tCOGS\t\n" +
	"ACCNT\tSales\tINC\t4000\n" +
	"ACCNT\tEstimates\tNONPOSTING\t7000\n" +
	"ACCNT\tBad\tXYZ\t8000\n"

func TestFindReportAccount(t *testing.T) {
	// Each run is a subtest: a probe stays in planLater until its test ends.
	t.Run("desktop", testFindReportAccountDesktop)
	t.Run("online", testFindReportAccountOnline)
}

func testFindReportAccountDesktop(t *testing.T) {
	snapshot := api.Snapshot{Accounts: []api.SnapshotAccount{
		{ID: "booksbank00001", FullName: "Bank", Number: "1000", Type: "bank", DetailType: "checking"},
		{ID: "booksdeposits01", FullName: "Deposits", Number: "7000", Type: "bank", DetailType: "savings"},
		{ID: "booksloana00001", FullName: "Loan A", Number: "2000", Type: "long_term_liability", DetailType: "notes_payable"},
		{ID: "booksloanb00001", FullName: "Loan B", Number: "2000", Type: "long_term_liability", DetailType: "notes_payable"},
		{ID: "bookshose00001", FullName: `Hose 4" Rental`, Type: "income", DetailType: "service_fee_income"},
	}}
	probed := false
	testProbe(t, func(r *run) {
		probed = true
		advance, ok := r.findAccount("Repayment:Cash advance")
		if !ok {
			t.Fatal("Repayment:Cash advance is not in the plan")
		}
		found := func(text, wantID string) {
			t.Helper()
			ref, problem := r.findReportAccount(text)
			if problem != "" || ref.id != wantID {
				t.Errorf("%q: account %q, problem %q; want %q", text, ref.id, problem, wantID)
			}
		}
		refused := func(text, want string) {
			t.Helper()
			ref, problem := r.findReportAccount(text)
			if problem != want {
				t.Errorf("%q: account %q, problem %q; want problem %q", text, ref.id, problem, want)
			}
		}
		found("1033 · Cash advance", advance.id)
		found("1000 · Old name", "booksbank00001")
		found("9999 · Cash advance", advance.id)
		found("Repayment:Cash advance", advance.id)
		found("Hose 4' Rental", "bookshose00001")
		found(`Hose 4" Rental`, "bookshose00001")
		refused("Other", fmt.Sprintf(msgManyAccountsF, "Other"))
		refused("Nope", fmt.Sprintf(msgNoAccountF, "Nope"))
		// Review Focus 3: the number of a non-posting row and of an Error row
		// find no account, also when Books has an account with that number.
		refused("7000 · Estimates", fmt.Sprintf(msgNoAccountF, "7000 · Estimates"))
		refused("8000 · Bad", fmt.Sprintf(msgNoAccountF, "8000 · Bad"))
		refused("2000 · X", fmt.Sprintf(msgNoAccountF, "2000 · X"))
	})
	testPlan(t, snapshot, testListsFile("find-accounts.iif", []byte(testFindAccounts)))
	if !probed {
		t.Fatal("the probe did not run")
	}
}

// An Online run has no number rule.
func testFindReportAccountOnline(t *testing.T) {
	snapshot := api.Snapshot{Accounts: []api.SnapshotAccount{
		{ID: "bookssales00001", FullName: "Sales", Type: "income", DetailType: "service_fee_income"},
		{ID: "booksadvance001", FullName: "Repayment:Cash advance", Number: "1033", Type: "other_current_liability", DetailType: "other_current_liability"},
	}}
	probed := false
	testProbe(t, func(r *run) {
		probed = true
		if r.source != api.SourceOnline {
			t.Fatalf("source %q, want Online", r.source)
		}
		if ref, problem := r.findReportAccount("Sales"); problem != "" || ref.id != "bookssales00001" {
			t.Errorf("Sales: %q, %q", ref.id, problem)
		}
		text := "1033 · Cash advance"
		if ref, problem := r.findReportAccount(text); problem != fmt.Sprintf(msgNoAccountF, text) {
			t.Errorf("%q: account %q, problem %q; want no account", text, ref.id, problem)
		}
	})
	testPlan(t, snapshot, testAccountsFile(t, []string{"Misc", "Income", "", "", ""}))
	if !probed {
		t.Fatal("the probe did not run")
	}
}

// testFindItems is a lists file of items for TestFindReportItem. Broken has
// no income account: its row is an Error.
const testFindItems = "!ACCNT\tNAME\tACCNTTYPE\n" +
	"ACCNT\tSales\tINC\n" +
	"!INVITEM\tNAME\tINVITEMTYPE\tACCNT\tPURCHASEDESC\tDESC\n" +
	"INVITEM\t4' Sander Blades\tSERV\tSales\t\t\n" +
	"INVITEM\t6 Mil Poly\tSERV\tSales\t6 MIL 20X100 CLR POLY\t\n" +
	"INVITEM\tTape\tSERV\tSales\tTape\tTape\n" +
	"INVITEM\tBag\tSERV\tSales\tA\tB\n" +
	"INVITEM\tRope\tSERV\tSales\t\tHemp rope\n" +
	"INVITEM\tPads:Large\tSERV\tSales\t\t\n" +
	"INVITEM\tMats:Large\tSERV\tSales\t\t\n" +
	"INVITEM\tCord\tSERV\tSales\t\t\n" +
	"INVITEM\tReel\tSERV\tSales\tx\t\n" +
	"INVITEM\tSpool (y)\tSERV\tSales\t\t\n" +
	"INVITEM\tSpool\tSERV\tSales\ty\t\n" +
	"INVITEM\tBroken\tSERV\t\t\t\n"

func TestFindReportItem(t *testing.T) {
	snapshot := api.Snapshot{Products: []api.SnapshotProduct{
		{ID: "bookscord00001", Name: "Cord", Type: "service"},
		{ID: "booksreelx0001", Name: "Reel (x)", Type: "service"},
		{ID: "bookswidget001", Name: "Widget", Type: "service"},
	}}
	probed := false
	testProbe(t, func(r *run) {
		probed = true
		products := testKindRows(r, api.KindProducts)
		idOf := func(line int) string {
			t.Helper()
			for _, w := range testRunWrites(r, api.KindProducts) {
				if w.Row == line {
					return w.ID
				}
			}
			t.Fatalf("no products write of line %d: %+v", line, products)
			return ""
		}
		found := func(text string, parents []string, wantID string) {
			t.Helper()
			ref, ok := r.findReportItem(text, parents)
			if !ok || ref.id != wantID {
				t.Errorf("%q %q: item %q, found %v; want %q", text, parents, ref.id, ok, wantID)
			}
		}
		notFound := func(text string, parents []string) {
			t.Helper()
			if ref, ok := r.findReportItem(text, parents); ok {
				t.Errorf("%q %q finds %+v, want none", text, parents, ref)
			}
		}
		found(`4" Sander Blades`, nil, idOf(4))
		found("6 Mil Poly (6 MIL 20X100 CLR POLY)", nil, idOf(5))
		found("6 mil poly", nil, idOf(5))
		found("Tape (Tape)", nil, idOf(6))
		found("Bag (A)", nil, idOf(7))
		found("Bag (B)", nil, idOf(7))
		found("Rope (Hemp rope)", nil, idOf(8))
		found("Large", []string{"Pads"}, idOf(9))
		found("Large", []string{"Mats"}, idOf(10))
		found("Large", []string{"Pads (FLOOR PADS)"}, idOf(9))
		notFound("Large", nil)
		// Spec 5.1's order: the first step that has an item decides. The Cord
		// row matches the Books product Cord, so it is Skipped with its id;
		// the Books product Reel (x) is not read, the lists item Reel is.
		found("Cord", nil, "bookscord00001")
		found("Reel (x)", nil, idOf(12))
		found("Spool (y)", nil, idOf(13))
		found("Widget", nil, "bookswidget001")
		found("Widget (old text)", nil, "bookswidget001")
		notFound("Nope", nil)
		notFound("Broken", nil)
	})
	resp := testPlan(t, snapshot, testListsFile("find-items.iif", []byte(testFindItems)))
	if !probed {
		t.Fatal("the probe did not run")
	}
	k := testKind(t, resp, api.KindProducts)
	testStatus(t, k, 11, api.StatusSkipped, reasonExists)
	testStatus(t, k, 15, api.StatusError, msgIncomeRequired)
}

// testMarkLists is a lists file whose names have `'` where a Books record of
// TestListsMatchBooksByDesktopFold may have `"` (spec 3.2.8).
const testMarkLists = "!ACCNT\tNAME\tACCNTTYPE\n" +
	"ACCNT\tSales\tINC\n" +
	"ACCNT\tHose 4' Rental\tINC\n" +
	"!CUST\tNAME\n" +
	"CUST\tBob's 4' Co\n" +
	"!VEND\tNAME\n" +
	"VEND\tAnn's 4' Supply\n" +
	"!INVITEM\tNAME\tINVITEMTYPE\tACCNT\n" +
	"INVITEM\t4' Sander Blades\tSERV\tSales\n"

// A lists name matches the Books record whose name differs only by `'` and
// `"`, and the one with the same `'`: each row is Skipped with the Books id.
func TestListsMatchBooksByDesktopFold(t *testing.T) {
	t.Run("double mark in Books", func(t *testing.T) { testListsMatchBooks(t, `"`) })
	t.Run("single mark in Books", func(t *testing.T) { testListsMatchBooks(t, "'") })
}

func testListsMatchBooks(t *testing.T, mark string) {
	named := func(format string) string { return fmt.Sprintf(format, mark) }
	snapshot := api.Snapshot{
		Accounts:  []api.SnapshotAccount{{ID: "bookshose00001", FullName: named("Hose 4%s Rental"), Type: "income", DetailType: "service_fee_income"}},
		Customers: []api.SnapshotCustomer{{ID: "booksbob000001", DisplayName: named("Bob's 4%s Co")}},
		Vendors:   []api.SnapshotVendor{{ID: "booksann000001", DisplayName: named("Ann's 4%s Supply")}},
		Products:  []api.SnapshotProduct{{ID: "booksblades001", Name: named("4%s Sander Blades"), Type: "service"}},
	}
	probed := false
	testProbe(t, func(r *run) {
		probed = true
		if ref, ok := r.findAccount("Hose 4' Rental"); !ok || ref.id != "bookshose00001" {
			t.Errorf("account: %q, %v; want bookshose00001", ref.id, ok)
		}
		if id := r.customers[r.foldName("Bob's 4' Co")]; id != "booksbob000001" {
			t.Errorf("customer: %q, want booksbob000001", id)
		}
		if id, ok := r.vendorByName("Ann's 4' Supply"); !ok || id != "booksann000001" {
			t.Errorf("vendor: %q, %v; want booksann000001", id, ok)
		}
		if id, _, ok := r.productByName("4' Sander Blades"); !ok || id != "booksblades001" {
			t.Errorf("item: %q, %v; want booksblades001", id, ok)
		}
	})
	resp := testPlan(t, snapshot, testListsFile("marks.iif", []byte(testMarkLists)))
	if !probed {
		t.Fatal("the probe did not run")
	}
	testStatus(t, testKind(t, resp, api.KindAccounts), 3, api.StatusSkipped, reasonExists)
	testStatus(t, testKind(t, resp, api.KindCustomers), 5, api.StatusSkipped, reasonExists)
	testStatus(t, testKind(t, resp, api.KindVendors), 7, api.StatusSkipped, reasonExists)
	testStatus(t, testKind(t, resp, api.KindProducts), 9, api.StatusSkipped, reasonExists)
	for _, kind := range []string{api.KindCustomers, api.KindVendors} {
		if writes := testWrites(resp, kind); len(writes) != 0 {
			t.Errorf("%s: %d writes, want none", kind, len(writes))
		}
	}
	if writes := testWrites(resp, api.KindAccounts); len(writes) != 1 {
		t.Errorf("accounts: %d writes, want the one of Sales", len(writes))
	}
}

// testKindRows is the rows the run has planned of a kind.
func testKindRows(r *run, kind string) []api.PlanRow {
	if k, ok := r.kinds[kind]; ok {
		return k.Rows
	}
	return nil
}

// testRunWrites is the writes of a kind the run has planned.
func testRunWrites(r *run, kind string) []api.RecordWrite {
	var writes []api.RecordWrite
	for _, g := range r.groups {
		for _, w := range g.Writes {
			if w.Kind == kind {
				writes = append(writes, w)
			}
		}
	}
	return writes
}

// testErrorItemTexts is the folded texts a report can name an Error item of
// the products sheet by: its last level, alone and with its PURCHASEDESC or
// DESC, each with the item's IIF name.
func testErrorItemTexts(r *run) map[string]string {
	s := r.sheets[api.KindProducts]
	errors := map[int]bool{}
	for _, row := range testKindRows(r, api.KindProducts) {
		if row.Status == api.StatusError {
			errors[row.Row] = true
		}
	}
	texts := map[string]string{}
	for _, row := range s.table.Rows {
		if !errors[row.Number] {
			continue
		}
		name := s.cell(row, "name")
		leaf := name[strings.LastIndex(name, ":")+1:]
		texts[foldDesktop(leaf)] = name
		for _, column := range []string{"PURCHASEDESC", "DESC"} {
			if desc := s.listCell(row, column); desc != "" {
				texts[foldDesktop(leaf+" ("+desc+")")] = name
			}
		}
	}
	return texts
}

func TestFindReportNames_Real(t *testing.T) {
	balances := readDesktopTable(t, "desktop-trial-balance-cash.csv", "balances")
	valuation := readDesktopTable(t, "desktop-inventory-valuation.csv", "inventory")
	orders := readDesktopTable(t, "desktop-open-po.csv", "purchase-orders")
	detail := readDesktopTable(t, testValuationDetail, "inventory-history")
	if len(balances.Rows) != 121 || len(valuation.Rows) != 102 || len(orders.Rows) != 11 {
		t.Fatalf("rows: %d, %d, %d; want 121, 102, 11", len(balances.Rows), len(valuation.Rows), len(orders.Rows))
	}
	accrual := readDesktopTable(t, "desktop-trial-balance.csv", "balances")
	if len(accrual.Rows) != 122 {
		t.Fatalf("accrual trial balance rows: %d, want 122", len(accrual.Rows))
	}
	withoutLast := func(group []string) []string {
		if len(group) == 0 {
			return nil
		}
		return group[:len(group)-1]
	}
	type itemText struct {
		report, text string
		parents      []string
	}
	var items []itemText
	for _, row := range valuation.Rows {
		items = append(items, itemText{"valuation", row.Cells[0], row.Group})
	}
	for _, row := range orders.Rows {
		items = append(items, itemText{"purchase orders", row.Cells[0], withoutLast(row.Group)})
	}
	seen := map[string]bool{}
	for _, row := range detail.Rows {
		if row.Cells[0] == "" {
			t.Fatalf("valuation detail row %d has no item text", row.Number)
		}
		if !seen[row.Cells[0]] {
			seen[row.Cells[0]] = true
			items = append(items, itemText{"valuation detail", row.Cells[0], withoutLast(row.Group)})
		}
	}

	probed := false
	testProbe(t, func(r *run) {
		probed = true
		for _, row := range balances.Rows {
			if _, problem := r.findReportAccount(row.Cells[0]); problem != "" {
				t.Errorf("trial balance row %d %q: %s", row.Number, row.Cells[0], problem)
			}
		}
		for _, row := range accrual.Rows {
			if _, problem := r.findReportAccount(row.Cells[0]); problem != "" {
				t.Errorf("accrual trial balance row %d %q: %s", row.Number, row.Cells[0], problem)
			}
		}
		errorTexts := testErrorItemTexts(r)
		errorItems := map[string]bool{}
		for _, item := range items {
			if _, ok := r.findReportItem(item.text, item.parents); ok {
				continue
			}
			name, isError := errorTexts[foldDesktop(item.text)]
			if !isError {
				t.Errorf("%s %q (parents %q): no item", item.report, item.text, item.parents)
				continue
			}
			errorItems[name] = true
			t.Logf("%s %q names the Error item %q", item.report, item.text, name)
		}
		if len(errorTexts) == 0 {
			t.Error("the products sheet has no Error item")
		}
		names := make([]string, 0, len(errorItems))
		for name := range errorItems {
			names = append(names, name)
		}
		sort.Strings(names)
		t.Logf("%d Error items named: %q", len(names), names)
	})
	name := "desktop-lists.iif"
	resp := testPlan(t, api.Snapshot{}, testListsFile(name, fileBytes(t, testDesktopDir, name)))
	if !probed {
		t.Fatal("the probe did not run")
	}
	if k := testKind(t, resp, api.KindProducts); k.Errors != 19 {
		t.Errorf("products: %d Errors, want the 19 of Task 7", k.Errors)
	}
}
