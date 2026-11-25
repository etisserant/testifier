package elses

import (
	"errors"
	"testing"
)

var errSentinel = errors.New("sentinel")

func do() error         { return nil }
func get() (int, error) { return 0, nil }

// What the else branch holds follows the assertion.
func blocks(t *testing.T) {
	err := do()
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	} else {
		t.Log("fine")
	}

	// want +1 `error guard should use require\.NoError$`
	if err := do(); err != nil {
		t.Fatalf("writing: %v", err)
	} else { // nothing was lost
		t.Log("written")
		// and this is kept
	}

	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	} else {
	}

	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatal("expected an error")
	} else {
		if err.Error() != "sentinel" {
			t.Fatalf("unexpected: %v", err)
		}

		t.Log(`a raw string
	keeps its indentation`)
	}
}

func chains(t *testing.T) {
	err := do()
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatal("expected an error")
	} else if !errors.Is(err, errSentinel) {
		t.Fatalf("unexpected: %v", err)
	}

	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatal("expected an error")
	} else if errors.Is(err, errSentinel) {
		t.Log("sentinel")
	} else {
		t.Log("other")
	}
}

// The else branch goes on using what the init statement declares.
func inits(t *testing.T) {
	// want +1 `error guard should use require\.Error$`
	if err := do(); err == nil {
		t.Fatal("expected an error")
	} else if !errors.Is(err, errSentinel) {
		t.Fatalf("unexpected: %v", err)
	}

	// want +1 `error guard should use require\.Error; rewritten by the fix of the guard on line \d+, which declares its variable$`
	if err := do(); err == nil {
		t.Fatal("expected an error")
	} else {
		t.Log(err)
	}

	// want +1 `error guard should use require\.Error$`
	if n, failure := get(); failure == nil {
		t.Fatalf("expected an error, got %d", n)
	} else if !errors.Is(failure, errSentinel) {
		t.Fatalf("unexpected: %v after %d", failure, n)
	}
}

// Guards in an else block are rewritten in the same run.
func nested(t *testing.T) {
	err := do()
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	} else {
		// want +1 `error guard should use require\.NoError$`
		if err := do(); err != nil {
			t.Fatal(err)
		}
		// The block is gone by then, and its enclosing scope was not
		// checked for n.
		// want +1 `not rewritten: its init statement declares names already in use`
		if n, failure := get(); failure != nil {
			t.Fatalf("after %d: %v", n, failure)
		}
	}
}
