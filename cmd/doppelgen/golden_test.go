// Package main. golden_test.go - Pins the exact files doppelgen generates for a corpus of
// source trees (testdata/golden/<case>, and testdata/complex), against the files checked in
// under testdata/golden_out/<case>. Any change in generated output fails here, so a refactor
// of how types are classified cannot change what existing users get unnoticed.
//
// After an intended output change, review the diff and regenerate with:
//
//	go test ./cmd/doppelgen -run TestGolden -update
package main

import (
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestGolden_GeneratedOutputIsUnchanged(t *testing.T) {
	cases := []struct {
		name, src string
		pkgs      []string // relative to the copied tree
		strict    []string
		copyBase  []string
	}{
		{name: "complex", src: "testdata/complex", pkgs: []string{"object", "object/auth"}},
		{name: "named", src: "testdata/golden/named", pkgs: []string{"object"}},
		{name: "stale", src: "testdata/golden/stale", pkgs: []string{"."}},
		{name: "stale_strict", src: "testdata/golden/stale", pkgs: []string{"."}, strict: []string{"App", "Base"}},
		{name: "stale_copybase", src: "testdata/golden/stale", pkgs: []string{"."}, copyBase: []string{"*"}},
		{name: "pointers", src: "testdata/golden/pointers", pkgs: []string{"object", "other"}},
		{name: "limits", src: "testdata/golden/limits", pkgs: []string{"obj", "pt"}},
		{name: "misc", src: "testdata/golden/misc", pkgs: []string{"."}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			before := copyTree(t, c.src, dir)
			cfg := &types.GeneratorConfig{Tag: "doppel", Strict: c.strict, CopyBase: c.copyBase}
			for _, p := range c.pkgs {
				cfg.Packages = append(cfg.Packages, filepath.Join(dir, p))
			}
			if err := run(cfg); err != nil {
				t.Fatalf("run(): %v", err)
			}

			var generated []string
			_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && !before[path] {
					generated = append(generated, path)
				}
				return nil
			})
			sort.Strings(generated)
			if len(generated) == 0 {
				t.Fatal("generated no files")
			}

			goldenDir := filepath.Join("testdata", "golden_out", c.name)
			want := map[string]bool{}
			for _, path := range generated {
				rel, _ := filepath.Rel(dir, path)
				got, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				// The regenerate command names the temp directory.
				gotS := strings.ReplaceAll(string(got), dir, "$DIR")
				goldenPath := filepath.Join(goldenDir, rel+".golden")
				want[goldenPath] = true
				if *update {
					writeFile(t, goldenDir, rel+".golden", gotS)
					continue
				}
				wantB, err := os.ReadFile(goldenPath)
				if err != nil {
					t.Errorf("no golden file for generated %s (run with -update after reviewing it)", rel)
					continue
				}
				if gotS != string(wantB) {
					t.Errorf("generated %s differs from %s:\n%s", rel, goldenPath, firstDiff(string(wantB), gotS))
				}
			}
			if *update {
				return
			}
			// A golden file nothing generates any more is a change too.
			_ = filepath.WalkDir(goldenDir, func(path string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && !want[path] {
					t.Errorf("%s is no longer generated", path)
				}
				return nil
			})
		})
	}
}

// copyTree copies src into dst and returns the set of files copied.
func copyTree(t *testing.T, src, dst string) map[string]bool {
	t.Helper()
	files := map[string]bool{}
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		writeFile(t, dst, rel, string(b))
		files[filepath.Join(dst, rel)] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// firstDiff returns the first differing line of want and got, with its number.
func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b {
			return "line " + strconv.Itoa(i+1) + ":\n\twant: " + a + "\n\tgot:  " + b
		}
	}
	return "(no difference found)"
}
