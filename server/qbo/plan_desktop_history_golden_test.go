package qbo

import (
	"fmt"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The two-date history of the real Desktop set (spec 3.5, 13): the lists, the
// Trial Balance, the Inventory Valuation Summary and Detail, the Open Purchase
// Orders, the two aging reports and the Journal in two files.

// testDesktopHistoryStart is the history start of the real Desktop set: before
// the first fiscal year of an empty snapshot (case c of the opening entry).
const testDesktopHistoryStart = "2025-01-01"

// The two Journal files of the real set and the first day of the end of the
// history (the Starting date, testDesktopDate).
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

// testDesktopJournalFile is the journal file of a real Journal file.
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
