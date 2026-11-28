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
	"golang.org/x/tools/go/cfg"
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
	sh := &shared{
		hoisted: map[hoist]claim{},
		merged:  map[*types.Scope]bool{},
		cfgs:    map[ast.Node]*cfg.CFG{},
	}
	var reports []*report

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
			f = newFile(pass, syntax, sh)
			files[syntax] = f
		}
		if f.skip {
			return true
		}

		assertion := "Error"
		if g.wantNil {
			assertion = "NoError"
		}
		r := &report{
			pos:       g.stmt.Pos(),
			end:       g.stmt.End(),
			message:   fmt.Sprintf("error guard should use require.%s", assertion),
			assertion: assertion,
		}
		reports = append(reports, r)
		if reason := f.rewrite(g, r, stack); reason != "" {
			r.message += "; not rewritten: " + reason
		}
		return true
	})

	// Reported last: the fix of a guard that declares a variable also
	// carries the edits of the later guards that assign to it.
	for _, r := range reports {
		d := analysis.Diagnostic{Pos: r.pos, End: r.end, Message: r.message}
		if r.edits != nil {
			d.SuggestedFixes = []analysis.SuggestedFix{{
				Message:   "Rewrite with require." + r.assertion,
				TextEdits: r.edits,
			}}
		}
		pass.Report(d)
	}
	return nil, nil
}

