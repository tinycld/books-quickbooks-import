package qbo

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// The golden files of the reader and the planner: `go test ./qbo -update`
// rewrites them from the answers.

var updateGolden = flag.Bool("update", false, "rewrite testdata/golden from the answers of Inspect and Plan")

// testGolden compares value, as indented JSON, with testdata/golden/<name>, or
// writes it there with -update.
func testGolden(t *testing.T, name string, value any) {
	t.Helper()
	answer, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	answer = append(answer, '\n')
	golden := filepath.Join("testdata", "golden", name)
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, answer, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read %s (make it with -update): %v", golden, err)
	}
	if !bytes.Equal(answer, want) {
		t.Errorf("the answer differs from %s:\n got: %s\nwant: %s", golden, answer, want)
	}
}
