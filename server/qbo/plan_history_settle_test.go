package qbo

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// sl builds a new line of group "ar/c1" that is its own entry; the id says
// what the case expects ("D60", "C100"). Every line has order 1, so the day
// sets the order.
func sl(id string, debit bool, amount int64, day string) settleLine {
	return settleLine{
		key: "ar/c1", entry: id, id: id, day: day, order: 1, position: 1,
		debit: debit, amount: amount, open: amount,
	}
}

func storedLine(l settleLine, open int64) settleLine {
	l.stored = true
	l.open = open
	return l
}

func pairText(lines []settleLine, pairs []settlePair) []string {
	out := []string{}
	for _, p := range pairs {
		out = append(out, fmt.Sprintf("%s->%s %d", lines[p.settler].id, lines[p.target].id, p.amount))
	}
	return out
}

func TestMatchSettles(t *testing.T) {
	const d1, d2, d3 = "2024-01-01", "2024-02-01", "2024-03-01"
	withKey := func(l settleLine, key string) settleLine {
		l.key = key
		return l
	}
	withEntry := func(l settleLine, entry string) settleLine {
		l.entry = entry
		return l
	}
	withOrder := func(l settleLine, order int) settleLine {
		l.order = order
		return l
	}
	cases := []struct {
		name  string
		lines []settleLine
		want  []string
	}{
		{"1 equal pair", []settleLine{sl("D", true, 100, d1), sl("C", false, 100, d2)}, []string{"C->D 100"}},
		{"2 exact wins over older", []settleLine{sl("D60", true, 60, d1), sl("D100", true, 100, d2), sl("C", false, 100, d3)}, []string{"C->D100 100"}},
		{"3 oldest first", []settleLine{sl("D60", true, 60, d1), sl("D70", true, 70, d2), sl("C", false, 100, d3)}, []string{"C->D60 60", "C->D70 40"}},
		{"4 prepayment", []settleLine{sl("C", false, 100, d1), sl("D", true, 100, d2)}, []string{"D->C 100"}},
		{"5 payment above invoice", []settleLine{sl("D", true, 100, d1), sl("C", false, 300, d2)}, []string{"C->D 100"}},
		{"6 invoice paid twice", []settleLine{sl("D", true, 300, d1), sl("C1", false, 100, d2), sl("C2", false, 100, d3)}, []string{"C1->D 100", "C2->D 100"}},
		{"7 rest settles later debit", []settleLine{sl("D100", true, 100, d1), sl("C", false, 300, d2), sl("D200", true, 200, d3)}, []string{"C->D100 100", "D200->C 200"}},
		{"8 two small payments", []settleLine{sl("D", true, 100, d1), sl("C60", false, 60, d2), sl("C40", false, 40, d3)}, []string{"C60->D 60", "C40->D 40"}},
		{"9 other party", []settleLine{sl("D", true, 100, d1), withKey(sl("C", false, 100, d2), "ar/c2")}, []string{}},
		{"10 other kind", []settleLine{withKey(sl("D", true, 100, d1), "ar/x"), withKey(sl("C", false, 100, d2), "ap/x")}, []string{}},
		{"11 same day, later in file settles", []settleLine{withOrder(sl("D", true, 100, d1), 2), withOrder(sl("C", false, 100, d1), 1)}, []string{"D->C 100"}},
		{"12 one entry", []settleLine{withEntry(sl("D", true, 100, d1), "e"), withEntry(sl("C", false, 100, d1), "e")}, []string{}},
		{"13 own entry skipped", []settleLine{withEntry(sl("D", true, 100, d1), "a"), withEntry(sl("Ca", false, 100, d1), "a"), withEntry(sl("Cb", false, 100, d2), "b")}, []string{"Cb->D 100"}},
		{"14 stored partly open", []settleLine{storedLine(sl("D", true, 100, d1), 40), sl("C", false, 100, d2)}, []string{"C->D 40"}},
		{"15 new settles stored", []settleLine{sl("D", true, 100, d1), storedLine(sl("C", false, 100, d2), 100)}, []string{"D->C 100"}},
		{"16 two stored", []settleLine{storedLine(sl("D", true, 100, d1), 100), storedLine(sl("C", false, 100, d2), 100)}, []string{}},
		{"17 stored with nothing open", []settleLine{storedLine(sl("D", true, 100, d1), 0), sl("C", false, 100, d2)}, []string{}},
		{"18a no line", []settleLine{}, []string{}},
		{"18b one line", []settleLine{sl("D", true, 100, d1)}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := pairText(tc.lines, matchSettles(tc.lines))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("pairs = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMatchSettles_KeepsItsInput(t *testing.T) {
	lines := []settleLine{
		sl("C", false, 100, "2024-02-01"),
		sl("D", true, 60, "2024-01-01"),
		storedLine(sl("S", true, 50, "2024-01-15"), 20),
	}
	before := append([]settleLine(nil), lines...)
	matchSettles(lines)
	if !reflect.DeepEqual(lines, before) {
		t.Fatalf("input changed: %v, was %v", lines, before)
	}
}

func TestMatchSettles_NeverOverSettles(t *testing.T) {
	days := []string{"2024-01-01", "2024-01-05", "2024-02-01", "2024-02-10", "2024-03-01"}
	amounts := []int64{50, 100, 120, 75, 300, 40, 100, 220}
	var lines []settleLine
	for i := range 40 {
		l := settleLine{
			key:      fmt.Sprintf("ar/c%d", i%3),
			entry:    fmt.Sprintf("e%d", i/2),
			id:       fmt.Sprintf("l%d", i),
			day:      days[(i*7)%len(days)],
			order:    (i * 5) % 11,
			position: i % 2,
			debit:    (i*3)%5 < 2,
			amount:   amounts[(i*3)%len(amounts)],
		}
		l.open = l.amount
		if i%6 == 0 {
			l.stored = true
			l.open = l.amount / 2
		}
		lines = append(lines, l)
	}
	pairs := matchSettles(lines)
	if len(pairs) == 0 {
		t.Fatal("no pair made; the fixed list must make some")
	}
	used := map[int]int64{}
	for _, p := range pairs {
		s, g := lines[p.settler], lines[p.target]
		if p.amount <= 0 {
			t.Errorf("pair %s->%s has amount %d", s.id, g.id, p.amount)
		}
		if s.debit == g.debit {
			t.Errorf("pair %s->%s has one side", s.id, g.id)
		}
		if s.key != g.key {
			t.Errorf("pair %s->%s crosses keys", s.id, g.id)
		}
		if s.entry == g.entry {
			t.Errorf("pair %s->%s has one entry", s.id, g.id)
		}
		if s.stored && g.stored {
			t.Errorf("pair %s->%s has two stored lines", s.id, g.id)
		}
		if s.stored {
			t.Errorf("settler %s is stored", s.id)
		}
		used[p.settler] += p.amount
		used[p.target] += p.amount
	}
	for i, sum := range used {
		if sum > lines[i].open {
			t.Errorf("line %s settled %d, open %d", lines[i].id, sum, lines[i].open)
		}
	}
}

// testTxn is the rows of one transaction of testJournal. Each line is account,
// debit, credit; the first line carries the date, type, number and name.
func testTxn(id, date, typ, num, name string, lines ...[3]string) [][9]string {
	rows := [][9]string{{id}}
	for i, l := range lines {
		row := [9]string{"", "", "", "", "", "", l[0], l[1], l[2]}
		if i == 0 {
			row[1], row[2], row[3], row[4] = date, typ, num, name
		}
		rows = append(rows, row)
	}
	return append(rows, [9]string{"Total for " + id})
}

// testInvoiceTxn is an invoice of amount for name: A/R to Sales.
func testInvoiceTxn(id, date, num, name, amount string) [][9]string {
	return testTxn(id, date, "Invoice", num, name,
		[3]string{"QBO case Receivable", amount, ""}, [3]string{"QBO case Sales", "", amount})
}

// testPaymentTxn is a payment of amount from name: Checking to A/R.
func testPaymentTxn(id, date, num, name, amount string) [][9]string {
	return testTxn(id, date, "Payment", num, name,
		[3]string{"QBO case Checking", amount, ""}, [3]string{"QBO case Receivable", "", amount})
}

// testLineWrites are the bodies of the line creates of the history, in order.
func testLineWrites(t *testing.T, resp api.PlanResponse) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, w := range testWrites(resp, api.KindHistory) {
		if w.Op == api.OpCreate && w.Collection == "books_journal_lines" {
			out = append(out, testBody(t, w))
		}
	}
	return out
}

func testRowNamed(t *testing.T, k api.PlanKind, name string) api.PlanRow {
	t.Helper()
	for _, r := range k.Rows {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("%s: no row named %q in %+v", k.Kind, name, k.Rows)
	return api.PlanRow{}
}

func testAllReady(t *testing.T, resp api.PlanResponse) {
	t.Helper()
	for _, row := range testKind(t, resp, api.KindHistory).Rows {
		if row.Status != api.StatusReady {
			t.Errorf("row %d (%s): %q, %q; want Ready", row.Row, row.Name, row.Status, row.Reason)
		}
	}
}

func TestPlanHistorySettles_WritesTheLink(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testInvoiceTxn("1", "07/19/2026", "1001", "QBO case Marina", "175.00"),
		testPaymentTxn("2", "08/09/2026", "", "QBO case Marina", "175.00"),
	)...)
	resp := testPlanHistory(t, testOpenSnapshot(), journal)
	testAllReady(t, resp)
	if n := len(testLineWrites(t, resp)); n != 4 {
		t.Errorf("%d line writes, want 4", n)
	}
	byID := testEntriesByID(t, resp)
	invoice, payment := byID["1"].lines, byID["2"].lines
	if len(invoice) != 2 || len(payment) != 2 {
		t.Fatalf("lines: invoice %v, payment %v", invoice, payment)
	}
	if _, has := invoice[0]["settles"]; has {
		t.Errorf("the invoice's A/R line settles %v", invoice[0]["settles"])
	}
	if payment[1]["settles"] == nil || payment[1]["settles"] != invoice[0]["id"] {
		t.Errorf("the payment's A/R line settles %v, want %v", payment[1]["settles"], invoice[0]["id"])
	}
}

func TestPlanHistorySettles_SplitsALine(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testInvoiceTxn("1", "01/10/2026", "1001", "QBO case Marina", "60.00"),
		testInvoiceTxn("2", "02/10/2026", "1002", "QBO case Marina", "70.00"),
		testPaymentTxn("3", "03/10/2026", "", "QBO case Marina", "150.00"),
	)...)
	resp := testPlanHistory(t, testOpenSnapshot(), journal)
	testAllReady(t, resp)
	byID := testEntriesByID(t, resp)
	payment := byID["3"].lines
	type want struct {
		account       string
		debit, credit int64
		settles       any
	}
	wants := []want{
		{"snapcheck000001", 15000, 0, nil},
		{testReceivable, 0, 2000, nil},
		{testReceivable, 0, 6000, byID["1"].lines[0]["id"]},
		{testReceivable, 0, 7000, byID["2"].lines[0]["id"]},
	}
	if len(payment) != len(wants) {
		t.Fatalf("the payment has %d lines, want 4: %v", len(payment), payment)
	}
	var debits, credits int64
	for i, w := range wants {
		line := payment[i]
		got := want{line["account"].(string), testCents(t, line, "debit"), testCents(t, line, "credit"), line["settles"]}
		if got != w {
			t.Errorf("line %d = %+v, want %+v", i+1, got, w)
		}
		if i > 0 && line["customer"] != testMarina {
			t.Errorf("line %d customer %v, want %s", i+1, line["customer"], testMarina)
		}
		if testCents(t, line, "position") != int64(i+1) {
			t.Errorf("line %d position %v", i+1, line["position"])
		}
		debits += testCents(t, line, "debit")
		credits += testCents(t, line, "credit")
	}
	if debits != credits {
		t.Errorf("debits %d, credits %d", debits, credits)
	}
	row := testRowNamed(t, testKind(t, resp, api.KindHistory), "Payment · QBO case Marina")
	if !strings.HasPrefix(row.Detail, "2026-03-10, 150.00.") {
		t.Errorf("payment detail %q, want the total 150.00", row.Detail)
	}
}

