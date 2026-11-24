// Package analyzer finds standard library test guards on error values,
//
//	if err != nil {
//		t.Fatal(err)
//	}
//
// and suggests the equivalent testify assertion,
//
//	require.NoError(t, err)
//
// A guard is only rewritten when the result is known to compile and to
// behave the same. Guards that match but cannot be rewritten safely are
// still reported, with the reason, so that they can be counted and fixed
// by hand.
package analyzer

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const requirePath = "github.com/stretchr/testify/require"

var Analyzer = &analysis.Analyzer{
	Name:     "testifier",
	Doc:      "rewrite if/t.Fatal guards on errors into testify require assertions",
	URL:      "https://github.com/etisserant/testifier",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

var errorType = types.Universe.Lookup("error").Type()

// testingT is the method set of require.TestingT. It is built here rather
// than looked up, because a package that needs rewriting usually does not
// import testify yet.
var testingT = func() *types.Interface {
	empty := types.NewInterfaceType(nil, nil).Complete()
	errorf := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(
			types.NewVar(token.NoPos, nil, "format", types.Typ[types.String]),
			types.NewVar(token.NoPos, nil, "args", types.NewSlice(empty)),
		), nil, true)
	failNow := types.NewSignatureType(nil, nil, nil, nil, nil, false)
	return types.NewInterfaceType([]*types.Func{
		types.NewFunc(token.NoPos, nil, "Errorf", errorf),
		types.NewFunc(token.NoPos, nil, "FailNow", failNow),
	}, nil).Complete()
}()

// A guard is an if statement whose only effect is to fail the test
// depending on whether an error is nil.
type guard struct {
	stmt    *ast.IfStmt
	err     ast.Expr      // the operand compared against nil
	wantNil bool          // the test fails when err is not nil
	recv    ast.Expr      // the value Fatal or Fatalf is called on
	call    *ast.CallExpr // the Fatal or Fatalf call
	format  bool          // call is Fatalf
}

func run(pass *analysis.Pass) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	files := map[*ast.File]*file{}
	hoisted := map[hoist]bool{}

	insp.WithStack([]ast.Node{(*ast.IfStmt)(nil)}, func(n ast.Node, push bool, stack []ast.Node) bool {
		if !push {
			return true
		}
		g, ok := matchGuard(pass.TypesInfo, n.(*ast.IfStmt))
		if !ok {
			return true
		}
		syntax := stack[0].(*ast.File)
		f := files[syntax]
		if f == nil {
			f = newFile(pass, syntax, hoisted)
			files[syntax] = f
		}
		if f.skip {
			return true
		}

		assertion := "Error"
		if g.wantNil {
			assertion = "NoError"
		}
		d := analysis.Diagnostic{
			Pos:     g.stmt.Pos(),
			End:     g.stmt.End(),
			Message: fmt.Sprintf("error guard should use require.%s", assertion),
		}
		if edits, reason := f.rewrite(g, assertion, stack); reason != "" {
			d.Message += "; not rewritten: " + reason
		} else {
			d.SuggestedFixes = []analysis.SuggestedFix{{
				Message:   "Rewrite with require." + assertion,
				TextEdits: edits,
			}}
		}
		pass.Report(d)
		return true
	})
	return nil, nil
}

// matchGuard reports whether stmt has the shape
//
//	if [init;] err {!=,==} nil { t.Fatal[f](...) }
//
// where err has type error and t can be passed to testify.
func matchGuard(info *types.Info, stmt *ast.IfStmt) (guard, bool) {
	cond, ok := ast.Unparen(stmt.Cond).(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ && cond.Op != token.EQL {
		return guard{}, false
	}
	errExpr := cond.X
	switch {
	case info.Types[cond.Y].IsNil():
	case info.Types[cond.X].IsNil():
		errExpr = cond.Y
	default:
		return guard{}, false
	}
	// A nil pointer of a concrete error type is not a nil error once it is
	// passed to testify, so only the interface type itself qualifies.
	if t := info.TypeOf(errExpr); t == nil || !types.Identical(t, errorType) {
		return guard{}, false
	}

	if len(stmt.Body.List) != 1 {
		return guard{}, false
	}
	expr, ok := stmt.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return guard{}, false
	}
	call, ok := expr.X.(*ast.CallExpr)
	if !ok {
		return guard{}, false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Fatal" && sel.Sel.Name != "Fatalf" {
		return guard{}, false
	}
	if s := info.Selections[sel]; s == nil || s.Kind() != types.MethodVal {
		return guard{}, false
	}
	if t := info.TypeOf(sel.X); t == nil || !types.Implements(t, testingT) {
		return guard{}, false
	}
	return guard{
		stmt:    stmt,
		err:     errExpr,
		wantNil: cond.Op == token.NEQ,
		recv:    sel.X,
		call:    call,
		format:  sel.Sel.Name == "Fatalf",
	}, true
}

// A hoist records that a fix declares name in scope.
type hoist struct {
	scope *types.Scope
	name  string
}

// A file holds what is needed to produce edits for one source file.
type file struct {
	pass    *analysis.Pass
	syntax  *ast.File
	src     []byte
	tok     *token.File
	skip    bool           // generated or unreadable
	hoisted map[hoist]bool // declarations moved by the fixes so far, package wide
}

