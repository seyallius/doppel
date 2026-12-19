// Package parser. parser_alias.go - Adds a pre-pass to collect type alias declarations
// and map them to their underlying primitive types. During field categorization,
// now check this map first to ensure aliases are treated as primitives.
//
// Supported alias patterns:
//   - type MyString string          → CatPrimitive
//   - type MyInt int64              → CatPrimitive
//   - type MyBool bool              → CatPrimitive
//   - type MyStruct SomeOtherStruct → CatStruct (unchanged)
//
// Note: This only resolves aliases within the same package. Cross-package alias resolution
// would require full type-checking via go/types, which is out of scope for this lightweight AST parser.
package parser

import (
	"go/ast"
	"go/token"
	gotypes "go/types"
	"maps"
	"strings"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

// -------------------------------------------- Types --------------------------------------------

// primitiveAliasMap holds a mapping from type alias names to their underlying primitive type.
// Populated during the pre-pass over type declarations in a package.
//
// Example: {"StepStatus": "string", "UserID": "int64"}
type primitiveAliasMap map[string]string

// -------------------------------------------- Public Functions --------------------------------------------

// collectPrimitiveAliases scans all type declarations in the given AST files and returns
// a map of alias name → underlying primitive type for aliases that wrap a builtin primitive.
//
// This is a lightweight pre-pass that enables correct categorization of fields like:
//
//	type User struct {
//	    Status StepStatus  // StepStatus is `type StepStatus string`
//	}
//
// Without this, StepStatus would be treated as a struct and emit invalid v.Clone() code.
func collectPrimitiveAliases(files []*ast.File) primitiveAliasMap {
	aliases := make(primitiveAliasMap)
	for _, file := range files {
		for _, decl := range file.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.TYPE {
				continue
			}
			for _, spec := range genDecl.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				aliasName := typeSpec.Name.Name
				underlying := formatType(typeSpec.Type)
				if isBuiltinPrimitive(underlying) {
					aliases[aliasName] = underlying
				}
			}
		}
	}
	return aliases
}

// -------------------------------------------- Internal Helpers --------------------------------------------

