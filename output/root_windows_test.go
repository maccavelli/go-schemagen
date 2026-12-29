package output

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/maccavelli/go-schemagen/emit"
)

// TestRootPreflightJunction requires a Windows junction, which Lstat reports as
// ModeIrregular and not as a symbolic link (Go 1.23 and later), to be refused as
// a link wherever a directory or file of the layout is expected (row C2 of
// 0005-MADR-public-engine-fidelity-confinement-and-bounds.md). A junction
// needs no privilege, so this runs on every Windows host.
func TestRootPreflightJunction(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"real/keep.txt": "x", "hand.go": stub})
	junction := filepath.Join(dir, "inner")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, filepath.Join(dir, "real")).CombinedOutput(); err != nil {
		t.Skipf("cannot make a junction here: %v: %s", err, out)
	}
	info, err := os.Lstat(junction)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeIrregular == 0 {
		t.Fatalf("Lstat of a junction reports mode %v, want ModeIrregular", info.Mode())
	}
	refusedEntry(t, dir, []emit.File{gen("", "types_gen.go")}, layoutOf("", "inner"), unsafeMsg("inner", "is a reparse point or other irregular file"))
}
