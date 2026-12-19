// Package main. cloneany_e2e_test.go - End-to-end test of doppel:"cloneany": an any field is
// deep-copied with util.CloneAny, with no Clone<Struct><Field> function to write.
package main

import (
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

func TestE2E_CloneAnyTag(t *testing.T) {
	dir, goTest := newTestModule(t, "example.com/anytag")
	writeFile(t, dir, "doc.go", `package doc

type Doc struct {
	Name string
	Meta any         `+"`doppel:\"cloneany\"`"+`
	Raw  interface{} `+"`doppel:\"cloneany\"`"+`
}
`)
	writeFile(t, dir, "doc_use_test.go", `package doc

import "testing"

func TestCloneAnyIsDeep(t *testing.T) {
	inner := map[string]any{"k": []any{"a"}}
	d := &Doc{Meta: map[string]any{"in": inner}, Raw: []any{1, "x"}}
	c, err := d.Clone()
	if err != nil {
		t.Fatal(err)
	}
	inner["k"].([]any)[0] = "changed"
	if got := c.Meta.(map[string]any)["in"].(map[string]any)["k"].([]any)[0]; got != "a" {
		t.Fatalf("clone shares Meta with the original: %v", got)
	}
}
`)
	cfg := &types.GeneratorConfig{Packages: []string{dir}, TypeNames: []string{"Doc"}, Tag: "doppel"}
	if err := run(cfg); err != nil {
		t.Fatalf("run(): %v", err)
	}
	out, ok := goTest()
	if !ok {
		t.Fatalf("cloneany module fails:\n%s", out)
	}
	requireIn(t, out, "--- PASS: TestCloneAnyIsDeep", "--- PASS: TestDoc_Clone_CopiesEveryField")
}

func TestCloneAnyTag_RejectsNonEmptyInterface(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/bad\n\ngo 1.25\n")
	writeFile(t, dir, "bad.go", "package bad\n\ntype Bad struct {\n\tS interface{ Area() float64 } `doppel:\"cloneany\"`\n}\n")
	err := run(&types.GeneratorConfig{Packages: []string{dir}, TypeNames: []string{"Bad"}, Tag: "doppel"})
	if err == nil || !strings.Contains(err.Error(), "cloneany needs a field of type any") {
		t.Fatalf("want a cloneany type error, got %v", err)
	}
}
