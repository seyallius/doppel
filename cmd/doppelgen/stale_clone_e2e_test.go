// Package main. stale_clone_e2e_test.go - End-to-end test of the stale-clone guard: it
// generates Clone() for a struct in a throwaway module, then runs that module's generated
// tests with the real go command while the struct changes underneath them.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

// staleSource covers the field kinds doppelgen clones. Generic field types work when tagged
// shallow or skip; deep-cloning one is not supported (doppelgen emits code that does not
// compile). addField marks where the test adds fields without regenerating.
const staleSource = `package app

import "time"

type Box[T any] struct{ V T }

type Base struct{ BaseName string }

type Extra struct{ Note string }

type App struct {
	Base                                       // embedded value
	*Extra                                     // embedded pointer
	Name     string
	Level    int
	secret   string                            // unexported: never cloned
	When     time.Time
	Wait     time.Duration
	Limit    *int
	Owner    *Base
	Tags     []string
	Owners   []Base
	Attrs    map[string]int
	ByID     map[string]Base
	Meta     interface{}
	Shared   []int             ` + "`doppel:\"shallow\"`" + `
	Config   map[string]string ` + "`doppel:\"shallow\"`" + `
	Password string            ` + "`doppel:\"-\"`" + `
	Boxed    Box[int]          ` + "`doppel:\"shallow\"`" + `
	Dropped  Box[string]       ` + "`doppel:\"-\"`" + `
	Cache    []int             ` + "`doppel:\"empty\"`" + `
	// addField
}
`

// staleConvention is the user-written clone function the interface field requires.
const staleConvention = `package app

func CloneAppMeta(v interface{}) (interface{}, error) { return v, nil }
`

func TestE2E_StaleClone_GeneratedTestsCatchIt(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a generated module with the go command")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go command not found")
	}
	t.Parallel()

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	goSum, err := os.ReadFile(filepath.Join(repoRoot, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	goMod := "module example.com/app\n\ngo 1.25\n\nrequire github.com/seyallius/doppel v1.4.0\n\nreplace github.com/seyallius/doppel => " + repoRoot + "\n"
	writeFile(t, dir, "go.mod", goMod)
	writeFile(t, dir, "go.sum", string(goSum))
	writeFile(t, dir, "app.go", staleSource)
	writeFile(t, dir, "conv.go", staleConvention)

	generate := func() {
		t.Helper()
		cfg := &types.GeneratorConfig{Packages: []string{dir}, TypeNames: []string{"App", "Base", "Extra"}, Tag: "doppel"}
		if err := run(cfg); err != nil {
			t.Fatalf("run(): %v", err)
		}
	}
	goTest := func() (string, bool) {
		t.Helper()
		cmd := exec.Command(goBin, "test", "-count=1", "-v", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off")
		out, err := cmd.CombinedOutput()
		return string(out), err == nil
	}
	addField := func(field string) {
		t.Helper()
		src, err := os.ReadFile(filepath.Join(dir, "app.go"))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, "app.go", strings.Replace(string(src), "// addField", field+"\n\t// addField", 1))
	}
	requireIn := func(out string, wants ...string) {
		t.Helper()
		for _, w := range wants {
			if !strings.Contains(out, w) {
				t.Errorf("output lacks %q:\n%s", w, out)
			}
		}
	}

	// 1. Fresh generation: every generated test passes, the new ones included.
	generate()
	header, _ := os.ReadFile(filepath.Join(dir, "app.clone_gen.go"))
	requireIn(string(header), "// Source: app.go\n")
	out, ok := goTest()
	if !ok {
		t.Fatalf("generated tests fail right after generation:\n%s", out)
	}
	requireIn(out, "--- PASS: TestApp_Clone_FieldsUpToDate", "--- PASS: TestApp_Clone_CopiesEveryField")

	// 2. A new unexported field: doppelgen never clones those, so regenerating would change
	// nothing and the guard stays quiet.
	addField("internal int")
	if out, ok := goTest(); !ok {
		t.Fatalf("an unexported field tripped the generated tests:\n%s", out)
	}

	// 3. A new exported field without regenerating: both guards fail and name it.
	addField("SoleSessionAuthLevel int")
	out, ok = goTest()
	if ok {
		t.Fatalf("generated tests pass although App gained a field Clone() does not copy:\n%s", out)
	}
	requireIn(out,
		"--- FAIL: TestApp_Clone_FieldsUpToDate",
		"added:   SoleSessionAuthLevel int",
		"--- FAIL: TestApp_Clone_CopiesEveryField",
		"did not copy SoleSessionAuthLevel",
		"doppelgen --type=App,Base,Extra --package="+dir,
	)

	// 4. Regenerate: everything passes again.
	generate()
	if out, ok := goTest(); !ok {
		t.Fatalf("generated tests fail after regenerating:\n%s", out)
	}

	// 5. A hand edit that drops a field from Clone(): the field list still matches, so only
	// CopiesEveryField can catch it.
	genPath := filepath.Join(dir, "app.clone_gen.go")
	gen, err := os.ReadFile(genPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(gen), "clonedLevel := x.Level", "clonedLevel := 0", 1)
	if edited == string(gen) {
		t.Fatal("found no Level assignment to remove from the generated Clone()")
	}
	writeFile(t, dir, "app.clone_gen.go", edited)
	out, ok = goTest()
	if ok {
		t.Fatalf("generated tests pass although Clone() no longer copies Level:\n%s", out)
	}
	requireIn(out, "--- PASS: TestApp_Clone_FieldsUpToDate", "--- FAIL: TestApp_Clone_CopiesEveryField", "did not copy Level")
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
