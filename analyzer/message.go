package analyzer

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const notCarried = "its message cannot be carried over"

// A messagePlan holds the trailing message arguments of an assertion.
type messagePlan struct {
	args      []string
	formatted bool                // they need the "f" variant of the assertion
	imports   []analysis.TextEdit // what they need imported
}

// message translates the arguments of a guard's Fatal or Fatalf call into
// the message arguments of a require assertion, or returns the reason why
// it cannot.
//
// The assertion prints the error by itself, so the error is cut from the
// message, and what is left is kept: it tells what the test was doing.
// The exception is a message that only says, in words, what the
// assertion says already, see redundant. The message cannot be carried
// over when the error cannot be cut out, or when it reports another
// error: such a guard is not about the error it tests.
//
// The other arguments are from now on evaluated whether the test fails
// or not, see eager.
func (f *file) message(g guard) (m messagePlan, reason string) {
	in := g.call.Args
	if g.call.Ellipsis.IsValid() {
		return m, notCarried
	}

	var errs, mentions int
	for _, arg := range in {
		switch {
		case f.isErr(arg, g.err):
			errs++
		case f.isConstString(arg):
		case f.mentions(arg, g.err):
			mentions++
		case f.isError(arg):
			return m, notCarried
		}
	}
	last := len(in) - 1

	switch {
	case errs == len(in):
		// t.Fatal(), t.Fatal(err), t.Fatalf(err.Error())
		return m, ""

	case mentions > 0:
		return m, notCarried

	case errs == 0 && !g.format:
		// t.Fatal("doing x failed"). Several operands would be joined
		// by Fatal but read as format and arguments by testify.
		if len(in) != 1 || !f.isString(in[0]) {
			return m, notCarried
		}
		if f.redundant(in[0]) {
			return m, ""
		}
		return m, f.operands(g, &m, in, "%v")

	case errs == 0:
		// t.Fatalf("step %d failed", i)
		if len(in) == 1 && f.redundant(in[0]) {
			return m, ""
		}
		m.formatted = len(in) > 1 || !f.isPlainText(in[0])
		if reason := f.operands(g, &m, in[:1], "%v"); reason != "" {
			return m, reason
		}
		return m, f.operands(g, &m, in[1:], f.constant(in[0]))

	case errs > 1 || !f.isErr(in[last], g.err):
		return m, notCarried

	case !g.format:
		// t.Fatal("doing x:", err)
		if len(in) != 2 {
			return m, notCarried
		}
		text, ok := cutErr(in[0], false, 0)
		if !ok {
			return m, notCarried
		}
		if text != "" {
			m.args = []string{text}
		}
		return m, ""

	default:
		// t.Fatalf("doing x: %v", err), t.Fatalf("step %d: %v", i, err)
		text, ok := cutErr(in[0], true, last-1)
		if !ok {
			return m, notCarried
		}
		if text != "" {
			m.args = []string{text}
		}
		m.formatted = last > 1
		return m, f.operands(g, &m, in[1:last], f.constant(in[0]))
	}
}

// operands adds exprs to the arguments of m, as they can be evaluated
// whether the test fails or not. format is what prints them, if known.
func (f *file) operands(g guard, m *messagePlan, exprs []ast.Expr, format string) (reason string) {
	list, _ := verbs(format)
	for i, expr := range exprs {
		if f.isConstString(expr) {
			m.args = append(m.args, f.text(expr))
			continue
		}
		var verb byte
		if i < len(list) {
			verb = list[i]
		}
		cmp, imports, ok := f.imported(g.stmt, "cmp", true)
		if !ok {
			cmp = ""
		}
		text, usesCmp, reason := f.eager(g, expr, verb, cmp)
		if reason != "" {
			return reason
		}
		if usesCmp {
			m.imports = imports
		}
		m.args = append(m.args, text)
	}
	return ""
}

