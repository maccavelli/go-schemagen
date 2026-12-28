package c_test

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/s/b"
	"example.com/s/c"
)

func TestC(t *testing.T) {
	if dir := os.Getenv("MUTATE_MARKERS"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "c"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if c.Name != "c" || b.Small(20) {
		t.Fatal(c.Name)
	}
}
