package qbo

import (
	"fmt"
	"sort"
	"time"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// A Journal in more than one file (spec 3.5): each file is read by itself,
// the files are sorted by their first day and their transactions are joined.

// journalGapDays is the longest time with no transaction that is no warning.
const journalGapDays = 31

const (
	msgJournalOverlapF = "%s and %s both hold transactions of %s. Export the Journal in ranges of dates that do not overlap."
	msgJournalGapF     = "No transactions from %s to %s. If a Journal file is missing, add it. If the company had no transactions then, confirm."
)

// journalFile is one Journal file of a plan: its sheet, its transactions, and
// the first and the last day of them ("" for a file with no dated one).
type journalFile struct {
	sheet       sheet
	blocks      []historyBlock
	first, last string
}

// newJournalFile reads the transactions of a Journal sheet and their range.
func newJournalFile(s sheet) journalFile {
	f := journalFile{sheet: s, blocks: readHistory(s)}
	for i := range f.blocks {
		f.blocks[i].File = s.file.Name
	}
	f.first, f.last = f.rangeIn("", "9999-12-31")
	return f
}

func (f journalFile) name() string {
	return f.sheet.file.Name
}

// joinJournals sorts the files by their first day, a file with no range
// last, two files of one first day in the order given. Two files whose ranges
// overlap are refused. A time with no transactions is never a refusal: it is
// a warning of journalGaps.
func joinJournals(files []journalFile) ([]journalFile, error) {
	sorted := append([]journalFile{}, files...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i].first, sorted[j].first
		if a == "" || b == "" {
			return a != "" && b == ""
		}
		return a < b
	})
	for i := 1; i < len(sorted); i++ {
		prev, f := sorted[i-1], sorted[i]
		if f.first != "" && prev.last != "" && f.first <= prev.last {
			return nil, fmt.Errorf(msgJournalOverlapF, prev.name(), f.name(), f.first)
		}
	}
	return sorted, nil
}

// journalGaps are the times of more than journalGapDays days with no
// transaction (spec 3.5.6), in date order: (a) from the history start to the
// first transaction, (b) between two files, (c) from the last transaction to
// the Starting date. Only the transactions from start through date count. A
// "" start has no case (a).
func journalGaps(files []journalFile, start, date string) []api.JournalGap {
	var gaps []api.JournalGap
	add := func(from, to string) {
		gaps = append(gaps, api.JournalGap{From: from, To: to, Text: fmt.Sprintf(msgJournalGapF, from, to)})
	}
	last := ""
	for _, f := range files {
		first, fileLast := f.rangeIn(start, date)
		switch {
		case first == "":
			continue
		case last == "" && start != "" && quietBetween(start, first):
			add(start, addDays(first, -1))
		case last != "" && quietBetween(last, first):
			add(addDays(last, 1), addDays(first, -1))
		}
		if fileLast > last {
			last = fileLast
		}
	}
	switch {
	case last == "" && start != "":
		add(start, date)
	case last != "" && quietBetween(last, date):
		add(addDays(last, 1), date)
	}
	return gaps
}

// rangeIn is the first and the last day of the file's transactions from start
// through date ("" start: from the first), "" for none.
func (f journalFile) rangeIn(start, date string) (first, last string) {
	for _, b := range f.blocks {
		if b.Day == "" || b.Day < start || b.Day > date {
			continue
		}
		if first == "" || b.Day < first {
			first = b.Day
		}
		if b.Day > last {
			last = b.Day
		}
	}
	return first, last
}

// quietBetween is true when later is after earlier plus journalGapDays days.
func quietBetween(earlier, later string) bool {
	return later > addDays(earlier, journalGapDays)
}

// addDays is the day n days after a YYYY-MM-DD day. Every caller passes a
// day that the reader already validated, so a bad one is a bug and panics.
func addDays(day string, n int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(fmt.Sprintf("addDays: %q is not a YYYY-MM-DD day", day))
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

// journalBlocks are the transactions of the Journal files in the joined
// order. A transaction id that a block of an earlier file has is the problem
// of the later block, as it is in one file.
func (r *run) journalBlocks() []historyBlock {
	var blocks []historyBlock
	seen := map[string]bool{}
	for i, f := range r.journals {
		for _, b := range f.blocks {
			b.Sheet = i
			if b.ID != "" && seen[b.ID] && b.Problem == "" {
				b.Problem = fmt.Sprintf(historyTwiceID, b.ID)
			}
			blocks = append(blocks, b)
		}
		for _, b := range f.blocks {
			if b.ID != "" {
				seen[b.ID] = true
			}
		}
	}
	return blocks
}

// rowFile is the file of a row of the block: its name when the run has more
// than one Journal file, else "".
func (r *run) rowFile(b historyBlock) string {
	if len(r.journals) > 1 {
		return b.File
	}
	return ""
}

// journalFiles is the list of the Journal files of the response.
func (r *run) journalFiles() []api.JournalFile {
	var out []api.JournalFile
	for _, f := range r.journals {
		out = append(out, api.JournalFile{File: f.name(), First: f.first, Last: f.last, Rows: len(f.sheet.table.Rows)})
	}
	return out
}
