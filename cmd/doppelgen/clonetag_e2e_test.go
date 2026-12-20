// Package main. clonetag_e2e_test.go - A struct with a doppel:"clone" field gets the generated
// tests that do not depend on what the user's function returns, instead of a skipped stub.
package main

import (
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

func TestE2E_CloneTag_StructStillGetsTests(t *testing.T) {
	dir, goTest := newTestModule(t, "example.com/ct")
	writeFile(t, dir, "app.go", `package app

type App struct {
	Name   string
	Level  int
	Tags   []string
	Meta   map[string]string `+"`doppel:\"clone\"`"+`
	Secret string            `+"`doppel:\"-\"`"+`
}

func CloneAppMeta(m map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out, nil
}
`)
	if err := run(&types.GeneratorConfig{Packages: []string{dir}, Tag: "doppel"}); err != nil {
		t.Fatalf("run(): %v", err)
	}
	out, ok := goTest()
	if !ok {
		t.Fatalf("generated tests fail:\n%s", out)
	}
	requireIn(t, out,
		"--- PASS: TestApp_Clone_Nil", "--- PASS: TestApp_Clone_FieldsUpToDate",
		"--- PASS: TestApp_Clone_CopiesEveryField", "--- PASS: TestApp_Clone_SkipFields")
	if strings.Contains(out, "Placeholder") {
		t.Errorf("a skipped placeholder test is still generated:\n%s", out)
	}
}
