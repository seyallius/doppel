// Package parser. typed.go - Settles with the type checker (go/types) the field types the
// text-based classifier can only guess at. The classifier takes any by-value field type it
// cannot see through for a struct and generates `x.F.Clone()`, which does not compile when the
// type is really a string (`type Wrapped ext.Status`) or a slice of another package's types
// (`pt.Items`). For those fields, and only those, the declared type is looked up here.
//
// Nothing else changes: a field the classifier handled keeps its classification, so the
// output for code that generated and compiled before is byte-identical.
package parser

import (
	gotypes "go/types"
	"strings"
	"sync"

	"golang.org/x/tools/go/packages"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
)

// typedPkg is a package's type-checker view, loaded on first use: most packages have no field
// that needs it, and loading type-checks the package's dependencies.
type typedPkg struct {
	dir     string
	once    sync.Once
	structs map[string]*gotypes.Struct // struct types declared in the package, by name
	path    string                     // import path of the package
}

func newTypedPkg(dir string) *typedPkg { return &typedPkg{dir: dir} }

// load type-checks the package. Type errors are tolerated, which is what lets doppelgen
// regenerate a package whose Clone() is stale or missing; if the package cannot be loaded at
// all, there is nothing to settle and the fields keep their classification.
func (p *typedPkg) load() {
	p.once.Do(func() {
		cfg := &packages.Config{
			Dir:  p.dir,
			Mode: packages.NeedName | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedSyntax | packages.NeedImports | packages.NeedDeps | packages.NeedModule,
		}
		pkgs, err := packages.Load(cfg, ".")
		if err != nil || len(pkgs) != 1 || pkgs[0].Types == nil {
			return
		}
		p.path = pkgs[0].Types.Path()
		p.structs = map[string]*gotypes.Struct{}
		scope := pkgs[0].Types.Scope()
		for _, name := range scope.Names() {
			if tn, ok := scope.Lookup(name).(*gotypes.TypeName); ok {
				if st, ok := tn.Type().Underlying().(*gotypes.Struct); ok {
					p.structs[name] = st
				}
			}
		}
	})
}

// fieldType returns the declared type of struct.field, or nil.
func (p *typedPkg) fieldType(structName, field string) gotypes.Type {
	p.load()
	st := p.structs[structName]
	if st == nil {
		return nil
	}
	for i := range st.NumFields() {
		if f := st.Field(i); f.Name() == field {
			return f.Type()
		}
	}
	return nil
}

// settleField re-classifies a by-value field that classification took for a struct without
// being able to tell. isKnownStruct says whether the field's type is a struct doppelgen has
// seen declared. A type with its own Clone() method is left alone.
func settleField(fi *types.FieldInfo, structName string, tp *typedPkg, aliases primitiveAliasMap, isKnownStruct func(*types.FieldInfo) bool) {
	if tp == nil || fi.TypeCategory != types.CatStruct || fi.Directive.Skip || fi.Directive.Shallow || fi.Directive.Clone || fi.Directive.CloneAny {
		return
	}
	if !isSimpleName(fi.Type) || isKnownStruct(fi) {
		return
	}
	t := tp.fieldType(structName, fi.Name)
	if t == nil {
		return
	}
	// Only a defined type (type A B) is settled here. An alias (type A = B) is B itself, with
	// B's methods, so what the classifier made of it stands.
	named, ok := t.(*gotypes.Named)
	if !ok || named.TypeArgs().Len() > 0 || hasCloneMethod(named) {
		return
	}

	switch u := named.Underlying().(type) {
	case *gotypes.Basic:
		fi.TypeCategory = types.CatPrimitive
		fi.UnderlyingType = u.Name()
	case *gotypes.Struct:
		// Defined on another struct type (type A B): it does not inherit B's Clone(), and the
		// generator has not seen its declaration, so it asks for a Clone<Struct><Field> function.
		fi.TypeCategory = types.CatThirdPartyStruct
		fi.IsThirdParty = true
	case *gotypes.Slice, *gotypes.Map:
		spelled, ok := spellUnderlying(u, named, fi.Type)
		if !ok {
			return
		}
		declared := fi.Type
		fi.Type = spelled.expr
		resolveTypeCategoryWithAliases(fi, aliases)
		fi.Type = declared
		fi.ElemImportPath = spelled.elemImport
		fi.ValueImportPath = spelled.valueImport
	}
}

