package qbo

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDecodeText(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"ASCII", []byte("1003 Cash"), "1003 Cash"},
		{"UTF-8 is not decoded twice", []byte("1003 \xc2\xb7 Cash"), "1003 \xc2\xb7 Cash"},
		{"0xB7 is the middle dot", []byte{0x31, 0x30, 0x30, 0x33, 0x20, 0xB7, 0x20, 0x43}, "1003 · C"},
		{"0x80 euro", []byte{0x80}, "€"},
		{"0x85 ellipsis", []byte{0x85}, "…"},
		{"0x91 left single quote", []byte{0x91}, "‘"},
		{"0x92 right single quote", []byte{0x92}, "’"},
		{"0x93 left double quote", []byte{0x93}, "“"},
		{"0x94 right double quote", []byte{0x94}, "”"},
		{"0x96 en dash", []byte{0x96}, "–"},
		{"0x97 em dash", []byte{0x97}, "—"},
		{"0x99 trade mark", []byte{0x99}, "™"},
		{"0xE9 e acute", []byte{0xE9}, "é"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := string(decodeText(c.in)); got != c.want {
				t.Errorf("decodeText(% x) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// The 27 defined bytes of 0x80 to 0x9F are never U+FFFD and never the byte's
// own code point (as Latin-1 would give); the five undefined bytes are U+FFFD.
func TestDecodeText_ControlRange(t *testing.T) {
	undefined := map[byte]bool{0x81: true, 0x8D: true, 0x8F: true, 0x90: true, 0x9D: true}
	defined := 0
	for b := 0x80; b <= 0x9F; b++ {
		got, _ := utf8.DecodeRune(decodeText([]byte{byte(b)}))
		if undefined[byte(b)] {
			if got != utf8.RuneError {
				t.Errorf("byte 0x%02X = %q, want U+FFFD", b, got)
			}
			continue
		}
		defined++
		if got == utf8.RuneError || got == rune(b) {
			t.Errorf("byte 0x%02X = %q, want its Windows-1252 character", b, got)
		}
	}
	if defined != 27 {
		t.Errorf("%d defined bytes, want 27", defined)
	}
}

func TestDecodeText_UpperLatin1(t *testing.T) {
	for b := 0xA0; b <= 0xFF; b++ {
		got, size := utf8.DecodeRune(decodeText([]byte{byte(b)}))
		if got != rune(b) {
			t.Errorf("byte 0x%02X = %q, want U+%04X", b, got, b)
		}
		if size != len(string(rune(b))) {
			t.Errorf("byte 0x%02X gave extra bytes", b)
		}
	}
}

func TestReadGrid_Windows1252CSV(t *testing.T) {
	grid, err := readGrid(fileBytes(t, testDesktopDir, "desktop-trial-balance-cash.csv"))
	if err != nil {
		t.Fatalf("readGrid: %v", err)
	}
	if len(grid) != 124 {
		t.Errorf("%d rows, want 124", len(grid))
	}
	middleDot := false
	for r, row := range grid {
		for _, cell := range row {
			if strings.ContainsRune(cell, utf8.RuneError) {
				t.Fatalf("row %d: U+FFFD in %q", r+1, cell)
			}
		}
		if len(row) > 0 && strings.Contains(row[0], "·") {
			middleDot = true
		}
	}
	if !middleDot {
		t.Error("no first cell has the middle dot")
	}
}

func TestReadGrid_NULIsNotATable(t *testing.T) {
	_, err := readGrid([]byte("a,b\x00\xb7,c\r\n1,2,3\r\n"))
	var problem fileProblem
	if !errors.As(err, &problem) || string(problem) != ProblemNotTable {
		t.Errorf("err = %v, want ProblemNotTable", err)
	}
}