func TestPlanHistorySettles_Prepayment(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testPaymentTxn("1", "01/10/2026", "", "QBO case Marina", "100.00"),
		testInvoiceTxn("2", "02/10/2026", "1001", "QBO case Marina", "100.00"),
	)...)
	resp := testPlanHistory(t, testOpenSnapshot(), journal)
	testAllReady(t, resp)
	byID := testEntriesByID(t, resp)
	payment, invoice := byID["1"].lines, byID["2"].lines
	if invoice[0]["settles"] == nil || invoice[0]["settles"] != payment[1]["id"] {
		t.Errorf("the invoice's A/R line settles %v, want %v", invoice[0]["settles"], payment[1]["id"])
	}
	if _, has := payment[1]["settles"]; has {
		t.Errorf("the payment's A/R line settles %v", payment[1]["settles"])
	}
}

func TestPlanHistorySettles_Payables(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testTxn("1", "01/10/2026", "Bill", "", "QBO case Shell",
			[3]string{"QBO case Van:Fuel", "80.00", ""}, [3]string{"QBO case Payable", "", "80.00"}),
		testTxn("2", "02/10/2026", "Bill Payment (Check)", "", "QBO case Shell",
			[3]string{"QBO case Payable", "80.00", ""}, [3]string{"QBO case Checking", "", "80.00"}),
	)...)
	resp := testPlanHistory(t, testOpenSnapshot(), journal)
	testAllReady(t, resp)
	byID := testEntriesByID(t, resp)
	bill, payment := byID["1"].lines, byID["2"].lines
	if payment[0]["settles"] == nil || payment[0]["settles"] != bill[1]["id"] {
		t.Errorf("the payment's A/P line settles %v, want %v", payment[0]["settles"], bill[1]["id"])
	}
	if payment[0]["vendor"] != testShell {
		t.Errorf("the payment's A/P line vendor %v", payment[0]["vendor"])
	}
}