// spelled is a named slice or map type's underlying type written as the field's file can.
type spelled struct {
	expr        string
	elemImport  string // import path of the slice element's package, when it is not the field's own
	valueImport string // same for a map value
}

// spellUnderlying writes u, the underlying type of named, in terms of the file that declares
// the field: types of named's own package are qualified like the field's type is (declared,
// "pt.Items" gives "pt."). Anything else (another package's type, a generic, a third-party
// struct) is not spellable, and the field keeps its classification.
func spellUnderlying(u gotypes.Type, named *gotypes.Named, declared string) (spelled, bool) {
	qual := ""
	if i := strings.Index(declared, "."); i >= 0 {
		qual = declared[:i+1]
	}
	own := named.Obj().Pkg()
	var elemPath string
	name := func(t gotypes.Type) (string, bool) {
		t = gotypes.Unalias(t)
		switch x := t.(type) {
		case *gotypes.Basic:
			return x.Name(), true
		case *gotypes.Named:
			o := x.Obj()
			if x.TypeArgs().Len() > 0 || o.Pkg() == nil || o.Pkg() != own || !o.Exported() && qual != "" {
				return "", false
			}
			switch x.Underlying().(type) {
			case *gotypes.Basic, *gotypes.Struct:
				if qual != "" {
					elemPath = o.Pkg().Path()
				}
				return qual + o.Name(), true
			}
		}
		return "", false
	}
	switch x := u.(type) {
	case *gotypes.Slice:
		e, ok := name(x.Elem())
		if !ok {
			return spelled{}, false
		}
		return spelled{expr: "[]" + e, elemImport: elemPath}, true
	case *gotypes.Map:
		k, ok := name(x.Key())
		if !ok {
			return spelled{}, false
		}
		elemPath = "" // keys need no Clone(): only the value's package is recorded
		v, ok := name(x.Elem())
		if !ok {
			return spelled{}, false
		}
		return spelled{expr: "map[" + k + "]" + v, valueImport: elemPath}, true
	}
	return spelled{}, false
}

// hasCloneMethod reports whether *named (and so named) has a method called Clone.
func hasCloneMethod(named *gotypes.Named) bool {
	return gotypes.NewMethodSet(gotypes.NewPointer(named)).Lookup(nil, "Clone") != nil
}

// isSimpleName reports whether t is a bare name or a pkg.Name selector.
func isSimpleName(t string) bool {
	if isValidIdent(t) {
		return true
	}
	return isSelectorType(t)
}

// settlePromoted handles a by-value field of a struct type that doppelgen will not generate
// (skipped: it has a Clone() of its own, or opts out). The generated code calls x.F.Clone()
// and expects a (*T, error); a type that gets Clone() promoted from an embedded field
// returns the embedded type instead, and a type with no Clone() has none. Such a field is
// copied through a Clone<Struct><Field> function, like a struct from another module. A type
// whose Clone() has the right signature is left as it was.
func settlePromoted(fi *types.FieldInfo, structName string, tp *typedPkg, skippedStruct func(*types.FieldInfo) bool) {
	if tp == nil || fi.TypeCategory != types.CatStruct || fi.Directive.Skip || fi.Directive.Shallow || fi.Directive.Clone || fi.Directive.CloneAny {
		return
	}
	if !isSimpleName(fi.Type) || !skippedStruct(fi) {
		return
	}
	named, ok := tp.fieldType(structName, fi.Name).(*gotypes.Named)
	if !ok || named.TypeArgs().Len() > 0 || hasCloneOf(named) {
		return
	}
	fi.TypeCategory = types.CatThirdPartyStruct
	fi.IsThirdParty = true
}

// hasCloneOf reports whether *named has a method Clone() (*named, error).
func hasCloneOf(named *gotypes.Named) bool {
	sel := gotypes.NewMethodSet(gotypes.NewPointer(named)).Lookup(nil, "Clone")
	if sel == nil {
		return false
	}
	sig, ok := sel.Type().(*gotypes.Signature)
	if !ok || sig.Params().Len() != 0 || sig.Results().Len() != 2 {
		return false
	}
	return gotypes.Identical(sig.Results().At(0).Type(), gotypes.NewPointer(named)) &&
		gotypes.Identical(sig.Results().At(1).Type(), gotypes.Universe.Lookup("error").Type())
}
