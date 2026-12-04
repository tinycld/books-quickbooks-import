package qbo

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// A Journal in more than one file (spec 3.5).

// testJournalRange is a journal file named name with one block on each day,
// days in date order. A "" day is a block with no date.
func testJournalRange(name string, days ...string) journalFile {
	f := journalFile{sheet: sheet{file: File{Name: name}}}
	for i, day := range days {
		f.blocks = append(f.blocks, historyBlock{ID: fmt.Sprintf("%s-%d", name, i), Day: day, File: name})
		if day == "" {
			continue
		}
		if f.first == "" {
			f.first = day
		}
		f.last = day
	}
	return f
}

func testJournalNames(files []journalFile) []string {
	var names []string
	for _, f := range files {
		names = append(names, f.sheet.file.Name)
	}
	return names
}

func testOverlapText(a, b, day string) string {
	return fmt.Sprintf(msgJournalOverlapF, a, b, day)
}

func TestJoinJournals(t *testing.T) {
	y2025 := testJournalRange("2025.csv", "2025-01-05", "2025-12-30")
	y2026 := testJournalRange("2026.csv", "2026-01-02", "2026-11-28")
	cases := []struct {
		name  string
		files []journalFile
		want  []string
		err   string
	}{
		{"(a) the later file first", []journalFile{y2026, y2025}, []string{"2025.csv", "2026.csv"}, ""},
		{"(b) one file", []journalFile{y2025}, []string{"2025.csv"}, ""},
		{"(c) A ends on the day B starts", []journalFile{
			testJournalRange("a.csv", "2025-01-05", "2025-12-31"),
			testJournalRange("b.csv", "2025-12-31", "2026-11-28"),
		}, nil, testOverlapText("a.csv", "b.csv", "2025-12-31")},
		{"(d) B inside A", []journalFile{
			testJournalRange("b.csv", "2025-03-01", "2025-05-31"),
			testJournalRange("a.csv", "2025-01-05", "2025-12-30"),
		}, nil, testOverlapText("a.csv", "b.csv", "2025-03-01")},
		{"(e) 32 quiet days", []journalFile{
			testJournalRange("b.csv", "2025-12-31", "2026-11-28"),
			testJournalRange("a.csv", "2025-01-05", "2025-11-29"),
		}, []string{"a.csv", "b.csv"}, ""},
		{"(g) a file with no date is last", []journalFile{
			testJournalRange("none.csv", ""),
			y2026, y2025,
		}, []string{"2025.csv", "2026.csv", "none.csv"}, ""},
		{"(g2) a file with no date beside two files that do not overlap", []journalFile{
			y2025,
			testJournalRange("none.csv", ""),
			y2026,
		}, []string{"2025.csv", "2026.csv", "none.csv"}, ""},
		{"(h) the same first day", []journalFile{
			testJournalRange("a.csv", "2025-01-05", "2025-03-01"),
			testJournalRange("b.csv", "2025-01-05", "2025-02-01"),
		}, nil, testOverlapText("a.csv", "b.csv", "2025-01-05")},
	}
	for _, c := range cases {
		got, err := joinJournals(c.files)
		if c.err != "" {
			if err == nil || err.Error() != c.err {
				t.Errorf("%s: error %v, want %q", c.name, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: error %v", c.name, err)
			continue
		}
		if names := testJournalNames(got); fmt.Sprint(names) != fmt.Sprint(c.want) {
			t.Errorf("%s: %v, want %v", c.name, names, c.want)
		}
	}
	if want := "a.csv and b.csv both hold transactions of 2025-12-31. Export the Journal in ranges of dates that do not overlap."; testOverlapText("a.csv", "b.csv", "2025-12-31") != want {
		t.Errorf("the overlap text = %q, want %q", testOverlapText("a.csv", "b.csv", "2025-12-31"), want)
	}
}

func TestAddDays(t *testing.T) {
	if got := addDays("2025-12-31", 1); got != "2026-01-01" {
		t.Errorf("addDays = %q, want 2026-01-01", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("addDays of a day that cannot be parsed did not panic")
		}
	}()
	addDays("not-a-day", 1)
}

func testGapText(from, to string) string {
	return fmt.Sprintf(msgJournalGapF, from, to)
}

func TestJournalGaps(t *testing.T) {
	gap := func(from, to string) api.JournalGap {
		return api.JournalGap{From: from, To: to, Text: testGapText(from, to)}
	}
	a := testJournalRange("a.csv", "2025-01-05", "2025-11-29")
	cases := []struct {
		name        string
		files       []journalFile
		start, date string
		want        []api.JournalGap
	}{
		{"(a) between two files", []journalFile{a, testJournalRange("b.csv", "2025-12-31", "2026-11-28")},
			"2025-01-01", "2026-11-30", []api.JournalGap{gap("2025-11-30", "2025-12-30")}},
		{"(b) 31 days between two files", []journalFile{a, testJournalRange("b.csv", "2025-12-30", "2026-11-28")},
			"2025-01-01", "2026-11-30", nil},
		{"(c) after the history start", []journalFile{testJournalRange("a.csv", "2025-03-01", "2026-11-28")},
			"2025-01-01", "2026-11-30", []api.JournalGap{gap("2025-01-01", "2025-02-28")}},
		{"(c) 31 days after the history start", []journalFile{testJournalRange("a.csv", "2025-02-01", "2026-11-28")},
			"2025-01-01", "2026-11-30", nil},
		{"(d) before the starting date", []journalFile{testJournalRange("a.csv", "2025-01-05", "2026-10-29")},
			"2025-01-01", "2026-11-30", []api.JournalGap{gap("2026-10-30", "2026-11-30")}},
		{"(d) 31 days before the starting date", []journalFile{testJournalRange("a.csv", "2025-01-05", "2026-10-30")},
			"2025-01-01", "2026-11-30", nil},
		{"(e) all three cases", []journalFile{
			testJournalRange("a.csv", "2025-03-01", "2025-11-29"),
			testJournalRange("b.csv", "2025-12-31", "2026-10-29"),
		}, "2025-01-01", "2026-11-30", []api.JournalGap{
			gap("2025-01-01", "2025-02-28"), gap("2025-11-30", "2025-12-30"), gap("2026-10-30", "2026-11-30"),
		}},
		{"(f) transactions outside the time", []journalFile{
			testJournalRange("old.csv", "2024-06-01", "2024-12-20"),
			testJournalRange("a.csv", "2025-03-01", "2026-11-28", "2026-12-20"),
		}, "2025-01-01", "2026-11-30", []api.JournalGap{gap("2025-01-01", "2025-02-28")}},
		{"(g) no transaction in the time", []journalFile{
			testJournalRange("old.csv", "2024-06-01", "2024-12-20"),
		}, "2025-01-01", "2026-11-30", []api.JournalGap{gap("2025-01-01", "2026-11-30")}},
		{"(h) no history start", []journalFile{testJournalRange("a.csv", "2025-03-01", "2026-11-28")},
			"", "2026-11-30", nil},
		{"(i) a file with no range", []journalFile{
			testJournalRange("a.csv", "2025-01-05", "2026-11-28"),
			testJournalRange("none.csv", "", ""),
		}, "2025-01-01", "2026-11-30", nil},
	}
	for _, c := range cases {
		got := journalGaps(c.files, c.start, c.date)
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.name, got, c.want)
		}
	}
	if want := "No transactions from 2025-11-30 to 2025-12-30. If a Journal file is missing, add it. If the company had no transactions then, confirm."; testGapText("2025-11-30", "2025-12-30") != want {
		t.Errorf("the gap text = %q, want %q", testGapText("2025-11-30", "2025-12-30"), want)
	}
}