func TestPlanHistorySettles_NoParty(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testInvoiceTxn("1", "01/10/2026", "1001", "QBO case Nobody", "100.00"),
		testPaymentTxn("2", "02/10/2026", "", "QBO case Nobody", "100.00"),
	)...)
	resp := testPlanHistory(t, testOpenSnapshot(), journal)
	lines := testLineWrites(t, resp)
	if len(lines) != 4 {
		t.Fatalf("%d line writes, want 4", len(lines))
	}
	for _, line := range lines {
		if _, has := line["settles"]; has {
			t.Errorf("line %v settles with no party", line["id"])
		}
	}
}

func TestPlanHistorySettles_AfterTheOpenSplit(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testInvoiceTxn("1", "03/04/2026", "1002", "QBO case Marina", "120.00"),
		testPaymentTxn("2", "04/01/2026", "", "QBO case Marina", "70.00"),
	)...)
	invoices := testOpenInvoices(t, "November 29, 2026",
		[8]string{testBucket},
		[8]string{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "", "", "50.00"},
		[8]string{testBucketTotal},
	)
	resp := testPlanHistory(t, testOpenSnapshot(), journal, invoices)
	testAllReady(t, resp)
	byID := testEntriesByID(t, resp)
	invoice, payment := byID["1"].lines, byID["2"].lines
	var kept, clearing map[string]any
	for _, line := range invoice {
		switch {
		case line["account"] == testReceivable:
			kept = line
		case testCents(t, line, "debit") > 0:
			clearing = line
		}
	}
	if kept == nil || clearing == nil || testCents(t, kept, "debit") != 7000 || testCents(t, clearing, "debit") != 5000 {
		t.Fatalf("invoice lines %v, want an A/R line of 70.00 and a clearing line of 50.00", invoice)
	}
	if payment[1]["settles"] == nil || payment[1]["settles"] != kept["id"] {
		t.Errorf("the payment's A/R line settles %v, want %v", payment[1]["settles"], kept["id"])
	}
	if _, has := clearing["settles"]; has {
		t.Errorf("the clearing line settles %v", clearing["settles"])
	}
	for _, line := range testLineWrites(t, resp) {
		if line["settles"] != nil && line["settles"] == clearing["id"] {
			t.Errorf("line %v settles the clearing line", line["id"])
		}
	}
}

