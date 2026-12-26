package schemagen_test

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pluginDir is the one directory of the module whose files may name a
// protocol: the test-only plug-in copies and their parity command.
const pluginDir = "internal/parity"

// termsFile lists the protocol terms, one per line.
const termsFile = "testdata/protocol-terms.txt"

// readTerms reads the terms of termsFile, lower-cased, without comments and
// blank lines.
func readTerms(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(termsFile)
	if err != nil {
		t.Fatal(err)
	}
	var terms []string
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		terms = append(terms, strings.ToLower(line))
	}
	if len(terms) == 0 {
		t.Fatalf("%s lists no term", termsFile)
	}
	return terms
}

// TestEngineHasNoProtocol reads every Go file of the module outside
// internal/parity, test files and test data included, and fails on each
// line that holds a term of termsFile, matched as a substring with case
// folded, naming the file, the line and the term: the engine holds no
// protocol (row S47 of
// docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md, as amended
// 2026-12-26).
func TestEngineHasNoProtocol(t *testing.T) {
	t.Parallel()
	terms := readTerms(t)
	files := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		slashed := filepath.ToSlash(path)
		if d.IsDir() {
			if slashed == pluginDir || slashed == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		files++
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for n := 1; sc.Scan(); n++ {
			line := strings.ToLower(sc.Text())
			for _, term := range terms {
				if strings.Contains(line, term) {
					t.Errorf("%s:%d: holds the protocol term %q", slashed, n, term)
				}
			}
		}
		return sc.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 50 {
		t.Fatalf("swept %d Go files, want every file of the engine", files)
	}
}