func newFile(pass *analysis.Pass, syntax *ast.File, hoisted map[hoist]bool) *file {
	f := &file{pass: pass, syntax: syntax, tok: pass.Fset.File(syntax.FileStart), hoisted: hoisted}
	src, err := pass.ReadFile(f.tok.Name())
	f.src = src
	f.skip = err != nil || ast.IsGenerated(syntax)
	return f
}

func (f *file) text(n ast.Node) string {
	return string(f.src[f.tok.Offset(n.Pos()):f.tok.Offset(n.End())])
}

// rewrite returns the edits that replace g with a require assertion, or
// the reason why that cannot be done safely.
func (f *file) rewrite(g guard, assertion string, stack []ast.Node) (edits []analysis.TextEdit, reason string) {
	switch {
	case g.stmt.Else != nil:
		return nil, "it has an else branch"
	case !inStatementList(stack):
		return nil, "it is not a statement of its own"
	case inGoroutine(stack):
		return nil, "it runs in a goroutine, where FailNow must not be called"
	case f.hasComment(g.stmt):
		return nil, "it contains a comment"
	}

	args, formatted, ok := f.message(g)
	if !ok {
		return nil, "its message cannot be carried over"
	}
	pkg, edits, ok := f.require(g.stmt)
	if !ok {
		return nil, "the name require means something else here"
	}

	// Statements that must run before the assertion, and the expression
	// the assertion checks.
	before, subject := "", f.text(g.err)
	if g.stmt.Init != nil {
		assign, ok := g.stmt.Init.(*ast.AssignStmt)
		switch {
		case !ok:
			return nil, "its init statement is not an assignment"
		case assign.Tok == token.ASSIGN:
			before = f.text(assign)
		case assign.Tok != token.DEFINE:
			return nil, "its init statement is not an assignment"
		case f.declaresOnly(assign, g.err):
			// if err := f(); err != nil  =>  require.NoError(t, f())
			subject = f.text(assign.Rhs[0])
		case f.fresh(assign, g.stmt):
			before = f.text(assign)
		default:
			return nil, "its init statement declares names already in use in the enclosing scope"
		}
	}

	if formatted {
		assertion += "f"
	}
	operands := append([]string{f.text(g.recv), subject}, args...)
	stmt := fmt.Sprintf("%s.%s(%s)", pkg, assertion, strings.Join(operands, ", "))
	if before != "" {
		stmt = before + "\n" + f.indent(g.stmt) + stmt
	}
	return append(edits, analysis.TextEdit{
		Pos:     g.stmt.Pos(),
		End:     g.stmt.End(),
		NewText: []byte(stmt),
	}), ""
}

// inStatementList reports whether the innermost node on the stack, an if
// statement, can be replaced by any other statements.
func inStatementList(stack []ast.Node) bool {
	switch stack[len(stack)-2].(type) {
	case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
		return true
	}
	return false // else-if branch, labeled statement
}

// inGoroutine reports whether the innermost enclosing function is a
// function literal started by a go statement.
func inGoroutine(stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 2; i-- {
		switch fn := stack[i].(type) {
		case *ast.FuncDecl:
			return false
		case *ast.FuncLit:
			call, ok := stack[i-1].(*ast.CallExpr)
			if !ok || call.Fun != fn {
				return false
			}
			_, ok = stack[i-2].(*ast.GoStmt)
			return ok
		}
	}
	return false
}

func (f *file) hasComment(n ast.Node) bool {
	for _, group := range f.syntax.Comments {
		if n.Pos() < group.Pos() && group.Pos() < n.End() {
			return true
		}
	}
	return false
}

// declaresOnly reports whether assign has the form "x := expr", where x
// is the variable the guard tests.
func (f *file) declaresOnly(assign *ast.AssignStmt, errExpr ast.Expr) bool {
	if len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return false
	}
	use, ok := errExpr.(*ast.Ident)
	def, _ := assign.Lhs[0].(*ast.Ident)
	return ok && def != nil && f.pass.TypesInfo.Defs[def] == f.pass.TypesInfo.Uses[use]
}

// fresh reports whether the short variable declaration assign, the init
// statement of stmt, can move to the enclosing scope without colliding
// with or capturing any name used there. If so, it claims the declared
// names: fixes are independent of each other, so two of them must not
// declare the same name in one scope.
func (f *file) fresh(assign *ast.AssignStmt, stmt *ast.IfStmt) bool {
	scope := f.pass.TypesInfo.Scopes[stmt]
	if scope == nil {
		return false
	}
	outer := scope.Parent()
	for _, lhs := range assign.Lhs {
		id, ok := lhs.(*ast.Ident)
		if !ok {
			return false
		}
		if id.Name == "_" {
			continue
		}
		if _, obj := outer.LookupParent(id.Name, stmt.Pos()); obj != nil {
			return false // already declared: would redeclare or shadow
		}
		if outer.Lookup(id.Name) != nil {
			return false // declared later in the same block
		}
		if f.hoisted[hoist{outer, id.Name}] {
			return false // declared by an earlier fix
		}
	}
	for _, lhs := range assign.Lhs {
		if id := lhs.(*ast.Ident); id.Name != "_" {
			f.hoisted[hoist{outer, id.Name}] = true
		}
	}
	return true
}

// indent returns the whitespace that starts the line n begins on.
func (f *file) indent(n ast.Node) string {
	end := f.tok.Offset(n.Pos())
	start := end
	for start > 0 && f.src[start-1] != '\n' {
		start--
	}
	line := f.src[start:end]
	return string(line[:len(line)-len(strings.TrimLeft(string(line), " \t"))])
}
