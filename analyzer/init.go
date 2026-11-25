package analyzer

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/cfg"
)

// Reasons why an init statement cannot leave its guard.
const (
	notAssignment = "its init statement is not an assignment"
	namesInUse    = "its init statement declares names already in use in the enclosing scope"
	overwrites    = "its init statement would overwrite a variable that is still in use"
	hides         = "its init statement would hide a variable that is used afterwards"
	declaredAgain = "its init statement declares a name that the enclosing scope declares later"
	escapes       = "its else branch uses the variables of its init statement in a function literal"
)

// An initPlan tells what becomes of the init statement of a guard.
type initPlan struct {
	before   string              // statement to run before the assertion
	subject  string              // expression that the assertion checks
	declares []*types.Var        // variables that before adds to the enclosing scope
	leader   *report             // fix that declares the variable that before assigns to
	also     []analysis.TextEdit // changes to later statements that before requires
}

// init decides how the init statement of g leaves the guard, or returns
// the reason why it cannot.
//
//	if err := f(); err != nil      require.NoError(t, f())
//	if x, err = f(); err != nil    x, err = f(), then the assertion
//	if x, err := f(); err != nil   x, err := f(), then the assertion
//
// The last form adds names to the enclosing scope, which must not have
// them. The exception is the error itself, see reuse.
func (f *file) init(g guard, stack []ast.Node) (plan initPlan, reason string) {
	info := f.pass.TypesInfo
	plan.subject = f.text(g.err)
	if g.stmt.Init == nil {
		return plan, ""
	}
	assign, ok := g.stmt.Init.(*ast.AssignStmt)
	switch {
	case !ok || assign.Tok != token.ASSIGN && assign.Tok != token.DEFINE:
		return plan, notAssignment
	case assign.Tok == token.ASSIGN:
		plan.before = f.text(assign)
		return plan, ""
	}

	var vars []*types.Var
	for _, lhs := range assign.Lhs {
		id, _ := lhs.(*ast.Ident)
		if id == nil {
			return plan, notAssignment
		}
		if id.Name == "_" {
			continue
		}
		v, _ := info.Defs[id].(*types.Var)
		if v == nil {
			return plan, namesInUse
		}
		vars = append(vars, v)
	}

	used, inLit := f.elseUses(g.stmt.Else, vars)
	if inLit {
		// The literal may run at any time, and by then the variable
		// could be shared with other statements.
		return plan, escapes
	}
	if !used && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 && len(vars) == 1 && f.isVar(g.err, vars[0]) {
		plan.subject = f.text(assign.Rhs[0])
		return plan, ""
	}

	scope := info.Scopes[g.stmt]
	if scope == nil {
		return plan, namesInUse
	}
	outer := scope.Parent()
	var free, taken []*types.Var
	for _, v := range vars {
		_, obj := outer.LookupParent(v.Name(), g.stmt.Pos())
		_, claimed := f.hoisted[hoist{outer, v.Name()}]
		if obj == nil && outer.Lookup(v.Name()) == nil && !claimed {
			free = append(free, v)
		} else {
			taken = append(taken, v)
		}
	}
	switch {
	case len(taken) == 0:
		plan.before, plan.declares = f.text(assign), free
	case len(taken) == 1 && f.isVar(g.err, taken[0]):
		if reason := f.reuse(g, assign, taken[0], free, stack, &plan); reason != "" {
			return plan, reason
		}
	default:
		return plan, namesInUse
	}
	if len(plan.declares) > 0 && f.merged[outer] {
		// This scope is an else block that another fix dissolves into
		// its own enclosing scope, which was not checked for these names.
		return plan, namesInUse
	}
	return plan, ""
}

