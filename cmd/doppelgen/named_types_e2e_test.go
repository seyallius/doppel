// Package main. named_types_e2e_test.go - End-to-end test for fields whose type is a named
// non-struct type (any, a named string, a named slice...) or an interface. Their generated
// tests used to write T{} and not compile; this generates for every tag and runs go test.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

// namedTypesPkg is a project package of named types, like casdoor's pipelineTypes: a field
// that names one of them is a selector the generator has to look up in another package.
const namedTypesPkg = `package pt

type Str string
type Int int
type Bool bool
type Names []string
type Attrs map[string]int
type Shape interface{ Area() float64 }
type IntPtr *int
type Handler func()
type Events chan int
`

// namedFields returns one field per named type, each tagged tag, with names ending in suffix.
func namedFields(tag, suffix string) string {
	var b strings.Builder
	for _, f := range [][2]string{
		{"Any", "any"},
		{"Str", "pt.Str"}, {"Int", "pt.Int"}, {"Bool", "pt.Bool"}, {"Names", "pt.Names"}, {"Attrs", "pt.Attrs"},
		{"LStr", "LocalStr"}, {"LInt", "LocalInt"}, {"LBool", "LocalBool"}, {"LNames", "LocalNames"}, {"LAttrs", "LocalAttrs"},
		{"IntPtr", "pt.IntPtr"}, {"Handler", "pt.Handler"}, {"Events", "pt.Events"},
		{"LIntPtr", "LocalIntPtr"}, {"LHandler", "LocalHandler"}, {"LEvents", "LocalEvents"},
	} {
		if tag == "" {
			fmt.Fprintf(&b, "\t%s%s %s\n", f[0], suffix, f[1])
		} else {
			fmt.Fprintf(&b, "\t%s%s %s `doppel:%q`\n", f[0], suffix, f[1], tag)
		}
	}
	return b.String()
}

func TestE2E_NamedNonStructFields_GeneratedTestsCompileAndPass(t *testing.T) {
	dir, goTest := newTestModule(t, "example.com/named")
	writeFile(t, dir, "pipeline/types/pt.go", namedTypesPkg) // directory "types", package "pt"
	// A separate module: doppelgen does not parse it, so its types stay unresolved and the
	// generated tests must still compile for them.
	writeFile(t, dir, "ext/go.mod", "module example.com/ext\n\ngo 1.25\n")
	writeFile(t, dir, "ext/ext.go", "package ext\n\ntype Status string\ntype Labels []string\ntype Shaper interface{ Area() float64 }\n")
	goMod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "go.mod", string(goMod)+"\nrequire example.com/ext v0.0.0\n\nreplace example.com/ext => ./ext\n")

	writeFile(t, dir, "object/object.go", `package object

import (
	"example.com/ext"
	"example.com/named/pipeline/types"
)

type LocalStr string
type LocalInt int
type LocalBool bool
type LocalNames []string
type LocalAttrs map[string]bool
type LocalShape interface{ Area() float64 }
type LocalIntPtr *int
type LocalHandler func()
type LocalEvents chan int

type Shallow struct {
`+namedFields("shallow", "")+`}

type Skipped struct {
	ID int
`+namedFields("-", "S")+`}

type Emptied struct {
	ID int
`+namedFields("empty", "E")+`}

// Deep has the same types untagged (deep), and in slice, map and pointer positions.
type Deep struct {
`+namedFields("", "")+`	Strs  []pt.Str
	ByKey map[pt.Str]pt.Int
	P     *pt.Int
	LP    *LocalStr
}

// Ifaces has interfaces with methods, which no generated value can implement.
type Ifaces struct {
	Shape   pt.Shape                    `+"`doppel:\"shallow\"`"+`
	LShape  LocalShape                  `+"`doppel:\"shallow\"`"+`
	Literal interface{ Area() float64 } `+"`doppel:\"shallow\"`"+`
	Dropped pt.Shape                    `+"`doppel:\"-\"`"+`
}

// External has named types from a module doppelgen does not parse.
type External struct {
	Status      ext.Status `+"`doppel:\"shallow\"`"+`
	Labels      ext.Labels `+"`doppel:\"shallow\"`"+`
	Shaper      ext.Shaper `+"`doppel:\"shallow\"`"+`
	SkipStatus  ext.Status `+"`doppel:\"-\"`"+`
	SkipLabels  ext.Labels `+"`doppel:\"-\"`"+`
	EmptyStatus ext.Status `+"`doppel:\"empty\"`"+`
	Wrapped     WrappedStatus `+"`doppel:\"shallow\"`"+`
	Statuses    []ext.Status  `+"`doppel:\"shallow\"`"+`
	Tags        []ext.Status          // deep: convention function per element
	ByName      map[string]ext.Status // deep: convention function per value
}

func CloneExternalTagsElem(v ext.Status) (ext.Status, error)  { return v, nil }
func CloneExternalByNameVal(v ext.Status) (ext.Status, error) { return v, nil }

// WrappedStatus is defined on an imported type, so the generator cannot tell what it is.
type WrappedStatus ext.Status

func CloneDeepAny(v any) (any, error) { return v, nil }
`)

	cfg := &types.GeneratorConfig{
		Packages:  []string{dir + "/object"},
		TypeNames: []string{"Deep", "Emptied", "External", "Ifaces", "Shallow", "Skipped"},
		Tag:       "doppel",
	}
	if err := run(cfg); err != nil {
		t.Fatalf("run(): %v", err)
	}

	out, ok := goTest()
	if !ok {
		t.Fatalf("generated tests for named non-struct fields fail:\n%s", out)
	}
	var want []string
	for _, typ := range []string{"Shallow", "Skipped", "Emptied", "Deep", "Ifaces", "External"} {
		want = append(want, "--- PASS: Test"+typ+"_Clone_Nil", "--- PASS: Test"+typ+"_Clone_DeepEqual",
			"--- PASS: Test"+typ+"_Clone_FieldsUpToDate", "--- PASS: Test"+typ+"_Clone_CopiesEveryField")
	}
	want = append(want,
		"--- PASS: TestShallow_Clone_ShallowFields",
		"--- PASS: TestSkipped_Clone_SkipFields",
		"--- PASS: TestEmptied_Clone_EmptyFields",
		"--- PASS: TestDeep_Clone_MutationIndependence",
		"--- PASS: TestIfaces_Clone_SkipFields",
		"--- PASS: TestExternal_Clone_SkipFields",
	)
	requireIn(t, out, want...)
}
