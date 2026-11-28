package analyzer

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// imported returns the name under which the package at path can be used
// at stmt. If the file does not import it and add is set, the edits that
// do are returned as well. Every fix in a file carries the same import
// edits; the driver merges identical edits.
func (f *file) imported(stmt *ast.IfStmt, path string, add bool) (name string, edits []analysis.TextEdit, ok bool) {
	scope := f.pass.TypesInfo.Scopes[stmt]
	if scope == nil {
		return "", nil, false
	}
	name = path[strings.LastIndex(path, "/")+1:]
	for _, spec := range f.syntax.Imports {
		if p, _ := strconv.Unquote(spec.Path.Value); p != path {
			continue
		}
		if spec.Name != nil {
			name = spec.Name.Name
		} else if pkg, ok := f.pass.TypesInfo.Implicits[spec].(*types.PkgName); ok {
			name = pkg.Name()
		}
		// Blank and dot imports give no name; a local variable may hide it.
		_, obj := scope.LookupParent(name, stmt.Pos())
		pkg, ok := obj.(*types.PkgName)
		return name, nil, ok && pkg.Imported().Path() == path
	}
	if !add {
		return "", nil, false
	}
	if _, obj := scope.LookupParent(name, stmt.Pos()); obj != nil {
		return "", nil, false
	}
	edit, ok := f.addImport(path)
	return name, []analysis.TextEdit{edit}, ok
}

// addImport returns the edit that imports the package at path. A
// standard library package goes to the top of the import declaration,
// which must have parentheses for that. Any other package is kept apart
// from the standard library ones where there is a choice. gofmt sorts
// the import within its group.
func (f *file) addImport(path string) (edit analysis.TextEdit, ok bool) {
	spec := strconv.Quote(path)

	var decl *ast.GenDecl
	for _, d := range f.syntax.Decls {
		gen, ok := d.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			break // imports come first
		}
		if len(gen.Specs) == 1 && gen.Specs[0].(*ast.ImportSpec).Path.Value == `"C"` {
			continue // cgo preamble
		}
		decl = gen
		break
	}

	if isStdPath(path) {
		// Another edit may turn a lone import into a declaration with
		// parentheses, and two edits cannot do that.
		if decl == nil || !decl.Lparen.IsValid() || len(decl.Specs) == 0 ||
			f.tok.Line(decl.Specs[0].Pos()) == f.tok.Line(decl.Lparen) {
			return edit, false
		}
		pos := decl.Lparen + 1
		return analysis.TextEdit{Pos: pos, End: pos, NewText: []byte("\n\t" + spec)}, true
	}

	switch {
	case decl == nil:
		pos := f.syntax.Name.End()
		return analysis.TextEdit{Pos: pos, End: pos, NewText: []byte("\n\nimport " + spec)}, true

	case !decl.Lparen.IsValid():
		// import "testing"  =>  a parenthesized declaration with two groups.
		only := f.text(decl.Specs[0])
		return analysis.TextEdit{
			Pos:     decl.Pos(),
			End:     decl.End(),
			NewText: []byte("import (\n\t" + only + "\n\n\t" + spec + "\n)"),
		}, true
	}

	text := "\t" + spec + "\n"
	if n := len(decl.Specs); n == 0 {
		text = "\n" + text
	} else {
		last := decl.Specs[n-1].(*ast.ImportSpec)
		if f.tok.Line(last.End()) == f.tok.Line(decl.Rparen) {
			text = "\n" + text // import ("testing")
		}
		if isStd(last) {
			text = "\n" + text // start a group of its own
		}
	}
	return analysis.TextEdit{Pos: decl.Rparen, End: decl.Rparen, NewText: []byte(text)}, true
}

// isStd reports whether spec imports a standard library package, going by
// the convention that only other import paths start with a domain name.
func isStd(spec *ast.ImportSpec) bool {
	path, _ := strconv.Unquote(spec.Path.Value)
	return isStdPath(path)
}

func isStdPath(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}
