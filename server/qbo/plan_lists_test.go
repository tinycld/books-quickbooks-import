package qbo

import (
	"fmt"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The plan of a Desktop lists file: the refusals of the request and the
// accounts (spec 2, 4.2 and 4.5).

func testListsFile(name string, data []byte) File {
	return File{Kind: api.KindLists, Name: name, Data: data}
}

func testCaseListsFile(t *testing.T) File {
	t.Helper()
	return testListsFile(testListsCase, fileBytes(t, testDesktopCasesDir, testListsCase))
}

// testPlanError is the error of the plan of the files.
func testPlanError(t *testing.T, files ...File) string {
	t.Helper()
	req := api.PlanRequest{Date: testDate, IncomeAndExpenses: true}
	_, err := Planner{NewID: testCounter()}.Plan(req, files)
	if err == nil {
		return ""
	}
	return err.Error()
}

func testMixText(desktop, online string) string {
	return fmt.Sprintf("%s is a QuickBooks Desktop file and %s is a QuickBooks Online file. Use the files of one product.", desktop, online)
}

func TestPlanLists_Refusals(t *testing.T) {
	lists := testCaseListsFile(t)
	onlineAccounts := testRealFile(t, api.KindAccounts, "testdrive-accounts.csv")
	onlineBalances := testRealFile(t, api.KindBalances, "testdrive-trial-balance.csv")
	onlineCustomers := testRealFile(t, api.KindCustomers, "testdrive-customers.xls")
	customersKind, _ := KindByID(api.KindCustomers)

	accountsOnly := testListsFile("accounts-only.iif", []byte("!ACCNT\tNAME\tACCNTTYPE\nACCNT\tCash\tBANK\n"))
	bigHead := []byte("!ACCNT\tNAME\tACCNTTYPE\nACCNT\t")
	big := testListsFile("big.iif", append(bigHead, make([]byte, api.MaxFileBytes+1-len(bigHead))...))
	if len(big.Data) != api.MaxFileBytes+1 {
		t.Fatalf("the big file has %d bytes, want %d", len(big.Data), api.MaxFileBytes+1)
	}
	var vendors strings.Builder
	vendors.WriteString("!VEND\tNAME\n")
	for i := range api.MaxDataRows + 1 {
		fmt.Fprintf(&vendors, "VEND\tVendor %d\n", i)
	}
	manyVendors := testListsFile("many-vendors.iif", []byte(vendors.String()))

	cases := []struct {
		name  string
		files []File
		want  string
	}{
		{"lists and an accounts file", []File{lists, onlineAccounts},
			fmt.Sprintf("%s and testdrive-accounts.csv are both Chart of accounts files: give one file of each kind.", testListsCase)},
		{"an accounts file and lists", []File{onlineAccounts, lists},
			fmt.Sprintf("testdrive-accounts.csv and %s are both Chart of accounts files: give one file of each kind.", testListsCase)},
		{"lists and an Online trial balance", []File{lists, onlineBalances}, testMixText(testListsCase, "testdrive-trial-balance.csv")},
		{"an Online trial balance and lists", []File{onlineBalances, lists}, testMixText(testListsCase, "testdrive-trial-balance.csv")},
		{"lists with no customer and a customers file", []File{accountsOnly, onlineCustomers},
			fmt.Sprintf("accounts-only.iif and testdrive-customers.xls are both %s files: give one file of each kind.", customersKind.Name)},
		{"a lists file over the size", []File{big}, "big.iif: " + api.ProblemTooBig},
		{"two lists files", []File{lists, accountsOnly},
			fmt.Sprintf("%s and accounts-only.iif are both Lists files: give one file of each kind.", testListsCase)},
		{"a list over the rows", []File{manyVendors}, "many-vendors.iif: " + ProblemTooManyRows},
		{"lists and the Desktop trial balance", []File{lists, testRealDesktopBalances(t)}, ""},
	}
	for _, c := range cases {
		if got := testPlanError(t, c.files...); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// The size and row refusals of every file come before the refusal of two
// files of one kind (spec 2), whatever the order of the files.
func TestPlanLists_SizeBeforeDuplicate(t *testing.T) {
	lists := testCaseListsFile(t)
	onlineAccounts := testRealFile(t, api.KindAccounts, "testdrive-accounts.csv")
	bigHead := []byte("!ACCNT\tNAME\tACCNTTYPE\nACCNT\t")
	big := testListsFile("big.iif", append(bigHead, make([]byte, api.MaxFileBytes+1-len(bigHead))...))
	want := "big.iif: " + api.ProblemTooBig
	if got := testPlanError(t, lists, onlineAccounts, big); got != want {
		t.Errorf("lists, accounts, big lists:\n got %q\nwant %q", got, want)
	}
	if got := testPlanError(t, big, lists, onlineAccounts); got != want {
		t.Errorf("big lists, lists, accounts:\n got %q\nwant %q", got, want)
	}
}

func testRealDesktopBalances(t *testing.T) File {
	t.Helper()
	name := "desktop-trial-balance-cash.csv"
	return testFile(t, api.KindBalances, name, fileBytes(t, testDesktopDir, name), nil)
}

func TestPlanLists_Accounts(t *testing.T) {
	snapshot := api.Snapshot{Accounts: []api.SnapshotAccount{
		{ID: "booksavings0001", FullName: "Savings", Type: "bank", DetailType: "savings"},
	}}
	testProbe(t, func(r *run) {
		if r.source != api.SourceDesktop || r.lists == nil {
			t.Errorf("run source %q, lists %v; want Desktop with the lists file", r.source, r.lists != nil)
		}
		if ref, ok := r.findAccount("Estimates"); ok {
			t.Errorf("Estimates finds an account: %+v", ref)
		}
		if _, ok := r.findAccount("Other:Estimates"); !ok {
			t.Error("Other:Estimates finds no account")
		}
		if _, ok := r.findAccount("Electric"); !ok {
			t.Error("Electric finds no account")
		}
	})
	resp := testPlan(t, snapshot, testCaseListsFile(t))
	k := testKind(t, resp, api.KindAccounts)
	if k.Kind != api.KindAccounts || len(k.Rows) != 10 {
		t.Fatalf("accounts: kind %q, %d rows; want 10", k.Kind, len(k.Rows))
	}
	for i, row := range k.Rows {
		if row.Row != i+4 {
			t.Errorf("plan row %d is row %d, want the IIF line %d", i, row.Row, i+4)
		}
	}
	testStatus(t, k, 4, api.StatusReady, "")
	testStatus(t, k, 5, api.StatusReady, "")
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusSkipped, reasonNonPosting)
	testStatus(t, k, 8, api.StatusError, fmt.Sprintf(msgNoAccountF, "Estimates"))
	testStatus(t, k, 10, api.StatusReady, "")
	testStatus(t, k, 11, api.StatusError, fmt.Sprintf(msgUnknownType, "XYZ"))
	testStatus(t, k, 12, api.StatusSkipped, reasonExists)
	testStatus(t, k, 13, api.StatusReady, "")

	_, checking := testWriteOf(t, resp, api.KindAccounts, 4)
	if checking["type"] != "bank" || checking["detail_type"] != "checking" || checking["number"] != "1010" || checking["description"] != "Main account" {
		t.Errorf("Checking body: %v", checking)
	}
	parent, _ := testWriteOf(t, resp, api.KindAccounts, 5)
	_, electric := testWriteOf(t, resp, api.KindAccounts, 6)
	if electric["parent"] != parent.ID || electric["name"] != "Electric" {
		t.Errorf("Utilities:Electric: parent %v, name %v; want %s, Electric", electric["parent"], electric["name"], parent.ID)
	}
	_, undeposited := testWriteOf(t, resp, api.KindAccounts, 13)
	if undeposited["type"] != "other_current_asset" || undeposited["detail_type"] != "undeposited_funds" {
		t.Errorf("Undeposited Funds body: %v", undeposited)
	}
	if row := testRow(t, k, 4); row.Detail != "" {
		t.Errorf("Checking detail %q, want none", row.Detail)
	}
	for _, w := range testWrites(resp, api.KindAccounts) {
		if w.Row == 7 || w.Name == "Estimates" {
			t.Errorf("a write for the non-posting account: %+v", w)
		}
	}
}

// A non-posting row is Skipped as non-posting and never filed, also when
// Books has an account of its full name.
func TestPlanLists_NonPostingBeforeMatch(t *testing.T) {
	snapshot := api.Snapshot{Accounts: []api.SnapshotAccount{
		{ID: "booksestimates1", FullName: "Estimates", Type: "other_current_asset", DetailType: "other_current_assets"},
	}}
	testProbe(t, func(r *run) {
		if ref, ok := r.findAccount("Estimates"); ok {
			t.Errorf("Estimates finds an account: %+v", ref)
		}
	})
	text := "!ACCNT\tNAME\tACCNTTYPE\nACCNT\tEstimates\tNONPOSTING\n"
	resp := testPlan(t, snapshot, testListsFile("non-posting.iif", []byte(text)))
	testStatus(t, testKind(t, resp, api.KindAccounts), 2, api.StatusSkipped, reasonNonPosting)
}

func TestPlanLists_OtherNames(t *testing.T) {
	text := "!ACCNT\tNAME\tACCNTTYPE\nACCNT\tCash\tBANK\n!OTHERNAME\tNAME\nOTHERNAME\tOwner\n"
	resp := testPlan(t, api.Snapshot{}, testListsFile("other-names.iif", []byte(text)))
	if testHasNote(resp, noteOtherNames) != 1 {
		t.Errorf("notes %q, want %q once", resp.Notes, noteOtherNames)
	}
	resp = testPlan(t, api.Snapshot{}, testCaseListsFile(t))
	if testHasNote(resp, noteOtherNames) != 0 {
		t.Errorf("a file with the !OTHERNAME header and no row has the note: %q", resp.Notes)
	}
}

func testPartiesListsFile(t *testing.T) File {
	t.Helper()
	return testListsFile(testListsPartiesCase, fileBytes(t, testDesktopCasesDir, testListsPartiesCase))
}

func TestPlanLists_Customers(t *testing.T) {
	resp := testPlan(t, api.Snapshot{}, testPartiesListsFile(t))
	k := testKind(t, resp, api.KindCustomers)
	if len(k.Rows) != 4 || k.Ready != 4 {
		t.Fatalf("customers: %d rows, %d Ready; want 4, 4: %+v", len(k.Rows), k.Ready, k.Rows)
	}
	for _, row := range []int{4, 5, 6, 7} {
		testStatus(t, k, row, api.StatusReady, "")
	}
	top, a := testWriteOf(t, resp, api.KindCustomers, 4)
	if a["display_name"] != "A" || a["parent"] != nil || a["company"] != "Lee Co" || a["email"] != "ann@example.com" || a["phone"] != "555-0101" || a["terms"] != "net_30" {
		t.Errorf("A body: %v", a)
	}
	address, _ := a["billing_address"].(map[string]any)
	if address["line1"] != "12 Oak St" || address["city"] != "Fairview City" || address["region"] != "DE" || address["postal_code"] != "19458" {
		t.Errorf("A billing address: %v", a["billing_address"])
	}
	_, job := testWriteOf(t, resp, api.KindCustomers, 5)
	if job["display_name"] != "Job 1" || job["parent"] != top.ID {
		t.Errorf("A:Job 1 body: %v, want display name Job 1 under %s", job, top.ID)
	}
	jobAddress, _ := job["billing_address"].(map[string]any)
	if jobAddress["line1"] != "5 Elm Rd" || jobAddress["postal_code"] != "44101-1234" {
		t.Errorf("A:Job 1 billing address: %v", job["billing_address"])
	}
	if _, ok := job["terms"]; ok {
		t.Errorf("A:Job 1 has terms %v for a text Books does not have", job["terms"])
	}
	if want := fmt.Sprintf(detailTermsF, "Upon completion of the project"); testRow(t, k, 5).Detail != want {
		t.Errorf("A:Job 1 detail %q, want %q", testRow(t, k, 5).Detail, want)
	}
	_, phase := testWriteOf(t, resp, api.KindCustomers, 6)
	if phase["display_name"] != "Job 1:Phase 2" || phase["parent"] != top.ID {
		t.Errorf("A:Job 1:Phase 2 body: %v, want display name Job 1:Phase 2 under %s", phase, top.ID)
	}
	if got := testRow(t, k, 6).Detail; got != detailFlattened {
		t.Errorf("A:Job 1:Phase 2 detail %q, want %q", got, detailFlattened)
	}
	if _, ok := phase["billing_address"]; ok {
		t.Errorf("A:Job 1:Phase 2 has an address: %v", phase["billing_address"])
	}
	_, bee := testWriteOf(t, resp, api.KindCustomers, 7)
	beeAddress, _ := bee["billing_address"].(map[string]any)
	if beeAddress["line1"] != "9 Pine Ave" || beeAddress["city"] != "" {
		t.Errorf("B billing address: %v, want the company line left out", bee["billing_address"])
	}
}

func TestPlanLists_Vendors(t *testing.T) {
	resp := testPlan(t, api.Snapshot{}, testPartiesListsFile(t))
	k := testKind(t, resp, api.KindVendors)
	if len(k.Rows) != 2 || k.Ready != 2 {
		t.Fatalf("vendors: %d rows, %d Ready; want 2, 2: %+v", len(k.Rows), k.Ready, k.Rows)
	}
	_, acme := testWriteOf(t, resp, api.KindVendors, 9)
	if acme["account_number"] != "4471" || acme["tax_id_type"] != "ein" || acme["tax_id"] != "123456789" || acme["track_1099"] != true {
		t.Errorf("Acme body: %v", acme)
	}
	address, _ := acme["address"].(map[string]any)
	if address["line1"] != "1 Main St" || address["city"] != "Town" || address["region"] != "TX" || address["postal_code"] != "75001" {
		t.Errorf("Acme address: %v, want the PRINTAS line left out", acme["address"])
	}
	_, roe := testWriteOf(t, resp, api.KindVendors, 10)
	roeAddress, _ := roe["address"].(map[string]any)
	if roeAddress["line1"] != "2 Side St" {
		t.Errorf("Roe address: %v, want the FIRSTNAME LASTNAME line left out", roe["address"])
	}
	// A 1099 column that is not a yes writes no track_1099 key at all.
	if value, ok := roe["track_1099"]; ok {
		t.Errorf("Roe (1099 N): track_1099 = %v, want no key", value)
	}
}

// The Errors of the real lists file, by kind, each read for its reason: the one
// customer error is the cutover's "Row 727 has the same name." (line 728 names
// the same customer and job as line 727); no vendor has an error.
const (
	realCustomerErrors = 1
	realVendorErrors   = 0
)

func TestPlanLists_RealParties(t *testing.T) {
	name := "desktop-lists.iif"
	resp := testPlan(t, api.Snapshot{}, testListsFile(name, fileBytes(t, testDesktopDir, name)))
	cases := []struct {
		kind         string
		rows, errors int
	}{
		{api.KindCustomers, 884, realCustomerErrors},
		{api.KindVendors, 1033, realVendorErrors},
	}
	for _, c := range cases {
		k := testKind(t, resp, c.kind)
		if len(k.Rows) != c.rows || k.Ready+k.Skipped+k.Errors != c.rows || k.Errors != c.errors {
			t.Errorf("%s: %d rows, %d Ready, %d Skipped, %d Errors; want %d rows, %d Errors", c.kind, len(k.Rows), k.Ready, k.Skipped, k.Errors, c.rows, c.errors)
		}
		for _, row := range k.Rows {
			if row.Status == api.StatusError {
				t.Logf("%s line %d (%s): %s", c.kind, row.Row, row.Name, row.Reason)
			}
		}
	}
}

func TestPlanLists_Items(t *testing.T) {
	file := testListsFile(testListsItemsCase, fileBytes(t, testDesktopCasesDir, testListsItemsCase))
	resp := testPlan(t, api.Snapshot{}, file)
	k := testKind(t, resp, api.KindProducts)
	if k.Kind != api.KindProducts || len(k.Rows) != 14 {
		t.Fatalf("products: kind %q, %d rows; want 14: %+v", k.Kind, len(k.Rows), k.Rows)
	}
	accounts := testKind(t, resp, api.KindAccounts)
	accountID := func(line int) string {
		t.Helper()
		if row := testRow(t, accounts, line); row.Status != api.StatusReady {
			t.Fatalf("account line %d: %+v", line, row)
		}
		w, _ := testWriteOf(t, resp, api.KindAccounts, line)
		return w.ID
	}
	income, cogs, asset := accountID(4), accountID(7), accountID(8)

	t.Run("a service with an income account", func(t *testing.T) {
		testStatus(t, k, 10, api.StatusReady, "")
		if w, b := testWriteOf(t, resp, api.KindProducts, 10); b["type"] != "service" || b["income_account"] != income || w.Kind != api.KindProducts || w.Name != "Framing" {
			t.Errorf("Framing: %+v %v", w, b)
		}
	})
	t.Run("b expense ACCNT and no COGSACCNT", func(t *testing.T) {
		testStatus(t, k, 11, api.StatusError, msgIncomeRequired)
	})
	t.Run("c inventory with its three accounts", func(t *testing.T) {
		// The cutover's opening stock rule: QNTY times COST, no Inventory value file.
		testStatus(t, k, 12, api.StatusReady, "")
		_, pulls := testWriteOf(t, resp, api.KindProducts, 12)
		want := map[string]any{
			"type": "inventory", "income_account": income, "expense_account": cogs, "asset_account": asset,
			"price": float64(1000), "cost": float64(425), "opening_quantity": float64(4),
		}
		for key, value := range want {
			if pulls[key] != value {
				t.Errorf("Cabinet Pulls: %s = %v, want %v", key, pulls[key], value)
			}
		}
	})
	t.Run("d inventory with an expense cost account", func(t *testing.T) {
		// Rule 4.6.3.
		testStatus(t, k, 13, api.StatusReady, "")
		_, frame := testWriteOf(t, resp, api.KindProducts, 13)
		if _, ok := frame["expense_account"]; ok || frame["cost"] != float64(1200) || frame["income_account"] != income || frame["asset_account"] != asset {
			t.Errorf("Door Frame body: %v; want no expense account, cost 1200", frame)
		}
		detail := testRow(t, k, 13).Detail
		if !strings.Contains(detail, fmt.Sprintf(detailCostAccountF, "Job Costs:Materials - Job")) || strings.Contains(detail, detailCostDropped) {
			t.Errorf("Door Frame detail %q", detail)
		}
	})
	t.Run("e COGSACCNT and a COGS ACCNT", func(t *testing.T) {
		testStatus(t, k, 14, api.StatusError, fmt.Sprintf(msgNotIncomeF, "Cost of Goods Sold"))
	})
	t.Run("f other charge", func(t *testing.T) {
		testStatus(t, k, 15, api.StatusReady, "")
		if _, b := testWriteOf(t, resp, api.KindProducts, 15); b["type"] != "service" {
			t.Errorf("Freight: %v", b)
		}
		if got := testRow(t, k, 15).Detail; !strings.Contains(got, detailOtherCharge) {
			t.Errorf("Freight detail %q", got)
		}
	})
	t.Run("ghi bundle, sales tax, unknown type", func(t *testing.T) {
		testStatus(t, k, 16, api.StatusSkipped, reasonBundle)
		testStatus(t, k, 17, api.StatusSkipped, "Books has no sales tax items.")
		testStatus(t, k, 18, api.StatusError, "QuickBooks type ZZZ is not known.")
	})
	t.Run("j category rule", func(t *testing.T) {
		names := map[int]string{19: "Parent:Sub", 20: "Other:Sub", 21: "Hinge"}
		for line, name := range names {
			if _, b := testWriteOf(t, resp, api.KindProducts, line); b["name"] != name {
				t.Errorf("line %d: name %v, want %s", line, b["name"], name)
			}
		}
	})
	t.Run("assembly and part", func(t *testing.T) {
		testStatus(t, k, 22, api.StatusReady, "")
		if _, b := testWriteOf(t, resp, api.KindProducts, 22); b["type"] != "inventory" || b["expense_account"] != cogs {
			t.Errorf("Desk Kit: %v", b)
		}
		if got := testRow(t, k, 22).Detail; !strings.Contains(got, detailAssembly) {
			t.Errorf("Desk Kit detail %q", got)
		}
		if _, b := testWriteOf(t, resp, api.KindProducts, 23); b["type"] != "non_inventory" {
			t.Errorf("Paint: %v", b)
		}
	})
	t.Run("row numbers", func(t *testing.T) {
		for i, row := range k.Rows {
			if row.Row != i+10 {
				t.Errorf("plan row %d is row %d, want the IIF line %d", i, row.Row, i+10)
			}
		}
	})
	t.Run("k books accounts", func(t *testing.T) {
		// A lists file with no ACCNT list: the item account cells find the
		// accounts of Books, with their Books types.
		snapshot := api.Snapshot{Accounts: []api.SnapshotAccount{
			{ID: "booksservices01", FullName: "Services", Type: "income", DetailType: "service_fee_income"},
			{ID: "booksrepairs001", FullName: "Repairs", Type: "expense", DetailType: "repair_maintenance"},
		}}
		text := "!INVITEM\tNAME\tINVITEMTYPE\tACCNT\tCOGSACCNT\nINVITEM\tConsulting\tSERV\tServices\t\nINVITEM\tFix\tSERV\tRepairs\t\n"
		resp := testPlan(t, snapshot, testListsFile("items-only.iif", []byte(text)))
		k := testKind(t, resp, api.KindProducts)
		testStatus(t, k, 2, api.StatusReady, "")
		if _, b := testWriteOf(t, resp, api.KindProducts, 2); b["income_account"] != "booksservices01" {
			t.Errorf("Consulting: %v", b)
		}
		testStatus(t, k, 3, api.StatusError, msgIncomeRequired)
	})
	t.Run("l AR or AP cost account", func(t *testing.T) {
		// The cutover's refusal comes before rule 4.6.3.
		snapshot := api.Snapshot{Accounts: []api.SnapshotAccount{
			{ID: "booksservices01", FullName: "Services", Type: "income", DetailType: "service_fee_income"},
			{ID: "bookspayables01", FullName: "Payables", Type: "accounts_payable", DetailType: "accounts_payable"},
			{ID: "booksreceivabl01", FullName: "Receivables", Type: "accounts_receivable", DetailType: "accounts_receivable"},
		}}
		text := "!INVITEM\tNAME\tINVITEMTYPE\tACCNT\tCOGSACCNT\nINVITEM\tWidget\tINVENTORY\tServices\tPayables\nINVITEM\tGadget\tINVENTORY\tServices\tReceivables\n"
		resp := testPlan(t, snapshot, testListsFile("items-ap.iif", []byte(text)))
		k := testKind(t, resp, api.KindProducts)
		testStatus(t, k, 2, api.StatusError, fmt.Sprintf(msgLedgerExpenseF, "Payables"))
		testStatus(t, k, 3, api.StatusError, fmt.Sprintf(msgLedgerExpenseF, "Receivables"))
	})
}

func TestPlanLists_RealItems(t *testing.T) {
	name := "desktop-lists.iif"
	resp := testPlan(t, api.Snapshot{}, testListsFile(name, fileBytes(t, testDesktopDir, name)))
	k := testKind(t, resp, api.KindProducts)
	missing, wrongType := 0, 0
	for _, row := range k.Rows {
		switch {
		case row.Status == api.StatusError && row.Reason == msgIncomeRequired:
			missing++
		case row.Status == api.StatusError && strings.HasSuffix(row.Reason, " is not an income account."):
			wrongType++
			t.Logf("line %d (%s): %s", row.Row, row.Name, row.Reason)
		case row.Status == api.StatusError:
			t.Errorf("line %d (%s): %s", row.Row, row.Name, row.Reason)
		case row.Status == api.StatusSkipped && row.Reason == reasonBundle:
			t.Errorf("line %d (%s) is Skipped as a bundle", row.Row, row.Name)
		}
	}
	if len(k.Rows) != 161 || k.Errors != 19 || missing != 16 || wrongType != 3 {
		t.Errorf("products: %d rows, %d Ready, %d Skipped, %d Errors (%d no income account, %d wrong type); want 161 rows, 19 Errors (16, 3)",
			len(k.Rows), k.Ready, k.Skipped, k.Errors, missing, wrongType)
	}
}

func TestPlanLists_RealAccounts(t *testing.T) {
	name := "desktop-lists.iif"
	resp := testPlan(t, api.Snapshot{}, testListsFile(name, fileBytes(t, testDesktopDir, name)))
	k := testKind(t, resp, api.KindAccounts)
	if len(k.Rows) != 237 || k.Ready != 235 || k.Skipped != 2 || k.Errors != 0 {
		t.Errorf("accounts: %d rows, %d Ready, %d Skipped, %d Errors; want 237, 235, 2, 0", len(k.Rows), k.Ready, k.Skipped, k.Errors)
	}
	for _, row := range k.Rows {
		if row.Status == api.StatusError {
			t.Errorf("line %d (%s): %s", row.Row, row.Name, row.Reason)
		}
	}
	testStatus(t, k, 239, api.StatusSkipped, reasonNonPosting)
	testStatus(t, k, 240, api.StatusSkipped, reasonNonPosting)
}
