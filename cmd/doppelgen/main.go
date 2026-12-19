// Package main. main.go - Implements the doppelgen CLI tool — a code generator that reads
// Go source files with doppel struct tags and emits Clone() method implementations.
//
// Usage:
//
//	doppelgen --type=User,Order --package=mypackage --output=./generated
//	doppelgen --type=User --preview
//	doppelgen --type=User,Order --strict=User   # go build fails if User changes before regenerating
//	doppelgen --type=User,Order --copy-base     # Clone() starts from c := *x, so a new field is copied, not zeroed
//	doppelgen --type=User,Order --check         # write nothing; exit 1 if a generated file is stale (CI)
//	doppelgen --package=. --output=./
//	doppelgen --package=./models --module-root=/home/user/project
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/emitter"
	"github.com/seyallius/doppel/cmd/doppelgen/internal/parser"
	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

// -------------------------------------------- Main --------------------------------------------

//go:generate go run github.com/seyallius/doppel/cmd/doppelgen --package=./testdata/complex/object --preview

// main is the entry point for the doppelgen CLI. It creates the cobra root command
// and executes it, handling top-level error printing and exit codes.
func main() {
	cmd := newRootCmd()
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// run orchestrates the CLI workflow: directory resolution, recursive AST parsing
// (with cross-package discovery), dependency sorting, code generation, and file
// output (or preview mode).
//
// run uses parser.ParseProject instead of parser.ParsePackage.
// ParseProject auto-detects the module root, resolves cross-package internal types
// transitively, and flags third-party types for convention-function stubs.
// If module detection fails gracefully, single-package mode is used transparently.
func run(cfg *types.GeneratorConfig) error {
	// ── Step 0: Validate configuration ────────────────────────────────────
	// Defensive programming: run() must validate its own inputs, regardless
	// of whether it's called by the CLI or as a library function.
	if len(cfg.Packages) > 1 && cfg.Output != "" {
		return fmt.Errorf("--output cannot be used with multiple --package flags; files will be generated inline next to their source definitions")
	}

	// Default to current directory if no packages specified
	if len(cfg.Packages) == 0 {
		cfg.Packages = []string{"."}
	}

	// ── Step 1: Resolve absolute paths for all target directories ─────────
	var absPackages []string
	for _, pkg := range cfg.Packages {
		absDir, err := filepath.Abs(pkg)
		if err != nil {
			return fmt.Errorf("resolve target directory %q: %w", pkg, err)
		}
		if err := checkPackageDir(pkg, absDir); err != nil {
			return err
		}
		absPackages = append(absPackages, absDir)
	}

	// Detect module root from the first package to share across all parses (optimization)
	moduleRoot := cfg.ModuleRoot
	if moduleRoot == "" && len(absPackages) > 0 {
		if detectedRoot, err := parser.FindModuleRoot(absPackages[0]); err == nil {
			moduleRoot = detectedRoot
		}
	}

	// ── Step 2: Parse all packages and merge results ──────────────────────
	mergedStructs := make(types.TypeInfo)
	var allSkipped []parser.SkipInfo

	for _, absDir := range absPackages {
		projectResult, err := parser.ParseProject(absDir, cfg.Tag, moduleRoot)
		if err != nil {
			return fmt.Errorf("parse project at %q: %w", absDir, err)
		}
		for key, info := range projectResult.Structs {
			mergedStructs[key] = info
		}
		allSkipped = append(allSkipped, projectResult.Skipped...)
	}

	if len(mergedStructs) == 0 {
		return fmt.Errorf("no Go files found in provided packages")
	}

	// ── Step 3: Filter to requested types ─────────────────────────────────
	filtered := parser.FilterStructs(mergedStructs, cfg.TypeNames)
	if len(filtered) == 0 {
		return fmt.Errorf(
			"no structs eligible for generation (found %d structs, %d skipped)",
			len(mergedStructs), len(allSkipped),
		)
	}

	// ── Step 4: Report skipped types in preview mode ──────────────────────
	if len(allSkipped) > 0 && cfg.Preview {
		_, _ = fmt.Fprintf(os.Stderr, "// Skipped types:\n")
		for _, s := range allSkipped {
			_, _ = fmt.Fprintf(os.Stderr, "//   %s: %s (%s)\n", s.TypeName, s.Reason, s.File)
		}
		_, _ = fmt.Fprintf(os.Stderr, "\n")
	}

	// ── Step 5: Unified topological sort across all packages ──────────────
	sortedKeys, err := parser.ResolveDependencies(filtered)
	if err != nil {
		return fmt.Errorf("resolve cross-package dependencies: %w", err)
	}

	// Headers name the source relative to the module root, so output doesn't depend on the machine.
	regen := regenCommand(cfg, moduleRoot)
	strictAll := slices.Contains(cfg.Strict, "*")
	for _, name := range cfg.Strict {
		if name != "*" && !slices.ContainsFunc(slices.Collect(maps.Values(filtered)), func(i *types.StructInfo) bool { return i.Name == name }) {
			return fmt.Errorf("--strict names %q, which is not one of the types being generated", name)
		}
	}
	copyAll := slices.Contains(cfg.CopyBase, "*")
	for _, name := range cfg.CopyBase {
		if name != "*" && !slices.ContainsFunc(slices.Collect(maps.Values(filtered)), func(i *types.StructInfo) bool { return i.Name == name }) {
			return fmt.Errorf("--copy-base names %q, which is not one of the types being generated", name)
		}
	}
	for _, info := range filtered {
		info.CopyBase = copyAll || slices.Contains(cfg.CopyBase, info.Name)
		info.Source = relSourcePath(moduleRoot, info.File)
		info.Regen = regen
		info.Strict = strictAll || slices.Contains(cfg.Strict, info.Name)
	}

	warnSharedFields(sortedKeys, filtered)

	// ── Step 6: Generate Clone() methods ──────────────────────────────────
	for _, typeName := range sortedKeys {
		info := filtered[typeName]
		code, genErr := emitter.Generate(info)
		if genErr != nil {
			return fmt.Errorf("generate %s: %w", typeName, genErr)
		}

		if cfg.Preview {
			_, _ = fmt.Fprintf(os.Stdout, "// --- %s.clone_gen.go ---\n", strings.ToLower(plainTypeName(typeName)))
			_, _ = fmt.Fprintln(os.Stdout, code)
			_, _ = fmt.Fprintln(os.Stdout)
		}
	}

	// ── Step 7: Write files (non-preview mode), or compare them with disk (--check) ─────
	if !cfg.Preview {
		var stale []string
		// emit writes content to path, or in --check mode records the path when the file
		// is missing or differs.
		emit := func(path, content string) error {
			if cfg.Check {
				shown := relToCwd(path)
				have, err := os.ReadFile(path)
				switch {
				case errors.Is(err, fs.ErrNotExist):
					stale = append(stale, shown+" (missing)")
				case err != nil:
					return fmt.Errorf("read %s: %w", path, err)
				case string(have) != content:
					stale = append(stale, shown+" (differs)")
				}
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return fmt.Errorf("create output directory for %s: %w", path, err)
			}
			if err := os.WriteFile(path, []byte(content), 0644); err != nil {
				return fmt.Errorf("write %s: %w", path, err)
			}
			_, _ = fmt.Fprintf(os.Stdout, "  ✓ %s\n", path)
			return nil
		}

		for _, typeName := range sortedKeys {
			info := filtered[typeName]
			code, genErr := emitter.Generate(info)
			if genErr != nil {
				return fmt.Errorf("generate %s: %w", typeName, genErr)
			}

			outputDirForStruct := determineOutputDirectory(cfg, info)

			// Use the plain type name (without "pkg." prefix) as the file name.
			baseName := plainTypeName(typeName)
			fileName := filepath.Join(outputDirForStruct, fmt.Sprintf("%s.clone_gen.go", strings.ToLower(baseName)))
			if err := emit(fileName, code); err != nil {
				return err
			}

			// Generate companion test file.
			testCode, testErr := emitter.GenerateTest(info, cfg.Tag, regen)
			if testErr != nil {
				_, _ = fmt.Fprintf(os.Stderr, "  ⚠ generate test for %s: %v\n", typeName, testErr)
				continue
			}
			testFileName := filepath.Join(outputDirForStruct, fmt.Sprintf("%s.clone_gen_test.go", strings.ToLower(baseName)))
			if err := emit(testFileName, testCode); err != nil {
				return err
			}
		}

		if cfg.Check {
			if len(stale) > 0 {
				return staleError(stale, regen)
			}
			_, _ = fmt.Fprintf(os.Stdout, "%d generated file(s) up to date\n", 2*len(sortedKeys))
			return nil
		}
		_, _ = fmt.Fprintf(os.Stdout,
			"\nGenerated %d Clone() implementation(s) + test file(s)\n",
			len(sortedKeys))
	}

	return nil
}

// determineOutputDirectory selects the correct output directory for a generated Clone() file.
//
// Rules:
//   - If cfg.Output is non-empty: always use cfg.Output (user explicitly requested single dir).
//   - Otherwise: use the directory of the source file (filepath.Dir(info.File)).
//
// This ensures generated files are colocated with their source definitions by default,
// inherently supporting multi-package generation while preserving backward compatibility.
func determineOutputDirectory(cfg *types.GeneratorConfig, info *types.StructInfo) string {
	if cfg.Output != "" {
		// User explicitly requested all files in one directory — respect that choice.
		return cfg.Output
	}
	if info.File != "" {
		return filepath.Dir(info.File)
	}
	// Fallback (should rarely happen if parser populates info.File correctly)
	return "."
}

// relToCwd shortens path to be relative to the working directory when it is inside it.
func relToCwd(path string) string {
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, path); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return path
}

