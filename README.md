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

Guards whose body does more than fail, and conditions other than a nil check
on an `error`, are not reported.
