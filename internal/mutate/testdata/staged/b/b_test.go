package b

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/s/a"
)

// mark records that this package's tests ran, in the directory
// MUTATE_MARKERS names; the fixture's own runs set it for mutants only.
func mark(t *testing.T) {
	t.Helper()
	if dir := os.Getenv("MUTATE_MARKERS"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "b"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestB(t *testing.T) {
	mark(t)
	if Small(10) {
		t.Fatal("Small(10)")
	}
	n := 0
	for i := 0; i != 5; i = a.Next(i) {
		n++
	}
	if n != 5 {
		t.Fatal(n)
	}
}
