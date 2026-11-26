package refused

import (
	"log"
	"testing"
)

type myErr struct{}

func (*myErr) Error() string { return "" }

func do() error         { return nil }
func get() (int, error) { return 0, nil }
func typed() *myErr     { return nil }

type logger struct{}

func (logger) Fatal(args ...any) {}

// Not guards on an error that testify can take over: no diagnostic.
func ignored(t *testing.T, l logger) {
	err := do()
	if err != nil {
		log.Fatal(err)
	}
	if err != nil {
		l.Fatal(err)
	}
	if err != nil {
		t.Log("cleaning up")
		t.Fatal(err)
	}
	if err != nil {
		t.Error(err)
	}
	// A nil *myErr stops being nil when converted to error.
	if e := typed(); e != nil {
		t.Fatal(e)
	}
	if err != nil && t != nil {
		t.Fatal(err)
	}
}

func shapes(t *testing.T) {
	err := do()
	// want +1 `not rewritten: its else branch declares names`
	if err != nil {
		t.Fatal(err)
	} else {
		n := 1
		t.Log("fine", n)
	}

	// The else-if would be rewritten by a second run only.
	// want +2 `not rewritten: its else branch is another guard`
	// want +3 `not rewritten: it is not a statement of its own`
	if err == nil {
		t.Fatal("expected an error")
	} else if err := do(); err != nil {
		t.Fatal(err)
	}

	if t == nil {
		t.Log("unreachable")
		// want +1 `not rewritten: it is not a statement of its own`
	} else if err != nil {
		t.Fatal(err)
	}

	// want +3 `not rewritten: it is not a statement of its own`
	goto label
label:
	if err != nil {
		t.Fatal(err)
	}

	// want +1 `not rewritten: it contains a comment`
	if err != nil {
		// This has happened before.
		t.Fatal(err)
	}

	go func() {
		// want +1 `not rewritten: it runs in a goroutine`
		if err != nil {
			t.Fatal(err)
		}
	}()
}

const writing = "writing: %v"

func messages(t *testing.T, step int, args []any) {
	err := do()
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatal("step", step, "failed")
	}
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatalf("%v at step %d", err, step)
	}
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatalf("step %d (%v)", step, err)
	}
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatal(args...)
	}
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatal(step)
	}
	// The error cannot be cut from the middle, and the rest is not to
	// be dropped.
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatalf("got %v while writing", err)
	}
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatalf("writing (%v)", err)
	}
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatalf(writing, err)
	}
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatal(err, "while writing")
	}
	// want +1 `not rewritten: its message cannot be carried over`
	if err != nil {
		t.Fatalf("first %v, then %v", err, err)
	}

	// These guards test one error and report another: they are about
	// the reported one.
	var want error
	// want +1 `not rewritten: its message cannot be carried over`
	if want == nil {
		t.Fatalf("unexpected: %v", err)
	}
	// want +1 `not rewritten: its message cannot be carried over`
	if want == nil {
		t.Fatal(err.Error())
	}
}

// The init statement cannot assign to the err of the same scope.
func overwritten(t *testing.T, flag bool, items []int) (err error) {
	// A result is read by the return statements.
	// want +1 `not rewritten: its init statement would overwrite a variable that is still in use`
	if _, err := get(); err != nil {
		t.Fatal(err)
	}

	t.Run("read", func(t *testing.T) {
		err := do()
		// want +1 `not rewritten: its init statement would overwrite a variable that is still in use`
		if _, err := get(); err != nil {
			t.Fatal(err)
		}
		t.Log(err)
	})

	t.Run("read on one path", func(t *testing.T) {
		err := do()
		// want +1 `not rewritten: its init statement would overwrite a variable that is still in use`
		if _, err := get(); err != nil {
			t.Fatal(err)
		}
		if flag {
			err = do()
		}
		t.Log(err)
	})

	t.Run("read by the next iteration", func(t *testing.T) {
		err := do()
		for range items {
			if err != nil {
				break
			}
			// want +1 `not rewritten: its init statement would hide a variable that is used afterwards`
			if _, err := get(); err != nil {
				t.Fatal(err)
			}
			t.Log(err)
		}
	})

	t.Run("read by a function literal", func(t *testing.T) {
		err := do()
		defer func() { t.Log(err) }()
		// want +1 `not rewritten: its init statement would overwrite a variable that is still in use`
		if _, err := get(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("reachable through a pointer", func(t *testing.T) {
		err := do()
		p := &err
		// want +1 `not rewritten: its init statement would overwrite a variable that is still in use`
		if _, err := get(); err != nil {
			t.Fatal(err)
		}
		t.Log(*p)
	})

	t.Run("not an error", func(t *testing.T) {
		err := typed()
		// want +1 `not rewritten: its init statement would overwrite a variable that is still in use`
		if _, err := get(); err != nil {
			t.Fatal(err)
		}
		err = nil
		t.Log(err)
	})
	return nil
}

// Nor can it declare an err of its own.
func hidden(t *testing.T) {
	err := do()
	t.Run("used in the rest of the block", func(t *testing.T) {
		// want +1 `not rewritten: its init statement would hide a variable that is used afterwards`
		if _, err := get(); err != nil {
			t.Fatal(err)
		}
		t.Log(err)
	})

	// want +1 `not rewritten: its init statement declares a name that the enclosing scope declares later`
	if _, later := get(); later != nil {
		t.Fatal(later)
	}
	later := typed()

	// want +1 `not rewritten: its init statement declares a name that the enclosing scope declares later`
	if _, again := get(); again != nil {
		t.Fatal(again)
	}
	var again error

	// want +1 `not rewritten: its init statement declares a name that the enclosing scope declares later`
	if _, number := get(); number != nil {
		t.Fatal(number)
	}
	n, number := 1, 2

	// want +1 `not rewritten: its init statement declares names already in use`
	if n, other := get(); other != nil {
		t.Fatalf("after %d: %v", n, other)
	}
	t.Log(err, later, again, n, number)
}

func literals(t *testing.T) {
	// want +1 `not rewritten: its else branch uses the variables of its init statement in a function literal`
	if n, err := get(); err != nil {
		t.Fatal(err)
	} else {
		defer func() { t.Log(n) }()
	}
}

func shadowed(t *testing.T, require int) {
	err := do()
	// want +1 `not rewritten: the name require means something else here`
	if err != nil {
		t.Fatal(err)
	}
}
