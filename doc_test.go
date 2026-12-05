package relay

import (
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"io/fs"
	"strings"
	"testing"
)

// TestAllExportedHaveDocs enforces AC-015 for the public package.
func TestAllExportedHaveDocs(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	files := []*ast.File{}
	for _, f := range pkgs["relay"].Files {
		files = append(files, f)
	}
	p, err := doc.NewFromFiles(fset, files, "github.com/zombocoder/go-freebsd-relay")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(p.Doc) == "" {
		t.Error("package has no doc comment")
	}
	check := func(kind, name, d string) {
		if strings.TrimSpace(d) == "" {
			t.Errorf("%s %s has no doc comment", kind, name)
		}
	}
	for _, v := range append(p.Consts, p.Vars...) {
		check("value", strings.Join(v.Names, ","), v.Doc)
	}
	for _, f := range p.Funcs {
		check("func", f.Name, f.Doc)
	}
	for _, ty := range p.Types {
		check("type", ty.Name, ty.Doc)
		for _, v := range append(ty.Consts, ty.Vars...) {
			check("value", strings.Join(v.Names, ","), v.Doc)
		}
		for _, f := range ty.Funcs {
			check("func", f.Name, f.Doc)
		}
		for _, m := range ty.Methods {
			check("method", ty.Name+"."+m.Name, m.Doc)
		}
	}
}
