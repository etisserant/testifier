package analyzer

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"strings"
)

// message translates the arguments of a guard's Fatal or Fatalf call into
// the trailing message arguments of a require assertion. formatted tells
// whether they need the "f" variant of the assertion.
//
// The assertion prints the error by itself, so a message that only adds
// the error to fixed text is dropped, and a trailing error verb is cut
// from a format that also carries other values. A fixed message that
// only says an error was expected is dropped as well. ok is false when
// the message uses the error in any other way, or reports another error:
// such a guard is not about the error it tests.
func (f *file) message(g guard) (args []string, formatted, ok bool) {
	in := g.call.Args
	if g.call.Ellipsis.IsValid() {
		return nil, false, false
	}

	var errs, consts, mentions int
	for _, arg := range in {
		switch {
		case f.isErr(arg, g.err):
			errs++
		case f.isConstString(arg):
			consts++
		case f.mentions(arg, g.err):
			mentions++
		case f.isError(arg):
			return nil, false, false
		}
	}

	switch {
	case len(in) == 0:
		return nil, false, true

	case errs > 0 && errs+consts == len(in):
		// t.Fatal(err), t.Fatalf("doing x: %v", err)
		return nil, false, true

	case errs+mentions == 0 && !g.format:
		// t.Fatal("doing x failed"). Several operands would be joined
		// by Fatal but read as format and arguments by testify.
		if len(in) != 1 || !f.isString(in[0]) {
			return nil, false, false
		}
		if !g.wantNil && f.saysNothing(in[0]) {
			return nil, false, true
		}
		return []string{f.text(in[0])}, false, true

	case errs+mentions == 0:
		// t.Fatalf("step %d failed", i)
		if !g.wantNil && len(in) == 1 && f.saysNothing(in[0]) {
			return nil, false, true
		}
		for _, arg := range in {
			args = append(args, f.text(arg))
		}
		return args, len(in) > 1 || !f.isPlainText(in[0]), true

	case g.format && errs == 1 && mentions == 0 && f.isErr(in[len(in)-1], g.err):
		// t.Fatalf("step %d: %v", i, err)
		format, ok := trimErrVerb(in[0], len(in)-2)
		if !ok {
			return nil, false, false
		}
		args = append(args, format)
		for _, arg := range in[1 : len(in)-1] {
			args = append(args, f.text(arg))
		}
		return args, true, true
	}
	return nil, false, false
}

// isErr reports whether arg is the guarded error or its Error() text.
func (f *file) isErr(arg, errExpr ast.Expr) bool {
	arg = ast.Unparen(arg)
	if f.same(arg, errExpr) {
		return true
	}
	call, ok := arg.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Error" && f.same(ast.Unparen(sel.X), errExpr)
}

// mentions reports whether the guarded error occurs anywhere in arg.
func (f *file) mentions(arg, errExpr ast.Expr) bool {
	found := false
	ast.Inspect(arg, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && f.same(e, errExpr) {
			found = true
		}
		return !found
	})
	return found
}

func (f *file) same(a, b ast.Expr) bool {
	ida, oka := a.(*ast.Ident)
	idb, okb := b.(*ast.Ident)
	if oka || okb {
		info := f.pass.TypesInfo
		return oka && okb && info.ObjectOf(ida) != nil && info.ObjectOf(ida) == info.ObjectOf(idb)
	}
	return types.ExprString(a) == types.ExprString(b)
}

// isError reports whether e is an error or the Error() text of one.
func (f *file) isError(e ast.Expr) bool {
	e = ast.Unparen(e)
	if call, ok := e.(*ast.CallExpr); ok && len(call.Args) == 0 {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Error" {
			e = sel.X
		}
	}
	t := f.pass.TypesInfo.TypeOf(e)
	return t != nil && types.Identical(t, errorType)
}

// saysNothing reports whether e is a constant message that tells no more
// than require.Error does when it fails: "expected error", "should error",
// "err expected, got nil".
func (f *file) saysNothing(e ast.Expr) bool {
	v := f.pass.TypesInfo.Types[e].Value
	return v != nil && v.Kind() == constant.String && expectedErr.MatchString(constant.StringVal(v))
}

func (f *file) isConstString(e ast.Expr) bool {
	v := f.pass.TypesInfo.Types[e].Value
	return v != nil && v.Kind() == constant.String
}

// isPlainText reports whether e is a constant string without format verbs.
func (f *file) isPlainText(e ast.Expr) bool {
	v := f.pass.TypesInfo.Types[e].Value
	return v != nil && v.Kind() == constant.String && !strings.Contains(constant.StringVal(v), "%")
}

func (f *file) isString(e ast.Expr) bool {
	t := f.pass.TypesInfo.TypeOf(e)
	if t == nil {
		return false
	}
	basic, ok := t.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsString != 0
}

var (
	expectedErr = regexp.MustCompile(`(?i)^\W*((expected|expecting|wanted|want|should)\s+)?(an?\s+)?(err|error)(\s+expected)?(\s*,?\s*(but\s+)?(got|found)?\s*(nil|none found|none))?\W*$`)

	// A final verb printing the error, with what leads to it: punctuation
	// and words such as "got" that make no sense without the value.
	//	"doing x: %v"   "want y, got %s\n"   "doing x err=%v"
	errVerb = regexp.MustCompile(`\s*([:;,-]\s*)?(\b(but\s+)?(got|was|is|err|error|returned)\s*[:=]?\s*)?%[+#]?[vsq]\s*(\\n)?$`)
	// What is left must end like a sentence, not like `(`.
	textEnd = regexp.MustCompile(`[\pL\pN)\]]$`)
	// Any verb, and the ones whose operand cannot be found by counting.
	anyVerb     = regexp.MustCompile(`%[^%]`)
	indexedVerb = regexp.MustCompile(`%[-+# 0-9.]*[\[*]`)
)

// trimErrVerb removes the final error verb from the string literal format
// and returns the new literal. verbs is the number of verbs that must
// remain, one for each argument other than the error.
func trimErrVerb(format ast.Expr, verbs int) (string, bool) {
	lit, ok := format.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING || len(lit.Value) < 2 {
		return "", false
	}
	// Work on the literal as written, so that escapes survive untouched.
	quote, body := lit.Value[:1], lit.Value[1:len(lit.Value)-1]
	loc := errVerb.FindStringIndex(body)
	if loc == nil {
		return "", false
	}
	body = body[:loc[0]]
	rest := strings.ReplaceAll(body, "%%", "")
	if !textEnd.MatchString(body) || indexedVerb.MatchString(rest) || len(anyVerb.FindAllString(rest, -1)) != verbs {
		return "", false
	}
	return quote + body + quote, true
}
