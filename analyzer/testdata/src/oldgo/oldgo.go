//go:build go1.21

package oldgo

import (
	"testing"
)

func do() error { return nil }

// Before Go 1.22 there is no cmp.Or.
func typed(t *testing.T, n *int, s *string) {
	err := do()
	// want +1 `not rewritten: its message dereferences a pointer`
	if err != nil {
		t.Fatalf("after %d for %s: %v", *n, *s, err)
	}
}
