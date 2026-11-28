package analyzer

import (
	"go/ast"
	"go/token"
	"go/types"
	"go/version"
)

// Fatal evaluates its arguments when the guard fails; an assertion
// evaluates its message arguments every time. What could not be nil, or
// did not matter, on the failing path may panic on the other one:
//
//	if err == nil {
//		t.Fatalf("expected an error, got %v", *resp)
//	}
//
// Reasons why a message argument cannot be evaluated every time.
const (
	derefs    = "its message dereferences a pointer, which may be nil when the guard does not fail"
	evaluates = "its message evaluates what may panic or have effects when the guard does not fail"
)

// eager returns arg as it can be given to an assertion, where it is
// evaluated whether the test fails or not. verb is how the message
// prints it, or 0 if that is not known. cmp tells that the result uses
// the standard cmp package under the name given.
//
// A dereference *p, which panics on a nil p, is replaced when p points to
//
//   - a struct, an array, a slice or a map printed with %v: by p itself,
//     which fmt prints the same behind a "&";
//   - anything else: by *cmp.Or(p, new(T)), which is the zero value of
//     its type T for a nil p.
//
// Any other dereference, and anything else that may panic or have
// effects, such as a call, is refused.
func (f *file) eager(g guard, arg ast.Expr, verb byte, cmp string) (text string, usesCmp bool, reason string) {
	star, ok := ast.Unparen(arg).(*ast.StarExpr)
	if !ok {
		return f.text(arg), false, f.hazard(arg)
	}
	if reason := f.hazard(star.X); reason != "" {
		return "", false, reason
	}
	ptr, ok := f.pass.TypesInfo.TypeOf(star.X).Underlying().(*types.Pointer)
	if !ok {
		return "", false, derefs
	}
	elem := ptr.Elem()
	switch elem.Underlying().(type) {
	case *types.Struct, *types.Array, *types.Slice, *types.Map:
		if verb != 'v' {
			return "", false, derefs
		}
		return f.text(star.X), false, ""
	}

	// cmp.Or takes pointers, which compare whatever they point to. It
	// dates from Go 1.22.
	name, ok := f.typeName(g, elem)
	lang := f.pass.TypesInfo.FileVersions[f.syntax]
	if !ok || cmp == "" || lang != "" && version.Compare(lang, "go1.22") < 0 {
		return "", false, derefs
	}
	return "*" + cmp + ".Or(" + f.text(star.X) + ", new(" + name + "))", true, ""
}

// typeName returns how the type t is written at g, if it has a name
// there or is a pointer to a type that has one.
func (f *file) typeName(g guard, t types.Type) (string, bool) {
	scope := f.pass.TypesInfo.Scopes[g.stmt]
	if scope == nil {
		return "", false
	}
	var obj types.Object
	switch t := t.(type) {
	case *types.Pointer:
		name, ok := f.typeName(g, t.Elem())
		return "*" + name, ok
	case *types.Basic:
		obj = types.Universe.Lookup(t.Name())
	case *types.Alias:
		if t.TypeArgs().Len() == 0 {
			obj = t.Obj()
		}
	case *types.Named:
		if t.TypeArgs().Len() == 0 {
			obj = t.Obj()
		}
	case *types.TypeParam:
		obj = t.Obj()
	}
	if obj == nil {
		return "", false
	}
	if obj.Pkg() == nil || obj.Pkg() == f.pass.Pkg {
		_, found := scope.LookupParent(obj.Name(), g.stmt.Pos())
		return obj.Name(), found == obj
	}
	pkg, _, ok := f.imported(g.stmt, obj.Pkg().Path(), false)
	return pkg + "." + obj.Name(), ok && obj.Exported()
}

// hazard returns the reason why e cannot be evaluated whether the test
// fails or not, if there is one: it may panic, block or have effects.
func (f *file) hazard(e ast.Expr) (reason string) {
	info := f.pass.TypesInfo
	first := func(exprs ...ast.Expr) string {
		for _, e := range exprs {
			if reason := f.hazard(e); reason != "" {
				return reason
			}
		}
		return ""
	}
	under := func(e ast.Expr) types.Type {
		if t := info.TypeOf(e); t != nil {
			return t.Underlying()
		}
		return nil
	}

	switch e := e.(type) {
	case nil, *ast.Ident, *ast.BasicLit, *ast.FuncLit:
		return ""

	case *ast.ParenExpr:
		return f.hazard(e.X)

	case *ast.SelectorExpr:
		sel := info.Selections[e]
		switch {
		case sel == nil:
			return "" // qualified identifier
		case sel.Kind() != types.FieldVal:
			return evaluates // a method value needs its receiver
		case sel.Indirect():
			return derefs // p.f is (*p).f
		}
		return f.hazard(e.X)

	case *ast.StarExpr:
		return derefs

	case *ast.UnaryExpr:
		if e.Op == token.ARROW {
			return evaluates
		}
		return f.hazard(e.X)

	case *ast.BinaryExpr:
		constant := info.Types[e.Y].Value != nil
		switch e.Op {
		case token.QUO, token.REM, token.SHL, token.SHR:
			// Division by zero, negative shift count.
			if basic, ok := under(e.Y).(*types.Basic); !constant && (!ok || basic.Info()&types.IsInteger != 0) {
				return evaluates
			}
		case token.EQL, token.NEQ:
			// Comparing interfaces panics on values that cannot be compared.
			if types.IsInterface(info.TypeOf(e.X)) && types.IsInterface(info.TypeOf(e.Y)) {
				return evaluates
			}
		}
		return first(e.X, e.Y)

	case *ast.CallExpr:
		switch fun := info.Types[e.Fun]; {
		case fun.IsType():
			// Only the conversion of a slice to an array may panic.
			switch t := under(e).(type) {
			case *types.Array:
				return evaluates
			case *types.Pointer:
				if _, ok := t.Elem().Underlying().(*types.Array); ok {
					return evaluates
				}
			}
			return first(e.Args...)
		case fun.IsBuiltin():
			if id, ok := ast.Unparen(e.Fun).(*ast.Ident); ok {
				switch id.Name {
				case "len", "cap", "min", "max", "real", "imag", "complex":
					return first(e.Args...)
				}
			}
		}
		return evaluates

	case *ast.IndexExpr:
		switch t := under(e.X).(type) {
		case *types.Map:
			if types.IsInterface(t.Key()) {
				return evaluates // a key that cannot be hashed
			}
			return first(e.X, e.Index)
		case *types.Array:
			if info.Types[e.Index].Value != nil {
				return f.hazard(e.X) // in range, or it would not compile
			}
		}
		return evaluates

	case *ast.CompositeLit:
		return first(e.Elts...)

	case *ast.KeyValueExpr:
		return first(e.Key, e.Value)
	}
	return evaluates // slice expression, type assertion, ...
}

// verbs returns the verbs of format that take an operand, in order, or
// false if operands cannot be matched to them by counting.
func verbs(format string) (list []byte, ok bool) {
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		for i++; i < len(format) && (format[i] == '+' || format[i] == '-' || format[i] == '#' ||
			format[i] == ' ' || format[i] == '.' || '0' <= format[i] && format[i] <= '9'); i++ {
		}
		switch {
		case i == len(format) || format[i] == '[' || format[i] == '*':
			return nil, false
		case format[i] != '%':
			list = append(list, format[i])
		}
	}
	return list, true
}
