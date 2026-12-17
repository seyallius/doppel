package parser_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/parser"
	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

// TestParseProject_NamedNonStructTypes checks that fields whose declared type is a named
// non-struct type are classified by the underlying type, including types of another project
// package whose directory name differs from its package name.
func TestParseProject_NamedNonStructTypes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":               "module example.com/m\n\ngo 1.25\n",
		"pipeline/types/pt.go": "package pt\n\ntype Status string\ntype Shape interface{ Area() float64 }\ntype Tags []string\n",
		"object/o.go": `package object

import "example.com/m/pipeline/types"

type Names []string

type T struct {
	A  any
	S  pt.Status
	Sh pt.Shape
	G  pt.Tags
	N  Names
	P  *pt.Status
	E  []pt.Status
}
`,
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	res, err := parser.ParseProject(filepath.Join(root, "object"), "doppel", "")
	if err != nil {
		t.Fatal(err)
	}
	info := res.Structs["T"]
	fields := map[string]types.FieldInfo{}
	for _, f := range info.Fields {
		fields[f.Name] = f
	}

	check := func(name string, got, want any) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	check("A category", fields["A"].TypeCategory, types.CatInterface)
	check("S category", fields["S"].TypeCategory, types.CatPrimitive)
	check("S underlying", fields["S"].UnderlyingType, "string")
	check("S type", fields["S"].Type, "pt.Status") // declared name kept for generated code
	check("Sh category", fields["Sh"].TypeCategory, types.CatInterface)
	check("Sh underlying", fields["Sh"].UnderlyingType, "interface{Area() float64}")
	check("G category", fields["G"].TypeCategory, types.CatSlice)
	check("G elem", fields["G"].ElemType, "string")
	check("N category", fields["N"].TypeCategory, types.CatSlice)
	check("N elem", fields["N"].ElemType, "string")
	check("P category", fields["P"].TypeCategory, types.CatPtrPrimitive)
	check("P underlying", fields["P"].PointedToUnderlyingType, "string")
	check("E elem alias", fields["E"].ElemIsPrimitiveAlias, true)

	// Directory "types", package "pt": the alias must be recorded so generated files resolve pt.
	var alias string
	for _, imp := range info.Imports {
		if imp.Path == "example.com/m/pipeline/types" {
			alias = imp.Alias
		}
	}
	check("import alias", alias, "pt")
}
