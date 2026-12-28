package y

import (
	"os"
	"path/filepath"
	"testing"
)

func TestY(t *testing.T) {
	if dir := os.Getenv("MUTATE_MARKERS"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "y"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !Positive(1) {
		t.Fatal("Positive(1)")
	}
}
