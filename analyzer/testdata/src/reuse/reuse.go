package reuse

import (
	"testing"
)

func do() error         { return nil }
func get() (int, error) { return 0, nil }

// The init statement assigns to the err of the enclosing function when
// that err is set again before anything reads it.
func assigned(t *testing.T, items []int) {
	n, err := get()
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	}

	// want +1 `error guard should use require\.NoError$`
	if _, err := get(); err != nil {
		t.Fatal(err)
	}
	n, err = get()
	t.Log(n, err)

	// Set again by a declaration that has a new variable.
	// want +1 `error guard should use require\.Error$`
	if _, err := get(); err == nil {
		t.Fatal("expected an error")
	}
	m, err := get()
	t.Log(m, err)

	for range items {
		// want +1 `error guard should use require\.NoError$`
		if _, err := get(); err != nil {
			t.Fatalf("in loop: %v", err)
		}
	}

	for range items {
		// Declared again by the next iteration.
		k, err := get()
		// want +1 `error guard should use require\.NoError$`
		if err != nil {
			t.Fatal(err)
		}
		// want +1 `error guard should use require\.NoError$`
		if _, err := get(); err != nil {
			t.Fatal(err)
		}
		t.Log(k)
	}

	// Not read until the function returns.
	// want +1 `error guard should use require\.NoError$`
	if _, _, err := get3(); err != nil {
		t.Fatal(err)
	}
}

func get3() (int, int, error) { return 0, 0, nil }

// A short variable declaration with a new variable assigns to the err of
// the same scope.
func redeclared(t *testing.T) {
	err := do()
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	}
	// want +1 `error guard should use require\.NoError$`
	if count, err := get(); err != nil {
		t.Fatalf("after %d: %v", count, err)
	}
}

// The err of an enclosing function is left alone: the init statement
// declares one for the function literal.
func literal(t *testing.T) {
	err := do()
	t.Run("sub", func(t *testing.T) {
		// want +1 `error guard should use require\.NoError$`
		if _, err := get(); err != nil {
			t.Fatal(err)
		}
		// want +1 `error guard should use require\.NoError; rewritten by the fix of the guard on line \d+, which declares its variable$`
		if _, err := get(); err != nil {
			t.Fatal(err)
		}
	})
	t.Log(err)
}

// The init statement declares the err that a later statement of the
// same scope then assigns to.
func declaredLater(t *testing.T) {
	// want +1 `error guard should use require\.NoError$`
	if _, err := get(); err != nil {
		t.Fatal(err)
	}
	// want +1 `error guard should use require\.NoError; rewritten by the fix of the guard on line \d+, which declares its variable$`
	if _, err := get(); err != nil {
		t.Fatal(err)
	}
	n, err := get()
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	}
	// want +1 `error guard should use require\.NoError$`
	if _, err := get(); err != nil {
		t.Fatal(err)
	}
	t.Log(n)
}

// A later declaration that would be left without a new variable becomes
// an assignment.
func assignedLater(t *testing.T) {
	// want +1 `error guard should use require\.NoError$`
	if _, err := get(); err != nil {
		t.Fatal(err)
	}
	_, err := get()
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	}
}
