package guards

import (
	"os"
	"testing"

	"example.com/other"
)

func do() error         { return nil }
func get() (int, error) { return 0, nil }

func plain(t *testing.T) {
	err := do()
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(err)
	}

	// want +1 `error guard should use require\.NoError$`
	if nil != err {
		t.Fatalf("err: %v", err)
	}

	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal("doing it failed:", err.Error())
	}
}

func messages(t *testing.T, step int, name string) {
	err := do()
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal("doing it failed")
	}

	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatalf("doing it failed")
	}

	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatalf("step %d of %s failed", step, name)
	}

	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatalf("step %d of %s: %v", step, name, err)
	}

	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatalf("100%% of step %d, got %s\n", step, err)
	}

	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatalf("step %d err=%v", step, err)
	}
}

func unwanted(t *testing.T, name string) {
	err := do()
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatal("expected an error")
	}

	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("Err expected, got nil.")
	}

	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatal("expected an error when the file is missing")
	}

	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error for %q, got %v", name, err)
	}
}

func inits(t *testing.T) {
	// want +1 `error guard should use require\.NoError$`
	if err := do(); err != nil {
		t.Fatal(err)
	}

	// want +1 `error guard should use require\.NoError$`
	if err := os.WriteFile(
		"name",
		nil,
		0o600,
	); err != nil {
		t.Fatalf("write: %s", err)
	}

	var err error
	// want +1 `error guard should use require\.NoError$`
	if err = do(); err != nil {
		t.Fatal(err)
	}

	var n int
	// want +1 `error guard should use require\.NoError$`
	if n, err = get(); err != nil {
		t.Fatal(err)
	}
	_ = n
}

func hoisted(t *testing.T) {
	// want +1 `error guard should use require\.NoError$`
	if count, failure := get(); failure != nil {
		t.Fatalf("after %d: %v", count, failure)
	}

	// This one assigns to the failure that the fix above declares.
	// want +1 `error guard should use require\.NoError; rewritten by the fix of the guard on line \d+, which declares its variable$`
	if _, failure := get(); failure != nil {
		t.Fatal(failure)
	}

	{
		// want +1 `error guard should use require\.NoError$`
		if _, failure := get(); failure != nil {
			t.Fatal(failure)
		}
	}
}

type suite struct{ t *testing.T }

func (s *suite) T() *testing.T { return s.t }

func receivers(tb testing.TB, b *testing.B, s *suite) {
	err := do()
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		tb.Fatal(err)
	}
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		b.Fatal(err)
	}
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		s.T().Fatal(err)
	}
	other.Use()
}

func nested(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		switch err := do(); {
		case true:
			// want +1 `error guard should use require\.NoError$`
			if err != nil {
				t.Fatal(err)
			}
		}
	})
}