// staleError describes the files --check found missing or different. Generated files embed the
// regenerate command, which under go generate is the directive itself, so a file written by go
// generate only matches when checked the same way; the hint says so when it is not.
func staleError(stale []string, regen string) error {
	msg := fmt.Sprintf("%d generated file(s) out of date:\n  %s\nregenerate with:\n  %s",
		len(stale), strings.Join(stale, "\n  "), regen)
	if goGenerateDirective() == "" {
		msg += "\nIf these files were written by go generate, check them the same way, or they differ only in " +
			"the regenerate command:\n  DOPPELGEN_CHECK=1 go generate ./..."
	}
	return errors.New(msg)
}

// warnSharedFields prints a warning for each field that a deep copy would leave sharing
// memory with the original: a type the generator could not classify (nested pointer, array of
// pointers, ...) is copied by plain assignment. Func and chan types are left out; sharing those
// is what anyone expects.
func warnSharedFields(keys []string, structs types.TypeInfo) {
	for _, key := range keys {
		info := structs[key]
		for _, f := range info.Fields {
			if f.TypeCategory != types.CatUnknown || !f.Directive.Deep {
				continue
			}
			t := f.TypeExpr
			if t == "" {
				t = f.Type
			}
			if strings.HasPrefix(t, "func") || strings.HasPrefix(t, "chan") || strings.HasPrefix(t, "<-chan") {
				continue
			}
			if !strings.ContainsAny(t, "*") && !strings.Contains(t, "[]") && !strings.Contains(t, "map[") {
				continue // arrays and values of plain types copy by assignment
			}
			_, _ = fmt.Fprintf(os.Stderr,
				"doppelgen: warning: %s.%s (%s) is copied by assignment, so the clone shares it with the original; "+
					"tag it doppel:\"shallow\" to confirm that, or doppel:\"clone\" and write Clone%s%s\n",
				info.Name, f.Name, t, info.Name, f.Name)
		}
	}
}

