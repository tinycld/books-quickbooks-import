package qbo

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The two-date history of the real Desktop set (spec 3.5, 13): the lists, the
// Trial Balance, the Inventory Valuation Summary and Detail, the Open Purchase
// Orders, the two aging reports and the Journal in two files.

// testDesktopHistoryStart is the history start of the real Desktop set: before
// the first fiscal year of an empty snapshot (case c of the opening entry).
const testDesktopHistoryStart = "2025-01-01"

// The two Journal files of the real set.
const (
	testJournal2025 = "desktop-journal-2025.csv"
	testJournal2026 = "desktop-journal-2026.csv"
)

// testDesktopHistorySet is testDesktopSet plus the two Journal files (the 2026
// file first, so that the plan sorts them), the Inventory Valuation Detail and
// the two aging reports.
func testDesktopHistorySet(t *testing.T) []File {
	t.Helper()
	report := func(kind, name string) File {
		return testFile(t, kind, name, fileBytes(t, testDesktopDir, name), nil)
	}
	files := testDesktopSet(t)
	return append(files,
		report(api.KindHistory, testJournal2026),
		report(api.KindHistory, testJournal2025),
		report(api.KindInventoryHistory, "desktop-inventory-valuation-detail.csv"),
		report(api.KindOpenInvoices, "desktop-ar-aging-detail.csv"),
		report(api.KindUnpaidBills, "desktop-ap-aging-detail.csv"),
	)
}

// testDesktopJournalFile reads and parses one real Journal file.
func testDesktopJournalFile(t *testing.T, name string) (journalFile, Table) {
	t.Helper()
	f := testFile(t, api.KindHistory, name, fileBytes(t, testDesktopDir, name), nil)
	s, err := readSheet(f)
	if err != nil {
		t.Fatalf("readSheet(%s): %v", name, err)
	}
	return newJournalFile(s), s.table
}

func TestInspect_DesktopJournals(t *testing.T) {
	for _, name := range []string{testJournal2025, testJournal2026} {
		got := Inspect(name, fileBytes(t, testDesktopDir, name), "")
		if got.Kind != api.KindHistory || got.Source != api.SourceDesktop || got.Refused || got.Problem != "" {
			t.Errorf("%s: kind %q, source %q, refused %v, problem %q; want a Desktop history file", name, got.Kind, got.Source, got.Refused, got.Problem)
		}
		if got.RowCount > 20000 {
			t.Errorf("%s: row_count %d is over 20,000", name, got.RowCount)
		}
	}
}

