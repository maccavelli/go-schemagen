// Command stubgo is a stand-in for the `go` command in the scripts' tests. It is test tooling only:
// it lives under testdata/, which the go tool ignores, so it is in no package of the module.
//
// The script tests compile it once per run with the real go build (see scripts/testsupport.py), copy
// the binary under the name a case needs, and write a file named like the copy plus ".cfg":
//
//	line 1: the version `go env GOVERSION` reports, for example go1.27.5
//	line 2 (optional): "need-gotoolchain-local": report go0.0.0 unless GOTOOLCHAIN is set to local
//
// Only `go env GOVERSION` is answered; any other arguments exit 2. A copy whose line 1 is "noop" does
// nothing and exits 0 whatever its arguments: a generator that writes no file, for parity.py's tests. A
// copy whose line 1 is "record" (output's tests) logs its argv to the file line 3 names, copies the
// -overlay file to the path line 4 names, and exits 0. A copy whose line 1 is "helper" (output's tests)
// starts a second copy of itself, the helper, which inherits its output, and waits for it: the helper
// connects to the address line 4 names, presents the one-time token of line 5, and lives until the file line 3
// names exists.
//
// It reads three environment variables: GOTOOLCHAIN, only when line 2 asks for it, and STUBGO_HOLD and
// STUBGO_TOKEN, the address and the token by which the helper mode tells the second copy that it is the
// helper and what to present.
package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

// holdEnv marks the helper: its value is the test's address.
const holdEnv = "STUBGO_HOLD"

// tokenEnv holds the token the helper presents to the test.
const tokenEnv = "STUBGO_TOKEN"

// startHelper is the "helper" mode (0005-PLAN, EH4): it runs a copy of this binary as the helper, on this
// process's output, so the helper holds the pipes the caller reads, and waits for it. The caller's
// cancellation kills this process, not the helper.
func startHelper(exe string, lines []string) {
	if len(lines) < 5 {
		fmt.Fprintln(os.Stderr, "stubgo: helper mode needs cfg lines 3 (release), 4 (address) and 5 (token)")
		os.Exit(2)
	}
	cmd := exec.Command(exe, lines[2])
	cmd.Env = append(os.Environ(), holdEnv+"="+lines[3], tokenEnv+"="+lines[4])
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "stubgo: helper: %v\n", err)
		os.Exit(2)
	}
}

// hold is the helper: it sends its token and process ID to addr, answers each line it is sent with "alive", and
// exits when the release file exists, or when the connection ends, so it never outlives the test.
func hold(addr, release string) {
	conn, err := net.Dial("tcp", addr)
	if err == nil {
		_, err = fmt.Fprintln(conn, os.Getenv(tokenEnv), os.Getpid())
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "stubgo: %v\n", err)
		os.Exit(2)
	}
	go func() {
		for in := bufio.NewScanner(conn); in.Scan(); {
			_, _ = io.WriteString(conn, "alive\n")
		}
		os.Exit(0)
	}()
	for {
		if _, err := os.Stat(release); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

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
	if addr := os.Getenv(holdEnv); addr != "" && len(os.Args) == 2 {
		hold(addr, os.Args[1])
		return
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
	if lines[0] == "helper" {
		startHelper(exe, lines)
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