// checkPackageDir returns an error when --package names no directory. A relative --package
// is resolved against the working directory, which under go generate is the directory of the
// file holding the //go:generate line, so --package=./object there means object/object.
func checkPackageDir(pkg, absDir string) error {
	if info, err := os.Stat(absDir); err == nil && info.IsDir() {
		return nil
	}
	if filepath.IsAbs(pkg) {
		return fmt.Errorf("package directory %s does not exist", pkg)
	}
	wd, _ := os.Getwd()
	return fmt.Errorf("package directory %s does not exist (relative to the working directory %s; "+
		"under go generate that is the package's own directory, so omit --package or use .)", pkg, wd)
}

// relSourcePath returns file relative to moduleRoot with forward slashes, or only the file
// name when it is not under moduleRoot.
func relSourcePath(moduleRoot, file string) string {
	if moduleRoot != "" {
		if rel, err := filepath.Rel(moduleRoot, file); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.Base(file)
}

// regenCommand returns the command that reproduces this run, for the generated tests to print
// when the struct has gone stale. Under go generate it is the //go:generate line that ran
// doppelgen, word for word; otherwise it is doppelgen with this run's flags. Either way it is
// prefixed with the directory, relative to the module root, it has to run from.
func regenCommand(cfg *types.GeneratorConfig, moduleRoot string) string {
	cmd := goGenerateDirective()
	if cmd == "" {
		args := []string{"doppelgen"}
		if len(cfg.TypeNames) > 0 {
			args = append(args, "--type="+strings.Join(cfg.TypeNames, ","))
		}
		for _, pkg := range cfg.Packages {
			args = append(args, "--package="+pkg)
		}
		if cfg.Output != "" {
			args = append(args, "--output="+cfg.Output)
		}
		if slices.Contains(cfg.Strict, "*") {
			args = append(args, "--strict")
		} else if len(cfg.Strict) > 0 {
			args = append(args, "--strict="+strings.Join(cfg.Strict, ","))
		}
		if slices.Contains(cfg.CopyBase, "*") {
			args = append(args, "--copy-base")
		} else if len(cfg.CopyBase) > 0 {
			args = append(args, "--copy-base="+strings.Join(cfg.CopyBase, ","))
		}
		if cfg.Tag != "" && cfg.Tag != "doppel" {
			args = append(args, "--tag="+cfg.Tag)
		}
		if cfg.ModuleRoot != "" {
			args = append(args, "--module-root="+cfg.ModuleRoot)
		}
		cmd = strings.Join(args, " ")
	}

	wd, err := os.Getwd()
	if err != nil || moduleRoot == "" {
		return cmd
	}
	rel, err := filepath.Rel(moduleRoot, wd)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return cmd
	}
	return "cd " + filepath.ToSlash(rel) + " && " + cmd
}

// goGenerateDirective returns the command of the //go:generate line that is running
// doppelgen, read from $GOFILE at $GOLINE (go generate sets both and runs in the file's
// directory), or "" when doppelgen was not started by go generate.
func goGenerateDirective() string {
	line, err := strconv.Atoi(os.Getenv("GOLINE"))
	if err != nil || os.Getenv("GOFILE") == "" {
		return ""
	}
	src, err := os.ReadFile(os.Getenv("GOFILE"))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(src), "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	cmd, ok := strings.CutPrefix(strings.TrimSpace(lines[line-1]), "//go:generate ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(cmd)
}

// plainTypeName strips the "pkg." prefix from a cross-package qualified key
// (e.g. "pkgB.Address" → "Address"). Used for file naming.
func plainTypeName(qualifiedName string) string {
	if idx := strings.LastIndex(qualifiedName, "."); idx >= 0 {
		return qualifiedName[idx+1:]
	}
	return qualifiedName
}
