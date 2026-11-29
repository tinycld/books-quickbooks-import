package qbo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The date formats of a date column.
const (
	FormatMDY = "M/D/YYYY"
	FormatDMY = "D/M/YYYY"
	FormatISO = "YYYY-MM-DD"
)

// minYear is the first year a day may have (the Books date rule).
const minYear = 1900

// maxIntegerDigits bounds an amount or a quantity so cents stay in an int64.
const maxIntegerDigits = 15

var (
	decimalPattern   = regexp.MustCompile(`^(\d*)(?:\.(\d*))?$`)
	thousandsPattern = regexp.MustCompile(`^\d{1,3}(?:,\d{3})+$`)
	slashDay         = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})$`)
	isoDay           = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
)

// Fold is the form headings and names are compared in: trimmed, lower case,
// each run of white space one space.
func Fold(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(text)), " ")
}

// unsigned drops the currency sign, spaces and thousands commas of a number,
// and answers its sign: a leading minus or a pair of parentheses is negative.
func unsigned(text string) (string, bool) {
	s := strings.TrimSpace(text)
	negative := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		negative = true
		s = s[1 : len(s)-1]
	}
	s = strings.NewReplacer("$", "", " ", "").Replace(s)
	if strings.HasPrefix(s, "-") {
		if negative {
			return "", false
		}
		negative = true
		s = s[1:]
	}
	return withoutThousands(s), negative
}

// withoutThousands drops the thousands commas of the integer part. A comma
// anywhere else (1,2,3 or 12,34.00) leaves the text as it is, so it does not
// read as a number.
func withoutThousands(s string) string {
	whole, fraction, dotted := strings.Cut(s, ".")
	if !thousandsPattern.MatchString(whole) {
		return s
	}
	whole = strings.ReplaceAll(whole, ",", "")
	if !dotted {
		return whole
	}
	return whole + "." + fraction
}

// splitDecimal answers the integer and fraction digits of an unsigned number.
func splitDecimal(s string) (whole, fraction string, ok bool) {
	m := decimalPattern.FindStringSubmatch(s)
	if m == nil || m[1]+m[2] == "" || len(m[1]) > maxIntegerDigits {
		return "", "", false
	}
	return "0" + m[1], m[2], true
}

// ParseCents reads an amount as integer cents, rounded half away from zero.
// It works on the decimal text, not a float, so 1.005 is 101 cents.
func ParseCents(text string) (int64, bool) {
	s, negative := unsigned(text)
	whole, fraction, ok := splitDecimal(s)
	if !ok {
		return 0, false
	}
	fraction += "000"
	cents, err := strconv.ParseInt(whole+fraction[:2], 10, 64)
	if err != nil {
		return 0, false
	}
	if fraction[2] >= '5' {
		cents++
	}
	if negative {
		cents = -cents
	}
	return cents, true
}

// ParseQuantity reads a quantity and answers its count of decimals, without
// trailing zeros (2.50 has 1).
func ParseQuantity(text string) (float64, int, bool) {
	s, negative := unsigned(text)
	whole, fraction, ok := splitDecimal(s)
	if !ok {
		return 0, 0, false
	}
	fraction = strings.TrimRight(fraction, "0")
	value, err := strconv.ParseFloat(whole+"."+fraction+"0", 64)
	if err != nil {
		return 0, 0, false
	}
	if negative {
		value = -value
	}
	return value, len(fraction), true
}

// ParseDay reads a day in the format and answers it as YYYY-MM-DD. A day in
// YYYY-MM-DD reads in every format, because the reader writes an Excel date
// cell in that form.
func ParseDay(text, format string) (string, bool) {
	s := strings.TrimSpace(text)
	var year, month, day int
	if m := isoDay.FindStringSubmatch(s); m != nil {
		year, month, day = atoi(m[1]), atoi(m[2]), atoi(m[3])
	} else if m := slashDay.FindStringSubmatch(s); m != nil {
		switch format {
		case FormatMDY:
			month, day = atoi(m[1]), atoi(m[2])
		case FormatDMY:
			day, month = atoi(m[1]), atoi(m[2])
		default:
			return "", false
		}
		year = atoi(m[3])
	} else {
		return "", false
	}
	return isoOf(year, month, day)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// isoOf answers the day as YYYY-MM-DD when it is a real day of year 1900 or
// later.
func isoOf(year, month, day int) (string, bool) {
	if year < minYear {
		return "", false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return "", false
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, month, day), true
}

// SuggestDateFormat answers the format the values of a date column are in:
// D/M/YYYY when a first part is above 12, M/D/YYYY when a second part is,
// YYYY-MM-DD when every value has that form, and else M/D/YYYY, the form of a
// US QuickBooks export.
func SuggestDateFormat(values []string) string {
	slashes, isos := 0, 0
	for _, v := range values {
		s := strings.TrimSpace(v)
		if isoDay.MatchString(s) {
			isos++
			continue
		}
		m := slashDay.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		slashes++
		if atoi(m[1]) > 12 {
			return FormatDMY
		}
		if atoi(m[2]) > 12 {
			return FormatMDY
		}
	}
	if slashes == 0 && isos > 0 {
		return FormatISO
	}
	return FormatMDY
}

// asOfLayouts are the forms of the day in a report title "As of Nov 29, 2026".
var asOfLayouts = []string{"Jan 2, 2006", "January 2, 2006"}

// parseAsOf reads the day of a title row "As of <day>".
func parseAsOf(text string) (string, bool) {
	s := strings.TrimSpace(text)
	const prefix = "As of "
	if !strings.HasPrefix(s, prefix) {
		return "", false
	}
	rest := strings.TrimSpace(s[len(prefix):])
	for _, layout := range asOfLayouts {
		if t, err := time.Parse(layout, rest); err == nil {
			return isoOf(t.Year(), int(t.Month()), t.Day())
		}
	}
	return "", false
}
