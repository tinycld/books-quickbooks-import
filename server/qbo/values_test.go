package qbo

import "testing"

// The cell readers every planner uses (spec "Files": an amount reads with or
// without a currency sign and thousands separators, and with a minus sign or
// parentheses as negative).

func TestParseCents(t *testing.T) {
	for _, c := range []struct {
		text  string
		cents int64
		ok    bool
	}{
		{"1,201.00", 120100, true},
		{"$41,421.60", 4142160, true},
		{"-5.5", -550, true},
		{"(1,000.00)", -100000, true},
		// An .xlsx number cell holds a float; it rounds to cents.
		{"5281.5199999999995", 528152, true},
		// Half a cent rounds away from zero.
		{"1.005", 101, true},
		{"", 0, false},
		{"abc", 0, false},
		// A comma is only a thousands separator between groups of three
		// digits of the integer part.
		{"1,234,567.89", 123456789, true},
		{"1,2,3", 0, false},
		{"12,34.00", 0, false},
	} {
		cents, ok := ParseCents(c.text)
		if ok != c.ok {
			t.Errorf("ParseCents(%q) ok = %v, want %v", c.text, ok, c.ok)
			continue
		}
		if ok && cents != c.cents {
			t.Errorf("ParseCents(%q) = %d, want %d", c.text, cents, c.cents)
		}
	}
}

func TestParseQuantity(t *testing.T) {
	for _, c := range []struct {
		text     string
		value    float64
		decimals int
	}{
		{"2.50", 2.5, 1},
		{"1.234", 1.234, 3},
		{"-3", -3, 0},
	} {
		value, decimals, ok := ParseQuantity(c.text)
		if !ok {
			t.Errorf("ParseQuantity(%q) is not ok", c.text)
			continue
		}
		if value != c.value || decimals != c.decimals {
			t.Errorf("ParseQuantity(%q) = %v with %d decimals, want %v with %d", c.text, value, decimals, c.value, c.decimals)
		}
	}
}

func TestParseDay(t *testing.T) {
	for _, c := range []struct {
		text, format, day string
		ok                bool
	}{
		{"11/01/2026", "M/D/YYYY", "2026-11-01", true},
		{"01/11/2026", "D/M/YYYY", "2026-11-01", true},
		{"2026-11-01", "YYYY-MM-DD", "2026-11-01", true},
		{"13/40/2026", "M/D/YYYY", "", false},
		{"01/01/1899", "M/D/YYYY", "", false},
	} {
		day, ok := ParseDay(c.text, c.format)
		if ok != c.ok {
			t.Errorf("ParseDay(%q, %q) ok = %v, want %v", c.text, c.format, ok, c.ok)
			continue
		}
		if ok && day != c.day {
			t.Errorf("ParseDay(%q, %q) = %q, want %q", c.text, c.format, day, c.day)
		}
	}
}

func TestSuggestDateFormat(t *testing.T) {
	for _, c := range []struct {
		values []string
		format string
	}{
		{[]string{"25/12/2026"}, "D/M/YYYY"},
		{[]string{"2026-12-25"}, "YYYY-MM-DD"},
		{[]string{"11/01/2026"}, "M/D/YYYY"},
	} {
		if got := SuggestDateFormat(c.values); got != c.format {
			t.Errorf("SuggestDateFormat(%q) = %q, want %q", c.values, got, c.format)
		}
	}
}

func TestFold(t *testing.T) {
	if got := Fold("  Account   NAME \t"); got != "account name" {
		t.Errorf("Fold = %q, want %q", got, "account name")
	}
}