// testJournalNamed is testJournal with the file name name.
func testJournalNamed(t *testing.T, name string, rows ...[9]string) File {
	t.Helper()
	f := testJournal(t, rows...)
	f.Name = name
	return f
}

// testJournalsA and testJournalsB are the files of case (a) of
// TestJournalGaps: two checks each, 2025-01-05…2025-11-29 and
// 2025-12-31…2026-11-28.
func testJournalsA(t *testing.T) File {
	t.Helper()
	return testJournalNamed(t, "a.csv", testBlocks(
		testCheckBlock("1", "01/05/2025", "100", "10.00"),
		testCheckBlock("2", "11/29/2025", "101", "20.00"))...)
}

func testJournalsB(t *testing.T) File {
	t.Helper()
	return testJournalNamed(t, "b.csv", testBlocks(
		testCheckBlock("3", "12/31/2025", "102", "30.00"),
		testCheckBlock("4", "11/28/2026", "103", "40.00"))...)
}

const testJournalsDate = "2026-11-30"

// testRowsWithout are the rows of the kind without their row numbers and
// files, and the writes without their rows: what one joined file plans too.
func testRowsWithout(resp api.PlanResponse, kind string) ([]api.PlanRow, string) {
	var rows []api.PlanRow
	for _, k := range resp.Kinds {
		if k.Kind != kind {
			continue
		}
		for _, row := range k.Rows {
			row.Row, row.File = 0, ""
			rows = append(rows, row)
		}
	}
	var groups []api.WriteGroup
	for _, g := range resp.Writes {
		writes := append([]api.RecordWrite{}, g.Writes...)
		for i := range writes {
			writes[i].Row = 0
		}
		g.Writes = writes
		groups = append(groups, g)
	}
	data, _ := json.Marshal(groups)
	return rows, string(data)
}