// constant returns the value of the constant string e, or "".
func (f *file) constant(e ast.Expr) string {
	if v := f.pass.TypesInfo.Types[e].Value; v != nil && v.Kind() == constant.String {
		return constant.StringVal(v)
	}
	return ""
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

// redundant reports whether e is a constant message that says nothing
// the failed assertion does not say.
func (f *file) redundant(e ast.Expr) bool {
	v := f.pass.TypesInfo.Types[e].Value
	return v != nil && v.Kind() == constant.String && saysNothing(constant.StringVal(v))
}

// saysNothing reports whether text is made only of words that tell an
// error was there, or was not, against what was expected:
//
//	"err"   "unexpected error"   "expected an error, got nil"   "should fail"
//
// which is what require.NoError and require.Error print when they fail.
// Any other word is taken to tell what the test was doing, and so does a
// number.
func saysNothing(text string) bool {
	for _, word := range words.FindAllString(strings.ToLower(text), -1) {
		if !emptyWords[word] {
			return false
		}
	}
	return true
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

const (
	sep    = `(?:[:;,.-]|\\[nt])` // punctuation, or an escaped line break or tab
	leadIn = `got|was|is|returned|actual`
)

var (
	words = regexp.MustCompile(`[\pL\pN]+('[\pL]+)?`)

	// The words that say nothing next to a failed assertion.
	emptyWords = set(
		// an error
		"err", "error", "errors", "errored",
		// was or was not wanted
		"expected", "expect", "expecting", "unexpected", "should", "want", "wanted",
		// and came or did not
		"got", "received", "returned", "nil", "none", "no", "not", "non",
		// which is a failure
		"fail", "fails", "failed", "failure", "bad",
		// in a sentence
		"a", "an", "the", "is", "was", "be", "been", "but", "and", "it", "to",
		"have", "has", "did", "didn't", "there", "any", "instead",
	)

	// A final verb printing the error, with what leads to it: punctuation,
	// a label, or words that make no sense without the value.
	//	"doing x: %v"   "doing x, err: %v"   "doing x err=%v"   "want y, got %s\n"
	// An "error" that no punctuation sets apart stays, as part of what
	// it names: "validation error: %v" keeps "validation error".
	errVerb = regexp.MustCompile(`\s*(?:` +
		`(?:` + sep + `\s*)+(?:but\s+)?(?:` + leadIn + `)\b\s*[:=]?\s*` +
		`|\b(?:but\s+)?(?:` + leadIn + `)\b\s*[:=]?\s*` +
		`|(?:` + sep + `\s*)+(?i:err|error)\b\s*[:=]?\s*` +
		`|\b(?i:err|error)\s*=\s*` +
		`|(?:(?:` + sep + `|=)\s*)*` +
		`)%[+#]?[vsq]\s*(?:\\n)*$`)
	// What is left must end like a phrase, not like `(`.
	textEnd = regexp.MustCompile(`[\pL\pN)\]!?]$`)
	// Any verb, and the ones whose operand cannot be found by counting.
	anyVerb     = regexp.MustCompile(`%[^%]`)
	indexedVerb = regexp.MustCompile(`%[-+# 0-9.]*[\[*]`)
)

func set(words ...string) map[string]bool {
	m := map[string]bool{}
	for _, word := range words {
		m[word] = true
	}
	return m
}

// cutErr removes from the string literal lit what prints the error, and
// returns the new literal, or "" if what is left says nothing.
//
// When format is set, lit is a format that ends with the verb of the
// error, and verbs is the number of verbs that must remain, one for each
// other argument. Otherwise lit is the operand that Fatal prints before
// the error.
func cutErr(lit ast.Expr, format bool, verbs int) (string, bool) {
	basic, ok := lit.(*ast.BasicLit)
	if !ok || basic.Kind != token.STRING || len(basic.Value) < 2 {
		return "", false
	}
	// Work on the literal as written, so that escapes survive untouched.
	quote, body := basic.Value[:1], basic.Value[1:len(basic.Value)-1]
	if !format {
		body += " %v" // as Fatal prints it
	}
	loc := errVerb.FindStringIndex(body)
	if loc == nil {
		return "", false
	}
	body = body[:loc[0]]
	if format {
		rest := strings.ReplaceAll(body, "%%", "")
		if indexedVerb.MatchString(rest) || len(anyVerb.FindAllString(rest, -1)) != verbs {
			return "", false
		}
		if verbs == 0 {
			// No longer a format: testify prints a lone message as it is.
			body = strings.ReplaceAll(body, "%%", "%")
		}
	}
	text, err := strconv.Unquote(quote + body + quote)
	if err != nil {
		return "", false
	}
	if verbs == 0 && saysNothing(text) {
		return "", true
	}
	if !textEnd.MatchString(body) {
		return "", false
	}
	return quote + body + quote, true
}
