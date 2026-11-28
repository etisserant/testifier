package cmptaken

import (
	"testing"

	cmp "example.com/other"
)

var _ = cmp.Use

func do() error { return nil }

func taken(t *testing.T, n *int) {
	err := do()
	// want +1 `not rewritten: its message dereferences a pointer`
	if err != nil {
		t.Fatalf("after %d: %v", *n, err)
	}
}
