package a

import (
	"os"
	"path/filepath"
	"testing"
)

// mark records that this package's tests ran, in the directory
// MUTATE_MARKERS names; the fixture's own runs set it for mutants only.
func mark(t *testing.T) {
	t.Helper()
	if dir := os.Getenv("MUTATE_MARKERS"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "a"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestA(t *testing.T) {
	mark(t)
	if Pos(0) {
		t.Fatal("Pos(0)")
	}
	if Next(1) != 2 {
		t.Fatal("Next(1)")
	}
	if Spin(3) != 0 {
		t.Fatal("Spin(3)")
	}
	if Clamp(-1) != 0 {
		t.Fatal("Clamp(-1)")
	}
}
