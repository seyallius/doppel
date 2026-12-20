// Package main. strict_e2e_test.go - End-to-end test of --strict: the compile-time guard stops
// `go build` when a strict struct changes after Clone() was generated, and only that struct's.
package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

const strictSource = `package app

import ti "time"

type Base struct{ BaseName string }

type Extra struct{ Note string }

type Plain struct{ Name string }

type App struct {
	Base
	*Extra
	Name   string
	secret string
	When   ti.Time     ` + "`doppel:\"shallow\"`" + `
	Wait   ti.Duration ` + "`doppel:\"shallow\"`" + `
	Anon   struct{ A, B int } ` + "`doppel:\"shallow\"`" + `
	Tags   []string
	Owner  *Base
	Hook   func() ` + "`doppel:\"-\"`" + `
	// addField
}
`

func TestE2E_Strict_StructChangeBreaksTheBuild(t *testing.T) {
	dir, goTest := newTestModule(t, "example.com/app")
	writeFile(t, dir, "app.go", strictSource)

	goBuild := func() (string, bool) {
		t.Helper()
		goBin, _ := exec.LookPath("go")
		cmd := exec.Command(goBin, "build", "./...")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off")
		out, err := cmd.CombinedOutput()
		return string(out), err == nil
	}
	generate := func(strict ...string) {
		t.Helper()
		cfg := &types.GeneratorConfig{Packages: []string{dir}, TypeNames: []string{"App", "Base", "Extra", "Plain"}, Tag: "doppel", Strict: strict}
		if err := run(cfg); err != nil {
			t.Fatalf("run(): %v", err)
		}
	}
	addField := func(field string) {
		t.Helper()
		src, err := os.ReadFile(dir + "/app.go")
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, "app.go", strings.Replace(string(src), "// addField", field+"\n\t// addField", 1))
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(dir + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	// 1. Only App is strict: App's file has the guard, the others don't. Everything builds and passes.
	generate("App")
	requireIn(t, read("app.clone_gen.go"), "var _ = struct {", "\tsecret ", "\t*Extra\n", "\tBase\n", "}(App{})", "Regenerate with:")
	if strings.Contains(read("plain.clone_gen.go"), "var _ = struct") || strings.Contains(read("base.clone_gen.go"), "var _ = struct") {
		t.Error("a type not named by --strict got the guard")
	}
	if out, ok := goBuild(); !ok {
		t.Fatalf("build fails right after generation:\n%s", out)
	}
	if out, ok := goTest(); !ok {
		t.Fatalf("generated tests fail right after generation:\n%s", out)
	}

	// 2. A new field on the strict struct, exported or not, no longer builds.
	for _, field := range []string{"SoleSessionAuthLevel int", "internal bool"} {
		addField(field)
		out, ok := goBuild()
		if ok {
			t.Fatalf("build passes although strict App gained %q", field)
		}
		requireIn(t, out, "app.clone_gen.go")
		generate("App")
		if out, ok := goBuild(); !ok {
			t.Fatalf("build fails after regenerating for %q:\n%s", field, out)
		}
	}

	// 3. A field on a type that is not strict still builds; only the generated tests notice.
	src := read("app.go")
	writeFile(t, dir, "app.go", strings.Replace(src, "type Plain struct{ Name string }", "type Plain struct{ Name string; Added int }", 1))
	if out, ok := goBuild(); !ok {
		t.Fatalf("a non-strict struct broke the build:\n%s", out)
	}
	out, ok := goTest()
	if ok {
		t.Fatal("generated tests pass although Plain gained a field")
	}
	requireIn(t, out, "--- FAIL: TestPlain_Clone_FieldsUpToDate")

	// 4. Bare --strict guards every generated type.
	generate("*")
	for _, f := range []string{"app", "base", "extra", "plain"} {
		requireIn(t, read(f+".clone_gen.go"), "var _ = struct {")
	}
	if out, ok := goBuild(); !ok {
		t.Fatalf("build fails with every type strict:\n%s", out)
	}

	// 5. A type that is not being generated cannot be named.
	cfg := &types.GeneratorConfig{Packages: []string{dir}, TypeNames: []string{"App"}, Tag: "doppel", Strict: []string{"Nope"}}
	if err := run(cfg); err == nil || !strings.Contains(err.Error(), `--strict names "Nope"`) {
		t.Fatalf("got %v, want an error naming Nope", err)
	}
}

func TestRegenCommand_IncludesStrict(t *testing.T) {
	t.Setenv("GOLINE", "")
	for _, tc := range []struct {
		strict []string
		want   string
	}{
		{[]string{"*"}, "doppelgen --type=App --strict"},
		{[]string{"A", "B"}, "doppelgen --type=App --strict=A,B"},
	} {
		cfg := &types.GeneratorConfig{TypeNames: []string{"App"}, Strict: tc.strict}
		if got := regenCommand(cfg, ""); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

// A source file importing a package named core (xorm-io/core) must not make the generated file
// import it twice under that name, or at all when the guard has no use for it; when a guarded
// field's type does come from it, it is imported under another name.
func TestE2E_Strict_SourceImportNamedCore(t *testing.T) {
	dir, goTest := newTestModule(t, "example.com/sc")
	writeFile(t, dir, "xcore/xcore.go", "package core\n\ntype Cacher interface{ Get() string }\ntype PK []interface{}\n")
	writeFile(t, dir, "obj/obj.go", `package obj

import "example.com/sc/xcore"

// Unused in the fields of Plain: the guard must not import it.
var _ core.PK

type Plain struct {
	Name string
	Tags []string
}

// Uses a type of the clashing package: the guard imports it as srccore.
type Cached struct {
	Name  string
	Cache core.Cacher `+"`doppel:\"shallow\"`"+`
	Keys  core.PK     `+"`doppel:\"shallow\"`"+`
}
`)
	cfg := &types.GeneratorConfig{Packages: []string{dir + "/obj"}, Tag: "doppel", Strict: []string{"*"}}
	if err := run(cfg); err != nil {
		t.Fatalf("run(): %v", err)
	}
	plain := readFile(t, dir, "obj/plain.clone_gen.go")
	if strings.Contains(plain, "xcore") {
		t.Errorf("Plain's file imports a package its guard does not use:\n%s", plain)
	}
	requireIn(t, readFile(t, dir, "obj/cached.clone_gen.go"), `srccore "example.com/sc/xcore"`, "Cache srccore.Cacher")
	if out, ok := goTest(); !ok {
		t.Fatalf("strict files do not compile:\n%s", out)
	}
}
