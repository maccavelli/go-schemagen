package schemagen_test

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// pluginDir is the one directory of the module whose files may name a
// protocol: the test-only plug-in copies and their parity command.
const pluginDir = "internal/parity"

// termsFile lists the protocol terms, one per line.
const termsFile = "testdata/protocol-terms.txt"

// wordPrefix marks a term matched as a whole word of a line, not as a
// substring.
const wordPrefix = "word:"

// term is one protocol term of termsFile: text, lower-cased, and whether it
// must be a whole word of the line.
type term struct {
	text string
	word bool
}

// String is the term as termsFile writes it.
func (t term) String() string {
	if t.word {
		return wordPrefix + t.text
	}
	return t.text
}

// in reports whether line holds t: as a substring with case folded, or, for
// a word rule, as one of lineWords(line).
func (t term) in(line string, words []string) bool {
	if t.word {
		return slices.Contains(words, t.text)
	}
	return strings.Contains(strings.ToLower(line), t.text)
}

// lineWords returns the words of line, lower-cased: line is split at every
// character that is not a letter or digit, at a change between a letter and
// a digit, and at a change from a lower-case to an upper-case letter, so
// "GetItem" gives "get" and "item", and "float32" gives "float" and "32".
func lineWords(line string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	var prev rune
	for _, r := range line {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case len(cur) > 0 && (unicode.IsDigit(r) != unicode.IsDigit(prev) || unicode.IsLower(prev) && unicode.IsUpper(r)):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
		prev = r
	}
	flush()
	return words
}

// readTerms reads the terms of termsFile, lower-cased, without comments and
// blank lines.
func readTerms(t *testing.T) []term {
	t.Helper()
	b, err := os.ReadFile(termsFile)
	if err != nil {
		t.Fatal(err)
	}
	var terms []term
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		text, word := strings.CutPrefix(line, wordPrefix)
		if text == "" {
			t.Fatalf("%s: %q names no term", termsFile, line)
		}
		terms = append(terms, term{text: strings.ToLower(text), word: word})
	}
	if len(terms) == 0 {
		t.Fatalf("%s lists no term", termsFile)
	}
	return terms
}

// TestEngineHasNoProtocol reads every Go file of the module outside
// internal/parity, test files and test data included, and fails on each
// line that holds a term of termsFile, matched as a substring with case
// folded, or as a whole word for a term written word:<term>, naming the
// file, the line and the term: the engine holds no protocol (row S47 of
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
			line := sc.Text()
			words := lineWords(line)
			for _, term := range terms {
				if term.in(line, words) {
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

// rulesFile holds the cases of TestTermRules. They are not in a Go file,
// which the sweep would read.
const rulesFile = "testdata/term-rules.txt"

// TestTermRules pins how a term matches a line (row S47, as amended
// 2026-12-26): a substring term with case folded; a word term as a whole
// word, words split at non-alphanumerics, letter-digit changes and
// lower-to-upper changes. Each case of rulesFile is "match" or "no", a term
// as termsFile writes it, and a line, separated by tabs.
func TestTermRules(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(rulesFile)
	if err != nil {
		t.Fatal(err)
	}
	cases := 0
	for n, line := range slices.Collect(strings.Lines(string(b))) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 || fields[0] != "match" && fields[0] != "no" {
			t.Errorf("%s:%d: want match or no, a term and a line, tab-separated: %q", rulesFile, n+1, line)
			continue
		}
		text, word := strings.CutPrefix(fields[1], wordPrefix)
		tm := term{text: strings.ToLower(text), word: word}
		cases++
		if got, want := tm.in(fields[2], lineWords(fields[2])), fields[0] == "match"; got != want {
			t.Errorf("%s:%d: %s in %q = %v, want %v (words %q)", rulesFile, n+1, tm, fields[2], got, want, lineWords(fields[2]))
		}
	}
	if cases == 0 {
		t.Fatalf("%s holds no case", rulesFile)
	}
}