func TestPlanHistorySettles_LineLimit(t *testing.T) {
	lines := make([][3]string, 0, 999)
	for range 998 {
		lines = append(lines, [3]string{"QBO case Checking", "0.01", ""})
	}
	lines = append(lines, [3]string{"QBO case Receivable", "", "9.98"})
	journal := testJournal(t, testBlocks(
		testInvoiceTxn("1", "01/10/2026", "1001", "QBO case Marina", "3.32"),
		testInvoiceTxn("2", "02/10/2026", "1002", "QBO case Marina", "3.33"),
		testInvoiceTxn("3", "03/10/2026", "1003", "QBO case Marina", "3.33"),
		testTxn("4", "04/10/2026", "Payment", "", "QBO case Marina", lines...),
	)...)
	resp := testPlanHistory(t, testOpenSnapshot(), journal)
	row := testRowNamed(t, testKind(t, resp, api.KindHistory), "Payment · QBO case Marina")
	want := "Books takes at most 1,000 lines in one entry; the transaction has 1001."
	if row.Status != api.StatusError || row.Reason != want {
		t.Errorf("payment row: %q, %q; want Error %q", row.Status, row.Reason, want)
	}
}

const (
	testInvoiceName  = "Invoice 1001 · QBO case Marina"
	testPaymentName  = "Payment · QBO case Marina"
	testInvoiceEntry = "snapentry000001"
	testPaymentEntry = "snapentry000002"
	testOtherEntry   = "snapentry000003"
	testInvoiceLine  = "snapline0000001"
	testPaymentLine  = "snapline0000002"
	testOtherLine    = "snapline0000003"
)

// testStoredEntry is a Books entry that an earlier run wrote for the
// transaction qbID.
func testStoredEntry(id, qbID, number, status string) api.HistoryEntryRef {
	return api.HistoryEntryRef{ID: id, Number: number, Status: status, Memo: "QuickBooks " + historyTailText(qbID)}
}

// testStoredLine is an A/R line of QBO case Marina of a stored entry.
func testStoredLine(id, entry string, position int, debit, credit int64, settles string) api.HistoryLineRef {
	return api.HistoryLineRef{
		ID: id, Entry: entry, Position: position, Account: testReceivable, Customer: testMarina,
		Debit: debit, Credit: credit, Settles: settles,
	}
}

// testInvoicePayment is invoice 1 (1001, 07/19) and payment 2 (08/09) of QBO
// case Marina.
func testInvoicePayment(t *testing.T, invoice, payment string) File {
	t.Helper()
	return testJournal(t, testBlocks(
		testInvoiceTxn("1", "07/19/2026", "1001", "QBO case Marina", invoice),
		testPaymentTxn("2", "08/09/2026", "", "QBO case Marina", payment),
	)...)
}

