package eager

import (
	"testing"
	"time"
)

type response struct {
	code int
	next *response
}

type name string

type embeds struct {
	*response
}

var total int

func do() error { return nil }

func call() int { return 0 }

// Fatal evaluates its arguments when the guard fails, the assertion
// every time: a pointer that was dereferenced must not be nil by then.
func pointers(t *testing.T, resp *response, list *[]int, n *int, wide *int64, s *string, who *name, flag *bool, ratio *float64, wait *time.Duration, deep **int, anything *any) {
	err := do()
	// A pointer to a struct prints the same behind a "&".
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error, got %#v", *resp)
	}
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error, got %d items: %+v", 2, (*list))
	}

	// The zero value stands in for what a nil pointer points to.
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatalf("after %d of %d: %v", *n, *wide, err)
	}
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatalf("for %s, %q: %v", *s, *who, err)
	}
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatal(*s)
	}
	// want +1 `error guard should use require\.NoError$`
	if err != nil {
		t.Fatalf("after %v, %t at %f: %v", *wait, *flag, *ratio, err)
	}
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error, got %v and %v", *deep, *anything)
	}
}

// A type parameter has a name too.
func generic[T any](t *testing.T, p *T) {
	err := do()
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error, got %v", *p)
	}
}

func refused(t *testing.T, resp *response, list *[]int, pipe *chan int, deep **int, items []int, f func() string) {
	err := do()
	// Only %v prints a pointer like what it points to.
	// want +1 `not rewritten: its message dereferences a pointer, which may be nil when the guard does not fail`
	if err == nil {
		t.Fatalf("expected an error, got %d", *list)
	}
	// A type without a name, a pointer behind a pointer.
	// want +1 `not rewritten: its message dereferences a pointer`
	if err == nil {
		t.Fatalf("expected an error, got %v", *pipe)
	}
	// want +1 `not rewritten: its message dereferences a pointer`
	if err == nil {
		t.Fatalf("expected an error, got %d", **deep)
	}
	// These verbs are not matched to arguments by counting them.
	// want +1 `not rewritten: its message dereferences a pointer`
	if err == nil {
		t.Fatalf("expected an error, got %[1]v", *resp)
	}
	// A field of a pointer is a dereference too.
	// want +1 `not rewritten: its message dereferences a pointer`
	if err == nil {
		t.Fatalf("expected an error, got %d", resp.code)
	}
	// want +1 `not rewritten: its message dereferences a pointer`
	if err == nil {
		t.Fatalf("expected an error, got %v", *resp.next)
	}

	// want +1 `not rewritten: its message evaluates what may panic or have effects when the guard does not fail`
	if err == nil {
		t.Fatalf("expected an error after %d calls", call())
	}
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %d", items[0])
	}
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatal(f())
	}
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %d", 10/len(items))
	}
}

// More of what ran only when the test failed.
func evaluated(t *testing.T, e embeds, list *[]int, items []int, text string, table [4]int, i int, a, b any, ch chan int, keyed map[any]int) {
	err := do()
	// A promoted field of an embedded pointer, a dereference inside a call.
	// want +1 `not rewritten: its message dereferences a pointer`
	if err == nil {
		t.Fatalf("expected an error, got %d", e.code)
	}
	// want +1 `not rewritten: its message dereferences a pointer`
	if err == nil {
		t.Fatalf("expected an error, got %d items", len(*list))
	}

	// Out of range.
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %v", items[1:])
	}
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %c", text[0])
	}
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %d", table[i])
	}
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %v", [2]int(items))
	}
	// Not the type asserted, not comparable, not hashable.
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %d", a.(int))
	}
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, same: %t", a == b)
	}
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %d", keyed[a])
	}
	// A negative shift count.
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %d", 1<<i)
	}
	// Blocks, and takes a value away.
	// want +1 `not rewritten: its message evaluates what may panic or have effects`
	if err == nil {
		t.Fatalf("expected an error, got %d", <-ch)
	}
}

// These cannot panic.
func harmless(t *testing.T, value response, items []int, raw []byte, byName map[string]int, table [4]int, count int, ratio float64) {
	err := do()
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error, got %d and %v", value.code, &value)
	}
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error for %d items: %s", len(items), string(raw))
	}
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error, got %d, %d", byName["a"], len(items)/2)
	}
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error, got %d of %d", table[1], total)
	}
	// want +1 `error guard should use require\.Error$`
	if err == nil {
		t.Fatalf("expected an error, got %v at %f", []int{-count, count + 1}, ratio/float64(count))
	}
}
