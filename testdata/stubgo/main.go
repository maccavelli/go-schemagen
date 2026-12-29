// Command stubgo is a stand-in for the `go` command in the scripts' tests. It is test tooling only:
// it lives under testdata/, which the go tool ignores, so it is in no package of the module.
//
// The script tests compile it once per run with the real go build (see scripts/testsupport.py), copy
// the binary under the name a case needs, and write a file named like the copy plus ".cfg":
//
//	line 1: the version `go env GOVERSION` reports, for example go1.27.5
//	line 2 (optional): "need-gotoolchain-local": report go0.0.0 unless GOTOOLCHAIN is set to local
//
// Only `go env GOVERSION` is answered; any other arguments exit 2. The one environment variable it
// reads is GOTOOLCHAIN, and only when line 2 asks for it. A copy whose line 1 is "noop" does nothing
// and exits 0 whatever its arguments: a generator that writes no file, for parity.py's tests. A copy whose
// line 1 is "record" (output's tests) logs its argv to the file line 3 names, copies the -overlay file to
// the path line 4 names, and exits 0.
package main

import (
	"fmt"
	"os"
	"strings"
)

// record is the "record" mode (0005-PLAN, EH2): it appends the full argv, one line, to the log file line 3
// names, and when -overlay <path> is among the arguments copies that file to the path line 4 names, then
// exits 0 whatever the arguments. A caller that removes its overlay before returning (output.Check) leaves
// the test its evidence this way.
func record(lines []string) {
	if len(lines) < 4 {
		fmt.Fprintln(os.Stderr, "stubgo: record mode needs cfg lines 3 (log) and 4 (overlay evidence)")
		os.Exit(2)
	}
	log, err := os.OpenFile(lines[2], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stubgo: %v\n", err)
		os.Exit(2)
	}
	_, err = fmt.Fprintln(log, strings.Join(os.Args[1:], " "))
	if cerr := log.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "stubgo: %v\n", err)
		os.Exit(2)
	}
	for i, a := range os.Args {
		if a != "-overlay" || i+1 >= len(os.Args) {
			continue
		}
		b, err := os.ReadFile(os.Args[i+1])
		if err == nil {
			err = os.WriteFile(lines[3], b, 0o600)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "stubgo: %v\n", err)
			os.Exit(2)
		}
	}
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stubgo: %v\n", err)
		os.Exit(2)
	}
	data, err := os.ReadFile(exe + ".cfg")
	if err != nil {
		fmt.Fprintf(os.Stderr, "stubgo: %v\n", err)
		os.Exit(2)
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
	if lines[0] == "noop" {
		return
	}
	if lines[0] == "record" {
		record(lines)
		return
	}
	if len(os.Args) != 3 || os.Args[1] != "env" || os.Args[2] != "GOVERSION" {
		fmt.Fprintf(os.Stderr, "stubgo: only `env GOVERSION` is supported, got %q\n", os.Args[1:])
		os.Exit(2)
	}
	version := lines[0]
	if len(lines) > 1 && lines[1] == "need-gotoolchain-local" && os.Getenv("GOTOOLCHAIN") != "local" {
		version = "go0.0.0"
	}
	fmt.Println(version)
}
