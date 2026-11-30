package qbo

import (
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// historySheet reads a Journal file as readSheet does for a plan request, with
// the mapping Inspect suggests.
func historySheet(t *testing.T, dir, name string) sheet {
	t.Helper()
	data := fileBytes(t, dir, name)
	seen := Inspect(name, data, api.KindHistory)
	s, err := readSheet(File{Name: name, Kind: api.KindHistory, Data: data, Mapping: seen.Mapping, DateFormat: api.FormatMDY})
	if err != nil {
		t.Fatalf("readSheet(%s): %v", name, err)
	}
	return s
}

func TestReadHistory_TheRealJournal(t *testing.T) {
	for _, name := range []string{"testdrive-journal.csv", "testdrive-journal.xlsx"} {
		t.Run(name, func(t *testing.T) {
			blocks := readHistory(historySheet(t, testRealDir, name))
			if len(blocks) != 127 {
				t.Fatalf("%d transactions, want 127", len(blocks))
			}
			types := map[string]int{}
			var debits int64
			for _, b := range blocks {
				if b.Problem != "" {
					t.Errorf("transaction %s (row %d): %s", b.ID, b.Row, b.Problem)
				}
				// Transaction 74 links a credit to a charge: no amounts.
				if b.Empty != (b.ID == "74") {
					t.Errorf("transaction %s: Empty = %v", b.ID, b.Empty)
				}
				types[b.Type]++
				for _, line := range b.Lines {
					debits += line.Debit
				}
			}
			if len(types) != 17 {
				t.Errorf("%d transaction types, want 17: %v", len(types), types)
			}
			if debits == 0 {
				t.Error("the lines have no debits")
			}
			first := blocks[0]
			want := historyBlock{
				ID: "4", Row: 7, Day: "2026-06-20", Type: "Deposit",
				Lines: []historyLine{
					{Row: 7, Account: "Checking", Description: "Opening Balance", Debit: 500000},
					{Row: 8, Account: "Opening Balance Equity", Credit: 500000},
				},
			}
			if !reflect.DeepEqual(first, want) {
				t.Errorf("the first transaction = %+v, want %+v", first, want)
			}
			invoice := blocks[2]
			if invoice.ID != "10" || invoice.Type != "Invoice" || invoice.Number != "1002" || invoice.Name != "Hank's Kayak Rentals" || len(invoice.Lines) != 3 {
				t.Errorf("the third transaction = %+v", invoice)
			}
		})
	}
}

// QuickBooks writes lines with no amount in an Inventory Adjust block; they
// are not lines of the entry.
func TestReadHistory_DropsLinesWithNoAmount(t *testing.T) {
	for _, b := range readHistory(historySheet(t, testRealDir, "testdrive-journal.csv")) {
		for _, line := range b.Lines {
			if line.Debit == 0 && line.Credit == 0 {
				t.Fatalf("transaction %s keeps the line of row %d, which has no amount", b.ID, line.Row)
			}
		}
	}
}

func TestReadHistory_Problems(t *testing.T) {
	blocks := readHistory(historySheet(t, testCasesDir, "case-journal-problems.csv"))
	got := map[string]string{}
	for _, b := range blocks {
		got[b.ID] = b.Problem
	}
	want := map[string]string{
		"1": "",
		"2": "The debits (100.00) and the credits (90.00) are not equal.",
		"3": `The date "13/45/2026" of row 15 is not a date in the format M/D/YYYY.`,
		"4": "The transaction has two dates: 2026-10-01 and 2026-10-02.",
		"5": "Row 23 has a debit and a credit.",
		"6": "",
		"7": `The amount "ten" of row 31 is not a number.`,
		"8": "Row 36 has an amount and no account.",
		"9": "Row 39 has a debit and a credit.",
	}
	if !reflect.DeepEqual(got, want) {
		for id, problem := range want {
			if got[id] != problem {
				t.Errorf("transaction %s: Problem = %q, want %q", id, got[id], problem)
			}
		}
		if len(got) != len(want) {
			t.Errorf("%d transactions, want %d: %v", len(got), len(want), got)
		}
	}
	if !blocks[5].Empty || blocks[0].Empty {
		t.Errorf("Empty = %v for transaction 6 and %v for transaction 1, want true and false", blocks[5].Empty, blocks[0].Empty)
	}
	// A negative debit is a credit.
	ok := blocks[0]
	if len(ok.Lines) != 2 || ok.Lines[1].Credit != 5000 || ok.Lines[1].Debit != 0 {
		t.Errorf("transaction 1 lines = %+v, want the negative debit as a credit of 50.00", ok.Lines)
	}
	if !strings.HasPrefix(ok.Day, "2026-10-") {
		t.Errorf("transaction 1 Day = %q", ok.Day)
	}
}
