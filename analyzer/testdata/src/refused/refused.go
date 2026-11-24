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
	// want +1 `not rewritten: it has an else branch`
	if err != nil {
		t.Fatal(err)
	} else {
		t.Log("fine")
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

func inits(t *testing.T) {
	err := do()
	_ = err
	// The outer err may still be read later: assigning to it is not safe.
	// want +1 `not rewritten: its init statement declares names already in use`
	if _, err := get(); err != nil {
		t.Fatal(err)
	}

	// want +1 `not rewritten: its init statement declares names already in use`
	if _, later := get(); later != nil {
		t.Fatal(later)
	}
	later := 1
	_ = later
}

func shadowed(t *testing.T, require int) {
	err := do()
	// want +1 `not rewritten: the name require means something else here`
	if err != nil {
		t.Fatal(err)
	}
}