// resolveTypeCategoryWithAliases is a drop-in replacement for resolveTypeCategory.
// It adds support for primitive type aliases by checking the aliases map first.
//
// Priority order:
//  1. Pointer types (*T, *pkg.T)
//  2. Composite types ([]T, map[K]V)
//  3. Primitive type aliases (via aliases map)
//  4. Builtin primitives
//  5. Local struct identifiers
//  6. Cross-package selector types (pkg.TypeName)
//  7. Interface types
//  8. Unknown
func resolveTypeCategoryWithAliases(fi *types.FieldInfo, aliases primitiveAliasMap) {
	t := fi.Type

	// ── Pointer types: *T, *pkg.T ─────────────────────────────────────────
	if strings.HasPrefix(t, "*") {
		inner := t[1:]
		switch {
		case isBuiltinPrimitive(inner):
			fi.TypeCategory = types.CatPtrPrimitive
			fi.PointedToType = inner
		case isValidIdent(inner):
			// Check if it's a primitive alias first!
			if underlying, ok := aliases[inner]; ok {
				fi.TypeCategory = types.CatPtrPrimitive
				fi.PointedToType = inner
				fi.PointedToIsPrimitiveAlias = true
				fi.PointedToUnderlyingType = underlying
			} else {
				fi.TypeCategory = types.CatPtrStruct
				fi.PointedToType = inner
			}
		case aliases[inner] != "": // *pkg.Name of a basic type from another project package
			fi.TypeCategory = types.CatPtrPrimitive
			fi.PointedToType = inner
			fi.PointedToIsPrimitiveAlias = true
			fi.PointedToUnderlyingType = aliases[inner]
		case isSelectorType(inner):
			// *pkg.Type: deep-copied through the pointee's Clone(), or through a
			// convention function when the package is from another module.
			fi.PointedToType = inner
			if fi.IsThirdParty {
				fi.TypeCategory = types.CatThirdPartyPtrStruct
			} else {
				fi.TypeCategory = types.CatPtrStruct
			}
		default:
			fi.TypeCategory = types.CatUnknown
		}
		return
	}

	// ── Slices: []T ───────────────────────────────────────────────────────
	if strings.HasPrefix(t, "[]") {
		fi.TypeCategory = types.CatSlice
		fi.ElemType = t[2:]
		if underlying, ok := aliases[fi.ElemType]; ok {
			fi.ElemIsPrimitiveAlias = true
			fi.ElemUnderlyingType = underlying
		}
		return
	}

	// ── Maps: map[K]V ─────────────────────────────────────────────────────
	if strings.HasPrefix(t, "map[") {
		fi.TypeCategory = types.CatMap
		key, val := parseMapType(t)
		fi.KeyType = key
		fi.ValueType = val
		if underlying, ok := aliases[key]; ok {
			fi.KeyIsPrimitiveAlias = true
			fi.KeyUnderlyingType = underlying
		}
		if underlying, ok := aliases[val]; ok {
			fi.ValueIsPrimitiveAlias = true
			fi.ValueUnderlyingType = underlying
		}
		return
	}

	// ── Primitive type aliases (NEW!) ─────────────────────────────────────
	if underlying, ok := aliases[t]; ok {
		fi.TypeCategory = types.CatPrimitive
		fi.UnderlyingType = underlying
		return
	}

	// "any" is the empty interface, not a struct named any.
	if t == "any" {
		fi.TypeCategory = types.CatInterface
		return
	}

	// ── Builtin primitive value types ─────────────────────────────────────
	if isBuiltinPrimitive(t) || isSafeValueType(t) {
		fi.TypeCategory = types.CatPrimitive
		return
	}

	// ── Local struct (same package) ───────────────────────────────────────
	if isValidIdent(t) {
		fi.TypeCategory = types.CatStruct
		return
	}

	// ── Cross-package struct: pkg.TypeName ────────────────────────────────
	if isSelectorType(t) {
		if fi.IsThirdParty {
			fi.TypeCategory = types.CatThirdPartyStruct
		} else {
			fi.TypeCategory = types.CatStruct
		}
		return
	}

	// ── Interface ─────────────────────────────────────────────────────────
	if strings.HasPrefix(t, "interface") {
		fi.TypeCategory = types.CatInterface
		return
	}

	fi.TypeCategory = types.CatUnknown
}

// -------------------------------------------- Named Non-Struct Types --------------------------------------------

// namedTypeMap maps a type name as a field writes it ("Names" for a type of the same package,
// "pt.Names" for one of an imported project package) to its underlying type expression
// ("[]string"). It holds only the types a field's declared name would otherwise pass for a
// struct: non-struct, non-generic, without a Clone() method, and with an underlying type the
// generated code can spell where the field is.
type namedTypeMap map[string]string

// collectNamedTypes returns the package's named non-struct types, keyed by bare name.
func collectNamedTypes(files []*ast.File) namedTypeMap {
	specs := make(map[string]*ast.TypeSpec)
	for _, file := range files {
		for _, decl := range file.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.TYPE {
				continue
			}
			for _, spec := range genDecl.Specs {
				if typeSpec, ok := spec.(*ast.TypeSpec); ok {
					specs[typeSpec.Name.Name] = typeSpec
				}
			}
		}
	}

	// A local type name is fine inside a slice, map or pointer if it is a struct (its Clone()
	// copies the elements) or a basic type.
	localElem := func(name string) bool {
		if spec, ok := specs[name]; !ok || spec.TypeParams != nil {
			return false
		}
		u := underlyingExpr(specs, name)
		if u == nil {
			_, isStruct := specs[name].Type.(*ast.StructType)
			return isStruct
		}
		return isBasic(gotypes.ExprString(u))
	}

	hasClone := collectExistingCloneMethods(files)
	named := make(namedTypeMap)
	for name := range specs {
		if hasClone[name] {
			continue
		}
		if u := underlyingExpr(specs, name); u != nil {
			if s := gotypes.ExprString(u); spellable(s, localElem) {
				named[name] = s
			}
		}
	}
	return named
}

