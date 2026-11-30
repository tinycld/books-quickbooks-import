package qbo

import "sort"

// settleLine is one receivable or payable line that may settle, or be
// settled by, a line of the other side.
type settleLine struct {
	key      string // the group: kind of account and party id
	entry    string // the transaction: two lines with one entry never pair
	id       string
	day      string // ISO
	order    int    // place of the transaction in the file
	position int    // place of the line
	debit    bool
	stored   bool  // Books holds the line: it cannot settle anything new
	amount   int64 // above 0
	open     int64 // what the line offers: amount for a new line, what is left for a stored one
}

// settlePair is one settlement: indexes into the input of matchSettles.
type settlePair struct {
	settler, target int
	amount          int64
}

// matchSettles pairs the lines of each key: a line settles the older lines of
// the other side, the exact amount first, then oldest first. A line that offers
// more than one target takes is split across several targets. It does not
// change its input.
func matchSettles(lines []settleLine) []settlePair {
	order := make([]int, len(lines))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		x, y := lines[order[a]], lines[order[b]]
		if x.key != y.key {
			return x.key < y.key
		}
		if x.day != y.day {
			return x.day < y.day
		}
		if x.order != y.order {
			return x.order < y.order
		}
		return x.position < y.position
	})

	left := make([]int64, len(lines))
	for i, l := range lines {
		left[i] = l.open
	}
	pairs := []settlePair{}
	groupStart := 0
	for at, cur := range order {
		if lines[cur].key != lines[order[groupStart]].key {
			groupStart = at
		}
		if left[cur] <= 0 {
			continue
		}
		pairs = pairLine(lines, left, order[groupStart:at], cur, pairs)
	}
	return pairs
}

// pairLine settles the current line against the earlier lines of its group.
func pairLine(lines []settleLine, left []int64, earlier []int, cur int, pairs []settlePair) []settlePair {
	var candidates []int
	for _, c := range earlier {
		if canPair(lines[cur], lines[c]) && left[c] > 0 {
			candidates = append(candidates, c)
		}
	}
	for _, c := range candidates {
		if left[c] == left[cur] {
			return append(pairs, settleAmount(lines, left, cur, c, left[c]))
		}
	}
	for _, c := range candidates {
		if left[cur] <= 0 {
			break
		}
		pairs = append(pairs, settleAmount(lines, left, cur, c, min(left[cur], left[c])))
	}
	return pairs
}

func canPair(cur, other settleLine) bool {
	return cur.debit != other.debit && cur.entry != other.entry && !(cur.stored && other.stored)
}

// settleAmount lowers both lines' open amounts by the amount and returns the
// pair. The current line settles, unless it is stored: then the new candidate
// settles it.
func settleAmount(lines []settleLine, left []int64, cur, cand int, amount int64) settlePair {
	left[cur] -= amount
	left[cand] -= amount
	if lines[cur].stored {
		return settlePair{settler: cand, target: cur, amount: amount}
	}
	return settlePair{settler: cur, target: cand, amount: amount}
}
