// Package main. pointer_e2e_test.go - End-to-end test that an untagged pointer to a struct of
// another package is deep-copied, not shared. It used to be copied by assigning the pointer.
package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
	"github.com/seyallius/doppel/core"
)

func TestE2E_PointerToOtherPackageStruct_IsDeepCopied(t *testing.T) {
	dir, goTest := newTestModule(t, "example.com/app")
	writeFile(t, dir, "other/other.go", "package other\n\ntype Inner struct {\n\tN    int\n\tTags []string\n}\n")
	// A separate module: its types need a convention function, as a value of one always did.
	writeFile(t, dir, "ext/go.mod", "module example.com/ext\n\ngo 1.25\n")
	writeFile(t, dir, "ext/ext.go", "package ext\n\ntype Conn struct{ Host string }\n")
	writeFile(t, dir, "go.mod", readFile(t, dir, "go.mod")+"\nrequire example.com/ext v0.0.0\n\nreplace example.com/ext => ./ext\n")
	writeFile(t, dir, "object/object.go", `package object

import (
	"example.com/app/other"
	"example.com/ext"
)

type Outer struct {
	P    *other.Inner
	Pool *ext.Conn
	Same *other.Inner `+"`doppel:\"shallow\"`"+`
}

func CloneOuterPool(c *ext.Conn) (*ext.Conn, error) {
	if c == nil {
		return nil, nil
	}
	v := *c
	return &v, nil
}
`)
	writeFile(t, dir, "object/independence_test.go", `package object

import (
	"testing"

	"example.com/app/other"
	"example.com/ext"
)

func TestOuter_PointerFieldsAreNotShared(t *testing.T) {
	in := &other.Inner{N: 1, Tags: []string{"a"}}
	o := &Outer{P: in, Pool: &ext.Conn{Host: "h"}, Same: in}
	c, err := o.Clone()
	if err != nil {
		t.Fatal(err)
	}
	if c.P == o.P || c.P.N != 1 || c.P.Tags[0] != "a" {
		t.Fatalf("P not deep-copied: %+v", c.P)
	}
	in.N, in.Tags[0] = 2, "changed"
	if c.P.N != 1 || c.P.Tags[0] != "a" {
		t.Errorf("mutating the original changed the clone's P: %+v", c.P)
	}
	if c.Pool == o.Pool {
		t.Error("third-party pointer shared")
	}
	if c.Same != o.Same {
		t.Error("a shallow pointer must stay shared")
	}
}
`)
	// Both packages, so other.Inner gets the Clone() that Outer calls on it.
	cfg := &types.GeneratorConfig{Packages: []string{dir + "/object", dir + "/other"}, Tag: "doppel"}
	if err := run(cfg); err != nil {
		t.Fatalf("run(): %v", err)
	}
	if out, ok := goTest(); !ok {
		t.Fatalf("generated tests or the independence test fail:\n%s", out)
	} else {
		requireIn(t, out, "--- PASS: TestOuter_PointerFieldsAreNotShared", "--- PASS: TestOuter_Clone_MutationIndependence")
	}
	if !strings.Contains(readFile(t, dir, "object/outer.clone_gen.go"), "manual.ClonePointer(x.P,") {
		t.Error("P is not cloned with ClonePointer")
	}
}

func TestWarnSharedFields(t *testing.T) {
	// Not parallel: it swaps os.Stderr.
	out := captureStderr(t, func() {
		warnSharedFields([]string{"T"}, types.TypeInfo{"T": {Name: "T", Fields: []types.FieldInfo{
			deepUnknown("PP", "**int"), deepUnknown("Arr", "[2]*int"), deepUnknown("Fn", "func()"), deepUnknown("Plain", "[2]int"),
		}}})
	})
	for _, want := range []string{"T.PP (**int)", "T.Arr ([2]*int)", `doppel:"shallow"`} {
		if !strings.Contains(out, want) {
			t.Errorf("warning lacks %q:\n%s", want, out)
		}
	}
	for _, not := range []string{"T.Fn", "T.Plain"} {
		if strings.Contains(out, not) {
			t.Errorf("unexpected warning for %s:\n%s", not, out)
		}
	}
}

func deepUnknown(name, typ string) types.FieldInfo {
	return types.FieldInfo{Name: name, Type: typ, TypeExpr: typ, Directive: core.TagDirective{Deep: true}, TypeCategory: types.CatUnknown}
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func captureStderr(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	f()
	os.Stderr = old
	_ = w.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}