// fileNamedTypes returns the named types and primitive aliases a field in file can refer to:
// the package's own, plus those of every project package the file imports, keyed by the name
// the file uses for that package. Imported basic types also become primitive aliases, so a
// []pt.Str or *pt.Str field is classified like a []Str or *Str one.
func fileNamedTypes(local namedTypeMap, aliases primitiveAliasMap, file *ast.File, resolver *TypeResolver) (namedTypeMap, primitiveAliasMap) {
	named := maps.Clone(local)
	fileAliases := maps.Clone(aliases)
	if resolver == nil {
		return named, fileAliases
	}
	for _, imp := range file.Imports {
		pkgName, imported := resolver.namedTypes(strings.Trim(imp.Path.Value, `"`))
		if imported == nil {
			continue
		}
		qualifier := pkgName
		if imp.Name != nil {
			if imp.Name.Name == "_" || imp.Name.Name == "." {
				continue
			}
			qualifier = imp.Name.Name
		}
		for name, u := range imported {
			// Only builtin element types: this file cannot spell the other package's own types.
			if !isExported(name) || !spellable(u, nil) {
				continue
			}
			named[qualifier+"."+name] = u
			if isBuiltinPrimitive(u) {
				fileAliases[qualifier+"."+name] = u
			}
		}
	}
	return named, fileAliases
}

// refineNamedType re-classifies a field whose declared type was taken for a struct but is a
// named non-struct type, by that type's underlying type. fi.Type keeps the declared name for
// the code that writes it. Basic types and interfaces record their underlying type in
// UnderlyingType; for an interface it tells the test generator whether a value has to
// implement methods.
func refineNamedType(fi *types.FieldInfo, named namedTypeMap, aliases primitiveAliasMap) {
	u, ok := named[fi.Type]
	if !ok || fi.TypeCategory != types.CatStruct {
		return
	}
	declared := fi.Type
	fi.Type = u
	resolveTypeCategoryWithAliases(fi, aliases)
	fi.Type = declared
	if fi.TypeCategory == types.CatPrimitive || fi.TypeCategory == types.CatInterface {
		fi.UnderlyingType = u
	}
}

// underlyingExpr follows named types of the same package (type A B; type B []string) to the
// first type expression that is not one. It returns nil for structs, generics, and types
// defined on an imported or unknown type, which keep their struct classification.
func underlyingExpr(specs map[string]*ast.TypeSpec, name string) ast.Expr {
	for range len(specs) + 1 { // bounded, so a (non-compiling) cycle cannot loop forever
		spec, ok := specs[name]
		if !ok || spec.TypeParams != nil {
			return nil
		}
		switch t := spec.Type.(type) {
		case *ast.Ident:
			if _, local := specs[t.Name]; local {
				name = t.Name
				continue
			}
			if isBasic(t.Name) {
				return t
			}
			return nil
		case *ast.ArrayType, *ast.MapType, *ast.StarExpr, *ast.InterfaceType, *ast.FuncType, *ast.ChanType:
			return t
		default: // struct, imported type, generic instantiation
			return nil
		}
	}
	return nil
}

// spellable reports whether underlying type u can be used as the field's type category: a
// basic type, an interface, func or chan (taken whole: only the kind matters), or a slice,
// map or pointer whose element types pass elem (nil: builtin only). Fixed-size arrays are
// left out.
func spellable(u string, elem func(string) bool) bool {
	ok := func(t string) bool { return isBasic(t) || (elem != nil && elem(t)) }
	switch {
	case strings.HasPrefix(u, "interface"), strings.HasPrefix(u, "func"),
		strings.HasPrefix(u, "chan"), strings.HasPrefix(u, "<-chan"):
		return true
	case strings.HasPrefix(u, "[]"):
		return ok(u[2:])
	case strings.HasPrefix(u, "*"):
		return ok(u[1:])
	case strings.HasPrefix(u, "map["):
		k, v := parseMapType(u)
		return ok(k) && ok(v)
	}
	return isBasic(u)
}

// isBasic reports whether t is a builtin primitive or the empty interface.
func isBasic(t string) bool {
	return isBuiltinPrimitive(t) || t == "any" || t == "interface{}"
}