func TestDesktopHistory_RealJournals(t *testing.T) {
	y2025, table2025 := testDesktopJournalFile(t, testJournal2025)
	y2026, table2026 := testDesktopJournalFile(t, testJournal2026)
	t.Logf("2025: %s to %s, %d rows, %d transactions", y2025.first, y2025.last, len(table2025.Rows), len(y2025.blocks))
	t.Logf("2026: %s to %s, %d rows, %d transactions", y2026.first, y2026.last, len(table2026.Rows), len(y2026.blocks))

	if y2025.first != "2025-01-01" || y2025.last != "2025-12-31" {
		t.Errorf("2025 file: %s to %s, want 2025-01-01 to 2025-12-31", y2025.first, y2025.last)
	}
	if y2026.first != "2026-01-02" || y2026.last != "2026-11-30" {
		t.Errorf("2026 file: %s to %s, want 2026-01-02 to 2026-11-30", y2026.first, y2026.last)
	}
	joined, err := joinJournals([]journalFile{y2026, y2025})
	if err != nil {
		t.Fatalf("joinJournals: %v", err)
	}
	if got := testJournalNames(joined); len(got) != 2 || got[0] != testJournal2025 || got[1] != testJournal2026 {
		t.Errorf("joinJournals = %q, want the 2025 file first", got)
	}

	resp := testPlanHistoryFrom(t, testDesktopHistoryStart, testDesktopDate, api.Snapshot{}, testDesktopHistorySet(t)...)
	want := []api.JournalFile{
		{File: testJournal2025, First: "2025-01-01", Last: "2025-12-31", Rows: len(table2025.Rows)},
		{File: testJournal2026, First: "2026-01-02", Last: "2026-11-30", Rows: len(table2026.Rows)},
	}
	if len(resp.JournalFiles) != 2 || resp.JournalFiles[0] != want[0] || resp.JournalFiles[1] != want[1] {
		t.Errorf("JournalFiles = %+v, want %+v", resp.JournalFiles, want)
	}
	if want[0].Rows != 4302 || want[1].Rows != 3828 {
		t.Errorf("rows = %d and %d, want 4302 and 3828", want[0].Rows, want[1].Rows)
	}
	// Spec 3.5.6: a gap is a warning of the plan, never a refusal. The e2e
	// confirms the warnings that the real set gives.
	for _, gap := range resp.JournalGaps {
		t.Logf("journal gap: from %s to %s: %s", gap.From, gap.To, gap.Text)
		if gap.From > gap.To {
			t.Errorf("gap from %s is after its end %s", gap.From, gap.To)
		}
		if gap.Text != fmt.Sprintf(msgJournalGapF, gap.From, gap.To) {
			t.Errorf("gap text %q is not the text of spec 3.5.6", gap.Text)
		}
	}
	t.Logf("%d journal gaps", len(resp.JournalGaps))
}

// testFormatMatch is true when s is the text of the format with any value in
// place of each %s and %d.
func testFormatMatch(format, s string) bool {
	pattern := regexp.QuoteMeta(format)
	pattern = strings.NewReplacer("%s", "(?s:.*)", "%d", `-?[0-9]+`).Replace(pattern)
	return regexp.MustCompile("^" + pattern + "$").MatchString(s)
}

// testDesktopHistoryClasses are the Error classes that the real Desktop
// history may have, by kind (Task 23, the allowed classes, and Task 23b2).
// msgOrderRowErrorF is the other rows of the order of a row whose product is
// one of the 19 products with an Error (class 2).
func testDesktopHistoryClasses() map[string][]string {
	stockHistory := []string{msgEntryStockF, msgEntryStockKeyF, msgSettleTargetF}
	return map[string][]string{
		api.KindCustomers:        {msgSameNameF},
		api.KindProducts:         {msgIncomeRequired, msgNotIncomeF, msgStockUnknownF, msgInvRowErrorF},
		api.KindInventory:        {msgNoInventoryItemF},
		api.KindPurchaseOrders:   {msgNoProductF, msgNoVendor, msgOrderRowErrorF},
		api.KindInventoryHistory: {msgNoInventoryItemF, msgStockBelowZeroF, msgStockEarlierF, msgStockKeyRowF, msgStockOpeningF, msgStockUnknownF, msgInvRowErrorF},
		api.KindHistory:          stockHistory,
		api.KindOpenInvoices:     {msgStockBlockF, msgOpenKeyManyF},
		api.KindUnpaidBills:      {msgStockBlockF, msgOpenKeyManyF},
	}
}

// testDesktopHistoryAllowed is true when the reason is of an allowed class of
// the kind. The transaction of an aging row with msgStockBlockF must have an
// Error of an allowed class of the history.
func testDesktopHistoryAllowed(kind, reason string, productErrors map[string]bool) bool {
	classes := testDesktopHistoryClasses()
	for _, format := range classes[kind] {
		if !testFormatMatch(format, reason) {
			continue
		}
		// A product that is not found is allowed only when it is one of the
		// products with an Error (class 2), not for any name.
		if format == msgNoInventoryItemF || format == msgNoProductF {
			prefix, suffix, _ := strings.Cut(format, "%s")
			// The name may carry its description in parentheses.
			name := strings.TrimSuffix(strings.TrimPrefix(reason, prefix), suffix)
			name, _, _ = strings.Cut(name, " (")
			if !productErrors[name] {
				continue
			}
		}
		if format != msgStockBlockF || kind == api.KindInventoryHistory {
			return true
		}
		_, inner, _ := strings.Cut(reason, " has an error in the Journal: ")
		for _, f := range classes[api.KindHistory] {
			if testFormatMatch(f, inner) {
				return true
			}
		}
	}
	return false
}