// reuse plans the init statement of g when the error v that it declares
// and tests has a name that is taken, as in
//
//	if _, err := f(); err != nil
//
// free holds the other variables the statement declares. Depending on
// what the name stands for at the guard, the statement
//
//   - assigns to the variable of that name, when its value is not read
//     again before it is set;
//   - assigns to the variable an earlier fix has declared in this scope;
//   - declares the variable that a later statement of this scope then
//     only assigns to, instead of declaring it;
//   - declares a variable that hides an outer one for the rest of the
//     block, when the outer one is not used there.
func (f *file) reuse(g guard, assign *ast.AssignStmt, v *types.Var, free []*types.Var, stack []ast.Node, plan *initPlan) (reason string) {
	outer := f.pass.TypesInfo.Scopes[g.stmt].Parent()
	_, obj := outer.LookupParent(v.Name(), g.stmt.Pos())
	c, claimed := f.hoisted[hoist{outer, v.Name()}]
	later := outer.Lookup(v.Name())

	define := f.text(assign)
	set := define // "x, err := f()" assigns to an err of the same scope
	if len(free) == 0 {
		tok := f.tok.Offset(assign.TokPos)
		set = string(f.src[f.tok.Offset(assign.Pos()):tok]) + "=" + string(f.src[tok+len(":="):f.tok.Offset(assign.End())])
	}

	switch {
	case obj != nil && obj.Parent() == outer:
		if !f.dead(obj, g, stack) {
			return overwrites
		}
		plan.before, plan.declares = set, free

	case claimed:
		if !types.Identical(c.typ, errorType) {
			return namesInUse
		}
		plan.before, plan.declares, plan.leader = set, free, c.by

	case later != nil:
		also, ok := f.redeclare(later, stack)
		if !ok {
			return declaredAgain
		}
		if obj != nil && f.usedAfter(obj, g.stmt, stack) {
			return hides
		}
		plan.before, plan.declares, plan.also = define, append(free, v), also

	case len(free) == 0 && f.dead(obj, g, stack):
		plan.before = set

	case f.usedAfter(obj, g.stmt, stack):
		return hides

	default:
		plan.before, plan.declares = define, append(free, v)
	}
	return ""
}

// isVar reports whether e is a plain reference to v.
func (f *file) isVar(e ast.Expr, v *types.Var) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && f.pass.TypesInfo.Uses[id] == v
}

// elseUses reports whether the else branch refers to any of vars, and
// whether it does so in a function literal.
func (f *file) elseUses(branch ast.Stmt, vars []*types.Var) (used, inLit bool) {
	if branch == nil {
		return false, false
	}
	uses := func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return false
		}
		for _, v := range vars {
			if f.pass.TypesInfo.Uses[id] == v {
				return true
			}
		}
		return false
	}
	ast.Inspect(branch, func(n ast.Node) bool {
		if lit, ok := n.(*ast.FuncLit); ok {
			ast.Inspect(lit, func(n ast.Node) bool {
				inLit = inLit || uses(n)
				return !inLit
			})
			return false
		}
		used = used || uses(n)
		return true
	})
	return used || inLit, inLit
}

// usedAfter reports whether obj is referred to after stmt in the
// statement list that holds it.
func (f *file) usedAfter(obj types.Object, stmt ast.Stmt, stack []ast.Node) bool {
	found := false
	ast.Inspect(stack[len(stack)-2], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Pos() > stmt.End() && f.pass.TypesInfo.Uses[id] == obj {
			found = true
		}
		return !found
	})
	return found
}

// redeclare reports whether later, an error that the statement list of
// the guard declares after it, can be declared before that: by a short
// variable declaration, which then assigns to it. If that leaves the
// declaration without a new variable, the edit that turns it into an
// assignment is returned.
func (f *file) redeclare(later types.Object, stack []ast.Node) (edits []analysis.TextEdit, ok bool) {
	info := f.pass.TypesInfo
	if v, ok := later.(*types.Var); !ok || !types.Identical(v.Type(), errorType) {
		return nil, false
	}
	for _, stmt := range statements(stack[len(stack)-2]) {
		assign, ok := stmt.(*ast.AssignStmt)
		if !ok || assign.Tok != token.DEFINE {
			continue
		}
		found, others := false, false
		for _, lhs := range assign.Lhs {
			id, ok := lhs.(*ast.Ident)
			switch {
			case !ok || id.Name == "_":
			case info.Defs[id] == later:
				found = true
			case info.Defs[id] != nil:
				others = true
			}
		}
		if found && !others {
			edits = []analysis.TextEdit{{
				Pos:     assign.TokPos,
				End:     assign.TokPos + token.Pos(len(":=")),
				NewText: []byte("="),
			}}
		}
		if found {
			return edits, true
		}
	}
	return nil, false // declared by a var statement
}

