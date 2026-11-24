package analyzer

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// require returns the name under which testify's require package can be
// used at stmt, with the edits that import it if the file does not yet.
// Every fix in a file carries the same import edit; the driver merges
// identical edits.
func (f *file) require(stmt *ast.IfStmt) (name string, edits []analysis.TextEdit, ok bool) {
	scope := f.pass.TypesInfo.Scopes[stmt]
	if scope == nil {
		return "", nil, false
	}
	for _, spec := range f.syntax.Imports {
		if path, _ := strconv.Unquote(spec.Path.Value); path != requirePath {
			continue
		}
		name = "require"
		if spec.Name != nil {
			name = spec.Name.Name
		}
		// Blank and dot imports give no name; a local variable may hide it.
		_, obj := scope.LookupParent(name, stmt.Pos())
		pkg, ok := obj.(*types.PkgName)
		return name, nil, ok && pkg.Imported().Path() == requirePath
	}
	if _, obj := scope.LookupParent("require", stmt.Pos()); obj != nil {
		return "", nil, false
	}
	return "require", []analysis.TextEdit{f.addImport()}, true
}

// addImport returns the edit that imports testify's require package.
// Where it has a choice, it keeps the import apart from the standard
// library ones; gofmt sorts it within its group.
func (f *file) addImport() analysis.TextEdit {
	spec := strconv.Quote(requirePath)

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

	switch {
	case decl == nil:
		pos := f.syntax.Name.End()
		return analysis.TextEdit{Pos: pos, End: pos, NewText: []byte("\n\nimport " + spec)}

	case !decl.Lparen.IsValid():
		// import "testing"  =>  a parenthesized declaration with two groups.
		only := f.text(decl.Specs[0])
		return analysis.TextEdit{
			Pos:     decl.Pos(),
			End:     decl.End(),
			NewText: []byte("import (\n\t" + only + "\n\n\t" + spec + "\n)"),
		}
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
	return analysis.TextEdit{Pos: decl.Rparen, End: decl.Rparen, NewText: []byte(text)}
}

// isStd reports whether spec imports a standard library package, going by
// the convention that only other import paths start with a domain name.
func isStd(spec *ast.ImportSpec) bool {
	path, _ := strconv.Unquote(spec.Path.Value)
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}
