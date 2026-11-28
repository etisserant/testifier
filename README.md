# testifier

Rewrites standard library test guards on errors into
[testify](https://github.com/stretchr/testify) `require` assertions.

<table><tr><th>

Test + `testing.T.Fatal` or `testing.T.Fatalf`

</th><th>
    
Equivalent `require` assertion
    
</th></tr><tr><td>

```go
if err != nil {
	t.Fatal(err)
}
```

</td><td>

```go

require.NoError(t, err)

```

</td></tr><tr><td>

```go
if err := os.Remove(name); err != nil {
	t.Fatalf("remove: %v", err)
}
```

</td><td>

```go

require.NoError(t, os.Remove(name))

```

</td></tr><tr><td>

```go
if err == nil {
	t.Fatal("expected error")
}
```

</td><td>

```go

require.Error(t, err)

```

</td></tr></table>

It is a `go/analysis` analyzer, so it decides with type information: the
tested value must have type `error`, and the value `Fatal` is called on must
satisfy `require.TestingT` (`*testing.T`, `*testing.B`, `testing.TB`, your own
helpers). It adds the import itself.

## Usage

```sh
testifier ./...              # report guards
testifier -fix -diff ./...   # show the rewrite
testifier -fix ./...         # rewrite in place
```

The tool must be built with a Go version at least as new as the one the
analyzed module asks for. From inside that module:

```sh
GOTOOLCHAIN=$(go env GOVERSION) go run github.com/etisserant/testifier@latest -fix ./...
```

Run it once per Go module. The output is gofmt-formatted; run your own
formatter afterwards if it is stricter.

## What is rewritten

A guard is an `if` whose condition compares one `error` with `nil` and whose
body is a single `Fatal` or `Fatalf` call.

| Guard | Result |
|---|---|
| `if err != nil` | `require.NoError(t, err)` |
| `if err == nil` | `require.Error(t, err)` |
| `if err := f(); err != nil` | `require.NoError(t, f())` |
| `if x, err = f(); err != nil` | `x, err = f()` then the assertion |
| `if x, err := f(); err != nil` | `x, err := f()` then the assertion, when no name is in use |
| `if _, err := f(); err != nil`, with an `err` in scope | `_, err = f()` then the assertion, when the value `err` had is not read again |
| the same, when that `err` belongs to an enclosing function or block | `_, err := f()` then the assertion, when the rest of the block does not use the outer `err` |
| `if err != nil { ... } else { body }` | the assertion, then `body` |
| `if err == nil { ... } else if cond { ... }` | the assertion, then `if cond { ... }` |

Whether the old value of `err` is read again is decided on the control-flow
graph of the function: every path from the guard must set `err` before using
it. A variable that a function literal refers to, or whose address is taken,
is never assigned to.

A guard that assigns to a variable declared by the fix of an earlier guard is
rewritten by that fix, so that no fix depends on another one.

The assertion prints the error, so the error is cut from the message. What is
left tells what the test was doing, and is kept:

| Message | Result |
|---|---|
| `t.Fatal(err)`, `t.Fatalf("%v", err)` | none |
| `t.Fatalf("write config: %v", err)` | `"write config"` |
| `t.Fatalf("write failed, err: %v", err)` | `"write failed"` |
| `t.Fatal("write config:", err)` | `"write config"` |
| `t.Fatal("doing x failed")` | `"doing x failed"` |
| `t.Fatalf("step %d: %v", i, err)` | `require.NoErrorf(t, err, "step %d", i)` |
| `t.Fatalf("err: %v", err)`, `t.Fatal("expected an error")` | none |

The error goes with the punctuation that leads to it, with a label such as
`, err:` or `err=`, and with `got`, `was`, `is`, `returned` or `actual`.

A message is dropped only when every word left in it is one of these, which
say what `require.NoError` and `require.Error` say when they fail:

> err error errors errored · expected expect expecting unexpected should want
> wanted · got received returned nil none no not non · fail fails failed
> failure bad · a an the is was be been but and it to have has did didn't
> there any instead

Any other word, and any number, keeps the message.

## Message arguments

`Fatal` evaluates its arguments when the guard fails; an assertion evaluates
its message arguments every time. An argument that was only safe on the
failing path would now panic in a passing test:

```go
resp, err := client.Do(req) // resp is nil unless there is an error
if err == nil {
	t.Fatalf("expected an error, got %#v", *resp)
}
```

So a guard is rewritten only when each argument of its message can be
evaluated whether the test fails or not: it cannot panic, block, or have an
effect. The tool does not try to prove that a pointer is not nil or that a
function is harmless. It goes by the form of the argument alone.

A dereference `*p` is replaced when what it stands for can be had without it:

| Argument | Result |
|---|---|
| `*p` printed with `%v`, `%+v` or `%#v`, where `p` points to a struct, an array, a slice or a map | `p`, which `fmt` prints the same behind a `&` |
| any other `*p`, where `p` points to a type `T` | `*cmp.Or(p, new(T))`, the zero value of `T` for a nil `p` |

`cmp.Or` returns `p`, or the pointer to a zero value if `p` is nil. It takes
pointers, which compare whatever they point to, so `T` can be a number, a
string, a `bool`, a pointer, an interface or a type parameter. `cmp` is
imported when needed.

These are passed on unchanged:

- a variable, a constant, a literal, a composite literal
- a field `v.f` of a struct value
- `&x`, and arithmetic, comparison and concatenation on any of these
- a conversion, `len`, `cap`, `min`, `max`
- an element `m[k]` of a map, an element `a[2]` of an array at a constant
  index

Every other form leaves the guard as it is, reported with one of two reasons.

*its message dereferences a pointer, which may be nil when the guard does not
fail*

- `*p` where `p` points to a struct, an array, a slice or a map that is not
  printed with `v`. That includes a format whose verbs are not matched to
  arguments by counting them, as with `%[2]v` or `%*d`
- `*p` where `cmp.Or` cannot be written: before Go 1.22, when `cmp` names
  something else in the file or cannot be added to its imports, or when the
  type `p` points to has no name that can be used there, such as `chan int`
  or an unexported type of another package
- `**p`, where the pointer that `p` points to may be nil as well
- a field `p.f` of a pointer, which is `(*p).f`, including a field promoted
  from an embedded pointer
- a dereference inside a larger argument, as in `len(*p)`

*its message evaluates what may panic or have effects when the guard does not
fail*

- a call of a function or a method, whatever it does
- an element `s[i]` of a slice or a string, an element of an array at an
  index that is not constant, a slice expression `s[i:j]`
- a type assertion `x.(T)`
- a channel receive `<-c`
- a division, a remainder or a shift by an integer that is not constant
- `==` or `!=` between two interface values, a map element looked up by an
  interface key
- the conversion of a slice to an array

Such a guard is correct as it stands. To convert it by hand, check first that
the argument is safe when the test passes: that the pointer is set on that
path too, that the call is cheap and changes nothing.

## What is reported but left alone

Each of these is reported with its reason and no fix, so they can be counted
and handled by hand.

- a guard that is the `else if` branch of another statement, or that carries a
  label
- an `else` branch that declares names, or an `else if` branch that is a guard
  itself
- a guard in a function started with `go`, where `FailNow` must not be called
- a comment inside the guard, which the rewrite would drop
- `if _, err := f(); ...` when the `err` in scope is still read afterwards,
  so that it can neither be assigned to nor hidden
- `if x, err := f(); ...` when `x` already means something in the enclosing
  scope
- a message that uses the error anywhere but at its end, uses it twice, joins
  several operands, or is not a string literal: the error cannot be cut out
- a message that reports a different error than the one tested
- a message argument that dereferences a pointer, or that may panic or have
  effects: see [Message arguments](#message-arguments)

Guards whose body does more than fail, and conditions other than a nil check
on an `error`, are not reported.