// The three items that the Detail does not show (measured 2026-12-04 from
// tests/fixtures/qbd): their Journal lines are the three sums that
// msgStockSumsF gave before Task 23a3.
func testDesktopInactiveNotes() []string {
	return []string{
		fmt.Sprintf(noteInactiveItemF, "Gloves - Acrylic M", "52.00"),
		fmt.Sprintf(noteInactiveItemF, "Acrylic 7 MIL gloves", "70.36"),
		fmt.Sprintf(noteInactiveItemF, "2 Mil Poly", "54.00"),
	}
}

// The A/P Aging Detail row of the Item Receipt of 12/22/2025 with the open
// balance 271.20. Its key has two Journal transactions with no Num: Trans #
// 15385 (A/P 0.00) and 15389 (A/P 271.20).
const testDesktopReceiptRow = 30

func testDesktopHistoryPlan(t *testing.T, snapshot api.Snapshot, files []File) api.PlanResponse {
	t.Helper()
	return testPlanHistoryFrom(t, testDesktopHistoryStart, testDesktopDate, snapshot, files...)
}

func TestDesktopHistory_RealGolden(t *testing.T) {
	resp := testDesktopHistoryPlan(t, api.Snapshot{}, testDesktopHistorySet(t))
	refused := []string{"The A/R Aging Detail report adds", "The A/P Aging Detail report adds", "The opening balances in Books do not agree", "No account named", "More than one account"}
	productErrors := map[string]bool{}
	for _, row := range testKind(t, resp, api.KindProducts).Rows {
		if row.Status == api.StatusError {
			productErrors[row.Name] = true
		}
	}
	for _, k := range resp.Kinds {
		if k.Ready+k.Skipped+k.Errors != len(k.Rows) {
			t.Errorf("%s: %d Ready, %d Skipped, %d Errors; want %d rows in all", k.Kind, k.Ready, k.Skipped, k.Errors, len(k.Rows))
		}
		for _, row := range k.Rows {
			if k.Kind == api.KindHistory {
				switch {
				case row.Row == 0 && row.File != "":
					t.Errorf("history party entry %q: File %q, want none", row.Name, row.File)
				case row.Row != 0 && row.File != testJournal2025 && row.File != testJournal2026:
					t.Errorf("history row %d (%s): File %q, want a Journal file", row.Row, row.Name, row.File)
				}
			}
			if k.Kind == api.KindBalances {
				// The real set writes the opening balance entry (Task 23b2).
				if row.Status == api.StatusError {
					t.Errorf("balances row %d (%s) is an Error: %s", row.Row, row.Name, row.Reason)
				}
				for _, start := range refused {
					if strings.HasPrefix(row.Reason, start) {
						t.Errorf("balances row %d (%s): %s", row.Row, row.Name, row.Reason)
					}
				}
			}
			if row.Status == api.StatusError && !testDesktopHistoryAllowed(k.Kind, row.Reason, productErrors) {
				t.Errorf("%s row %d (%s): %q is no allowed Error class", k.Kind, row.Row, row.Name, row.Reason)
			}
			if testFormatMatch(msgStockSumsF, row.Reason) {
				t.Errorf("%s row %d (%s): %s", k.Kind, row.Row, row.Name, row.Reason)
			}
		}
	}
	for _, note := range testDesktopInactiveNotes() {
		if n := testHasNote(resp, note); n != 1 {
			t.Errorf("note %q is there %d times, want once", note, n)
		}
	}
	// The Item Receipt takes Trans # 15389, the only transaction of its key
	// whose A/P amount is the open balance: its Error is the one of that
	// transaction's stock, not one of the match.
	receipt := testRow(t, testKind(t, resp, api.KindUnpaidBills), testDesktopReceiptRow)
	if !testFormatMatch(msgStockBlockF, receipt.Reason) || !strings.HasPrefix(receipt.Reason, "The transaction Item Receipt · ") {
		t.Errorf("A/P Aging Detail row %d: %q, want the stock Error of its transaction", testDesktopReceiptRow, receipt.Reason)
	}
	// Row 757 of the Inventory history file is the stock row of Trans # 15389.
	if !strings.HasSuffix(receipt.Reason, "Row 757 of the Inventory history file has an error.") {
		t.Errorf("A/P Aging Detail row %d: %q, want the error of Row 757 (Trans # 15389)", testDesktopReceiptRow, receipt.Reason)
	}
	for _, format := range []string{msgOpenOverF, msgOpenKeyManyF, msgOpenKeyNoneF} {
		if testFormatMatch(format, receipt.Reason) {
			t.Errorf("A/P Aging Detail row %d: %q, want the transaction of A/P 271.20", testDesktopReceiptRow, receipt.Reason)
		}
	}
	// Case c (spec 12.20): an opening balance entry dated the day before the
	// history start, and no income and expenses entry.
	opening := testDHEntries(t, resp, api.KindBalances)
	if len(opening) != 1 || opening[0].entry["date"] != "2024-12-31" || opening[0].entry["memo"] != memoOpening {
		t.Errorf("opening balance entries %+v, want one dated 2024-12-31", opening)
	}
	for _, g := range resp.Writes {
		if g.Kind == api.KindIncomeExpenses {
			t.Fatalf("an %s group: the real set is case c", g.Kind)
		}
	}
	testGolden(t, "desktop-history.plan.json", resp)
}