// testInvoiceOpen is an A/R Aging Detail report that flags invoice 1001 of
// testInvoicePayment as open, so a stored entry with no open flag is an Error.
func testInvoiceOpen(t *testing.T) File {
	t.Helper()
	return testOpenInvoices(t, "November 29, 2026",
		[8]string{testBucket},
		[8]string{"", "07/19/2026", "Invoice", "1001", "QBO case Marina", "", "", "50.00"},
		[8]string{testBucketTotal},
	)
}

func testWantRow(t *testing.T, resp api.PlanResponse, name, status, reason string) {
	t.Helper()
	row := testRowNamed(t, testKind(t, resp, api.KindHistory), name)
	if row.Status != status || row.Reason != reason {
		t.Errorf("%s: %q, %q; want %q, %q", name, row.Status, row.Reason, status, reason)
	}
}

func TestPlanHistorySettles_TargetError(t *testing.T) {
	// The target's Error comes from a row of the A/R Aging Detail. (A close
	// date cannot fail one transaction of the period alone: spec 10.1.4 closes
	// the whole period.)
	journal := testJournal(t, testBlocks(
		testInvoiceTxn("1", "07/19/2026", "1001", "QBO case Marina", "100.00"),
		testPaymentTxn("2", "08/09/2026", "", "QBO case Marina", "150.00"),
		testInvoiceTxn("3", "08/20/2026", "1002", "QBO case Marina", "50.00"),
	)...)
	open := testOpenInvoices(t, "November 29, 2026", [8]string{testBucket},
		[8]string{"", "07/19/2026", "Invoice", "1001", "QBO case Marina", "", "", "thirty"})
	resp := testPlanHistory(t, testOpenSnapshot(), journal, open)
	testWantRow(t, resp, testInvoiceName, api.StatusError, fmt.Sprintf(msgEntryOpenF, 7, "A/R Aging Detail"))
	testWantRow(t, resp, testPaymentName, api.StatusError, fmt.Sprintf(msgSettleTargetF, testInvoiceName))
	testWantRow(t, resp, "Invoice 1002 · QBO case Marina", api.StatusError, fmt.Sprintf(msgSettleTargetF, testPaymentName))
	if writes := testWrites(resp, api.KindHistory); len(writes) != 0 {
		t.Errorf("%d history writes, want none", len(writes))
	}
}

// The payment fails at the line limit only after its split; the invoice that
// settles the payment's rest is then an Error too.
func TestPlanHistorySettles_TargetFailsAfterTheSplit(t *testing.T) {
	lines := make([][3]string, 0, 999)
	lines = append(lines, [3]string{"QBO case Checking", "1.01", ""})
	for range 997 {
		lines = append(lines, [3]string{"QBO case Checking", "0.01", ""})
	}
	lines = append(lines, [3]string{"QBO case Receivable", "", "10.98"})
	journal := testJournal(t, testBlocks(
		testInvoiceTxn("1", "01/10/2026", "1001", "QBO case Marina", "3.32"),
		testInvoiceTxn("2", "02/10/2026", "1002", "QBO case Marina", "3.33"),
		testInvoiceTxn("3", "03/10/2026", "1003", "QBO case Marina", "3.33"),
		testTxn("4", "04/10/2026", "Payment", "", "QBO case Marina", lines...),
		testInvoiceTxn("5", "05/10/2026", "1004", "QBO case Marina", "1.00"),
	)...)
	resp := testPlanHistory(t, testOpenSnapshot(), journal)
	testWantRow(t, resp, testPaymentName, api.StatusError, fmt.Sprintf(msgHistoryLinesF, 1002))
	testWantRow(t, resp, "Invoice 1004 · QBO case Marina", api.StatusError, fmt.Sprintf(msgSettleTargetF, testPaymentName))
	testWantRow(t, resp, "Invoice 1001 · QBO case Marina", api.StatusReady, "")
}

