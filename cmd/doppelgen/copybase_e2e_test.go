// Package main. copybase_e2e_test.go - End-to-end test of --copy-base: Clone() starts from a
// copy of the struct, so a field added after generation is copied instead of zeroed.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

func TestE2E_CopyBase_NewFieldIsCopiedNotZeroed(t *testing.T) {
	dir, goTest := newTestModule(t, "example.com/cb")
	writeFile(t, dir, "app.go", `package app

type Inner struct{ N int }

type App struct {
	Name   string
	Inner  Inner
	Tags   []string
	Secret string `+"`doppel:\"-\"`"+`
	Shared []int  `+"`doppel:\"shallow\"`"+`
	// addField
}
`)
	generate := func(cb []string) error {
		return run(&types.GeneratorConfig{Packages: []string{dir}, TypeNames: []string{"App", "Inner"}, Tag: "doppel", CopyBase: cb})
	}
	if err := generate([]string{"*"}); err != nil {
		t.Fatal(err)
	}
	gen, _ := os.ReadFile(filepath.Join(dir, "app.clone_gen.go"))
	requireIn(t, string(gen), "c := *x", "c.Secret = *new(string)", "return &c, nil")
	if out, ok := goTest(); !ok {
		t.Fatalf("generated tests fail with --copy-base:\n%s", out)
	}

	// A field added without regenerating: the clone carries it over, and the field-list test
	// still fails and names it.
	src, _ := os.ReadFile(filepath.Join(dir, "app.go"))
	writeFile(t, dir, "app.go", strings.Replace(string(src), "// addField", "Level int", 1))
	writeFile(t, dir, "level_test.go", `package app

import "testing"

func TestNewFieldIsCopied(t *testing.T) {
	c, err := (&App{Level: 7, Secret: "s"}).Clone()
	if err != nil {
		t.Fatal(err)
	}
	if c.Level != 7 {
		t.Errorf("Level = %d, want 7 (copied from the original)", c.Level)
	}
	if c.Secret != "" {
		t.Errorf("Secret = %q, a doppel:\"-\" field must stay zero", c.Secret)
	}
}
`)
	out, ok := goTest()
	if ok {
		t.Fatalf("expected the field-list test to fail for the stale clone:\n%s", out)
	}
	requireIn(t, out, "--- PASS: TestNewFieldIsCopied", "--- FAIL: TestApp_Clone_FieldsUpToDate", "added:   Level int", "--copy-base")
}

func TestCopyBase_NamesATypeNotBeingGenerated(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/cb2\n\ngo 1.25\n")
	writeFile(t, dir, "a.go", "package a\n\ntype A struct{ N int }\n")
	err := run(&types.GeneratorConfig{Packages: []string{dir}, Tag: "doppel", CopyBase: []string{"Nope"}})
	if err == nil || !strings.Contains(err.Error(), `--copy-base names "Nope"`) {
		t.Fatalf("want an error naming Nope, got %v", err)
	}
}
