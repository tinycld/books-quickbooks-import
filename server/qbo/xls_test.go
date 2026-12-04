package qbo

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/xls"
	"github.com/nathanstitt/omnidoc/pkg/xlsx"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The .xls (BIFF8) files that QuickBooks Online gives for the Customers and
// Vendors lists, read through omnidoc pkg/xls into the same workbook path as
// an .xlsx file.

const (
	wantEncrypted  = "The Excel file has a password. Remove the password in Excel, then add the file again."
	wantOldVersion = "The Excel file is from Excel 4.0 or older. Save it as .xlsx, then add the file again."
)

var testXLSFiles = []string{"testdrive-customers.xls", "testdrive-vendors.xls"}

// testCFBMagic is the Compound File signature that starts every .xls file.
var testCFBMagic = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

func TestInspectXLS_Customers(t *testing.T) {
	name := "testdrive-customers.xls"
	got := inspectReal(t, name)
	requireKind(t, name, got, "customers")
	requireHeadings(t, name, got.Headings, testCustomerHeadings)
	requireColumns(t, name, got.Mapping, map[string]int{
		"name": 0, "company": 1, "street": 2, "city": 3, "state": 4, "country": 5,
		"zip": 6, "phone": 7, "email": 8, "terms": -1,
	})
	if got.RowCount <= 0 {
		t.Errorf("%s: RowCount = %d, want above 0", name, got.RowCount)
	}
}

func TestInspectXLS_Vendors(t *testing.T) {
	name := "testdrive-vendors.xls"
	got := inspectReal(t, name)
	requireKind(t, name, got, "vendors")
	requireHeadings(t, name, got.Headings, testVendorHeadings)
	requireColumns(t, name, got.Mapping, map[string]int{
		"name": 0, "is_1099": 9, "tax_id": -1, "account_number": -1, "terms": -1,
	})
	if got.RowCount <= 0 {
		t.Errorf("%s: RowCount = %d, want above 0", name, got.RowCount)
	}
}

func TestInspectXLS_Golden(t *testing.T) {
	for _, name := range testXLSFiles {
		t.Run(name, func(t *testing.T) {
			testGolden(t, name+".inspect.json", Inspect(name, fileBytes(t, testRealDir, name), ""))
		})
	}
}

func testPartyFiles(t *testing.T) []File {
	t.Helper()
	return []File{
		testRealFile(t, "customers", "testdrive-customers.xls"),
		testRealFile(t, "vendors", "testdrive-vendors.xls"),
	}
}

func TestPlanXLSParties_Golden(t *testing.T) {
	testGolden(t, "parties.plan.json", testRealPlan(t, api.Snapshot{}, testPartyFiles(t)...))
}

// A customer row "Parent:Child" (the file has sub-customers) is written
// under the record of the row whose name is the part before the colon.
func TestPlanXLSParties_SubCustomers(t *testing.T) {
	files := testPartyFiles(t)
	resp := testRealPlan(t, api.Snapshot{}, files...)
	table := readRealTable(t, "testdrive-customers.xls", "customers")
	nameColumn := files[0].Mapping["name"]
	rowOfName := map[string]int{}
	for _, row := range table.Rows {
		rowOfName[row.Cells[nameColumn]] = row.Number
	}
	children := 0
	for _, row := range table.Rows {
		name := row.Cells[nameColumn]
		top, _, isChild := strings.Cut(name, ":")
		if !isChild {
			continue
		}
		children++
		parentRow, ok := rowOfName[top]
		if !ok {
			t.Fatalf("row %d (%s): the file has no row named %q", row.Number, name, top)
		}
		parent, _ := testWriteOf(t, resp, "customers", parentRow)
		if _, b := testWriteOf(t, resp, "customers", row.Number); b["parent"] != parent.ID {
			t.Errorf("row %d (%s): parent %v, want %s (the write of row %d, %s)", row.Number, name, b["parent"], parent.ID, parentRow, top)
		}
	}
	if children == 0 {
		t.Fatal("testdrive-customers.xls has no row with a colon in its name; the file has sub-customers")
	}
}

func TestPlanXLSParties_Writes(t *testing.T) {
	resp := testRealPlan(t, api.Snapshot{}, testPartyFiles(t)...)
	if resp.ReadyTotal == 0 {
		t.Fatal("the plan has nothing Ready")
	}
	for _, kind := range []string{"customers", "vendors"} {
		if len(testWrites(resp, kind)) == 0 {
			t.Errorf("the plan writes no %s", kind)
		}
	}
	for _, g := range resp.Writes {
		for _, w := range g.Writes {
			if w.Collection != "books_customers" && w.Collection != "books_vendors" {
				t.Errorf("write %s (%s row %d): collection %q, want books_customers or books_vendors", w.ID, w.Kind, w.Row, w.Collection)
			}
			for _, key := range testKeys(testBody(t, w)) {
				if strings.Contains(key, "balance") {
					t.Errorf("write %s (%s row %d) has the key %q", w.ID, w.Kind, w.Row, key)
				}
			}
		}
	}
	if n := testHasNote(resp, testOpenBalanceNote); n != 1 {
		t.Errorf("the open balance note is there %d times, want 1; notes %q", n, resp.Notes)
	}
}

