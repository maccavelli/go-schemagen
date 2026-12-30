package acpmodel

import (
	"context"
	"strings"
	"testing"
)

// Shapes the committed schema does not use, found by the mutation run of
// 0011-PLAN-engine-tests.md, step 9. Each test names what it pins.

// TestMethodNameCollisionNamesInterface requires two methods that become one
// Go name on an interface to be refused naming that interface.
func TestMethodNameCollisionNamesInterface(t *testing.T) {
	t.Parallel()
	p := testProtocol()
	p.Methods[2].GoName = "Prompt"
	_, err := Build(context.Background(), Input{Meta: protocolMeta(), Schema: schemaOf(t, protocolDefs), Protocol: p})
	if err == nil || !strings.Contains(err.Error(), "interface Agent:") || !strings.Contains(err.Error(), "both become Prompt") {
		t.Errorf("error %v, want interface Agent and both become Prompt", err)
	}
}