// testDesktopHistorySecondSnapshot is the Books that the first plan makes, with
// its opening balance entry when it has one.
func testDesktopHistorySecondSnapshot(t *testing.T, first api.PlanResponse) api.Snapshot {
	t.Helper()
	snap := testFullHistorySnapshot(t, first)
	testInactiveFrom(t, first, &snap)
	if len(testDHEntries(t, first, api.KindBalances)) == 1 {
		snap.OpeningBalanceID, snap.OpeningBalanceStatus, snap.OpeningBalanceMemo, snap.OpeningBalanceDate = "snapopening0001", "posted", memoOpening, "2024-12-31"
	}
	snap.FiscalYearStartMonth = 1
	return snap
}

func TestDesktopHistory_RealSecondRun(t *testing.T) {
	files := testDesktopHistorySet(t)
	first := testDesktopHistoryPlan(t, api.Snapshot{}, files)
	if first.ReadyTotal == 0 {
		t.Fatal("the first plan has nothing Ready")
	}
	resp := testDesktopHistoryPlan(t, testDesktopHistorySecondSnapshot(t, first), files)
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if row.Status == api.StatusReady {
				t.Errorf("%s row %d (%s): Ready, want none", k.Kind, row.Row, row.Name)
			}
		}
		if want := testKind(t, first, k.Kind).Errors; k.Errors != want {
			t.Errorf("%s: %d Error rows, the first plan has %d: %v", k.Kind, k.Errors, want, testCounts(k))
		}
	}
	if resp.ReadyTotal != 0 {
		t.Errorf("ReadyTotal = %d, want 0", resp.ReadyTotal)
	}
	if len(resp.Writes) != 0 {
		t.Errorf("%d write groups, want none: first group %+v", len(resp.Writes), resp.Writes[0])
	}
}

