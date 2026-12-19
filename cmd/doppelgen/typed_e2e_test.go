// Package main. typed_e2e_test.go - End-to-end test of the fields the type checker settles:
// types the text-based classifier took for structs (a type defined on an imported type, a named
// slice or map of another package's types) used to get `x.F.Clone()` and did not compile.
package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

func TestE2E_TypesTheClassifierCannotSee_GenerateCompilingCode(t *testing.T) {
	dir, goTest := newTestModule(t, "example.com/lim")
	src := filepath.Join("testdata", "golden", "limits")
	for _, f := range []string{"ext/go.mod", "ext/ext.go", "pt/pt.go", "obj/obj.go"} {
		b, err := os.ReadFile(filepath.Join(src, f))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, f, string(b))
	}
	writeFile(t, dir, "go.mod", readFile(t, dir, "go.mod")+"\nrequire example.com/ext v0.0.0\n\nreplace example.com/ext => ./ext\n")
	writeFile(t, dir, "obj/independence_test.go", `package obj

import (
	"testing"

	"example.com/lim/pt"
)

func TestHolder_NamedSliceAndMapAreCopied(t *testing.T) {
	h := &Holder{W: "w", Its: pt.Items{{N: 1}}, By: pt.ByName{"a": {N: 2}}}
	c, err := h.Clone()
	if err != nil {
		t.Fatal(err)
	}
	h.Its[0].N, h.By["a"] = 9, pt.Item{N: 9}
	if c.W != "w" || c.Its[0].N != 1 || c.By["a"].N != 2 {
		t.Errorf("clone changed with the original: %+v", c)
	}
}
`)
	cfg := &types.GeneratorConfig{Packages: []string{dir + "/obj", dir + "/pt"}, Tag: "doppel"}
	if err := run(cfg); err != nil {
		t.Fatalf("run(): %v", err)
	}
	out, ok := goTest()
	if !ok {
		t.Fatalf("generated code for settled fields fails:\n%s", out)
	}
	requireIn(t, out, "--- PASS: TestHolder_NamedSliceAndMapAreCopied", "--- PASS: TestHolder_Clone_CopiesEveryField")
}
