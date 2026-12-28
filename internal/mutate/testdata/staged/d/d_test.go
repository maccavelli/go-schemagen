package d

import (
	"os"
	"path/filepath"
	"testing"
)

func TestD(t *testing.T) {
	if dir := os.Getenv("MUTATE_MARKERS"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "d"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if Below(0) {
		t.Fatal("Below(0)")
	}
}