func TestPlanHistorySettles_AnEarlierRun(t *testing.T) {
	invoiceEntry := testStoredEntry(testInvoiceEntry, "1", "JE-1", "posted")
	paymentEntry := testStoredEntry(testPaymentEntry, "2", "JE-2", "posted")
	invoiceLine := testStoredLine(testInvoiceLine, testInvoiceEntry, 1, 17500, 0, "")
	paymentLine := testStoredLine(testPaymentLine, testPaymentEntry, 2, 0, 17500, "")
	plan := func(t *testing.T, snap func(*api.Snapshot), invoice, payment string) api.PlanResponse {
		t.Helper()
		snapshot := testOpenSnapshot()
		snap(&snapshot)
		return testPlanHistory(t, snapshot, testInvoicePayment(t, invoice, payment))
	}
	// paymentSettles is the settles of the payment's A/R line write.
	paymentSettles := func(t *testing.T, resp api.PlanResponse) any {
		t.Helper()
		lines := testEntriesByID(t, resp)["2"].lines
		if len(lines) != 2 {
			t.Fatalf("the payment has lines %v, want 2", lines)
		}
		return lines[1]["settles"]
	}
	storedTarget := func(s *api.Snapshot) {
		s.HistoryEntries = []api.HistoryEntryRef{invoiceEntry}
		s.HistoryLines = []api.HistoryLineRef{invoiceLine}
	}

	t.Run("a stored target", func(t *testing.T) {
		resp := plan(t, storedTarget, "175.00", "175.00")
		testWantRow(t, resp, testInvoiceName, api.StatusSkipped, reasonExists)
		testWantRow(t, resp, testPaymentName, api.StatusReady, "")
		if got := paymentSettles(t, resp); got != testInvoiceLine {
			t.Errorf("the payment's A/R line settles %v, want %s", got, testInvoiceLine)
		}
	})
	t.Run("the target is settled already", func(t *testing.T) {
		resp := plan(t, func(s *api.Snapshot) {
			storedTarget(s)
			s.HistoryEntries = append(s.HistoryEntries, testStoredEntry(testOtherEntry, "77", "JE-3", "posted"))
			s.HistoryLines = append(s.HistoryLines, testStoredLine(testOtherLine, testOtherEntry, 1, 0, 17500, testInvoiceLine))
		}, "175.00", "175.00")
		testWantRow(t, resp, testPaymentName, api.StatusReady, "")
		if got := paymentSettles(t, resp); got != nil {
			t.Errorf("the payment's A/R line settles %v", got)
		}
	})
	t.Run("a part of the target is settled", func(t *testing.T) {
		resp := plan(t, func(s *api.Snapshot) {
			storedTarget(s)
			s.HistoryEntries = append(s.HistoryEntries, testStoredEntry(testOtherEntry, "77", "JE-3", "posted"))
			s.HistoryLines = append(s.HistoryLines, testStoredLine(testOtherLine, testOtherEntry, 1, 0, 10000, testInvoiceLine))
		}, "175.00", "75.00")
		testWantRow(t, resp, testPaymentName, api.StatusReady, "")
		if got := paymentSettles(t, resp); got != testInvoiceLine {
			t.Errorf("the payment's A/R line settles %v, want %s", got, testInvoiceLine)
		}
		if line := testEntriesByID(t, resp)["2"].lines[1]; testCents(t, line, "credit") != 7500 {
			t.Errorf("the payment's A/R line is %v, want a credit of 75.00", line)
		}
	})
	t.Run("the settling entry was voided", func(t *testing.T) {
		resp := plan(t, storedTarget, "175.00", "175.00")
		testWantRow(t, resp, testInvoiceName, api.StatusSkipped, reasonExists)
		if got := paymentSettles(t, resp); got != testInvoiceLine {
			t.Errorf("the payment's A/R line settles %v, want %s", got, testInvoiceLine)
		}
	})
	t.Run("the target entry was reversed", func(t *testing.T) {
		resp := plan(t, func(s *api.Snapshot) {
			storedTarget(s)
			s.HistoryReversed = []string{testInvoiceEntry}
		}, "175.00", "175.00")
		testWantRow(t, resp, testPaymentName, api.StatusReady, "")
		if got := paymentSettles(t, resp); got != nil {
			t.Errorf("the payment's A/R line settles %v", got)
		}
	})
	// The reversal of the old payment puts its line back under the invoice's
	// item, so the invoice is open again; the old payment is held and
	// reversed, so it takes no part.
	t.Run("the settling entry was reversed", func(t *testing.T) {
		snapshot := testOpenSnapshot()
		snapshot.HistoryEntries = []api.HistoryEntryRef{invoiceEntry, paymentEntry}
		snapshot.HistoryLines = []api.HistoryLineRef{
			invoiceLine, testStoredLine(testPaymentLine, testPaymentEntry, 2, 0, 17500, testInvoiceLine),
		}
		snapshot.HistoryReversed = []string{testPaymentEntry}
		journal := testJournal(t, testBlocks(
			testInvoiceTxn("1", "07/19/2026", "1001", "QBO case Marina", "175.00"),
			testPaymentTxn("2", "08/09/2026", "", "QBO case Marina", "175.00"),
			testPaymentTxn("3", "09/01/2026", "", "QBO case Marina", "175.00"),
		)...)
		resp := testPlanHistory(t, snapshot, journal)
		byID := testEntriesByID(t, resp)
		if _, has := byID["2"]; has {
			t.Errorf("the reversed payment has a create: %v", byID["2"].lines)
		}
		lines := byID["3"].lines
		if len(lines) != 2 || lines[1]["settles"] != testInvoiceLine {
			t.Errorf("the new payment's lines %v; want the A/R line to settle %s", lines, testInvoiceLine)
		}
	})
	t.Run("a new line before a stored line", func(t *testing.T) {
		resp := plan(t, func(s *api.Snapshot) {
			s.HistoryEntries = []api.HistoryEntryRef{paymentEntry}
			s.HistoryLines = []api.HistoryLineRef{paymentLine}
		}, "175.00", "175.00")
		testWantRow(t, resp, testInvoiceName, api.StatusReady, "")
		testWantRow(t, resp, testPaymentName, api.StatusSkipped, reasonExists)
		invoice := testEntriesByID(t, resp)["1"].lines
		if len(invoice) != 2 || invoice[0]["settles"] != testPaymentLine {
			t.Errorf("the invoice's lines %v; want the A/R line to settle %s", invoice, testPaymentLine)
		}
	})
	t.Run("everything is stored", func(t *testing.T) {
		resp := plan(t, func(s *api.Snapshot) {
			s.HistoryEntries = []api.HistoryEntryRef{invoiceEntry, paymentEntry}
			s.HistoryLines = []api.HistoryLineRef{invoiceLine, testStoredLine(testPaymentLine, testPaymentEntry, 2, 0, 17500, testInvoiceLine)}
		}, "175.00", "175.00")
		testWantRow(t, resp, testInvoiceName, api.StatusSkipped, reasonExists)
		testWantRow(t, resp, testPaymentName, api.StatusSkipped, reasonExists)
		if writes := testWrites(resp, api.KindHistory); len(writes) != 0 {
			t.Errorf("%d history writes, want none", len(writes))
		}
	})
}