// dead reports whether the value of obj at the end of the header of g is
// never read: every path from there sets obj before using it. Then the
// init statement of g may set obj instead of a variable of its own.
//
// Only an error variable local to the innermost function qualifies, and
// only if no function literal refers to it and its address is not
// taken: the paths of the function are then the only way to reach it.
func (f *file) dead(obj types.Object, g guard, stack []ast.Node) bool {
	info := f.pass.TypesInfo
	v, ok := obj.(*types.Var)
	if !ok || v.IsField() || !types.Identical(v.Type(), errorType) {
		return false
	}

	var fn ast.Node
	var body *ast.BlockStmt
	for i := len(stack) - 1; i >= 0 && fn == nil; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncDecl:
			fn, body = n, n.Body
		case *ast.FuncLit:
			fn, body = n, n.Body
		}
	}
	// Declared in the body: neither a variable of an enclosing function
	// nor a parameter or result, which a return statement reads.
	if body == nil || v.Pos() < body.Pos() || v.Pos() >= body.End() {
		return false
	}

	shared := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			ast.Inspect(n, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && info.Uses[id] == v {
					shared = true
				}
				return !shared
			})
			return false
		case *ast.UnaryExpr:
			if id, ok := ast.Unparen(n.X).(*ast.Ident); ok && n.Op == token.AND && info.Uses[id] == v {
				shared = true
			}
		}
		return !shared
	})
	if shared {
		return false
	}

	graph := f.cfgs[fn]
	if graph == nil {
		// Every call is taken to return: more paths, never fewer.
		graph = cfg.New(body, func(*ast.CallExpr) bool { return true })
		f.cfgs[fn] = graph
	}
	// Where control goes when the guard does not fail the test.
	kind := cfg.KindIfDone
	if g.stmt.Else != nil {
		kind = cfg.KindIfElse
	}
	var work []*cfg.Block
	for _, b := range graph.Blocks {
		if b.Stmt == g.stmt && b.Kind == kind {
			work = append(work, b)
		}
	}
	if len(work) != 1 {
		return false
	}

	seen := map[*cfg.Block]bool{}
	for len(work) > 0 {
		b := work[len(work)-1]
		work = work[:len(work)-1]
		if seen[b] {
			continue
		}
		seen[b] = true
		set := false
		for _, n := range b.Nodes {
			var read bool
			if read, set = f.access(n, v); read {
				return false
			}
			if set {
				break
			}
		}
		if !set {
			work = append(work, b.Succs...)
		}
	}
	return true
}

// access reports how the control-flow node n treats v: whether it reads
// it, or else whether it sets it. Declaring v sets it as well: a loop
// reaches the declaration again.
func (f *file) access(n ast.Node, v *types.Var) (read, set bool) {
	info := f.pass.TypesInfo
	targets := map[*ast.Ident]bool{}
	target := func(e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok && (info.Uses[id] == v || info.Defs[id] == v) {
			targets[id] = true
		}
	}
	switch n := n.(type) {
	case *ast.AssignStmt:
		if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
			for _, lhs := range n.Lhs {
				target(lhs)
			}
		}
	case *ast.DeclStmt:
		if decl, ok := n.Decl.(*ast.GenDecl); ok {
			for _, spec := range decl.Specs {
				if spec, ok := spec.(*ast.ValueSpec); ok {
					for _, name := range spec.Names {
						target(name)
					}
				}
			}
		}
	}
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && info.Uses[id] == v && !targets[id] {
			read = true
		}
		return !read
	})
	return read, !read && len(targets) > 0
}
