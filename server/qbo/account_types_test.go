package qbo

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"testing"
)

// The package keeps a copy of the Books table of account types and detail
// types (it imports no Books code). The copy must not drift from Books.
func TestAccountTypes_EqualBooks(t *testing.T) {
	books, err := os.ReadFile("../../../books/server/account_types.json")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("Books is not in the workspace")
	}
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile("account_types.json")
	if err != nil {
		t.Fatalf("read account_types.json: %v", err)
	}
	if !bytes.Equal(copied, books) {
		t.Error("account_types.json differs from ../books/server/account_types.json: copy it again")
	}
}
