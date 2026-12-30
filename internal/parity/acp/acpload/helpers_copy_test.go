package acpload

import (
	"context"
	"slices"

	"github.com/maccavelli/go-schemagen/load"
)

func schemaParse(b []byte) error {
	_, err := load.ParseSchema(context.Background(), b, Extensions)
	return err
}

// diff returns the keys of a that b lacks, sorted.
func diff(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}