// An entry that Books holds and that settleHistory makes an Error takes part
// with the lines of the snapshot (or none for a draft), never the file's.
func TestPlanHistorySettles_HeldError(t *testing.T) {
	cases := []struct {
		name, status, number, reason string
		lines                        []api.HistoryLineRef
		// paymentReason is the payment's Error, or "" when it is Ready with
		// no settles.
		paymentReason string
	}{
		{
			// The snapshot's invoice line is settled already: it has nothing
			// open, so the payment pairs with nothing.
			"a posted entry", "posted", "JE-1", fmt.Sprintf(msgVoidEntryF, "JE-1"),
			[]api.HistoryLineRef{
				testStoredLine(testInvoiceLine, testInvoiceEntry, 1, 17500, 0, ""),
				testStoredLine(testOtherLine, testOtherEntry, 1, 0, 17500, testInvoiceLine),
			},
			"",
		},
		{
			// The snapshot's invoice line is open: the payment pairs with
			// it and carries the invoice's Error.
			"a posted entry with an open line", "posted", "JE-1", fmt.Sprintf(msgVoidEntryF, "JE-1"),
			[]api.HistoryLineRef{testStoredLine(testInvoiceLine, testInvoiceEntry, 1, 17500, 0, "")},
			fmt.Sprintf(msgSettleTargetF, testInvoiceName),
		},
		{
			"a draft", "draft", "", msgDeleteDraft,
			[]api.HistoryLineRef{testStoredLine(testInvoiceLine, testInvoiceEntry, 1, 17500, 0, "")},
			"",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := testOpenSnapshot()
			snapshot.HistoryEntries = []api.HistoryEntryRef{
				testStoredEntry(testInvoiceEntry, "1", tc.number, tc.status),
				testStoredEntry(testOtherEntry, "77", "JE-3", "posted"),
			}
			snapshot.HistoryLines = tc.lines
			resp := testPlanHistory(t, snapshot, testInvoicePayment(t, "175.00", "175.00"), testInvoiceOpen(t))
			testWantRow(t, resp, testInvoiceName, api.StatusError, tc.reason)
			if tc.paymentReason != "" {
				testWantRow(t, resp, testPaymentName, api.StatusError, tc.paymentReason)
				return
			}
			testWantRow(t, resp, testPaymentName, api.StatusReady, "")
			// The A/R Aging Detail holds 50.00 for Marina and the period
			// nets to 0, so Marina's party entry (spec 10.4) opens at 50.00:
			// the payment settles that line alone, never a line of the file's
			// invoice.
			byID := testEntriesByID(t, resp)
			party := byID["ar-"+testMarina].lines
			payment := byID["2"].lines
			if len(party) != 2 || len(payment) != 3 || payment[1]["settles"] != nil || payment[2]["settles"] != party[0]["id"] || testNet(t, payment[2]) != -5000 {
				t.Errorf("the payment's lines %v; want 3, the last settling the party line %v", payment, party)
			}
		})
	}
}

