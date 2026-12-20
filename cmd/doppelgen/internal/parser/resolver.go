// Package parser. resolver.go - provides TypeResolver, which maps Go import paths to
// local filesystem directories, determines whether a type is project-internal or
// third-party, and caches ParseResult objects to avoid redundant AST parsing
// during recursive generation.
//
// A type is considered "project-internal" if its full import path begins with the
// current Go module path (read from go.mod) and its directory exists locally under
// the module root. All other types (from the module cache / vendor / GOPATH) are
// treated as third-party and receive convention-function stubs instead of generated
// Clone() methods.
package parser

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
)

// -------------------------------------------- Types --------------------------------------------

// TypeResolver resolves Go import paths to local directories, decides whether a
// type is project-internal or third-party, and maintains a parse cache so each
// package is parsed at most once per generation run.
//
// TypeResolver is safe for concurrent use.
type TypeResolver struct {
	ModulePath string // ModulePath is the module declaration from go.mod (e.g. "github.com/seyallius/doppel").
	ModuleRoot string // ModuleRoot is the absolute filesystem path of the directory containing go.mod.

	mu       sync.RWMutex
	cache    map[string]*ParseResult  // keyed by import path
	named    map[string]importedNamed // keyed by import path; see namedTypes
	warned   map[string]struct{}      // import paths WarnIfMissing has reported
	requires []string                 // module paths go.mod requires: imports under them are declared dependencies
}

// importedNamed is a project package's name and its named non-struct types.
type importedNamed struct {
	pkg   string
	types namedTypeMap
}

// -------------------------------------------- Constructor(s) --------------------------------------------

// NewTypeResolver creates a TypeResolver for the given module. Both modulePath and
// moduleRoot must be non-empty. Typically obtained from FindModuleRoot + ParseModulePath.
func NewTypeResolver(modulePath, moduleRoot string) *TypeResolver {
	return &TypeResolver{
		ModulePath: modulePath,
		ModuleRoot: moduleRoot,
		cache:      make(map[string]*ParseResult),
		named:      make(map[string]importedNamed),
		warned:     make(map[string]struct{}),
		requires:   ParseRequires(moduleRoot),
	}
}

// -------------------------------------------- Public Functions --------------------------------------------

// IsProjectInternal reports whether the given Go import path belongs to the current
// module. It checks two conditions:
//  1. The import path starts with the module path (e.g. "github.com/seyallius/doppel/manual").
//  2. The corresponding local directory actually exists on disk.
//
// The second check guards against accidental matches when module paths are prefixes
// of each other (e.g. "github.com/foo/bar" vs "github.com/foo/bar-extended").
func (r *TypeResolver) IsProjectInternal(importPath string) bool {
	if !strings.HasPrefix(importPath, r.ModulePath) {
		return false
	}

	// Require that the next character after the module prefix is "/" or end-of-string,
	// to avoid "github.com/foo/bar" matching "github.com/foo/bar-other".
	rest := strings.TrimPrefix(importPath, r.ModulePath)
	if rest != "" && !strings.HasPrefix(rest, "/") {
		return false
	}

	localDir, err := importPathToLocalDir(importPath, r.ModulePath, r.ModuleRoot)
	if err != nil {
		return false
	}

	info, err := os.Stat(localDir)
	return err == nil && info.IsDir()
}

// ImportPathToDir maps a project-internal import path to its absolute local
// directory. Returns an error if the import path is not under the module root.
func (r *TypeResolver) ImportPathToDir(importPath string) (string, error) {
	return importPathToLocalDir(importPath, r.ModulePath, r.ModuleRoot)
}

// GetOrParse returns a cached ParseResult for the given import path, or parses the
// package on the first call. Subsequent calls for the same import path return the
// cached result without re-parsing. Thread-safe via RWMutex.
//
// Returns an error if the import path cannot be resolved to a local directory, the
// directory does not exist, or parsing fails.
func (r *TypeResolver) GetOrParse(importPath, tagKey string) (*ParseResult, error) {
	// Fast path: read lock for cache hit.
	r.mu.RLock()
	if cached, ok := r.cache[importPath]; ok {
		r.mu.RUnlock()
		return cached, nil
	}
	r.mu.RUnlock()

	// Resolve the local directory.
	localDir, err := r.ImportPathToDir(importPath)
	if err != nil {
		return nil, fmt.Errorf("resolve import path %q to local dir: %w", importPath, err)
	}

	if _, statErr := os.Stat(localDir); statErr != nil {
		return nil, fmt.Errorf("local dir for %q does not exist (%s): %w", importPath, localDir, statErr)
	}

	// Parse the package. Use ParsePackageWithResolver so it inherits module awareness.
	result, err := ParsePackageWithResolver(localDir, tagKey, r)
	if err != nil {
		return nil, fmt.Errorf("parse package at %q (%s): %w", importPath, localDir, err)
	}

	// Store in cache (write lock).
	r.mu.Lock()
	r.cache[importPath] = result
	r.mu.Unlock()

	return result, nil
}

// WarnIfMissing emits a stderr warning when an import path that is not under the module sits
// next to it: it starts with the module path's parent (github.com/org/ for github.com/org/app),
// so it may be a project package that moved or whose go.mod entry is missing. An import under a module that go.mod requires is a declared dependency and is not reported. Imports of other
// owners (github.com/xorm-io/xorm for github.com/casdoor/casdoor) are ordinary third-party
// packages and are not reported. Each path is reported once per run. This is a best-effort
// diagnostic; it does not halt generation.
func (r *TypeResolver) WarnIfMissing(importPath string) {
	if r.IsProjectInternal(importPath) {
		return
	}

	owner := path.Dir(r.ModulePath)
	if owner == "." {
		owner = r.ModulePath
	}
	if !strings.HasPrefix(importPath, owner+"/") {
		return
	}
	for _, mod := range r.requires {
		if importPath == mod || strings.HasPrefix(importPath, mod+"/") {
			return // a declared dependency, not a project package that went missing
		}
	}

	r.mu.Lock()
	if r.warned == nil {
		r.warned = make(map[string]struct{})
	}
	_, seen := r.warned[importPath]
	r.warned[importPath] = struct{}{}
	r.mu.Unlock()
	if seen {
		return
	}
	_, _ = fmt.Fprintf(os.Stderr,
		"doppelgen: warning: import path %q looks internal but is not under module %q — treating as third-party\n",
		importPath, r.ModulePath)
}

// namedTypes returns the package name and named non-struct types (collectNamedTypes) of the
// project package importPath, or ("", nil) when importPath is not one. It parses only that
// package's own files, not its imports, and caches the result.
func (r *TypeResolver) namedTypes(importPath string) (string, namedTypeMap) {
	r.mu.RLock()
	entry, ok := r.named[importPath]
	r.mu.RUnlock()
	if ok {
		return entry.pkg, entry.types
	}

	if r.IsProjectInternal(importPath) {
		if dir, err := r.ImportPathToDir(importPath); err == nil {
			notTest := func(fi fs.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }
			if pkgs, err := goparser.ParseDir(token.NewFileSet(), dir, notTest, goparser.SkipObjectResolution); err == nil {
				for _, name := range slices.Sorted(maps.Keys(pkgs)) { // deterministic if a dir holds two
					var files []*ast.File
					for _, f := range pkgs[name].Files {
						files = append(files, f)
					}
					entry = importedNamed{pkg: name, types: collectNamedTypes(files)}
					break
				}
			}
		}
	}

	r.mu.Lock()
	r.named[importPath] = entry
	r.mu.Unlock()
	return entry.pkg, entry.types
}
