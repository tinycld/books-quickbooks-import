package qbo

import (
	"fmt"
	"reflect"
	"testing"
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