// A report is the diagnostic of one guard, held back until the whole
// package has been visited.
type report struct {
	pos, end  token.Pos
	message   string
	assertion string
	edits     []analysis.TextEdit // the fix, if any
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

// A hoist names a variable that a fix declares in scope.
type hoist struct {
	scope *types.Scope
	name  string
}

// A claim tells which fix declares a hoisted variable, and its type.
type claim struct {
	by  *report
	typ types.Type
}

// shared is what the files of a package have in common.
type shared struct {
	hoisted map[hoist]claim       // declarations moved by the fixes so far
	merged  map[*types.Scope]bool // else blocks that a fix dissolves into their enclosing scope
	cfgs    map[ast.Node]*cfg.CFG // by function declaration or literal
}

// A file holds what is needed to produce edits for one source file.
type file struct {
	*shared
	pass   *analysis.Pass
	syntax *ast.File
	src    []byte
	tok    *token.File
	skip   bool // generated or unreadable
}

func newFile(pass *analysis.Pass, syntax *ast.File, sh *shared) *file {
	f := &file{shared: sh, pass: pass, syntax: syntax, tok: pass.Fset.File(syntax.FileStart)}
	src, err := pass.ReadFile(f.tok.Name())
	f.src = src
	f.skip = err != nil || ast.IsGenerated(syntax)
	return f
}

func (f *file) text(n ast.Node) string {
	return string(f.src[f.tok.Offset(n.Pos()):f.tok.Offset(n.End())])
}

// rewrite gives r the edits that replace g with a require assertion, or
// returns the reason why that cannot be done safely.
func (f *file) rewrite(g guard, r *report, stack []ast.Node) (reason string) {
	// The assertion replaces the guard up to its else branch, which stays.
	header := g.stmt.End()
	switch e := g.stmt.Else.(type) {
	case *ast.BlockStmt:
		header = e.Lbrace + 1
	case *ast.IfStmt:
		header = e.Pos()
	}
	switch {
	case !inStatementList(stack):
		return "it is not a statement of its own"
	case inGoroutine(stack):
		return "it runs in a goroutine, where FailNow must not be called"
	case f.hasComment(g.stmt.Pos(), header):
		return "it contains a comment"
	}
	if reason := f.elseBranch(g); reason != "" {
		return reason
	}

	pkg, imports, ok := f.imported(g.stmt, requirePath, true)
	if !ok {
		return "the name `require` means something else here"
	}
	msg, reason := f.message(g)
	if reason != "" {
		return reason
	}
	args, formatted := msg.args, msg.formatted
	imports = append(imports, msg.imports...)
	in, reason := f.init(g, stack)
	if reason != "" {
		return reason
	}

	assertion := r.assertion
	if formatted {
		assertion += "f"
	}
	operands := append([]string{f.text(g.recv), in.subject}, args...)
	stmt := fmt.Sprintf("%s.%s(%s)", pkg, assertion, strings.Join(operands, ", "))
	if in.before != "" {
		stmt = in.before + "\n" + f.indent(g.stmt) + stmt
	}
	edits := append([]analysis.TextEdit{{
		Pos:     g.stmt.Pos(),
		End:     g.stmt.Body.End(),
		NewText: []byte(stmt),
	}}, f.spliceElse(g)...)
	edits = append(edits, in.also...)

	// Nothing can fail from here on: record what the fix changes for the
	// guards that follow.
	by := r
	if in.leader != nil {
		by = in.leader
	}
	outer := f.pass.TypesInfo.Scopes[g.stmt].Parent()
	for _, v := range in.declares {
		f.hoisted[hoist{outer, v.Name()}] = claim{by, v.Type()}
	}
	if e, ok := g.stmt.Else.(*ast.BlockStmt); ok {
		f.merged[f.pass.TypesInfo.Scopes[e]] = true
	}
	if in.leader != nil {
		// The assignment only compiles along with the declaration, so
		// both go into one fix.
		in.leader.edits = append(in.leader.edits, edits...)
		r.message += fmt.Sprintf("; rewritten by the fix of the guard on line %d, which declares its variable",
			f.tok.Line(in.leader.pos))
		return ""
	}
	r.edits = append(imports, edits...)
	return ""
}

// elseBranch returns the reason why the else branch of g cannot follow
// the assertion as statements of the enclosing block, if any.
func (f *file) elseBranch(g guard) (reason string) {
	info := f.pass.TypesInfo
	switch e := g.stmt.Else.(type) {
	case *ast.BlockStmt:
		if scope := info.Scopes[e]; scope == nil || scope.Len() > 0 {
			return "its else branch declares names"
		}
	case *ast.IfStmt:
		// Once on its own, such a branch would be rewritten by the next
		// run, and one run must be enough.
		for s := e; s != nil; s, _ = s.Else.(*ast.IfStmt) {
			if _, ok := matchGuard(info, s); ok {
				return "its else branch is another guard"
			}
		}
	}
	return ""
}

// spliceElse returns the edits that leave the else branch of g, if any,
// as statements that follow the assertion. The branch itself is not
// touched, so that the guards it contains can be rewritten as well.
func (f *file) spliceElse(g guard) []analysis.TextEdit {
	newline := []byte("\n" + f.indent(g.stmt))
	switch e := g.stmt.Else.(type) {
	case *ast.IfStmt:
		// "} else if" => "if" on its own line
		return []analysis.TextEdit{{Pos: g.stmt.Body.End(), End: e.Pos(), NewText: newline}}

	case *ast.BlockStmt:
		// "} else {" and the closing brace go.
		start, end := f.tok.Offset(e.Lbrace)+1, f.tok.Offset(e.Rbrace)
		first := start
		for first < end && (f.src[first] == ' ' || f.src[first] == '\t' || f.src[first] == '\r') {
			first++
		}
		if first == end || f.src[first] == '\n' {
			newline = nil // the body starts on a line of its own, or is empty
		}
		last := end
		for last > start && strings.ContainsRune(" \t\r\n", rune(f.src[last-1])) {
			last--
		}
		return []analysis.TextEdit{
			{Pos: g.stmt.Body.End(), End: e.Lbrace + 1, NewText: newline},
			{Pos: f.tok.Pos(last), End: e.Rbrace + 1},
		}
	}
	return nil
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

// statements returns the statement list that n holds.
func statements(n ast.Node) []ast.Stmt {
	switch n := n.(type) {
	case *ast.BlockStmt:
		return n.List
	case *ast.CaseClause:
		return n.Body
	case *ast.CommClause:
		return n.Body
	}
	return nil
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

// hasComment reports whether a comment starts between from and to.
func (f *file) hasComment(from, to token.Pos) bool {
	for _, group := range f.syntax.Comments {
		if from < group.Pos() && group.Pos() < to {
			return true
		}
	}
	return false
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
