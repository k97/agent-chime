package main

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The Go linker silently ignores an -X name that does not exist, and release builds
// use -trimpath, so a typo would ship with analytics off and nothing would show it.
func TestLdflagsXNamesExist(t *testing.T) {
	task, err := os.ReadFile(filepath.Join("build", "darwin", "Taskfile.yml"))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, m := range regexp.MustCompile(`-X main\.(\w+)=`).FindAllStringSubmatch(string(task), -1) {
		names[m[1]] = true
	}
	for _, want := range []string{"release", "gaSecret"} {
		if !names[want] {
			t.Errorf("Taskfile.yml has no -X main.%s=: the regexp or the flags changed", want)
		}
	}

	ctxt := build.Default
	ctxt.BuildTags = []string{"production"}
	pkg, err := ctxt.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	decls := map[string]*ast.ValueSpec{}
	fset := token.NewFileSet()
	for _, f := range append(pkg.GoFiles, pkg.CgoFiles...) {
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, s := range gd.Specs {
				vs := s.(*ast.ValueSpec)
				for _, n := range vs.Names {
					decls[n.Name] = vs
				}
			}
		}
	}
	for name := range names {
		vs, ok := decls[name]
		if !ok {
			t.Errorf("-X main.%s= has no package-level var %s: the linker would ignore it", name, name)
			continue
		}
		if id, ok := vs.Type.(*ast.Ident); !ok || id.Name != "string" || len(vs.Values) != 0 {
			t.Errorf("main.%s must be declared `var %s string` with no initialiser", name, name)
		}
	}
}
