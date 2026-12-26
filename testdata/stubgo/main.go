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
// and exits 0 whatever its arguments: a generator that writes no file, for parity.py's tests.
package main

import (
	"fmt"
	"os"
	"strings"
)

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
