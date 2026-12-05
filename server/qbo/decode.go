package qbo

import (
	"unicode/utf8"
)

// windows1252High is the character of each byte 0x80 to 0x9F in Windows-1252.
// The five undefined bytes (0x81, 0x8D, 0x8F, 0x90, 0x9D) are U+FFFD. Every
// other byte of 0xA0 to 0xFF is the code point of the same value (as in
// Latin-1). The module has no golang.org/x/text, so the table is the
// package's own.
var windows1252High = [32]rune{
	'€', utf8.RuneError, '‚', 'ƒ', '„', '…', '†', '‡',
	'ˆ', '‰', 'Š', '‹', 'Œ', utf8.RuneError, 'Ž', utf8.RuneError,
	utf8.RuneError, '‘', '’', '“', '”', '•', '–', '—',
	'˜', '™', 'š', '›', 'œ', utf8.RuneError, 'ž', 'Ÿ',
}

// decodeText is the text as UTF-8. Text that is valid UTF-8 comes back as it
// is, so a UTF-8 file is never decoded twice; any other text is Windows-1252,
// the encoding of the QuickBooks Desktop exports.
func decodeText(data []byte) []byte {
	if utf8.Valid(data) {
		return data
	}
	out := make([]byte, 0, len(data)+len(data)/8)
	for _, b := range data {
		switch {
		case b < 0x80:
			out = append(out, b)
		case b < 0xA0:
			out = utf8.AppendRune(out, windows1252High[b-0x80])
		default:
			out = utf8.AppendRune(out, rune(b))
		}
	}
	return out
}
