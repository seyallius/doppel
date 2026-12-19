// Package main. check_test.go - Tests for --check: compare generated files with disk, write nothing.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

const checkSource = "package pkgA\n\ntype User struct {\n\tName string `doppel:\"deep\"`\n\tTags []string\n}\n"

func TestCheck_ReportsEveryKindOfStaleFile(t *testing.T) {
	t.Parallel()

	dir := setupTestPackage(t, "pkgA", "user.go", checkSource)
	gen := func(check bool) error {
		return run(&types.GeneratorConfig{Packages: []string{dir}, Tag: "doppel", Check: check})
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	// Nothing generated yet: --check reports both files missing and creates nothing.
	err := gen(true)
	if err == nil || !strings.Contains(err.Error(), "user.clone_gen.go (missing)") || !strings.Contains(err.Error(), "user.clone_gen_test.go (missing)") {
		t.Fatalf("missing files not reported: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "user.clone_gen.go")); !os.IsNotExist(statErr) {
		t.Fatal("--check wrote a file")
	}

	// Freshly generated: --check passes.
	if err := gen(false); err != nil {
		t.Fatal(err)
	}
	if err := gen(true); err != nil {
		t.Fatalf("up-to-date files reported stale: %v", err)
	}

	for name, tc := range map[string]struct {
		mutate func()
		want   string
	}{
		"field added": {func() {
			writeFile(t, dir, "user.go", strings.Replace(checkSource, "Tags []string", "Tags []string\n\tAge int", 1))
		}, "(differs)"},
		"tag changed": {func() {
			writeFile(t, dir, "user.go", strings.Replace(checkSource, "Tags []string", "Tags []string `doppel:\"-\"`", 1))
		}, "(differs)"},
		"hand-edited file": {func() { writeFile(t, dir, "user.clone_gen.go", read("user.clone_gen.go")+"\n// edited\n") }, "user.clone_gen.go (differs)"},
		"test deleted":     {func() { _ = os.Remove(filepath.Join(dir, "user.clone_gen_test.go")) }, "user.clone_gen_test.go (missing)"},
	} {
		// Start from fresh files, apply one change, check, and verify nothing was written.
		writeFile(t, dir, "user.go", checkSource)
		if err := gen(false); err != nil {
			t.Fatal(err)
		}
		tc.mutate()
		have := map[string]string{}
		for _, f := range []string{"user.clone_gen.go", "user.clone_gen_test.go"} {
			if b, e := os.ReadFile(filepath.Join(dir, f)); e == nil {
				have[f] = string(b)
			}
		}
		err := gen(true)
		// Not under go generate here, so the error also explains how to check go generate files.
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "regenerate with:") ||
			!strings.Contains(err.Error(), "DOPPELGEN_CHECK=1 go generate ./...") {
			t.Errorf("%s: got %v, want an error containing %q", name, err, tc.want)
		}
		for f, content := range have {
			if b, _ := os.ReadFile(filepath.Join(dir, f)); string(b) != content {
				t.Errorf("%s: --check modified %s", name, f)
			}
		}
	}
}

func TestCheck_EnvVarAndFlagValidation(t *testing.T) {
	// Not parallel: t.Setenv.
	dir := setupTestPackage(t, "pkgA", "user.go", checkSource)

	t.Setenv("DOPPELGEN_CHECK", "1")
	cmd := newRootCmd()
	cmd.SetArgs([]string{"--package=" + dir})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "(missing)") {
		t.Fatalf("DOPPELGEN_CHECK=1 did not switch to check mode: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "user.clone_gen.go")); !os.IsNotExist(err) {
		t.Fatal("check mode via the environment wrote a file")
	}

	t.Setenv("DOPPELGEN_CHECK", "0")
	cmd = newRootCmd()
	cmd.SetArgs([]string{"--package=" + dir})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("DOPPELGEN_CHECK=0 should generate: %v", err)
	}

	cmd = newRootCmd()
	cmd.SetArgs([]string{"--check", "--preview", "--package=" + dir})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("--check with --preview: %v", err)
	}
}