func TestPlanHistorySettles_StoredDraft(t *testing.T) {
	draft := testStoredEntry(testPaymentEntry, "2", "", "draft")
	t.Run("a line settles a line Books does not hold", func(t *testing.T) {
		snapshot := testOpenSnapshot()
		snapshot.HistoryEntries = []api.HistoryEntryRef{draft}
		snapshot.HistoryLines = []api.HistoryLineRef{testStoredLine(testPaymentLine, testPaymentEntry, 2, 0, 17500, "snapnoline00001")}
		resp := testPlanHistory(t, snapshot, testInvoicePayment(t, "175.00", "175.00"))
		testWantRow(t, resp, testPaymentName, api.StatusError, msgDeleteDraft)
	})
	t.Run("a draft takes no new pair", func(t *testing.T) {
		snapshot := testOpenSnapshot()
		snapshot.HistoryEntries = []api.HistoryEntryRef{draft}
		snapshot.HistoryLines = []api.HistoryLineRef{testStoredLine(testPaymentLine, testPaymentEntry, 2, 0, 17500, "")}
		resp := testPlanHistory(t, snapshot, testInvoicePayment(t, "175.00", "175.00"))
		testAllReady(t, resp)
		invoice := testEntriesByID(t, resp)["1"].lines
		if len(invoice) != 2 || invoice[0]["settles"] != nil {
			t.Errorf("the invoice's lines %v; want 2, with no settles", invoice)
		}
		posted := false
		for _, w := range testWrites(resp, api.KindHistory) {
			if w.Op == api.OpUpdate && w.ID == testPaymentEntry {
				posted = true
			}
			if w.Op == api.OpCreate && w.Collection == "books_journal_lines" && testBody(t, w)["entry"] == testPaymentEntry {
				t.Errorf("a line create %v for the draft", w.ID)
			}
		}
		if !posted {
			t.Error("the draft is not posted")
		}
	})
	t.Run("a line settles a line of an Error", func(t *testing.T) {
		snapshot := testOpenSnapshot()
		snapshot.HistoryEntries = []api.HistoryEntryRef{testStoredEntry(testInvoiceEntry, "1", "JE-1", "posted"), draft}
		snapshot.HistoryLines = []api.HistoryLineRef{
			testStoredLine(testInvoiceLine, testInvoiceEntry, 1, 17500, 0, ""),
			testStoredLine(testPaymentLine, testPaymentEntry, 2, 0, 17500, testInvoiceLine),
		}
		resp := testPlanHistory(t, snapshot, testInvoicePayment(t, "175.00", "175.00"), testInvoiceOpen(t))
		testWantRow(t, resp, testInvoiceName, api.StatusError, fmt.Sprintf(msgVoidEntryF, "JE-1"))
		testWantRow(t, resp, testPaymentName, api.StatusError, fmt.Sprintf(msgSettleTargetF, testInvoiceName))
	})
}

// testSettleLine is one line write of the plan, for the settles invariants.
type testSettleLine struct {
	entry, account, customer, vendor, settles string
	debit, credit                             int64
}

func TestPlanFullHistory_SettlesInvariants(t *testing.T) {
	snapshot := api.Snapshot{}
	resp := testRealPlanHistory(t, snapshot, testFullHistory(t)...)
	types := map[string]string{}
	for _, a := range snapshot.Accounts {
		types[a.ID] = a.Type
	}
	lines := map[string]testSettleLine{}
	entryLines := map[string][]string{}
	settled := map[string]int64{}
	settling := 0
	for _, g := range resp.Writes {
		for _, w := range g.Writes {
			if w.Op != api.OpCreate {
				continue
			}
			b := testBody(t, w)
			text := func(key string) string {
				s, _ := b[key].(string)
				return s
			}
			switch w.Collection {
			case "books_accounts":
				types[w.ID] = text("type")
			case "books_journal_lines":
				l := testSettleLine{
					entry: text("entry"), account: text("account"), customer: text("customer"), vendor: text("vendor"),
					settles: text("settles"), debit: testCents(t, b, "debit"), credit: testCents(t, b, "credit"),
				}
				if l.settles != "" {
					settling++
					target, earlier := lines[l.settles]
					switch {
					case !earlier:
						t.Errorf("line %s settles %s, which is no earlier line write", w.ID, l.settles)
					case types[l.account] != types[target.account] ||
						(types[l.account] != "accounts_receivable" && types[l.account] != "accounts_payable"):
						t.Errorf("line %s (%s) settles %s (%s)", w.ID, types[l.account], l.settles, types[target.account])
					case l.customer != target.customer || l.vendor != target.vendor:
						t.Errorf("line %s settles %s of another party", w.ID, l.settles)
					case l.entry == target.entry:
						t.Errorf("line %s settles %s of the same entry %s", w.ID, l.settles, l.entry)
					case (l.debit > 0) == (target.debit > 0):
						t.Errorf("line %s settles %s on its own side", w.ID, l.settles)
					}
					settled[l.settles] += l.debit + l.credit
				}
				lines[w.ID] = l
				entryLines[l.entry] = append(entryLines[l.entry], w.ID)
			}
		}
	}
	if settling == 0 {
		t.Fatal("no line write has settles")
	}
	for id, sum := range settled {
		if target := lines[id]; sum > target.debit+target.credit {
			t.Errorf("line %s of %d is settled by %d", id, target.debit+target.credit, sum)
		}
	}
	for entry, ids := range entryLines {
		var debits, credits int64
		for _, id := range ids {
			debits += lines[id].debit
			credits += lines[id].credit
		}
		if debits != credits || len(ids) > maxEntryLines {
			t.Errorf("entry %s: %d lines, debits %d, credits %d", entry, len(ids), debits, credits)
		}
	}
}