func TestPlanJournals_Response(t *testing.T) {
	a, b := testJournalsA(t), testJournalsB(t)
	resp := testPlanHistoryOn(t, testJournalsDate, testBalanceSnapshot(), b, a)
	wantFiles := []api.JournalFile{
		{File: "a.csv", First: "2025-01-05", Last: "2025-11-29", Rows: 4},
		{File: "b.csv", First: "2025-12-31", Last: "2026-11-28", Rows: 4},
	}
	if fmt.Sprint(resp.JournalFiles) != fmt.Sprint(wantFiles) {
		t.Errorf("JournalFiles = %+v, want %+v", resp.JournalFiles, wantFiles)
	}
	// Case (a) runs from testHistoryStart to the day before the first
	// transaction.
	wantGaps := []api.JournalGap{
		{From: testHistoryStart, To: "2025-01-04", Text: testGapText(testHistoryStart, "2025-01-04")},
		{From: "2025-11-30", To: "2025-12-30", Text: testGapText("2025-11-30", "2025-12-30")},
	}
	if fmt.Sprint(resp.JournalGaps) != fmt.Sprint(wantGaps) {
		t.Errorf("JournalGaps = %+v, want %+v", resp.JournalGaps, wantGaps)
	}

	joined := testJournal(t, testBlocks(
		testCheckBlock("1", "01/05/2025", "100", "10.00"),
		testCheckBlock("2", "11/29/2025", "101", "20.00"),
		testCheckBlock("3", "12/31/2025", "102", "30.00"),
		testCheckBlock("4", "11/28/2026", "103", "40.00"))...)
	one := testPlanHistoryOn(t, testJournalsDate, testBalanceSnapshot(), joined)
	gotRows, gotWrites := testRowsWithout(resp, api.KindHistory)
	wantRows, wantWrites := testRowsWithout(one, api.KindHistory)
	if fmt.Sprint(gotRows) != fmt.Sprint(wantRows) {
		t.Errorf("rows of two files:\n %+v\nof one joined file:\n %+v", gotRows, wantRows)
	}
	if gotWrites != wantWrites {
		t.Errorf("writes of two files:\n %s\nof one joined file:\n %s", gotWrites, wantWrites)
	}
	if len(one.JournalFiles) != 1 || one.JournalFiles[0].File != "case-journal.csv" || one.JournalFiles[0].Rows != 8 {
		t.Errorf("JournalFiles of one file = %+v", one.JournalFiles)
	}

	off := testPlanOn(t, testJournalsDate, testBalanceSnapshot(), b, a)
	data, err := json.Marshal(off)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"journal_files"`, `"journal_gaps"`} {
		if strings.Contains(string(data), key) {
			t.Errorf("Include history off: the response has the key %s", key)
		}
	}
}

func TestPlanJournals_Joined(t *testing.T) {
	early := testJournalNamed(t, "early.csv", testCheckBlock("1", "06/01/2025", "100", "10.00")...)
	late := testJournalNamed(t, "late.csv", testCheckBlock("2", "06/01/2026", "101", "20.00")...)
	resp := testPlanHistory(t, testBalanceSnapshot(), late, early)
	k := testKind(t, resp, api.KindHistory)
	if len(k.Rows) != 2 {
		t.Fatalf("%d history rows, want 2: %+v", len(k.Rows), k.Rows)
	}
	for i, want := range []struct {
		file   string
		detail string
	}{{"early.csv", "2025-06-01, 10.00."}, {"late.csv", "2026-06-01, 20.00."}} {
		row := k.Rows[i]
		if row.File != want.file || row.Row != 7 || row.Status != api.StatusReady || row.Detail != want.detail {
			t.Errorf("row %d = %+v, want file %s, row 7, Ready, %q", i, row, want.file, want.detail)
		}
	}
	var days []any
	for _, e := range testHistoryEntries(t, resp) {
		days = append(days, e.entry["date"])
	}
	if fmt.Sprint(days) != "[2025-06-01 2026-06-01]" {
		t.Errorf("the entries are written on %v, want date order", days)
	}

	single := testPlanHistory(t, testBalanceSnapshot(), testJournal(t, testCheckBlock("1", "06/01/2025", "100", "10.00")...))
	for _, row := range testKind(t, single, api.KindHistory).Rows {
		if row.File != "" {
			t.Errorf("one Journal file: row %d has the file %q", row.Row, row.File)
		}
		data, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), `"file"`) {
			t.Errorf("one Journal file: the row has the key file: %s", data)
		}
	}
}

// testRowOfFile is the row of the kind with the file name and row number.
func testRowOfFile(t *testing.T, k api.PlanKind, file string, row int) api.PlanRow {
	t.Helper()
	for _, r := range k.Rows {
		if r.File == file && r.Row == row {
			return r
		}
	}
	t.Fatalf("%s: no row %d of %s in %+v", k.Kind, row, file, k.Rows)
	return api.PlanRow{}
}

func TestPlanJournals_TwiceAcrossFiles(t *testing.T) {
	early := testJournalNamed(t, "early.csv", testCheckBlock("77", "06/01/2025", "100", "10.00")...)
	late := testJournalNamed(t, "late.csv", testCheckBlock("77", "06/01/2026", "101", "20.00")...)
	k := testKind(t, testPlanHistory(t, testBalanceSnapshot(), late, early), api.KindHistory)
	if got := testRowOfFile(t, k, "early.csv", 7); got.Status != api.StatusReady {
		t.Errorf("the block of the earlier file: %s %q, want Ready", got.Status, got.Reason)
	}
	want := fmt.Sprintf(historyTwiceID, "77")
	if got := testRowOfFile(t, k, "late.csv", 7); got.Status != api.StatusError || got.Reason != want {
		t.Errorf("the block of the later file: %s %q, want Error %q", got.Status, got.Reason, want)
	}
}

func TestPlanJournals_OwnFormatAndMapping(t *testing.T) {
	a := testJournalNamed(t, "a.csv", testCheckBlock("1", "03/04/2026", "100", "10.00")...)
	a.DateFormat = api.FormatMDY
	b := testFile(t, api.KindHistory, "b.csv", testJournal(t, testCheckBlock("2", "03/04/2026", "101", "20.00")...).Data,
		map[string]int{"description": 4})
	b.DateFormat = api.FormatDMY
	resp := testPlanHistory(t, testBalanceSnapshot(), b, a)
	k := testKind(t, resp, api.KindHistory)
	if got := testRowOfFile(t, k, "a.csv", 7).Detail; got != "2026-03-04, 10.00." {
		t.Errorf("a.csv (M/D/YYYY): detail %q", got)
	}
	if got := testRowOfFile(t, k, "b.csv", 7).Detail; got != "2026-04-03, 20.00." {
		t.Errorf("b.csv (D/M/YYYY): detail %q", got)
	}
	entries := testHistoryEntries(t, resp)
	if len(entries) != 2 {
		t.Fatalf("%d entries, want 2", len(entries))
	}
	if got := entries[0].lines[0]["memo"]; got != "Fuel for the van" {
		t.Errorf("a.csv line memo %q, want the Description column", got)
	}
	if got := entries[1].lines[0]["memo"]; got != "QBO case Shell" {
		t.Errorf("b.csv line memo %q, want the Name column (its own mapping)", got)
	}
}

func TestPlanJournals_Refusals(t *testing.T) {
	a := testJournalsA(t)
	inside := testJournalNamed(t, "inside.csv", testCheckBlock("9", "06/01/2025", "100", "10.00")...)
	balances := testRealFile(t, api.KindBalances, "testdrive-trial-balance.csv")
	balances2 := balances
	balances2.Name = "tb2.csv"
	balancesKind, _ := KindByID(api.KindBalances)
	desktop := testFile(t, api.KindHistory, testCaseJournal, fileBytes(t, testDesktopCasesDir, testCaseJournal), nil)

	rows := [][]string{
		{"QBO case Pool Company"}, {"Journal"}, {"All Dates"}, {""},
		{"", "Transaction date", "Transaction type", "Num", "Name", "Description", "Account Name", "Debit", "Credit"},
		{"1"},
	}
	for range api.MaxDataRows + 1 {
		rows = append(rows, []string{"", "01/05/2024", "Check", "1", "", "", "QBO case Checking", "1.00", ""})
	}
	rows = append(rows, []string{"Total for 1", "", "", "", "", "", "", "1.00", "1.00"})
	big := File{Kind: api.KindHistory, Name: "big.csv", Data: testCSV(t, rows...), Mapping: a.Mapping, DateFormat: a.DateFormat}

	for _, c := range []struct {
		name  string
		files []File
		want  string
	}{
		{"two overlapping Journal files", []File{inside, a}, testOverlapText("a.csv", "inside.csv", "2025-06-01")},
		{"two Opening balances files", []File{balances, balances2},
			fmt.Sprintf("testdrive-trial-balance.csv and tb2.csv are both %s files: give one file of each kind.", balancesKind.Name)},
		{"a Desktop and an Online Journal", []File{desktop, a}, testMixText(testCaseJournal, "a.csv")},
		{"a Journal over the rows", []File{a, big}, "big.csv: " + ProblemTooManyRows},
	} {
		if got := testPlanError(t, c.files...); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestPlanJournals_OffSkipsRowsOfEveryFile(t *testing.T) {
	resp := testPlanOn(t, testJournalsDate, testBalanceSnapshot(), testJournalsB(t), testJournalsA(t))
	k := testKind(t, resp, api.KindHistory)
	if got := testCounts(k); len(k.Rows) != 4 || got["skipped: "+reasonHistoryOff] != 4 {
		t.Errorf("%d rows, %v; want 4 rows, all skipped", len(k.Rows), got)
	}
	for _, want := range []struct {
		file string
		row  int
	}{{"a.csv", 7}, {"a.csv", 11}, {"b.csv", 7}, {"b.csv", 11}} {
		testRowOfFile(t, k, want.file, want.row)
	}
	inside := testJournalNamed(t, "inside.csv", testCheckBlock("9", "06/01/2025", "100", "10.00")...)
	if got, want := testPlanError(t, inside, testJournalsA(t)), testOverlapText("a.csv", "inside.csv", "2025-06-01"); got != want {
		t.Errorf("Include history off, overlapping files:\n got %q\nwant %q", got, want)
	}
}
