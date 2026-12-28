package x

import (
	"net"
	"os"
	"strings"
	"testing"
)

// TestReady connects, under Ready's mutant, to the address the module's file
// addr holds, which tells the test that ran the mutant it started, and
// blocks until that test closes the connection.
func TestReady(t *testing.T) {
	if !Ready(0) {
		return
	}
	addr, err := os.ReadFile("../addr")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("tcp", strings.TrimSpace(string(addr)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Read(make([]byte, 1))
}
