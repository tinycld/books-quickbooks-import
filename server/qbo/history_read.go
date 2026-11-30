package qbo

import (
	"fmt"
	"strings"
)

// The Journal report as transactions. QuickBooks writes each transaction as a
// block: a row with its id, its lines, and "Total for <id>". ReadTable drops
// the id row and the total row and leaves the id in Row.Group.

// historyLine is one line of a QuickBooks transaction, with its amounts in
// cents. A line of the file with no amount is not a line.
type historyLine struct {
	// Row is the 1-based row of the file.
	Row         int
	Account     string
	Description string
	Debit       int64
	Credit      int64
}

// historyBlock is one QuickBooks transaction of the Journal report.
type historyBlock struct {
	// ID is QuickBooks' id of the transaction, the text of the block's id row.
	ID string
	// Row is the file row of the block's first line.
	Row int
	// Day is the transaction date, YYYY-MM-DD.
	Day    string
	Type   string
	Number string
	Name   string
	Lines  []historyLine
	// Empty is true for a transaction with no amount on any line (QuickBooks
	// makes one to link a credit to a charge). It is not an entry and not a
	// problem.
	Empty bool
	// Problem is why the block cannot become a journal entry, or "".
	Problem string
}

// The problems of a block. Each is the reason of the Error row of its
// transaction.
const (
	historyNoID        = "The transaction has no id row above it in the Journal report."
	historyBadDate     = "The date %q of row %d is not a date in the format %s."
	historyTwoDates    = "The transaction has two dates: %s and %s."
	historyBadAmount   = "The amount %q of row %d is not a number."
	historyBothAmounts = "Row %d has a debit and a credit."
	historyNoAccount   = "Row %d has an amount and no account."
	historyNotBalanced = "The debits (%s) and the credits (%s) are not equal."
)

// readHistory answers the transactions of a Journal sheet, in the order of the
// file. The type, the number and the name of a block are those of its first
// line that has one; QuickBooks repeats them on every line.
func readHistory(s sheet) []historyBlock {
	var blocks []historyBlock
	at := map[string]int{}
	for _, row := range s.table.Rows {
		id := ""
		if len(row.Group) > 0 {
			id = strings.TrimSpace(row.Group[len(row.Group)-1])
		}
		// A row with no id row above it is a block of its own.
		key := id
		if id == "" {
			key = fmt.Sprintf("\x00row %d", row.Number)
		}
		i, known := at[key]
		if !known {
			i = len(blocks)
			at[key] = i
			blocks = append(blocks, historyBlock{ID: id, Row: row.Number})
			if id == "" {
				blocks[i].Problem = historyNoID
			}
		}
		addHistoryRow(&blocks[i], s, row)
	}
	for i := range blocks {
		closeHistoryBlock(&blocks[i])
	}
	return blocks
}

func (b *historyBlock) fail(format string, args ...any) {
	if b.Problem == "" {
		b.Problem = fmt.Sprintf(format, args...)
	}
}

func addHistoryRow(b *historyBlock, s sheet, row Row) {
	if b.Type == "" {
		b.Type = strings.TrimSpace(s.cell(row, "type"))
	}
	if b.Number == "" {
		b.Number = strings.TrimSpace(s.cell(row, "number"))
	}
	if b.Name == "" {
		b.Name = strings.TrimSpace(s.cell(row, "name"))
	}
	if text := strings.TrimSpace(s.cell(row, "date")); text != "" {
		day, ok := ParseDay(text, s.file.DateFormat)
		switch {
		case !ok:
			b.fail(historyBadDate, text, row.Number, s.file.DateFormat)
		case b.Day == "":
			b.Day = day
		case b.Day != day:
			b.fail(historyTwoDates, b.Day, day)
		}
	}
	line := historyLine{
		Row:         row.Number,
		Account:     strings.TrimSpace(s.cell(row, "account")),
		Description: strings.TrimSpace(s.cell(row, "description")),
	}
	for _, amount := range []struct {
		field string
		cents *int64
	}{{"debit", &line.Debit}, {"credit", &line.Credit}} {
		text := strings.TrimSpace(s.cell(row, amount.field))
		if text == "" {
			continue
		}
		value, ok := ParseCents(text)
		if !ok {
			b.fail(historyBadAmount, text, row.Number)
			return
		}
		*amount.cents = value
	}
	// Checked before the signs change: a negative debit with a credit is two
	// amounts, not one credit.
	if line.Debit != 0 && line.Credit != 0 {
		b.fail(historyBothAmounts, row.Number)
		return
	}
	// QuickBooks writes a negative debit for a credit on some lines.
	if line.Debit < 0 {
		line.Debit, line.Credit = 0, line.Credit-line.Debit
	}
	if line.Credit < 0 {
		line.Debit, line.Credit = line.Debit-line.Credit, 0
	}
	switch {
	case line.Debit == 0 && line.Credit == 0:
		return
	case line.Account == "":
		b.fail(historyNoAccount, row.Number)
		return
	}
	b.Lines = append(b.Lines, line)
}

func closeHistoryBlock(b *historyBlock) {
	if b.Problem != "" {
		return
	}
	var debits, credits int64
	for _, line := range b.Lines {
		debits += line.Debit
		credits += line.Credit
	}
	switch {
	case b.Day == "":
		b.fail(historyBadDate, "", b.Row, "any")
	case len(b.Lines) == 0:
		b.Empty = true
	case debits != credits:
		b.fail(historyNotBalanced, centsText(debits), centsText(credits))
	}
}