// The widest second run: a first plan without the Inventory Valuation Detail,
// then the Detail on the Books it makes (as TestOpeningStock_BooksOpeningDiffers).
func TestDesktopHistory_RealSecondRunWithTheDetail(t *testing.T) {
	files := testDesktopHistorySet(t)
	var without []File
	for _, f := range files {
		if f.Kind != api.KindInventoryHistory {
			without = append(without, f)
		}
	}
	first := testDesktopHistoryPlan(t, api.Snapshot{}, without)
	snap := testDesktopHistorySecondSnapshot(t, first)

	// The derived opening stock of each product: the one that a plan with the
	// Detail gives on an empty book.
	derived := map[string][2]int64{}
	for _, b := range testCreatesOf(t, testDesktopHistoryPlan(t, api.Snapshot{}, files), "books_products") {
		quantity, _ := b["opening_quantity"].(float64)
		derived[testText(b["name"])] = [2]int64{int64(quantity * 100), testCents(t, b, "opening_value")}
	}
	differs := map[string]string{}
	for _, p := range snap.Products {
		want, ok := derived[p.Name]
		if ok && p.Type == "inventory" && want != [2]int64{int64(p.OpeningQuantity * 100), p.OpeningValue} {
			differs[p.ID] = p.Name
		}
	}
	if len(differs) == 0 {
		t.Fatal("no product's opening stock in Books differs from the derived one")
	}
	t.Logf("%d products whose opening stock in Books differs from the derived one", len(differs))

	rowItems := map[int]string{}
	testProbe(t, func(r *run) {
		if r.stock == nil {
			return
		}
		for _, st := range r.stock.rows {
			rowItems[st.row.Number] = st.product
		}
	})
	resp := testDesktopHistoryPlan(t, snap, files)
	if n := len(testCreatesOf(t, resp, "books_products")); n != 0 {
		t.Errorf("%d products written a second time, want none", n)
	}
	for _, a := range testAdjustments(t, resp) {
		for _, l := range a.lines {
			if name, ok := differs[testText(l["product"])]; ok {
				t.Errorf("an adjustment of %s, whose opening stock in Books differs", name)
			}
		}
	}
	checked := 0
	for _, row := range testKind(t, resp, api.KindInventoryHistory).Rows {
		// A row before the start, or one with no quantity and no cost, is no
		// stock change of the period.
		if _, ok := differs[rowItems[row.Row]]; !ok || row.Reason == reasonBeforeStart || row.Reason == reasonNoChange {
			continue
		}
		checked++
		if row.Status != api.StatusError || !testFormatMatch(msgStockOpeningF, row.Reason) {
			t.Errorf("inventory history row %d (%s): %s %q, want the Error of msgStockOpeningF", row.Row, row.Name, row.Status, row.Reason)
		}
	}
	t.Logf("%d period rows of those products", checked)
}

// testJournalCut is the two parts of case-dh-journal.csv, cut before its line
// cut (1-based), each with the header and without the TOTAL row.
func testJournalCut(t *testing.T, cut int) (string, string) {
	t.Helper()
	lines := strings.SplitAfter(string(fileBytes(t, testDesktopCasesDir, testDHJournal)), "\n")
	var body []string
	for _, l := range lines[1:] {
		if l != "" && !strings.HasPrefix(l, `"TOTAL"`) {
			body = append(body, l)
		}
	}
	head := lines[0]
	return head + strings.Join(body[:cut-2], ""), head + strings.Join(body[cut-2:], "")
}