// testPartiesSnapshotFrom is the snapshot of a Books that holds the customers
// and vendors of the writes of a plan.
func testPartiesSnapshotFrom(t *testing.T, resp api.PlanResponse) api.Snapshot {
	t.Helper()
	var snap api.Snapshot
	for _, w := range testWrites(resp, "customers") {
		b := testBody(t, w)
		name, _ := b["display_name"].(string)
		parent, _ := b["parent"].(string)
		snap.Customers = append(snap.Customers, api.SnapshotCustomer{ID: w.ID, DisplayName: name, Parent: parent})
	}
	for _, w := range testWrites(resp, "vendors") {
		name, _ := testBody(t, w)["display_name"].(string)
		snap.Vendors = append(snap.Vendors, api.SnapshotVendor{ID: w.ID, DisplayName: name})
	}
	return snap
}

func TestPlanXLSParties_SecondRunImportsNothing(t *testing.T) {
	first := testRealPlan(t, api.Snapshot{}, testPartyFiles(t)...)
	snap := testPartiesSnapshotFrom(t, first)
	if len(snap.Customers) == 0 || len(snap.Vendors) == 0 {
		t.Fatalf("the first plan writes %d customers and %d vendors, want both", len(snap.Customers), len(snap.Vendors))
	}
	second := testRealPlan(t, snap, testPartyFiles(t)...)
	if second.ReadyTotal != 0 {
		t.Errorf("ReadyTotal = %d, want 0", second.ReadyTotal)
	}
}

// The vendor names of the .xls list are the names of the order report, so
// the open order is planned against the vendor of the same run.
func TestPlanXLS_OrderVendorFromTheVendorsFile(t *testing.T) {
	po := testRealFile(t, "purchase-orders", "testdrive-open-po.xlsx")
	table := readRealTable(t, "testdrive-open-po.xlsx", "purchase-orders")
	if len(table.Rows) != 1 {
		t.Fatalf("testdrive-open-po.xlsx has %d data rows, want 1", len(table.Rows))
	}
	row := table.Rows[0]
	vendorName := row.Cells[po.Mapping["vendor"]]
	files := append([]File{
		testRealFile(t, "accounts", "testdrive-accounts.csv"),
		testRealFile(t, "products", "testdrive-products.csv"),
	}, append(testPartyFiles(t), po)...)
	resp := testRealPlan(t, api.Snapshot{}, files...)
	testStatus(t, testKind(t, resp, "purchase-orders"), row.Number, api.StatusReady, "")
	vendorID := ""
	for _, w := range testWrites(resp, "vendors") {
		if testBody(t, w)["display_name"] == vendorName {
			vendorID = w.ID
		}
	}
	if vendorID == "" {
		t.Fatalf("the plan writes no vendor named %q (the vendor of the order row)", vendorName)
	}
	orders := testOrders(t, resp)
	if len(orders) != 1 {
		t.Fatalf("%d purchase-orders groups, want 1", len(orders))
	}
	if orders[0].order["vendor"] != vendorID {
		t.Errorf("order vendor = %v, want %s (the vendor write named %s)", orders[0].order["vendor"], vendorID, vendorName)
	}
}

// Bytes with the Compound File signature that are no workbook cannot be read.
func TestInspectXLS_RefusesACompoundFileThatIsNotAWorkbook(t *testing.T) {
	data := append(append([]byte{}, testCFBMagic...), make([]byte, 504)...)
	requireProblem(t, "compound file bytes", Inspect("list.xls", data, ""), true, wantUnreadable)
}

// testOpenXLSFails makes the .xls reader answer err for the one test.
func testOpenXLSFails(t *testing.T, err error) *int {
	t.Helper()
	calls := 0
	saved := openXLS
	openXLS = func(context.Context, []byte) (*xlsx.Workbook, error) {
		calls++
		return nil, err
	}
	t.Cleanup(func() { openXLS = saved })
	return &calls
}

func TestInspectXLS_ReaderErrors(t *testing.T) {
	data := fileBytes(t, testRealDir, "testdrive-customers.xls")
	if !bytes.HasPrefix(data, testCFBMagic) {
		t.Fatal("testdrive-customers.xls does not start with the Compound File signature")
	}
	for _, c := range []struct {
		what    string
		err     error
		problem string
	}{
		{"ErrEncrypted", xls.ErrEncrypted, wantEncrypted},
		{"a wrapped ErrEncrypted", fmt.Errorf("%w: FILEPASS record", xls.ErrEncrypted), wantEncrypted},
		{"ErrUnsupportedVersion", xls.ErrUnsupportedVersion, wantOldVersion},
		{"a wrapped ErrUnsupportedVersion", fmt.Errorf("%w: BIFF4", xls.ErrUnsupportedVersion), wantOldVersion},
		{"ErrNotXLS", xls.ErrNotXLS, wantUnreadable},
		{"ErrCorrupt", fmt.Errorf("%w: truncated record", xls.ErrCorrupt), wantUnreadable},
		{"ErrTooLarge", xls.ErrTooLarge, wantUnreadable},
	} {
		t.Run(c.what, func(t *testing.T) {
			calls := testOpenXLSFails(t, c.err)
			requireProblem(t, c.what, Inspect("testdrive-customers.xls", data, ""), true, c.problem)
			if *calls != 1 {
				t.Errorf("openXLS was called %d times, want 1", *calls)
			}
		})
	}
}