// The case set of Task 22 with its Journal in two files, cut between the Bill
// Pmt of 05/20/2026 and the General Journal of 06/01/2026 (line 35).
func TestDesktopHistory_JournalInTwoFiles(t *testing.T) {
	const (
		cut      = 35
		fileA    = "case-dh-journal-1.csv"
		fileB    = "case-dh-journal-2.csv"
		snapshot = 1
	)
	one := testPlanDH(t, api.Snapshot{FiscalYearStartMonth: snapshot}, testDesktopHistoryCase(t)...)
	textA, textB := testJournalCut(t, cut)
	var files []File
	for _, f := range testDesktopHistoryCase(t) {
		if f.Kind != api.KindHistory {
			files = append(files, f)
			continue
		}
		// The later file first: the plan sorts them by date.
		for _, part := range []struct{ name, text string }{{fileB, textB}, {fileA, textA}} {
			p := testFile(t, api.KindHistory, part.name, []byte(part.text), nil)
			p.DateFormat = api.FormatMDY
			files = append(files, p)
		}
	}
	two := testPlanDH(t, api.Snapshot{FiscalYearStartMonth: snapshot}, files...)

	// fileRow is the file and the row of a row of the one Journal.
	fileRow := func(row int) (string, int) {
		if row < cut {
			return fileA, row
		}
		return fileB, row - cut + 2
	}
	for _, k := range one.Kinds {
		got := testKind(t, two, k.Kind)
		if len(got.Rows) != len(k.Rows) {
			t.Errorf("%s: %d rows, the one-file plan has %d", k.Kind, len(got.Rows), len(k.Rows))
			continue
		}
		for i, want := range k.Rows {
			row := got.Rows[i]
			if k.Kind == api.KindHistory {
				if want.Row == 0 {
					if row.File != "" {
						t.Errorf("history party entry %q: File %q, want none", row.Name, row.File)
					}
				} else {
					file, number := fileRow(want.Row)
					if row.File != file || row.Row != number {
						t.Errorf("history row %d (%s): %s row %d, want %s row %d", want.Row, want.Name, row.File, row.Row, file, number)
					}
					want.Row, want.File = row.Row, row.File
				}
			}
			if row != want {
				t.Errorf("%s row %d: %+v, the one-file plan has %+v", k.Kind, want.Row, row, want)
			}
		}
	}
	if len(two.Writes) != len(one.Writes) {
		t.Fatalf("%d write groups, the one-file plan has %d", len(two.Writes), len(one.Writes))
	}
	for i, g := range one.Writes {
		got := two.Writes[i]
		if got.Kind != g.Kind || len(got.Writes) != len(g.Writes) || !slices.Equal(got.Done, g.Done) {
			t.Errorf("write group %d: %s with %d writes, the one-file plan has %s with %d", i, got.Kind, len(got.Writes), g.Kind, len(g.Writes))
			continue
		}
		for j, w := range g.Writes {
			if w.Kind == api.KindHistory && w.Row > 0 {
				_, w.Row = fileRow(w.Row)
			}
			if got.Writes[j] != w {
				t.Errorf("write group %d, write %d: %+v, the one-file plan has %+v", i, j, got.Writes[j], w)
			}
		}
	}
	if !slices.Equal(two.Notes, one.Notes) || two.ReadyTotal != one.ReadyTotal || !slices.Equal(two.JournalGaps, one.JournalGaps) {
		t.Errorf("notes, Ready total or gaps differ:\n%q %d %v\n%q %d %v", two.Notes, two.ReadyTotal, two.JournalGaps, one.Notes, one.ReadyTotal, one.JournalGaps)
	}

	if len(one.JournalFiles) != 1 {
		t.Fatalf("one-file JournalFiles = %+v, want one entry", one.JournalFiles)
	}
	all := one.JournalFiles[0].Rows
	if len(two.JournalFiles) != 2 {
		t.Fatalf("JournalFiles = %+v, want two", two.JournalFiles)
	}
	a, b := two.JournalFiles[0], two.JournalFiles[1]
	if a.File != fileA || a.First != "2025-12-15" || a.Last != "2026-05-20" ||
		b.File != fileB || b.First != "2026-06-01" || b.Last != "2026-11-25" || a.Rows == 0 || a.Rows+b.Rows != all {
		t.Errorf("JournalFiles = %+v, want %s 2025-12-15 to 2026-05-20, then %s 2026-06-01 to 2026-11-25, %d rows in all", two.JournalFiles, fileA, fileB, all)
	}
}
